package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/xengine"
)

// These handlers have varied across Xray builds. Ask the installed binary to
// parse a minimal example; -test neither opens a listener nor uses panel data.
var xrayOptional = map[string]string{
	"masque":    `"protocol":"masque","settings":{"users":[{"email":"test","pass":"test"}],"mtu":1280,"address":["192.0.2.1/24"]},"streamSettings":{"network":"masque","security":"tls","tlsSettings":{"alpn":["h3"]},"masqueSettings":{"path":"/.well-known/masque/ip/*/*/"}}`,
	"hysteria2": `"protocol":"hysteria","settings":{"version":2,"users":[{"auth":"test","email":"test"}]},"streamSettings":{"network":"hysteria","hysteriaSettings":{"version":2,"udpIdleTimeout":60}}`,
	"mixed":     `"protocol":"mixed","settings":{"auth":"password","accounts":[{"user":"test","pass":"test"}]}`,
}

var xrayFeatureCache struct {
	sync.Mutex
	path    string
	info    os.FileInfo
	checked time.Time
	missing []string
}

func panelXrayVersion() string {
	if isSingboxOnlyRuntime() {
		return ""
	}
	version, _ := agent.XrayVersion()
	return version
}

func missingXrayProtocols() []string {
	if xengine.Enabled() {
		return embeddedXrayMissing()
	}
	path := config.GetXrayPath()
	cache := &xrayFeatureCache
	cache.Lock()
	defer cache.Unlock()
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if cache.path == path && cache.info != nil && os.SameFile(info, cache.info) && info.ModTime() == cache.info.ModTime() && info.Size() == cache.info.Size() && time.Since(cache.checked) < 10*time.Minute {
		return slices.Clone(cache.missing)
	}
	missing := []string{}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for proto, spec := range xrayOptional {
		cmd := exec.CommandContext(ctx, path, "run", "-test", "-format", "json", "-config", "stdin:")
		cmd.Stdin = strings.NewReader(`{"inbounds":[{"listen":"127.0.0.1","port":443,` + spec + `}]}`)
		if err := cmd.Run(); err != nil {
			missing = append(missing, proto)
		}
	}
	slices.Sort(missing)
	if ctx.Err() == nil {
		cache.path, cache.info, cache.checked, cache.missing = path, info, time.Now(), missing
	}
	return slices.Clone(missing)
}

var embeddedXrayMissing = sync.OnceValue(func() []string {
	var missing []string
	for proto, spec := range xrayOptional {
		if xengine.Validate([]byte(`{"inbounds":[{"listen":"127.0.0.1","port":443,`+spec+`}]}`)) != nil {
			missing = append(missing, proto)
		}
	}
	slices.Sort(missing)
	return missing
})

type CoreReport struct {
	Running   bool           `json:"running"`
	Available bool           `json:"available"`
	Version   string         `json:"version,omitempty"`
	Checked   string         `json:"checked"`
	Missing   []string       `json:"missing,omitempty"`
	Protocols map[string]int `json:"protocols"`
}

type CoreAudit struct {
	Integrated bool       `json:"integrated,omitempty"`
	SingBox    CoreReport `json:"sing_box"`
	Xray       CoreReport `json:"xray"`
	Exclusive  bool       `json:"exclusive"`
	OnDemand   bool       `json:"on_demand"`
	OfficialHY bool       `json:"official_hy"`
}

var auditMu sync.Mutex

// Return counts and validation stages only. A runtime error may contain an
// entire inbound, credentials or a private key path.
func (s *ConfigService) AuditCores() (CoreAudit, error) {
	var result CoreAudit
	if !auditMu.TryLock() {
		return result, errors.New("core validation already in progress")
	}
	defer auditMu.Unlock()
	result.Integrated = xengine.Enabled()
	result.Exclusive = lowResourceExclusiveCoreMode()
	result.OnDemand = config.IsXrayOnDemand()
	result.OfficialHY = hyInstalled()
	sb, x := &result.SingBox, &result.Xray
	sb.Available = true
	sb.Protocols = map[string]int{}
	x.Protocols = map[string]int{}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/sagernet/sing-box" {
				sb.Version = dep.Version
				break
			}
		}
	}
	if !sdwanHysteria2Supported {
		sb.Missing = []string{"tuic", "hysteria2", "hysteria"}
	}
	var rows []struct {
		CoreType, Type string
		Total          int
	}
	x.Checked = "disabled"
	if !config.IsXrayDisabled() {
		x.Checked = "absent"
		if version := panelXrayVersion(); version != "" {
			x.Available, x.Version = true, version
			x.Missing = missingXrayProtocols()
		}
	}

	// Capture the same revision for the counts and both native configs.
	// Validate outside the lifecycle lock so Xray -test cannot block a save.
	startCoreMu.Lock()
	sb.Running = corePtr != nil && corePtr.IsRunning()
	x.Running = xrayPtr != nil && xrayPtr.IsRunning()
	err := database.GetDB().Model(&model.Inbound{}).Select("core_type, type, count(*) AS total").Group("core_type, type").Scan(&rows).Error
	sbRaw, sbErr := s.GetConfig("")
	var xrRaw *[]byte
	var xrErr error
	if x.Available {
		xrRaw, xrErr = s.GetXrayConfig()
	}
	startCoreMu.Unlock()
	if err != nil {
		return result, err
	}
	for _, r := range rows {
		switch r.CoreType {
		case model.CoreTypeXray:
			x.Protocols[r.Type] += r.Total
		case "", model.CoreTypeSingBox:
			sb.Protocols[r.Type] += r.Total
		}
	}
	sb.Checked = "build"
	if sbErr == nil {
		sb.Checked = "invalid"
		if core.ValidateConfig(*sbRaw) == nil {
			sb.Checked = "valid"
		}
	}
	if x.Available {
		x.Checked = "build"
		if xrErr == nil {
			x.Checked = "invalid"
			if core.NewXrayRuntime(corePtr).Validate(*xrRaw) == nil {
				x.Checked = "valid"
			}
		}
	}
	return result, nil
}

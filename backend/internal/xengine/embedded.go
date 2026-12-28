//go:build with_onecore && !openwrt_lite

// Package xengine binds the upstream Xray engine to the panel and the
// standalone 1S-Core binary without starting a child or writing a config.
package xengine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/xtls/xray-core/features/outbound"
	"github.com/xtls/xray-core/features/policy"
	"os"
	"strings"
	"sync/atomic"

	xray "github.com/xtls/xray-core/core"
	_ "github.com/xtls/xray-core/main/distro/all"
)

const Built = true

// Existing deployments with a pinned external binary keep that selection.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SUI_ENGINE"))) {
	case "external":
		return false
	case "onecore":
		return true
	default:
		return strings.TrimSpace(os.Getenv("SUI_XRAY_PATH")) == ""
	}
}

func Version() string { return xray.Version() }

// Parsing and building an xray.Config is independent of the running instance.
// Constructing a second Instance would replace process-global handlers.
func parse(raw []byte) (conf *xray.Config, refs map[string]string, err error) {
	defer func() {
		if recover() != nil {
			conf = nil
			err = errors.New("invalid Xray configuration")
		}
	}()
	raw, refs, err = extractBridges(raw)
	if err == nil {
		conf, err = xray.LoadConfig("json", bytes.NewReader(raw))
	}
	return
}

// 1S-Core's only extra Xray outbound is a reference. Keep native configurations
// intact. The placeholder cannot leak traffic if a bridge cannot be installed.
func extractBridges(raw []byte) ([]byte, map[string]string, error) {
	var config map[string]json.RawMessage
	var exits []json.RawMessage
	if json.Unmarshal(raw, &config) != nil || json.Unmarshal(config["outbounds"], &exits) != nil {
		return raw, nil, nil
	}
	refs := map[string]string{}
	for i, exit := range exits {
		var head struct{ Protocol string }
		if json.Unmarshal(exit, &head) != nil || head.Protocol != "sing-box" {
			continue
		}
		var ref struct {
			Tag, Protocol string
			Settings      struct{ Outbound string }
		}
		d := json.NewDecoder(bytes.NewReader(exit))
		d.DisallowUnknownFields()
		if d.Decode(&ref) != nil || strings.TrimSpace(ref.Tag) == "" || strings.TrimSpace(ref.Settings.Outbound) == "" || refs[ref.Tag] != "" {
			return nil, nil, errors.New("sing-box bridge requires a unique Xray tag and settings.outbound")
		}
		refs[ref.Tag] = ref.Settings.Outbound
		exits[i], _ = json.Marshal(map[string]string{"tag": ref.Tag, "protocol": "blackhole"})
	}
	if len(refs) == 0 {
		return raw, nil, nil
	}
	config["outbounds"], _ = json.Marshal(exits)
	data, err := json.Marshal(config)
	return data, refs, err
}

func Validate(raw []byte) error {
	_, _, err := parse(raw)
	return err
}

type Prepared struct {
	config *xray.Config
	refs   map[string]string
}

// Both directions use explicit outbound references. A cross-engine reference
// must end on a native exit, never another bridge.
func Prepare(sing, raw []byte) (*Prepared, error) {
	var sb struct {
		Outbounds, Endpoints []struct{ Type, Tag, Outbound string }
	}
	if len(sing) > 0 {
		if err := json.Unmarshal(sing, &sb); err != nil {
			return nil, err
		}
	}
	targets := map[string]bool{}
	var prepared Prepared
	if len(raw) > 0 {
		cfg, bridges, err := parse(raw)
		if err != nil {
			return nil, err
		}
		prepared = Prepared{cfg, bridges}
		for _, o := range cfg.Outbound {
			if o.Tag != "" {
				if _, ok := targets[o.Tag]; ok {
					return nil, errors.New("duplicate Xray outbound tag")
				}
				targets[o.Tag] = bridges[o.Tag] == ""
			}
		}
	}
	exits := map[string]bool{}
	for _, o := range append(sb.Outbounds, sb.Endpoints...) {
		if o.Type == "xray" {
			if strings.TrimSpace(o.Tag) == "" || !targets[o.Outbound] {
				return nil, errors.New("xray bridge requires a tag and a native Xray outbound")
			}
		} else {
			exits[o.Tag] = true
		}
	}
	for _, tag := range prepared.refs {
		if !exits[tag] {
			return nil, errors.New("bridge requires a native sing-box outbound")
		}
	}
	return &prepared, nil
}

func Start(raw []byte, lookup Lookup) (*Runtime, error) {
	cfg, refs, err := parse(raw)
	if err != nil {
		return nil, err
	}
	return (&Prepared{config: cfg, refs: refs}).Start(lookup)
}

func (p *Prepared) Start(lookup Lookup) (*Runtime, error) {
	cfg, refs := p.config, p.refs
	for _, target := range refs {
		if lookup == nil {
			return nil, errors.New("sing-box is not running")
		}
		if _, ok := lookup(target); !ok {
			return nil, errors.New("sing-box bridge target is unavailable")
		}
	}
	inst, err := xray.New(cfg)
	if err != nil {
		return nil, err
	}
	running := &Runtime{Closer: inst, active: map[string]*atomic.Int64{}}
	manager := inst.GetFeature(outbound.ManagerType()).(outbound.Manager)
	for _, out := range cfg.Outbound {
		target := refs[out.Tag]
		if target == "" && !strings.HasPrefix(out.Tag, "panel-exit-") {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		h := &exitHandler{Handler: manager.GetHandler(out.Tag), target: target, lookup: lookup, ctx: ctx, cancel: cancel, policy: inst.GetFeature(policy.ManagerType()).(policy.Manager)}
		if h.Handler == nil {
			cancel()
			_ = inst.Close()
			return nil, errors.New("missing Xray outbound handler")
		}
		if err = manager.RemoveHandler(ctx, out.Tag); err == nil {
			err = manager.AddHandler(ctx, h)
		}
		if err != nil {
			cancel()
			_ = h.Handler.Close()
			_ = inst.Close()
			return nil, err
		}
		running.active[out.Tag] = &h.active
	}
	if err = inst.Start(); err != nil {
		_ = inst.Close()
		return nil, err
	}
	return running, nil
}

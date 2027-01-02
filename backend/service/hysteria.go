//go:build !openwrt_lite

package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
	"gorm.io/gorm"
)

// The official server has one UDP listener per process. Keep existing sing-box
// and Xray listeners separate, including the internal SD-WAN uplinks.
type hySpec struct {
	tag       string
	options   map[string]any
	users     map[string]string
	cert, key []byte
}
type hyFailure struct {
	tag string
	err string
}
type hyProcess struct {
	spec               hySpec
	dir, stats, secret string
	auth               *http.Server
	cmd                *exec.Cmd
	done               chan struct{}
}

var hyManager = struct {
	sync.Mutex
	running        map[uint]*hyProcess
	failed         map[uint]hyFailure
	lastDB         *gorm.DB
	lastUpdate     int64
	lastReconciled time.Time
}{running: map[uint]*hyProcess{}, failed: map[uint]hyFailure{}}

const hyReconcileSkipWindow = 60 * time.Second

func hyHasTracked() bool {
	hyManager.Lock()
	defer hyManager.Unlock()
	return len(hyManager.running)+len(hyManager.failed) > 0
}

func hyBinary() string {
	name := "hysteria"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return envOrDefault("SUI_HYSTERIA_PATH", filepath.Join(config.GetBinFolderPath(), name))
}
func hyInstalled() bool { _, err := exec.LookPath(hyBinary()); return err == nil }

func hyTLS(t *model.Tls) ([]byte, []byte, error) {
	if t == nil {
		return nil, nil, errors.New("Hysteria 2 requires a TLS certificate")
	}
	v := mapFromRaw(t.Server)
	if v["enabled"] != true {
		return nil, nil, errors.New("Hysteria 2 requires TLS")
	}
	get := func(name string) ([]byte, error) {
		if path, _ := v[name+"_path"].(string); path != "" {
			return os.ReadFile(path)
		}
		return []byte(strings.Join(util.StringList(v[name]), "\n") + "\n"), nil
	}
	cert, err := get("certificate")
	if err != nil {
		return nil, nil, err
	}
	key, err := get("key")
	if err != nil {
		return nil, nil, err
	}
	_, err = tls.X509KeyPair(cert, key)
	return cert, key, err
}

func hyOptions(raw []byte) (map[string]any, error) {
	var o struct {
		Listen string `json:"listen"`
		Port   uint16 `json:"listen_port"`
		Up     uint32 `json:"up_mbps"`
		Down   uint32 `json:"down_mbps"`
		Ignore bool   `json:"ignore_client_bandwidth"`
		Obfs   *HY2Obfs
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	if o.Listen == "" {
		o.Listen = "::"
	}
	if net.ParseIP(o.Listen) == nil || o.Port == 0 {
		return nil, errors.New("invalid Hysteria 2 UDP listener")
	}
	out := map[string]any{"listen": net.JoinHostPort(o.Listen, strconv.Itoa(int(o.Port))), "ignoreClientBandwidth": o.Ignore}
	if o.Up > 0 || o.Down > 0 {
		bandwidth := map[string]string{}
		if o.Up > 0 {
			bandwidth["up"] = fmt.Sprintf("%d mbps", o.Up)
		}
		if o.Down > 0 {
			bandwidth["down"] = fmt.Sprintf("%d mbps", o.Down)
		}
		out["bandwidth"] = bandwidth
	}
	if o.Obfs != nil {
		if err := o.Obfs.check(); err != nil {
			return nil, err
		}
		settings := map[string]any{"password": o.Obfs.Password}
		if o.Obfs.Type == "gecko" {
			settings["minPacketSize"], settings["maxPacketSize"] = o.Obfs.sizes()
		}
		out["obfs"] = map[string]any{"type": o.Obfs.Type, o.Obfs.Type: settings}
	}
	// Only translate options with equivalent semantics. Never pass through
	// arbitrary auth, ACL, executable, file or stats settings.
	for key, v := range mapFromRaw(raw) {
		switch key {
		case "listen", "listen_port", "up_mbps", "down_mbps", "ignore_client_bandwidth", "obfs":
		case "bbr_profile":
			switch v {
			case "standard", "conservative", "aggressive":
				out["congestion"] = map[string]any{"type": "bbr", "bbrProfile": v}
			case nil, "":
			default:
				return nil, errors.New("invalid Hysteria 2 BBR profile")
			}
		case "masquerade":
			if v == nil || v == "" {
				continue
			}
			proxy, _ := v.(map[string]any)
			target, _ := proxy["url"].(string)
			if proxy["type"] != "proxy" || !validHTTPURL(target) {
				return nil, errors.New("Hysteria 2 masquerade requires a proxy URL")
			}
			out["masquerade"] = map[string]any{"type": "proxy", "proxy": map[string]any{"url": target, "rewriteHost": proxy["rewrite_host"] == true}}
		default:
			if v != nil && v != false && v != "" && v != float64(0) {
				return nil, fmt.Errorf("unsupported official Hysteria 2 option %q", key)
			}
		}
	}
	return out, nil
}

func formatHyNodeError(tag string, err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if tag != "" && !strings.HasPrefix(msg, tag+":") {
		return fmt.Sprintf("%s: %s", tag, msg)
	}
	return msg
}

func joinHyFailures(failures map[uint]hyFailure) error {
	if len(failures) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(failures))
	for id := range failures {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if failures[ids[i]].tag != failures[ids[j]].tag {
			return failures[ids[i]].tag < failures[ids[j]].tag
		}
		return ids[i] < ids[j]
	})
	errs := make([]error, 0, len(ids))
	for _, id := range ids {
		f := failures[id]
		msg := f.err
		if msg == "" {
			msg = fmt.Sprintf("%s: Hysteria 2 configuration error", f.tag)
		}
		errs = append(errs, errors.New(msg))
	}
	return errors.Join(errs...)
}

func buildHySpecs(db *gorm.DB, ids map[uint]bool) (map[uint]hySpec, map[uint]hyFailure, error) {
	var rows []model.Inbound
	if ids != nil {
		db = db.Where("id IN ?", slices.Collect(maps.Keys(ids)))
	}
	if err := db.Preload("Tls").Where("core_type = ?", model.CoreTypeHysteria).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	specs := map[uint]hySpec{}
	failures := map[uint]hyFailure{}
	for _, in := range rows {
		if in.Type != "hysteria2" || in.HasSingBoxOnlyLimits() {
			failures[in.Id] = hyFailure{tag: in.Tag, err: formatHyNodeError(in.Tag, errors.New("invalid official Hysteria 2 inbound or unsupported limits"))}
			continue
		}
		opts, err := hyOptions(in.Options)
		if err != nil {
			failures[in.Id] = hyFailure{tag: in.Tag, err: formatHyNodeError(in.Tag, err)}
			continue
		}
		cert, key, err := hyTLS(in.Tls)
		if err != nil {
			failures[in.Id] = hyFailure{tag: in.Tag, err: formatHyNodeError(in.Tag, err)}
			continue
		}
		var clients []struct {
			Name   string
			Config json.RawMessage
		}
		err = db.Raw(`SELECT name, config FROM clients
			WHERE enable = true AND inbounds IS NOT NULL AND inbounds != ''
			AND ? IN (SELECT value FROM json_each(inbounds))
			ORDER BY id ASC`, in.Id).Scan(&clients).Error
		if err != nil {
			return nil, nil, err
		}
		users := map[string]string{}
		var credErr error
		for _, c := range clients {
			password := clientHysteria2Password(c.Config)
			if password == "" {
				continue
			}
			if c.Name == "" {
				credErr = fmt.Errorf("%s: Hysteria 2 client missing name", in.Tag)
				break
			}
			if prev, exists := users[password]; exists {
				credErr = fmt.Errorf("%s: duplicate Hysteria 2 credentials (%s, %s)", in.Tag, prev, c.Name)
				break
			}
			users[password] = c.Name
		}
		if credErr != nil {
			failures[in.Id] = hyFailure{tag: in.Tag, err: credErr.Error()}
			continue
		}
		specs[in.Id] = hySpec{tag: in.Tag, options: opts, cert: cert, key: key, users: users}
	}
	return specs, failures, nil
}

func (p *hyProcess) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}
func (p *hyProcess) stop() {
	if p.cmd != nil && p.cmd.Process != nil && p.alive() {
		_ = p.cmd.Process.Kill()
		<-p.done
	}
	if p.auth != nil {
		_ = p.auth.Close()
	}
	_ = os.RemoveAll(p.dir)
}

var hyHTTP = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 600 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type hyCounters struct{ Tx, Rx int64 }

func (p *hyProcess) traffic() (map[string]hyCounters, error) {
	req, err := http.NewRequest(http.MethodGet, "http://"+p.stats+"/traffic?clear=1", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", p.secret)
	res, err := hyHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("statistics unavailable")
	}
	var counters map[string]hyCounters
	err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&counters)
	return counters, err
}

func startHy(spec hySpec) (*hyProcess, error) {
	dir, err := os.MkdirTemp("", "1s-ui-hy2-")
	if err != nil {
		return nil, err
	}
	p := &hyProcess{spec: spec, dir: dir, done: make(chan struct{}), secret: rand.Text()}
	ready := false
	defer func() {
		if !ready {
			p.stop()
		}
	}()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err = os.WriteFile(cert, spec.cert, 0600); err != nil {
		return nil, err
	}
	if err = os.WriteFile(key, spec.key, 0600); err != nil {
		return nil, err
	}
	auth, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	route := "/" + rand.Text()
	p.auth = &http.Server{ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Auth string }
		if r.Method != "POST" || r.URL.Path != route || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		id, ok := spec.users[input.Auth]
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok, "id": id})
	})}
	go p.auth.Serve(auth)
	stats, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p.stats = stats.Addr().String()
	defer stats.Close()
	cfg := map[string]any{
		"tls":          map[string]string{"cert": cert, "key": key},
		"auth":         map[string]any{"type": "http", "http": map[string]string{"url": "http://" + auth.Addr().String() + route}},
		"trafficStats": map[string]string{"listen": p.stats, "secret": p.secret},
	}
	for k, v := range spec.options {
		cfg[k] = v
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "server.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		return nil, err
	}
	p.cmd = exec.Command(hyBinary(), "server", "--disable-update-check", "-c", path)
	p.cmd.Dir = dir
	p.cmd.Env = []string{"HOME=" + dir, "NO_COLOR=1", "SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
	_ = stats.Close()
	if err = p.cmd.Start(); err != nil {
		return nil, err
	}
	go func() { _ = p.cmd.Wait(); close(p.done); _ = p.auth.Close(); _ = os.RemoveAll(dir) }()
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return nil, fmt.Errorf("%s: Hysteria 2 exited during startup, check UDP port and TLS", spec.tag)
		case <-timeout.Done():
			return nil, fmt.Errorf("%s: Hysteria 2 readiness timeout", spec.tag)
		case <-tick.C:
			if _, err = p.traffic(); err == nil && p.alive() {
				ready = true
				return p, nil
			}
		}
	}
}

// Restrict transactional updates to affected IDs. A nil scope means all
// nodes, as used by StartCore and its existing five-second health check.
func applyHyLocked(want map[uint]hySpec, failures map[uint]hyFailure, ids map[uint]bool) error {
	for id, p := range hyManager.running {
		if ids != nil && !ids[id] {
			continue
		}
		next, keep := want[id]
		if !keep || !p.alive() || !reflect.DeepEqual(next, p.spec) {
			p.stop()
			delete(hyManager.running, id)
		}
	}
	for id := range hyManager.failed {
		if ids == nil || ids[id] {
			delete(hyManager.failed, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(want)) {
		if hyManager.running[id] != nil {
			continue
		}
		spec := want[id]
		p, err := startHy(spec)
		if err != nil {
			// Keep healthy siblings running even when one UDP port is busy.
			failures[id] = hyFailure{spec.tag, formatHyNodeError(spec.tag, err)}
			continue
		}
		hyManager.running[id] = p
	}
	maps.Copy(hyManager.failed, failures)
	return joinHyFailures(failures)
}

func reconcileHy(db *gorm.DB, run bool) error {
	if db == nil || (!run && !hyHasTracked()) {
		return nil
	}
	curUpdate := LastUpdate.Load()
	hyManager.Lock()
	if hyManager.lastDB == db && hyManager.lastUpdate == curUpdate &&
		len(hyManager.failed) == 0 && time.Since(hyManager.lastReconciled) < hyReconcileSkipWindow {
		allAlive := true
		for _, p := range hyManager.running {
			if !p.alive() {
				allAlive = false
				break
			}
		}
		if allAlive {
			hyManager.Unlock()
			return nil
		}
	}
	hyManager.Unlock()

	specs, failures, err := buildHySpecs(db, nil)
	if err != nil {
		return err
	}
	hyManager.Lock()
	defer hyManager.Unlock()
	applyErr := applyHyLocked(specs, failures, nil)
	if applyErr == nil && len(hyManager.failed) == 0 {
		hyManager.lastDB = db
		hyManager.lastUpdate = curUpdate
		hyManager.lastReconciled = time.Now()
	} else {
		hyManager.lastDB = nil
	}
	return applyErr
}

// Validate the affected rows before taking any listener down. Only the
// changed listeners need to be restored on a failed bind or database commit.
func prepareHy(db *gorm.DB, ids map[uint]bool) (func() (func() error, error), error) {
	specs, failures, err := buildHySpecs(db, ids)
	if err != nil {
		return nil, err
	}
	if err = joinHyFailures(failures); err != nil {
		return nil, err
	}
	return func() (func() error, error) {
		if !hyShouldRunLive(corePtr != nil && corePtr.IsRunning(), xrayPtr != nil && xrayPtr.IsRunning()) {
			return nil, nil
		}
		hyManager.Lock()
		defer hyManager.Unlock()
		hyManager.lastDB = nil
		old := map[uint]hySpec{}
		oldFailures := map[uint]hyFailure{}
		for id := range ids {
			if p := hyManager.running[id]; p != nil {
				old[id] = p.spec
			}
			if f, ok := hyManager.failed[id]; ok {
				oldFailures[id] = f
			}
		}
		if err := applyHyLocked(specs, failures, ids); err != nil {
			return nil, errors.Join(err, applyHyLocked(old, oldFailures, ids))
		}
		return func() error {
			hyManager.Lock()
			defer hyManager.Unlock()
			return applyHyLocked(old, oldFailures, ids)
		}, nil
	}, nil
}

func stopHy() {
	hyManager.Lock()
	defer hyManager.Unlock()
	hyManager.lastDB = nil
	_ = applyHyLocked(nil, nil, nil)
}

func hyStatus() map[string]any {
	hyManager.Lock()
	defer hyManager.Unlock()
	failed := maps.Clone(hyManager.failed)
	for id, p := range hyManager.running {
		if !p.alive() {
			failed[id] = hyFailure{p.spec.tag, p.spec.tag + ": Hysteria 2 process exited"}
		}
	}
	tags := make([]string, 0, len(failed))
	for _, f := range failed {
		tags = append(tags, f.tag)
	}
	sort.Strings(tags)
	last := ""
	if err := joinHyFailures(failed); err != nil {
		last = err.Error()
	}
	total := len(hyManager.running) + len(hyManager.failed)
	return map[string]any{"available": hyInstalled(), "active": total - len(failed), "total": total, "failed_tags": tags, "last_error": last}
}

func hyStats() []model.Stats {
	hyManager.Lock()
	var processes []*hyProcess
	for _, p := range hyManager.running {
		if p.alive() {
			processes = append(processes, p)
		}
	}
	hyManager.Unlock()
	var result []model.Stats
	now := time.Now().Unix()
	for _, p := range processes {
		counters, err := p.traffic()
		if err != nil {
			continue
		}
		for user, c := range counters {
			if c.Tx == 0 && c.Rx == 0 {
				continue
			}
			for kind, tag := range map[string]string{"user": user, "inbound": p.spec.tag} {
				result = append(result, model.Stats{DateTime: now, Resource: kind, Tag: tag, Direction: true, Traffic: c.Tx}, model.Stats{DateTime: now, Resource: kind, Tag: tag, Direction: false, Traffic: c.Rx})
			}
		}
	}
	return result
}

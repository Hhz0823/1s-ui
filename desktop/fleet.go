package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
)

const fleetPeriod = 30 * time.Second

// Addresses are pinned when the user selects a physical network. New and
// readdressed instances need fresh approval before sending direct probes.
type FleetConfig struct {
	Enabled bool              `json:"enabled"`
	Device  string            `json:"device"`
	Targets map[uint32]string `json:"targets"`
}

type ProbePoint struct {
	At     int64   `json:"at"`
	Status string  `json:"status"`
	MS     float64 `json:"ms"`
}

type FleetProbe struct {
	ID      uint32       `json:"id"`
	IP      string       `json:"ip"`
	Samples []ProbePoint `json:"samples"`
}

type FleetSnapshot struct {
	FleetConfig
	SSH      map[uint32]SSHStatus `json:"ssh"`
	SSHError string               `json:"ssh_error"`
	Receiver ReceiverState        `json:"receiver"`
	Busy     bool                 `json:"busy"`
	Updated  int64                `json:"updated"`
	Error    string               `json:"error"`
	Devices  []string             `json:"devices"`
	Rows     []FleetProbe         `json:"rows"`
}

type localFleet struct {
	sync.Mutex
	FleetSnapshot
	cancel     context.CancelFunc
	last       time.Time
	generation uint64
}

// Caller holds d.fleet.Lock.
func (d *Desk) forgetFleetTarget(id uint32) error {
	f := &d.fleet
	changed := false
	if _, ok := f.Targets[id]; ok {
		config := f.FleetConfig
		config.Targets = maps.Clone(f.Targets)
		delete(config.Targets, id)
		if err := writeJSON(filepath.Join(d.home, "fleet.json"), config); err != nil {
			return errors.New("无法更新网络监控目标")
		}
		f.FleetConfig = config
		changed = true
	}
	if idx := slices.IndexFunc(f.Rows, func(p FleetProbe) bool { return p.ID == id }); idx >= 0 {
		f.Rows = slices.Delete(slices.Clone(f.Rows), idx, idx+1)
		changed = true
	}
	if changed {
		f.generation++
		if f.cancel != nil {
			f.cancel()
		}
	}
	return nil
}

func filterFleetSnapshot(snap *FleetSnapshot, servers []LocalServer) {
	byID := make(map[uint32]LocalServer, len(servers))
	for _, s := range servers {
		byID[s.ID] = s
	}
	for id, ip := range snap.Targets {
		if s, ok := byID[id]; !ok || s.IP != ip {
			delete(snap.Targets, id)
		}
	}
	if len(snap.Rows) > 0 {
		snap.Rows = slices.DeleteFunc(snap.Rows, func(p FleetProbe) bool {
			s, ok := byID[p.ID]
			return !ok || s.IP != p.IP || snap.Targets[p.ID] != s.IP
		})
	}
	for id, st := range snap.SSH {
		if s, ok := byID[id]; !ok || !st.profile.matches(s) {
			delete(snap.SSH, id)
		}
	}
	for id := range snap.Receiver.Agents {
		g, hasGrant := snap.Receiver.grants[id]
		if s, ok := byID[id]; !ok || !hasGrant || !g.matches(s) {
			delete(snap.Receiver.Agents, id)
			delete(snap.Receiver.grants, id)
		}
	}
}

var deviceName = regexp.MustCompile(`^en[0-9]+$`)

func validProbeDevice(device string) bool {
	if runtime.GOOS == "windows" {
		return device == "default"
	}
	return deviceName.MatchString(device)
}

var physicalDevicesCache = struct {
	sync.Mutex
	at      time.Time
	devices []string
}{}

func physicalDevices() []string {
	return physicalDevicesCached(false)
}

func physicalDevicesCached(force bool) []string {
	if runtime.GOOS == "windows" {
		return []string{"default"}
	}
	if !force {
		physicalDevicesCache.Lock()
		if !physicalDevicesCache.at.IsZero() && time.Since(physicalDevicesCache.at) < 15*time.Second {
			out := append([]string(nil), physicalDevicesCache.devices...)
			physicalDevicesCache.Unlock()
			return out
		}
		physicalDevicesCache.Unlock()
	}
	var result []string
	interfaces, _ := net.Interfaces()
	for _, dev := range interfaces {
		if deviceName.MatchString(dev.Name) && dev.Flags&net.FlagUp != 0 && dev.Flags&net.FlagRunning != 0 {
			addrs, _ := dev.Addrs()
			for _, a := range addrs {
				if p, e := netip.ParsePrefix(a.String()); e == nil && p.Addr().IsGlobalUnicast() {
					result = append(result, dev.Name)
					break
				}
			}
		}
	}
	physicalDevicesCache.Lock()
	physicalDevicesCache.devices = append([]string(nil), result...)
	physicalDevicesCache.at = time.Now()
	physicalDevicesCache.Unlock()
	return result
}

func (d *Desk) startFleet() {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return
	}
	d.loadReceiver()
	f := &d.fleet
	f.Lock()
	defer f.Unlock()
	data, err := os.ReadFile(filepath.Join(d.home, "fleet.json"))
	var config FleetConfig
	if err == nil && json.Unmarshal(data, &config) == nil && validProbeDevice(config.Device) {
		f.FleetConfig = config
	} else if !os.IsNotExist(err) {
		f.Error = "无法读取直连监控设置，已停止探测"
	}
	go func() {
		tick := time.NewTicker(fleetPeriod)
		defer tick.Stop()
		d.sampleFleet()
		for {
			select {
			case <-d.ctx.Done():
				return
			case <-tick.C:
				d.receiver.checkNetwork()
				d.sampleFleet()
			}
		}
	}()
}

// The renderer selects a device, never a command or a destination address.
func (d *Desk) Fleet(action, device string) (FleetSnapshot, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		if action != "status" {
			return FleetSnapshot{}, errors.New("当前系统暂不支持本地网络探测")
		}
		servers, e := d.LocalServers()
		if e != nil {
			return FleetSnapshot{}, e
		}
		nodes, err := d.ssh.snapshot()
		snap := FleetSnapshot{SSH: nodes, SSHError: err}
		filterFleetSnapshot(&snap, servers)
		return snap, nil
	}
	f := &d.fleet
	devices := physicalDevicesCached(action == "configure" || action == "start")
	f.Lock()
	defer f.Unlock()
	switch action {
	case "start", "stop", "configure":
		config := f.FleetConfig
		config.Enabled = action != "stop"
		if action == "configure" {
			servers, err := d.LocalServers()
			if err != nil {
				return FleetSnapshot{}, err
			}
			if len(servers) == 0 {
				return FleetSnapshot{}, errors.New("请先添加本地服务器")
			}
			if runtime.GOOS == "windows" {
				device = "default"
			}
			config.Device = device
			config.Targets = make(map[uint32]string, len(servers))
			for _, s := range servers {
				config.Targets[s.ID] = s.IP
			}
		}
		if config.Enabled && !slices.Contains(devices, config.Device) {
			return FleetSnapshot{}, errors.New("选定的物理网卡不可用")
		}
		if err := writeJSON(filepath.Join(d.home, "fleet.json"), config); err != nil {
			return FleetSnapshot{}, errors.New("无法保存网络监控设置")
		}
		f.generation++
		if f.cancel != nil {
			f.cancel()
		}
		if config.Device != f.Device {
			f.Rows = nil
			f.Updated = 0
		} else if action == "configure" && len(f.Rows) > 0 {
			f.Rows = slices.DeleteFunc(slices.Clone(f.Rows), func(p FleetProbe) bool {
				return config.Targets[p.ID] != p.IP
			})
		}
		f.FleetConfig = config
		f.Error = ""
		f.last = time.Time{}
	case "status", "refresh":
	default:
		return FleetSnapshot{}, errors.New("未知监控操作")
	}
	if action != "status" && f.Enabled {
		go d.sampleFleet()
	}
	snap := f.FleetSnapshot
	snap.Targets = maps.Clone(f.Targets)
	snap.Rows = slices.Clone(f.Rows)
	snap.Devices = devices
	snap.Receiver = d.receiver.snapshot()
	snap.SSH, snap.SSHError = d.ssh.snapshot()
	servers, err := d.LocalServers()
	if err != nil {
		if action == "stop" {
			// Stopping probes must never be blocked by a corrupt inventory file,
			// but never return unfiltered telemetry either.
			snap.Targets = nil
			snap.Rows = nil
			snap.SSH = nil
			snap.Receiver.Agents = nil
			snap.Receiver.grants = nil
			snap.Error = err.Error()
			return snap, nil
		}
		return FleetSnapshot{}, err
	}
	filterFleetSnapshot(&snap, servers)
	return snap, nil
}

func (d *Desk) sampleFleet() {
	f := &d.fleet
	f.Lock()
	if !f.Enabled || f.Busy || d.ctx.Err() != nil || time.Since(f.last) < 5*time.Second {
		f.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(d.ctx, 25*time.Second)
	defer cancel()
	f.cancel = cancel
	f.Busy = true
	f.last = time.Now()
	gen := f.generation
	previous := slices.Clone(f.Rows)
	config := f.FleetConfig
	config.Targets = maps.Clone(f.Targets)
	f.Unlock()
	servers, err := d.LocalServers()
	var next []FleetProbe
	if err == nil && !slices.Contains(physicalDevices(), config.Device) {
		err = errors.New("所选物理网卡已断开，未改用其他线路")
	}
	if err == nil {
		next = probeInventory(ctx, servers, config, previous)
	}
	f.Lock()
	defer f.Unlock()
	f.Busy = false
	f.cancel = nil
	if !f.Enabled || d.ctx.Err() != nil {
		return
	}
	if f.generation != gen || errors.Is(ctx.Err(), context.Canceled) {
		f.last = time.Time{}
		go d.sampleFleet()
		return
	}
	if err != nil {
		f.Error = err.Error()
		return
	}
	f.Error = ""
	if ctx.Err() != nil {
		f.Error = "本轮未全部完成，未测的实例保留上次结果"
	}
	f.Rows = next
	f.Updated = time.Now().Unix()
}

func probeInventory(ctx context.Context, servers []LocalServer, config FleetConfig, previous []FleetProbe) []FleetProbe {
	old := make(map[uint32]FleetProbe, len(previous))
	for _, v := range previous {
		old[v.ID] = v
	}
	servers = slices.DeleteFunc(slices.Clone(servers), func(s LocalServer) bool { return s.IP == "" || config.Targets[s.ID] != s.IP })
	next := make([]FleetProbe, len(servers))
	var group sync.WaitGroup
	workers := make(chan struct{}, 8)
	at := time.Now().Unix()
	for i, s := range servers {
		if v := old[s.ID]; v.IP == s.IP {
			next[i] = v
		} else {
			next[i] = FleetProbe{ID: s.ID, IP: s.IP}
		}
		if ctx.Err() != nil {
			continue
		}
		workers <- struct{}{}
		group.Go(func() {
			defer func() { <-workers }()
			if ctx.Err() != nil {
				return
			}
			v := &next[i]
			point := pingOnce(ctx, config.Device, s.IP)
			if ctx.Err() != nil {
				return
			}
			point.At = at
			// A snapshot may still be in use by Wails. Never mutate published samples.
			samples := slices.Clone(v.Samples[max(0, len(v.Samples)-119):])
			samples = slices.DeleteFunc(samples, func(p ProbePoint) bool { return p.At <= at-3600 })
			v.Samples = append(samples, point)
		})
	}
	group.Wait()
	return next
}

// macOS ping -b binds only this echo socket (IP_BOUND_IF). Never retry on
// another interface. Missing privileges or a local error are not packet loss.
var echoTime = regexp.MustCompile(`(?:time|时间)[=<]([0-9]+(?:\.[0-9]+)?)\s*ms`)

func parsePingLatency(output []byte) (float64, bool) {
	if match := echoTime.FindSubmatch(output); match != nil {
		if ms, e := strconv.ParseFloat(string(match[1]), 64); e == nil {
			return ms, true
		}
	}
	return 0, false
}

func pingOnce(ctx context.Context, device, address string) ProbePoint {
	p := ProbePoint{Status: "error"}
	ip, err := netip.ParseAddr(address)
	if err != nil || !validProbeDevice(device) || !ip.Unmap().IsGlobalUnicast() || ip.Zone() != "" {
		return p
	}
	ip = ip.Unmap()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		flag := "-4"
		if ip.Is6() {
			flag = "-6"
		}
		cmd = exec.CommandContext(ctx, "ping.exe", flag, "-n", "1", "-w", "2000", ip.String())
	} else if ip.Is6() {
		// Darwin ping6 uses -B for IPV6_BOUND_IF. Its -W and -t send
		// node-information queries, so use the context deadline instead.
		cmd = exec.CommandContext(ctx, "/sbin/ping6", "-n", "-B", device, "-c", "1", ip.String())
	} else {
		cmd = exec.CommandContext(ctx, "/sbin/ping", "-n", "-b", device, "-c", "1", "-W", "2000", "-t", "3", ip.String())
	}
	if runtime.GOOS != "windows" {
		cmd.Env = []string{"LC_ALL=C"}
	}
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &exit) && ((runtime.GOOS == "windows" && exit.ExitCode() == 1) || exit.ExitCode() == 2)) {
			p.Status = "timeout"
		}
		return p
	}
	if ms, ok := parsePingLatency(output); ok {
		p.Status = "reply"
		p.MS = ms
	}
	return p
}

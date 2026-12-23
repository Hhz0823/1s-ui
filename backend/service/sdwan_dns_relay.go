package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/proxyprobe"
)

// Only a full controller can renew these listeners through the existing authenticated Agent RPC.
// A disappeared assignment expires without writing proxy credentials to the managed server's database.
type DNSRelayLease struct {
	TestURL  string         `json:"test_url,omitempty"`
	Port     uint16         `json:"port"`
	Key      string         `json:"key"`
	ProbeKey string         `json:"probe_key,omitempty"`
	Exit     map[string]any `json:"exit"`
}
type leasedEntry struct {
	box     *core.ProbeBox
	tracker *core.ConnTracker
	hash    [32]byte
	expires time.Time
	timer   *time.Timer
}

var leased = struct {
	sync.Mutex
	ports map[uint16]*leasedEntry
}{ports: map[uint16]*leasedEntry{}}

func publicRelayIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Zone() == "" && publicAddress(ip) && !(ip.Is4() && ip.As4()[0] == 0)
}

// Copy only portable proxy options. Never accept filesystem paths, dialer overrides,
// plugins, certificate files or other host-specific options from a remote manifest.
func dnsLandingType(typ string) bool {
	return slices.Contains([]string{"socks", "http", "shadowsocks", "vless", "vmess", "trojan", "hysteria2", "tuic", "anytls"}, typ)
}

func portableLanding(o map[string]any) error {
	typ, _ := o["type"].(string)
	if !dnsLandingType(typ) {
		return errors.New("unsupported landing protocol for DNS routing")
	}
	for k := range o {
		switch k {
		case "tag", "type", "server", "server_port", "version", "username", "password", "method", "uuid", "flow", "security", "alter_id", "packet_encoding", "network", "congestion_control", "udp_relay_mode", "up_mbps", "down_mbps", "tls", "transport":
		default:
			return errors.New("landing uses a non-portable option: " + k)
		}
	}
	for group, allowed := range map[string][]string{"tls": {"enabled", "server_name", "alpn", "min_version", "max_version", "utls", "reality"}, "transport": {"type", "path", "service_name", "host", "headers", "max_early_data", "early_data_header_name"}} {
		if v, ok := o[group]; ok && v != nil {
			m, ok := v.(map[string]any)
			if !ok {
				return errors.New("invalid " + group)
			}
			for k := range m {
				if group == "tls" && k == "insecure" && m[k] == false {
					continue
				}
				if !slices.Contains(allowed, k) {
					return errors.New("unsupported " + group + " option: " + k)
				}
			}
			for k, keys := range map[string][]string{"utls": {"enabled", "fingerprint"}, "reality": {"enabled", "public_key", "short_id"}} {
				if v, exists := m[k]; exists {
					sub, ok := v.(map[string]any)
					if !ok {
						return errors.New("invalid TLS options")
					}
					for field := range sub {
						if !slices.Contains(keys, field) {
							return errors.New("unsupported TLS option")
						}
					}
				}
			}
		}
	}
	return core.ValidateOutbound(o)
}

// ReadDNSRelayLoad never renews a lease, starts a listener or sends a probe.
// An absent port is not evidence that a route has spare capacity.
type DNSRelayLoad struct {
	requested time.Time      // controller clock, never sent over the wire
	Entries   map[uint16]int `json:"entries"`
	Probes    int            `json:"probes"`
}

func ReadDNSRelayLoad() DNSRelayLoad {
	leased.Lock()
	defer leased.Unlock()
	return relayLoadLocked()
}

func relayLoadLocked() DNSRelayLoad {
	load := DNSRelayLoad{Entries: make(map[uint16]int, len(leased.ports))}
	now := time.Now()
	for port, v := range leased.ports {
		if now.Before(v.expires) {
			load.Entries[port] = v.tracker.ActiveCount()
		}
		load.Probes += v.tracker.HealthCount()
	}
	return load
}

type DNSRelayReport struct {
	Active      int  `json:"active"`
	EntryActive *int `json:"entry_active,omitempty"`
	CanRecheck  bool `json:"can_recheck,omitempty"`
	DNSRelayLoad
	ExitRTT int64 `json:"exit_rtt_ms"`
}

func RenewDNSRelay(l DNSRelayLease) (DNSRelayReport, error) {
	target := l.TestURL
	if target == "" {
		target = defaultSdwanTestURL
	}
	if !validHTTPURL(target) {
		return DNSRelayReport{}, errors.New("invalid DNS probe URL")
	}
	l.TestURL = "" // The target is not part of the leased listener configuration.
	box, report, err := renewDNSRelay(l)
	if err != nil {
		return report, err
	}
	// Measure from the relay itself, using the assigned proxy for the response as well.
	q := proxyprobe.RunDialer(context.Background(), target, "", func(ctx context.Context, host, port string) (net.Conn, error) {
		return box.Dial(ctx, "landing", host, port)
	})
	if q.OK && q.Status == 204 {
		report.ExitRTT = max(int64(1), q.LatencyMs)
	}
	return report, nil
}
func renewDNSRelay(l DNSRelayLease) (*core.ProbeBox, DNSRelayReport, error) {
	domainDNS.RLock()
	defer domainDNS.RUnlock()
	if domainDNS.cfg.Enabled {
		return nil, DNSRelayReport{}, errors.New("a DNS selection controller cannot also serve a relay entry")
	}
	b, e := base64.RawURLEncoding.DecodeString(l.Key)
	host, _ := l.Exit["server"].(string)
	ip, eIP := netip.ParseAddr(host)
	if e != nil || len(b) != 32 || l.Port < 1024 || eIP != nil || !publicRelayIP(ip) || l.Exit["tag"] != "landing" || linkPort(l.Exit["server_port"]) < 1 {
		return nil, DNSRelayReport{}, errors.New("invalid relay lease")
	}
	if l.ProbeKey != "" {
		key, err := base64.RawURLEncoding.Strict().DecodeString(l.ProbeKey)
		if err != nil || len(key) != 32 || l.Key == l.ProbeKey {
			return nil, DNSRelayReport{}, errors.New("invalid relay probe key")
		}
	}
	if e = portableLanding(l.Exit); e != nil {
		return nil, DNSRelayReport{}, e
	}
	raw, e := json.Marshal(l)
	if e != nil {
		return nil, DNSRelayReport{}, e
	}
	h := sha256.Sum256(raw)
	leased.Lock()
	defer leased.Unlock()
	now := time.Now()
	entry := leased.ports[l.Port]
	if entry != nil && entry.hash != h {
		entry.timer.Stop()
		entry.box.Close()
		delete(leased.ports, l.Port)
		entry = nil
	}
	if entry == nil {
		if len(leased.ports) >= 16 {
			return nil, DNSRelayReport{}, errors.New("relay entry limit reached")
		}
		t := core.NewConnTracker()
		box, e := core.StartLandingRelay("::", l.Port, l.Key, l.ProbeKey, l.Exit, t)
		if e != nil {
			return nil, DNSRelayReport{}, errors.New("cannot start relay: check listening port and landing configuration")
		}
		entry = &leasedEntry{box: box, tracker: t, hash: h}
		leased.ports[l.Port] = entry
	}
	entry.expires = now.Add(3 * time.Minute)
	if entry.timer != nil {
		entry.timer.Stop()
	}
	entry.timer = time.AfterFunc(time.Until(entry.expires), func() {
		leased.Lock()
		defer leased.Unlock()
		if leased.ports[l.Port] == entry && !time.Now().Before(entry.expires) {
			entry.box.Close()
			delete(leased.ports, l.Port)
		}
	})
	report := DNSRelayReport{DNSRelayLoad: relayLoadLocked()}
	for _, active := range report.Entries {
		report.Active += active
	}
	if l.ProbeKey != "" {
		active := report.Entries[l.Port]
		report.EntryActive = &active
		report.CanRecheck = true
	} else {
		report.Entries = nil
	}
	return entry.box, report, nil
}
func stopDNSRelays() {
	leased.Lock()
	defer leased.Unlock()
	for p, v := range leased.ports {
		v.timer.Stop()
		v.box.Close()
		delete(leased.ports, p)
	}
}

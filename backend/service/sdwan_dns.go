package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/proxyprobe"
	"github.com/miekg/dns"
)

const dnsRoutesKey = "sdwanDNSRoutes"
const routeTTL = 15

var domainLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type DNSRoute struct {
	Salt    string `json:"salt,omitempty"`
	Domain  string `json:"domain"`
	Port    uint16 `json:"port"`
	Landing uint   `json:"landing"`
	Relays  []uint `json:"relays"`
}
type DNSConfig struct {
	Revision uint64     `json:"revision"`
	Enabled  bool       `json:"enabled"`
	NS       string     `json:"ns"`
	Limit    int        `json:"limit"`
	Routes   []DNSRoute `json:"routes"`
}
type DNSPath struct {
	canRecheck  bool
	Node        uint   `json:"node"`
	IP          string `json:"ip,omitempty"`
	RTT         int64  `json:"rtt_ms"`
	EntryRTT    int64  `json:"entry_rtt_ms"`
	ExitRTT     int64  `json:"exit_rtt_ms"`
	Active      int    `json:"active"`
	EntryActive *int   `json:"entry_active,omitempty"`
	Probes      int    `json:"probes,omitempty"`
	At          int64  `json:"at"`
	Error       string `json:"error,omitempty"`
}
type DNSState struct {
	SampledAt int64                `json:"sampled_at"`
	Answers   map[string][]uint    `json:"answers"`
	Config    DNSConfig            `json:"config"`
	Paths     map[string][]DNSPath `json:"paths"`
	Listening bool                 `json:"listening"`
	Error     string               `json:"error,omitempty"`
}
type routeDNS struct {
	sync.RWMutex
	change  sync.Mutex
	cfg     DNSConfig
	paths   map[string][]DNSPath
	loads   map[uint]DNSRelayLoad
	servers []*dns.Server
	cancel  context.CancelFunc
	failure string
}

var domainDNS routeDNS

func domainName(s string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}
func domainOK(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") || net.ParseIP(s) != nil {
		return false
	}
	for _, v := range strings.Split(s, ".") {
		if !domainLabel.MatchString(v) {
			return false
		}
	}
	return true
}
func (cfg *DNSConfig) validate() error {
	cfg.NS = domainName(cfg.NS)
	if cfg.Limit == 0 {
		cfg.Limit = 100
	}
	if cfg.Limit < 1 || cfg.Limit > 100000 || len(cfg.Routes) > 16 || (cfg.Enabled && (len(cfg.Routes) == 0 || !domainOK(cfg.NS))) {
		return errors.New("set an external nameserver, at least one entry and a valid connection threshold")
	}
	names := map[string]bool{}
	ports := map[uint16]bool{}
	pairs := 0
	for i := range cfg.Routes {
		r := &cfg.Routes[i]
		r.Domain = domainName(r.Domain)
		if !domainOK(r.Domain) || names[r.Domain] || r.Port < 1024 || ports[r.Port] || r.Landing == 0 || len(r.Relays) == 0 || dns.IsSubDomain(dns.Fqdn(r.Domain), dns.Fqdn(cfg.NS)) {
			return errors.New("each entry needs a unique domain and port (1024–65535), a landing, and relays; the nameserver must be outside the delegated zone")
		}
		for name := range names {
			if dns.IsSubDomain(dns.Fqdn(name), dns.Fqdn(r.Domain)) || dns.IsSubDomain(dns.Fqdn(r.Domain), dns.Fqdn(name)) {
				return errors.New("entry zones cannot overlap")
			}
		}
		names[r.Domain] = true
		ports[r.Port] = true
		for j, id := range r.Relays {
			if id == 0 || slices.Contains(r.Relays[:j], id) {
				return errors.New("duplicate or missing relay")
			}
		}
		pairs += len(r.Relays)
	}
	if pairs > 16 {
		return errors.New("at most 16 entry/relay combinations")
	}
	return nil
}
func (s *SdwanService) DNSState() DNSState {
	d := &domainDNS
	d.RLock()
	defer d.RUnlock()
	return d.snapshot(time.Now())
}

// Called with the read lock held. The UI and authoritative DNS use the same selection rule.
func (d *routeDNS) snapshot(now time.Time) DNSState {
	state := DNSState{Config: d.cfg, Listening: len(d.servers) > 0, Error: d.failure, SampledAt: now.Unix(), Answers: map[string][]uint{}, Paths: map[string][]DNSPath{}}
	state.Config.Routes = slices.Clone(d.cfg.Routes)
	for i := range state.Config.Routes {
		state.Config.Routes[i].Relays = slices.Clone(d.cfg.Routes[i].Relays)
	}
	for name, rows := range d.paths {
		state.Paths[name] = slices.Clone(rows)
		if !state.Listening || !state.Config.Enabled {
			continue
		}
		for _, family := range []uint16{dns.TypeA, dns.TypeAAAA} {
			if p, ok := bestDNSPath(rows, family, d.cfg.Limit, now); ok {
				state.Answers[name] = append(state.Answers[name], p.Node)
			}
		}
	}
	return state
}
func readDNSConfig() (DNSConfig, error) {
	cfg := DNSConfig{Limit: 100}
	r, e := (&SettingService{}).getSetting(dnsRoutesKey)
	if database.IsNotFound(e) {
		return cfg, nil
	}
	if e != nil {
		return cfg, e
	}
	e = json.Unmarshal([]byte(r.Value), &cfg)
	if e == nil {
		e = cfg.validate()
	}
	return cfg, e
}
func StartDomainDNS() error {
	d := &domainDNS
	d.change.Lock()
	defer d.change.Unlock()
	cfg, e := readDNSConfig()
	if e != nil {
		return e
	}
	if cfg.Enabled {
		if e = (&SettingService{}).RequireControllerControl(); e != nil {
			d.Lock()
			d.cfg = cfg
			d.failure = e.Error()
			d.Unlock()
			return e
		}
	}
	return d.configure(cfg, false)
}
func StopDomainDNS() {
	d := &domainDNS
	d.change.Lock()
	_ = d.configure(DNSConfig{}, false)
	d.change.Unlock()
	stopDNSRelays()
}
func (s *SdwanService) SaveDNS(cfg DNSConfig) (DNSState, error) {
	d := &domainDNS
	d.change.Lock()
	defer d.change.Unlock()
	if e := (&SettingService{}).RequireControllerControl(); e != nil {
		return DNSState{}, e
	}
	if e := cfg.validate(); e != nil {
		return DNSState{}, e
	}
	prior, err := readDNSConfig()
	if err != nil {
		return DNSState{}, err
	}
	if cfg.Revision != prior.Revision {
		return DNSState{}, errors.New("域名选路已更新，请重新载入配置 / DNS configuration changed; reload before saving")
	}
	cfg.Revision++
	for i, r := range cfg.Routes {
		cfg.Routes[i].Salt = rand.Text()
		for _, v := range prior.Routes {
			if r.Domain == v.Domain && v.Salt != "" {
				cfg.Routes[i].Salt = v.Salt
				break
			}
		}
	}
	if cfg.Enabled {
		for _, r := range cfg.Routes {
			o, e := landingOptions(r.Landing)
			if e != nil {
				return DNSState{}, e
			}
			host, _ := o["server"].(string)
			for _, other := range cfg.Routes {
				if domainName(host) == other.Domain {
					return DNSState{}, errors.New("a DNS entry cannot be used as the landing for another DNS entry")
				}
			}
			for _, id := range r.Relays {
				var n model.AgentNode
				if e := database.GetDB().Select("id").First(&n, id).Error; e != nil {
					return DNSState{}, errors.New("unknown managed server")
				}
			}
		}
	}
	if e := d.configure(cfg, true); e != nil {
		return DNSState{}, e
	}
	return s.DNSState(), nil
}
func sameDNSEntry(a, b DNSRoute) bool {
	return a.Domain == b.Domain && a.Port == b.Port && a.Salt == b.Salt && a.Landing == b.Landing
}

func (d *routeDNS) configure(cfg DNSConfig, save bool) error {
	var started []*dns.Server
	if cfg.Enabled && len(d.servers) == 0 {
		addr := os.Getenv("SUI_SDWAN_DNS_LISTEN")
		if addr == "" {
			addr = ":53"
		}
		tcp, e := net.Listen("tcp", addr)
		if e != nil {
			return d.startError(cfg, e, save)
		}
		udp, e := net.ListenPacket("udp", addr)
		if e != nil {
			tcp.Close()
			return d.startError(cfg, e, save)
		}
		started = []*dns.Server{{Listener: tcp, Handler: d}, {PacketConn: udp, Handler: d}}
		for _, sv := range started {
			ready := make(chan struct{})
			sv.NotifyStartedFunc = func() { close(ready) }
			failed := make(chan error, 1)
			go func() { failed <- sv.ActivateAndServe() }()
			select {
			case <-ready:
			case err := <-failed:
				for _, server := range started {
					_ = server.Shutdown()
				}
				tcp.Close()
				udp.Close()
				return d.startError(cfg, err, save)
			}
		}
	}
	if save {
		raw, e := json.Marshal(cfg)
		if e == nil {
			e = (&SettingService{}).saveSetting(dnsRoutesKey, string(raw))
		}
		if e != nil {
			for _, v := range started {
				v.Shutdown()
			}
			return e
		}
	}
	d.Lock()
	// A limit or NS edit needs no new relay leases. Keep the current probes in flight.
	if cfg.Enabled && d.cfg.Enabled && d.cancel != nil && slices.EqualFunc(cfg.Routes, d.cfg.Routes, func(a, b DNSRoute) bool {
		return sameDNSEntry(a, b) && slices.Equal(a.Relays, b.Relays)
	}) {
		d.cfg = cfg
		d.Unlock()
		return nil
	}
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	retained := map[string][]DNSPath{}
	if cfg.Enabled && d.cfg.Enabled {
		for _, next := range cfg.Routes {
			for _, old := range d.cfg.Routes {
				if !sameDNSEntry(next, old) {
					continue
				}
				for _, p := range d.paths[next.Domain] {
					if slices.Contains(next.Relays, p.Node) && eligible(p, time.Now(), cfg.Limit) {
						retained[next.Domain] = append(retained[next.Domain], p)
					}
				}
			}
		}
	}
	d.paths = retained
	d.loads = make(map[uint]DNSRelayLoad)
	d.cfg = cfg
	d.failure = ""
	if len(started) > 0 {
		d.servers = started
	}
	if !cfg.Enabled {
		old := d.servers
		d.servers = nil
		d.Unlock()
		for _, v := range old {
			v.Shutdown()
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.Unlock()
	stopDNSRelays()
	go d.monitor(ctx, cfg)
	return nil
}
func (d *routeDNS) startError(cfg DNSConfig, e error, save bool) error {
	if !save {
		d.Lock()
		d.cfg = cfg
		d.failure = e.Error()
		d.Unlock()
	}
	return fmt.Errorf("cannot listen on the DNS port: %w", e)
}
func landingOptions(id uint) (map[string]any, error) {
	var o model.Outbound
	if e := database.GetDB().First(&o, id).Error; e != nil {
		return nil, errors.New("selected landing no longer exists")
	}
	var m map[string]any
	b, e := json.Marshal(o)
	if e == nil {
		e = json.Unmarshal(b, &m)
	}
	if e == nil {
		e = portableLanding(m)
	}
	return m, e
}
func routeKey(secret []byte, r DNSRoute) string {
	h := hmac.New(sha256.New, secret)
	fmt.Fprintf(h, "sdwan-dns/v1/%s/%d/%d/%s", r.Domain, r.Port, r.Landing, r.Salt)
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func (s *SdwanService) DNSLink(name string) (string, error) {
	if e := (&SettingService{}).RequireControllerControl(); e != nil {
		return "", e
	}
	domainDNS.RLock()
	defer domainDNS.RUnlock()
	for _, r := range domainDNS.cfg.Routes {
		if r.Domain == domainName(name) {
			secret, e := (&SettingService{}).GetSecret()
			if e != nil {
				return "", e
			}
			return "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:"+routeKey(secret, r))) + "@" + net.JoinHostPort(r.Domain, strconv.Itoa(int(r.Port))) + "#" + r.Domain, nil
		}
	}
	return "", errors.New("unknown entry")
}
func eligible(p DNSPath, now time.Time, limit int) bool {
	return p.Error == "" && p.IP != "" && p.RTT > 0 && p.Active < limit && p.At <= now.Unix() && now.Unix()-p.At < 60
}
func bestDNSPath(rows []DNSPath, qtype uint16, limit int, now time.Time) (DNSPath, bool) {
	var best DNSPath
	for _, p := range rows {
		ip, e := netip.ParseAddr(p.IP)
		if e != nil || !eligible(p, now, limit) || (qtype == dns.TypeA) != ip.Is4() {
			continue
		}
		if best.Node == 0 || p.RTT < best.RTT || p.RTT == best.RTT && (p.Active < best.Active || p.Active == best.Active && p.Node < best.Node) {
			best = p
		}
	}
	return best, best.Node != 0
}
func (d *routeDNS) ServeDNS(w dns.ResponseWriter, req *dns.Msg) {
	msg := new(dns.Msg)
	msg.SetReply(req)
	msg.RecursionAvailable = false
	defer func() { _ = w.WriteMsg(msg) }()
	if req.Opcode != dns.OpcodeQuery || len(req.Question) != 1 || req.Question[0].Qclass != dns.ClassINET {
		msg.Rcode = dns.RcodeRefused
		return
	}
	q := req.Question[0]
	name := strings.ToLower(q.Name)
	d.RLock()
	defer d.RUnlock()
	if !d.cfg.Enabled {
		msg.Rcode = dns.RcodeRefused
		return
	}
	for _, r := range d.cfg.Routes {
		zone := dns.Fqdn(r.Domain)
		if !dns.IsSubDomain(zone, name) {
			continue
		}
		msg.Authoritative = true
		ns := dns.Fqdn(d.cfg.NS)
		h := dns.RR_Header{Name: zone, Class: dns.ClassINET, Ttl: routeTTL, Rrtype: dns.TypeSOA}
		soa := &dns.SOA{Hdr: h, Ns: ns, Mbox: "hostmaster." + zone, Serial: uint32(time.Now().Unix() / routeTTL), Refresh: 60, Retry: 30, Expire: 300, Minttl: routeTTL}
		if name != zone {
			msg.Rcode = dns.RcodeNameError
			msg.Ns = []dns.RR{soa}
			return
		}
		switch q.Qtype {
		case dns.TypeAXFR, dns.TypeIXFR:
			msg.Rcode = dns.RcodeRefused
		case dns.TypeNS:
			h.Rrtype = dns.TypeNS
			msg.Answer = []dns.RR{&dns.NS{Hdr: h, Ns: ns}}
		case dns.TypeSOA:
			msg.Answer = []dns.RR{soa}
		case dns.TypeA, dns.TypeAAAA:
			rows := d.paths[r.Domain]
			now := time.Now()
			best, ok := bestDNSPath(rows, q.Qtype, d.cfg.Limit, now)
			if !ok {
				for _, p := range rows {
					if eligible(p, now, d.cfg.Limit) {
						msg.Ns = []dns.RR{soa}
						return
					}
				}
				msg.Rcode = dns.RcodeServerFailure
				return
			}
			h.Rrtype = q.Qtype
			ip := net.ParseIP(best.IP)
			if q.Qtype == dns.TypeA {
				msg.Answer = []dns.RR{&dns.A{Hdr: h, A: ip.To4()}}
			} else {
				msg.Answer = []dns.RR{&dns.AAAA{Hdr: h, AAAA: ip}}
			}
		default:
			msg.Ns = []dns.RR{soa}
		}
		return
	}
	msg.Rcode = dns.RcodeRefused
}

func resolvePublicAddress(ctx context.Context, host string) (netip.Addr, error) {
	if ip, e := netip.ParseAddr(host); e == nil && publicRelayIP(ip) {
		return ip.Unmap(), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e == nil {
		for _, ip := range ips {
			if publicRelayIP(ip) {
				return ip.Unmap(), nil
			}
		}
	}
	return netip.Addr{}, errors.New("public address required")
}
func (d *routeDNS) monitor(ctx context.Context, cfg DNSConfig) {
	slots := make(chan struct{}, 4)
	// All entries share one physical capacity limit. Coalesce simultaneous
	// saturation reports into one read-only request for this relay.
	pending := make(map[uint]bool) // guarded by d's lock, scoped to this configuration
	for _, r := range cfg.Routes {
		for _, node := range r.Relays {
			go func() {
				for ctx.Err() == nil {
					select {
					case slots <- struct{}{}:
					case <-ctx.Done():
						return
					}
					p, load := inspectDNSPath(ctx, r, node)
					<-slots
					d.Lock()
					if ctx.Err() != nil {
						d.Unlock()
						return
					}
					rows := d.paths[r.Domain]
					found := false
					for i := range rows {
						if rows[i].Node == node {
							rows[i] = p
							found = true
							break
						}
					}
					if !found {
						rows = append(rows, p)
					}
					d.paths[r.Domain] = rows
					full := p.Active >= d.cfg.Limit
					if p.canRecheck && p.Error == "" && load.Entries != nil {
						full = d.applyRelayLoad(node, load)
					}
					if p.canRecheck && p.Error == "" && full && !pending[node] {
						pending[node] = true
						go d.recheckLoad(ctx, node, pending)
					}
					d.Unlock()
					select {
					case <-ctx.Done():
						return
					case <-time.After(15 * time.Second):
					}
				}
			}()
		}
	}
}

// One read per second per full relay, regardless of the number of routes.
// Stop when capacity returns, no healthy sample remains or the RPC fails.
func (d *routeDNS) recheckLoad(ctx context.Context, node uint, pending map[uint]bool) {
	defer func() {
		d.Lock()
		delete(pending, node)
		d.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		load := DNSRelayLoad{requested: time.Now()}
		reply, err := (&SdwanService{}).dispatch(node, agent.RPCMethodDNSRelayLoad, struct{}{}, "sdwan-dns")
		if err != nil || reply == nil || json.Unmarshal(reply.Payload, &load) != nil {
			return
		}
		d.Lock()
		full := ctx.Err() == nil && d.applyRelayLoad(node, load)
		d.Unlock()
		if !full {
			return
		}
	}
}

// Called under d.Lock. A capacity recheck cannot revive expired or failed
// probes. Preserve both their timestamp and their independent health data.
func (d *routeDNS) applyRelayLoad(id uint, load DNSRelayLoad) bool {
	// Parallel probes finish out of order. Reuse the newest reading for all
	// entries, including a path whose slower health result just arrived.
	if latest := d.loads[id]; latest.requested.After(load.requested) {
		load = latest
	}
	if load.Probes < 0 || len(load.Entries) > 16 {
		return false
	}
	total := 0
	for _, n := range load.Entries {
		if n < 0 || n > 100000 {
			return false
		}
		total += n
	}
	d.loads[id] = load
	full := false
	for _, route := range d.cfg.Routes {
		active, ok := load.Entries[route.Port]
		if !ok {
			continue
		}
		rows := d.paths[route.Domain]
		for i := range rows {
			p := &rows[i]
			if p.Node == id && p.Error == "" && p.canRecheck {
				p.Active, p.EntryActive, p.Probes = total, &active, load.Probes
				if total >= d.cfg.Limit && load.requested.Unix()-p.At < 60 {
					full = true
				}
			}
		}
	}
	return full
}

func inspectDNSPath(ctx context.Context, r DNSRoute, id uint) (p DNSPath, load DNSRelayLoad) {
	p.Node = id
	defer func() { p.At = time.Now().Unix() }()
	if e := (&SettingService{}).RequireControllerControl(); e != nil {
		p.Error = "controller"
		return
	}
	s := SdwanService{}
	n, e := s.node(id)
	if e != nil || n == nil || !n.Online || !n.Managed {
		p.Error = "offline"
		return
	}
	if !slices.Contains(n.Report.Panel.Capabilities, agent.CapabilityDNSRelay) {
		p.Error = "upgrade"
		return
	}
	ip, e := resolvePublicAddress(ctx, ManagedNodePublicHost(n))
	if e != nil {
		p.Error = "address"
		return
	}
	p.IP = ip.String()
	exit, e := landingOptions(r.Landing)
	if e != nil {
		p.Error = "landing"
		return
	}
	host, _ := exit["server"].(string)
	target, e := resolvePublicAddress(ctx, host)
	if e != nil {
		p.Error = "landing"
		return
	}
	// Preserve TLS authentication when pinning the server address against DNS rebinding.
	if tls, ok := exit["tls"].(map[string]any); ok && tls["enabled"] == true && (tls["server_name"] == nil || tls["server_name"] == "") {
		tls["server_name"] = host
	}
	if ip == target && int(r.Port) == linkPort(exit["server_port"]) {
		p.Error = "landing"
		return
	}
	exit["server"] = target.String()
	exit["tag"] = "landing"
	secret, e := (&SettingService{}).GetSecret()
	if e != nil {
		p.Error = "credential"
		return
	}
	key := routeKey(secret, r)
	if ctx.Err() != nil {
		p.Error = "cancelled"
		return
	}
	lease := DNSRelayLease{Port: r.Port, Key: key, Exit: exit}
	probeURL := defaultSdwanTestURL
	if settings, err := loadSdwanSettings(database.GetDB()); err == nil && validHTTPURL(settings.TestURL) {
		probeURL = settings.TestURL
	}
	if slices.Contains(n.Report.Panel.Capabilities, agent.CapabilityDNSProbeURL) {
		lease.TestURL = probeURL
	}
	// Older agents reject unknown fields. Keep their lease and client key unchanged.
	if slices.Contains(n.Report.Panel.Capabilities, agent.CapabilityDNSProbe) {
		h := hmac.New(sha256.New, secret)
		fmt.Fprintf(h, "sdwan-dns/probe/v1/%s", key)
		lease.ProbeKey = base64.RawURLEncoding.EncodeToString(h.Sum(nil))
		key = lease.ProbeKey
	}
	requested := time.Now()
	reply, e := s.dispatch(id, agent.RPCMethodDNSRelayLease, lease, "sdwan-dns")
	if errors.Is(e, errDNSRelayTransport) {
		p.Error = "secure"
		return
	}
	var report DNSRelayReport
	if e != nil || reply == nil || json.Unmarshal(reply.Payload, &report) != nil || report.Active < 0 {
		p.Error = "relay"
		return
	}
	p.ExitRTT = report.ExitRTT
	p.Active = report.Active
	p.EntryActive = report.EntryActive
	p.canRecheck = report.CanRecheck
	if report.CanRecheck && report.Entries != nil {
		report.requested = requested
		load = report.DNSRelayLoad
	}
	p.Probes = report.Probes
	if report.ExitRTT <= 0 {
		p.Error = "unreachable"
		return
	}
	if ctx.Err() != nil {
		p.Error = "cancelled"
		return
	}
	// This is the only traffic the selector sends through the data path: a short
	// authenticated request and response through the actual public entry and chosen exit.
	box, e := core.StartProbeBox([]map[string]any{{"tag": "probe", "type": "shadowsocks", "server": p.IP, "server_port": r.Port, "method": "aes-256-gcm", "password": key}})
	if e != nil {
		p.Error = "probe"
		return
	}
	defer box.Close()
	res := proxyprobe.RunDialer(ctx, probeURL, net.JoinHostPort(p.IP, strconv.Itoa(int(r.Port))), func(ctx context.Context, h, port string) (net.Conn, error) { return box.Dial(ctx, "probe", h, port) })
	if !res.OK || res.Status != 204 {
		p.Error = "unreachable"
		return
	}
	p.EntryRTT = max(int64(1), res.ConnectMs)
	p.RTT = max(int64(1), res.LatencyMs)
	return
}

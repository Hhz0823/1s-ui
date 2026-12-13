package service

import (
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

type capturedDNS struct {
	dns.ResponseWriter
	reply *dns.Msg
}

func (w *capturedDNS) WriteMsg(m *dns.Msg) error { w.reply = m; return nil }

func TestDomainDNSAnswers(t *testing.T) {
	now := time.Now().Unix()
	d := routeDNS{cfg: DNSConfig{Enabled: true, NS: "ns.example.net", Limit: 2, Routes: []DNSRoute{{Domain: "exit.example.org"}}}, paths: map[string][]DNSPath{}}
	ask := func(name string, typ uint16) *dns.Msg {
		t.Helper()
		w := &capturedDNS{}
		d.ServeDNS(w, new(dns.Msg).SetQuestion(dns.Fqdn(name), typ))
		return w.reply
	}
	a := DNSPath{Node: 1, IP: "203.0.113.10", RTT: 12, At: now}
	b := DNSPath{Node: 2, IP: "203.0.113.20", RTT: 32, At: now}
	check := func(want string) {
		t.Helper()
		d.paths["exit.example.org"] = []DNSPath{a, b}
		m := ask("EXIT.example.org", dns.TypeA)
		if want == "" {
			if m.Rcode != dns.RcodeServerFailure || len(m.Answer) != 0 {
				t.Fatalf("no eligible relay: %v", m)
			}
			return
		}
		if !m.Authoritative || m.RecursionAvailable || len(m.Answer) != 1 || !m.Answer[0].(*dns.A).A.Equal(net.ParseIP(want)) {
			t.Fatalf("want %s, got %v", want, m)
		}
	}
	check(a.IP)
	a.Active = 2
	check(b.IP)
	b.At -= 61
	check("")
	a.Active = 0
	a.Error = "unreachable"
	check("")
	b.At = now
	check(b.IP)
	if m := ask("exit.example.org", dns.TypeAAAA); m.Rcode != dns.RcodeSuccess || len(m.Answer) != 0 || len(m.Ns) != 1 {
		t.Fatal(m)
	}
	if m := ask("unmanaged.example.org", dns.TypeA); m.Rcode != dns.RcodeRefused || m.RecursionAvailable {
		t.Fatal(m)
	}
	if m := ask("missing.exit.example.org", dns.TypeA); m.Rcode != dns.RcodeNameError || len(m.Ns) != 1 {
		t.Fatal(m)
	}
	if m := ask("exit.example.org", dns.TypeNS); len(m.Answer) != 1 || m.Answer[0].(*dns.NS).Ns != "ns.example.net." {
		t.Fatal(m)
	}
}

func TestDomainDNSConfiguration(t *testing.T) {
	cfg := DNSConfig{Enabled: true, NS: "ns.example.net", Routes: []DNSRoute{{Domain: "Exit.Example.Org.", Port: 20000, Landing: 1, Relays: []uint{1, 2}}}}
	if e := cfg.validate(); e != nil || cfg.Routes[0].Domain != "exit.example.org" {
		t.Fatal(cfg, e)
	}
	if routeKey([]byte("seed"), cfg.Routes[0]) == routeKey([]byte("seed"), DNSRoute{Domain: "exit.example.org", Port: 20000, Landing: 2}) {
		t.Fatal("two exits share a credential")
	}
	cfg.NS = "ns.exit.example.org"
	if cfg.validate() == nil {
		t.Fatal("self-dependent nameserver accepted")
	}
	if portableLanding(map[string]any{"type": "direct"}) == nil || portableLanding(map[string]any{"type": "socks", "detour": "direct"}) == nil {
		t.Fatal("unbound exit accepted")
	}
}

// The overview must never advertise a different relay from the authoritative DNS handler.
func TestDomainStatusSnapshot(t *testing.T) {
	now := time.Unix(800, 0)
	d := routeDNS{cfg: DNSConfig{Enabled: true, Limit: 2}, servers: []*dns.Server{{}}, paths: map[string][]DNSPath{"entry.example": {
		{Node: 1, IP: "192.0.2.1", RTT: 1, Active: 2, At: 800}, {Node: 2, IP: "192.0.2.2", RTT: 24, At: 799},
		{Node: 3, IP: "2001:db8::3", RTT: 30, At: 798}, {Node: 4, IP: "2001:db8::4", RTT: 2, At: 739},
	}}}
	s := d.snapshot(now)
	ids := s.Answers["entry.example"]
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 3 || s.SampledAt != 800 {
		t.Fatalf("incorrect published answers: %v", s.Answers)
	}
	d.servers = nil
	if len(d.snapshot(now).Answers) != 0 {
		t.Fatal("inactive DNS still advertises an answer")
	}
}

func TestDNSCapacityRecheck(t *testing.T) {
	now := time.Unix(1000, 0)
	p := DNSPath{Node: 1, IP: "192.0.2.11", At: 990, RTT: 35, Active: 2, canRecheck: true}
	other := p
	other.Node = 2
	other.IP = "192.0.2.12"
	failed := p
	failed.Error = "unreachable"
	stale := p
	stale.At = 900
	d := routeDNS{loads: make(map[uint]DNSRelayLoad), cfg: DNSConfig{Limit: 2, Routes: []DNSRoute{
		{Domain: "a", Port: 23001}, {Domain: "b", Port: 23002}, {Domain: "c", Port: 23003}, {Domain: "d", Port: 23004}, {Domain: "missing", Port: 23005},
	}}, paths: map[string][]DNSPath{"a": {p, other}, "b": {p}, "c": {failed}, "d": {stale}, "missing": {p}}}
	check := func(label string, ok bool) {
		t.Helper()
		if _, available := bestDNSPath(d.paths[label], dns.TypeA, d.cfg.Limit, now); available != ok {
			t.Fatalf("%s availability = %v, want %v", label, available, ok)
		}
	}
	check("a", false)
	if !d.applyRelayLoad(1, DNSRelayLoad{requested: now.Add(-time.Second), Entries: map[uint16]int{23001: 1, 23002: 1}}) {
		t.Fatal("full relay should be checked again")
	}
	check("a", false)
	if d.applyRelayLoad(1, DNSRelayLoad{requested: now, Entries: map[uint16]int{23001: 0, 23002: -1}}) {
		t.Fatal("invalid count kept recheck alive")
	}
	check("a", false)
	d.applyRelayLoad(1, DNSRelayLoad{requested: now, Entries: map[uint16]int{23001: 0, 23002: 1, 23003: 0, 23004: 0}, Probes: 3})
	// A slow probe completes after capacity was freed on both entries.
	d.paths["a"][0] = p
	if d.applyRelayLoad(1, DNSRelayLoad{requested: now.Add(-time.Second), Entries: map[uint16]int{23001: 1, 23002: 1}}) {
		t.Fatal("older sample marked the shared relay full again")
	}
	check("a", true)
	check("b", true)
	check("c", false)
	check("d", false)
	check("missing", false)
	a, b := d.paths["a"][0], d.paths["b"][0]
	if a.Active != 1 || b.Active != 1 || *a.EntryActive != 0 || *b.EntryActive != 1 || a.Probes != 3 || a.At != p.At || a.RTT != p.RTT || d.paths["a"][1].Active != 2 {
		t.Fatalf("unexpected recheck result %+v", d.paths)
	}
	if d.applyRelayLoad(1, DNSRelayLoad{requested: now.Add(time.Minute), Entries: map[uint16]int{23001: 2, 23002: 0}}) {
		t.Fatal("expired paths kept recheck alive")
	}
}

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/util"
)

func TestFleetPinnedTargets(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // no network traffic in tests
	servers := []LocalServer{{ID: 1, IP: "192.0.2.1"}, {ID: 2, IP: "192.0.2.22"}, {ID: 3, IP: "192.0.2.2"}}
	cfg := FleetConfig{Device: "en0", Targets: map[uint32]string{1: "192.0.2.1", 2: "192.0.2.2"}}
	rows := probeInventory(ctx, servers, cfg, []FleetProbe{{1, "192.0.2.99", []ProbePoint{{Status: "reply"}}}})
	if len(rows) != 1 || rows[0].ID != 1 || len(rows[0].Samples) > 0 {
		t.Fatal("probe scope or sample identity changed")
	}
	for _, p := range []ProbePoint{pingOnce(ctx, "utun1", "192.0.2.1"), pingOnce(ctx, "en0", "-bad"), pingOnce(ctx, "en0", "127.0.0.1")} {
		if p.Status != "error" {
			t.Fatal("local failure counted as packet loss")
		}
	}
	for _, sample := range []struct {
		text string
		want float64
	}{
		{"64 bytes from 192.0.2.1: icmp_seq=0 ttl=55 time=14.321 ms", 14.321},
		{"Reply from 192.0.2.1: bytes=32 time<1ms TTL=55", 1},
		{"来自 192.0.2.1 的回复: 字节=32 时间=23ms TTL=54", 23},
	} {
		ms, ok := parsePingLatency([]byte(sample.text))
		if !ok || ms != sample.want {
			t.Fatalf("unexpected ping latency for %q: got %v (%v), want %v", sample.text, ms, ok, sample.want)
		}
	}
}

func TestMacReceiver(t *testing.T) {
	d := &Desk{home: t.TempDir(), ctx: t.Context()}
	row := LocalServer{ID: 1, Provider: "Test", Name: "node", ServiceID: "id", IP: "192.0.2.1", Currency: "USD", Cycle: 30}
	if err := writeJSON(filepath.Join(d.home, "servers.json"), []LocalServer{row}); err != nil {
		t.Fatal(err)
	}
	r := &d.receiver
	d.loadReceiver()
	if r.server != nil || d.startReceiver("0.0.0.0") == nil || d.startReceiver("127.0.0.1") == nil {
		t.Fatal("unsafe listener")
	}
	key, cert, err := util.GenerateSelfSignedTLS("127.0.0.1", time.Now(), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { d.receive(r.server, w, req) }))
	r.cfg = receiverConfig{Address: "127.0.0.1", Key: key, Certificate: cert, Grants: map[uint32]grant{}}
	r.server = s.Config
	r.invites = map[uint32]invitation{}
	r.latest = map[uint32]AgentSample{}
	s.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	s.StartTLS()
	defer s.Close()
	addr := s.Listener.Addr().String()
	invite := func(peer string) string {
		t.Helper()
		r.Lock()
		defer r.Unlock()
		raw, e := d.invite(1, peer, addr)
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	ctx := t.Context()
	if _, err := agent.PairMonitor(ctx, invite("100.90.80.70")); err == nil {
		t.Fatal("wrong peer")
	}
	expired := invite("127.0.0.1")
	r.Lock()
	i := r.invites[1]
	i.until = time.Now().Add(-time.Second)
	r.invites[1] = i
	r.Unlock()
	if _, err := agent.PairMonitor(ctx, expired); err == nil {
		t.Fatal("expired code accepted")
	}
	code := invite("127.0.0.1")
	profile, err := agent.PairMonitor(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agent.PairMonitor(ctx, code); err == nil {
		t.Fatal("reused invitation")
	}
	if err := profile.Run(ctx, true); err != nil {
		t.Fatal(err)
	}
	state := r.snapshot()
	if v := state.Agents[1]; !state.Active || v.Seen == 0 || v.Reading.Memory.Total == 0 || v.Reading.Cores == 0 {
		t.Fatal("missing resources")
	}
	if state.Agents[1].System != nil || len(state.Agents[1].IPs) != 0 {
		t.Fatal("legacy report sent extended data")
	}
	profile.Extended = true
	if err := profile.Run(ctx, true); err != nil {
		t.Fatal(err)
	}
	state = r.snapshot()
	if v := state.Agents[1].System; v == nil || v.OS == "" || v.Arch == "" || v.Cores == nil {
		t.Fatal("missing extended report")
	}
	raw, _ := json.Marshal(state)
	saved, err := os.ReadFile(filepath.Join(d.home, "receiver.json"))
	if err != nil || bytes.Contains(saved, []byte(profile.Token)) || bytes.Contains(raw, []byte(profile.Token)) || bytes.Contains(raw, []byte("Key")) {
		t.Fatal("leaked credentials or missing private settings")
	}
	for _, data := range []string{`{"control":true}`, `{"cpu_percent":120,"cpu_cores":2,"memory":{"total":2000}}`, strings.Repeat(" ", 65537) + "{}"} {
		req, _ := http.NewRequestWithContext(ctx, "POST", s.URL+"/agent/v1/heartbeat", strings.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+profile.Token)
		res, e := s.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != 400 {
			t.Fatal("malformed heartbeat accepted")
		}
	}
	fresh := &Desk{home: d.home}
	fresh.loadReceiver()
	if fresh.receiver.server != nil || len(fresh.receiver.cfg.Grants) != 1 || fresh.receiver.snapshot().Agents[1].Seen != 0 {
		t.Fatal("receiver should resume paused without stale data")
	}
	next := row
	next.IP = "192.0.2.2"
	if _, err := d.ChangeLocalServer("edit", row, next); err != nil {
		t.Fatal(err)
	}
	if len(r.snapshot().Agents) != 0 || profile.Run(ctx, true) == nil {
		t.Fatal("old authorization survived an address change")
	}
}

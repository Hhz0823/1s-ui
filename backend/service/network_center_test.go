package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/gin-gonic/gin"
	psnet "github.com/shirou/gopsutil/v4/net"
)

func TestGuardPolicy(t *testing.T) {
	for _, policy := range []GuardPolicy{
		{WebRPS: -1}, {WebRPS: 10001}, {UDPPorts: []uint16{0}, PerSource: 1, Total: 2},
		{UDPPorts: []uint16{53}, PerSource: 200, Total: 10}, {UDPPorts: make([]uint16, 65), PerSource: 1, Total: 3},
	} {
		if policy.validate() == nil {
			t.Errorf("accepted invalid limits %+v", policy)
		}
	}
	p := GuardPolicy{UDPPorts: []uint16{8443, 443, 443}, PerSource: 500, Total: 3000}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	rules := guardRules(p)
	for _, fragment := range []string{"udp dport { 443, 8443 }", "ip saddr limit rate over 500/second", "ip6 saddr limit rate over 500/second", "limit rate over 3000/second", "ct direction reply return", "policy accept"} {
		if !strings.Contains(rules, fragment) {
			t.Errorf("missing %s", fragment)
		}
	}
	if strings.Contains(rules, "flush ruleset") || strings.Contains(rules, "tcp dport") || strings.Contains(guardRules(GuardPolicy{}), "hook input") {
		t.Fatal("unscoped firewall change")
	}
	if !validAgentRPCMethod(agent.RPCMethodNetworkGuard) || !agentRPCMutatesConfig(agent.RPCMethodNetworkGuard) || agentRPCMonitoring(agent.RPCMethodNetworkGuard) || agentRPCMonitoring(agent.RPCMethodProxyInventory) {
		t.Fatal("incorrect control permissions")
	}
}

func TestGuardHTTP(t *testing.T) {
	old := webGuard.Swap(newRequestGuard(2))
	defer webGuard.Store(old)
	router := gin.New()
	router.Use(GuardHTTP)
	router.GET("/", func(c *gin.Context) { c.Status(204) })
	request := func(peer, forward string) int {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = peer
		r.Header.Set("CF-Connecting-IP", forward)
		r.Header.Set("X-Forwarded-For", forward)
		router.ServeHTTP(rec, r)
		return rec.Code
	}
	now := time.Now()
	ip := netip.MustParseAddr("192.0.2.1")
	g := webGuard.Load()
	for range 60 {
		if !g.allow(ip, now) {
			t.Fatal("lost burst")
		}
	}
	if request("192.0.2.1:123", "198.51.100.3") != 429 || request("192.0.2.2:123", "192.0.2.1") != 204 {
		t.Fatal("untrusted forwarding or cross-client limit")
	}
	if request("104.16.1.10:123", "192.0.2.1") != 429 || !g.allow(ip, now.Add(time.Second)) {
		t.Fatal("trusted edge or refill failed")
	}
}

func TestLocalBeaconBoundaries(t *testing.T) {
	subnet := &net.IPNet{IP: net.ParseIP("192.168.20.8"), Mask: net.CIDRMask(24, 32)}
	if parseBeacon(announcement+"2095", net.ParseIP("192.168.20.7"), subnet) != "192.168.20.7:2095" {
		t.Fatal("failed to parse an announcement")
	}
	for _, addr := range []string{"192.168.21.2", "8.8.8.8", "192.168.20.8", "127.0.0.1"} {
		if parseBeacon(announcement+"443", net.ParseIP(addr), subnet) != "" {
			t.Fatal("accepted non-peer", addr)
		}
	}
	for _, message := range []string{"other", "1S-UI/2 80", announcement + "65536", announcement + "0", announcement + "http://localhost"} {
		if parseBeacon(message, net.ParseIP("192.168.20.7"), subnet) != "" {
			t.Fatal("accepted invalid announcement")
		}
	}
	edgeMu.Lock()
	prev := edgeState
	edgeState = EdgeState{Peers: []LANPeer{{"expired", time.Now().Unix() - 40}}}
	edgeMu.Unlock()
	defer func() { edgeMu.Lock(); edgeState = prev; edgeMu.Unlock() }()
	for range 2 {
		recordPeer(context.Background(), "192.168.20.7:2095")
	}
	if len(ReadEdges().Peers) != 1 {
		t.Fatal("peers not deduplicated or expired")
	}
}

func TestOwnedProxyInventory(t *testing.T) {
	settings := []model.Inbound{
		{Type: "mixed", Tag: "test", Options: json.RawMessage(`{"listen":"127.0.0.1","listen_port":10001,"password":"never-export"}`)},
		{Type: "socks", Tag: "idle", Options: json.RawMessage(`{"listen_port":10002}`)},
		{Type: "vless", Tag: "not-SOCKS", Options: json.RawMessage(`{"listen_port":10003}`)},
	}
	var sockets []psnet.ConnectionStat
	for i := 1; i <= 5; i++ {
		sockets = append(sockets, psnet.ConnectionStat{Status: "LISTEN", Laddr: psnet.Addr{IP: "127.0.0.1", Port: uint32(10000 + i)}, Pid: int32(i)})
	}
	rows := inventoryRows(settings, sockets, func(pid int32) string { return []string{"", "sui", "sshd", "xray", "microsocks", "postgres"}[pid] })
	if len(rows) != 3 || rows[0].Evidence != "listening" || rows[1].Evidence != "configured" || rows[2].Evidence != "possible" || rows[2].Port != 10004 {
		t.Fatalf("unexpected listeners %+v", rows)
	}
	raw, _ := json.Marshal(rows)
	if strings.Contains(string(raw), "never-export") {
		t.Fatal("inventory leaked credentials")
	}
}

func TestCFSelectionAndFallback(t *testing.T) {
	ms := time.Millisecond
	selected, elapsed := bestEdge([]string{"one success", "stable", "outlier"}, [][]time.Duration{{ms}, {30 * ms, 27 * ms, 210 * ms}, {140 * ms, 2 * ms, 131 * ms}})
	if selected != "stable" || elapsed != 30 {
		t.Fatalf("wrong CDN choice: %s %d", selected, elapsed)
	}
	ip := net.ParseIP("104.16.2.3")
	if len(eligibleAddresses([]net.IP{ip, ip, net.ParseIP("2606:4700::1")})) != 1 || len(eligibleAddresses([]net.IP{ip, net.ParseIP("10.1.1.1")})) != 0 {
		t.Fatal("invalid candidate filter")
	}
	const domain = "cdn.example.org"
	const key = domain + ":443"
	r := EdgeResult{Target: key, IP: ip.String(), At: time.Now().Unix()}
	edgeMu.Lock()
	prev := edgeState
	edgeState = EdgeState{Results: []EdgeResult{r}}
	edgeMu.Unlock()
	defer func() { edgeMu.Lock(); edgeState = prev; edgeMu.Unlock() }()
	raw := "vless://user@" + key + "?security=tls&type=ws&path=%2Fapp#node"
	link, err := url.Parse(CFShareLink(raw))
	if err != nil || link.Hostname() != ip.String() || link.Query().Get("host") != domain || link.Query().Get("sni") != domain || link.Query().Get("path") != "/app" || link.Fragment != "node" {
		t.Fatal("invalid edge link", link, err)
	}
	for _, other := range []string{strings.Replace(raw, "tls", "reality", 1), strings.Replace(raw, "443", "8443", 1), strings.Replace(raw, "ws", "tcp", 1), strings.Replace(raw, "path", "sni", 1)} {
		if CFShareLink(other) != other {
			t.Fatal("changed non-matching link")
		}
	}
	vmess := "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"net":"ws","tls":"tls","add":"cdn.example.org","port":"443"}`))
	encoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(CFShareLink(vmess), "vmess://"))
	if err != nil || !strings.Contains(string(encoded), ip.String()) || !strings.Contains(string(encoded), `"sni":"cdn.example.org"`) {
		t.Fatal("VMess did not preserve SNI")
	}
	extra := `{"downloadSettings":{"address":"cdn.example.org","port":443,"security":"tls","tlsSettings":{"serverName":"cdn.example.org"},"xhttpSettings":{"host":"cdn.example.org"}}}`
	split := "vless://user@origin.example.org:2083?security=reality&type=xhttp&extra=" + url.QueryEscape(extra)
	download, _ := url.Parse(CFShareLink(split))
	if download.Hostname() != "origin.example.org" || !strings.Contains(download.Query().Get("extra"), `"address":"104.16.2.3"`) {
		t.Fatal("split changed the upload or missed the download")
	}
	out := map[string]any{"server": domain, "server_port": 443, "type": "vless", "tls": map[string]any{"enabled": true}, "transport": map[string]any{"type": "ws"}}
	CFOutbound(out)
	if out["server"] != ip.String() || out["tls"].(map[string]any)["server_name"] != domain || out["transport"].(map[string]any)["headers"].(map[string]any)["Host"] != domain {
		t.Fatal("bad JSON output", out)
	}
	edgeMu.Lock()
	edgeState.Results[0].At -= 301
	edgeMu.Unlock()
	if CFShareLink(raw) != raw {
		t.Fatal("expired selection was used")
	}
}

func TestEdgeProbeQuorum(t *testing.T) {
	a, b := "104.16.2.3", "104.16.2.4"
	cn, colo := edgeLocation([]byte("ip=192.0.2.1\nloc=CN\ncolo=HKG\n"))
	if !cn || colo != "HKG" {
		t.Fatal("mainland exit and edge datacenter are separate")
	}
	if cn, colo = edgeLocation([]byte("loc=HK\ncolo=CN<script>\n")); cn || colo != "" {
		t.Fatal("untrusted trace accepted")
	}
	if !validAgentRPCMethod(agent.RPCMethodEdgeProbe) || agentRPCMonitoring(agent.RPCMethodEdgeProbe) || agentRPCMutatesConfig(agent.RPCMethodEdgeProbe) {
		t.Fatal("probe permission")
	}
	votes := []EdgeProbe{
		{State: "ok", Samples: []EdgeSample{{IP: a, Hits: 2, Millis: 50}, {IP: b, Hits: 3, Millis: 70}}},
		{State: "ok", Samples: []EdgeSample{{IP: a, Hits: 3, Millis: 120}, {IP: b, Hits: 3, Millis: 80}}},
		{State: "offline"},
	}
	if ip, ms := rankEdges([]string{a, b}, votes); ip != b || ms != 80 {
		t.Fatal(ip, ms)
	}
	votes[2] = EdgeProbe{State: "ok", Samples: []EdgeSample{{IP: a, Hits: 2, Millis: 90}}}
	if ip, ms := rankEdges([]string{a, b}, votes); ip != a || ms != 90 {
		t.Fatal(ip, ms)
	}
	votes[2].State = "not_cn"
	votes[0].Samples[0].Hits = 1
	if ip, _ := rankEdges([]string{a}, votes); ip != "" {
		t.Fatal("no majority, outside DNS or no mainland proof")
	}
	votes[0].Samples[1].IP = "127.0.0.1"
	if validatedProbe(1, votes[0]).State != "failed" {
		t.Fatal("non-CF address")
	}
	votes[0].Samples[1].IP = a
	if validatedProbe(1, votes[0]).State != "failed" {
		t.Fatal("duplicate votes")
	}
	for _, target := range []string{"127.0.0.1:443", "https://bad:443", "host.test:1234", "test.test:0443"} {
		if p, err := ProbeCloudflare(context.Background(), EdgeProbeRequest{target}); err != nil || p.State != "dns" {
			t.Fatal("accepted illegal probe")
		}
	}
	changed := false
	edgeLink("trojan://user@cdn.example.org:8443?security=tls&type=grpc", func(string) string { changed = true; return a })
	if changed {
		t.Fatal("eligible gRPC on port other than 443")
	}
}

func TestNetworkPolicyStorage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "net.db")); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	defer func() { webGuard.Store(nil); guardState = GuardState{} }()
	StartNetworkCenter(ctx)
	client := model.Client{Name: "cdn-test", Links: json.RawMessage(`[{"type":"local","uri":"vless://id@cdn.example.com:443?type=ws&security=tls"},{"type":"external","uri":"vless://id@other.example.com:443?type=ws&security=tls"}]`)}
	if err := database.GetDB().Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	if hosts, err := CDNTargets(); err != nil || len(hosts) != 1 || hosts[0] != "cdn.example.com:443" {
		t.Fatal(hosts, err)
	}
	if err := SaveEdges(EdgeOptions{Targets: []string{"arbitrary.example.com:443"}}); err == nil {
		t.Fatal("accepted a target not present in the panel")
	}
	for _, probes := range [][]uint{nil, {1, 2, 3, 4}, {99}} {
		if SaveEdges(EdgeOptions{Targets: []string{"cdn.example.com:443"}, Mainland: true, Probes: probes}) == nil {
			t.Fatal("accepted unusable mainland probes")
		}
	}
	req := GuardRequest{Action: "apply", Policy: GuardPolicy{WebRPS: 30}}
	result, err := LocalGuard(req)
	if err != nil || result.Revision != 1 {
		t.Fatal(result, err)
	}
	if _, err := LocalGuard(req); err == nil {
		t.Fatal("accepted stale revision")
	}
	var persisted GuardState
	if err = readNetworkSetting(networkGuardKey, &persisted); err != nil || persisted.Policy.WebRPS != 30 {
		t.Fatal("did not persist protection")
	}
	settings, err := (&SettingService{}).GetAllSetting()
	if err != nil || (*settings)[networkGuardKey] != "" {
		t.Fatal("leaked dedicated setting")
	}
}

package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestTopologyPreservesRouteScope(t *testing.T) {
	a, b := "one.example.org", "two.example.org"
	x, y := sdwanChoice{ID: 5, Tag: "X"}, sdwanChoice{ID: 6, Tag: "Y"}
	d := DNSState{Listening: true, SampledAt: 100, Config: DNSConfig{Enabled: true, Limit: 2, Routes: []DNSRoute{
		{Domain: a, Port: 30001, Relays: []uint{1, 2}, Landing: 5, Salt: "secret-salt"},
		{Domain: b, Port: 30002, Relays: []uint{1, 2}, Landing: 6}}},
		Answers: map[string][]uint{a: {1}, b: {2}}, Paths: map[string][]DNSPath{
			a: {{Node: 1, RTT: 55, IP: "192.0.2.1", At: 100}, {Node: 2, RTT: 5, IP: "192.0.2.2", Active: 2, At: 99}},
			b: {{Node: 1, RTT: 15, IP: "192.0.2.1", At: 40}, {Node: 2, RTT: 25, IP: "2001:db8::2", At: 99}},
		}}
	state := SdwanState{DomainDNS: &d, LandingExits: []sdwanChoice{x, y}}
	g := newTopology()
	g.sdwan(&state)
	if len(g.Paths) != 4 || len(g.Edges) != 8 {
		t.Fatalf("paths %+v", g.Paths)
	}
	for i, want := range []string{"selected", "full", "stale", "selected"} {
		p := g.Paths[i]
		if p.State != want || p.Nodes[2] != []string{"exit:5", "exit:6"}[i/2] || g.Edges[2*i].Path != p.ID || g.Edges[2*i+1].Path != p.ID {
			t.Fatalf("wrong path %+v", p)
		}
	}
	if g.Paths[3].Family != "AAAA" {
		t.Fatal("missing IPv6 selection")
	}
	d.Paths[a][0].Error = "offline"
	delete(d.Answers, a)
	fresh := newTopology()
	fresh.sdwan(&state)
	if fresh.Paths[0].State != "failed" || fresh.Paths[1].State != "full" || fresh.Paths[3].State != "selected" {
		t.Fatal("no answer must preserve candidates and isolate failures")
	}
	raw, _ := json.Marshal(g)
	if strings.Contains(string(raw), "secret-salt") {
		t.Fatal("DNS salt leaked")
	}
}
func TestTopologyOnePhysicalRelay(t *testing.T) {
	r1, r2 := uint16(30), uint16(10)
	g := newTopology()
	g.sdwan(&SdwanState{Settings: SdwanSettings{Enabled: true, RelayLimit: 2, Landings: []SdwanLanding{{1, 5}}},
		Members: []SdwanMemberView{{NodeID: 7, Online: true}},
		LandingPaths: map[uint][]core.RelayPathStatus{5: {
			{RelayCandidate: core.RelayCandidate{Relay: 7}, RTT: &r1, Active: 1},
			{RelayCandidate: core.RelayCandidate{Relay: 7}, RTT: &r2, Active: 1},
		}}})
	if len(g.Paths) != 1 || g.Paths[0].RTT != 10 || *g.Paths[0].Active != 1 || g.Paths[0].State != "available" {
		t.Fatalf("double counted %+v", g.Paths)
	}
}
func TestTopologyOverlayAndProfileIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "topology.db")); err != nil {
		t.Fatal(err)
	}
	items, _ := json.Marshal([]model.RelayItem{
		{InboundID: 2, Protocol: "vless", ListenPort: 30000, UpstreamServer: "192.0.2.3", UpstreamPort: 1080, Password: "secret", UUID: "secret", Export: "secret", UpstreamUsername: "secret"},
		{InboundID: 3, Protocol: "vless", ListenPort: 30001, UpstreamServer: "192.0.2.3", UpstreamPort: 1080},
	})
	if err := database.GetDB().Create(&model.RelayPool{Name: "demo", Items: items}).Error; err != nil {
		t.Fatal(err)
	}
	s := SdwanService{}
	g, err := s.Topology()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(g)
	if len(g.Paths) != 2 || len(g.Nodes) != 5 || strings.Contains(string(raw), "secret") {
		t.Fatalf("unexpected projection %s", raw)
	}
	settings := SettingService{}
	o := *g.Overlay
	o.Items = []TopologyAnnotation{{ID: g.Edges[0].ID, Level: "weak", Hidden: true, Note: "test note"}, {ID: "manual:local→external:cache", From: "local", To: "external:cache", Level: "strong"}}
	if _, err = settings.SaveTopologyOverlay(o); err != nil {
		t.Fatal(err)
	}
	if _, err = settings.SaveTopologyOverlay(o); err == nil {
		t.Fatal("stale overlay accepted")
	}
	g, err = s.Topology()
	if err != nil || g.Overlay.Revision != 1 || len(g.Overlay.Items) != 2 || !g.Overlay.Items[0].Hidden || g.Overlay.Items[0].Note != "test note" {
		t.Fatalf("overlay not persisted %v", err)
	}
	o = *g.Overlay
	o.Items[1].To = "local"
	if _, err = settings.SaveTopologyOverlay(o); err == nil {
		t.Fatal("self loop accepted")
	}
	all, err := settings.GetAllSetting()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := (*all)[topologyKey+o.Profile]; ok {
		t.Fatal("annotation leaked to general settings")
	}
	if err = settings.saveSetting(controllerModeKey, ControllerProfileMonitor); err != nil {
		t.Fatal(err)
	}
	s.listNodes = func() ([]AgentNodeView, error) {
		return []AgentNodeView{{Id: 1, Name: "node", Online: true, Managed: true, AgentNodeMeta: AgentNodeMeta{Region: "JP", Group: "Tokyo", Remark: "private note"}, PublicHost: "192.0.2.42"}}, nil
	}
	g, err = s.Topology()
	if err != nil || len(g.Paths) != 1 || g.Paths[0].Kind != "control" || g.Nodes[agentID(1)].Managed || len(g.Overlay.Items) > 0 {
		t.Fatalf("monitor projection %+v %v", g, err)
	}
	raw, _ = json.Marshal(g)
	if n := g.Nodes[agentID(1)]; n.Region != "JP" || n.Group != "Tokyo" || strings.Contains(string(raw), "192.0.2.42") || strings.Contains(string(raw), "private note") {
		t.Fatal("topology must share location without exposing an agent address or private note")
	}
	if _, err = s.RemoteTopology(1, "test"); err == nil {
		t.Fatal("monitor read remote config")
	}
	if err = settings.saveSetting(controllerModeKey, ControllerProfileFull); err != nil {
		t.Fatal(err)
	}
	s.getNode = func(id uint) (*AgentNodeView, error) {
		n := &AgentNodeView{Id: id, Online: true, Managed: true}
		n.Report.Panel.Capabilities = []string{agent.CapabilityTopology}
		return n, nil
	}
	s.rpc = func(id uint, method string, _ any, _ string) (*agent.RPCResponse, error) {
		if method != agent.RPCMethodRelayTopology {
			t.Fatal(method)
		}
		rows, err := s.config.RelayTopology()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(rows)
		if strings.Contains(string(raw), "secret") {
			t.Fatal("credential in remote projection")
		}
		return &agent.RPCResponse{OK: true, Payload: raw}, nil
	}
	remote, err := s.RemoteTopology(7, "test")
	if err != nil || len(remote.Paths) != 2 || remote.Paths[0].Nodes[1] != "server:7" || !strings.HasPrefix(remote.Paths[0].ID, "pool:server:7:") {
		t.Fatalf("wrong remote scope %+v %v", remote, err)
	}
}

func TestTopologyRelaySessionsMatchBothTags(t *testing.T) {
	items, err := json.Marshal([]model.RelayItem{
		{InboundID: 7, InboundTag: "A", OutboundTag: "X", UpstreamServer: "192.0.2.21", UpstreamPort: 1080},
		{InboundID: 8, InboundTag: "B", OutboundTag: "Y", UpstreamServer: "192.0.2.22", UpstreamPort: 1080},
	})
	if err != nil {
		t.Fatal(err)
	}
	pools := []model.RelayPool{{Id: 1, Items: items, CoreType: model.CoreTypeSingBox}, {Id: 2, Items: items, CoreType: model.CoreTypeXray}}
	rows, err := relayBindings(pools, map[core.RouteTags]int{
		{Inbound: "A", Outbound: "X"}: 2, {Inbound: "A", Outbound: "Y"}: 8,
	})
	if err != nil || len(rows) != 4 || rows[0].Active == nil || *rows[0].Active != 2 || rows[1].Active == nil || *rows[1].Active != 0 || rows[2].Active != nil {
		t.Fatalf("unexpected route counts: %+v %v", rows, err)
	}
}

func TestTopologySocksRouteLatency(t *testing.T) {
	ins := []model.Inbound{}
	for i, tag := range []string{"hy2", "pooled", "split", "direct", "v4"} {
		ins = append(ins, model.Inbound{Id: uint(i + 1), Tag: tag, Type: "hysteria2", Options: json.RawMessage(`{"listen_port":25001}`)})
	}
	socks := []model.Outbound{
		{Tag: "mx", Options: json.RawMessage(`{"server":"192.0.2.7","server_port":1080,"version":"5","password":"secret"}`)},
		{Tag: "old", Options: json.RawMessage(`{"server":"192.0.2.9","server_port":1080,"version":"4"}`)},
	}
	rules := []map[string]any{
		{"inbound": "split", "outbound": "mx", "network": "tcp"},
		{"inbound": "direct", "outbound": "direct"},
		{"inbound": "v4", "outbound": "old"},
		{"inbound": []any{"hy2", "pooled", "split", "direct"}, "outbound": "mx", "action": "route"},
	}
	rows := appendSocksRoutes([]RelayBinding{{Pool: 7, Inbound: 2}}, rules, ins, socks, map[core.RouteTags]int{{Inbound: "hy2", Outbound: "mx"}: 3})
	if len(rows) != 2 || rows[1].Inbound != 1 || rows[1].Exit != "192.0.2.7:1080" || rows[1].Active == nil || *rows[1].Active != 3 {
		t.Fatalf("unexpected routes %+v", rows)
	}
	rows[0].ConnectMS = new(int64)
	rows[1].ConnectMS = new(int64(46))
	g := newTopology()
	g.relays(agentID(3), rows)
	raw, _ := json.Marshal(g)
	p := g.Paths[1]
	if strings.Contains(string(raw), "secret") || g.Paths[0].State != "failed" || p.State != "configured" || p.ConnectMS == nil || *p.ConnectMS != 46 || p.RTT != 0 || p.At == 0 {
		t.Fatal("TCP timing must be scoped to the matching relay exit, separate from end-to-end latency")
	}
}

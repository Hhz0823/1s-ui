package service

import (
	"encoding/json"
	"net"
	"testing"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

// Regression expectations for an isolated controller. Never loads a server database.
func auditPanel(t *testing.T) (*LocalControlService, *SdwanService, SdwanSettings) {
	t.Helper()
	control := setupQuickAddTest(t)
	if _, err := (&SettingService{}).SetControllerMode(true); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	for _, row := range []any{
		&model.Inbound{Id: 4, Tag: "legacy", Type: "socks", CoreType: "sing-box", Options: json.RawMessage(`{"listen":"127.0.0.1","listen_port":30000}`)},
		&model.Inbound{Id: 5, Tag: "fixed", Type: "vless", CoreType: "sing-box", Options: json.RawMessage(`{"listen":"127.0.0.1","listen_port":31003}`)},
		&model.Outbound{Id: 4, Tag: "exit", Type: "socks", Options: json.RawMessage(`{"server":"192.0.2.11","server_port":1080,"version":"5"}`)},
	} {
		if e := db.Create(row).Error; e != nil {
			t.Fatal(e)
		}
	}
	items := []model.RelayItem{{InboundID: 4, InboundTag: "legacy", OutboundTag: "exit", Protocol: "socks", ListenPort: 30000}}
	raw, _ := json.Marshal(items)
	if e := db.Create(&model.RelayPool{Id: 1, Name: "legacy-pool", Count: 1, Items: raw}).Error; e != nil {
		t.Fatal(e)
	}
	if e := updateRelayRouteRules(db, items, false, false); e != nil {
		t.Fatal(e)
	}
	s := defaultSdwanSettings()
	s.Enabled = true
	if core.NaiveOutboundSupported && sdwanHysteria2Supported {
		s.Mode = SdwanModeSplit
	}
	s.Landings = []SdwanLanding{{5, 4}}
	if e := storeSdwanSettings(db, s); e != nil {
		t.Fatal(e)
	}
	if e := checkLandingIDs(db, s); e != nil {
		t.Fatal(e)
	}
	return control, &SdwanService{restartCore: func() error { return nil }, listNodes: func() ([]AgentNodeView, error) { return nil, nil }}, s
}
func TestAuditPoolDelete(t *testing.T) {
	c, _, _ := auditPanel(t)
	db := database.GetDB()
	if _, e := c.ConfigService.Save("outbounds", "del", json.RawMessage(`"exit"`), "", "tester", "localhost"); e == nil {
		t.Fatal("reference protection missing on regular exit deletion")
	}
	uplinks, err := c.ProvisionSdwanUplink(SdwanProvisionRequest{PublicHost: "127.0.0.1", Protocols: localSdwanProtocols(), Actor: "controller"})
	if err != nil {
		t.Fatal(err)
	}
	if e := saveSdwanMemberUplinks(1, *uplinks); e != nil {
		t.Fatal(e)
	}
	readFixedRule := func() string {
		config, e := c.ConfigService.GetConfig("")
		if e != nil {
			t.Fatal(e)
		}
		var snap struct {
			Route struct {
				Rules []struct {
					Inbound          []string
					Action, Outbound string
				}
			}
		}
		if e = json.Unmarshal(*config, &snap); e != nil {
			t.Fatal(e)
		}
		for _, r := range snap.Route.Rules {
			if len(r.Inbound) == 1 && r.Inbound[0] == "fixed" && r.Action != "sniff" {
				return r.Action + " " + r.Outbound
			}
		}
		return "missing"
	}
	before := readFixedRule()
	if before != "route sdwan-landing-4" {
		t.Fatalf("unexpected initial route %q", before)
	}
	if e := c.ConfigService.DeleteRelay(1, "tester"); e != nil {
		t.Log("pool protected", e)
		return
	}
	state, e := loadSdwanSettings(db)
	if e != nil {
		t.Fatal(e)
	}
	if e = checkLandingIDs(db, state); e != nil {
		var count int64
		db.Model(&model.Outbound{}).Where("id=4").Count(&count)
		t.Errorf("deleting legacy pool removed shared exit: remaining=%d, bindings=%v, before=%q, after=%q", count, state.Landings, before, readFixedRule())
	}
}
func TestAuditEntryDelete(t *testing.T) {
	c, w, _ := auditPanel(t)
	if _, e := c.ConfigService.Save("inbounds", "del", json.RawMessage(`"fixed"`), "", "tester", "localhost"); e != nil {
		t.Log("entry protected", e)
		return
	}
	s, e := loadSdwanSettings(database.GetDB())
	if e != nil {
		t.Fatal(e)
	}
	s.Interval = 90
	if _, e = w.SaveSdwanSettings(s, "tester"); e != nil {
		t.Errorf("stale binding %v prevents changing interval: %v", s.Landings, e)
	}
}
func TestAuditConcurrentSettings(t *testing.T) {
	_, w, first := auditPanel(t)
	old := first
	first.RelayLimit = 73
	if _, e := w.SaveSdwanSettings(first, "tester"); e != nil {
		t.Fatal(e)
	}
	old.Interval = 35
	if _, e := w.SaveSdwanSettings(old, "tester"); e != nil {
		t.Log("stale edit blocked", e)
		return
	}
	saved, e := loadSdwanSettings(database.GetDB())
	if e != nil {
		t.Fatal(e)
	}
	if saved.RelayLimit != 73 {
		t.Errorf("second stale settings write changed capacity from 73 to %d, interval=%d", saved.RelayLimit, saved.Interval)
	}
}
func TestAuditOptimizer(t *testing.T) {
	for _, failed := range []string{"naive", "hysteria2"} {
		t.Run(failed, func(t *testing.T) {
			_, w, s := auditPanel(t)
			s.Mode = SdwanModeSplit // Exercise the optimizer with a simulated split-mode report on every build.
			protos := []string{"reality", "hysteria2", "naive"}
			node := SdwanNodeReport{NodeID: 1, Name: "R1", Online: true, Supported: true, Desired: protos}
			paths := []SdwanPath{}
			for _, p := range protos {
				paths = append(paths, SdwanPath{Protocol: p})
				node.Paths = append(node.Paths, SdwanPathReport{Protocol: p, Tag: sdwanPathTag(1, p), Measured: true, Samples: 5, Latency: 80, Reachable: p != failed})
			}
			db := database.GetDB()
			if e := db.Create(&model.SdwanMember{NodeId: 1, Paths: sdwanTestPaths(t, paths...)}).Error; e != nil {
				t.Fatal(e)
			}
			r := &SdwanReport{CoreRunning: true, Nodes: []SdwanNodeReport{node}}
			analyzeSdwanReport(r, s)
			if hasSdwanAdvice(r, "routing_disabled", 0) {
				t.Errorf("routing_disabled with an enabled fixed exit")
			}
			w.repairSdwanLocked(&sdwanJobRun{job: &SdwanJob{}}, r)
			var row model.SdwanMember
			if e := db.Where("node_id=1").First(&row).Error; e != nil {
				t.Fatal(e)
			}
			for _, p := range memberPaths(row) {
				if p.Protocol == failed && p.Disabled {
					t.Errorf("optimizer disabled last %s path after probe failure", failed)
				}
			}
		})
	}
}
func TestAuditTopology(t *testing.T) {
	r := uint16(20)
	g := newTopology()
	g.sdwan(&SdwanState{Settings: SdwanSettings{Enabled: true, Mode: SdwanModeSplit, RelayLimit: 100, Landings: []SdwanLanding{{5, 4}}}, Members: []SdwanMemberView{{NodeID: 1, Online: true}}, LandingPaths: map[uint][]core.RelayPathStatus{4: {
		{RelayCandidate: core.RelayCandidate{Relay: 1, Network: "udp"}, RTT: &r},
		{RelayCandidate: core.RelayCandidate{Relay: 1, Network: "tcp"}},
	}}})
	if len(g.Paths) != 1 {
		t.Fatal("missing test binding")
	}
	if g.Paths[0].State == "available" {
		t.Errorf("topology available at %dms despite missing Naive and no UDP/QUIC samples", g.Paths[0].RTT)
	}
}

func TestAuditCorePort(t *testing.T) {
	t.Setenv("SUI_XRAY_PATH", requireXrayBinary(t))
	t.Setenv("SUI_XRAY_CONFIG", t.TempDir()+"/xray.json")
	t.Setenv("SUI_XRAY_ON_DEMAND", "false")
	t.Setenv("SUI_DISABLE_XRAY", "false")
	c := setupQuickAddTest(t)
	port := freeTCPPort(t)
	local := func(tag, engine string) json.RawMessage {
		j, _ := json.Marshal(map[string]any{"core_type": engine, "tag": tag, "type": "socks", "listen": "127.0.0.1", "listen_port": port, "tls_id": 0, "addrs": []any{}, "out_json": map[string]any{}})
		return j
	}
	if _, e := c.ConfigService.Save("inbounds", "new", local("first", "sing-box"), "", "tester", "127.0.0.1"); e != nil {
		t.Fatal(e)
	}
	raw, e := c.ConfigService.GetConfig(`{"log":{"disabled":true},"dns":{},"route":{}}`)
	if e != nil {
		t.Fatal(e)
	}
	if e = corePtr.Start(*raw); e != nil {
		t.Fatal(e)
	}
	defer corePtr.Stop()
	if e = c.ConfigService.StartXrayCoreIfNeeded(); e != nil {
		t.Fatal(e)
	}
	defer xrayPtr.Stop()
	if !corePtr.IsRunning() || !xrayPtr.IsRunning() {
		t.Fatal("precondition: run both cores")
	}
	_, e = c.ConfigService.Save("inbounds", "new", local("second", "xray"), "", "tester", "127.0.0.1")
	var count int64
	database.GetDB().Model(&model.Inbound{}).Where("tag=?", "second").Count(&count)
	t.Logf("save: %v", e)
	if count != 0 || !xrayPtr.IsRunning() || !corePtr.IsRunning() {
		t.Errorf("conflicting inbound persisted=%d, sing-box=%v, Xray=%v", count, corePtr.IsRunning(), xrayPtr.IsRunning())
	}
}

func TestAuditExternalPortRollback(t *testing.T) {
	t.Setenv("SUI_XRAY_PATH", requireXrayBinary(t))
	t.Setenv("SUI_XRAY_CONFIG", t.TempDir()+"/xray.json")
	t.Setenv("SUI_XRAY_ON_DEMAND", "false")
	t.Setenv("SUI_DISABLE_XRAY", "false")
	c := setupQuickAddTest(t)
	if err := c.ConfigService.StartXrayCoreIfNeeded(); err != nil {
		t.Fatal(err)
	}
	defer xrayPtr.Stop()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	raw, _ := json.Marshal(map[string]any{"core_type": "xray", "tag": "external", "type": "socks", "listen": "127.0.0.1", "listen_port": listener.Addr().(*net.TCPAddr).Port, "addrs": []any{}, "out_json": map[string]any{}})
	_, err = c.ConfigService.Save("inbounds", "new", raw, "", "tester", "localhost")
	var count int64
	database.GetDB().Model(&model.Inbound{}).Where("tag=?", "external").Count(&count)
	if err == nil || count != 0 || !xrayPtr.IsRunning() {
		t.Fatalf("conflict left saved=%d running=%v err=%v", count, xrayPtr.IsRunning(), err)
	}
}

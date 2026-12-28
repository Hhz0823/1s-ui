package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestLandingReport(t *testing.T) {
	s := setupQuickAddTest(t)
	db := database.GetDB()
	save := func(x any) {
		t.Helper()
		if err := db.Create(x).Error; err != nil {
			t.Fatal(err)
		}
	}
	save(&model.Inbound{Tag: "in-a", CoreType: "sing-box", Type: "mixed"})
	save(&model.Inbound{Tag: "in-b", CoreType: "xray", Type: "vless"})
	socks := model.Outbound{Type: "socks", Tag: "private-label", Options: json.RawMessage(`{"server":"1.0.0.1","server_port":1080,"password":"secret","username":"user"}`)}
	save(&socks)
	save(&model.Outbound{Type: "vless", Tag: "via", Options: json.RawMessage(`{"server":"edge.example","server_port":443,"uuid":"secret"}`)})
	save(&model.Outbound{Type: "tuic", Tag: "spare", Options: json.RawMessage(`{"server":"edge.example","server_port":443}`)})
	save(&model.Outbound{Type: "selector", Tag: "pool", Options: json.RawMessage(`{"outbounds":["via","private-label"]}`)})
	save(&model.Outbound{Type: "http", Tag: "ignored", Options: json.RawMessage(`{"server":"example.com","server_port":80}`)})
	if err := s.SettingService.SaveConfig(db, json.RawMessage(`{"route":{"rules":[
 {"inbound":"missing","outbound":"ignored"},
 {"inbound":"in-a","domain_suffix":["test"],"outbound":"pool"},
 {"inbound":"in-a","action":"route","outbound":"private-label"},
 {"action":"route","outbound":"ignored"}],"final":"spare"}}`)); err != nil {
		t.Fatal(err)
	}
	save(&model.Setting{Key: xrayRoutesKey, Value: `[{"inbound":["in-b"],"action":"route","outbound":"private-label"},{"inbound":["in-b"],"action":"route","outbound":"ignored"}]`})
	result, err := readLandings(db, map[string]int{"private-label": 2, "via": 3, "pool": 10}, map[string]int{fmt.Sprintf("panel-exit-%d", socks.Id): 5})
	if err != nil || len(result.Exits) != 2 {
		t.Fatalf("snapshot %+v %v", result, err)
	}
	a, b := result.Exits[0], result.Exits[1]
	if a.ID != socks.Id || a.Protocol != "socks5" || a.Group || a.Engine != "both" || a.Active != 7 || !b.Group || b.Region != "" || b.Active != 3 {
		t.Fatalf("bindings %+v", result)
	}
	report := s.Capabilities()
	if report.Landings == nil || len(report.Landings.Exits) != 2 {
		t.Fatal("no passive snapshot")
	}
	wire, _ := json.Marshal(report.Landings)
	for _, secret := range []string{"private-label", "user", "secret", "1.0.0.1", "1080", "edge.example"} {
		if strings.Contains(string(wire), secret) {
			t.Fatal("sensitive data in report")
		}
	}
	srv := AgentService{capacityProvider: func() (int, uint64) { return MinClusterCPUCores, MinClusterMemBytes }}
	en, e := srv.Create("sample")
	if e != nil {
		t.Fatal(e)
	}
	report.Landings = result
	push := func() {
		t.Helper()
		if _, err := srv.Heartbeat(en.Token, "127.0.0.1", agent.Report{Panel: report}); err != nil {
			t.Fatal(err)
		}
	}
	push()
	patch := LandingNote{ID: b.ID, Protocol: b.Protocol, Region: "jp", Name: "Tokyo"}
	view, err := srv.Update(en.Node.Id, AgentUpdate{Landing: &patch})
	if err != nil || view.LandingNotes[b.ID].Region != "JP" || view.Name != "sample" || view.Report.Panel.Landings.Exits[0].Active != 7 {
		t.Fatalf("annotation %v", err)
	}
	push()
	view, _ = srv.Get(en.Node.Id)
	if n := view.LandingNotes[b.ID]; n.Name != "Tokyo" || n.Region != "JP" {
		t.Fatal("heartbeat overwrote overlay")
	}
	patch.Protocol = "wrong"
	if _, err := srv.Update(en.Node.Id, AgentUpdate{Landing: &patch}); err == nil {
		t.Fatal("edited changed exit")
	}
	result.At = time.Now().Unix() - 90
	push()
	view, _ = srv.Get(en.Node.Id)
	if view.Report.Panel.Landings.Exits[0].Active != 0 {
		t.Fatal("stale session shown")
	}
	result.Exits[0].Protocol = "private-label"
	push()
	view, _ = srv.Get(en.Node.Id)
	if view.Report.Panel.Landings != nil {
		t.Fatal("accepted non-protocol payload")
	}
	report.Landings = nil
	push()
	if v, err := srv.Get(en.Node.Id); err != nil || v.Report.Panel.Landings != nil {
		t.Fatal("legacy heartbeat")
	}
}

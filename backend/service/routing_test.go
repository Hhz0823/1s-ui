//go:build !openwrt_lite

package service

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestRoutingReferences(t *testing.T) {
	c := setupQuickAddTest(t)
	db := database.GetDB()
	write := func(action string, data any, want string) {
		t.Helper()
		before, _ := c.CurrentRevision()
		_, err := c.ConfigService.Save("outbounds", action, mustJSON(data), "", "test", "127.0.0.1")
		if want == "" {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %s, got %v", want, err)
		}
		if after, _ := c.CurrentRevision(); after != before {
			t.Fatal("invalid edit changed revision")
		}
	}
	var first model.Outbound
	if err := db.Order("id").First(&first).Error; err != nil {
		t.Fatal(err)
	}
	group := map[string]any{"tag": "manual", "type": "selector", "outbounds": []string{first.Tag}, "default": "missing"}
	write("new", group, "member")
	group["default"] = first.Tag
	write("new", group, "")
	write("del", first.Tag, "manual")
	write("edit", map[string]any{"id": first.Id, "type": "direct", "tag": "other"}, "manual")
	write("new", map[string]any{"tag": "speed", "type": "urltest", "outbounds": []string{"manual"}}, "")
	var saved model.Outbound
	if err := db.Where("tag=?", "manual").First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	group["id"] = saved.Id
	group["outbounds"] = []string{"speed", "missing", first.Tag}
	write("edit", group, "circular")
	group["outbounds"] = []string{"missing", first.Tag}
	write("edit", group, "unknown outbound")
	if err := c.SettingService.SaveConfig(db, json.RawMessage(`{"route":{"rules":[{"type":"logical","mode":"or","rules":[{"inbound":"edge"}],"action":"route","outbound":"speed"}]}}`)); err != nil {
		t.Fatal(err)
	}
	write("del", "speed", "route.rules[0]")
	if err := checkInboundReferences(db, "edge"); err == nil || !strings.Contains(err.Error(), "rules[0].rules[0].inbound") {
		t.Fatalf("nested reference: %v", err)
	}
	if err := checkInboundReferences(db, "spare"); err != nil {
		t.Fatal(err)
	}
	if err := checkRouteReferences(db, "endpoint", "edge"); err == nil {
		t.Fatal("missed endpoint used as route entry")
	}
	if err := c.SettingService.SaveConfig(db, json.RawMessage(`{"experimental":{
		"clash_api":{"external_ui_download_detour":"speed","secret":"ignore"},
		"v2ray_api":{"stats":{"inbounds":["tracked-entry"],"outbounds":["tracked-exit"]}}
	}}`)); err != nil {
		t.Fatal(err)
	}
	write("del", "speed", "external_ui_download_detour")
	if err := checkInboundReferences(db, "tracked-entry"); err == nil {
		t.Fatal("inbound used by API statistics")
	}
	if err := checkRouteReferences(db, "outbound", "tracked-exit"); err == nil {
		t.Fatal("outbound used by API statistics")
	}
	if err := checkRouteReferences(db, "outbound", "ignore"); err != nil {
		t.Fatal("treated arbitrary setting as tag")
	}
}

func TestRoutingPreview(t *testing.T) {
	c := setupQuickAddTest(t)
	if err := database.GetDB().Create(&model.Inbound{Type: "mixed", Tag: "local", CoreType: model.CoreTypeSingBox, Options: json.RawMessage("{}")}).Error; err != nil {
		t.Fatal(err)
	}
	rev, _ := c.CurrentRevision()
	req := RoutePreviewRequest{Revision: &rev, Core: model.CoreTypeSingBox, Sample: RouteSample{Inbound: "local", Network: "tcp", Destination: "Maps.Example.org", Port: 443, Protocol: "tls"}, Route: json.RawMessage(`{"rules":[
        {"action":"sniff"},{"protocol":["dns"],"action":"hijack-dns"},
        {"type":"logical","mode":"and","rules":[{"domain_suffix":["example.org"]},{"port_range":["440:445"]}],"action":"reject"},
        {"ip_cidr":["192.0.2.0/24"],"action":"route","outbound":"direct"}
    ]}`)}
	check := func(state, action string, n int) {
		t.Helper()
		r, err := c.PreviewRoute(context.Background(), req)
		if err != nil || state != r.State || action != r.Action || n != r.Number {
			t.Fatalf("preview %+v err=%v", r, err)
		}
	}
	check("hit", "reject", 3)
	req.Sample.Destination = "192.0.2.6"
	check("hit", "route", 4)
	req.Sample.Destination = "example.net"
	check("final", "route", 0)
	req.Sample.Protocol = "dns"
	check("hit", "hijack-dns", 2)
	req.Route = json.RawMessage(`{"rules":[{"rule_set":["dynamic"],"action":"reject"}]}`)
	check("unknown", "reject", 1)
	req.Sample.Destination = "http://invalid"
	if _, err := c.PreviewRoute(context.Background(), req); err == nil {
		t.Fatal("accepted URL")
	}
	req.Sample.Destination = "example.net"
	rev++
	if _, err := c.PreviewRoute(context.Background(), req); err == nil {
		t.Fatal("accepted stale draft")
	}
}

// Verify an actual handoff from Xray to an authenticated sing-box listener.
// Every address, including the origin, is on loopback.
func TestRoutingLiveHandoff(t *testing.T) {
	c := setupXrayQuickAddTest(t, requireXrayBinary(t))
	add := func(engine string) (RemoteQuickAddItem, string, string) {
		t.Helper()
		res, err := c.QuickAddLocalInbounds(RemoteQuickAddRequest{Protocol: "mixed", CoreType: engine, Count: 1, Port: freeLocalPort(t), PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"}}, "test")
		if err != nil {
			t.Fatal(err)
		}
		item := res.Created[0]
		var cl model.Client
		if err := database.GetDB().First(&cl, item.ClientID).Error; err != nil {
			t.Fatal(err)
		}
		var cfg map[string]struct{ Username, Password string }
		if err := json.Unmarshal(cl.Config, &cfg); err != nil {
			t.Fatal(err)
		}
		return item, cfg["mixed"].Username, cfg["mixed"].Password
	}
	sb, u, p := add(model.CoreTypeSingBox)
	xr, xu, xp := add(model.CoreTypeXray)
	target := quickAddProbe(t)
	origin, _ := url.Parse(target)
	port, _ := strconv.Atoi(origin.Port())
	proxy := &url.URL{Scheme: "socks5", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(xr.Port)), User: url.UserPassword(xu, xp)}
	client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}, Timeout: 3 * time.Second}
	check := func(want bool) {
		t.Helper()
		res, err := client.Get(target)
		if res != nil {
			res.Body.Close()
		}
		if (err == nil && res.StatusCode == 204) != want {
			t.Fatalf("unexpected forwarding, want success=%v (error %T)", want, err)
		}
	}
	save := func(obj, act string, data any) {
		t.Helper()
		if _, err := c.ConfigService.Save(obj, act, mustJSON(data), "", "test", "127.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	out := map[string]any{"type": "socks", "tag": "egress", "server": "127.0.0.1", "server_port": sb.Port, "username": u, "password": p}
	save("outbounds", "new", out)
	deny := XrayRoute{Inbound: []string{xr.Tag}, Action: "reject"}
	via := XrayRoute{Inbound: []string{xr.Tag}, Action: "route", Outbound: "egress", Network: []string{"tcp"}, Port: []uint16{uint16(port)}, IP: []string{"127.0.0.1/32"}}
	rules := []XrayRoute{via, deny}
	save("xrayRoutes", "set", rules)
	rev, _ := c.CurrentRevision()
	req := RoutePreviewRequest{Revision: &rev, Core: model.CoreTypeXray, Sample: RouteSample{Inbound: xr.Tag, Network: "tcp", Port: uint16(port), Destination: "127.0.0.1"}, Route: mustJSON(map[string]any{"rules": rules})}
	if r, err := c.PreviewRoute(context.Background(), req); err != nil || r.Number != 1 || r.Outbound != "egress" {
		t.Fatalf("preview %+v err=%v", r, err)
	}
	if _, err := c.ConfigService.Save("outbounds", "del", mustJSON("egress"), "", "test", "127.0.0.1"); err == nil {
		t.Fatal("deleted Xray exit")
	}
	if err := checkInboundReferences(database.GetDB(), xr.Tag); err == nil {
		t.Fatal("missing Xray entry reference")
	}
	info, err := ReadRoutingInfo()
	if err != nil || len(info.Exits) != 1 || len(info.Xray) != 2 {
		t.Fatal("invalid exit catalog")
	}
	out["id"] = info.Exits[0]
	t.Setenv("SUI_SKIP_CORE", "false")
	if err := c.StartCore(); err != nil {
		t.Fatal(err)
	}
	defer c.StopCore()
	save("outbounds", "new", map[string]any{"tag": "manual", "type": "selector", "outbounds": []string{"direct", "egress"}, "default": "egress"})
	var group model.Outbound
	if err := database.GetDB().Where("tag=?", "manual").First(&group).Error; err != nil {
		t.Fatal(err)
	}
	if status, err := c.OutboundGroup(group.Id); err != nil || status.TCP != "egress" || status.UDP != "egress" || len(status.Members) != 2 {
		t.Fatalf("unexpected selection %+v %v", status, err)
	}
	if _, err := c.OutboundGroup(info.Exits[0]); err == nil {
		t.Fatal("non-group selection exposed")
	}
	check(true)
	save("xrayRoutes", "set", []XrayRoute{deny, via})
	check(false)
	save("xrayRoutes", "set", rules)
	check(true)
	out["type"] = "http"
	save("outbounds", "edit", out)
	check(true)
	bad := via
	bad.Network = nil
	if _, err := c.ConfigService.Save("xrayRoutes", "set", mustJSON([]XrayRoute{bad}), "", "test", "127.0.0.1"); err == nil {
		t.Fatal("accepted unrestricted HTTP exit")
	}
	out["tls"] = map[string]any{"enabled": true}
	if info.Shared {
		save("outbounds", "edit", out)
		check(false) // the destination is plain HTTP, so TLS must fail
		if catalog, err := ReadRoutingInfo(); err != nil || len(catalog.Bridges) != 2 || catalog.Networks[info.Exits[0]] != "tcp" {
			t.Fatalf("invalid bridged HTTP catalog %+v: %v", catalog, err)
		}
		delete(out, "tls")
		save("outbounds", "edit", out)
		via.Outbound = "manual"
		save("xrayRoutes", "set", []XrayRoute{via, deny})
		check(true)
	} else if _, err := c.ConfigService.Save("outbounds", "edit", mustJSON(out), "", "test", "127.0.0.1"); err == nil {
		t.Fatal("dropped TLS for native exit")
	}
	check(true)
	save("config", "set", map[string]any{"route": map[string]any{"rules": []any{map[string]any{"inbound": []string{sb.Tag}, "action": "reject"}}}})
	check(false)
	save("config", "set", json.RawMessage(defaultConfig))
	check(true)
	if !info.Shared {
		return
	}

	// Reverse direction, including native configuration changes and a real
	// in-flight heartbeat sample. Do not double-count the two engine dispatches.
	front, fu, fp := add(model.CoreTypeSingBox)
	native := map[string]any{"protocol": "socks", "settings": map[string]any{"address": "127.0.0.1", "port": sb.Port, "user": u, "pass": p}}
	newExit := map[string]any{"type": "xray", "tag": "xr-native", "config": native}
	save("outbounds", "new", newExit)
	var nativeRow model.Outbound
	if err := database.GetDB().Where("tag=?", "xr-native").First(&nativeRow).Error; err != nil {
		t.Fatal(err)
	}
	newExit["id"] = nativeRow.Id
	var history model.Changes
	if err := database.GetDB().Order("id DESC").First(&history).Error; err != nil || strings.Contains(string(history.Obj), p) {
		t.Fatal("credential copied into history")
	}
	singRef, err := singExitConfig(nativeRow)
	if err != nil || strings.Contains(string(singRef), p) {
		t.Fatal("bad sing-box reference")
	}
	save("config", "set", map[string]any{"route": map[string]any{"rules": []any{
		map[string]any{"inbound": []string{front.Tag}, "action": "route", "outbound": "xr-native"},
	}}})
	client.Transport = &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "socks5", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(front.Port)), User: url.UserPassword(fu, fp)}), DisableKeepAlives: true}
	check(true)
	hold, release := make(chan struct{}, 1), make(chan struct{}, 1)
	originServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hold <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		w.WriteHeader(204)
	}))
	defer originServer.Close()
	defer close(release)
	done := make(chan error, 1)
	go func() {
		res, e := client.Get(originServer.URL)
		if res != nil {
			res.Body.Close()
		}
		done <- e
	}()
	select {
	case <-hold:
	case <-time.After(4 * time.Second):
		t.Fatal("reverse route did not reach origin")
	}
	report := landingReport()
	found := false
	if report != nil {
		for _, exit := range report.Exits {
			if exit.ID == nativeRow.Id {
				found = exit.Bridge && exit.Active == 1 && exit.Engine == "sing-box" && exit.Protocol == "socks5"
			}
		}
	}
	if !found {
		t.Fatalf("missing or duplicate session %+v", report)
	}
	release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	native["protocol"] = "sing-box"
	rev, _ = c.CurrentRevision()
	if _, err := c.ConfigService.Save("outbounds", "edit", mustJSON(newExit), "", "test", "127.0.0.1"); err == nil {
		t.Fatal("accepted a cycle")
	}
	if after, _ := c.CurrentRevision(); after != rev {
		t.Fatal("rejected native edit changed revision")
	}
	check(true)
	native["protocol"] = "socks"
	native["settings"].(map[string]any)["pass"] = "wrong"
	save("outbounds", "edit", newExit)
	check(false)
	native["settings"].(map[string]any)["pass"] = p
	save("outbounds", "edit", newExit)
	check(true)
}

func TestBadServiceEditKeepsLiveListeners(t *testing.T) {
	s := setupQuickAddTest(t)
	raw, err := s.ConfigService.GetConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if err := corePtr.Start(*raw); err != nil {
		t.Fatal(err)
	}
	defer corePtr.Stop()
	active := corePtr.GetInstance()
	for _, kind := range []string{"endpoints", "services"} {
		if _, err := s.ConfigService.Save(kind, "del", mustJSON("gone"), "", "test", "localhost"); err == nil {
			t.Fatalf("accepted missing %s", kind)
		}
		if corePtr.GetInstance() != active {
			t.Fatal("validation error interrupted unrelated connections")
		}
	}
}

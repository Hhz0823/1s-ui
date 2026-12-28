package service

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/tsubasa"
	"github.com/Hhz0823/1s-ui/util"
)

func TestTsubasaLifecycle(t *testing.T) {
	s := setupQuickAddTest(t)
	defer StopTsubasa()
	var current TsubasaReport
	apply := func(r TsubasaRequest) TsubasaReport {
		t.Helper()
		r.Revision = &current.Revision
		next, e := s.ManageTsubasa(r, "qa")
		if e != nil {
			t.Fatal(r.Action, e)
		}
		current = next
		return next
	}
	v := apply(TsubasaRequest{Action: "status"})
	if v.Running || v.Enabled || v.Revision != 0 {
		t.Fatal("unexpected default")
	}
	config := v.Server
	config.Host = "example.org"
	apply(TsubasaRequest{Action: "save", Server: config})
	if _, e := s.ManageTsubasa(TsubasaRequest{Action: "add", Name: "stale", Revision: &v.Revision}, "qa"); e == nil {
		t.Fatal("stale edit accepted")
	}
	const pw = "Tsubasa-TEST-%12+Secret"
	a := apply(TsubasaRequest{Action: "add", Name: "Windows", Password: pw})
	if len(a.Peers) != 1 || a.Peers[0].IP != "10.9.0.2" || bytes.Contains(mustJSON(a), []byte(pw)) {
		t.Fatal("bad peer report")
	}
	if _, e := s.ManageTsubasa(TsubasaRequest{Action: "add", Name: "other", Password: pw, Revision: &current.Revision}, "qa"); e == nil {
		t.Fatal("duplicate password accepted")
	}
	b := apply(TsubasaRequest{Action: "add", Name: "Mac"})
	if b.Peers[1].IP != "10.9.0.3" || b.Peers[1].Password != "" {
		t.Fatal("allocation or masking")
	}
	id := a.Peers[0].ID
	share := apply(TsubasaRequest{Action: "share", ID: id})
	n, err := tsubasa.Parse(share.URI)
	if err != nil || n.Password != pw || n.Address != "10.9.0.2/24" || !strings.Contains(share.ClientConfig, pw) {
		t.Fatal("incorrect client profile")
	}
	export := apply(TsubasaRequest{Action: "export"})
	if !strings.Contains(export.PeersConfig, pw) || strings.Contains(export.ServerConfig, pw) {
		t.Fatal("wrong export")
	}
	visible, e := s.SettingService.GetAllSetting()
	if e != nil || (*visible)[tsubasaKey] != "" || bytes.Contains(mustJSON(visible), []byte(pw)) {
		t.Fatal("secret visible in settings")
	}
	var audit []model.Changes
	if database.GetDB().Find(&audit).Error != nil || bytes.Contains(mustJSON(audit), []byte(pw)) {
		t.Fatal("secret visible in history")
	}
	apply(TsubasaRequest{Action: "disable", ID: id})
	if _, e := s.ManageTsubasa(TsubasaRequest{Action: "share", ID: id, Revision: &current.Revision}, "qa"); e == nil {
		t.Fatal("disabled share")
	}
	if strings.Contains(apply(TsubasaRequest{Action: "export"}).PeersConfig, pw) {
		t.Fatal("disabled user served")
	}
	apply(TsubasaRequest{Action: "enable", ID: id})
	apply(TsubasaRequest{Action: "rotate", ID: id, Confirm: true})
	if apply(TsubasaRequest{Action: "share", ID: id}).URI == share.URI {
		t.Fatal("credential not rotated")
	}
	if _, e := s.ManageTsubasa(TsubasaRequest{Action: "start", Revision: &current.Revision}, "qa"); e == nil {
		t.Fatal("unconfirmed launch")
	}
	if next := apply(TsubasaRequest{Action: "remove", ID: id, Confirm: true}); len(next.Peers) != 1 {
		t.Fatal("peer not removed")
	}
}

func TestTsubasaClientImport(t *testing.T) {
	control := setupQuickAddTest(t)
	proxy := ProxyClientService{ConfigService: control.ConfigService}
	const line = "tsubasa://test-password-12345@example.org:15300?ip=10.9.0.2%2F24&obfs=tls#Home"
	nodes, e := parseProxyClientSubscription([]byte(base64.StdEncoding.EncodeToString([]byte(line + "\nsocks5://127.0.0.1:11090#proxy"))))
	if e != nil || len(nodes) != 2 || nodes[0].protocol != "tsubasa" || nodes[1].protocol != "socks" {
		t.Fatal("subscription import", e)
	}
	state, e := proxy.AddNodes(line)
	if e != nil || len(state.Nodes) != 1 || state.Nodes[0].Name != "Home" || bytes.Contains(mustJSON(state), []byte("test-password-12345")) {
		t.Fatal("node import", e)
	}
	candidate := state.Nodes[0].ProxyClientNode
	outbound, e := clientNodeOutbound(candidate)
	if e != nil || outbound["type"] != "tsubasa" || outbound["link"] != line {
		t.Fatal("incorrect outbound")
	}
	if auto := proxyClientSelectedNodes(database.GetDB(), ProxyClientSettings{Auto: true}); len(auto) > 0 {
		t.Fatal("auto launched external node")
	}
	if _, e = proxy.AddNodes("tsubasa://test-password-12345@example.org:15300?via=abc"); e == nil || strings.Contains(e.Error(), "test-password") {
		t.Fatal("unsupported fields")
	}
	if _, e = proxy.TestNodes([]uint{candidate.Id}); e == nil {
		t.Fatal("inactive node test")
	}
}

func TestTsubasaRouting(t *testing.T) {
	c := setupQuickAddTest(t)
	const link = "tsubasa://example-private-string@example.org:15300?ip=10.9.0.3%2F24&obfs=tls#Home"
	obj, tag, e := util.GetOutbound(link, 0)
	if e != nil || tag != "Home" || (*obj)["link"] != link {
		t.Fatal("link conversion", e)
	}
	(*obj)["tag"] = "managed"
	nodes, e := parseSingboxSubscription(mustJSON(map[string]any{"outbounds": []any{obj}}))
	if e != nil || len(nodes) != 1 || nodes[0].name != "managed" || nodes[0].link != link {
		t.Fatal("outbound import", e)
	}
	if _, e = c.ConfigService.Save("outbounds", "new", mustJSON(obj), "", "tester", "localhost"); e != nil {
		t.Fatal(e)
	}
	var row model.Outbound
	db := database.GetDB()
	if db.Where("tag=?", "managed").First(&row).Error != nil || row.Type != "tsubasa" {
		t.Fatal("saved outbound")
	}
	bridge, ok := xrayExit(row, true)
	if !ok || bridge.config["protocol"] != "sing-box" || bytes.Contains(mustJSON(bridge.config), []byte("example-private-string")) {
		t.Fatal("cross-engine routing")
	}
	if _, ok := xrayExit(row, false); ok || landingType(row.Type) {
		t.Fatal("unsupported native or detour routing")
	}
	list, err := c.OutboundService.GetAll()
	if err != nil || bytes.Contains(mustJSON(list), []byte("example-private-string")) || !bytes.Contains(mustJSON(list), []byte("example.org")) {
		t.Fatal("outbound list must contain only the endpoint")
	}
	(*obj)["id"] = row.Id
	(*obj)["link"] = ""
	(*obj)["tag"] = "renamed"
	if _, e = c.ConfigService.Save("outbounds", "edit", mustJSON(obj), "", "tester", "localhost"); e != nil {
		t.Fatal(e)
	}
	var edited model.Outbound
	if db.First(&edited, row.Id).Error != nil || edited.Tag != "renamed" || mapFromRaw(edited.Options)["link"] != link {
		t.Fatal("lost stored link on rename")
	}
	(*obj)["detour"] = "unsupported"
	if _, e = c.ConfigService.Save("outbounds", "edit", mustJSON(obj), "", "tester", "localhost"); e == nil {
		t.Fatal("unsupported detour accepted")
	}
	var audit []model.Changes
	if db.Find(&audit).Error != nil || len(audit) == 0 || bytes.Contains(mustJSON(audit), []byte("example-private-string")) {
		t.Fatal("share link visible in history")
	}
}

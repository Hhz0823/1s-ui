//go:build !openwrt_lite

package service

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
)

func TestHYTransport(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "hop.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	r := RemoteQuickAddRequest{Protocol: "hysteria2", CoreType: model.CoreTypeSingBox, Port: 27000, Count: 2, HopPorts: 20, HopInterval: 15, Obfs: &HY2Obfs{Type: "gecko", Password: "dummy&test", Min: 550, Max: 1080}}
	if err := validateRemoteQuickAddRequest(&r); err != nil {
		t.Fatal(err)
	}
	params, err := buildRemoteQuickAddInbound(r, "test", r.Port, "", 0, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var in model.Inbound
	if err = json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	if err = validateHYTransport(&in); err != nil {
		t.Fatal(err)
	}
	if err = util.FillOutJson(&in, "example.com"); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	raw, err = in.MarshalJSON()
	if err != nil || strings.Contains(string(raw), "hop_") {
		t.Fatal("panel-only fields leaked into core")
	}
	links := util.LinkGenerator(json.RawMessage(`{"hysteria2":{"password":"test-user"}}`), &in, "example.com", "")
	if len(links) != 1 {
		t.Fatal("missing share URL")
	}
	link, err := url.Parse(links[0])
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"mport": "27000-27019", "hopinterval": "15", "obfs": "gecko", "obfs-password": "dummy&test", "minPacketSize": "550", "maxPacketSize": "1080"} {
		if link.Query().Get(k) != v {
			t.Errorf("incorrect %s", k)
		}
	}
	o, err := hyOptions(in.Options)
	if err != nil || o["obfs"].(map[string]any)["gecko"].(map[string]any)["minPacketSize"] != 550 {
		t.Fatal("official gecko", err)
	}
	in.Tls = &model.Tls{Server: json.RawMessage(`{"enabled":true}`)}
	x, err := (&InboundService{}).buildXrayHysteria2Inbound(db, &in)
	if err != nil {
		t.Fatal(err)
	}
	mask, _ := json.Marshal(x["streamSettings"].(map[string]any)["finalmask"])
	if !strings.Contains(string(mask), `"packetSize":"550-1080"`) {
		t.Fatal("missing Gecko packet range")
	}
	rules, err := hyHopRules(db)
	if err != nil || !strings.Contains(rules, "udp dport 27001-27019 counter redirect to :27000") {
		t.Fatal("wrong nft range", err)
	}
	other := model.Inbound{Type: "tuic", Options: json.RawMessage(`{"listen":"::","listen_port":27019}`)}
	if checkListenConflict(db, &other, false) == nil {
		t.Fatal("UDP overlap accepted")
	}
	other.Type = "http"
	if err = checkListenConflict(db, &other, false); err != nil {
		t.Fatal("unrelated TCP listener", err)
	}
	r.Port = 65500
	if validateRemoteQuickAddRequest(&r) == nil {
		t.Fatal("batch port overflow accepted")
	}
	for _, bad := range []HY2Obfs{{Type: "unknown", Password: "unsafe"}, {Type: "gecko", Password: "unsafe", Min: 1000, Max: 900}, {Type: "salamander", Password: "123"}} {
		if bad.check() == nil {
			t.Fatal("invalid obfs accepted")
		}
	}
	if err = db.Delete(&in).Error; err != nil {
		t.Fatal(err)
	}
	if rules, err = hyHopRules(db); err != nil || rules != "" {
		t.Fatal("stale rules", err)
	}
}

func TestMasqueAccountIsIndependentAndStable(t *testing.T) {
	user := &model.Client{Name: "test", Config: json.RawMessage(`{"http":{"username":"test","password":"testpass"}}`)}
	in := &model.Inbound{Type: "masque", Tag: "masque", CoreType: model.CoreTypeXray, Options: json.RawMessage(`{"listen_port":28001}`)}
	links, err := clientInboundLinks(user, in, "example.com")
	if err != nil || len(links) != 2 {
		t.Fatalf("expected v2rayN and masque:// links, got %d (%v)", len(links), err)
	}
	if !strings.HasPrefix(links[0], "v2rayn://masque/") {
		t.Fatalf("missing v2rayN MASQUE link: %q", links[0])
	}
	uri, err := url.Parse(links[1])
	if err != nil {
		t.Fatal(err)
	}
	pass, _ := uri.User.Password()
	if uri.Scheme != "masque" || uri.Query().Get("alpn") != "h3" || len(pass) < 16 || !strings.Contains(string(user.Config), "testpass") {
		t.Fatal("unusable MASQUE account")
	}
	again, err := clientInboundLinks(user, in, "example.com")
	if err != nil || len(again) != 2 || links[0] != again[0] || links[1] != again[1] {
		t.Fatal("MASQUE password changed on update")
	}
}

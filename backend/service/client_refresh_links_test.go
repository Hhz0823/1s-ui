package service

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestUpgradeLinksPreservesPublishedHost(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "refresh.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	in := model.Inbound{
		Type:     "http",
		Tag:      "http-legacy",
		CoreType: model.CoreTypeSingBox,
		Options:  json.RawMessage(`{"listen_port":8080}`),
		OutJson:  json.RawMessage(`{}`),
		Addrs:    json.RawMessage(`[]`),
	}
	if err := db.Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	// Pre-1.9.1 client storing only http:// + an external link.
	legacyLinks := json.RawMessage(`[
		{"type":"local","remark":"http-legacy","uri":"http://alice:secret@198.51.100.88:8080#http-legacy"},
		{"type":"external","remark":"ext","uri":"vless://00000000-0000-4000-8000-000000000001@example.com:443#ext"}
	]`)
	cl := model.Client{
		Enable:   true,
		Name:     "alice",
		Config:   json.RawMessage(`{"http":{"username":"alice","password":"secret"}}`),
		Inbounds: json.RawMessage(`[1]`),
		Links:    legacyLinks,
	}
	if err := db.Create(&cl).Error; err != nil {
		t.Fatal(err)
	}

	// Headless startup refresh (empty hostname) must recover 198.51.100.88 from existing link.
	// Preview 2 had already completed its own link migration.
	settings := SettingService{}
	if err := settings.saveSetting(clientLinkFormatKey, "1.9.1"); err != nil {
		t.Fatal(err)
	}
	s := ClientService{}
	updated, err := s.UpgradeLinks()
	if err != nil || updated.Updated != 1 || len(updated.Skipped) != 0 {
		t.Fatalf("upgrade = (%+v, %v)", updated, err)
	}
	var after model.Client
	if err := db.First(&after, cl.Id).Error; err != nil {
		t.Fatal(err)
	}
	raw := string(after.Links)
	if !strings.Contains(raw, "v2rayn://http/") || !strings.Contains(raw, "http://alice:secret@198.51.100.88:8080") {
		t.Fatalf("upgraded links missing v2rayn://http/ or original host: %s", raw)
	}
	if !strings.Contains(raw, "vless://00000000-0000-4000-8000-000000000001@example.com:443#ext") {
		t.Fatalf("external link was dropped: %s", raw)
	}

	// Second call is idempotent.
	updatedAgain, err := s.RefreshLinks(0)
	if err != nil || updatedAgain.Updated != 0 || len(updatedAgain.Skipped) != 0 {
		t.Fatalf("second refresh = (%+v, %v)", updatedAgain, err)
	}
}

func TestRefreshLinksScopeAndIncompleteAccounts(t *testing.T) {
	setupLimitDB(t)
	db := database.GetDB()
	for _, in := range []model.Inbound{
		{Id: 1, Tag: "web", Type: "http", OutJson: json.RawMessage(`{"server":"other.example.org"}`), Options: json.RawMessage(`{"listen_port":8080}`)},
		{Id: 2, Tag: "old", Type: "masque", CoreType: model.CoreTypeXray, Options: json.RawMessage(`{"listen_port":443}`)},
	} {
		if err := db.Create(&in).Error; err != nil {
			t.Fatal(err)
		}
	}
	config := json.RawMessage(`{"http":{"username":"alice","password":"secret"}}`)
	links := json.RawMessage(`[
		{"type":"local","remark":"web","uri":"http://alice:secret@published.example.org:8080"},
		{"type":"local","remark":"old","uri":"masque://old.example.org:443"},
		{"type":"local","remark":"removed","uri":"http://removed.example.org"},
		{"type":"sub","remark":"keep","uri":"https://sub.example.org"}
	]`)
	for _, name := range []string{"one", "two"} {
		cl := model.Client{Name: name, Enable: true, Config: config, Inbounds: json.RawMessage(`[1,2]`), Links: links}
		if err := db.Create(&cl).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := ClientService{}
	result, err := s.RefreshLinks(1)
	if err != nil || result.Updated != 1 || len(result.Skipped) != 1 || result.Skipped[0] != 1 {
		t.Fatalf("refresh = (%+v, %v)", result, err)
	}
	var first, other model.Client
	if err := db.First(&first, 1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&other, 2).Error; err != nil {
		t.Fatal(err)
	}
	got := string(first.Links)
	if string(other.Links) != string(links) || string(first.Config) != string(config) ||
		!strings.Contains(got, "published.example.org:8080") || !strings.Contains(got, "v2rayn://http/") ||
		!strings.Contains(got, "masque://old.example.org") || !strings.Contains(got, "https://sub.example.org") ||
		strings.Contains(got, "removed.example.org") {
		t.Fatal("refresh changed credentials, scope, or published links")
	}
	if _, err := s.RefreshLinks(999); err == nil {
		t.Fatal("missing client accepted")
	}
	if err := db.Model(&other).UpdateColumn("links", []byte("invalid")).Error; err != nil {
		t.Fatal(err)
	}
	result, err = s.RefreshLinks(0)
	if err != nil || result.Updated != 0 || len(result.Skipped) != 2 {
		t.Fatalf("incomplete accounts = (%+v, %v)", result, err)
	}
}

func TestRefreshKeepsOldLinksWhenInboundIsIncomplete(t *testing.T) {
	client := model.Client{
		Inbounds: json.RawMessage(`[1]`),
		Links:    json.RawMessage(`[{"type":"local","remark":"web","uri":"https://old.example.org:443"}]`),
		Config:   json.RawMessage(`{"http":{"username":"test","password":"example"}}`),
	}
	in := &model.Inbound{Id: 1, Tag: "web", Type: "http", Options: json.RawMessage(`{"listen_port":443}`)}
	check := func() {
		t.Helper()
		raw, complete := refreshedLinks(&client, map[uint]*model.Inbound{1: in})
		if complete || !strings.Contains(string(raw), "https://old.example.org:443") {
			t.Fatalf("incomplete inbound replaced its old link: %s", raw)
		}
	}
	in.Addrs = json.RawMessage(`[{"server":"a.example.org"},null]`)
	check()
	in.Addrs = json.RawMessage(`[{"server":"a.example.org","server_port":65536}]`)
	check()
	in.Addrs = nil
	in.TlsId = 1
	check()
	in.Tls = &model.Tls{Server: json.RawMessage(`{"enabled":true}`), Client: json.RawMessage(`null`)}
	check()
}

func TestInboundMembershipKeepsExternalLinksWithMatchingNames(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "related.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	in := model.Inbound{Tag: "node", Type: "http", Options: json.RawMessage(`{"listen_port":8080}`), OutJson: json.RawMessage(`{}`), Addrs: json.RawMessage(`[]`)}
	if err := db.Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	c := model.Client{Name: "owner", Enable: true, Config: json.RawMessage(`{"http":{"username":"alice","password":"pw"}}`), Inbounds: json.RawMessage(`[]`), Links: json.RawMessage(`[{"type":"sub","remark":"node","uri":"https://sub.example/file"}]`)}
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	s := ClientService{}
	if err := s.UpdateClientsOnInboundAdd(db, "1", in.Id, "node.example"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&c, c.Id).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(c.Links), "sub.example") {
		t.Error("assigning the inbound removed an external subscription")
	}
	if err := s.UpdateClientsOnInboundDelete(db, in.Id, in.Tag); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&c, c.Id).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(c.Links), "sub.example") || strings.Contains(string(c.Links), "node.example") {
		t.Error("expected only the external subscription after deletion")
	}
}

func BenchmarkRefreshLinks(b *testing.B) {
	for _, n := range []int{1, 32, 128} {
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			ids := make([]uint, n)
			all := make(map[uint]*model.Inbound, n)
			old := make([]map[string]string, n)
			cfg := map[string]any{}
			for _, protocol := range []string{"mixed", "socks", "http", "trojan", "hysteria", "hysteria2", "naive", "shadowsocks", "anytls", "vless", "vmess", "tuic"} {
				cfg[protocol] = map[string]string{"username": "sample", "password": "pw", "uuid": "12345678-1234-4234-a234-123456789000"}
			}
			for idx := range ids {
				id := uint(idx + 1)
				ids[idx] = id
				tag := fmt.Sprintf("test-%d", id)
				all[id] = &model.Inbound{Id: id, Type: "socks", Tag: tag, Options: json.RawMessage(fmt.Sprintf(`{"listen_port":%d}`, 20000+id)), Addrs: json.RawMessage("[]"), OutJson: json.RawMessage("{}")}
				old[idx] = map[string]string{"type": "local", "remark": tag, "uri": fmt.Sprintf("socks://sample:pw@one.example.org:%d#%s", 20000+id, tag)}
			}
			client := model.Client{}
			client.Config, _ = json.Marshal(cfg)
			client.Links, _ = json.Marshal(old)
			client.Inbounds, _ = json.Marshal(ids)
			refreshed, ok := refreshedLinks(&client, all)
			if !ok || len(refreshed) == 0 {
				b.Fatal("incomplete refresh")
			}
			client.Links = refreshed
			b.ReportAllocs()
			for b.Loop() {
				if _, ok := refreshedLinks(&client, all); !ok {
					b.Fatal("incomplete refresh")
				}
			}
		})
	}
}

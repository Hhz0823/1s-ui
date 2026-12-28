package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/op/go-logging"
	"github.com/sagernet/sing-box/option"
)

func setupQuickAddTest(t *testing.T) *LocalControlService {
	t.Helper()
	logger.InitLogger(logging.CRITICAL)
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	t.Setenv("SUI_SKIP_CORE", "true")
	if err := database.InitDB(filepath.Join(dir, "quick-add.db")); err != nil {
		t.Fatal(err)
	}
	oldCore, oldXray := corePtr, xrayPtr
	corePtr = core.NewCore()
	xrayPtr = core.NewXrayRuntime(corePtr)
	t.Cleanup(func() { corePtr, xrayPtr = oldCore, oldXray })
	return &LocalControlService{}
}

func TestQuickAddNodesAreImportableAndLoadable(t *testing.T) {
	control := setupQuickAddTest(t)
	list, err := control.ListInbounds()
	if err != nil {
		t.Fatal(err)
	}
	revision := list.Revision
	port := 42000
	protocols := []string{"mixed", "socks", "http", "shadowsocks", "vmess", "trojan", "vless", "hysteria2", "tuic", "anytls"}
	for _, protocol := range protocols {
		response, err := control.QuickAddInbounds(RemoteQuickAddRequest{
			CoreType: model.CoreTypeSingBox, Protocol: protocol, Count: 1, Port: port,
			Advanced:         map[string]any{"tcp_keep_alive": "45s"},
			ExpectedRevision: revision, Actor: "test", PublicHost: "198.51.100.50",
		})
		if err != nil {
			t.Fatalf("quick add %s: %v", protocol, err)
		}
		revision = response.Revision
		port += 10
		if len(response.Created) != 1 || response.Created[0].ClientID == 0 {
			t.Fatalf("quick add %s must create a user so a share link exists: %#v", protocol, response.Created)
		}
		editor, err := control.InboundEditor(response.Created[0].ID)
		if err != nil {
			t.Fatalf("read %s through the Agent editor: %v", protocol, err)
		}
		if editor.Inbound["tcp_keep_alive"] != "45s" {
			t.Fatalf("Agent editor lost advanced options for %s: %#v", protocol, editor.Inbound)
		}

	}

	var clients []model.Client
	if err = database.GetDB().Find(&clients).Error; err != nil {
		t.Fatal(err)
	}
	if len(clients) != len(protocols) {
		t.Fatalf("clients = %d, want %d", len(clients), len(protocols))
	}
	for _, client := range clients {
		var links []map[string]string
		if err = json.Unmarshal(client.Links, &links); err != nil || len(links) == 0 {
			t.Fatalf("client %s has no links: %s", client.Name, client.Links)
		}
		for _, link := range links {
			if strings.HasPrefix(link["uri"], "socks5://") {
				t.Fatalf("v2rayN cannot import socks5:// links: %q", link["uri"])
			}
			if _, _, err = util.GetOutbound(link["uri"], 0); err != nil {
				t.Fatalf("generated link %q is not importable: %v", link["uri"], err)
			}
		}
	}

	var vmess model.Inbound
	if err = database.GetDB().Where("type = ?", "vmess").First(&vmess).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(vmess.Options), `"ws"`) {
		t.Fatalf("sing-box VMess quick add must use WebSocket: %s", vmess.Options)
	}

	inboundConfigs, err := (&InboundService{}).GetAllConfig(database.GetDB())
	if err != nil {
		t.Fatal(err)
	}
	ctx := corePtr.GetCtx()
	startable := []json.RawMessage{}
	for _, raw := range inboundConfigs {
		var inbound option.Inbound
		if err = inbound.UnmarshalJSONContext(ctx, raw); err != nil {
			t.Fatalf("sing-box rejected quick-add inbound:\n%s\n%v", raw, err)
		}
		var fields map[string]interface{}
		_ = json.Unmarshal(raw, &fields)
		if users, _ := fields["users"].([]interface{}); len(users) == 0 {
			t.Fatalf("quick-add inbound has no users (open proxy): %s", raw)
		}
		if inbound.Type != "hysteria2" && inbound.Type != "tuic" {
			startable = append(startable, raw) // QUIC needs the with_quic build tag
		}
	}
	config, err := json.Marshal(map[string]interface{}{
		"inbounds":  startable,
		"outbounds": []interface{}{map[string]interface{}{"type": "direct", "tag": "direct"}},
		"route":     map[string]interface{}{"final": "direct"},
	})
	if err != nil {
		t.Fatal(err)
	}
	instance := core.NewCore()
	if err = instance.Start(config); err != nil {
		t.Fatalf("sing-box could not start quick-add inbounds: %v\n%s", err, config)
	}
	if err = instance.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestQuickAddRejectsShadowTLS(t *testing.T) {
	request := RemoteQuickAddRequest{CoreType: model.CoreTypeSingBox, Protocol: "shadowtls", Count: 1, Port: 443}
	if err := validateRemoteQuickAddRequest(&request); err == nil {
		t.Fatal("ShadowTLS quick add cannot produce a working, importable node and must be rejected")
	}
}

func TestVLESSInboundDropsVisionOnWebSocket(t *testing.T) {
	withTLS := map[string]interface{}{"tls": map[string]interface{}{"enabled": true}}
	if !vlessInboundSupportsVision(withTLS) {
		t.Fatal("raw TCP + TLS must keep Vision")
	}
	withTLS["transport"] = map[string]interface{}{"type": "ws"}
	if vlessInboundSupportsVision(withTLS) {
		t.Fatal("WebSocket must not use Vision")
	}
	if vlessInboundSupportsVision(map[string]interface{}{}) {
		t.Fatal("plain VLESS must not use Vision")
	}
}

func TestQuickAddRejectsInvalidAdvancedOptionsBeforeCreatingRecords(t *testing.T) {
	control := setupQuickAddTest(t)
	revision, err := control.ConfigService.CurrentRevision()
	if err != nil {
		t.Fatal(err)
	}
	request := RemoteQuickAddRequest{
		Protocol: "anytls", Count: 1, Port: 42001, PublicHost: "127.0.0.1",
		ExpectedRevision: revision,
	}
	for _, options := range []map[string]any{
		{"tls_id": 1}, {"tcp_keep_alive": "bad duration"}, {"unrecognized_option": true},
	} {
		request.Advanced = options
		if _, err := control.QuickAddInbounds(request); err == nil {
			t.Fatalf("accepted invalid advanced options: %v", options)
		}
	}
	if current, err := control.ConfigService.CurrentRevision(); err != nil || current != revision {
		t.Fatalf("invalid options changed configuration revision from %d to %d: %v", revision, current, err)
	}
}

func TestNodeCoreDefaults(t *testing.T) {
	control := setupQuickAddTest(t)
	settings := &control.SettingService
	snapshot, err := settings.GetAllSetting()
	if err != nil {
		t.Fatal(err)
	}
	if (*snapshot)["nodeCore.hysteria2"] != "hysteria2" || (*snapshot)["nodeCore.vless"] != "sing-box" {
		t.Fatal("missing initial choices")
	}
	rev, err := control.CurrentRevision()
	if err != nil {
		t.Fatal(err)
	}
	save := func(raw string) error {
		_, next, err := control.SaveWithRevision(rev, "settings", "set", json.RawMessage(raw), "", "test", "localhost")
		if err == nil {
			rev = next
		}
		return err
	}
	for _, bad := range []string{`{"nodeCore.vm ess":"xray"}`, `{"nodeCore.vless":"hysteria2"}`, `{"nodeCore.hysteria2":"invalid"}`, `{"nodeCore.tuic":"xray"}`} {
		if err := save(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if err := save(`{"nodeCore.hysteria2":"sing-box","nodeCore.vmess":"xray"}`); err != nil {
		t.Fatal(err)
	}
	q := RemoteQuickAddRequest{Protocol: "VMess"}
	if err := settings.ApplyNodeCore(&q); err != nil || q.CoreType != "xray" {
		t.Fatalf("default lost: %+v, %v", q, err)
	}
	q.CoreType = "sing-box"
	if err := settings.ApplyNodeCore(&q); err != nil || q.CoreType != "sing-box" {
		t.Fatal("overrode explicit selection")
	}
	res, err := control.QuickAddLocalInbounds(RemoteQuickAddRequest{Protocol: "hysteria2", Count: 1, Port: 43381, PublicHost: "127.0.0.1"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	rev = res.Revision
	if err := save(`{"nodeCore.hysteria2":"xray"}`); err != nil {
		t.Fatal(err)
	}
	stored, err := (&SettingService{}).NodeCores()
	if err != nil || stored["hysteria2"] != "xray" || stored["vmess"] != "xray" {
		t.Fatalf("snapshot %v, %v", stored, err)
	}
	var entry model.Inbound
	if err = database.GetDB().First(&entry, res.Created[0].ID).Error; err != nil || entry.RuntimeCore() != model.CoreTypeSingBox || entry.Type != "hysteria2" {
		t.Fatal("changed existing inbound or ignored default")
	}
}

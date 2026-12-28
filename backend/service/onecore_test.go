//go:build with_onecore && !openwrt_lite

package service

import (
	"bytes"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/onecore/transport"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestPairedLinkLifecycle(t *testing.T) {
	t.Setenv("SUI_ENGINE", "onecore")
	t.Setenv("SUI_XRAY_PATH", filepath.Join(t.TempDir(), "absent"))
	control := setupQuickAddTest(t)
	if panelXrayVersion() == "" {
		t.Fatal("embedded version unavailable")
	}
	if status, err := (&XrayInstallService{}).Uninstall(); err == nil || !status.Integrated || !status.Installed || status.CanInstall {
		t.Fatal("embedded component must not be removable")
	}
	defer StopLinks()
	db := database.GetDB()
	entry := model.Inbound{Type: "mixed", Tag: "pair-test", CoreType: model.CoreTypeSingBox, Options: mustJSON(map[string]any{"listen_port": freeLocalPort(t), "listen": "127.0.0.1"})}
	if err := db.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	rev, _ := control.CurrentRevision()
	req := LinkRequest{Action: "create", Revision: &rev, Entry: entry.Id, Bind: "0.0.0.0", Host: "127.0.0.1", Port: uint16(freeLocalPort(t)), ClientPort: uint16(freeLocalPort(t)), Network: "tcp", Carrier: "tls", Compression: "auto"}
	if _, err := control.ManageLink(req, "test"); err == nil {
		t.Fatal("external scope accepted without explicit opt-in")
	}
	req.Bind = "127.0.0.1"
	response, err := control.ManageLink(req, "test")
	if err != nil || response.Client == nil || response.Revision <= rev || len(response.Links) != 1 || response.Links[0].State != "running" {
		t.Fatalf("create failed: %v", err)
	}
	private := response.Client.Links[0].Identity.Key
	if private == "" {
		t.Fatal("client identity missing")
	}
	address := response.Links[0].Listen
	// A different application now owns the port of an inactive entry. A
	// correctly authenticated peer must not be handed to it.
	host, port := inboundListenPort(entry.Options)
	unrelated, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.ParseIP(host), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	clientCfg := response.Client.Links[0]
	clientCfg.Listen = "127.0.0.1:0"
	client, err := transport.Start(clientCfg)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", client.Addr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_, _ = conn.Write([]byte("test"))
	_, _ = conn.Read(make([]byte, 1))
	conn.Close()
	client.Close()
	_ = unrelated.SetDeadline(time.Now().Add(70 * time.Millisecond))
	if peer, err := unrelated.Accept(); err == nil {
		peer.Close()
		t.Fatal("connected to unrelated service")
	}
	unrelated.Close()
	if _, err = control.ManageLink(req, "test"); err == nil {
		t.Fatal("replayed revision accepted")
	}
	settings, err := control.SettingService.GetAllSetting()
	if err != nil || (*settings)[linkKey] != "" {
		t.Fatal("exposed protected setting")
	}
	persisted, err := loadLinks(db)
	if err != nil || len(persisted) != 1 || persisted[0].Server.Identity.Key == private {
		t.Fatal("client key persisted")
	}
	status, err := control.ManageLink(LinkRequest{Action: "status"}, "test")
	if err != nil || bytes.Contains(mustJSON(status), []byte("private_key_pem")) {
		t.Fatal("key in inventory")
	}
	if _, err = control.ConfigService.Save("inbounds", "del", mustJSON(entry.Tag), "", "test", "localhost"); err == nil {
		t.Fatal("deleted paired entry")
	}
	edited := entry
	edited.Options = mustJSON(map[string]any{"listen_port": freeLocalPort(t), "listen": "127.0.0.1"})
	if err = checkLinkReferences(db, edited, false); err == nil {
		t.Fatal("silently redirected paired client")
	}
	StopLinks()
	if err = RestoreLinks(); err != nil || len(linkRuntime) != 1 {
		t.Fatalf("restore: %v", err)
	}
	rev = response.Revision
	req.Action = "pause"
	if response, err = control.ManageLink(req, "test"); err != nil {
		t.Fatal(err)
	}
	if err = RestoreLinks(); err != nil || len(linkRuntime) != 0 {
		t.Fatal("paused link was resumed")
	}
	conflict, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	rev = response.Revision
	req.Action = "resume"
	if _, err = control.ManageLink(req, "test"); err == nil {
		t.Fatal("occupied port accepted")
	}
	conflict.Close()
	if response, err = control.ManageLink(req, "test"); err != nil || response.Client != nil {
		t.Fatalf("conflict changed persisted revision: %v", err)
	}
	rev = response.Revision
	req.Action = "delete"
	if response, err = control.ManageLink(req, "test"); err != nil || len(response.Links) != 0 || len(linkRuntime) != 0 {
		t.Fatal("link not removed")
	}
}

func TestPairedRotationKeepsOldIdentityOnFailure(t *testing.T) {
	t.Setenv("SUI_ENGINE", "onecore")
	control := setupQuickAddTest(t)
	defer StopLinks()
	db := database.GetDB()
	in := model.Inbound{Type: "mixed", Tag: "renew", CoreType: model.CoreTypeSingBox, Options: mustJSON(map[string]any{"listen_port": freeLocalPort(t), "listen": "127.0.0.1"})}
	if err := db.Create(&in).Error; err != nil {
		t.Fatal(err)
	}
	rev, _ := control.CurrentRevision()
	r := LinkRequest{Action: "create", Entry: in.Id, Host: "127.0.0.1", Bind: "127.0.0.1", Port: uint16(freeLocalPort(t)), ClientPort: uint16(freeLocalPort(t)), Network: "tcp", Carrier: "tls", Compression: "off", Revision: &rev}
	must := func(action string) LinkReport {
		t.Helper()
		r.Action = action
		status, err := control.ManageLink(r, "test")
		if err != nil {
			t.Fatal(err)
		}
		rev = status.Revision
		return status
	}
	created := must("create")
	first := created.Client.Links[0]
	if created.Links[0].Target != "offline" {
		t.Fatal("unstarted entry reported as running")
	}
	r.Carrier, r.Action, r.MaxSessions = "auto", "replace", 8
	reject := func() {
		t.Helper()
		if res, e := control.ManageLink(r, "test"); e == nil || res.Client != nil {
			t.Fatal("invalid replacement accepted")
		}
		if now, _ := control.CurrentRevision(); now != rev {
			t.Fatal("revision changed")
		}
		if _, e := transport.Probe(t.Context(), first); e != nil {
			t.Fatalf("old client lost: %v", e)
		}
	}
	reject() // explicit revocation confirmation required
	r.Confirm = true
	udp, err := net.ListenPacket("udp", created.Links[0].Listen)
	if err != nil {
		t.Fatal(err)
	}
	reject()
	udp.Close()
	if err = db.Exec("CREATE TRIGGER reject_rotate BEFORE INSERT ON changes WHEN NEW.action='replace' BEGIN SELECT RAISE(ABORT, 'rollback test'); END").Error; err != nil {
		t.Fatal(err)
	}
	reject()
	if err = db.Exec("DROP TRIGGER reject_rotate").Error; err != nil {
		t.Fatal(err)
	}
	status := must("replace")
	renewed := status.Client.Links[0]
	if len(status.Links) != 1 || renewed.MaxSessions != 8 || renewed.Carrier != "auto" || status.Links[0].ClientPort != r.ClientPort || status.Links[0].Host != r.Host {
		t.Fatal("wrong replacement options")
	}
	if _, err = transport.Probe(t.Context(), first); err == nil {
		t.Fatal("old certificate still active")
	}
	if res, e := transport.Probe(t.Context(), renewed); e != nil || res.Carrier != "quic" {
		t.Fatalf("new identity: %v", e)
	}
	for _, netw := range []string{"tcp", "udp"} {
		proposed := model.Inbound{Type: "direct", Tag: "other", Options: mustJSON(map[string]any{"listen_port": r.Port, "network": netw, "listen": r.Bind})}
		if checkLinkReferences(db, proposed, false) == nil {
			t.Fatalf("auto did not reserve %s", netw)
		}
	}
	must("pause")
	r.Compression = "zstd"
	stopped := must("replace")
	if stopped.Links[0].State != "paused" || linkRuntime[in.Id] != nil {
		t.Fatal("replacement resumed a paused link")
	}
	must("resume")
	if _, e := transport.Probe(t.Context(), stopped.Client.Links[0]); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(mustJSON(must("status")), []byte("private_key_pem")) {
		t.Fatal("disclosed key")
	}
	must("delete")
}

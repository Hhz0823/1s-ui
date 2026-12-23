//go:build !openwrt_lite

package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestOfficialOptions(t *testing.T) {
	var request = RemoteQuickAddRequest{Protocol: "hysteria2", Count: 1, Port: 14443}
	if err := validateRemoteQuickAddRequest(&request); err != nil || request.CoreType != model.CoreTypeHysteria {
		t.Fatalf("default core: %v", err)
	}
	for _, bad := range []string{`{"listen_port":0}`, `{"listen_port":4000,"auth":"x"}`, `{"listen_port":4000,"obfs":{"type":"salamander","password":"a"}}`} {
		if _, err := hyOptions([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestOfficialHybridRuntime(t *testing.T) {
	binary := os.Getenv("HYSTERIA_TEST_BINARY")
	if binary == "" {
		t.Skip("HYSTERIA_TEST_BINARY missing")
	}
	xray := requireXrayBinary(t)
	t.Setenv("SUI_HYSTERIA_PATH", binary)
	t.Setenv("SUI_BIN_FOLDER", t.TempDir())
	c := setupXrayQuickAddTest(t, xray)
	defer c.ConfigService.StopCore()
	port := freeUDPPort(t)
	var hy RemoteQuickAddItem
	var userIDs []uint
	var otherPorts []int
	for _, tc := range []struct {
		kind, protocol string
		port           int
	}{
		{model.CoreTypeSingBox, "socks", freeTCPPort(t)},
		{model.CoreTypeXray, "socks", freeTCPPort(t)},
		{model.CoreTypeHysteria, "hysteria2", port},
	} {
		rev, err := c.ConfigService.CurrentRevision()
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.QuickAddLocalInbounds(RemoteQuickAddRequest{CoreType: tc.kind, Protocol: tc.protocol, Count: 1, Port: tc.port, PublicHost: "127.0.0.1", ExpectedRevision: rev, Advanced: map[string]any{"listen": "127.0.0.1"}}, "tester")
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		hy = r.Created[0]
		userIDs = append(userIDs, hy.ClientID)
		if tc.kind != model.CoreTypeHysteria {
			otherPorts = append(otherPorts, tc.port)
		}
	}
	link := quickAddClientLink(t, hy.ClientID)
	if hy.Link != link || !strings.HasPrefix(link, "hysteria2://") {
		t.Fatal("missing share link")
	}
	t.Setenv("SUI_SKIP_CORE", "false")
	if err := c.ConfigService.StartCore(); err != nil {
		t.Fatal(err)
	}
	if !corePtr.IsRunning() || !xrayPtr.IsRunning() || hyStatus()["active"] != 1 {
		t.Fatal("parallel core startup failed")
	}
	local := freeTCPPort(t)
	address := fmt.Sprintf("127.0.0.1:%d", local)
	raw, _ := json.Marshal(map[string]any{"server": link, "socks5": map[string]string{"listen": address}})
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "client", "-c", path, "--disable-update-check")
	var logs bytes.Buffer
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Log(strings.ReplaceAll(logs.String(), link, "[redacted]"))
		}
	}()
	waitTCP(t, address)
	if err := fetchThroughSocks(local, quickAddProbe(t)); err != nil {
		t.Fatal(err)
	}
	if rows := hyStats(); len(rows) == 0 {
		t.Fatal("missing per-user stats")
	}
	var entry model.Inbound
	if err := database.GetDB().First(&entry, hy.ID).Error; err != nil {
		t.Fatal(err)
	}
	opts := mapFromRaw(entry.Options)
	taken, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	opts["listen_port"] = taken.LocalAddr().(*net.UDPAddr).Port
	opts["id"], opts["tag"], opts["type"], opts["core_type"], opts["tls_id"] = entry.Id, entry.Tag, entry.Type, entry.CoreType, entry.TlsId
	edit, _ := json.Marshal(opts)
	if _, err = c.ConfigService.Save("inbounds", "edit", edit, "", "test", "127.0.0.1"); err == nil {
		t.Fatal("accepted occupied UDP port")
	}
	if hyStatus()["active"] != 1 {
		t.Fatal("failed change killed working server")
	}
	if err := database.GetDB().Model(&model.Client{}).Where("id IN ?", userIDs).Update("expiry", time.Now().Unix()-5).Error; err != nil {
		t.Fatal(err)
	}
	ids, err := c.ClientService.DepleteClients()
	if err != nil || len(ids) != 3 {
		t.Fatalf("expected three expired users, ids %v: %v", ids, err)
	}
	if err := c.ConfigService.RefreshClientAccess(ids); err != nil {
		t.Fatal(err)
	}
	for _, p := range otherPorts {
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			t.Fatalf("inactive accounts retained a listener on %d: %v", p, err)
		}
		listener.Close()
	}
	hyManager.Lock()
	credentials := len(hyManager.running[hy.ID].spec.users)
	hyManager.Unlock()
	if credentials != 0 {
		t.Fatal("expired Hysteria account retained")
	}
	if err := fetchThroughSocks(local, quickAddProbe(t)); err == nil {
		t.Fatal("expired Hysteria user can still connect")
	}
	if _, err = c.ConfigService.Save("inbounds", "del", json.RawMessage(fmt.Sprintf("%q", hy.Tag)), "", "test", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if hyStatus()["active"] != 0 {
		t.Fatal("deleted node still running")
	}
	deadline := time.Now().Add(time.Second)
	for {
		conn, e := net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", port))
		if e == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(e)
		}
	}
}

// Exercise each directed handoff on the same live UDP port, including rollback.
func TestCorePortHandoffs(t *testing.T) {
	binary := os.Getenv("HYSTERIA_TEST_BINARY")
	if binary == "" {
		t.Skip("HYSTERIA_TEST_BINARY missing")
	}
	t.Setenv("SUI_HYSTERIA_PATH", binary)
	t.Setenv("SUI_BIN_FOLDER", t.TempDir())
	c := setupXrayQuickAddTest(t, requireXrayBinary(t))
	defer c.ConfigService.StopCore()
	const local = "127.0.0.1"
	port := freeUDPPort(t)
	r, err := c.QuickAddLocalInbounds(RemoteQuickAddRequest{CoreType: model.CoreTypeHysteria, Protocol: "hysteria2", Tag: "handoff", Port: port, Count: 1, PublicHost: local, Advanced: map[string]any{"listen": local}}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUI_SKIP_CORE", "false")
	if err := c.ConfigService.StartCore(); err != nil {
		t.Fatal(err)
	}
	id := r.Created[0].ID
	var entry model.Inbound
	latest := func() string {
		t.Helper()
		if err := database.GetDB().First(&entry, id).Error; err != nil {
			t.Fatal(err)
		}
		return entry.RuntimeCore()
	}
	from := latest()
	change := func(dest string, udp int) error {
		opts := map[string]any{"id": id, "type": "hysteria2", "core_type": dest, "tag": entry.Tag, "listen": local, "listen_port": udp, "tls_id": entry.TlsId, "addrs": []string{}, "out_json": map[string]any{}}
		if dest == model.CoreTypeXray {
			opts["transport"] = map[string]any{"type": "hysteria", "udp_idle_timeout": 60}
		}
		raw, err := json.Marshal(opts)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.ConfigService.Save("inbounds", "edit", raw, "", "test", local)
		return err
	}
	verify := func(expected string) {
		t.Helper()
		if got := latest(); got != expected {
			t.Fatalf("stored %s, want %s", got, expected)
		}
		if conn, err := net.ListenPacket("udp4", fmt.Sprintf("%s:%d", local, port)); err == nil {
			conn.Close()
			t.Fatalf("%s did not retain UDP port %d", expected, port)
		}
	}
	occupied, err := net.ListenPacket("udp4", local+":0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	for _, to := range []string{"sing-box", "xray", "hysteria2", "xray", "sing-box", "hysteria2"} {
		if err := change(to, occupied.LocalAddr().(*net.UDPAddr).Port); err == nil {
			t.Fatalf("%s -> %s accepted a busy port", from, to)
		}
		verify(from)
		if err := change(to, port); err != nil {
			t.Fatalf("%s -> %s failed: %v", from, to, err)
		}
		verify(to)
		from = to
	}
}

// A partial batch and a later cold start must preserve the same good node.
func TestOfficialBatchAndIndependentRecovery(t *testing.T) {
	binary := os.Getenv("HYSTERIA_TEST_BINARY")
	if binary == "" {
		t.Skip("HYSTERIA_TEST_BINARY missing")
	}
	c := setupXrayQuickAddTest(t, requireXrayBinary(t))
	t.Setenv("SUI_HYSTERIA_PATH", binary)
	t.Setenv("SUI_SKIP_CORE", "false")
	t.Setenv("SUI_BIN_FOLDER", t.TempDir())
	defer c.ConfigService.StopCore()
	if err := c.ConfigService.StartCore(); err != nil {
		t.Fatal(err)
	}
	block, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer block.Close()
	port := block.LocalAddr().(*net.UDPAddr).Port - 1
	request := RemoteQuickAddRequest{Protocol: "hysteria2", Tag: "batch", Port: port, Count: 2, PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"}}
	part, err := c.QuickAddLocalInbounds(request, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if len(part.Created) != 1 || part.Created[0].Link == "" || part.Remaining != 1 || part.FailedPort != port+1 || part.PartialError == "" {
		t.Fatal("missing partial result")
	}
	block.Close()
	request.Count = part.Remaining
	retry, err := c.QuickAddLocalInbounds(request, "tester")
	if err != nil || len(retry.Created) != 1 || retry.Created[0].Port != part.FailedPort {
		t.Fatalf("retry failed: %v", err)
	}
	var count int64
	if err = database.GetDB().Model(&model.Client{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("clients=%d, err=%v", count, err)
	}
	stopHy()
	block, err = net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer block.Close()
	if err := c.ConfigService.StartCore(); err == nil {
		t.Fatal("missing unhealthy node error")
	}
	health := hyStatus()
	if health["active"] != 1 || health["total"] != 2 || !strings.Contains(health["last_error"].(string), part.Created[0].Tag) {
		t.Fatal(health)
	}
	hyManager.Lock()
	sibling := hyManager.running[retry.Created[0].ID]
	hyManager.Unlock()
	block.Close()
	if err := c.ConfigService.StartCore(); err != nil {
		t.Fatal(err)
	}
	if health = hyStatus(); health["active"] != 2 || health["last_error"] != "" || sibling == nil || !sibling.alive() {
		t.Fatal("retry restarted healthy sibling or failed to restore listener", health)
	}
}

func TestUnavailableCorePreference(t *testing.T) {
	c := setupQuickAddTest(t)
	t.Setenv("SUI_HYSTERIA_PATH", filepath.Join(t.TempDir(), "missing"))
	r := RemoteQuickAddRequest{CoreType: model.CoreTypeHysteria, Protocol: "hysteria2", Port: freeUDPPort(t), Count: 1, Tag: "fallback", PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"}}
	if _, err := c.QuickAddLocalInbounds(r, "tester"); err == nil {
		t.Fatal("explicit missing core silently replaced")
	}
	r.CoreType = ""
	result, err := c.QuickAddLocalInbounds(r, "tester")
	if err != nil {
		t.Fatal(err)
	}
	var saved model.Inbound
	if err := database.GetDB().First(&saved, result.Created[0].ID).Error; err != nil || saved.RuntimeCore() != model.CoreTypeSingBox {
		t.Fatal("missing fallback", err)
	}
}

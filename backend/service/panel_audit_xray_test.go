//go:build !openwrt_lite

package service

import (
	"encoding/json"
	"net"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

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

package service

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/op/go-logging"
)

func TestLocalControlInboundLifecycleAndRevisionConflict(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	t.Setenv("SUI_SKIP_CORE", "true")
	if err := database.InitDB(filepath.Join(dir, "local-control.db")); err != nil {
		t.Fatal(err)
	}
	oldCore, oldXray := corePtr, xrayPtr
	corePtr = core.NewCore()
	xrayPtr = core.NewXrayRuntime(corePtr)
	t.Cleanup(func() { corePtr, xrayPtr = oldCore, oldXray })

	control := &LocalControlService{}
	before, err := control.ListInbounds()
	if err != nil {
		t.Fatal(err)
	}
	payload := json.RawMessage(`{"type":"direct","tag":"remote-direct","listen":"::","listen_port":31000}`)
	created, err := control.SaveInbound(RemoteInboundSaveRequest{
		Action: "new", Data: payload, ExpectedRevision: before.Revision,
		Actor: "admin", PublicHost: "node.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Revision <= before.Revision {
		t.Fatalf("revision did not advance: before=%d after=%d", before.Revision, created.Revision)
	}
	after, err := control.ListInbounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Inbounds) != 1 || after.Inbounds[0]["tag"] != "remote-direct" {
		t.Fatalf("unexpected remote inbound list: %#v", after.Inbounds)
	}

	_, err = control.SaveInbound(RemoteInboundSaveRequest{
		Action: "new", Data: payload, ExpectedRevision: before.Revision,
		Actor: "admin", PublicHost: "node.example.com",
	})
	var conflict *ConfigRevisionConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("stale save did not return revision conflict: %v", err)
	}
}

func TestLocalControlRequiresPublicHostForInboundWrites(t *testing.T) {
	control := &LocalControlService{}
	_, err := control.SaveInbound(RemoteInboundSaveRequest{
		Action: "new", Data: json.RawMessage(`{"type":"direct","tag":"x","listen_port":31001}`),
	})
	if err == nil {
		t.Fatal("remote inbound save accepted an empty public host")
	}
}

func TestDedicatedInboundUser(t *testing.T) {
	control := setupQuickAddTest(t)
	db := database.GetDB()
	rev, err := control.CurrentRevision()
	if err != nil {
		t.Fatal(err)
	}
	request := RemoteInboundSaveRequest{Action: "new", Actor: "test", PublicHost: "127.0.0.1", ExpectedRevision: rev, CreateUser: true,
		Data: json.RawMessage(`{"tag":"manual","type":"shadowtls","listen":"127.0.0.1","listen_port":39201,"version":3,"handshake":{"server":"127.0.0.1","server_port":443}}`)}
	created, err := control.SaveInbound(request)
	if err != nil || created.Revision != rev+1 {
		t.Fatalf("single-save creation failed: %v", err)
	}
	var c model.Client
	var in model.Inbound
	if db.First(&c).Error != nil || db.First(&in).Error != nil || !c.Enable ||
		!hasInboundCredentials(c.Config, []string{"shadowtls"}) {
		t.Fatal("missing dedicated account")
	}
	var assigned []uint
	if json.Unmarshal(c.Inbounds, &assigned) != nil || len(assigned) != 1 || assigned[0] != in.Id {
		t.Fatal("account must be bound to exactly the new inbound")
	}
	request.Data = json.RawMessage(`{"tag":"other","type":"socks","listen":"127.0.0.1","listen_port":39202}`)
	if _, err = control.SaveInbound(request); err == nil {
		t.Fatal("stale request created another user")
	}
	request.ExpectedRevision = created.Revision
	request.InitUsers = []uint{c.Id}
	if _, err = control.SaveInbound(request); err == nil {
		t.Fatal("mixed assignment accepted")
	}
	request.CreateUser = false
	if _, err = control.SaveInbound(request); err == nil {
		t.Fatal("unrelated credentials accepted")
	}
	request.InitUsers = nil
	request.CreateUser = true
	request.Data = json.RawMessage(`{"tag":"other","type":"direct","listen":"127.0.0.1","listen_port":39202}`)
	if _, err = control.SaveInbound(request); err == nil {
		t.Fatal("created a user for a direct inbound")
	}
	var clients, entries int64
	var unchanged model.Client
	if db.Model(&model.Client{}).Count(&clients).Error != nil || db.Model(&model.Inbound{}).Count(&entries).Error != nil ||
		db.First(&unchanged).Error != nil || clients != 1 || entries != 1 || string(c.Config) != string(unchanged.Config) ||
		string(c.Inbounds) != string(unchanged.Inbounds) {
		t.Fatal("rejected save changed the accounts or listeners")
	}
}

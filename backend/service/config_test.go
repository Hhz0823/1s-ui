package service

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/op/go-logging"
)

func TestGetChangesUsesExactFilters(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "changes.db")); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	changes := []model.Changes{
		{DateTime: now, Actor: "alice", Key: "inbounds", Action: "new", Obj: json.RawMessage(`{}`)},
		{DateTime: now, Actor: "bob", Key: "tls", Action: "edit", Obj: json.RawMessage(`{}`)},
	}
	if err := database.GetDB().Create(&changes).Error; err != nil {
		t.Fatal(err)
	}

	service := ConfigService{}
	if got := service.GetChanges("alice", "", "10"); len(got) != 1 || got[0].Actor != "alice" {
		t.Fatalf("exact actor filter returned %#v", got)
	}
	if got := service.GetChanges("alice' OR 1=1 --", "", "10"); len(got) != 0 {
		t.Fatalf("injection-like actor returned %d rows", len(got))
	}
}

func TestCheckChangesRejectsInvalidTimestamp(t *testing.T) {
	LastUpdate.Store(0)
	service := ConfigService{}
	if _, err := service.CheckChanges("0 OR 1=1"); err == nil {
		t.Fatal("CheckChanges() accepted a non-numeric timestamp")
	}
}

func TestCheckChangesAcceptsMillisecondTimestamp(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "millisecond-changes.db")); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := database.GetDB().Create(&model.Changes{
		DateTime: now.Unix(), Actor: "test", Key: "inbounds", Action: "new", Obj: json.RawMessage(`{}`),
	}).Error; err != nil {
		t.Fatal(err)
	}
	LastUpdate.Store(0)
	service := ConfigService{}
	updated, err := service.CheckChanges(strconv.FormatInt(now.Add(-time.Second).UnixMilli(), 10))
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Fatal("CheckChanges() missed a persisted change with a millisecond cursor")
	}
}

func TestSaveKeepsCoreStoppedInSafeMode(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	t.Setenv("SUI_SKIP_CORE", "true")
	if err := database.InitDB(filepath.Join(dbDir, "safe-save.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := (&SettingService{}).GetAllSetting(); err != nil {
		t.Fatal(err)
	}

	oldCore, oldXray := corePtr, xrayPtr
	corePtr = core.NewCore()
	xrayPtr = core.NewXrayRuntime(corePtr)
	t.Cleanup(func() {
		corePtr = oldCore
		xrayPtr = oldXray
	})

	service := ConfigService{}
	if _, err := service.Save("config", "edit", json.RawMessage(defaultConfig), "", "tester", "localhost"); err != nil {
		t.Fatal(err)
	}
	if corePtr.IsRunning() {
		t.Fatal("safe-mode config save started sing-box")
	}
	setOnlineResources(onlines{Inbound: []string{"previous"}, User: []string{"previous"}})
	t.Cleanup(func() { setOnlineResources(onlines{}) })
	stats := StatsService{}
	if err := stats.SaveStats(); err != nil {
		t.Fatal(err)
	}
	if online, err := stats.GetOnlines(); err != nil || len(online.Inbound)+len(online.User) != 0 {
		t.Fatalf("stopped core kept stale online resources: %v, %v", online, err)
	}
}

func TestLowResourceProfileDisablesXrayRuntime(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	t.Setenv("SUI_DISABLE_XRAY", "true")

	oldXray := xrayPtr
	xrayPtr = core.NewXrayRuntime(corePtr)
	t.Cleanup(func() { xrayPtr = oldXray })

	service := ConfigService{}
	if err := service.ensureXrayCore(false, false); err != nil {
		t.Fatalf("automatic Xray check should be a no-op when disabled: %v", err)
	}
	if err := service.ensureXrayCore(false, true); err == nil {
		t.Fatal("manual Xray start was accepted while disabled")
	}
	if xrayPtr.IsRunning() {
		t.Fatal("disabled Xray runtime is running")
	}
}

func TestOnDemandXraySkipsAutomaticStart(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	t.Setenv("SUI_XRAY_ON_DEMAND", "true")

	oldXray := xrayPtr
	xrayPtr = core.NewXrayRuntime(corePtr)
	t.Cleanup(func() { xrayPtr = oldXray })

	service := ConfigService{}
	if err := service.ensureXrayCore(false, false); err != nil {
		t.Fatalf("automatic Xray check should be deferred in on-demand mode: %v", err)
	}
	if xrayPtr.IsRunning() {
		t.Fatal("on-demand Xray runtime was started automatically")
	}
}

func TestInboundChangeAffectsOnlySelectedCore(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "core-impact.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	singInbound := model.Inbound{Type: "mixed", Tag: "sing", CoreType: model.CoreTypeSingBox}
	xrayInbound := model.Inbound{Type: "vless", Tag: "xray", CoreType: model.CoreTypeXray}
	if err := db.Create(&singInbound).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&xrayInbound).Error; err != nil {
		t.Fatal(err)
	}

	singEdit := json.RawMessage(`{"id":` + strconv.FormatUint(uint64(singInbound.Id), 10) + `,"type":"mixed","tag":"sing","core_type":"sing-box"}`)
	affectsXray, err := inboundChangeAffectsXray(db, "edit", singEdit)
	if err != nil {
		t.Fatal(err)
	}
	if affectsXray {
		t.Fatal("sing-box-only edit should not require Xray validation")
	}

	xrayDelete := json.RawMessage(`"xray"`)
	affectsXray, err = inboundChangeAffectsXray(db, "del", xrayDelete)
	if err != nil {
		t.Fatal(err)
	}
	if !affectsXray {
		t.Fatal("deleting an Xray inbound must require Xray restart")
	}
}

func TestInboundIDsContainXray(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "client-impact.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	inbounds := []model.Inbound{
		{Type: "mixed", Tag: "sing", CoreType: model.CoreTypeSingBox},
		{Type: "vless", Tag: "xray", CoreType: model.CoreTypeXray},
	}
	if err := db.Create(&inbounds).Error; err != nil {
		t.Fatal(err)
	}

	affectsXray, err := inboundIDsContainXray(db, []uint{inbounds[0].Id})
	if err != nil {
		t.Fatal(err)
	}
	if affectsXray {
		t.Fatal("sing-box client change should not require Xray validation")
	}
	affectsXray, err = inboundIDsContainXray(db, []uint{inbounds[0].Id, inbounds[1].Id})
	if err != nil {
		t.Fatal(err)
	}
	if !affectsXray {
		t.Fatal("Xray client change must require Xray validation")
	}
}
func TestRejectUnsafeSettingsBeforeCommit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "settings.db")); err != nil {
		t.Fatal(err)
	}
	s := new(ConfigService)
	db := database.GetDB()
	if _, err := s.SettingService.GetAllSetting(); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Stats{Tag: "example", Traffic: 5}).Error; err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`null`, `{"trafficAge":""}`, `{"trafficAge":"-1"}`, `{"trafficAge":"00"}`, `{"trafficAge":null}`,
		`{"trafficAge":"0","sessionMaxAge":"-5"}`, `{"statsBucketSeconds":"0"}`, `{"subUpdates":"1.2"}`, `{"subShowInfo":"yes"}`,
		`{"globalReset":"* ?"}`, `{"timeLocation":"Mars/Unknown"}`, `{"webCertFile":"no-file"}`,
		`{"secret":"oops"}`, `{"config":"null"}`,
	} {
		if _, err := s.Save("settings", "set", json.RawMessage(raw), "", "tester", "localhost"); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	for _, raw := range []string{`null`, `{}`, `{"route":[]}`, `{"outbounds":[{"tag":"unused"}]}`, `{"rouet":{}}`} {
		if _, err := s.Save("config", "set", json.RawMessage(raw), "", "tester", "localhost"); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if rev, err := s.CurrentRevision(); err != nil || rev != 0 {
		t.Fatalf("rejected edit advanced revision %d %v", rev, err)
	}
	var count int64
	if err := db.Model(&model.Stats{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("invalid retention edit cleared history")
	}
	if _, err := s.Save("settings", "set", json.RawMessage(`{"trafficAge":"0","statsBucketSeconds":"5","subUpdates":"0","globalReset":"0 0 1 * *"}`), "", "tester", "localhost"); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Stats{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("explicit retention reset failed")
	}
	if got, err := s.SettingService.GetStatsBucketSeconds(); err != nil || got != 5 {
		t.Fatal("wrong bucket")
	}
}
func TestInvalidResourceMutations(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	t.Setenv("SUI_SKIP_CORE", "true")
	if err := database.InitDB(filepath.Join(dir, "resource-ids.db")); err != nil {
		t.Fatal(err)
	}
	service := new(ConfigService)
	db := database.GetDB()
	for _, op := range []struct{ kind, action, raw string }{
		{"inbounds", "edit", `{"id":878,"tag":"absent","type":"mixed","listen":"127.0.0.1","listen_port":23450}`},
		{"inbounds", "new", `{"id":2,"tag":"reused","type":"mixed","listen":"127.0.0.1","listen_port":23451}`},
		{"inbounds", "del", `"absent"`},
		{"inbounds", "new", `{"type":"mixed","tag":"x","tls_id":0.2,"listen_port":23452}`},
		{"outbounds", "edit", `{"type":"direct","id":1.2,"tag":"truncated"}`},
		{"endpoints", "del", `"absent"`},
		{"endpoints", "new", `{"type":"wireguard"}`},
		{"services", "del", `"absent"`},
		{"services", "new", `{"type":"nonsuch","tag":"unsupported"}`},
		{"tls", "edit", `{"id":222,"name":"absent"}`},
		{"tls", "del", `222`},
		{"tls", "unsupported", `{}`},
		{"clients", "addbulk", `[null]`},
		{"clients", "editbulk", `[null]`},
		{"clients", "new", `{"id":1,"name":"bad","inbounds":[],"links":[]}`},
		{"clients", "new", `{"name":"missing","inbounds":[1024],"links":[]}`},
	} {
		if _, err := service.Save(op.kind, op.action, json.RawMessage(op.raw), "", "test", "127.0.0.1"); err == nil {
			t.Errorf("invalid %s %s accepted", op.action, op.kind)
		}
	}
	var count int64
	if err := db.Model(&model.Changes{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("invalid edit changed revision %d %v", count, err)
	}
}

func TestClientEditPreservesLiveUsage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "usage.db")); err != nil {
		t.Fatal(err)
	}
	s := new(ClientService)
	db := database.GetDB()
	old := model.Client{Name: "Ada", Enable: true, Links: json.RawMessage("[]"), Inbounds: json.RawMessage("[]"), Config: json.RawMessage("{}"), Up: 72, Down: 84, TotalUp: 12, TotalDown: 15, OnlineAt: 400}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	draft := old
	draft.Up, draft.Down, draft.OnlineAt = 50, 65, 350
	draft.Remark = "new title"
	if _, err := s.Save(db, "edit", mustJSON(draft), "localhost"); err != nil {
		t.Fatal(err)
	}
	var got model.Client
	if err := db.First(&got, old.Id).Error; err != nil || got.Up != 72 || got.Down != 84 || got.OnlineAt != 400 || got.Remark != draft.Remark {
		t.Fatal("ordinary edit overwrote counters or metadata")
	}
	draft.TotalUp += draft.Up
	draft.TotalDown += draft.Down
	draft.Up, draft.Down = 0, 0
	if _, err := s.Save(db, "edit", mustJSON(draft), "localhost"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&got, old.Id).Error; err != nil || got.Up != 0 || got.Down != 0 || got.TotalUp != 84 || got.TotalDown != 99 {
		t.Fatal("usage reset lost bytes")
	}
}

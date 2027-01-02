package service

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestPanelDefaultsToUnifiedProxyAndMonitorMode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "controller-mode.db")); err != nil {
		t.Fatal(err)
	}
	settings := SettingService{}
	status, err := settings.GetControllerModeStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || !status.CanControl || status.MonitorOnly || status.Mode != "controller" || status.Profile != ControllerProfileFull || !status.CanEnable {
		t.Fatalf("fresh panel did not default to unified proxy + monitor mode: %#v", status)
	}

	// Legacy stored role values (client/disabled/monitor) upgrade cleanly into
	// unified proxy + monitor mode without requiring manual role toggling.
	for _, legacy := range []string{ControllerProfileClient, controllerModeDisabled, ControllerProfileMonitor, controllerModeAuto} {
		if err := settings.setString(controllerModeKey, legacy); err != nil {
			t.Fatal(err)
		}
		status, err = settings.GetControllerModeStatus()
		if err != nil {
			t.Fatal(err)
		}
		if !status.Enabled || !status.CanControl || status.MonitorOnly || status.Profile != ControllerProfileFull {
			t.Fatalf("legacy setting %q did not resolve to unified mode: %#v", legacy, status)
		}
	}

	if err := settings.RequireControllerMode(); err != nil {
		t.Fatalf("RequireControllerMode unexpectedly failed: %v", err)
	}
	if err := settings.RequireControllerControl(); err != nil {
		t.Fatalf("RequireControllerControl unexpectedly failed: %v", err)
	}

	all, err := settings.GetAllSetting()
	if err != nil {
		t.Fatal(err)
	}
	if _, exposed := (*all)[controllerModeKey]; exposed {
		t.Fatal("controller mode internals leaked through generic settings")
	}
}

func TestUnifiedPanelBillingUpdateValidationAndAgentCount(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "controller-billing.db")); err != nil {
		t.Fatal(err)
	}
	agents := &AgentService{}
	node := model.AgentNode{Name: "tokyo", TokenHash: strings.Repeat("a", 64), CreatedAt: time.Now().Unix(), Report: []byte(`{}`)}
	if err := database.GetDB().Create(&node).Error; err != nil {
		t.Fatal(err)
	}

	status, err := (&SettingService{}).GetControllerModeStatus()
	if err != nil || status.AgentCount != 1 {
		t.Fatalf("expected agent_count=1, got %#v err=%v", status, err)
	}

	before := AgentNodeMeta{BillingCycle: node.BillingCycle}
	change := AgentNodeMeta{RenewalURL: "https://billing.example.org/invoice", Price: 9.50, Currency: "USD", BillingCycle: 30, MonthlyDueDay: 31, Group: "unrelated", TrafficLimit: 400}
	billed, err := agents.UpdateBilling(node.Id, before, change)
	if err != nil || billed.RenewalURL != change.RenewalURL || billed.NextDueAt <= 0 || billed.TrafficLimit != 0 || billed.Group != "" {
		t.Fatalf("billing-only change %v", err)
	}
	if _, err = agents.UpdateBilling(node.Id, before, change); err == nil {
		t.Fatal("stale edit accepted")
	}
	change.RenewalURL = "https://name:credential@example.org/"
	if _, err = agents.UpdateBilling(node.Id, billed.AgentNodeMeta, change); err == nil {
		t.Fatal("embedded credentials accepted")
	}
}

func Test512MiBUnifiedPanelKeepsBothCores(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	t.Setenv("SUI_DISABLE_XRAY", "false")
	oldRuntime := singboxOnlyRuntime
	singboxOnlyRuntime = func() bool { return false }
	t.Cleanup(func() { singboxOnlyRuntime = oldRuntime })
	if err := database.InitDB(filepath.Join(dir, "controller-512.db")); err != nil {
		t.Fatal(err)
	}
	previous := controllerCapacity
	controllerCapacity = func() (int, uint64) { return 1, 512 << 20 }
	t.Cleanup(func() { controllerCapacity = previous })

	settings := &SettingService{}
	status, err := settings.GetControllerModeStatus()
	if err != nil {
		t.Fatalf("1c512m host failed status check: %v", err)
	}
	if !status.Enabled || !status.CanControl || !status.CanEnable || status.Lite || status.SingboxOnly || status.Profile != ControllerProfileFull || status.MinCPUCores != 1 || status.MinMemoryBytes != 512<<20 {
		t.Fatalf("unexpected unified panel status: %#v", status)
	}
}

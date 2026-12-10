package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
)

func TestInitializeAdminIsOneTimeAndHashed(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "first-run.db")); err != nil {
		t.Fatal(err)
	}
	users := UserService{}
	required, err := users.NeedsSetup()
	if err != nil {
		t.Fatal(err)
	}
	if !required {
		t.Fatal("fresh database should require Web setup")
	}

	if _, err = users.InitializeAdmin("ab", "12345678"); err == nil {
		t.Fatal("short username was accepted")
	}
	if _, err = users.InitializeAdmin("panel-admin", "short"); err == nil {
		t.Fatal("short password was accepted")
	}
	username, err := users.InitializeAdmin("  panel-admin  ", "secure-password")
	if err != nil {
		t.Fatal(err)
	}
	if username != "panel-admin" {
		t.Fatalf("normalized username = %q", username)
	}

	var stored model.User
	if err = database.GetDB().First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if !util.IsHashedPassword(stored.Password) || stored.Password == "secure-password" {
		t.Fatalf("administrator password was not hashed: %q", stored.Password)
	}
	if _, err = users.Login("panel-admin", "secure-password", "127.0.0.1"); err != nil {
		t.Fatalf("initialized administrator cannot log in: %v", err)
	}

	required, err = users.NeedsSetup()
	if err != nil || required {
		t.Fatalf("setup state after initialization = %v, %v", required, err)
	}
	if _, err = users.InitializeAdmin("second-admin", "another-password"); !errors.Is(err, ErrSetupAlreadyComplete) {
		t.Fatalf("second initialization error = %v, want ErrSetupAlreadyComplete", err)
	}
	var count int64
	if err = database.GetDB().Model(&model.User{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("administrator count = %d, want 1", count)
	}
}

func TestSSHOnlyAdministrator(t *testing.T) {
	initProxyClientDB(t)
	users := UserService{}
	if _, err := users.InitializeSSHAdmin("ssh-admin"); err != nil {
		t.Fatal(err)
	}
	for _, guess := range []string{"", util.SSHOnlyPassword} {
		if users.CheckUser("ssh-admin", guess, "127.0.0.1") != nil {
			t.Fatal("SSH-only account accepted a password")
		}
	}
	if _, err := users.InitializeAdmin("second", "longer-password"); !errors.Is(err, ErrSetupAlreadyComplete) {
		t.Fatal("setup was reusable")
	}
}

func TestSetupCommitsWorkspaceWithFirstAdministrator(t *testing.T) {
	initProxyClientDB(t)
	previous := controllerCapacity
	controllerCapacity = func() (int, uint64) { return 1, 512 << 20 }
	t.Cleanup(func() { controllerCapacity = previous })
	db := database.GetDB()
	users := UserService{}
	if err := db.Exec(`CREATE TRIGGER refuse_mode BEFORE INSERT ON settings WHEN NEW.key='controllerMode' BEGIN SELECT RAISE(ABORT, 'simulated write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := users.InitializePanel("store-admin", "", "ssh", ControllerWorkspaceCommerce); err == nil {
		t.Fatal("creation succeeded when saving the workspace failed")
	}
	if required, err := users.NeedsSetup(); err != nil || !required {
		t.Fatal("setup could not be retried", err)
	}
	if err := db.Exec("DROP TRIGGER refuse_mode").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := users.InitializePanel("store-admin", "", "ssh", ControllerWorkspaceCommerce); err != nil {
		t.Fatal(err)
	}
	if _, err := users.InitializePanel("other-admin", "", "ssh", ControllerProfileMonitor); !errors.Is(err, ErrSetupAlreadyComplete) {
		t.Fatal("second setup", err)
	}
	status, err := (&SettingService{}).GetControllerModeStatus()
	if err != nil || status.Configured != ControllerWorkspaceCommerce || !status.CanControl || status.Profile != ControllerProfileFull {
		t.Fatalf("commerce status: %+v, %v", status, err)
	}
	if _, err := users.Login("store-admin", "", "127.0.0.1"); err == nil {
		t.Fatal("accepted blank password on web login")
	}
}

package service

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
	_ "time/tzdata" // Match main on minimal systems without zoneinfo.

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
	"gorm.io/gorm"
)

func saveSettingsInTx(payload map[string]string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		return (&SettingService{}).Save(tx, raw)
	})
}

func TestOpenWrtSubListenOverride(t *testing.T) {
	initProxyClientDB(t)
	t.Setenv("SUI_SIGNED_SUB_URL", "")
	t.Setenv("SUI_SUB_LISTEN", "127.0.0.1")
	s := SettingService{}
	check := func(want string) {
		t.Helper()
		got, err := s.GetSubListen()
		if err != nil || got != want {
			t.Fatalf("listener = %q, %v, want %q", got, err, want)
		}
		all, err := s.GetAllSetting()
		if err != nil || (*all)["subListen"] != want {
			t.Fatalf("settings should show %q: %v", want, err)
		}
	}
	if !OpenWrtLite {
		check("")
		t.Setenv("SUI_SUB_LISTEN", "invalid")
		check("")
		return
	}
	check("127.0.0.1")
	if err := s.saveSetting("subListen", "::1"); err != nil {
		t.Fatal(err)
	}
	check("127.0.0.1")
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	port := strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port)
	if err := saveSettingsInTx(map[string]string{"subPort": port}); err == nil {
		t.Fatal("port precheck ignored the effective listener")
	}
	if err := saveSettingsInTx(map[string]string{"subListen": "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if err := saveSettingsInTx(map[string]string{"subListen": ""}); err == nil {
		t.Fatal("accepted a conflicting listener")
	}
	for _, bad := range []string{"", " ", "localhost", "127.0.0.1:2096", "0.0.0.0", "::", "224.0.0.1"} {
		t.Setenv("SUI_SUB_LISTEN", bad)
		_, listenErr := s.GetSubListen()
		_, uiErr := s.GetAllSetting()
		if listenErr == nil || uiErr == nil || saveSettingsInTx(map[string]string{"subPort": "2096"}) == nil {
			t.Fatalf("accepted invalid SUI_SUB_LISTEN %q", bad)
		}
	}
	if err := os.Unsetenv("SUI_SUB_LISTEN"); err != nil {
		t.Fatal(err)
	}
	check("::1")
}

func TestSaveBuiltInSubSettingsPrecheck(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	t.Setenv("SUI_SIGNED_SUB_URL", "")
	if err := database.InitDB(filepath.Join(dbDir, "sub-precheck.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := (&SettingService{}).GetAllSetting(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		SetSubServerStatus(SubServerStatus{})
	})

	// 1. Occupied port on changed built-in subscription settings is rejected.
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	occupiedPort := occupied.Addr().(*net.TCPAddr).Port

	SetSubServerStatus(SubServerStatus{})
	if err := saveSettingsInTx(map[string]string{
		"subListen": "127.0.0.1",
		"subPort":   strconv.Itoa(occupiedPort),
	}); err == nil {
		t.Fatal("accepted occupied subscription port")
	}

	// 2. Own active subscription listener is NOT falsely rejected when keeping
	// or narrowing to an overlapping listen address on the same port.
	SetSubServerStatus(SubServerStatus{
		Running: true,
		Listen:  "",
		Port:    occupiedPort,
	})
	if err := saveSettingsInTx(map[string]string{
		"subListen": "127.0.0.1",
		"subPort":   strconv.Itoa(occupiedPort),
	}); err != nil {
		t.Fatalf("falsely rejected own active subscription listener: %v", err)
	}

	// 3. TLS certificate/key pair precheck rejects partial or mismatched pairs
	// and accepts matching pairs or clearing both.
	certDir := t.TempDir()
	now := time.Now()
	key1, cert1, err := util.GenerateSelfSignedTLS("sub1.example.com", now, now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key2, _, err := util.GenerateSelfSignedTLS("sub2.example.com", now, now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	cert1Path := filepath.Join(certDir, "c1.pem")
	key1Path := filepath.Join(certDir, "k1.pem")
	key2Path := filepath.Join(certDir, "k2.pem")
	for path, data := range map[string][]byte{cert1Path: cert1, key1Path: key1, key2Path: key2} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := saveSettingsInTx(map[string]string{"subCertFile": cert1Path}); err == nil {
		t.Fatal("accepted subCertFile without subKeyFile")
	}
	if err := saveSettingsInTx(map[string]string{"subCertFile": cert1Path, "subKeyFile": key2Path}); err == nil {
		t.Fatal("accepted mismatched subscription TLS certificate and key")
	}
	if err := saveSettingsInTx(map[string]string{"subCertFile": cert1Path, "subKeyFile": key1Path}); err != nil {
		t.Fatalf("rejected valid subscription TLS pair: %v", err)
	}
	if err := saveSettingsInTx(map[string]string{"subCertFile": "", "subKeyFile": ""}); err != nil {
		t.Fatalf("rejected clearing subscription TLS pair: %v", err)
	}

	// 4. Non-subscription settings save is NOT blocked by broken pre-existing sub config.
	SetSubServerStatus(SubServerStatus{})
	if err := database.GetDB().Model(&model.Setting{}).Where("key = ?", "subCertFile").Update("value", filepath.Join(certDir, "gone.pem")).Error; err != nil {
		t.Fatal(err)
	}
	if err := saveSettingsInTx(map[string]string{"timeLocation": "UTC"}); err != nil {
		t.Fatalf("non-sub setting save was blocked by broken sub settings: %v", err)
	}
	// Even if a caller submits unchanged broken sub fields alongside a non-sub edit.
	if err := saveSettingsInTx(map[string]string{
		"timeLocation": "Asia/Shanghai",
		"subListen":    "127.0.0.1",
		"subPort":      strconv.Itoa(occupiedPort),
		"subCertFile":  filepath.Join(certDir, "gone.pem"),
		"subKeyFile":   "",
	}); err != nil {
		t.Fatalf("unchanged sub fields blocked non-sub setting save: %v", err)
	}

	// 5. External signed subscription mode skips built-in subscription prechecks.
	t.Setenv("SUI_SIGNED_SUB_URL", "https://sub.example.com/signed/")
	if err := saveSettingsInTx(map[string]string{
		"subPort":     "99999",
		"subCertFile": filepath.Join(certDir, "does-not-exist.pem"),
		"subKeyFile":  filepath.Join(certDir, "does-not-exist.key"),
	}); err != nil {
		t.Fatalf("external signed mode should ignore built-in sub prechecks: %v", err)
	}
}

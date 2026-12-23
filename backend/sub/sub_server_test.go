package sub

import (
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/gin-gonic/gin"
	"github.com/op/go-logging"
)

func initSubTestDB(t *testing.T, listen string, port int, certFile, keyFile string) {
	t.Helper()
	logger.InitLogger(logging.CRITICAL)
	gin.SetMode(gin.TestMode)
	dbDir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "sub-server.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := (&service.SettingService{}).GetAllSetting(); err != nil {
		t.Fatal(err)
	}
	updates := map[string]string{
		"subListen":   listen,
		"subPort":     strconv.Itoa(port),
		"subCertFile": certFile,
		"subKeyFile":  keyFile,
	}
	for key, value := range updates {
		if err := database.GetDB().Model(&model.Setting{}).Where("key = ?", key).Update("value", value).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		service.SetSubServerStatus(service.SubServerStatus{})
	})
}

func TestSubServerRetryOnPortConflictAndRestartCleanly(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := blocker.Addr().(*net.TCPAddr).Port
	initSubTestDB(t, "127.0.0.1", port, "", "")

	srv := NewServer()
	srv.retryInitial = 20 * time.Millisecond
	srv.retryMax = 50 * time.Millisecond
	t.Cleanup(func() { _ = srv.Stop() })

	if err := srv.Start(); err == nil {
		t.Fatal("expected initial Start() error while port is occupied")
	}
	st := service.GetSubServerStatus()
	if st.Running || !st.Retrying || st.LastError == "" {
		t.Fatalf("unexpected status during port conflict: %+v", st)
	}
	statusMap := *(&service.ServerService{}).GetStatus("sub")
	subInfo, ok := statusMap["sub"].(map[string]interface{})
	if !ok || subInfo["running"] != false || subInfo["last_error"] == "" {
		t.Fatalf("GetStatus(sub) did not report error: %#v", statusMap)
	}

	// Free the occupied port; background retry must recover automatically.
	_ = blocker.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if service.GetSubServerStatus().Running {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	st = service.GetSubServerStatus()
	if !st.Running || st.Retrying || st.LastError != "" || st.Port != port {
		t.Fatalf("sub server did not recover after port freed: %+v", st)
	}

	// Stop must release the listener and support clean restart on the same instance.
	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if st := service.GetSubServerStatus(); st.Running || st.Retrying {
		t.Fatalf("status not cleared after Stop(): %+v", st)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("restart on same Server instance failed: %v", err)
	}
	if !service.GetSubServerStatus().Running {
		t.Fatal("sub server not running after restart")
	}
	if err := srv.Stop(); err != nil {
		t.Fatalf("second Stop() failed: %v", err)
	}
	checkLn, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("listener leaked after Stop(): %v", err)
	}
	_ = checkLn.Close()
}

func TestSubServerInvalidTLSStopsCleanlyWithoutLeak(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	initSubTestDB(t, "127.0.0.1", port, filepath.Join(t.TempDir(), "missing.crt"), filepath.Join(t.TempDir(), "missing.key"))

	srv := NewServer()
	srv.retryInitial = 25 * time.Millisecond
	srv.retryMax = 50 * time.Millisecond

	if err := srv.Start(); err == nil {
		t.Fatal("expected Start() error for missing TLS keypair")
	}
	if st := service.GetSubServerStatus(); st.Running || !st.Retrying || !st.TLS || st.LastError == "" {
		t.Fatalf("unexpected TLS failure status: %+v", st)
	}
	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop() during retry failed: %v", err)
	}
	// Stopping twice must remain idempotent.
	if err := srv.Stop(); err != nil {
		t.Fatalf("second Stop() failed: %v", err)
	}
	if st := service.GetSubServerStatus(); st.Running || st.Retrying {
		t.Fatalf("status remained active after Stop(): %+v", st)
	}
}

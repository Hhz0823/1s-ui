//go:build !openwrt_lite

package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/logger"
	"github.com/op/go-logging"
)

func TestXrayValidate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX shell helper")
	}
	dir := t.TempDir()
	xrayPath := filepath.Join(dir, "xray")
	script := `#!/bin/sh
if [ "$1" = "version" ]; then
  echo "Xray 26.3.27 test"
  exit 0
fi
config=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-config" ]; then
    shift
    config="$1"
  fi
  shift
done
if grep -q invalid "$config"; then
  echo "invalid test config" >&2
  exit 1
fi
exit 0
`
	if err := os.WriteFile(xrayPath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUI_XRAY_PATH", xrayPath)
	t.Setenv("SUI_BIN_FOLDER", dir)

	xray := NewXrayRuntime(nil)
	version, err := xray.Version()
	if err != nil || version != "Xray 26.3.27 test" {
		t.Fatalf("Version() = %q, %v", version, err)
	}
	if err := xray.Validate([]byte(`{"valid":true}`)); err != nil {
		t.Fatalf("Validate(valid) error = %v", err)
	}
	err = xray.Validate([]byte(`{"invalid":true}`))
	if err == nil || !strings.Contains(err.Error(), "invalid test config") {
		t.Fatalf("Validate(invalid) error = %v", err)
	}
}

func TestXrayDelayedStartupFailure(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX shell helper")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "xray")
	script := `#!/bin/sh
echo 'Xray version info'
sleep 1
echo 'failed to listen: bind conflict' >&2
exit 1
`
	if err := os.WriteFile(binary, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUI_XRAY_PATH", binary)
	t.Setenv("SUI_XRAY_CONFIG", filepath.Join(dir, "test.json"))
	xray := NewXrayRuntime(nil)
	defer xray.Stop()
	if err := xray.Start([]byte("{}")); err == nil || !strings.Contains(err.Error(), "bind conflict") || xray.IsRunning() {
		t.Fatalf("expected a delayed listener failure, got %v", err)
	}
}

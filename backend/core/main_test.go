package core

import (
	"testing"

	"github.com/Hhz0823/1s-ui/logger"

	"github.com/op/go-logging"
)

func TestCoreStartRejectsInvalidConfig(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	core := NewCore()
	if err := core.Start([]byte(`{"inbounds": [`)); err == nil {
		t.Fatal("Start() accepted invalid JSON")
	}
	if core.IsRunning() {
		t.Fatal("core is running after invalid configuration")
	}
}
func TestConcurrentCoreIsolation(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	a, b := NewCore(), NewCore()
	if err := a.Start([]byte(`{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"first"}]}`)); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	if err := b.Start([]byte(`{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"second"}]}`)); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if !a.HasOutbound("first") || a.HasOutbound("second") || !b.HasOutbound("second") || b.HasOutbound("first") {
		t.Fatal("lookup crossed running core instances")
	}
	if err := a.AddOutbound([]byte(`{"type":"direct","tag":"added"}`)); err != nil {
		t.Fatal(err)
	}
	if !a.HasOutbound("added") || b.HasOutbound("added") {
		t.Fatal("edit sent to a different instance")
	}
	if err := b.Stop(); err != nil {
		t.Fatal(err)
	}
	if b.GetInstance() != nil || b.HasOutbound("second") || !a.HasOutbound("first") {
		t.Fatal("stopping one instance affected its peer")
	}
}

package logger

import (
	"strings"
	"testing"
)

func TestLogLimitAndRotation(t *testing.T) {
	t.Cleanup(func() { logBuffer, oldest = nil, 0 })
	Record("ERROR", "expired")
	Record("ERROR", "kept")
	for i := 2; i < maxLogLines; i++ {
		Record("INFO", "busy")
	}
	Record("ERROR", "latest")
	got := GetLogs(3, "error")
	if len(got) != 2 || !strings.HasSuffix(got[0], "latest") || !strings.HasSuffix(got[1], "kept") {
		t.Fatalf("unexpected log order after rotation: %v", got)
	}
	for _, n := range []int{0, 1, 10, maxLogLines} {
		if got := len(GetLogs(n, "info")); got != n {
			t.Errorf("requested %d lines, got %d", n, got)
		}
	}
}

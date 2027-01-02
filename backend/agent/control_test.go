package agent

import (
	"strings"
	"sync"
	"testing"
)

func TestLimitedBufferCapsOutputAndIsConcurrentSafe(t *testing.T) {
	buf := &limitedBuffer{limit: 64}
	var wg sync.WaitGroup
	chunk := []byte(strings.Repeat("a", 30))
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := buf.Write(chunk)
			if err != nil || n != len(chunk) {
				t.Errorf("unexpected write result: n=%d err=%v", n, err)
			}
		}()
	}
	wg.Wait()
	out := buf.String()
	if !strings.HasSuffix(out, "\n...[truncated]") {
		t.Fatalf("expected truncated marker, got %q", out)
	}
	prefix := strings.TrimSuffix(out, "\n...[truncated]")
	if len(prefix) != 64 {
		t.Fatalf("expected exact 64-byte cap, got %d", len(prefix))
	}
}

package core

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

type benchConn struct{ net.Conn }

func (benchConn) Close() error { return nil }

func BenchmarkPanelTracking(b *testing.B) {
	b.Run("session", func(b *testing.B) {
		c := NewConnTracker()
		metadata := adapter.InboundContext{Inbound: "entry"}
		b.ReportAllocs()
		for b.Loop() {
			_ = c.RoutedConnection(b.Context(), benchConn{}, metadata, nil, nil).Close()
		}
	})
	b.Run("counters", func(b *testing.B) {
		c := NewStatsTracker()
		c.tracking("entry", "exit", "alice")
		b.ReportAllocs()
		for b.Loop() {
			r, w, _ := c.tracking("entry", "exit", "alice")
			if len(r) != 4 || len(w) != 4 {
				b.Fatal("lost counters")
			}
		}
	})
	b.Run("sample256", func(b *testing.B) {
		c := NewStatsTracker()
		for i := range 256 {
			c.tracking(fmt.Sprint(i), "exit", "alice")
		}
		b.ReportAllocs()
		for b.Loop() {
			_, all := c.InboundTrafficSnapshot()
			if len(all) != 256 {
				b.Fatal("lost inbound")
			}
		}
	})
}

type closingConn struct {
	net.Conn
	tracker *ConnTracker
}

func (c closingConn) Close() error {
	_ = c.tracker.ActiveCount()
	return nil
}

func TestConnectionCloseReentry(t *testing.T) {
	tracker := NewConnTracker()
	add := func(tag string) net.Conn {
		return tracker.RoutedConnection(t.Context(), closingConn{tracker: tracker}, adapter.InboundContext{Inbound: tag}, nil, nil)
	}
	stale := add("entry")
	add("keep")
	done := make(chan bool, 1)
	go func() {
		ok := tracker.CloseConnByInbound("entry") == 1 && tracker.ActiveCount() == 1
		add("entry")
		_ = stale.Close()
		ok = ok && tracker.ActiveCount() == 2
		tracker.Reset()
		done <- ok && tracker.ActiveCount() == 0
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("stale handle changed active sessions")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("reentrant Close blocked on tracker lock")
	}
}

package core

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/logger"
	"github.com/op/go-logging"
)

// Exercise sing-box authentication and the actual tracker, including a business
// connection to exactly the same destination as the concurrent health check.
func TestLandingProbeCapacity(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	listen := func() net.Listener {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	target := listen()
	defer target.Close()
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	l := listen()
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	tracker := NewConnTracker()
	box, err := StartLandingRelay("127.0.0.1", port, "regular", "dedicated", map[string]any{"tag": "landing", "type": "direct"}, tracker)
	if err != nil {
		t.Fatal(err)
	}
	defer box.Close()
	outbound := func(key string) map[string]any {
		return map[string]any{"type": "shadowsocks", "tag": key, "server": "127.0.0.1", "server_port": port, "method": "aes-256-gcm", "password": key}
	}
	client, err := StartProbeBox([]map[string]any{outbound("regular"), outbound("dedicated")})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for i, key := range []string{"dedicated", "regular", "regular"} {
		conn, err := client.Dial(context.Background(), key, "127.0.0.1", strconv.Itoa(target.Addr().(*net.TCPAddr).Port))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err = conn.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 2)
		if _, err = io.ReadFull(conn, buf); err != nil || string(buf) != "ok" {
			t.Fatalf("echo %s %v", buf, err)
		}
		counts := tracker.RouteCounts()
		if counts[RouteTags{"entry", "landing"}] != i || counts[RouteTags{"entry", "other"}] != 0 {
			t.Fatalf("route counts: %v", counts)
		}
		if tracker.ActiveCount() != i || tracker.HealthCount() != 1 {
			t.Fatalf("want %d clients and 1 probe, got %d and %d", i, tracker.ActiveCount(), tracker.HealthCount())
		}
	}
}

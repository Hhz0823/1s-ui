package core

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type stubRelayOutbound struct {
	adapter.Outbound
	tag      string
	networks []string
	dialFn   func(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error)
	packetFn func(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error)
}

func (s *stubRelayOutbound) Tag() string       { return s.tag }
func (s *stubRelayOutbound) Network() []string { return s.networks }
func (s *stubRelayOutbound) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	if s.dialFn != nil {
		return s.dialFn(ctx, network, dest)
	}
	a, b := net.Pipe()
	_ = b.Close()
	return a, nil
}
func (s *stubRelayOutbound) ListenPacket(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error) {
	if s.packetFn != nil {
		return s.packetFn(ctx, dest)
	}
	return net.ListenPacket("udp4", "127.0.0.1:0")
}

func drainCheck(ch chan struct{}) int {
	n := 0
	for {
		select {
		case <-ch:
			n++
		default:
			return n
		}
	}
}

func TestRelayDialTemporaryAvoidanceAndRecovery(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	getNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	var fastFail atomic.Bool
	fastFail.Store(true)
	var fastAttempts, slowAttempts atomic.Int32

	fastOut := &stubRelayOutbound{
		tag:      "fast",
		networks: []string{N.NetworkTCP, N.NetworkUDP},
		dialFn: func(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
			fastAttempts.Add(1)
			if fastFail.Load() {
				return nil, errors.New("relay down")
			}
			a, b := net.Pipe()
			_ = b.Close()
			return a, nil
		},
	}
	slowOut := &stubRelayOutbound{
		tag:      "slow",
		networks: []string{N.NetworkTCP, N.NetworkUDP},
		dialFn: func(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
			slowAttempts.Add(1)
			a, b := net.Pipe()
			_ = b.Close()
			return a, nil
		},
	}

	b := &relayBalance{
		check:           make(chan struct{}, 1),
		load:            &relayLoad{counts: map[uint]int{}},
		history:         urltest.NewHistoryStorage(),
		opt:             RelayBalanceOptions{Limit: 4, Interval: 60, Paths: []RelayCandidate{{Tag: "fast", Relay: 1}, {Tag: "slow", Relay: 2}}},
		paths:           []adapter.Outbound{fastOut, slowOut},
		clock:           getNow,
		failAvoidBase:   10 * time.Second,
		failAvoidMax:    40 * time.Second,
		recheckCooldown: 2 * time.Second,
	}
	b.history.StoreURLTestHistory("fast", &adapter.URLTestHistory{Time: getNow(), Delay: 20})
	b.history.StoreURLTestHistory("slow", &adapter.URLTestHistory{Time: getNow(), Delay: 60})

	// First dial tries fast, fails, triggers b.check once, and falls back to slow.
	dest := M.ParseSocksaddr("example.com:443")
	c1, err := b.DialContext(t.Context(), N.NetworkTCP, dest)
	if err != nil {
		t.Fatalf("first dial should fail over to slow: %v", err)
	}
	_ = c1.Close()
	if fastAttempts.Load() != 1 || slowAttempts.Load() != 1 {
		t.Fatalf("attempts = fast:%d slow:%d, want 1/1", fastAttempts.Load(), slowAttempts.Load())
	}
	if got := drainCheck(b.check); got != 1 {
		t.Fatalf("b.check signals = %d, want 1", got)
	}

	// Subsequent connections must go straight to slow without re-dialing fast.
	for i := 0; i < 3; i++ {
		c, dialErr := b.DialContext(t.Context(), N.NetworkTCP, dest)
		if dialErr != nil {
			t.Fatalf("dial %d failed: %v", i, dialErr)
		}
		_ = c.Close()
	}
	if fastAttempts.Load() != 1 || slowAttempts.Load() != 4 {
		t.Fatalf("subsequent dials should avoid fast: fast=%d slow=%d", fastAttempts.Load(), slowAttempts.Load())
	}

	// A fresh successful probe after the failure restores fast immediately.
	fastFail.Store(false)
	advance(time.Second)
	b.history.StoreURLTestHistory("fast", &adapter.URLTestHistory{Time: getNow(), Delay: 20})
	b.load.Lock()
	b.lastProbeDone = getNow()
	b.clearRecoveredLocked(getNow())
	b.load.Unlock()

	c2, err := b.DialContext(t.Context(), N.NetworkTCP, dest)
	if err != nil {
		t.Fatalf("recovered fast dial failed: %v", err)
	}
	_ = c2.Close()
	if fastAttempts.Load() != 2 {
		t.Fatalf("fast was not restored after fresh probe: fast=%d", fastAttempts.Load())
	}

	// Avoidance also expires naturally after failAvoidBase even without a fresh probe.
	fastFail.Store(true)
	advance(3 * time.Second)
	c3, err := b.DialContext(t.Context(), N.NetworkTCP, dest)
	if err != nil {
		t.Fatalf("failover after second failure: %v", err)
	}
	_ = c3.Close()
	_ = drainCheck(b.check)

	fastFail.Store(false)
	advance(11 * time.Second)
	c4, err := b.DialContext(t.Context(), N.NetworkTCP, dest)
	if err != nil {
		t.Fatalf("dial after expiry failed: %v", err)
	}
	_ = c4.Close()
	if fastAttempts.Load() != 4 {
		t.Fatalf("fast should be retried after avoidance window expired: fast=%d", fastAttempts.Load())
	}
}

func TestRelayDialBadTargetDoesNotLockOutPaths(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	targetBroken := M.ParseSocksaddr("192.0.2.1:80")
	targetOK := M.ParseSocksaddr("example.com:443")

	makeOut := func(tag string) *stubRelayOutbound {
		return &stubRelayOutbound{
			tag:      tag,
			networks: []string{N.NetworkTCP},
			dialFn: func(_ context.Context, _ string, dest M.Socksaddr) (net.Conn, error) {
				if dest == targetBroken {
					return nil, errors.New("connection refused")
				}
				a, b := net.Pipe()
				_ = b.Close()
				return a, nil
			},
		}
	}

	b := &relayBalance{
		check:           make(chan struct{}, 1),
		load:            &relayLoad{counts: map[uint]int{}},
		history:         urltest.NewHistoryStorage(),
		opt:             RelayBalanceOptions{Limit: 2, Interval: 60, Paths: []RelayCandidate{{Tag: "r1", Relay: 1}, {Tag: "r2", Relay: 2}}},
		paths:           []adapter.Outbound{makeOut("r1"), makeOut("r2")},
		clock:           func() time.Time { return now },
		failAvoidBase:   15 * time.Second,
		failAvoidMax:    60 * time.Second,
		recheckCooldown: 2 * time.Second,
	}
	b.history.StoreURLTestHistory("r1", &adapter.URLTestHistory{Time: now, Delay: 15})
	b.history.StoreURLTestHistory("r2", &adapter.URLTestHistory{Time: now, Delay: 40})

	// Unreachable destination fails on both relays; coalesces into 1 recheck signal.
	if _, err := b.DialContext(t.Context(), N.NetworkTCP, targetBroken); err == nil {
		t.Fatal("expected error for unreachable target")
	}
	if got := drainCheck(b.check); got != 1 {
		t.Fatalf("expected 1 coalesced b.check signal, got %d", got)
	}

	// Next connection to a healthy destination must NOT be locked out and clears r1's failure.
	c, err := b.DialContext(t.Context(), N.NetworkTCP, targetOK)
	if err != nil {
		t.Fatalf("single bad target locked out all relays: %v", err)
	}
	_ = c.Close()

	b.load.Lock()
	_, r1StillFailed := b.failures[relayFailKey{tag: "r1", kind: N.NetworkTCP}]
	b.load.Unlock()
	if r1StillFailed {
		t.Fatal("successful dial did not clear temporary avoidance")
	}
}

func TestRelayDialCallerCancelNotMisjudged(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var slowCalled atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())

	fastOut := &stubRelayOutbound{
		tag:      "fast",
		networks: []string{N.NetworkTCP},
		dialFn: func(dctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
			cancel()
			<-dctx.Done()
			return nil, dctx.Err()
		},
	}
	slowOut := &stubRelayOutbound{
		tag:      "slow",
		networks: []string{N.NetworkTCP},
		dialFn: func(_ context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
			slowCalled.Add(1)
			a, b := net.Pipe()
			_ = b.Close()
			return a, nil
		},
	}

	load := &relayLoad{counts: map[uint]int{}}
	b := &relayBalance{
		check:   make(chan struct{}, 1),
		load:    load,
		history: urltest.NewHistoryStorage(),
		opt:     RelayBalanceOptions{Limit: 1, Interval: 60, Paths: []RelayCandidate{{Tag: "fast", Relay: 1}, {Tag: "slow", Relay: 2}}},
		paths:   []adapter.Outbound{fastOut, slowOut},
		clock:   func() time.Time { return now },
	}
	b.history.StoreURLTestHistory("fast", &adapter.URLTestHistory{Time: now, Delay: 10})
	b.history.StoreURLTestHistory("slow", &adapter.URLTestHistory{Time: now, Delay: 50})

	_, err := b.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if slowCalled.Load() != 0 {
		t.Fatal("cancelled caller must not dial backup path")
	}
	if got := drainCheck(b.check); got != 0 {
		t.Fatalf("caller cancel must not trigger b.check, got %d", got)
	}
	load.Lock()
	count := load.counts[1]
	_, avoided := b.failures[relayFailKey{tag: "fast", kind: N.NetworkTCP}]
	load.Unlock()
	if count != 0 || avoided {
		t.Fatalf("caller cancel leaked cap=%d or avoided=%v", count, avoided)
	}
}

func TestRelayDialRespectsCapacityAndSplitConstraints(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var udpAttempts atomic.Int32

	tcpOut := &stubRelayOutbound{
		tag:      "tcp-only",
		networks: []string{N.NetworkTCP},
		dialFn: func(_ context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
			return nil, errors.New("tcp failed")
		},
	}
	udpOut := &stubRelayOutbound{
		tag:      "udp-only",
		networks: []string{N.NetworkUDP},
		packetFn: func(_ context.Context, _ M.Socksaddr) (net.PacketConn, error) {
			udpAttempts.Add(1)
			return net.ListenPacket("udp4", "127.0.0.1:0")
		},
	}

	load := &relayLoad{counts: map[uint]int{}}
	b := &relayBalance{
		check:   make(chan struct{}, 1),
		load:    load,
		history: urltest.NewHistoryStorage(),
		opt: RelayBalanceOptions{
			Limit:    1,
			Interval: 60,
			Paths: []RelayCandidate{
				{Tag: "tcp-only", Relay: 1, Network: N.NetworkTCP},
				{Tag: "udp-only", Relay: 2, Network: N.NetworkUDP},
			},
		},
		paths: []adapter.Outbound{tcpOut, udpOut},
		clock: func() time.Time { return now },
	}
	b.history.StoreURLTestHistory("tcp-only", &adapter.URLTestHistory{Time: now, Delay: 10})
	b.history.StoreURLTestHistory("udp-only", &adapter.URLTestHistory{Time: now, Delay: 20})

	// TCP failure must not cross into UDP-only path.
	if _, err := b.DialContext(t.Context(), N.NetworkTCP, M.ParseSocksaddr("example.com:443")); err == nil {
		t.Fatal("expected TCP failure")
	}
	if udpAttempts.Load() != 0 {
		t.Fatal("TCP dial crossed into UDP-only path")
	}

	// UDP still works cleanly and obeys capacity limit of 1.
	pc, err := b.ListenPacket(t.Context(), M.ParseSocksaddr("1.1.1.1:53"))
	if err != nil {
		t.Fatalf("UDP dial failed: %v", err)
	}
	if _, err := b.ListenPacket(t.Context(), M.ParseSocksaddr("1.1.1.1:53")); err == nil {
		t.Fatal("second concurrent UDP dial exceeded relay capacity limit")
	}
	_ = pc.Close()

	load.Lock()
	c1, c2 := load.counts[1], load.counts[2]
	load.Unlock()
	if c1 != 0 || c2 != 0 {
		t.Fatalf("capacity counts leaked: relay1=%d relay2=%d", c1, c2)
	}
}

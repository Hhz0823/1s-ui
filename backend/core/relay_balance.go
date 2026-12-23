package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

const (
	RelayBalanceType     = "sdwan-relays"
	relayFailAvoidBase   = 10 * time.Second
	relayFailAvoidMax    = 60 * time.Second
	relayRecheckCooldown = 2 * time.Second
)

type relayFailKey struct {
	tag  string
	kind string
}

type relayFailure struct {
	at      time.Time
	until   time.Time
	strikes int
}

type RelayCandidate struct {
	Tag     string `json:"tag"`
	Relay   uint   `json:"relay"`
	Network string `json:"network,omitempty"`
}
type RelayBalanceOptions struct {
	Paths       []RelayCandidate `json:"paths"`
	URL         string           `json:"url"`
	Interval    int              `json:"interval"`
	Limit       int              `json:"limit"`
	PacketProbe bool             `json:"packet_probe,omitempty"`
}
type RelayPathStatus struct {
	RelayCandidate
	RTT       *uint16           `json:"rtt_ms"`
	Active    int               `json:"active"`
	UDP       *uint16           `json:"udp_ms"`
	QUIC      *uint16           `json:"quic_ms"`
	Tested    int64             `json:"packet_tested_at,omitempty"`
	Sessions  map[string]uint64 `json:"sessions,omitempty"`
	Preferred []string          `json:"preferred,omitempty"`
}
type relayLoad struct {
	sync.Mutex
	counts map[uint]int
}
type relayBalance struct {
	check chan struct{}
	outbound.Adapter
	opt             RelayBalanceOptions
	ctx             context.Context
	manager         adapter.OutboundManager
	history         *urltest.HistoryStorage
	load            *relayLoad
	logger          log.ContextLogger
	paths           []adapter.Outbound
	samples         []packetSample
	sessions        map[string]map[string]uint64
	failures        map[relayFailKey]relayFailure
	recheckAt       time.Time
	lastProbeDone   time.Time
	clock           func() time.Time
	failAvoidBase   time.Duration
	failAvoidMax    time.Duration
	recheckCooldown time.Duration
}

func newRelayBalance(ctx context.Context, _ adapter.Router, logger log.ContextLogger, tag string, opt RelayBalanceOptions) (adapter.Outbound, error) {
	if opt.Limit < 1 || opt.Interval < 10 || opt.Interval > 1800 || len(opt.Paths) == 0 {
		return nil, errors.New("invalid relay pool options")
	}
	var deps []string
	for _, p := range opt.Paths {
		if p.Tag == "" || p.Relay == 0 || (p.Network != "" && p.Network != N.NetworkTCP && p.Network != N.NetworkUDP) || slices.Contains(deps, p.Tag) {
			return nil, errors.New("invalid relay candidate")
		}
		deps = append(deps, p.Tag)
	}
	return &relayBalance{check: make(chan struct{}, 1), Adapter: outbound.NewAdapter(RelayBalanceType, tag, []string{N.NetworkTCP, N.NetworkUDP}, deps), opt: opt, ctx: ctx, manager: service.FromContext[adapter.OutboundManager](ctx), history: service.PtrFromContext[urltest.HistoryStorage](ctx), load: service.PtrFromContext[relayLoad](ctx), logger: logger}, nil
}
func (b *relayBalance) now() time.Time {
	if b.clock != nil {
		return b.clock()
	}
	return time.Now()
}
func (b *relayBalance) avoidBase() time.Duration {
	if b.failAvoidBase > 0 {
		return b.failAvoidBase
	}
	return relayFailAvoidBase
}
func (b *relayBalance) avoidMax() time.Duration {
	maxAvoid := b.failAvoidMax
	if maxAvoid <= 0 {
		maxAvoid = relayFailAvoidMax
	}
	if base := b.avoidBase(); maxAvoid < base {
		return base
	}
	return maxAvoid
}
func (b *relayBalance) recheckWait() time.Duration {
	if b.recheckCooldown > 0 {
		return b.recheckCooldown
	}
	return relayRecheckCooldown
}
func (b *relayBalance) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateStart:
		if b.opt.PacketProbe {
			b.samples = make([]packetSample, len(b.opt.Paths))
		}
		for _, p := range b.opt.Paths {
			o, ok := b.manager.Outbound(p.Tag)
			if !ok {
				return fmt.Errorf("missing relay path %q", p.Tag)
			}
			b.paths = append(b.paths, o)
		}
	case adapter.StartStateStarted:
		ctx, cancel := context.WithCancel(b.ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			interval := time.Duration(b.opt.Interval) * time.Second
			tick := time.NewTicker(interval)
			defer tick.Stop()
			for {
				var probes sync.WaitGroup
				if b.opt.PacketProbe {
					probes.Go(func() { b.probePackets(ctx) })
				}
				group.URLTestOutbounds(ctx, b.manager, b.history, b.logger, b.paths, b.opt.URL, interval, true)
				probes.Wait()
				if b.load != nil {
					b.load.Lock()
					b.lastProbeDone = b.now()
					b.clearRecoveredLocked(b.lastProbeDone)
					b.load.Unlock()
				}
				select {
				case <-ctx.Done():
					return
				case <-b.check:
				case <-tick.C:
				}
			}
		}()
		scope.Add(func() error { cancel(); <-done; return nil })
	}
	return nil
}
func (b *relayBalance) rttAt(tag string, now time.Time) *uint16 {
	if b.history == nil {
		return nil
	}
	h := b.history.LoadURLTestHistory(tag)
	if h == nil || now.Sub(h.Time) > time.Duration(2*b.opt.Interval)*time.Second+15*time.Second {
		return nil
	}
	v := h.Delay
	return &v
}
func (b *relayBalance) rtt(tag string) *uint16 {
	return b.rttAt(tag, b.now())
}
func (b *relayBalance) sampleAt(i int, now time.Time) packetSample {
	if i < 0 || i >= len(b.samples) || now.Sub(b.samples[i].at) > time.Duration(2*b.opt.Interval+15)*time.Second {
		return packetSample{}
	}
	return b.samples[i]
}
func (b *relayBalance) pathIndex(tag string) int {
	for i, p := range b.opt.Paths {
		if p.Tag == tag {
			return i
		}
	}
	return -1
}

// isRecoveredByProbeLocked reports whether a probe completed after a dial
// failure and confirmed the path works for the requested traffic kind.
func (b *relayBalance) isRecoveredByProbeLocked(i int, kind string, f relayFailure, now time.Time) bool {
	if i < 0 || i >= len(b.opt.Paths) {
		return false
	}
	network := kind
	if kind == C.ProtocolQUIC {
		network = N.NetworkUDP
	}
	if network == N.NetworkUDP && b.opt.PacketProbe {
		s := b.sampleAt(i, now)
		if !s.at.After(f.at) {
			return false
		}
		if kind == C.ProtocolQUIC {
			return s.quic != nil
		}
		return s.udp != nil
	}
	if b.history == nil {
		return false
	}
	h := b.history.LoadURLTestHistory(b.opt.Paths[i].Tag)
	return h != nil && h.Time.After(f.at)
}

func (b *relayBalance) isAvoidedLocked(i int, kind string, now time.Time) bool {
	if len(b.failures) == 0 {
		return false
	}
	f, ok := b.failures[relayFailKey{tag: b.opt.Paths[i].Tag, kind: kind}]
	if !ok || !now.Before(f.until) {
		return false
	}
	return !b.isRecoveredByProbeLocked(i, kind, f, now)
}

func (b *relayBalance) clearRecoveredLocked(now time.Time) {
	for key, f := range b.failures {
		idx := b.pathIndex(key.tag)
		if idx < 0 || b.isRecoveredByProbeLocked(idx, key.kind, f, now) {
			delete(b.failures, key)
		}
	}
}

func (b *relayBalance) triggerRecheckLocked(now time.Time, newFailure bool) {
	if b.check == nil {
		return
	}
	cooldown := b.recheckWait()
	if b.recheckAt.IsZero() || now.Sub(b.recheckAt) >= cooldown || (newFailure && !b.lastProbeDone.Before(b.recheckAt)) {
		b.recheckAt = now
		select {
		case b.check <- struct{}{}:
		default:
		}
	}
}

func (b *relayBalance) recordDialFailure(tag, kind string) {
	now := b.now()
	b.load.Lock()
	defer b.load.Unlock()
	if b.failures == nil {
		b.failures = make(map[relayFailKey]relayFailure)
	}
	key := relayFailKey{tag: tag, kind: kind}
	idx := b.pathIndex(tag)
	prev, exists := b.failures[key]
	recovered := exists && idx >= 0 && b.isRecoveredByProbeLocked(idx, kind, prev, now)
	wasAvoided := exists && now.Before(prev.until) && !recovered
	maxAvoid := b.avoidMax()
	strikes := 1
	if exists && !recovered && now.Sub(prev.at) <= 2*maxAvoid {
		strikes = prev.strikes + 1
	}
	avoid := b.avoidBase()
	for k := 1; k < strikes && avoid < maxAvoid; k++ {
		avoid *= 2
	}
	if avoid > maxAvoid {
		avoid = maxAvoid
	}
	b.failures[key] = relayFailure{at: now, until: now.Add(avoid), strikes: strikes}
	b.triggerRecheckLocked(now, !wasAvoided)
}

// Rank within the requested traffic class. Keep the payload protocol intact.
// A failed public probe is not proof that every destination is unreachable:
// prefer another successful datagram test, then a healthy UDP-capable chain.
// Paths with a recent dial failure are temporarily demoted rather than banned,
// so healthy alternatives win immediately while a single unreachable target
// cannot lock out every relay.
func (b *relayBalance) best(kind string, skip map[string]bool) int {
	index, tier, lowest := -1, 3, uint16(0)
	network := kind
	if kind == C.ProtocolQUIC {
		network = N.NetworkUDP
	}
	now := b.now()
	bestAvoided := true
	for i, p := range b.opt.Paths {
		if (p.Network != "" && p.Network != network) || skip[p.Tag] || b.load.counts[p.Relay] >= b.opt.Limit || !slices.Contains(b.paths[i].Network(), network) {
			continue
		}
		r, rank := b.rttAt(p.Tag, now), 0
		if network == N.NetworkUDP && b.opt.PacketProbe {
			s := b.sampleAt(i, now)
			primary, alt := s.udp, s.quic
			if kind == C.ProtocolQUIC {
				primary, alt = alt, primary
			}
			switch {
			case primary != nil:
				r = primary
			case alt != nil:
				r, rank = alt, 1
			default:
				rank = 2
			}
		}
		if r == nil {
			continue
		}
		avoided := b.isAvoidedLocked(i, kind, now)
		if index < 0 || (!avoided && bestAvoided) || (avoided == bestAvoided && (rank < tier || (rank == tier && *r < lowest))) {
			index, bestAvoided, tier, lowest = i, avoided, rank, *r
		}
	}
	return index
}

// Reserve before dialing so all protocols and landings share the physical cap.
func (b *relayBalance) reserve(kind string, skip map[string]bool) (adapter.Outbound, uint, func()) {
	b.load.Lock()
	defer b.load.Unlock()
	index := b.best(kind, skip)
	if index < 0 {
		return nil, 0, nil
	}
	id := b.opt.Paths[index].Relay
	b.load.counts[id]++
	return b.paths[index], id, sync.OnceFunc(func() { b.load.Lock(); b.load.counts[id]--; b.load.Unlock() })
}
func relayDial[T any](ctx context.Context, b *relayBalance, network string, dial func(adapter.Outbound) (T, error), wrap func(T, func()) T) (zero T, err error) {
	var tried map[string]bool
	for ctx.Err() == nil {
		out, _, release := b.reserve(network, tried)
		if out == nil {
			if err == nil {
				err = errors.New("no healthy relay with available capacity for this landing")
			}
			return
		}
		var conn T
		conn, err = dial(out)
		if err == nil {
			b.load.Lock()
			if b.sessions == nil {
				b.sessions = make(map[string]map[string]uint64)
			}
			if b.sessions[out.Tag()] == nil {
				b.sessions[out.Tag()] = make(map[string]uint64)
			}
			b.sessions[out.Tag()][network]++
			delete(b.failures, relayFailKey{tag: out.Tag(), kind: network})
			b.load.Unlock()
			return wrap(conn, release), nil
		}
		release()
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if !errors.Is(err, context.Canceled) {
			b.recordDialFailure(out.Tag(), network)
		}
		if tried == nil {
			tried = map[string]bool{}
		}
		tried[out.Tag()] = true
	}
	return zero, ctx.Err()
}

type relayConn struct {
	net.Conn
	release func()
}

func (c *relayConn) Upstream() any { return c.Conn }
func (c *relayConn) Close() error  { defer c.release(); return c.Conn.Close() }

type relayPacket struct {
	net.PacketConn
	release func()
}

func (c *relayPacket) Upstream() any { return c.PacketConn }
func (c *relayPacket) Close() error  { defer c.release(); return c.PacketConn.Close() }
func (b *relayBalance) DialContext(ctx context.Context, network string, d M.Socksaddr) (net.Conn, error) {
	return relayDial(ctx, b, trafficKind(ctx, network), func(o adapter.Outbound) (net.Conn, error) { return o.DialContext(ctx, network, d) }, func(c net.Conn, r func()) net.Conn { return &relayConn{c, r} })
}
func (b *relayBalance) ListenPacket(ctx context.Context, d M.Socksaddr) (net.PacketConn, error) {
	return relayDial(ctx, b, trafficKind(ctx, N.NetworkUDP), func(o adapter.Outbound) (net.PacketConn, error) { return o.ListenPacket(ctx, d) }, func(c net.PacketConn, r func()) net.PacketConn { return &relayPacket{c, r} })
}
func (c *Core) RelayPaths(tag string) []RelayPathStatus {
	if c == nil || !c.IsRunning() || outbound_manager == nil {
		return nil
	}
	o, _ := outbound_manager.Outbound(tag)
	b, ok := o.(*relayBalance)
	if !ok {
		return nil
	}
	b.load.Lock()
	defer b.load.Unlock()
	var rows []RelayPathStatus
	for i, p := range b.opt.Paths {
		sample := b.sample(i)
		row := RelayPathStatus{RelayCandidate: p, Sessions: maps.Clone(b.sessions[p.Tag]), RTT: b.rtt(p.Tag), Active: b.load.counts[p.Relay], UDP: sample.udp, QUIC: sample.quic}
		if !sample.at.IsZero() {
			row.Tested = sample.at.Unix()
		}
		rows = append(rows, row)
	}
	for _, kind := range []string{N.NetworkTCP, N.NetworkUDP, C.ProtocolQUIC} {
		if i := b.best(kind, nil); i >= 0 {
			rows[i].Preferred = append(rows[i].Preferred, kind)
		}
	}
	return rows
}

func (c *Core) RequestRelayTest(tag string) bool {
	if c == nil || !c.IsRunning() || outbound_manager == nil {
		return false
	}
	o, _ := outbound_manager.Outbound(tag)
	if b, ok := o.(*relayBalance); ok {
		select {
		case b.check <- struct{}{}:
		default:
		}
		return true
	}
	return false
}

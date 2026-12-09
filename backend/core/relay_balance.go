package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

const RelayBalanceType = "sdwan-relays"

type RelayCandidate struct {
	Tag   string `json:"tag"`
	Relay uint   `json:"relay"`
}
type RelayBalanceOptions struct {
	Paths    []RelayCandidate `json:"paths"`
	URL      string           `json:"url"`
	Interval int              `json:"interval"`
	Limit    int              `json:"limit"`
}
type RelayPathStatus struct {
	RelayCandidate
	RTT    *uint16 `json:"rtt_ms"`
	Active int     `json:"active"`
}
type relayLoad struct {
	sync.Mutex
	counts map[uint]int
}
type relayBalance struct {
	check chan struct{}
	outbound.Adapter
	opt     RelayBalanceOptions
	ctx     context.Context
	manager adapter.OutboundManager
	history *urltest.HistoryStorage
	load    *relayLoad
	logger  log.ContextLogger
	paths   []adapter.Outbound
}

func newRelayBalance(ctx context.Context, _ adapter.Router, logger log.ContextLogger, tag string, opt RelayBalanceOptions) (adapter.Outbound, error) {
	if opt.Limit < 1 || opt.Interval < 10 || opt.Interval > 1800 || len(opt.Paths) == 0 {
		return nil, errors.New("invalid relay pool options")
	}
	var deps []string
	for _, p := range opt.Paths {
		if p.Tag == "" || p.Relay == 0 || slices.Contains(deps, p.Tag) {
			return nil, errors.New("invalid relay candidate")
		}
		deps = append(deps, p.Tag)
	}
	return &relayBalance{check: make(chan struct{}, 1), Adapter: outbound.NewAdapter(RelayBalanceType, tag, []string{N.NetworkTCP, N.NetworkUDP}, deps), opt: opt, ctx: ctx, manager: service.FromContext[adapter.OutboundManager](ctx), history: service.PtrFromContext[urltest.HistoryStorage](ctx), load: service.PtrFromContext[relayLoad](ctx), logger: logger}, nil
}
func (b *relayBalance) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateStart:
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
				group.URLTestOutbounds(ctx, b.manager, b.history, b.logger, b.paths, b.opt.URL, interval, true)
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
func (b *relayBalance) rtt(tag string) *uint16 {
	h := b.history.LoadURLTestHistory(tag)
	if h == nil || time.Since(h.Time) > time.Duration(2*b.opt.Interval)*time.Second+15*time.Second {
		return nil
	}
	v := h.Delay
	return &v
}

// Reserve before dialing so concurrent arrivals see each other's load, including
// connections using another protocol or landing on the same physical relay.
func (b *relayBalance) reserve(network string, skip map[uint]bool) (adapter.Outbound, uint, func()) {
	b.load.Lock()
	defer b.load.Unlock()
	var best *uint16
	index := -1
	for i, p := range b.opt.Paths {
		if skip[p.Relay] || b.load.counts[p.Relay] >= b.opt.Limit || !slices.Contains(b.paths[i].Network(), network) {
			continue
		}
		r := b.rtt(p.Tag)
		if r != nil && (best == nil || *r < *best) {
			index = i
			best = r
		}
	}
	if index < 0 {
		return nil, 0, nil
	}
	id := b.opt.Paths[index].Relay
	b.load.counts[id]++
	return b.paths[index], id, sync.OnceFunc(func() { b.load.Lock(); b.load.counts[id]--; b.load.Unlock() })
}
func relayDial[T any](ctx context.Context, b *relayBalance, network string, dial func(adapter.Outbound) (T, error), wrap func(T, func()) T) (zero T, err error) {
	var tried map[uint]bool
	for ctx.Err() == nil {
		out, id, release := b.reserve(network, tried)
		if out == nil {
			if err == nil {
				err = errors.New("no healthy relay with available capacity for this landing")
			}
			return
		}
		var conn T
		conn, err = dial(out)
		if err == nil {
			return wrap(conn, release), nil
		}
		release()
		if tried == nil {
			tried = map[uint]bool{}
		}
		tried[id] = true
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
	return relayDial(ctx, b, N.NetworkName(network), func(o adapter.Outbound) (net.Conn, error) { return o.DialContext(ctx, network, d) }, func(c net.Conn, r func()) net.Conn { return &relayConn{c, r} })
}
func (b *relayBalance) ListenPacket(ctx context.Context, d M.Socksaddr) (net.PacketConn, error) {
	return relayDial(ctx, b, N.NetworkUDP, func(o adapter.Outbound) (net.PacketConn, error) { return o.ListenPacket(ctx, d) }, func(c net.PacketConn, r func()) net.PacketConn { return &relayPacket{c, r} })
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
	for _, p := range b.opt.Paths {
		rows = append(rows, RelayPathStatus{p, b.rtt(p.Tag), b.load.counts[p.Relay]})
	}
	return rows
}

func (c *Core) RequestRelayTest(tag string) {
	if c == nil || !c.IsRunning() || outbound_manager == nil {
		return
	}
	o, _ := outbound_manager.Outbound(tag)
	if b, ok := o.(*relayBalance); ok {
		select {
		case b.check <- struct{}{}:
		default:
		}
	}
}

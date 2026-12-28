//go:build with_onecore && !openwrt_lite

package xengine

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/xtls/xray-core/common/buf"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/net/cnc"
	"github.com/xtls/xray-core/common/session"
	xray "github.com/xtls/xray-core/core"
	xo "github.com/xtls/xray-core/features/outbound"
)

type fromSingBox struct{}

type xrayOptions struct {
	Outbound string             `json:"outbound"`
	Network  option.NetworkList `json:"network,omitempty"`
}

type xrayDialer struct {
	outbound.Adapter
	target string
	slot   *Slot
}

func Register(ctx context.Context) {
	registry := service.FromContext[adapter.OutboundRegistry](ctx).(*outbound.Registry)
	outbound.Register(registry, "xray", func(ctx context.Context, _ adapter.Router, _ log.ContextLogger, tag string, opts xrayOptions) (adapter.Outbound, error) {
		if tag == "" || strings.TrimSpace(opts.Outbound) == "" {
			return nil, errors.New("xray bridge requires tag and outbound")
		}
		return &xrayDialer{outbound.NewAdapter("xray", tag, opts.Network.Build(), nil), opts.Outbound, service.PtrFromContext[Slot](ctx)}, nil
	})
}

func (d *xrayDialer) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	if len(session.OutboundsFromContext(ctx)) != 0 {
		return nil, errors.New("recursive Xray bridge")
	}
	if d.slot == nil || !dest.IsValid() || dest.Port == 0 || !slices.Contains(d.Network(), network) {
		return nil, errors.New("invalid Xray bridge destination or network")
	}
	running := d.slot.Load()
	if running == nil {
		return nil, errors.New("Xray engine is stopped")
	}
	inst := running.Closer.(*xray.Instance)
	h := inst.GetFeature(xo.ManagerType()).(xo.Manager).GetHandler(d.target)
	if b, ok := h.(*exitHandler); h == nil || ok && b.target != "" {
		return nil, errors.New("native Xray exit not available")
	}
	// Use a private session for the forced tag. Xray consumes it on dispatch.
	ctx = context.WithValue(ctx, fromSingBox{}, true)
	ctx = session.ContextWithContent(ctx, &session.Content{})
	ctx = session.SetForcedOutboundTagToContext(ctx, d.target)
	inbound := &session.Inbound{Tag: d.Tag(), Name: "sing-box"}
	addr := xrayAddress(dest)
	target := xnet.TCPDestination(addr, xnet.Port(dest.Port))
	if network == "udp" {
		target.Network = xnet.Network_UDP
	}
	if metadata := adapter.ContextFrom(ctx); metadata != nil {
		inbound.Tag, inbound.Name = metadata.Inbound, metadata.InboundType
		if src := metadata.Source; src.IsValid() {
			inbound.Source = xnet.Destination{Network: target.Network, Address: xrayAddress(src), Port: xnet.Port(src.Port)}
		}
	}
	return xray.Dial(session.ContextWithInbound(ctx, inbound), inst, target)
}

func (d *xrayDialer) ListenPacket(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error) {
	conn, err := d.DialContext(ctx, "udp", dest)
	if err != nil {
		return nil, err
	}
	c, ok := conn.(*cnc.Connection)
	if !ok {
		conn.Close()
		return nil, errors.New("Xray does not expose packet addresses")
	}
	return &xrayPacketConn{Connection: c, peer: dest}, nil
}

// A plain net.Conn discards UDP metadata. Use the same multi-buffer transport
// as Xray's native handlers so each packet retains its own source and target.
type xrayPacketConn struct {
	*cnc.Connection
	peer    M.Socksaddr
	mu      sync.Mutex
	pending buf.MultiBuffer
}

func (p *xrayPacketConn) ReadFrom(data []byte) (int, net.Addr, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.pending) == 0 {
		batch, err := p.ReadMultiBuffer()
		if err != nil {
			buf.ReleaseMulti(batch)
			return 0, nil, err
		}
		p.pending = batch
	}
	rest, b := buf.SplitFirst(p.pending)
	p.pending = rest
	defer b.Release()
	from := p.peer
	if b.UDP != nil {
		from = endpoint(*b.UDP)
	}
	var addr net.Addr = from
	if from.IsIP() {
		addr = from.UDPAddr()
	}
	return copy(data, b.Bytes()), addr, nil
}

func (p *xrayPacketConn) WriteTo(data []byte, addr net.Addr) (int, error) {
	to := M.SocksaddrFromNet(addr)
	if !to.IsValid() || to.Port == 0 || len(data) > 65535 {
		return 0, errors.New("invalid UDP packet destination or length")
	}
	d := xnet.UDPDestination(xrayAddress(to), xnet.Port(to.Port))
	b := buf.NewWithSize(int32(max(len(data), 1)))
	n, err := b.Write(data)
	if err != nil || n != len(data) {
		b.Release()
		return 0, io.ErrShortWrite
	}
	b.UDP = &d
	if err = p.WriteMultiBuffer(buf.MultiBuffer{b}); err != nil {
		return 0, err
	}
	return n, nil
}

func (p *xrayPacketConn) Close() error {
	err := p.Connection.Close()
	p.mu.Lock()
	p.pending = buf.ReleaseMulti(p.pending)
	p.mu.Unlock()
	return err
}

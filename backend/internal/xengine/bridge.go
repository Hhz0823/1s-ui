//go:build with_onecore && !openwrt_lite

package xengine

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/xtls/xray-core/common"
	"github.com/xtls/xray-core/common/buf"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/common/signal"
	"github.com/xtls/xray-core/common/task"
	"github.com/xtls/xray-core/features/outbound"
	"github.com/xtls/xray-core/features/policy"
	"github.com/xtls/xray-core/transport"
)

// Resolve on each dispatch, never keep a dialer across a sing-box reload.
type Lookup func(string) (adapter.Outbound, bool)

type exitHandler struct {
	outbound.Handler
	ctx    context.Context
	cancel context.CancelFunc
	policy policy.Manager
	target string
	lookup Lookup
	active atomic.Int64
}

func (h *exitHandler) Close() error {
	h.cancel()
	return h.Handler.Close()
}

func (h *exitHandler) Dispatch(ctx context.Context, link *transport.Link) {
	if h.target == "" {
		if ctx.Value(fromSingBox{}) == nil { // Already counted by the sing-box tracker.
			h.active.Add(1)
			defer h.active.Add(-1)
		}
		h.Handler.Dispatch(ctx, link)
		return
	}
	defer common.Interrupt(link.Reader)
	if err := h.forward(ctx, link); err != nil {
		session.SubmitOutboundErrorToOriginator(ctx, err)
		common.Interrupt(link.Writer)
	} else {
		common.Close(link.Writer)
	}
}

func endpoint(dest xnet.Destination) M.Socksaddr {
	if dest.Address == nil {
		return M.Socksaddr{}
	}
	port := uint16(dest.Port)
	if dest.Address.Family().IsIP() {
		return M.SocksaddrFrom(M.AddrFromIP(dest.Address.IP()), port)
	}
	return M.Socksaddr{Fqdn: dest.Address.Domain(), Port: port}
}

func xrayAddress(addr M.Socksaddr) xnet.Address {
	if addr.IsIP() {
		return xnet.IPAddress(addr.Addr.AsSlice())
	}
	return xnet.ParseAddress(addr.Fqdn)
}

func (h *exitHandler) forward(ctx context.Context, link *transport.Link) error {
	chain := session.OutboundsFromContext(ctx)
	if len(chain) == 0 {
		return errors.New("missing Xray target")
	}
	ob := chain[len(chain)-1]
	network := ob.Target.Network.SystemString()
	dest := endpoint(ob.Target)
	out, ok := h.lookup(h.target)
	if !ok || !dest.IsValid() || !slices.Contains(out.Network(), network) {
		return errors.New("unavailable sing-box exit or unsupported network")
	}
	meta := adapter.InboundContext{Network: network, Destination: dest, Outbound: h.target}
	var level uint32
	if in := session.InboundFromContext(ctx); in != nil {
		meta.Inbound = in.Tag
		meta.Source = endpoint(in.Source)
		if in.User != nil {
			level = in.User.Level
		}
	}
	ctx, cancel := context.WithCancel(adapter.WithContext(ctx, &meta))
	defer cancel()
	stop := context.AfterFunc(h.ctx, cancel)
	defer stop()
	if h.ctx.Err() != nil {
		return context.Canceled
	}
	timeouts := h.policy.ForLevel(level).Timeouts
	timer := signal.CancelAfterInactivity(ctx, cancel, timeouts.ConnectionIdle)
	defer timer.SetTimeout(0)
	var reader buf.Reader
	var writer buf.Writer
	var halfClose func() error
	switch ob.Target.Network {
	case xnet.Network_TCP:
		conn, err := out.DialContext(ctx, network, dest)
		if err != nil {
			return err
		}
		defer conn.Close()
		reader, writer = buf.NewReader(conn), buf.NewWriter(conn)
		if c, ok := conn.(interface{ CloseWrite() error }); ok {
			halfClose = c.CloseWrite
		}
	case xnet.Network_UDP:
		conn, err := out.ListenPacket(ctx, dest)
		if err != nil {
			return err
		}
		defer conn.Close()
		packets := &udpBridge{conn, dest}
		reader, writer = packets, packets
		if ob.OriginalTarget.Address != nil && ob.OriginalTarget.Address != ob.Target.Address {
			link = &transport.Link{
				Reader: &buf.EndpointOverrideReader{Reader: link.Reader, Dest: ob.Target.Address, OriginalDest: ob.OriginalTarget.Address},
				Writer: &buf.EndpointOverrideWriter{Writer: link.Writer, Dest: ob.Target.Address, OriginalDest: ob.OriginalTarget.Address},
			}
		}
	default:
		return errors.New("unsupported bridge network")
	}
	h.active.Add(1)
	defer h.active.Add(-1)
	return task.Run(ctx, func() error {
		defer timer.SetTimeout(timeouts.DownlinkOnly)
		if err := buf.Copy(link.Reader, writer, buf.UpdateActivity(timer)); err != nil {
			return err
		}
		if halfClose != nil {
			return halfClose()
		}
		return nil
	}, func() error {
		defer timer.SetTimeout(timeouts.UplinkOnly)
		if err := buf.Copy(reader, link.Writer, buf.UpdateActivity(timer)); err != nil {
			return err
		}
		return common.Close(link.Writer)
	})
}

// Preserve one Xray packet per datagram, including the per-packet address
// carried by XUDP and multi-destination SOCKS associations.
type udpBridge struct {
	net.PacketConn
	dest M.Socksaddr
}

func (p *udpBridge) WriteMultiBuffer(mb buf.MultiBuffer) error {
	defer buf.ReleaseMulti(mb)
	for _, b := range mb {
		d := p.dest
		if b.UDP != nil {
			d = endpoint(*b.UDP)
		}
		if !d.IsValid() {
			return errors.New("invalid UDP target")
		}
		var addr net.Addr = d
		if d.IsIP() {
			addr = d.UDPAddr()
		}
		n, err := p.WriteTo(b.Bytes(), addr)
		if err != nil {
			return err
		}
		if n != len(b.Bytes()) {
			return io.ErrShortWrite
		}
	}
	return nil
}

func (p *udpBridge) ReadMultiBuffer() (buf.MultiBuffer, error) {
	b := buf.NewWithSize(65536)
	n, addr, err := p.ReadFrom(b.Extend(65536))
	if err != nil {
		b.Release()
		return nil, err
	}
	b.Resize(0, int32(n))
	from := M.SocksaddrFromNet(addr)
	if !from.IsValid() {
		b.Release()
		return nil, errors.New("invalid UDP source")
	}
	d := xnet.UDPDestination(xrayAddress(from), xnet.Port(from.Port))
	b.UDP = &d
	return buf.MultiBuffer{b}, nil
}

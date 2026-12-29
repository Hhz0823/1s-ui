package core

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/network"
)

type ConnectionInfo struct {
	Conn       net.Conn
	PacketConn network.PacketConn
	Inbound    string
	Outbound   string
	Landing    string // actual selected member when a group owns the route
}

type ConnTracker struct {
	access      sync.Mutex
	connections map[*ConnectionInfo]struct{}
	health      *ConnTracker // Only set before starting an isolated, dual-credential DNS relay.
}

func NewConnTracker() *ConnTracker {
	return &ConnTracker{
		connections: make(map[*ConnectionInfo]struct{}),
	}
}

func (c *ConnTracker) ActiveCount() int {
	c.access.Lock()
	defer c.access.Unlock()
	return len(c.connections)
}

func (c *ConnTracker) HealthCount() int {
	if c.health == nil {
		return 0
	}
	return c.health.ActiveCount()
}

// Only aggregate authenticated, routed sessions. No client or destination
// addresses leave the tracker, and a detour through another tag is not counted.
type RouteTags struct{ Inbound, Outbound string }

func (c *ConnTracker) RouteCounts() map[RouteTags]int {
	if c == nil {
		return nil
	}
	counts := make(map[RouteTags]int)
	c.access.Lock()
	defer c.access.Unlock()
	for v := range c.connections {
		counts[RouteTags{v.Inbound, v.Outbound}]++
	}
	return counts
}

func (c *ConnTracker) LandingCounts() map[string]int {
	c.access.Lock()
	defer c.access.Unlock()
	counts := map[string]int{}
	for v := range c.connections {
		tag := v.Outbound
		if v.Landing != "" {
			tag = v.Landing
		}
		counts[tag]++
	}
	return counts
}

func (info *ConnectionInfo) close() {
	if info.Conn != nil {
		_ = info.Conn.Close()
	}
	if info.PacketConn != nil {
		_ = info.PacketConn.Close()
	}
}

func (c *ConnTracker) Reset() {
	c.access.Lock()
	old := c.connections
	c.connections = make(map[*ConnectionInfo]struct{})
	c.access.Unlock()
	// Closing a socket can block or re-enter the tracker.
	for info := range old {
		info.close()
	}
}

func (c *ConnTracker) RoutedConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) net.Conn {
	// Only the authenticated, dedicated probe account can bypass business capacity.
	if c.health != nil && metadata.User == "health" {
		c = c.health
	}
	w := &wrappedConn{Conn: conn, tracker: c}
	w.info.Conn = conn
	c.trackConnection(&w.info, metadata, matchOutbound)
	return w
}

func (c *ConnTracker) RoutedPacketConnection(ctx context.Context, conn network.PacketConn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) network.PacketConn {
	// Only the authenticated, dedicated probe account can bypass business capacity.
	if c.health != nil && metadata.User == "health" {
		c = c.health
	}
	w := &wrappedPacketConn{PacketConn: conn, tracker: c}
	w.info.PacketConn = conn
	c.trackConnection(&w.info, metadata, matchOutbound)
	return w
}

// Raw TUN flows are managed by the core; the panel tracks socket connections.
func (c *ConnTracker) RoutedFlow(context.Context, adapter.InboundContext, adapter.Rule, adapter.Outbound) tun.FlowTracker {
	return nil
}

func (c *ConnTracker) CloseConnByInbound(inbound string) int {
	var closing []*ConnectionInfo
	c.access.Lock()
	for info := range c.connections {
		if info.Inbound == inbound {
			delete(c.connections, info)
			closing = append(closing, info)
		}
	}
	c.access.Unlock()
	for _, info := range closing {
		info.close()
	}
	return len(closing)
}

// A connection is identified only inside this tracker. Its wrapper already
// owns a stable address for both registration and removal.
func (c *ConnTracker) trackConnection(info *ConnectionInfo, meta adapter.InboundContext, out adapter.Outbound) {
	info.Inbound = meta.Inbound
	if out != nil {
		info.Outbound = out.Tag()
	}
	if chain := meta.OutboundChain; len(chain) > 0 && chain[len(chain)-1] != nil {
		info.Landing = chain[len(chain)-1].Tag()
	}
	c.access.Lock()
	c.connections[info] = struct{}{}
	c.access.Unlock()
}

func (c *ConnTracker) untrackConnection(info *ConnectionInfo) {
	c.access.Lock()
	delete(c.connections, info)
	c.access.Unlock()
}

// shouldUntrackIOErr reports whether err indicates the connection is done (peer closed, reset, etc.).
func shouldUntrackIOErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return !ne.Temporary()
	}
	return true
}

type wrappedConn struct {
	net.Conn
	tracker     *ConnTracker
	info        ConnectionInfo
	untrackOnce sync.Once
}

func (w *wrappedConn) doUntrack() {
	w.untrackOnce.Do(func() {
		w.tracker.untrackConnection(&w.info)
	})
}

func (w *wrappedConn) Read(b []byte) (int, error) {
	n, err := w.Conn.Read(b)
	if shouldUntrackIOErr(err) {
		w.doUntrack()
	}
	return n, err
}

func (w *wrappedConn) Write(b []byte) (int, error) {
	n, err := w.Conn.Write(b)
	if err != nil && shouldUntrackIOErr(err) {
		w.doUntrack()
	}
	return n, err
}

func (w *wrappedConn) Close() error {
	w.doUntrack()
	return w.Conn.Close()
}

func (w *wrappedConn) Upstream() any {
	return w.Conn
}

type wrappedPacketConn struct {
	network.PacketConn
	tracker     *ConnTracker
	info        ConnectionInfo
	untrackOnce sync.Once
}

func (w *wrappedPacketConn) doUntrack() {
	w.untrackOnce.Do(func() {
		w.tracker.untrackConnection(&w.info)
	})
}

func (w *wrappedPacketConn) ReadPacket(buffer *buf.Buffer) (destination M.Socksaddr, err error) {
	dest, err := w.PacketConn.ReadPacket(buffer)
	if shouldUntrackIOErr(err) {
		w.doUntrack()
	}
	return dest, err
}

func (w *wrappedPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	err := w.PacketConn.WritePacket(buffer, destination)
	if err != nil && shouldUntrackIOErr(err) {
		w.doUntrack()
	}
	return err
}

func (w *wrappedPacketConn) Close() error {
	w.doUntrack()
	return w.PacketConn.Close()
}

func (w *wrappedPacketConn) Upstream() any {
	return w.PacketConn
}

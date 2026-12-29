package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	stdAtomic "sync/atomic"
	"time"

	"github.com/Hhz0823/1s-ui/database/model"

	"github.com/sagernet/sing-box/adapter"
	tun "github.com/sagernet/sing-tun"
	SAtomic "github.com/sagernet/sing/common/atomic"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/network"
	"golang.org/x/time/rate"
)

const limiterBurst = 64 * 1024

type Counter struct {
	read, write SAtomic.Int64
}

type inboundCounter struct {
	Counter
	totalRead, totalWrite SAtomic.Int64
}

// InboundBandwidthLimit holds every per-inbound limit the tracker enforces.
type InboundBandwidthLimit struct {
	Upload   int64
	Download int64
	// QuotaEnabled turns on the traffic cap; QuotaRemaining is the number of
	// bytes (upload + download) the inbound may still pass.
	QuotaEnabled   bool
	QuotaRemaining int64
	// MaxIPs caps the distinct source IPs with open connections.
	MaxIPs int
}

func (l InboundBandwidthLimit) empty() bool {
	return l.Upload <= 0 && l.Download <= 0 && !l.QuotaEnabled && l.MaxIPs <= 0
}

var (
	ErrInboundTrafficExhausted = errors.New("inbound monthly traffic limit reached")
	ErrInboundIPLimit          = errors.New("inbound client IP limit reached")
)

type InboundTrafficSnapshot struct {
	UploadBPS       int64
	DownloadBPS     int64
	UploadPending   int64
	DownloadPending int64
	UploadSession   int64
	DownloadSession int64
	UploadLimit     int64
	DownloadLimit   int64
}

type trafficTotals struct {
	upload   int64
	download int64
}

type inboundLimiter struct {
	upload        stdAtomic.Pointer[rate.Limiter]
	download      stdAtomic.Pointer[rate.Limiter]
	uploadLimit   stdAtomic.Int64
	downloadLimit stdAtomic.Int64

	quotaEnabled stdAtomic.Bool
	quota        stdAtomic.Int64

	maxIPs   stdAtomic.Int64
	ipAccess sync.Mutex
	ips      map[netip.Addr]int
}

func (l *inboundLimiter) set(limit InboundBandwidthLimit) {
	// Keep the running token buckets when a periodic sync repeats the same rate.
	if l.uploadLimit.Swap(limit.Upload) != limit.Upload || (l.upload.Load() == nil) != (limit.Upload <= 0) {
		l.upload.Store(newLimiter(limit.Upload))
	}
	if l.downloadLimit.Swap(limit.Download) != limit.Download || (l.download.Load() == nil) != (limit.Download <= 0) {
		l.download.Store(newLimiter(limit.Download))
	}
	l.quota.Store(limit.QuotaRemaining)
	l.quotaEnabled.Store(limit.QuotaEnabled)
	l.maxIPs.Store(int64(limit.MaxIPs))
}

func (l *inboundLimiter) exhausted() bool {
	return l.quotaEnabled.Load() && l.quota.Load() <= 0
}

// consume charges n bytes against the traffic cap.
func (l *inboundLimiter) consume(n int) error {
	if n <= 0 || !l.quotaEnabled.Load() {
		return nil
	}
	if l.quota.Add(-int64(n)) < 0 {
		return ErrInboundTrafficExhausted
	}
	return nil
}

// acquireIP registers a connection from addr. It returns false when addr is a
// new IP and the inbound already has MaxIPs distinct IPs connected.
func (l *inboundLimiter) acquireIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	l.ipAccess.Lock()
	defer l.ipAccess.Unlock()
	if l.ips == nil {
		l.ips = make(map[netip.Addr]int)
	}
	if l.ips[addr] == 0 {
		if max := l.maxIPs.Load(); max > 0 && int64(len(l.ips)) >= max {
			return false
		}
	}
	l.ips[addr]++
	return true
}

func (l *inboundLimiter) releaseIP(addr netip.Addr) {
	if !addr.IsValid() {
		return
	}
	addr = addr.Unmap()
	l.ipAccess.Lock()
	defer l.ipAccess.Unlock()
	if l.ips[addr] <= 1 {
		delete(l.ips, addr)
		return
	}
	l.ips[addr]--
}

func (l *inboundLimiter) activeIPs() int {
	l.ipAccess.Lock()
	defer l.ipAccess.Unlock()
	return len(l.ips)
}

func newLimiter(bytesPerSecond int64) *rate.Limiter {
	if bytesPerSecond <= 0 {
		return nil
	}
	burst := int64(limiterBurst)
	if bytesPerSecond < burst {
		burst = bytesPerSecond
	}
	return rate.NewLimiter(rate.Limit(bytesPerSecond), int(burst))
}

func waitForLimit(ctx context.Context, limiter *stdAtomic.Pointer[rate.Limiter], size int) error {
	for size > 0 {
		current := limiter.Load()
		if current == nil {
			return nil
		}
		chunk := size
		if chunk > current.Burst() {
			chunk = current.Burst()
		}
		if err := current.WaitN(ctx, chunk); err != nil {
			return err
		}
		size -= chunk
	}
	return nil
}

type StatsTracker struct {
	access    sync.RWMutex
	inbounds  map[string]*inboundCounter
	outbounds map[string]*Counter
	users     map[string]*Counter
	limiters  map[string]*inboundLimiter

	snapshotAccess sync.Mutex
	lastSample     time.Time
	lastTotals     map[string]trafficTotals
	cachedBPS      map[string]trafficTotals
}

func NewStatsTracker() *StatsTracker {
	now := time.Now()
	return &StatsTracker{
		inbounds:   make(map[string]*inboundCounter),
		outbounds:  make(map[string]*Counter),
		users:      make(map[string]*Counter),
		limiters:   make(map[string]*inboundLimiter),
		lastSample: now,
		lastTotals: make(map[string]trafficTotals),
		cachedBPS:  make(map[string]trafficTotals),
	}
}

func (c *StatsTracker) Reset() {
	c.snapshotAccess.Lock()
	defer c.snapshotAccess.Unlock()
	c.access.Lock()
	c.inbounds = make(map[string]*inboundCounter)
	c.outbounds = make(map[string]*Counter)
	c.users = make(map[string]*Counter)
	c.limiters = make(map[string]*inboundLimiter)
	c.access.Unlock()

	c.lastSample = time.Now()
	c.lastTotals = make(map[string]trafficTotals)
	c.cachedBPS = make(map[string]trafficTotals)
}

func (c *StatsTracker) SetInboundLimit(tag string, limit InboundBandwidthLimit) {
	if tag == "" {
		return
	}
	if limit.empty() {
		c.RemoveInboundLimit(tag)
		return
	}
	c.access.Lock()
	limiter := c.loadOrCreateLimiter(tag)
	c.access.Unlock()
	limiter.set(limit)
}

func (c *StatsTracker) RemoveInboundLimit(tag string) {
	c.access.Lock()
	limiter := c.limiters[tag]
	delete(c.limiters, tag)
	c.access.Unlock()
	if limiter != nil {
		limiter.set(InboundBandwidthLimit{})
	}
}

func (c *StatsTracker) SyncInboundLimits(limits map[string]InboundBandwidthLimit) {
	c.access.Lock()
	states := make(map[string]*inboundLimiter, len(c.limiters)+len(limits))
	for tag, limiter := range c.limiters {
		states[tag] = limiter
		limit, exists := limits[tag]
		if !exists || limit.empty() {
			delete(c.limiters, tag)
		}
	}
	for tag, limit := range limits {
		if limit.empty() {
			continue
		}
		states[tag] = c.loadOrCreateLimiter(tag)
	}
	c.access.Unlock()
	for tag, limiter := range states {
		limiter.set(limits[tag])
	}
}

// InboundActiveIPs reports the distinct client IPs connected to each inbound
// that has an IP limit.
func (c *StatsTracker) InboundActiveIPs() map[string]int {
	c.access.RLock()
	limiters := make(map[string]*inboundLimiter, len(c.limiters))
	for tag, limiter := range c.limiters {
		limiters[tag] = limiter
	}
	c.access.RUnlock()
	result := make(map[string]int, len(limiters))
	for tag, limiter := range limiters {
		if limiter.maxIPs.Load() > 0 {
			result[tag] = limiter.activeIPs()
		}
	}
	return result
}

func (c *StatsTracker) loadOrCreateLimiter(tag string) *inboundLimiter {
	limiter := c.limiters[tag]
	if limiter == nil {
		limiter = &inboundLimiter{}
		c.limiters[tag] = limiter
	}
	return limiter
}

func (c *StatsTracker) tracking(inbound, outbound, user string) ([]*SAtomic.Int64, []*SAtomic.Int64, *inboundLimiter) {
	// Most connections reuse an existing tuple. Only insertion needs the write lock.
	c.access.RLock()
	in, out, client, limiter := c.inbounds[inbound], c.outbounds[outbound], c.users[user], c.limiters[inbound]
	c.access.RUnlock()
	if (in == nil && inbound != "") || (out == nil && outbound != "") || (client == nil && user != "") {
		c.access.Lock()
		in = ensureCounter(c.inbounds, inbound)
		out = ensureCounter(c.outbounds, outbound)
		client = ensureCounter(c.users, user)
		limiter = c.limiters[inbound]
		c.access.Unlock()
	}
	if in == nil && out == nil && client == nil {
		return nil, nil, nil
	}
	// Two disjoint slices, one allocation. Up to two inbound counters, one
	// outbound and one client per direction. Restrict capacity to avoid aliasing.
	var refs [8]*SAtomic.Int64
	reads, writes := refs[:0:4], refs[4:4:8]
	if in != nil {
		reads = append(reads, &in.read, &in.totalRead)
		writes = append(writes, &in.write, &in.totalWrite)
	}
	if out != nil {
		reads = append(reads, &out.read)
		writes = append(writes, &out.write)
	}
	if client != nil {
		reads = append(reads, &client.read)
		writes = append(writes, &client.write)
	}
	return reads, writes, limiter
}

func ensureCounter[T any](counters map[string]*T, name string) *T {
	if name == "" {
		return nil
	}
	counter := counters[name]
	if counter == nil {
		counter = new(T)
		counters[name] = counter
	}
	return counter
}

func (c *StatsTracker) RoutedConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) net.Conn {
	return c.wrapConnection(ctx, conn, metadata.Inbound, matchOutbound.Tag(), metadata.User, metadata.Source.Addr)
}

// admit applies the traffic cap and IP limit to a new connection. It returns
// the error to fail the connection with, or nil once source is registered.
func admit(limiter *inboundLimiter, source netip.Addr) error {
	if limiter.exhausted() {
		return ErrInboundTrafficExhausted
	}
	if limiter.maxIPs.Load() > 0 && !limiter.acquireIP(source) {
		return ErrInboundIPLimit
	}
	return nil
}

func (c *StatsTracker) wrapConnection(ctx context.Context, conn net.Conn, inbound, outbound, user string, source netip.Addr) net.Conn {
	readCounter, writeCounter, limiter := c.tracking(inbound, outbound, user)
	if limiter != nil {
		if err := admit(limiter, source); err != nil {
			_ = conn.Close()
			return &rejectedConn{Conn: conn, err: err}
		}
	}
	counted := bufio.NewInt64CounterConn(conn, readCounter, writeCounter)
	if limiter == nil {
		return counted
	}
	limitCtx, cancel := context.WithCancel(ctx)
	return &limitedConn{ExtendedConn: counted, limiter: limiter, ctx: limitCtx, cancel: cancel, source: sourceIfTracked(limiter, source)}
}

func (c *StatsTracker) RoutedPacketConnection(ctx context.Context, conn network.PacketConn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) network.PacketConn {
	return c.wrapPacketConnection(ctx, conn, metadata.Inbound, matchOutbound.Tag(), metadata.User, metadata.Source.Addr)
}

func (c *StatsTracker) RoutedFlow(_ context.Context, metadata adapter.InboundContext, _ adapter.Rule, outbound adapter.Outbound) tun.FlowTracker {
	read, write, _ := c.tracking(metadata.Inbound, outbound.Tag(), metadata.User)
	return &flowCounters{read: read, write: write}
}

type flowCounters struct{ read, write []*SAtomic.Int64 }

func (*flowCounters) AttachFlow(tun.FlowHandle)     {}
func (*flowCounters) FlowEstablished()              {}
func (*flowCounters) CloseFlow(tun.FlowCloseReason) {}

func (c *flowCounters) CountForward(n int) {
	for _, counter := range c.read {
		counter.Add(int64(n))
	}
}

func (c *flowCounters) CountReverse(n int) {
	for _, counter := range c.write {
		counter.Add(int64(n))
	}
}

func (c *StatsTracker) wrapPacketConnection(ctx context.Context, conn network.PacketConn, inbound, outbound, user string, source netip.Addr) network.PacketConn {
	readCounter, writeCounter, limiter := c.tracking(inbound, outbound, user)
	if limiter != nil {
		if err := admit(limiter, source); err != nil {
			_ = conn.Close()
			return &rejectedPacketConn{PacketConn: conn, err: err}
		}
	}
	counted := bufio.NewInt64CounterPacketConn(conn, readCounter, nil, writeCounter, nil)
	if limiter == nil {
		return counted
	}
	limitCtx, cancel := context.WithCancel(ctx)
	return &limitedPacketConn{PacketConn: counted, limiter: limiter, ctx: limitCtx, cancel: cancel, source: sourceIfTracked(limiter, source)}
}

// sourceIfTracked returns the address admit registered, so Close releases
// exactly what was acquired even if the IP limit changes meanwhile.
func sourceIfTracked(limiter *inboundLimiter, source netip.Addr) netip.Addr {
	if limiter.maxIPs.Load() > 0 {
		return source
	}
	return netip.Addr{}
}

type rejectedConn struct {
	net.Conn
	err error
}

func (c *rejectedConn) Read([]byte) (int, error)  { return 0, c.err }
func (c *rejectedConn) Write([]byte) (int, error) { return 0, c.err }
func (c *rejectedConn) Upstream() any             { return c.Conn }

type rejectedPacketConn struct {
	network.PacketConn
	err error
}

func (c *rejectedPacketConn) ReadPacket(*buf.Buffer) (M.Socksaddr, error) {
	return M.Socksaddr{}, c.err
}
func (c *rejectedPacketConn) WritePacket(*buf.Buffer, M.Socksaddr) error { return c.err }
func (c *rejectedPacketConn) Upstream() any                              { return c.PacketConn }

type limitedConn struct {
	network.ExtendedConn
	limiter   *inboundLimiter
	ctx       context.Context
	cancel    context.CancelFunc
	source    netip.Addr
	closeOnce sync.Once
}

func (c *limitedConn) Read(buffer []byte) (int, error) {
	n, err := c.ExtendedConn.Read(buffer)
	if n > 0 {
		if limitErr := c.limiter.consume(n); limitErr != nil && err == nil {
			err = limitErr
		} else if limitErr := waitForLimit(c.ctx, &c.limiter.upload, n); limitErr != nil && err == nil {
			err = limitErr
		}
	}
	return n, err
}

func (c *limitedConn) Write(buffer []byte) (int, error) {
	if err := c.limiter.consume(len(buffer)); err != nil {
		return 0, err
	}
	if err := waitForLimit(c.ctx, &c.limiter.download, len(buffer)); err != nil {
		return 0, err
	}
	return c.ExtendedConn.Write(buffer)
}

func (c *limitedConn) ReadBuffer(buffer *buf.Buffer) error {
	if err := c.ExtendedConn.ReadBuffer(buffer); err != nil {
		return err
	}
	if err := c.limiter.consume(buffer.Len()); err != nil {
		return err
	}
	return waitForLimit(c.ctx, &c.limiter.upload, buffer.Len())
}

func (c *limitedConn) WriteBuffer(buffer *buf.Buffer) error {
	if err := c.limiter.consume(buffer.Len()); err != nil {
		return err
	}
	if err := waitForLimit(c.ctx, &c.limiter.download, buffer.Len()); err != nil {
		return err
	}
	return c.ExtendedConn.WriteBuffer(buffer)
}

func (c *limitedConn) Close() error {
	c.cancel()
	c.closeOnce.Do(func() { c.limiter.releaseIP(c.source) })
	return c.ExtendedConn.Close()
}

func (c *limitedConn) Upstream() any {
	return c.ExtendedConn
}

var _ network.ExtendedConn = (*limitedConn)(nil)

type limitedPacketConn struct {
	network.PacketConn
	limiter   *inboundLimiter
	ctx       context.Context
	cancel    context.CancelFunc
	source    netip.Addr
	closeOnce sync.Once
}

func (c *limitedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	destination, err := c.PacketConn.ReadPacket(buffer)
	if err == nil && buffer.Len() > 0 {
		err = c.limiter.consume(buffer.Len())
		if err == nil {
			err = waitForLimit(c.ctx, &c.limiter.upload, buffer.Len())
		}
	}
	return destination, err
}

func (c *limitedPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	if err := c.limiter.consume(buffer.Len()); err != nil {
		return err
	}
	if err := waitForLimit(c.ctx, &c.limiter.download, buffer.Len()); err != nil {
		return err
	}
	return c.PacketConn.WritePacket(buffer, destination)
}

func (c *limitedPacketConn) Close() error {
	c.cancel()
	c.closeOnce.Do(func() { c.limiter.releaseIP(c.source) })
	return c.PacketConn.Close()
}

func (c *limitedPacketConn) Upstream() any {
	return c.PacketConn
}

func (c *StatsTracker) InboundTrafficSnapshot() (int64, map[string]InboundTrafficSnapshot) {
	return c.inboundTrafficSnapshotAt(time.Now())
}

func (c *StatsTracker) inboundTrafficSnapshotAt(now time.Time) (int64, map[string]InboundTrafficSnapshot) {
	c.snapshotAccess.Lock()
	defer c.snapshotAccess.Unlock()
	c.access.RLock()
	defer c.access.RUnlock()
	elapsed := now.Sub(c.lastSample)
	recompute := elapsed >= time.Second
	result := make(map[string]InboundTrafficSnapshot, len(c.inbounds))
	for tag, counter := range c.inbounds {
		totals := trafficTotals{upload: counter.totalRead.Load(), download: counter.totalWrite.Load()}
		if recompute {
			previous := c.lastTotals[tag]
			c.cachedBPS[tag] = trafficTotals{
				upload:   bytesPerSecond(totals.upload-previous.upload, elapsed),
				download: bytesPerSecond(totals.download-previous.download, elapsed),
			}
			c.lastTotals[tag] = totals
		}
		bps := c.cachedBPS[tag]
		item := InboundTrafficSnapshot{
			UploadBPS: bps.upload, DownloadBPS: bps.download,
			UploadPending: counter.read.Load(), DownloadPending: counter.write.Load(),
			UploadSession: totals.upload, DownloadSession: totals.download,
		}
		if limiter := c.limiters[tag]; limiter != nil {
			item.UploadLimit = limiter.uploadLimit.Load()
			item.DownloadLimit = limiter.downloadLimit.Load()
		}
		result[tag] = item
	}
	if recompute {
		c.lastSample = now
	}
	return c.lastSample.Unix(), result
}

func bytesPerSecond(bytes int64, elapsed time.Duration) int64 {
	if bytes <= 0 || elapsed <= 0 {
		return 0
	}
	return int64(float64(bytes) / elapsed.Seconds())
}

func (c *StatsTracker) GetStats() *[]model.Stats {
	c.access.Lock()
	defer c.access.Unlock()

	dt := time.Now().Unix()
	s := []model.Stats{}
	for inbound, counter := range c.inbounds {
		down := counter.write.Swap(0)
		up := counter.read.Swap(0)
		if down > 0 || up > 0 {
			s = append(s,
				model.Stats{DateTime: dt, Resource: "inbound", Tag: inbound, Direction: false, Traffic: down},
				model.Stats{DateTime: dt, Resource: "inbound", Tag: inbound, Direction: true, Traffic: up},
			)
		}
	}
	for outbound, counter := range c.outbounds {
		down := counter.write.Swap(0)
		up := counter.read.Swap(0)
		if down > 0 || up > 0 {
			s = append(s,
				model.Stats{DateTime: dt, Resource: "outbound", Tag: outbound, Direction: false, Traffic: down},
				model.Stats{DateTime: dt, Resource: "outbound", Tag: outbound, Direction: true, Traffic: up},
			)
		}
	}
	for user, counter := range c.users {
		down := counter.write.Swap(0)
		up := counter.read.Swap(0)
		if down > 0 || up > 0 {
			s = append(s,
				model.Stats{DateTime: dt, Resource: "user", Tag: user, Direction: false, Traffic: down},
				model.Stats{DateTime: dt, Resource: "user", Tag: user, Direction: true, Traffic: up},
			)
		}
	}
	return &s
}

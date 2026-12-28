package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	quic "github.com/quic-go/quic-go"
)

const connectTimeout = 8 * time.Second

type Link struct {
	config     Config
	tls        *tls.Config
	ctx        context.Context
	cancel     context.CancelFunc
	closeOnce  sync.Once
	listener   io.Closer
	quicServer *quic.Transport
	targetDial func(context.Context, string, string) (net.Conn, error)
	quicSocket net.PacketConn
	addr       string
	slots      chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex
	shared     *quic.Conn
	retryQUIC  time.Time

	tlsFlows, quicFlows, wssFlows atomic.Uint64
	probes, lastProbe, lastData   atomic.Uint64
	fallbacks                     atomic.Uint64
	tx, rx                        counters
	failures, drops               atomic.Uint64
}
type Stats struct {
	Active    int     `json:"active"`
	Expired   bool    `json:"expired,omitempty"`
	TLS       uint64  `json:"tls"`
	QUIC      uint64  `json:"quic"`
	WSS       uint64  `json:"wss"`
	Fallbacks uint64  `json:"fallbacks"`
	Probes    uint64  `json:"probes"`
	LastProbe uint64  `json:"last_probe"`
	LastData  uint64  `json:"last_data"`
	Errors    uint64  `json:"errors"`
	Drops     uint64  `json:"drops"`
	TX        Traffic `json:"tx"`
	RX        Traffic `json:"rx"`
}

func (l *Link) Stats() Stats {
	return Stats{Active: len(l.slots), Expired: errors.Is(l.ctx.Err(), context.DeadlineExceeded), Errors: l.failures.Load(), Drops: l.drops.Load(), TX: l.tx.stats(), RX: l.rx.stats(),
		TLS: l.tlsFlows.Load(), QUIC: l.quicFlows.Load(), WSS: l.wssFlows.Load(), Fallbacks: l.fallbacks.Load(),
		Probes: l.probes.Load(), LastProbe: l.lastProbe.Load(), LastData: l.lastData.Load()}
}
func (l *Link) Addr() string { return l.addr }

func Start(cfg Config) (*Link, error) {
	d := net.Dialer{Timeout: connectTimeout}
	return StartBound(cfg, d.DialContext)
}

// StartBound lets the panel authorize each local dial while holding the same
// lifecycle lock as the target engine.
func StartBound(cfg Config, dial func(context.Context, string, string) (net.Conn, error)) (*Link, error) {
	if dial == nil {
		return nil, errors.New("missing target dialer")
	}
	if err := cfg.checkOptions(); err != nil {
		return nil, err
	}
	auth, err := cfg.tlsConfig()
	if err != nil {
		return nil, err
	}
	if cfg.MaxSessions == 0 {
		cfg.MaxSessions = 64
	}
	// Expiration must also close established streams, including a shared
	// QUIC session that could otherwise keep accepting new streams.
	ctx, cancel := context.WithDeadline(context.Background(), cfg.ValidUntil())
	l := &Link{targetDial: dial, config: cfg, tls: auth, ctx: ctx, cancel: cancel, slots: make(chan struct{}, cfg.MaxSessions)}
	// Reserve both sockets before accepting any traffic. With port 0 the
	// second bind must use the same port the OS allocated to the first.
	addrPort, _ := netip.ParseAddrPort(cfg.Listen)
	family := ""
	if addrPort.Addr().Unmap().Is4() {
		family = "4"
	}
	var tcp net.Listener
	if cfg.Mode == "server" && cfg.CarrierUses("tcp") || cfg.Mode == "client" && cfg.Network == "tcp" {
		tcp, err = net.Listen("tcp"+family, cfg.Listen)
		if err != nil {
			cancel()
			return nil, err
		}
		l.listener, l.addr = tcp, tcp.Addr().String()
	}
	if cfg.Mode == "server" && cfg.CarrierUses("udp") {
		address := cfg.Listen
		if tcp != nil {
			address = l.addr
		}
		socket, e := net.ListenPacket("udp"+family, address)
		// A TCP ephemeral port may already be occupied by UDP. Retry only
		// while reserving a dynamic pair, before either socket serves traffic.
		for attempt := 1; tcp != nil && addrPort.IsValid() && addrPort.Port() == 0 &&
			errors.Is(e, syscall.EADDRINUSE) && attempt < 8; attempt++ {
			_ = tcp.Close()
			tcp, e = net.Listen("tcp"+family, cfg.Listen)
			if e != nil {
				cancel()
				return nil, e
			}
			l.listener, l.addr = tcp, tcp.Addr().String()
			socket, e = net.ListenPacket("udp"+family, l.addr)
		}
		if e != nil {
			l.Close()
			return nil, e
		}
		l.quicSocket = socket
		l.quicServer = &quic.Transport{Conn: socket}
		ln, e := l.quicServer.Listen(auth, l.quicSettings())
		if e != nil {
			l.Close()
			return nil, e
		}
		l.addr = ln.Addr().String()
		l.wg.Go(func() { l.serveQUIC(ln) })
	}
	if tcp != nil {
		if cfg.Mode == "server" && cfg.Carrier == "wss" {
			l.wg.Go(func() { l.serveWSS(tcp) })
		} else {
			l.wg.Go(func() { l.serveTCP(tcp) })
		}
	} else if cfg.Mode == "client" {
		addr, e := net.ResolveUDPAddr("udp", cfg.Listen)
		if e != nil {
			cancel()
			return nil, e
		}
		ln, e := net.ListenUDP("udp", addr)
		if e != nil {
			cancel()
			return nil, e
		}
		l.listener, l.addr = ln, ln.LocalAddr().String()
		l.wg.Go(func() { l.serveUDP(ln) })
	}
	context.AfterFunc(ctx, func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			_ = l.Close()
		}
	})
	return l, nil
}

func (l *Link) Close() error {
	l.closeOnce.Do(func() {
		l.cancel()
		if l.listener != nil {
			l.listener.Close()
		}
		if l.quicServer != nil {
			l.quicServer.Close()
		}
		if l.quicSocket != nil {
			l.quicSocket.Close()
		}
		l.mu.Lock()
		if l.shared != nil {
			l.shared.CloseWithError(0, "closed")
		}
		l.mu.Unlock()
		l.wg.Wait()
	})
	return nil
}

func (l *Link) launch(f func() error) bool {
	select {
	case l.slots <- struct{}{}:
		l.wg.Go(func() {
			defer func() { <-l.slots }()
			if err := f(); err != nil && l.ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				l.failures.Add(1)
			}
		})
		return true
	default:
		l.drops.Add(1)
		return false
	}
}

type stream interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

func (l *Link) serveTCP(ln net.Listener) {
	for {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		if !l.launch(func() error {
			defer c.Close()
			if l.config.Mode == "client" {
				return l.client(c)
			}
			wire := tls.Server(c, l.tls)
			ctx, cancel := context.WithTimeout(l.ctx, connectTimeout)
			err := wire.HandshakeContext(ctx)
			cancel()
			if err != nil {
				return err
			}
			switch wire.ConnectionState().NegotiatedProtocol {
			case l.config.alpn() + "/probe":
				return l.replyProbe(wire)
			case l.config.alpn():
				return l.server(wire)
			default:
				return errors.New("protocol mismatch")
			}
		}) {
			c.Close()
		}
	}
}

func (l *Link) quicSettings() *quic.Config {
	return &quic.Config{HandshakeIdleTimeout: connectTimeout, MaxIdleTimeout: 2 * time.Minute,
		MaxIncomingStreams: int64(cap(l.slots)), MaxIncomingUniStreams: -1, MaxStreamReceiveWindow: 2 << 20, MaxConnectionReceiveWindow: 8 << 20}
}
func (l *Link) serveQUIC(ln *quic.Listener) {
	peers := make(chan struct{}, cap(l.slots))
	for {
		conn, err := ln.Accept(l.ctx)
		if err != nil {
			return
		}
		select {
		case peers <- struct{}{}:
		default:
			l.drops.Add(1)
			conn.CloseWithError(1, "busy")
			continue
		}
		l.wg.Go(func() {
			defer func() { conn.CloseWithError(0, "closed"); <-peers }()
			for {
				s, e := conn.AcceptStream(l.ctx)
				if e != nil {
					return
				}
				if !l.launch(func() error {
					if conn.ConnectionState().TLS.NegotiatedProtocol == l.config.alpn()+"/probe" {
						return l.replyProbe(s)
					}
					return l.server(s)
				}) {
					s.CancelRead(1)
					s.CancelWrite(1)
				}
			}
		})
	}
}

func (l *Link) client(local io.ReadWriteCloser) error {
	ctx, cancel := context.WithTimeout(l.ctx, connectTimeout)
	wire, err := l.dial(ctx, false)
	cancel()
	if err != nil {
		return err
	}
	// This is the only commit. Once sent, never replay a stream on another
	// transport, even if the target fails before delivering its first byte.
	if s, ok := wire.(*quic.Stream); ok {
		s.SetWriteDeadline(time.Now().Add(connectTimeout))
		if err := writeRecord(s, []byte{openStream}); err != nil {
			s.CancelRead(1)
			s.CancelWrite(1)
			return err
		}
		s.SetWriteDeadline(time.Time{})
	}
	return l.bridge(local, wire)
}

func (l *Link) server(wire stream) error {
	if s, ok := wire.(*quic.Stream); ok {
		s.SetDeadline(time.Now().Add(connectTimeout))
		var first [1]byte
		_, err := io.ReadFull(s, first[:])
		if err == nil && first[0] == checkStream {
			if err = writeRecord(s, first[:]); err == nil {
				_, err = io.ReadFull(s, first[:])
			}
		}
		if err != nil || first[0] != openStream {
			s.CancelRead(1)
			s.CancelWrite(1)
			return errFrame
		}
		s.SetDeadline(time.Time{})
	}
	local, err := l.targetDial(l.ctx, l.config.Network, l.config.Target)
	if err != nil {
		wire.Close()
		return err
	}
	defer local.Close()
	return l.bridge(local, wire)
}

func (l *Link) bridge(local io.ReadWriteCloser, wire stream) error {
	switch wireCarrier(wire) {
	case "quic":
		l.quicFlows.Add(1)
	case "tls":
		l.tlsFlows.Add(1)
	default:
		l.wssFlows.Add(1)
	}
	udp := l.config.Network == "udp"
	idle := 10 * time.Minute
	if udp {
		idle = 75 * time.Second
	}
	var once sync.Once
	interrupt := func() {
		once.Do(func() {
			_ = wire.SetDeadline(time.Now())
			if s, ok := wire.(*quic.Stream); ok {
				s.CancelRead(1)
				s.CancelWrite(1)
			}
			_ = local.Close()
		})
	}
	timer := time.AfterFunc(idle, interrupt)
	stop := context.AfterFunc(l.ctx, interrupt)
	defer func() { timer.Stop(); stop(); wire.Close() }()
	touch := func() {
		now := uint64(time.Now().Unix())
		if l.lastData.Load() != now {
			l.lastData.Store(now)
		}
		timer.Reset(idle)
	}
	done := make(chan error, 2)
	go func() {
		w := writer{mode: l.config.Compression, pad: l.config.Padding, random: l.config.PaddingMode == "random"}
		done <- w.send(wire, local, udp, &l.tx, touch)
	}()
	go func() { done <- receive(local, wire, udp, &l.rx, touch) }()
	first := <-done
	if first != nil || udp {
		interrupt()
	}
	other := <-done
	if first != nil {
		return first
	}
	return other
}

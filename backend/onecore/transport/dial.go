package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"syscall"
	"time"

	quic "github.com/quic-go/quic-go"
)

const (
	openStream  byte = 1 // preview.1 wire format
	checkStream byte = 2
	probeStream byte = 3
	quicBudget       = 1500 * time.Millisecond
	retryDelay       = 30 * time.Second
)

// Probe only authenticates the paired service. A separate ALPN / WebSocket
// subprotocol keeps diagnostics away from application ports, even on old peers.
type ProbeResult struct {
	Carrier   string  `json:"carrier"`
	ElapsedMS float64 `json:"elapsed_ms"`
	Fallback  bool    `json:"fallback"`
}

func Probe(ctx context.Context, c Config) (ProbeResult, error) {
	var result ProbeResult
	if c.Mode != "client" {
		return result, errors.New("probe requires a client link")
	}
	if err := c.checkOptions(); err != nil {
		return result, err
	}
	auth, err := c.tlsConfig()
	if err != nil {
		return result, err
	}
	if c.Carrier != "wss" {
		auth.NextProtos = []string{c.alpn() + "/probe"}
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	l := &Link{config: c, tls: auth, ctx: ctx, cancel: cancel, slots: make(chan struct{}, 1)}
	defer l.Close()
	start := time.Now()
	wire, err := l.dial(ctx, true)
	if err != nil {
		return result, err
	}
	defer wire.Close()
	result.Carrier = wireCarrier(wire)
	result.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
	result.Fallback = c.Carrier == "auto" && result.Carrier == "tls"
	return result, nil
}

func wireCarrier(w stream) string {
	switch w.(type) {
	case *quic.Stream:
		return "quic"
	case *tls.Conn:
		return "tls"
	default:
		return "wss"
	}
}

func (l *Link) replyProbe(w stream) error {
	defer w.Close()
	w.SetDeadline(time.Now().Add(connectTimeout))
	var req [1]byte
	if _, err := io.ReadFull(w, req[:]); err != nil || req[0] != probeStream {
		return errFrame
	}
	if err := writeRecord(w, req[:]); err != nil {
		return err
	}
	l.lastProbe.Store(uint64(time.Now().Unix()))
	l.probes.Add(1)
	return nil
}

func confirm(ctx context.Context, w stream, op byte) error {
	deadline, _ := ctx.Deadline()
	w.SetDeadline(deadline)
	if err := writeRecord(w, []byte{op}); err != nil {
		return err
	}
	var b [1]byte
	if _, err := io.ReadFull(w, b[:]); err != nil {
		return err
	}
	if b[0] != op {
		return errFrame
	}
	return w.SetDeadline(time.Time{})
}

// Fail over only on reachability failures, never on certificate, protocol or
// application errors. Both transports verify the same pair of identities.
func unavailable(err error) bool {
	var ne net.Error
	var reset *quic.StatelessResetError
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() ||
		errors.As(err, &reset) || errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ECONNREFUSED)
}

func (l *Link) dial(ctx context.Context, probe bool) (stream, error) {
	if l.config.CarrierUses("udp") {
		wire, err := l.dialQUIC(ctx, probe)
		if err == nil {
			return wire, nil
		}
		if l.config.Carrier != "auto" || !unavailable(err) || ctx.Err() != nil {
			return nil, err
		}
	}
	var wire stream
	var err error
	if l.config.Carrier == "wss" {
		wire, err = l.dialWSS(ctx, probe)
	} else {
		d := tls.Dialer{Config: l.tls}
		var c net.Conn
		c, err = d.DialContext(ctx, "tcp", l.config.Target)
		if err == nil {
			wire = c
			if c.(*tls.Conn).ConnectionState().NegotiatedProtocol != l.tls.NextProtos[0] {
				c.Close()
				return nil, errors.New("protocol mismatch")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if probe {
		if err = confirm(ctx, wire, probeStream); err != nil {
			wire.Close()
			return nil, err
		}
	}
	if l.config.Carrier == "auto" {
		l.fallbacks.Add(1)
	}
	return wire, nil
}

// A QUIC connection is shared by independent streams. During an outage
// concurrent callers share the first failed handshake and its cooldown.
func (l *Link) dialQUIC(ctx context.Context, probe bool) (stream, error) {
	auto := l.config.Carrier == "auto"
	if auto {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, quicBudget)
		defer cancel()
	}
	l.mu.Lock()
	if auto && time.Now().Before(l.retryQUIC) {
		l.mu.Unlock()
		return nil, context.DeadlineExceeded
	}
	if err := ctx.Err(); err != nil {
		l.mu.Unlock()
		return nil, err
	}
	conn := l.shared
	if conn == nil || conn.Context().Err() != nil {
		host, port, _ := net.SplitHostPort(l.config.Target)
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err == nil && len(addrs) > 0 {
			conn, err = quic.DialAddr(ctx, net.JoinHostPort(addrs[0].String(), port), l.tls, l.quicSettings())
		}
		if err != nil || conn == nil {
			if auto && unavailable(err) {
				l.retryQUIC = time.Now().Add(retryDelay)
			}
			l.mu.Unlock()
			if err == nil {
				err = errors.New("peer address unavailable")
			}
			return nil, err
		}
		l.shared = conn
	}
	l.mu.Unlock()
	s, err := conn.OpenStreamSync(ctx)
	if err == nil && (auto || probe) {
		mark := checkStream
		if probe {
			mark = probeStream
		}
		err = confirm(ctx, s, mark)
		if err != nil {
			s.CancelRead(1)
			s.CancelWrite(1)
		}
	}
	if err != nil {
		if auto && unavailable(err) {
			l.mu.Lock()
			if l.shared == conn {
				l.retryQUIC = time.Now().Add(retryDelay)
			}
			l.mu.Unlock()
		}
		return nil, err
	}
	return s, nil
}

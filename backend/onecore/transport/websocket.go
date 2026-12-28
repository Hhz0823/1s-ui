package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"

	"github.com/coder/websocket"
	"golang.org/x/net/netutil"
)

const wsPath = "/1s-link/v1"

func (l *Link) wsProtocol() string { return "1s-link.v1." + l.config.Network }

func (l *Link) webStream(c *websocket.Conn) net.Conn {
	nc := websocket.NetConn(l.ctx, c, websocket.MessageBinary)
	c.SetReadLimit(maxBlock + maxPad + headerLen)
	return nc
}

// Serve only our fixed binary subprotocol after mutual TLS. There is no HTTP
// forwarding, plaintext fallback or second WebSocket compression context.
func (l *Link) serveWSS(ln net.Listener) {
	var gate sync.Mutex
	var sessions sync.WaitGroup
	closed := false
	s := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gate.Lock()
			if closed {
				gate.Unlock()
				return
			}
			sessions.Add(1)
			gate.Unlock()
			defer sessions.Done()
			if r.URL.Path != wsPath || r.Method != http.MethodGet {
				http.NotFound(w, r)
				return
			}
			conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{l.wsProtocol(), l.wsProtocol() + ".probe"}, CompressionMode: websocket.CompressionDisabled})
			if err != nil {
				return
			}
			probe := conn.Subprotocol() == l.wsProtocol()+".probe"
			if !probe && conn.Subprotocol() != l.wsProtocol() {
				conn.CloseNow()
				return
			}
			select {
			case l.slots <- struct{}{}:
				defer func() { <-l.slots }()
			default:
				l.drops.Add(1)
				conn.CloseNow()
				return
			}
			defer conn.CloseNow()
			handler := l.server
			if probe {
				handler = l.replyProbe
			}
			if err := handler(l.webStream(conn)); err != nil && l.ctx.Err() == nil {
				l.failures.Add(1)
			}
		}),
		ErrorLog:          log.New(io.Discard, "", 0),
		ReadHeaderTimeout: connectTimeout, IdleTimeout: connectTimeout, MaxHeaderBytes: 8192,
	}
	// Shutdown must also wait for hijacked WebSocket sessions.
	stop := context.AfterFunc(l.ctx, func() { s.Close() })
	defer stop()
	_ = s.Serve(tls.NewListener(netutil.LimitListener(ln, cap(l.slots)), l.tls))
	gate.Lock()
	closed = true
	gate.Unlock()
	s.Close()
	sessions.Wait()
}

func (l *Link) dialWSS(ctx context.Context, probe bool) (stream, error) {
	protocol := l.wsProtocol()
	if probe {
		protocol += ".probe"
	}
	tr := &http.Transport{TLSClientConfig: l.tls, DisableKeepAlives: true, TLSHandshakeTimeout: connectTimeout}
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	c, _, err := websocket.Dial(ctx, "wss://"+l.config.Target+wsPath, &websocket.DialOptions{
		HTTPClient: client, Subprotocols: []string{protocol}, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil, err
	}
	if c.Subprotocol() != protocol {
		c.CloseNow()
		return nil, errors.New("WebSocket subprotocol mismatch")
	}
	return l.webStream(c), nil
}

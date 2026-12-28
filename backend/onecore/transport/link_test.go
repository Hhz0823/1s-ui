package transport

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	quic "github.com/quic-go/quic-go"
)

func links(t *testing.T, network, carrier, target, codec string) (*Link, *Link) {
	t.Helper()
	a, b, err := NewPair()
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Tag: "test", Mode: "server", Network: network, Carrier: carrier, Listen: "127.0.0.1:0", Target: target, Compression: codec, Padding: 128, Identity: a}
	s, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c.Mode = "client"
	c.PaddingMode = "random"
	c.Identity = b
	c.Target = s.Addr()
	client, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client, s
}

func TestTCP(t *testing.T) {
	for _, c := range []string{"tls", "quic", "wss", "auto"} {
		t.Run(c, func(t *testing.T) {
			dest, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer dest.Close()
			client, server := links(t, "tcp", c, dest.Addr().String(), "auto")
			go func() {
				for {
					peer, e := dest.AcceptTCP()
					if e != nil {
						return
					}
					go func() {
						defer peer.Close()
						peer.SetDeadline(time.Now().Add(8 * time.Second))
						_, _ = peer.Write([]byte("ready"))
						b, e := io.ReadAll(peer)
						if e == nil {
							_, _ = peer.Write(b)
						}
					}()
				}
			}()
			data := bytes.Repeat([]byte("demo-sensor,34.50,ok\n"), 40000)
			for i := 0; i < 3; i++ {
				conn, err := net.DialTimeout("tcp", client.Addr(), time.Second)
				if err != nil {
					t.Fatal(err)
				}
				conn.SetDeadline(time.Now().Add(8 * time.Second))
				header := make([]byte, 5)
				if _, err = io.ReadFull(conn, header); err != nil || string(header) != "ready" {
					t.Fatalf("server-first data failed %v", err)
				}
				if _, err = conn.Write(data); err != nil {
					t.Fatal(err)
				}
				if err = conn.(*net.TCPConn).CloseWrite(); err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(conn)
				conn.Close()
				if err != nil || !bytes.Equal(data, got) {
					t.Fatalf("round trip %d of %d bytes, %v", len(got), len(data), err)
				}
			}
			if st := client.Stats(); st.TX.Plain != uint64(len(data)*3) || st.TX.Compressed == 0 || st.TX.Framed >= st.TX.Plain {
				t.Fatalf("accounting: %+v", st)
			}
			if server.Stats().RX.Plain != client.Stats().TX.Plain {
				t.Fatal("byte mismatch")
			}
			server.Close()
			cfg := server.config
			cfg.Listen = server.Addr()
			second, e := Start(cfg)
			if e != nil {
				t.Fatalf("rebind after active connection: %v", e)
			}
			second.Close()
			client.Close()
			client.Close()
			if client.Stats().Active != 0 {
				t.Fatal("sessions left after close")
			}
		})
	}
}

func TestUDP(t *testing.T) {
	for _, carrier := range []string{"tls", "quic", "wss", "auto"} {
		t.Run(carrier, func(t *testing.T) {
			dest, err := net.ListenPacket("udp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer dest.Close()
			go func() {
				b := make([]byte, 65536)
				for {
					n, peer, err := dest.ReadFrom(b)
					if err != nil {
						return
					}
					_, _ = dest.WriteTo(b[:n], peer)
				}
			}()
			client, _ := links(t, "udp", carrier, dest.LocalAddr().String(), "s2")
			var peers []net.Conn
			for i := 0; i < 2; i++ {
				x, err := net.Dial("udp", client.Addr())
				if err != nil {
					t.Fatal(err)
				}
				defer x.Close()
				peers = append(peers, x)
			}
			sizes := []int{1, 1200, 0, 4096, 8192}
			// Darwin's default net.inet.udp.maxdgram is 9216. Exercise the
			// maximum-size datagram on Linux without mutating the host.
			if runtime.GOOS == "linux" {
				sizes = append(sizes, 16384, maxBlock)
			}
			for _, n := range sizes {
				for j, p := range peers {
					b := bytes.Repeat([]byte{byte(j + 1)}, n)
					p.SetDeadline(time.Now().Add(4 * time.Second))
					if _, err := p.Write(b); err != nil {
						t.Fatal(err)
					}
					buf := make([]byte, n+1)
					got, err := p.Read(buf)
					if err != nil || !bytes.Equal(buf[:got], b) {
						t.Fatalf("packet %d / %d: %d %v", n, j, got, err)
					}
				}
			}
			if client.Stats().Active != 2 {
				t.Fatal("source sessions merged")
			}
		})
	}
}

func TestInvalidIdentityNeverReachesTarget(t *testing.T) {
	for _, carrier := range []string{"tls", "quic", "wss", "auto"} {
		dest, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer dest.Close()
		client, server := links(t, "tcp", carrier, dest.Addr().String(), "off")
		rogue := client.config
		_, rogue.Identity, err = NewPair()
		if err != nil {
			t.Fatal(err)
		}
		rogue.Identity.Trust += server.config.Identity.Trust
		peer, err := Start(rogue)
		if err != nil {
			t.Fatal(err)
		}
		c, err := net.Dial("tcp", peer.Addr())
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = c.Write([]byte("no"))
		if _, err = c.Read(make([]byte, 1)); err == nil {
			t.Fatal("wrong certificate accepted")
		}
		c.Close()
		peer.Close()
		dest.SetDeadline(time.Now().Add(40 * time.Millisecond))
		if conn, e := dest.Accept(); e == nil {
			conn.Close()
			t.Fatal("target was dialed without authentication")
		}
		rogue.Identity = server.config.Identity
		if rogue.Check() == nil {
			t.Fatal("server key used as client")
		}
		rogue = client.config
		rogue.Listen = "0.0.0.0:1234"
		if rogue.Check() == nil {
			t.Fatal("unprotected client listener exposed")
		}
	}
}

func TestFrameBounds(t *testing.T) {
	bad := [][]byte{{99, 0, 0, 0, 0, 0, 0}, {0, 0, 3, 0, 2, 0, 0}, {2, 255, 255, 0, 1, 0, 0, 1}, {1, 0, 2, 0, 1, 0, 0, 8}, {0, 0, 0, 0, 0, 255, 255}}
	for _, b := range bad {
		var dst bytes.Buffer
		if e := receive(&dst, bytes.NewReader(b), false, &counters{}, func() {}); e == nil || dst.Len() != 0 {
			t.Fatal("invalid frame emitted data")
		}
	}
	frame := make([]byte, headerLen, headerLen+maxBlock+maxPad)
	for _, codec := range []string{"s2", "zstd", "auto", "off"} {
		w := writer{mode: codec, pad: 512}
		b := make([]byte, 32768)
		rand.Read(b)
		fr, err := w.encode(append(frame, b...))
		if err != nil || fr[0] != rawBlock || len(fr)%512 != 0 {
			t.Fatalf("%s: raw fallback", codec)
		}
		if codec == "off" {
			continue
		}
		w.skip = 0
		fr, err = w.encode(append(frame, bytes.Repeat([]byte("a"), maxBlock)...))
		if err != nil || fr[0] == rawBlock {
			t.Fatal("test needs a compressed frame")
		}
		var ok bytes.Buffer
		if err = receive(&ok, bytes.NewReader(fr), true, &counters{}, func() {}); err != io.ErrUnexpectedEOF || !bytes.Equal(ok.Bytes(), bytes.Repeat([]byte("a"), maxBlock)) {
			t.Fatalf("maximum %s frame: %v, bytes: %d", codec, err, ok.Len())
		}
		binary.BigEndian.PutUint16(fr[1:3], 4096)
		var dst bytes.Buffer
		if err = receive(&dst, bytes.NewReader(fr), true, &counters{}, func() {}); err == nil || dst.Len() > 0 {
			t.Fatal("mismatched decoded length accepted")
		}
	}
}

func TestAutoRecoversFromIncompressibleBlocks(t *testing.T) {
	var src bytes.Buffer
	raw := make([]byte, 32768)
	for range 8 {
		rand.Read(raw)
		src.Write(raw)
		src.Write(bytes.Repeat([]byte("a"), len(raw)))
	}
	got, err := Measure(&src, "auto", 128)
	if err != nil || got.Raw != 8 || got.Zstd != 8 || got.Compressed != 8 || got.Framed > got.Plain*55/100 || got.Padding == 0 {
		t.Fatalf("alternating blocks: %+v, %v", got, err)
	}
}

func TestProbeDoesNotDialTarget(t *testing.T) {
	for _, carrier := range []string{"tls", "quic", "wss", "auto"} {
		t.Run(carrier, func(t *testing.T) {
			a, b, err := NewPair()
			if err != nil {
				t.Fatal(err)
			}
			cfg := Config{Tag: "test", Mode: "server", Carrier: carrier, Network: "tcp", Listen: "127.0.0.1:0", Target: "127.0.0.1:1", Compression: "off", Identity: a}
			var hits atomic.Int32
			server, err := StartBound(cfg, func(context.Context, string, string) (net.Conn, error) {
				hits.Add(1)
				return nil, errors.New("unexpected target dial")
			})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			cfg.Mode, cfg.Identity, cfg.Target = "client", b, server.Addr()
			report, err := Probe(t.Context(), cfg)
			want := carrier
			if carrier == "auto" {
				want = "quic"
			}
			if err != nil || report.Carrier != want || report.ElapsedMS <= 0 || report.Fallback {
				t.Fatalf("%+v: %v", report, err)
			}
			if carrier == "auto" {
				cfg.Carrier = "tls"
				if r, e := Probe(t.Context(), cfg); e != nil || r.Carrier != "tls" {
					t.Fatalf("dual bind: %v", e)
				}
			}
			cfg.Network = "udp"
			if _, err = Probe(t.Context(), cfg); err == nil {
				t.Fatal("network mismatch accepted")
			}
			server.Close()
			stats := server.Stats()
			if hits.Load() != 0 || stats.Probes < 1 || stats.LastProbe == 0 || stats.LastData != 0 || stats.Active != 0 || stats.TX.Plain != 0 || stats.RX.Plain != 0 {
				t.Fatalf("unexpected activity %+v", stats)
			}
		})
	}
}

func TestAutoUnavailableAndRecovery(t *testing.T) {
	a, b, err := NewPair()
	if err != nil {
		t.Fatal(err)
	}
	base := Config{Tag: "test", Mode: "server", Carrier: "tls", Network: "tcp", Listen: "127.0.0.1:0", Target: "127.0.0.1:1", Compression: "auto", Identity: a}
	var calls atomic.Int32
	echo := func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		x, y := net.Pipe()
		go func() {
			defer y.Close()
			buf := make([]byte, 4)
			if _, e := io.ReadFull(y, buf); e == nil {
				y.Write(buf)
			}
		}()
		return x, nil
	}
	server, err := StartBound(base, echo)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	sink, err := net.ListenPacket("udp", server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	cfg := base
	cfg.Mode, cfg.Carrier, cfg.Target, cfg.Identity = "client", "auto", server.Addr(), b
	l, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	check := func() {
		c, e := net.Dial("tcp", l.Addr())
		if e != nil {
			t.Fatal(e)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, e = c.Write([]byte("test")); e != nil {
			t.Fatal(e)
		}
		payload := make([]byte, 4)
		if _, e = io.ReadFull(c, payload); e != nil || string(payload) != "test" {
			t.Fatalf("echo %v %q", e, payload)
		}
	}
	check()
	check()
	if l.Stats().Fallbacks != 2 || l.Stats().TLS != 2 || calls.Load() != 2 {
		t.Fatalf("fallback: %+v", l.Stats())
	}
	l.mu.Lock()
	retry := l.retryQUIC
	l.retryQUIC = time.Time{}
	l.mu.Unlock()
	if !retry.After(time.Now()) {
		t.Fatal("no cooldown")
	}
	sink.Close()
	base.Carrier, base.Listen = "quic", server.Addr()
	recovered, err := StartBound(base, echo)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	check()
	if l.Stats().QUIC != 1 || l.Stats().TLS != 2 || calls.Load() != 3 {
		t.Fatalf("recovery: %+v, calls: %d", l.Stats(), calls.Load())
	}
	recovered.Close()
	wrong, _, err := NewPair()
	if err != nil {
		t.Fatal(err)
	}
	base.Identity = wrong
	bad, err := StartBound(base, echo)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if _, err = Probe(t.Context(), cfg); err == nil || unavailable(err) {
		t.Fatal("invalid certificate allowed TLS fallback")
	}
}

func TestDualListenerRollbackAndLoop(t *testing.T) {
	occupied, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	a, _, err := NewPair()
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Tag: "auto", Network: "tcp", Carrier: "auto", Mode: "server", Identity: a, Compression: "off", Listen: occupied.LocalAddr().String(), Target: "127.0.0.1:1"}
	if link, err := Start(c); err == nil {
		link.Close()
		t.Fatal("accepted missing UDP socket")
	}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		t.Fatal("failed start leaked TCP listener")
	}
	ln.Close()
	c.Target = strings.Replace(c.Listen, "127.0.0.1", "localhost", 1)
	for _, n := range []string{"tcp", "udp"} {
		c.Network = n
		if c.Check() == nil {
			t.Fatal("loop allowed", n)
		}
	}
}

func TestExpiredPairReleasesBothListeners(t *testing.T) {
	a, client, err := newPair(time.Now().Add(2500 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Tag: "expire", Mode: "server", Network: "tcp", Carrier: "auto", Listen: "127.0.0.1:0", Target: "127.0.0.1:1", Compression: "off", Identity: a}
	local, target := net.Pipe()
	defer target.Close()
	connected := make(chan struct{})
	s, err := StartBound(c, func(context.Context, string, string) (net.Conn, error) { close(connected); return local, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Deliberately keep the peer independent of Link's certificate deadline.
	cc := c
	cc.Mode, cc.Identity, cc.Target = "client", client, s.Addr()
	conf, e := cc.tlsConfig()
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	conn, e := quic.DialAddr(ctx, s.Addr(), conf, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.CloseWithError(0, "done")
	ch, e := conn.OpenStreamSync(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ch.Write([]byte{openStream}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-connected:
	case <-ctx.Done():
		t.Fatal("no live QUIC stream")
	}
	select {
	case <-s.ctx.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("listener outlived certificate")
	}
	if !s.Stats().Expired || c.Check() == nil {
		t.Fatal("expired pair still valid")
	}
	_ = target.SetReadDeadline(time.Now().Add(time.Second))
	if _, err = target.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("expired stream still open: %v", err)
	}
	until := time.Now().Add(time.Second)
	for {
		tcp, e := net.Listen("tcp", s.Addr())
		if e == nil {
			tcp.Close()
		}
		udp, e2 := net.ListenPacket("udp", s.Addr())
		if e2 == nil {
			udp.Close()
		}
		if e == nil && e2 == nil {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("expired ports still reserved: %v / %v", e, e2)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

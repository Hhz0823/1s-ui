package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/miekg/dns"
	quic "github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	M "github.com/sagernet/sing/common/metadata"
)

type packetTestPath struct {
	adapter.Outbound
	tag string
}

func (p packetTestPath) Tag() string       { return p.tag }
func (p packetTestPath) Network() []string { return []string{"tcp", "udp"} }
func (p packetTestPath) ListenPacket(_ context.Context, addr M.Socksaddr) (net.PacketConn, error) {
	if addr.Addr.Is4In6() {
		return nil, net.InvalidAddrError("IPv4 SOCKS5 exit rejected IPv6 ASSOCIATE")
	}
	return net.ListenPacket("udp4", "127.0.0.1:0")
}

func TestPacketProbes(t *testing.T) {
	path := packetTestPath{tag: "local"}
	dnsConn, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer dnsConn.Close()
	go func() {
		var buf [2048]byte
		n, a, e := dnsConn.ReadFrom(buf[:])
		if e != nil {
			return
		}
		var m dns.Msg
		if m.Unpack(buf[:n]) != nil {
			return
		}
		data, _ := new(dns.Msg).SetReply(&m).Pack()
		_, _ = dnsConn.WriteTo(data, a)
	}()
	dest := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: dnsConn.LocalAddr().(*net.UDPAddr).Port}
	rtt := measurePacket(t.Context(), path, dest, nil)
	if rtt == nil {
		t.Fatal("UDP reply not detected")
	}
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	l, e := quic.ListenAddr("127.0.0.1:0", &tls.Config{Certificates: srv.TLS.Certificates, NextProtos: []string{"h3"}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	client := &tls.Config{ServerName: "127.0.0.1", RootCAs: roots, NextProtos: []string{"h3"}}
	qrtt := measurePacket(t.Context(), path, l.Addr().(*net.UDPAddr), client)
	if qrtt == nil {
		t.Fatal("QUIC handshake failed")
	}
	t.Logf("loopback DNS %d ms, QUIC %d ms", *rtt, *qrtt)
	for _, tc := range []*tls.Config{nil, client} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
		if r := measurePacket(ctx, path, dnsConn.LocalAddr().(*net.UDPAddr), tc); r != nil {
			t.Error("no reply must not produce a latency")
		}
		cancel()
	}
}

func TestTrafficClassSelection(t *testing.T) {
	fast, slow := uint16(10), uint16(80)
	b := relayBalance{load: &relayLoad{counts: map[uint]int{}}, history: urltest.NewHistoryStorage(), opt: RelayBalanceOptions{Limit: 1, Interval: 10, PacketProbe: true}}
	for i, tag := range []string{"reality", "hy2", "backup"} {
		b.opt.Paths = append(b.opt.Paths, RelayCandidate{Tag: tag, Relay: []uint{1, 1, 2}[i]})
		b.paths = append(b.paths, packetTestPath{tag: tag})
		b.history.StoreURLTestHistory(tag, &adapter.URLTestHistory{Time: time.Now(), Delay: []uint16{fast, slow, 90}[i]})
	}
	b.samples = []packetSample{{time.Now(), &slow, &fast}, {time.Now(), &fast, &slow}, {time.Now(), &slow, &slow}}
	if b.best("tcp", nil) != 0 || b.best("udp", nil) != 1 || b.best("quic", nil) != 0 {
		t.Fatal("must compare like-for-like RTTs")
	}
	ctx := adapter.WithContext(t.Context(), &adapter.InboundContext{Protocol: "quic"})
	if trafficKind(ctx, "udp") != "quic" || trafficKind(t.Context(), "udp") != "udp" {
		t.Fatal("QUIC classification")
	}
	if b.best("tcp", map[string]bool{"reality": true}) != 1 {
		t.Fatal("failed tunnel must not exclude the other path on same relay")
	}
	_, id, free := b.reserve("udp", nil)
	if id != 1 || b.best("tcp", nil) != 2 || b.best("quic", nil) != 2 {
		t.Fatal("shared limit")
	}
	free()
	b.samples[1].at = time.Now().Add(-time.Minute)
	if b.best("udp", nil) != 0 {
		t.Fatal("stale probe")
	}
	b.samples[0].udp = nil
	if b.best("udp", nil) != 2 {
		t.Fatal("prefer confirmed UDP over different successful probe")
	}
	b.opt.Paths[0].Network = "tcp"
	b.opt.Paths[1].Network = "udp"
	b.opt.Paths[2].Network = "tcp"
	if b.best("tcp", nil) != 0 || b.best("udp", nil) != 1 || b.best("quic", nil) != 1 || b.best("quic", map[string]bool{"hy2": true}) != -1 {
		t.Fatal("split crossed transport class")
	}
	b.load.counts[1] = 1
	if b.best("tcp", nil) != 2 || b.best("udp", nil) != -1 {
		t.Fatal("capacity must not override split")
	}
}

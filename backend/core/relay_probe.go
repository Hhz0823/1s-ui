package core

import (
	"context"
	"crypto/tls"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/miekg/dns"
	quic "github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type packetSample struct {
	at        time.Time
	udp, quic *uint16
}

// Dial the generated chain, never the host network. An authenticated SOCKS5
// association alone does not prove that packets are forwarded.
func measurePacket(ctx context.Context, path adapter.Outbound, dest *net.UDPAddr, secure *tls.Config) *uint16 {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	start := time.Now()
	// net.IPv4 returns a mapped address. Preserve IPv4 on both the
	// SOCKS5 UDP ASSOCIATE and the encapsulated datagram.
	if v4 := dest.IP.To4(); v4 != nil {
		dest = &net.UDPAddr{IP: v4, Port: dest.Port}
	}
	pc, err := path.ListenPacket(ctx, M.SocksaddrFromNet(dest))
	if err != nil {
		return nil
	}
	defer pc.Close()
	stop := context.AfterFunc(ctx, func() { _ = pc.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	_ = pc.SetDeadline(deadline)
	if secure != nil {
		conn, e := quic.Dial(ctx, pc, dest, secure, &quic.Config{HandshakeIdleTimeout: 4 * time.Second, DisablePathMTUDiscovery: true})
		if e != nil {
			return nil
		}
		defer conn.CloseWithError(0, "")
	} else {
		query := new(dns.Msg).SetQuestion("example.com.", dns.TypeA)
		data, e := query.Pack()
		if e != nil {
			return nil
		}
		if _, e = pc.WriteTo(data, dest); e != nil {
			return nil
		}
		var buf [2048]byte
		n, from, e := pc.ReadFrom(buf[:])
		var reply dns.Msg
		if e != nil || from == nil || from.String() != dest.String() || reply.Unpack(buf[:n]) != nil || !reply.Response || reply.Id != query.Id || reply.Rcode != dns.RcodeSuccess || !slices.Equal(reply.Question, query.Question) {
			return nil
		}
	}
	ms := uint16(max(1, time.Since(start).Milliseconds()))
	return &ms
}

var packetSlots = make(chan struct{}, 12)

func (b *relayBalance) probePackets(ctx context.Context) {
	var wg sync.WaitGroup
	for i, path := range b.paths {
		if b.opt.Paths[i].Network == N.NetworkTCP || !slices.Contains(path.Network(), N.NetworkUDP) {
			continue
		}
		wg.Go(func() {
			select {
			case packetSlots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-packetSlots }()
			dest := net.IPv4(1, 1, 1, 1)
			var s packetSample
			var probes sync.WaitGroup
			probes.Go(func() { s.udp = measurePacket(ctx, path, &net.UDPAddr{IP: dest, Port: 53}, nil) })
			s.quic = measurePacket(ctx, path, &net.UDPAddr{IP: dest, Port: 443}, &tls.Config{ServerName: "cloudflare-dns.com", NextProtos: []string{"h3"}, MinVersion: tls.VersionTLS13})
			probes.Wait()
			s.at = time.Now()
			b.load.Lock()
			b.samples[i] = s
			b.load.Unlock()
		})
	}
	wg.Wait()
}

func trafficKind(ctx context.Context, network string) string {
	if N.NetworkName(network) == N.NetworkUDP {
		if meta := adapter.ContextFrom(ctx); meta != nil && meta.Protocol == C.ProtocolQUIC {
			return C.ProtocolQUIC
		}
	}
	return N.NetworkName(network)
}

// Called under the relay load lock. A port number alone cannot identify QUIC.
func (b *relayBalance) sample(i int) packetSample {
	if len(b.samples) == 0 || time.Since(b.samples[i].at) > time.Duration(2*b.opt.Interval+15)*time.Second {
		return packetSample{}
	}
	return b.samples[i]
}

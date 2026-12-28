package transport

import (
	"net"
	"net/netip"
	"sync"
)

// One authenticated stream per local source, one frame per datagram. A full
// queue drops only that peer's packet instead of stalling every local peer.
type packetPeer struct {
	socket *net.UDPConn
	addr   netip.AddrPort
	queue  chan []byte
	done   chan struct{}
	stop   sync.Once
}

func (p *packetPeer) Read(b []byte) (int, error) {
	select {
	case v := <-p.queue:
		return copy(b, v), nil
	case <-p.done:
		return 0, net.ErrClosed
	}
}
func (p *packetPeer) Write(b []byte) (int, error) { return p.socket.WriteToUDPAddrPort(b, p.addr) }
func (p *packetPeer) Close() error                { p.stop.Do(func() { close(p.done) }); return nil }

func (l *Link) serveUDP(socket *net.UDPConn) {
	peers := make(map[netip.AddrPort]*packetPeer)
	var mu sync.Mutex
	buf := make([]byte, maxBlock+1)
	for {
		n, addr, err := socket.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if n > maxBlock {
			l.drops.Add(1)
			continue
		}
		mu.Lock()
		p := peers[addr]
		if p == nil {
			p = &packetPeer{socket: socket, addr: addr, queue: make(chan []byte, 8), done: make(chan struct{})}
			if !l.launch(func() error {
				defer func() { mu.Lock(); delete(peers, addr); mu.Unlock(); p.Close() }()
				return l.client(p)
			}) {
				mu.Unlock()
				continue
			}
			peers[addr] = p
		}
		mu.Unlock()
		select {
		case p.queue <- append([]byte(nil), buf[:n]...):
		default:
			l.drops.Add(1)
		}
	}
}

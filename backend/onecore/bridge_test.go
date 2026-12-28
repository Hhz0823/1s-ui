//go:build with_onecore && !openwrt_lite

package onecore

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	M "github.com/sagernet/sing/common/metadata"
)

// Both engines share a process. Closing the hop must never turn the
// route to either local target into a direct connection.
func TestBridgeTraffic(t *testing.T) {
	const ss = `"type":"shadowsocks","method":"aes-128-gcm","password":"loopback-only"`
	const snell = `"type":"snell","psk":"loopback-only","version":`
	for _, tc := range []struct{ name, in, out string }{
		{"shadowsocks", ss, ss},
		{"snell4-to-5", snell + "5", snell + "4"},
		{"snell6", snell + "6", snell + "6"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkBridgeTraffic(t, tc.in, tc.out) })
	}
}

func checkBridgeTraffic(t *testing.T, inbound, outbound string) {
	reserve := func(network string) int {
		t.Helper()
		if network == "udp" {
			pc, e := net.ListenPacket("udp4", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer pc.Close()
			return pc.LocalAddr().(*net.UDPAddr).Port
		}
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		u, err := net.ListenPacket("udp4", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		u.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer web.Close()
	echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		var b [2048]byte
		for {
			n, addr, e := echo.ReadFrom(b[:])
			if e != nil {
				return
			}
			_, _ = echo.WriteTo(b[:n], addr)
		}
	}()
	entry, udp, ss := reserve("tcp"), reserve("udp"), reserve("tcp")
	raw := []byte(fmt.Sprintf(`{"version":1,"sing_box":{"log":{"disabled":true},
 "inbounds":[{%[5]s,"tag":"local","listen":"127.0.0.1","listen_port":%[1]d}],
 "outbounds":[{"type":"direct","tag":"direct"},{%[6]s,"tag":"downstream","server":"127.0.0.1","server_port":%[1]d}]},
 "xray":{"log":{"loglevel":"none"},"inbounds":[
 {"protocol":"socks","listen":"127.0.0.1","port":%[2]d,"settings":{"auth":"noauth"}},
 {"protocol":"dokodemo-door","listen":"127.0.0.1","port":%[3]d,"settings":{"address":"127.0.0.1","port":%[4]d,"network":"udp"}}],
 "outbounds":[{"protocol":"sing-box","tag":"handoff","settings":{"outbound":"downstream"}}]}}`, ss, entry, udp, echo.LocalAddr().(*net.UDPAddr).Port, inbound, outbound))
	cfg, err := Parse(raw, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		bytes.Replace(raw, []byte(`"outbound":"downstream"`), []byte(`"outbound":"missing"`), 1),
		bytes.Replace(raw, []byte(`"tag":"handoff"`), []byte(`"tag":"handoff","streamSettings":{}`), 1),
		cfg.Xray,
	} {
		if _, err := Parse(bad, "auto"); err == nil {
			t.Fatal("invalid bridge accepted")
		}
	}
	running, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()
	proxy := &url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", entry)}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	get := func() bool {
		res, e := client.Get(web.URL)
		if e != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 204
	}
	if !get() {
		t.Fatal("bridged TCP failed")
	}
	conn, err := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", udp))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	for _, size := range []int{7, 1200, 31} {
		packet := bytes.Repeat([]byte{byte(size)}, size)
		if _, e := conn.Write(packet); e != nil {
			t.Fatal(e)
		}
		reply := make([]byte, 2048)
		if n, e := conn.Read(reply); e != nil || !bytes.Equal(reply[:n], packet) {
			t.Fatalf("UDP roundtrip %d: n=%d %v", size, n, e)
		}
	}
	if err := running.resources[0].Close(); err != nil {
		t.Fatal(err)
	}
	running.resources = running.resources[1:]
	if get() {
		t.Fatal("missing downstream fell back to direct")
	}
}

func TestReverseBridge(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer origin.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr()
	l.Close()
	raw := []byte(fmt.Sprintf(`{"version":1,"sing_box":{"log":{"disabled":true},"inbounds":[
 {"type":"mixed","tag":"local","listen":"127.0.0.1","listen_port":%d}],
 "outbounds":[{"type":"xray","tag":"handoff","outbound":"native"}]},
 "xray":{"log":{"loglevel":"none"},"outbounds":[{"protocol":"blackhole","tag":"deny"},
 {"protocol":"freedom","tag":"native"}]}}`, addr.(*net.TCPAddr).Port))
	cfg, err := Parse(raw, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		cfg.SingBox,
		bytes.Replace(raw, []byte(`"outbound":"native"`), []byte(`"outbound":"missing"`), 1),
		bytes.Replace(raw, []byte(`"protocol":"freedom"`), []byte(`"protocol":"sing-box","settings":{"outbound":"handoff"}`), 1),
	} {
		if _, err := Parse(bad, "auto"); err == nil {
			t.Fatal("invalid or cyclic bridge accepted")
		}
	}
	running, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()
	proxy := &url.URL{Scheme: "socks5", Host: addr.String()}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	res, err := client.Get(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatal("Xray native TCP selection")
	}
	exit, _ := running.resources[0].(*box.Box).Outbound().Outbound("handoff")
	var servers []net.PacketConn
	for i := range 2 {
		echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer echo.Close()
		servers = append(servers, echo)
		go func() {
			var b [256]byte
			for {
				n, src, e := echo.ReadFrom(b[:])
				if e != nil {
					return
				}
				_, _ = echo.WriteTo(append([]byte{byte(i)}, b[:n]...), src)
			}
		}()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	target := M.SocksaddrFromNet(servers[0].LocalAddr())
	pc, err := exit.ListenPacket(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	stop := context.AfterFunc(ctx, func() { pc.Close() })
	defer stop()
	for i := range 4 {
		dest := servers[i%2].LocalAddr()
		if _, err := pc.WriteTo([]byte{byte(i), 5}, dest); err != nil {
			t.Fatal(err)
		}
		var b [16]byte
		n, src, err := pc.ReadFrom(b[:])
		if err != nil || src.String() != dest.String() || !bytes.Equal(b[:n], []byte{byte(i % 2), byte(i), 5}) {
			t.Fatalf("mismatched datagram #%d: %v, %v", i, err, b[:n])
		}
	}
	running.slot.Store(nil)
	if conn, err := exit.DialContext(ctx, "tcp", target); err == nil {
		conn.Close()
		t.Fatal("stopped engine fell back to direct")
	}
}

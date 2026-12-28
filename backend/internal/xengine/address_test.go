//go:build with_onecore && !openwrt_lite

package xengine

import (
	M "github.com/sagernet/sing/common/metadata"
	xnet "github.com/xtls/xray-core/common/net"
	"testing"
)

func BenchmarkPacketAddress(b *testing.B) {
	for _, host := range []string{"192.0.2.42", "2001:db8:12:34::5", "example.org"} {
		dest := xnet.UDPDestination(xnet.ParseAddress(host), 443)
		b.Run(host, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				endpoint(dest)
			}
		})
	}
}

func TestPacketAddress(t *testing.T) {
	for _, host := range []string{"192.0.2.42", "2001:db8:12:34::5", "example.org", "::ffff:192.0.2.42"} {
		original := xnet.UDPDestination(xnet.ParseAddress(host), 443)
		if got := endpoint(original); got != M.ParseSocksaddrHostPort(original.Address.String(), 443) || xrayAddress(got) != original.Address {
			t.Fatal(host)
		}
	}
	if endpoint(xnet.Destination{}).IsValid() {
		t.Fatal("missing address accepted")
	}
}

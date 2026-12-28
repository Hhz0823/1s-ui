//go:build !openwrt_lite

package geoip

import "testing"

func TestOfflineCountry(t *testing.T) {
	for ip, want := range map[string]string{
		"1.0.0.0": "AU", "1.0.0.255": "AU", "::ffff:1.0.1.0": "CN",
		"localhost": "", "10.2.3.4": "", "100.64.0.1": "", "198.51.100.77": "", "203.0.113.2": "",
		"127.0.0.1": "", "[::1]": "", "2001:db8::1": "", "fc00::2": "", "fe80::1%lo0": "",
	} {
		if got := Country(ip); got != want {
			t.Errorf("%s: got %q want %q", ip, got, want)
		}
	}
	if c := Country("[2001:4860:4860::8888]"); len(c) != 2 || Country("2001:4860:4860::8888") != c {
		t.Fatal("IPv6 resolution")
	}
}

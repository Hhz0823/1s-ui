//go:build !openwrt_lite

// Package geoip looks up public addresses offline. IP Geolocation by DB-IP,
// https://db-ip.com, December 2026 Lite, CC BY 4.0. See generate.py for the
// reproducible conversion from CSV. Embedded as read-only data, no heap index.
package geoip

import (
	_ "embed"
	"encoding/binary"
	"net/netip"
	"sort"
	"strings"
)

//go:embed ranges.bin
var ranges string

var special = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("3fff::/20"),
}

func Country(host string) string {
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil || ip.Zone() != "" {
		return ""
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return ""
	}
	for _, p := range special {
		if p.Contains(ip) {
			return ""
		}
	}
	split := 4 + int(binary.BigEndian.Uint32([]byte(ranges[:4])))
	table := ranges[4:split]
	if ip.Is6() {
		if ip.As16()[0]>>5 != 1 {
			return ""
		} // current global unicast allocation, 2000::/3
		table = ranges[split:]
	} else if ip.As4()[0] == 0 || ip.As4()[0] >= 240 {
		return ""
	}
	addr := string(ip.AsSlice())
	stride := len(addr) + 2
	i := sort.Search(len(table)/stride, func(n int) bool {
		off := n * stride
		return table[off:off+len(addr)] >= addr
	}) * stride
	if i >= len(table) {
		return ""
	}
	code := table[i+len(addr) : i+stride]
	if code == "ZZ" {
		return ""
	}
	return code
}

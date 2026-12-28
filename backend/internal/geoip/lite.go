//go:build openwrt_lite

package geoip

// Router builds keep manual locations without embedding a country database.
func Country(string) string { return "" }

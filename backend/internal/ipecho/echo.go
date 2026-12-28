// Package ipecho validates the small responses from the panel's IP check
// endpoints. The frontend reads the same target list.
package ipecho

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const MaxBody = 64 << 10

//go:embed targets.json
var data []byte

var targets = func() []string {
	var values []string
	if json.Unmarshal(data, &values) != nil || len(values) == 0 {
		panic("invalid IP check target list")
	}
	return values
}()

var Default = targets[0]

// Match HTTPS endpoints only. Never interpret an unrelated site's JSON as
// proxy evidence, or follow a redirect from an IP service.
func Preset(target string) bool {
	return slices.Contains(targets, strings.TrimSuffix(target, "/"))
}

func IsJSON(u *url.URL) bool {
	return u != nil && u.Hostname() != "www.cloudflare.com" && Preset(u.String())
}

// ipapi.is anonymous replies use an English name where full responses give
// location.country_code. Use the existing CLDR data instead of guessing.
var names = sync.OnceValue(func() map[string]string {
	m := map[string]string{"united states of america": "US", "russian federation": "RU", "republic of korea": "KR", "korea, republic of": "KR", "vietnam": "VN", "turkey": "TR", "czech republic": "CZ"}
	for _, r := range language.Supported.Regions() {
		if r.IsCountry() {
			m[strings.ToLower(display.English.Regions().Name(r))] = r.String()
		}
	}
	return m
})

func country(values ...string) string {
	for _, value := range values {
		v := strings.TrimSpace(value)
		if len(v) == 2 {
			if r, err := language.ParseRegion(v); err == nil && r.IsCountry() {
				return r.String()
			}
		} else if len(v) > 2 && len(v) < 90 {
			if code := names()[strings.ToLower(v)]; code != "" {
				return code
			}
		}
	}
	return ""
}

func ParseJSON(u *url.URL, body []byte) (string, string, error) {
	var response struct {
		IP          string `json:"ip"`
		CountryCode string `json:"country_code"`
		Country     string `json:"country"`
		Location    struct {
			CountryCode string `json:"country_code"`
			Country     string `json:"country"`
		} `json:"location"`
		Error json.RawMessage `json:"error"`
	}
	if !IsJSON(u) || len(body) > MaxBody || json.Unmarshal(body, &response) != nil {
		return "", "", errors.New("invalid IP check response")
	}
	switch string(response.Error) {
	case "", "null", "false", "0", `""`:
	default:
		return "", "", errors.New("IP service returned an error; check the service quota")
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(response.IP))
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return "", "", errors.New("IP service did not return a valid exit IP")
	}
	ip = ip.Unmap()
	if u.Hostname() == "api-ipv4.ip.sb" && !ip.Is4() {
		return "", "", errors.New("IPv4 check returned a non-IPv4 address")
	}
	if u.Hostname() == "api-ipv6.ip.sb" && !ip.Is6() {
		return "", "", errors.New("IPv6 check returned a non-IPv6 address")
	}
	return ip.String(), country(response.CountryCode, response.Location.CountryCode, response.Location.Country, response.Country), nil
}

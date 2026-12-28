package ipecho

import (
	"bytes"
	"net/url"
	"testing"
)

func TestResponses(t *testing.T) {
	cases := []struct {
		index             int
		body, ip, country string
	}{
		{1, `{"ip":"203.0.113.7","country":"Japan","country_code":"jp","region_code":"13"}`, "203.0.113.7", "JP"},
		{2, `{"ip":"203.0.113.8","country_code":"GB"}`, "203.0.113.8", "GB"},
		{3, `{"ip":"2001:db8:0:1::2","country_code":"DE"}`, "2001:db8:0:1::2", "DE"},
		{4, `{"ip":"203.0.113.10","location":{"country_code":"FR"},"company":{"country":"US"}}`, "203.0.113.10", "FR"},
		{4, `{"ip":"203.0.113.11","country":"United States"}`, "203.0.113.11", "US"},
		{5, `{"ip":"203.0.113.12","location":{"country":"AT","country_name":"Austria"}}`, "203.0.113.12", "AT"},
		{3, `{"ip":"203.0.113.9","country_code":"HK"}`, "", ""},
		{2, `{"ip":"2001:db8::1"}`, "", ""},
		{4, `{"error":"quota","ip":"203.0.113.9"}`, "", ""},
		{4, `{"ip":"fe80::1%lo0"}`, "", ""},
		{5, `{"ip":"bad"}`, "", ""},
		{1, `{"ip":"10.0.0.1"}`, "", ""},
		{1, `<html>blocked</html>`, "", ""},
	}
	for _, c := range cases {
		u, _ := url.Parse(targets[c.index])
		ip, region, err := ParseJSON(u, []byte(c.body))
		if ip != c.ip || region != c.country || (err != nil) != (c.ip == "") {
			t.Errorf("target %d got %s %s %v", c.index, ip, region, err)
		}
	}
	if len(targets) != 6 || !Preset("https://api.ipapi.is/") {
		t.Fatal("preset list")
	}
	for _, target := range []string{"https://api.ip.sb.example/geoip", "https://api.ip.sb@invalid.test/geoip", "http://api.ip.sb/geoip", "https://api.ipapi.is?q=1.0.0.1"} {
		if Preset(target) {
			t.Fatal("not an IP check preset")
		}
	}
	u, _ := url.Parse(targets[1])
	if _, _, err := ParseJSON(u, bytes.Repeat([]byte{' '}, MaxBody+1)); err == nil {
		t.Fatal("oversized response accepted")
	}
}

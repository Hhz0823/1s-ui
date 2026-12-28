//go:build with_onecore && !openwrt_lite

package onecore

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestStandaloneBothEngines(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer origin.Close()
	a, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sb, xr := a.Addr().(*net.TCPAddr).Port, b.Addr().(*net.TCPAddr).Port
	a.Close()
	// Occupied second listener: the first one must be released on failure.
	doc := []byte(fmt.Sprintf(`{"version":1,"sing_box":{"log":{"disabled":true},
 "inbounds":[{"type":"mixed","tag":"local","listen":"127.0.0.1","listen_port":%d}],
 "outbounds":[{"type":"direct","tag":"direct"}]},
 "xray":{"log":{"loglevel":"none"},"inbounds":[{"protocol":"socks","listen":"127.0.0.1","port":%d,"settings":{"auth":"noauth"}}],
 "outbounds":[{"protocol":"socks","settings":{"address":"127.0.0.1","port":%d}}]}}`, sb, xr, sb))
	cfg, err := Parse(doc, "onecore")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range [][]byte{doc, cfg.Xray, cfg.SingBox} {
		auto, err := Parse(src, "auto")
		if err != nil || (len(auto.Xray) == 0 && len(auto.SingBox) == 0) {
			t.Fatalf("auto detection: %v", err)
		}
	}
	for _, bad := range []string{`{"log":{}}`, `{"route":{},"routing":{}}`, `{"inbounds":[{"type":"socks"},{"protocol":"socks"}]}`, `{"inbounds":["broken"]}`} {
		if _, err := Parse([]byte(bad), "auto"); err == nil {
			t.Fatal("ambiguous format accepted")
		}
	}
	if running, err := Start(cfg); err == nil {
		running.Close()
		t.Fatal("second occupied port accepted")
	}
	check, err := net.Listen("tcp", a.Addr().String())
	if err != nil {
		t.Fatal("first core still listening after rollback")
	}
	check.Close()
	b.Close()
	for range 2 {
		running, err := Start(cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, address := range []string{a.Addr().String(), b.Addr().String()} {
			proxy := &url.URL{Scheme: "socks5", Host: address}
			client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}, Timeout: 4 * time.Second}
			result, err := client.Get(origin.URL)
			if err != nil {
				running.Close()
				t.Fatal(err)
			}
			result.Body.Close()
			if result.StatusCode != 204 {
				running.Close()
				t.Fatal("payload not forwarded")
			}
		}
		if err := running.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []string{`{}`, `{"version":1,"unsupported":{}}`, `{"version":1,"sing_box":null}`,
		`{"version":1,"xray":{"outbounds":[{"protocol":"not-real"}]}}`, `{"version":1,"sing_box":{"outbounds":[{"type":"not-real"}]}}`} {
		if _, err = Parse(json.RawMessage(input), "onecore"); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}

func TestTsubasaStandaloneCheck(t *testing.T) {
	const link = "tsubasa://test-only-secret@example.org:15300?obfs=tls"
	for _, item := range []struct {
		opt   string
		valid bool
	}{
		{`"link":"` + link + `"`, true},
		{`"link":"tsubasa://invalid"`, false},
		{`"link":"` + link + `","detour":"unsafe"`, false},
	} {
		doc := `{"outbounds":[{"type":"tsubasa","tag":"local",` + item.opt + `}]}`
		if _, err := Parse([]byte(doc), "auto"); (err == nil) != item.valid {
			t.Fatalf("unexpected check result, valid=%t", item.valid)
		}
	}
}

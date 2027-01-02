package sub

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/gin-gonic/gin"
	"github.com/op/go-logging"
	"gopkg.in/yaml.v3"
)

func TestNodeExportAudit(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if e := database.InitDB(filepath.Join(t.TempDir(), "demo.db")); e != nil {
		t.Fatal(e)
	}
	gin.SetMode(gin.TestMode)
	db := database.GetDB()
	eng := gin.New()
	NewSubHandler(eng.Group("/sub"))
	const prefix = "vless://00000000-0000-4000-8000-000000000001@192.0.2.10:443?security=tls&sni=node.example&type="
	for i, name := range []string{"ws", "xhttp", "auto", "Proxy"} {
		tp := "ws"
		if name == "xhttp" {
			tp = name
		}
		in := model.Inbound{Tag: "node-" + name, Type: "vless", CoreType: model.CoreTypeXray, Options: json.RawMessage("{}"), OutJson: json.RawMessage("{}"), Addrs: json.RawMessage("[]")}
		if e := db.Create(&in).Error; e != nil {
			t.Fatal(e)
		}
		links, _ := json.Marshal([]map[string]string{{"type": "local", "remark": in.Tag, "uri": prefix + tp + "&path=%2Fdemo#" + name}})
		c := model.Client{Enable: true, Name: "demo" + jsonNumber(uint(i)), Config: json.RawMessage("{}"), Inbounds: json.RawMessage("[" + jsonNumber(in.Id) + "]"), Links: links}
		if e := db.Create(&c).Error; e != nil {
			t.Fatal(e)
		}
		for _, format := range []string{"clash", "json"} {
			w := httptest.NewRecorder()
			eng.ServeHTTP(w, httptest.NewRequest("GET", "/sub/"+c.Name+"?format="+format, nil))
			t.Logf("%s %s status=%d", name, format, w.Code)
			if name == "xhttp" {
				if w.Code != 400 {
					t.Errorf("%s must reject an unsupported-only feed, got %d", format, w.Code)
				}
				continue
			}
			if w.Code != 200 {
				t.Fatalf("%s %s failed with %d", name, format, w.Code)
			}
			if format == "json" {
				var cfg struct{ Outbounds []struct{ Tag string } }
				if e := json.Unmarshal(w.Body.Bytes(), &cfg); e != nil {
					t.Fatal(e)
				}
				seen := map[string]bool{}
				for _, ob := range cfg.Outbounds {
					if seen[ob.Tag] {
						t.Errorf("duplicate tag %q", ob.Tag)
					}
					seen[ob.Tag] = true
				}
				if len(seen) != 4 {
					t.Errorf("missing JSON node for %s", name)
				}
				continue
			}
			var cfg struct {
				Proxies []struct {
					Name string
					UDP  bool `yaml:"udp"`
				}
			}
			if err := yaml.Unmarshal(w.Body.Bytes(), &cfg); err != nil || len(cfg.Proxies) != 1 {
				t.Fatalf("invalid Clash feed for %s", name)
			}
			n := cfg.Proxies[0]
			if !n.UDP || n.Name == "Proxy" || n.Name == "Auto" || n.Name == "" {
				t.Errorf("unusable VLESS node %+v", n)
			}
		}
	}
}

func TestSubscriptionAddressIsolationAndClashTypes(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(filepath.Join(t.TempDir(), "subs.db")); err != nil {
		t.Fatal(err)
	}
	in := &model.Inbound{Type: "trojan", Tag: "edge", OutJson: json.RawMessage(`{"type":"trojan","tag":"edge","server":"origin.example","server_port":443,"tls":{"enabled":true,"server_name":"default.example"}}`),
		Addrs: json.RawMessage(`[{"server":"edge-a.example","server_port":"8443","tls":{"server_name":"a.example"}},{"server":"edge-b.example","tls":{"server_name":"b.example"}},{"server":"[2001:db8::1]"}]`)}
	obs, _, err := (&JsonService{}).getOutbounds(json.RawMessage(`{"trojan":{"password":"pw"}}`), []*model.Inbound{in}, nil)
	if err != nil || len(*obs) != 3 {
		t.Fatalf("missing nodes: %v", err)
	}
	for i, want := range []string{"a.example", "b.example", "default.example"} {
		o := (*obs)[i]
		if o["tls"].(map[string]any)["server_name"] != want || o["server_port"] != []int{8443, 443, 443}[i] {
			t.Errorf("shared TLS or lost port: %v", o)
		}
	}
	if (*obs)[2]["server"] != "2001:db8::1" {
		t.Errorf("expected unbracketed IPv6")
	}
	links := []map[string]any{
		{"type": "hysteria2", "tag": "hop", "server": "node", "server_port": 443, "password": "pw", "server_ports": []string{"8000:8010"}, "hop_interval": "10s", "up_mbps": 80, "tls": map[string]any{"enabled": true, "alpn": []string{"h3"}}},
		{"type": "vmess", "tag": "ws", "server": "node", "server_port": 443, "alter_id": 1, "security": "aes-128-gcm", "uuid": "00000000-0000-4000-8000-000000000001", "tls": map[string]any{"enabled": true, "alpn": []string{"http/1.1"}}, "transport": map[string]any{"type": "ws", "max_early_data": 2048}},
		{"type": "tuic", "tag": "tuic", "server": "node", "server_port": 443, "uuid": "00000000-0000-4000-8000-000000000002", "password": "p", "udp_relay_mode": "quic"},
		{"type": "socks", "tag": "legacy", "version": "4a", "server": "node", "server_port": 1080},
	}
	text, err := (&ClashService{}).ConvertToClashMeta(&links, basicClashConfig)
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Proxies []map[string]any }
	if err = yaml.Unmarshal([]byte(text), &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Proxies) != 3 {
		t.Errorf("SOCKS4 must not turn into SOCKS5: %d", len(c.Proxies))
	}
	if len(c.Proxies) < 3 {
		t.FailNow()
	}
	h, v, u := c.Proxies[0], c.Proxies[1], c.Proxies[2]
	if h["ports"] != "8000-8010" || h["hop-interval"] != 10 || h["up"] != 80 {
		t.Errorf("HY2 options lost: %v", h)
	}
	if v["alterId"] != 1 || v["cipher"] != "aes-128-gcm" || v["alpn"] == nil || v["ws-opts"].(map[string]any)["max-early-data"] != 2048 {
		t.Errorf("VMess options lost: %v", v)
	}
	if u["udp-relay-mode"] != "quic" {
		t.Errorf("TUIC options lost: %v", u)
	}
}

func TestXraySubscriptionRestoresMatchingCertificate(t *testing.T) {
	now := time.Now()
	key, cert, err := util.GenerateSelfSignedTLS("localhost", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	server, _ := json.Marshal(map[string]any{"certificate": strings.Split(string(cert), "\n"), "key": string(key)})
	in := &model.Inbound{Type: "trojan", Tag: "edge", CoreType: model.CoreTypeXray, Tls: &model.Tls{Server: server}}
	link := "trojan://test@localhost:443?security=tls&allowInsecure=1&pcs="
	links := map[string][]string{"edge": {link + util.CertSha256Hex(string(cert)) + "#node", link + strings.Repeat("0", 64) + "#stale"}}
	out, _, err := (&JsonService{}).getOutbounds(json.RawMessage(`{}`), []*model.Inbound{in}, links)
	if err != nil || len(*out) != 1 {
		t.Fatal("expected only the matching link", err)
	}
	tls := (*out)[0]["tls"].(map[string]any)
	if tls["insecure"] == true || util.CertPEMFromTLS(tls) != string(cert) {
		t.Fatal("missing or unverified client trust anchor")
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "PRIVATE KEY") {
		t.Fatal("exported server key")
	}
}

func TestTUICSubscriptionALPN(t *testing.T) {
	for _, tc := range []struct{ tls, want string }{
		{`{"enabled":true}`, "h3"},
		{`{"enabled":true,"alpn":[]}`, "h3"},
		{`{"enabled":true,"alpn":["custom"]}`, "custom"},
	} {
		in := &model.Inbound{Tag: "tuic", Type: "tuic", OutJson: json.RawMessage(`{"type":"tuic","server":"localhost","server_port":443,"tls":` + tc.tls + "}")}
		out, _, err := (&JsonService{}).getOutbounds(json.RawMessage(`{"tuic":{"uuid":"test","password":"test"}}`), []*model.Inbound{in}, nil)
		if err != nil || len(*out) != 1 {
			t.Fatal("missing TUIC outbound", err)
		}
		tls := (*out)[0]["tls"].(map[string]any)
		if got := util.StringList(tls["alpn"]); len(got) != 1 || got[0] != tc.want {
			t.Fatalf("ALPN %v, want %s", got, tc.want)
		}
	}
}

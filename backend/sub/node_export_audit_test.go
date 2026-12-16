package sub

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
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

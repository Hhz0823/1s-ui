//go:build !openwrt_lite

package service

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
)

func TestCFOriginRestrictions(t *testing.T) {
	control := setupQuickAddTest(t)
	ordinary := model.Inbound{Addrs: json.RawMessage(`[{"server":"example.com","remark":"cf_proxy"}]`)}
	if cf, err := cloudflareEntry(&ordinary); cf != nil || err != nil {
		t.Fatal("a remark must not turn a normal address into a Cloudflare origin")
	}
	opts := CFOrigin{Domain: "Example.COM", Port: 443, Transport: "ws", Path: "/test", Proxy: "tunnel"}
	req := RemoteQuickAddRequest{Cloudflare: &opts, Protocol: "vless", CoreType: "sing-box", Port: 49555, Count: 1}
	for _, alter := range []func(*RemoteQuickAddRequest){
		func(r *RemoteQuickAddRequest) { r.Cloudflare.Domain = "bad.example.com\nserver {}" },
		func(r *RemoteQuickAddRequest) { r.Cloudflare.Domain = "127.0.0.1" },
		func(r *RemoteQuickAddRequest) { r.Cloudflare.Port = 80 },
		func(r *RemoteQuickAddRequest) { r.Cloudflare.Transport = "grpc"; r.Cloudflare.Path = "test" },
		func(r *RemoteQuickAddRequest) {
			r.Cloudflare.Proxy = "caddy"
			r.Cloudflare.Port = 8443
			r.Cloudflare.Transport = "grpc"
			r.Cloudflare.Path = "test"
		},
		func(r *RemoteQuickAddRequest) { r.Cloudflare.Path = "/x/../config" },
		func(r *RemoteQuickAddRequest) { r.Advanced = map[string]any{"listen": "0.0.0.0"} },
		func(r *RemoteQuickAddRequest) { r.Protocol = "mixed" },
		func(r *RemoteQuickAddRequest) { r.Count = 2 },
		func(r *RemoteQuickAddRequest) { r.VlessVariant = "reality-vision" },
	} {
		bad, options := req, opts
		bad.Cloudflare = &options
		alter(&bad)
		if validateRemoteQuickAddRequest(&bad) == nil {
			t.Errorf("invalid CF request accepted %+v", bad)
		}
	}
	first, err := control.QuickAddLocalInbounds(req, "test")
	if err != nil {
		t.Fatal(err)
	}
	req.Port++
	before, _ := control.CurrentRevision()
	if _, err = control.QuickAddLocalInbounds(req, "test"); err == nil {
		t.Fatal("two servers published on the same public address")
	}
	if after, _ := control.CurrentRevision(); before != after {
		t.Fatal("duplicate origin changed the revision")
	}
	entry, err := control.InboundEditor(first.Created[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	entry.Inbound["listen"] = "0.0.0.0"
	raw, _ := json.Marshal(entry.Inbound)
	if _, err = control.ConfigService.Save("inbounds", "edit", raw, "", "test", "example.com"); err == nil {
		t.Fatal("opened plaintext origin to the internet")
	}
	var rows int64
	if database.GetDB().Model(&model.Client{}).Count(&rows).Error != nil || rows != 1 {
		t.Fatal("orphaned client")
	}
	entries, err := CloudflareEntries()
	if err != nil || len(entries) < 2 || entries[len(entries)-1].Domain != "example.com" {
		t.Fatalf("missing saved origin %v", err)
	}
}

func TestCFOriginMatrix(t *testing.T) {
	for _, engine := range []string{"sing-box", "xray"} {
		for _, protocol := range []string{"vless", "vmess", "trojan"} {
			for _, kind := range []string{"ws", "grpc"} {
				t.Run(engine+"/"+protocol+"/"+kind, func(t *testing.T) {
					control := setupXrayQuickAddTest(t, stubXrayBinary(t))
					item := addCFNode(t, control, engine, protocol, kind, "example.com")
					out, _, err := util.GetOutbound(item.Link, 0)
					if err != nil {
						t.Fatal(err)
					}
					tls, _ := (*out)["tls"].(map[string]any)
					tr, _ := (*out)["transport"].(map[string]any)
					if (*out)["server"] != "example.com" || fmt.Sprint((*out)["server_port"]) != "443" || tls["enabled"] != true || tls["server_name"] != "example.com" || tls["insecure"] == true || tr["type"] != kind || tr["path"] != "/ws" && tr["service_name"] != "stream" || (*out)["flow"] != "" && (*out)["flow"] != nil {
						t.Fatal("public TLS endpoint, transport or flow mismatch")
					}
					if domains, err := CDNTargets(); err != nil || len(domains) != 1 || domains[0] != "example.com:443" {
						t.Fatal("not selectable for edge measurement")
					}
				})
			}
		}
	}
}

func addCFNode(t *testing.T, control *LocalControlService, engine, protocol, kind, domain string) RemoteQuickAddItem {
	t.Helper()
	path := "/ws"
	if kind == "grpc" {
		path = "stream"
	}
	cf := CFOrigin{Domain: domain, Port: 443, Transport: kind, Path: path, Proxy: "nginx"}
	res, err := control.QuickAddLocalInbounds(RemoteQuickAddRequest{CoreType: engine, Protocol: protocol, Count: 1, Port: freeLocalPort(t), Cloudflare: &cf}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || res.Created[0].Link == "" {
		t.Fatal("origin creation did not produce link")
	}
	return res.Created[0]
}

// Terminate TLS locally, as the two reverse proxy templates do. Use the actual
// imported node with a test CA and a loopback destination instead of the edge.
func TestCFOriginCarriesTraffic(t *testing.T) {
	client := requireSingBoxClient(t)
	binary := requireXrayBinary(t)
	for _, engine := range []string{"sing-box", "xray"} {
		for _, protocol := range []string{"vless", "vmess", "trojan"} {
			for _, kind := range []string{"ws", "grpc"} {
				t.Run(engine+"/"+protocol+"/"+kind, func(t *testing.T) {
					control := setupXrayQuickAddTest(t, binary)
					item := addCFNode(t, control, engine, protocol, kind, "example.com")
					if engine == "xray" {
						startQuickAddXrayServer(t, control, item.Port)
					} else {
						startQuickAddSingBoxServer(t, control)
					}
					destination, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", item.Port))
					reverse := httputil.NewSingleHostReverseProxy(destination)
					if kind == "grpc" {
						protocols := &http.Protocols{}
						protocols.SetUnencryptedHTTP2(true)
						reverse.Transport = &http.Transport{Protocols: protocols}
					}
					server := httptest.NewUnstartedServer(reverse)
					server.EnableHTTP2 = kind == "grpc"
					server.StartTLS()
					t.Cleanup(server.Close)
					out, _, err := util.GetOutbound(item.Link, 0)
					if err != nil {
						t.Fatal(err)
					}
					(*out)["server"], (*out)["server_port"] = "127.0.0.1", server.Listener.Addr().(*net.TCPAddr).Port
					cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
					(*out)["tls"].(map[string]any)["certificate"] = strings.Split(strings.TrimSpace(string(cert)), "\n")
					socks := startSingBoxClient(t, client, *out)
					if err = fetchThroughSocks(socks, quickAddProbe(t)); err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

//go:build !openwrt_lite && with_quic && with_grpc

package service

import (
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
)

// Exercise the catalog itself. No example from a previous release is reused.
// All servers, clients and the HTTP destination stay on loopback.
func TestDualCoreCatalog(t *testing.T) {
	control := setupXrayQuickAddTest(t, requireXrayBinary(t))
	var pair []RemoteQuickAddItem
	for _, engine := range []string{model.CoreTypeSingBox, model.CoreTypeXray} {
		for _, proto := range remoteQuickAddProtocols[engine] {
			t.Run(engine+"/"+proto, func(t *testing.T) {
				req := RemoteQuickAddRequest{
					CoreType: engine, Protocol: proto, Count: 1, Port: freeLocalPort(t),
					PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"},
				}
				if engine == model.CoreTypeXray && slices.Contains(missingXrayProtocols(), proto) {
					before, _ := control.CurrentRevision()
					if _, err := control.QuickAddLocalInbounds(req, "test"); err == nil {
						t.Fatal("unsupported protocol accepted")
					}
					if after, _ := control.CurrentRevision(); before != after {
						t.Fatal("unsupported protocol left records")
					}
					t.Log("unsupported by installed binary, blocked before save")
					return
				}
				res, err := control.QuickAddLocalInbounds(req, "test")
				if err != nil {
					t.Fatal(err)
				}
				if len(res.Created) != 1 || res.PartialError != "" {
					t.Fatal("partial creation")
				}
				item := res.Created[0]
				if remoteQuickAddClientProtocols[proto] && (item.ClientID == 0 || item.Link == "") {
					t.Fatal("missing credentials or share link")
				}
				if proto == "mixed" {
					pair = append(pair, item)
				}
			})
		}
	}
	if t.Failed() {
		return
	}
	raw, err := control.GetConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if err = corePtr.Start(*raw); err != nil {
		t.Fatal(err)
	}
	defer corePtr.Stop()
	xr, err := control.GetXrayConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err = xrayPtr.Start(allowLoopbackTargets(t, *xr)); err != nil {
		t.Fatal(err)
	}
	defer xrayPtr.Stop()
	audit, err := control.AuditCores()
	if err != nil || !audit.Xray.Running || !audit.SingBox.Running || audit.Xray.Checked != "valid" || audit.SingBox.Checked != "valid" {
		t.Fatalf("core report %#v, %v", audit, err)
	}
	target := quickAddProbe(t)
	check := func(item RemoteQuickAddItem) {
		t.Helper()
		var c model.Client
		if err := database.GetDB().First(&c, item.ClientID).Error; err != nil {
			t.Fatal(err)
		}
		var accounts map[string]struct{ Username, Password string }
		if err := json.Unmarshal(c.Config, &accounts); err != nil {
			t.Fatal(err)
		}
		cred := accounts["mixed"]
		if cred.Username == "" || cred.Password == "" {
			t.Fatal("empty account")
		}
		for _, scheme := range []string{"http", "socks5"} {
			proxy := &url.URL{Scheme: scheme, Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(item.Port)), User: url.UserPassword(cred.Username, cred.Password)}
			tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
			client := http.Client{Transport: tr, Timeout: 4 * time.Second}
			res, err := client.Get(target)
			if err != nil {
				t.Fatalf("%s %s failed to forward", item.Tag, scheme)
			}
			res.Body.Close()
			if res.StatusCode != 204 {
				t.Fatalf("%s %s returned %d", item.Tag, scheme, res.StatusCode)
			}
		}
	}
	if len(pair) != 2 {
		t.Fatal("missing dual core pair")
	}
	for _, item := range pair {
		check(item)
	}
	// A sing-box-only restart must not close accepted Xray sockets.
	held, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(pair[1].Port)), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	_ = held.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err = held.Write([]byte{5, 1}); err != nil {
		t.Fatal(err)
	}
	if err = control.ConfigService.RestartSingBoxCore(); err != nil {
		t.Fatal(err)
	}
	if _, err = held.Write([]byte{2}); err != nil {
		t.Fatal(err)
	}
	var method [2]byte
	if _, err = io.ReadFull(held, method[:]); err != nil || method != [2]byte{5, 2} {
		t.Fatalf("lost Xray session during sing-box restart: %v", err)
	}
	for _, item := range pair {
		check(item)
	}
	for _, engine := range []string{model.CoreTypeXray, model.CoreTypeSingBox} {
		editor, err := control.InboundEditor(pair[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		editor.Inbound["core_type"] = engine
		body, err := json.Marshal(editor.Inbound)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = control.ConfigService.Save("inbounds", "edit", body, "", "test", "127.0.0.1"); err != nil {
			t.Fatalf("handoff to %s: %v", engine, err)
		}
		for _, item := range pair {
			check(item)
		}
	}
}

func TestMixedLegacyCredentials(t *testing.T) {
	control := setupXrayQuickAddTest(t, stubXrayBinary(t))
	for _, engine := range []string{model.CoreTypeSingBox, model.CoreTypeXray} {
		res, err := control.QuickAddLocalInbounds(RemoteQuickAddRequest{
			CoreType: engine, Protocol: "mixed", Count: 1, Port: freeLocalPort(t),
			PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"},
		}, "test")
		if err != nil {
			t.Fatal(err)
		}
		item, db := res.Created[0], database.GetDB()
		var in model.Inbound
		if err = db.First(&in, item.ID).Error; err != nil {
			t.Fatal(err)
		}
		cred := json.RawMessage(`{"mixed":{"username":"u","password":"a"},"socks":{"username":"u","password":"b"},"http":{"username":"u","password":"c"}}`)
		if err = db.Model(&model.Client{}).Where("id = ?", item.ClientID).Update("config", cred).Error; err != nil {
			t.Fatal(err)
		}
		want := "a"
		other := model.CoreTypeXray
		if engine == model.CoreTypeXray {
			want, other = "b", model.CoreTypeSingBox
			accounts, err := control.InboundService.fetchXrayAccountClients(db, in.Id, "mixed")
			if err != nil || len(accounts) != 1 || accounts[0]["pass"] != want {
				t.Fatal("Xray legacy credential changed")
			}
		} else {
			users, err := control.InboundService.fetchUsers(db, "mixed", in.Id, nil)
			var cfg struct{ Password string }
			if err != nil || len(users) != 1 || json.Unmarshal(users[0], &cfg) != nil || cfg.Password != want {
				t.Fatal("sing-box legacy credential changed")
			}
		}
		links := util.LinkGenerator(cred, &in, "127.0.0.1", "")
		if len(links) != 3 {
			t.Fatalf("expected SOCKS, v2rayN HTTP and HTTP links, got %d", len(links))
		}
		for _, link := range links {
			out, _, err := util.GetOutbound(link, 0)
			if err != nil || (*out)["username"] != "u" || (*out)["password"] != want {
				t.Fatalf("%s published a different credential for %q: %v", engine, link, err)
			}
		}
		editor, err := control.InboundEditor(item.ID)
		if err != nil {
			t.Fatal(err)
		}
		editor.Inbound["core_type"] = other
		raw, _ := json.Marshal(editor.Inbound)
		if _, err = control.ConfigService.Save("inbounds", "edit", raw, "", "test", "127.0.0.1"); err == nil {
			t.Fatal("ambiguous credentials should not silently rotate")
		}
	}
}

func TestLiveHandoffToStoppedCore(t *testing.T) {
	control := setupXrayQuickAddTest(t, stubXrayBinary(t))
	t.Setenv("SUI_XRAY_ON_DEMAND", "true")
	port := freeLocalPort(t)
	res, err := control.QuickAddLocalInbounds(RemoteQuickAddRequest{
		CoreType: model.CoreTypeSingBox, Protocol: "mixed", Count: 1, Port: port,
		PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"},
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := control.GetConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if err = corePtr.Start(*raw); err != nil {
		t.Fatal(err)
	}
	defer corePtr.Stop()
	t.Setenv("SUI_SKIP_CORE", "false")
	item := res.Created[0]
	editor, err := control.InboundEditor(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	editor.Inbound["core_type"] = model.CoreTypeXray
	body, _ := json.Marshal(editor.Inbound)
	if _, err = control.ConfigService.Save("inbounds", "edit", body, "", "test", "127.0.0.1"); err == nil || xrayPtr.IsRunning() {
		t.Fatal("live handoff to an offline on-demand core should be refused")
	}
	var saved model.Inbound
	if database.GetDB().First(&saved, item.ID).Error != nil || saved.RuntimeCore() != model.CoreTypeSingBox {
		t.Fatal("failed handoff changed the stored core")
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(item.Port)), time.Second)
	if err != nil {
		t.Fatal("original listener was released")
	}
	conn.Close()
}

// The client only sees a share link, never the server's database.
func TestDualCoreClientImports(t *testing.T) {
	client := requireSingBoxClient(t)
	binary := requireXrayBinary(t)
	for _, engine := range []string{"sing-box", "xray"} {
		for _, proto := range []string{"socks", "http", "mixed", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "anytls", "vless"} {
			if !slices.Contains(remoteQuickAddProtocols[engine], proto) || engine == "xray" && proto == "vless" {
				continue
			} // XHTTP uses an Xray client in the VLESS tests.
			t.Run(engine+"/"+proto, func(t *testing.T) {
				control := setupXrayQuickAddTest(t, binary)
				if engine == "xray" && slices.Contains(missingXrayProtocols(), proto) {
					t.Skip("not supported by this binary")
				}
				req := RemoteQuickAddRequest{CoreType: engine, Protocol: proto, Count: 1, Port: freeLocalPort(t), PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"}}
				res, err := control.QuickAddLocalInbounds(req, "test")
				if err != nil {
					t.Fatal(err)
				}
				if engine == "xray" {
					raw, err := control.GetXrayConfig()
					if err != nil {
						t.Fatal(err)
					}
					if err = xrayPtr.Start(allowLoopbackTargets(t, *raw)); err != nil {
						t.Fatal(err)
					}
					defer xrayPtr.Stop()
				} else {
					startQuickAddSingBoxServer(t, control)
				}
				target := quickAddProbe(t)
				links := clientLinks(t, res.Created[0].ClientID)
				if len(links) == 0 {
					t.Fatal("missing import link")
				}
				for _, link := range links {
					out, _, err := util.GetOutbound(link, 0)
					if err != nil {
						t.Fatal(err)
					}
					if (*out)["server"] != "127.0.0.1" {
						t.Fatal("unexpected destination")
					}
					port := startSingBoxClient(t, client, *out)
					if err = fetchThroughSocks(port, target); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

// Only validate configs. Never start a TUN interface or change host routing.
func TestManualInboundConfigValidation(t *testing.T) {
	for _, kind := range []string{"hysteria", "shadowtls", "tun", "redirect", "tproxy", "wireguard"} {
		t.Run(kind, func(t *testing.T) {
			binary := ""
			if kind == "wireguard" {
				binary = requireXrayBinary(t)
			}
			c := setupXrayQuickAddTest(t, binary)
			ids := ""
			o := map[string]any{"tag": "manual-" + kind, "type": kind, "listen": "127.0.0.1", "listen_port": 38781}
			switch kind {
			case "wireguard":
				s := ServerService{}
				o["core_type"] = model.CoreTypeXray
				o["secret_key"] = strings.TrimPrefix(s.generateWireGuardKey("")[0], "PrivateKey: ")
				o["peers"] = []any{map[string]any{"public_key": strings.TrimPrefix(s.generateWireGuardKey("")[1], "PublicKey: "), "allowed_ips": []string{"192.0.2.10/32"}}}
			case "hysteria":
				cert, err := newPinnedTLS("test", "localhost")
				if err != nil {
					t.Fatal(err)
				}
				if err = database.GetDB().Create(cert).Error; err != nil {
					t.Fatal(err)
				}
				o["up_mbps"], o["down_mbps"], o["tls_id"] = 100, 100, cert.Id
			case "shadowtls":
				o["version"] = 3
				o["handshake"] = map[string]any{"server": "127.0.0.1", "server_port": 443}
				if _, err := c.ConfigService.Save("inbounds", "new", mustJSON(o), "", "test", "127.0.0.1"); err == nil {
					t.Fatal("created ShadowTLS v3 without a user")
				}
				client := model.Client{Name: "tester", Enable: true, Config: json.RawMessage(`{"shadowtls":{"name":"tester","password":"test-password"}}`), Inbounds: json.RawMessage(`[]`)}
				if err := database.GetDB().Create(&client).Error; err != nil {
					t.Fatal(err)
				}
				ids = strconv.Itoa(int(client.Id))
			case "tun":
				delete(o, "listen")
				delete(o, "listen_port")
				o["auto_route"], o["address"], o["stack"] = false, []string{"192.0.2.1/30"}, "system"
			}
			if _, err := c.ConfigService.Save("inbounds", "new", mustJSON(o), ids, "test", "127.0.0.1"); err != nil {
				t.Fatal(err)
			}
			if kind == "wireguard" {
				r, err := c.AuditCores()
				if err != nil || r.Xray.Checked != "valid" || r.Xray.Protocols[kind] != 1 {
					t.Fatal("WireGuard configuration failed validation")
				}
				return
			}
			config, err := c.GetConfig("")
			if err != nil {
				t.Fatal(err)
			}
			if err = core.ValidateConfig(*config); err != nil {
				t.Fatal(err)
			}
			if kind == "shadowtls" {
				if err := database.GetDB().Model(&model.Client{}).Where("id = ?", ids).Update("enable", false).Error; err != nil {
					t.Fatal(err)
				}
				after, err := c.GetConfig("")
				if err != nil || strings.Contains(string(*after), "manual-shadowtls") || core.ValidateConfig(*after) != nil {
					t.Fatal("disabled ShadowTLS account blocked core restart")
				}
			}
		})
	}
}

func startTunnelFixture(t *testing.T, control *LocalControlService) string {
	t.Helper()
	raw, err := control.GetXrayConfig()
	if err != nil {
		t.Fatal(err)
	}
	// The virtual tunnel routes a TEST-NET address to the local HTTP fixture.
	target := quickAddProbe(t)
	var cfg map[string]any
	if err = json.Unmarshal(allowLoopbackTargets(t, *raw), &cfg); err != nil {
		t.Fatal(err)
	}
	redirected := false
	for _, entry := range cfg["outbounds"].([]any) {
		ob := entry.(map[string]any)
		if ob["protocol"] == "freedom" {
			ob["settings"].(map[string]any)["redirect"] = strings.TrimPrefix(target, "http://")
			redirected = true
		}
	}
	if !redirected {
		t.Fatal("missing fixture exit")
	}
	body, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = xrayPtr.Start(body); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = xrayPtr.Stop() })
	return strings.Replace(target, "127.0.0.1", "192.0.2.50", 1)
}

func TestMasqueDesktopLinksCarryTraffic(t *testing.T) {
	binary := requireXrayBinary(t)
	t.Setenv("SUI_ENGINE", "onecore")
	if !sharedXrayExits() {
		t.Skip("integrated build required")
	}
	for _, alpn := range []string{"h2", "h3"} {
		t.Run(alpn, func(t *testing.T) {
			control := setupXrayQuickAddTest(t, binary)
			created, err := control.QuickAddLocalInbounds(RemoteQuickAddRequest{
				CoreType: "xray", Protocol: "masque", Count: 1, Port: freeLocalPort(t),
				PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1", "masque_alpn": alpn},
			}, "test")
			if err != nil {
				t.Fatal(err)
			}
			links := clientLinks(t, created.Created[0].ClientID)
			if len(links) != 2 || len(parseClientLinks(strings.Join(links, "\n"))) != 1 {
				t.Fatal("MASQUE companion pairing")
			}
			target := startTunnelFixture(t, control)
			for i, link := range links {
				node, err := parseClientShare(link)
				if err != nil || node.protocol != "xray-masque" {
					t.Fatalf("link %d import failed: %v", i, err)
				}
				native, err := clientNativeExit(model.ProxyClientNode{Protocol: node.protocol, Outbound: node.outbound})
				if err != nil {
					t.Fatal(err)
				}
				socks := startXrayClientOutbound(t, binary, native.config)
				if err = fetchThroughSocks(socks, target); err != nil {
					t.Fatalf("link %d traffic: %v", i, err)
				}
			}
		})
	}
}

func TestWireGuardAndXHTTP3Traffic(t *testing.T) {
	binary := requireXrayBinary(t)
	t.Run("wireguard", func(t *testing.T) {
		c := setupXrayQuickAddTest(t, binary)
		service := ServerService{}
		server, client := service.generateWireGuardKey(""), service.generateWireGuardKey("")
		port := freeLocalPort(t)
		entry := map[string]any{"type": "wireguard", "tag": "wg", "core_type": "xray", "listen": "127.0.0.1", "listen_port": port,
			"secret_key": strings.TrimPrefix(server[0], "PrivateKey: "), "peers": []any{map[string]any{"public_key": strings.TrimPrefix(client[1], "PublicKey: "), "allowed_ips": []string{"192.0.2.10"}}}}
		if _, err := c.ConfigService.Save("inbounds", "new", mustJSON(entry), "", "test", "127.0.0.1"); err != nil {
			t.Fatal(err)
		}
		target := startTunnelFixture(t, c)
		out := map[string]any{"protocol": "wireguard", "settings": map[string]any{"noKernelTun": true, "secretKey": strings.TrimPrefix(client[0], "PrivateKey: "),
			"address": []string{"192.0.2.10/32"}, "peers": []any{map[string]any{"publicKey": strings.TrimPrefix(server[1], "PublicKey: "), "endpoint": "127.0.0.1:" + strconv.Itoa(port)}}}}
		if err := fetchThroughSocks(startXrayClientOutbound(t, binary, out), target); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("xhttp-h3", func(t *testing.T) {
		c := setupXrayQuickAddTest(t, binary)
		nodes, err := c.QuickAddLocalInbounds(RemoteQuickAddRequest{CoreType: "xray", Protocol: "vless", VlessVariant: VlessVariantTLSH3, Count: 1, Port: freeLocalPort(t), PublicHost: "127.0.0.1", Advanced: map[string]any{"listen": "127.0.0.1"}}, "test")
		if err != nil {
			t.Fatal(err)
		}
		out, err := util.XrayShareOutbound(quickAddClientLink(t, nodes.Created[0].ClientID))
		if err != nil {
			t.Fatal(err)
		}
		target := startTunnelFixture(t, c)
		if err = fetchThroughSocks(startXrayClientOutbound(t, binary, out), target); err != nil {
			t.Fatal(err)
		}
	})
}

func TestManualHysteriaTraffic(t *testing.T) {
	client := requireSingBoxClient(t)
	c := setupQuickAddTest(t)
	cert, err := newPinnedTLS("test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	if err = db.Create(cert).Error; err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"type": "hysteria", "tag": "hy1", "listen": "127.0.0.1", "listen_port": freeLocalPort(t), "tls_id": cert.Id, "up_mbps": 100, "down_mbps": 90, "obfs": "local-test"}
	if _, err = c.ConfigService.Save("inbounds", "new", mustJSON(in), newInboundUser, "test", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	var account model.Client
	if err = db.First(&account).Error; err != nil {
		t.Fatal(err)
	}
	links := clientLinks(t, account.Id)
	if len(links) != 2 || len(parseClientLinks(strings.Join(links, "\n"))) != 1 {
		t.Fatal("missing or duplicate HY1 clients", len(links))
	}
	startQuickAddSingBoxServer(t, c)
	target := quickAddProbe(t)
	for i, link := range links {
		out, _, e := util.GetOutbound(link, 0)
		if e != nil {
			t.Fatal(e)
		}
		if e = fetchThroughSocks(startSingBoxClient(t, client, *out), target); e != nil {
			t.Fatalf("HY1 link %d: %v", i, e)
		}
	}
}

func TestForwardingInboundTraffic(t *testing.T) {
	for _, kind := range []string{"direct", "dokodemo-door", "shadowtls"} {
		t.Run(kind, func(t *testing.T) {
			engine, binary, client := "sing-box", "", ""
			if kind == "dokodemo-door" {
				engine, binary = "xray", requireXrayBinary(t)
			}
			if kind == "shadowtls" {
				client = requireSingBoxClient(t)
			}
			c := setupXrayQuickAddTest(t, binary)
			target := quickAddProbe(t)
			u, _ := url.Parse(target)
			p, _ := strconv.Atoi(u.Port())
			port := freeLocalPort(t)
			args := map[string]any{"listen": "127.0.0.1", "network": "tcp", "override_address": u.Hostname(), "override_port": p}
			protocol := kind
			if kind == "dokodemo-door" {
				args = map[string]any{"listen": "127.0.0.1", "network": "tcp", "address": u.Hostname(), "port": p, "follow_redirect": false}
			}
			if kind == "shadowtls" {
				protocol = "direct"
			}
			created, err := c.QuickAddLocalInbounds(RemoteQuickAddRequest{Protocol: protocol, CoreType: engine, Port: port, PublicHost: "127.0.0.1", Count: 1, Tag: "local-destination", Advanced: args}, "test")
			if err != nil {
				t.Fatal(err)
			}
			if len(created.Created) != 1 || created.Created[0].ClientID != 0 {
				t.Fatal("forwarders must not publish client credentials")
			}
			port = created.Created[0].Port
			if kind == "shadowtls" {
				handshake := httptest.NewTLSServer(http.NotFoundHandler())
				defer handshake.Close()
				entry := freeLocalPort(t)
				h := map[string]any{"type": kind, "version": 3, "tag": "local-shadow", "listen": "127.0.0.1", "listen_port": entry, "handshake": map[string]any{"server": "127.0.0.1", "server_port": handshake.Listener.Addr().(*net.TCPAddr).Port}, "detour": "local-destination"}
				if _, err = c.ConfigService.Save("inbounds", "new", mustJSON(h), newInboundUser, "test", "127.0.0.1"); err != nil {
					t.Fatal(err)
				}
				var account model.Client
				if err = database.GetDB().First(&account).Error; err != nil {
					t.Fatal(err)
				}
				pass := mapFromRaw(account.Config)["shadowtls"].(map[string]any)["password"]
				startQuickAddSingBoxServer(t, c)
				out := map[string]any{"type": "shadowtls", "tag": "local-test", "version": 3, "server": "127.0.0.1", "server_port": entry, "password": pass, "tls": map[string]any{"enabled": true, "server_name": "example.com", "certificate": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: handshake.Certificate().Raw}))}}
				if e := fetchThroughSocks(startSingBoxClient(t, client, out), target); e != nil {
					t.Fatal(e)
				}
				return
			}
			if engine == "xray" {
				startQuickAddXrayServer(t, c, port)
			} else {
				startQuickAddSingBoxServer(t, c)
			}
			h := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
			defer h.CloseIdleConnections()
			resp, err := h.Get("http://127.0.0.1:" + strconv.Itoa(port))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 204 {
				t.Fatal("missing local response")
			}
		})
	}
}

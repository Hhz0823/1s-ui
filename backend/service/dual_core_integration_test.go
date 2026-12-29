//go:build !openwrt_lite && with_quic && with_grpc

package service

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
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
		if len(links) != 2 {
			t.Fatal("missing HTTP or SOCKS link")
		}
		for _, link := range links {
			out, _, err := util.GetOutbound(link, 0)
			if err != nil || (*out)["username"] != "u" || (*out)["password"] != want {
				t.Fatalf("%s published a different credential", engine)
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

package util

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/database/model"
)

// v2rayNImported mirrors the parsed ProfileItem produced by upstream 2dust/v2rayN
// (FmtHandler.ResolveConfig + InnerFmt.Resolve + ProfileItem.IsValid + Add*Server).
type v2rayNImported struct {
	ConfigType     int
	CoreType       int
	Address        string
	Port           int
	Username       string
	Password       string
	Remarks        string
	Network        string
	StreamSecurity string
	Sni            string
	Alpn           string
	Fingerprint    string
	PublicKey      string
	ShortId        string
	SpiderX        string
	Mldsa65Verify  string
	Cert           string
	CertSha        string
	AllowInsecure  bool
	SsMethod       string
	VmessSecurity  string
	Flow           string
	VlessEnc       string
	XhttpMode      string
	GrpcMode       string
	GrpcAuthority  string
	KcpHeaderType  string
	KcpSeed        string
	MasquePath     string
	CongestionCtrl string
	CustomType     string
}

var (
	v2rayNFlows           = []string{"", "xtls-rprx-vision", "xtls-rprx-vision-udp443"}
	v2rayNVmessSecurities = []string{"aes-128-gcm", "chacha20-poly1305", "auto", "none", "zero"}
	v2rayNSsSecurities    = []string{
		"aes-256-gcm", "aes-192-gcm", "aes-128-gcm", "chacha20-ietf-poly1305",
		"xchacha20-ietf-poly1305", "none", "2022-blake3-aes-128-gcm",
		"2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305",
	}
	v2rayNNetworks = []string{"raw", "xhttp", "kcp", "grpc", "ws", "httpupgrade", "xdrive"}
)

// simulateV2rayNSubscriptionImport faithfully models v2rayN's ConfigDbHandler.AddBatchServers
// (AddBatchServersCommon + AddBatchServers4InnerUri) for a subscription payload.
func simulateV2rayNSubscriptionImport(t *testing.T, links []string) []v2rayNImported {
	t.Helper()
	var imported []v2rayNImported
	for _, raw := range links {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(raw), "v2rayn://") {
			if item, ok := parseV2rayNInner(t, raw); ok {
				imported = append(imported, item)
			}
			continue
		}
		if item, ok := parseV2rayNCommon(t, raw); ok {
			imported = append(imported, item)
		}
	}
	return imported
}

func parseV2rayNInner(t *testing.T, raw string) (v2rayNImported, bool) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("v2rayn URI failed System.Uri parse: %q: %v", raw, err)
	}
	seg := strings.TrimPrefix(u.Path, "/")
	decoded, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		t.Fatalf("v2rayn payload invalid base64url: %q: %v", raw, err)
	}
	var obj map[string]any
	if err = json.Unmarshal(decoded, &obj); err != nil {
		t.Fatalf("v2rayn payload invalid JSON: %v", err)
	}
	if anyToInt(obj["ConfigVersion"]) != 4 {
		return v2rayNImported{}, false
	}
	cfgType := anyToInt(obj["ConfigType"])
	coreType := anyToInt(obj["CoreType"])
	if coreType != 0 && coreType != v2rayNXrayCoreType && coreType != v2rayNSingBoxCoreType {
		return v2rayNImported{}, false
	}
	item := v2rayNImported{
		ConfigType:     cfgType,
		CoreType:       coreType,
		Address:        anyToString(obj["Address"]),
		Port:           anyToInt(obj["Port"]),
		Username:       anyToString(obj["Username"]),
		Password:       anyToString(obj["Password"]),
		Remarks:        anyToString(obj["Remarks"]),
		StreamSecurity: anyToString(obj["StreamSecurity"]),
		Sni:            anyToString(obj["Sni"]),
		Alpn:           anyToString(obj["Alpn"]),
		Fingerprint:    anyToString(obj["Fingerprint"]),
		Cert:           anyToString(obj["Cert"]),
		CertSha:        anyToString(obj["CertSha"]),
		AllowInsecure:  anyToString(obj["AllowInsecure"]) == "true",
	}
	if extra, ok := obj["ProtoExtraObj"].(map[string]any); ok {
		item.MasquePath = anyToString(extra["MasquePath"])
		item.CongestionCtrl = anyToString(extra["CongestionControl"])
	}
	if cfgType == v2rayNOutboundConfigType {
		customObj, ok := obj["CustomOutboundObj"].(map[string]any)
		if !ok || len(customObj) == 0 {
			return v2rayNImported{}, false
		}
		item.CustomType = anyToString(customObj["type"])
		item.Address = anyToString(customObj["server"])
		item.Port = anyToInt(customObj["server_port"])
		return item, item.CustomType != ""
	}
	if item.Address == "" || item.Port <= 0 || item.Port >= 65536 {
		return v2rayNImported{}, false
	}
	if cfgType == v2rayNNaiveConfigType && item.Password == "" {
		return v2rayNImported{}, false
	}
	return item, true
}

func parseV2rayNCommon(t *testing.T, raw string) (v2rayNImported, bool) {
	t.Helper()
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "vmess://"):
		decoded, err := decodeLinkBase64(raw[len("vmess://"):])
		if err != nil {
			return v2rayNImported{}, false
		}
		var v map[string]any
		if json.Unmarshal(decoded, &v) != nil {
			return v2rayNImported{}, false
		}
		scy := anyToString(v["scy"])
		if scy == "" {
			scy = "auto"
		}
		if !slices.Contains(v2rayNVmessSecurities, scy) {
			return v2rayNImported{}, false
		}
		netType := anyToString(v["net"])
		if netType == "" || netType == "tcp" {
			netType = "raw"
		}
		item := v2rayNImported{
			ConfigType:     1,
			Address:        anyToString(v["add"]),
			Port:           anyToInt(v["port"]),
			Password:       anyToString(v["id"]),
			Remarks:        anyToString(v["ps"]),
			Network:        netType,
			StreamSecurity: anyToString(v["tls"]),
			Sni:            anyToString(v["sni"]),
			Alpn:           anyToString(v["alpn"]),
			Fingerprint:    anyToString(v["fp"]),
			CertSha:        anyToString(v["pcs"]),
			AllowInsecure:  anyToString(v["insecure"]) == "1",
			VmessSecurity:  scy,
		}
		switch netType {
		case "xhttp":
			item.XhttpMode = anyToString(v["type"])
		case "grpc":
			item.GrpcMode = anyToString(v["type"])
			item.GrpcAuthority = anyToString(v["host"])
		case "kcp":
			item.KcpHeaderType = anyToString(v["type"])
			item.KcpSeed = anyToString(v["path"])
		}
		return item, item.Address != "" && item.Port > 0 && item.Password != ""

	case strings.HasPrefix(lower, "vless://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Port() == "" {
			return v2rayNImported{}, false
		}
		q := u.Query()
		flow := q.Get("flow")
		if !slices.Contains(v2rayNFlows, flow) {
			return v2rayNImported{}, false
		}
		netType := q.Get("type")
		if netType == "" || netType == "tcp" {
			netType = "raw"
		}
		if !slices.Contains(v2rayNNetworks, netType) {
			netType = "raw"
		}
		sec := q.Get("security")
		pbk := q.Get("pbk")
		if sec == "reality" && pbk == "" {
			return v2rayNImported{}, false
		}
		item := v2rayNImported{
			ConfigType:     5,
			Address:        u.Hostname(),
			Port:           anyToInt(u.Port()),
			Password:       u.User.Username(),
			Remarks:        u.Fragment,
			Network:        netType,
			StreamSecurity: sec,
			Sni:            q.Get("sni"),
			Alpn:           q.Get("alpn"),
			Fingerprint:    q.Get("fp"),
			PublicKey:      pbk,
			ShortId:        q.Get("sid"),
			SpiderX:        q.Get("spx"),
			Mldsa65Verify:  q.Get("pqv"),
			CertSha:        q.Get("pcs"),
			Flow:           flow,
			VlessEnc:       q.Get("encryption"),
			XhttpMode:      q.Get("mode"),
			GrpcMode:       q.Get("mode"),
			GrpcAuthority:  q.Get("authority"),
			KcpHeaderType:  q.Get("headerType"),
			KcpSeed:        q.Get("seed"),
		}
		return item, item.Port > 0 && item.Password != ""

	case strings.HasPrefix(lower, "trojan://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Port() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		q := u.Query()
		return v2rayNImported{
			ConfigType:     6,
			Address:        u.Hostname(),
			Port:           anyToInt(u.Port()),
			Password:       u.User.Username(),
			Remarks:        u.Fragment,
			StreamSecurity: q.Get("security"),
			Sni:            q.Get("sni"),
			CertSha:        q.Get("pcs"),
			AllowInsecure:  q.Get("allowInsecure") == "1" || q.Get("insecure") == "1",
			GrpcAuthority:  q.Get("authority"),
			GrpcMode:       q.Get("mode"),
		}, anyToInt(u.Port()) > 0 && u.User.Username() != ""

	case strings.HasPrefix(lower, "ss://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Port() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		decoded, err := decodeLinkBase64(u.User.Username())
		if err != nil {
			return v2rayNImported{}, false
		}
		parts := strings.SplitN(string(decoded), ":", 2)
		if len(parts) != 2 || !slices.Contains(v2rayNSsSecurities, parts[0]) || parts[1] == "" {
			return v2rayNImported{}, false
		}
		return v2rayNImported{
			ConfigType: 3, Address: u.Hostname(), Port: anyToInt(u.Port()),
			SsMethod: parts[0], Password: parts[1], Remarks: u.Fragment,
		}, anyToInt(u.Port()) > 0

	case strings.HasPrefix(lower, "socks://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Port() == "" {
			return v2rayNImported{}, false
		}
		item := v2rayNImported{ConfigType: 4, Address: u.Hostname(), Port: anyToInt(u.Port()), Remarks: u.Fragment}
		if u.User != nil && u.User.Username() != "" {
			decoded, err := decodeLinkBase64(u.User.Username())
			if err == nil {
				if parts := strings.SplitN(string(decoded), ":", 2); len(parts) == 2 {
					item.Username, item.Password = parts[0], parts[1]
				}
			}
		}
		return item, item.Port > 0

	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		q := u.Query()
		port := 443
		if u.Port() != "" {
			port = anyToInt(u.Port())
		}
		pin := q.Get("pinSHA256")
		return v2rayNImported{
			ConfigType:     7,
			Address:        u.Hostname(),
			Port:           port,
			Password:       u.User.Username(),
			Remarks:        u.Fragment,
			StreamSecurity: "tls",
			Sni:            q.Get("sni"),
			CertSha:        pin,
			AllowInsecure:  q.Get("insecure") == "1" || pin != "",
		}, port > 0 && u.User.Username() != ""

	case strings.HasPrefix(lower, "tuic://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Port() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		q := u.Query()
		pass, _ := u.User.Password()
		return v2rayNImported{
			ConfigType:     8,
			Address:        u.Hostname(),
			Port:           anyToInt(u.Port()),
			Username:       u.User.Username(),
			Password:       pass,
			Remarks:        u.Fragment,
			StreamSecurity: "tls",
			Sni:            q.Get("sni"),
			Alpn:           q.Get("alpn"),
			CertSha:        q.Get("pcs"),
			AllowInsecure:  q.Get("allow_insecure") == "1",
			CongestionCtrl: q.Get("congestion_control"),
		}, anyToInt(u.Port()) > 0

	case strings.HasPrefix(lower, "anytls://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		q := u.Query()
		port := 443
		if u.Port() != "" {
			port = anyToInt(u.Port())
		}
		return v2rayNImported{
			ConfigType:     11,
			Address:        u.Hostname(),
			Port:           port,
			Password:       u.User.Username(),
			Remarks:        u.Fragment,
			StreamSecurity: "tls",
			Sni:            q.Get("sni"),
			CertSha:        q.Get("pcs"),
			AllowInsecure:  q.Get("insecure") == "1",
		}, port > 0 && u.User.Username() != ""

	case strings.HasPrefix(lower, "naive+https://"), strings.HasPrefix(lower, "naive+quic://"):
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User == nil {
			return v2rayNImported{}, false
		}
		q := u.Query()
		pass, _ := u.User.Password()
		port := 443
		if u.Port() != "" {
			port = anyToInt(u.Port())
		}
		return v2rayNImported{
			ConfigType:     12,
			Address:        u.Hostname(),
			Port:           port,
			Username:       u.User.Username(),
			Password:       pass,
			Remarks:        u.Fragment,
			StreamSecurity: "tls",
			Sni:            q.Get("sni"),
			CertSha:        q.Get("pcs"),
		}, port > 0 && pass != ""

	default:
		// Upstream v2rayN FmtHandler returns null for masque://, http://, https://, hysteria://.
		return v2rayNImported{}, false
	}
}

func TestAllProtocolsImportCleanlyIntoV2rayN(t *testing.T) {
	// Self-signed TLS without explicit pinned_peer_certificate_sha256 in Client JSON,
	// reproducing manually created self-signed certs in the panel.
	_, selfCert, err := GenerateSelfSignedTLS("node.example.com", time.Now(), time.Now().AddDate(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	selfLines := strings.Split(strings.TrimSpace(string(selfCert)), "\n")
	selfServer, _ := json.Marshal(map[string]any{"enabled": true, "server_name": "node.example.com", "certificate": selfLines})
	selfTLS := &model.Tls{Id: 1, Name: "self-signed", Server: selfServer, Client: json.RawMessage(`{}`)}
	wantLeafPin := CertSha256Hex(string(selfCert))

	// Private-CA generated chain (leaf + CA), as QuickAdd generates.
	caKey, caCert, err := GenerateTLSAuthority("1S-UI CA", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, chainCert, err := IssueTLSLeaf(caKey, caCert, "node.example.com", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	chainLines := strings.Split(strings.TrimSpace(string(chainCert)), "\n")
	chainServer, _ := json.Marshal(map[string]any{"enabled": true, "server_name": "node.example.com", "certificate": chainLines})
	chainTLS := &model.Tls{Id: 2, Name: "ca-chain", Server: chainServer, Client: json.RawMessage(`{}`)}
	wantChainLeafPin := CertSha256Hex(string(chainCert))

	realityServer, _ := json.Marshal(map[string]any{
		"enabled": true, "server_name": "www.microsoft.com",
		"reality": map[string]any{"enabled": true, "short_id": []string{"a1b2c3d4"}, "spider_x": "/spx", "mldsa65_verify": "pqv-sample"},
	})
	realityClient, _ := json.Marshal(map[string]any{
		"reality": map[string]any{"enabled": true, "public_key": "ivyLFyr516LXqXk_VHJA7EXcogMbM-9Rg5PKmnkxZCM"},
		"utls":    map[string]any{"enabled": true, "fingerprint": "chrome"},
	})
	realityTLS := &model.Tls{Id: 3, Name: "reality", Server: realityServer, Client: realityClient}

	clientCfg := json.RawMessage(`{
		"vless":{"uuid":"00000000-0000-4000-8000-000000000001","flow":"xtls-rprx-vision"},
		"vmess":{"uuid":"00000000-0000-4000-8000-000000000001"},
		"trojan":{"password":"tr/pass+1="},
		"shadowsocks":{"password":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		"shadowsocks16":{"password":"AAAAAAAAAAAAAAAAAAAAAA=="},
		"socks":{"username":"su","password":"sp"},
		"http":{"username":"hu","password":"hp"},
		"mixed":{"username":"mu","password":"mp"},
		"hysteria":{"auth_str":"hy1-auth"},
		"hysteria2":{"password":"hy2/pass+1"},
		"tuic":{"uuid":"00000000-0000-4000-8000-000000000001","password":"tuic-pass"},
		"anytls":{"password":"anytls-pass"},
		"naive":{"username":"nu","password":"np"},
		"masque":{"username":"mq-user","password":"mq-strong-password"}
	}`)

	cases := []struct {
		name      string
		inbound   model.Inbound
		wantCount int
		check     func(t *testing.T, items []v2rayNImported)
	}{
		{
			name: "masque-self-signed",
			inbound: model.Inbound{
				Type: "masque", Tag: "masque-h3", CoreType: model.CoreTypeXray, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443,"masque_path":"/.well-known/masque/ip/*/*/","masque_alpn":"h3"}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != v2rayNMasqueConfigType || got.CoreType != 0 {
					t.Fatalf("masque type/core = %+v", got)
				}
				if got.Username != "mq-user" || got.Password != "mq-strong-password" || got.Alpn != "h3" || got.MasquePath != MasqueDefaultPath {
					t.Fatalf("masque credentials/path = %+v", got)
				}
				if got.Cert == "" || got.CertSha != wantLeafPin {
					t.Fatalf("masque cert/pin missing: sha=%q certLen=%d", got.CertSha, len(got.Cert))
				}
			},
		},
		{
			name: "http-plain",
			inbound: model.Inbound{
				Type: "http", Tag: "http-plain", CoreType: model.CoreTypeSingBox,
				Options: json.RawMessage(`{"listen_port":8080}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != v2rayNHttpConfigType || got.Username != "hu" || got.Password != "hp" || got.Port != 8080 || got.StreamSecurity != "" {
					t.Fatalf("http plain = %+v", got)
				}
			},
		},
		{
			name: "https-self-signed",
			inbound: model.Inbound{
				Type: "http", Tag: "https-tls", CoreType: model.CoreTypeXray, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":8443}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != v2rayNHttpConfigType || got.StreamSecurity != "tls" || got.Sni != "node.example.com" || got.Cert == "" || got.CertSha != wantLeafPin {
					t.Fatalf("https tls = %+v", got)
				}
			},
		},
		{
			name: "mixed-socks-and-http",
			inbound: model.Inbound{
				Type: "mixed", Tag: "mixed-node", CoreType: model.CoreTypeSingBox,
				Options: json.RawMessage(`{"listen_port":1080}`),
			},
			wantCount: 2,
			check: func(t *testing.T, items []v2rayNImported) {
				types := []int{items[0].ConfigType, items[1].ConfigType}
				if !slices.Contains(types, 4) || !slices.Contains(types, v2rayNHttpConfigType) {
					t.Fatalf("mixed should import both SOCKS and HTTP into v2rayN: %+v", items)
				}
			},
		},
		{
			name: "hysteria-v1",
			inbound: model.Inbound{
				Type: "hysteria", Tag: "hy1-node", CoreType: model.CoreTypeSingBox, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443,"up_mbps":100,"down_mbps":200,"obfs":"obfs-key"}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != v2rayNOutboundConfigType || got.CoreType != v2rayNSingBoxCoreType || got.CustomType != "hysteria" {
					t.Fatalf("hysteria v1 = %+v", got)
				}
			},
		},
		{
			name: "tuic-self-signed",
			inbound: model.Inbound{
				Type: "tuic", Tag: "tuic-node", CoreType: model.CoreTypeSingBox, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":8443,"congestion_control":"bbr"}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 8 || !got.AllowInsecure || got.CertSha != wantLeafPin || got.Alpn != "h3" || got.CongestionCtrl != "bbr" {
					t.Fatalf("tuic self-signed = %+v", got)
				}
			},
		},
		{
			name: "vmess-xray-xhttp-self-signed",
			inbound: model.Inbound{
				Type: "vmess", Tag: "vmess-xhttp", CoreType: model.CoreTypeXray, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443,"transport":{"type":"xhttp","path":"/xh","host":"node.example.com","mode":"packet-up"}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 1 || !got.AllowInsecure || got.CertSha != wantLeafPin || got.Network != "xhttp" || got.XhttpMode != "packet-up" {
					t.Fatalf("vmess xhttp = %+v", got)
				}
			},
		},
		{
			name: "vmess-xray-grpc-plaintext",
			inbound: model.Inbound{
				Type: "vmess", Tag: "vmess-grpc", CoreType: model.CoreTypeXray,
				Options: json.RawMessage(`{"listen_port":8081,"transport":{"type":"grpc","service_name":"svc","authority":"auth.example.com","multi_mode":true}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 1 || got.StreamSecurity != "" || got.Network != "grpc" || got.GrpcMode != "multi" || got.GrpcAuthority != "auth.example.com" {
					t.Fatalf("vmess grpc = %+v", got)
				}
			},
		},
		{
			name: "vmess-xray-kcp",
			inbound: model.Inbound{
				Type: "vmess", Tag: "vmess-kcp", CoreType: model.CoreTypeXray,
				Options: json.RawMessage(`{"listen_port":9001,"transport":{"type":"kcp","header_type":"wechat-video","seed":"my-seed","mtu":1350}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 1 || got.Network != "kcp" || got.KcpHeaderType != "wechat-video" || got.KcpSeed != "my-seed" {
					t.Fatalf("vmess kcp = %+v", got)
				}
			},
		},
		{
			name: "vless-private-ca-chain-has-leaf-pcs",
			inbound: model.Inbound{
				Type: "vless", Tag: "vless-tls", CoreType: model.CoreTypeSingBox, TlsId: 2, Tls: chainTLS,
				Options: json.RawMessage(`{"listen_port":443}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 5 || got.CertSha != wantChainLeafPin || got.Flow != "xtls-rprx-vision" {
					t.Fatalf("vless chain tls = %+v (want pin %s)", got, wantChainLeafPin)
				}
			},
		},
		{
			name: "vless-xray-reality-grpc-spx-pqv",
			inbound: model.Inbound{
				Type: "vless", Tag: "vless-reality", CoreType: model.CoreTypeXray, TlsId: 3, Tls: realityTLS,
				Options: json.RawMessage(`{"listen_port":443,"transport":{"type":"grpc","service_name":"g","authority":"cdn.example.com","multi_mode":true}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 5 || got.StreamSecurity != "reality" || got.SpiderX != "/spx" || got.Mldsa65Verify != "pqv-sample" || got.GrpcAuthority != "cdn.example.com" || got.GrpcMode != "multi" || got.Flow != "" {
					t.Fatalf("vless reality grpc = %+v", got)
				}
			},
		},
		{
			name: "trojan-xray-self-signed",
			inbound: model.Inbound{
				Type: "trojan", Tag: "trojan-tls", CoreType: model.CoreTypeXray, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443,"transport":{"type":"grpc","service_name":"t","authority":"a.example.com","multi_mode":true}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 6 || !got.AllowInsecure || got.CertSha != wantLeafPin || got.GrpcAuthority != "a.example.com" || got.GrpcMode != "multi" {
					t.Fatalf("trojan self-signed = %+v", got)
				}
			},
		},
		{
			name: "hysteria2-self-signed",
			inbound: model.Inbound{
				Type: "hysteria2", Tag: "hy2-tls", CoreType: model.CoreTypeSingBox, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443,"obfs":{"type":"salamander","password":"ob"}}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 7 || !got.AllowInsecure || got.CertSha != wantLeafPin {
					t.Fatalf("hy2 self-signed = %+v", got)
				}
			},
		},
		{
			name: "anytls-self-signed",
			inbound: model.Inbound{
				Type: "anytls", Tag: "anytls-node", CoreType: model.CoreTypeSingBox, TlsId: 1, Tls: selfTLS,
				Options: json.RawMessage(`{"listen_port":443}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 11 || !got.AllowInsecure || got.CertSha != wantLeafPin {
					t.Fatalf("anytls self-signed = %+v", got)
				}
			},
		},
		{
			name: "shadowsocks-2022",
			inbound: model.Inbound{
				Type: "shadowsocks", Tag: "ss-2022", CoreType: model.CoreTypeSingBox,
				Options: json.RawMessage(`{"listen_port":8388,"method":"2022-blake3-aes-128-gcm","password":"BBBBBBBBBBBBBBBBBBBBBB=="}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != 3 || got.SsMethod != "2022-blake3-aes-128-gcm" {
					t.Fatalf("ss-2022 = %+v", got)
				}
			},
		},
		{
			name: "naive-ca-chain",
			inbound: model.Inbound{
				Type: "naive", Tag: "naive-chain", CoreType: model.CoreTypeSingBox, TlsId: 2, Tls: chainTLS,
				Options: json.RawMessage(`{"listen_port":443,"network":"tcp"}`),
				OutJson: json.RawMessage(`{"insecure_concurrency":2}`),
			},
			wantCount: 1,
			check: func(t *testing.T, items []v2rayNImported) {
				got := items[0]
				if got.ConfigType != v2rayNNaiveConfigType || got.CoreType != v2rayNSingBoxCoreType || !strings.Contains(got.Cert, "BEGIN CERTIFICATE") {
					t.Fatalf("naive ca chain = %+v", got)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.inbound
			if len(in.Addrs) == 0 {
				in.Addrs = json.RawMessage(`[]`)
			}
			if len(in.OutJson) == 0 {
				in.OutJson = json.RawMessage(`{}`)
			}
			links := LinkGenerator(clientCfg, &in, "198.51.100.55", "")
			if len(links) == 0 {
				t.Fatalf("LinkGenerator produced no links for %s", tc.name)
			}
			imported := simulateV2rayNSubscriptionImport(t, links)
			if len(imported) != tc.wantCount {
				t.Fatalf("v2rayN imported %d node(s), want %d from links: %#v", len(imported), tc.wantCount, links)
			}
			tc.check(t, imported)
		})
	}
}

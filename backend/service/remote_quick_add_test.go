package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func TestAllocateRemoteQuickAddSkipsUsedPortsAndTags(t *testing.T) {
	ports, tags, err := allocateRemoteQuickAdd([]map[string]interface{}{
		// InboundService.GetAll returns a RawMessage before HTTP serialization.
		{"listen_port": json.RawMessage("30000"), "tag": "node-1"},
		{"listen_port": float64(30002), "tag": "node-2"},
	}, 30000, 3, "node", "socks")
	if err != nil {
		t.Fatal(err)
	}
	wantPorts := []int{30001, 30003, 30004}
	for index := range wantPorts {
		if ports[index] != wantPorts[index] {
			t.Fatalf("ports = %#v, want %#v", ports, wantPorts)
		}
	}
	if tags[0] != "node-1-copy1" || tags[1] != "node-2-copy1" || tags[2] != "node-3" {
		t.Fatalf("unexpected tags: %#v", tags)
	}
}

func TestBuildRemoteQuickAddXrayVlessUsesXHTTP(t *testing.T) {
	request := RemoteQuickAddRequest{CoreType: model.CoreTypeXray, Protocol: "vless"}
	inbound, err := buildRemoteQuickAddInbound(request, "vless-1", 443, "secret", 2, "node.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if inbound["listen"] != "0.0.0.0" {
		t.Fatalf("listen = %v, want IPv4 wildcard for hostname entry", inbound["listen"])
	}
	transport, ok := inbound["transport"].(map[string]interface{})
	if !ok || transport["type"] != "xhttp" || transport["host"] != "node.example.com" {
		t.Fatalf("unexpected Xray VLESS transport: %#v", inbound["transport"])
	}
}

func TestQuickAddListenAddressFollowsPublicEntryFamily(t *testing.T) {
	tests := map[string]string{
		"198.51.100.20":    "0.0.0.0",
		"node.example.com": "0.0.0.0",
		"2001:db8::20":     "::",
		"[2001:db8::20]":   "::",
	}
	for host, want := range tests {
		if got := quickAddListenAddress(host); got != want {
			t.Errorf("quickAddListenAddress(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestRemoteQuickAddTLSUsesPublicEntryInsteadOfDisplayTag(t *testing.T) {
	request := RemoteQuickAddRequest{Protocol: "hysteria2", Tag: "美国-🇺🇸三网优化9.30"}
	if got := remoteQuickAddTLSServerName(request, "198.51.100.20"); got != "198.51.100.20" {
		t.Fatalf("TLS server name = %q", got)
	}
	request = RemoteQuickAddRequest{Protocol: "naive", NaiveServer: "[2001:db8::20]"}
	if got := remoteQuickAddTLSServerName(request, "198.51.100.20"); got != "2001:db8::20" {
		t.Fatalf("Naive TLS server name = %q", got)
	}
}

func TestValidateRemoteQuickAddForcesXrayShadowsocks256(t *testing.T) {
	request := RemoteQuickAddRequest{
		CoreType: model.CoreTypeXray, Protocol: "shadowsocks", Method: "aes-128-gcm",
		Count: 1, Port: 8388,
	}
	if err := validateRemoteQuickAddRequest(&request); err != nil {
		t.Fatal(err)
	}
	if request.Method != "2022-blake3-aes-256-gcm" {
		t.Fatalf("method = %q", request.Method)
	}
	inbound, err := buildRemoteQuickAddInbound(request, "ss", 8388, quickAddPassword(request, 0), 0, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if inbound["method"] != "2022-blake3-aes-256-gcm" {
		t.Fatalf("inbound method = %v", inbound["method"])
	}
	if password, _ := inbound["password"].(string); len(password) < 40 {
		t.Fatalf("expected a 256-bit base64 key, got %q", password)
	}
}

func TestValidateRemoteQuickAddRejectsUnsafeBounds(t *testing.T) {
	for _, request := range []RemoteQuickAddRequest{
		{Protocol: "socks", Count: 101, Port: 30000},
		{Protocol: "socks", Count: 1, Port: 0},
		{Protocol: "unknown", Count: 1, Port: 30000},
		{Protocol: "socks", Count: 1, Port: 30000, Tag: "bad\ntag"},
	} {
		if err := validateRemoteQuickAddRequest(&request); err == nil {
			t.Fatalf("accepted invalid request: %#v", request)
		}
	}
}

func TestRemoteQuickAddNaivePreservesIdentityAndFeatures(t *testing.T) {
	request := RemoteQuickAddRequest{
		CoreType:                   model.CoreTypeSingBox,
		Protocol:                   "naive",
		Count:                      1,
		Port:                       443,
		NaiveUsername:              "browser-user",
		NaiveServer:                "node.example.com",
		NaiveMode:                  "quic",
		NaiveExtraHeaders:          map[string]string{"X-Edge": "stable"},
		NaiveUDPOverTCP:            true,
		NaiveQUICCongestionControl: "cubic",
	}
	if err := validateRemoteQuickAddRequest(&request); err != nil {
		t.Fatal(err)
	}
	inbound, err := buildRemoteQuickAddInbound(request, "naive-443", 443, "secret", 7, "198.51.100.20")
	if err != nil {
		t.Fatal(err)
	}
	if inbound["network"] != "udp" || inbound["quic_congestion_control"] != "cubic" {
		t.Fatalf("unexpected Naive inbound: %#v", inbound)
	}
	addrs, ok := inbound["addrs"].([]interface{})
	if !ok || len(addrs) != 1 || addrs[0].(map[string]interface{})["server"] != "node.example.com" {
		t.Fatalf("unexpected Naive server addresses: %#v", inbound["addrs"])
	}
	outbound, ok := inbound["out_json"].(map[string]interface{})
	if !ok || outbound["quic"] != true || outbound["insecure_concurrency"] != nil {
		t.Fatalf("unexpected Naive outbound features: %#v", inbound["out_json"])
	}
	if headers := outbound["extra_headers"].(map[string]string); headers["X-Edge"] != "stable" {
		t.Fatalf("unexpected Naive extra headers: %#v", headers)
	}
}

func TestValidateRemoteQuickAddRejectsUnsafeNaiveOptions(t *testing.T) {
	for _, request := range []RemoteQuickAddRequest{
		{CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443, NaiveMode: "http3"},
		{CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443, NaiveMode: "quic", NaiveQUICCongestionControl: "bbr2"},
		{CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443, NaiveInsecureConcurrency: 5},
		{CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443, NaiveMode: "quic", NaiveInsecureConcurrency: 1},
		{CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443, NaiveExtraHeaders: map[string]string{"Padding": "override"}},
	} {
		if err := validateRemoteQuickAddRequest(&request); err == nil {
			t.Fatalf("accepted unsafe Naive options: %#v", request)
		}
	}
}

func TestRemoteQuickAddNaiveHTTPSPreservesConcurrency(t *testing.T) {
	request := RemoteQuickAddRequest{
		CoreType: model.CoreTypeSingBox, Protocol: "naive", Count: 1, Port: 443,
		NaiveUsername: "browser-user", NaiveServer: "node.example.com", NaiveMode: "https",
		NaiveInsecureConcurrency: 2,
	}
	if err := validateRemoteQuickAddRequest(&request); err != nil {
		t.Fatal(err)
	}
	inbound, err := buildRemoteQuickAddInbound(request, "naive-https", 443, "secret", 7, "198.51.100.20")
	if err != nil {
		t.Fatal(err)
	}
	outbound := inbound["out_json"].(map[string]interface{})
	if inbound["network"] != "tcp" || outbound["quic"] != false || outbound["insecure_concurrency"] != 2 {
		t.Fatalf("unexpected HTTPS Naive options: inbound=%#v outbound=%#v", inbound, outbound)
	}
}

func TestNormalizeRemoteActor(t *testing.T) {
	if actor, err := normalizeRemoteActor("  admin  "); err != nil || actor != "admin" {
		t.Fatalf("normalize actor = %q, %v", actor, err)
	}
	if _, err := normalizeRemoteActor(strings.Repeat("a", 101)); err == nil {
		t.Fatal("accepted oversized actor")
	}
}
func TestInboundProtocolOptions(t *testing.T) {
	for _, network := range []string{`"udp"`, `["udp"]`} {
		entry := &model.Inbound{Type: "tproxy", Options: json.RawMessage(`{"network":` + network + `}`)}
		if tcp, udp := listenNetworks(entry); tcp || !udp {
			t.Fatalf("UDP TProxy misclassified as tcp=%v udp=%v", tcp, udp)
		}
	}
	request := RemoteQuickAddRequest{
		CoreType: model.CoreTypeXray, Protocol: "dokodemo-door",
		Advanced: map[string]any{"sniffing": map[string]any{"routeOnly": false}},
	}
	inbound, err := buildRemoteQuickAddInbound(request, "forward", 23456, "", 0, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := inbound["sniffing"].(map[string]any)
	if s["routeOnly"] != false || s["enabled"] != true || s["destOverride"] == nil {
		t.Fatalf("partial sniffing edit dropped generated options: %v", s)
	}
}

func TestInboundLocalEditKeepsPublicHost(t *testing.T) {
	setupLimitDB(t)
	s, db := &InboundService{}, database.GetDB()
	if err := s.Save(db, "new", json.RawMessage(`{"type":"socks","tag":"managed","listen":"127.0.0.1","listen_port":28911}`), "", "edge.example.org"); err != nil {
		t.Fatal(err)
	}
	var saved model.Inbound
	if err := db.Where("tag = ?", "managed").First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]any{
		"id": saved.Id, "type": "socks", "tag": "managed", "listen": "127.0.0.1", "listen_port": 28911,
		"udp_timeout": "1m15s", "out_json": map[string]string{"server": "submitted.example.org"},
	})
	if err := s.Save(db, "edit", data, "", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&saved, saved.Id).Error; err != nil {
		t.Fatal(err)
	}
	if mapFromRaw(saved.OutJson)["server"] != "edge.example.org" {
		t.Fatal("local edit replaced the public host")
	}
	client := &model.Client{Config: json.RawMessage(`{"socks":{"username":"test","password":"test"}}`)}
	for _, host := range []string{"localhost", "[::1]", "127.0.0.1", "0.0.0.0"} {
		links, err := clientInboundLinks(client, &saved, host)
		if err != nil || len(links) != 1 || !strings.Contains(links[0], "@edge.example.org:28911") {
			t.Fatalf("incorrect link for %q, error %v", host, err)
		}
	}
	if inboundClientHost("other.example.org", &saved) != "other.example.org" {
		t.Fatal("new public host was ignored")
	}
}

func TestQuickAddRespectsTransportAndPortBoundaries(t *testing.T) {
	setupQuickAddTest(t)
	rows := []model.Inbound{
		{Tag: "https", Type: "http", Options: json.RawMessage(`{"listen_port":443}`)},
		{Tag: "quic", Type: "hysteria2", HopPorts: 2, Options: json.RawMessage(`{"listen_port":8443}`)},
		{Tag: "ws", Type: "vless", Options: json.RawMessage(`{"listen":"127.0.0.2","listen_port":3040,"cdn":{"port":2083,"domain":"cdn.example"}}`)},
	}
	if err := database.GetDB().Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		req         RemoteQuickAddRequest
		start, want int
	}{
		{RemoteQuickAddRequest{Protocol: "tuic"}, 443, 443},
		{RemoteQuickAddRequest{Protocol: "socks"}, 443, 444},
		{RemoteQuickAddRequest{Protocol: "naive", NaiveMode: "quic"}, 8443, 8445},
		{RemoteQuickAddRequest{Protocol: "vless", VlessVariant: VlessVariantTLSH3}, 443, 443},
		{RemoteQuickAddRequest{Protocol: "naive", NaiveMode: "https"}, 8443, 8443},
		{RemoteQuickAddRequest{Protocol: "http", Advanced: map[string]any{"listen": "127.0.0.1"}}, 3040, 3040},
		{RemoteQuickAddRequest{Protocol: "masque", Advanced: map[string]any{"masque_alpn": "h2"}}, 2083, 2084},
	} {
		items, err := quickAddInventory(tc.req, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		ports, _, err := allocateRemoteQuickAdd(items, tc.start, 1, "x", tc.req.Protocol)
		if err != nil || ports[0] != tc.want {
			t.Errorf("%s got %v %v, want %d", tc.req.Protocol, ports, err, tc.want)
		}
	}
	ports, _, err := allocateRemoteQuickAdd(nil, 65535, 2, "x", "mixed")
	if err != nil || ports[0] != 65535 || ports[1] != 1024 {
		t.Fatalf("wrapped privileged port: %v, %v", ports, err)
	}
}

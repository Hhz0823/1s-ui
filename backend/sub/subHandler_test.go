package sub

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/gin-gonic/gin"
	"github.com/op/go-logging"
)

func TestIsSingBoxApp(t *testing.T) {
	agents := map[string]bool{
		"SFW (sing-box 1.15.0-alpha.12; language zh_CN)":            true,
		"SFL (sing-box 1.15.0; language en_US)":                     true,
		"SFA/1.12.4 (612; sing-box 1.12.4; language zh_CN)":         true,
		"SFI/1.13.0 (Apple iOS 26.0; sing-box 1.13.0)":              true,
		"SFM/1.13.0 (sing-box 1.13.0)":                              true,
		"HiddifyNext/2.5.7 (android) like ClashMeta v2ray sing-box": false,
		"NekoBox/Android 1.3.9":                                     false,
		"v2rayN/7.13.8":                                             false,
		"clash.meta":                                                false,
		"Shadowrocket/2.2.92 CFNetwork/3826 Darwin/24.4.0":          false,
		"SFTP client": false,
		"curl/8.5.0":  false,
		"":            false,
	}
	for agent, want := range agents {
		if got := isSingBoxApp(agent); got != want {
			t.Errorf("isSingBoxApp(%q) = %v, want %v", agent, got, want)
		}
	}
}

func TestSubscriptionServesJSONToSingBoxApps(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(filepath.Join(t.TempDir(), "sub.db")); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	db := database.GetDB()
	inbound := model.Inbound{
		Type: "shadowsocks", Tag: "ss-test",
		Options: json.RawMessage(`{"method":"aes-256-gcm","listen_port":8388}`),
		OutJson: json.RawMessage(`{"type":"shadowsocks","tag":"ss-test","server":"198.51.100.10","server_port":8388,"method":"aes-256-gcm"}`),
		Addrs:   json.RawMessage(`[]`),
	}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatal(err)
	}
	client := model.Client{
		Enable: true, Name: "alice",
		Config:   json.RawMessage(`{"shadowsocks":{"name":"alice","password":"pw"}}`),
		Inbounds: json.RawMessage(`[` + jsonNumber(inbound.Id) + `]`),
		Links:    json.RawMessage(`[{"type":"local","remark":"ss-test","uri":"ss://YWVzLTI1Ni1nY206cHc@198.51.100.10:8388#ss-test"}]`),
	}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	NewSubHandler(engine.Group("/sub"))
	get := func(path, agent string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("User-Agent", agent)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s (%s) = %d %q", path, agent, recorder.Code, recorder.Body.String())
		}
		return recorder
	}
	assertJSON := func(recorder *httptest.ResponseRecorder, what string) {
		t.Helper()
		if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
			t.Fatalf("%s: Content-Type = %q", what, contentType)
		}
		var config struct {
			Outbounds []map[string]interface{} `json:"outbounds"`
			Inbounds  []map[string]interface{} `json:"inbounds"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &config); err != nil {
			t.Fatalf("%s: not a sing-box config: %v\n%s", what, err, recorder.Body.String())
		}
		found := false
		for _, outbound := range config.Outbounds {
			if outbound["tag"] == "ss-test" && outbound["password"] == "pw" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: shadowsocks outbound missing: %s", what, recorder.Body.String())
		}
		for _, in := range config.Inbounds {
			if _, ok := in["stack"]; ok {
				t.Fatalf("%s: TUN still sets the stack deprecated in sing-box 1.15: %v", what, in)
			}
		}
	}

	// The sing-box apps get JSON from the plain link.
	assertJSON(get("/sub/alice", "SFW (sing-box 1.15.0-alpha.12; language zh_CN)"), "SFW")
	assertJSON(get("/sub/alice", "SFA/1.12.4 (612; sing-box 1.12.4; language zh_CN)"), "SFA")
	assertJSON(get("/sub/alice?format=json", "curl/8.5.0"), "format=json")

	// Everyone else keeps the base64 link list.
	for _, agent := range []string{"v2rayN/7.13.8", "HiddifyNext/2.5.7 (android) like ClashMeta v2ray sing-box", ""} {
		body := get("/sub/alice", agent).Body.String()
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil || !strings.HasPrefix(string(decoded), "ss://") {
			t.Fatalf("%q: want the base64 link list, got %q", agent, body)
		}
	}
	// An explicit format wins over the user agent.
	if body := get("/sub/alice?format=clash", "SFW (sing-box 1.15.0; language en_US)").Body.String(); !strings.Contains(body, "proxies:") {
		t.Fatalf("format=clash from a sing-box app: %q", body)
	}
}

func jsonNumber(id uint) string {
	data, _ := json.Marshal(id)
	return string(data)
}

func TestSingBoxConfigUsesXrayNodeLinks(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(filepath.Join(t.TempDir(), "sub.db")); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	db := database.GetDB()
	const uuid = "00000000-0000-4000-8000-000000000000"
	addInbound := func(tag string) uint {
		inbound := model.Inbound{
			Type: "vless", Tag: tag, CoreType: model.CoreTypeXray,
			Options: json.RawMessage(`{}`), OutJson: json.RawMessage(`{}`), Addrs: json.RawMessage(`[]`),
		}
		if err := db.Create(&inbound).Error; err != nil {
			t.Fatal(err)
		}
		return inbound.Id
	}
	vision := addInbound("jp-vision")
	xhttp := addInbound("jp-xhttp")
	addClient := func(name string, ids []uint, links string) {
		inbounds, _ := json.Marshal(ids)
		client := model.Client{Enable: true, Name: name, Config: json.RawMessage(`{"vless":{"name":"` + name + `","uuid":"` + uuid + `"}}`),
			Inbounds: inbounds, Links: json.RawMessage(links)}
		if err := db.Create(&client).Error; err != nil {
			t.Fatal(err)
		}
	}
	visionLink := `{"type":"local","remark":"jp-vision","uri":"vless://` + uuid + `@198.51.100.20:443?security=reality&sni=www.example.com&pbk=ivyLFyr516LXqXk_VHJA7EXcogMbM-9Rg5PKmnkxZCM&sid=78063516&fp=chrome&flow=xtls-rprx-vision&type=tcp#jp-vision"}`
	xhttpLink := `{"type":"local","remark":"jp-xhttp","uri":"vless://` + uuid + `@198.51.100.20:8443?security=reality&sni=www.example.com&pbk=ivyLFyr516LXqXk_VHJA7EXcogMbM-9Rg5PKmnkxZCM&sid=78063516&fp=chrome&type=xhttp&path=%2Fx&mode=auto#jp-xhttp"}`
	addClient("mixed", []uint{vision, xhttp}, `[`+visionLink+`,`+xhttpLink+`]`)
	addClient("xhttp-only", []uint{xhttp}, `[`+xhttpLink+`]`)

	engine := gin.New()
	NewSubHandler(engine.Group("/sub"))
	get := func(name string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/sub/"+name, nil)
		request.Header.Set("User-Agent", "SFW (sing-box 1.15.0-alpha.12; language zh_CN)")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)
		return recorder
	}

	// The REALITY + Vision node runs on Xray-core but sing-box can dial it;
	// the XHTTP node is left out.
	recorder := get("mixed")
	if recorder.Code != http.StatusOK {
		t.Fatalf("mixed: %d %q", recorder.Code, recorder.Body.String())
	}
	var config struct {
		Outbounds []map[string]interface{} `json:"outbounds"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &config); err != nil {
		t.Fatal(err)
	}
	var tags []string
	for _, outbound := range config.Outbounds {
		tags = append(tags, outbound["tag"].(string))
		if outbound["tag"] == "auto" {
			members, _ := outbound["outbounds"].([]interface{})
			if len(members) != 1 || members[0] != "jp-vision" {
				t.Fatalf("auto group = %v, want [jp-vision]", members)
			}
		}
	}
	if strings.Join(tags, ",") != "proxy,auto,direct,jp-vision" {
		t.Fatalf("outbounds = %v", tags)
	}

	// No usable node: a readable message instead of a config sing-box
	// rejects with "initialize outbound[1]: missing tags".
	recorder = get("xhttp-only")
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "sing-box") || !strings.Contains(recorder.Body.String(), "XHTTP") {
		t.Fatalf("xhttp-only: %d %q", recorder.Code, recorder.Body.String())
	}
}

func TestSignedSubscription(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	t.Setenv("SUI_SIGNED_SUB_URL", "https://panel.example/feed/")
	if e := database.InitDB(filepath.Join(t.TempDir(), "signed.db")); e != nil {
		t.Fatal(e)
	}
	db := database.GetDB()
	client := model.Client{Enable: true, Name: "test", Links: json.RawMessage(`[]`), Inbounds: json.RawMessage(`[]`)}
	if e := db.Create(&client).Error; e != nil {
		t.Fatal(e)
	}
	token, e := service.SubscriptionToken(&client)
	if e != nil {
		t.Fatal(e)
	}
	engine := gin.New()
	NewSubHandler(engine.Group("/sub"))
	check := func(path string, code int) {
		t.Helper()
		for _, method := range []string{"HEAD", "GET"} {
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequest(method, "/sub/signed/"+path, nil))
			if w.Code != code || w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("signed response %s status %d want %d", method, w.Code, code)
			}
		}
	}
	check(token, 200)
	check("test", 404)
	check(token[:len(token)-1]+"z", 404)
	if e = db.Model(&client).Update("enable", false).Error; e != nil {
		t.Fatal(e)
	}
	check(token, 404)
}

func TestLegacySocksFeed(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	t.Setenv("SUI_SIGNED_SUB_URL", "https://panel.example/feed/")
	if e := database.InitDB(filepath.Join(t.TempDir(), "legacy.db")); e != nil {
		t.Fatal(e)
	}
	db := database.GetDB()
	in := model.Inbound{Id: 1, Type: "socks", Tag: "legacy", OutJson: json.RawMessage(`{}`), Addrs: json.RawMessage(`[{"server":"192.0.2.3","server_port":31011}]`)}
	if e := db.Create(&in).Error; e != nil {
		t.Fatal(e)
	}
	cl := model.Client{Enable: true, Name: "legacy-test", Config: json.RawMessage(`{"socks":{}}`), Inbounds: json.RawMessage(`[1]`), Links: json.RawMessage(`[{"type":"local","remark":"legacy","uri":"socks://YTp0ZXN0@192.0.2.3:31011#legacy"}]`)}
	if e := db.Create(&cl).Error; e != nil {
		t.Fatal(e)
	}
	token, e := service.SubscriptionToken(&cl)
	if e != nil {
		t.Fatal(e)
	}
	eng := gin.New()
	NewSubHandler(eng.Group("/sub"))
	for _, format := range []string{"json", "clash"} {
		w := httptest.NewRecorder()
		eng.ServeHTTP(w, httptest.NewRequest("GET", "/sub/signed/"+token+"?format="+format, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "192.0.2.3") || !strings.Contains(w.Body.String(), "31011") || !strings.Contains(w.Body.String(), "test") {
			t.Errorf("missing %s SOCKS5 relay node", format)
		}
	}
}

func TestXrayHTTPCompanionV2rayNLinkNotDuplicatedInSingBoxOrClash(t *testing.T) {
	logger.InitLogger(logging.CRITICAL)
	if e := database.InitDB(filepath.Join(t.TempDir(), "xray-http.db")); e != nil {
		t.Fatal(e)
	}
	db := database.GetDB()
	in := model.Inbound{
		Id: 1, Type: "http", Tag: "xray-http", CoreType: model.CoreTypeXray,
		Options: json.RawMessage(`{"listen_port":8080}`), OutJson: json.RawMessage(`{}`), Addrs: json.RawMessage(`[]`),
	}
	if e := db.Create(&in).Error; e != nil {
		t.Fatal(e)
	}
	cfg := json.RawMessage(`{"http":{"username":"u","password":"p"}}`)
	generated := util.LinkGenerator(cfg, &in, "198.51.100.77", "")
	if len(generated) != 2 || !strings.HasPrefix(generated[0], "v2rayn://http/") || !strings.HasPrefix(generated[1], "http://") {
		t.Fatalf("unexpected generated links: %#v", generated)
	}
	var linkItems []map[string]string
	for _, u := range generated {
		linkItems = append(linkItems, map[string]string{"type": "local", "remark": in.Tag, "uri": u})
	}
	rawLinks, _ := json.Marshal(linkItems)
	cl := model.Client{Enable: true, Name: "http-user", Config: cfg, Inbounds: json.RawMessage(`[1]`), Links: rawLinks}
	if e := db.Create(&cl).Error; e != nil {
		t.Fatal(e)
	}
	eng := gin.New()
	NewSubHandler(eng.Group("/sub"))

	// Plain link subscription preserves v2rayn://http/ for v2rayN.
	wSub := httptest.NewRecorder()
	eng.ServeHTTP(wSub, httptest.NewRequest("GET", "/sub/http-user", nil))
	if wSub.Code != 200 {
		t.Fatalf("sub status = %d", wSub.Code)
	}
	subBody := wSub.Body.String()
	if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(subBody)); err == nil {
		subBody = string(decoded)
	}
	if !strings.Contains(subBody, "v2rayn://http/") {
		t.Fatalf("plain subscription missing v2rayn://http/ link: %q", subBody)
	}

	dedup := httptest.NewRecorder()
	eng.ServeHTTP(dedup, httptest.NewRequest("GET", "/sub/http-user?format=v2rayn", nil))
	if dedup.Code != 200 || util.SubscriptionText(dedup.Body.String()) != generated[0] {
		t.Errorf("native subscription must prefer the matching profile")
	}
	// JSON format must emit exactly one HTTP outbound (no duplicate from v2rayn:// companion).
	wJSON := httptest.NewRecorder()
	eng.ServeHTTP(wJSON, httptest.NewRequest("GET", "/sub/http-user?format=json", nil))
	if wJSON.Code != 200 {
		t.Fatalf("json status = %d body=%s", wJSON.Code, wJSON.Body.String())
	}
	var parsed struct{ Outbounds []map[string]any }
	if err := json.Unmarshal(wJSON.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	httpCount := 0
	for _, ob := range parsed.Outbounds {
		if ob["type"] == "http" {
			httpCount++
		}
	}
	if httpCount != 1 {
		t.Fatalf("expected 1 HTTP outbound in sing-box JSON, got %d", httpCount)
	}
}

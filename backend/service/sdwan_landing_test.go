package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"golang.org/x/net/proxy"
)

// Two actual Shadowsocks relays feed one SOCKS5 landing. Direct traffic gets a
// different response, making accidental fallback visible at the application.
func TestFixedExitRelays(t *testing.T) {
	initProxyClientDB(t)
	db := database.GetDB()
	landing := startRecordingProxy(t, "127.0.0.1")
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "direct") }))
	defer target.Close()
	raw := func(v any) json.RawMessage {
		x, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	var reserved []net.Listener
	reserve := func() int {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		reserved = append(reserved, l)
		t.Cleanup(func() { l.Close() })
		return l.Addr().(*net.TCPAddr).Port
	}
	port := reserve()
	entry := model.Inbound{Tag: "fixed-sub", Type: "mixed", CoreType: "sing-box"}
	if e := db.Create(&entry).Error; e != nil {
		t.Fatal(e)
	}
	exit := model.Outbound{Tag: "fixed-socks", Type: "socks", Options: raw(map[string]any{"server": "127.0.0.1", "server_port": landing.port()})}
	if e := db.Create(&exit).Error; e != nil {
		t.Fatal(e)
	}
	s := defaultSdwanSettings()
	s.Enabled = true
	s.IncludeDirect = true
	s.RulesFirst = true
	s.Landings = []SdwanLanding{{entry.Id, exit.Id}}
	s.RelayLimit = 1
	s.Interval = 10
	s.TestURL = target.URL
	conflict := s
	conflict.EntryInbounds = []string{entry.Tag}
	if checkLandingIDs(db, conflict) == nil {
		t.Fatal("entry present in both general and fixed routing")
	}
	if e := storeSdwanSettings(db, s); e != nil {
		t.Fatal(e)
	}
	c := SingBoxConfig{Dns: raw(map[string]any{}), Route: raw(map[string]any{"final": "direct", "rules": []any{map[string]any{"inbound": "fixed-sub", "outbound": "direct"}}}), Inbounds: []json.RawMessage{raw(map[string]any{"type": "mixed", "tag": entry.Tag, "listen": "127.0.0.1", "listen_port": port})}, Outbounds: []json.RawMessage{raw(map[string]any{"type": "direct", "tag": "direct"}), raw(exit)}}
	for id := uint(1); id <= 2; id++ {
		p := reserve()
		password := fmt.Sprintf("test-only-%d", id)
		c.Inbounds = append(c.Inbounds, raw(map[string]any{"type": "shadowsocks", "tag": fmt.Sprint("local-relay-", id), "listen": "127.0.0.1", "listen_port": p, "method": "aes-128-gcm", "password": password}))
		m := model.SdwanMember{NodeId: id}
		if e := setMemberPaths(&m, []SdwanPath{{Protocol: SdwanProtocolShadowsocks, Outbound: raw(map[string]any{"type": "shadowsocks", "server": "127.0.0.1", "server_port": p, "method": "aes-128-gcm", "password": password})}}); e != nil {
			t.Fatal(e)
		}
		if e := db.Create(&m).Error; e != nil {
			t.Fatal(e)
		}
	}
	original := c
	applySdwanConfig(db, &c)
	if e := applyLandingRoutes(db, &c); e != nil {
		t.Fatal(e)
	}
	box := core.NewCore()
	config := raw(c)
	for _, l := range reserved {
		l.Close()
	}
	if e := box.Start(config); e != nil {
		t.Fatal(e)
	}
	defer box.Stop()
	tag := landingTag(exit.Id)
	deadline := time.Now().Add(8 * time.Second)
	for {
		ps := box.RelayPaths(tag)
		if len(ps) == 2 && ps[0].RTT != nil && ps[1].RTT != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no full-chain RTTs: %+v", ps)
		}
		time.Sleep(20 * time.Millisecond)
	}
	d, e := proxy.SOCKS5("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil, &net.Dialer{Timeout: 2 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	dial := func() (net.Conn, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return d.(proxy.ContextDialer).DialContext(ctx, "tcp", target.Listener.Addr().String())
	}
	get := func(c net.Conn) string {
		c.SetDeadline(time.Now().Add(2 * time.Second))
		fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: local.test\r\nConnection: close\r\n\r\n")
		b, _ := io.ReadAll(c)
		return string(b)
	}
	a, e := dial()
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := dial()
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	statuses := box.RelayPaths(tag)
	if statuses[0].Active != 1 || statuses[1].Active != 1 {
		t.Fatalf("capacity spillover failed: %+v", statuses)
	}
	if third, e := dial(); e == nil {
		v := get(third)
		third.Close()
		if strings.Contains(v, "HTTP/1.1 200") {
			t.Fatal("full relay pool leaked successful traffic")
		}
	}
	for _, conn := range []net.Conn{a, b} {
		if v := get(conn); !strings.Contains(v, "via-node") {
			t.Fatalf("did not reach chosen landing: %q", v)
		}
		conn.Close()
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		ps := box.RelayPaths(tag)
		if ps[0].Active+ps[1].Active == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("capacity not released")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e := db.Where("node_id IN ?", []uint{1, 2}).Delete(&model.SdwanMember{}).Error; e != nil {
		t.Fatal(e)
	}
	if e := applyLandingRoutes(db, &original); e != nil {
		t.Fatal(e)
	}
	var route struct{ Rules []struct{ Action string } }
	if e = json.Unmarshal(original.Route, &route); e != nil || route.Rules[0].Action != "reject" {
		t.Fatal("missing relays must reject the bound entry")
	}
}

// Never change a pinned entry into a direct route by pausing forwarding.
func TestPausedLandingBlocksOnlyTheBoundEntry(t *testing.T) {
	_, _, s := auditPanel(t)
	db := database.GetDB()
	s.Enabled = false
	if e := storeSdwanSettings(db, s); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "direct-test") }))
	defer srv.Close()
	cfg := SingBoxConfig{Dns: json.RawMessage("{}"), Route: json.RawMessage(`{"rules":[{"action":"sniff"},{"protocol":"dns","action":"hijack-dns"}]}`), Outbounds: []json.RawMessage{json.RawMessage(`{"type":"direct","tag":"direct"}`)}}
	var endpoints []net.Listener
	for _, tag := range []string{"fixed", "legacy"} {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		endpoints = append(endpoints, l)
		t.Cleanup(func() { l.Close() })
		cfg.Inbounds = append(cfg.Inbounds, json.RawMessage(fmt.Sprintf(`{"type":"mixed","tag":"%s","listen":"127.0.0.1","listen_port":%d}`, tag, l.Addr().(*net.TCPAddr).Port)))
	}
	if err := applyLandingRoutes(db, &cfg); err != nil {
		t.Fatal(err)
	}
	var route struct{ Rules []struct{ Action string } }
	if err := json.Unmarshal(cfg.Route, &route); err != nil || len(route.Rules) < 1 || route.Rules[0].Action != "reject" {
		t.Fatalf("missing reject before DNS: %s", cfg.Route)
	}
	raw, e := json.Marshal(cfg)
	if e != nil {
		t.Fatal(e)
	}
	for _, l := range endpoints {
		l.Close()
	}
	box := core.NewCore()
	if e = box.Start(raw); e != nil {
		t.Fatal(e)
	}
	defer box.Stop()
	for i, l := range endpoints {
		d, e := proxy.SOCKS5("tcp", l.Addr().String(), nil, &net.Dialer{Timeout: time.Second})
		if e != nil {
			t.Fatal(e)
		}
		cl := http.Client{Transport: &http.Transport{DialContext: d.(proxy.ContextDialer).DialContext, DisableKeepAlives: true}, Timeout: 2 * time.Second}
		resp, e := cl.Get(srv.URL)
		got := ""
		if e == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			got = string(b)
		}
		if (i == 0 && got != "") || (i == 1 && got != "direct-test") {
			t.Fatalf("entry %d got %q %v", i, got, e)
		}
	}
}

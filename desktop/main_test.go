package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/speedtest"
	"golang.org/x/net/proxy"
)

func TestWindowsWindowStartup(t *testing.T) {
	for _, tc := range []struct {
		log                string
		abnormal, fallback bool
	}{
		{"", true, false},
		{windowOpening, false, false},
		{windowOpening + "\n" + windowReady, true, false},
		{windowOpening + "\nunexpected exit", true, true},
		{windowFailed, true, true},
		{"[WebView2 Error] error creating controller with 80070490: Element not found.", true, true},
	} {
		got := needsEdge(strings.NewReader(tc.log), func() error {
			if strings.Contains(tc.log, windowReady) {
				t.Fatal("waited on an open window")
			}
			if tc.abnormal {
				return io.ErrUnexpectedEOF
			}
			return nil
		})
		if got != tc.fallback {
			t.Errorf("unexpected fallback=%v after %q", got, tc.log)
		}
	}
}

func TestMonitorBinding(t *testing.T) {
	d := Desk{ctx: t.Context(), home: t.TempDir()}
	if e := d.panels.load(d.home); e != nil {
		t.Fatal(e)
	}
	key := strings.Repeat("T", 43)
	var forwarded atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded.Add(1) }))
	defer trap.Close()
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Monitor-Key") != key {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/panel/apiv2/monitor/servers":
			fmt.Fprint(w, `{"success":true,"obj":{"server_time":1,"servers":[{"name":"QA","id":1}]}}`)
		case "/panel/apiv2/monitor/servers/1":
			fmt.Fprint(w, `{"success":true,"obj":{"id":1,"name":"test"}}`)
		case "/panel/apiv2/monitor/servers/1/nodes":
			fmt.Fprint(w, `{"success":true,"obj":{"sampled_at":120,"items":[{"id":3,"port":8080}]}}`)
		case "/panel/apiv2/monitor/servers/1/metrics":
			if r.Method != "GET" || r.URL.Query().Get("range") != "86400" {
				t.Error("unexpected history request")
			}
			fmt.Fprint(w, `{"success":true,"obj":[{"time":30,"cpu":34.5}]}`)
		case "/panel/apiv2/monitor/timeline":
			fmt.Fprint(w, `{"success":true,"obj":{"end":120,"points":[{"id":1,"time":60,"up":800,"down":1024}]}}`)
		case "/panel/apiv2/monitor/proxies":
			fmt.Fprint(w, `{"success":true,"obj":[]}`)
		case "/panel/apiv2/monitor/proxies/1":
			if r.Method != "GET" || r.URL.Query().Get("range") != "3600" {
				t.Error("incorrect history request")
			}
			fmt.Fprint(w, `{"success":true,"obj":{"id":1,"range":3600,"points":[{"time":60,"checks":2,"max_ms":42}]}}`)
		case "/panel/apiv2/monitor/proxies/1/check":
			if r.Method != "POST" || r.Header.Get("X-Desktop-Tuning") != "" {
				t.Error("incorrect recheck request")
			}
			fmt.Fprint(w, `{"success":true,"obj":{"ok":false,"stage":"connect"}}`)
		case "/panel/apiv2/monitor/proxies/2/check":
			w.WriteHeader(403)
		default:
			http.Redirect(w, r, trap.URL, 302)
		}
	}))
	defer svc.Close()
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"http://192.0.2.10:2095/", "http://192.0.2.10:2095/"},
		{"http://192.0.2.10:2095/app/", "http://192.0.2.10:2095/"},
		{"http://192.0.2.10:2095/app/settings", "http://192.0.2.10:2095/"},
		{"192.0.2.10:2095", "https://192.0.2.10:2095/"},
		{"panel.example.org:2095", "https://panel.example.org:2095/"},
		{"127.0.0.1:2095", "http://127.0.0.1:2095/"},
		{"[::1]:2095", "http://[::1]:2095/"},
		{"[2001:db8::1]:2095", "https://[2001:db8::1]:2095/"},
		{"panel.example.org", "https://panel.example.org/"},
		{"https://panel.example.org/prefix/app/", "https://panel.example.org/prefix/"},
	} {
		got, err := panelAddress(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("panelAddress(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, s := range []string{"https://example.invalid?key=abc", "https://a:b@example.invalid", "javascript://host", "file:///etc/passwd"} {
		if _, e := panelAddress(s); e == nil {
			t.Fatalf("unsafe panel URL accepted: %q", s)
		}
	}
	remote := Panel{URL: "http://panel.example.invalid:2095/", key: key}
	if err := remote.request(d.ctx, "servers", nil); err == nil || !strings.Contains(err.Error(), "重新绑定") {
		t.Fatal("remote HTTP requires explicit consent", err)
	}
	remote.HTTPConfirmed = true
	if err := remote.monitorRequest(d.ctx, "tuning", struct{}{}, "grant", nil); err == nil || !strings.Contains(err.Error(), "调优授权码") {
		t.Fatal("remote HTTP must never carry a tuning grant", err)
	}
	if _, e := d.Connect("redirect", svc.URL, key, false, false); e == nil || forwarded.Load() != 0 {
		t.Fatal("redirect followed")
	}
	if _, e := d.Connect("bad", svc.URL+"/panel", "wrong"+key, false, false); e == nil {
		t.Fatal("wrong key accepted")
	}
	p, e := d.Connect("test", svc.URL+"/panel/app/", key, false, false)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(d.Panels())
	disk, _ := os.ReadFile(d.panels.path)
	if strings.Contains(string(data), key) || string(disk) != "[]" {
		t.Fatal("secret or temporary profile leaked")
	}
	if v, e := d.Overview(p.ID); e != nil || len(v.Servers) != 1 || v.Servers[0].Name != "QA" {
		t.Fatal("overview", e)
	}
	if v, e := d.PanelServer(p.ID, 1); e != nil || v.Name != "test" {
		t.Fatal("bound server", e)
	}
	if v, e := d.PanelMetrics(p.ID, 1, 86400); e != nil || len(v) != 1 || v[0].CPU != 34.5 {
		t.Fatal("bound metrics", e)
	}
	if _, e := d.PanelMetrics(p.ID, 0, 86400); e == nil {
		t.Fatal("wrong node")
	}
	if v, e := d.PanelPorts(p.ID, 1); e != nil || len(v.Items) != 1 || v.Items[0].Port != 8080 {
		t.Fatal("bound ports", e)
	}
	if history, e := d.Timeline(p.ID); e != nil || len(history.Points) != 1 || history.Points[0].Down != 1024 {
		t.Fatal("timeline", e)
	}
	if v, e := d.CheckDetail(p.ID, 1, 3600); e != nil || len(v.Points) != 1 || v.Points[0].MaxMs != 42 {
		t.Fatal("check history", e)
	}
	if _, e := d.CheckDetail(p.ID, 1, 259201); e == nil {
		t.Fatal("invalid range")
	}
	if v, e := d.Recheck(p.ID, 1); e != nil || v.OK || v.Stage != "connect" {
		t.Fatal("probe failed vs API failed", e)
	}
	if _, e := d.Recheck(p.ID, 2); e == nil || !strings.Contains(e.Error(), "代理复测") {
		t.Fatal("missing permission error")
	}
	if _, e := d.Checks(p.ID); e != nil {
		t.Fatal(e)
	}
	if e = d.Forget(p.ID); e != nil || len(d.Panels()) != 0 {
		t.Fatal("forget", e)
	}
}

func TestLocalProxyAndRecovery(t *testing.T) {
	// Never change the computer's network settings.
	// Use the platform's real service identifier and fields. The Windows
	// journal must carry "WinINet" in both snapshots.
	before := desiredSystem(systemConfig{Service: "test"}, 23456)
	current := before
	querySystem = func(string) (systemConfig, error) { return current, nil }
	applySystem = func(prev, next systemConfig) error {
		if !reflect.DeepEqual(prev, current) {
			t.Fatal("unowned write")
		}
		current = next
		return nil
	}
	defer func() { querySystem = readSystem; applySystem = writeSystem }()
	d, e := initDesk(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	d.start(context.Background())
	defer d.shutdown(context.Background())
	if _, err := d.SystemProxy("enable"); err == nil {
		t.Fatal("unready local port")
	}
	call := func(action string, data any) *service.ProxyClientState {
		t.Helper()
		raw, _ := json.Marshal(data)
		x, err := d.Client(action, string(raw))
		if err != nil {
			t.Fatal(action, err)
		}
		return x.(*service.ProxyClientState)
	}
	s := call("state", nil).Settings
	if s.Enabled || s.Tun || !s.Mixed || s.MixedListen != "local" {
		t.Fatal("unsafe defaults")
	}
	// Windows can reserve a UDP range independently from TCP.
	free := func(other int) int {
		t.Helper()
		for range 32 {
			u, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := u.LocalAddr().(*net.UDPAddr).Port
			l, err := net.Listen("tcp4", u.LocalAddr().String())
			u.Close()
			if err == nil {
				l.Close()
				if port != other {
					return port
				}
			}
		}
		t.Fatal("no loopback port available for both TCP and UDP")
		return 0
	}
	s.MixedPort = free(0)
	s.DNSPort = free(s.MixedPort)
	call("settings", s)
	var seen atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			w.WriteHeader(400)
			return
		}
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(rw, "HTTP/1.1 200 Connection Established\r\n\r\n")
		rw.Flush()
		line, _ := rw.ReadString('\n')
		if strings.HasPrefix(line, "GET /desktop ") {
			seen.Add(1)
			fmt.Fprint(c, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nready")
		}
	}))
	defer origin.Close()
	list := call("nodes.add", map[string]string{"links": origin.URL + "#testing"})
	if len(list.Nodes) != 1 {
		t.Fatal("node import")
	}
	call("select", map[string]any{"node_id": list.Nodes[0].Id})
	state := call("mode", map[string]bool{"enabled": true})
	if !state.Applied || !state.Running {
		t.Fatal("inactive")
	}
	brief, err := d.Client("summary", "{}")
	if err != nil || !reflect.DeepEqual(brief, map[string]any{"enabled": true, "port": s.MixedPort, "auth": false}) {
		t.Fatal("unexpected desktop summary or extra profile fields")
	}
	if status, err := d.SystemProxy("enable"); err != nil || !status.Active {
		t.Fatal("system", err)
	}
	local := fmt.Sprintf("127.0.0.1:%d", s.MixedPort)
	verify := func() {
		t.Helper()
		for _, kind := range []string{"http", "socks5"} {
			var c net.Conn
			var err error
			if kind == "http" {
				c, err = net.DialTimeout("tcp", local, 5*time.Second)
			} else {
				dial, _ := proxy.SOCKS5("tcp", local, nil, &net.Dialer{Timeout: 5 * time.Second})
				c, err = dial.Dial("tcp", "203.0.113.11:80")
			}
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(5 * time.Second))
			path := "/desktop"
			if kind == "http" {
				path = "http://203.0.113.11/desktop"
			}
			fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: 203.0.113.11\r\nConnection: close\r\n\r\n", path)
			res, err := http.ReadResponse(bufio.NewReader(c), nil)
			if err != nil {
				t.Fatal(kind, err)
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			c.Close()
			if string(b) != "ready" {
				t.Fatal(kind, "wrong payload", res.StatusCode)
			}
		}
	}
	verify()
	if seen.Load() != 2 {
		t.Fatal("upstream not used")
	}
	// Select a native Xray HTTP outbound on the same mixed listener.
	port := origin.Listener.Addr().(*net.TCPAddr).Port
	native := fmt.Sprintf(`{"tag":"test XR","protocol":"http","settings":{"address":"127.0.0.1","port":%d}}`, port)
	bad, _ := json.Marshal(map[string]string{"links": strings.Replace(native, "{", `{"inbounds":[],`, 1)})
	if _, e := d.Client("nodes.add", string(bad)); e == nil {
		t.Fatal("accepted a runtime configuration")
	}
	nodes := call("nodes.add", map[string]string{"links": native}).Nodes
	if len(nodes) != 2 || nodes[1].Protocol != "xray-http" || nodes[1].Port != port {
		t.Fatal("Xray import")
	}
	active := call("select", map[string]any{"node_id": nodes[1].Id})
	if !active.Applied || !active.Running {
		t.Fatal("no active Xray route")
	}
	verify()
	if seen.Load() != 4 {
		t.Fatal("Xray exit not used")
	}
	call("select", map[string]any{"node_id": nodes[0].Id})
	verify()
	if seen.Load() != 6 {
		t.Fatal("sing-box not restored")
	}
	call("mode", map[string]bool{"enabled": false})
	if !reflect.DeepEqual(before, current) || d.system.journal != nil {
		t.Fatal("restore on stop")
	}
	if err := d.system.claim(s.MixedPort); err != nil {
		t.Fatal(err)
	}
	var restart systemProxy
	if err := restart.load(d.home); err != nil || !restart.status().Pending {
		t.Fatal("no recovery", err)
	}
	current = systemConfig{Service: before.Service, Values: map[string]any{"changed": true}}
	if err := restart.restore(); err == nil || current.Values["changed"] != true {
		t.Fatal("changed by another app")
	}
	current = d.system.journal.Applied
	if err := restart.restore(); err != nil || !reflect.DeepEqual(current, before) {
		t.Fatal("restart restore", err)
	}
	d.system.owned = false

	started, done := make(chan struct{}), make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(8 * time.Second):
		}
	}))
	defer slow.Close()
	go func() {
		defer close(done)
		_, _ = d.Client("subscription", fmt.Sprintf(`{"name":"test","url":%q}`, slow.URL))
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("subscription did not start")
	}
	d.cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("subscription blocked shutdown")
	}
}
func TestDesktopLineAndTuning(t *testing.T) {
	key := strings.Repeat("k", 43)
	grant := "1sui-tune:" + strings.Repeat("a", 43)
	if got := testHosts("https://public.example/", false, []string{"127.0.0.1", "::ffff:127.0.0.1", "192.168.0.1", "localhost", "::1", "169.254.1.1", "100.64.1.1"}); len(got) != 0 {
		t.Fatal("unexpected private target")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	defer speedtest.Stop()
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Monitor-Key") != key || r.URL.RawQuery != "" || r.Method != "POST" {
			t.Error("invalid monitor request")
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/p/apiv2/monitor/tuning":
			var q struct {
				Target        *uint
				Action, Token string
			}
			if json.NewDecoder(r.Body).Decode(&q) != nil || q.Target == nil || *q.Target != 2 {
				t.Error("wrong target")
				w.WriteHeader(400)
				return
			}
			got := r.Header.Get("X-Desktop-Tuning")
			if q.Action == "status" && (got != "" || q.Token != "") {
				t.Error("unnecessary grant sent")
			}
			if q.Action != "status" && got != grant {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, `{"success":true,"obj":{"mode":"off","profile":"bbr","supported":true,"token":"preview-test","rows":[]}}`)
		case "/p/apiv2/monitor/servers/0/speedtest":
			if r.Header.Get("X-Desktop-Tuning") != "" {
				t.Error("grant on speed test")
			}
			session, e := speedtest.Start(port)
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": session})
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	d := Desk{ctx: t.Context()}
	d.panels.list = []Panel{{URL: s.URL + "/p/", key: key, ID: "panel"}}
	req := service.HostTuneRequest{Action: "status", Token: "unused"}
	if _, err = d.Tune("panel", 2, req, grant); err != nil {
		t.Fatal(err)
	}
	req = service.HostTuneRequest{Action: "preview", Profile: "bbr", Mode: "once"}
	if _, err = d.Tune("panel", 2, req, ""); err == nil || calls.Load() != 1 {
		t.Fatal("preview without grant")
	}
	plan, err := d.Tune("panel", 2, req, grant)
	if err != nil || plan.Token != "preview-test" {
		t.Fatal(err)
	}
	req.Action = "apply"
	if _, err = d.Tune("panel", 2, req, grant); err == nil || calls.Load() != 2 {
		t.Fatal("apply without preview")
	}
	req.Token = plan.Token
	if _, err = d.Tune("panel", 2, req, grant); err != nil {
		t.Fatal(err)
	}
	r, err := d.TestLine("panel", 0, false)
	if err != nil || r.TCP.Received != 6 || r.UDP == nil || r.UDP.Received != 10 || r.Up != nil || r.Down != nil {
		t.Fatalf("probe: %+v %v", r, err)
	}
}

package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestWindowsWindowStartup(t *testing.T) {
	for line, compat := range map[string]bool{
		"startup\n" + windowReady + "\n": false, "": false, windowFailed: true,
		"[WebView2 Error] error creating controller with 80070490: Element not found.": true,
	} {
		if needsEdge(strings.NewReader(line)) != compat {
			t.Fatalf("wrong window choice for %q", line)
		}
	}
}

func TestEdgeWindowIsolation(t *testing.T) {
	assets, err := fs.Sub(web, "web")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	host := srv.Listener.Addr().String()
	connected := make(chan *websocket.Conn, 1)
	const ticket = "onesui.testOnly"
	srv.Config.Handler, err = windowHandler(assets, host, ticket, connected)
	if err != nil {
		t.Fatal(err)
	}
	srv.Start()
	defer srv.Close()
	for _, path := range []string{"/window", "/s-ui.db", "/panels.json", "/assets/../s-ui.db"} {
		req := httptest.NewRequest("GET", srv.URL+path, nil)
		w := httptest.NewRecorder()
		srv.Config.Handler.ServeHTTP(w, req)
		if w.Code < 400 {
			t.Fatalf("unexpected access %s", path)
		}
	}
	req := httptest.NewRequest("GET", srv.URL+"/", nil)
	out := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(out, req)
	if out.Code != 200 || !strings.Contains(out.Body.String(), "/window.js") || strings.Contains(out.Body.String(), ticket) {
		t.Fatal("bad browser bootstrap")
	}
	req.Host = "untrusted.invalid"
	out = httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(out, req)
	if out.Code != http.StatusNotFound {
		t.Fatal("accepted foreign host")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	dial := func(origin, key string, want bool) {
		t.Helper()
		c, _, err := websocket.Dial(ctx, "ws://"+host+"/window", &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": []string{origin}}, Subprotocols: []string{key},
		})
		if c != nil {
			defer c.CloseNow()
		}
		if (err == nil) != want {
			t.Fatal("unexpected window connection result", err)
		}
	}
	dial("https://untrusted.invalid", ticket, false)
	dial(srv.URL, "onesui.wrong", false)
	dial(srv.URL, ticket, true)
	select {
	case c := <-connected:
		defer c.CloseNow()
	case <-ctx.Done():
		t.Fatal("handshake failed")
	}
	dial(srv.URL, ticket, false)
	for _, q := range []windowRequest{{Name: "SystemProxy", Args: []json.RawMessage{json.RawMessage("null")}}, {Name: "Unknown"}, {Name: "Client"}, {Name: "OpenV2rayN", Args: []json.RawMessage{json.RawMessage(`"v2rayN.exe"`)}}} {
		if _, err := (&edgeWindow{}).call(q); err == nil {
			t.Fatal("accepted invalid call")
		}
	}
}

func TestEdgeCheckBindings(t *testing.T) {
	w := edgeWindow{desk: &Desk{}}
	_, missing := w.desk.panel("missing")
	for name, raw := range map[string]string{"CheckDetail": `["missing",3,3600]`, "Recheck": `["missing",3]`} {
		q := windowRequest{Name: name}
		if !strings.Contains(string(edgeScript), "'"+name+"'") || json.Unmarshal([]byte(raw), &q.Args) != nil {
			t.Fatalf("missing window binding %s", name)
		}
		if _, err := w.call(q); err == nil || err.Error() != missing.Error() {
			t.Fatalf("%s did not reach the selected panel: %v", name, err)
		}
		q.Args[1] = json.RawMessage("-1")
		if result, err := w.call(q); result != nil || err == nil {
			t.Fatalf("%s accepted a negative monitor ID", name)
		}
	}
}

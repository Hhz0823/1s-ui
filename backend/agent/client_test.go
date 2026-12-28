package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/shirou/gopsutil/v4/cpu"
)

func TestRunReconnectsWebSocketAfterDisconnect(t *testing.T) {
	previousWait := webSocketReconnectWait
	webSocketReconnectWait = 20 * time.Millisecond
	t.Cleanup(func() { webSocketReconnectWait = previousWait })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connectedAgain := make(chan struct{}, 1)
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/agent/v1/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			if attempts.Add(1) == 1 {
				_ = conn.Close(websocket.StatusGoingAway, "panel restart")
				return
			}
			connectedAgain <- struct{}{}
			<-ctx.Done()
			_ = conn.Close(websocket.StatusNormalClosure, "done")
		case "/app/agent/v1/heartbeat":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"obj":{"interval_seconds":15}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, ClientConfig{
			PanelURL: server.URL + "/app/",
			Token:    "test-token",
			Interval: 5 * time.Second,
			PreferWS: true,
		})
	}()

	select {
	case <-connectedAgain:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("agent did not reconnect to WebSocket")
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run returned an error after cancellation: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("agent did not stop after cancellation")
	}
}

func TestPanelCoreStatusOverridesProcessScan(t *testing.T) {
	report := Report{
		Cores: CoreStatus{SingBoxRunning: false, XrayRunning: true, XrayVersion: "26.7.11"},
		Panel: PanelStatus{Cores: &CoreStatus{SingBoxRunning: true, XrayRunning: false}},
	}
	applyPanelCoreStatus(&report)
	if !report.Cores.SingBoxRunning || report.Cores.XrayRunning {
		t.Fatalf("panel core state was not applied: %#v", report.Cores)
	}
	if report.Cores.XrayVersion != "26.7.11" {
		t.Fatalf("Xray version was lost: %#v", report.Cores)
	}
}

func TestCPUPercentBetweenUsesWholeSampleWindow(t *testing.T) {
	previous := cpu.TimesStat{User: 10, System: 10, Idle: 80}
	current := cpu.TimesStat{User: 25, System: 15, Idle: 160}

	if got := cpuPercentBetween(previous, current); got != 20 {
		t.Fatalf("cpuPercentBetween() = %v, want 20", got)
	}
}

func TestCPUPercentBetweenIgnoresIdleAndIOWait(t *testing.T) {
	previous := cpu.TimesStat{User: 10, System: 10, Idle: 70, Iowait: 10}
	current := cpu.TimesStat{User: 10, System: 10, Idle: 150, Iowait: 30}

	if got := cpuPercentBetween(previous, current); got != 0 {
		t.Fatalf("cpuPercentBetween() = %v, want 0", got)
	}
}

func TestEmbeddedAgentRestartsPanelCore(t *testing.T) {
	restarts := 0
	cfg := ClientConfig{Embedded: true, RestartCore: func() error { restarts++; return nil }}
	result := handleCommand(context.Background(), cfg, Command{ID: "1", Type: CmdRestartSingBox})
	if !result.OK || restarts != 1 {
		t.Fatalf("embedded sing-box restart = %+v, restarts %d", result, restarts)
	}
	cfg.RestartCore = func() error { return errors.New("core busy") }
	if result := handleCommand(context.Background(), cfg, Command{ID: "2", Type: CmdRestartSingBox}); result.OK || result.Error != "core busy" {
		t.Fatalf("failed embedded restart = %+v", result)
	}
	if result := handleCommand(context.Background(), cfg, Command{ID: "3", Type: CmdPing}); !result.OK || result.Output != "pong" {
		t.Fatalf("embedded ping = %+v", result)
	}
}

func TestQuickAddLinksRequireSecureTransport(t *testing.T) {
	raw := []byte(`{"include_links":true,"Include_Links":true,"count":2}`)
	if string(stripQuickAddLinks(raw)) != `{"count":2}` {
		t.Fatal("link flag survived on plain WS")
	}
}

func TestNetworkRPCRequiresWSS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix control socket")
	}
	dir, err := os.MkdirTemp("", "rpc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "panel.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var delivered atomic.Int32
	local := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req RPCRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("bad local request")
			return
		}
		if NetworkRPCRequiresWSS(req.Method) {
			delivered.Add(1)
		}
		_ = json.NewEncoder(w).Encode(RPCResponse{ID: req.ID, OK: true, Payload: []byte(`{}`), Code: http.StatusOK})
	})}
	go local.Serve(listener)
	defer local.Close()
	for _, secure := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		panel := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.CloseNow()
			if _, _, err = conn.Read(ctx); err != nil {
				t.Error(err)
				return
			}
			for _, method := range []string{RPCMethodHostTuning, RPCMethodEdgeProbe} {
				err = writeJSON(ctx, conn, map[string]any{"type": MsgTypeRPCRequest, "id": method, "method": method, "payload": map[string]any{"action": "status"}})
				if err != nil {
					t.Error(err)
					return
				}
				_, data, err := conn.Read(ctx)
				var result struct {
					ID   string
					OK   bool
					Code int
				}
				if err != nil || json.Unmarshal(data, &result) != nil || result.ID != method || result.OK != secure || !secure && result.Code != http.StatusForbidden {
					t.Errorf("unexpected reply to %s on secure=%t", method, secure)
				}
			}
		}))
		if secure {
			panel.StartTLS()
		} else {
			panel.Start()
		}
		_ = runWebSocket(ctx, ClientConfig{PanelURL: panel.URL, Insecure: secure, Token: "test", Interval: time.Minute, LocalSocket: path})
		cancel()
		panel.Close()
		if delivered.Load() != 0 && !secure || secure && delivered.Load() != 2 {
			t.Fatal("wrong number of requests forwarded to the panel")
		}
	}
}

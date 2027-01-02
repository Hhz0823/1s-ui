package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/coder/websocket"
)

func dialTestWSConn(t *testing.T) (*websocket.Conn, *websocket.Conn, func()) {
	t.Helper()
	serverConnCh := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		serverConnCh <- c
		<-r.Context().Done()
	}))
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	clientConn, _, err := websocket.Dial(context.Background(), wsURL, nil)
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	serverConn := <-serverConnCh
	cleanup := func() {
		_ = clientConn.CloseNow()
		_ = serverConn.CloseNow()
		srv.Close()
	}
	return serverConn, clientConn, cleanup
}

func TestAgentHubReplacementAndConcurrentUnregisterNoPanic(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, "agent-hub.db")); err != nil {
		t.Fatal(err)
	}
	svc := &AgentService{}
	const nodeID uint = 9001

	srv1, cli1, cleanup1 := dialTestWSConn(t)
	defer cleanup1()
	_, unreg1 := svc.RegisterSession(nodeID, srv1, true)
	if !svc.IsWSConnected(nodeID) {
		t.Fatal("expected initial session to be connected")
	}

	// Replace with a second session, then unregister the old one: live state must stay true.
	srv2, cli2, cleanup2 := dialTestWSConn(t)
	defer cleanup2()
	_, unreg2 := svc.RegisterSession(nodeID, srv2, true)
	unreg1()
	_ = cli1.CloseNow()
	if !svc.IsWSConnected(nodeID) {
		t.Fatal("stale session unregister clobbered replacement WS connected status")
	}

	// Race DispatchCommand and dispatchRPCContext against DisconnectNode + unreg2 on a closing socket.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = svc.DispatchCommand(nodeID, agent.CmdPing, nil, "tester")
		}()
		go func() {
			defer wg.Done()
			_, _ = svc.dispatchRPCContext(context.Background(), nodeID, agent.RPCMethodRelayTopology, map[string]any{}, "tester", false)
		}()
	}
	time.Sleep(5 * time.Millisecond)
	_ = cli2.CloseNow()
	svc.DisconnectNode(nodeID, "token rotated")
	unreg2()
	wg.Wait()

	if svc.IsWSConnected(nodeID) {
		t.Fatal("expected DisconnectNode + unregister to mark node disconnected")
	}
}

func TestAgentLatencyViewCacheMatchesSamples(t *testing.T) {
	const nodeID uint = 9002
	agentLatencyMu.Lock()
	delete(agentLatencies, nodeID)
	delete(agentLatencyViews, nodeID)
	agentLatencyMu.Unlock()
	t.Cleanup(func() {
		agentLatencyMu.Lock()
		delete(agentLatencies, nodeID)
		delete(agentLatencyViews, nodeID)
		agentLatencyMu.Unlock()
	})

	appendAgentLatency(nodeID, 10, true)
	appendAgentLatency(nodeID, 30, true)
	appendAgentLatency(nodeID, 0, false)
	view := getAgentLatency(nodeID)
	if view.Samples != 3 || view.LastMS == nil || *view.LastMS != 30 || view.P95MS != 30 {
		t.Fatalf("unexpected cached latency view: %+v", view)
	}
}

package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/proxyprobe"
	"github.com/op/go-logging"
)

func initProxyMonitorConcurrencyDB(t *testing.T, name string) {
	t.Helper()
	logger.InitLogger(logging.CRITICAL)
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	if err := database.InitDB(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	proxyMonitorState.Lock()
	proxyMonitorState.lastRun = nil
	proxyMonitorState.busy = map[uint]bool{}
	proxyMonitorState.gen = map[uint]uint64{}
	proxyMonitorState.Unlock()
}

func countMonitorRows(t *testing.T, monitorID uint) (monitors, results int64) {
	t.Helper()
	db := database.GetDB()
	if err := db.Model(&model.ProxyMonitor{}).Where("id = ?", monitorID).Count(&monitors).Error; err != nil {
		t.Fatalf("count proxy_monitors(%d): %v", monitorID, err)
	}
	if err := db.Model(&model.ProxyMonitorResult{}).Where("monitor_id = ?", monitorID).Count(&results).Error; err != nil {
		t.Fatalf("count proxy_monitor_results(%d): %v", monitorID, err)
	}
	return monitors, results
}

func TestProxyMonitorRecordStaleWritebacks(t *testing.T) {
	initProxyMonitorConcurrencyDB(t, "stale-writebacks.db")
	svc := ProxyMonitorService{}
	passA, passB := "pass-a", "pass-b"
	now := time.Now().Unix()

	t.Run("DeleteDiscardsLateWritebackAndFreesState", func(t *testing.T) {
		m, err := svc.Save(ProxyMonitorInput{
			Name: "ephemeral", Type: "socks5", Host: "198.51.100.10", Port: 1080,
			Username: "u", Password: &passA, Target: "http://target-a.example/trace",
		})
		if err != nil {
			t.Fatal(err)
		}
		snap, err := snapshotProxyMonitorCheck(m.Id)
		if err != nil {
			t.Fatal(err)
		}
		recordProxyResults([]proxyMonitorCheck{snap}, []proxyprobe.Result{{OK: true, Time: now - 10, LatencyMs: 12, ExitIP: "198.51.100.11"}})
		if _, results := countMonitorRows(t, m.Id); results != 1 {
			t.Fatalf("expected 1 baseline result, got %d", results)
		}

		if err := svc.Delete(m.Id); err != nil {
			t.Fatal(err)
		}
		// Deleting a non-existent ID must not leak entries into proxyMonitorState.gen.
		if err := svc.Delete(999999); err != nil {
			t.Fatal(err)
		}
		proxyMonitorState.Lock()
		_, existsDeleted := proxyMonitorState.gen[m.Id]
		_, existsMissing := proxyMonitorState.gen[999999]
		proxyMonitorState.Unlock()
		if existsDeleted || existsMissing {
			t.Fatalf("generation map leaked deleted/missing IDs: deleted=%t missing=%t", existsDeleted, existsMissing)
		}

		recordProxyResults([]proxyMonitorCheck{snap}, []proxyprobe.Result{{OK: true, Time: now, LatencyMs: 15, ExitIP: "198.51.100.11"}})
		if monitors, results := countMonitorRows(t, m.Id); monitors != 0 || results != 0 {
			t.Fatalf("orphan rows after delete: monitors=%d results=%d", monitors, results)
		}
		if _, err := svc.Save(ProxyMonitorInput{
			Id: m.Id, Name: "resurrected", Type: "socks5", Host: "198.51.100.10", Port: 1080,
			Username: "u", Password: &passA, Target: "http://target-a.example/trace",
		}); err == nil {
			t.Fatal("Save resurrected a deleted monitor")
		}
	})

	t.Run("TargetChangeAndRoundTripDiscardStaleResults", func(t *testing.T) {
		m, err := svc.Save(ProxyMonitorInput{
			Name: "switchable", Type: "socks5", Host: "198.51.100.20", Port: 1080,
			Username: "u", Password: &passA, Target: "http://target-a.example/trace",
		})
		if err != nil {
			t.Fatal(err)
		}
		snapA, err := snapshotProxyMonitorCheck(m.Id)
		if err != nil {
			t.Fatal(err)
		}
		recordProxyResults([]proxyMonitorCheck{snapA}, []proxyprobe.Result{{OK: true, Time: now - 20, LatencyMs: 10, ExitIP: "198.51.100.11", Country: "JP"}})

		updatedB, err := svc.Save(ProxyMonitorInput{
			Id: m.Id, Name: "switchable", Type: "http", Host: "198.51.100.21", Port: 8080,
			Username: "u2", Password: &passB, Target: "http://target-b.example/trace",
		})
		if err != nil || updatedB.Status != "pending" {
			t.Fatalf("update A->B: %+v %v", updatedB, err)
		}
		recordProxyResults([]proxyMonitorCheck{snapA}, []proxyprobe.Result{{OK: true, Time: now - 10, LatencyMs: 11, ExitIP: "198.51.100.11", Country: "JP"}})
		if _, results := countMonitorRows(t, m.Id); results != 0 {
			t.Fatalf("stale result from Target A persisted under Target B: %d", results)
		}

		snapB, err := snapshotProxyMonitorCheck(m.Id)
		if err != nil {
			t.Fatal(err)
		}
		recordProxyResults([]proxyMonitorCheck{snapB}, []proxyprobe.Result{{OK: true, Time: now - 5, LatencyMs: 22, ExitIP: "198.51.100.22", Country: "US"}})
		detail, err := svc.Detail(m.Id, 3600)
		if err != nil || detail.Status != "up" || detail.Last == nil || detail.Last.ExitIP != "198.51.100.22" {
			t.Fatalf("Target B detail: %+v %v", detail, err)
		}

		// Round-trip B -> A: pre-reset snapA still has an older generation and must be discarded.
		if _, err := svc.Save(ProxyMonitorInput{
			Id: m.Id, Name: "switchable", Type: "socks5", Host: "198.51.100.20", Port: 1080,
			Username: "u", Password: &passA, Target: "http://target-a.example/trace",
		}); err != nil {
			t.Fatal(err)
		}
		recordProxyResults([]proxyMonitorCheck{snapA}, []proxyprobe.Result{{OK: true, Time: now, LatencyMs: 9, ExitIP: "198.51.100.11", Country: "JP"}})
		if _, results := countMonitorRows(t, m.Id); results != 0 {
			t.Fatalf("stale pre-reset snapA persisted after A->B->A round trip: %d", results)
		}
	})

	t.Run("RenamePreservesHistoryAndAcceptsInFlightCheck", func(t *testing.T) {
		m, err := svc.Save(ProxyMonitorInput{
			Name: "original", Type: "http", Host: "198.51.100.30", Port: 8080,
			Username: "u", Password: &passA, Target: "http://target-r.example/trace",
		})
		if err != nil {
			t.Fatal(err)
		}
		snap, err := snapshotProxyMonitorCheck(m.Id)
		if err != nil {
			t.Fatal(err)
		}
		recordProxyResults([]proxyMonitorCheck{snap}, []proxyprobe.Result{{OK: true, Time: now - 10, LatencyMs: 18, ExitIP: "198.51.100.33"}})

		renamed, err := svc.Save(ProxyMonitorInput{
			Id: m.Id, Name: "renamed-only", Type: "http", Host: "198.51.100.30", Port: 8080,
			Username: "u", Target: "http://target-r.example/trace", Interval: 120,
		})
		if err != nil || renamed.Name != "renamed-only" || renamed.Status != "up" || renamed.Checks != 1 {
			t.Fatalf("rename-only Save did not preserve view/history: %+v %v", renamed, err)
		}
		recordProxyResults([]proxyMonitorCheck{snap}, []proxyprobe.Result{{OK: true, Time: now, LatencyMs: 20, ExitIP: "198.51.100.33"}})
		if _, results := countMonitorRows(t, m.Id); results != 2 {
			t.Fatalf("expected 2 results after rename + in-flight completion, got %d", results)
		}
	})

	t.Run("MixedBatchFiltersPerMonitor", func(t *testing.T) {
		mk := func(name, host string) uint {
			v, err := svc.Save(ProxyMonitorInput{
				Name: name, Type: "socks5", Host: host, Port: 1080,
				Username: "u", Password: &passA, Target: "http://batch.example/trace",
			})
			if err != nil {
				t.Fatal(err)
			}
			return v.Id
		}
		idDeleted := mk("del", "198.51.100.41")
		idRetarget := mk("retarget", "198.51.100.42")
		idRenamed := mk("rename", "198.51.100.43")
		idUntouched := mk("keep", "198.51.100.44")

		snaps := make([]proxyMonitorCheck, 4)
		for i, id := range []uint{idDeleted, idRetarget, idRenamed, idUntouched} {
			s, err := snapshotProxyMonitorCheck(id)
			if err != nil {
				t.Fatal(err)
			}
			snaps[i] = s
		}
		recordProxyResults([]proxyMonitorCheck{snaps[2]}, []proxyprobe.Result{{OK: true, Time: now - 30, LatencyMs: 14, ExitIP: "198.51.100.43"}})

		if err := svc.Delete(idDeleted); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Save(ProxyMonitorInput{
			Id: idRetarget, Name: "retarget", Type: "socks5", Host: "198.51.100.99", Port: 1080,
			Username: "u", Password: &passB, Target: "http://batch.example/trace",
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Save(ProxyMonitorInput{
			Id: idRenamed, Name: "rename-v2", Type: "socks5", Host: "198.51.100.43", Port: 1080,
			Username: "u", Target: "http://batch.example/trace",
		}); err != nil {
			t.Fatal(err)
		}

		recordProxyResults(snaps, []proxyprobe.Result{
			{OK: true, Time: now, LatencyMs: 1, ExitIP: "198.51.100.41"},
			{OK: true, Time: now, LatencyMs: 2, ExitIP: "198.51.100.42"},
			{OK: true, Time: now, LatencyMs: 3, ExitIP: "198.51.100.43"},
			{OK: true, Time: now, LatencyMs: 4, ExitIP: "198.51.100.44"},
		})

		if m, r := countMonitorRows(t, idDeleted); m != 0 || r != 0 {
			t.Fatalf("deleted monitor in mixed batch: monitors=%d results=%d", m, r)
		}
		if _, r := countMonitorRows(t, idRetarget); r != 0 {
			t.Fatalf("retargeted monitor in mixed batch kept stale result: %d", r)
		}
		if _, r := countMonitorRows(t, idRenamed); r != 2 {
			t.Fatalf("renamed monitor in mixed batch expected 2 results, got %d", r)
		}
		if _, r := countMonitorRows(t, idUntouched); r != 1 {
			t.Fatalf("untouched monitor in mixed batch expected 1 result, got %d", r)
		}
	})

	t.Run("SaveConflictOnConcurrentTargetOrLinkChange", func(t *testing.T) {
		db := database.GetDB()
		// 1. Passwordless proxy whose Host changed concurrently in DB.
		noPass, err := svc.Save(ProxyMonitorInput{
			Name: "open-proxy", Type: "socks5", Host: "198.51.100.70", Port: 1080,
			Target: "http://nopass.example/trace",
		})
		if err != nil {
			t.Fatal(err)
		}
		var staleNoPass model.ProxyMonitor
		if err := db.Where("id = ?", noPass.Id).First(&staleNoPass).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Save(ProxyMonitorInput{
			Id: noPass.Id, Name: "open-proxy", Type: "socks5", Host: "198.51.100.71", Port: 1080,
			Target: "http://nopass.example/trace",
		}); err != nil {
			t.Fatal(err)
		}
		editedNoPass := staleNoPass
		editedNoPass.Name = "stale-rename"
		if _, err := commitProxyMonitorSave(&staleNoPass, &editedNoPass); err == nil || !strings.Contains(err.Error(), "changed concurrently") {
			t.Fatalf("passwordless monitor should reject stale Save on host change, got: %v", err)
		}
		var storedNoPass model.ProxyMonitor
		if err := db.Where("id = ?", noPass.Id).First(&storedNoPass).Error; err != nil {
			t.Fatal(err)
		}
		if storedNoPass.Host != "198.51.100.71" || storedNoPass.Name != "open-proxy" {
			t.Fatalf("stale Save overwrote concurrent host change: %+v", storedNoPass)
		}

		// 2. Inbound-picked node monitor whose Link was refreshed concurrently in DB.
		nodeMon := model.ProxyMonitor{
			Name: "picked-node", Type: proxyprobe.TypeNode, Protocol: "vless",
			Host: "198.51.100.80", Port: 443, Enabled: true, Interval: 60,
			Link: "vless://11111111-1111-4111-8111-111111111111@198.51.100.80:443#v1",
			NodeServerId: 0, NodeInboundId: 7, LinkUpdatedAt: now - 600,
		}
		if err := db.Create(&nodeMon).Error; err != nil {
			t.Fatal(err)
		}
		staleNode := nodeMon
		refreshedLink := "vless://22222222-2222-4222-8222-222222222222@198.51.100.81:8443#v2"
		if err := db.Model(&model.ProxyMonitor{}).Where("id = ?", nodeMon.Id).Updates(map[string]interface{}{
			"link": refreshedLink, "host": "198.51.100.81", "port": 8443, "link_updated_at": now,
		}).Error; err != nil {
			t.Fatal(err)
		}
		editedNode := staleNode
		editedNode.Name = "stale-node-rename"
		if _, err := commitProxyMonitorSave(&staleNode, &editedNode); err == nil || !strings.Contains(err.Error(), "changed concurrently") {
			t.Fatalf("inbound-picked node monitor should reject stale Save on Link refresh, got: %v", err)
		}
		var storedNode model.ProxyMonitor
		if err := db.Where("id = ?", nodeMon.Id).First(&storedNode).Error; err != nil {
			t.Fatal(err)
		}
		if storedNode.Link != refreshedLink || storedNode.Port != 8443 || storedNode.Name != "picked-node" {
			t.Fatalf("stale Save overwrote refreshed node link: %+v", storedNode)
		}
	})
}

func startLoopbackProbeAgent(
	t *testing.T,
	svc *ProxyMonitorService,
	name string,
	onRequest func(call int) []proxyprobe.Result,
) uint {
	t.Helper()
	node := model.AgentNode{Name: name, TokenHash: strings.Repeat(name[len(name)-1:], 64), Report: []byte(`{}`)}
	if err := database.GetDB().Create(&node).Error; err != nil {
		t.Fatalf("create agent node %s: %v", name, err)
	}
	srvConn, cliConn, cleanupWS := dialTestWSConn(t)
	_, unreg := svc.AgentService.RegisterSession(node.Id, srvConn, true)
	ctx, cancel := context.WithCancel(context.Background())

	var readerWG sync.WaitGroup
	readerWG.Add(1)
	go func() {
		defer readerWG.Done()
		call := 0
		for {
			_, raw, err := cliConn.Read(ctx)
			if err != nil {
				return
			}
			var msg struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			}
			if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != agent.MsgTypeRPCRequest {
				continue
			}
			call++
			payload, err := json.Marshal(ProxyProbeResponse{Results: onRequest(call)})
			if err != nil {
				return
			}
			svc.AgentService.HandleRPCResponse(node.Id, agent.RPCResponse{ID: msg.ID, OK: true, Payload: payload})
		}
	}()

	t.Cleanup(func() {
		cancel()
		unreg()
		cleanupWS()
		readerWG.Wait()
	})
	return node.Id
}

func TestProxyMonitorConcurrentChecksOverlapAndDoNotHoldLocks(t *testing.T) {
	initProxyMonitorConcurrencyDB(t, "concurrent-checks.db")
	passA, passB := "pass-a", "pass-b"
	svc := ProxyMonitorService{}

	var mu sync.Mutex
	inFlight := 0
	bothEntered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }

	var checkWG sync.WaitGroup
	// Registered before agent cleanups (LIFO), Wait runs after agents close; register
	// releaseAll last so it always runs first even on early t.Fatal.
	t.Cleanup(func() { checkWG.Wait() })

	onProbe := func(ip string) func(call int) []proxyprobe.Result {
		return func(call int) []proxyprobe.Result {
			if call == 1 {
				mu.Lock()
				inFlight++
				if inFlight == 2 {
					close(bothEntered)
				}
				mu.Unlock()
				<-release
				return []proxyprobe.Result{{OK: true, Time: time.Now().Unix(), LatencyMs: 15, ExitIP: ip, Country: "JP"}}
			}
			return []proxyprobe.Result{{OK: true, Time: time.Now().Unix(), LatencyMs: 19, ExitIP: "198.51.100.22", Country: "US"}}
		}
	}

	node1 := startLoopbackProbeAgent(t, &svc, "agent1", onProbe("198.51.100.11"))
	node2 := startLoopbackProbeAgent(t, &svc, "agent2", onProbe("198.51.100.12"))
	t.Cleanup(releaseAll)

	m1, err := svc.Save(ProxyMonitorInput{
		Name: "m1", Type: "socks5", Host: "198.51.100.51", Port: 1080,
		Username: "u", Password: &passA, Target: "http://a.example/trace", ServerId: node1,
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.Save(ProxyMonitorInput{
		Name: "m2", Type: "socks5", Host: "198.51.100.52", Port: 1080,
		Username: "u", Password: &passA, Target: "http://a.example/trace", ServerId: node2,
	})
	if err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 2)
	for _, id := range []uint{m1.Id, m2.Id} {
		checkWG.Add(1)
		go func(id uint) {
			defer checkWG.Done()
			_, checkErr := svc.CheckNow(id)
			errs <- checkErr
		}(id)
	}

	// Both loopback RPC probes must overlap in time (proves no global serialization).
	select {
	case <-bothEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent checks did not overlap in time")
	}

	// Delete m1 and retarget m2 WHILE both network RPCs are blocked in flight
	// (proves no lock is held across network I/O).
	if err := svc.Delete(m1.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(ProxyMonitorInput{
		Id: m2.Id, Name: "m2", Type: "http", Host: "198.51.100.62", Port: 8080,
		Username: "u", Password: &passB, Target: "http://b.example/trace", ServerId: node2,
	}); err != nil {
		t.Fatal(err)
	}

	releaseAll()
	checkWG.Wait()
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("CheckNow error: %v", err)
		}
	}

	if monitors, results := countMonitorRows(t, m1.Id); monitors != 0 || results != 0 {
		t.Fatalf("m1 leaked after concurrent delete: monitors=%d results=%d", monitors, results)
	}
	if _, results := countMonitorRows(t, m2.Id); results != 0 {
		t.Fatalf("m2 kept stale Target A result after concurrent retarget: %d", results)
	}

	// Subsequent check against m2's new Target B persists cleanly.
	if _, err := svc.CheckNow(m2.Id); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.Detail(m2.Id, 3600)
	if err != nil || detail.Status != "up" || detail.Last == nil || detail.Last.ExitIP != "198.51.100.22" || detail.Checks != 1 {
		t.Fatalf("m2 after fresh Target B check: %+v %v", detail, err)
	}
}

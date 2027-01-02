package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/util"
	"golang.org/x/crypto/ssh"
)

func openTestHistoryDB(t *testing.T, home string) {
	t.Helper()
	if err := database.OpenDB(filepath.Join(home, "monitor.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&desktopMinute{}); err != nil {
		t.Fatal(err)
	}
}

func replaceSameSizeSameMtime(t *testing.T, path string, data []byte, atomic bool) {
	t.Helper()
	orig, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != orig.Size() {
		t.Fatalf("size mismatch: got %d want %d", len(data), orig.Size())
	}
	mtime := orig.ModTime()
	if atomic {
		tmp, err := os.CreateTemp(filepath.Dir(path), ".replace-*")
		if err != nil {
			t.Fatal(err)
		}
		tmpName := tmp.Name()
		defer os.Remove(tmpName)
		if _, err := tmp.Write(data); err != nil {
			tmp.Close()
			t.Fatal(err)
		}
		if err := tmp.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(tmpName, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmpName, path); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.Stat(path)
	if err != nil || after.Size() != orig.Size() || !after.ModTime().Equal(mtime) {
		t.Fatalf("expected identical size and mtime after replace: err=%v", err)
	}
}

func TestLocalServersCacheAtomicReplaceAndCloneIsolation(t *testing.T) {
	home := t.TempDir()
	d := &Desk{home: home, ctx: t.Context()}
	renewal := "https://example.com/renew/1"
	s1 := LocalServer{
		ID: 1, Provider: "CloudA", ServiceID: "svc-1", Name: "node-1",
		IP: "192.0.2.1", ExtraIPs: []string{"192.0.2.9"}, Region: "US",
		Currency: "USD", Price: 10, Cycle: 30, Renewal: &renewal,
	}
	path := filepath.Join(home, "servers.json")
	if err := writeJSON(path, []LocalServer{s1}); err != nil {
		t.Fatal(err)
	}

	// Clone isolation for ExtraIPs and *Renewal.
	rows, err := d.LocalServers()
	if err != nil || len(rows) != 1 || rows[0].IP != "192.0.2.1" {
		t.Fatalf("initial LocalServers: rows=%+v err=%v", rows, err)
	}
	rows[0].ExtraIPs[0] = "198.51.100.99"
	*rows[0].Renewal = "https://mutated.invalid/"
	cached, err := d.LocalServers()
	if err != nil || cached[0].ExtraIPs[0] != "192.0.2.9" || *cached[0].Renewal != renewal {
		t.Fatalf("cache mutated via returned clone: %+v", cached)
	}

	// Same-size, same-mtime atomic replacement must invalidate cache and block stale edits.
	s2 := s1
	s2.IP = "192.0.2.2"
	raw2, _ := json.Marshal([]LocalServer{s2})
	replaceSameSizeSameMtime(t, path, raw2, true)
	if got, err := d.LocalServers(); err != nil || len(got) != 1 || got[0].IP != "192.0.2.2" {
		t.Fatalf("stale cache after atomic replace: got=%+v err=%v", got, err)
	}
	stale := s1
	stale.Name = "stale-overwrite"
	if _, err := d.ChangeLocalServer("edit", s1, stale); err == nil {
		t.Fatal("stale edit overwrote external same-size same-mtime replacement")
	}

	// Same-size, same-mtime in-place overwrite must also invalidate cache.
	s3 := s1
	s3.IP = "192.0.2.3"
	raw3, _ := json.Marshal([]LocalServer{s3})
	replaceSameSizeSameMtime(t, path, raw3, false)
	if got, err := d.LocalServers(); err != nil || len(got) != 1 || got[0].IP != "192.0.2.3" {
		t.Fatalf("stale cache after in-place replace: got=%+v err=%v", got, err)
	}

	// Non-regular path (e.g. directory or FIFO) must be rejected before opening.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := d.LocalServers(); err == nil {
		t.Fatal("accepted non-regular servers.json path")
	}
}

func TestFleetCleanupAndCorruptInventoryGuard(t *testing.T) {
	home := t.TempDir()
	openTestHistoryDB(t, home)
	d := &Desk{home: home, ctx: t.Context()}
	d.history.prior = map[string]resourceCounter{}
	now := time.Now().Truncate(time.Minute)
	at := now.Unix()

	rows, err := d.ChangeLocalServer("add", LocalServer{}, LocalServer{
		Provider: "CloudA", ServiceID: "svc-1", Name: "alpha", IP: "192.0.2.1", Currency: "USD", Cycle: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	s1 := rows[0]

	seedFleet := func(s LocalServer, ms float64, cancel context.CancelFunc) {
		d.fleet.Lock()
		d.fleet.FleetConfig = FleetConfig{Enabled: true, Device: "en0", Targets: map[uint32]string{s.ID: s.IP}}
		d.fleet.Rows = []FleetProbe{{ID: s.ID, IP: s.IP, Samples: []ProbePoint{{At: at - 5, Status: "reply", MS: ms}}}}
		d.fleet.cancel = cancel
		d.fleet.Unlock()
		if err := writeJSON(filepath.Join(home, "fleet.json"), d.fleet.FleetConfig); err != nil {
			t.Fatal(err)
		}
	}

	// 1) Delete -> fleet target/row/file cleared; recycled ID on same IP inherits no ICMP history.
	seedFleet(s1, 15, nil)
	if _, err := d.ChangeLocalServer("remove", s1, LocalServer{}); err != nil {
		t.Fatal(err)
	}
	if snap, err := d.Fleet("status", ""); err != nil || len(snap.Targets) != 0 || len(snap.Rows) != 0 {
		t.Fatalf("fleet retained deleted target: snap=%+v err=%v", snap, err)
	}
	if raw, err := os.ReadFile(filepath.Join(home, "fleet.json")); err != nil || bytes.Contains(raw, []byte("192.0.2.1")) {
		t.Fatalf("fleet.json kept deleted target: %q err=%v", string(raw), err)
	}
	rows, err = d.ChangeLocalServer("add", LocalServer{}, LocalServer{
		Provider: "CloudB", ServiceID: "svc-2", Name: "beta", IP: "192.0.2.1", Currency: "USD", Cycle: 30,
	})
	if err != nil || rows[0].ID != s1.ID {
		t.Fatalf("add recycled server: rows=%+v err=%v", rows, err)
	}
	if err := d.recordMinute(now); err != nil {
		t.Fatal(err)
	}
	if hist, err := d.FleetMetrics(rows[0].ID, 3600); err != nil || len(hist.Points) != 0 {
		t.Fatalf("recycled server inherited ICMP history: %+v err=%v", hist.Points, err)
	}

	// 2) Provider/ServiceID edit keeping same IP clears fleet target/rows; no history leak.
	s2 := rows[0]
	seedFleet(s2, 22, nil)
	s3 := s2
	s3.Provider, s3.ServiceID = "CloudC", "svc-3"
	if rows, err = d.ChangeLocalServer("edit", s2, s3); err != nil {
		t.Fatal(err)
	}
	if err := d.recordMinute(now); err != nil {
		t.Fatal(err)
	}
	if hist, err := d.FleetMetrics(rows[0].ID, 3600); err != nil || len(hist.Points) != 0 {
		t.Fatalf("reassigned server inherited ICMP history: %+v err=%v", hist.Points, err)
	}

	// 3) Primary IP edit cancels in-flight probe and clears old target/row.
	probeCtx, probeCancel := context.WithCancel(t.Context())
	defer probeCancel()
	seedFleet(rows[0], 11, probeCancel)
	sNewIP := rows[0]
	sNewIP.IP = "192.0.2.2"
	if rows, err = d.ChangeLocalServer("edit", rows[0], sNewIP); err != nil {
		t.Fatal(err)
	}
	if probeCtx.Err() == nil {
		t.Fatal("in-flight fleet probe was not cancelled on primary IP change")
	}

	// 4) Corrupt servers.json: Fleet("status") must report error (never unfiltered telemetry),
	// while Fleet("stop") must still stop probes without returning unfiltered rows.
	seedFleet(rows[0], 9, nil)
	if err := os.WriteFile(filepath.Join(home, "servers.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Fleet("status", ""); err == nil {
		t.Fatal("Fleet(status) returned unfiltered telemetry on corrupt servers.json")
	}
	stopped, err := d.Fleet("stop", "")
	if err != nil {
		t.Fatalf("Fleet(stop) was blocked by corrupt servers.json: %v", err)
	}
	if stopped.Enabled || len(stopped.Rows) != 0 || len(stopped.Targets) != 0 || len(stopped.SSH) != 0 || len(stopped.Receiver.Agents) != 0 || stopped.Error == "" {
		t.Fatalf("Fleet(stop) failed to disable or leaked telemetry on corrupt inventory: %+v", stopped)
	}
}

func TestTelemetryIdentityAndRevokePauseGuards(t *testing.T) {
	home := t.TempDir()
	openTestHistoryDB(t, home)
	d := &Desk{home: home, ctx: t.Context()}
	d.history.prior = map[string]resourceCounter{}
	now := time.Now().Truncate(time.Minute)
	at := now.Unix()

	s1 := LocalServer{ID: 1, Provider: "CloudA", ServiceID: "svc-1", Name: "node-1", IP: "192.0.2.1", Currency: "USD", Cycle: 30}
	path := filepath.Join(home, "servers.json")
	if err := writeJSON(path, []LocalServer{s1}); err != nil {
		t.Fatal(err)
	}

	key, cert, err := util.GenerateSelfSignedTLS("127.0.0.1", time.Now(), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	pairCert, err := tls.X509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	r := &d.receiver
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		d.receive(r.server, w, req)
	}))
	// Test nil Grants pairing (must not panic) + subsequent heartbeat.
	r.cfg = receiverConfig{Address: "127.0.0.1", Key: key, Certificate: cert, Grants: nil}
	r.server = srv.Config
	r.invites = map[uint32]invitation{}
	r.latest = map[uint32]AgentSample{}
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pairCert}}
	srv.StartTLS()
	defer srv.Close()

	r.Lock()
	code, err := d.invite(s1.ID, "127.0.0.1", srv.Listener.Addr().String())
	r.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := agent.PairMonitor(t.Context(), code)
	if err != nil {
		t.Fatalf("PairMonitor with nil Grants failed: %v", err)
	}

	// Record minute 1 with Agent A, then revoke & re-grant Agent B within 60s -> no bogus delta.
	r.Lock()
	r.latest[s1.ID] = AgentSample{
		Seen: at - 60,
		Reading: agent.MonitorReading{
			CPU: 10, Cores: 2, Uptime: 500,
			Memory:  agent.ResourceUsage{Used: 10, Total: 100},
			Network: agent.NetworkUsage{Recv: 1000, Sent: 2000},
		},
	}
	r.Unlock()
	if err := d.recordMinute(now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AgentControl("revoke", s1.ID, ""); err != nil {
		t.Fatal(err)
	}
	r.Lock()
	r.cfg.Grants[s1.ID] = grant{Provider: s1.Provider, ServiceID: s1.ServiceID, IP: s1.IP, Peer: "127.0.0.1", Hash: sha256.Sum256([]byte(profile.Token))}
	r.latest[s1.ID] = AgentSample{
		Seen: at,
		Reading: agent.MonitorReading{
			CPU: 20, Cores: 2, Uptime: 600,
			Memory:  agent.ResourceUsage{Used: 20, Total: 100},
			Network: agent.NetworkUsage{Recv: 9000000, Sent: 8000000},
		},
	}
	r.Unlock()
	if err := d.recordMinute(now); err != nil {
		t.Fatal(err)
	}
	var agentRow desktopMinute
	if err := database.GetDB().Where("host = ? AND time = ?", s1.historyKey(), at).First(&agentRow).Error; err != nil {
		t.Fatal(err)
	}
	if agentRow.Recv != nil || agentRow.Sent != nil {
		t.Fatalf("bogus traffic delta across agent revoke/re-pair: recv=%v sent=%v", agentRow.Recv, agentRow.Sent)
	}

	// SSH pause suppresses history; SSH forget + reconnect within 60s computes no bogus delta.
	if _, err := d.AgentControl("stop", 0, ""); err != nil {
		t.Fatal(err)
	}
	d.ssh.nodes = map[uint32]*sshMonitor{
		s1.ID: {
			profile: sshProfile{Provider: s1.Provider, ServiceID: s1.ServiceID, IP: s1.IP, Port: 22, User: "root", Fingerprint: "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			last: AgentSample{
				Seen: at + 60,
				Reading: agent.MonitorReading{
					CPU: 15, Cores: 2, Uptime: 1000,
					Memory:  agent.ResourceUsage{Used: 10, Total: 100},
					Network: agent.NetworkUsage{Recv: 5000, Sent: 6000},
				},
			},
		},
	}
	if err := d.recordMinute(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := d.SSHControl("pause", s1.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.recordMinute(now.Add(2 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	var pausedCount int64
	if database.GetDB().Model(&desktopMinute{}).Where("host = ? AND time = ?", s1.historyKey(), at+120).Count(&pausedCount).Error != nil || pausedCount != 0 {
		t.Fatalf("paused SSH monitor wrote %d rows", pausedCount)
	}
	if err := d.SSHControl("forget", s1.ID); err != nil {
		t.Fatal(err)
	}
	sshCtx, sshCancel := context.WithCancel(t.Context())
	defer sshCancel()
	d.ssh.Lock()
	d.ssh.nodes[s1.ID] = &sshMonitor{
		profile:  sshProfile{Provider: s1.Provider, ServiceID: s1.ServiceID, IP: s1.IP, Port: 2222, User: "admin", Fingerprint: "SHA256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		live:     &sshLink{},
		lifetime: sshCtx,
		cancel:   sshCancel,
		jobs:     make(chan InstallOptions, 1),
		last: AgentSample{
			Seen: at + 180,
			Reading: agent.MonitorReading{
				CPU: 30, Cores: 2, Uptime: 1100,
				Memory:  agent.ResourceUsage{Used: 20, Total: 100},
				Network: agent.NetworkUsage{Recv: 7000000, Sent: 6000000},
			},
		},
	}
	d.ssh.Unlock()
	if err := d.recordMinute(now.Add(3 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	var sshRow desktopMinute
	if err := database.GetDB().Where("host = ? AND time = ?", s1.historyKey(), at+180).First(&sshRow).Error; err != nil {
		t.Fatal(err)
	}
	if sshRow.Recv != nil || sshRow.Sent != nil {
		t.Fatalf("bogus traffic delta across SSH forget/reconnect: recv=%v sent=%v", sshRow.Recv, sshRow.Sent)
	}

	// External same-size same-mtime primary IP change (192.0.2.1 -> 192.0.2.2):
	// old heartbeat rejected & r.latest purged; Fleet/recordMinute hide old SSH & Agent;
	// DeploySSHPanel & OpenSSHPanel refuse stale target.
	srv2 := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		d.receive(r.server, w, req)
	}))
	srv2.TLS = &tls.Config{Certificates: []tls.Certificate{pairCert}}
	srv2.StartTLS()
	defer srv2.Close()
	r.Lock()
	r.server = srv2.Config
	r.latest = map[uint32]AgentSample{
		s1.ID: {Seen: at + 235, Reading: agent.MonitorReading{CPU: 77, Cores: 2, Memory: agent.ResourceUsage{Used: 50, Total: 100}}},
	}
	r.Unlock()
	s2 := s1
	s2.IP = "192.0.2.2"
	raw2, _ := json.Marshal([]LocalServer{s2})
	replaceSameSizeSameMtime(t, path, raw2, true)

	hbReq, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv2.URL+"/agent/v1/heartbeat",
		strings.NewReader(`{"cpu_percent":77,"cpu_cores":2,"memory":{"used":50,"total":100},"disk":{"used":10,"total":100}}`))
	hbReq.Header.Set("Authorization", "Bearer "+profile.Token)
	hbRes, err := srv2.Client().Do(hbReq)
	if err != nil {
		t.Fatal(err)
	}
	hbRes.Body.Close()
	if hbRes.StatusCode != http.StatusForbidden {
		t.Fatalf("old primary IP heartbeat returned %d, want 403", hbRes.StatusCode)
	}
	r.Lock()
	if r.latest[s1.ID].Seen != 0 {
		r.Unlock()
		t.Fatal("stale r.latest survived 403 identity mismatch")
	}
	r.latest[s1.ID] = AgentSample{Seen: at + 235, Reading: agent.MonitorReading{CPU: 77, Cores: 2, Memory: agent.ResourceUsage{Used: 50, Total: 100}}}
	r.Unlock()

	if snap, err := d.Fleet("status", ""); err != nil || len(snap.SSH) != 0 || len(snap.Receiver.Agents) != 0 {
		t.Fatalf("Fleet(status) exposed stale SSH/Agent after IP change: ssh=%+v agents=%+v err=%v", snap.SSH, snap.Receiver.Agents, err)
	}
	if err := d.recordMinute(now.Add(4 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if hist, err := d.FleetMetrics(s2.ID, 3600); err != nil || len(hist.Points) != 0 {
		t.Fatalf("new IP inherited old SSH/Agent history: %+v err=%v", hist.Points, err)
	}
	if err := d.DeploySSHPanel(s1.ID, InstallOptions{Tune: "off"}); err == nil || !strings.Contains(err.Error(), "服务器资料已更改") {
		t.Fatalf("DeploySSHPanel did not reject stale target: %v", err)
	}
	// Re-arm live handle to verify OpenSSHPanel independently rejects stale target too.
	d.ssh.Lock()
	d.ssh.nodes[s1.ID].live = &sshLink{}
	d.ssh.Unlock()
	if _, err := d.OpenSSHPanel(s1.ID); err == nil || !strings.Contains(err.Error(), "服务器资料已更改") {
		t.Fatalf("OpenSSHPanel did not reject stale target: %v", err)
	}

	// watchSSH must also stop immediately on corrupt/mismatched inventory before dialing
	// and clear panel.Busy so deployments cannot hang.
	for _, corrupt := range []bool{false, true} {
		if corrupt {
			if err := os.WriteFile(path, []byte("{corrupt"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		n := &sshMonitor{
			profile: sshProfile{Provider: s1.Provider, ServiceID: s1.ServiceID, IP: s1.IP, Port: 22, User: "root", Fingerprint: "SHA256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			auth:    ssh.Password("synthetic-only"),
			panel:   PanelInstall{Phase: "inspect", Busy: true},
			last:    AgentSample{Seen: at + 240},
		}
		d.ssh.Lock()
		d.ssh.nodes[s1.ID] = n
		d.watchSSH(s1.ID, n, nil)
		d.ssh.Unlock()
		var st SSHStatus
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			snap, _ := d.ssh.snapshot()
			st = snap[s1.ID]
			if !st.Panel.Busy && st.Error != "" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if st.Panel.Busy || st.Panel.Phase != "error" || st.Sample.Seen != 0 || st.Error == "" {
			t.Fatalf("watchSSH did not abort/clear busy state (corrupt=%v): %+v", corrupt, st)
		}
	}
}

func TestConcurrentSamplingRevokePauseRemoveLockOrder(t *testing.T) {
	home := t.TempDir()
	openTestHistoryDB(t, home)
	d := &Desk{home: home, ctx: t.Context()}
	d.history.prior = map[string]resourceCounter{}

	rows, err := d.ChangeLocalServer("add", LocalServer{}, LocalServer{
		Provider: "CloudA", ServiceID: "svc-race", Name: "race-node", IP: "192.0.2.50", Currency: "USD", Cycle: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := rows[0]
	now := time.Now().Truncate(time.Minute)

	d.fleet.Lock()
	d.fleet.FleetConfig = FleetConfig{Enabled: true, Device: "en0", Targets: map[uint32]string{s.ID: s.IP}}
	d.fleet.Rows = []FleetProbe{{ID: s.ID, IP: s.IP, Samples: []ProbePoint{{At: now.Unix() - 5, Status: "reply", MS: 10}}}}
	d.fleet.Unlock()
	d.ssh.nodes = map[uint32]*sshMonitor{
		s.ID: {profile: sshProfile{Provider: s.Provider, ServiceID: s.ServiceID, IP: s.IP, Port: 22, User: "root", Fingerprint: "SHA256:ccccccccccccccccccccccccccccccccccccccccccc"}},
	}

	done := make(chan error, 4)
	go func() { done <- d.recordMinute(now) }()
	go func() { _, err := d.AgentControl("revoke", s.ID, ""); done <- err }()
	go func() { done <- d.SSHControl("pause", s.ID) }()
	go func() {
		_, err := d.ChangeLocalServer("remove", s, LocalServer{})
		done <- err
	}()
	for range 4 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("deadlock across recordMinute / revoke / pause / remove")
		}
	}
}

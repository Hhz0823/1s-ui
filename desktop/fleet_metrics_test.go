package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
)

func TestDesktopHistory(t *testing.T) {
	d := &Desk{home: t.TempDir()}
	if err := database.OpenDB(filepath.Join(d.home, "monitor.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	sql, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sql.Close()
	if err = db.AutoMigrate(&desktopMinute{}); err != nil {
		t.Fatal(err)
	}
	d.history.prior = map[string]resourceCounter{}
	rows, err := d.ChangeLocalServer("add", LocalServer{}, LocalServer{Provider: "local", ServiceID: "7", Name: "demo", IP: "192.0.2.9", Cycle: 30, Currency: "USD", ResetDay: 15})
	if err != nil {
		t.Fatal(err)
	}
	s := rows[0]
	now := time.Now().Truncate(time.Minute)
	at := now.Unix()
	probes := []ProbePoint{{at - 10, "reply", 88}, {at - 40, "timeout", 0}, {at - 5, "error", 0}, {at - 60, "reply", 500}}
	sample := AgentSample{Seen: at - 91, Reading: agent.MonitorReading{CPU: 25}}
	// A stale SSH sample and an inactive Agent never become live CPU readings.
	m, ok := d.history.collect(s, at, probes, SSHStatus{Fingerprint: "pin", Sample: sample}, sample)
	if !ok || m.Ping == nil || *m.Ping != 88 || m.Loss == nil || *m.Loss != 50 || m.CPU != nil || m.Down != nil || m.Recv != nil {
		t.Fatalf("network-only minute %#v", m)
	}
	m.Time -= 180
	if err = db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	sample.Seen = at - 60
	sample.Reading.Memory = agent.ResourceUsage{Used: 10, Total: 20}
	sample.System = &agent.MonitorSystem{Processes: 12, TCP: 5}
	n := &sshMonitor{profile: sshProfile{Provider: s.Provider, IP: s.IP, ServiceID: s.ServiceID, Fingerprint: "pin"}, last: sample}
	d.ssh.nodes = map[uint32]*sshMonitor{s.ID: n}
	if err = d.recordMinute(now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	n.last.Seen = at
	n.last.Reading.Network = agent.NetworkUsage{Recv: 120, Sent: 310}
	if err = d.recordMinute(now); err != nil {
		t.Fatal(err)
	}
	result, err := d.FleetMetrics(0, 3600)
	if err != nil || len(result.Points) != 3 || result.Traffic[s.ID].Recv != 120 || result.Traffic[s.ID].Sent != 310 {
		t.Fatalf("overview: %v, %#v", err, result)
	}
	if result.Points[0].Mem != nil || result.Points[1].Recv != nil || result.Points[1].Mem == nil || *result.Points[1].Mem != 50 || result.Points[2].TCP == nil || *result.Points[2].TCP != 5 {
		t.Fatal("missing fields or invented readings")
	}
	// An additional address never splits the existing history.
	updated := s
	updated.ExtraIPs = []string{"2001:db8::8"}
	updated.Group = "lab"
	if rows, err = d.ChangeLocalServer("edit", s, updated); err != nil {
		t.Fatal(err)
	}
	for _, r := range []int64{3600, 21600, 86400, 604800, 2592000} {
		series, e := d.FleetMetrics(s.ID, r)
		if e != nil || len(series.Points) == 0 || series.Points[0].ID != s.ID {
			t.Fatal("chart range", r, e)
		}
	}
	if _, err = d.FleetMetrics(0, 2592000); err == nil {
		t.Fatal("unbounded overview")
	}
	// Compaction keeps totals and gaps while discarding expired records.
	old := at/900*900 - 48*3600
	b := uint64(16)
	prior := []desktopMinute{{Host: m.Host, Time: old + 60, Recv: &b, Sent: &b, CPU: measurement(10)},
		{Host: m.Host, Time: old + 120, Recv: &b, Sent: &b, CPU: measurement(40)},
		{Host: m.Host, Time: at - 33*86400}}
	if err = db.Create(&prior).Error; err != nil {
		t.Fatal(err)
	}
	d.history.cleaned = 0
	if err = d.recordMinute(now); err != nil {
		t.Fatal(err)
	}
	var compact []desktopMinute
	if err = db.Where("time < ?", at-86400).Find(&compact).Error; err != nil || len(compact) != 1 || compact[0].Time != old || *compact[0].Recv != 32 || *compact[0].CPU != 25 || compact[0].Loss != nil {
		t.Fatalf("compaction %v: %+v", err, compact)
	}
	// Removal can race the desktop minute tick. Both operations must finish
	// and the sample must never resurrect history for a removed server.
	d.ssh.nodes = nil
	done := make(chan error, 2)
	go func() { done <- d.recordMinute(now.Add(time.Minute)) }()
	go func() {
		_, err := d.ChangeLocalServer("remove", rows[0], LocalServer{})
		done <- err
	}()
	for range 2 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("sampling and server removal blocked each other")
		}
	}
	var count int64
	if db.Model(&desktopMinute{}).Count(&count).Error != nil || count != 0 || len(d.history.prior) != 0 {
		t.Fatal("removed host retained data")
	}
}

func TestMonitorExport(t *testing.T) {
	const header = "time_utc,ping_ms,loss_pct\r\n2026-01-01T00:00:00.000Z,"
	if !validMonitorCSV(header+"12.5,0") || !validMonitorCSV(header+",100") || validMonitorCSV(header+"=1,0") || validMonitorCSV(header+"12,+2") || validMonitorCSV("invalid") {
		t.Fatal("invalid report validation")
	}

}

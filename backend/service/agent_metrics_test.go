package service

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func resetAgentMetricState() {
	agentFlushMu.Lock()
	defer agentFlushMu.Unlock()
	agentPendingRows = nil
	agentAccMu.Lock()
	agentAcc = map[uint]*agentMinuteAcc{}
	agentAccMu.Unlock()
	agentTrafficMu.Lock()
	agentTrafficCache = map[uint]agentTrafficCacheEntry{}
	agentTrafficMu.Unlock()
}

func TestAgentMetricsStoreTrafficAcrossReboots(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "agent-metrics.db")); err != nil {
		t.Fatal(err)
	}
	resetAgentMetricState()
	service := AgentService{capacityProvider: func() (int, uint64) { return MinClusterCPUCores, MinClusterMemBytes }}
	enrollment, err := service.Create("metrics-node")
	if err != nil {
		t.Fatal(err)
	}
	reports := []agent.Report{
		{CPUPercent: 20, Network: agent.NetworkUsage{Sent: 1000, Recv: 5000}, TCPConns: 10},
		{CPUPercent: 40, Network: agent.NetworkUsage{Sent: 1500, Recv: 8000}, TCPConns: 30},
		// The counters restarted after a reboot.
		{CPUPercent: 60, Network: agent.NetworkUsage{Sent: 200, Recv: 100}, TCPConns: 20},
	}
	for _, report := range reports {
		if _, err := service.Heartbeat(enrollment.Token, "203.0.113.9", report); err != nil {
			t.Fatal(err)
		}
	}
	appendAgentLatency(enrollment.Node.Id, 40, true)
	appendAgentLatency(enrollment.Node.Id, 0, false)

	nodes, err := service.List()
	if err != nil {
		t.Fatal(err)
	}
	// The first report has no baseline, so only later deltas count.
	if nodes[0].Traffic.Sent != 700 || nodes[0].Traffic.Recv != 3100 {
		t.Fatalf("unflushed period traffic = %d/%d, want 700/3100", nodes[0].Traffic.Sent, nodes[0].Traffic.Recv)
	}

	if err := service.FlushAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	var rows []model.AgentMetric
	database.GetDB().Find(&rows)
	if len(rows) != 1 {
		t.Fatalf("stored %d rows, want 1", len(rows))
	}
	row := rows[0]
	if row.Samples != 3 || row.CPU != 40 || row.TCP != 20 || row.NetSent != 700 || row.NetRecv != 3100 || row.PingMs != 40 || row.PingLoss != 50 {
		t.Fatalf("unexpected stored row: %#v", row)
	}
	nodes, _ = service.List()
	if nodes[0].Traffic.Sent != 700 || nodes[0].Traffic.Recv != 3100 {
		t.Fatalf("flushed period traffic = %d/%d", nodes[0].Traffic.Sent, nodes[0].Traffic.Recv)
	}
	points, err := service.Metrics(enrollment.Node.Id, 3600)
	if err != nil || len(points) != 1 || points[0].CPU != 40 {
		t.Fatalf("metrics = %#v, %v", points, err)
	}
	if _, err := service.Metrics(enrollment.Node.Id, 0); err == nil {
		t.Fatal("zero range accepted")
	}
}

func TestAgentTimeline(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "timeline.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	if err := db.Create(&model.AgentNode{Id: 5, Name: "test", Report: []byte("{}")}).Error; err != nil {
		t.Fatal(err)
	}
	const end = 1800000000
	rows := []model.AgentMetric{
		{NodeId: 5, Time: end - 3600, Samples: 3, CPU: 40, NetRecvRate: 100, PingMs: 12},
		{NodeId: 5, Time: end - 3600, Samples: 1, CPU: 80, NetRecvRate: 40},
		{NodeId: 5, Time: end - 180, PingMs: 32},
		{NodeId: 5, Time: end - 120, Samples: 1, PingLoss: 100},
		{NodeId: 5, Time: end - 60, Samples: 1, Mem: 82.25, NetSentRate: 25},
		{NodeId: 5, Time: end, Samples: 1},
		{NodeId: 5, Time: end - 3660, Samples: 1},
		{NodeId: 6, Time: end - 60, Samples: 1},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	got, err := (&AgentService{}).Timeline(time.Unix(end+59, 0))
	if err != nil || got.End != end || len(got.Points) != 3 {
		t.Fatalf("timeline = %+v, %v", got, err)
	}
	for _, p := range got.Points {
		switch p.Time {
		case end - 3600:
			if p.ID != 5 || p.Down != 85 || p.CPU != 50 || p.Ping == nil || *p.Ping != 12 || p.Loss == nil || *p.Loss != 0 {
				t.Errorf("merged reports = %+v", p)
			}
		case end - 120:
			if p.Ping != nil || p.Loss == nil || *p.Loss != 100 {
				t.Errorf("failed ping = %+v", p)
			}
		case end - 60:
			if p.Up != 25 || p.Mem != 82.25 || p.Loss != nil || p.Ping != nil {
				t.Errorf("report without ping = %+v", p)
			}
		default:
			t.Errorf("unexpected minute = %+v", p)
		}
	}
}

func TestCompactAgentMetricsMergesOldMinutes(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "agent-compact.db")); err != nil {
		t.Fatal(err)
	}
	old := (time.Now().Add(-48*time.Hour).Unix() / agentMetricCoarse) * agentMetricCoarse
	rows := []model.AgentMetric{
		{NodeId: 1, Time: old, Resolution: 60, Samples: 4, CPU: 10, NetSent: 100, PingMs: 20},
		{NodeId: 1, Time: old + 60, Resolution: 60, Samples: 4, CPU: 30, NetSent: 50},
		{NodeId: 1, Time: time.Now().Add(-40 * 24 * time.Hour).Unix(), Resolution: 900, CPU: 99},
		{NodeId: 1, Time: time.Now().Unix() - 120, Resolution: 60, CPU: 50},
	}
	if err := database.GetDB().Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&AgentService{}).CompactAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	var stored []model.AgentMetric
	database.GetDB().Order("time ASC").Find(&stored)
	if len(stored) != 2 {
		t.Fatalf("stored rows = %#v", stored)
	}
	merged := stored[0]
	if merged.Resolution != 900 || merged.Time != old || merged.CPU != 20 || merged.NetSent != 150 || merged.Samples != 8 || merged.PingMs != 20 {
		t.Fatalf("merged row = %#v", merged)
	}
	if stored[1].CPU != 50 || stored[1].Resolution != 60 {
		t.Fatalf("recent row changed: %#v", stored[1])
	}
}

func TestTrafficPeriod(t *testing.T) {
	loc := time.UTC
	start, next := trafficPeriod(time.Date(2026, 3, 2, 10, 0, 0, 0, loc), 5)
	if !start.Equal(time.Date(2026, 2, 5, 0, 0, 0, 0, loc)) || !next.Equal(time.Date(2026, 3, 5, 0, 0, 0, 0, loc)) {
		t.Fatalf("period = %v - %v", start, next)
	}
	start, _ = trafficPeriod(time.Date(2026, 3, 5, 0, 0, 0, 0, loc), 5)
	if !start.Equal(time.Date(2026, 3, 5, 0, 0, 0, 0, loc)) {
		t.Fatalf("reset day should start a new period, got %v", start)
	}
}

func TestNormalizeAgentMeta(t *testing.T) {
	meta, err := normalizeAgentMeta(AgentNodeMeta{Region: "jp", Tags: " CN2<red>;IPv6 "})
	if err != nil {
		t.Fatal(err)
	}
	if meta.Region != "JP" || meta.Tags != "CN2<red>;IPv6" || meta.TrafficLimitType != "sum" || meta.TrafficResetDay != 1 || meta.BillingCycle != 30 {
		t.Fatalf("normalized meta = %#v", meta)
	}
	for _, bad := range []AgentNodeMeta{
		{Region: "JPN"},
		{TrafficLimitType: "both"},
		{TrafficResetDay: 32}, {MonthlyDueDay: 32}, {MonthlyDueDay: 1, MonthlyDueTime: "28:30"},
		{RenewalURL: "javascript:alert(1)"}, {RenewalURL: "https://user:pass@provider.example"},
		{Price: -5},
	} {
		if _, err := normalizeAgentMeta(bad); err == nil {
			t.Fatalf("accepted invalid meta %#v", bad)
		}
	}
}

func TestAgentMetricRetriesKeepMinuteAndTotals(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "retry.db")); err != nil {
		t.Fatal(err)
	}
	resetAgentMetricState()
	t.Cleanup(resetAgentMetricState)
	db := database.GetDB()
	sql := func(query string) {
		t.Helper()
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	service := &AgentService{}
	sql("CREATE TRIGGER fail_flush BEFORE INSERT ON agent_metrics BEGIN SELECT RAISE(ABORT,'test failure'); END")
	recordAgentMetric(1, agent.Report{}, 30, 70)
	if err := service.FlushAgentMetrics(); err == nil {
		t.Fatal("expected flush failure")
	}
	if got := periodTraffic(model.AgentNode{Id: 1}, time.Now()); got.Recv != 70 {
		t.Fatalf("pending total = %d", got.Recv)
	}
	if len(agentPendingRows) != 1 {
		t.Fatal("lost pending row")
	}
	// Move the failed minute back so the next flush proves it is not re-bucketed.
	original := agentPendingRows[0].Time - 60
	agentPendingRows[0].Time = original
	recordAgentMetric(1, agent.Report{}, 10, 20)
	sql("DROP TRIGGER fail_flush")
	if err := service.FlushAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	if err := service.FlushAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	var rows []model.AgentMetric
	if err := db.Order("time").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Time != original || rows[0].NetRecv != 70 || rows[1].NetRecv != 20 {
		t.Fatalf("retried rows: %#v", rows)
	}
	old := time.Now().Add(-48*time.Hour).Unix() / 900 * 900
	sql(fmt.Sprintf("UPDATE agent_metrics SET time = %d", old))
	sql("CREATE TRIGGER fail_compact BEFORE DELETE ON agent_metrics BEGIN SELECT RAISE(ABORT,'test failure'); END")
	if err := service.CompactAgentMetrics(); err == nil {
		t.Fatal("expected compact failure")
	}
	var n int64
	if err := db.Model(&model.AgentMetric{}).Where("resolution=900").Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("partially committed compaction: %d %v", n, err)
	}
	sql("DROP TRIGGER fail_compact")
	if err := service.CompactAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	if err := service.CompactAgentMetrics(); err != nil {
		t.Fatal(err)
	}
	rows = nil
	if err := db.Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].NetRecv != 90 {
		t.Fatalf("compacted totals: %#v %v", rows, err)
	}
}

func TestRelayMonthlyBilling(t *testing.T) {
	now := time.Date(2028, 2, 29, 10, 15, 20, 0, time.FixedZone("CST", 28800))
	start, end := trafficPeriod(now, 31)
	if start.Day() != 29 || end.Day() != 31 || end.Month() != 3 {
		t.Fatal(start, end)
	}
	if d := nextMonthlyDue(now, 31, "10:15"); d.Day() != 29 || d.Hour() != 10 {
		t.Fatal(d)
	}
	if d := nextMonthlyDue(now.Add(time.Minute), 31, "10:15"); d.Day() != 31 || d.Month() != 3 {
		t.Fatal(d)
	}
	initProxyClientDB(t)
	a := &AgentService{}
	meta := AgentNodeMeta{MonthlyDueDay: 31, MonthlyDueTime: "10:15", RenewalURL: "https://portal.example/bill", TrafficResetDay: 31, TrafficLimit: 1 << 40}
	en, e := a.CreateWithMeta("monthly-lab", &meta)
	if e != nil {
		t.Fatal(e)
	}
	n, e := a.Get(en.Node.Id)
	if e != nil || n.NextDue == "" || n.RenewalURL != meta.RenewalURL || n.TrafficLimit != meta.TrafficLimit || n.MonthlyDueDay != 31 || n.MonthlyDueTime != "10:15" {
		t.Fatal("monthly metadata read", e)
	}
	meta.MonthlyDueDay = 0
	meta.RenewalURL = ""
	n, e = a.Update(en.Node.Id, AgentUpdate{Name: n.Name, Meta: &meta})
	if e != nil || n.MonthlyDueTime != "" || n.RenewalURL != "" || n.NextDue != "" {
		t.Fatal("clear monthly metadata", e)
	}
}

package service

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func setupHostTune(t *testing.T) *fakeSysctl {
	t.Helper()
	setupQuickAddTest(t)
	fake := useFakeSysctl(t, untunedSysctl())
	previous := hostTuning
	t.Cleanup(func() { hostTuning = previous })
	startHostTuning()
	return fake
}

func confirmTuning(t *testing.T, mode, profile string) HostTuneReport {
	t.Helper()
	req := HostTuneRequest{Mode: mode, Profile: profile, Action: "preview"}
	preview, err := LocalTuning(req)
	if err != nil || preview.Token == "" {
		t.Fatalf("preview %s: %v", mode, err)
	}
	req.Action, req.Token = "apply", preview.Token
	reply, err := LocalTuning(req)
	if err != nil {
		t.Fatalf("apply %s: %v", mode, err)
	}
	return reply
}

func TestHostTuningRecovery(t *testing.T) {
	fake := setupHostTune(t)
	fake.memTotal = 512 << 20
	fake.values["net.ipv4.tcp_available_congestion_control"] = "cubic reno bbr3"
	fake.values["net.ipv4.tcp_rmem"] = "8192 262144 2097152"
	fake.values["net.core.wmem_max"] = "67108864"
	original := maps.Clone(fake.values)
	report := confirmTuning(t, "auto", "adaptive")
	if report.Mode != "auto" || report.NextCheck == 0 || report.Profile != "balanced" || fake.values[sdwanCongestionKey] != "bbr3" || fake.values["net.ipv4.tcp_rmem"] != "8192 262144 8388608" || fake.values["net.core.wmem_max"] != "67108864" || len(fake.modules) > 0 || len(fake.persisted) > 0 {
		t.Fatalf("incorrect automatic policy %+v", report)
	}
	if res := ApplySdwanTuning(); len(res.Applied) > 0 || res.Persisted {
		t.Fatal("overlapping older profile applied")
	}
	settings, err := (&SettingService{}).GetAllSetting()
	if err != nil || (*settings)[hostTuneKey] != "" {
		t.Fatal("dedicated policy leaked")
	}
	fake.values["net.core.rmem_max"] = original["net.core.rmem_max"]
	startHostTuning()
	if fake.values["net.core.rmem_max"] != "8388608" {
		t.Fatal("after restart")
	}
	fake.values["net.core.rmem_max"] = original["net.core.rmem_max"]
	checkHostTuningLocked(time.Now().Add(10 * time.Minute))
	if fake.values["net.core.rmem_max"] != original["net.core.rmem_max"] {
		t.Fatal("ran too early")
	}
	checkHostTuningLocked(time.Now().Add(16 * time.Minute))
	if fake.values["net.core.rmem_max"] != "8388608" {
		t.Fatal("drift not corrected")
	}
	fake.values["net.ipv4.tcp_wmem"] = "4096 131072 67108864"
	original["net.ipv4.tcp_wmem"] = fake.values["net.ipv4.tcp_wmem"]
	if confirmTuning(t, "pause", "").Mode != "once" {
		t.Fatal("pause")
	}
	fake.values[sdwanCongestionKey] = "cubic"
	startHostTuning()
	if fake.values[sdwanCongestionKey] != "cubic" {
		t.Fatal("paused policy reapplied")
	}
	if confirmTuning(t, "resume", "").Mode != "auto" || fake.values[sdwanCongestionKey] != "bbr3" {
		t.Fatal("did not resume maintenance")
	}
	if confirmTuning(t, "restore", "").Mode != "off" || !maps.Equal(original, fake.values) {
		t.Fatal("restore overwrote user changes")
	}
	startHostTuning()
	if !maps.Equal(original, fake.values) || len(hostTuning.saved.Changes) > 0 {
		t.Fatal("restore was not durable")
	}
}

func TestHostTuningValidationAndRollback(t *testing.T) {
	fake := setupHostTune(t)
	req := HostTuneRequest{Action: "preview", Mode: "once", Profile: "tcp"}
	original := maps.Clone(fake.values)
	preview, err := LocalTuning(req)
	if err != nil || !maps.Equal(original, fake.values) {
		t.Fatal("preview changed kernel", err)
	}
	req.Action = "apply"
	if _, err = LocalTuning(req); err == nil {
		t.Fatal("no preview token")
	}
	req.Token = preview.Token
	fake.values["net.ipv4.tcp_rmem"] = "4096 131072 430000"
	if _, err = LocalTuning(req); err == nil {
		t.Fatal("applied stale plan")
	}
	fake.values = maps.Clone(original)
	hostTuning.expires = time.Now().Add(-time.Minute)
	if _, err = LocalTuning(req); err == nil {
		t.Fatal("expired preview")
	}
	req.Action = "preview"
	preview, _ = LocalTuning(req)
	req.Action, req.Token = "apply", preview.Token
	fake.failing["net.ipv4.tcp_wmem"] = true
	if _, err = LocalTuning(req); err == nil || !maps.Equal(original, fake.values) || len(hostTuning.saved.Changes) > 0 {
		t.Fatal("write error was not rolled back")
	}
	if _, err = LocalTuning(req); err == nil {
		t.Fatal("reused failed plan")
	}
	if validTunePolicy(tunePolicy{Profile: "tcp", Changes: []tuneRow{{Key: "../arbitrary", Current: "0", Target: "1"}}}) {
		t.Fatal("unrecognized key")
	}
	if !validAgentRPCMethod(agent.RPCMethodHostTuning) || !agentRPCMutatesConfig(agent.RPCMethodHostTuning) || agentRPCMonitoring(agent.RPCMethodHostTuning) {
		t.Fatal("tuning RPC access")
	}
	if err := database.GetDB().Create(&model.Inbound{Type: "tuic", Tag: "quic", Options: []byte(`{"listen_port":1443}`)}).Error; err != nil {
		t.Fatal(err)
	}
	report := confirmTuning(t, "once", "adaptive")
	if report.Profile != "quic" || report.TCP != 0 || report.UDP != 1 || len(report.Rows) != 2 {
		t.Fatal(report)
	}
	confirmTuning(t, "restore", "")
	fake.available = false
	if _, err := LocalTuning(HostTuneRequest{Action: "preview", Profile: "tcp", Mode: "auto"}); err == nil {
		t.Fatal("unsupported kernel")
	}
	if _, err := (&AgentService{}).dispatchRPCContext(context.Background(), 0, agent.RPCMethodHostTuning, req, "test", false); err == nil {
		t.Fatal("RPC without a connected managed panel")
	}
}
func TestBBRProfile(t *testing.T) {
	f := setupHostTune(t)
	req := HostTuneRequest{Action: "preview", Profile: "bbr", Mode: "once"}
	plan, err := LocalTuning(req)
	if err != nil || !plan.BBRModule || plan.Expires <= time.Now().Unix() || len(plan.Rows) != 2 || len(f.modules) > 0 || f.values[sdwanCongestionKey] != "cubic" {
		t.Fatal("unsafe preview", err)
	}
	f.failing[sdwanQdiscKey] = true
	req.Action, req.Token = "apply", plan.Token
	if _, err = LocalTuning(req); err == nil || f.values[sdwanCongestionKey] != "cubic" || len(hostTuning.saved.Changes) != 0 {
		t.Fatal("failed fq must roll back BBR")
	}
	delete(f.failing, sdwanQdiscKey)
	after := confirmTuning(t, "once", "bbr")
	if after.Congestion != "bbr" || after.Qdisc != "fq" || len(after.Rows) != 2 || f.values["net.ipv4.tcp_mtu_probing"] != "0" {
		t.Fatal(after)
	}
	f.values[sdwanQdiscKey] = "cake"
	after = confirmTuning(t, "restore", "")
	if after.Congestion != "cubic" || after.Qdisc != "cake" {
		t.Fatal("external qdisc should survive restore")
	}
	f.bbrModule = false
	f.values[algorithmsKey] = "reno cubic"
	f.values[sdwanQdiscKey] = "pfifo_fast"
	plan, err = LocalTuning(HostTuneRequest{Action: "status", Profile: "bbr"})
	if err != nil || plan.BBRModule || plan.Rows[0].Status != "no_bbr" || plan.Rows[1].Status != "keep" {
		t.Fatal(plan)
	}
	f.values[sdwanCongestionKey] = "custom"
	f.values[algorithmsKey] = "cubic bbr custom"
	plan, err = LocalTuning(HostTuneRequest{Action: "status", Profile: "bbr"})
	if err != nil || plan.Rows[0].Status != "keep" || plan.Rows[1].Status != "keep" {
		t.Fatal(plan)
	}
}

func TestTuningGrantScope(t *testing.T) {
	setupHostTune(t)
	var s SettingService
	if _, err := s.DesktopTuningAccess("issue", 0); err == nil {
		t.Fatal("issued without monitoring key")
	}
	key, _, err := s.RotateMonitorKey()
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.DesktopTuningAccess("issue", 4)
	if err != nil || !s.CanTuneFromDesktop(4, g.Code) || s.CanTuneFromDesktop(4, key) || s.CanTuneFromDesktop(0, g.Code) {
		t.Fatal("wrong scope", err)
	}
	if status, _ := s.DesktopTuningAccess("status", 4); status.Code != "" || status.ExpiresAt == 0 {
		t.Fatal("status leaked or lost grant")
	}
	if _, _, err := s.RotateMonitorKey(); err != nil || s.CanTuneFromDesktop(4, g.Code) {
		t.Fatal("rotation did not revoke access")
	}
	g, _ = s.DesktopTuningAccess("issue", 4)
	desktopTuning.Lock()
	desktopTuning.until = time.Now().Add(-time.Second)
	desktopTuning.Unlock()
	if s.CanTuneFromDesktop(4, g.Code) {
		t.Fatal("expired grant accepted")
	}
	g, _ = s.DesktopTuningAccess("issue", 0)
	_, _ = s.DesktopTuningAccess("revoke", 0)
	if s.CanTuneFromDesktop(0, g.Code) {
		t.Fatal("revoked grant accepted")
	}
	if err := s.setString(controllerModeKey, ControllerProfileMonitor); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DesktopTuningAccess("issue", 0); err == nil {
		t.Fatal("monitor-only grant")
	}
	if _, err = LocalTuning(HostTuneRequest{Action: "preview", Profile: "bbr", Mode: "once"}); err == nil {
		t.Fatal("monitor-only preview from control socket")
	}
}
func TestManualTuningSharesSnapshot(t *testing.T) {
	f := setupHostTune(t)
	if _, err := SetManualCongestion("bogus", "fq"); err == nil || len(f.modules) > 0 {
		t.Fatal("unexpected module load")
	}
	if _, err := SetManualCongestion("bbr", "cake"); err != nil {
		t.Fatal(err)
	}
	startHostTuning()
	if hostTuning.saved.Profile != "manual" || f.values[sdwanQdiscKey] != "cake" {
		t.Fatal("missing manual snapshot")
	}
	if _, err := SetManualCongestion("cubic", "fq"); err == nil {
		t.Fatal("manual changes overlapped snapshot")
	}
	if p := confirmTuning(t, "restore", ""); p.Congestion != "cubic" || p.Qdisc != "pfifo_fast" {
		t.Fatal(p)
	}
}
func TestHostTuningExternalChangeDuringLoad(t *testing.T) {
	f := setupHostTune(t)
	f.onLoad = func(module string) {
		if module == "sch_fq" {
			f.values[sdwanQdiscKey] = "cake"
		}
	}
	r := HostTuneRequest{Action: "preview", Profile: "bbr", Mode: "once"}
	plan, err := LocalTuning(r)
	if err != nil || plan.Token == "" {
		t.Fatal(err)
	}
	r.Action, r.Token = "apply", plan.Token
	if _, err = LocalTuning(r); err == nil || f.values[sdwanQdiscKey] != "cake" || f.values[sdwanCongestionKey] != "cubic" {
		t.Fatal("changed a third-party queue or left a partial TCP change")
	}
	after := confirmTuning(t, "restore", "bbr")
	if after.Mode != "off" || after.Profile != "bbr" || len(after.Rows) != 2 || f.values[sdwanQdiscKey] != "cake" {
		t.Fatal("restore lost the selected profile or changed custom settings")
	}
}
func TestHostTuningInvalidSnapshotIsPreserved(t *testing.T) {
	f := setupHostTune(t)
	initial := maps.Clone(f.values)
	s := &SettingService{}
	if err := s.saveSetting(hostTuneKey, "{"); err != nil {
		t.Fatal(err)
	}
	startHostTuning()
	state, err := LocalTuning(HostTuneRequest{Action: "status"})
	if err != nil || state.Supported || state.Reason != "invalid_snapshot" {
		t.Fatal(state, err)
	}
	if _, err = LocalTuning(HostTuneRequest{Action: "preview", Mode: "once", Profile: "bbr"}); err == nil {
		t.Fatal("preview could overwrite unreadable snapshot")
	}
	if _, err = SetManualCongestion("bbr", ""); err == nil || len(ApplySdwanTuning().Failed) == 0 {
		t.Fatal("legacy setter bypassed invalid snapshot")
	}
	value, e := s.getSetting(hostTuneKey)
	if e != nil || value.Value != "{" || !maps.Equal(f.values, initial) {
		t.Fatal("modified damaged snapshot")
	}
}

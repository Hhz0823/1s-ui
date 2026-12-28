package service

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

const hostTuneKey = "networkTuning.v1"
const tuneInterval = 15 * time.Minute
const algorithmsKey = "net.ipv4.tcp_available_congestion_control"

type HostTuneRequest struct {
	Action  string `json:"action"`
	Profile string `json:"profile,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Token   string `json:"token,omitempty"`
}
type tuneRow struct {
	Key     string `json:"key"`
	Current string `json:"current"`
	Target  string `json:"target"`
	Status  string `json:"status"`
}
type tunePolicy struct {
	Profile string    `json:"profile"`
	Auto    bool      `json:"auto"`
	Changes []tuneRow `json:"changes"`
}
type HostTuneReport struct {
	Supported  bool      `json:"supported"`
	Congestion string    `json:"congestion,omitempty"`
	Qdisc      string    `json:"qdisc,omitempty"`
	Algorithms []string  `json:"algorithms,omitempty"`
	BBRModule  bool      `json:"bbr_module,omitempty"`
	Expires    int64     `json:"expires,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Memory     uint64    `json:"memory"`
	TCP        int       `json:"tcp"`
	UDP        int       `json:"udp"`
	Mode       string    `json:"mode"`
	Profile    string    `json:"profile"`
	Rows       []tuneRow `json:"rows"`
	Token      string    `json:"token,omitempty"`
	LastCheck  int64     `json:"last_check,omitempty"`
	NextCheck  int64     `json:"next_check,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
}

// Guarded by sdwanTuningMu, also used by legacy one-click tuning.
var hostTuning struct {
	saved      tunePolicy
	invalid    bool
	preview    HostTuneReport
	action     string
	expires    time.Time
	last, next time.Time
	failure    string
}

// Never accept a sysctl key or value from the browser. Preserve the first
// two TCP buffer values, administrator increases and custom congestion control.
func tuneTarget(key, current, ceiling string, available []string) string {
	switch key {
	case sdwanCongestionKey:
		if current == "cubic" || current == "reno" {
			for _, name := range []string{"bbr", "bbr3", "bbr2", "bbr2plus", "bbrplus"} {
				if slices.Contains(available, name) {
					return name
				}
			}
		}
	case sdwanQdiscKey:
		if current == "pfifo_fast" || current == "fq_codel" {
			return "fq"
		}
	case "net.ipv4.tcp_mtu_probing":
		if current == "0" {
			return "1"
		}
	case "net.core.rmem_max", "net.core.wmem_max", "net.ipv4.tcp_rmem", "net.ipv4.tcp_wmem":
		fields := strings.Fields(current)
		want := 1
		if strings.HasPrefix(key, "net.ipv4.") {
			want = 3
		}
		if len(fields) != want {
			return ""
		}
		for _, value := range fields {
			if _, err := strconv.ParseUint(value, 10, 31); err != nil {
				return ""
			}
		}
		if lastField(current) < lastField(ceiling) {
			fields[want-1] = ceiling
			return strings.Join(fields, " ")
		}
	}
	return ""
}

func tuneKeyForProfile(key, profile string) bool {
	switch profile {
	case "bbr", "manual":
		return key == sdwanCongestionKey || key == sdwanQdiscKey
	case "tcp":
		return strings.HasPrefix(key, "net.ipv4.")
	case "quic":
		return key == "net.core.rmem_max" || key == "net.core.wmem_max"
	default:
		return profile == "balanced" && key != sdwanQdiscKey
	}
}

func validTunePolicy(p tunePolicy) bool {
	if len(p.Changes) == 0 {
		return !p.Auto
	}
	if !slices.Contains([]string{"balanced", "tcp", "quic", "bbr", "manual"}, p.Profile) {
		return false
	}
	seen := map[string]bool{}
	for _, r := range p.Changes {
		if !tuneKeyForProfile(r.Key, p.Profile) || seen[r.Key] || r.Target == "" || r.Current == r.Target {
			return false
		}
		seen[r.Key] = true
		if p.Profile == "manual" {
			if !manualValue(r.Key, r.Target, false) || !manualValue(r.Key, r.Current, true) {
				return false
			}
			continue
		}
		ok := false
		for _, limit := range []string{"8388608", "16777216"} {
			if tuneTarget(r.Key, r.Current, limit, []string{r.Target}) == r.Target && (r.Key != sdwanCongestionKey || slices.Contains(sdwanBBRVariants, r.Target)) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func hostTunePlan(b sysctlBackend, profile, action string) (HostTuneReport, error) {
	h := &hostTuning
	report := HostTuneReport{Mode: "off", Rows: []tuneRow{}, LastError: h.failure}
	if !h.last.IsZero() {
		report.LastCheck = h.last.Unix()
	}
	if len(h.saved.Changes) > 0 {
		profile = h.saved.Profile
		report.Mode = "once"
		if h.saved.Auto {
			report.Mode = "auto"
			report.NextCheck = h.next.Unix()
		}
	}
	report.Supported, report.Reason = b.Available()
	if h.invalid {
		report.Supported, report.Reason = false, "invalid_snapshot"
	}
	report.Memory = b.MemTotal()
	// Still report readable values to an unprivileged installation.
	report.Congestion, _ = b.Read(sdwanCongestionKey)
	report.Qdisc, _ = b.Read(sdwanQdiscKey)
	available, _ := b.Read(algorithmsKey)
	report.Algorithms = strings.Fields(available)
	if report.Supported && (report.Congestion == "cubic" || report.Congestion == "reno") && tuneTarget(sdwanCongestionKey, report.Congestion, "", report.Algorithms) == "" {
		report.BBRModule = b.ModuleAvailable("tcp_bbr")
	}
	var nodes []model.Inbound
	if err := database.GetDB().Select("type", "core_type", "options").Find(&nodes).Error; err != nil {
		return report, err
	}
	for i := range nodes {
		_, port := inboundListenPort(nodes[i].Options)
		if port == 0 {
			continue
		}
		tcp, udp := listenNetworks(&nodes[i])
		if tcp {
			report.TCP++
		}
		if udp {
			report.UDP++
		}
	}
	if profile == "" || profile == "adaptive" {
		switch {
		case report.TCP > 0 && report.UDP == 0:
			profile = "tcp"
		case report.UDP > 0 && report.TCP == 0:
			profile = "quic"
		default:
			profile = "balanced"
		}
	}
	if report.Mode == "off" && !slices.Contains([]string{"balanced", "tcp", "quic", "bbr"}, profile) {
		return report, errors.New("unknown tuning profile")
	}
	report.Profile = profile
	if !report.Supported {
		return report, nil
	}
	if report.Mode != "off" {
		for _, saved := range h.saved.Changes {
			current, err := b.Read(saved.Key)
			row := tuneRow{Key: saved.Key, Current: current, Target: saved.Target, Status: "keep"}
			if action == "restore" {
				row.Target = saved.Current
			}
			switch {
			case err != nil:
				row.Status = "unavailable"
			case current != saved.Current && current != saved.Target:
				row.Status = "external"
				row.Target = current
			case action != "pause" && current != row.Target:
				row.Status = "change"
			}
			report.Rows = append(report.Rows, row)
		}
		return report, nil
	}
	choices := report.Algorithms
	if report.BBRModule {
		choices = append(slices.Clone(choices), "bbr")
	}
	canUseBBR := slices.Contains(sdwanBBRVariants, report.Congestion) || tuneTarget(sdwanCongestionKey, report.Congestion, "", choices) != ""
	limit := sdwanBufferSize(report.Memory)
	for _, key := range []string{"net.core.rmem_max", "net.core.wmem_max", "net.ipv4.tcp_rmem", "net.ipv4.tcp_wmem", "net.ipv4.tcp_mtu_probing", sdwanCongestionKey, sdwanQdiscKey} {
		if !tuneKeyForProfile(key, profile) {
			continue
		}
		value, err := b.Read(key)
		row := tuneRow{Key: key, Current: value, Status: "keep", Target: value}
		if err != nil {
			row.Status = "unavailable"
		} else if target := tuneTarget(key, value, limit, choices); target != "" && (key != sdwanQdiscKey || canUseBBR && b.ModuleAvailable("sch_fq")) {
			row.Target = target
			row.Status = "change"
		} else if key == sdwanCongestionKey && (value == "cubic" || value == "reno") {
			row.Status = "no_bbr"
		}
		report.Rows = append(report.Rows, row)
	}
	return report, nil
}

// Re-read before and after each write. Roll back only a value we still own.
func writeTuneRows(b sysctlBackend, rows []tuneRow) error {
	var written []tuneRow
	failed := func(cause error) error {
		for i := len(written) - 1; i >= 0; i-- {
			r := written[i]
			if now, err := b.Read(r.Key); err == nil && now == r.Current {
				continue
			} else if err == nil && now == r.Target && b.Write(r.Key, r.Current) == nil {
				if after, err := b.Read(r.Key); err == nil && after == r.Current {
					continue
				}
			}
			cause = errors.Join(cause, fmt.Errorf("verify rollback of %s", r.Key))
		}
		return cause
	}
	for _, r := range rows {
		if r.Status != "change" {
			continue
		}
		value, err := b.Read(r.Key)
		if err != nil || value != r.Current {
			return failed(fmt.Errorf("%s changed after preview", r.Key))
		}
		// A read-only preview never loads a module. Verify the algorithm
		// actually registered before changing any TCP defaults.
		if r.Key == sdwanCongestionKey {
			if available, _ := b.Read(algorithmsKey); !slices.Contains(strings.Fields(available), r.Target) {
				if !manualValue(r.Key, r.Target, true) {
					return failed(errors.New("unsupported TCP algorithm"))
				}
				b.LoadModule("tcp_" + r.Target)
				if available, _ = b.Read(algorithmsKey); !slices.Contains(strings.Fields(available), r.Target) {
					return failed(errors.New("TCP algorithm is unavailable on this kernel"))
				}
			}
		}
		if r.Key == sdwanQdiscKey && (r.Target == "fq" || r.Target == "cake") {
			b.LoadModule("sch_" + r.Target)
		}
		// Module loading can take seconds. Do not replace a value changed
		// by another administrator while modprobe was running.
		if r.Key == sdwanCongestionKey || r.Key == sdwanQdiscKey {
			if latest, e := b.Read(r.Key); e != nil || latest != r.Current {
				return failed(fmt.Errorf("%s changed while preparing kernel modules", r.Key))
			}
		}
		if err = b.Write(r.Key, r.Target); err != nil {
			return failed(fmt.Errorf("write %s: %w", r.Key, err))
		}
		written = append(written, r)
		if value, err = b.Read(r.Key); err != nil || value != r.Target {
			return failed(fmt.Errorf("cannot verify %s", r.Key))
		}
	}
	return nil
}

func saveTunePolicy(p tunePolicy) error {
	if !validTunePolicy(p) {
		return errors.New("invalid host tuning snapshot")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = (&SettingService{}).saveSetting(hostTuneKey, string(data)); err != nil {
		return err
	}
	hostTuning.saved = p
	return nil
}

func requireHostWrite() error {
	mode, err := (&SettingService{}).GetControllerModeStatus()
	if err != nil {
		return err
	}
	if mode.MonitorOnly {
		return errors.New("monitor-only profile cannot change host tuning")
	}
	return nil
}

func LocalTuning(r HostTuneRequest) (HostTuneReport, error) {
	sdwanTuningMu.Lock()
	defer sdwanTuningMu.Unlock()
	h, b := &hostTuning, sdwanSysctl
	now := time.Now()
	plan, err := hostTunePlan(b, r.Profile, r.Mode)
	if err != nil || r.Action == "status" {
		return plan, err
	}
	if err = requireHostWrite(); err != nil {
		return plan, err
	}
	if !plan.Supported && r.Mode != "pause" {
		return plan, errors.New("host tuning unavailable")
	}
	switch r.Mode {
	case "once", "auto":
		if plan.Mode != "off" {
			return plan, errors.New("restore the existing tuning profile first")
		}
	case "resume":
		if plan.Mode != "once" {
			return plan, errors.New("no paused tuning profile")
		}
	case "pause":
		if plan.Mode != "auto" {
			return plan, errors.New("automatic tuning is not active")
		}
	case "restore":
		if plan.Mode == "off" {
			return plan, errors.New("no snapshot to restore")
		}
		for _, row := range plan.Rows {
			if row.Status == "unavailable" {
				return plan, errors.New("cannot read all saved parameters")
			}
		}
	default:
		return plan, errors.New("invalid tuning mode")
	}
	if r.Action == "preview" {
		plan.Token = rand.Text()
		plan.Expires = now.Add(5 * time.Minute).Unix()
		h.preview, h.action, h.expires = plan, r.Mode, time.Unix(plan.Expires, 0)
		return plan, nil
	}
	if r.Action != "apply" || r.Token == "" || r.Token != h.preview.Token || r.Mode != h.action || !now.Before(h.expires) || h.preview.BBRModule != plan.BBRModule || h.preview.Profile != plan.Profile || h.preview.Mode != plan.Mode || !slices.Equal(h.preview.Rows, plan.Rows) {
		return plan, errors.New("tuning preview expired or settings changed; preview again")
	}
	h.preview = HostTuneReport{}
	if r.Mode == "resume" {
		p := h.saved
		p.Auto = true
		if err = saveTunePolicy(p); err != nil {
			return plan, err
		}
		if err = writeTuneRows(b, plan.Rows); err != nil {
			p.Auto = false
			err = errors.Join(err, saveTunePolicy(p))
		}
	} else if r.Mode == "pause" || r.Mode == "restore" {
		// Persist the stop first, so a restart cannot reapply a partial restore.
		paused := h.saved
		paused.Auto = false
		if err = saveTunePolicy(paused); err != nil {
			return plan, err
		}
		if r.Mode == "restore" {
			if err = writeTuneRows(b, plan.Rows); err == nil {
				err = saveTunePolicy(tunePolicy{})
			}
		}
	} else {
		err = applyTuneSnapshot(b, plan, r.Mode == "auto")
	}
	h.last, h.next, h.failure = now, now.Add(tuneInterval), ""
	if err != nil {
		h.failure = err.Error()
		return plan, err
	}
	// Restore removes the snapshot. Keep the selected preview profile
	// in sync with the next set of recommendations.
	profile := r.Profile
	if !slices.Contains([]string{"tcp", "quic", "balanced", "bbr"}, profile) {
		profile = "adaptive"
	}
	return hostTunePlan(b, profile, "")
}

// Caller holds sdwanTuningMu. Both the advanced form and recommended
// profiles use the same durable snapshot, write verification and rollback.
func applyTuneSnapshot(b sysctlBackend, plan HostTuneReport, auto bool) error {
	p := tunePolicy{Profile: plan.Profile}
	var err error
	for _, row := range plan.Rows {
		if row.Status == "change" {
			p.Changes = append(p.Changes, row)
		}
	}
	if len(p.Changes) == 0 {
		return errors.New("no kernel settings require adjustment")
	}
	// Before touching procfs, durably store a paused recovery snapshot.
	if err = saveTunePolicy(p); err != nil {
		return err
	}
	err = writeTuneRows(b, p.Changes)
	if err != nil {
		reverted := true
		for _, row := range p.Changes {
			if v, e := b.Read(row.Key); e != nil || v != row.Current {
				reverted = false
			}
		}
		if reverted {
			err = errors.Join(err, saveTunePolicy(tunePolicy{}))
		}
	} else if auto {
		p.Auto = true
		err = saveTunePolicy(p)
		if err != nil {
			restore, readErr := hostTunePlan(b, "", "restore")
			err = errors.Join(err, readErr, writeTuneRows(b, restore.Rows))
		}
	}
	return err
}

func manualValue(key, value string, original bool) bool {
	switch key {
	case sdwanCongestionKey:
		return value == "cubic" || slices.Contains(sdwanBBRVariants, value) || original && value == "reno"
	case sdwanQdiscKey:
		return value == "fq" || value == "cake" || original && slices.Contains([]string{"fq_codel", "pfifo_fast", "fq_pie", "mq", "noqueue", "pfifo"}, value)
	}
	return false
}

// SetManualCongestion preserves the legacy form's deliberately small allow-list.
func SetManualCongestion(algo, qdisc string) ([]string, error) {
	sdwanTuningMu.Lock()
	defer sdwanTuningMu.Unlock()
	if err := requireHostWrite(); err != nil {
		return nil, err
	}
	if hostTuning.invalid {
		return nil, errors.New("invalid host tuning snapshot")
	}
	if len(hostTuning.saved.Changes) != 0 {
		return nil, errors.New("restore the existing tuning profile first")
	}
	b := sdwanSysctl
	if ok, why := b.Available(); !ok {
		return nil, errors.New(why)
	}
	plan := HostTuneReport{Profile: "manual"}
	var result []string
	for _, v := range []sysctlSetting{{sdwanCongestionKey, algo}, {sdwanQdiscKey, qdisc}} {
		if v.Value == "" {
			continue
		}
		current, err := b.Read(v.Key)
		if err != nil || !manualValue(v.Key, current, true) || !manualValue(v.Key, v.Value, false) {
			return nil, fmt.Errorf("unsupported setting for %s", v.Key)
		}
		result = append(result, v.Key+" = "+v.Value)
		if current != v.Value {
			plan.Rows = append(plan.Rows, tuneRow{Key: v.Key, Current: current, Target: v.Value, Status: "change"})
		}
	}
	if len(result) == 0 {
		return nil, errors.New("no congestion settings specified")
	}
	if len(plan.Rows) == 0 {
		return result, nil
	}
	hostTuning.preview = HostTuneReport{}
	if err := applyTuneSnapshot(b, plan, false); err != nil {
		return nil, err
	}
	hostTuning.last, hostTuning.failure = time.Now(), ""
	return result, nil
}

func startHostTuning() {
	sdwanTuningMu.Lock()
	defer sdwanTuningMu.Unlock()
	h := &hostTuning
	h.saved = tunePolicy{}
	h.invalid = false
	h.preview = HostTuneReport{}
	h.last, h.next, h.failure = time.Time{}, time.Time{}, ""
	var p tunePolicy
	if err := readNetworkSetting(hostTuneKey, &p); err != nil || !validTunePolicy(p) {
		h.invalid = true
		h.failure = "invalid host tuning snapshot"
		return
	}
	h.saved = p
	checkHostTuningLocked(time.Now())
}

func checkHostTuningLocked(now time.Time) {
	h := &hostTuning
	if !h.saved.Auto || now.Before(h.next) {
		return
	}
	h.last, h.next, h.failure = now, now.Add(tuneInterval), ""
	if err := requireHostWrite(); err != nil {
		h.failure = err.Error()
		return
	}
	plan, err := hostTunePlan(sdwanSysctl, "", "")
	if err == nil && !plan.Supported {
		err = errors.New(plan.Reason)
	}
	if err == nil {
		err = writeTuneRows(sdwanSysctl, plan.Rows)
	}
	if err != nil {
		h.failure = err.Error()
	}
}

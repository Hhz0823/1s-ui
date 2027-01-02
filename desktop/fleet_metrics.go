package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/service"
)

// A missing sample is different from a measured zero. In particular a
// machine which only answers ICMP has no resource or throughput readings.
type desktopMinute struct {
	Host      string   `gorm:"primaryKey" json:"-"`
	Time      int64    `gorm:"primaryKey;autoIncrement:false;index" json:"time"`
	ID        uint32   `gorm:"-" json:"id"`
	CPU       *float64 `json:"cpu"`
	Mem       *float64 `json:"mem"`
	Disk      *float64 `json:"disk"`
	Swap      *float64 `json:"swap"`
	Load      *float64 `json:"load"`
	Processes *float64 `json:"processes"`
	TCP       *float64 `json:"tcp"`
	UDP       *float64 `json:"udp"`
	Down      *float64 `json:"down"`
	Up        *float64 `json:"up"`
	Recv      *uint64  `json:"recv"`
	Sent      *uint64  `json:"sent"`
	Ping      *float64 `json:"ping"`
	Loss      *float64 `json:"loss"`
}

type resourceCounter struct {
	seen    int64
	uptime  uint64
	network agent.NetworkUsage
	ssh     bool
	source  string
}
type metricStore struct {
	mu      sync.Mutex
	prior   map[string]resourceCounter
	cleaned int64
	issue   string
}

type DesktopHistory struct {
	Points  []desktopMinute                     `json:"points"`
	Traffic map[uint32]service.AgentTrafficView `json:"traffic"`
}

// Billing and secondary IP edits preserve history. A recycled ID, changed
// provider account or new primary IP cannot inherit another machine's data.
func (s LocalServer) historyKey() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%s", s.ID, s.Provider, s.ServiceID, s.IP))))[:32]
}
func measurement(v float64) *float64 { return &v }
func utilization(v agent.ResourceUsage) *float64 {
	if v.Total == 0 {
		return nil
	}
	return measurement(100 * float64(v.Used) / float64(v.Total))
}

func (h *metricStore) collect(s LocalServer, now int64, points []ProbePoint, ssh SSHStatus, received AgentSample) (desktopMinute, bool) {
	m := desktopMinute{Host: s.historyKey(), Time: now / 60 * 60}
	var total float64
	var n, lost int
	for _, p := range points {
		if p.At <= now-60 || p.At > now {
			continue
		}
		switch p.Status {
		case "reply":
			n++
			total += p.MS
		case "timeout":
			lost++
		}
	}
	if n > 0 {
		m.Ping = measurement(total / float64(n))
	}
	if n+lost > 0 {
		m.Loss = measurement(100 * float64(lost) / float64(n+lost))
	}
	viaSSH := ssh.Fingerprint != "" && !ssh.Paused && ssh.Error == "" && ssh.Sample.Seen > 0 && now-ssh.Sample.Seen <= 75
	sample := received
	source := received.source
	if viaSSH {
		sample = ssh.Sample
		source = fmt.Sprintf("ssh:%d:%s:%d:%s", ssh.session, ssh.Fingerprint, ssh.Port, ssh.User)
	}
	prev := h.prior[m.Host]
	if sample.Seen <= prev.seen || sample.Seen > now || !viaSSH && now-sample.Seen > 45 {
		return m, m.Loss != nil
	}
	reading := sample.Reading
	m.CPU = measurement(reading.CPU)
	m.Mem = utilization(reading.Memory)
	m.Disk = utilization(reading.Disk)
	m.Up = measurement(float64(reading.Rate.Sent))
	m.Down = measurement(float64(reading.Rate.Recv))
	if sys := sample.System; sys != nil {
		m.Swap = utilization(sys.Swap)
		m.Load = measurement(sys.Load.Load1)
		m.TCP = measurement(float64(sys.TCP))
		m.UDP = measurement(float64(sys.UDP))
		m.Processes = measurement(float64(sys.Processes))
	}
	// No inferred traffic across a gap, restart, reset or change of source/session.
	if prev.seen > 0 && prev.ssh == viaSSH && prev.source == source && sample.Seen-prev.seen <= 120 && reading.Uptime >= prev.uptime &&
		reading.Network.Sent >= prev.network.Sent && reading.Network.Recv >= prev.network.Recv {
		sent, recv := reading.Network.Sent-prev.network.Sent, reading.Network.Recv-prev.network.Recv
		if sent < 1<<63 && recv < 1<<63 {
			m.Sent = &sent
			m.Recv = &recv
		}
	}
	h.prior[m.Host] = resourceCounter{sample.Seen, reading.Uptime, reading.Network, viaSSH, source}
	return m, true
}

// Run on the existing desktop minute tick, including while the window is
// hidden. Use completed local observations only; never trigger probes here.
func (d *Desk) recordMinute(now time.Time) error {
	h := &d.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.prior == nil {
		return nil
	}
	rows, err := d.LocalServers()
	if err != nil {
		return err
	}
	f, err := d.Fleet("status", "")
	if err != nil {
		return err
	}
	byID := make(map[uint32]FleetProbe, len(f.Rows))
	for _, p := range f.Rows {
		byID[p.ID] = p
	}
	batch := make([]desktopMinute, 0, len(rows))
	for _, s := range rows {
		var points []ProbePoint
		if p := byID[s.ID]; f.Enabled && f.Targets[s.ID] == s.IP && p.IP == s.IP {
			points = p.Samples
		}
		var sshStatus SSHStatus
		if st, ok := f.SSH[s.ID]; ok && st.profile.matches(s) {
			sshStatus = st
		}
		var agentSample AgentSample
		if f.Receiver.Active {
			if g, ok := f.Receiver.grants[s.ID]; ok && g.matches(s) {
				agentSample = f.Receiver.Agents[s.ID]
				agentSample.source = fmt.Sprintf("agent:%s:%x", g.Peer, g.Hash)
			}
		}
		if m, ok := h.collect(s, now.Unix(), points, sshStatus, agentSample); ok {
			batch = append(batch, m)
		}
	}
	db := database.GetDB()
	if len(batch) > 0 {
		if err = db.CreateInBatches(&batch, 40).Error; err != nil {
			return err
		}
	}
	if now.Unix()/3600 == h.cleaned {
		return nil
	}
	raw, err := db.DB()
	if err != nil {
		return err
	}
	tx, err := raw.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cutoff := now.Add(-24*time.Hour).Unix() / 900 * 900
	if _, err = tx.Exec("DELETE FROM desktop_minutes WHERE time < ?", now.Add(-31*24*time.Hour).Unix()); err != nil {
		return err
	}
	// Resume at the start of the previous cleanup hour minus one day. A
	// fresh process scans the full retention window once.
	since := max(int64(0), (h.cleaned-24)*3600)
	if _, err = tx.Exec(`INSERT OR REPLACE INTO desktop_minutes
  (host,time,cpu,mem,disk,swap,load,processes,tcp,udp,down,up,recv,sent,ping,loss)
  SELECT host,time/900*900,avg(cpu),avg(mem),avg(disk),avg(swap),avg(load),avg(processes),avg(tcp),avg(udp),avg(down),avg(up),sum(recv),sum(sent),avg(ping),avg(loss)
  FROM desktop_minutes WHERE time>=? AND time<? GROUP BY host,time/900 HAVING count(*)>1 OR min(time)%900!=0`, since, cutoff); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM desktop_minutes WHERE time>=? AND time<? AND time%900!=0", since, cutoff); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		h.cleaned = now.Unix() / 3600
	}
	return err
}

func validHistoryRange(seconds int64) bool {
	return seconds == 3600 || seconds == 21600 || seconds == 86400 || seconds == 604800 || seconds == 2592000
}

// Desktop history is always local. id=0 is the one-hour fleet overview.
func (d *Desk) FleetMetrics(id uint32, seconds int64) (DesktopHistory, error) {
	var result DesktopHistory
	if (id == 0 && seconds != 3600) || !validHistoryRange(seconds) {
		return result, errors.New("无效的监控时间范围")
	}
	d.history.mu.Lock()
	defer d.history.mu.Unlock()
	if d.history.issue != "" {
		return result, errors.New(d.history.issue)
	}
	if d.history.prior == nil {
		return result, errors.New("本机历史记录暂不可用")
	}
	servers, err := d.LocalServers()
	if err != nil {
		return result, err
	}
	now := time.Now()
	lookup := map[string]uint32{}
	groups := map[int][]string{}
	for _, s := range servers {
		if id != 0 && s.ID != id {
			continue
		}
		key := s.historyKey()
		lookup[key] = s.ID
		groups[s.ResetDay] = append(groups[s.ResetDay], key)
	}
	if len(lookup) == 0 {
		return result, nil
	}
	db := database.GetDB()
	since := now.Unix() - seconds
	if id == 0 {
		err = db.Where("time>=? AND time<=?", since, now.Unix()).Order("time").Find(&result.Points).Error
	} else {
		step := max(int64(60), ((seconds+21599)/21600)*60)
		for key := range lookup {
			err = db.Raw(`SELECT host,time/?*? AS time,avg(cpu) AS cpu,avg(mem) AS mem,avg(disk) AS disk,avg(swap) AS swap,
    avg(load) AS load,avg(processes) AS processes,avg(tcp) AS tcp,avg(udp) AS udp,avg(down) AS down,avg(up) AS up,
    sum(recv) AS recv,sum(sent) AS sent,avg(ping) AS ping,avg(loss) AS loss
    FROM desktop_minutes WHERE host=? AND time>=? AND time<=? GROUP BY host,desktop_minutes.time/? ORDER BY time`,
				step, step, key, since, now.Unix(), step).Scan(&result.Points).Error
		}
	}
	if err != nil {
		return DesktopHistory{}, errors.New("无法读取本机监控历史")
	}
	valid := result.Points[:0]
	for _, m := range result.Points {
		if m.ID = lookup[m.Host]; m.ID != 0 {
			valid = append(valid, m)
		}
	}
	result.Points = valid
	if id != 0 {
		return result, nil
	}
	result.Traffic = map[uint32]service.AgentTrafficView{}
	for day, keys := range groups {
		period, reset := service.TrafficPeriod(now, day)
		start, end := period.Unix(), reset.Unix()
		var totals []struct {
			Host       string
			Sent, Recv uint64
		}
		if err = db.Raw(`SELECT host,sum(sent) AS sent,sum(recv) AS recv FROM desktop_minutes
    WHERE host IN ? AND time>=? AND time<? AND sent IS NOT NULL GROUP BY host`, keys, start, end).Scan(&totals).Error; err != nil {
			return DesktopHistory{}, errors.New("无法读取本机周期流量")
		}
		for _, v := range totals {
			result.Traffic[lookup[v.Host]] = service.AgentTrafficView{Sent: v.Sent, Recv: v.Recv, PeriodStart: start, NextReset: end}
		}
	}
	return result, nil
}

var monitorRow = regexp.MustCompile(`^(S[1-9][0-9]*,)?[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{3}Z(,([0-9]+(\.[0-9]+)?(e[+-]?[0-9]+)?)?)+$`)

func validMonitorCSV(data string) bool {
	if len(data) > 16<<20 {
		return false
	}
	header, rows, ok := strings.Cut(data, "\r\n")
	if !ok || rows == "" {
		return false
	}
	switch header {
	case "server,time_utc,download_Bps,upload_Bps,cpu_pct,memory_pct,ping_ms,loss_pct",
		"time_utc,ping_ms,loss_pct",
		"time_utc,cpu_pct,memory_pct,swap_pct,disk_pct,load1,processes,tcp,udp,upload_Bps,download_Bps,sent_B,received_B":
	default:
		return false
	}
	for _, row := range strings.Split(rows, "\r\n") {
		if len(row) > 512 || strings.Count(row, ",") != strings.Count(header, ",") || !monitorRow.MatchString(row) {
			return false
		}
	}
	return true
}

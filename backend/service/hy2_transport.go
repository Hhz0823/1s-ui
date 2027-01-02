package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
)

type HY2Obfs struct {
	Type     string `json:"type"`
	Password string `json:"password"`
	Min      int    `json:"min_packet_size,omitempty"`
	Max      int    `json:"max_packet_size,omitempty"`
}

func (o HY2Obfs) sizes() (int, int) {
	lo, hi := o.Min, o.Max
	if lo == 0 {
		lo = 512
	}
	if hi == 0 {
		hi = 1200
	}
	return lo, hi
}

func (o HY2Obfs) check() error {
	if o.Type != "gecko" && o.Type != "salamander" {
		return errors.New("HY2 obfs must be salamander or gecko")
	}
	if len(strings.TrimSpace(o.Password)) < 4 {
		return errors.New("HY2 obfuscation password must be at least 4 bytes")
	}
	lo, hi := o.sizes()
	if o.Type == "gecko" && (lo < 1 || lo > hi || hi > 2048) {
		return errors.New("Gecko requires 1 ≤ min_packet_size ≤ max_packet_size ≤ 2048")
	}
	if o.Type != "gecko" && (o.Min != 0 || o.Max != 0) {
		return errors.New("packet sizes are only available for Gecko")
	}
	return nil
}

func validateHYTransport(in *model.Inbound) error {
	if in.Type == "hysteria2" {
		var opts struct {
			Obfs *HY2Obfs `json:"obfs"`
		}
		if err := json.Unmarshal(in.Options, &opts); err != nil {
			return err
		}
		if opts.Obfs != nil {
			if err := opts.Obfs.check(); err != nil {
				return err
			}
		}
	}
	if in.HopPorts == 0 && in.HopInterval == 0 {
		return nil
	}
	host, port := inboundListenPort(in.Options)
	if in.Type != "hysteria2" || in.HopPorts < 2 || in.HopPorts > 1024 || port < 1024 || port > 65536-in.HopPorts || in.HopInterval < 5 || in.HopInterval > 86400 {
		return errors.New("HY2 跳端口需要 2–1024 个连续端口（1024–65535）和 5–86400 秒间隔")
	}
	if host != "" {
		ip, err := netip.ParseAddr(host)
		if err != nil || ip.Zone() != "" || ip.IsLoopback() || ip.IsMulticast() {
			return errors.New("HY2 port hopping requires a valid non-loopback listen address")
		}
	}
	return nil
}

// nft redirects do not reserve sockets. Never take over a running UDP service.
func checkHopSockets(in *model.Inbound) error {
	if in.HopPorts == 0 {
		return nil
	}
	host, p := inboundListenPort(in.Options)
	for port := p + 1; port < p+in.HopPorts; port++ {
		conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP(host), Port: port})
		if err != nil {
			return fmt.Errorf("HY2 UDP %d is unavailable: %w", port, err)
		}
		conn.Close()
	}
	return nil
}

// Ranges already advertised to clients may be managed outside this panel.
func reservedHopOverlap(in *model.Inbound, start, end int) bool {
	if in.Type != "hysteria2" {
		return false
	}
	_, p := inboundListenPort(in.Options)
	if in.HopPorts > 0 {
		return start < p+in.HopPorts && end >= p
	}
	var o struct {
		Ports []string `json:"server_ports"`
	}
	_ = json.Unmarshal(in.OutJson, &o)
	for _, pair := range o.Ports {
		var a, b int
		if n, _ := fmt.Sscanf(strings.ReplaceAll(pair, "-", ":"), "%d:%d", &a, &b); n == 2 && a <= end && b >= start {
			return true
		}
	}
	return false
}

func hyHopRules(db *gorm.DB) (string, error) {
	var rows []model.Inbound
	if err := db.Where("hop_ports > 0").Order("id").Find(&rows).Error; err != nil {
		return "", err
	}
	var lines strings.Builder
	for i := range rows {
		in := &rows[i]
		if err := validateHYTransport(in); err != nil {
			return "", err
		}
		host, port := inboundListenPort(in.Options)
		dest := ""
		if host == "0.0.0.0" {
			dest = "meta nfproto ipv4 "
		} else if host != "" && host != "::" {
			ip, _ := netip.ParseAddr(host)
			family := "ip6"
			if ip.Unmap().Is4() {
				family = "ip"
			}
			dest = family + " daddr " + ip.Unmap().String() + " "
		}
		fmt.Fprintf(&lines, "add rule inet sui_hy2 incoming iifname != \"lo\" fib daddr type local %sudp dport %d-%d counter redirect to :%d\n", dest, port+1, port+in.HopPorts-1, port)
	}
	return lines.String(), nil
}

// startCoreMu serializes updates. nft commits the complete batch atomically;
// no other firewall table or externally managed HY2 range is touched.
var (
	activeHopRules   string
	hopRulesSyncedDB *gorm.DB
	hopRulesSyncedAt time.Time
	hopRulesSyncedUp int64
)

func applyHopRules(rules string) error {
	if rules == activeHopRules {
		return nil
	}
	if runtime.GOOS != "linux" {
		return errors.New("HY2 自动端口转发需要 Linux 和 nftables")
	}
	script := "add table inet sui_hy2\ndelete table inet sui_hy2\n"
	if rules != "" {
		script += "add table inet sui_hy2\nadd chain inet sui_hy2 incoming { type nat hook prerouting priority dstnat - 1; policy accept; }\n" + rules
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		hopRulesSyncedDB = nil
		return fmt.Errorf("HY2 端口转发失败，请检查 nftables 和 NET_ADMIN 权限: %w %s", err, strings.TrimSpace(stderr.String()))
	}
	activeHopRules = rules
	return nil
}

func syncHopRules(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	curUpdate := LastUpdate.Load()
	if hopRulesSyncedDB == db && hopRulesSyncedUp == curUpdate && time.Since(hopRulesSyncedAt) < 60*time.Second {
		return nil
	}
	rules, err := hyHopRules(db)
	if err != nil {
		return err
	}
	if err := applyHopRules(rules); err != nil {
		return err
	}
	hopRulesSyncedDB = db
	hopRulesSyncedUp = curUpdate
	hopRulesSyncedAt = time.Now()
	return nil
}

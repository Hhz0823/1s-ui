package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Hhz0823/1s-ui/database"
)

// LocalServer describes a hosting contract, not an enrolled agent. Reading
// this list must never probe the IP or open a provider's site.
type LocalServer struct {
	ID          uint32   `json:"id"`
	Provider    string   `json:"provider"`
	ServiceID   string   `json:"service_id"`
	Name        string   `json:"name"`
	IP          string   `json:"ip"`
	ExtraIPs    []string `json:"extra_ips,omitempty"`
	Region      string   `json:"region"`
	Plan        string   `json:"plan"`
	Price       float64  `json:"price"`
	Currency    string   `json:"currency"`
	Cycle       int      `json:"cycle"`
	Expires     string   `json:"expires"`
	Website     string   `json:"website"`
	Group       string   `json:"group,omitempty"`
	Tags        string   `json:"tags,omitempty"`
	Remark      string   `json:"remark,omitempty"`
	MonthlyDay  int      `json:"monthly_due_day,omitempty"`
	MonthlyTime string   `json:"monthly_due_time,omitempty"`
	Renewal     *string  `json:"renewal_url,omitempty"`
	Limit       uint64   `json:"traffic_limit,omitempty"`
	LimitType   string   `json:"traffic_limit_type,omitempty"`
	ResetDay    int      `json:"traffic_reset_day,omitempty"`
}

const maxExtraIPs = 256
const inventoryLimit = 8 << 20

func (s *LocalServer) validate() error {
	for _, text := range []string{s.Provider, s.ServiceID, s.Name, s.Region, s.Plan, s.Currency, s.Group, s.Tags, s.Remark} {
		if strings.TrimSpace(text) != text || strings.IndexFunc(text, unicode.IsControl) >= 0 || utf8.RuneCountInString(text) > 256 {
			return errors.New("请检查服务器资料的长度和空白字符")
		}
	}
	if s.Provider == "" || s.Name == "" {
		return errors.New("请填写服务商和实例名称")
	}
	ip, err := netip.ParseAddr(s.IP)
	if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
		return errors.New("请填写正确的 IPv4 或 IPv6 地址")
	}
	// Secondary addresses never become SSH targets or inherit probe permission.
	if len(s.ExtraIPs) > maxExtraIPs {
		return errors.New("每台服务器最多可登记 256 个附加 IP")
	}
	if len(s.ExtraIPs) == 0 {
		s.ExtraIPs = nil
	}
	seen := map[netip.Addr]bool{ip.Unmap(): true}
	for i, raw := range s.ExtraIPs {
		addr, err := netip.ParseAddr(raw)
		if err != nil || addr.Zone() != "" || !addr.Unmap().IsGlobalUnicast() {
			return errors.New("请填写有效的附加 IPv4 或 IPv6 地址，不带端口或网段")
		}
		addr = addr.Unmap()
		if seen[addr] {
			return errors.New("附加 IP 不能与主 IP 或其他附加地址重复")
		}
		seen[addr] = true
		s.ExtraIPs[i] = addr.String()
	}
	if s.Expires != "" {
		if _, err := time.Parse(time.DateOnly, s.Expires); err != nil {
			return errors.New("到期日格式不正确")
		}
	}
	if (s.Region != "" && (len(s.Region) != 2 || strings.Trim(s.Region, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "")) ||
		len(s.Currency) != 3 || strings.Trim(s.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return errors.New("地区用两位大写字母，币种用三位大写字母")
	}
	if (s.Price < 0 && s.Price != -1) || s.Price > 1e9 || math.IsNaN(s.Price) || math.Abs(math.Round(s.Price*100)-s.Price*100) > 0.0001 || !slices.Contains([]int{30, 92, 182, 365, 730, 1095, 1825, -1}, s.Cycle) {
		return errors.New("请检查续费周期和金额，金额最多两位小数")
	}
	if s.MonthlyDay < 0 || s.MonthlyDay > 31 || s.ResetDay < 0 || s.ResetDay > 31 || s.Limit > 1<<53-1 || !slices.Contains([]string{"", "sum", "max", "min", "up", "down"}, s.LimitType) {
		return errors.New("请检查提醒日期与流量限额")
	}
	if s.MonthlyDay != 0 || s.MonthlyTime != "" {
		if _, err := time.Parse("15:04", s.MonthlyTime); err != nil || len(s.MonthlyTime) != 5 {
			return errors.New("请检查每月提醒时间")
		}
	}
	links := []string{s.Website}
	if s.Renewal != nil {
		links = append(links, *s.Renewal)
	}
	for _, link := range links {
		if link == "" {
			continue
		}
		u, err := url.Parse(link)
		if err != nil || !validSite(link) || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(link, " \t") {
			return errors.New("请填写不带登录凭据的 HTTPS 管理页地址")
		}
	}
	return nil
}

func checkServers(rows []LocalServer) error {
	ids := make(map[uint32]bool)
	instances := make(map[[2]string]bool)
	if len(rows) > 1000 {
		return errors.New("本机最多保存 1000 台服务器")
	}
	for i := range rows {
		s := &rows[i]
		if err := s.validate(); err != nil {
			return err
		}
		if s.ID == 0 || ids[s.ID] {
			return errors.New("本地服务器编号重复或无效")
		}
		ids[s.ID] = true
		key := [2]string{strings.ToLower(s.Provider), s.ServiceID}
		if s.ServiceID == "" {
			key[1] = "@" + netip.MustParseAddr(s.IP).Unmap().String()
		}
		if instances[key] {
			return errors.New("该服务商下已存在这台实例")
		}
		instances[key] = true
	}
	return nil
}

type serverListCache struct {
	mu    sync.RWMutex
	gen   uint64
	valid bool
	size  int64
	sum   [sha256.Size]byte
	rows  []LocalServer
}

func cloneLocalServers(rows []LocalServer) []LocalServer {
	out := make([]LocalServer, len(rows))
	for i, row := range rows {
		if len(row.ExtraIPs) > 0 {
			row.ExtraIPs = append([]string(nil), row.ExtraIPs...)
		}
		if row.Renewal != nil {
			v := *row.Renewal
			row.Renewal = &v
		}
		out[i] = row
	}
	return out
}

func (d *Desk) invalidateServersCache() {
	d.servers.mu.Lock()
	d.servers.gen++
	d.servers.valid = false
	d.servers.rows = nil
	d.servers.mu.Unlock()
}

func (d *Desk) LocalServers() ([]LocalServer, error) {
	d.servers.mu.RLock()
	gen := d.servers.gen
	d.servers.mu.RUnlock()

	path := filepath.Join(d.home, "servers.json")
	// Check mode and size before opening so a FIFO without a writer cannot block os.Open.
	stat, err := os.Stat(path)
	if os.IsNotExist(err) {
		d.invalidateServersCache()
		return []LocalServer{}, nil
	}
	if err != nil {
		return nil, errors.New("无法读取本地服务器清单")
	}
	if !stat.Mode().IsRegular() || stat.Size() > inventoryLimit {
		d.invalidateServersCache()
		return nil, errors.New("本地服务器清单格式异常，已保留原文件")
	}

	f, err := os.Open(path)
	if os.IsNotExist(err) {
		d.invalidateServersCache()
		return []LocalServer{}, nil
	}
	if err != nil {
		return nil, errors.New("无法读取本地服务器清单")
	}
	defer f.Close()
	fileStat, err := f.Stat()
	if err != nil || !fileStat.Mode().IsRegular() || fileStat.Size() > inventoryLimit {
		d.invalidateServersCache()
		return nil, errors.New("本地服务器清单格式异常，已保留原文件")
	}
	raw, err := io.ReadAll(io.LimitReader(f, inventoryLimit+1))
	if err != nil {
		return nil, errors.New("无法读取本地服务器清单")
	}
	if int64(len(raw)) > inventoryLimit {
		d.invalidateServersCache()
		return nil, errors.New("本地服务器清单格式异常，已保留原文件")
	}
	sum := sha256.Sum256(raw)
	d.servers.mu.RLock()
	if d.servers.valid && d.servers.size == int64(len(raw)) && d.servers.sum == sum {
		cached := cloneLocalServers(d.servers.rows)
		d.servers.mu.RUnlock()
		return cached, nil
	}
	d.servers.mu.RUnlock()

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var rows []LocalServer
	if dec.Decode(&rows) != nil || rows == nil || dec.Decode(new(any)) != io.EOF {
		d.invalidateServersCache()
		return nil, errors.New("本地服务器清单格式异常，已保留原文件")
	}
	if err := checkServers(rows); err != nil {
		d.invalidateServersCache()
		return nil, err
	}
	d.servers.mu.Lock()
	if d.servers.gen == gen {
		d.servers.gen++
		d.servers.valid = true
		d.servers.size = int64(len(raw))
		d.servers.sum = sum
		d.servers.rows = cloneLocalServers(rows)
	}
	d.servers.mu.Unlock()
	return rows, nil
}

// Compare the edited record with the current file before replacing it. Other
// records may have changed since the list was opened.
func (d *Desk) ChangeLocalServer(action string, before, next LocalServer) ([]LocalServer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.LocalServers()
	if err != nil {
		return nil, err
	}
	switch action {
	case "add":
		next.ID = 0
		for _, s := range rows {
			next.ID = max(next.ID, s.ID)
		}
		next.ID++
		rows = append(rows, next)
	case "edit", "remove":
		i := slices.IndexFunc(rows, func(s LocalServer) bool { return reflect.DeepEqual(s, before) })
		if i < 0 {
			return nil, errors.New("该实例的资料已更改，请刷新后重试")
		}
		if action == "remove" {
			rows = slices.Delete(rows, i, i+1)
		} else {
			next.ID = before.ID
			rows[i] = next
		}
	default:
		return nil, errors.New("不支持的清单操作")
	}
	if err := checkServers(rows); err != nil {
		return nil, err
	}
	// Do not let a recycled ID or replacement server inherit a grant.
	forget := action == "remove" || action == "edit" && before.historyKey() != next.historyKey()
	if forget {
		// recordMinute acquires history -> fleet -> receiver/ssh. Keep the same
		// order so a removal or identity edit cannot deadlock or race sampling.
		d.history.mu.Lock()
		defer d.history.mu.Unlock()
		d.fleet.Lock()
		defer d.fleet.Unlock()
		d.receiver.Lock()
		defer d.receiver.Unlock()
		if err := d.sshControl("forget", before.ID); err != nil {
			return nil, err
		}
		if err := d.revokeAgent(before.ID); err != nil {
			return nil, err
		}
		if err := d.forgetFleetTarget(before.ID); err != nil {
			return nil, err
		}
	}
	if err := writeJSON(filepath.Join(d.home, "servers.json"), rows); err != nil {
		return nil, errors.New("无法保存本地服务器清单")
	}
	d.invalidateServersCache()
	if forget && d.history.prior != nil {
		key := before.historyKey()
		delete(d.history.prior, key)
		if err := database.GetDB().Where("host = ?", key).Delete(&desktopMinute{}).Error; err != nil {
			return nil, errors.New("已更新服务器清单，旧的历史数据清理失败，请刷新")
		}
	}
	return rows, nil
}

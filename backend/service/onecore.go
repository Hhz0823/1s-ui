package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/onecore"
	"github.com/Hhz0823/1s-ui/onecore/transport"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const linkKey = "onecore.links.v1"

// Stored only under the protected setting. Never put either private key in
// Changes, general settings, a log line or the inventory.
type savedLink struct {
	Entry      uint             `json:"entry"`
	Core       string           `json:"core"`
	Type       string           `json:"type"`
	Paused     bool             `json:"paused"`
	Host       string           `json:"host,omitempty"`
	ClientPort uint16           `json:"client_port,omitempty"`
	Server     transport.Config `json:"server"`
}

type LinkRequest struct {
	Action      string  `json:"action"`
	Revision    *uint64 `json:"revision"`
	Entry       uint    `json:"entry"`
	Host        string  `json:"host"`
	Bind        string  `json:"bind"`
	Port        uint16  `json:"port"`
	ClientPort  uint16  `json:"client_port"`
	Network     string  `json:"network"`
	Carrier     string  `json:"carrier"`
	Compression string  `json:"compression"`
	PaddingMode string  `json:"padding_mode,omitempty"`
	Padding     int     `json:"padding"`
	Expose      bool    `json:"expose"`
	Confirm     bool    `json:"confirm"`
	MaxSessions int     `json:"max_sessions"`
}

type linkTarget struct {
	ID       uint     `json:"id"`
	Tag      string   `json:"tag"`
	Engine   string   `json:"engine"`
	Type     string   `json:"type"`
	Networks []string `json:"networks"`
}

type linkView struct {
	Entry       uint            `json:"entry"`
	Tag         string          `json:"tag"`
	Listen      string          `json:"listen"`
	Bind        string          `json:"bind"`
	Port        uint16          `json:"port"`
	Host        string          `json:"host,omitempty"`
	ClientPort  uint16          `json:"client_port,omitempty"`
	MaxSessions int             `json:"max_sessions"`
	Target      string          `json:"target_state"`
	Carrier     string          `json:"carrier"`
	Network     string          `json:"network"`
	Compression string          `json:"compression"`
	PaddingMode string          `json:"padding_mode,omitempty"`
	Padding     int             `json:"padding"`
	Expires     int64           `json:"expires"`
	Expired     bool            `json:"expired"`
	State       string          `json:"state"`
	Stats       transport.Stats `json:"stats"`
}

type LinkReport struct {
	SingRunning bool            `json:"sing_running"`
	XrayRunning bool            `json:"xray_running"`
	Revision    uint64          `json:"revision"`
	Version     string          `json:"version"`
	Integrated  bool            `json:"integrated"`
	Entries     []linkTarget    `json:"entries"`
	Links       []linkView      `json:"links"`
	Client      *onecore.Config `json:"client,omitempty"`
}

// linkRuntime shares the configuration lock with inbound edits. There is at
// most one pairing per inbound; re-pairing invalidates the previous client.
var linkRuntime = map[uint]*transport.Link{}

func loadLinks(db *gorm.DB) ([]savedLink, error) {
	var row model.Setting
	if err := db.Where("key = ?", linkKey).Find(&row).Error; err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, nil
	}
	var links []savedLink
	if err := json.Unmarshal([]byte(row.Value), &links); err != nil {
		return nil, errors.New("invalid stored 1S-Link state")
	}
	return links, nil
}

// The panel can forward only to an existing compatible local entry. Explicit
// host:port destinations are reserved for local CLI configuration files.
func linkEntry(in model.Inbound) (linkTarget, string) {
	if in.IPLimit > 0 || in.HopPorts > 1 || in.RuntimeCore() == model.CoreTypeHysteria {
		return linkTarget{}, ""
	}
	switch in.Type {
	case "mixed", "socks", "http", "vless", "trojan", "vmess", "shadowsocks", "anytls", "hysteria", "hysteria2", "tuic", "masque", "naive", "shadowtls":
	default:
		return linkTarget{}, ""
	}
	host, port := inboundListenPort(in.Options)
	if port < 1 || port > 65535 {
		return linkTarget{}, ""
	}
	switch strings.Trim(host, "[]") {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	default:
		a, err := netip.ParseAddr(strings.Trim(host, "[]"))
		if err != nil || !a.IsLoopback() {
			return linkTarget{}, ""
		}
		host = a.String()
	}
	target := linkTarget{ID: in.Id, Tag: in.Tag, Engine: in.RuntimeCore(), Type: in.Type}
	tcp, udp := listenNetworks(&in)
	if tcp {
		target.Networks = append(target.Networks, "tcp")
	}
	if udp && in.Type != "socks" && in.Type != "mixed" {
		target.Networks = append(target.Networks, "udp")
	}
	return target, net.JoinHostPort(host, strconv.Itoa(port))
}

func (link savedLink) matches(in model.Inbound) bool {
	target, address := linkEntry(in)
	return target.ID == link.Entry && target.Tag == link.Server.Tag && target.Type == link.Type && target.Engine == link.Core &&
		slices.Contains(target.Networks, link.Server.Network) && address == link.Server.Target && link.Server.Mode == "server"
}

func checkLinkReferences(db *gorm.DB, in model.Inbound, deleting bool) error {
	links, err := loadLinks(db)
	if err != nil {
		return err
	}
	for _, link := range links {
		if in.Id == link.Entry && (deleting || !link.matches(in)) {
			return errors.New("请先移除 1S-Link 配对 / remove the 1S-Link pairing before changing this listener")
		}
		if deleting {
			continue
		}
		addr, e := netip.ParseAddrPort(link.Server.Listen)
		if e != nil {
			return errors.New("invalid stored link listener")
		}
		host, port := inboundListenPort(in.Options)
		tcp, udp := listenNetworks(&in)
		if sameListenAddress(host, addr.Addr().String()) && ((link.Server.CarrierUses("tcp") && tcp && int(addr.Port()) == port) ||
			(link.Server.CarrierUses("udp") && udp && int(addr.Port()) >= port && int(addr.Port()) < port+max(in.HopPorts, 1))) {
			return errors.New("端口已由 1S-Link 保留 / port reserved for 1S-Link")
		}
	}
	return nil
}

func createLink(r LinkRequest, in model.Inbound) (savedLink, *onecore.Config, error) {
	var empty savedLink
	if r.Port < 1024 || r.ClientPort < 1024 || (r.Bind != "127.0.0.1" && r.Bind != "0.0.0.0" && r.Bind != "::") ||
		(r.Bind != "127.0.0.1" && !r.Expose) {
		return empty, nil, errors.New("confirm the listener scope and choose ports from 1024 to 65535")
	}
	info, target := linkEntry(in)
	if target == "" || !slices.Contains(info.Networks, r.Network) {
		return empty, nil, errors.New("incompatible local entry")
	}
	if r.Bind == "127.0.0.1" && r.Host != "127.0.0.1" && r.Host != "localhost" {
		return empty, nil, errors.New("loopback listener requires a local client")
	}
	host := strings.TrimSpace(r.Host)
	port := strconv.Itoa(int(r.Port))
	peer := net.JoinHostPort(host, port)
	if err := transport.CheckTarget(peer); err != nil {
		return empty, nil, err
	}
	if r.MaxSessions == 0 {
		r.MaxSessions = 64
	}
	if r.MaxSessions < 1 || r.MaxSessions > 512 {
		return empty, nil, errors.New("choose 1 to 512 sessions")
	}
	a, b, err := transport.NewPair()
	if err != nil {
		return empty, nil, err
	}
	s := transport.Config{Mode: "server", Tag: in.Tag, Network: r.Network, Carrier: r.Carrier, Listen: net.JoinHostPort(r.Bind, port),
		Target: target, Compression: r.Compression, Padding: r.Padding, PaddingMode: r.PaddingMode, Identity: a, MaxSessions: r.MaxSessions}
	c := s
	c.Mode, c.Listen, c.Target, c.Identity = "client", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(r.ClientPort))), peer, b
	if err = s.Check(); err != nil {
		return empty, nil, err
	}
	if err = c.Check(); err != nil {
		return empty, nil, err
	}
	client := onecore.LinkFile(c)
	return savedLink{Entry: in.Id, Type: in.Type, Core: in.RuntimeCore(), Host: host, ClientPort: r.ClientPort, Server: s}, &client, nil
}

func sameLinkListener(a, b transport.Config) bool {
	x, _ := netip.ParseAddrPort(a.Listen)
	y, _ := netip.ParseAddrPort(b.Listen)
	return x.Port() == y.Port() && sameListenAddress(x.Addr().String(), y.Addr().String()) &&
		(a.CarrierUses("tcp") && b.CarrierUses("tcp") || a.CarrierUses("udp") && b.CarrierUses("udp"))
}

// Caller holds startCoreMu for reading while checking the tag and dialing.
func linkTargetRunning(engine, tag string) bool {
	if engine == model.CoreTypeXray {
		return xrayPtr != nil && xrayPtr.HasInbound(tag)
	}
	if corePtr == nil || !corePtr.IsRunning() || corePtr.GetInstance() == nil {
		return false
	}
	_, active := corePtr.GetInstance().Inbound().Get(tag)
	return active
}

func startLink(db *gorm.DB, row savedLink, in model.Inbound) (*transport.Link, error) {
	if !row.matches(in) {
		return nil, errors.New("1S-Link entry changed or unavailable")
	}
	// Check the configured inventory too, including inbounds currently offline.
	addr, e := netip.ParseAddrPort(row.Server.Listen)
	if e != nil || addr.Port() < 1024 {
		return nil, errors.New("invalid 1S-Link bind")
	}
	network := "tcp"
	if row.Server.Carrier == "auto" {
		network = ""
	} else if row.Server.Carrier == "quic" {
		network = "udp"
	}
	candidate := model.Inbound{Type: "direct", Options: mustJSON(map[string]any{"network": network, "listen": addr.Addr().String(), "listen_port": addr.Port()})}
	if err := checkListenConflict(db, &candidate, false); err != nil {
		return nil, err
	}
	if row.Paused {
		return nil, nil
	}
	engine, tag := row.Core, row.Server.Tag
	l, err := transport.StartBound(row.Server, func(ctx context.Context, network, address string) (net.Conn, error) {
		if !startCoreMu.TryRLock() {
			return nil, errors.New("entry is being reconfigured")
		}
		defer startCoreMu.RUnlock()
		if !linkTargetRunning(engine, tag) {
			return nil, errors.New("bound entry is not running")
		}
		dialer := net.Dialer{Timeout: time.Second}
		return dialer.DialContext(ctx, network, address)
	})
	if err != nil {
		return nil, errors.New("1S-Link 启动失败，请检查监听端口及证书 / check listener or certificate")
	}
	return l, nil
}

func (s *ConfigService) ManageLink(r LinkRequest, actor string) (LinkReport, error) {
	report := LinkReport{Version: onecore.Version, Integrated: xengine.Enabled(), Entries: []linkTarget{}, Links: []linkView{}}
	if !xengine.Built {
		return report, errors.New("requires the 1S-Core build")
	}
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	db := database.GetDB()
	mode, err := s.SettingService.GetControllerModeStatus()
	if err != nil || mode.MonitorOnly {
		return report, errors.New("1S-Link unavailable in monitor-only mode")
	}
	report.Revision, err = s.CurrentRevision()
	if err != nil {
		return report, err
	}
	links, err := loadLinks(db)
	if err != nil {
		return report, err
	}
	var entries []model.Inbound
	if err = db.Select("id", "tag", "type", "core_type", "options", "ip_limit", "hop_ports").Order("id").Find(&entries).Error; err != nil {
		return report, err
	}
	var in model.Inbound
	for _, entry := range entries {
		if entry.Id == r.Entry {
			in = entry
		}
		if info, address := linkEntry(entry); address != "" {
			report.Entries = append(report.Entries, info)
		}
	}
	if r.Action != "status" {
		if r.Revision == nil || *r.Revision != report.Revision {
			return report, errors.New("配置已更新，请刷新后再试 / configuration changed")
		}
		i := slices.IndexFunc(links, func(l savedLink) bool { return l.Entry == r.Entry })
		if i < 0 && r.Action != "create" {
			return report, errors.New("1S-Link missing")
		}
		var candidate *transport.Link
		var client *onecore.Config
		var previous *savedLink
		rollback := func(cause error) error {
			if candidate != nil {
				candidate.Close()
			}
			if previous != nil {
				restored, e := startLink(db, *previous, in)
				if e != nil {
					return errors.Join(cause, errors.New("旧配对仍已保存，但监听恢复失败 / previous pairing saved but listener unavailable"))
				}
				linkRuntime[r.Entry] = restored
			}
			return cause
		}
		switch r.Action {
		case "create", "replace":
			if r.Action == "create" && (i >= 0 || len(links) >= 64) || in.Id == 0 {
				return report, errors.New("entry already paired, missing or limit reached")
			}
			if r.Action == "replace" && !r.Confirm {
				return report, errors.New("confirm the old client will be revoked")
			}
			var row savedLink
			row, client, err = createLink(r, in)
			if err != nil {
				return report, err
			}
			for j, other := range links {
				if i != j && sameLinkListener(other.Server, row.Server) {
					return report, errors.New("port already reserved")
				}
			}
			if i >= 0 {
				old := links[i]
				row.Paused = old.Paused
				// A new address can be tested before releasing the old one.
				// For an overlapping bind restore the old service on any failure.
				if live := linkRuntime[r.Entry]; live != nil && sameLinkListener(old.Server, row.Server) {
					previous = &old
					live.Close()
					delete(linkRuntime, r.Entry)
				}
				links[i] = row
			} else {
				links = append(links, row)
			}
			candidate, err = startLink(db, row, in)
		case "pause":
			links[i].Paused = true
		case "resume":
			if linkRuntime[r.Entry] != nil {
				return report, errors.New("link already running")
			}
			links[i].Paused = false
			candidate, err = startLink(db, links[i], in)
		case "delete":
			links = slices.Delete(links, i, i+1)
		default:
			return report, errors.New("unknown link action")
		}
		if err != nil {
			return report, rollback(err)
		}
		change := model.Changes{Actor: actor, DateTime: time.Now().Unix(), Key: "onecore", Action: r.Action, Obj: mustJSON(map[string]uint{"entry": r.Entry})}
		err = db.Transaction(func(tx *gorm.DB) error {
			// Even a failed query in debug mode must not log the serialized private keys.
			private := tx.Session(&gorm.Session{Logger: gormlogger.Discard})
			if err := private.Where(model.Setting{Key: linkKey}).Assign(model.Setting{Value: string(mustJSON(links))}).FirstOrCreate(&model.Setting{}).Error; err != nil {
				return err
			}
			return tx.Create(&change).Error
		})
		if err != nil {
			return report, rollback(errors.New("could not persist 1S-Link change"))
		}
		if old := linkRuntime[r.Entry]; old != nil {
			old.Close()
			delete(linkRuntime, r.Entry)
		}
		if candidate != nil {
			linkRuntime[r.Entry] = candidate
		}
		report.Client = client
		report.Revision = uint64(change.Id)
	}
	report.SingRunning = corePtr.IsRunning()
	report.XrayRunning = xrayPtr != nil && xrayPtr.IsRunning()
	for _, link := range links {
		c := link.Server
		view := linkView{Entry: link.Entry, Tag: c.Tag, Listen: c.Listen, Network: c.Network, Carrier: c.Carrier, Compression: c.Compression, Padding: c.Padding, PaddingMode: c.PaddingMode, Expires: c.ValidUntil().Unix(), State: "stopped"}
		addr, _ := netip.ParseAddrPort(c.Listen)
		view.Expired = view.Expires <= time.Now().Unix()
		view.Host, view.ClientPort, view.Port, view.Bind, view.MaxSessions = link.Host, link.ClientPort, addr.Port(), addr.Addr().String(), c.MaxSessions
		view.Target = "changing"
		if startCoreMu.TryRLock() {
			view.Target = "offline"
			if linkTargetRunning(link.Core, c.Tag) {
				view.Target = "online"
			}
			startCoreMu.RUnlock()
		}
		if link.Paused {
			view.State = "paused"
		}
		if live := linkRuntime[link.Entry]; live != nil {
			view.Stats = live.Stats()
			if !view.Expired && !view.Stats.Expired {
				view.State = "running"
			}
		}
		report.Links = append(report.Links, view)
	}
	return report, nil
}

func RestoreLinks() error {
	if !xengine.Built {
		return nil
	}
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	mode, err := (&SettingService{}).GetControllerModeStatus()
	if err != nil || mode.MonitorOnly {
		return err
	}
	db := database.GetDB()
	rows, err := loadLinks(db)
	if err != nil {
		return err
	}
	var failed int
	for _, row := range rows {
		if row.Paused || linkRuntime[row.Entry] != nil || !time.Now().Before(row.Server.ValidUntil()) {
			continue
		}
		var in model.Inbound
		if db.First(&in, row.Entry).Error != nil {
			failed++
			continue
		}
		live, e := startLink(db, row, in)
		if e != nil {
			failed++
			continue
		}
		linkRuntime[row.Entry] = live
	}
	if failed > 0 {
		return fmt.Errorf("%d paired listeners unavailable", failed)
	}
	return nil
}
func StopLinks() {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	for id, l := range linkRuntime {
		l.Close()
		delete(linkRuntime, id)
	}
}

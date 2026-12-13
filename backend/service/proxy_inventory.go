package service

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	psnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// Listener information is local OS metadata, never a connection to a target.
// Do not return process arguments, login credentials, or unrelated sockets.
type ProxyListener struct {
	Port     uint32 `json:"port"`
	Address  string `json:"address"`
	Protocol string `json:"protocol"`
	Tag      string `json:"tag,omitempty"`
	Process  string `json:"process,omitempty"`
	Evidence string `json:"evidence"`
}

func ProxyInventory(ctx context.Context) ([]ProxyListener, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var inbounds []model.Inbound
	if err := database.GetDB().WithContext(ctx).Select("type", "tag", "options").Find(&inbounds).Error; err != nil {
		return nil, err
	}
	sockets, err := psnet.ConnectionsWithContext(ctx, "tcp")
	if err != nil {
		return nil, err
	}
	names := make(map[int32]string)
	result := inventoryRows(inbounds, sockets, func(pid int32) string {
		if pid <= 0 {
			return ""
		}
		if name, ok := names[pid]; ok {
			return name
		}
		if p, err := process.NewProcessWithContext(ctx, pid); err == nil {
			names[pid], _ = p.NameWithContext(ctx)
		}
		return names[pid]
	})
	return result, ctx.Err()
}

func inventoryRows(inbounds []model.Inbound, sockets []psnet.ConnectionStat, name func(int32) string) []ProxyListener {
	configured := make(map[uint32][]ProxyListener)
	for _, in := range inbounds {
		var opt struct {
			Port    uint32 `json:"listen_port"`
			Address string `json:"listen"`
		}
		if json.Unmarshal(in.Options, &opt) != nil || opt.Port == 0 {
			continue
		}
		configured[opt.Port] = append(configured[opt.Port], ProxyListener{
			Port: opt.Port, Address: opt.Address, Protocol: in.Type, Tag: in.Tag, Evidence: "configured",
		})
	}
	var rows = []ProxyListener{}
	seen := map[string]bool{}
	tracked := func(p string) bool {
		return p == "socks" || p == "socks5" || p == "mixed" || p == "http" || p == "shadowsocks"
	}
	for _, c := range sockets {
		if c.Status != "LISTEN" || c.Laddr.Port == 0 {
			continue
		}
		port, ip := c.Laddr.Port, c.Laddr.IP
		owner := strings.TrimSuffix(strings.ToLower(name(c.Pid)), ".exe")
		// A different daemon may have claimed a configured port while the
		// proxy core is stopped. A port number alone cannot identify it.
		coreOwner := c.Pid == int32(os.Getpid()) || owner == "s-ui" || owner == "sui" || owner == "sing-box" || owner == "xray"
		matched := false
		for _, entry := range configured[port] {
			if !coreOwner {
				continue
			}
			if entry.Address != "" && entry.Address != ip && !(net.ParseIP(entry.Address).IsUnspecified() && net.ParseIP(ip).IsUnspecified()) {
				continue
			}
			if tracked(entry.Protocol) {
				entry.Address = ip
				entry.Evidence = "listening"
				entry.Process = owner
				rows = append(rows, entry)
				seen[entry.Tag] = true
			}
			matched = true
		}
		if matched {
			continue
		}
		var protocol string
		switch owner {
		case "microsocks", "sockd", "danted", "ss-local", "sslocal":
			protocol = "socks"
		case "squid", "tinyproxy", "privoxy":
			protocol = "http"
		case "3proxy", "gost", "mihomo", "clash", "sing-box", "xray", "v2ray":
			protocol = "proxy"
		default:
			continue
		}
		rows = append(rows, ProxyListener{Port: port, Address: ip, Process: owner, Protocol: protocol, Evidence: "possible"})
	}
	for _, group := range configured {
		for _, entry := range group {
			if tracked(entry.Protocol) && !seen[entry.Tag] {
				rows = append(rows, entry)
			}
		}
	}
	slices.SortFunc(rows, func(a, b ProxyListener) int {
		if a.Port != b.Port {
			return int(a.Port) - int(b.Port)
		}
		return strings.Compare(a.Address, b.Address)
	})
	return rows
}

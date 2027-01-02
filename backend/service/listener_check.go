package service

import (
	"net"
	"strings"

	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"
	"gorm.io/gorm"
)

// Compare the listening transport, not the traffic carried inside the tunnel.
func listenNetworks(in *model.Inbound) (tcp, udp bool) {
	return listenerNetworks(in.Type, mapFromRaw(in.Options))
}

func listenerNetworks(kind string, o map[string]any) (tcp, udp bool) {
	transport, _ := o["transport"].(map[string]any)
	switch kind {
	case "tun":
		return false, false
	case "masque":
		return o["masque_alpn"] == "h2", o["masque_alpn"] != "h2"
	case "hysteria", "hysteria2", "tuic", "wireguard":
		return false, true
	case "naive", "shadowsocks", "direct", "dokodemo-door", "tproxy":
		switch util.InboundNetwork(o["network"]) {
		case "tcp":
			return true, false
		case "udp":
			return false, true
		}
		return true, true
	}
	// SOCKS and Mixed allocate an ephemeral UDP port per association.
	switch transport["type"] {
	case "xhttp":
		if transport["http_version"] == "h3" {
			return false, true
		}
	case "quic", "kcp", "mkcp":
		return false, true
	}
	return true, false
}

func sameListenAddress(a, b string) bool {
	a = strings.Trim(a, "[]")
	b = strings.Trim(b, "[]")
	if a == b || a == "" || b == "" || a == "::" || b == "::" {
		return true
	}
	x, y := net.ParseIP(a), net.ParseIP(b)
	return x != nil && y != nil && (x.Equal(y) || (x.To4() != nil && y.To4() != nil && (x.IsUnspecified() || y.IsUnspecified())))
}

func checkListenConflict(db *gorm.DB, in *model.Inbound, editing bool) error {
	if in.Type == "tun" {
		return nil
	}
	host, port := inboundListenPort(in.Options)
	if port < 1 || port > 65535 {
		return common.NewError("监听端口必须是 1–65535 的整数 / invalid listen_port")
	}
	tcp, udp := listenNetworks(in)
	var rows []model.Inbound
	if err := db.Select("id", "core_type", "tag", "type", "options", "hop_ports", "out_json").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if editing && row.Id == in.Id {
			continue
		}
		if tcp && row.Type == "vless" {
			if cdn, ok := mapFromRaw(row.Options)["cdn"].(map[string]any); ok && intFromInterface(cdn["port"]) == port {
				return common.NewErrorf("TCP %d is used by the CDN listener of %s", port, row.Tag)
			}
		}
		other, p := inboundListenPort(row.Options)
		if !sameListenAddress(host, other) || p == 0 {
			continue
		}
		if udp && reservedHopOverlap(&row, port, port+max(in.HopPorts, 1)-1) {
			return common.NewErrorf("UDP port range conflicts with %s", row.Tag)
		}
		if p != port && !(udp && p > port && p < port+in.HopPorts) {
			continue
		}
		t, u := listenNetworks(&row)
		if p == port && t && tcp || u && udp {
			network := "TCP"
			if !t || !tcp || p != port {
				network = "UDP"
			}
			return common.NewErrorf("%s %d 已被 %s 入站 %s 占用 / listener already in use", network, p, row.RuntimeCore(), row.Tag)
		}
	}
	return nil
}

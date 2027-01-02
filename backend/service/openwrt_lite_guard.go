//go:build !openwrt_lite

package service

import (
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util/common"
)

const OpenWrtLite = false

// xraySupportedInboundTypes is the complete set of inbound protocols this panel can
// translate into valid Xray-core configuration.
var xraySupportedInboundTypes = map[string]bool{
	"vless": true, "vmess": true, "trojan": true, "shadowsocks": true,
	"socks": true, "http": true, "mixed": true, "hysteria2": true, "masque": true,
	"dokodemo-door": true, "wireguard": true,
}

func validateInboundRuntimeCore(inbound *model.Inbound) error {
	if inbound == nil {
		return nil
	}
	switch inbound.RuntimeCore() {
	case model.CoreTypeSingBox:
		return nil
	case model.CoreTypeHysteria:
		if inbound.Type != "hysteria2" || inbound.HasSingBoxOnlyLimits() {
			return common.NewError("Hysteria 2 only supports hysteria2 with protocol bandwidth settings")
		}
		if !hyInstalled() {
			return common.NewError("未安装 Hysteria 2 官方内核，请更新安装或设置 SUI_HYSTERIA_PATH")
		}
		_, err := hyOptions(inbound.Options)
		return err
	case model.CoreTypeXray:
	default:
		return common.NewErrorf("unsupported inbound core %q", inbound.RuntimeCore())
	}
	if inbound.Type == "" {
		return common.NewError("xray inbound type is required")
	}
	if !xraySupportedInboundTypes[inbound.Type] {
		return common.NewErrorf("xray inbound type <%s> is not supported; supported: vless, vmess, trojan, shadowsocks, socks, http, mixed, hysteria2, masque, dokodemo-door, wireguard", inbound.Type)
	}
	return nil
}

func validateOutboundLiteFeature(outbound *model.Outbound) error {
	return nil
}

func validateEndpointLiteFeature(endpoint *model.Endpoint) error {
	return nil
}

func validateTlsLiteFeature(tls *model.Tls) error {
	return nil
}

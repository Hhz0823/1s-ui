//go:build openwrt_lite

package service

import (
	"encoding/json"

	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util/common"
)

const OpenWrtLite = true

func validateInboundRuntimeCore(inbound *model.Inbound) error {
	if inbound.RuntimeCore() == model.CoreTypeXray {
		return common.NewError("Xray-core is disabled in OpenWrt Lite build")
	}
	if inbound.RuntimeCore() != model.CoreTypeSingBox {
		return common.NewError("only sing-box is available in OpenWrt Lite")
	}
	return nil
}

func validateOutboundLiteFeature(outbound *model.Outbound) error {
	if outbound.Type == "naive" {
		return common.NewError("naive outbound is disabled in OpenWrt Lite build")
	}
	return nil
}

func validateEndpointLiteFeature(endpoint *model.Endpoint) error {
	if endpoint.Type == "tailscale" {
		return common.NewError("Tailscale endpoint is disabled in OpenWrt Lite build")
	}
	return nil
}

func validateTlsLiteFeature(tls *model.Tls) error {
	var server map[string]interface{}
	if len(tls.Server) > 0 {
		if err := json.Unmarshal(tls.Server, &server); err != nil {
			return err
		}
	}
	if acme, ok := server["acme"]; ok && acme != nil {
		return common.NewError("ACME is disabled in OpenWrt Lite build")
	}
	return nil
}

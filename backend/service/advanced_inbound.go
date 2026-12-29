package service

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"strings"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database/model"
)

func applyQuickAddAdvanced(request RemoteQuickAddRequest, inbound map[string]any) error {
	if len(request.Advanced) == 0 {
		return nil
	}
	encoded, err := json.Marshal(request.Advanced)
	if err != nil {
		return err
	}
	if len(encoded) > 64*1024 {
		return fmt.Errorf("advanced inbound options exceed 64 KiB")
	}
	for key, value := range request.Advanced {
		switch key {
		case "id", "obfs", "hop_ports", "hop_interval_seconds", "type", "tag", "core_type", "listen_port", "tls", "tls_id", "users",
			"password", "method", "addrs", "out_json", "cdn", "decryption", "encryption",
			"traffic_used", "traffic_period_start":
			return fmt.Errorf("%q is managed by quick add", key)
		case "listen":
			address, _ := value.(string)
			if net.ParseIP(address) == nil {
				return fmt.Errorf("advanced listen must be an IP address")
			}
		case "network", "quic_congestion_control":
			if request.Protocol == "naive" {
				return fmt.Errorf("%q is managed by the NaiveProxy transport selector", key)
			}
		case "sniffing":
			// Changing one Dokodemo option must preserve the generated destinations.
			current, _ := inbound[key].(map[string]any)
			if fields, ok := value.(map[string]any); current != nil && ok && fields != nil {
				if _, has := fields["dest_override"]; has {
					delete(current, "destOverride")
				}
				if _, has := fields["route_only"]; has {
					delete(current, "routeOnly")
				}
				maps.Copy(current, fields)
				value = current
			}
		case "transport":
			overrides, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("advanced transport must be an object")
			}
			current, _ := inbound[key].(map[string]any)
			if kind, exists := overrides["type"]; exists {
				name, ok := kind.(string)
				if !ok {
					return fmt.Errorf("advanced transport.type must be a string")
				}
				currentType, _ := current["type"].(string)
				if request.Protocol == "vless" && name != currentType {
					return fmt.Errorf("the VLESS variant controls transport.type")
				}
				if name != currentType {
					current = nil
				}
			}
			if current == nil {
				current = make(map[string]any)
			}
			maps.Copy(current, overrides)
			value = current
		}
		if request.CoreType == model.CoreTypeXray && !xrayQuickAddOption(request.Protocol, key) {
			return fmt.Errorf("unsupported Xray advanced inbound option %q for %s", key, request.Protocol)
		}
		inbound[key] = value
	}

	var parsed model.Inbound
	raw, err := json.Marshal(inbound)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	if parsed.RuntimeCore() == model.CoreTypeHysteria {
		return validateInboundRuntimeCore(&parsed)
	}
	if parsed.RuntimeCore() == model.CoreTypeXray {
		return checkXrayAdvancedBlocks(request.Advanced)
	}
	raw, err = parsed.MarshalJSON()
	if err != nil {
		return err
	}
	return core.ValidateInboundJSON(raw)
}

func xrayQuickAddOption(protocol, key string) bool {
	switch key {
	case "listen", "sniffing", "settings", "streamSettings":
		return true
	}
	switch protocol {
	case "vless", "trojan":
		return key == "transport" || key == "fallbacks" || (protocol == "trojan" && key == "fallback")
	case "vmess":
		return key == "transport" || key == "disableInsecureEncryption"
	case "shadowsocks":
		return key == "network"
	case "socks", "mixed":
		return key == "udp" || key == "transport"
	case "http":
		return key == "allow_transparent" || key == "transport"
	case "hysteria2":
		return key == "transport" || key == "masquerade" || key == "udp_idle_timeout"
	case "masque":
		return key == "masque_path" || key == "masque_alpn" || key == "masque_mtu" || key == "masque_address"
	case "dokodemo-door":
		return key == "network" || key == "address" || key == "port" || key == "follow_redirect"
	}
	return false
}

// Validate the native blocks before constructing any credentials for a quick add.
func checkXrayAdvancedBlocks(options map[string]any) error {
	for _, key := range []string{"settings", "streamSettings", "sniffing"} {
		block, exists := options[key]
		if !exists {
			continue
		}
		fields, ok := block.(map[string]any)
		if !ok || fields == nil {
			return fmt.Errorf("Xray %s must be a JSON object", key)
		}
		for field := range fields {
			switch key {
			case "settings":
				switch strings.ToLower(field) {
				case "clients", "users", "accounts", "auth", "method", "password", "decryption", "encryption", "version", "peers", "secretkey":
					return fmt.Errorf("Xray %s.%s is managed by the panel", key, field)
				}
			case "streamSettings":
				if strings.EqualFold(field, "network") || strings.EqualFold(field, "security") {
					return fmt.Errorf("Xray %s.%s is managed by the transport and TLS selectors", key, field)
				}
			}
		}
	}
	return nil
}

package util

import (
	"encoding/json"
	"iter"
	"net/url"
	"strings"
)

// PublishedHost reads legacy links without needing their transport to be
// supported by the local core. Never interpret an encoded payload as a host.
func PublishedHost(uri string) string {
	uri = strings.TrimSpace(uri)
	scheme, body, ok := strings.Cut(uri, "://")
	if !ok {
		return ""
	}
	switch strings.ToLower(scheme) {
	case "vmess":
		data, err := decodeLinkBase64(body)
		var node struct {
			Address string `json:"add"`
		}
		if err == nil && json.Unmarshal(data, &node) == nil {
			return strings.TrimSpace(node.Address)
		}
		if !strings.Contains(body, "@") {
			return ""
		}
	case "v2rayn":
		p, err := decodeNativeProfile(uri)
		if err != nil {
			return ""
		}
		if ob, ok := p["CustomOutboundObj"].(map[string]any); ok && ob["server"] != nil {
			return strings.TrimSpace(anyToString(ob["server"]))
		}
		return strings.TrimSpace(anyToString(p["Address"]))
	case "ss", "shadowsocks":
		if !strings.Contains(body, "@") {
			if ob, _, err := ssFromLink(uri, 0); err == nil {
				return anyToString((*ob)["server"])
			}
			return ""
		}
	}
	if u, err := url.Parse(uri); err == nil {
		return u.Hostname()
	}
	return ""
}

// The panel publishes both portable and native links for some clients.
// Pair only matching account, destination, transport and label. Distinct users
// on the same server must stay separate even when they share a display name.
type profileKey struct {
	kind, host, user, password, remark, path string
	port                                     int
}

func nativeKey(uri string) (profileKey, bool) {
	p, err := decodeNativeProfile(uri)
	if err != nil {
		return profileKey{}, false
	}
	key := profileKey{host: strings.Trim(anyToString(p["Address"]), "[]"), port: anyToInt(p["Port"]),
		user: anyToString(p["Username"]), password: anyToString(p["Password"]), remark: anyToString(p["Remarks"])}
	extra, _ := p["ProtoExtraObj"].(map[string]any)
	switch anyToInt(p["ConfigType"]) {
	case v2rayNHttpConfigType:
		key.kind = "http"
		if strings.EqualFold(anyToString(p["StreamSecurity"]), "tls") {
			key.kind = "https"
		}
	case v2rayNNaiveConfigType:
		key.kind = "naive+https"
		if truthy(extra["NaiveQuic"]) {
			key.kind = "naive+quic"
		}
	case v2rayNMasqueConfigType:
		key.kind = "masque"
		key.path = anyToString(extra["MasquePath"])
	case v2rayNOutboundConfigType:
		ob, _ := p["CustomOutboundObj"].(map[string]any)
		if ob["type"] != "hysteria" || !portableOutbound(ob) {
			return profileKey{}, false
		}
		key.kind = "hysteria"
		key.host = anyToString(ob["server"])
		key.port = anyToInt(ob["server_port"])
		key.password = anyToString(ob["auth_str"])
	default:
		return profileKey{}, false
	}
	return key, key.host != "" && key.port > 0 && key.port <= 65535
}

func companionKey(uri string) (profileKey, bool) {
	scheme, _, _ := strings.Cut(uri, "://")
	switch strings.ToLower(scheme) {
	case "http", "https", "naive+https", "naive+quic", "masque", "hysteria":
	default:
		return profileKey{}, false
	}
	u, err := url.Parse(uri)
	if err != nil {
		return profileKey{}, false
	}
	key := profileKey{kind: u.Scheme, host: u.Hostname(), port: anyToInt(u.Port()), remark: u.Fragment}
	if u.User != nil {
		key.user = u.User.Username()
		key.password, _ = u.User.Password()
	}
	if u.Scheme == "hysteria" {
		key.password = u.Query().Get("auth")
	}
	if u.Scheme == "masque" {
		key.path = u.Query().Get("path")
	}
	return key, true
}

// PreferNativeLinks keeps input order and the richer certificate-bearing form.
func PreferNativeLinks(lines iter.Seq[string]) []string {
	profiles := make(map[profileKey]bool)
	seen := make(map[string]bool)
	var result []string
	for line := range lines {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "://") || seen[line] {
			continue
		}
		seen[line] = true
		if strings.HasPrefix(line, "v2rayn://") {
			if k, ok := nativeKey(line); ok {
				profiles[k] = true
			}
		}
		result = append(result, line)
	}
	if len(profiles) == 0 {
		return result
	}
	kept := result[:0]
	for _, line := range result {
		if k, ok := companionKey(line); ok && profiles[k] {
			continue
		}
		kept = append(kept, line)
	}
	return kept
}

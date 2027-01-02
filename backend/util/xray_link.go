package util

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// XrayShareOutbound translates only the fields used by a share link. In
// particular, a subscription cannot supply a native config, file or dialer.
func XrayShareOutbound(uri string) (map[string]any, error) {
	invalid := errors.New("invalid or unsupported native Xray share link")
	if len(uri) > 64<<10 {
		return nil, invalid
	}
	u, err := url.Parse(uri)
	if err != nil {
		return nil, invalid
	}
	q := u.Query()
	protocol := u.Scheme
	var user, pass, cert string
	var port int
	var host, tag string
	if protocol == "v2rayn" {
		p, e := decodeNativeProfile(uri)
		if e != nil || anyToInt(p["ConfigType"]) != v2rayNMasqueConfigType || !strings.EqualFold(u.Host, "masque") {
			return nil, invalid
		}
		protocol = "masque"
		extra, _ := p["ProtoExtraObj"].(map[string]any)
		if anyToString(extra["MasqueHeaders"]) != "" || anyToString(extra["WarpPrivateKey"]) != "" {
			return nil, invalid
		}
		host, port, tag = anyToString(p["Address"]), anyToInt(p["Port"]), anyToString(p["Remarks"])
		user, pass, cert = anyToString(p["Username"]), anyToString(p["Password"]), anyToString(p["Cert"])
		q = url.Values{"sni": {anyToString(p["Sni"])}, "alpn": {anyToString(p["Alpn"])}, "path": {anyToString(extra["MasquePath"])}, "pcs": {anyToString(p["CertSha"])}}
	} else {
		if u.User == nil {
			return nil, invalid
		}
		user = u.User.Username()
		pass, _ = u.User.Password()
		host, port, err = linkHostAndPort(u, 443)
		if err != nil {
			return nil, invalid
		}
		tag = u.Fragment
	}
	endpoint := map[string]any{"server": host, "server_port": port}
	if err = NormalizeServer(endpoint); err != nil || user == "" {
		return nil, invalid
	}
	host = endpoint["server"].(string)
	settings := map[string]any{"address": host, "port": port}
	stream := map[string]any{}
	security := q.Get("security")
	switch protocol {
	case "masque":
		if pass == "" || strings.Contains(user, ":") || security != "" && security != "tls" {
			return nil, invalid
		}
		security = "tls"
		path := q.Get("path")
		if path == "" {
			path = MasqueDefaultPath
		}
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?# \r\n\t") {
			return nil, invalid
		}
		if q.Get("alpn") == "" {
			q.Set("alpn", "h3")
		}
		if q.Get("alpn") != "h3" && q.Get("alpn") != "h2" {
			return nil, invalid
		}
		stream["network"] = "masque"
		auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
		stream["masqueSettings"] = map[string]any{"path": path, "headers": map[string]string{"Authorization": "Basic " + auth}}
	case "vless":
		encryption := q.Get("encryption")
		if encryption == "" {
			encryption = "none"
		}
		settings["id"], settings["encryption"] = user, encryption
		if q.Get("flow") != "" {
			settings["flow"] = q.Get("flow")
		}
		switch q.Get("type") {
		case "xhttp", "splithttp":
			options := map[string]any{"path": q.Get("path"), "mode": q.Get("mode"), "host": q.Get("host")}
			if raw := q.Get("extra"); raw != "" {
				// Restrict CDN download settings to the shape emitted by xhttpCDNExtra.
				var extra struct {
					Download struct {
						Address  string `json:"address"`
						Port     uint16 `json:"port"`
						Network  string `json:"network"`
						Security string `json:"security"`
						TLS      struct {
							ServerName  string `json:"serverName"`
							Fingerprint string `json:"fingerprint"`
						} `json:"tlsSettings"`
						XHTTP struct {
							Path string `json:"path"`
							Host string `json:"host"`
						} `json:"xhttpSettings"`
					} `json:"downloadSettings"`
				}
				decoder := json.NewDecoder(strings.NewReader(raw))
				decoder.DisallowUnknownFields()
				if !json.Valid([]byte(raw)) || decoder.Decode(&extra) != nil {
					return nil, invalid
				}
				d := extra.Download
				if d.Network != "xhttp" || d.Security != "tls" || d.Port == 0 || d.Address == "" || d.TLS.ServerName != d.Address || d.XHTTP.Host != d.Address {
					return nil, invalid
				}
				options["extra"] = extra
			}
			stream["network"], stream["xhttpSettings"] = "xhttp", options
		case "", "tcp", "raw":
			if encryption == "none" {
				return nil, invalid
			}
			stream["network"] = "tcp"
		default:
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	switch security {
	case "", "none":
		if settings["encryption"] == "none" {
			return nil, invalid
		}
		stream["security"] = "none"
	case "reality":
		if q.Get("pbk") == "" || q.Get("sni") == "" {
			return nil, invalid
		}
		fp := q.Get("fp")
		if fp == "" {
			fp = "chrome"
		}
		stream["security"] = "reality"
		reality := map[string]any{"serverName": q.Get("sni"), "fingerprint": fp, "publicKey": q.Get("pbk"), "shortId": q.Get("sid"), "spiderX": q.Get("spx")}
		if pqv := q.Get("pqv"); pqv != "" {
			reality["mldsa65Verify"] = pqv
		}
		stream["realitySettings"] = reality
	case "tls":
		tls := map[string]any{"serverName": q.Get("sni")}
		if alpn := q.Get("alpn"); alpn != "" {
			tls["alpn"] = strings.Split(alpn, ",")
		}
		if fp := q.Get("fp"); fp != "" && fp != "none" {
			tls["fingerprint"] = fp
		}
		if cert != "" {
			if parseLeafCert(cert) == nil {
				return nil, invalid
			}
			tls["certificates"] = []any{map[string]any{"usage": "verify", "certificate": strings.Split(strings.TrimSpace(cert), "\n")}}
			tls["disableSystemRoot"] = true
		} else if pin := q.Get("pcs"); pin != "" {
			_, normalized, ok := decodePinnedPeerCertSha256Hex(pinnedPeerCertSha256ForLink(pin))
			if !ok {
				return nil, invalid
			}
			tls["pinnedPeerCertSha256"] = normalized
		} else if queryFlag(q, "allowInsecure", "insecure", "allow_insecure") {
			return nil, errors.New("a trusted TLS certificate or fingerprint is required")
		}
		stream["security"], stream["tlsSettings"] = "tls", tls
	default:
		return nil, invalid
	}
	return map[string]any{"protocol": protocol, "tag": linkTag(tag, q, protocol, host, port, 0), "settings": settings, "streamSettings": stream}, nil
}

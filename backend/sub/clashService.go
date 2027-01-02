package sub

import (
	"errors"
	"strconv"
	"strings"

	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util"

	"gopkg.in/yaml.v3"
)

var ErrNoClashNodes = errors.New("没有可导出的 Clash 节点，请检查节点与订阅格式是否兼容。 / No compatible Clash nodes.")

type ClashService struct {
	service.SettingService
	JsonService
	LinkService
}

const basicClashConfig = `mixed-port: 7890
allow-lan: false
mode: rule
log-level: info
external-controller: 127.0.0.1:9090
tun:
  enable: true
  stack: system
  auto-route: true
  auto-detect-interface: true
  dns-hijack:
    - any:53
dns:
  enable: true
  ipv6: false
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  default-nameserver:
    - 8.8.8.8
    - 1.1.1.1
  nameserver:
    - https://doh.pub/dns-query
    - https://1.0.0.1/dns-query
  fallback:
    - tcp://9.9.9.9:53
  fake-ip-filter:
    - "*.lan"
    - localhost
    - "*.local"
rules:
  - GEOIP,Private,DIRECT
  - MATCH,Proxy
  - MATCH,REJECT
`

const ProxyGroups = `- name: Proxy
  type: select
  proxies: []
- name: Auto
  type: url-test
  proxies: []
  url: http://www.gstatic.com/generate_204
  interval: 300
  tolerance: 50
`

func (s *ClashService) GetClash(subId string) (*string, []string, error) {

	client, inDatas, err := s.getData(subId)
	if err != nil {
		return nil, nil, err
	}

	outbounds, _, err := s.getOutbounds(client.Config, inDatas, localLinks(client.Links))
	if err != nil {
		return nil, nil, err
	}

	extOutbounds, _ := s.LinkService.GetExternalOutbounds(&client.Links)
	*outbounds = append(*outbounds, extOutbounds...)

	basicConfig, err := s.getClashConfig()
	if err != nil || len(basicConfig) == 0 {
		basicConfig = basicClashConfig
	}

	resultStr, err := s.ConvertToClashMeta(outbounds, basicConfig)
	if err != nil {
		return nil, nil, err
	}

	updateInterval, _ := s.SettingService.GetSubUpdates()
	headers := util.GetHeaders(client, updateInterval)

	return &resultStr, headers, nil
}

func (s *ClashService) getClashConfig() (string, error) {
	subClashExt, err := s.SettingService.GetSubClashExt()
	if err != nil {
		return "", err
	}

	return subClashExt, nil
}

func (s *ClashService) ConvertToClashMeta(outbounds *[]map[string]interface{}, basicConfig string) (string, error) {
	var proxies []interface{}
	used := map[string]bool{"Proxy": true, "Auto": true, "DIRECT": true, "REJECT": true, "GLOBAL": true}
	proxyTags := make([]string, 0)
	for _, obMap := range *outbounds {

		t, _ := obMap["type"].(string)
		if t == "selector" || t == "urltest" || t == "direct" {
			continue
		}

		proxy := make(map[string]interface{})
		proxy["type"] = t

		server, _ := obMap["server"].(string)
		// mihomo expects bare IPv6 literals; brackets or embedded quotes break it.
		proxy["server"] = strings.Trim(server, "[]")

		proxy["port"] = obMap["server_port"]

		switch t {
		case "vmess", "vless", "tuic":
			proxy["uuid"] = obMap["uuid"]
			if t == "vmess" {
				proxy["alterId"] = 0
				if id := obMap["alter_id"]; id != nil {
					proxy["alterId"] = id
				}
				cipher, _ := obMap["security"].(string)
				if cipher == "" {
					cipher = "auto"
				}
				proxy["cipher"] = cipher
			}
			if t == "vless" {
				switch network := obMap["network"].(type) {
				case nil:
					proxy["udp"] = true
				case string:
					proxy["udp"] = network == "" || network == "udp"
				case []any:
					for _, n := range network {
						if n == "udp" {
							proxy["udp"] = true
							break
						}
					}
				}
				if enc, _ := obMap["packet_encoding"].(string); enc == "xudp" || enc == "packetaddr" {
					proxy["packet-encoding"] = enc
				}
				if flow, ok := obMap["flow"].(string); ok {
					proxy["flow"] = flow
				}
			}
			if t == "tuic" {
				if mode, ok := obMap["udp_relay_mode"].(string); ok && mode != "" {
					proxy["udp-relay-mode"] = mode
				}
				proxy["password"] = obMap["password"]
				if congestion_control, ok := obMap["congestion_control"].(string); ok {
					proxy["congestion-controller"] = congestion_control
				}
			}
		case "trojan":
			proxy["password"] = obMap["password"]
		case "socks", "http":
			if t == "socks" {
				if version, _ := obMap["version"].(string); version != "" && version != "5" {
					continue
				}
				proxy["type"] = "socks5"
			}
			proxy["username"] = obMap["username"]
			proxy["password"] = obMap["password"]
		case "hysteria", "hysteria2":
			if obMap["up_mbps"] != nil {
				proxy["up"] = obMap["up_mbps"]
			}
			if obMap["down_mbps"] != nil {
				proxy["down"] = obMap["down_mbps"]
			}
			if t == "hysteria" {
				proxy["auth-str"] = obMap["auth_str"]
				if obfs, ok := obMap["obfs"].(string); ok {
					proxy["obfs"] = obfs
				}
			} else {
				proxy["password"] = obMap["password"]
				if obfs, ok := obMap["obfs"].(map[string]interface{}); ok {
					proxy["obfs"] = obfs["type"]
					proxy["obfs-password"] = obfs["password"]
					if obfs["type"] == "gecko" {
						if v, ok := obfs["min_packet_size"]; ok {
							proxy["obfs-min-packet-size"] = v
						}
						if v, ok := obfs["max_packet_size"]; ok {
							proxy["obfs-max-packet-size"] = v
						}
					}
				}
			}

			if portLists := util.StringList(obMap["server_ports"]); len(portLists) > 0 {
				proxy["ports"] = strings.ReplaceAll(strings.Join(portLists, ","), ":", "-")
				if v, ok := obMap["hop_interval"].(string); ok {
					if n, e := strconv.Atoi(strings.TrimSuffix(v, "s")); e == nil {
						proxy["hop-interval"] = n
					}
				}
			}
		case "anytls":
			proxy["password"] = obMap["password"]
		case "shadowsocks":
			proxy["type"] = "ss"
			proxy["cipher"] = obMap["method"]
			proxy["password"] = obMap["password"]
			if util.InboundNetwork(obMap["network"]) != "tcp" {
				proxy["udp"] = true
			}
			if uot, _ := obMap["udp_over_tcp"].(map[string]any); obMap["udp_over_tcp"] == true || uot["enabled"] == true {
				proxy["udp-over-tcp"] = true
			}
		default:
			continue
		}

		// TLS params
		tls, _ := obMap["tls"].(map[string]any)
		isTls := tls["enabled"] == true
		if isTls {
			proxy["tls"] = true
			if alpn := util.StringList(tls["alpn"]); len(alpn) > 0 {
				proxy["alpn"] = alpn
			} else if t == "hysteria" {
				proxy["alpn"] = []string{"hysteria"}
			} else if t == "tuic" || t == "hysteria2" {
				proxy["alpn"] = []string{"h3"}
			}
			// Add reality if exists
			if reality, ok := tls["reality"].(map[string]interface{}); ok && reality["enabled"] == true {
				reality_opts := make(map[string]interface{})
				if pbk, ok := reality["public_key"].(string); ok {
					reality_opts["public-key"] = pbk
				}
				if sid, ok := reality["short_id"].(string); ok {
					reality_opts["short-id"] = sid
				}
				proxy["reality-opts"] = reality_opts
			}
			if utls, ok := tls["utls"].(map[string]interface{}); ok {
				if enabled, ok := utls["enabled"].(bool); ok && enabled {
					if fp, ok := utls["fingerprint"].(string); ok {
						proxy["client-fingerprint"] = fp
					}
				}
			}
			if sni, ok := tls["server_name"].(string); ok {
				if t == "vless" || t == "vmess" {
					proxy["servername"] = sni
				} else {
					proxy["sni"] = sni
				}
			}
			if insecure, ok := tls["insecure"].(bool); ok && insecure {
				proxy["skip-cert-verify"] = insecure
			}
			if certificate := util.CertPEMFromTLS(tls); certificate != "" {
				if fp := util.CertSha256Hex(certificate); fp != "" {
					proxy["fingerprint"] = fp
				}
				// Clients without fingerprint support (Shadowrocket, Stash) cannot
				// validate a self-signed certificate; mihomo still enforces the pin.
				if util.CertIsSelfSigned(certificate) {
					proxy["skip-cert-verify"] = true
				}
			}
			// ech outbounds
			if ech, ok := tls["ech"].(map[string]any); ok && ech["enabled"] == true {
				lines := util.StringList(ech["config"])
				if len(lines) >= 2 && strings.HasPrefix(lines[0], "-----BEGIN") {
					lines = lines[1 : len(lines)-1]
				}
				if len(lines) > 0 {
					proxy["ech-opts"] = map[string]any{"enable": true, "config": strings.Join(lines, "")}
				}
			}
		}

		// Transport if exist
		if transport, ok := obMap["transport"].(map[string]interface{}); ok {
			tt, _ := transport["type"].(string)
			switch tt {
			case "http":
				paths := util.StringList(transport["path"])
				hosts := util.StringList(transport["host"])
				opts := map[string]any{}
				if isTls {
					proxy["network"] = "h2"
					if len(paths) > 0 {
						opts["path"] = paths[0]
					}
					if len(hosts) > 0 {
						opts["host"] = hosts
					}
					proxy["h2-opts"] = opts
				} else {
					proxy["network"] = "http"
					if len(paths) > 0 {
						opts["path"] = paths
					}
					if len(hosts) > 0 {
						opts["headers"] = map[string]any{"Host": hosts}
					}
					proxy["http-opts"] = opts
				}
			case "ws", "httpupgrade":
				proxy["network"] = "ws"
				wsOpts := make(map[string]interface{})
				if path, ok := transport["path"].(string); ok {
					wsOpts["path"] = path
				}
				wsHeaders := make(map[string]interface{})
				if headers, ok := transport["headers"].(map[string]interface{}); ok {
					for k, v := range headers {
						if arr, ok := v.([]interface{}); ok {
							if len(arr) > 0 {
								wsHeaders[k] = arr[0]
							}
						} else {
							wsHeaders[k] = v
						}
					}
				}
				if _, hasHost := wsHeaders["Host"]; !hasHost {
					if host, ok := transport["host"].(string); ok && host != "" {
						wsHeaders["Host"] = host
					} else if isTls {
						if sni, ok := tls["server_name"].(string); ok && sni != "" {
							wsHeaders["Host"] = sni
						}
					}
				}
				if len(wsHeaders) > 0 {
					wsOpts["headers"] = wsHeaders
				}
				if n := transport["max_early_data"]; n != nil {
					wsOpts["max-early-data"] = n
				}
				if ed, ok := transport["early_data_header_name"].(string); ok {
					wsOpts["early-data-header-name"] = ed
				}
				if tt == "httpupgrade" {
					wsOpts["v2ray-http-upgrade"] = true
				}
				proxy["ws-opts"] = wsOpts
			case "grpc":
				proxy["network"] = "grpc"
				grpcOpts := make(map[string]interface{})
				if service_name, ok := transport["service_name"].(string); ok {
					grpcOpts["grpc-service-name"] = service_name
				}
				proxy["grpc-opts"] = grpcOpts
			}
		}

		// Multiplex
		if mux, ok := obMap["multiplex"].(map[string]interface{}); ok {
			if enabled, ok := mux["enabled"].(bool); ok && enabled {
				smux := make(map[string]interface{})
				smux["enabled"] = true
				if protocol, ok := mux["protocol"].(string); ok {
					smux["protocol"] = protocol
				}
				if _, ok := mux["max_connections"].(float64); ok {
					smux["max-connections"] = mux["max_connections"]
				}
				if _, ok := mux["min_streams"].(float64); ok {
					smux["min-streams"] = mux["min_streams"]
				}
				if _, ok := mux["max_streams"].(float64); ok {
					smux["max-streams"] = mux["max_streams"]
				}
				if _, ok := mux["padding"].(bool); ok {
					smux["padding"] = mux["padding"]
				}
				if brutal, ok := mux["brutal"].(map[string]interface{}); ok {
					if enabled, ok := brutal["enabled"].(bool); ok && enabled {
						brutalOpts := make(map[string]interface{})
						brutalOpts["enabled"] = true
						if _, ok := brutal["up_mbps"].(float64); ok {
							brutalOpts["up"] = brutal["up_mbps"]
						}
						if _, ok := brutal["down_mbps"].(float64); ok {
							brutalOpts["down"] = brutal["down_mbps"]
						}
						smux["brutal-opts"] = brutalOpts
					}
				}
				proxy["smux"] = smux
			}
		}

		name, _ := obMap["tag"].(string)
		name = uniqueTag(name, used)
		proxy["name"] = name
		proxies = append(proxies, proxy)
		proxyTags = append(proxyTags, name)
	}

	// Merge proxies and proxy groups if exist
	var output map[string]interface{}
	err := yaml.Unmarshal([]byte(basicConfig), &output)
	if err != nil {
		logger.Error(err.Error())
		return "", err
	}
	if output == nil {
		return "", ErrNoClashNodes
	}
	if len(proxies) == 0 {
		configured, _ := output["proxies"].([]any)
		providers, _ := output["proxy-providers"].(map[string]any)
		if len(configured) == 0 && len(providers) == 0 {
			return "", ErrNoClashNodes
		}
	}

	if p, ok := output["proxies"].([]interface{}); ok {
		output["proxies"] = append(p, proxies...)
	} else {
		output["proxies"] = proxies
	}

	pgSlice, _ := output["proxy-groups"].([]interface{})

	noDefGrp, _ := s.SettingService.GetSubClashNoDefGrp()
	sprtAll, _ := s.SettingService.GetSubClashSprtAll()

	if !noDefGrp {
		var proxyGroups []map[string]interface{}
		if err := yaml.Unmarshal([]byte(ProxyGroups), &proxyGroups); err != nil {
			return "", err
		}
		proxyGroups[1]["proxies"] = proxyTags
		proxyGroups[0]["proxies"] = append([]string{proxyGroups[1]["name"].(string)}, proxyTags...)
		if hasGroupNamed(pgSlice, "Auto") {
			proxyGroups = proxyGroups[:1]
			proxyGroups[0]["proxies"] = proxyTags
		}
		if pg, ok := output["proxy-groups"].([]interface{}); ok {
			for _, item := range pg {
				if g, ok := item.(map[string]interface{}); ok {
					proxyGroups = append(proxyGroups, g)
				}
			}
			output["proxy-groups"] = proxyGroups
		} else {
			output["proxy-groups"] = proxyGroups
		}
	}

	if sprtAll {
		if list, ok := output["proxy-groups"].([]map[string]interface{}); ok {
			for _, group := range list {
				proxies, ok := group["proxies"].([]interface{})
				if !ok {
					continue
				}
				newProxies := make([]interface{}, 0, len(proxies))
				for _, p := range proxies {
					if name, ok := p.(string); ok && strings.EqualFold(name, "all") {
						for _, tag := range proxyTags {
							newProxies = append(newProxies, tag)
						}
					} else {
						newProxies = append(newProxies, p)
					}
				}
				group["proxies"] = newProxies
			}
		}
	}

	result, err := yaml.Marshal(output)
	if err != nil {
		return "", err
	}
	return string(result), nil
}

func hasGroupNamed(pg interface{}, name string) bool {
	list, ok := pg.([]interface{})
	if !ok {
		return false
	}
	for _, item := range list {
		group, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if gname, ok := group["name"].(string); ok && gname == name {
			return true
		}
	}
	return false
}

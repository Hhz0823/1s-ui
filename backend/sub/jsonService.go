package sub

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util"
)

const defaultJson = `
{
  "inbounds": [
    {
      "type": "tun",
      "address": [
				"172.19.0.1/30",
				"fdfe:dcba:9876::1/126"
			],
      "mtu": 9000,
      "auto_route": true,
      "strict_route": false,
      "endpoint_independent_nat": false,
      "platform": {
        "http_proxy": {
          "enabled": true,
          "server": "127.0.0.1",
          "server_port": 2080
        }
      }
    },
    {
      "type": "mixed",
      "listen": "127.0.0.1",
      "listen_port": 2080,
      "users": []
    }
  ]
}
`

type JsonService struct {
	service.SettingService
	LinkService
}

func (j *JsonService) GetJson(subId string, format string) (*string, []string, error) {
	var jsonConfig map[string]interface{}

	client, inDatas, err := j.getData(subId)
	if err != nil {
		return nil, nil, err
	}

	outbounds, outTags, err := j.getOutbounds(client.Config, inDatas, localLinks(client.Links))
	if err != nil {
		return nil, nil, err
	}

	external, tags := j.LinkService.GetExternalOutbounds(&client.Links)
	*outbounds = append(*outbounds, external...)
	*outTags = append(*outTags, tags...)

	// sing-box rejects a config whose urltest group is empty ("missing
	// tags"), so a client with no usable node gets a message instead.
	if len(*outTags) == 0 {
		return nil, nil, ErrNoSingBoxNodes
	}

	used := map[string]bool{"auto": true, "proxy": true, "direct": true}
	for i, tag := range *outTags {
		name := uniqueTag(tag, used)
		(*outTags)[i], (*outbounds)[i]["tag"] = name, name
	}
	j.addDefaultOutbounds(outbounds, outTags)

	err = json.Unmarshal([]byte(defaultJson), &jsonConfig)
	if err != nil {
		return nil, nil, err
	}

	jsonConfig["outbounds"] = outbounds

	// Add other objects from settings
	if err = j.addOthers(&jsonConfig); err != nil {
		return nil, nil, err
	}

	result, err := json.MarshalIndent(jsonConfig, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	resultStr := string(result)

	updateInterval, _ := j.SettingService.GetSubUpdates()
	headers := util.GetHeaders(client, updateInterval)

	return &resultStr, headers, nil
}

func (j *JsonService) getData(subId string) (*model.Client, []*model.Inbound, error) {
	db := database.GetDB()
	client := &model.Client{}
	err := db.Model(model.Client{}).Where("enable = true and name = ?", subId).First(client).Error
	if err != nil {
		return nil, nil, err
	}
	var clientInbounds []uint
	err = json.Unmarshal(client.Inbounds, &clientInbounds)
	if err != nil {
		return nil, nil, err
	}
	var inbounds []*model.Inbound
	err = db.Model(model.Inbound{}).Preload("Tls").Where("id in ?", clientInbounds).Find(&inbounds).Error
	if err != nil {
		return nil, nil, err
	}
	return client, inbounds, nil
}

// ErrNoSingBoxNodes means none of a client's nodes can run in sing-box.
var ErrNoSingBoxNodes = errors.New("这个用户没有 sing-box 能用的节点：当前订阅不含兼容的 sing-box 出站。MASQUE、XHTTP 或 VLESS Encryption 请使用支持相应协议的 Xray 客户端。\n" +
	"No compatible sing-box outbounds. Use a compatible Xray client for MASQUE, XHTTP or VLESS Encryption.")

// localLinks maps an inbound tag to the client's share links for it.
func localLinks(raw json.RawMessage) map[string][]string {
	var links []Link
	if json.Unmarshal(raw, &links) != nil {
		return nil
	}
	result := map[string][]string{}
	for _, link := range links {
		if link.Type == "local" && link.Uri != "" {
			result[link.Remark] = append(result[link.Remark], link.Uri)
		}
	}
	return result
}

func (j *JsonService) getOutbounds(clientConfig json.RawMessage, inbounds []*model.Inbound, links map[string][]string) (*[]map[string]interface{}, *[]string, error) {
	var outbounds []map[string]interface{}
	var configs map[string]interface{}
	var outTags []string

	err := json.Unmarshal(clientConfig, &configs)
	if err != nil {
		return nil, nil, err
	}
	var shared []*model.Inbound
	for _, inData := range inbounds {
		// Legacy relay pools store only the user's share link, like Xray inbounds.
		if inData.RuntimeCore() == model.CoreTypeXray || len(inData.OutJson) < 5 {
			shared = append(shared, inData)
			continue
		}
		var outbound map[string]interface{}
		err = json.Unmarshal(inData.OutJson, &outbound)
		if err != nil || outbound == nil {
			continue
		}
		protocol, _ := outbound["type"].(string)
		if protocol == "" || protocol != inData.Type {
			continue
		}

		// Shadowsocks
		if protocol == "shadowsocks" {
			var userPass []string
			var inbOptions map[string]interface{}
			err = json.Unmarshal(inData.Options, &inbOptions)
			if err != nil {
				return nil, nil, err
			}
			method, _ := inbOptions["method"].(string)
			if strings.HasPrefix(method, "2022") {
				inbPass, _ := inbOptions["password"].(string)
				userPass = append(userPass, inbPass)
			}
			key := "shadowsocks"
			if method == "2022-blake3-aes-128-gcm" {
				key = "shadowsocks16"
			}
			userConfig, _ := configs[key].(map[string]interface{})
			pass, _ := userConfig["password"].(string)
			// Single-user 2022 inbounds take the server key alone.
			if pass != "" || len(userPass) == 0 {
				userPass = append(userPass, pass)
			}
			outbound["password"] = strings.Join(userPass, ":")
		} else { // Other protocols
			config, _ := configs[protocol].(map[string]interface{})
			if config == nil {
				for _, key := range util.AccountKeys(protocol, inData.RuntimeCore()) {
					if config, _ = configs[key].(map[string]interface{}); config != nil {
						break
					}
				}
			}
			for key, value := range config {
				if key == "name" || key == "alterId" || (key == "flow" && inData.TlsId == 0) {
					continue
				}
				outbound[key] = value
			}
		}

		var addrs []map[string]any
		if len(inData.Addrs) > 0 && json.Unmarshal(inData.Addrs, &addrs) != nil {
			continue
		}
		tag, _ := outbound["tag"].(string)
		if tag == "" {
			tag = inData.Tag
		}
		if len(addrs) == 0 {
			addrs = []map[string]any{nil}
		}
		for index, addr := range addrs {
			node := maps.Clone(outbound)
			name := tag
			if addr != nil {
				if host, _ := addr["server"].(string); strings.TrimSpace(host) != "" {
					node["server"] = host
				}
				if port := addr["server_port"]; port != nil {
					node["server_port"] = port
				}
				if override, ok := addr["tls"].(map[string]any); ok {
					// Each address owns its TLS overrides, including the SNI and trust settings.
					base, _ := outbound["tls"].(map[string]any)
					own := make(map[string]any, len(base)+len(override))
					maps.Copy(own, base)
					maps.Copy(own, override)
					node["tls"] = own
				}
				remark, _ := addr["remark"].(string)
				name = fmt.Sprintf("%d.%s%s", index+1, tag, remark)
			}
			if util.NormalizeServer(node) != nil {
				continue
			}
			node["tag"] = name
			util.NormalizeSingBoxOutbound(node)
			if protocol == "mixed" {
				j.pushMixed(&outbounds, &outTags, node)
			} else {
				outTags = append(outTags, name)
				outbounds = append(outbounds, node)
			}
		}
	}
	// Xray nodes sing-box can dial (REALITY or TLS over TCP, WebSocket or
	// gRPC); XHTTP and VLESS Encryption links fail to convert and are left out.
	used := map[string]bool{}
	for _, tag := range outTags {
		used[tag] = true
	}
	for _, in := range shared {
		var chain string
		if in.Tls != nil {
			var server map[string]any
			if json.Unmarshal(in.Tls.Server, &server) == nil {
				chain = strings.Join(util.StringList(server["certificate"]), "\n")
			}
		}
		for _, uri := range util.PreferNativeLinks(slices.Values(links[in.Tag])) {
			outbound, tag, err := util.GetOutboundWithCertificate(uri, 0, chain)
			if err != nil || tag == "" {
				continue
			}
			tag = uniqueTag(tag, used)
			(*outbound)["tag"] = tag
			outTags = append(outTags, tag)
			outbounds = append(outbounds, *outbound)
		}
	}
	for _, outbound := range outbounds {
		service.CFOutbound(outbound)
	}
	return &outbounds, &outTags, nil
}

func uniqueTag(tag string, used map[string]bool) string {
	result := tag
	for n := 2; used[result]; n++ {
		result = fmt.Sprintf("%s-%d", tag, n)
	}
	used[result] = true
	return result
}

func (j *JsonService) addDefaultOutbounds(outbounds *[]map[string]interface{}, outTags *[]string) {
	outbound := []map[string]interface{}{
		{
			"outbounds": append([]string{"auto", "direct"}, *outTags...),
			"tag":       "proxy",
			"type":      "selector",
		},
		{
			"tag":       "auto",
			"type":      "urltest",
			"outbounds": outTags,
			"url":       "http://www.gstatic.com/generate_204",
			"interval":  "10m",
			"tolerance": 50,
		},
		{
			"type": "direct",
			"tag":  "direct",
		},
	}
	*outbounds = append(outbound, *outbounds...)
}

func (j *JsonService) addOthers(jsonConfig *map[string]interface{}) error {
	rules_start := []interface{}{
		map[string]interface{}{
			"action": "sniff",
		},
		map[string]interface{}{
			"clash_mode": "Direct",
			"action":     "route",
			"outbound":   "direct",
		},
	}
	rules_end := []interface{}{
		map[string]interface{}{
			"clash_mode": "Global",
			"action":     "route",
			"outbound":   "proxy",
		},
	}
	route := map[string]interface{}{
		"auto_detect_interface": true,
		"final":                 "proxy",
		"rules":                 rules_start,
	}

	othersStr, err := j.SettingService.GetSubJsonExt()
	if err != nil {
		return err
	}
	if len(othersStr) == 0 {
		(*jsonConfig)["route"] = route
		return nil
	}
	var othersJson map[string]interface{}
	err = json.Unmarshal([]byte(othersStr), &othersJson)
	if err != nil {
		return err
	}
	if _, ok := othersJson["log"]; ok {
		(*jsonConfig)["log"] = othersJson["log"]
	}
	if _, ok := othersJson["dns"]; ok {
		(*jsonConfig)["dns"] = othersJson["dns"]
	}
	if _, ok := othersJson["inbounds"]; ok {
		(*jsonConfig)["inbounds"] = othersJson["inbounds"]
	}
	if _, ok := othersJson["experimental"]; ok {
		(*jsonConfig)["experimental"] = othersJson["experimental"]
	}
	if _, ok := othersJson["rule_set"]; ok {
		route["rule_set"] = othersJson["rule_set"]
	}
	if settingRules, ok := othersJson["rules"].([]interface{}); ok {
		rules := append(rules_start, settingRules...)
		route["rules"] = append(rules, rules_end...)
	}
	if defaultDomainResolver, ok := othersJson["default_domain_resolver"].(string); ok {
		route["default_domain_resolver"] = defaultDomainResolver
	}
	(*jsonConfig)["route"] = route

	return nil
}

func (j *JsonService) pushMixed(outbounds *[]map[string]interface{}, outTags *[]string, out map[string]interface{}) {
	socksOut := make(map[string]interface{}, 1)
	httpOut := make(map[string]interface{}, 1)
	for key, value := range out {
		socksOut[key] = value
		httpOut[key] = value
	}
	socksTag := fmt.Sprintf("%s-socks", out["tag"])
	httpTag := fmt.Sprintf("%s-http", out["tag"])
	socksOut["type"] = "socks"
	httpOut["type"] = "http"
	socksOut["tag"] = socksTag
	httpOut["tag"] = httpTag
	*outbounds = append(*outbounds, socksOut, httpOut)
	*outTags = append(*outTags, socksTag, httpTag)
}

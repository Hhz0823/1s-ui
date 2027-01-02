package service

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/tsubasa"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/proxyprobe"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	M "github.com/sagernet/sing/common/metadata"
	"gorm.io/gorm"
)

const (
	proxyClientMaxSubscriptions = 50
	proxyClientSubscriptionMax  = util.MaxSubscriptionSize
	// Airports serve share links to v2rayN; other agents may get Clash YAML.
	proxyClientDefaultUserAgent = "v2rayN/7.13.8"
)

// ProxyClientSubscriptionInput saves a subscription; an empty URL keeps the
// stored one (the page never receives it in full on remote devices).
type ProxyClientSubscriptionInput struct {
	Id          uint   `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	UserAgent   string `json:"user_agent"`
	AutoUpdate  int    `json:"auto_update"`
	Enabled     *bool  `json:"enabled"`
	ProxyUpdate bool   `json:"proxy_update"`
}

// SaveSubscription adds or changes a subscription and fetches its nodes.
func (s *ProxyClientService) SaveSubscription(input ProxyClientSubscriptionInput) (*ProxyClientState, error) {
	db := database.GetDB()
	subscription := model.ProxyClientSubscription{Enabled: true, CreatedAt: time.Now().Unix()}
	if input.Id != 0 {
		if err := db.Where("id = ?", input.Id).First(&subscription).Error; err != nil {
			return nil, common.NewError("subscription not found")
		}
	} else {
		var count int64
		db.Model(&model.ProxyClientSubscription{}).Count(&count)
		if count >= proxyClientMaxSubscriptions {
			return nil, common.NewErrorf("at most %d subscriptions", proxyClientMaxSubscriptions)
		}
	}
	if link := strings.TrimSpace(input.URL); link != "" {
		parsed, err := url.Parse(link)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || len(link) > 2048 {
			return nil, common.NewError("subscription URL must be an http:// or https:// address")
		}
		subscription.URL = link
	}
	if subscription.URL == "" {
		return nil, common.NewError("subscription URL is required")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		if parsed, err := url.Parse(subscription.URL); err == nil {
			name = parsed.Hostname()
		}
	}
	if len([]rune(name)) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, common.NewError("subscription name must be at most 80 characters")
	}
	if input.AutoUpdate < 0 || input.AutoUpdate > 24*30 {
		return nil, common.NewError("auto update must be 0-720 hours")
	}
	userAgent := strings.TrimSpace(input.UserAgent)
	if len(userAgent) > 128 || strings.IndexFunc(userAgent, unicode.IsControl) >= 0 {
		return nil, common.NewError("invalid user agent")
	}
	subscription.Name, subscription.UserAgent, subscription.AutoUpdate = name, userAgent, input.AutoUpdate
	subscription.ProxyUpdate = input.ProxyUpdate
	if input.Enabled != nil {
		subscription.Enabled = *input.Enabled
	}
	if err := db.Save(&subscription).Error; err != nil {
		return nil, err
	}
	if subscription.Enabled {
		if err := s.updateSubscription(subscription.Id); err != nil {
			state, stateErr := s.State()
			if stateErr != nil {
				return nil, stateErr
			}
			// Saved; the error is on the subscription for the page to show.
			return state, nil
		}
	}
	return s.State()
}

// DeleteSubscription removes a subscription and its nodes.
func (s *ProxyClientService) DeleteSubscription(id uint) (*ProxyClientState, error) {
	db := database.GetDB()
	proxyClientMu.Lock()
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("subscription_id = ?", id).Delete(&model.ProxyClientNode{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&model.ProxyClientSubscription{}).Error
	})
	proxyClientMu.Unlock()
	if err != nil {
		return nil, err
	}
	s.reapplyIfNodesChanged()
	return s.State()
}

// UpdateSubscriptions fetches one subscription (id) or every enabled one (0).
func (s *ProxyClientService) UpdateSubscriptions(id uint) (*ProxyClientState, error) {
	db := database.GetDB()
	var subscriptions []model.ProxyClientSubscription
	query := db.Order("id ASC")
	if id != 0 {
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("enabled = ?", true)
	}
	if err := query.Find(&subscriptions).Error; err != nil {
		return nil, err
	}
	if id != 0 && len(subscriptions) == 0 {
		return nil, common.NewError("subscription not found")
	}
	var failures []string
	for _, subscription := range subscriptions {
		if err := s.lifetime().Err(); err != nil {
			return nil, err
		}
		if err := s.updateSubscription(subscription.Id); err != nil {
			failures = append(failures, subscription.Name+": "+err.Error())
		}
	}
	if id != 0 && len(failures) > 0 {
		return nil, common.NewError(failures[0])
	}
	return s.State()
}

// UpdateDueSubscriptions refreshes subscriptions whose auto-update time
// passed; the cron job calls it.
func (s *ProxyClientService) UpdateDueSubscriptions(now time.Time) {
	var subscriptions []model.ProxyClientSubscription
	if err := database.GetDB().Where("enabled = ? AND auto_update > 0", true).Find(&subscriptions).Error; err != nil {
		return
	}
	for _, subscription := range subscriptions {
		if s.lifetime().Err() != nil {
			return
		}
		if now.Unix()-subscription.UpdatedAt < int64(subscription.AutoUpdate)*3600 {
			continue
		}
		if err := s.updateSubscription(subscription.Id); err != nil {
			logger.Warning("update subscription ", subscription.Name, ": ", err)
		}
	}
}

func (s *ProxyClientService) updateSubscription(id uint) error {
	db := database.GetDB()
	var subscription model.ProxyClientSubscription
	if err := db.Where("id = ?", id).First(&subscription).Error; err != nil {
		return err
	}
	body, header, err := fetchProxyClientSubscription(s.lifetime(), subscription)
	if canceled := s.lifetime().Err(); canceled != nil {
		return canceled
	}
	var nodes []parsedClientNode
	if err == nil {
		nodes, err = parseProxyClientSubscription(body)
	}
	updates := map[string]any{"last_error": "", "updated_at": time.Now().Unix()}
	if err != nil {
		updates["last_error"] = truncate(err.Error(), 255)
	} else {
		updates["node_count"] = len(nodes)
		for key, value := range parseSubscriptionUserinfo(header.Get("Subscription-Userinfo")) {
			updates[key] = value
		}
	}
	// The download ran without a lock. Commit the metadata and nodes together
	// only while the same subscription and request settings still exist.
	proxyClientMu.Lock()
	saveErr := db.Transaction(func(tx *gorm.DB) error {
		current := tx.Model(&model.ProxyClientSubscription{}).
			Where("id = ? AND url = ? AND enabled = ? AND user_agent = ? AND proxy_update = ? AND updated_at = ?",
				id, subscription.URL, subscription.Enabled, subscription.UserAgent, subscription.ProxyUpdate, subscription.UpdatedAt).
			Updates(updates)
		if current.Error != nil {
			return current.Error
		}
		if current.RowsAffected == 0 {
			return common.NewError("subscription changed during refresh")
		}
		if err != nil {
			return nil
		}
		return replaceProxyClientNodes(tx, id, nodes)
	})
	proxyClientMu.Unlock()
	if saveErr != nil {
		return saveErr
	}
	if err != nil {
		return err
	}
	s.reapplyIfNodesChanged()
	return nil
}

// fetchProxyClientSubscription downloads a subscription, through the client
// proxy when the subscription asks for it and the proxy is running.
func fetchProxyClientSubscription(ctx context.Context, subscription model.ProxyClientSubscription) ([]byte, http.Header, error) {
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSHandshakeTimeout: 15 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if subscription.ProxyUpdate && corePtr != nil && corePtr.HasOutbound(proxyClientProxyTag) {
		dialer, err := corePtr.OutboundDialer(proxyClientProxyTag)
		if err == nil {
			transport.Proxy = nil
			transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, M.ParseSocksaddr(address))
			}
		}
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 45 * time.Second, CheckRedirect: util.SubscriptionRedirect}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, subscription.URL, nil)
	if err != nil {
		return nil, nil, err
	}
	userAgent := subscription.UserAgent
	if userAgent == "" {
		userAgent = proxyClientDefaultUserAgent
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, nil, fmt.Errorf("download failed: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("the subscription answered HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, proxyClientSubscriptionMax+1))
	if err != nil {
		return nil, nil, err
	}
	if len(body) > proxyClientSubscriptionMax {
		return nil, nil, errors.New("the subscription is too large")
	}
	return body, response.Header, nil
}

// parseSubscriptionUserinfo reads "upload=…; download=…; total=…; expire=…".
func parseSubscriptionUserinfo(value string) map[string]interface{} {
	result := map[string]interface{}{}
	for _, part := range strings.Split(value, ";") {
		key, number, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		parsed, err := strconv.ParseInt(strings.TrimSpace(number), 10, 64)
		if err != nil || parsed < 0 {
			continue
		}
		switch strings.ToLower(key) {
		case "upload", "download", "total", "expire":
			result[strings.ToLower(key)] = parsed
		}
	}
	return result
}

type parsedClientNode struct {
	name     string
	protocol string
	host     string
	port     int
	link     string
	outbound string
}

// Only explicit, single-outbound imports accept native Xray settings. Remote
// subscriptions cannot supply native runtime options, listeners or file paths.
func parseClientJSON(text string) ([]parsedClientNode, error) {
	var header struct {
		Protocol string
		Tag      string
	}
	if json.Unmarshal([]byte(text), &header) != nil {
		return nil, errors.New("invalid node JSON")
	}
	if header.Protocol == "" {
		return parseSingboxSubscription([]byte(text))
	}
	if !sharedXrayExits() {
		return nil, errors.New("native Xray nodes require integrated 1S-Core")
	}
	opt := `{"config":` + text + "}"
	spec, err := panelNativeExit(model.Outbound{Options: json.RawMessage(opt)})
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(map[string]any{"outbounds": []any{spec.config}})
	if err != nil || xengine.Validate(data) != nil {
		return nil, errors.New("invalid native Xray outbound settings")
	}
	server := spec.config["settings"].(map[string]any)
	for _, key := range []string{"servers", "vnext"} {
		if list, ok := server[key].([]any); ok && len(list) > 0 {
			server, _ = list[0].(map[string]any)
			break
		}
	}
	host, _ := server["address"].(string)
	port, _ := strconv.Atoi(fmt.Sprint(server["port"]))
	if len(host) == 0 || len(host) > 255 || strings.ContainsAny(host, " \t\r\n/@") || port < 1 || port > 65535 {
		return nil, errors.New("a proxy server address and port are required")
	}
	return []parsedClientNode{{name: truncate(strings.TrimSpace(header.Tag), 128), protocol: "xray-" + header.Protocol, host: host, port: port, outbound: opt}}, nil
}

func clientNativeExit(node model.ProxyClientNode) (xrayExitSpec, error) {
	if !sharedXrayExits() {
		return xrayExitSpec{}, errors.New("native Xray nodes require integrated 1S-Core")
	}
	spec, err := panelNativeExit(model.Outbound{Options: json.RawMessage(node.Outbound)})
	if err == nil {
		spec.config["tag"] = fmt.Sprintf("client-exit-%d", node.Id)
	}
	return spec, err
}

func clientXrayExits(db *gorm.DB) ([]map[string]any, error) {
	settings := loadProxyClientSettings(db)
	if !settings.Enabled {
		return nil, nil
	}
	var exits []map[string]any
	for _, node := range proxyClientSelectedNodes(db, settings) {
		if !strings.HasPrefix(node.Protocol, "xray-") {
			continue
		}
		spec, err := clientNativeExit(node)
		if err != nil {
			return nil, err
		}
		exits = append(exits, spec.config)
	}
	return exits, nil
}

// parseProxyClientSubscription reads share links (plain or base64) or a
// sing-box JSON config.
func parseProxyClientSubscription(body []byte) ([]parsedClientNode, error) {
	decoded := util.SubscriptionText(string(body))
	if decoded == "" {
		return nil, errors.New("the subscription is empty")
	}
	if strings.HasPrefix(decoded, "{") {
		return parseSingboxSubscription([]byte(decoded))
	}
	if strings.HasPrefix(decoded, "proxies:") || strings.Contains(decoded, "\nproxies:") {
		return nil, errors.New("this is a Clash subscription; use the v2rayN (share link) or sing-box subscription address")
	}
	nodes := parseClientLinks(decoded)
	if len(nodes) == 0 {
		return nil, errors.New("no supported nodes in the subscription")
	}
	return nodes, nil
}

func tsubasaClientNode(link, tag string) (parsedClientNode, error) {
	node, err := tsubasa.Parse(link)
	if err != nil {
		return parsedClientNode{}, err
	}
	if tag = strings.TrimSpace(tag); tag == "" {
		tag = node.Name
	}
	return parsedClientNode{name: tag, protocol: tsubasa.Scheme, host: node.Host, port: int(node.Port), link: node.URI()}, nil
}

func parseClientLinks(text string) []parsedClientNode {
	var nodes []parsedClientNode
	for _, line := range util.PreferNativeLinks(strings.Lines(text)) {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "://") {
			continue
		}
		scheme, _, _ := strings.Cut(line, "://")
		switch strings.ToLower(scheme) {
		case tsubasa.Scheme:
			node, err := tsubasaClientNode(line, "")
			if err == nil {
				nodes = append(nodes, node)
				if len(nodes) >= proxyClientMaxNodes {
					return nodes
				}
			}
			continue
		case "socks5", "socks5h", "http", "masque":
		default:
			if !IsNodeLink(line) {
				continue
			}
		}
		node, err := parseClientShare(line)
		if err != nil || isSubscriptionInfoNode(node.name) {
			continue
		}
		nodes = append(nodes, node)
		if len(nodes) >= proxyClientMaxNodes {
			break
		}
	}
	return nodes
}

func parseClientShare(line string) (parsedClientNode, error) {
	parsed, name, err := util.GetOutbound(line, 0)
	if err == nil {
		ob := *parsed
		protocol, _ := ob["type"].(string)
		host, _ := ob["server"].(string)
		if OpenWrtLite && protocol == "naive" {
			return parsedClientNode{}, errors.New("Naive outbound unavailable on OpenWrt Lite")
		}
		return parsedClientNode{name: strings.TrimSpace(name), protocol: protocol, host: host, port: linkPort(ob["server_port"]), link: line}, nil
	}
	if !sharedXrayExits() {
		return parsedClientNode{}, err
	}
	native, e := util.XrayShareOutbound(line)
	if e != nil {
		return parsedClientNode{}, err
	}
	raw, e := json.Marshal(native)
	if e != nil {
		return parsedClientNode{}, e
	}
	items, e := parseClientJSON(string(raw))
	if e != nil {
		return parsedClientNode{}, e
	}
	return items[0], nil
}

// isSubscriptionInfoNode skips the fake nodes airports use to show the
// remaining traffic or the expiry date.
func isSubscriptionInfoNode(name string) bool {
	lower := strings.ToLower(name)
	for _, marker := range []string{"剩余流量", "套餐到期", "过期时间", "到期时间", "官网", "expire", "traffic left", "remaining"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func parseSingboxSubscription(body []byte) ([]parsedClientNode, error) {
	var config struct {
		Outbounds []map[string]interface{} `json:"outbounds"`
	}
	if err := json.Unmarshal(body, &config); err != nil {
		return nil, errors.New("invalid sing-box subscription: " + err.Error())
	}
	var nodes []parsedClientNode
	for _, outbound := range config.Outbounds {
		if len(nodes) >= proxyClientMaxNodes {
			break
		}
		if outbound["type"] == tsubasa.Scheme {
			link, _ := outbound["link"].(string)
			tag, _ := outbound["tag"].(string)
			if n, err := tsubasaClientNode(link, tag); err == nil && core.ValidateOutbound(outbound) == nil {
				nodes = append(nodes, n)
			}
			continue
		}
		if !util.PortableProxy(outbound) || (OpenWrtLite && outbound["type"] == "naive") {
			continue
		}
		util.NormalizeSingBoxOutbound(outbound)
		copied, info, err := nodeFromOutbound(outbound)
		if err != nil || core.ValidateOutbound(copied) != nil {
			continue
		}
		raw, _ := json.Marshal(copied)
		nodes = append(nodes, parsedClientNode{name: info.Name, protocol: info.Protocol, host: info.Host, port: info.Port, outbound: string(raw)})
	}
	if len(nodes) == 0 {
		return nil, errors.New("no supported nodes in the subscription")
	}
	return nodes, nil
}

func clientNodeKey(name, protocol, host string, port int) string {
	return name + "\x00" + protocol + "\x00" + strings.ToLower(host) + "\x00" + strconv.Itoa(port)
}

// replaceProxyClientNodes stores a subscription's nodes. Nodes that did not
// change keep their ids and test results, so a refresh keeps the selection.
func replaceProxyClientNodes(tx *gorm.DB, subscriptionID uint, nodes []parsedClientNode) error {
	var existing []model.ProxyClientNode
	if err := tx.Where("subscription_id = ?", subscriptionID).Find(&existing).Error; err != nil {
		return err
	}
	// Keep accounts on a shared endpoint distinct, including overrides and test history.
	type identity struct{ key, link, outbound string }
	exact := make(map[identity]model.ProxyClientNode, len(existing))
	previous := make(map[string]model.ProxyClientNode, len(existing))
	for _, node := range existing {
		k := clientNodeKey(node.Name, node.Protocol, node.Host, node.Port)
		exact[identity{k, node.Link, node.Outbound}] = node
		if _, ambiguous := previous[k]; ambiguous {
			previous[k] = model.ProxyClientNode{}
		} else {
			previous[k] = node
		}
	}
	keys := make([]string, len(nodes))
	counts := make(map[string]int, len(nodes))
	for i, p := range nodes {
		name := p.name
		if name == "" {
			name = fmt.Sprintf("%s %s:%d", p.protocol, p.host, p.port)
		}
		if len(name) > 128 {
			runes := []rune(name)
			name = string(runes[:min(128, len(runes))])
		}
		nodes[i].name = name
		keys[i] = clientNodeKey(name, p.protocol, p.host, p.port)
		counts[keys[i]]++
	}
	keep := map[uint]bool{}
	for i, parsed := range nodes {
		k := keys[i]
		node := exact[identity{k, parsed.link, parsed.outbound}]
		if node.Id == 0 && counts[k] == 1 {
			node = previous[k]
		}
		if node.Id == 0 || keep[node.Id] {
			node = model.ProxyClientNode{SubscriptionId: subscriptionID}
		} else {
			keep[node.Id] = true
			if node.Link != parsed.link || node.Outbound != parsed.outbound {
				node.TcpMs, node.DelayMs, node.TestedAt, node.TestError = 0, 0, 0, ""
			} else if node.SortOrder == i {
				continue
			}
		}
		node.Name, node.Protocol, node.Host, node.Port = parsed.name, parsed.protocol, parsed.host, parsed.port
		node.Link, node.Outbound, node.SortOrder = parsed.link, parsed.outbound, i
		if err := tx.Save(&node).Error; err != nil {
			return err
		}
	}
	var stale []uint
	for _, node := range existing {
		if !keep[node.Id] {
			stale = append(stale, node.Id)
		}
	}
	if len(stale) > 0 {
		return tx.Where("id IN ?", stale).Delete(&model.ProxyClientNode{}).Error
	}
	return nil
}

// AddNodes adds share links by hand (one per line).
func (s *ProxyClientService) AddNodes(links string) (*ProxyClientState, error) {
	var nodes []parsedClientNode
	links = strings.TrimSpace(strings.TrimPrefix(links, "\ufeff"))
	if strings.HasPrefix(links, "{") {
		var err error
		if nodes, err = parseClientJSON(links); err != nil {
			return nil, err
		}
	} else {
		decoded := util.SubscriptionText(links)
		if !strings.ContainsAny(decoded, "\r\n") && strings.HasPrefix(strings.ToLower(decoded), "tsubasa://") {
			if _, err := tsubasa.Parse(decoded); err != nil {
				return nil, err
			}
		}
		if strings.HasPrefix(decoded, "{") {
			var err error
			nodes, err = parseSingboxSubscription([]byte(decoded))
			if err != nil {
				return nil, err
			}
		} else {
			nodes = parseClientLinks(decoded)
		}
		if len(nodes) == 0 && !strings.ContainsAny(decoded, "\n\r") && strings.Contains(decoded, "://") {
			if _, err := parseClientShare(decoded); err != nil {
				return nil, err
			}
		}
	}
	if len(nodes) == 0 {
		return nil, common.NewError("no supported nodes found; paste share links, a v2rayN subscription or a sing-box profile")
	}
	db := database.GetDB()
	proxyClientMu.Lock()
	err := db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.ProxyClientNode{}).Count(&count).Error; err != nil {
			return err
		}
		if int(count)+len(nodes) > proxyClientMaxNodes {
			return common.NewErrorf("at most %d nodes", proxyClientMaxNodes)
		}
		for _, parsed := range nodes {
			name := parsed.name
			if name == "" {
				name = fmt.Sprintf("%s %s:%d", parsed.protocol, parsed.host, parsed.port)
			}
			node := model.ProxyClientNode{Name: name, Protocol: parsed.protocol, Host: parsed.host, Port: parsed.port, Link: parsed.link, Outbound: parsed.outbound, SortOrder: int(count)}
			if err := tx.Create(&node).Error; err != nil {
				return err
			}
			count++
		}
		return nil
	})
	proxyClientMu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.State()
}

// DeleteNodes removes nodes added by hand or from a subscription.
func (s *ProxyClientService) DeleteNodes(ids []uint) (*ProxyClientState, error) {
	if len(ids) == 0 {
		return s.State()
	}
	proxyClientMu.Lock()
	err := database.GetDB().Where("id IN ?", ids).Delete(&model.ProxyClientNode{}).Error
	proxyClientMu.Unlock()
	if err != nil {
		return nil, err
	}
	s.reapplyIfNodesChanged()
	return s.State()
}

// reapplyIfNodesChanged restarts sing-box when the nodes in use changed.
func (s *ProxyClientService) reapplyIfNodesChanged() error {
	settings := loadProxyClientSettings(database.GetDB())
	if !settings.Enabled || corePtr == nil || !corePtr.IsRunning() {
		return nil
	}
	nodes := proxyClientSelectedNodes(database.GetDB(), settings)
	running := corePtr.HasOutbound(proxyClientProxyTag)
	if len(nodes) == 0 && !running {
		return nil
	}
	if running && len(nodes) > 0 && proxyClientRunningMatches(nodes) {
		return nil
	}
	if err := s.ConfigService.RestartCore(); err != nil {
		logger.Warning("apply proxy client nodes: ", err)
		return err
	}
	return nil
}

// proxyClientRunning remembers what the running config was built from.
var proxyClientRunning atomic.Value // string

func proxyClientNodesFingerprint(nodes []model.ProxyClientNode) string {
	var builder strings.Builder
	for _, node := range nodes {
		builder.WriteString(strconv.FormatUint(uint64(node.Id), 10))
		builder.WriteString(":")
		builder.WriteString(node.Link)
		builder.WriteString(node.Outbound)
		builder.WriteString(node.Overrides)
		builder.WriteString("\n")
	}
	return builder.String()
}

func proxyClientRunningMatches(nodes []model.ProxyClientNode) bool {
	running, _ := proxyClientRunning.Load().(string)
	return running == proxyClientNodesFingerprint(nodes)
}

// proxyClientTests counts latency tests in progress.
var proxyClientTests atomic.Int32

func proxyClientTesting() bool { return proxyClientTests.Load() > 0 }

// TestNodes measures nodes (all with no ids): a TCP connection to the
// server and a real request through the node, like v2rayN's real delay.
func (s *ProxyClientService) TestNodes(ids []uint) (*ProxyClientState, error) {
	if err := s.testNodes(ids); err != nil {
		return nil, err
	}
	// Snapshot the status after releasing this request's test lock.
	return s.State()
}

func (s *ProxyClientService) testNodes(ids []uint) error {
	db := database.GetDB()
	var nodes []model.ProxyClientNode
	query := db.Order("id ASC")
	if len(ids) > 0 {
		query = query.Where("id IN ?", ids)
	}
	if err := query.Find(&nodes).Error; err != nil {
		return err
	}
	if len(nodes) == 0 {
		return nil
	}
	if !proxyClientTests.CompareAndSwap(0, 1) {
		return common.NewError("a latency test is already running")
	}
	defer proxyClientTests.Store(0)
	settings := loadProxyClientSettings(db)
	// A native exit must be probed through the running bridge, never through a
	// separate sing-box instance without its Xray peer.
	ordinary := nodes[:0]
	for _, node := range nodes {
		if err := s.lifetime().Err(); err != nil {
			return err
		}
		if node.Protocol != tsubasa.Scheme && !strings.HasPrefix(node.Protocol, "xray-") {
			ordinary = append(ordinary, node)
			continue
		}
		tag := fmt.Sprintf("%s%d", proxyClientNodePrefix, node.Id)
		if !settings.Enabled || corePtr == nil || !corePtr.IsRunning() || !corePtr.HasOutbound(tag) {
			if len(nodes) == 1 {
				if node.Protocol == tsubasa.Scheme {
					return errors.New("请先选中并启动这个 Tsubasa 节点再测速")
				}
				return errors.New("select and start this native Xray node before testing")
			}
			continue
		}
		result := s.CheckOutbound(tag, settings.TestURL)
		if err := saveClientProbeBatch([]model.ProxyClientNode{node}, []proxyprobe.Result{{
			OK: result.OK, LatencyMs: int64(result.Delay), Error: result.Error,
		}}); err != nil {
			return err
		}
	}
	nodes = ordinary
	for start := 0; start < len(nodes); start += maxProxyProbes {
		batch := nodes[start:min(start+maxProxyProbes, len(nodes))]
		request := ProxyProbeRequest{Probes: make([]proxyprobe.Spec, len(batch))}
		for i, node := range batch {
			request.Probes[i] = clientNodeSpec(node, settings.TestURL)
		}
		response, err := runProxyProbes(s.lifetime(), request)
		if err != nil {
			return err
		}
		if err := saveClientProbeBatch(batch, response.Results); err != nil {
			return err
		}
	}
	return nil
}

// Commit each completed batch together. A subscription or node edit can replace
// an outbound while its probe is in flight, so compare inside the transaction.
func saveClientProbeBatch(nodes []model.ProxyClientNode, results []proxyprobe.Result) error {
	if len(nodes) != len(results) || len(nodes) == 0 {
		return errors.New("unexpected latency test result count")
	}
	ids := make([]uint, len(nodes))
	for i := range nodes {
		ids[i] = nodes[i].Id
	}
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var current []model.ProxyClientNode
		if err := tx.Select("id", "link", "outbound", "overrides").Find(&current, ids).Error; err != nil {
			return err
		}
		byID := make(map[uint]model.ProxyClientNode, len(current))
		for _, n := range current {
			byID[n.Id] = n
		}
		now := time.Now().Unix()
		for i, n := range nodes {
			c, ok := byID[n.Id]
			if !ok || n.Link != c.Link || n.Outbound != c.Outbound || n.Overrides != c.Overrides {
				continue
			}
			result := results[i]
			updates := map[string]any{"tcp_ms": result.ConnectMs, "delay_ms": int64(0), "tested_at": now, "test_error": ""}
			if result.OK {
				updates["delay_ms"] = max(1, result.LatencyMs)
			} else {
				updates["test_error"] = truncate(result.Error, 255)
			}
			if err := tx.Model(&model.ProxyClientNode{}).Where("id = ?", n.Id).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// clientNodeSpec checks a client node through the same outbound the client
// would use; SOCKS5 and HTTP nodes included.
func clientNodeSpec(node model.ProxyClientNode, target string) proxyprobe.Spec {
	spec := proxyprobe.Spec{Type: proxyprobe.TypeNode, Link: node.Link, Host: node.Host, Port: node.Port, Target: target}
	if outbound, err := clientNodeOutbound(node); err == nil {
		delete(outbound, "domain_resolver")
		spec.Outbound = outbound
	}
	return spec
}

// clientNodeOutbound builds the sing-box outbound of a node.
func clientNodeOutbound(node model.ProxyClientNode) (map[string]interface{}, error) {
	if node.Protocol == tsubasa.Scheme {
		if _, err := tsubasa.Parse(node.Link); err != nil {
			return nil, err
		}
		return map[string]any{"type": tsubasa.Scheme, "tag": fmt.Sprintf("%s%d", proxyClientNodePrefix, node.Id), "link": node.Link}, nil
	}
	if strings.HasPrefix(node.Protocol, "xray-") {
		spec, err := clientNativeExit(node)
		if err != nil {
			return nil, err
		}
		ref := map[string]any{"type": "xray", "tag": fmt.Sprintf("%s%d", proxyClientNodePrefix, node.Id), "outbound": spec.config["tag"]}
		if spec.network != "" {
			ref["network"] = spec.network
		}
		return ref, nil
	}
	var outbound map[string]interface{}
	if node.Outbound != "" {
		if err := json.Unmarshal([]byte(node.Outbound), &outbound); err != nil {
			return nil, err
		}
	} else {
		parsed, _, err := util.GetOutbound(node.Link, 0)
		if err != nil {
			return nil, err
		}
		outbound = *parsed
	}
	if node.Overrides != "" {
		var options map[string]any
		if err := json.Unmarshal([]byte(node.Overrides), &options); err != nil {
			return nil, err
		}
		for k, v := range options {
			if k == "multiplex" {
				override, ok := v.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("invalid multiplex options")
				}
				merged, _ := outbound[k].(map[string]any)
				if merged == nil {
					merged = map[string]any{}
				}
				for field, value := range override {
					merged[field] = value
				}
				outbound[k] = merged
			} else {
				outbound[k] = v
			}
		}
	}
	outbound["tag"] = proxyClientNodePrefix + strconv.FormatUint(uint64(node.Id), 10)
	delete(outbound, "detour")
	outbound["domain_resolver"] = proxyClientDNSDirectTag
	return outbound, nil
}

// Only expose transport settings that apply to the source protocol. The
// imported address, credentials, tags and DNS topology remain source-owned.
var clientOverrideFields = map[string]string{
	"socks": "version network", "http": "path", "shadowsocks": "network multiplex",
	"vmess": "security global_padding", "vless": "packet_encoding network", "trojan": "multiplex network",
	"naive": "insecure_concurrency udp_over_tcp", "hysteria": "up_mbps down_mbps disable_mtu_discovery",
	"shadowtls": "version", "tuic": "congestion_control udp_relay_mode zero_rtt_handshake",
	"hysteria2": "up_mbps down_mbps bbr_profile", "anytls": "idle_session_timeout min_idle_session",
	"ssh": "user client_version",
}

// SaveNodeOptions keeps user overrides separate from subscription-owned data.
// A subscription refresh can replace the source link without discarding them.
func (s *ProxyClientService) SaveNodeOptions(id uint, expected *string, options map[string]any) (*ProxyClientState, error) {
	if id == 0 || expected == nil || options == nil {
		return nil, fmt.Errorf("node id, settings version and options are required")
	}
	data, err := json.Marshal(options)
	if err != nil || len(data) > 8192 {
		return nil, fmt.Errorf("invalid node overrides")
	}
	db := database.GetDB()
	var node model.ProxyClientNode
	if err = db.First(&node, id).Error; err != nil {
		return nil, err
	}
	if node.Protocol == tsubasa.Scheme {
		return nil, errors.New("Tsubasa 节点由 Yamabiko 配置管理")
	}
	for k, v := range options {
		if k != "connect_timeout" && k != "tcp_fast_open" && !slices.Contains(strings.Fields(clientOverrideFields[node.Protocol]), k) {
			return nil, fmt.Errorf("%s does not support the override %q", node.Protocol, k)
		}
		switch k {
		case "connect_timeout", "tcp_fast_open", "network", "version", "path", "security", "global_padding", "packet_encoding", "insecure_concurrency", "udp_over_tcp", "up_mbps", "down_mbps", "disable_mtu_discovery", "congestion_control", "udp_relay_mode", "zero_rtt_handshake", "bbr_profile", "idle_session_timeout", "min_idle_session", "user", "client_version":
			switch v.(type) {
			case string, float64, bool:
			default:
				return nil, fmt.Errorf("invalid scalar setting %q", k)
			}
		case "multiplex":
			m, ok := v.(map[string]any)
			if !ok || len(m) != 1 {
				return nil, fmt.Errorf("invalid multiplex setting")
			}
			if _, ok = m["enabled"].(bool); !ok {
				return nil, fmt.Errorf("multiplex.enabled must be boolean")
			}
		default:
			return nil, fmt.Errorf("unsupported node setting %q", k)
		}
	}
	node.Overrides = string(data)
	if len(options) == 0 {
		node.Overrides = ""
	}
	outbound, err := clientNodeOutbound(node)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(outbound)
	if err != nil {
		return nil, err
	}
	if err = core.ValidateOutboundJSON(raw); err != nil {
		return nil, err
	}
	result := db.Model(&model.ProxyClientNode{}).Where("id = ? AND overrides = ?", id, *expected).Updates(map[string]any{"overrides": node.Overrides, "tested_at": 0, "tcp_ms": 0, "delay_ms": 0, "test_error": ""})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, fmt.Errorf("node settings changed; reopen the editor")
	}
	if err = s.reapplyIfNodesChanged(); err != nil {
		return nil, fmt.Errorf("settings saved, applying configuration failed: %w", err)
	}
	return s.State()
}

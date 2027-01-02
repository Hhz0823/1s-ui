package service

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	panelutil "github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"
	"golang.org/x/net/http/httpguts"
)

const maxRemoteQuickAddCount = 100

// ShadowTLS is intentionally absent: it only works as a front for a separate
// Shadowsocks inbound (detour) and no share-link format imports it into v2rayN.
//
//go:embed quick_add_protocols.json
var quickAddCatalog []byte
var remoteQuickAddProtocols = func() map[string][]string {
	var protocols map[string][]string
	if err := json.Unmarshal(quickAddCatalog, &protocols); err != nil {
		panic(err)
	}
	for _, names := range protocols {
		for i, name := range names {
			names[i] = strings.ToLower(name)
		}
	}
	return protocols
}()

var remoteQuickAddTLSProtocols = map[string]bool{
	"vmess": true, "vless": true, "trojan": true, "hysteria2": true,
	"tuic": true, "naive": true, "anytls": true, "masque": true,
}

// Every protocol with a share link gets its own user. SOCKS/HTTP/Mixed used to
// be created without credentials, which left an open proxy and no import link.
var remoteQuickAddClientProtocols = map[string]bool{
	"mixed": true, "socks": true, "http": true,
	"shadowsocks": true, "vmess": true, "vless": true, "trojan": true,
	"hysteria2": true, "tuic": true, "naive": true,
	"anytls": true, "masque": true,
}

type RemoteQuickAddRequest struct {
	Cloudflare                 *CFOrigin         `json:"cloudflare,omitempty"`
	IncludeLinks               bool              `json:"include_links,omitempty"`
	CoreType                   string            `json:"core_type"`
	Protocol                   string            `json:"protocol"`
	Tag                        string            `json:"tag"`
	Count                      int               `json:"count"`
	Port                       int               `json:"port"`
	Password                   string            `json:"password"`
	Method                     string            `json:"method"`
	Obfs                       *HY2Obfs          `json:"obfs,omitempty"`
	HopPorts                   int               `json:"hop_ports,omitempty"`
	HopInterval                int               `json:"hop_interval_seconds,omitempty"`
	ObfsPassword               string            `json:"obfs_password"`
	HandshakeServer            string            `json:"handshake_server"`
	NaiveUsername              string            `json:"naive_username"`
	NaiveServer                string            `json:"naive_server"`
	NaiveMode                  string            `json:"naive_mode"`
	NaiveTLSID                 uint              `json:"naive_tls_id"`
	NaiveExtraHeaders          map[string]string `json:"naive_extra_headers"`
	NaiveUDPOverTCP            bool              `json:"naive_udp_over_tcp"`
	NaiveInsecureConcurrency   int               `json:"naive_insecure_concurrency"`
	NaiveQUICCongestionControl string            `json:"naive_quic_congestion_control"`
	VlessVariant               string            `json:"vless_variant"`
	RealityServer              string            `json:"reality_server"`
	CDNDomain                  string            `json:"cdn_domain"`
	CDNPort                    int               `json:"cdn_port"`
	ExpectedRevision           uint64            `json:"expected_revision"`
	Actor                      string            `json:"actor"`
	PublicHost                 string            `json:"public_host"`
	Advanced                   map[string]any    `json:"advanced,omitempty"`
}

type RemoteQuickAddItem struct {
	Link       string `json:"link,omitempty"`
	ID         uint   `json:"id"`
	Tag        string `json:"tag"`
	Port       int    `json:"port"`
	ClientID   uint   `json:"client_id,omitempty"`
	ClientName string `json:"client_name,omitempty"`
}

type RemoteQuickAddResponse struct {
	Revision     uint64               `json:"revision"`
	Created      []RemoteQuickAddItem `json:"created"`
	Remaining    int                  `json:"remaining,omitempty"`
	FailedPort   int                  `json:"failed_port,omitempty"`
	PartialError string               `json:"partial_error,omitempty"`
}

// QuickAddInbounds serves one-click creation requested by the controller.
func (s *LocalControlService) QuickAddInbounds(request RemoteQuickAddRequest) (*RemoteQuickAddResponse, error) {
	actor, err := normalizeRemoteActor(request.Actor)
	if err != nil {
		return nil, err
	}
	return s.quickAddInbounds(request, "agent:"+actor)
}

// QuickAddLocalInbounds runs the same one-click creation for an administrator
// of this panel, so local and managed servers get identical nodes.
func (s *LocalControlService) QuickAddLocalInbounds(request RemoteQuickAddRequest, loginUser string) (*RemoteQuickAddResponse, error) {
	actor, err := normalizeRemoteActor(loginUser)
	if err != nil {
		return nil, err
	}
	if request.ExpectedRevision, err = s.ConfigService.CurrentRevision(); err != nil {
		return nil, err
	}
	request.IncludeLinks = true
	return s.quickAddInbounds(request, actor)
}

// FallbackCore applies only to an unavailable preference. Explicit choices
// and Xray-specific transports must be validated instead of substituted.
func (r *RemoteQuickAddRequest) FallbackCore() {
	proto := strings.ToLower(strings.TrimSpace(r.Protocol))
	if proto == "vless" && vlessVariantXrayOnly[strings.ToLower(strings.TrimSpace(r.VlessVariant))] {
		return
	}
	if slices.Contains(remoteQuickAddProtocols[model.CoreTypeSingBox], proto) {
		r.CoreType = model.CoreTypeSingBox
	}
}

func (s *LocalControlService) quickAddInbounds(request RemoteQuickAddRequest, changeActor string) (*RemoteQuickAddResponse, error) {
	explicitCore := strings.TrimSpace(request.CoreType) != ""
	if err := s.SettingService.ApplyNodeCore(&request); err != nil {
		return nil, err
	}
	if !explicitCore {
		switch request.CoreType {
		case model.CoreTypeHysteria:
			if !hyInstalled() {
				request.FallbackCore()
			}
		case model.CoreTypeXray:
			if panelXrayVersion() == "" || slices.Contains(missingXrayProtocols(), strings.ToLower(strings.TrimSpace(request.Protocol))) {
				request.FallbackCore()
			}
		}
	}
	if err := validateRemoteQuickAddRequest(&request); err != nil {
		return nil, err
	}
	if request.Cloudflare != nil {
		request.PublicHost = request.Cloudflare.Domain
	}
	publicHost, err := normalizeAgentPublicHost(request.PublicHost)
	if err != nil {
		return nil, err
	}
	if publicHost == "" {
		return nil, common.NewError("the server's public host is required before quick add")
	}
	if request.Protocol == "naive" {
		request.NaiveServer, err = normalizeAgentPublicHost(request.NaiveServer)
		if err != nil {
			return nil, common.NewError("invalid NaiveProxy server: ", err)
		}
		if request.NaiveServer == "" {
			request.NaiveServer = publicHost
		}
		if request.NaiveTLSID > 0 {
			var tlsConfig model.Tls
			if err = database.GetDB().First(&tlsConfig, request.NaiveTLSID).Error; err != nil {
				return nil, common.NewError("selected NaiveProxy TLS configuration does not exist")
			}
			if err = checkNaiveCertificate(tlsConfig); err != nil {
				return nil, err
			}
		}
	}
	if request.CoreType == model.CoreTypeHysteria && !hyInstalled() {
		return nil, common.NewError("未安装 Hysteria 2 官方内核，请在服务器上更新安装或设置 SUI_HYSTERIA_PATH")
	}
	if request.CoreType == model.CoreTypeXray {
		if config.IsXrayDisabled() {
			return nil, common.NewError("Xray-core is disabled on this server; use sing-box")
		}
		if panelXrayVersion() == "" {
			return nil, common.NewError("Xray-core is not installed on this server; install it under Settings first")
		}
		if slices.Contains(missingXrayProtocols(), request.Protocol) {
			return nil, common.NewErrorf("installed Xray-core cannot load %s; update Xray-core or select a compatible core", request.Protocol)
		}
	}

	items, err := quickAddInventory(request, publicHost)
	if err != nil {
		return nil, err
	}
	ports, tags, err := allocateRemoteQuickAdd(items, request.Port, request.Count, request.Tag, request.Protocol)
	if err != nil {
		return nil, err
	}
	if origin := request.Cloudflare; origin != nil {
		if ports[0] != request.Port {
			return nil, errors.New("the selected Cloudflare origin port is in use")
		}
		entries, err := CloudflareEntries()
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.ListenPort == request.Port || (e.Port == origin.Port && strings.EqualFold(strings.TrimSuffix(e.Domain, "."), origin.Domain)) {
				return nil, errors.New("Cloudflare public address or local port is already assigned")
			}
		}
	}
	if request.HopPorts > 0 {
		used := quickAddUsedPorts(items)
		for i := range ports {
			ports[i] = request.Port + i*request.HopPorts
			for p := ports[i]; p < ports[i]+request.HopPorts; p++ {
				if used[p] {
					return nil, fmt.Errorf("UDP %d 已被其他节点占用", p)
				}
			}
		}
	}
	var cdn *quickAddCDN
	if request.CDNDomain != "" {
		if cdn, err = prepareQuickAddCDN(request, items, ports, publicHost); err != nil {
			return nil, err
		}
	}

	// Build and check the node options before creating credentials or a TLS entry.
	inboundOptions := make([]map[string]any, request.Count)
	passwords := make([]string, request.Count)
	for index := range inboundOptions {
		passwords[index] = quickAddPassword(request, index)
		inboundOptions[index], err = buildRemoteQuickAddInbound(request, tags[index], ports[index], passwords[index], 0, publicHost)
		if err != nil {
			return nil, err
		}
	}

	revision := request.ExpectedRevision
	tlsID := uint(0)
	if request.Cloudflare == nil && remoteQuickAddTLSProtocols[request.Protocol] {
		switch {
		case request.Protocol == "naive" && request.NaiveTLSID > 0:
			tlsID = request.NaiveTLSID
		case request.Protocol == "vless" && vlessVariantReality(request.VlessVariant):
			tlsID, revision, err = s.createQuickAddRealityTLS(request, revision, changeActor, publicHost)
		case request.Protocol == "vless" && vlessVariantEncryption(request.VlessVariant):
			// VLESS Encryption without REALITY replaces the TLS layer.
		case request.Protocol == "naive":
			serverName := remoteQuickAddTLSServerName(request, publicHost)
			var name string
			if name, err = generatedTLSName(serverName); err == nil {
				tlsID, revision, err = s.createAuthorityTLS(name, serverName, revision, changeActor, publicHost)
			}
		default:
			tlsID, revision, err = s.createRemoteQuickAddTLS(remoteQuickAddTLSServerName(request, publicHost), revision, changeActor, publicHost)
		}
		if err != nil {
			return nil, err
		}
	}

	var pendingClientID uint
	cleanupPending := func() error {
		var cleanupErr error
		if pendingClientID > 0 {
			configSaveMu.Lock()
			var unused int64
			readErr := database.GetDB().Model(&model.Client{}).
				Where("id = ? AND coalesce(json_array_length(inbounds), 0) = 0", pendingClientID).Count(&unused).Error
			if readErr != nil {
				cleanupErr = readErr
			} else if unused > 0 {
				_, cleanupErr = s.ConfigService.saveLocked("clients", "del", json.RawMessage(fmt.Sprint(pendingClientID)), "", changeActor, publicHost)
			}
			configSaveMu.Unlock()
		}
		if tlsID > 0 && tlsID != request.NaiveTLSID {
			var count int64
			db := database.GetDB()
			if readErr := db.Model(&model.Inbound{}).Where("tls_id = ?", tlsID).Count(&count).Error; readErr != nil {
				cleanupErr = errors.Join(cleanupErr, readErr)
			} else if count == 0 {
				_, deleteErr := s.ConfigService.Save("tls", "del", json.RawMessage(fmt.Sprint(tlsID)), "", changeActor, publicHost)
				cleanupErr = errors.Join(cleanupErr, deleteErr)
			}
		}
		return cleanupErr
	}
	// Only generated, unattached records are eligible for cleanup.
	created := make([]RemoteQuickAddItem, 0, request.Count)
	failAt := func(index int, cause error) (*RemoteQuickAddResponse, error) {
		msg := common.NewErrorf("quick add stopped after %d/%d nodes: %v", len(created), request.Count, cause)
		if cleanupErr := cleanupPending(); cleanupErr != nil {
			msg = common.NewErrorf("%v; cleanup: %v", msg, cleanupErr)
		}
		if len(created) == 0 {
			return nil, msg
		}
		if currentRev, revErr := s.ConfigService.CurrentRevision(); revErr == nil {
			revision = currentRev
		}
		result := &RemoteQuickAddResponse{
			Revision: revision, Created: created,
			Remaining: request.Count - len(created), PartialError: msg.Error(),
		}
		if index < len(ports) {
			result.FailedPort = ports[index]
		}
		return result, nil
	}
	for index, inbound := range inboundOptions {
		inbound["tls_id"] = tlsID
		password := passwords[index]
		clientID := uint(0)
		clientName := ""
		if remoteQuickAddClientProtocols[request.Protocol] {
			clientName = "user-" + common.Random(8)
			if request.Protocol == "naive" {
				clientName = request.NaiveUsername
				if request.Count > 1 {
					clientName = fmt.Sprintf("%s-%d", clientName, index+1)
				}
				clientName = availableRemoteQuickAddClientName(clientName)
			}
			var clientErr error
			clientID, revision, clientErr = s.createRemoteQuickAddClient(request, clientName, password, revision, changeActor, publicHost)
			if clientErr != nil {
				return failAt(index, clientErr)
			}
		}

		pendingClientID = clientID
		if cdn != nil {
			inbound["cdn"] = map[string]interface{}{
				"domain": request.CDNDomain, "port": cdn.ports[index], "certificate": cdn.certificate, "key": cdn.key,
			}
			// Links keep the direct address whatever host later edits come from.
			inbound["addrs"] = []interface{}{map[string]interface{}{"server": cdn.nodeHost, "server_port": ports[index], "remark": ""}}
		}
		rawInbound, marshalErr := json.Marshal(inbound)
		if marshalErr != nil {
			return failAt(index, marshalErr)
		}
		initUsers := ""
		if clientID > 0 {
			initUsers = fmt.Sprintf("%d", clientID)
		}
		var saveErr error
		var savedObjects []string
		savedObjects, revision, saveErr = s.ConfigService.SaveWithRevision(
			revision, "inbounds", "new", rawInbound, initUsers,
			changeActor, publicHost,
		)
		if saveErr != nil && len(savedObjects) == 0 {
			return failAt(index, saveErr)
		}
		pendingClientID = 0
		var saved model.Inbound
		if readErr := database.GetDB().Where("tag = ?", tags[index]).First(&saved).Error; readErr != nil {
			return failAt(index, readErr)
		}
		var link string
		if request.IncludeLinks && clientID != 0 {
			// Return only the local link of this batch's newly created user.
			var client model.Client
			if database.GetDB().Select("links").First(&client, clientID).Error == nil {
				var links []struct{ Type, Remark, URI string }
				if json.Unmarshal(client.Links, &links) == nil {
					for _, l := range links {
						if l.Type == "local" && l.Remark == saved.Tag {
							link = l.URI
							break
						}
					}
				}
			}
		}
		created = append(created, RemoteQuickAddItem{Link: link,
			ID: saved.Id, Tag: tags[index], Port: ports[index],
			ClientID: clientID, ClientName: clientName,
		})
		// An apply error is reported after commit. Never offer the saved node again.
		if saveErr != nil {
			return failAt(index+1, saveErr)
		}
	}
	return &RemoteQuickAddResponse{Revision: revision, Created: created}, nil
}

func remoteQuickAddTLSServerName(request RemoteQuickAddRequest, publicHost string) string {
	if request.Protocol == "naive" && request.NaiveServer != "" {
		return strings.Trim(request.NaiveServer, "[]")
	}
	return strings.Trim(publicHost, "[]")
}

func validateRemoteQuickAddRequest(request *RemoteQuickAddRequest) error {
	request.CoreType = strings.TrimSpace(request.CoreType)
	if request.CoreType == "" {
		request.CoreType = defaultNodeCore(strings.ToLower(strings.TrimSpace(request.Protocol)))
	}
	request.Protocol = strings.ToLower(strings.TrimSpace(request.Protocol))
	if !slices.Contains(remoteQuickAddProtocols[request.CoreType], request.Protocol) {
		return common.NewErrorf("protocol %q is not supported by %s", request.Protocol, request.CoreType)
	}
	if request.Count < 1 || request.Count > maxRemoteQuickAddCount {
		return common.NewErrorf("quick add count must be between 1 and %d", maxRemoteQuickAddCount)
	}
	if request.Port < 1 || request.Port > 65535 {
		return common.NewError("quick add port must be between 1 and 65535")
	}
	request.Tag = strings.TrimSpace(request.Tag)
	if len([]rune(request.Tag)) > 100 {
		return common.NewError("quick add tag is too long")
	}
	for _, value := range request.Tag {
		if unicode.IsControl(value) {
			return common.NewError("quick add tag contains control characters")
		}
	}
	if request.HopPorts != 0 || request.HopInterval != 0 {
		if request.Protocol != "hysteria2" || request.HopPorts < 2 || request.HopPorts > 1024 || request.Port < 1024 || request.Port+request.Count*request.HopPorts > 65536 || request.HopInterval < 5 || request.HopInterval > 86400 {
			return fmt.Errorf("HY2 跳端口范围或间隔无效，请检查批量端口是否超过 65535")
		}
	}
	if request.Obfs != nil && request.Protocol != "hysteria2" {
		return fmt.Errorf("obfs only applies to HY2")
	}
	request.Method = strings.TrimSpace(request.Method)
	if request.Method == "" {
		request.Method = "2022-blake3-aes-256-gcm"
	}
	if request.CoreType == model.CoreTypeXray && request.Protocol == "shadowsocks" {
		request.Method = "2022-blake3-aes-256-gcm"
	}
	if request.Protocol == "shadowsocks" && !relayShadowsocksMethods[request.Method] {
		return common.NewErrorf("unsupported Shadowsocks method %q", request.Method)
	}
	if request.Protocol == "naive" {
		if err := validateRemoteNaiveQuickAdd(request); err != nil {
			return err
		}
	}
	if request.Cloudflare != nil {
		if request.Count != 1 || len(request.Advanced) != 0 || request.VlessVariant != "" || request.CDNDomain != "" || request.CDNPort != 0 || request.RealityServer != "" {
			return errors.New("a Cloudflare origin needs one dedicated listener without overlapping transport overrides")
		}
		return request.Cloudflare.normalize(request.Protocol, request.Port)
	}
	if request.Protocol == "vless" {
		if err := normalizeQuickAddVlessVariant(request); err != nil {
			return err
		}
	} else if strings.TrimSpace(request.CDNDomain) != "" || request.CDNPort != 0 {
		return common.NewError("downlink through a CDN is only available for VLESS XHTTP nodes")
	}
	return nil
}

func validateRemoteNaiveQuickAdd(request *RemoteQuickAddRequest) error {
	request.NaiveUsername = strings.TrimSpace(request.NaiveUsername)
	if request.NaiveUsername == "" {
		request.NaiveUsername = "naive"
	}
	if len([]rune(request.NaiveUsername)) > 100 {
		return common.NewError("NaiveProxy identity is too long")
	}
	for _, r := range request.NaiveUsername {
		if unicode.IsControl(r) {
			return common.NewError("NaiveProxy identity contains control characters")
		}
	}
	request.NaiveMode = strings.ToLower(strings.TrimSpace(request.NaiveMode))
	if request.NaiveMode == "" {
		request.NaiveMode = "https"
	}
	if request.NaiveMode != "https" && request.NaiveMode != "quic" {
		return common.NewError("NaiveProxy protocol identity must be https or quic")
	}
	if request.NaiveInsecureConcurrency < 0 || request.NaiveInsecureConcurrency > 4 {
		return common.NewError("NaiveProxy insecure concurrency must be between 0 and 4")
	}
	if request.NaiveMode == "quic" && request.NaiveInsecureConcurrency != 0 {
		return common.NewError("NaiveProxy insecure concurrency is only supported with HTTPS")
	}
	request.NaiveQUICCongestionControl = strings.ToLower(strings.TrimSpace(request.NaiveQUICCongestionControl))
	if request.NaiveQUICCongestionControl == "" {
		request.NaiveQUICCongestionControl = "bbr"
	}
	if request.NaiveMode == "quic" {
		if err := core.ValidateNaiveCongestion(request.NaiveQUICCongestionControl); err != nil {
			return err
		}
	}
	if len(request.NaiveExtraHeaders) > 32 {
		return common.NewError("NaiveProxy accepts at most 32 extra headers")
	}
	normalizedHeaders := make(map[string]string, len(request.NaiveExtraHeaders))
	for name, value := range request.NaiveExtraHeaders {
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) || len(value) > 4096 {
			return common.NewErrorf("invalid NaiveProxy extra header %q", name)
		}
		switch strings.ToLower(name) {
		case "proxy-authorization", "padding", "content-length", "transfer-encoding", "connection":
			return common.NewErrorf("NaiveProxy extra header %q is reserved", name)
		}
		normalizedHeaders[name] = value
	}
	request.NaiveExtraHeaders = normalizedHeaders
	return nil
}

func availableRemoteQuickAddClientName(base string) string {
	name := base
	for suffix := 0; ; suffix++ {
		var count int64
		if err := database.GetDB().Model(&model.Client{}).Where("name = ?", name).Count(&count).Error; err != nil || count == 0 {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, suffix+2)
	}
}

func normalizeRemoteActor(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = "remote-panel"
	}
	if len([]rune(value)) > 100 {
		return "", common.NewError("actor is too long")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", common.NewError("actor contains control characters")
		}
	}
	return value, nil
}

// Allocation needs tags and conflicting listeners only. Avoid loading the
// user list and client bindings on every quick add.
func quickAddInventory(r RemoteQuickAddRequest, host string) ([]map[string]any, error) {
	listen, _ := r.Advanced["listen"].(string)
	if listen == "" {
		listen = quickAddListenAddress(host)
	}
	if r.Cloudflare != nil {
		listen = "127.0.0.1"
	}
	tcp, udp := listenerNetworks(r.Protocol, r.Advanced)
	if r.Protocol == "naive" {
		tcp, udp = r.NaiveMode != "quic", r.NaiveMode == "quic"
	} else if r.VlessVariant == VlessVariantTLSH3 && r.Protocol == "vless" {
		tcp, udp = false, true
	}
	var rows []model.Inbound
	if err := database.GetDB().Select("type", "tag", "options", "hop_ports").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, in := range rows {
		o := mapFromRaw(in.Options)
		item := map[string]any{"tag": in.Tag}
		if tcp {
			item["cdn"] = o["cdn"]
		}
		other, _ := o["listen"].(string)
		t, u := listenerNetworks(in.Type, o)
		if sameListenAddress(listen, other) && (tcp && t || udp && u) {
			item["listen_port"], item["hop_ports"] = o["listen_port"], in.HopPorts
		}
		items = append(items, item)
	}
	return items, nil
}

func allocateRemoteQuickAdd(inbounds []map[string]interface{}, start, count int, baseTag, protocol string) ([]int, []string, error) {
	usedPorts := quickAddUsedPorts(inbounds)
	usedTags := make(map[string]bool, len(inbounds))
	for _, inbound := range inbounds {
		if tag, ok := inbound["tag"].(string); ok && tag != "" {
			usedTags[tag] = true
		}
	}
	ports := make([]int, 0, count)
	// Explicitly requested low ports remain valid, but a batch wrapping at
	// 65535 must not unexpectedly bind a privileged port.
	for candidate, checked := start, 0; len(ports) < count; candidate, checked = candidate+1, checked+1 {
		if checked >= 65536-min(start, 1024) {
			return nil, nil, common.NewError("no available ports for quick add")
		}
		if candidate > 65535 {
			candidate = 1024
		}
		if !usedPorts[candidate] {
			ports = append(ports, candidate)
		}
	}
	if baseTag == "" {
		baseTag = fmt.Sprintf("%s-%d", protocol, ports[0])
	}
	tags := make([]string, 0, count)
	for index := 0; index < count; index++ {
		initial := baseTag
		if count > 1 {
			initial = fmt.Sprintf("%s-%d", baseTag, index+1)
		}
		tag := initial
		for copyIndex := 1; usedTags[tag]; copyIndex++ {
			tag = fmt.Sprintf("%s-copy%d", initial, copyIndex)
		}
		usedTags[tag] = true
		tags = append(tags, tag)
	}
	return ports, tags, nil
}

func intFromInterface(value interface{}) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case uint:
		return int(typed)
	case uint16:
		return int(typed)
	case uint32:
		return int(typed)
	case uint64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		value, _ := typed.Int64()
		return int(value)
	case json.RawMessage:
		var parsed int
		if json.Unmarshal(typed, &parsed) == nil {
			return parsed
		}
		var asFloat float64
		if json.Unmarshal(typed, &asFloat) == nil {
			return int(asFloat)
		}
		return 0
	default:
		return 0
	}
}

func quickAddPassword(request RemoteQuickAddRequest, index int) string {
	if index == 0 && strings.TrimSpace(request.Password) != "" {
		return request.Password
	}
	if request.Protocol == "shadowsocks" {
		return relayShadowsocksKey(request.Method)
	}
	return common.Random(20)
}

func quickAddListenAddress(publicHost string) string {
	host := strings.Trim(strings.TrimSpace(publicHost), "[]")
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "::"
	}
	return "0.0.0.0"
}

func buildRemoteQuickAddInbound(request RemoteQuickAddRequest, tag string, port int, password string, tlsID uint, publicHost string) (map[string]interface{}, error) {
	inbound := map[string]interface{}{
		"id": 0, "core_type": request.CoreType, "type": request.Protocol,
		"tag": tag, "listen": quickAddListenAddress(publicHost), "listen_port": port, "tls_id": tlsID,
		"addrs": []interface{}{}, "out_json": map[string]interface{}{},
	}
	if request.Cloudflare != nil {
		request.Cloudflare.configure(inbound)
		return inbound, nil
	}
	isXray := request.CoreType == model.CoreTypeXray
	switch request.Protocol {
	case "shadowsocks":
		method := request.Method
		if isXray {
			method = "2022-blake3-aes-256-gcm"
		}
		inbound["method"] = method
		inbound["password"] = password
	case "vmess":
		if isXray {
			inbound["transport"] = map[string]interface{}{"type": "ws", "path": "/", "host": publicHost}
		} else {
			// sing-box's HTTP transport is HTTP/2 under TLS, which v2rayN and
			// Shadowrocket import as TCP+HTTP obfuscation; WebSocket works everywhere.
			inbound["transport"] = map[string]interface{}{"type": "ws", "path": "/"}
		}
	case "vless":
		if err := quickAddVlessInbound(inbound, request, publicHost); err != nil {
			return nil, err
		}
	case "trojan":
		if isXray {
			inbound["transport"] = map[string]interface{}{"type": "ws", "path": "/", "host": publicHost}
		} else {
			inbound["transport"] = map[string]interface{}{}
		}
	case "hysteria2":
		if isXray {
			inbound["transport"] = map[string]interface{}{"type": "hysteria", "udp_idle_timeout": 60}
		}
		if request.HopPorts > 0 {
			inbound["hop_ports"] = request.HopPorts
			inbound["hop_interval_seconds"] = request.HopInterval
		}
		// An omitted selector retains the old defaults for existing API clients.
		if request.Obfs != nil || !isXray || request.ObfsPassword != "" {
			obfs := HY2Obfs{Type: "salamander", Password: request.ObfsPassword}
			if request.Obfs != nil {
				obfs = *request.Obfs
			}
			if obfs.Type != "none" {
				if strings.TrimSpace(obfs.Password) == "" {
					obfs.Password = rand.Text()
				}
				if err := obfs.check(); err != nil {
					return nil, err
				}
				encoded, err := json.Marshal(obfs)
				if err != nil {
					return nil, err
				}
				inbound["obfs"] = mapFromRaw(encoded)
			}
		}
	case "masque":
		inbound["masque_path"] = panelutil.MasqueDefaultPath
		inbound["masque_alpn"] = "h3"
		inbound["masque_mtu"] = 1280
	case "tuic":
		inbound["congestion_control"] = "cubic"
	case "naive":
		if request.NaiveMode == "quic" {
			inbound["network"] = "udp"
			inbound["quic_congestion_control"] = request.NaiveQUICCongestionControl
		} else {
			inbound["network"] = "tcp"
		}
		inbound["addrs"] = []interface{}{map[string]interface{}{
			"server": request.NaiveServer, "server_port": port, "remark": "",
		}}
		naiveOutbound := map[string]interface{}{"quic": request.NaiveMode == "quic"}
		if request.NaiveMode == "quic" {
			naiveOutbound["quic_congestion_control"] = request.NaiveQUICCongestionControl
		}
		if request.NaiveMode == "https" && request.NaiveInsecureConcurrency > 0 {
			naiveOutbound["insecure_concurrency"] = request.NaiveInsecureConcurrency
		}
		if len(request.NaiveExtraHeaders) > 0 {
			naiveOutbound["extra_headers"] = request.NaiveExtraHeaders
		}
		if request.NaiveUDPOverTCP {
			naiveOutbound["udp_over_tcp"] = map[string]interface{}{"enabled": true}
		}
		inbound["out_json"] = naiveOutbound
	case "anytls":
		inbound["padding_scheme"] = []string{
			"stop=8", "0=30-30", "1=100-400",
			"2=400-500,c,500-1000,c,500-1000,c,500-1000,c,500-1000",
			"3=9-9,500-1000", "4=500-1000", "5=500-1000", "6=500-1000", "7=500-1000",
		}
	case "dokodemo-door":
		inbound["network"] = "tcp,udp"
		inbound["follow_redirect"] = true
		inbound["sniffing"] = map[string]interface{}{
			"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true,
		}
	}
	if err := applyQuickAddAdvanced(request, inbound); err != nil {
		return nil, err
	}
	return inbound, nil
}

// Both creation paths use the same protocol credentials. An empty list is
// used by quick-add, which assigns its users in the following save.
func protocolClient(request RemoteQuickAddRequest, name, password string, ids []uint) (json.RawMessage, error) {
	uuidValue := randomUUID()
	configValue := map[string]interface{}{}
	switch request.Protocol {
	case "mixed", "socks", "http":
		for _, key := range []string{"mixed", "socks", "http"} {
			configValue[key] = map[string]interface{}{"username": name, "password": password}
		}
	case "shadowsocks":
		// 2022-blake3-aes-128-gcm users take 16-byte keys, which the inbound
		// reads from shadowsocks16 (Xray quick adds always use aes-256).
		key := "shadowsocks"
		if request.Method == "2022-blake3-aes-128-gcm" {
			key = "shadowsocks16"
		}
		configValue[key] = map[string]interface{}{"name": name, "password": password}
	case "vmess":
		configValue["vmess"] = map[string]interface{}{"name": name, "uuid": uuidValue, "alterId": 0}
	case "vless":
		configValue["vless"] = map[string]interface{}{"name": name, "uuid": uuidValue, "flow": quickAddVlessFlow(request)}
	case "trojan":
		configValue["trojan"] = map[string]interface{}{"name": name, "password": password}
	case "hysteria2":
		configValue["hysteria2"] = map[string]interface{}{"name": name, "password": password}
	case "tuic":
		configValue["tuic"] = map[string]interface{}{"name": name, "uuid": uuidValue, "password": password}
	case "naive", "masque":
		configValue[request.Protocol] = map[string]interface{}{"username": name, "password": password}
	case "anytls", "shadowtls":
		configValue[request.Protocol] = map[string]interface{}{"name": name, "password": password}
	case "hysteria":
		configValue["hysteria"] = map[string]interface{}{"name": name, "auth_str": password}
	default:
		return nil, common.NewErrorf("protocol %q does not use clients", request.Protocol)
	}
	client := map[string]interface{}{
		"id": 0, "enable": true, "name": name, "config": configValue,
		"inbounds": ids, "links": []interface{}{}, "volume": 0, "expiry": 0,
		"up": 0, "down": 0, "desc": "", "group": "", "remark": "",
	}
	return json.Marshal(client)
}

func (s *LocalControlService) createRemoteQuickAddClient(request RemoteQuickAddRequest, name, password string, revision uint64, changeActor, publicHost string) (uint, uint64, error) {
	raw, err := protocolClient(request, name, password, []uint{})
	if err != nil {
		return 0, revision, err
	}
	_, revision, err = s.ConfigService.SaveWithRevision(
		revision, "clients", "new", raw, "", changeActor, publicHost,
	)
	if err != nil {
		return 0, revision, err
	}
	var saved model.Client
	if err = database.GetDB().Where("name = ?", name).Order("id desc").First(&saved).Error; err != nil {
		return 0, revision, err
	}
	return saved.Id, revision, nil
}

// generatedTLSName is an unused "auto-" name for a generated configuration.
func generatedTLSName(serverName string) (string, error) {
	cleanName := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' {
			return r
		}
		return '-'
	}, serverName)
	if cleanName == "" {
		cleanName = "managed-node"
	}
	return availableTLSName(generatedTLSNamePrefix + cleanName)
}

func newPinnedTLS(name, serverName string) (*model.Tls, error) {
	now := time.Now()
	key, certificate, err := panelutil.GenerateSelfSignedTLS(serverName, now, now.AddDate(0, 12, 0))
	if err != nil {
		return nil, err
	}
	pin := panelutil.CertSha256Base64(string(certificate))
	if pin == "" {
		return nil, common.NewError("generated TLS certificate is invalid")
	}
	return &model.Tls{
		Name:   name,
		Server: mustJSON(map[string]any{"enabled": true, "server_name": serverName, "key": pemLines(key), "certificate": pemLines(certificate)}),
		Client: mustJSON(map[string]any{"certificate": pemLines(certificate), "pinned_peer_certificate_sha256": []string{pin}}),
	}, nil
}

func (s *LocalControlService) createRemoteQuickAddTLS(serverName string, revision uint64, changeActor, publicHost string) (uint, uint64, error) {
	name, err := generatedTLSName(serverName)
	if err != nil {
		return 0, revision, err
	}
	tlsConfig, err := newPinnedTLS(name, serverName)
	if err != nil {
		return 0, revision, err
	}
	raw, err := json.Marshal(tlsConfig)
	if err != nil {
		return 0, revision, err
	}
	_, revision, err = s.ConfigService.SaveWithRevision(
		revision, "tls", "new", raw, "", changeActor, publicHost,
	)
	if err != nil {
		return 0, revision, err
	}
	var saved model.Tls
	if err = database.GetDB().Where("name = ?", name).First(&saved).Error; err != nil {
		return 0, revision, err
	}
	return saved.Id, revision, nil
}

package api

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"github.com/gin-gonic/gin"
)

type ApiService struct {
	service.SettingService
	service.UserService
	service.ConfigService
	service.ClientService
	service.TlsService
	service.InboundService
	service.OutboundService
	service.EndpointService
	service.ServicesService
	service.PanelService
	service.StatsService
	service.PortTrafficService
	service.ServerService
	service.AgentService
	service.ManagedAccessService
	service.ReverseProxyService
	service.UpdateService
	service.XrayInstallService
	service.SdwanService
}

func (a *ApiService) GetVersion(c *gin.Context) {
	switch c.Query("view") {
	case "branches":
		names, err := a.UpdateService.Branches()
		jsonObj(c, names, err)
		return
	case "status":
		info, err := a.UpdateService.Current()
		jsonObj(c, info, err)
		return
	}
	info, err := a.UpdateService.CheckVersion()
	jsonObj(c, info, err)
}

func (a *ApiService) UpdatePanel(c *gin.Context) {
	status, err := a.UpdateService.StartUpdate(c.PostForm("check_id"))
	jsonObj(c, status, err)
}

func (a *ApiService) GetXrayInstall(c *gin.Context) {
	jsonObj(c, a.XrayInstallService.Status(), nil)
}

func (a *ApiService) InstallXray(c *gin.Context) {
	status, err := a.XrayInstallService.StartInstall()
	jsonObj(c, status, err)
}

func (a *ApiService) SetXrayEnabled(c *gin.Context) {
	var request struct {
		Enabled bool `json:"enabled" form:"enabled"`
	}
	if err := c.ShouldBind(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	status, err := a.XrayInstallService.SetEnabled(request.Enabled)
	jsonObj(c, status, err)
}

func (a *ApiService) UninstallXray(c *gin.Context) {
	status, err := a.XrayInstallService.Uninstall()
	jsonObj(c, status, err)
}

type createAgentRequest struct {
	Meta     *service.AgentNodeMeta `json:"meta"`
	PanelURL string                 `json:"panel_url"`
	Name     string                 `json:"name"`
}

type connectLocalAgentRequest struct {
	ConnectURL string `json:"connect_url"`
	Address    string `json:"address"`
	Key        string `json:"key"`
	PublicURL  string `json:"public_url"`
	Insecure   bool   `json:"insecure"`
}

type controllerModeRequest struct {
	Profile string `json:"profile" form:"profile"`
	Enabled *bool  `json:"enabled" form:"enabled"`
}

func (a *ApiService) GetAgents(c *gin.Context) {
	nodes, err := a.AgentService.List()
	jsonObj(c, nodes, err)
}

func (a *ApiService) GetAgentTimeline(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	timeline, err := a.AgentService.Timeline(time.Now())
	jsonObj(c, timeline, err)
}

func (a *ApiService) GetPortTraffic(c *gin.Context) {
	result, err := a.PortTrafficService.GetPortTraffic()
	jsonObj(c, result, err)
}

func (a *ApiService) ResetPortTraffic(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		jsonMsg(c, "resetTraffic", common.NewError("invalid inbound id"))
		return
	}
	jsonMsg(c, "resetTraffic", a.InboundService.ResetTrafficUsage(uint(id)))
}

func (a *ApiService) GetAgentPortTraffic(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodPortTraffic, map[string]interface{}{}, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.PortTrafficResponse
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) ConnectLocalAgent(c *gin.Context) {
	var request connectLocalAgentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	connectURL := strings.TrimSpace(request.ConnectURL)
	if connectURL == "" {
		connectURL = strings.TrimSpace(request.Address) + "#" + strings.TrimSpace(request.Key)
	}
	result, err := a.AgentService.ConnectLocalController(connectURL, request.Insecure, request.PublicURL)
	jsonObj(c, result, err)
}

func (a *ApiService) CreateAgentPanelAccess(c *gin.Context) {
	if err := a.SettingService.RequireControllerControl(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	if !node.Managed || !node.Controllable {
		jsonObj(c, nil, common.NewError("managed server panel is offline or unavailable"))
		return
	}
	panelURL, err := service.NormalizePanelURL(node.Report.Panel.PublicURL)
	if err != nil {
		jsonObj(c, nil, common.NewError("managed server has not reported a public panel address"))
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodPanelAccess, service.ManagedPanelAccessRequest{Actor: GetLoginUser(c)}, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var grant service.ManagedPanelAccessGrant
	if err := json.Unmarshal(response.Payload, &grant); err != nil || strings.TrimSpace(grant.Token) == "" || grant.ExpiresAt <= time.Now().Unix() {
		jsonObj(c, nil, common.NewError("managed server returned an invalid panel access grant"))
		return
	}
	jsonObj(c, map[string]interface{}{"panel_url": panelURL, "token": grant.Token, "expires_at": grant.ExpiresAt}, nil)
}

func (a *ApiService) GetLocalAgentConnection(c *gin.Context) {
	status, err := a.AgentService.GetLocalControllerStatus()
	jsonObj(c, status, err)
}

func (a *ApiService) DisconnectLocalAgent(c *gin.Context) {
	status, err := a.AgentService.DisconnectLocalController()
	jsonObj(c, status, err)
}

func (a *ApiService) GetControllerMode(c *gin.Context) {
	status, err := a.SettingService.GetControllerModeStatus()
	jsonObj(c, status, err)
}

func (a *ApiService) SetControllerMode(c *gin.Context) {
	status, err := a.SettingService.GetControllerModeStatus()
	jsonObj(c, status, err)
}

func (a *ApiService) GetAgent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	node, err := a.AgentService.Get(uint(id))
	jsonObj(c, node, err)
}

// GetAgentMetrics returns stored history; range is in seconds (up to 31 days).
func (a *ApiService) GetAgentMetrics(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	rangeSeconds, err := strconv.ParseInt(c.DefaultQuery("range", "3600"), 10, 64)
	if err != nil {
		jsonObj(c, nil, common.NewError("invalid metric range"))
		return
	}
	points, err := a.AgentService.Metrics(uint(id), rangeSeconds)
	jsonObj(c, points, err)
}

func (a *ApiService) UpdateAgentBilling(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var edit struct {
		Before  *service.AgentNodeMeta `json:"before"`
		Billing *service.AgentNodeMeta `json:"billing"`
	}
	if err = c.ShouldBindJSON(&edit); err != nil || edit.Before == nil || edit.Billing == nil {
		jsonObj(c, nil, common.NewError("missing original or updated billing fields"))
		return
	}
	node, err := a.AgentService.UpdateBilling(id, *edit.Before, *edit.Billing)
	if err == service.ErrBillingConflict {
		c.JSON(http.StatusConflict, Msg{Msg: err.Error(), Obj: gin.H{"conflict": true}})
		return
	}
	jsonObj(c, node, err)
}

func (a *ApiService) UpdateAgent(c *gin.Context) {
	if err := a.SettingService.RequireControllerControl(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	var request service.AgentUpdate
	if err := c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Update(uint(id), request)
	jsonObj(c, node, err)
}

func (a *ApiService) GetAgentInbounds(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodInboundList, map[string]interface{}{}, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.RemoteInboundList
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) GetAgentInboundEditor(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	inboundID, err := strconv.ParseUint(c.Query("id"), 10, 32)
	if c.Query("id") == "" {
		inboundID = 0
		err = nil
	}
	if err != nil {
		jsonObj(c, nil, common.NewError("invalid inbound id"))
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodInboundEdit, map[string]interface{}{"id": inboundID}, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.RemoteInboundEditor
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

type saveAgentInboundRequest struct {
	Action           string          `json:"action"`
	Data             json.RawMessage `json:"data"`
	InitUsers        []uint          `json:"init_users"`
	CreateUser       bool            `json:"create_user,omitempty"`
	ExpectedRevision uint64          `json:"expected_revision"`
}

func (a *ApiService) SaveAgentInbound(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var request saveAgentInboundRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if err := c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	if request.CreateUser && !slices.Contains(node.Report.Panel.Capabilities, agent.CapabilityInboundUserV1) {
		jsonObj(c, nil, errors.New("upgrade the target panel before creating a dedicated inbound user"))
		return
	}
	publicHost := managedNodePublicHost(node)
	payload := service.RemoteInboundSaveRequest{
		Action: request.Action, Data: request.Data, InitUsers: request.InitUsers, CreateUser: request.CreateUser,
		ExpectedRevision: request.ExpectedRevision, Actor: GetLoginUser(c), PublicHost: publicHost,
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodInboundSave, payload, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.RemoteInboundSaveResponse
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) QuickAddAgentInbounds(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var request service.RemoteQuickAddRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err = c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	request.Actor = GetLoginUser(c)
	request.PublicHost = managedNodePublicHost(node)
	if request.Cloudflare != nil && !slices.Contains(node.Report.Panel.Capabilities, "inbounds.cloudflare.v1") {
		jsonObj(c, nil, errors.New("upgrade the target panel to support Cloudflare origins"))
		return
	}
	explicitCore := strings.TrimSpace(request.CoreType) != ""
	if err := a.SettingService.ApplyNodeCore(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	missing := request.CoreType == model.CoreTypeXray && slices.Contains(node.Report.Panel.Capabilities, "inbounds.xray.missing."+strings.ToLower(strings.TrimSpace(request.Protocol)))
	if !explicitCore && (missing || !agentNodeSupportsCore(node, request.CoreType)) {
		request.FallbackCore()
	}
	request.IncludeLinks = slices.Contains(node.Report.Panel.Capabilities, "inbounds.quick_add.links.v1")
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodInboundQuickAdd, request, request.Actor)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.RemoteQuickAddResponse
	err = json.Unmarshal(response.Payload, &result)
	if err == nil && !request.IncludeLinks {
		for i := range result.Created {
			result.Created[i].Link = ""
		}
	}
	jsonObj(c, result, err)
}

func agentNodeSupportsCore(node *service.AgentNodeView, coreType string) bool {
	switch coreType {
	case "", model.CoreTypeSingBox:
		return true
	case model.CoreTypeHysteria:
		return node != nil && slices.Contains(node.Report.Panel.Capabilities, "inbounds.hysteria2.official.v1")
	case model.CoreTypeXray:
		if node == nil {
			return false
		}
		cores := node.Report.Cores
		if cores.XrayDisabled || (cores.XrayAvailable != nil && !*cores.XrayAvailable) {
			return false
		}
		if slices.Contains(node.Report.Panel.Capabilities, "inbounds.cores.v1") {
			return slices.Contains(node.Report.Panel.Capabilities, "inbounds.xray.v1")
		}
		if cores.XrayAvailable != nil {
			return *cores.XrayAvailable
		}
		return cores.XrayVersion != ""
	default:
		return false
	}
}

// QuickAddLocalInbounds creates one-click nodes on this panel with the same
// implementation managed servers use, so both produce identical nodes.
func (a *ApiService) QuickAddLocalInbounds(c *gin.Context) {
	var request service.RemoteQuickAddRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if strings.TrimSpace(request.PublicHost) == "" {
		request.PublicHost = strings.Trim(getHostname(c), "[]")
	}
	result, err := (&service.LocalControlService{}).QuickAddLocalInbounds(request, GetLoginUser(c))
	jsonObj(c, result, err)
}

func (a *ApiService) GetAgentRelayData(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodRelayGet, map[string]interface{}{}, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.RelayData
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) CreateAgentRelay(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var request service.RelayCreateRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if err = c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	actor := GetLoginUser(c)
	payload := service.RemoteRelayCreateRequest{
		Request: request, Actor: actor, PublicHost: managedNodePublicHost(node),
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodRelayCreate, payload, actor)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result map[string]interface{}
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) DeleteAgentRelay(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	relayID, err := parseAgentRelayID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	actor := GetLoginUser(c)
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodRelayDelete, service.RemoteRelayDeleteRequest{ID: relayID, Actor: actor}, actor)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result map[string]bool
	err = json.Unmarshal(response.Payload, &result)
	jsonObj(c, result, err)
}

func (a *ApiService) ExportAgentRelayBitBrowser(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	relayID, err := parseAgentRelayID(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	response, err := a.AgentService.DispatchRPC(id, agent.RPCMethodRelayExport, service.RemoteRelayExportRequest{ID: relayID}, GetLoginUser(c))
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	var result service.RemoteRelayExportResponse
	if err = json.Unmarshal(response.Payload, &result); err != nil {
		c.String(http.StatusBadGateway, "%s", err.Error())
		return
	}
	data, err := base64.StdEncoding.DecodeString(result.ContentBase64)
	if err != nil {
		c.String(http.StatusBadGateway, "invalid managed relay export")
		return
	}
	c.Header("Content-Disposition", "attachment; filename=1s-ui-bitbrowser-relay-"+strconv.FormatUint(uint64(relayID), 10)+".xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

func parseAgentRelayID(c *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(c.Param("relayId"), 10, 32)
	if err != nil || id == 0 {
		return 0, common.NewError("invalid relay pool id")
	}
	return uint(id), nil
}

func parseAgentNodeID(c *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		return 0, common.NewError("invalid agent node id")
	}
	return uint(id), nil
}

func managedNodePublicHost(node *service.AgentNodeView) string {
	return service.ManagedNodePublicHost(node)
}

type agentCommandRequest struct {
	Type string                 `json:"type"`
	Args map[string]interface{} `json:"args"`
}

func (a *ApiService) ControlAgent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	var req agentCommandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if strings.TrimSpace(req.Type) == "" {
		jsonObj(c, nil, common.NewError("command type is required"))
		return
	}
	result, err := a.AgentService.DispatchCommand(uint(id), strings.TrimSpace(req.Type), req.Args, GetLoginUser(c))
	jsonObj(c, result, err)
}

func (a *ApiService) ListAgentCommands(c *gin.Context) {
	jsonObj(c, a.AgentService.ListCommands(), nil)
}

type agentBatchCommandRequest struct {
	IDs  []uint                 `json:"ids"`
	Type string                 `json:"type"`
	Args map[string]interface{} `json:"args"`
}

func (a *ApiService) ControlAgentsBatch(c *gin.Context) {
	var req agentBatchCommandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if strings.TrimSpace(req.Type) == "" {
		jsonObj(c, nil, common.NewError("command type is required"))
		return
	}
	if len(req.IDs) == 0 {
		jsonObj(c, nil, common.NewError("ids is required"))
		return
	}
	results, err := a.AgentService.DispatchBatch(req.IDs, strings.TrimSpace(req.Type), req.Args, GetLoginUser(c))
	jsonObj(c, results, err)
}

func (a *ApiService) CreateAgent(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	var request createAgentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		jsonObj(c, nil, err)
		return
	}
	base := strings.TrimSpace(request.PanelURL)
	if base != "" {
		u, e := url.Parse(base)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			jsonObj(c, nil, common.NewError("invalid reachable panel URL"))
			return
		}
	}
	enrollment, err := a.AgentService.CreateWithMeta(request.Name, request.Meta)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	if base != "" {
		pair := strings.TrimRight(base, "/") + "/agent/v1/pair#" + enrollment.PairCode
		result := agentConnectionResponse(pair)
		result["node"] = enrollment.Node
		result["pair_expires_at"] = enrollment.PairExpiresAt
		jsonObj(c, result, nil)
		return
	}
	jsonObj(c, a.agentEnrollmentResponse(c, enrollment), nil)
}

func (a *ApiService) CreateAgentEnrollmentLink(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	webPath, err := a.SettingService.GetWebPath()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	panelURL := panelURLForRequest(c, webPath)
	expiresAt := a.SettingService.OpenAgentAddressPairing(0)
	result := agentConnectionResponse(panelURL)
	result["simple_address"] = panelURL
	result["pair_expires_at"] = expiresAt
	jsonObj(c, result, nil)
}

func (a *ApiService) GetAgentEnrollmentKey(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	webPath, err := a.SettingService.GetWebPath()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	jsonObj(c, map[string]interface{}{
		"configured": a.SettingService.HasAgentEnrollmentKey(),
		"panel_url":  panelURLForRequest(c, webPath),
	}, nil)
}

// CreateAgentEnrollmentKey issues a reusable key for servers that bind with
// "panel address + key", such as a fnOS NAS. Issuing a new key revokes the
// previous one; servers that already enrolled keep their own tokens.
func (a *ApiService) CreateAgentEnrollmentKey(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	webPath, err := a.SettingService.GetWebPath()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	key, err := a.SettingService.RotateAgentEnrollmentKey()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	panelURL := panelURLForRequest(c, webPath)
	mirror, line := chinaMirror()
	jsonObj(c, map[string]interface{}{
		"configured":     true,
		"panel_url":      panelURL,
		"key":            key,
		"command":        agentKeyInstallCommand(panelURL, key),
		"nas_command":    agentKeySudoInstallCommand(panelURL, key),
		"cn_command":     chinaCommand(agentKeyInstallCommand(panelURL, key)),
		"cn_nas_command": chinaAgentKeySudoInstallCommand(panelURL, key),
		// The full 1S-UI as a client device of this controller (fnOS, Linux).
		"client_command":        clientKeyInstallCommand(panelURL, key),
		"client_nas_command":    clientKeySudoInstallCommand(panelURL, key),
		"cn_client_command":     chinaCommand(clientKeyInstallCommand(panelURL, key)),
		"cn_client_nas_command": chinaClientKeySudoInstallCommand(panelURL, key),
		"openwrt_command":       openwrtKeyInstallCommand(panelURL, key, "", ""),
		"cn_openwrt_command":    openwrtKeyInstallCommand(panelURL, key, mirror, line),
	}, nil)
}

func (a *ApiService) RevokeAgentEnrollmentKey(c *gin.Context) {
	if err := a.SettingService.RequireControllerMode(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	jsonObj(c, map[string]interface{}{"configured": false}, a.SettingService.RevokeAgentEnrollmentKey())
}

func (a *ApiService) RotateAgent(c *gin.Context) {
	if err := a.SettingService.RequireControllerControl(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	if _, err := a.AgentService.Get(uint(id)); err != nil {
		jsonObj(c, nil, err)
		return
	}
	webPath, err := a.SettingService.GetWebPath()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	panelURL := panelURLForRequest(c, webPath)
	expiresAt := a.SettingService.OpenAgentAddressPairing(uint(id))
	result := agentConnectionResponse(panelURL)
	result["simple_address"] = panelURL
	result["pair_expires_at"] = expiresAt
	jsonObj(c, result, nil)
}

func (a *ApiService) DeleteAgent(c *gin.Context) {
	if err := a.SettingService.RequireControllerControl(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonObj(c, nil, common.NewError("invalid agent node id"))
		return
	}
	jsonMsg(c, "agents", a.AgentService.Delete(uint(id)))
}

func (a *ApiService) agentEnrollmentResponse(c *gin.Context, enrollment *service.AgentEnrollment) map[string]interface{} {
	webPath, _ := a.SettingService.GetWebPath()
	panelURL := panelURLForRequest(c, webPath)
	pairURL := strings.TrimRight(panelURL, "/") + "/agent/v1/pair#" + enrollment.PairCode
	command := "bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-agent.sh) --connect " +
		shellQuote(pairURL) + " --version " + shellQuote(config.GetVersion())
	managedCommand := managedPanelInstallCommand(pairURL)
	legacyCommand := "bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-agent.sh) --panel " +
		shellQuote(panelURL) + " --token " + shellQuote(enrollment.Token) + " --version " + shellQuote(config.GetVersion())
	legacyManagedCommand := "bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh) --managed-client -y --controller " +
		shellQuote(panelURL) + " --agent-token " + shellQuote(enrollment.Token) + " " + shellQuote(config.GetVersion())
	return map[string]interface{}{
		"node": enrollment.Node, "token": enrollment.Token,
		"panel_url": panelURL, "connect_url": pairURL, "pair_url": pairURL, "pair_expires_at": enrollment.PairExpiresAt,
		"command": command, "managed_command": managedCommand,
		"cn_command": chinaCommand(command), "cn_managed_command": chinaCommand(managedCommand),
		"legacy_command": legacyCommand, "legacy_managed_command": legacyManagedCommand,
	}
}

func agentConnectionResponse(connectURL string) map[string]interface{} {
	command := "bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-agent.sh) --connect " +
		shellQuote(connectURL) + " --version " + shellQuote(config.GetVersion())
	managedCommand := managedPanelInstallCommand(connectURL)
	return map[string]interface{}{
		"connect_url": connectURL,
		"command":     command, "managed_command": managedCommand,
		"cn_command": chinaCommand(command), "cn_managed_command": chinaCommand(managedCommand),
	}
}

// defaultChinaMirror is the GitHub mirror the mainland China install commands
// use when none is set under Settings.
const defaultChinaMirror = "https://ghfast.top/"

// chinaMirror returns the mirror prefix mainland China install commands
// download through and the --mirror value that passes it to the installer.
func chinaMirror() (mirror, line string) {
	if database.GetDB() != nil {
		mirror, _ = (&service.SettingService{}).GetGitHubMirror()
	}
	if mirror == "" {
		return defaultChinaMirror, "cn"
	}
	return mirror, shellQuote(mirror)
}

// chinaCommand is an install command for servers in mainland China: the
// script comes through a GitHub mirror and downloads through it too.
func chinaCommand(command string) string {
	mirror, line := chinaMirror()
	const raw = "https://raw.githubusercontent.com/"
	index := strings.Index(command, raw)
	if index < 0 {
		return command
	}
	scriptEnd := strings.Index(command[index:], ")")
	if scriptEnd < 0 {
		return command
	}
	scriptEnd += index
	return command[:index] + mirror + command[index:scriptEnd] + ") --mirror " + line + command[scriptEnd+1:]
}

const (
	agentInstallerURL   = "https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-agent.sh"
	panelInstallerURL   = "https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh"
	openwrtInstallerURL = "https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-openwrt.sh"
)

// agentKeyArgs binds with "panel address + key"; install-agent.sh and
// install-openwrt.sh take the release in --version.
func agentKeyArgs(panelURL, key string) string {
	return " --panel " + shellQuote(panelURL) + " --key " + shellQuote(key) + " --version " + shellQuote(config.GetVersion())
}

// clientKeyArgs is agentKeyArgs for install.sh, which takes the release as
// its last argument.
func clientKeyArgs(panelURL, key string) string {
	return " --panel " + shellQuote(panelURL) + " --key " + shellQuote(key) + " " + shellQuote(config.GetVersion())
}

// agentKeyInstallCommand is for a root shell.
func agentKeyInstallCommand(panelURL, key string) string {
	return "bash <(curl -fsSL " + agentInstallerURL + ")" + agentKeyArgs(panelURL, key)
}

// sudoScriptCommand saves an installer and runs it with sudo. It works from a
// normal admin login such as fnOS SSH, where "sudo bash <(...)" cannot read
// the process substitution.
func sudoScriptCommand(url, file, args string) string {
	return "curl -fsSL " + url + " -o " + file + " && sudo bash " + file + args
}

func agentKeySudoInstallCommand(panelURL, key string) string {
	return sudoScriptCommand(agentInstallerURL, "/tmp/1s-ui-agent.sh", agentKeyArgs(panelURL, key))
}

// chinaAgentKeySudoInstallCommand is agentKeySudoInstallCommand through the
// mainland China download line.
func chinaAgentKeySudoInstallCommand(panelURL, key string) string {
	mirror, line := chinaMirror()
	return sudoScriptCommand(mirror+agentInstallerURL, "/tmp/1s-ui-agent.sh", agentKeyArgs(panelURL, key)+" --mirror "+line)
}

// clientKeyInstallCommand installs the full 1S-UI bound to this controller:
// a client that proxies like v2rayN and relays node checks and speed tests.
func clientKeyInstallCommand(panelURL, key string) string {
	return "bash <(curl -Ls " + panelInstallerURL + ")" + clientKeyArgs(panelURL, key)
}

func clientKeySudoInstallCommand(panelURL, key string) string {
	return sudoScriptCommand(panelInstallerURL, "/tmp/1s-ui.sh", clientKeyArgs(panelURL, key))
}

func chinaClientKeySudoInstallCommand(panelURL, key string) string {
	mirror, line := chinaMirror()
	return sudoScriptCommand(mirror+panelInstallerURL, "/tmp/1s-ui.sh", clientKeyArgs(panelURL, key)+" --mirror "+line)
}

// openwrtKeyInstallCommand installs the one-process OpenWrt build bound to
// this controller. OpenWrt ships wget (uclient-fetch) and BusyBox ash, not
// curl and bash. In mainland China the script comes through mirror and
// downloads the release through line.
func openwrtKeyInstallCommand(panelURL, key, mirror, line string) string {
	args := agentKeyArgs(panelURL, key)
	if line != "" {
		args += " --mirror " + line
	}
	return "wget -O /tmp/1s-ui-openwrt.sh " + mirror + openwrtInstallerURL + " && sh /tmp/1s-ui-openwrt.sh" + args
}

func managedPanelInstallCommand(connectURL string) string {
	return "bash <(curl -fsSL " + panelInstallerURL + ") --connect " + shellQuote(connectURL)
}

func panelURLForRequest(c *gin.Context, webPath string) string {
	scheme := "http"
	if requestIsHTTPS(c) {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + webPath
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func (a *ApiService) LoadData(c *gin.Context) {
	data, err := a.getData(c)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonObj(c, data, nil)
}

func (a *ApiService) getData(c *gin.Context) (interface{}, error) {
	data := make(map[string]interface{})
	serverTime := time.Now().UnixMilli()
	data["panelVersion"] = config.GetVersion()
	data["inboundNewUser"] = true
	data["hostRequirements"] = a.ServerService.GetHostRequirements()
	controllerMode, err := a.SettingService.GetControllerModeStatus()
	if err != nil {
		return nil, err
	}
	data["controllerMode"] = controllerMode
	if message := a.ServerService.LastCoreError(); message != "" {
		data["lastLog"] = message
	}
	// A summary must never advance an editor's configuration cursor.
	switch c.Query("view") {
	case "shell":
		return data, nil
	case "overview":
		data["overview"], err = a.StatsService.Overview()
		return data, err
	}

	lu := c.Query("lu")
	revision, err := a.ConfigService.CurrentRevision()
	if err != nil {
		return nil, err
	}
	data["revision"] = revision
	isUpdated, err := a.ConfigService.CheckChanges(lu)
	if known := c.Query("revision"); known != "" {
		isUpdated = isUpdated || known != strconv.FormatUint(revision, 10)
	}
	if err != nil {
		return "", err
	}
	data["onlines"], err = a.StatsService.GetOnlines()
	if err != nil {
		return "", err
	}
	data["lastUpdate"] = serverTime
	if isUpdated {
		config, err := a.SettingService.GetConfig()
		if err != nil {
			return "", err
		}
		clients, err := a.ClientService.GetAll()
		if err != nil {
			return "", err
		}
		tlsConfigs, err := a.TlsService.GetAll()
		if err != nil {
			return "", err
		}
		inbounds, err := a.InboundService.GetAll()
		if err != nil {
			return "", err
		}
		outbounds, err := a.OutboundService.GetAll()
		if err != nil {
			return "", err
		}
		endpoints, err := a.EndpointService.GetAll()
		if err != nil {
			return "", err
		}
		services, err := a.ServicesService.GetAll()
		if err != nil {
			return "", err
		}
		subURI, err := a.SettingService.GetFinalSubURI(getHostname(c))
		if err != nil {
			return "", err
		}
		trafficAge, err := a.SettingService.GetTrafficAge()
		if err != nil {
			return "", err
		}
		data["nodeCores"], err = a.SettingService.NodeCores()
		if err != nil {
			return nil, err
		}
		data["routing"], err = service.ReadRoutingInfo()
		if err != nil {
			return nil, err
		}
		data["config"] = json.RawMessage(config)
		data["clients"] = clients
		data["tls"] = tlsConfigs
		data["inbounds"] = inbounds
		data["outbounds"] = outbounds
		data["endpoints"] = endpoints
		data["services"] = services
		data["subURI"] = subURI
		data["enableTraffic"] = trafficAge > 0
	}

	return data, nil
}

func (a *ApiService) LoadPartialData(c *gin.Context, objs []string) error {
	revision, err := a.ConfigService.CurrentRevision()
	if err != nil {
		return err
	}
	return a.loadPartialData(c, objs, gin.H{"revision": revision})
}

func (a *ApiService) loadPartialData(c *gin.Context, objs []string, data gin.H) error {
	id := c.Query("id")

	for _, obj := range objs {
		switch obj {
		case "inbounds":
			inbounds, err := a.InboundService.Get(id)
			if err != nil {
				return err
			}
			data[obj] = inbounds
		case "outbounds":
			outbounds, err := a.OutboundService.GetAll()
			if err != nil {
				return err
			}
			data[obj] = outbounds
			data["routing"], err = service.ReadRoutingInfo()
			if err != nil {
				return err
			}
		case "endpoints":
			endpoints, err := a.EndpointService.GetAll()
			if err != nil {
				return err
			}
			data[obj] = endpoints
		case "services":
			services, err := a.ServicesService.GetAll()
			if err != nil {
				return err
			}
			data[obj] = services
		case "tls":
			tlsConfigs, err := a.TlsService.GetAll()
			if err != nil {
				return err
			}
			data[obj] = tlsConfigs
		case "clients":
			clients, err := a.ClientService.Get(id)
			if err != nil {
				return err
			}
			data[obj] = clients
		case "xrayRoutes":
			routing, err := service.ReadRoutingInfo()
			if err != nil {
				return err
			}
			data["routing"] = routing
		case "config":
			config, err := a.SettingService.GetConfig()
			if err != nil {
				return err
			}
			data[obj] = json.RawMessage(config)
		case "settings":
			settings, err := a.SettingService.GetAllSetting()
			if err != nil {
				return err
			}
			data[obj] = settings
		}
	}

	jsonObj(c, data, nil)
	return nil
}

func (a *ApiService) GetUsers(c *gin.Context) {
	users, err := a.UserService.GetUsers()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonObj(c, *users, nil)
}

func (a *ApiService) GetSettings(c *gin.Context) {
	if c.Query("snapshot") == "1" {
		if err := a.LoadPartialData(c, []string{"settings"}); err != nil {
			jsonMsg(c, "", err)
		}
		return
	}
	data, err := a.SettingService.GetAllSetting()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonObj(c, data, err)
}

func (a *ApiService) GetStats(c *gin.Context) {
	resource := c.Query("resource")
	tag := c.Query("tag")
	limit, err := strconv.Atoi(c.Query("limit"))
	if err != nil {
		limit = 100
	}
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	data, err := a.StatsService.GetStats(resource, tag, limit, start, end)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonObj(c, data, err)
}

func (a *ApiService) GetUserTraffic(c *gin.Context) {
	start, _ := strconv.ParseInt(c.Query("start"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	data, err := a.StatsService.GetUserTrafficRanking(start, end, limit)
	jsonObj(c, data, err)
}

func (a *ApiService) GetStatus(c *gin.Context) {
	request := c.Query("r")
	result := a.ServerService.GetStatus(request)
	jsonObj(c, result, nil)
}

func (a *ApiService) GetOnlines(c *gin.Context) {
	onlines, err := a.StatsService.GetOnlines()
	jsonObj(c, onlines, err)
}

func (a *ApiService) GetLogs(c *gin.Context) {
	count := c.Query("c")
	level := c.Query("l")
	logs := a.ServerService.GetLogs(count, level)
	jsonObj(c, logs, nil)
}

func (a *ApiService) CheckChanges(c *gin.Context) {
	actor := c.Query("a")
	chngKey := c.Query("k")
	count := c.Query("c")
	changes := a.ConfigService.GetChanges(actor, chngKey, count)
	jsonObj(c, changes, nil)
}

func (a *ApiService) GetKeypairs(c *gin.Context) {
	kType := c.Query("k")
	options := c.Query("o")
	keypair := a.ServerService.GenKeypair(kType, options)
	jsonObj(c, keypair, nil)
}

func (a *ApiService) GetDb(c *gin.Context) {
	exclude := c.Query("exclude")
	backupPath, cleanup, err := database.CreateBackupFile(exclude)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	defer cleanup()
	file, err := os.Open(backupPath)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	defer file.Close()
	if stat, err := file.Stat(); err == nil {
		c.Header("Content-Length", strconv.FormatInt(stat.Size(), 10))
	}
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", "attachment; filename=s-ui_"+time.Now().Format("20060102-150405")+".db")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, file)
}

func (a *ApiService) postActions(c *gin.Context) (string, json.RawMessage, error) {
	var data map[string]json.RawMessage
	err := c.ShouldBind(&data)
	if err != nil {
		return "", nil, err
	}
	return string(data["action"]), data["data"], nil
}

func (a *ApiService) Login(c *gin.Context) {
	needsSetup, err := a.UserService.NeedsSetup()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	if needsSetup {
		jsonMsg(c, "", common.NewError("panel setup is required"))
		return
	}
	remoteIP := getRemoteIp(c)
	loginUser, err := a.UserService.Login(c.Request.FormValue("user"), c.Request.FormValue("pass"), remoteIP)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}

	sessionMaxAge, err := a.SettingService.GetSessionMaxAge()
	if err != nil {
		logger.Infof("Unable to get session's max age from DB")
	}

	err = SetLoginUser(c, loginUser, sessionMaxAge)
	if err == nil {
		logger.Info("user ", loginUser, " login success")
	} else {
		logger.Warning("login failed: ", err)
		jsonMsg(c, "", common.NewError("could not save login session"))
		return
	}

	jsonMsg(c, "", nil)
}

func (a *ApiService) SetupStatus(c *gin.Context) {
	required, err := a.UserService.NeedsSetup()
	state := map[string]any{"required": required, "authenticated": IsLogin(c)}
	if required {
		if role, e := a.SettingService.GetControllerModeStatus(); e == nil {
			state["profile"] = role.Profile
			state["can_enable"] = role.CanEnable
		}
	}
	jsonObj(c, state, err)
}

func (a *ApiService) Setup(c *gin.Context) {
	if !requestOriginAllowed(c) {
		jsonMsg(c, "", common.NewError("cross-site setup request rejected"))
		return
	}
	password := c.Request.FormValue("password")
	if password != c.Request.FormValue("confirmPassword") {
		jsonMsg(c, "", common.NewError("password confirmation does not match"))
		return
	}
	username, err := a.UserService.InitializePanel(c.Request.FormValue("username"), password, c.Request.FormValue("authMode"), c.Request.FormValue("profile"))
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	sessionMaxAge, err := a.SettingService.GetSessionMaxAge()
	if err != nil {
		logger.Infof("Unable to get session's max age from DB")
	}
	if err = SetLoginUser(c, username, sessionMaxAge); err != nil {
		jsonMsg(c, "", err)
		return
	}
	logger.Info("initial administrator created")
	jsonMsg(c, "", nil)
}

func (a *ApiService) ManagedLogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	webPath, err := a.SettingService.GetWebPath()
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/")
		return
	}
	loginPath := strings.TrimRight(webPath, "/") + "/login?managed=failed"
	username, err := a.ManagedAccessService.Consume(strings.TrimSpace(c.PostForm("token")))
	if err != nil {
		c.Redirect(http.StatusSeeOther, loginPath)
		return
	}
	sessionMaxAge, err := a.SettingService.GetSessionMaxAge()
	if err != nil {
		logger.Infof("Unable to get session's max age from DB")
	}
	if err := SetLoginUser(c, username, sessionMaxAge); err != nil {
		c.Redirect(http.StatusSeeOther, loginPath)
		return
	}
	c.Redirect(http.StatusSeeOther, webPath)
}

func (a *ApiService) ChangePass(c *gin.Context) {
	id := c.Request.FormValue("id")
	oldPass := c.Request.FormValue("oldPass")
	newUsername := strings.TrimSpace(c.Request.FormValue("newUsername"))
	newPass := c.Request.FormValue("newPass")
	var previousUsername string
	if db := database.GetDB(); db != nil {
		_ = db.Model(&model.User{}).Where("id = ?", id).Select("username").Scan(&previousUsername).Error
	}
	err := a.UserService.ChangePass(id, oldPass, newUsername, newPass)
	if err == nil {
		if current := GetLoginUser(c); current != "" && current == previousUsername && newUsername != "" && newUsername != current {
			sessionMaxAge, _ := a.SettingService.GetSessionMaxAge()
			_ = SetLoginUser(c, newUsername, sessionMaxAge)
		}
		logger.Info("change user credentials success")
		jsonMsg(c, "save", nil)
	} else {
		logger.Warning("change user credentials failed:", err)
		jsonMsg(c, "", err)
	}
}

func (a *ApiService) Save(c *gin.Context, loginUser string, requireRevision bool) {
	hostname := getHostname(c)
	obj := c.Request.FormValue("object")
	act := c.Request.FormValue("action")
	data := c.Request.FormValue("data")
	initUsers := c.Request.FormValue("initUsers")
	raw := c.Request.FormValue("expected_revision")
	if raw == "" && !requireRevision { // Existing token API clients can opt in without changing their response shape.
		objs, err := a.ConfigService.Save(obj, act, json.RawMessage(data), initUsers, loginUser, hostname)
		if err == nil {
			err = a.LoadPartialData(c, objs)
		}
		if err != nil {
			jsonMsg(c, "save", err)
		}
		return
	}
	expected, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, Msg{Msg: "expected_revision is required; reload the configuration"})
		return
	}
	objs, revision, err := a.ConfigService.SaveWithRevision(expected, obj, act, json.RawMessage(data), initUsers, loginUser, hostname)
	result := gin.H{"revision": revision}
	var conflict *service.ConfigRevisionConflictError
	var apply *service.ConfigApplyError
	switch {
	case errors.As(err, &conflict):
		c.JSON(http.StatusConflict, Msg{Msg: err.Error(), Obj: gin.H{"conflict": true, "revision": revision}})
		return
	case errors.As(err, &apply):
		result["apply_error"] = apply.Error()
	case err != nil:
		jsonMsg(c, "save", err)
		return
	}
	result["saved"] = true
	if err = a.loadPartialData(c, objs, result); err != nil {
		// The write committed. Never invite a duplicate submission if the subsequent read fails.
		result["refresh_error"] = err.Error()
		jsonObj(c, result, nil)
	}
}

func (a *ApiService) RestartApp(c *gin.Context) {
	err := a.PanelService.RestartPanel(3 * time.Second)
	jsonMsg(c, "restartApp", err)
}

func (a *ApiService) RestartSb(c *gin.Context) {
	err := a.ConfigService.RestartSingBoxCore()
	jsonMsg(c, "restartSb", err)
}

func (a *ApiService) ResetTraffic(c *gin.Context) {
	if err := a.ClientService.ResetAllClientsTraffic(); err != nil {
		jsonMsg(c, "resetTraffic", err)
		return
	}
	err := a.ConfigService.RestartCore()
	jsonMsg(c, "resetTraffic", err)
}

func (a *ApiService) RefreshClientLinks(c *gin.Context) {
	// Only the empty object selects all clients. Reject malformed IDs instead
	// of allowing a failed conversion to turn a single refresh into a batch.
	var request *struct {
		ID json.RawMessage `json:"id"`
	}
	var id uint
	if networkBody(c, &request) != nil || request == nil ||
		(request.ID != nil && (json.Unmarshal(request.ID, &id) != nil || id == 0)) {
		jsonObj(c, nil, errors.New("invalid client link refresh request"))
		return
	}
	result, err := a.ClientService.RefreshLinks(id)
	jsonObj(c, result, err)
}

func (a *ApiService) RestartXray(c *gin.Context) {
	err := a.ConfigService.RestartXrayCore()
	jsonMsg(c, "restartXray", err)
}

func (a *ApiService) StopXray(c *gin.Context) {
	err := a.ConfigService.StopXrayCore()
	jsonMsg(c, "stopXray", err)
}

func (a *ApiService) LinkConvert(c *gin.Context) {
	link := c.Request.FormValue("link")
	result, _, err := util.GetOutbound(link, 0)
	jsonObj(c, result, err)
}

func (a *ApiService) SubConvert(c *gin.Context) {
	link := c.Request.FormValue("link")
	result, err := util.GetExternalSub(link)
	jsonObj(c, result, err)
}

func (a *ApiService) ImportDb(c *gin.Context) {
	const maxImportDBBytes = 256 << 20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportDBBytes)
	file, _, err := c.Request.FormFile("db")
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	defer file.Close()
	err = database.ImportDB(file)
	jsonMsg(c, "", err)
}

func (a *ApiService) Logout(c *gin.Context) {
	loginUser := GetLoginUser(c)
	if loginUser != "" {
		logger.Infof("user %s logout", loginUser)
	}
	ClearSession(c)
	jsonMsg(c, "", nil)
}

func (a *ApiService) LoadTokens() ([]byte, error) {
	return a.UserService.LoadTokens()
}

func (a *ApiService) GetTokens(c *gin.Context) {
	loginUser := GetLoginUser(c)
	tokens, err := a.UserService.GetUserTokens(loginUser)
	jsonObj(c, tokens, err)
}

func (a *ApiService) AddToken(c *gin.Context) {
	loginUser := GetLoginUser(c)
	expiry := c.Request.FormValue("expiry")
	expiryInt, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	desc := c.Request.FormValue("desc")
	token, err := a.UserService.AddToken(loginUser, expiryInt, desc)
	jsonObj(c, token, err)
}

func (a *ApiService) DeleteToken(c *gin.Context) {
	tokenId := c.Request.FormValue("id")
	err := a.UserService.DeleteToken(tokenId)
	jsonMsg(c, "", err)
}

func (a *ApiService) GetSingboxConfig(c *gin.Context) {
	rawConfig, err := a.ConfigService.GetConfig("")
	if err != nil {
		c.Status(400)
		c.Writer.WriteString(err.Error())
		return
	}
	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", "attachment; filename=config_"+time.Now().Format("20060102-150405")+".json")
	c.IndentedJSON(http.StatusOK, json.RawMessage(*rawConfig))
}

func (a *ApiService) GetXrayConfig(c *gin.Context) {
	rawConfig, err := a.ConfigService.GetXrayConfig()
	if err != nil {
		c.Status(400)
		c.Writer.WriteString(err.Error())
		return
	}
	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", "attachment; filename=xray_config_"+time.Now().Format("20060102-150405")+".json")
	c.IndentedJSON(http.StatusOK, json.RawMessage(*rawConfig))
}

func (a *ApiService) GetCheckXray(c *gin.Context) {
	jsonObj(c, a.ConfigService.CheckXray(), nil)
}

func (a *ApiService) GetCheckOutbound(c *gin.Context) {
	tag := c.Query("tag")
	link := c.Query("link")
	result := a.ConfigService.CheckOutbound(tag, link)
	jsonObj(c, result, nil)
}

func (a *ApiService) GetCheckWarp(c *gin.Context) {
	tag := c.Query("tag")
	link := c.Query("link")
	result := a.ConfigService.CheckWarp(tag, link)
	jsonObj(c, result, nil)
}

func (a *ApiService) GetRelayData(c *gin.Context) {
	data, err := a.ConfigService.GetRelayData()
	jsonObj(c, data, err)
}

func (a *ApiService) ExportRelayBitBrowser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.String(http.StatusBadRequest, "invalid relay pool id")
		return
	}
	data, err := a.ConfigService.GetRelayBitBrowserExport(uint(id))
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	c.Header("Content-Disposition", "attachment; filename=1s-ui-bitbrowser-relay-"+strconv.FormatUint(id, 10)+".xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

func (a *ApiService) CreateRelay(c *gin.Context, loginUser string) {
	var req service.RelayCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "relay", err)
		return
	}
	pool, err := a.ConfigService.CreateRelay(req, loginUser, getHostname(c))
	if err != nil {
		jsonMsg(c, "relay", err)
		return
	}
	jsonObj(c, pool, nil)
}

func (a *ApiService) DeleteRelay(c *gin.Context, loginUser string) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		jsonMsg(c, "relay", common.NewError("invalid relay pool id"))
		return
	}
	err = a.ConfigService.DeleteRelay(uint(id), loginUser)
	jsonMsg(c, "relay", err)
}

type PinnedSha256Request struct {
	Cert       string `json:"cert"`
	CertPath   string `json:"certPath"`
	ServerName string `json:"serverName"`
}

func (a *ApiService) PinnedSha256(c *gin.Context) {
	var req PinnedSha256Request
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "pinnedSha256", err)
		return
	}
	var certPEM []byte
	if req.CertPath != "" {
		const maxCertBytes = 1 << 20
		f, err := os.Open(req.CertPath)
		if err != nil {
			jsonMsg(c, "pinnedSha256", common.NewError("failed to read certificate: ", err.Error()))
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, maxCertBytes+1))
		_ = f.Close()
		if err != nil {
			jsonMsg(c, "pinnedSha256", common.NewError("failed to read certificate: ", err.Error()))
			return
		}
		if len(data) > maxCertBytes {
			jsonMsg(c, "pinnedSha256", common.NewError("certificate file is too large"))
			return
		}
		certPEM = data
	} else if req.Cert != "" {
		certPEM = []byte(req.Cert)
	} else if req.ServerName != "" {
		addr := strings.TrimSpace(req.ServerName)
		if _, _, splitErr := net.SplitHostPort(addr); splitErr != nil {
			addr = net.JoinHostPort(strings.Trim(addr, "[]"), "443")
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			jsonMsg(c, "pinnedSha256", common.NewError("failed to connect: ", err.Error()))
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		certs := conn.ConnectionState().PeerCertificates
		if len(certs) == 0 {
			jsonMsg(c, "pinnedSha256", common.NewError("no peer certificates found"))
			return
		}
		certPEM = certs[0].Raw
	}
	if len(certPEM) == 0 {
		jsonMsg(c, "pinnedSha256", common.NewError("no certificate provided"))
		return
	}
	block, _ := pem.Decode(certPEM)
	var derBytes []byte
	if block != nil {
		derBytes = block.Bytes
	} else {
		derBytes = certPEM
	}
	cert, err := x509.ParseCertificate(derBytes)
	if err != nil {
		jsonMsg(c, "pinnedSha256", common.NewError("failed to parse certificate: ", err.Error()))
		return
	}
	hash := sha256.Sum256(cert.Raw)
	sha256Base64 := base64.StdEncoding.EncodeToString(hash[:])
	jsonObj(c, []string{sha256Base64}, nil)
}

func (a *ApiService) SetSysctl(c *gin.Context) {
	algo := strings.TrimSpace(c.PostForm("congestionAlgo"))
	qdisc := strings.TrimSpace(c.PostForm("qdisc"))
	if algo != "" && !sysctlListHas("cubic bbr bbr2 bbr3 bbrplus bbr2plus", algo) || qdisc != "" && !sysctlListHas("fq cake", qdisc) {
		jsonObj(c, nil, common.NewError("unsupported TCP algorithm or default queue"))
		return
	}
	result, err := service.SetManualCongestion(algo, qdisc)
	jsonObj(c, result, err)
}

func sysctlListHas(list string, value string) bool {
	for _, item := range strings.Fields(list) {
		if item == value {
			return true
		}
	}
	return false
}

package api

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/gin-gonic/gin"
)

func (a *ApiService) NetworkCenter(c *gin.Context) {
	targets, err := service.CDNTargets()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	entries, err := service.CloudflareEntries()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	guard, _ := service.LocalGuard(service.GuardRequest{Action: "status"})
	jsonObj(c, gin.H{"onecore": xengine.Built, "cloudflare": entries, "configured": targets, "edge": service.ReadEdges(), "guard": guard}, nil)
}

func (a *ApiService) NetworkCores(c *gin.Context) {
	result, err := a.ConfigService.AuditCores()
	jsonObj(c, result, err)
}

func (a *ApiService) NetworkLive(c *gin.Context) {
	jsonObj(c, service.ReadEdges(), nil)
}

func networkBody(c *gin.Context, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid request")
	}
	return nil
}

func (a *ApiService) NetworkEdge(c *gin.Context) {
	var req struct {
		Action  string               `json:"action"`
		Options *service.EdgeOptions `json:"options"`
	}
	err := networkBody(c, &req)
	if err == nil {
		switch {
		case req.Action == "save" && req.Options != nil:
			err = service.SaveEdges(*req.Options)
		case req.Action == "test":
			err = service.RetestEdges()
		default:
			err = errors.New("invalid edge operation")
		}
	}
	jsonObj(c, service.ReadEdges(), err)
}

func (a *ApiService) NetworkNode(c *gin.Context) {
	var body struct {
		Target   *uint                `json:"target"`
		Action   string               `json:"action"`
		Revision *uint64              `json:"revision"`
		Policy   *service.GuardPolicy `json:"policy"`
	}
	if err := networkBody(c, &body); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if body.Target == nil || !slices.Contains([]string{"inventory", "status", "preview", "apply"}, body.Action) ||
		((body.Action == "apply" || body.Action == "preview") && body.Policy == nil) || (body.Action == "apply" && body.Revision == nil) {
		jsonObj(c, nil, errors.New("invalid protection request"))
		return
	}
	req := service.GuardRequest{Action: body.Action}
	if body.Policy != nil {
		req.Policy = *body.Policy
	}
	if body.Revision != nil {
		req.Revision = *body.Revision
	}
	if *body.Target == 0 {
		if body.Action == "inventory" {
			rows, err := service.ProxyInventory(c.Request.Context())
			jsonObj(c, rows, err)
		} else {
			state, err := service.LocalGuard(req)
			jsonObj(c, state, err)
		}
		return
	}
	if err := a.SettingService.RequireControllerControl(); err != nil {
		jsonObj(c, nil, err)
		return
	}
	node, err := a.AgentService.Get(*body.Target)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	if node == nil || !node.Managed || !node.Online || !slices.Contains(node.Report.Panel.Capabilities, agent.CapabilityNetworkGuard) {
		jsonObj(c, nil, errors.New("an online managed server with network.guard.v1 is required"))
		return
	}
	method := agent.RPCMethodNetworkGuard
	if body.Action == "inventory" {
		method = agent.RPCMethodProxyInventory
	}
	reply, err := a.AgentService.DispatchRPC(*body.Target, method, req, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	if reply == nil || !json.Valid(reply.Payload) {
		jsonObj(c, nil, errors.New("invalid network reply"))
		return
	}
	jsonObj(c, json.RawMessage(reply.Payload), nil)
}

func (a *ApiService) NetworkTuning(c *gin.Context) {
	a.tune(c, false)
}

func (a *ApiService) MonitorTuning(c *gin.Context) {
	a.tune(c, true)
}

func (a *ApiService) checkTuningTarget(target uint) error {
	if target == 0 {
		return nil
	}
	if err := a.SettingService.RequireControllerControl(); err != nil {
		return err
	}
	node, err := a.AgentService.Get(target)
	if err != nil || node == nil || !node.Managed || !node.Online || !node.WSSecure || !slices.Contains(node.Report.Panel.Capabilities, agent.CapabilityHostTuning) {
		return errors.New("an online managed server with WSS and network.tuning.v1 is required")
	}
	return nil
}

func (a *ApiService) DesktopTuningAccess(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var body struct {
		Action string `json:"action"`
		Target *uint  `json:"target"`
	}
	if networkBody(c, &body) != nil || body.Target == nil {
		jsonObj(c, nil, errors.New("invalid authorization request"))
		return
	}
	if body.Action == "issue" {
		if !canPairLocally(c) {
			jsonObj(c, nil, errors.New("use HTTPS or loopback to authorize a desktop"))
			return
		}
		if err := a.checkTuningTarget(*body.Target); err != nil {
			jsonObj(c, nil, err)
			return
		}
	}
	state, err := a.SettingService.DesktopTuningAccess(body.Action, *body.Target)
	jsonObj(c, state, err)
}

func (a *ApiService) tune(c *gin.Context, desktop bool) {
	c.Header("Cache-Control", "private, no-store")
	var body struct {
		Target *uint `json:"target"`
		service.HostTuneRequest
	}
	if networkBody(c, &body) != nil || body.Target == nil || !slices.Contains([]string{"status", "preview", "apply"}, body.Action) {
		jsonObj(c, nil, errors.New("invalid tuning request"))
		return
	}
	id := *body.Target
	actor := "desktop-tuning"
	if desktop {
		if body.Action != "status" && (!canPairLocally(c) || !a.SettingService.CanTuneFromDesktop(id, c.GetHeader("X-Desktop-Tuning"))) {
			monitorForbidden(c, "desktop authorization required for this server")
			return
		}
	} else {
		actor = GetLoginUser(c)
	}
	if err := a.checkTuningTarget(id); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if id == 0 {
		state, err := service.LocalTuning(body.HostTuneRequest)
		jsonObj(c, state, err)
		return
	}
	reply, err := a.AgentService.DispatchRPC(id, agent.RPCMethodHostTuning, body.HostTuneRequest, actor)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	var result service.HostTuneReport
	if reply == nil || json.Unmarshal(reply.Payload, &result) != nil || result.Mode == "" {
		jsonObj(c, nil, errors.New("invalid tuning reply"))
		return
	}
	if body.Action != "preview" {
		result.Token = ""
	}
	jsonObj(c, result, nil)
}

// This operation is read-only. Do not put the destination in a query string.
func (a *ApiService) PreviewRoute(c *gin.Context) {
	var req service.RoutePreviewRequest
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		jsonObj(c, nil, errors.New("invalid routing preview request"))
		return
	}
	c.Header("Cache-Control", "no-store")
	result, err := a.ConfigService.PreviewRoute(c.Request.Context(), req)
	jsonObj(c, result, err)
}

func (a *ApiService) OutboundGroup(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, strconv.IntSize)
	if err != nil || id == 0 {
		jsonObj(c, nil, errors.New("invalid outbound group"))
		return
	}
	c.Header("Cache-Control", "no-store")
	result, err := a.ConfigService.OutboundGroup(uint(id))
	jsonObj(c, result, err)
}

func canPairLocally(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	peer, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
	host, _, err := net.SplitHostPort(c.Request.Host)
	if err != nil {
		host = c.Request.Host
	}
	return net.ParseIP(peer).IsLoopback() && (requestIsHTTPS(c) || net.ParseIP(host).IsLoopback() || host == "localhost")
}

func (a *ApiService) Tsubasa(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	body := service.TsubasaRequest{Action: "status"}
	if c.Request.Method == http.MethodPost {
		if err := networkBody(c, &body); err != nil {
			jsonObj(c, nil, errors.New("无效的 Tsubasa 请求"))
			return
		}
		if (body.Action == "share" || body.Action == "export" || body.Password != "") && !canPairLocally(c) {
			jsonObj(c, nil, errors.New("请使用 HTTPS 或本机回环地址传输 Tsubasa 密钥"))
			return
		}
	}
	result, err := a.ConfigService.ManageTsubasa(body, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	jsonObj(c, result, nil)
}

func (a *ApiService) OneCore(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	body := service.LinkRequest{Action: "status"}
	if c.Request.Method == http.MethodPost {
		if err := networkBody(c, &body); err != nil {
			jsonObj(c, nil, errors.New("invalid 1S-Link request"))
			return
		}
		if (body.Action == "create" || body.Action == "replace") && !canPairLocally(c) {
			jsonObj(c, nil, errors.New("use HTTPS or a local loopback connection to pair"))
			return
		}
	}
	state, err := a.ConfigService.ManageLink(body, GetLoginUser(c))
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	jsonObj(c, state, nil)
}

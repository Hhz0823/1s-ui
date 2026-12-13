package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/gin-gonic/gin"
)

func (a *ApiService) NetworkCenter(c *gin.Context) {
	targets, err := service.CDNTargets()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	guard, _ := service.LocalGuard(service.GuardRequest{Action: "status"})
	jsonObj(c, gin.H{"configured": targets, "edge": service.ReadEdges(), "guard": guard}, nil)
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

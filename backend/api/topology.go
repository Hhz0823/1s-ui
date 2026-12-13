package api

import (
	"net/http"

	"github.com/Hhz0823/1s-ui/service"
	"github.com/gin-gonic/gin"
)

func (a *ApiService) GetTopology(c *gin.Context) {
	g, err := a.SdwanService.Topology()
	jsonObj(c, g, err)
}

func (a *ApiService) GetRemoteTopology(c *gin.Context) {
	id, err := parseAgentNodeID(c)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	g, err := a.SdwanService.RemoteTopology(id, GetLoginUser(c))
	jsonObj(c, g, err)
}

func (a *ApiService) SaveTopology(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var body service.TopologyOverlay
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonObj(c, nil, err)
		return
	}
	result, err := a.SettingService.SaveTopologyOverlay(body)
	jsonObj(c, result, err)
}

package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/Hhz0823/1s-ui/logger"

	"github.com/gin-gonic/gin"
)

type Msg struct {
	Success bool        `json:"success"`
	Msg     string      `json:"msg"`
	Obj     interface{} `json:"obj"`
}

func getRemoteIp(c *gin.Context) string {
	addr := c.Request.RemoteAddr
	remoteIP, _, err := net.SplitHostPort(addr)
	if err != nil {
		remoteIP = strings.Trim(addr, "[]")
	}
	parsedRemote := net.ParseIP(remoteIP)
	if parsedRemote != nil && (parsedRemote.IsLoopback() || parsedRemote.IsPrivate()) {
		if value := strings.TrimSpace(c.GetHeader("X-Forwarded-For")); value != "" {
			if first := strings.TrimSpace(strings.Split(value, ",")[0]); net.ParseIP(first) != nil {
				return first
			}
		}
	}
	return remoteIP
}

func getHostname(c *gin.Context) string {
	host := c.Request.Host
	if strings.Contains(host, ":") {
		host, _, _ = net.SplitHostPort(c.Request.Host)
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
	}
	return host
}

func requestOriginAllowed(c *gin.Context) bool {
	return originPolicyFromContext(c).requestAllowed(c)
}

func jsonMsg(c *gin.Context, msg string, err error) {
	jsonMsgObj(c, msg, nil, err)
}

func jsonObj(c *gin.Context, obj interface{}, err error) {
	jsonMsgObj(c, "", obj, err)
}

func jsonMsgObj(c *gin.Context, msg string, obj interface{}, err error) {
	m := Msg{
		Obj: obj,
	}
	if err == nil {
		m.Success = true
		if msg != "" {
			m.Msg = msg
		}
	} else {
		m.Success = false
		m.Msg = msg + ": " + err.Error()
		logger.Warning("failed :", err)
	}
	c.JSON(http.StatusOK, m)
}

func pureJsonMsg(c *gin.Context, success bool, msg string) {
	if success {
		c.JSON(http.StatusOK, Msg{
			Success: true,
			Msg:     msg,
		})
	} else {
		c.JSON(http.StatusOK, Msg{
			Success: false,
			Msg:     msg,
		})
	}
}

func checkLogin(c *gin.Context) {
	if !IsLogin(c) {
		c.JSON(http.StatusUnauthorized, Msg{Success: false, Msg: "Invalid login"})
		c.Abort()
	} else {
		c.Next()
	}
}

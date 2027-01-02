package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/service"
)

const (
	defaultMCPPort     = 18765
	mcpProtocolVersion = "2025-03-26"
	maxMCPLogEntries   = 40
)

type MCPConfig struct {
	Enabled    bool   `json:"enabled"`
	Port       int    `json:"port"`
	AllowWrite bool   `json:"allow_write"`
	Token      string `json:"token"`
}

type MCPUpdateRequest struct {
	Enabled     *bool `json:"enabled,omitempty"`
	Port        *int  `json:"port,omitempty"`
	AllowWrite  *bool `json:"allow_write,omitempty"`
	RotateToken bool  `json:"rotate_token,omitempty"`
}

type MCPToolInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

type MCPLogEntry struct {
	Time       int64  `json:"time"`
	Tool       string `json:"tool"`
	OK         bool   `json:"ok"`
	DurationMS int64  `json:"duration_ms"`
	Summary    string `json:"summary"`
}

type MCPStatusView struct {
	Enabled    bool             `json:"enabled"`
	Running    bool             `json:"running"`
	Port       int              `json:"port"`
	Endpoint   string           `json:"endpoint"`
	Executable string           `json:"executable"`
	AllowWrite bool             `json:"allow_write"`
	Token      string           `json:"token"`
	Error      string           `json:"error"`
	Tools      []MCPToolInfo    `json:"tools"`
	Logs       []MCPLogEntry    `json:"logs"`
	Agents     []MCPAgentStatus `json:"agents"`
}

type MCPTestResult struct {
	OK              bool   `json:"ok"`
	ProtocolVersion string `json:"protocol_version"`
	ServerName      string `json:"server_name"`
	ToolCount       int    `json:"tool_count"`
	LatencyMS       int64  `json:"latency_ms"`
	Message         string `json:"message"`
}

type mcpServer struct {
	sync.Mutex
	cfg    MCPConfig
	server *http.Server
	issue  string
	logs   []MCPLogEntry
}

func newMCPToken() string {
	var raw [24]byte
	_, _ = rand.Read(raw[:])
	return "1sui-mcp-" + hex.EncodeToString(raw[:])
}

func defaultMCPConfig() MCPConfig {
	return MCPConfig{
		Enabled:    false,
		Port:       defaultMCPPort,
		AllowWrite: false,
		Token:      newMCPToken(),
	}
}

func (c MCPConfig) endpoint() string {
	port := c.Port
	if port < 1024 || port > 65535 {
		port = defaultMCPPort
	}
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
}

func loadMCPConfigFile(home string) (MCPConfig, bool, error) {
	path := filepath.Join(home, "mcp.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return defaultMCPConfig(), false, nil
	}
	if err != nil {
		return MCPConfig{}, false, err
	}
	var cfg MCPConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return MCPConfig{}, false, err
	}
	if cfg.Port < 1024 || cfg.Port > 65535 {
		cfg.Port = defaultMCPPort
	}
	if len(cfg.Token) < 24 || strings.ContainsAny(cfg.Token, " \t\r\n") {
		cfg.Token = newMCPToken()
	}
	return cfg, true, nil
}

func (d *Desk) loadMCP() {
	m := &d.mcp
	m.Lock()
	defer m.Unlock()
	cfg, existed, err := loadMCPConfigFile(d.home)
	if err != nil {
		m.cfg = defaultMCPConfig()
		m.issue = "AI MCP 配置读取失败，已保留原文件"
		return
	}
	m.cfg = cfg
	if !existed {
		_ = writeJSON(filepath.Join(d.home, "mcp.json"), m.cfg)
	}
	if m.cfg.Enabled {
		if err := d.startMCPLocked(); err != nil {
			m.issue = err.Error()
		}
	}
}

func (d *Desk) stopMCP() {
	m := &d.mcp
	m.Lock()
	srv := m.server
	m.server = nil
	m.Unlock()
	shutdownMCPServer(srv)
}

func shutdownMCPServer(srv *http.Server) {
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}

func (d *Desk) newMCPServer() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", d.handleMCPHTTP)
	mux.HandleFunc("/mcp/health", d.handleMCPHealth)
	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
}

func (d *Desk) serveMCP(srv *http.Server, ln net.Listener) {
	m := &d.mcp
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.Lock()
			if m.server == srv {
				m.server = nil
				m.issue = "AI MCP 服务已意外中断，请重新启用"
			}
			m.Unlock()
		}
	}()
}

func (d *Desk) startMCPLocked() error {
	m := &d.mcp
	oldSrv := m.server
	if oldSrv != nil {
		m.server = nil
		m.Unlock()
		shutdownMCPServer(oldSrv)
		m.Lock()
	}
	addr := fmt.Sprintf("127.0.0.1:%d", m.cfg.Port)
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("无法监听 %s，请更换空闲端口", addr)
	}
	srv := d.newMCPServer()
	m.server = srv
	m.issue = ""
	d.serveMCP(srv, ln)
	return nil
}

func (d *Desk) recordMCPLog(tool string, ok bool, started time.Time, summary string) {
	if len([]rune(summary)) > 140 {
		summary = string([]rune(summary)[:139]) + "…"
	}
	entry := MCPLogEntry{
		Time:       time.Now().Unix(),
		Tool:       tool,
		OK:         ok,
		DurationMS: time.Since(started).Milliseconds(),
		Summary:    summary,
	}
	m := &d.mcp
	m.Lock()
	defer m.Unlock()
	m.logs = append([]MCPLogEntry{entry}, m.logs...)
	if len(m.logs) > maxMCPLogEntries {
		m.logs = m.logs[:maxMCPLogEntries]
	}
}

func (d *Desk) mcpExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "1S-UI"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func (d *Desk) MCPStatus() MCPStatusView {
	m := &d.mcp
	m.Lock()
	cfg := m.cfg
	running := m.server != nil
	issue := m.issue
	logs := slices.Clone(m.logs)
	m.Unlock()
	if cfg.Port < 1024 || cfg.Port > 65535 {
		cfg.Port = defaultMCPPort
	}
	if cfg.Token == "" {
		cfg.Token = newMCPToken()
	}
	return MCPStatusView{
		Enabled:    cfg.Enabled,
		Running:    running,
		Port:       cfg.Port,
		Endpoint:   cfg.endpoint(),
		Executable: d.mcpExecutablePath(),
		AllowWrite: cfg.AllowWrite,
		Token:      cfg.Token,
		Error:      issue,
		Tools:      mcpToolInfos(),
		Logs:       logs,
		Agents:     d.mcpAgentsFor(cfg),
	}
}

func (d *Desk) ConfigureMCP(req MCPUpdateRequest) (MCPStatusView, error) {
	m := &d.mcp
	m.Lock()
	next := m.cfg
	if next.Port < 1024 || next.Port > 65535 {
		next.Port = defaultMCPPort
	}
	if next.Token == "" {
		next.Token = newMCPToken()
	}
	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.Port != nil {
		if *req.Port < 1024 || *req.Port > 65535 {
			m.Unlock()
			return MCPStatusView{}, errors.New("端口须在 1024 到 65535 之间")
		}
		next.Port = *req.Port
	}
	if req.AllowWrite != nil {
		next.AllowWrite = *req.AllowWrite
	}
	if req.RotateToken {
		next.Token = newMCPToken()
	}
	restart := next.Enabled && (m.server == nil || m.cfg.Port != next.Port)
	var newLn net.Listener
	if restart {
		addr := fmt.Sprintf("127.0.0.1:%d", next.Port)
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			m.Unlock()
			return d.MCPStatus(), fmt.Errorf("无法监听 %s，请更换空闲端口", addr)
		}
		newLn = ln
	}
	if err := writeJSON(filepath.Join(d.home, "mcp.json"), next); err != nil {
		if newLn != nil {
			_ = newLn.Close()
		}
		m.Unlock()
		return MCPStatusView{}, errors.New("无法保存 AI MCP 配置")
	}
	m.cfg = next
	var oldSrv *http.Server
	if !next.Enabled {
		oldSrv = m.server
		m.server = nil
		m.issue = ""
	} else if newLn != nil {
		oldSrv = m.server
		srv := d.newMCPServer()
		m.server = srv
		m.issue = ""
		d.serveMCP(srv, newLn)
	}
	m.Unlock()
	shutdownMCPServer(oldSrv)
	status := d.MCPStatus()
	return status, nil
}

func (d *Desk) TestMCP() (MCPTestResult, error) {
	m := &d.mcp
	m.Lock()
	cfg := m.cfg
	running := m.server != nil
	m.Unlock()
	if !running || !cfg.Enabled {
		return MCPTestResult{OK: false, Message: "请先启用 AI MCP 服务"}, errors.New("请先启用 AI MCP 服务")
	}
	started := time.Now()
	client := &http.Client{Timeout: 5 * time.Second}
	call := func(payload map[string]any) (jsonRPCResponse, error) {
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(d.ctx, http.MethodPost, cfg.endpoint(), bytes.NewReader(body))
		if err != nil {
			return jsonRPCResponse{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		res, err := client.Do(req)
		if err != nil {
			return jsonRPCResponse{}, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return jsonRPCResponse{}, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		var out jsonRPCResponse
		if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&out); err != nil {
			return jsonRPCResponse{}, err
		}
		if out.Error != nil {
			return out, errors.New(out.Error.Message)
		}
		return out, nil
	}
	initRes, err := call(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "1s-ui-self-test", "version": config.GetVersion()},
		},
	})
	if err != nil {
		return MCPTestResult{OK: false, Message: "MCP 初始化失败：" + err.Error()}, err
	}
	var initObj struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	rawInit, _ := json.Marshal(initRes.Result)
	_ = json.Unmarshal(rawInit, &initObj)
	toolsRes, err := call(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	})
	if err != nil {
		return MCPTestResult{OK: false, Message: "读取工具列表失败：" + err.Error()}, err
	}
	var toolsObj struct {
		Tools []json.RawMessage `json:"tools"`
	}
	rawTools, _ := json.Marshal(toolsRes.Result)
	_ = json.Unmarshal(rawTools, &toolsObj)
	return MCPTestResult{
		OK:              true,
		ProtocolVersion: initObj.ProtocolVersion,
		ServerName:      initObj.ServerInfo.Name,
		ToolCount:       len(toolsObj.Tools),
		LatencyMS:       time.Since(started).Milliseconds(),
		Message:         fmt.Sprintf("连通正常 · 已暴露 %d 个 MCP 工具", len(toolsObj.Tools)),
	}, nil
}

// ---- JSON-RPC 2.0 / MCP Protocol ----

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

func isLoopbackOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func (d *Desk) authorizeMCP(r *http.Request) bool {
	if !isLoopbackOrigin(r.Header.Get("Origin")) {
		return false
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().IsLoopback() {
		return false
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return false
	}
	d.mcp.Lock()
	expected := d.mcp.cfg.Token
	d.mcp.Unlock()
	return expected != "" && subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

func (d *Desk) handleMCPHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !d.authorizeMCP(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"name":     "1s-ui-desktop",
		"version":  config.GetVersion(),
		"protocol": mcpProtocolVersion,
	})
}

func (d *Desk) handleMCPHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !d.authorizeMCP(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
		// Streamable HTTP optional GET probe
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	case http.MethodPost:
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Method == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "Invalid JSON-RPC request"},
		})
		return
	}
	// Notifications have no ID and expect 202 Accepted.
	if len(bytes.TrimSpace(req.ID)) == 0 || bytes.Equal(bytes.TrimSpace(req.ID), []byte("null")) {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := d.dispatchMCP(r.Context(), req)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (d *Desk) dispatchMCP(ctx context.Context, req jsonRPCRequest) jsonRPCResponse {
	reply := func(result any) jsonRPCResponse {
		return jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
	}
	fail := func(code int, msg string) jsonRPCResponse {
		return jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Error: &jsonRPCError{Code: code, Message: msg}}
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := mcpProtocolVersion
		if p.ProtocolVersion == "2024-11-05" || p.ProtocolVersion == "2025-03-26" || p.ProtocolVersion == "2025-06-18" {
			version = p.ProtocolVersion
		}
		return reply(map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"subscribe": false, "listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "1s-ui-desktop",
				"title":   "1S-UI Desktop Controller",
				"version": config.GetVersion(),
			},
			"instructions": "1S-UI Desktop MCP provides server fleet monitoring, alerts, history, bound remote 1S-UI panel inspection, local 1S-Core proxy status, and optional SSH one-click server deployment.",
		})
	case "ping":
		return reply(map[string]any{})
	case "tools/list":
		return reply(map[string]any{"tools": mcpToolSchemas()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return fail(-32602, "Missing tool name")
		}
		started := time.Now()
		res, err := d.executeMCPTool(ctx, p.Name, p.Arguments)
		if err != nil {
			d.recordMCPLog(p.Name, false, started, err.Error())
			return reply(map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			})
		}
		raw, _ := json.MarshalIndent(res, "", "  ")
		d.recordMCPLog(p.Name, true, started, "ok")
		return reply(map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(raw)}},
			"isError": false,
		})
	case "resources/list":
		return reply(map[string]any{
			"resources": []map[string]any{
				{"uri": "1sui://fleet/summary", "name": "Fleet Summary", "description": "Desktop controller summary, online status, alerts and latency", "mimeType": "application/json"},
				{"uri": "1sui://fleet/servers", "name": "Managed Servers", "description": "All local inventory servers with live SSH/Agent/ICMP status", "mimeType": "application/json"},
				{"uri": "1sui://panels", "name": "Bound Panels", "description": "Remote 1S-UI controllers bound to this desktop app", "mimeType": "application/json"},
				{"uri": "1sui://proxy/status", "name": "Local Proxy Status", "description": "Desktop 1S-Core local proxy and system proxy state", "mimeType": "application/json"},
			},
		})
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.URI == "" {
			return fail(-32602, "Missing resource uri")
		}
		var data any
		var err error
		switch p.URI {
		case "1sui://fleet/summary":
			data, err = d.mcpFleetSummary()
		case "1sui://fleet/servers":
			data, err = d.mcpListServers(map[string]any{})
		case "1sui://panels":
			data = d.Panels()
		case "1sui://proxy/status":
			data, err = d.mcpLocalProxyStatus()
		default:
			return fail(-32002, "Unknown resource: "+p.URI)
		}
		if err != nil {
			return fail(-32603, err.Error())
		}
		raw, _ := json.MarshalIndent(data, "", "  ")
		return reply(map[string]any{
			"contents": []map[string]any{{"uri": p.URI, "mimeType": "application/json", "text": string(raw)}},
		})
	default:
		return fail(-32601, "Method not found: "+req.Method)
	}
}

type mcpToolDef struct {
	Info   MCPToolInfo
	Schema map[string]any
}

func mcpToolDefs() []mcpToolDef {
	emptyObj := map[string]any{"type": "object", "properties": map[string]any{}}
	return []mcpToolDef{
		{
			Info:   MCPToolInfo{Name: "get_fleet_summary", Title: "主控总览", Description: "获取桌面主控全局汇总：服务器数、网络应答、平均延迟、丢包、资源在线与告警计数", ReadOnly: true},
			Schema: emptyObj,
		},
		{
			Info: MCPToolInfo{Name: "list_servers", Title: "服务器列表", Description: "列出桌面主控纳管的全部服务器及其延迟、CPU/内存/磁盘、内核、SSH 与面板安装状态", ReadOnly: true},
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"region":          map[string]any{"type": "string", "description": "按两位地区码筛选（如 JP, US, SG）"},
					"group":           map[string]any{"type": "string", "description": "按分组或服务商筛选"},
					"query":           map[string]any{"type": "string", "description": "按名称、IP、套餐或标签模糊搜索"},
					"only_alerts":     map[string]any{"type": "boolean", "description": "仅返回当前存在异常或即将到期的服务器"},
					"include_full_ip": map[string]any{"type": "boolean", "description": "是否返回完整 IP（默认脱敏）"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "get_server_detail", Title: "服务器详情", Description: "获取单台服务器的完整实时指标、地址、SSH 面板状态、续费账单与告警", ReadOnly: true},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":              map[string]any{"type": "integer", "description": "本地服务器 ID"},
					"include_full_ip": map[string]any{"type": "boolean", "description": "是否显示完整 IP"},
				},
			},
		},
		{
			Info:   MCPToolInfo{Name: "list_alerts", Title: "告警中心", Description: "列出所有需要关注的服务器及具体告警原因（超时、丢包、离线、高资源、到期、安装异常）", ReadOnly: true},
			Schema: emptyObj,
		},
		{
			Info: MCPToolInfo{Name: "get_server_history", Title: "监控历史", Description: "读取单台服务器在桌面 SQLite 中保存的历史指标汇总与采样点", ReadOnly: true},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":    map[string]any{"type": "integer", "description": "本地服务器 ID"},
					"range": map[string]any{"type": "string", "enum": []string{"1h", "6h", "24h", "7d", "30d"}, "description": "时间范围，默认 1h"},
				},
			},
		},
		{
			Info:   MCPToolInfo{Name: "list_bound_panels", Title: "已绑定主控", Description: "列出桌面端已绑定的远程 1S-UI VPS 主控", ReadOnly: true},
			Schema: emptyObj,
		},
		{
			Info: MCPToolInfo{Name: "get_panel_overview", Title: "远程主控总览", Description: "读取指定已绑定远程主控的服务器状态列表", ReadOnly: true},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"panel_id"},
				"properties": map[string]any{
					"panel_id": map[string]any{"type": "string", "description": "已绑定主控 ID（可从 list_bound_panels 获取）"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "list_proxy_monitors", Title: "代理可用性监测", Description: "读取指定已绑定主控的代理节点探测列表与延迟状态", ReadOnly: true},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"panel_id"},
				"properties": map[string]any{
					"panel_id": map[string]any{"type": "string", "description": "已绑定主控 ID"},
				},
			},
		},
		{
			Info:   MCPToolInfo{Name: "get_local_proxy_status", Title: "本机代理状态", Description: "查询桌面内置 1S-Core 本机代理运行状态、监听端口与系统代理状态", ReadOnly: true},
			Schema: emptyObj,
		},
		{
			Info:   MCPToolInfo{Name: "refresh_fleet", Title: "立即探测刷新", Description: "触发桌面主控立即执行一轮网络探测并返回最新快照", ReadOnly: false},
			Schema: emptyObj,
		},
		{
			Info: MCPToolInfo{Name: "add_local_server", Title: "登记本地服务器", Description: "向桌面本地清单新增一台服务器（不自动连接 SSH 或发送探测）", ReadOnly: false},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"provider", "name", "ip"},
				"properties": map[string]any{
					"provider": map[string]any{"type": "string", "description": "服务商名称"},
					"name":     map[string]any{"type": "string", "description": "服务器名称"},
					"ip":       map[string]any{"type": "string", "description": "主 IPv4 或 IPv6 地址"},
					"region":   map[string]any{"type": "string", "description": "两位大写地区码（如 JP, US）"},
					"group":    map[string]any{"type": "string", "description": "分组名称"},
					"plan":     map[string]any{"type": "string", "description": "套餐配置说明"},
					"currency": map[string]any{"type": "string", "description": "三位币种代码，默认 USD"},
					"price":    map[string]any{"type": "number", "description": "周期价格"},
					"cycle":    map[string]any{"type": "integer", "description": "计费周期天数（30/92/182/365/-1），默认 -1"},
					"expires":  map[string]any{"type": "string", "description": "到期日 YYYY-MM-DD"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "deploy_server_panel", Title: "SSH 一键部署服务器", Description: "对已接入 SSH 的 Linux 服务器触发一键部署 1S-UI 服务器面板、双内核与可选 BBR 网络调优", ReadOnly: false},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":         map[string]any{"type": "integer", "description": "本地服务器 ID（需已接入 SSH）"},
					"tune":       map[string]any{"type": "string", "enum": []string{"bbr", "adaptive", "tcp", "quic", "balanced", "off"}, "description": "网络加速调优方案，默认 bbr"},
					"public_sub": map[string]any{"type": "boolean", "description": "是否开放 2096 订阅端口，默认 false"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "open_server_panel_tunnel", Title: "创建 SSH 面板隧道", Description: "为已连接 SSH 的服务器创建临时 30 分钟本地面板访问地址（http://127.0.0.1:<port>/...）", ReadOnly: false},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id": map[string]any{"type": "integer", "description": "本地服务器 ID"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "manage_ssh_monitor", Title: "管理 SSH 采集", Description: "暂停或恢复指定服务器的 SSH 监控采集", ReadOnly: false},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"id", "action"},
				"properties": map[string]any{
					"id":     map[string]any{"type": "integer", "description": "本地服务器 ID"},
					"action": map[string]any{"type": "string", "enum": []string{"pause", "resume"}, "description": "操作类型"},
				},
			},
		},
		{
			Info: MCPToolInfo{Name: "recheck_proxy_monitor", Title: "复测代理监测", Description: "对已绑定远程主控中的某条代理监测项触发立即复测", ReadOnly: false},
			Schema: map[string]any{
				"type":     "object",
				"required": []string{"panel_id", "monitor_id"},
				"properties": map[string]any{
					"panel_id":   map[string]any{"type": "string", "description": "已绑定主控 ID"},
					"monitor_id": map[string]any{"type": "integer", "description": "代理监测 ID"},
				},
			},
		},
	}
}

func mcpToolInfos() []MCPToolInfo {
	defs := mcpToolDefs()
	out := make([]MCPToolInfo, len(defs))
	for i, def := range defs {
		out[i] = def.Info
	}
	return out
}

func mcpToolSchemas() []map[string]any {
	defs := mcpToolDefs()
	out := make([]map[string]any, len(defs))
	for i, def := range defs {
		out[i] = map[string]any{
			"name":        def.Info.Name,
			"description": def.Info.Description,
			"inputSchema": def.Schema,
			"annotations": map[string]any{
				"title":           def.Info.Title,
				"readOnlyHint":    def.Info.ReadOnly,
				"destructiveHint": false,
			},
		}
	}
	return out
}

func (d *Desk) mcpWriteAllowed() bool {
	d.mcp.Lock()
	defer d.mcp.Unlock()
	return d.mcp.cfg.AllowWrite
}

func maskAddress(raw string) string {
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return raw
	}
	ip = ip.Unmap()
	if ip.Is4() {
		a := ip.As4()
		return fmt.Sprintf("%d.XXX.XXX.%d", a[0], a[3])
	}
	parts := strings.Split(ip.String(), ":")
	if len(parts) <= 2 {
		return "XXXX::XXXX"
	}
	return parts[0] + ":XXXX:...:" + parts[len(parts)-1]
}

type mcpServerSnapshot struct {
	ID         uint32           `json:"id"`
	Name       string           `json:"name"`
	Provider   string           `json:"provider"`
	Region     string           `json:"region,omitempty"`
	Group      string           `json:"group,omitempty"`
	Plan       string           `json:"plan,omitempty"`
	IP         string           `json:"ip"`
	IPCount    int              `json:"ip_count"`
	Probe      string           `json:"probe_status"`
	LatencyMS  *float64         `json:"latency_ms,omitempty"`
	LossPct    *float64         `json:"loss_pct,omitempty"`
	SSHState   string           `json:"ssh_state"`
	PanelPhase string           `json:"panel_phase,omitempty"`
	PanelError string           `json:"panel_error,omitempty"`
	CPU        *float64         `json:"cpu_pct,omitempty"`
	MemPct     *float64         `json:"mem_pct,omitempty"`
	DiskPct    *float64         `json:"disk_pct,omitempty"`
	NetRecvBps *uint64          `json:"net_recv_bps,omitempty"`
	NetSentBps *uint64          `json:"net_sent_bps,omitempty"`
	Cores      map[string]bool  `json:"cores,omitempty"`
	Expires    string           `json:"expires,omitempty"`
	Alerts     []string         `json:"alerts,omitempty"`
}

func (d *Desk) buildMCPServers(includeFullIP bool) ([]mcpServerSnapshot, FleetSnapshot, error) {
	rows, err := d.LocalServers()
	if err != nil {
		return nil, FleetSnapshot{}, err
	}
	snap, err := d.Fleet("status", "")
	if err != nil {
		return nil, FleetSnapshot{}, err
	}
	probes := make(map[uint32]FleetProbe, len(snap.Rows))
	for _, p := range snap.Rows {
		probes[p.ID] = p
	}
	now := time.Now().Unix()
	out := make([]mcpServerSnapshot, 0, len(rows))
	for _, s := range rows {
		item := mcpServerSnapshot{
			ID:       s.ID,
			Name:     s.Name,
			Provider: s.Provider,
			Region:   s.Region,
			Group:    s.Group,
			Plan:     s.Plan,
			IP:       maskAddress(s.IP),
			IPCount:  1 + len(s.ExtraIPs),
			Probe:    "unconfigured",
			SSHState: "none",
			Expires:  s.Expires,
		}
		if includeFullIP {
			item.IP = s.IP
		}
		var alerts []string
		if snap.Enabled && snap.Targets[s.ID] == s.IP {
			if p, ok := probes[s.ID]; ok && p.IP == s.IP && len(p.Samples) > 0 {
				var sent, lost int
				for _, pt := range p.Samples {
					if pt.At > now-3600 && pt.Status != "error" {
						sent++
						if pt.Status == "timeout" {
							lost++
						}
					}
				}
				last := p.Samples[len(p.Samples)-1]
				if now-last.At > 75 {
					item.Probe = "stale"
					alerts = append(alerts, "probe_stale")
				} else {
					item.Probe = last.Status
					if last.Status == "reply" {
						v := last.MS
						item.LatencyMS = &v
					} else if last.Status == "timeout" || last.Status == "error" {
						alerts = append(alerts, "probe_"+last.Status)
					}
				}
				if sent > 0 {
					lp := 100 * float64(lost) / float64(sent)
					item.LossPct = &lp
					if lp >= 10 {
						alerts = append(alerts, fmt.Sprintf("packet_loss_%.1f%%", lp))
					}
				}
			} else {
				item.Probe = "pending"
			}
		} else if snap.Device != "" && !snap.Enabled {
			item.Probe = "paused"
		}
		sshInfo := snap.SSH[s.ID]
		var sample *AgentSample
		if sshInfo.Fingerprint != "" {
			switch {
			case sshInfo.Paused:
				item.SSHState = "paused"
			case sshInfo.Error != "":
				item.SSHState = "error"
				alerts = append(alerts, "ssh_error: "+sshInfo.Error)
			case sshInfo.Sample.Seen == 0:
				item.SSHState = "connecting"
			case now-sshInfo.Sample.Seen > 75:
				item.SSHState = "stale"
				alerts = append(alerts, "ssh_stale")
			default:
				item.SSHState = "online"
				cp := sshInfo.Sample
				sample = &cp
			}
			item.PanelPhase = sshInfo.Panel.Phase
			item.PanelError = sshInfo.Panel.Message
			if sshInfo.Panel.Phase == "error" {
				alerts = append(alerts, "panel_install_error")
			}
		}
		if sample == nil && snap.Receiver.Active {
			if ag, ok := snap.Receiver.Agents[s.ID]; ok && ag.Seen > 0 && now-ag.Seen <= 45 {
				cp := ag
				sample = &cp
			}
		}
		if sample != nil {
			cpu := sample.Reading.CPU
			item.CPU = &cpu
			if cpu >= 90 {
				alerts = append(alerts, fmt.Sprintf("high_cpu_%.1f%%", cpu))
			}
			if sample.Reading.Memory.Total > 0 {
				mem := 100 * float64(sample.Reading.Memory.Used) / float64(sample.Reading.Memory.Total)
				item.MemPct = &mem
				if mem >= 90 {
					alerts = append(alerts, fmt.Sprintf("high_memory_%.1f%%", mem))
				}
			}
			if sample.Reading.Disk.Total > 0 {
				dsk := 100 * float64(sample.Reading.Disk.Used) / float64(sample.Reading.Disk.Total)
				item.DiskPct = &dsk
				if dsk >= 90 {
					alerts = append(alerts, fmt.Sprintf("high_disk_%.1f%%", dsk))
				}
			}
			recv := sample.Reading.Rate.Recv
			sent := sample.Reading.Rate.Sent
			item.NetRecvBps = &recv
			item.NetSentBps = &sent
			if sample.System != nil && sample.System.Cores != nil {
				item.Cores = map[string]bool{
					"panel":    sample.System.Cores.Panel,
					"sing_box": sample.System.Cores.SingBox,
					"xray":     sample.System.Cores.Xray,
				}
			}
		}
		if s.Expires != "" {
			if exp, err := time.Parse(time.DateOnly, s.Expires); err == nil {
				days := int(time.Until(exp).Hours() / 24)
				if days <= 7 {
					alerts = append(alerts, fmt.Sprintf("expires_in_%d_days", days))
				}
			}
		}
		item.Alerts = alerts
		out = append(out, item)
	}
	return out, snap, nil
}

func (d *Desk) mcpFleetSummary() (map[string]any, error) {
	items, snap, err := d.buildMCPServers(false)
	if err != nil {
		return nil, err
	}
	replied, sshOnline, alerting := 0, 0, 0
	var latSum float64
	regions := map[string]int{}
	for _, s := range items {
		if s.Probe == "reply" && s.LatencyMS != nil {
			replied++
			latSum += *s.LatencyMS
		}
		if s.SSHState == "online" {
			sshOnline++
		}
		if len(s.Alerts) > 0 {
			alerting++
		}
		if s.Region != "" {
			regions[s.Region]++
		}
	}
	var avgLatency *float64
	if replied > 0 {
		v := latSum / float64(replied)
		avgLatency = &v
	}
	return map[string]any{
		"version":         config.GetVersion(),
		"probe_enabled":   snap.Enabled,
		"probe_device":    snap.Device,
		"total_servers":   len(items),
		"probe_replied":   replied,
		"ssh_online":      sshOnline,
		"alert_servers":   alerting,
		"avg_latency_ms":  avgLatency,
		"bound_panels":    len(d.Panels()),
		"regions":         regions,
		"updated_at_unix": snap.Updated,
	}, nil
}

func (d *Desk) mcpListServers(args map[string]any) (any, error) {
	includeFullIP, _ := args["include_full_ip"].(bool)
	onlyAlerts, _ := args["only_alerts"].(bool)
	region := strings.ToUpper(strings.TrimSpace(fmt.Sprint(args["region"])))
	if args["region"] == nil {
		region = ""
	}
	group := strings.ToLower(strings.TrimSpace(fmt.Sprint(args["group"])))
	if args["group"] == nil {
		group = ""
	}
	query := strings.ToLower(strings.TrimSpace(fmt.Sprint(args["query"])))
	if args["query"] == nil {
		query = ""
	}
	items, _, err := d.buildMCPServers(includeFullIP)
	if err != nil {
		return nil, err
	}
	filtered := make([]mcpServerSnapshot, 0, len(items))
	for _, item := range items {
		if region != "" && item.Region != region {
			continue
		}
		if group != "" && strings.ToLower(item.Group) != group && strings.ToLower(item.Provider) != group {
			continue
		}
		if onlyAlerts && len(item.Alerts) == 0 {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.Provider+" "+item.Group+" "+item.Plan+" "+item.IP), query) {
			continue
		}
		filtered = append(filtered, item)
	}
	return map[string]any{"count": len(filtered), "servers": filtered}, nil
}

func (d *Desk) mcpLocalProxyStatus() (any, error) {
	summary, err := d.Client("summary", "{}")
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	sysStatus := d.system.status()
	d.mu.Unlock()
	return map[string]any{
		"proxy":        summary,
		"system_proxy": sysStatus,
	}, nil
}

func parseUint32Arg(raw any) (uint32, error) {
	switch v := raw.(type) {
	case float64:
		if v <= 0 || v > float64(^uint32(0)) || float64(uint32(v)) != v {
			return 0, errors.New("invalid integer id")
		}
		return uint32(v), nil
	case string:
		n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32)
		if err != nil || n == 0 {
			return 0, errors.New("invalid integer id")
		}
		return uint32(n), nil
	default:
		return 0, errors.New("missing integer id")
	}
}

func (d *Desk) executeMCPTool(_ context.Context, name string, rawArgs json.RawMessage) (any, error) {
	args := map[string]any{}
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, errors.New("invalid arguments JSON")
		}
	}
	requireWrite := func() error {
		if !d.mcpWriteAllowed() {
			return errors.New("AI MCP 当前处于只读模式；请在 1S-UI 桌面端「AI MCP」中开启「允许控制与部署操作」")
		}
		return nil
	}
	switch name {
	case "get_fleet_summary":
		return d.mcpFleetSummary()
	case "list_servers":
		return d.mcpListServers(args)
	case "get_server_detail":
		id, err := parseUint32Arg(args["id"])
		if err != nil {
			return nil, err
		}
		includeFullIP, _ := args["include_full_ip"].(bool)
		items, _, err := d.buildMCPServers(includeFullIP)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.ID == id {
				return item, nil
			}
		}
		return nil, fmt.Errorf("未找到 ID=%d 的服务器", id)
	case "list_alerts":
		return d.mcpListServers(map[string]any{"only_alerts": true})
	case "get_server_history":
		id, err := parseUint32Arg(args["id"])
		if err != nil {
			return nil, err
		}
		seconds := int64(3600)
		switch strings.ToLower(strings.TrimSpace(fmt.Sprint(args["range"]))) {
		case "6h":
			seconds = 21600
		case "24h":
			seconds = 86400
		case "7d":
			seconds = 604800
		case "30d":
			seconds = 2592000
		}
		return d.FleetMetrics(id, seconds)
	case "list_bound_panels":
		return map[string]any{"panels": d.Panels()}, nil
	case "get_panel_overview":
		panelID, _ := args["panel_id"].(string)
		if strings.TrimSpace(panelID) == "" {
			return nil, errors.New("panel_id is required")
		}
		return d.Overview(panelID)
	case "list_proxy_monitors":
		panelID, _ := args["panel_id"].(string)
		if strings.TrimSpace(panelID) == "" {
			return nil, errors.New("panel_id is required")
		}
		return d.Checks(panelID)
	case "get_local_proxy_status":
		return d.mcpLocalProxyStatus()
	case "refresh_fleet":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		return d.Fleet("refresh", "")
	case "add_local_server":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		str := func(k string) string {
			v, _ := args[k].(string)
			return strings.TrimSpace(v)
		}
		currency := str("currency")
		if currency == "" {
			currency = "USD"
		}
		cycle := -1
		if v, ok := args["cycle"].(float64); ok {
			cycle = int(v)
		}
		price := 0.0
		if v, ok := args["price"].(float64); ok {
			price = v
		}
		next := LocalServer{
			Provider: str("provider"),
			Name:     str("name"),
			IP:       str("ip"),
			Region:   strings.ToUpper(str("region")),
			Group:    str("group"),
			Plan:     str("plan"),
			Currency: strings.ToUpper(currency),
			Price:    price,
			Cycle:    cycle,
			Expires:  str("expires"),
		}
		rows, err := d.ChangeLocalServer("add", LocalServer{}, next)
		if err != nil {
			return nil, err
		}
		added := rows[len(rows)-1]
		return map[string]any{"added": added, "total": len(rows)}, nil
	case "deploy_server_panel":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		id, err := parseUint32Arg(args["id"])
		if err != nil {
			return nil, err
		}
		tune := "bbr"
		if v, ok := args["tune"].(string); ok && strings.TrimSpace(v) != "" {
			tune = v
		}
		publicSub, _ := args["public_sub"].(bool)
		if err := d.DeploySSHPanel(id, InstallOptions{Tune: tune, PublicSub: publicSub}); err != nil {
			return nil, err
		}
		return map[string]any{"started": true, "id": id, "tune": normalizeInstallOptions(InstallOptions{Tune: tune}).Tune, "public_sub": publicSub}, nil
	case "open_server_panel_tunnel":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		id, err := parseUint32Arg(args["id"])
		if err != nil {
			return nil, err
		}
		tunnelURL, err := d.OpenSSHPanel(id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"url": tunnelURL, "expires_minutes": 30}, nil
	case "manage_ssh_monitor":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		id, err := parseUint32Arg(args["id"])
		if err != nil {
			return nil, err
		}
		action, _ := args["action"].(string)
		if action != "pause" && action != "resume" {
			return nil, errors.New("action must be pause or resume")
		}
		if err := d.SSHControl(action, id); err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "action": action, "ok": true}, nil
	case "recheck_proxy_monitor":
		if err := requireWrite(); err != nil {
			return nil, err
		}
		panelID, _ := args["panel_id"].(string)
		monitorID, err := parseUint32Arg(args["monitor_id"])
		if err != nil || strings.TrimSpace(panelID) == "" {
			return nil, errors.New("panel_id and monitor_id are required")
		}
		return d.Recheck(panelID, monitorID)
	default:
		return nil, errors.New("unknown tool: " + name)
	}
}

// ---- Zero-dependency Stdio Bridge (`1S-UI --mcp-stdio`) ----

func resolveDesktopHome() (string, error) {
	if custom := os.Getenv("SUI_DESKTOP_HOME"); filepath.IsAbs(custom) {
		return custom, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	name := "1S-UI Desktop"
	if strings.Contains(config.GetVersion(), "-preview.") {
		name += " Preview"
	}
	return filepath.Join(dir, name), nil
}

func runMCPStdio(home string, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	client := &http.Client{Timeout: 65 * time.Second}
	writeResp := func(b []byte) error {
		b = bytes.TrimSpace(b)
		if len(b) == 0 {
			return nil
		}
		if _, err := out.Write(append(b, '\n')); err != nil {
			return err
		}
		return nil
	}
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req jsonRPCRequest
		if err := json.Unmarshal(line, &req); err != nil {
			errJSON, _ := json.Marshal(jsonRPCResponse{
				JSONRPC: "2.0",
				Error:   &jsonRPCError{Code: -32700, Message: "Invalid JSON-RPC message"},
			})
			_ = writeResp(errJSON)
			continue
		}
		isNotification := len(bytes.TrimSpace(req.ID)) == 0 || bytes.Equal(bytes.TrimSpace(req.ID), []byte("null"))
		cfg, ok, err := loadMCPConfigFile(home)
		if err != nil || !ok || !cfg.Enabled {
			if !isNotification {
				errJSON, _ := json.Marshal(jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Error:   &jsonRPCError{Code: -32000, Message: "1S-UI Desktop AI MCP is not enabled. Open 1S-UI Desktop -> AI MCP and enable the service."},
				})
				_ = writeResp(errJSON)
			}
			continue
		}
		httpReq, err := http.NewRequest(http.MethodPost, cfg.endpoint(), bytes.NewReader(line))
		if err != nil {
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+cfg.Token)
		res, err := client.Do(httpReq)
		if err != nil {
			if !isNotification {
				errJSON, _ := json.Marshal(jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Error:   &jsonRPCError{Code: -32000, Message: "Cannot reach running 1S-UI Desktop MCP service at " + cfg.endpoint() + ". Make sure 1S-UI Desktop is open."},
				})
				_ = writeResp(errJSON)
			}
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if isNotification || res.StatusCode == http.StatusAccepted || len(bytes.TrimSpace(body)) == 0 {
			continue
		}
		if res.StatusCode != http.StatusOK {
			errJSON, _ := json.Marshal(jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: -32000, Message: fmt.Sprintf("1S-UI Desktop MCP returned HTTP %d", res.StatusCode)},
			})
			_ = writeResp(errJSON)
			continue
		}
		if err := writeResp(body); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// Keep unused service import check satisfied when building tags vary.
var _ = service.ControllerProfileClient

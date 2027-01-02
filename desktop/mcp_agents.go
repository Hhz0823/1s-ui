package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
)

const (
	mcpServerKey    = "1s-ui"
	codexBeginMark  = "# BEGIN 1S-UI MCP"
	codexEndMark    = "# END 1S-UI MCP"
)

type MCPAgentStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Transport   string `json:"transport"`
	ConfigPath  string `json:"config_path"`
	Detected    bool   `json:"detected"`
	Configured  bool   `json:"configured"`
	UpToDate    bool   `json:"up_to_date"`
	NeedsSync   bool   `json:"needs_sync"`
	Snippet     string `json:"snippet"`
}

type mcpAgentSpec struct {
	ID          string
	Name        string
	Description string
	Transport   string // "stdio" | "http"
	Format      string // "json_mcpServers" | "toml_codex"
	URLField    string // "url" | "serverUrl"
	IncludeType bool   // true for Claude Code ("type": "http")
	ConfigPath  func(home, appData string) string
	DetectDir   func(home, appData string) string
}

// Overridable in tests so agent config files stay inside t.TempDir().
var (
	mcpUserHome = os.UserHomeDir
	mcpAppData  = os.UserConfigDir
)

func mcpAgentSpecs() []mcpAgentSpec {
	return []mcpAgentSpec{
		{
			ID:          "claude_desktop",
			Name:        "Claude Desktop",
			Description: "Anthropic 桌面端（通过内置 Stdio 桥接，无需 Node.js）",
			Transport:   "stdio",
			Format:      "json_mcpServers",
			ConfigPath: func(home, appData string) string {
				if runtime.GOOS == "darwin" {
					return filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
				}
				return filepath.Join(appData, "Claude", "claude_desktop_config.json")
			},
			DetectDir: func(home, appData string) string {
				if runtime.GOOS == "darwin" {
					return filepath.Join(home, "Library", "Application Support", "Claude")
				}
				return filepath.Join(appData, "Claude")
			},
		},
		{
			ID:          "claude_code",
			Name:        "Claude Code",
			Description: "Anthropic CLI 编码代理（Streamable HTTP 直连）",
			Transport:   "http",
			Format:      "json_mcpServers",
			URLField:    "url",
			IncludeType: true,
			ConfigPath:  func(home, _ string) string { return filepath.Join(home, ".claude.json") },
			DetectDir:   func(home, _ string) string { return filepath.Join(home, ".claude") },
		},
		{
			ID:          "cursor",
			Name:        "Cursor",
			Description: "Cursor AI IDE（Streamable HTTP 直连）",
			Transport:   "http",
			Format:      "json_mcpServers",
			URLField:    "url",
			ConfigPath:  func(home, _ string) string { return filepath.Join(home, ".cursor", "mcp.json") },
			DetectDir:   func(home, _ string) string { return filepath.Join(home, ".cursor") },
		},
		{
			ID:          "codex",
			Name:        "Codex CLI",
			Description: "OpenAI Codex（写入 config.toml，内置 Stdio 桥接）",
			Transport:   "stdio",
			Format:      "toml_codex",
			ConfigPath:  func(home, _ string) string { return filepath.Join(home, ".codex", "config.toml") },
			DetectDir:   func(home, _ string) string { return filepath.Join(home, ".codex") },
		},
		{
			ID:          "antigravity",
			Name:        "Antigravity",
			Description: "Google Antigravity（Streamable HTTP 直连）",
			Transport:   "http",
			Format:      "json_mcpServers",
			URLField:    "serverUrl",
			ConfigPath:  func(home, _ string) string { return filepath.Join(home, ".gemini", "antigravity", "mcp_config.json") },
			DetectDir:   func(home, _ string) string { return filepath.Join(home, ".gemini", "antigravity") },
		},
		{
			ID:          "windsurf",
			Name:        "Windsurf",
			Description: "Windsurf IDE（Streamable HTTP 直连）",
			Transport:   "http",
			Format:      "json_mcpServers",
			URLField:    "serverUrl",
			ConfigPath:  func(home, _ string) string { return filepath.Join(home, ".codeium", "windsurf", "mcp_config.json") },
			DetectDir:   func(home, _ string) string { return filepath.Join(home, ".codeium", "windsurf") },
		},
	}
}

func desiredJSONEntry(spec mcpAgentSpec, cfg MCPConfig, exe string) map[string]any {
	if spec.Transport == "stdio" {
		return map[string]any{
			"command": exe,
			"args":    []any{"--mcp-stdio"},
		}
	}
	entry := map[string]any{
		spec.URLField: cfg.endpoint(),
		"headers": map[string]any{
			"Authorization": "Bearer " + cfg.Token,
		},
	}
	if spec.IncludeType {
		entry["type"] = "http"
	}
	return entry
}

func desiredCodexBlock(exe string) string {
	quotedExe, _ := json.Marshal(exe)
	return strings.Join([]string{
		codexBeginMark,
		"[mcp_servers.1s-ui]",
		"command = " + string(quotedExe),
		`args = ["--mcp-stdio"]`,
		codexEndMark,
	}, "\n")
}

func agentSnippet(spec mcpAgentSpec, cfg MCPConfig, exe string) string {
	if spec.Format == "toml_codex" {
		return desiredCodexBlock(exe)
	}
	b, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			mcpServerKey: desiredJSONEntry(spec, cfg, exe),
		},
	}, "", "  ")
	return string(b)
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func inspectJSONAgent(path string, desired map[string]any) (configured, upToDate bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, false
	}
	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		return false, false
	}
	current, exists := servers[mcpServerKey]
	if !exists {
		return false, false
	}
	return true, reflect.DeepEqual(current, desired)
}

func stripCodexBlock(text string) (cleaned string, had bool) {
	start := strings.Index(text, codexBeginMark)
	end := strings.Index(text, codexEndMark)
	if start >= 0 && end > start {
		after := end + len(codexEndMark)
		for after < len(text) && (text[after] == '\r' || text[after] == '\n') {
			after++
		}
		prefix := strings.TrimRight(text[:start], "\r\n")
		suffix := text[after:]
		if prefix != "" && suffix != "" {
			return prefix + "\n\n" + suffix, true
		}
		return strings.TrimSpace(prefix + suffix), true
	}
	// Also detect an unmarked [mcp_servers.1s-ui] section if present.
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	skipping := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "[mcp_servers.1s-ui]" || trimmed == `[mcp_servers."1s-ui"]` {
			skipping = true
			had = true
			continue
		}
		if skipping && isTOMLTableHeader(trimmed) {
			skipping = false
		}
		if !skipping {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n")), had
}

func isTOMLTableHeader(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "[") {
		return false
	}
	// Strip an optional trailing `# comment` outside quoted strings.
	inSingle, inDouble, escaped := false, false, false
	end := len(trimmed)
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if inDouble {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			end = i
			i = len(trimmed)
		}
	}
	header := strings.TrimSpace(trimmed[:end])
	return len(header) >= 2 && strings.HasPrefix(header, "[") && strings.HasSuffix(header, "]")
}

func inspectCodexAgent(path, desired string) (configured, upToDate bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.Contains(text, desired) {
		return true, true
	}
	_, had := stripCodexBlock(text)
	return had, false
}

func writeJSONAgent(path string, desired map[string]any, remove bool) error {
	var doc map[string]any
	raw, err := os.ReadFile(path)
	if err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("现有配置文件 %s 不是合法 JSON，已放弃写入以防损坏", filepath.Base(path))
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if doc == nil {
		if remove {
			return nil
		}
		doc = map[string]any{}
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	if servers == nil {
		if remove {
			return nil
		}
		servers = map[string]any{}
	}
	if remove {
		delete(servers, mcpServerKey)
	} else {
		servers[mcpServerKey] = desired
	}
	doc["mcpServers"] = servers
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writePrivateFile(path, append(encoded, '\n'))
}

func writeCodexAgent(path, desired string, remove bool) error {
	var existing string
	if raw, err := os.ReadFile(path); err == nil {
		existing = string(raw)
	} else if !os.IsNotExist(err) {
		return err
	} else if remove {
		return nil
	}
	cleaned, _ := stripCodexBlock(existing)
	var next string
	if remove {
		next = cleaned
		if next != "" {
			next += "\n"
		}
	} else {
		if cleaned != "" {
			next = cleaned + "\n\n" + desired + "\n"
		} else {
			next = desired + "\n"
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writePrivateFile(path, []byte(next))
}

func (d *Desk) mcpAgentsFor(cfg MCPConfig) []MCPAgentStatus {
	home, _ := mcpUserHome()
	appData, _ := mcpAppData()
	exe := d.mcpExecutablePath()
	specs := mcpAgentSpecs()
	out := make([]MCPAgentStatus, 0, len(specs))
	for _, spec := range specs {
		cfgPath := spec.ConfigPath(home, appData)
		detected := pathExists(spec.DetectDir(home, appData)) || pathExists(cfgPath)
		var configured, upToDate bool
		if spec.Format == "toml_codex" {
			configured, upToDate = inspectCodexAgent(cfgPath, desiredCodexBlock(exe))
		} else {
			configured, upToDate = inspectJSONAgent(cfgPath, desiredJSONEntry(spec, cfg, exe))
		}
		out = append(out, MCPAgentStatus{
			ID:          spec.ID,
			Name:        spec.Name,
			Description: spec.Description,
			Transport:   spec.Transport,
			ConfigPath:  cfgPath,
			Detected:    detected,
			Configured:  configured,
			UpToDate:    upToDate,
			NeedsSync:   configured && !upToDate,
			Snippet:     agentSnippet(spec, cfg, exe),
		})
	}
	return out
}

func (d *Desk) MCPAgents() []MCPAgentStatus {
	d.mcp.Lock()
	cfg := d.mcp.cfg
	d.mcp.Unlock()
	if cfg.Port < 1024 || cfg.Port > 65535 {
		cfg.Port = defaultMCPPort
	}
	return d.mcpAgentsFor(cfg)
}

func (d *Desk) ConfigureMCPAgent(agentID, action string) (MCPStatusView, error) {
	if action != "install" && action != "remove" {
		return MCPStatusView{}, errors.New("不支持的 Agent 配置操作")
	}
	// Auto-enable the MCP server when installing into an AI agent so it works immediately.
	if action == "install" {
		d.mcp.Lock()
		enabled := d.mcp.cfg.Enabled
		running := d.mcp.server != nil
		d.mcp.Unlock()
		if !enabled || !running {
			on := true
			if _, err := d.ConfigureMCP(MCPUpdateRequest{Enabled: &on}); err != nil {
				return d.MCPStatus(), err
			}
		}
	}
	d.mcp.Lock()
	cfg := d.mcp.cfg
	d.mcp.Unlock()
	home, err := mcpUserHome()
	if err != nil {
		return d.MCPStatus(), errors.New("无法定位当前用户目录")
	}
	appData, _ := mcpAppData()
	exe := d.mcpExecutablePath()
	specs := mcpAgentSpecs()
	applied := 0
	for _, spec := range specs {
		cfgPath := spec.ConfigPath(home, appData)
		detected := pathExists(spec.DetectDir(home, appData)) || pathExists(cfgPath)
		switch agentID {
		case "all_detected":
			if !detected {
				continue
			}
		case "sync_configured":
			var configured bool
			if spec.Format == "toml_codex" {
				configured, _ = inspectCodexAgent(cfgPath, desiredCodexBlock(exe))
			} else {
				configured, _ = inspectJSONAgent(cfgPath, desiredJSONEntry(spec, cfg, exe))
			}
			if !configured {
				continue
			}
		default:
			if spec.ID != agentID {
				continue
			}
		}
		var writeErr error
		if spec.Format == "toml_codex" {
			writeErr = writeCodexAgent(cfgPath, desiredCodexBlock(exe), action == "remove")
		} else {
			writeErr = writeJSONAgent(cfgPath, desiredJSONEntry(spec, cfg, exe), action == "remove")
		}
		if writeErr != nil {
			return d.MCPStatus(), fmt.Errorf("%s 配置失败：%w", spec.Name, writeErr)
		}
		applied++
	}
	if applied == 0 {
		if agentID == "all_detected" {
			return d.MCPStatus(), errors.New("未检测到已安装的 AI Agent 配置目录，可单独点击对应客户端进行初始化配置")
		}
		if agentID == "sync_configured" {
			return d.MCPStatus(), nil
		}
		return d.MCPStatus(), errors.New("未找到指定的 AI Agent")
	}
	return d.MCPStatus(), nil
}

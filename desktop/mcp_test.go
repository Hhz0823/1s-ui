package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

func TestDesktopMCPServerAndStdioBridge(t *testing.T) {
	home := t.TempDir()
	fakeUser := t.TempDir()
	origHome, origApp := mcpUserHome, mcpAppData
	t.Cleanup(func() { mcpUserHome, mcpAppData = origHome, origApp })
	mcpUserHome = func() (string, error) { return fakeUser, nil }
	mcpAppData = func() (string, error) { return fakeUser, nil }

	d := &Desk{home: home, ctx: t.Context()}
	row := LocalServer{ID: 1, Provider: "TestCloud", Name: "Tokyo-01", Region: "JP", IP: "198.51.100.10", Currency: "USD", Cycle: 30, Expires: "2027-06-01"}
	if err := writeJSON(filepath.Join(home, "servers.json"), []LocalServer{row}); err != nil {
		t.Fatal(err)
	}
	d.loadMCP()
	t.Cleanup(d.stopMCP)

	port := freeLoopbackPort(t)
	on := true
	status, err := d.ConfigureMCP(MCPUpdateRequest{Enabled: &on, Port: &port})
	if err != nil || !status.Running || status.Port != port {
		t.Fatalf("MCP failed to start: status=%+v err=%v", status, err)
	}

	// Self-test should succeed via loopback HTTP.
	res, err := d.TestMCP()
	if err != nil || !res.OK || res.ToolCount < 10 {
		t.Fatalf("MCP self-test failed: %+v err=%v", res, err)
	}

	// Unauthorized & bad-origin requests must be rejected.
	req, _ := http.NewRequest(http.MethodPost, status.Endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	httpRes, err := http.DefaultClient.Do(req)
	if err != nil || httpRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %v %v", httpRes, err)
	}
	httpRes.Body.Close()

	req, _ = http.NewRequest(http.MethodPost, status.Endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer "+status.Token)
	req.Header.Set("Origin", "https://evil.example")
	httpRes, err = http.DefaultClient.Do(req)
	if err != nil || httpRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cross-origin request, got %v %v", httpRes, err)
	}
	httpRes.Body.Close()

	// Exercise Stdio Bridge -> Loopback MCP HTTP Server end-to-end.
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_servers","arguments":{"region":"JP"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"add_local_server","arguments":{"provider":"Blocked","name":"Denied","ip":"198.51.100.20"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"1sui://fleet/summary"}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := runMCPStdio(home, strings.NewReader(input), &out); err != nil {
		t.Fatalf("stdio bridge failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 JSON-RPC responses (notification skipped), got %d: %s", len(lines), out.String())
	}
	if !strings.Contains(lines[1], "Tokyo-01") || strings.Contains(lines[1], "198.51.100.10") {
		t.Fatalf("list_servers should include Tokyo-01 with masked IP by default: %s", lines[1])
	}
	if !strings.Contains(lines[2], `"isError":true`) || !strings.Contains(lines[2], "只读") {
		t.Fatalf("add_local_server must be blocked in read-only mode: %s", lines[2])
	}
	if !strings.Contains(lines[3], "total_servers") {
		t.Fatalf("resources/read fleet summary missing data: %s", lines[3])
	}

	// Enable write permission and verify add_local_server works.
	writeOn := true
	if _, err := d.ConfigureMCP(MCPUpdateRequest{AllowWrite: &writeOn}); err != nil {
		t.Fatal(err)
	}
	var out2 bytes.Buffer
	if err := runMCPStdio(home, strings.NewReader(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"add_local_server","arguments":{"provider":"NewCloud","name":"SG-02","ip":"198.51.100.20","region":"SG"}}}`+"\n"), &out2); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out2.String(), `"isError":false`) || !strings.Contains(out2.String(), "SG-02") {
		t.Fatalf("add_local_server failed with write enabled: %s", out2.String())
	}
	servers, err := d.LocalServers()
	if err != nil || len(servers) != 2 {
		t.Fatalf("expected 2 servers after MCP add, got %d (%v)", len(servers), err)
	}
}

func TestMCPAgentOneClickConfig(t *testing.T) {
	home := t.TempDir()
	fakeUser := t.TempDir()
	origHome, origApp := mcpUserHome, mcpAppData
	t.Cleanup(func() { mcpUserHome, mcpAppData = origHome, origApp })
	mcpUserHome = func() (string, error) { return fakeUser, nil }
	mcpAppData = func() (string, error) { return fakeUser, nil }

	// Pre-populate existing Cursor JSON & Codex TOML with unrelated settings to ensure preservation.
	if err := os.MkdirAll(filepath.Join(fakeUser, ".cursor"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeUser, ".cursor", "mcp.json"), []byte(`{"mcpServers":{"other":{"url":"https://keep.example/mcp"}},"extra":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fakeUser, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeUser, ".codex", "config.toml"), []byte("model = \"gpt-5\"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	d := &Desk{home: home, ctx: t.Context()}
	d.loadMCP()
	t.Cleanup(d.stopMCP)
	port := freeLoopbackPort(t)
	if _, err := d.ConfigureMCP(MCPUpdateRequest{Port: &port}); err != nil {
		t.Fatal(err)
	}

	// One-click configure all detected agents (Cursor + Codex) — must auto-enable MCP too!
	status, err := d.ConfigureMCPAgent("all_detected", "install")
	if err != nil {
		t.Fatalf("all_detected install failed: %v", err)
	}
	if !status.Running || !status.Enabled {
		t.Fatal("installing into an agent must auto-start MCP server")
	}

	// Verify Cursor preserved existing "other" server and "extra" key.
	rawCursor, err := os.ReadFile(filepath.Join(fakeUser, ".cursor", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cursorDoc map[string]any
	if err := json.Unmarshal(rawCursor, &cursorDoc); err != nil {
		t.Fatal(err)
	}
	if cursorDoc["extra"] != true {
		t.Fatal("lost unrelated root key in cursor mcp.json")
	}
	cursorServers := cursorDoc["mcpServers"].(map[string]any)
	if _, ok := cursorServers["other"]; !ok {
		t.Fatal("lost existing MCP server in cursor mcp.json")
	}
	if _, ok := cursorServers["1s-ui"]; !ok {
		t.Fatal("1s-ui not written to cursor mcp.json")
	}

	// Verify Codex preserved model = "gpt-5" and wrote marked block.
	rawCodex, err := os.ReadFile(filepath.Join(fakeUser, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCodex), `model = "gpt-5"`) || !strings.Contains(string(rawCodex), "[mcp_servers.1s-ui]") {
		t.Fatalf("unexpected codex config.toml: %s", string(rawCodex))
	}

	// Rotate token -> Cursor should show NeedsSync, then sync_configured fixes it.
	status, err = d.ConfigureMCP(MCPUpdateRequest{RotateToken: true})
	if err != nil {
		t.Fatal(err)
	}
	var cursorNeedsSync bool
	for _, a := range status.Agents {
		if a.ID == "cursor" {
			cursorNeedsSync = a.NeedsSync
		}
	}
	if !cursorNeedsSync {
		t.Fatal("expected cursor to report needs_sync after token rotation")
	}
	status, err = d.ConfigureMCPAgent("sync_configured", "install")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range status.Agents {
		if a.ID == "cursor" && (!a.UpToDate || a.NeedsSync) {
			t.Fatalf("cursor not synced: %+v", a)
		}
	}

	// Remove Codex config cleanly and confirm original settings remain intact.
	if _, err := d.ConfigureMCPAgent("codex", "remove"); err != nil {
		t.Fatal(err)
	}
	rawCodex, _ = os.ReadFile(filepath.Join(fakeUser, ".codex", "config.toml"))
	if strings.Contains(string(rawCodex), "1s-ui") || !strings.Contains(string(rawCodex), `model = "gpt-5"`) {
		t.Fatalf("codex removal damaged config: %s", string(rawCodex))
	}
}

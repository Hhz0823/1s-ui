package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSSHQueueInstallNonBlockingAndDrainsStale(t *testing.T) {
	m := &sshMonitor{jobs: make(chan InstallOptions, 1)}
	// Pre-fill channel as if a prior install was queued before disconnect.
	m.jobs <- InstallOptions{Tune: "bbr"}

	done := make(chan error, 1)
	go func() {
		done <- m.queueInstall(InstallOptions{Tune: "off", PublicSub: true})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("queueInstall returned error: %v", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("queueInstall blocked on full jobs channel (deadlock risk)")
	}
	got := <-m.jobs
	if got.Tune != "off" || !got.PublicSub {
		t.Fatalf("expected latest install options after draining stale job, got %+v", got)
	}
	m.jobs <- InstallOptions{Tune: "bbr"}
	drainInstallJobs(m.jobs)
	if len(m.jobs) != 0 {
		t.Fatalf("drainInstallJobs left %d items", len(m.jobs))
	}
}

func TestConfigureMCPPortConflictPreservesRunningServer(t *testing.T) {
	home := t.TempDir()
	fakeUser := t.TempDir()
	origHome, origApp := mcpUserHome, mcpAppData
	t.Cleanup(func() { mcpUserHome, mcpAppData = origHome, origApp })
	mcpUserHome = func() (string, error) { return fakeUser, nil }
	mcpAppData = func() (string, error) { return fakeUser, nil }

	d := &Desk{home: home, ctx: t.Context()}
	defer d.stopMCP()

	workingPort := freeLoopbackPort(t)
	enabled := true
	status, err := d.ConfigureMCP(MCPUpdateRequest{Enabled: &enabled, Port: &workingPort})
	if err != nil || !status.Running || status.Port != workingPort {
		t.Fatalf("initial start failed: status=%+v err=%v", status, err)
	}

	// Occupy another port and attempt to switch to it.
	busyLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	after, err := d.ConfigureMCP(MCPUpdateRequest{Port: &busyPort})
	if err == nil {
		t.Fatal("expected error when switching MCP to an occupied port")
	}
	if !after.Running || after.Port != workingPort {
		t.Fatalf("working MCP server was disrupted on bind failure: %+v", after)
	}
	raw, err := os.ReadFile(filepath.Join(home, "mcp.json"))
	if err != nil || strings.Contains(string(raw), fmt.Sprintf(`"port": %d`, busyPort)) {
		t.Fatalf("mcp.json was corrupted on failed port switch (err=%v): %s", err, string(raw))
	}
	if res, testErr := d.TestMCP(); testErr != nil || !res.OK {
		t.Fatalf("existing MCP server stopped responding after failed port switch: res=%+v err=%v", res, testErr)
	}
}

func TestStripCodexBlockPreservesCommentedSections(t *testing.T) {
	input := strings.Join([]string{
		`model = "o3"`,
		``,
		`[mcp_servers.1s-ui]`,
		`command = "/Applications/1S-UI.app/Contents/MacOS/1S-UI"`,
		`args = ["--mcp-stdio"]`,
		``,
		`[projects."/work"] # personal workspace`,
		`trust_level = "trusted"`,
	}, "\n")

	cleaned, had := stripCodexBlock(input)
	if !had {
		t.Fatal("expected stripCodexBlock to detect unmarked [mcp_servers.1s-ui] block")
	}
	if strings.Contains(cleaned, "mcp_servers.1s-ui") {
		t.Fatalf("block was not removed: %s", cleaned)
	}
	if !strings.Contains(cleaned, `[projects."/work"] # personal workspace`) || !strings.Contains(cleaned, `trust_level = "trusted"`) {
		t.Fatalf("commented subsequent TOML section was truncated: %s", cleaned)
	}
}

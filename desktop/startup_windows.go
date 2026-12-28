package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const windowReady = "1S-UI: DOM ready"
const windowFailed = "1S-UI: WebView2 unavailable"

func showStartupError(stage string, err error) {
	var session uint32
	if windows.ProcessIdToSessionId(uint32(os.Getpid()), &session) != nil || session == 0 {
		return
	}
	var code syscall.Errno
	if errors.As(err, &code) {
		stage += fmt.Sprintf("\nWindows 错误代码 0x%08X", uint32(code))
	}
	caption, _ := windows.UTF16PtrFromString("1S-UI · 启动失败")
	body, _ := windows.UTF16PtrFromString(stage)
	_, _ = windows.MessageBox(0, body, caption, windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}

// The WebView2 binding exits the process on controller errors before Run
// returns. Read only startup signals, never persist the child's output.
func needsEdge(in io.Reader) bool {
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		s := lines.Text()
		if s == windowReady {
			return false
		}
		if s == windowFailed || strings.HasPrefix(s, "[WebView2 Error]") {
			return true
		}
	}
	return false
}

// Elevated launchers can break WebView2's shell handoff (0x80070490).
// Use the installed browser's app window in that case. Never request elevation.
func useEdgeWindow() bool {
	if len(os.Args) == 2 && os.Args[1] == "--desktop-window" {
		return false
	}
	if len(os.Args) == 2 && os.Args[1] == "--edge-window" || windows.GetCurrentProcessToken().IsElevated() {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	cmd := exec.Command(exe, "--desktop-window")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false
	}
	if cmd.Start() != nil {
		out.Close()
		return false
	}
	ready := make(chan bool, 1)
	go func() { ready <- needsEdge(out) }()
	select {
	case retry := <-ready:
		if retry {
			_ = cmd.Wait()
			return true
		}
	case <-time.After(20 * time.Second):
	}
	out.Close()
	_ = cmd.Process.Release()
	os.Exit(0)
	return false
}

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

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
	go func() { ready <- needsEdge(out, cmd.Wait) }()
	select {
	case retry := <-ready:
		if retry {
			return true
		}
	case <-time.After(20 * time.Second):
	}
	os.Exit(0)
	return false
}

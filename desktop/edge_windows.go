package main

/*
#cgo LDFLAGS: -lcomdlg32 -luser32
#include <windows.h>
#include <commdlg.h>

static BOOL CALLBACK matchEdge(HWND h, LPARAM pair) {
 DWORD pid=0;
 GetWindowThreadProcessId(h,&pid);
 if(pid!=(DWORD)((uintptr_t*)pair)[0] || !IsWindowVisible(h)) return TRUE;
 WCHAR cls[80];
 if(GetClassNameW(h,cls,80) && lstrcmpW(cls,L"Chrome_WidgetWin_1")==0){
   ((uintptr_t*)pair)[1]=(uintptr_t)h;
   return FALSE;
 }
 return TRUE;
}
static HWND edgeWindow(DWORD pid){
 uintptr_t pair[2]={pid,0};
 EnumWindows(matchEdge,(LPARAM)pair);
 return (HWND)pair[1];
}
static void showEdge(DWORD pid, int minimise){
 HWND h=edgeWindow(pid);
 if(!h)return;
 ShowWindowAsync(h,minimise?SW_MINIMIZE:SW_RESTORE);
 if(!minimise) SetForegroundWindow(h);
}
static DWORD chooseClient(DWORD pid, WCHAR *path, DWORD count){
 OPENFILENAMEW dialog={0};
 dialog.lStructSize=sizeof(dialog);
 dialog.hwndOwner=edgeWindow(pid);
 dialog.lpstrFile=path;
 dialog.nMaxFile=count;
 dialog.lpstrFilter=L"v2rayN.exe\0v2rayN.exe\0\0";
 dialog.lpstrTitle=L"1S-UI - v2rayN.exe";
 dialog.Flags=OFN_EXPLORER|OFN_FILEMUSTEXIST|OFN_PATHMUSTEXIST|OFN_NOCHANGEDIR|OFN_DONTADDTORECENT;
 if(GetOpenFileNameW(&dialog)) return 0;
 return CommDlgExtendedError();
}
*/
import "C"

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/Hhz0823/1s-ui/service"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/sys/windows"
)

//go:embed edge.js
var edgeScript []byte

// Only the desktop bundle is served. There is no HTTP control API. One
// authenticated window owns the socket until that window closes.
type edgeWindow struct {
	desk *Desk
	pid  C.DWORD
}

type windowRequest struct {
	ID   uint64            `json:"id"`
	Name string            `json:"name"`
	Args []json.RawMessage `json:"args"`
}
type windowResponse struct {
	ID     uint64 `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (w *edgeWindow) call(req windowRequest) (any, error) {
	d := w.desk
	var a, b, c string
	var remember bool
	var target uint
	args := func(targets ...any) bool {
		if len(req.Args) != len(targets) {
			return false
		}
		for i, p := range targets {
			if bytes.Equal(req.Args[i], []byte("null")) || json.Unmarshal(req.Args[i], p) != nil {
				return false
			}
		}
		return true
	}
	switch req.Name {
	case "Info":
		if args() {
			return d.Info(), nil
		}
	case "Fleet":
		if args(&a, &b) {
			return d.Fleet(a, b)
		}
	case "SSHFingerprint":
		var port uint16
		if args(&a, &port) {
			return d.SSHFingerprint(a, port)
		}
	case "OpenSSHPanel":
		var panelID uint32
		if args(&panelID) {
			return d.OpenSSHPanel(panelID)
		}
	case "PanelServer", "PanelPorts":
		var node uint32
		if args(&a, &node) {
			if req.Name == "PanelServer" {
				return d.PanelServer(a, node)
			}
			return d.PanelPorts(a, node)
		}
	case "PanelMetrics":
		var node uint32
		var seconds int64
		if args(&a, &node, &seconds) {
			return d.PanelMetrics(a, node, seconds)
		}
	case "FleetMetrics":
		var id uint32
		var seconds int64
		if args(&id, &seconds) {
			return d.FleetMetrics(id, seconds)
		}
	case "ConnectSSH":
		var input SSHRequest
		if args(&input) {
			return d.ConnectSSH(input)
		}
	case "SSHControl":
		var id uint32
		if args(&a, &id) {
			return nil, d.SSHControl(a, id)
		}
	case "DeploySSHPanel":
		var id uint32
		var opts InstallOptions
		if args(&id, &opts) {
			return nil, d.DeploySSHPanel(id, opts)
		}
	case "MCPStatus":
		if args() {
			return d.MCPStatus(), nil
		}
	case "ConfigureMCP":
		var cfgReq MCPUpdateRequest
		if args(&cfgReq) {
			return d.ConfigureMCP(cfgReq)
		}
	case "TestMCP":
		if args() {
			return d.TestMCP()
		}
	case "MCPAgents":
		if args() {
			return d.MCPAgents(), nil
		}
	case "ConfigureMCPAgent":
		if args(&a, &b) {
			return d.ConfigureMCPAgent(a, b)
		}
	case "AgentControl":
		var id uint32
		if args(&a, &id, &b) {
			return d.AgentControl(a, id, b)
		}
	case "LocalServers":
		if args() {
			return d.LocalServers()
		}
	case "ChangeLocalServer":
		var before, next LocalServer
		if args(&a, &before, &next) {
			return d.ChangeLocalServer(a, before, next)
		}
	case "Panels":
		if args() {
			return d.Panels(), nil
		}
	case "Connect":
		var confirmHTTP bool
		if args(&a, &b, &c, &remember, &confirmHTTP) {
			return d.Connect(a, b, c, remember, confirmHTTP)
		}
	case "Forget":
		if args(&a) {
			return nil, d.Forget(a)
		}
	case "Overview":
		if args(&a) {
			return d.Overview(a)
		}
	case "Timeline":
		if args(&a) {
			return d.Timeline(a)
		}
	case "Checks":
		if args(&a) {
			return d.Checks(a)
		}
	case "CheckDetail":
		var monitor, seconds uint32
		if args(&a, &monitor, &seconds) {
			return d.CheckDetail(a, monitor, seconds)
		}
	case "Recheck":
		var monitor uint32
		if args(&a, &monitor) {
			return d.Recheck(a, monitor)
		}
	case "Tune":
		var request service.HostTuneRequest
		if args(&a, &target, &request, &b) {
			return d.Tune(a, target, request, b)
		}
	case "TestLine":
		if args(&a, &target, &remember) {
			return d.TestLine(a, target, remember)
		}
	case "Branches":
		if args() {
			return d.Branches()
		}
	case "CheckUpdate":
		if args(&a) {
			return d.CheckUpdate(a)
		}
	case "Client":
		if args(&a, &b) {
			return d.Client(a, b)
		}
	case "SystemProxy":
		if args(&a) {
			return d.SystemProxy(a)
		}
	case "Hide":
		if args() {
			C.showEdge(w.pid, 1)
			return nil, nil
		}
	case "OpenV2rayN":
		if args() {
			var path [32768]uint16
			if C.chooseClient(w.pid, (*C.WCHAR)(unsafe.Pointer(&path[0])), C.DWORD(len(path))) != 0 {
				return nil, errors.New("无法打开文件选择窗口")
			}
			if path[0] == 0 {
				return nil, nil
			}
			return nil, d.launchV2rayN(windows.UTF16ToString(path[:]))
		}
	}
	return nil, errors.New("无效的窗口请求")
}

func (w *edgeWindow) serve(conn *websocket.Conn) {
	defer conn.CloseNow()
	conn.SetReadLimit(34 << 20)
	ctx := w.desk.ctx
	slots := make(chan struct{}, 8)
	var work sync.WaitGroup
	defer func() { w.desk.cancel(); work.Wait() }()
	for {
		var req windowRequest
		if wsjson.Read(ctx, conn, &req) != nil || req.ID == 0 {
			return
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		work.Go(func() {
			defer func() { <-slots }()
			result, err := w.call(req)
			resp := windowResponse{ID: req.ID, Result: result}
			if err != nil {
				resp.Result = nil
				resp.Error = err.Error()
			}
			write, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			if wsjson.Write(write, conn, resp) != nil {
				w.desk.cancel()
			}
		})
	}
}

func windowHandler(assets fs.FS, host, ticket string, connected chan<- *websocket.Conn) (http.Handler, error) {
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	index = bytes.Replace(index, []byte("<head>"), []byte(`<head><script src="/window.js"></script>`), 1)
	index = bytes.Replace(index, []byte("connect-src 'self'"), []byte("connect-src 'self' ws://"+host), 1)
	static := http.FileServerFS(assets)
	var claimed atomic.Bool
	return http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		out.Header().Set("Cache-Control", "no-store")
		out.Header().Set("X-Content-Type-Options", "nosniff")
		out.Header().Set("Referrer-Policy", "no-referrer")
		out.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src ws://"+host+"; object-src 'none'; frame-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Method != "GET" || r.Host != host {
			http.NotFound(out, r)
			return
		}
		switch r.URL.Path {
		case "/":
			out.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = out.Write(index)
		case "/window.js":
			out.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = out.Write(edgeScript)
		case "/window":
			if r.Header.Get("Origin") != "http://"+host || r.Header.Get("Sec-WebSocket-Protocol") != ticket || !claimed.CompareAndSwap(false, true) {
				http.Error(out, "Forbidden", http.StatusForbidden)
				return
			}
			conn, e := websocket.Accept(out, r, &websocket.AcceptOptions{Subprotocols: []string{ticket}, CompressionMode: websocket.CompressionDisabled})
			if e != nil {
				claimed.Store(false)
				return
			}
			connected <- conn
		default:
			if len(r.URL.Path) < 2 || !fs.ValidPath(r.URL.Path[1:]) {
				http.NotFound(out, r)
				return
			}
			if !strings.HasPrefix(r.URL.Path, "/assets/") && r.URL.Path != "/version.json" {
				http.NotFound(out, r)
				return
			}
			static.ServeHTTP(out, r)
		}
	}), nil
}

func edgeBinary() (string, error) {
	for _, dir := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramFiles} {
		if root, e := windows.KnownFolderPath(dir, 0); e == nil {
			p := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
			if fi, e := os.Stat(p); e == nil && fi.Mode().IsRegular() {
				return p, nil
			}
		}
	}
	return "", errors.New("未找到 Microsoft Edge")
}

// Reuse the private profile's origin so local display and renewal preferences
// survive restarts. Never contact a listener if another app took that port.
func windowListener(home string) (net.Listener, error) {
	file := filepath.Join(home, "window-port.json")
	var port int
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &port) == nil && port >= 1024 && port <= 65535 {
		if ln, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port)); e == nil {
			return ln, nil
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err == nil {
		_ = writeJSON(file, ln.Addr().(*net.TCPAddr).Port)
	}
	return ln, err
}

func (d *Desk) runEdge(assets fs.FS) error {
	exe, err := edgeBinary()
	if err != nil {
		return err
	}
	name := fmt.Sprintf(`Local\1S-UI-%x`, sha256.Sum256([]byte(d.home)))
	key, _ := windows.UTF16PtrFromString(name)
	event, err := windows.CreateEvent(nil, 0, 0, key)
	if event != 0 {
		defer windows.CloseHandle(event)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return windows.SetEvent(event)
	}
	if err != nil {
		return err
	}
	ln, err := windowListener(d.home)
	if err != nil {
		return err
	}
	defer ln.Close()
	addr := ln.Addr().String()
	ticket := "onesui." + rand.Text()
	connected := make(chan *websocket.Conn, 1)
	handler, err := windowHandler(assets, addr, ticket, connected)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 16384}
	defer srv.Close()
	go srv.Serve(ln)
	cmd := exec.Command(exe, "--user-data-dir="+filepath.Join(d.home, "EdgeWindow"), "--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--disable-sync", "--disable-extensions", "--window-size=1320,850", "--app=http://"+addr+"/#"+ticket)
	if err := cmd.Start(); err != nil {
		return err
	}
	win := edgeWindow{desk: d, pid: C.DWORD(cmd.Process.Pid)}
	go cmd.Wait()
	select {
	case c := <-connected:
		d.start(context.Background())
		defer d.shutdown(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			for d.ctx.Err() == nil {
				status, e := windows.WaitForSingleObject(event, 350)
				if e != nil {
					return
				}
				if status == windows.WAIT_OBJECT_0 {
					C.showEdge(win.pid, 0)
				}
			}
		}()
		win.serve(c)
		<-done
		return nil
	case <-time.After(25 * time.Second):
		return errors.New("兼容窗口未连接")
	}
}

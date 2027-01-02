package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/onecore"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/op/go-logging"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:web
var web embed.FS
var app *Desk

// Remote kernel changes require a separate, short-lived desktop grant.
// No panel, subscription or control socket is started.
type Desk struct {
	ctx      context.Context
	cancel   context.CancelFunc
	bgWG     sync.WaitGroup
	home     string
	mu       sync.Mutex
	probeMu  sync.Mutex
	servers  serverListCache
	panels   panels
	fleet    localFleet
	history  metricStore
	ssh      sshFleet
	receiver receiver
	mcp      mcpServer
	client   service.ProxyClientService
	system   systemProxy
	notice   string
}

func initDesk(home string) (*Desk, error) {
	if !xengine.Built {
		return nil, errors.New("desktop requires the 1S-Core build")
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	for _, kv := range os.Environ() {
		if key, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(key, "SUI_") {
			os.Unsetenv(key)
		}
	}
	os.Setenv("SUI_DB_FOLDER", home)
	os.Setenv("SUI_BIN_FOLDER", home)
	os.Setenv("SUI_XRAY_CONFIG", filepath.Join(home, "xray.json"))
	os.Setenv("SUI_ENGINE", "onecore")
	os.Setenv("SUI_XRAY_ON_DEMAND", "false")
	logger.InitLogger(logging.CRITICAL)
	if err := database.InitDB(config.GetDBPath()); err != nil {
		return nil, err
	}
	if _, err := (&service.SettingService{}).GetAllSetting(); err != nil {
		return nil, err
	}
	d := &Desk{home: home}
	if err := database.GetDB().AutoMigrate(&desktopMinute{}); err == nil {
		d.history.prior = make(map[string]resourceCounter)
	} else {
		d.history.issue = "无法初始化本机历史记录，实时监控仍可用"
	}
	d.client.ConfigService = *service.NewConfigService(core.NewCore())
	if err := d.panels.load(home); err != nil {
		return nil, err
	}
	if err := d.system.load(home); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Desk) start(ctx context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ctx, d.cancel = context.WithCancel(ctx)
	d.client.Lifetime = d.ctx
	d.loadSSH()
	d.startFleet()
	d.loadMCP()
	state, err := d.client.Runtime()
	if err != nil {
		d.notice = err.Error()
		return
	}
	settings := state.Settings
	if settings.MixedListen != "local" || settings.Tun || settings.DNSHijack || !settings.Mixed {
		settings.MixedListen, settings.Tun, settings.DNSHijack, settings.Mixed, settings.Enabled = "local", false, false, true, false
		settings.Mode = service.ProxyClientModeGlobal
		settings.MixedPort = 10808
		settings.DNSPort = 10553
		_, err = d.client.SaveSettings(settings)
	} else if settings.Enabled {
		err = d.client.StartCore()
	}
	if err != nil {
		d.notice = "本机代理未启动，请检查端口与节点设置"
	}
	d.bgWG.Add(1)
	go func() {
		defer d.bgWG.Done()
		d.background()
	}()
}
func (d *Desk) background() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case now := <-tick.C:
			if d.ctx.Err() != nil {
				return
			}
			// Run history recording and subscription refresh outside d.mu so
			// slow network downloads or SQLite compaction never freeze Wails IPC.
			err := d.recordMinute(now)
			d.history.mu.Lock()
			if err != nil {
				d.history.issue = "历史采样写入失败，实时监控仍可用"
			} else if d.history.prior != nil {
				d.history.issue = ""
			}
			d.history.mu.Unlock()
			d.client.UpdateDueSubscriptions(now)
			if d.mu.TryLock() {
				if d.ctx.Err() == nil && d.system.owned {
					if state, e := d.client.Runtime(); e == nil && !state.Applied {
						d.releaseSystem()
					}
				}
				d.mu.Unlock()
			}
		case <-d.ctx.Done():
			return
		}
	}
}
func (d *Desk) releaseSystem() {
	if err := d.system.restore(); err != nil {
		d.notice = err.Error()
	}
}
func (d *Desk) shutdown(_ context.Context) {
	if d.cancel != nil {
		d.cancel()
	}
	d.bgWG.Wait()
	d.receiver.Lock()
	d.receiver.stop()
	d.receiver.Unlock()
	d.stopMCP()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.system.owned {
		d.releaseSystem()
	}
	_ = d.client.StopCore()
	remoteClient.CloseIdleConnections()
	if gdb := database.GetDB(); gdb != nil {
		if db, err := gdb.DB(); err == nil {
			_ = db.Close()
		}
	}
}

func (d *Desk) Info() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, _ := (&service.UpdateService{}).Current()
	return map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "version": config.GetVersion(), "core": onecore.Version,
		"paired_installers": pairedAMD64 != "" && pairedARM64 != "",
		"xray":              xengine.Version(), "notice": d.notice, "source": v.Source, "system": d.system.status()}
}
func (d *Desk) Branches() ([]string, error) { return (&service.UpdateService{}).Branches() }
func (d *Desk) CheckUpdate(source string) (service.VersionInfo, error) {
	data, err := json.Marshal(map[string]string{"updateSource": source})
	if err != nil {
		return service.VersionInfo{}, err
	}
	if err = (&service.SettingService{}).Save(database.GetDB(), data); err != nil {
		return service.VersionInfo{}, err
	}
	return (&service.UpdateService{}).CheckVersion()
}
func (d *Desk) OpenWebsite(site string) error {
	u, err := url.Parse(site)
	if err != nil || !validSite(site) || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("网页地址无效")
	}
	wr.BrowserOpenURL(d.ctx, u.String())
	return nil
}

// Always use a native save panel. The renderer never supplies a local path.
func (d *Desk) SaveMonitorCSV(csv string) error {
	if !validMonitorCSV(csv) {
		return errors.New("监控数据格式异常，无法导出")
	}
	path, err := wr.SaveFileDialog(d.ctx, wr.SaveDialogOptions{
		Title: "导出监控数据", DefaultFilename: "1s-ui-" + time.Now().Format("20060102-150405") + ".csv",
		Filters: []wr.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}},
	})
	if err != nil {
		return errors.New("无法打开保存窗口")
	}
	if path == "" {
		return nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return errors.New("请选择 CSV 文件")
	}
	if err = writePrivateFile(path, []byte(csv)); err != nil {
		return errors.New("无法保存监控数据")
	}
	return nil
}

func (d *Desk) Confirm(message string) bool {
	yes, no := "确定", "取消"
	if runtime.GOOS == "windows" {
		yes, no = "Yes", "No"
	}
	answer, err := wr.MessageDialog(d.ctx, wr.MessageDialogOptions{
		Title: "1S-UI", Type: wr.QuestionDialog, Message: message, Buttons: []string{yes, no}, DefaultButton: no, CancelButton: no,
	})
	return err == nil && answer == yes
}

// Open an installed client only on explicit request. No URI arguments, shared
// data directory, copied configuration or shell command from the webview.
func (d *Desk) OpenV2rayN() error {
	if !d.Confirm("打开已安装的 v2rayN？它会使用自己的节点、端口和系统代理偏好。") {
		return nil
	}
	if runtime.GOOS == "darwin" {
		return d.launchV2rayN("")
	}
	file, err := wr.OpenFileDialog(d.ctx, wr.OpenDialogOptions{Title: "选择已安装的 v2rayN.exe", Filters: []wr.FileFilter{{DisplayName: "v2rayN", Pattern: "v2rayN.exe"}}})
	if err != nil || file == "" {
		return err
	}
	return d.launchV2rayN(file)
}

func (d *Desk) launchV2rayN(file string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("/usr/bin/open", "-a", "v2rayN")
	} else {
		if !filepath.IsAbs(file) || !strings.EqualFold(filepath.Base(file), "v2rayN.exe") || strings.HasPrefix(file, `\\`) {
			return errors.New("请选择本机的 v2rayN.exe")
		}
		cmd = exec.Command(file)
		cmd.Dir = filepath.Dir(file)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	state, err := d.client.Runtime()
	if err != nil {
		return err
	}
	if state.Settings.Enabled || d.system.journal != nil {
		return errors.New("请先停止本机代理并恢复系统代理，以免两个程序冲突")
	}
	if runtime.GOOS == "darwin" {
		if err = cmd.Run(); err != nil {
			return errors.New("未能打开 v2rayN，请确认已安装")
		}
		return nil
	}
	if err = cmd.Start(); err != nil {
		return errors.New("未能启动本机的 v2rayN.exe")
	}
	return cmd.Process.Release()
}
func (d *Desk) Client(action, raw string) (any, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return nil, context.Canceled
	}
	if len(raw) > 16<<20 {
		return nil, errors.New("导入内容过大")
	}
	if action == "state" {
		return d.client.Call(service.ProxyClientCall{Action: action})
	}
	old, err := d.client.Runtime()
	if err != nil {
		return nil, err
	}
	if action == "summary" {
		return map[string]any{
			"enabled": old.Settings.Enabled && old.Applied,
			"port":    old.Settings.MixedPort,
			"auth":    old.Settings.MixedUsername != "" || old.Settings.MixedPassword != "",
		}, nil
	}
	call := service.ProxyClientCall{Action: action, Data: json.RawMessage(raw)}
	if action == "settings" {
		var cfg service.ProxyClientSettings
		if json.Unmarshal(call.Data, &cfg) != nil {
			return nil, errors.New("设置格式错误")
		}
		if cfg.Tun || cfg.MixedListen != "local" || !cfg.Mixed || cfg.DNSHijack {
			return nil, errors.New("桌面代理只允许本机混合端口")
		}
		if d.system.owned && (cfg.MixedPort != old.Settings.MixedPort || cfg.MixedUsername != "" || cfg.MixedPassword != "") {
			return nil, errors.New("请先恢复系统代理，再修改端口或认证")
		}
	}
	if action == "mode" {
		var change struct {
			Enabled *bool `json:"enabled"`
		}
		if json.Unmarshal(call.Data, &change) == nil && change.Enabled != nil && *change.Enabled && old.Settings.NodeId == 0 && !old.Settings.Auto {
			return nil, errors.New("请先导入并选择一个节点")
		}
	}
	result, err := d.client.Call(call)
	state, ok := result.(*service.ProxyClientState)
	if err != nil || (ok && state != nil && state.Settings.Enabled && !state.Applied && (action == "mode" || action == "select" || action == "settings")) {
		if action == "mode" || action == "select" || action == "settings" {
			if current, e := d.client.Runtime(); e == nil && (!current.Applied || current.Settings.Enabled != old.Settings.Enabled) {
				_, _ = d.client.SaveSettings(old.Settings)
			}
		}
		if d.system.owned {
			if current, e := d.client.Runtime(); e != nil || !current.Applied {
				d.releaseSystem()
			}
		}
		if err != nil {
			return nil, err
		}
		return nil, errors.New("代理端口未启动，请确认节点和本机端口可用")
	}
	if ok && state != nil {
		if !state.Applied && d.system.owned {
			d.releaseSystem()
		}
		if !state.Settings.Enabled && state.Running {
			if err = d.client.StopCore(); err != nil {
				return nil, err
			}
			return d.client.State()
		}
	}
	return result, nil
}
func (d *Desk) Hide() {
	if !trayAvailable() {
		wr.WindowMinimise(d.ctx)
		return
	}
	wr.WindowHide(d.ctx)
}
func (d *Desk) Quit() { d.cancel(); wr.Quit(d.ctx) }
func show() {
	if app.ctx != nil {
		wr.Show(app.ctx)
		wr.WindowShow(app.ctx)
		wr.WindowUnminimise(app.ctx)
	}
}
func trayAction(action int) {
	go func() {
		if app == nil || app.ctx == nil {
			return
		}
		var err error
		switch action {
		case 4:
			app.Quit()
			return
		case 3:
			_, err = app.SystemProxy("restore")
		case 2:
			var state any
			state, err = app.Client("state", "{}")
			if err == nil {
				_, err = app.Client("mode", fmt.Sprintf(`{"enabled":%t}`, !state.(*service.ProxyClientState).Applied))
			}
		}
		show()
		page := "monitor"
		if action != 0 {
			page = "proxy"
		}
		message := ""
		if err != nil {
			message = err.Error()
		}
		wr.EventsEmit(app.ctx, "tray", page, message)
	}()
}

const (
	windowOpening = "1S-UI: starting WebView2"
	windowReady   = "1S-UI: DOM ready"
	windowFailed  = "1S-UI: WebView2 unavailable"
)

// Only retry a failed Windows renderer. A normal exit can mean that Wails
// handed the window to an existing instance. Earlier setup errors have their
// own dialog. Never store the child process's output or run two copies.
func needsEdge(in io.Reader, wait func() error) bool {
	opening, failed := false, false
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		switch line := lines.Text(); {
		case line == windowReady:
			return false
		case line == windowOpening:
			opening = true
		case line == windowFailed || strings.HasPrefix(line, "[WebView2 Error]"):
			failed = true
		}
	}
	if lines.Err() != nil || (!opening && !failed) {
		return false
	}
	err := wait()
	return failed || err != nil
}

func startupError(stage string, err error) {
	fmt.Fprintf(os.Stderr, "1S-UI: %s: %v\n", stage, err)
	showStartupError(stage, err)
	os.Exit(1)
}

func runBindSSH(home string, in io.Reader, out io.Writer) error {
	var reqs []SSHRequest
	if err := json.NewDecoder(io.LimitReader(in, 4<<20)).Decode(&reqs); err != nil {
		return fmt.Errorf("invalid ssh bind payload: %w", err)
	}
	d, err := initDesk(home)
	if err != nil {
		return err
	}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	defer d.cancel()
	d.loadSSH()
	type bindOutcome struct {
		ID    uint32 `json:"id,omitempty"`
		IP    string `json:"ip"`
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}
	results := make([]bindOutcome, 0, len(reqs))
	for _, req := range reqs {
		id, err := d.ConnectSSH(req)
		if err != nil {
			results = append(results, bindOutcome{IP: req.IP, OK: false, Error: err.Error()})
			continue
		}
		results = append(results, bindOutcome{ID: id, IP: req.IP, OK: true})
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--mcp-stdio" {
		home, err := resolveDesktopHome()
		if err != nil {
			fmt.Fprintln(os.Stderr, "1S-UI MCP:", err)
			os.Exit(1)
		}
		if err := runMCPStdio(home, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "1S-UI MCP:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--bind-ssh" {
		home, err := resolveDesktopHome()
		if err != nil {
			fmt.Fprintln(os.Stderr, "1S-UI SSH:", err)
			os.Exit(1)
		}
		if err := runBindSSH(home, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "1S-UI SSH:", err)
			os.Exit(1)
		}
		return
	}
	edgeWindow := useEdgeWindow()
	dir, err := os.UserConfigDir()
	if err != nil {
		startupError("无法定位用户配置目录", err)
	}
	name, id := "1S-UI Desktop", "com.onesui.desktop"
	if strings.Contains(config.GetVersion(), "-preview.") {
		name += " Preview"
		id += ".preview"
	}
	home := filepath.Join(dir, name)
	if custom := os.Getenv("SUI_DESKTOP_HOME"); filepath.IsAbs(custom) {
		home = custom
	}
	app, err = initDesk(home)
	if err != nil {
		startupError("无法打开本机数据库或配置，请检查文件及访问权限", err)
	}
	assets, err := fs.Sub(web, "web")
	if err != nil {
		startupError("界面资源缺失，请重新解压完整程序", err)
	}
	if edgeWindow {
		if err = app.runEdge(assets); err != nil {
			startupError("无法启动兼容窗口，请检查 Microsoft Edge", err)
		}
		return
	}
	opts := &options.App{
		Title: "1S-UI", Width: 1340, Height: 870, MinWidth: 900, MinHeight: 610, HideWindowOnClose: true,
		BackgroundColour: options.NewRGB(246, 248, 252),
		AssetServer:      &assetserver.Options{Assets: assets}, Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: id, OnSecondInstanceLaunch: func(options.SecondInstanceData) { show() }},
		Windows:            &windows.Options{WebviewUserDataPath: filepath.Join(home, "WebView2")},
		OnStartup:          app.start, OnDomReady: func(context.Context) { installTray() }, OnShutdown: app.shutdown,
	}
	if runtime.GOOS == "windows" {
		opts.HideWindowOnClose = false
		opts.OnBeforeClose = func(ctx context.Context) bool {
			if !trayAvailable() || app.ctx == nil || app.ctx.Err() != nil {
				return false
			}
			wr.WindowHide(ctx)
			return true
		}
	}
	supervised := runtime.GOOS == "windows" && len(os.Args) == 2 && os.Args[1] == "--desktop-window"
	if supervised {
		fmt.Println(windowOpening)
	}
	err = wails.Run(opts)
	if err != nil {
		if supervised {
			fmt.Println(windowFailed)
			os.Exit(1)
		}
		startupError("无法初始化桌面窗口", err)
	}
}

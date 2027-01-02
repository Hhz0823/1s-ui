package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/service"
)

//go:embed install_panel.sh
var installPanelScript string

var installerVersion = "v" + config.GetVersion()

const installerLimit = 48 << 20

func installerArch(cpu string) bool {
	switch cpu {
	case "386", "amd64", "arm64", "armv5", "armv6", "armv7", "s390x":
		return true
	}
	return false
}

type PanelInstall struct {
	Phase   string `json:"phase"`
	Busy    bool   `json:"busy"`
	Message string `json:"message"`
}

type InstallOptions struct {
	Tune      string `json:"tune,omitempty"`
	PublicSub bool   `json:"public_sub,omitempty"`
}

func normalizeInstallOptions(opts InstallOptions) InstallOptions {
	switch strings.ToLower(strings.TrimSpace(opts.Tune)) {
	case "bbr", "tcp", "quic", "balanced", "adaptive":
		opts.Tune = strings.ToLower(strings.TrimSpace(opts.Tune))
	default:
		opts.Tune = "off"
	}
	return opts
}

// The build pins the exact staged files independently of the payloads.
var pairedAMD64, pairedARM64, releasePins string

func installerPin(cpu string) (digest string, paired bool) {
	switch {
	case cpu == "amd64" && pairedAMD64 != "":
		return pairedAMD64, true
	case cpu == "arm64" && pairedARM64 != "":
		return pairedARM64, true
	}
	for pin := range strings.SplitSeq(releasePins, ",") {
		if arch, digest, ok := strings.Cut(pin, "="); ok && arch == cpu {
			return digest, false
		}
	}
	return "", false
}

var installFailures = map[string]string{
	"permission":     "自动安装需要 root 或免密 sudo。SSH 监控已保留。",
	"unsupported":    "安装包不支持该系统或架构",
	"systemd":        "需要使用 systemd 的 Linux",
	"sqlite":         "需要 sqlite3 或带 sqlite3 的 Python 3",
	"ports":          "2095 或 2096 端口已占用，未安装",
	"space":          "安装目录可用空间不足 512 MiB",
	"busy":           "服务器上已有安装任务",
	"conflict":       "检测到已有文件或独立 Agent，已跳过以保留配置",
	"stopped":        "1S-UI 已安装但未运行，已保留原状态",
	"integrity":      "服务器收到的安装包未通过 SHA-256 校验",
	"preflight":      "安装预检未通过，请检查系统依赖和磁盘空间",
	"install-failed": "离线安装失败，请检查服务器资源与服务状态",
	"configure":      "初始化监听地址失败，面板未启动",
	"start-failed":   "服务启动失败，请检查 s-ui 服务日志",
	"health":         "面板未通过启动检查，请检查 s-ui 服务和端口",
}

func (d *Desk) installer(ctx context.Context, cpu, digest string, paired bool) (*os.File, error) {
	if !installerArch(cpu) || digest == "" {
		return nil, errors.New(installFailures["unsupported"])
	}
	name := "1s-ui-linux-" + cpu + ".run"
	dir := filepath.Join(d.home, "installers", installerVersion)
	missing := errors.New("无法获取官方安装包，请检查网络或将对应的 .run 放入桌面数据目录 installers/" + installerVersion)
	if paired {
		missing = errors.New("缺少配套的 Linux 安装包，请重新安装桌面应用")
		exe, err := os.Executable()
		if err != nil {
			return nil, missing
		}
		dir = filepath.Join(filepath.Dir(exe), "..", "Resources")
		if runtime.GOOS == "windows" {
			dir = filepath.Join(filepath.Dir(exe), "Resources")
		}
	} else if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, missing
	}
	path := filepath.Join(dir, name)
	f, err := os.Open(path)
	temp := false
	if !paired && os.IsNotExist(err) {
		urls := []string{
			"https://github.com/Hhz0823/1s-ui/releases/download/" + installerVersion + "/" + name,
			"https://ghfast.top/https://github.com/Hhz0823/1s-ui/releases/download/" + installerVersion + "/" + name,
		}
		client := http.Client{Timeout: 12 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 6 {
				return missing
			}
			return nil
		}}
		var downloaded *os.File
		for _, source := range urls {
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
			if reqErr != nil {
				continue
			}
			res, doErr := client.Do(req)
			if doErr != nil {
				continue
			}
			if res.StatusCode != http.StatusOK || res.ContentLength > installerLimit {
				res.Body.Close()
				continue
			}
			candidate, tmpErr := os.CreateTemp(dir, ".panel-")
			if tmpErr != nil {
				res.Body.Close()
				continue
			}
			size, copyErr := io.Copy(candidate, io.LimitReader(res.Body, installerLimit+1))
			res.Body.Close()
			if copyErr != nil || size > installerLimit || candidate.Sync() != nil {
				candidate.Close()
				os.Remove(candidate.Name())
				continue
			}
			if _, seekErr := candidate.Seek(0, 0); seekErr != nil {
				candidate.Close()
				os.Remove(candidate.Name())
				continue
			}
			downloaded = candidate
			break
		}
		if downloaded == nil {
			return nil, missing
		}
		f = downloaded
		defer os.Remove(f.Name())
		temp = true
	} else if err != nil {
		return nil, missing
	}
	hash := sha256.New()
	stat, e := f.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > installerLimit {
		f.Close()
		return nil, missing
	}
	_, e = io.Copy(hash, io.LimitReader(f, installerLimit+1))
	if e != nil || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		f.Close()
		if paired {
			return nil, errors.New("配套安装包校验失败，未上传。请重新安装桌面应用")
		}
		return nil, errors.New("本地安装包校验失败，未上传。请检查 installers/" + installerVersion + "/" + name)
	}
	// An official asset can have the right name and digest but be mislabelled.
	header, e := io.ReadAll(io.NewSectionReader(f, 0, 4096))
	if e != nil || !strings.Contains(string(header), "\narch="+cpu+"\nversion="+installerVersion+"\n") {
		f.Close()
		return nil, errors.New("安装包内容的架构或版本不匹配，未上传")
	}
	if _, err = f.Seek(0, 0); err != nil {
		f.Close()
		return nil, missing
	}
	if temp {
		// Reopen read-only after publishing the verified cache entry on Windows.
		tmp := f.Name()
		if f.Close() != nil {
			return nil, missing
		}
		if err = os.Rename(tmp, path); err != nil {
			return nil, missing
		}
		return d.installer(ctx, cpu, digest, paired)
	}
	return f, nil
}

// Only fixed script, allowlisted architecture and pinned digest are sent to
// the remote shell. The binary travels over stdin, never in arguments.
func runInstaller(ctx context.Context, link *sshLink, cpu, hash string, payload io.Reader, opts InstallOptions, update func(string)) (string, error) {
	opts = normalizeInstallOptions(opts)
	args := "inspect"
	if payload != nil {
		if !installerArch(cpu) || len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
			return "", errors.New(installFailures["unsupported"])
		}
		subMode := "local"
		if opts.PublicSub {
			subMode = "public"
		}
		args = "apply " + cpu + " " + hash + " " + subMode + " " + opts.Tune
	}
	program := strings.ReplaceAll(installPanelScript, "'", "'\\''")
	command := `if [ "$(id -u)" != 0 ]; then
 if ! sudo -n true 2>/dev/null; then
  if [ -x /usr/local/s-ui/sui ] || systemctl cat s-ui.service >/dev/null 2>&1; then
   if systemctl is-active --quiet s-ui.service; then echo '1S-PANEL existing'; else echo '1S-PANEL stopped'; fi
  else echo '1S-PANEL permission'; fi
  exit 0
 fi
 set -- sudo -n
else set --
fi
exec "$@" /bin/bash -c '` + program + "' 1s-ui " + args
	fail := errors.New("安装通道中断，请检查服务器状态后重试")
	if ctx.Err() != nil {
		return "", fail
	}
	stop := context.AfterFunc(ctx, func() { link.Close() })
	defer stop()
	session, e := link.NewSession()
	if e != nil {
		return "", fail
	}
	defer session.Close()
	session.Stdin = payload
	stdout, e := session.StdoutPipe()
	if e != nil || session.Start(command) != nil {
		return "", fail
	}
	// Never relay installer output, shell banners, paths or credentials to the webview.
	// Keep scanning and draining stdout so chatty MOTDs/scripts cannot fill the
	// SSH channel window and deadlock session.Wait().
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 8<<10), 64<<10)
	code := ""
	const maxScanBytes = 2 << 20
	scanned := 0
	for scan.Scan() {
		line := scan.Text()
		scanned += len(line) + 1
		if s, ok := strings.CutPrefix(line, "1S-PANEL "); ok {
			code = s
			switch s {
			case "upload", "verify", "install", "start", "tune":
				update(s)
			}
		}
		if scanned >= maxScanBytes {
			break
		}
	}
	_, _ = io.Copy(io.Discard, stdout)
	if scan.Err() != nil || session.Wait() != nil || ctx.Err() != nil {
		return "", fail
	}
	if msg, ok := installFailures[code]; ok {
		return "", errors.New(msg)
	}
	if tool, ok := strings.CutPrefix(code, "missing-"); ok {
		switch tool {
		case "tar", "xz", "curl", "sha256sum", "awk", "grep", "flock", "mktemp", "gzip":
			return "", errors.New("服务器缺少 " + tool + "，请补齐后重试")
		}
	}
	if code == "existing" || payload != nil && code == "ready" {
		return code, nil
	}
	if arch, ok := strings.CutPrefix(code, "arch-"); ok && payload == nil && installerArch(arch) {
		return arch, nil
	}
	return "", fail
}

func (d *Desk) installOverSSH(parent context.Context, n *sshMonitor, link *sshLink, opts InstallOptions) {
	opts = normalizeInstallOptions(opts)
	ctx, cancel := context.WithTimeout(parent, 25*time.Minute)
	defer cancel()
	set := func(status PanelInstall) {
		d.ssh.Lock()
		defer d.ssh.Unlock()
		if parent.Err() == nil {
			n.panel = status
		}
	}
	update := func(phase string) { set(PanelInstall{Phase: phase, Busy: true}) }
	code, err := runInstaller(ctx, link, "", "", nil, opts, update)
	if err == nil && code != "existing" {
		update("package")
		digest, paired := installerPin(code)
		if digest == "" {
			digest, err = service.PanelInstallerDigest(ctx, "1s-ui-linux-"+code+".run")
			if err != nil {
				err = errors.New("无法核实 " + installerVersion + " 的官方安装包，请检查 GitHub 连接或使用同版本配套包")
			}
		}
		if err == nil {
			var f *os.File
			f, err = d.installer(ctx, code, digest, paired)
			if err == nil {
				defer f.Close()
				code, err = runInstaller(ctx, link, code, digest, f, opts, update)
			}
		}
	}
	if err != nil {
		set(PanelInstall{Phase: "error", Message: err.Error()})
		return
	}
	set(PanelInstall{Phase: code})
}

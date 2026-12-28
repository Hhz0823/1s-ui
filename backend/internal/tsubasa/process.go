package tsubasa

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	ServerBinary = "tsubasa-tun"
	ClientBinary = "yamabiko"
)

// Resolve only known companion names in installation directories. Never use
// an API, node, subscription or working directory as an executable path.
func Binary(name string) string {
	if name != ServerBinary && name != ClientBinary {
		return ""
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dirs := []string{os.Getenv("SUI_BIN_FOLDER")}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(base, "bin"), base)
	}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin")
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && (runtime.GOOS == "windows" || fi.Mode().Perm()&0111 != 0) {
			return path
		}
	}
	return ""
}

type Process struct {
	cmd     *exec.Cmd
	done    chan struct{}
	ready   chan struct{}
	marker  []byte
	matched int
}

// Only the upstream readiness signal is retained. Never forward tool output
// to logs, since a rejected TOML line can contain a password.
func (p *Process) Write(buf []byte) (int, error) {
	n := len(buf)
	if p.marker == nil {
		return n, nil
	}
	// os/exec serializes writes to a shared stdout/stderr writer. Across
	// writes keep only the length of a matching prefix, never any log text.
	if p.matched != 0 {
		buf = append(bytes.Clone(p.marker[:p.matched]), buf...)
	}
	if bytes.Contains(buf, p.marker) {
		p.marker = nil
		close(p.ready)
	} else {
		p.matched = min(len(buf), len(p.marker)-1)
		for !bytes.HasSuffix(buf, p.marker[:p.matched]) {
			p.matched--
		}
	}
	return n, nil
}

func (p *Process) Running() bool {
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *Process) Ready(ctx context.Context) error {
	select {
	case <-p.ready:
		if p.Running() {
			return nil
		}
	case <-p.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return errors.New("Tsubasa 进程已退出，请检查版本、权限、隧道地址与端口")
}

func (p *Process) Stop() {
	if !p.Running() {
		return
	}
	if p.cmd.Process.Signal(os.Interrupt) == nil {
		select {
		case <-p.done:
			return
		case <-time.After(3 * time.Second):
		}
	}
	_ = p.cmd.Process.Kill()
	<-p.done
}

func launch(name, configText, peers, password, marker string) (*Process, error) {
	binary := Binary(name)
	if binary == "" {
		return nil, errors.New("未找到 " + name + "，请将上游程序放入 1S-UI 的 bin 目录")
	}
	dir, err := os.MkdirTemp("", "1sui-tsubasa-*")
	if err != nil {
		return nil, errors.New("无法创建 Tsubasa 运行目录")
	}
	started := false
	defer func() {
		if !started {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, "config.toml")
	if os.WriteFile(path, []byte(configText), 0600) != nil || peers != "" && os.WriteFile(filepath.Join(dir, "peers.toml"), []byte(peers), 0600) != nil {
		return nil, errors.New("无法写入 Tsubasa 临时配置")
	}
	var env []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		switch strings.ToUpper(k) {
		case "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "PATH", "LANG":
			env = append(env, e)
		}
	}
	if password != "" {
		env = append(env, "TSUBASA_PASSWORD="+password)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, binary, "-config", path, "-check")
	check.Dir, check.Env = dir, env
	configureChild(check)
	if check.Run() != nil {
		return nil, errors.New(name + " 配置校验失败，请检查服务器域名解析、上游程序版本和参数")
	}
	cmd := exec.Command(binary, "-config", path)
	cmd.Dir, cmd.Env = dir, env
	configureChild(cmd)
	p := &Process{cmd: cmd, done: make(chan struct{}), ready: make(chan struct{}), marker: []byte(marker)}
	cmd.Stdout, cmd.Stderr = p, p
	cmd.WaitDelay = time.Second
	if cmd.Start() != nil {
		return nil, errors.New("无法启动 " + name)
	}
	started = true
	go func() { _ = cmd.Wait(); _ = os.RemoveAll(dir); close(p.done) }()
	return p, nil
}

func StartServer(s Server, peers []Peer) (*Process, error) {
	text, err := s.PeersConfig(peers)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, errors.New("请先添加并启用至少一个客户端")
	}
	if runtime.GOOS != "linux" {
		return nil, errors.New("面板托管 Tsubasa 服务端需要 Linux")
	}
	if _, err := os.Stat("/dev/net/tun"); err != nil {
		return nil, errors.New("未检测到 /dev/net/tun")
	}
	p, err := launch(ServerBinary, s.Config(), text, "", "tsubasa-tun server [")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = p.Ready(ctx); err != nil {
		p.Stop()
		return nil, errors.New("Tsubasa 服务未就绪，请检查 TUN 权限、UDP 端口及网关配置")
	}
	return p, nil
}

func StartClient(n Node) (*Process, uint16, error) {
	// Yamabiko does not accept socks-listen port zero. Wait for this child
	// to report its own successful bind instead of trusting an unrelated port.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	addr := l.Addr().String()
	_ = l.Close()
	p, err := launch(ClientBinary, n.ClientConfig(port, false), "", n.Password, "SOCKS5/HTTP inbound on "+addr+" ")
	return p, port, err
}

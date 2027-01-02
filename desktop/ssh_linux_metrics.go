package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Hhz0823/1s-ui/agent"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// The read-only sampling command. No renderer strings go to
// the remote shell. One second of deltas avoids displaying lifetime CPU.
const linuxMetrics = `set -eu
export LC_ALL=C
test -r /proc/stat
test -r /proc/meminfo
test -r /proc/net/dev
snap() {
 awk '/^cpu / {printf "%.0f %.0f ", $2+$3+$4+$5+$6+$7+$8+$9, $5+$6; exit}' /proc/stat
 awk -F'[: ]+' '/:/ && $0 !~ /^[ \t]*lo:/ {sub(/^[ \t]+/,""); rx+=$2; tx+=$10} END {printf "%.0f %.0f\n",rx,tx}' /proc/net/dev
}
snap
sleep 1
snap
awk '/^cpu[0-9]+ / {n++} END {print n+0}' /proc/stat
awk '/^MemTotal:/ {t=$2} /^MemAvailable:/ {a=$2} END {if(!t || a=="") exit 1; printf "%.0f %.0f\n", (t-a)*1024,t*1024}' /proc/meminfo
df -Pk / | awk 'NR==2 {printf "%.0f %.0f\n",$3*1024,$2*1024}'
awk '{printf "%.0f\n",$1}' /proc/uptime
printf 'addresses\n'
if command -v ip >/dev/null 2>&1; then
 ip -o addr show up scope global 2>/dev/null | awk '$3=="inet" || $3=="inet6" {split($4,a,"/"); print a[1]; if(++n>=256) exit}'
elif command -v hostname >/dev/null 2>&1; then
 hostname -I 2>/dev/null | awk '{for(i=1;i<=NF && i<=256;i++) print $i}'
fi
printf 'system\n'
uname -m 2>/dev/null || echo
uname -r 2>/dev/null || echo
awk -F= '/^PRETTY_NAME=/ {gsub(/"/,"",$2);print substr($2,1,100);f=1;exit} END{if(!f)print "Linux"}' /etc/os-release 2>/dev/null || echo Linux
awk -F': ' '/^(model name|Hardware)[[:space:]]*:/ {print substr($2,1,120);f=1;exit} END{if(!f)print "-"}' /proc/cpuinfo 2>/dev/null || echo -
awk '/SwapTotal:/ {t=$2} /SwapFree:/ {f=$2} END {printf "%.0f %.0f ",(t-f)*1024,t*1024}' /proc/meminfo
awk '{print $1,$2,$3}' /proc/loadavg 2>/dev/null || echo '- - -'
set -- /proc/[0-9]*
printf '%s ' "$#"
set -- /proc/net/sockstat
if test -r /proc/net/sockstat6; then set -- "$@" /proc/net/sockstat6; fi
awk '/^TCP6?:/ {t+=$3} /^UDP6?:/ {u+=$3} END {print t+0,u+0}' "$@" 2>/dev/null || echo '- -'
if command -v ps >/dev/null 2>&1; then
 ps -e -o comm= 2>/dev/null | awk 'tolower($1)=="sing-box" {s=1} tolower($1)=="xray" {x=1} tolower($1)=="sui" {p=1} END {if(NR)print s+0,x+0,p+0}'
fi
`

var errMetrics = errors.New("无法读取 Linux 指标，请核对 /proc、awk 和 df 的读取权限")
var errHostKey = errors.New("SSH 主机指纹不符，已阻止登录。请先核实服务器身份")
var errLogin = errors.New("SSH 认证未通过，请核对用户名与登录凭据")
var sshUser = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]{0,63}\$?$`)

func parseMetrics(raw []byte) (agent.MonitorReading, error) {
	var m agent.MonitorReading
	fields := strings.Fields(string(raw))
	var v [14]uint64
	if len(fields) != len(v) {
		return m, errMetrics
	}
	for i, f := range fields {
		n, e := strconv.ParseUint(f, 10, 64)
		if e != nil {
			return m, errMetrics
		}
		v[i] = n
	}
	if v[4] <= v[0] || v[5] < v[1] || v[5]-v[1] > v[4]-v[0] || v[8] == 0 || v[8] > 1<<20 ||
		v[9] > v[10] || v[10] == 0 || v[11] > v[12] || v[12] == 0 {
		return m, errMetrics
	}
	m.CPU = 100 * (1 - float64(v[5]-v[1])/float64(v[4]-v[0]))
	m.Cores = int(v[8])
	m.Memory = agent.ResourceUsage{Used: v[9], Total: v[10]}
	m.Disk = agent.ResourceUsage{Used: v[11], Total: v[12]}
	m.Network = agent.NetworkUsage{Recv: v[6], Sent: v[7]}
	if v[6] >= v[2] && v[7] >= v[3] {
		m.Rate = agent.NetworkUsage{Recv: v[6] - v[2], Sent: v[7] - v[3]}
	}
	m.Uptime = v[13]
	return m, nil
}

// Old servers and minimal containers may not provide the optional fields.
// Discard malformed extensions without discarding a valid core sample.
func parseSSHSystem(raw []byte) *agent.MonitorSystem {
	lines := strings.SplitN(string(raw), "\n", 5)
	if len(lines) != 5 {
		return nil
	}
	sys := &agent.MonitorSystem{OS: "linux", Arch: lines[0], Kernel: lines[1], Platform: lines[2], Model: lines[3]}
	v := &sys.Load
	bytes := &sys.Swap
	metrics := strings.NewReader(lines[4])
	if _, err := fmt.Fscan(metrics, &bytes.Used, &bytes.Total, &v.Load1, &v.Load5, &v.Load15, &sys.Processes, &sys.TCP, &sys.UDP); err != nil || !validSystem(sys) {
		return nil
	}
	var sing, xray, panel int
	if _, err := fmt.Fscan(metrics, &sing, &xray); err == nil && (sing == 0 || sing == 1) && (xray == 0 || xray == 1) {
		cores := &agent.MonitorCores{SingBox: sing == 1, Xray: xray == 1}
		if _, err := fmt.Fscan(metrics, &panel); err == nil && (panel == 0 || panel == 1) {
			cores.Panel = panel == 1
		}
		sys.Cores = cores
	}
	return sys
}

func validSystem(sys *agent.MonitorSystem) bool {
	if sys == nil {
		return true
	}
	for _, s := range []string{sys.Arch, sys.Kernel, sys.Platform, sys.Model, sys.OS} {
		if len(s) > 192 || !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return false
		}
	}
	if sys.Swap.Used > sys.Swap.Total {
		return false
	}
	v := &sys.Load
	for _, x := range []float64{v.Load1, v.Load5, v.Load15, float64(sys.Processes), float64(sys.TCP), float64(sys.UDP)} {
		if math.IsNaN(x) || x < 0 || x > 1e10 {
			return false
		}
	}
	return true
}

type sshOutput struct{ data bytes.Buffer }

func (b *sshOutput) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 16<<10 {
		return 0, errMetrics
	}
	return b.data.Write(p)
}

type sshLink struct{ *ssh.Client }

func (l *sshLink) sample(ctx context.Context) (AgentSample, error) {
	if ctx.Err() != nil {
		return AgentSample{}, errors.New("SSH 连接已关闭")
	}
	// Neither NewSession nor Run has a context. Callers discard a failed
	// link anyway. Only close on cancellation, never set a connection-wide
	// deadline while an active panel tunnel shares a healthy transport.
	sampleCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	stop := context.AfterFunc(sampleCtx, func() { _ = l.Close() })
	defer stop()

	session, err := l.NewSession()
	if err != nil {
		return AgentSample{}, errors.New("SSH 会话已断开")
	}
	defer session.Close()
	var out sshOutput
	session.Stdout = &out
	if err := session.Run(linuxMetrics); err != nil {
		if sampleCtx.Err() != nil {
			return AgentSample{}, errors.New("SSH 指标采样中断或超时")
		}
		return AgentSample{}, errMetrics
	}
	metrics, addresses, _ := bytes.Cut(out.data.Bytes(), []byte("\naddresses\n"))
	m, err := parseMetrics(metrics)
	if err != nil {
		return AgentSample{}, err
	}
	addresses, system, _ := bytes.Cut(addresses, []byte("system\n"))
	return AgentSample{Seen: time.Now().Unix(), Reading: m, IPs: agent.PublicMonitorIPs(strings.Fields(string(addresses))), System: parseSSHSystem(system)}, nil
}

// Respect existing OpenSSH trust decisions. A previously unknown key also
// requires explicit fingerprint confirmation in the desktop before any auth.
func checkSSHHost(addr string, remote net.Addr, key ssh.PublicKey) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errHostKey
	}
	file := filepath.Join(home, ".ssh", "known_hosts")
	if _, e := os.Stat(file); os.IsNotExist(e) {
		return nil
	}
	check, err := knownhosts.New(file)
	if err != nil {
		return errors.New("无法读取 SSH known_hosts，请先检查文件")
	}
	err = check(addr, remote, key)
	var unknown *knownhosts.KeyError
	if err == nil || (errors.As(err, &unknown) && len(unknown.Want) == 0) {
		return nil
	}
	if unknown != nil {
		return unknown
	}
	return errHostKey
}

// A server may offer several host key types. Only negotiate another type
// if the rejected type was never pinned. A changed key stays a hard error.
func knownAlgorithms(mismatch *knownhosts.KeyError, offered string) []string {
	var algorithms []string
	for _, want := range mismatch.Want {
		typ := want.Key.Type()
		if typ == offered {
			return nil
		}
		switch typ {
		case ssh.KeyAlgoRSA:
			algorithms = append(algorithms, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
		case ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521:
			algorithms = append(algorithms, typ)
		}
	}
	return algorithms
}

func validSSHAddress(ip string, port uint16) bool {
	a, e := netip.ParseAddr(ip)
	return e == nil && a.Zone() == "" && (a.Unmap().IsGlobalUnicast() || a.Unmap().IsLoopback()) && port > 0
}

// Without an auth method the handshake ends at the host key, before login.
func openSSH(ctx context.Context, h sshProfile, auth ssh.AuthMethod) (*sshLink, string, error) {
	if !validSSHAddress(h.IP, h.Port) || !sshUser.MatchString(h.User) {
		return nil, "", errors.New("请检查 SSH 地址、用户名和端口")
	}
	return negotiateSSH(ctx, h, auth, nil)
}

func negotiateSSH(ctx context.Context, h sshProfile, auth ssh.AuthMethod, algorithms []string) (*sshLink, string, error) {
	address := net.JoinHostPort(h.IP, strconv.Itoa(int(h.Port)))
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, e := dialer.DialContext(ctx, "tcp", address)
	if e != nil {
		return nil, "", errors.New("无法连接 SSH，请检查地址、端口和网络")
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	var fp string
	var denied error
	var retry []string
	cfg := &ssh.ClientConfig{User: h.User, HostKeyAlgorithms: algorithms, HostKeyCallback: func(addr string, remote net.Addr, key ssh.PublicKey) error {
		denied = checkSSHHost(addr, remote, key)
		if denied != nil {
			var mismatch *knownhosts.KeyError
			if errors.As(denied, &mismatch) {
				if len(algorithms) == 0 {
					retry = knownAlgorithms(mismatch, key.Type())
				}
				denied = errHostKey
			}
			return denied
		}
		fp = ssh.FingerprintSHA256(key)
		if auth == nil {
			return errors.New("fingerprint collected")
		}
		if h.Fingerprint != fp {
			denied = errHostKey
			return denied
		}
		return nil
	}}
	if auth != nil {
		cfg.Auth = []ssh.AuthMethod{auth}
	}
	c, channels, requests, err := ssh.NewClientConn(conn, address, cfg)
	if err != nil {
		conn.Close()
		if len(retry) > 0 {
			return negotiateSSH(ctx, h, auth, retry)
		}
		if denied != nil {
			return nil, "", denied
		}
		if fp == "" {
			return nil, "", errors.New("SSH 握手失败，请核对端口与服务器协议")
		}
		if auth == nil {
			return nil, fp, nil
		}
		return nil, "", errLogin
	}
	conn.SetDeadline(time.Time{})
	return &sshLink{ssh.NewClient(c, channels, requests)}, fp, nil
}

func (d *Desk) SSHFingerprint(ip string, port uint16) (string, error) {
	_, fp, err := openSSH(d.ctx, sshProfile{IP: ip, Port: port, User: "monitor"}, nil)
	return fp, err
}

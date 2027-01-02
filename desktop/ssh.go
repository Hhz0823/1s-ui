package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type SSHRequest struct {
	ID          uint32 `json:"id"`
	Name        string `json:"name"`
	IP          string `json:"ip"`
	Port        uint16 `json:"port"`
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
	Password    string `json:"password"`
	PrivateKey  string `json:"private_key"`
	Remember    bool   `json:"remember"`
	Install     bool   `json:"install"`
	Tune        string `json:"tune,omitempty"`
	PublicSub   bool   `json:"public_sub,omitempty"`
}

type sshProfile struct {
	Provider    string `json:"provider"`
	ServiceID   string `json:"service_id"`
	IP          string `json:"ip"`
	Port        uint16 `json:"port"`
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint,omitempty"`
	KeyID       string `json:"key_id,omitempty"`
	Paused      bool   `json:"paused,omitempty"`
}

func (p sshProfile) matches(s LocalServer) bool {
	return s.IP == p.IP && s.Provider == p.Provider && s.ServiceID == p.ServiceID
}

func (p sshProfile) historyKey(id uint32) string {
	return LocalServer{ID: id, Provider: p.Provider, ServiceID: p.ServiceID, IP: p.IP}.historyKey()
}

type SSHStatus struct {
	LastInstall InstallOptions `json:"last_install,omitzero"`
	Panel       PanelInstall   `json:"panel"`
	User        string         `json:"user"`
	Port        uint16         `json:"port"`
	Fingerprint string         `json:"fingerprint"`
	Remember    bool           `json:"remember"`
	Paused      bool           `json:"paused"`
	Error       string         `json:"error"`
	Sample      AgentSample    `json:"sample"`
	profile     sshProfile
	session     uint64
}

type sshMonitor struct {
	lastInstall InstallOptions
	panel       PanelInstall
	jobs        chan InstallOptions
	live        *sshLink
	lifetime    context.Context
	profile     sshProfile
	auth        ssh.AuthMethod
	cancel      context.CancelFunc
	last        AgentSample
	issue       string
	session     uint64
}
type sshFleet struct {
	sync.Mutex
	nodes       map[uint32]*sshMonitor
	issue       string
	nextSession uint64
}

func (s *sshFleet) snapshot() (map[uint32]SSHStatus, string) {
	s.Lock()
	defer s.Unlock()
	out := make(map[uint32]SSHStatus, len(s.nodes))
	for id, n := range s.nodes {
		p := n.profile
		out[id] = SSHStatus{
			Panel:       n.panel,
			LastInstall: n.lastInstall,
			User:        p.User,
			Port:        p.Port,
			Fingerprint: p.Fingerprint,
			Remember:    p.KeyID != "",
			Paused:      p.Paused,
			Error:       n.issue,
			Sample:      n.last,
			profile:     p,
			session:     n.session,
		}
	}
	return out, s.issue
}

// The profile holds a random reference only. Bind the OS-protected value
// to its intended server so editing ssh.json cannot redirect a credential.
type sshSecret struct {
	Profile              sshProfile
	Password, PrivateKey string
}

func (s sshSecret) method() (ssh.AuthMethod, error) {
	if len(s.Password) > 4096 || strings.ContainsRune(s.Password, 0) || len(s.PrivateKey) > 64<<10 {
		return nil, errors.New("SSH 凭据格式异常或过长")
	}
	if s.PrivateKey == "" {
		if s.Password == "" {
			return nil, errors.New("请填写 SSH 密码或选择私钥")
		}
		return ssh.Password(s.Password), nil
	}
	signer, e := ssh.ParsePrivateKey([]byte(s.PrivateKey))
	var missing *ssh.PassphraseMissingError
	if errors.As(e, &missing) && s.Password != "" {
		signer, e = ssh.ParsePrivateKeyWithPassphrase([]byte(s.PrivateKey), []byte(s.Password))
	}
	if e != nil {
		return nil, errors.New("无法读取 SSH 私钥，请检查密钥格式或口令")
	}
	return ssh.PublicKeys(signer), nil
}

var keyRef = regexp.MustCompile(`^ssh-[A-Z2-7]{26,64}$`)

func (d *Desk) loadSSH() {
	f := &d.ssh
	f.Lock()
	defer f.Unlock()
	f.nodes = make(map[uint32]*sshMonitor)
	raw, err := os.ReadFile(filepath.Join(d.home, "ssh.json"))
	if os.IsNotExist(err) {
		return
	}
	var profiles map[uint32]sshProfile
	rows, e := d.LocalServers()
	if err != nil || e != nil || len(raw) > 2<<20 || json.Unmarshal(raw, &profiles) != nil || profiles == nil {
		f.issue = "SSH 配置无法读取，已停止采集并保留原文件"
		return
	}
	for id, p := range profiles {
		if !slices.ContainsFunc(rows, func(s LocalServer) bool { return s.ID == id && p.matches(s) }) ||
			!validSSHAddress(p.IP, p.Port) || !sshUser.MatchString(p.User) ||
			(p.KeyID != "" && (!keyRef.MatchString(p.KeyID) || !strings.HasPrefix(p.Fingerprint, "SHA256:"))) {
			f.issue = "SSH 记录与服务器清单不符，已暂停自动连接"
			return
		}
	}
	idx := 0
	for id, p := range profiles {
		f.nextSession++
		n := &sshMonitor{profile: p, session: f.nextSession}
		f.nodes[id] = n
		if p.KeyID != "" && !p.Paused {
			var stagger time.Duration
			if len(profiles) > 1 && idx > 0 {
				stagger = min(time.Duration(idx)*250*time.Millisecond, 5*time.Second)
			}
			d.watchSSHWithDelay(id, n, nil, stagger)
			idx++
		}
	}
}

func (d *Desk) saveSSH() error {
	if d.ssh.issue != "" {
		return errors.New(d.ssh.issue)
	}
	profiles := map[uint32]sshProfile{}
	for id, n := range d.ssh.nodes {
		p := n.profile
		if p.KeyID == "" {
			p.Fingerprint = ""
			p.Paused = false
		}
		profiles[id] = p
	}
	if writeJSON(filepath.Join(d.home, "ssh.json"), profiles) != nil {
		return errors.New("无法保存 SSH 连接信息")
	}
	return nil
}

func drainInstallJobs(ch chan InstallOptions) {
	if ch == nil {
		return
	}
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func (d *Desk) sshMatchesServer(id uint32, p sshProfile) bool {
	rows, err := d.LocalServers()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(s LocalServer) bool {
		return s.ID == id && p.matches(s)
	})
}

func (d *Desk) watchSSH(id uint32, n *sshMonitor, link *sshLink) {
	d.watchSSHWithDelay(id, n, link, 0)
}

func (d *Desk) watchSSHWithDelay(id uint32, n *sshMonitor, link *sshLink, startDelay time.Duration) {
	ctx, cancel := context.WithCancel(d.ctx)
	n.cancel = cancel
	n.lifetime = ctx
	n.live = link
	jobs := make(chan InstallOptions, 1)
	n.jobs = jobs
	p, auth := n.profile, n.auth
	go func() {
		defer func() {
			if link != nil {
				link.Close()
			}
		}()
		if startDelay > 0 && link == nil {
			timer := time.NewTimer(startDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		if auth == nil {
			raw, e := readKey(d.home, p.KeyID)
			var secret sshSecret
			if e == nil && json.Unmarshal([]byte(raw), &secret) == nil && secret.Profile == p {
				auth, _ = secret.method()
			}
			if auth == nil {
				d.ssh.Lock()
				if ctx.Err() == nil && d.ssh.nodes[id] == n && n.lifetime == ctx && !n.profile.Paused {
					n.issue = "无法读取已保存的 SSH 凭据，请重新接入"
				}
				d.ssh.Unlock()
				return
			}
		}
		abortMismatchLocked := func() {
			n.live = nil
			n.last = AgentSample{}
			n.issue = "服务器资料已更改或无法读取，SSH 监控已停止"
			drainInstallJobs(jobs)
			if n.panel.Busy {
				n.panel = PanelInstall{Phase: "error", Message: "服务器资料已更改或无法读取，已停止部署"}
			}
		}
		abortIfMismatch := func() bool {
			if d.sshMatchesServer(id, p) {
				return false
			}
			d.ssh.Lock()
			if ctx.Err() == nil && d.ssh.nodes[id] == n && n.lifetime == ctx {
				abortMismatchLocked()
			}
			d.ssh.Unlock()
			return true
		}
		tick := time.NewTicker(fleetPeriod)
		defer tick.Stop()
		// Interactive setup already collected and verified the first sample.
		wait := link != nil
		for {
			if wait {
				select {
				case <-ctx.Done():
					return
				case opts := <-jobs:
					if abortIfMismatch() {
						return
					}
					if link != nil {
						d.installOverSSH(ctx, n, link, opts)
					} else {
						d.ssh.Lock()
						if ctx.Err() == nil && d.ssh.nodes[id] == n && n.lifetime == ctx && !n.profile.Paused {
							n.panel = PanelInstall{Phase: "error", Message: "SSH 已断开，请重连后再安装"}
						}
						d.ssh.Unlock()
					}
				case <-tick.C:
				}
			}
			wait = true
			if abortIfMismatch() {
				return
			}
			var err error
			var sample AgentSample
			if link == nil {
				link, _, err = openSSH(ctx, p, auth)
			}
			if err == nil {
				sample, err = link.sample(ctx)
			}
			d.ssh.Lock()
			if ctx.Err() != nil || d.ssh.nodes[id] != n || n.lifetime != ctx || n.profile.Paused {
				d.ssh.Unlock()
				return
			}
			if !d.sshMatchesServer(id, p) {
				abortMismatchLocked()
				d.ssh.Unlock()
				return
			}
			if err != nil {
				n.live = nil
				n.issue = err.Error()
				drainInstallJobs(jobs)
				if n.panel.Busy {
					n.panel = PanelInstall{Phase: "error", Message: "SSH 连接中断，请重连后核对面板状态"}
				}
			} else {
				n.live = link
				n.issue = ""
				n.last = sample
			}
			d.ssh.Unlock()
			if err != nil {
				if link != nil {
					link.Close()
					link = nil
				}
				if errors.Is(err, errHostKey) || errors.Is(err, errLogin) || errors.Is(err, errMetrics) {
					return
				}
			}
		}
	}()
}

func (d *Desk) ConnectSSH(req SSHRequest) (uint32, error) {
	p := sshProfile{IP: req.IP, Port: req.Port, User: req.User, Fingerprint: req.Fingerprint}
	if !strings.HasPrefix(p.Fingerprint, "SHA256:") || len(p.Fingerprint) != 50 {
		return 0, errors.New("请先核对 SSH 主机指纹")
	}
	if !validSSHAddress(req.IP, req.Port) || !sshUser.MatchString(req.User) {
		return 0, errors.New("请检查 SSH 地址、用户名和端口")
	}
	rows, err := d.LocalServers()
	if err != nil {
		return 0, err
	}
	var s LocalServer
	addr := netip.MustParseAddr(req.IP).Unmap()
	for _, row := range rows {
		if netip.MustParseAddr(row.IP).Unmap() == addr && (req.ID == 0 || row.ID == req.ID) {
			if s.ID != 0 {
				return 0, errors.New("多个实例使用相同地址，请从对应的服务器卡片接入")
			}
			s = row
			p.IP = row.IP
		}
	}
	if req.ID != 0 && s.ID == 0 {
		return 0, errors.New("服务器地址已改变，请刷新后重试")
	}
	add := s.ID == 0
	if add {
		for _, row := range rows {
			if slices.Contains(row.ExtraIPs, addr.String()) {
				return 0, errors.New("这是已登记的附加 IP，请从对应服务器的主 IP 接入")
			}
		}
		s = LocalServer{Name: strings.TrimSpace(req.Name), Provider: "SSH", IP: req.IP, Currency: "CNY", Cycle: -1}
		for _, item := range rows {
			s.ID = max(s.ID, item.ID)
		}
		s.ID++
		if s.Name == "" {
			s.Name = "SSH " + strconv.FormatUint(uint64(s.ID), 10)
		}
		if err := checkServers(append(rows, s)); err != nil {
			return 0, err
		}
	}
	p.Provider, p.ServiceID = s.Provider, s.ServiceID
	f := &d.ssh
	f.Lock()
	previous := f.nodes[s.ID]
	problem := f.issue
	f.Unlock()
	if problem != "" {
		return 0, errors.New(problem)
	}
	if previous != nil && previous.profile.Fingerprint != "" {
		return 0, errors.New("此服务器已接入 SSH，请先解除旧连接")
	}
	secret := sshSecret{Profile: p, Password: req.Password, PrivateKey: req.PrivateKey}
	auth, err := secret.method()
	if err != nil {
		return 0, err
	}
	link, _, err := openSSH(d.ctx, p, auth)
	if err != nil {
		return 0, err
	}
	keep := false
	defer func() {
		if !keep {
			link.Close()
		}
	}()
	sample, err := link.sample(d.ctx)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	f.Lock()
	defer f.Unlock()
	latest, e := d.LocalServers()
	if e != nil || !reflect.DeepEqual(rows, latest) || f.nodes[s.ID] != previous || d.ctx.Err() != nil {
		return 0, errors.New("清单或连接状态已更改，请刷新后重试")
	}
	if req.Remember {
		p.KeyID = "ssh-" + rand.Text()
		secret.Profile = p
		raw, _ := json.Marshal(secret)
		if err := storeKey(d.home, p.KeyID, string(raw)); err != nil {
			return 0, errors.New("无法安全保存凭据，可取消记住后重试")
		}
	}
	f.nextSession++
	n := &sshMonitor{profile: p, auth: auth, last: sample, session: f.nextSession}
	if f.nodes == nil {
		f.nodes = make(map[uint32]*sshMonitor)
	}
	f.nodes[s.ID] = n
	created := false
	if add {
		err = writeJSON(filepath.Join(d.home, "servers.json"), append(rows, s))
		if err == nil {
			d.invalidateServersCache()
			created = true
		}
	}
	if err == nil {
		err = d.saveSSH()
	}
	if err != nil {
		if previous == nil {
			delete(f.nodes, s.ID)
		} else {
			f.nodes[s.ID] = previous
		}
		if req.Remember {
			_ = deleteKey(d.home, p.KeyID)
		}
		if created {
			if writeJSON(filepath.Join(d.home, "servers.json"), rows) != nil {
				return 0, errors.New("SSH 未接入，请检查本地清单")
			}
			d.invalidateServersCache()
		}
		return 0, errors.New("无法保存 SSH 信息，请检查本机数据目录")
	}
	keep = true
	d.watchSSH(s.ID, n, link)
	if req.Install {
		_ = n.queueInstall(InstallOptions{Tune: req.Tune, PublicSub: req.PublicSub})
	}
	return s.ID, nil
}

// Installation is a one-shot user action. Never store it in a saved SSH
// profile or run it after reconnects, application launches or monitoring resumes.
func (n *sshMonitor) queueInstall(opts InstallOptions) error {
	if n.jobs == nil {
		return errors.New("请先恢复 SSH 连接")
	}
	drainInstallJobs(n.jobs)
	normalized := normalizeInstallOptions(opts)
	select {
	case n.jobs <- normalized:
		n.panel = PanelInstall{Phase: "inspect", Busy: true}
		n.lastInstall = normalized
		return nil
	default:
		return errors.New("正在安装 1S-UI，请等待完成")
	}
}

func (d *Desk) DeploySSHPanel(id uint32, opts InstallOptions) error {
	f := &d.ssh
	f.Lock()
	defer f.Unlock()
	n := f.nodes[id]
	if n == nil || n.live == nil || n.profile.Paused || n.lifetime.Err() != nil {
		return errors.New("请先恢复 SSH 连接")
	}
	if !d.sshMatchesServer(id, n.profile) {
		if n.cancel != nil {
			n.cancel()
		}
		n.live = nil
		n.last = AgentSample{}
		return errors.New("服务器资料已更改，请重新接入 SSH")
	}
	if n.panel.Busy {
		return errors.New("正在安装 1S-UI，请等待完成")
	}
	return n.queueInstall(opts)
}

// Removing an SSH monitor never deletes a server or touches a remote file.
func (d *Desk) SSHControl(action string, id uint32) error {
	if action == "forget" || action == "pause" {
		// Maintain history -> ssh lock order so forget/pause cannot race recordMinute.
		d.history.mu.Lock()
		defer d.history.mu.Unlock()
		key, hadSSH, err := d.sshControlWithKey(action, id)
		if err != nil {
			return err
		}
		if hadSSH && d.history.prior != nil {
			if prev, ok := d.history.prior[key]; ok && prev.ssh {
				delete(d.history.prior, key)
			}
		}
		return nil
	}
	return d.sshControl(action, id)
}

func (d *Desk) sshControl(action string, id uint32) error {
	_, _, err := d.sshControlWithKey(action, id)
	return err
}

func (d *Desk) sshControlWithKey(action string, id uint32) (string, bool, error) {
	f := &d.ssh
	f.Lock()
	defer f.Unlock()
	n := f.nodes[id]
	if n == nil {
		return "", false, nil
	}
	key := n.profile.historyKey(id)
	if n.panel.Busy {
		return "", false, errors.New("正在安装 1S-UI，请等待完成")
	}
	switch action {
	case "install":
		if n.live == nil || n.profile.Paused || n.lifetime.Err() != nil {
			return "", false, errors.New("请先恢复 SSH 连接")
		}
		if !d.sshMatchesServer(id, n.profile) {
			if n.cancel != nil {
				n.cancel()
			}
			n.live = nil
			n.last = AgentSample{}
			return "", false, errors.New("服务器资料已更改，请重新接入 SSH")
		}
		// Legacy callers cannot explicitly confirm publishing a subscription.
		return key, true, n.queueInstall(InstallOptions{Tune: n.lastInstall.Tune})
	case "forget":
		delete(f.nodes, id)
		if err := d.saveSSH(); err != nil {
			f.nodes[id] = n
			return "", false, err
		}
		if n.cancel != nil {
			n.cancel()
		}
		if n.profile.KeyID != "" {
			return key, true, deleteKey(d.home, n.profile.KeyID)
		}
	case "pause", "resume":
		if n.profile.Fingerprint == "" {
			return "", false, errors.New("请先通过 SSH 接入")
		}
		if action == "resume" && !d.sshMatchesServer(id, n.profile) {
			return "", false, errors.New("服务器资料已更改，请重新接入 SSH")
		}
		was := n.profile.Paused
		n.profile.Paused = action == "pause"
		if err := d.saveSSH(); err != nil {
			n.profile.Paused = was
			return "", false, err
		}
		if n.cancel != nil {
			n.cancel()
		}
		f.nextSession++
		n.session = f.nextSession
		n.live = nil
		n.issue = ""
		n.last = AgentSample{}
		if !n.profile.Paused {
			d.watchSSH(id, n, nil)
		}
	default:
		return "", false, errors.New("不支持的 SSH 操作")
	}
	return key, true, nil
}

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/util"
)

// A private, explicitly started metrics receiver. No web panel, command
// routes, registration by public IP or forwarding to the full Agent.
type receiver struct {
	sync.Mutex
	cfg     receiverConfig
	server  *http.Server
	invites map[uint32]invitation
	latest  map[uint32]AgentSample
	problem string
}
type receiverConfig struct {
	Address          string
	Key, Certificate []byte
	Grants           map[uint32]grant
}
type grant struct {
	Provider, ServiceID, IP, Peer string
	Hash                          [sha256.Size]byte
}

func (g grant) matches(s LocalServer) bool {
	return s.Provider == g.Provider && s.ServiceID == g.ServiceID && s.IP == g.IP
}

func (g grant) historyKey(id uint32) string {
	return LocalServer{ID: id, Provider: g.Provider, ServiceID: g.ServiceID, IP: g.IP}.historyKey()
}

type invitation struct {
	grant
	until time.Time
}
type AgentSample struct {
	Seen    int64                `json:"seen"`
	Reading agent.MonitorReading `json:"reading"`
	IPs     []string             `json:"ips,omitempty"` // SSH only. Agent heartbeats contain metrics only.
	System  *agent.MonitorSystem `json:"system,omitempty"`
	source  string
}
type ReceiverState struct {
	Active  bool                   `json:"active"`
	Address string                 `json:"address"`
	Choices []string               `json:"choices"`
	Error   string                 `json:"error"`
	Agents  map[uint32]AgentSample `json:"agents"`
	grants  map[uint32]grant
}

var privateAddressesCache = struct {
	sync.Mutex
	at    time.Time
	addrs []string
}{}

func privateAddresses() []string {
	privateAddressesCache.Lock()
	if !privateAddressesCache.at.IsZero() && time.Since(privateAddressesCache.at) < 15*time.Second {
		out := append([]string(nil), privateAddressesCache.addrs...)
		privateAddressesCache.Unlock()
		return out
	}
	privateAddressesCache.Unlock()

	var out []string
	interfaces, _ := net.Interfaces()
	for _, dev := range interfaces {
		if dev.Flags&net.FlagUp == 0 {
			continue
		}
		if runtime.GOOS == "darwin" && !strings.HasPrefix(dev.Name, "utun") {
			continue
		}
		addrs, _ := dev.Addrs()
		for _, a := range addrs {
			if ip, err := netip.ParsePrefix(a.String()); err == nil && agent.Tailnet.Contains(ip.Addr()) {
				addr := ip.Addr().String()
				if !slices.Contains(out, addr) {
					out = append(out, addr)
				}
			}
		}
	}
	privateAddressesCache.Lock()
	privateAddressesCache.addrs = append([]string(nil), out...)
	privateAddressesCache.at = time.Now()
	privateAddressesCache.Unlock()
	return out
}

func (d *Desk) loadReceiver() {
	r := &d.receiver
	r.Lock()
	defer r.Unlock()
	data, err := os.ReadFile(filepath.Join(d.home, "receiver.json"))
	if os.IsNotExist(err) {
		return
	}
	var cfg receiverConfig
	if err != nil || json.Unmarshal(data, &cfg) != nil || cfg.Address == "" || len(cfg.Key) == 0 || len(cfg.Certificate) == 0 {
		r.problem = "接收设置无法读取，已保留原文件"
		return
	}
	if cfg.Grants == nil {
		cfg.Grants = make(map[uint32]grant)
	}
	r.cfg = cfg // never start listening on application launch
}

func (r *receiver) snapshot() ReceiverState {
	choices := privateAddresses()
	r.Lock()
	defer r.Unlock()
	s := ReceiverState{
		Active:  r.server != nil,
		Address: r.cfg.Address,
		Choices: choices,
		Error:   r.problem,
		Agents:  make(map[uint32]AgentSample, len(r.cfg.Grants)),
		grants:  maps.Clone(r.cfg.Grants),
	}
	for id := range r.cfg.Grants {
		s.Agents[id] = r.latest[id]
	}
	return s
}

func (r *receiver) stop() {
	if r.server != nil {
		_ = r.server.Close()
		r.server = nil
	}
	r.invites = nil
	r.latest = nil
}

func (r *receiver) checkNetwork() {
	r.Lock()
	defer r.Unlock()
	if r.server != nil && !slices.Contains(privateAddresses(), r.cfg.Address) {
		r.stop()
		r.problem = "接收地址已断开，请检查私网后重新开启"
	}
}

func (d *Desk) saveReceiver(cfg receiverConfig) error {
	if writeJSON(filepath.Join(d.home, "receiver.json"), cfg) != nil {
		return errors.New("无法保存接收设置")
	}
	d.receiver.cfg = cfg
	return nil
}

// Caller holds receiver.Lock. Never bind to an unspecified or LAN address.
func (d *Desk) startReceiver(addr string) error {
	r := &d.receiver
	if r.server != nil || !slices.Contains(privateAddresses(), addr) || d.ctx.Err() != nil {
		return errors.New("请先检查私网接收地址和接收状态")
	}
	cfg := r.cfg
	if cfg.Address == "" && r.problem != "" {
		return errors.New(r.problem)
	}
	if cfg.Address != addr && len(cfg.Grants) > 0 {
		return errors.New("更换私网地址前请先撤销旧授权")
	}
	now := time.Now()
	if cfg.Address != addr || len(cfg.Grants) == 0 {
		key, cert, err := util.GenerateSelfSignedTLS(addr, now, now.AddDate(1, 0, 0))
		if err != nil {
			return errors.New("无法创建接收证书")
		}
		cfg = receiverConfig{Address: addr, Key: key, Certificate: cert, Grants: map[uint32]grant{}}
	}
	cert, err := tls.X509KeyPair(cfg.Certificate, cfg.Key)
	if err != nil || cert.Leaf == nil || cert.Leaf.VerifyHostname(addr) != nil || now.After(cert.Leaf.NotAfter) {
		return errors.New("接收证书无效或过期，请先撤销授权，再重新配对")
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(addr, "18443"))
	if err != nil {
		return errors.New("无法监听私网地址，请检查 TCP 18443 是否已占用")
	}
	if err := d.saveReceiver(cfg); err != nil {
		ln.Close()
		return err
	}
	srv := &http.Server{ReadTimeout: 8 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 35 * time.Second,
		MaxHeaderBytes: 4096, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { d.receive(srv, w, req) })
	r.server = srv
	r.problem = ""
	r.invites = make(map[uint32]invitation)
	r.latest = make(map[uint32]AgentSample)
	go func() {
		err := srv.ServeTLS(ln, "", "")
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			r.Lock()
			defer r.Unlock()
			if r.server == srv {
				r.stop()
				r.problem = "私网接收已中断，请重新开启"
			}
		}
	}()
	return nil
}

func (d *Desk) revokeAgent(id uint32) error {
	r := &d.receiver
	if _, ok := r.cfg.Grants[id]; ok {
		next := r.cfg
		next.Grants = maps.Clone(next.Grants)
		delete(next.Grants, id)
		if err := d.saveReceiver(next); err != nil {
			return err
		}
	}
	delete(r.invites, id)
	delete(r.latest, id)
	return nil
}

func newCredential(id uint32) string {
	return strconv.FormatUint(uint64(id), 10) + "." + rand.Text() + rand.Text()
}

func (d *Desk) AgentControl(action string, id uint32, address string) (string, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return "", errors.New("当前系统暂不支持私网 Agent 接收")
	}
	if action == "stop" || action == "revoke" {
		// Maintain history -> receiver lock order so stop/revoke cannot race recordMinute.
		d.history.mu.Lock()
		defer d.history.mu.Unlock()
	}
	r := &d.receiver
	r.Lock()
	defer r.Unlock()
	switch action {
	case "start":
		return "", d.startReceiver(address)
	case "stop":
		r.stop()
		if d.history.prior != nil {
			for key, prev := range d.history.prior {
				if !prev.ssh {
					delete(d.history.prior, key)
				}
			}
		}
		return "", nil
	case "revoke":
		prevGrant, hadGrant := r.cfg.Grants[id]
		if err := d.revokeAgent(id); err != nil {
			return "", err
		}
		if hadGrant && d.history.prior != nil {
			key := prevGrant.historyKey(id)
			if prev, ok := d.history.prior[key]; ok && !prev.ssh {
				delete(d.history.prior, key)
			}
		}
		return "", nil
	case "pair":
		peer, err := netip.ParseAddr(address)
		if err != nil || !agent.Tailnet.Contains(peer) || peer.String() == r.cfg.Address {
			return "", errors.New("请填写这台服务器的独立私网地址")
		}
		return d.invite(id, peer.String(), net.JoinHostPort(r.cfg.Address, "18443"))
	default:
		return "", errors.New("不支持的接收操作")
	}
}

func (d *Desk) invite(id uint32, peer, endpoint string) (string, error) {
	r := &d.receiver
	if r.server == nil {
		return "", errors.New("请先开启私网接收")
	}
	for key, g := range r.cfg.Grants {
		if key == id || g.Peer == peer {
			return "", errors.New("实例或私网地址已配对，请先撤销旧授权")
		}
	}
	for key, i := range r.invites {
		if key != id && i.Peer == peer && i.until.After(time.Now()) {
			return "", errors.New("该地址已有其他实例的有效配对码")
		}
	}
	servers, err := d.LocalServers()
	if err != nil {
		return "", err
	}
	for _, s := range servers {
		if s.ID == id {
			code := newCredential(id)
			g := grant{s.Provider, s.ServiceID, s.IP, peer, sha256.Sum256([]byte(code))}
			r.invites[id] = invitation{g, time.Now().Add(15 * time.Minute)}
			b, _ := json.Marshal(agent.MonitorProfile{Address: endpoint, Certificate: r.cfg.Certificate, Token: code})
			return agent.MonitorInvite + base64.RawURLEncoding.EncodeToString(b), nil
		}
	}
	return "", errors.New("找不到这台服务器")
}

func (d *Desk) receive(srv *http.Server, w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	peer, err := netip.ParseAddrPort(req.RemoteAddr)
	if err != nil || req.TLS == nil || req.Method != "POST" || (!agent.Tailnet.Contains(peer.Addr()) && !peer.Addr().IsLoopback()) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var pair struct {
		Code string `json:"code"`
	}
	var reading agent.MonitorPacket
	decode := func(out any, limit int64) bool {
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, limit))
		dec.DisallowUnknownFields()
		return dec.Decode(out) == nil && dec.Decode(new(any)) == io.EOF
	}
	var secret string
	switch req.URL.Path {
	case "/agent/v1/pair":
		if !decode(&pair, 4096) {
			w.WriteHeader(400)
			return
		}
		secret = pair.Code
	case "/agent/v1/heartbeat":
		if !decode(&reading, 64<<10) || len(reading.IPs) > maxExtraIPs || !validSystem(reading.System) || reading.CPU < 0 || reading.CPU > 100 || reading.Cores <= 0 ||
			reading.Memory.Total == 0 || reading.Memory.Used > reading.Memory.Total || reading.Disk.Used > reading.Disk.Total {
			w.WriteHeader(400)
			return
		}
		var ok bool
		secret, ok = strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		if !ok {
			w.WriteHeader(401)
			return
		}
	default:
		w.WriteHeader(404)
		return
	}
	rawID, _, _ := strings.Cut(secret, ".")
	key, err := strconv.ParseUint(rawID, 10, 32)
	if err != nil || key == 0 || len(secret) < 32 || len(secret) > 128 {
		w.WriteHeader(401)
		return
	}
	id := uint32(key)
	r := &d.receiver
	r.Lock()
	defer r.Unlock()
	g := r.cfg.Grants[id]
	if pair.Code != "" {
		i := r.invites[id]
		if !time.Now().Before(i.until) {
			w.WriteHeader(401)
			return
		}
		g = i.grant
	}
	if r.server != srv || g.Peer != peer.Addr().String() || g.Hash != sha256.Sum256([]byte(secret)) {
		w.WriteHeader(401)
		return
	}
	rows, err := d.LocalServers()
	if err != nil {
		w.WriteHeader(403)
		return
	}
	if !slices.ContainsFunc(rows, func(s LocalServer) bool {
		return s.ID == id && g.matches(s)
	}) {
		if pair.Code == "" {
			delete(r.latest, id)
		}
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if pair.Code != "" {
		token := newCredential(id)
		g.Hash = sha256.Sum256([]byte(token))
		next := r.cfg
		next.Grants = maps.Clone(next.Grants)
		if next.Grants == nil {
			next.Grants = make(map[uint32]grant)
		}
		next.Grants[id] = g
		if d.saveReceiver(next) != nil {
			w.WriteHeader(500)
			return
		}
		delete(r.invites, id)
		_ = json.NewEncoder(w).Encode(map[string]any{"obj": map[string]string{"token": token}})
		return
	}
	r.latest[id] = AgentSample{Seen: time.Now().Unix(), Reading: reading.MonitorReading, System: reading.System, IPs: agent.PublicMonitorIPs(reading.IPs)}
	_, _ = io.WriteString(w, `{"success":true}`)
}

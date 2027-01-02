package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/proxyprobe"
	"github.com/Hhz0823/1s-ui/service"
)

type Panel struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	Remember      bool   `json:"remember"`
	HTTPConfirmed bool   `json:"http_confirmed,omitempty"`
	key           string
}

type panels struct {
	sync.Mutex
	list []Panel
	path string
}

var remoteClient = &http.Client{
	Timeout:       12 * time.Second,
	Transport:     &http.Transport{TLSHandshakeTimeout: 7 * time.Second, MaxIdleConns: 6, IdleConnTimeout: time.Minute},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

func panelAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请填写主控地址")
	}
	if !strings.Contains(raw, "://") {
		if isLoopbackOrigin("http://" + raw) {
			raw = "http://" + raw
		} else {
			raw = "https://" + raw
		}
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || (strings.Count(u.Host, ":") > 1 && !strings.HasPrefix(u.Host, "[")) || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(raw, " \\#\r\n") {
		return "", errors.New("请填写主控地址，不要填写密码、查询参数或登录链接")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("主控地址仅支持 HTTP 或 HTTPS 协议")
	}
	cleanPath := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/settings", "/login", "/app"} {
		cleanPath = strings.TrimSuffix(cleanPath, suffix)
	}
	u.Path = cleanPath + "/"
	u.RawPath = ""
	return u.String(), nil
}

func (p Panel) request(ctx context.Context, route string, dst any) error {
	return p.monitorRequest(ctx, route, nil, "", dst)
}

// The renderer supplies typed arguments only. Routes, methods and credentials
// are selected here, and no grant is stored in the panel record or keychain.
func (p Panel) monitorRequest(ctx context.Context, route string, body any, grant string, dst any) error {
	base, err := panelAddress(p.URL)
	if err != nil {
		return err
	}
	// Older saved HTTP bindings lack consent. Do not replay their key on startup.
	if strings.HasPrefix(base, "http://") && !isLoopbackOrigin(base) {
		if !p.HTTPConfirmed {
			return errors.New("请改用 HTTPS，或重新绑定并确认远程 HTTP 的明文风险")
		}
		if grant != "" {
			return errors.New("调优授权码只能通过 HTTPS 或本机 SSH 隧道发送")
		}
	}
	var payloadBytes []byte
	method := http.MethodGet
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil || len(b) > 16384 {
			return errors.New("请求格式不正确")
		}
		method = http.MethodPost
		payloadBytes = b
	}
	doRequest := func(endpoint string) (*http.Response, error) {
		var payload io.Reader
		if payloadBytes != nil {
			payload = bytes.NewReader(payloadBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
		if err != nil {
			return nil, errors.New("监控地址无效")
		}
		if grant != "" {
			req.Header.Set("X-Desktop-Tuning", grant)
		}
		if payloadBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("X-Monitor-Key", p.key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "1S-UI Desktop")
		return remoteClient.Do(req)
	}
	res, err := doRequest(base + "apiv2/monitor/" + route)
	if err == nil && res.StatusCode == http.StatusNotFound && !strings.HasSuffix(base, "/app/") {
		// Some reverse proxies only forward the /app/ prefix instead of root /apiv2/.
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		res.Body.Close()
		res, err = doRequest(base + "app/apiv2/monitor/" + route)
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("连接主控超时")
		}
		var unknownAuth x509.UnknownAuthorityError
		var hostErr x509.HostnameError
		if errors.As(err, &unknownAuth) || errors.As(err, &hostErr) {
			return errors.New("HTTPS 证书不受信任，请核对主控地址并配置有效证书")
		}
		return errors.New("无法连接主控，请检查网络、地址和端口")
	}
	defer res.Body.Close()
	if res.StatusCode == 403 && body != nil {
		if route == "tuning" {
			return errors.New("调优授权无效或已过期，请在主控的设置中重新授权这台服务器")
		}
		if strings.HasPrefix(route, "proxies/") {
			return errors.New("主控未允许代理复测，请检查监控密钥权限")
		}
		return errors.New("主控未允许桌面测速，请检查监控密钥权限")
	}
	if body != nil && res.StatusCode == 404 {
		return errors.New("主控版本暂不支持此功能，请升级服务端")
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return errors.New("监控密钥已失效或权限不足，请重新绑定")
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		if loc := strings.TrimSpace(res.Header.Get("Location")); loc != "" {
			return fmt.Errorf("主控返回了重定向，请改填实际地址：%s", loc)
		}
		return errors.New("主控返回了重定向，请改填最终面板地址")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("主控响应 HTTP %d，请检查面板路径", res.StatusCode)
	}
	var result struct {
		Success bool            `json:"success"`
		Obj     json.RawMessage `json:"obj"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20+1))
	if err != nil || len(data) > 16<<20 || json.Unmarshal(data, &result) != nil {
		return errors.New("主控未返回有效监控数据")
	}
	if !result.Success && body != nil {
		if route == "tuning" {
			return errors.New("调优未完成，请刷新核对参数、权限与受管连接")
		}
		if strings.HasPrefix(route, "proxies/") {
			return errors.New("无法复测此代理，请刷新监测列表后重试")
		}
		return errors.New("测速会话创建失败，请检查目标版本和测速端口")
	}
	if !result.Success || json.Unmarshal(result.Obj, dst) != nil {
		return errors.New("主控未返回有效监控数据")
	}
	return nil
}
func (p Panel) overview(ctx context.Context) (*service.MonitorOverview, error) {
	var overview service.MonitorOverview
	if err := p.request(ctx, "servers", &overview); err != nil {
		return nil, err
	}
	if len(overview.Servers) == 0 || overview.ServerTime <= 0 {
		return nil, errors.New("主控缺少服务器数据")
	}
	return &overview, nil
}

func (p *panels) load(dir string) error {
	p.path = filepath.Join(dir, "panels.json")
	b, err := os.ReadFile(p.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || json.Unmarshal(b, &p.list) != nil {
		return errors.New("主控列表读取失败")
	}
	for _, row := range p.list {
		if len(row.ID) != 32 || !row.Remember {
			return errors.New("主控记录损坏")
		}
		if _, err := hex.DecodeString(row.ID); err != nil {
			return err
		}
		if _, err := panelAddress(row.URL); err != nil {
			return err
		}
	}
	return nil
}
func (p *panels) persist(next []Panel) error {
	saved := []Panel{}
	for _, v := range next {
		if v.Remember {
			saved = append(saved, v)
		}
	}
	if err := writeJSON(p.path, saved); err != nil {
		return err
	}
	p.list = next
	return nil
}
func (d *Desk) Panels() []Panel {
	d.panels.Lock()
	defer d.panels.Unlock()
	return append([]Panel{}, d.panels.list...)
}
func (d *Desk) Connect(name, address, key string, remember, confirmHTTP bool) (Panel, error) {
	base, err := panelAddress(address)
	if err != nil {
		return Panel{}, err
	}
	key = strings.TrimSpace(key)
	if len(key) < 16 || len(key) > 256 || strings.ContainsAny(key, " \t\r\n") {
		return Panel{}, errors.New("请使用设置中生成的监控密钥")
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 64 {
		return Panel{}, errors.New("名称过长")
	}
	if name == "" {
		u, _ := url.Parse(base)
		name = u.Host
	}
	p := Panel{Name: name, URL: base, Remember: remember, key: key, HTTPConfirmed: confirmHTTP && strings.HasPrefix(base, "http://") && !isLoopbackOrigin(base)}
	if _, err = p.overview(d.ctx); err != nil {
		return Panel{}, err
	}
	d.panels.Lock()
	defer d.panels.Unlock()
	next := append([]Panel{}, d.panels.list...)
	pos := len(next)
	for i, row := range next {
		if row.URL == base {
			pos = i
			p.ID = row.ID
			break
		}
	}
	if pos == len(next) {
		if len(next) >= 32 {
			return Panel{}, errors.New("最多绑定 32 个主控")
		}
		var id [16]byte
		if _, err = rand.Read(id[:]); err != nil {
			return Panel{}, err
		}
		p.ID = hex.EncodeToString(id[:])
		next = append(next, Panel{})
	}
	prev := next[pos]
	if remember {
		if err = storeKey(d.home, p.ID, p.URL+"\n"+key); err != nil {
			return Panel{}, err
		}
	} else if prev.Remember {
		if err = deleteKey(d.home, p.ID); err != nil {
			return Panel{}, err
		}
	}
	next[pos] = p
	if err = d.panels.persist(next); err != nil {
		if remember && !prev.Remember {
			_ = deleteKey(d.home, p.ID)
		}
		return Panel{}, err
	}
	return p, nil
}
func (d *Desk) Forget(id string) error {
	d.panels.Lock()
	defer d.panels.Unlock()
	for i, v := range d.panels.list {
		if v.ID != id {
			continue
		}
		if v.Remember {
			if err := deleteKey(d.home, id); err != nil {
				return err
			}
		}
		return d.panels.persist(append(append([]Panel{}, d.panels.list[:i]...), d.panels.list[i+1:]...))
	}
	return errors.New("主控不存在")
}
func (d *Desk) panel(id string) (Panel, error) {
	d.panels.Lock()
	defer d.panels.Unlock()
	for i, p := range d.panels.list {
		if p.ID != id {
			continue
		}
		if p.key == "" && p.Remember {
			k, err := readKey(d.home, p.ID)
			if err != nil || k == "" {
				return Panel{}, errors.New("无法读取系统保存的密钥，请重新绑定")
			}
			base, key, ok := strings.Cut(k, "\n")
			if !ok || base != p.URL {
				return Panel{}, errors.New("主控地址与保存的密钥不匹配，请重新绑定")
			}
			p.key = key
			d.panels.list[i] = p
		}
		return p, nil
	}
	return Panel{}, errors.New("请先绑定主控")
}
func (d *Desk) Overview(id string) (*service.MonitorOverview, error) {
	if id == "" {
		return (&service.MonitorService{}).Overview()
	}
	p, err := d.panel(id)
	if err != nil {
		return nil, err
	}
	return p.overview(d.ctx)
}
func (d *Desk) Timeline(id string) (service.AgentTimeline, error) {
	var result service.AgentTimeline
	p, err := d.panel(id)
	if err == nil {
		err = p.request(d.ctx, "timeline", &result)
	}
	return result, err
}

// Requests are always scoped to a previously bound panel. Local inventory
// identifiers are never interpreted as server IDs on that panel.
func (d *Desk) PanelServer(id string, node uint32) (service.MonitorNode, error) {
	var result service.MonitorNode
	p, err := d.panel(id)
	if err == nil {
		err = p.request(d.ctx, fmt.Sprintf("servers/%d", node), &result)
	}
	result.Commands = nil
	return result, err
}
func (d *Desk) PanelMetrics(id string, node uint32, seconds int64) ([]service.AgentMetricPoint, error) {
	if node == 0 || !validHistoryRange(seconds) {
		return nil, errors.New("无效的服务器或监控时间范围")
	}
	var points []service.AgentMetricPoint
	p, err := d.panel(id)
	if err == nil {
		err = p.request(d.ctx, fmt.Sprintf("servers/%d/metrics?range=%d", node, seconds), &points)
	}
	return points, err
}
func (d *Desk) PanelPorts(id string, node uint32) (service.PortTrafficResponse, error) {
	var status service.PortTrafficResponse
	p, err := d.panel(id)
	if err == nil {
		err = p.request(d.ctx, fmt.Sprintf("servers/%d/nodes", node), &status)
	}
	return status, err
}
func (d *Desk) Checks(id string) ([]service.ProxyMonitorView, error) {
	if id == "" {
		return []service.ProxyMonitorView{}, nil
	}
	p, err := d.panel(id)
	if err != nil {
		return nil, err
	}
	var result []service.ProxyMonitorView
	if err = p.request(d.ctx, "proxies", &result); err != nil {
		return nil, err
	}
	return result, nil
}

// The desktop can read saved checks and explicitly recheck one by ID.
// Management permissions are enforced by the controller for every POST.
func (d *Desk) CheckDetail(id string, monitor uint32, seconds uint32) (service.ProxyMonitorDetail, error) {
	var result service.ProxyMonitorDetail
	if monitor == 0 || seconds == 0 || seconds > 3*86400 {
		return result, errors.New("请选择有效的检测项和时间范围")
	}
	p, err := d.panel(id)
	if err == nil {
		err = p.request(d.ctx, fmt.Sprintf("proxies/%d?range=%d", monitor, seconds), &result)
	}
	return result, err
}
func (d *Desk) Recheck(id string, monitor uint32) (proxyprobe.Result, error) {
	var result proxyprobe.Result
	if monitor == 0 {
		return result, errors.New("请选择有效的检测项")
	}
	p, err := d.panel(id)
	if err == nil {
		err = p.monitorRequest(d.ctx, fmt.Sprintf("proxies/%d/check", monitor), struct{}{}, "", &result)
	}
	return result, err
}

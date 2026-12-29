package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Remember bool   `json:"remember"`
	key      string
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
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(raw, " \\#\r\n") {
		return "", errors.New("请填写主控地址，不要填写密码、查询参数或登录链接")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		return "", errors.New("远程主控需要 HTTPS，本机回环允许 HTTP")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/app") + "/"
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
	method := http.MethodGet
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil || len(b) > 16384 {
			return errors.New("请求格式不正确")
		}
		method = http.MethodPost
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+"apiv2/monitor/"+route, payload)
	if err != nil {
		return errors.New("监控地址无效")
	}
	if grant != "" {
		req.Header.Set("X-Desktop-Tuning", grant)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Monitor-Key", p.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "1S-UI Desktop")
	res, err := remoteClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("连接主控超时")
		}
		return errors.New("无法连接主控，请检查网络、地址和证书")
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
		return errors.New("主控返回了重定向，请改填最终 HTTPS 地址")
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
func (d *Desk) Connect(name, address, key string, remember bool) (Panel, error) {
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
	p := Panel{Name: name, URL: base, Remember: remember, key: key}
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

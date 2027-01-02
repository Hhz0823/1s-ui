package main

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// One browser session to the panel only. Never expose an SSH dialer or a
// user-supplied forwarding destination to the renderer.
func (d *Desk) OpenSSHPanel(id uint32) (string, error) {
	f := &d.ssh
	f.Lock()
	n := f.nodes[id]
	if n == nil || n.live == nil || n.panel.Busy || n.profile.Paused {
		f.Unlock()
		return "", errors.New("请先连接 SSH，并等待面板安装完成")
	}
	if !d.sshMatchesServer(id, n.profile) {
		if n.cancel != nil {
			n.cancel()
		}
		n.live = nil
		n.last = AgentSample{}
		f.Unlock()
		return "", errors.New("服务器资料已更改，请重新接入 SSH")
	}
	ctx, client := n.lifetime, n.live.Client
	f.Unlock()
	return panelTunnel(ctx, client)
}

func panelTunnel(parent context.Context, client *ssh.Client) (string, error) {
	const addr = "127.0.0.1:2095"
	target, _ := url.Parse("http://" + addr)
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return client.DialContext(ctx, "tcp", addr)
		},
		IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 20 * time.Second,
	}
	defer tr.CloseIdleConnections()
	check, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(check, http.MethodGet, target.String()+"/.well-known/1s-ui/config.js", nil)
	res, err := tr.RoundTrip(req)
	if err != nil {
		return "", errors.New("无法通过 SSH 打开 2095 端口，请核对面板状态与 SSH 转发权限")
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 4096))
	res.Body.Close()
	if e != nil || res.StatusCode != 200 || !strings.Contains(string(body), "window.__SUI_CONFIG__") {
		return "", errors.New("没有检测到默认面板入口，已安装的自定义面板请用原地址访问")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", errors.New("无法创建本机面板入口")
	}
	host := listener.Addr().String()
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = tr
	// Cookies are not port-scoped. Keep the server session inside this
	// tunnel so multiple panels and other localhost apps stay isolated.
	jar, _ := cookiejar.New(nil)
	proxy.ModifyResponse = func(res *http.Response) error {
		jar.SetCookies(res.Request.URL, res.Cookies())
		res.Header.Del("Set-Cookie")
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { http.Error(w, "SSH tunnel unavailable", 502) }
	// Require a random local session cookie as well as a loopback Host header.
	// The bootstrap URL is opened only by the local browser on user request.
	secret := rand.Text()
	route := "/.1s-open/" + rand.Text()
	cookie := "1s_panel_" + strings.Split(host, ":")[1]
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.IsAbs() || r.Method == http.MethodConnect ||
			(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == route && r.Method == http.MethodGet {
			w.Header().Set("Cache-Control", "no-store")
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
			http.Redirect(w, r, "/app/", http.StatusSeeOther)
			return
		}
		token, err := r.Cookie(cookie)
		if err != nil || token.Value != secret {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		r.Header.Del("Cookie")
		upstream := *target
		upstream.Path = r.URL.Path
		for _, c := range jar.Cookies(&upstream) {
			r.AddCookie(c)
		}
		proxy.ServeHTTP(w, r)
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: time.Minute}
	ctx, closeTunnel := context.WithTimeout(parent, 30*time.Minute)
	go func() { <-ctx.Done(); server.Close(); tr.CloseIdleConnections() }()
	go func() { defer closeTunnel(); _ = server.Serve(listener) }()
	return "http://" + host + route, nil
}

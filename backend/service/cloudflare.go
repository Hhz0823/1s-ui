package service

import (
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
)

// CFOrigin describes the public side of a dedicated TLS virtual host. TLS
// terminates at a local reverse proxy or cloudflared, never at this listener.
type CFOrigin struct {
	Domain    string `json:"domain"`
	Port      int    `json:"port"`
	Transport string `json:"transport"`
	Path      string `json:"path"`
	Proxy     string `json:"proxy"`
}

type CFEntry struct {
	CFOrigin
	Kind       string `json:"kind"`
	ID         uint   `json:"id,omitempty"`
	Tag        string `json:"tag,omitempty"`
	ListenPort int    `json:"listen_port"`
	TLS        bool   `json:"tls,omitempty"`
	Loopback   bool   `json:"loopback"`
	Usable     bool   `json:"usable"`
	IPv6       bool   `json:"ipv6,omitempty"`
}

var cfWSPath = regexp.MustCompile(`^/[a-zA-Z0-9._~/-]{1,126}$`)
var cfService = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.]{0,62}$`)

func (o *CFOrigin) normalize(protocol string, port int) error {
	if !slices.Contains([]string{"vless", "vmess", "trojan"}, protocol) || port < 1024 || port > 65535 || o.Port == port {
		return errors.New("Cloudflare requires VLESS, VMess or Trojan with a separate local port (1024–65535)")
	}
	domain, err := normalizeCDNDomain(o.Domain)
	if err != nil {
		return err
	}
	o.Domain = domain
	if !slices.Contains([]string{"nginx", "caddy", "tunnel"}, o.Proxy) || !slices.Contains(cloudflareHTTPSPorts, o.Port) {
		return errors.New("invalid Cloudflare HTTPS port or proxy")
	}
	if o.Proxy == "tunnel" && (o.Transport != "ws" || o.Port != 443) {
		return errors.New("public Cloudflare Tunnel requires WebSocket on 443")
	}
	switch o.Transport {
	case "grpc":
		if o.Port != 443 || !cfService.MatchString(o.Path) {
			return errors.New("gRPC requires port 443 and a valid service name")
		}
	case "ws":
		if !cfWSPath.MatchString(o.Path) || strings.Contains(o.Path, "//") || strings.Contains(o.Path, "..") || strings.Contains(o.Path, "/./") || strings.HasPrefix(o.Path, "/cdn-cgi/") || strings.HasPrefix(o.Path, "/.well-known/") {
			return errors.New("invalid or reserved WebSocket path")
		}
	default:
		return errors.New("Cloudflare supports WebSocket or gRPC for this entry")
	}
	return nil
}

func (o *CFOrigin) address() map[string]any {
	alpn := "http/1.1"
	if o.Transport == "grpc" {
		alpn = "h2"
	}
	return map[string]any{"server": o.Domain, "server_port": o.Port, "remark": "", "cf_proxy": o.Proxy,
		"tls": map[string]any{"enabled": true, "server_name": o.Domain, "alpn": []string{alpn}}}
}

func (o *CFOrigin) configure(in map[string]any) {
	in["listen"] = "127.0.0.1"
	in["addrs"] = []any{o.address()}
	transport := map[string]any{"type": o.Transport}
	if o.Transport == "ws" {
		transport["path"] = o.Path
		if in["core_type"] == model.CoreTypeXray {
			transport["host"] = o.Domain
		}
	} else {
		transport["service_name"] = o.Path
	}
	in["transport"] = transport
}

// Metadata lives on the published address, outside both native core configs.
func cloudflareEntry(in *model.Inbound) (*CFEntry, error) {
	if !strings.Contains(string(in.Addrs), `"cf_proxy"`) {
		return nil, nil
	}
	type address struct {
		Server string
		Port   int     `json:"server_port"`
		Proxy  *string `json:"cf_proxy"`
	}
	var addresses []address
	if err := json.Unmarshal(in.Addrs, &addresses); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(addresses, func(a address) bool { return a.Proxy != nil }) {
		return nil, nil
	}
	if len(addresses) != 1 || in.TlsId != 0 {
		return nil, errors.New("Cloudflare requires one public address and local TLS termination at the proxy")
	}
	host, port := inboundListenPort(in.Options)
	if host != "127.0.0.1" {
		return nil, errors.New("Cloudflare origin must listen on 127.0.0.1")
	}
	attrs := mapFromRaw(in.Options)
	tr, _ := attrs["transport"].(map[string]any)
	kind, _ := tr["type"].(string)
	path, _ := tr["path"].(string)
	if kind == "grpc" {
		path, _ = tr["service_name"].(string)
	}
	a := addresses[0]
	o := CFOrigin{Domain: a.Server, Port: a.Port, Transport: kind, Path: path, Proxy: *a.Proxy}
	if err := o.normalize(in.Type, port); err != nil {
		return nil, err
	}
	if name, _ := tr["host"].(string); name != "" && !strings.EqualFold(name, o.Domain) {
		return nil, errors.New("WebSocket Host must match the public hostname")
	}
	if attrs["cdn"] != nil || attrs["decryption"] != nil && attrs["decryption"] != "" && attrs["decryption"] != "none" {
		return nil, errors.New("incompatible Cloudflare transport settings")
	}
	return &CFEntry{CFOrigin: o, Kind: "node", ID: in.Id, Tag: in.Tag, ListenPort: port, Loopback: true, Usable: true}, nil
}

func verifyCFOrigin(tx *gorm.DB, in *model.Inbound) error {
	entry, err := cloudflareEntry(in)
	if entry == nil || err != nil {
		return err
	}
	var count int64
	if err = tx.Model(&model.Inbound{}).Where("id != ? AND json_valid(addrs) AND json_extract(addrs, '$[0].cf_proxy') IS NOT NULL AND lower(json_extract(addrs, '$[0].server')) = ? AND json_extract(addrs, '$[0].server_port') = ?", in.Id, entry.Domain, entry.Port).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return errors.New("Cloudflare hostname and port are already assigned to another origin")
	}
	in.Addrs, err = json.Marshal([]any{entry.address()})
	return err
}

// Do not offer the split deployment API port as a public panel entry.
func CloudflareEntries() ([]CFEntry, error) {
	s := SettingService{}
	panel, err := reverseProxyPanelSettings()
	if err != nil {
		return nil, err
	}
	if config.GetFrontendDir() != "" {
		addr, err := s.PanelListenAddress()
		if err != nil {
			return nil, err
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		panel.PanelListen = host
		panel.PanelPort, _ = strconv.Atoi(port)
	}
	web := func(kind, host, domain, path string, port int, tls bool) CFEntry {
		ip := net.ParseIP(strings.Trim(host, "[]"))
		local := host == "localhost" || ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback)
		return CFEntry{Kind: kind, CFOrigin: CFOrigin{Domain: domain, Port: 443, Path: path}, ListenPort: port, Loopback: local,
			Usable: port > 0 && (local || host == "" || ip.IsUnspecified()), IPv6: ip != nil && ip.To4() == nil, TLS: tls}
	}
	entries := []CFEntry{web("panel", panel.PanelListen, panel.Domain, panel.PanelPath, panel.PanelPort, false)}
	sub := GetSubServerStatus()
	if sub.Running && SignedSubBase() == "" {
		path, err := s.GetSubPath()
		if err != nil {
			return nil, err
		}
		domain, err := s.GetSubDomain()
		if err != nil {
			return nil, err
		}
		entries = append(entries, web("subscription", sub.Listen, domain, path, sub.Port, sub.TLS))
	}
	var rows []model.Inbound
	if err := database.GetDB().Select("id", "tag", "type", "tls_id", "addrs", "options").Where("addrs LIKE ?", `%"cf_proxy"%`).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if entry, err := cloudflareEntry(&rows[i]); err == nil && entry != nil {
			entries = append(entries, *entry)
		}
	}
	return entries, nil
}

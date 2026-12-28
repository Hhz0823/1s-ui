// Package tsubasa implements configuration interchange with the standalone
// tsubasa-tun server and Yamabiko. No third-party tunnel code is linked.
package tsubasa

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Scheme = "tsubasa"

type Node struct {
	Name     string
	Host     string
	Port     uint16
	Password string
	Address  string
	Obfs     bool
	FEC      bool
	HARQ     bool
}

func validText(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Hosts become part of both a URI authority and a host:port in TOML.
func ValidHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

func Parse(raw string) (Node, error) {
	bad := errors.New("无效的 Tsubasa 链接，请检查密码、服务器地址和端口")
	if !validText(raw, 4096) {
		return Node{}, bad
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != Scheme || u.Opaque != "" || u.User == nil || (u.Path != "" && u.Path != "/") || !ValidHost(u.Hostname()) {
		return Node{}, bad
	}
	port, e := strconv.ParseUint(u.Port(), 10, 16)
	if e != nil || port == 0 {
		return Node{}, bad
	}
	password := u.User.Username()
	if part, ok := u.User.Password(); ok {
		password += ":" + part
	}
	if !validText(password, 512) || strings.TrimSpace(password) == "" || !validText(u.Fragment, 128) {
		return Node{}, bad
	}
	n := Node{Name: strings.TrimSpace(u.Fragment), Host: u.Hostname(), Port: uint16(port), Password: password, FEC: true, HARQ: true}
	if n.Name == "" {
		n.Name = u.Host
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return Node{}, bad
	}
	for k, values := range q {
		if len(values) != 1 {
			return Node{}, bad
		}
		v := values[0]
		switch k {
		case "obfs":
			if v != "" && v != "none" && v != "tls" {
				return Node{}, errors.New("Tsubasa 混淆参数无效")
			}
			n.Obfs = v == "tls"
		case "transport":
			if v != "" && v != "udp" {
				return Node{}, errors.New("本机 Tsubasa 代理仅支持 UDP 传输")
			}
		case "ip":
			addr, err := netip.ParsePrefix(v)
			if err != nil || !addr.Addr().Is4() || addr.Bits() < 1 || addr.Addr().IsMulticast() || addr.Addr().IsUnspecified() {
				return Node{}, errors.New("Tsubasa 需要有效的 IPv4 隧道地址")
			}
			if addr.Bits() <= 30 && addr.Masked().Addr() == addr.Addr() {
				// Upstream multi-device links carry the network, not an assigned address.
				// Pick a host once when importing and store the concrete URI.
				raw := addr.Addr().As4()
				offset := 2 + rand.Uint32N((uint32(1)<<(32-addr.Bits()))-3)
				binary.BigEndian.PutUint32(raw[:], binary.BigEndian.Uint32(raw[:])+offset)
				addr = netip.PrefixFrom(netip.AddrFrom4(raw), addr.Bits())
			}
			if broadcast(addr) {
				return Node{}, errors.New("隧道地址不能使用广播地址")
			}
			n.Address = addr.String()
		case "fec", "harq":
			if v != "0" && v != "1" {
				return Node{}, bad
			}
			if k == "fec" {
				n.FEC = v == "1"
			} else {
				n.HARQ = v == "1"
			}
		default:
			return Node{}, errors.New("该 Tsubasa 链接包含代理模式不支持的参数，请使用独立客户端")
		}
	}
	return n, nil
}

func broadcast(p netip.Prefix) bool {
	if !p.Addr().Is4() || p.Bits() > 30 {
		return false
	}
	next := p.Addr().Next()
	return !next.IsValid() || !p.Contains(next)
}

func (n Node) URI() string {
	u := url.URL{Scheme: Scheme, User: url.User(n.Password), Host: net.JoinHostPort(n.Host, strconv.Itoa(int(n.Port))), Fragment: n.Name}
	q := url.Values{}
	if n.Address != "" {
		q.Set("ip", n.Address)
	}
	if n.Obfs {
		q.Set("obfs", "tls")
	}
	if !n.FEC {
		q.Set("fec", "0")
	}
	if !n.HARQ {
		q.Set("harq", "0")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Proxy mode accepts server/exits, not nodes. A managed launch supplies its
// password in the child's environment and keeps it out of files and argv.
func (n Node) ClientConfig(port uint16, includeSecret bool) string {
	var b strings.Builder
	if includeSecret {
		fmt.Fprintf(&b, "password = %q\n", n.Password)
	}
	fmt.Fprintf(&b, "mode = \"proxy\"\nserver = %q\nsocks-listen = \"127.0.0.1:%d\"\n", net.JoinHostPort(n.Host, strconv.Itoa(int(n.Port))), port)
	if n.Address != "" {
		fmt.Fprintf(&b, "tun-addr = %q\n", n.Address)
	}
	fmt.Fprintf(&b, "\n[fec]\nenabled = %t\nharq = %t\n\n[obfs]\nenabled = %t\n\n[streams]\ntcp = true\nudp = true\n", n.FEC, n.HARQ, n.Obfs)
	return b.String()
}

type Server struct {
	Host    string `json:"host"`
	Bind    string `json:"bind"`
	Port    uint16 `json:"port"`
	Count   uint16 `json:"count"`
	Address string `json:"address"`
	Gateway bool   `json:"gateway"`
	FEC     bool   `json:"fec"`
	HARQ    bool   `json:"harq"`
	Rate    uint32 `json:"rate"`
}

func DefaultServer() Server {
	return Server{Bind: "127.0.0.1", Port: 15300, Count: 1, Address: "10.9.0.1/24", FEC: true, HARQ: true}
}

func (s Server) Validate() error {
	if !ValidHost(s.Host) {
		return errors.New("请输入客户端可以访问的域名或 IP，不含端口")
	}
	if s.Bind != "127.0.0.1" && s.Bind != "0.0.0.0" && s.Bind != "::" {
		return errors.New("不支持的监听地址")
	}
	if s.Port < 1024 || s.Count < 1 || s.Count > 64 || int(s.Port)+int(s.Count) > 65536 {
		return errors.New("请选择 1024–65535 之间连续的 1–64 个 UDP 端口")
	}
	p, err := netip.ParsePrefix(s.Address)
	if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 || p.Masked().Addr() == p.Addr() || broadcast(p) {
		return errors.New("请填写可用的私有 IPv4 /16 到 /30 隧道主机地址")
	}
	if s.Rate > 100000 {
		return errors.New("共享带宽应为 0–100000 Mbps")
	}
	return nil
}

func (s Server) Config() string {
	listen := net.JoinHostPort(s.Bind, strconv.Itoa(int(s.Port)))
	if s.Count > 1 {
		listen += "-" + strconv.Itoa(int(s.Port)+int(s.Count)-1)
	}
	text := fmt.Sprintf("mode = \"server\"\nlisten = %q\ntun-addr = %q\nstreams = true\nmulti = true\npeers = \"peers.toml\"\nfec = %t\nharq = %t\nobfs = true\ngateway = %t\nfirewall = %t\n", listen, s.Address, s.FEC, s.HARQ, s.Gateway, s.Gateway)
	if s.Rate != 0 {
		text += fmt.Sprintf("max-rate = \"%dM\"\n", s.Rate)
	}
	return text
}

type Peer struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	IP       string `json:"ip"`
	Disabled bool   `json:"disabled"`
	Password string `json:"password,omitempty"`
}

func (s Server) PeersConfig(peers []Peer) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if len(peers) > 64 {
		return "", errors.New("每台 Tsubasa 服务器最多支持 64 个客户端")
	}
	p, _ := netip.ParsePrefix(s.Address)
	addr := map[string]bool{p.Addr().String(): true}
	keys := map[string]bool{}
	ids := map[uint]bool{}
	names := map[string]bool{}
	var b strings.Builder
	for _, peer := range peers {
		a, e := netip.ParseAddr(peer.IP)
		if e != nil || !p.Contains(a) || a == p.Masked().Addr() || broadcast(netip.PrefixFrom(a, p.Bits())) || addr[peer.IP] {
			return "", errors.New("客户端地址应在隧道网段内且不能重复或使用保留地址")
		}
		if peer.ID == 0 || ids[peer.ID] || !validText(peer.Name, 96) || strings.TrimSpace(peer.Name) == "" || names[peer.Name] {
			return "", errors.New("客户端名称为空、重复或过长")
		}
		if len(peer.Password) < 16 || !validText(peer.Password, 128) || strings.TrimSpace(peer.Password) != peer.Password || keys[peer.Password] {
			return "", errors.New("每个客户端需要独立的 16–128 字节密码")
		}
		addr[peer.IP], ids[peer.ID], keys[peer.Password], names[peer.Name] = true, true, true, true
		if !peer.Disabled {
			fmt.Fprintf(&b, "[client_%d]\npassword = %q\nips = [%q]\n\n", peer.ID, peer.Password, peer.IP)
		}
	}
	return b.String(), nil
}

func (s Server) NextIP(peers []Peer) string {
	p, e := netip.ParsePrefix(s.Address)
	if e != nil || !p.Addr().Is4() {
		return ""
	}
	used := map[string]bool{p.Addr().String(): true}
	for _, v := range peers {
		used[v.IP] = true
	}
	for a := p.Masked().Addr().Next(); p.Contains(a); a = a.Next() {
		if !used[a.String()] && !broadcast(netip.PrefixFrom(a, p.Bits())) {
			return a.String()
		}
	}
	return ""
}

func (s Server) Client(peer Peer) Node {
	p, _ := netip.ParsePrefix(s.Address)
	return Node{Name: peer.Name, Host: s.Host, Port: s.Port, Password: peer.Password, Address: fmt.Sprintf("%s/%d", peer.IP, p.Bits()), Obfs: true, FEC: s.FEC, HARQ: s.HARQ}
}

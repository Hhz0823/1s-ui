package transport

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type Identity struct {
	Trust string `json:"ca_pem"`
	Cert  string `json:"certificate_pem"`
	Key   string `json:"private_key_pem"`
}

type Config struct {
	Tag         string   `json:"tag"`
	Mode        string   `json:"mode"`
	Network     string   `json:"network"`
	Carrier     string   `json:"carrier"`
	Listen      string   `json:"listen"`
	Target      string   `json:"target"`
	Compression string   `json:"compression"`
	PaddingMode string   `json:"padding_mode,omitempty"`
	Padding     int      `json:"padding,omitempty"`
	MaxSessions int      `json:"max_sessions,omitempty"`
	Identity    Identity `json:"identity"`
}

const serverName = "onecore.internal"

// One independent CA per pair. The signing key is never serialized.
// The peer file contains neither the local private key nor a bearer token.
func NewPair() (Identity, Identity, error) {
	return newPair(time.Now().AddDate(1, 0, 0))
}

func newPair(expiry time.Time) (Identity, Identity, error) {
	now := time.Now()
	ca := &x509.Certificate{Subject: pkix.Name{CommonName: "1S-Link pair"}, NotBefore: now.Add(-5 * time.Minute),
		NotAfter: expiry, IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Identity{}, Identity{}, err
	}
	root, err := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if err != nil {
		return Identity{}, Identity{}, err
	}
	certPEM := func(der []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	issue := func(server bool) (Identity, error) {
		tpl := &x509.Certificate{NotBefore: ca.NotBefore, NotAfter: expiry, KeyUsage: x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		if server {
			tpl.DNSNames = []string{serverName}
			tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}
		p, k, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return Identity{}, e
		}
		der, e := x509.CreateCertificate(rand.Reader, tpl, ca, p, key)
		if e != nil {
			return Identity{}, e
		}
		sk, e := x509.MarshalPKCS8PrivateKey(k)
		if e != nil {
			return Identity{}, e
		}
		return Identity{certPEM(root), certPEM(der), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: sk}))}, nil
	}
	srv, err := issue(true)
	if err != nil {
		return Identity{}, Identity{}, err
	}
	client, err := issue(false)
	if err != nil {
		return Identity{}, Identity{}, err
	}
	return srv, client, nil
}

func (c Config) alpn() string { return "1s-link/1/" + c.Network }

// CarrierUses describes the outer listener, independent of the app protocol.
func (c Config) CarrierUses(network string) bool {
	switch network {
	case "tcp":
		return c.Carrier == "auto" || c.Carrier == "tls" || c.Carrier == "wss"
	case "udp":
		return c.Carrier == "auto" || c.Carrier == "quic"
	}
	return false
}

func (c Config) tlsConfig() (*tls.Config, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(c.Identity.Trust)) {
		return nil, errors.New("invalid trust anchor")
	}
	pair, err := tls.X509KeyPair([]byte(c.Identity.Cert), []byte(c.Identity.Key))
	if err != nil {
		return nil, errors.New("invalid identity")
	}
	server := c.Mode == "server"
	opts := x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if server {
		opts.DNSName = serverName
		opts.KeyUsages[0] = x509.ExtKeyUsageServerAuth
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, errors.New("invalid certificate")
	}
	if _, err = leaf.Verify(opts); err != nil {
		return nil, errors.New("wrong, expired or untrusted identity")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, NextProtos: []string{c.alpn()}}
	if c.Carrier == "wss" {
		cfg.NextProtos = []string{"http/1.1"}
	} else if server {
		cfg.NextProtos = append(cfg.NextProtos, c.alpn()+"/probe")
	}
	if server {
		cfg.ClientCAs = roots
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		cfg.RootCAs = roots
		cfg.ServerName = serverName
	}
	return cfg, nil
}

func (c Config) ValidUntil() time.Time {
	p, _ := pem.Decode([]byte(c.Identity.Cert))
	if p == nil {
		return time.Time{}
	}
	x, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		return time.Time{}
	}
	return x.NotAfter
}

func (c Config) Check() error {
	if err := c.checkOptions(); err != nil {
		return err
	}
	_, err := c.tlsConfig()
	return err
}

func CheckTarget(s string) error {
	host, port, err := net.SplitHostPort(s)
	n, e := strconv.ParseUint(port, 10, 16)
	if err != nil || e != nil || n == 0 || host == "" || strings.ContainsAny(host, " /@?#\\\r\n\t") {
		return errors.New("target requires a host and port")
	}
	if addr, e := netip.ParseAddr(host); e == nil {
		if addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" {
			return errors.New("invalid target address")
		}
	} else {
		if len(host) > 253 {
			return errors.New("host name too long")
		}
		for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
			if len(label) < 1 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
				return errors.New("invalid target hostname")
			}
			for _, ch := range strings.ToLower(label) {
				if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
					return errors.New("invalid target hostname")
				}
			}
		}
	}
	return nil
}
func (c Config) checkOptions() error {
	if c.Tag == "" || len(c.Tag) > 96 || strings.TrimSpace(c.Tag) != c.Tag || strings.ContainsAny(c.Tag, "\n\r\t") {
		return errors.New("invalid link tag")
	}
	if c.Mode != "server" && c.Mode != "client" {
		return errors.New("mode must be server or client")
	}
	if c.Network != "tcp" && c.Network != "udp" {
		return errors.New("network must be tcp or udp")
	}
	if !c.CarrierUses("tcp") && !c.CarrierUses("udp") {
		return errors.New("carrier must be auto, tls, quic or wss")
	}
	switch c.Compression {
	case "off", "auto", "s2", "zstd":
	default:
		return errors.New("choose off, auto, s2 or zstd")
	}
	if c.PaddingMode != "" && c.PaddingMode != "bucket" && c.PaddingMode != "random" {
		return errors.New("unknown padding mode")
	}
	switch c.Padding {
	case 0, 128, 512, 1024, 4096:
	default:
		return errors.New("padding must be 0, 128, 512, 1024 or 4096")
	}
	if c.MaxSessions < 0 || c.MaxSessions > 4096 {
		return errors.New("invalid session limit")
	}
	listen, err := netip.ParseAddrPort(c.Listen)
	if err != nil || listen.Addr().IsMulticast() || listen.Addr().Zone() != "" {
		return errors.New("listen requires a literal IP and port")
	}
	if c.Mode == "client" && !listen.Addr().IsLoopback() {
		return errors.New("client may listen on loopback only")
	}
	if err = CheckTarget(c.Target); err != nil {
		return err
	}
	host, port, _ := net.SplitHostPort(c.Target)
	target, _ := netip.ParseAddr(host)
	n, _ := strconv.Atoi(port)
	localhost := strings.EqualFold(strings.TrimSuffix(host, "."), "localhost")
	if c.CarrierUses(c.Network) && int(listen.Port()) == n &&
		(listen.Addr().Unmap() == target.Unmap() || listen.Addr().IsUnspecified() && target.IsLoopback() ||
			localhost && (listen.Addr().IsLoopback() || listen.Addr().IsUnspecified())) {
		return fmt.Errorf("link %s would connect to itself", c.Tag)
	}
	return nil
}

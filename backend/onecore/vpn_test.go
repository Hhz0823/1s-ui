//go:build with_onecore && with_openvpn && with_gvisor && !openwrt_lite

package onecore

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// OpenVPN identifies clients by common name. Use a short-lived local CA,
// keep all keys in memory and keep both tunnel interfaces in userspace.
func vpnMaterials(t *testing.T) (string, string, string, string, string) {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		return k
	}
	now := time.Now()
	ca := &x509.Certificate{Subject: pkix.Name{CommonName: "Loopback test CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour)}
	root := key()
	issue := func(template *x509.Certificate, priv *ecdsa.PrivateKey) string {
		der, err := x509.CreateCertificate(rand.Reader, template, ca, &priv.PublicKey, root)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	leaf := func(name string, use x509.ExtKeyUsage) (string, string) {
		k := key()
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		cert := issue(&x509.Certificate{Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{use}}, k)
		return cert, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	sc, sk := leaf("vpn.test", x509.ExtKeyUsageServerAuth)
	cc, ck := leaf("client.test", x509.ExtKeyUsageClientAuth)
	return issue(ca, root), sc, sk, cc, ck
}

func TestOpenVPNLoopback(t *testing.T) {
	ca, sc, sk, cc, ck := vpnMaterials(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "through-vpn") }))
	defer origin.Close()
	targetPort := origin.Listener.Addr().(*net.TCPAddr).Port
	tcpPort := func() int {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	type obj = map[string]any
	start := func(t *testing.T, config obj) {
		t.Helper()
		raw, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := Parse(raw, "auto")
		if err != nil {
			t.Fatal(err)
		}
		inst, err := Start(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { inst.Close() })
	}
	for _, network := range []string{"udp", "tcp"} {
		t.Run(network, func(t *testing.T) {
			port := tcpPort()
			if network == "udp" {
				pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				port = pc.LocalAddr().(*net.UDPAddr).Port
				pc.Close()
			}
			start(t, obj{
				"log":       obj{"disabled": true},
				"endpoints": []obj{{"type": "openvpn-server", "tag": "vpn-in", "system": false, "listen": "127.0.0.1", "listen_port": port, "network": network, "address": []string{"10.90.0.1/24"}, "tls": obj{"certificate": sc, "key": sk, "client_certificate": ca, "verify_client_certificate": "require"}}},
				"outbounds": []obj{{"type": "block", "tag": "deny"}, {"type": "direct", "tag": "target"}},
				"route":     obj{"rules": []obj{{"inbound": "vpn-in", "ip_cidr": "203.0.113.99/32", "action": "route", "override_address": "127.0.0.1", "override_port": targetPort, "outbound": "target"}}, "final": "deny"},
			})
			entry, xentry := tcpPort(), tcpPort()
			for xentry == entry {
				xentry = tcpPort()
			}
			start(t, obj{"version": 1, "sing_box": obj{
				"log":       obj{"disabled": true},
				"inbounds":  []obj{{"type": "mixed", "tag": "entry", "listen": "127.0.0.1", "listen_port": entry}},
				"endpoints": []obj{{"type": "openvpn-client", "tag": "vpn-out", "system": false, "server": "127.0.0.1", "server_port": port, "network": network, "tls": obj{"server_name": "vpn.test", "certificate": ca, "client_certificate": cc, "client_key": ck}}},
				"outbounds": []obj{{"type": "block", "tag": "deny"}},
				"route":     obj{"final": "vpn-out"},
			}, "xray": obj{
				"log":       obj{"loglevel": "none"},
				"inbounds":  []obj{{"protocol": "socks", "listen": "127.0.0.1", "port": xentry, "settings": obj{"auth": "noauth"}}},
				"outbounds": []obj{{"protocol": "sing-box", "tag": "bridge", "settings": obj{"outbound": "vpn-out"}}},
			}})
			// The first request starts the tunnel. Race instrumentation can take
			// longer than a steady-state HTTP request on a small build runner.
			for i, entry := range []int{entry, xentry} {
				proxy := &url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", entry)}
				h := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
				deadline := time.Now().Add(30 * time.Second)
				for {
					res, err := h.Get("http://203.0.113.99:80/test")
					if err == nil {
						data, e := io.ReadAll(res.Body)
						res.Body.Close()
						if e == nil && string(data) == "through-vpn" {
							break
						}
					}
					if time.Now().After(deadline) {
						t.Fatalf("entry %d did not reach the loopback server over OpenVPN %s: %v", i, network, err)
					}
					time.Sleep(100 * time.Millisecond)
				}
			}
		})
	}
}

func TestVPNFilesBeforeStart(t *testing.T) {
	ca, _, wrongKey, cert, key := vpnMaterials(t)
	file := filepath.Join(t.TempDir(), "client.key")
	raw, err := json.Marshal(map[string]any{
		"endpoints": []any{map[string]any{
			"type": "openvpn-client", "tag": "test", "server": "127.0.0.1", "server_port": 1194,
			"tls": map[string]any{"certificate": ca, "client_certificate": cert, "client_key_path": file},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Decode(raw, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "invalid", wrongKey, key} {
		if s != "" {
			if err := os.WriteFile(file, []byte(s), 0600); err != nil {
				t.Fatal(err)
			}
		}
		got := cfg.Check()
		if s == key {
			if got != nil {
				t.Fatal(got)
			}
			continue
		}
		if !errors.Is(got, ErrVPNCredentials) {
			t.Fatal("invalid or absent credentials accepted")
		}
		if inst, err := Start(cfg); !errors.Is(err, ErrVPNCredentials) {
			if inst != nil {
				inst.Close()
			}
			t.Fatal("start must fail before connecting with invalid credentials")
		}
	}
}

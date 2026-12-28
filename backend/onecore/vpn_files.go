//go:build with_onecore && !openwrt_lite

package onecore

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"os"
	"strings"

	"github.com/sagernet/sing-box/option"
)

// The engines may defer reading credentials until the first connection.
// Check local inputs before opening a listener. Leave path options intact
// so a reconnect can still see a rotated certificate.
func checkVPNFiles(endpoint any) error {
	var paths []string
	var ca, cert, key []string
	var caPath, certPath, keyPath string
	switch o := endpoint.(type) {
	case *option.OpenVPNClientEndpointOptions:
		paths = append(paths, o.StaticKeyPath)
		if t := o.TLS; t != nil {
			ca, caPath = t.Certificate, t.CertificatePath
			cert, certPath = t.ClientCertificate, t.ClientCertificatePath
			key, keyPath = t.ClientKey, t.ClientKeyPath
			paths = append(paths, t.CRLPath)
			if t.ControlWrap != nil {
				paths = append(paths, t.ControlWrap.KeyPath)
			}
		}
	case *option.OpenVPNServerEndpointOptions:
		paths = append(paths, o.StaticKeyPath)
		if t := o.TLS; t != nil {
			ca, caPath = t.ClientCertificate, t.ClientCertificatePath
			cert, certPath = t.Certificate, t.CertificatePath
			key, keyPath = t.Key, t.KeyPath
			paths = append(paths, t.CRLPath)
			if t.ControlWrap != nil {
				paths = append(paths, t.ControlWrap.KeyPath)
			}
		}
	case *option.OpenConnectEndpointOptions:
		// OpenConnect has its own support for password-protected keys.
		t := o.TLS
		paths = []string{t.CertificateAuthorityPath, t.ClientCertificatePath, t.ClientKeyPath, t.MCACertificatePath, t.MCAKeyPath}
		if o.Token != nil {
			paths = append(paths, o.Token.SecretPath)
		}
		if o.TNCC != nil {
			for _, c := range o.TNCC.Certificates {
				paths = append(paths, c.CertificatePath)
			}
		}
	default:
		return nil
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		f := openCredential(path)
		if f == nil || f.Close() != nil {
			return ErrVPNCredentials
		}
	}
	if len(ca) > 0 || caPath != "" {
		data := vpnPEM(ca, caPath)
		if !x509.NewCertPool().AppendCertsFromPEM(data) {
			return ErrVPNCredentials
		}
	}
	if len(cert)+len(key) > 0 || certPath != "" || keyPath != "" {
		private := vpnPEM(key, keyPath)
		defer clear(private)
		if _, err := tls.X509KeyPair(vpnPEM(cert, certPath), private); err != nil {
			return ErrVPNCredentials
		}
	}
	return nil
}

func openCredential(path string) *os.File {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	return f
}

func vpnPEM(inline []string, path string) []byte {
	if path == "" {
		return []byte(strings.Join(inline, "\n"))
	}
	if len(inline) != 0 {
		return nil
	}
	f := openCredential(path)
	if f == nil {
		return nil
	}
	defer f.Close()
	// Bound credential reads just like the CLI configuration input.
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		clear(b)
		return nil
	}
	return b
}

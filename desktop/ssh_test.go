package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestDesktopSSH(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	d := &Desk{home: home, ctx: t.Context()}
	d.loadSSH()
	_, host, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(host)
	_, clientKey, _ := ed25519.GenerateKey(rand.Reader)
	client, _ := ssh.NewSignerFromKey(clientKey)
	var logins, inspections atomic.Int32
	pass := rand.Text()
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			logins.Add(1)
			if meta.User() == "reader" && string(p) == pass {
				return nil, nil
			}
			return nil, errors.New("test credential")
		},
		PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(k.Marshal(), client.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, errors.New("test key")
		},
	}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	go func() {
		for {
			raw, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer raw.Close()
				c, chans, requests, e := ssh.NewServerConn(raw, cfg)
				if e != nil {
					return
				}
				defer c.Close()
				go ssh.DiscardRequests(requests)
				for ch := range chans {
					if ch.ChannelType() != "session" {
						ch.Reject(ssh.Prohibited, "session only")
						continue
					}
					s, reqs, e := ch.Accept()
					if e != nil {
						return
					}
					for r := range reqs {
						var exec struct{ Command string }
						if r.Type != "exec" || ssh.Unmarshal(r.Payload, &exec) != nil {
							r.Reply(false, nil)
							break
						}
						if strings.HasSuffix(exec.Command, " 1s-ui inspect") {
							inspections.Add(1)
							r.Reply(true, nil)
							io.WriteString(s, "ignored banner\n1S-PANEL existing\n")
							s.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
							break
						}
						if exec.Command != linuxMetrics {
							r.Reply(false, nil)
							break
						}
						r.Reply(true, nil)
						io.WriteString(s, "1000 720 4000 8000\n1100 795 5024 10048\n4\n130 260\n20 100\n7200\naddresses\n192.0.2.45\n2001:DB8::1\n::ffff:192.0.2.45\n10.0.0.1\n100.64.0.12\nfd00::22\nfe80::a\ninvalid\nsystem\nx86_64\n6.1.0\nDebian GNU/Linux 12\nTest processor\n128 512 0.25 0.35 0.45\n123 32 4\n1 0\n")
						s.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
						break
					}
					s.Close()
				}
			}()
		}
	}()
	ip := "127.0.0.1"
	fp, err := d.SSHFingerprint(ip, port)
	if err != nil || fp != ssh.FingerprintSHA256(signer.PublicKey()) || logins.Load() != 0 {
		t.Fatal("fingerprint must not authenticate", err)
	}
	req := SSHRequest{Name: "example", IP: ip, Port: port, User: "reader", Password: pass, Fingerprint: ssh.FingerprintSHA256(client.PublicKey())}
	if _, err := d.ConnectSSH(req); !errors.Is(err, errHostKey) || logins.Load() != 0 {
		t.Fatal("host changed before login", err)
	}
	if rows, _ := d.LocalServers(); len(rows) != 0 {
		t.Fatal("unverified host was saved")
	}
	req.Fingerprint = fp
	id, err := d.ConnectSSH(req)
	if err != nil || id != 1 {
		t.Fatal("connect", err)
	}
	status, _ := d.ssh.snapshot()
	sample := status[id].Sample
	if sample.Seen == 0 || sample.Reading.CPU != 25 || sample.Reading.Rate.Recv != 1024 || sample.Reading.Rate.Sent != 2048 || sample.Reading.Memory.Total != 260 {
		t.Fatal("missing metrics")
	}
	if sample.System == nil || sample.System.Cores == nil || !sample.System.Cores.SingBox || sample.System.Cores.Xray || sample.System.TCP != 32 || sample.System.Processes != 123 || sample.System.Swap.Total != 512 || sample.System.Load.Load1 != 0.25 {
		t.Fatal("missing Linux statistics")
	}
	if !slices.Equal(sample.IPs, []string{"192.0.2.45", "2001:db8::1"}) {
		t.Fatal("public SSH address validation", sample.IPs)
	}
	if err = d.SSHControl("pause", id); err != nil {
		t.Fatal(err)
	}
	status, _ = d.ssh.snapshot()
	if !status[id].Paused || status[id].Sample.Seen != 0 {
		t.Fatal("paused monitor still live")
	}
	if err = d.SSHControl("resume", id); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		status, _ = d.ssh.snapshot()
		if status[id].Sample.Seen != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status[id].Sample.Seen == 0 {
		t.Fatal("no reading after resume")
	}
	if err = d.SSHControl("forget", id); err != nil {
		t.Fatal(err)
	}
	key, err := ssh.MarshalPrivateKeyWithPassphrase(clientKey, "test", []byte(pass))
	if err != nil {
		t.Fatal(err)
	}
	if inspections.Load() != 0 {
		t.Fatal("read-only connections ran the installer")
	}
	req.Install = true
	req.Tune, req.PublicSub = "off", true
	req.PrivateKey = string(pem.EncodeToMemory(key))
	if second, e := d.ConnectSSH(req); e != nil || second != id {
		t.Fatal("associate encrypted key", e)
	}
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		status, _ = d.ssh.snapshot()
		if !status[id].Panel.Busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if inspections.Load() != 1 || status[id].Panel.Phase != "existing" {
		t.Fatal("installation must stop when a panel exists")
	}
	if status[id].LastInstall != (InstallOptions{Tune: "off", PublicSub: true}) {
		t.Fatal("lost per-server deployment choices")
	}
	rows, _ := d.LocalServers()
	if len(rows) != 1 || rows[0].Name != "example" {
		t.Fatal("duplicate")
	}
	fleet, _ := d.Fleet("status", "")
	snapshot, _ := json.Marshal(fleet)
	for _, name := range []string{"servers.json", "ssh.json"} {
		file, e := os.ReadFile(filepath.Join(home, name))
		if e != nil || bytes.Contains(append(file, snapshot...), []byte(pass)) || bytes.Contains(append(file, snapshot...), []byte("PRIVATE KEY")) {
			t.Fatal("secret exposed", name)
		}
	}
	reloaded := &Desk{home: home, ctx: t.Context()}
	reloaded.loadSSH()
	public, _ := reloaded.ssh.snapshot()
	if public[id].Fingerprint != "" || public[id].Remember || public[id].Panel.Phase != "" || public[id].LastInstall != (InstallOptions{}) {
		t.Fatal("session-only credentials survived restart")
	}
	changed := rows[0]
	changed.ExtraIPs = []string{"2001:db8::21"}
	rows, err = d.ChangeLocalServer("edit", rows[0], changed)
	if err != nil {
		t.Fatal(err)
	}
	status, _ = d.ssh.snapshot()
	if status[id].Fingerprint != fp {
		t.Fatal("additional address edit revoked primary SSH access")
	}
	changed.IP = "192.0.2.9"
	if _, err = d.ChangeLocalServer("edit", rows[0], changed); err != nil {
		t.Fatal(err)
	}
	status, _ = d.ssh.snapshot()
	if len(status) > 0 {
		t.Fatal("orphaned authorization")
	}
	if err = os.Mkdir(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	line := knownhosts.Line([]string{listener.Addr().String()}, client.PublicKey())
	if err = os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := d.SSHFingerprint(ip, port); !errors.Is(e, errHostKey) {
		t.Fatal("ignored known_hosts mismatch", e)
	}
	if _, e := parseMetrics([]byte(strings.Repeat("0 ", 14))); e == nil {
		t.Fatal("invalid metrics accepted")
	}
	sys := parseSSHSystem([]byte("arm64\n6.12.0\nDebian 13\nARM\n0 0 0.10 0.20 0.30 42 5 2\n0 0 1\n"))
	if sys == nil || sys.Cores == nil || !sys.Cores.Panel || sys.Cores.SingBox || sys.Cores.Xray {
		t.Fatalf("expected embedded 1S-UI panel detection, got %+v", sys)
	}
}

func TestInstallTrustAndCache(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	mismatch := &knownhosts.KeyError{Want: []knownhosts.KnownKey{{Key: signer.PublicKey()}}}
	other := knownAlgorithms(mismatch, ssh.KeyAlgoECDSA256)
	if len(other) != 1 || other[0] != ssh.KeyAlgoED25519 || len(knownAlgorithms(mismatch, ssh.KeyAlgoED25519)) != 0 {
		t.Fatal("must only retry a different, previously trusted host key type")
	}
	d := Desk{home: t.TempDir()}
	dir := filepath.Join(d.home, "installers", installerVersion)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "1s-ui-linux-arm64.run"), []byte("not a release"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := d.installer(t.Context(), "arm64", strings.Repeat("a", 64), false); e == nil {
		t.Fatal("corrupt cached release accepted")
	}
	if _, e := d.installer(t.Context(), "../bad", strings.Repeat("a", 64), false); e == nil {
		t.Fatal("unexpected architecture accepted")
	}
	for _, tag := range []string{"v0.0.1", installerVersion} {
		data := []byte("#!/bin/bash\narch=arm64\nversion=" + tag + "\n")
		if err := os.WriteFile(filepath.Join(dir, "1s-ui-linux-arm64.run"), data, 0600); err != nil {
			t.Fatal(err)
		}
		file, err := d.installer(t.Context(), "arm64", fmt.Sprintf("%x", sha256.Sum256(data)), false)
		if tag != installerVersion {
			if err == nil {
				file.Close()
				t.Fatal("valid digest but wrong installer version accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal("installer must return the complete verified file")
		}
	}

	original, pins := pairedARM64, releasePins
	t.Cleanup(func() { pairedARM64, releasePins = original, pins })
	releasePins = "armv7=" + strings.Repeat("b", 64)
	pairedARM64 = strings.Repeat("a", 64)
	if hash, paired := installerPin("arm64"); !paired || hash != pairedARM64 {
		t.Fatal("bundled installers must use the build's pin")
	}
	if hash, paired := installerPin("armv7"); paired || hash != strings.Repeat("b", 64) {
		t.Fatal("unbundled architecture lost its release pin")
	}
	if file, e := d.installer(t.Context(), "arm64", pairedARM64, true); e == nil || !strings.Contains(e.Error(), "配套") {
		if file != nil {
			file.Close()
		}
		t.Fatalf("missing or damaged bundle must not fall back to the release cache: %v", e)
	}
}

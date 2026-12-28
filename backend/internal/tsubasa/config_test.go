package tsubasa

import (
	"context"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTsubasaLink(t *testing.T) {
	n := Node{Name: "测试 #1", Host: "2001:db8::5", Port: 15300, Password: "abc@%:/ #&?=0123456789", Address: "10.9.0.2/24", Obfs: true, FEC: true, HARQ: true}
	got, e := Parse(n.URI())
	if e != nil || got != n {
		t.Fatal("failed to round-trip encoded credentials")
	}
	proxy := got.ClientConfig(10818, false)
	if strings.Contains(proxy, n.Password) || !strings.Contains(proxy, `server = "[2001:db8::5]:15300"`) || !strings.Contains(proxy, `socks-listen = "127.0.0.1:10818"`) {
		t.Fatal("incorrect managed profile")
	}
	for _, line := range []string{
		"tsubasa://@host.test:4", "tsubasa://secret@host.test:0", "tsubasa://secret@host.test:70000",
		"tsubasa://secret@host.test:1?ip=10.9.0.255/24", "tsubasa://secret@host.test:1?ip=bad", "tsubasa://secret@host.test:1?obfs=none&obfs=tls",
		"tsubasa://secret@host.test:1?config=/tmp/a", "tsubasa://secret@host.test:1?via=abc", "tsubasa://secret%0Afield@host.test:1",
		"tsubasa://secret@host.test:1#bad%0aheader", "tsubasa://secret@host.test:1/path", "tsubasa://secret@host.test:1?transport=faketcp",
	} {
		if _, err := Parse(line); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe link accepted or leaked credentials")
		}
	}
	m, err := Parse("tsubasa://test@host.test:15300?obfs=tls&ip=10.9.0.0%2F24#group")
	p, e := netip.ParsePrefix(m.Address)
	if err != nil || e != nil || !netip.MustParsePrefix("10.9.0.0/24").Contains(p.Addr()) || p.Addr().As4()[3] < 2 || p.Addr().As4()[3] == 255 {
		t.Fatal("shared subnet requires an assignable address")
	}
}

func TestTsubasaPeerPool(t *testing.T) {
	s := DefaultServer()
	s.Host = "127.0.0.1"
	s.Address = "10.9.0.1/30"
	if s.NextIP(nil) != "10.9.0.2" {
		t.Fatal("first address")
	}
	p := Peer{ID: 1, Name: "first", IP: "10.9.0.2", Password: "test-0000000000000001"}
	if s.NextIP([]Peer{p}) != "" {
		t.Fatal("broadcast allocated")
	}
	if _, err := s.PeersConfig([]Peer{p, p}); err == nil {
		t.Fatal("duplicate accepted")
	}
	p.Disabled = true
	if data, err := s.PeersConfig([]Peer{p}); err != nil || data != "" {
		t.Fatal("disabled client in configuration")
	}
	s.Port = 65535
	s.Count = 2
	if s.Validate() == nil {
		t.Fatal("port overflow")
	}
	s.Port = 9999
	s.Count = 65
	if s.Validate() == nil {
		t.Fatal("more than 64 ports")
	}
	s.Count = 1
	s.Address = "198.51.100.1/24"
	if s.Validate() == nil {
		t.Fatal("accepted public subnet")
	}
}

func TestTsubasaOfficialPrograms(t *testing.T) {
	dir := os.Getenv("TSB_UPSTREAM")
	if dir == "" {
		t.Skip("set TSB_UPSTREAM to a local directory with tsubasa-tun-bin and yamabiko-bin")
	}
	tmp := t.TempDir()
	s := DefaultServer()
	s.Host = "127.0.0.1"
	s.Rate = 100
	s.Count = 3
	p := Peer{ID: 1, Name: "test", IP: s.NextIP(nil), Password: "test+x:y=@#1234567890"}
	q, err := s.PeersConfig([]Peer{p})
	if err != nil {
		t.Fatal(err)
	}
	n := s.Client(p)
	for file, text := range map[string]string{"exit.toml": s.Config(), "peers.toml": q, "yamabiko.toml": n.ClientConfig(10818, true), "managed.toml": n.ClientConfig(10819, false)} {
		if err := os.WriteFile(filepath.Join(tmp, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(bin, cfg string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(dir, bin+"-bin"), append([]string{"-config", cfg}, args...)...)
		if cfg == "managed.toml" {
			cmd.Env = append(os.Environ(), "TSUBASA_PASSWORD="+p.Password)
		}
		cmd.Dir = tmp
		b, e := cmd.Output()
		if e != nil {
			t.Fatalf("%s rejected %s: %v", bin, cfg, e)
		}
		return strings.TrimSpace(string(b))
	}
	run(ServerBinary, "exit.toml", "-check")
	run(ClientBinary, "yamabiko.toml", "-check")
	run(ClientBinary, "managed.toml", "-check")
	link := strings.Fields(run(ServerBinary, "exit.toml", "-link", s.Host))
	if len(link) != 2 {
		t.Fatal("expected one named peer")
	}
	parsed, err := Parse(link[1])
	if err != nil || n.Password != parsed.Password || n.Port != parsed.Port || n.Address != parsed.Address || n.Obfs != parsed.Obfs {
		t.Fatal("share format diverged from the upstream server")
	}
}

func TestTsubasaReadiness(t *testing.T) {
	p := &Process{marker: []byte("ready on localhost"), ready: make(chan struct{})}
	for _, chunk := range []string{"not ready at ", "unknown. rea", "dy on", " localhost", "ready on localhost"} {
		if n, err := p.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatal("short write")
		}
	}
	select {
	case <-p.ready:
	default:
		t.Fatal("split readiness signal lost")
	}
}

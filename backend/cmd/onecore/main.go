// Command onecore provides a standalone host and a paired transfer client.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/onecore"
	"github.com/Hhz0823/1s-ui/onecore/transport"
)

const usage = `1S-Core
  1s-core run -c <config.json> [-format auto|onecore|xray|sing-box] [-stats 30s]
  1s-core check -c <config.json> [-format auto|onecore|xray|sing-box]
  1s-core probe -c <client.json>
  1s-core pair -out <new-directory> -peer <host:port> -target <host:port>
               [-server 127.0.0.1:9443] [-client 127.0.0.1:9090]
               [-carrier auto|tls|quic|wss] [-network tcp|udp] [-compression off|auto|s2|zstd]
               [-padding 0|128|512|1024|4096] [-padding-mode bucket|random] [-max-sessions 64]
  1s-core bench [-mbps 10] [-source-mbps 100] [-mib 2]
                [-sample log|mixed|random|alternating] [-compression auto|s2|zstd]
  1s-core estimate -file <path> [-mbps 10] [-mib 4] [-padding 0]
  1s-core version
Only send the intended identity to each peer. Keep both JSON files private.`

func pair(args []string) error {
	f := flag.NewFlagSet("pair", flag.ContinueOnError)
	dir := f.String("out", "", "new private output directory")
	peer := f.String("peer", "", "server host:port reached by the client")
	local := f.String("client", "127.0.0.1:9090", "loopback listener")
	c := transport.Config{Tag: "link-1", Mode: "server"}
	f.StringVar(&c.Listen, "server", "127.0.0.1:9443", "server bind address")
	f.StringVar(&c.Target, "target", "", "fixed destination on the server side")
	f.StringVar(&c.Carrier, "carrier", "tls", "auto (QUIC then TLS), tls, quic or wss")
	f.StringVar(&c.Network, "network", "tcp", "application network")
	f.StringVar(&c.Compression, "compression", "off", "off, auto, s2 or zstd")
	f.StringVar(&c.PaddingMode, "padding-mode", "bucket", "bucket or random")
	f.IntVar(&c.Padding, "padding", 0, "record padding boundary")
	f.IntVar(&c.MaxSessions, "max-sessions", 64, "connection limit")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *peer == "" || c.Target == "" || f.NArg() != 0 {
		return errors.New("pair requires -out, -peer and -target")
	}
	a, b, err := transport.NewPair()
	if err != nil {
		return err
	}
	c.Identity = a
	client := c
	client.Mode, client.Listen, client.Target, client.Identity = "client", *local, *peer, b
	if err = c.Check(); err != nil {
		return err
	}
	if err = client.Check(); err != nil {
		return err
	}
	for _, v := range []string{c.Listen, client.Listen} {
		if a, _ := netip.ParseAddrPort(v); a.Port() == 0 {
			return errors.New("pair requires non-zero ports")
		}
	}
	if err = os.Mkdir(*dir, 0700); err != nil {
		return err
	}
	for _, link := range []transport.Config{c, client} {
		raw, err := json.MarshalIndent(onecore.LinkFile(link), "", "  ")
		if err != nil {
			return err
		}
		file, err := os.OpenFile(filepath.Join(*dir, link.Mode+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = file.Write(raw)
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	fmt.Printf("Created server.json and client.json. Valid until %s UTC. Keep private.\n", c.ValidUntil().UTC().Format("2006-01-02 15:04"))
	return nil
}

func command(args []string) error {
	if len(args) < 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "version", "--version", "-v":
		engines := "Link only"
		if xengine.Built {
			v := ""
			if info, ok := debug.ReadBuildInfo(); ok {
				for _, m := range info.Deps {
					if m.Path == "github.com/sagernet/sing-box" {
						v = m.Version
					}
				}
			}
			engines = "sing-box " + v + " + Xray " + xengine.Version() + " | Tsubasa (external Yamabiko)"
		}
		fmt.Println("1S-Core", onecore.Version, runtime.GOOS+"/"+runtime.GOARCH, engines, "| 1S-Link/1 TLS1.3 QUIC WSS Auto S2 Zstd")
		return nil
	case "pair":
		return pair(args[1:])
	case "estimate":
		return estimate(args[1:])
	case "bench":
		return bench(args[1:])
	case "check", "run", "probe":
	default:
		return errors.New(usage)
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	path := f.String("c", "", "configuration JSON")
	f.StringVar(path, "config", "", "configuration JSON (alias of -c)")
	test := f.Bool("test", false, "check only, do not open listeners")
	format := f.String("format", "auto", "auto, onecore, sing-box or xray")
	stats := f.Duration("stats", 0, "optional aggregate stats interval")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if *path == "" || f.NArg() != 0 {
		return errors.New("expected -c config.json")
	}
	if *stats < 0 || (*stats > 0 && *stats < time.Second) {
		return errors.New("minimum stats interval is 1s")
	}
	input := os.Stdin
	if *path != "-" && *path != "stdin:" {
		file, err := os.Open(*path)
		if err != nil {
			return err
		}
		defer file.Close()
		input = file
	}
	const maxSize = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(input, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return errors.New("configuration unreadable or larger than 16 MiB")
	}
	config, err := onecore.Decode(raw, *format)
	if err != nil {
		return err
	}
	if args[0] == "check" || *test || args[0] == "probe" {
		if err = config.Check(); err != nil {
			return err
		}
	}
	if args[0] == "check" || *test {
		fmt.Println("Configuration parsed and checked. Listeners not started.")
		return nil
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if args[0] == "probe" {
		if len(config.Links) != 1 || config.Links[0].Mode != "client" || len(config.SingBox)+len(config.Xray) > 0 {
			return errors.New("probe requires a single client-only configuration")
		}
		report, e := transport.Probe(ctx, config.Links[0])
		if e != nil {
			return errors.New("paired handshake failed, check reachability, protocol and certificate (probe requires preview.2 or later)")
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	instance, err := onecore.Start(config)
	if err != nil {
		return err
	}
	fmt.Printf("1S-Core %s ready · sing-box=%t Xray=%t links=%d\n", onecore.Version, len(config.SingBox) > 0, len(config.Xray) > 0, len(instance.Links))
	var tick <-chan time.Time
	if *stats > 0 {
		timer := time.NewTicker(*stats)
		defer timer.Stop()
		tick = timer.C
	}
	for {
		select {
		case <-ctx.Done():
			return instance.Close()
		case <-tick:
			for i, link := range instance.Links {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"index": i + 1, "stats": link.Stats()})
			}
		}
	}
}

func main() {
	if err := command(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

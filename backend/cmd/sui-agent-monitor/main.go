// sui-agent-monitor only pairs with a desktop and sends resource readings.
// It does not start the full Agent or use its local panel control socket.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Hhz0823/1s-ui/agent"
)

func main() {
	profile := flag.String("profile", "monitor.json", "private file for this desktop connection")
	pair := flag.Bool("pair", false, "read a single-use pairing code on stdin and save a new profile")
	once := flag.Bool("once", false, "send one sample and exit")
	extended := flag.Bool("extended", false, "include public interface IPs, system metrics and standalone core process status on a compatible desktop")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, *profile, *pair, *once, *extended); err != nil {
		fmt.Fprintln(os.Stderr, "1S-UI monitor:", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, path string, pair, once, extended bool) error {
	if pair {
		if info, e := os.Stdin.Stat(); e != nil || info.Mode()&os.ModeCharDevice != 0 {
			return errors.New("read the pairing code from a protected pipe or file on stdin")
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		scanner := bufio.NewScanner(io.LimitReader(os.Stdin, 8193))
		if !scanner.Scan() {
			f.Close()
			os.Remove(path)
			return errors.New("missing pairing code")
		}
		p, err := agent.PairMonitor(ctx, strings.TrimSpace(scanner.Text()))
		if err == nil {
			err = json.NewEncoder(f).Encode(p)
		}
		if err == nil {
			err = f.Sync()
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(path)
		}
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16384 {
		return errors.New("use a private profile readable only by the Agent account")
	}
	var p agent.MonitorProfile
	if json.NewDecoder(f).Decode(&p) != nil {
		return errors.New("invalid profile")
	}
	p.Extended = extended
	return p.Run(ctx, once)
}

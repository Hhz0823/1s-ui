package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"time"

	"github.com/Hhz0823/1s-ui/onecore/transport"
)

// A loopback pacer outside the TLS layer limits actual downstream ciphertext
// (including the handshake). The file source is paced independently.
type pacer struct {
	dst   io.Writer
	rate  int
	start time.Time
	bytes atomic.Int64
}

func (p *pacer) Write(b []byte) (int, error) {
	if p.start.IsZero() {
		p.start = time.Now()
	}
	deadline := p.start.Add(time.Duration(p.bytes.Add(int64(len(b))) * 8000 / int64(p.rate)))
	if delay := time.Until(deadline); delay > 0 {
		time.Sleep(delay)
	}
	return p.dst.Write(b)
}

type measurement struct {
	Sample     string  `json:"sample"`
	Codec      string  `json:"codec"`
	SourceMbps int     `json:"source_limit_mbps"`
	DownMbps   int     `json:"down_limit_mbps"`
	Bytes      int     `json:"payload_bytes"`
	TLSBytes   int64   `json:"tls_down_bytes"`
	ElapsedMS  float64 `json:"elapsed_ms"`
	FirstMS    float64 `json:"first_byte_ms"`
	Mbps       float64 `json:"delivered_mbps"`
	Exact      bool    `json:"byte_match"`
}

func measure(sample, codec string, payload []byte, source, down int) (measurement, error) {
	m := measurement{Sample: sample, Codec: codec, Bytes: len(payload), SourceMbps: source, DownMbps: down}
	origin, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return m, e
	}
	defer origin.Close()
	proxy, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return m, e
	}
	defer proxy.Close()
	a, b, e := transport.NewPair()
	if e != nil {
		return m, e
	}
	sc := transport.Config{Tag: "bench", Carrier: "tls", Network: "tcp", Mode: "server", Listen: "127.0.0.1:0", Target: origin.Addr().String(), Compression: codec, Identity: a, MaxSessions: 1}
	server, e := transport.Start(sc)
	if e != nil {
		return m, e
	}
	defer server.Close()
	cc := sc
	cc.Mode, cc.Target, cc.Identity = "client", proxy.Addr().String(), b
	client, e := transport.Start(cc)
	if e != nil {
		return m, e
	}
	defer client.Close()
	timeout := 15*time.Second + time.Duration(len(payload))*8000/time.Duration(min(source, down))
	go func() {
		conn, err := origin.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(timeout))
		send := pacer{rate: source, dst: conn}
		for offset := 0; offset < len(payload); {
			chunk := payload[offset:min(offset+32768, len(payload))]
			n, err := send.Write(chunk)
			if err != nil {
				return
			}
			offset += n
		}
	}()
	link := pacer{rate: down}
	go func() {
		left, err := proxy.Accept()
		if err != nil {
			return
		}
		defer left.Close()
		right, err := net.DialTimeout("tcp", server.Addr(), 3*time.Second)
		if err != nil {
			return
		}
		defer right.Close()
		left.SetDeadline(time.Now().Add(timeout))
		right.SetDeadline(time.Now().Add(timeout))
		link.dst = left
		go func() { io.Copy(right, left); right.(*net.TCPConn).CloseWrite() }()
		io.Copy(&link, right)
	}()
	buf := make([]byte, len(payload))
	start := time.Now()
	dst, e := net.DialTimeout("tcp", client.Addr(), time.Second*3)
	if e != nil {
		return m, e
	}
	defer dst.Close()
	dst.SetDeadline(start.Add(timeout))
	if _, e = io.ReadFull(dst, buf[:1]); e != nil {
		return m, e
	}
	m.FirstMS = float64(time.Since(start)) / 1e6
	if _, e = io.ReadFull(dst, buf[1:]); e != nil {
		return m, e
	}
	elapsed := time.Since(start)
	m.ElapsedMS = float64(elapsed) / 1e6
	m.Mbps = float64(len(payload)) * 8 / elapsed.Seconds() / 1e6
	m.TLSBytes = link.bytes.Load()
	m.Exact = bytes.Equal(payload, buf)
	if !m.Exact {
		return m, errors.New("receiver payload mismatch")
	}
	return m, nil
}

func bench(args []string) error {
	f := flag.NewFlagSet("bench", flag.ContinueOnError)
	down := f.Int("mbps", 10, "downstream TLS rate in Mbps")
	source := f.Int("source-mbps", 100, "source rate in Mbps")
	size := f.Int("mib", 2, "payload size per sample in MiB")
	kind := f.String("sample", "", "log, mixed, alternating or random")
	compression := f.String("compression", "auto", "auto, s2 or zstd versus raw")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *size < 1 || *size > 32 || *down < 1 || *down > 10000 || *source < 1 || *source > 10000 {
		return errors.New("expected rates 1–10000 Mbps and 1–32 MiB")
	}
	samples := []string{"log", "mixed", "random"}
	switch *kind {
	case "":
	case "log", "mixed", "random", "alternating":
		samples = []string{*kind}
	default:
		return errors.New("expected log, mixed, alternating or random")
	}
	if *compression != "auto" && *compression != "s2" && *compression != "zstd" {
		return errors.New("expected auto, s2 or zstd")
	}
	data := make([]byte, *size<<20)
	for _, sample := range samples {
		if sample != "random" {
			for i := 0; i < len(data); {
				line := fmt.Sprintf("sensor=%05d event=update result=accepted region=local quantity=%04d interval=60ms\n", i/80, (i/80)%803)
				i += copy(data[i:], line)
			}
		}
		switch sample {
		case "mixed":
			for i := 0; i < len(data); i += 512 {
				rand.Read(data[i : i+240])
			}
		case "alternating":
			for i := 0; i < len(data); i += 65536 {
				rand.Read(data[i : i+32768])
			}
		case "random":
			rand.Read(data)
		}
		for _, codec := range []string{"off", *compression} {
			m, e := measure(sample, codec, data, *source, *down)
			if e != nil {
				return e
			}
			if e = json.NewEncoder(os.Stdout).Encode(m); e != nil {
				return e
			}
		}
	}
	return nil
}

// estimate reads the selected file once into a bounded local sample. Unlike
// bench with generated data it never passes user content to a listener.
func estimate(args []string) error {
	f := flag.NewFlagSet("estimate", flag.ContinueOnError)
	file := f.String("file", "", "regular local file")
	size := f.Int("mib", 4, "maximum sample size in MiB")
	rate := f.Int("mbps", 10, "downstream Mbps for the estimated upper bound")
	pad := f.Int("padding", 0, "record alignment in bytes")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *size < 1 || *size > 32 || *rate < 1 || *rate > 10000 || *file == "" {
		return errors.New("expected -file, 1–32 MiB and 1–10000 Mbps")
	}
	switch *pad {
	case 0, 128, 512, 1024, 4096:
	default:
		return errors.New("invalid padding")
	}
	info, err := os.Stat(*file)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("select a non-empty regular file")
	}
	in, err := os.Open(*file)
	if err != nil {
		return errors.New("could not read file")
	}
	defer in.Close()
	sample, err := io.ReadAll(io.LimitReader(in, int64(*size)<<20))
	if err != nil || len(sample) == 0 {
		return errors.New("no sample available")
	}
	for _, codec := range []string{"off", "s2", "zstd", "auto"} {
		start := time.Now()
		totals, err := transport.Measure(bytes.NewReader(sample), codec, *pad)
		if err != nil {
			return err
		}
		err = json.NewEncoder(os.Stdout).Encode(struct {
			Codec string `json:"codec"`
			transport.Traffic
			SampleMS  float64 `json:"encode_ms"`
			UpperMbps float64 `json:"estimated_max_mbps_before_network_overhead"`
		}{codec, totals, float64(time.Since(start)) / 1e6, float64(*rate) * float64(totals.Plain) / float64(totals.Framed)})
		if err != nil {
			return err
		}
	}
	return nil
}

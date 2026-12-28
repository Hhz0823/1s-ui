// Package transport implements 1S-Link. It frames application bytes inside
// authenticated TLS or QUIC streams. Each block is compressed independently.
package transport

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
)

const (
	rawBlock byte = iota
	s2Block
	zstdBlock
	finish
	maxBlock  = 65507 // largest ordinary IPv4 UDP payload
	headerLen = 7
	maxPad    = 4095
)

var errFrame = errors.New("invalid 1S-Link frame")

// The library bounds concurrent EncodeAll / DecodeAll work. No stream or
// dictionary spans flows, directions, or records.
var encoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderConcurrency(min(runtime.GOMAXPROCS(0), 4)), zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithWindowSize(65536), zstd.WithEncoderCRC(false))
})
var decoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(min(runtime.GOMAXPROCS(0), 4)), zstd.WithDecoderLowmem(true),
		zstd.WithDecoderMaxMemory(65536), zstd.WithDecoderMaxWindow(65536), zstd.WithDecodeAllCapLimit(true))
})

type counters struct {
	plain, framed, compressed, raw, s2, zstd, padding atomic.Uint64
}
type Traffic struct {
	Plain      uint64 `json:"plain"`
	Framed     uint64 `json:"framed"`
	Compressed uint64 `json:"compressed"`
	Raw        uint64 `json:"raw"`
	S2         uint64 `json:"s2"`
	Zstd       uint64 `json:"zstd"`
	Padding    uint64 `json:"padding"`
}

func (c *counters) stats() Traffic {
	return Traffic{Plain: c.plain.Load(), Framed: c.framed.Load(), Compressed: c.compressed.Load(), Raw: c.raw.Load(), S2: c.s2.Load(), Zstd: c.zstd.Load(), Padding: c.padding.Load()}
}
func (c *counters) account(n, total, pad int, kind byte) {
	if pad > 0 {
		c.padding.Add(uint64(pad))
	}
	c.plain.Add(uint64(n))
	c.framed.Add(uint64(total))
	if kind == rawBlock {
		c.raw.Add(1)
	} else {
		c.compressed.Add(1)
		if kind == s2Block {
			c.s2.Add(1)
		} else {
			c.zstd.Add(1)
		}
	}
}

// In auto mode, use S2's cheap estimate after an incompressible record.
// Still try Zstd every eighth record so a false negative cannot lock it out.
type writer struct {
	random    bool
	mode      string
	pad, skip int
	scratch   []byte
}

// The reader leaves space for the header and padding. Raw frames go directly
// to the wire, and only a successfully compressed block needs a copy.
func (w *writer) encode(frame []byte) ([]byte, error) {
	if len(frame) < headerLen || len(frame) > headerLen+maxBlock {
		return nil, errFrame
	}
	p := frame[headerLen:]
	kind, body := rawBlock, p
	if w.skip > 0 && len(p) >= 2048 && s2.EstimateBlockSize(p) < 0 {
		w.skip--
	} else if len(p) >= 128 && w.mode != "off" {
		var out []byte
		switch w.mode {
		case "s2":
			out = s2.Encode(w.scratch[:0], p)
			kind = s2Block
		case "auto", "zstd":
			if w.mode == "auto" && len(p) < 2048 {
				out = s2.Encode(w.scratch[:0], p)
				kind = s2Block
			} else {
				enc, err := encoder()
				if err != nil {
					return nil, err
				}
				out = enc.EncodeAll(p, w.scratch[:0])
				kind = zstdBlock
			}
		default:
			return nil, errors.New("unknown compression")
		}
		w.scratch = out
		if len(out)+8 < len(p) {
			body = out
			w.skip = 0
		} else {
			kind = rawBlock
			if w.mode == "auto" && len(p) >= 2048 {
				w.skip = 7
			}
		}
	}
	pad := 0
	if w.pad > 0 && w.random {
		var v [2]byte
		rand.Read(v[:])
		pad = int(binary.BigEndian.Uint16(v[:])) % w.pad
	} else if w.pad > 0 {
		pad = (w.pad - (headerLen+len(body))%w.pad) % w.pad
	}
	size := headerLen + len(body) + pad
	if cap(frame) < size {
		return nil, errFrame
	}
	b := frame[:size]
	b[0] = kind
	binary.BigEndian.PutUint16(b[1:], uint16(len(p)))
	binary.BigEndian.PutUint16(b[3:], uint16(len(body)))
	binary.BigEndian.PutUint16(b[5:], uint16(pad))
	if kind != rawBlock {
		copy(b[headerLen:], body)
	}
	clear(b[headerLen+len(body):])
	return b, nil
}

func writeRecord(dst io.Writer, p []byte) error {
	n, err := dst.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}

type sendBuffers struct {
	frame, compressed []byte
}

func sendPool(size int) *sync.Pool {
	return &sync.Pool{New: func() any {
		return &sendBuffers{frame: make([]byte, headerLen+size+maxPad)}
	}}
}

var tcpFrames = sendPool(32768)
var udpFrames = sendPool(maxBlock + 1)

func (w *writer) send(dst io.Writer, src io.Reader, udp bool, c *counters, touch func()) error {
	pool := tcpFrames
	if udp {
		pool = udpFrames
	}
	storage := pool.Get().(*sendBuffers)
	buf := storage.frame
	if w.mode != "off" {
		w.scratch = storage.compressed
	}
	defer func() {
		// A reusable buffer must not carry one connection's data into another.
		clear(buf)
		if cap(w.scratch) != 0 {
			clear(w.scratch[:cap(w.scratch)])
			storage.compressed = w.scratch[:0]
			w.scratch = nil
		}
		pool.Put(storage)
	}()
	end := len(buf) - maxPad
	for {
		n, err := src.Read(buf[headerLen:end:end])
		if n > 0 || (udp && err == nil) {
			if n > maxBlock {
				return errFrame
			}
			frame, e := w.encode(buf[:headerLen+n])
			if e != nil {
				return e
			}
			if e = writeRecord(dst, frame); e != nil {
				return e
			}
			c.account(n, len(frame), int(binary.BigEndian.Uint16(frame[5:7])), frame[0])
			touch()
		}
		if err != nil {
			if err == io.EOF && !udp {
				return writeRecord(dst, []byte{finish, 0, 0, 0, 0, 0, 0})
			}
			return err
		}
	}
}

func receive(dst io.Writer, src io.Reader, udp bool, c *counters, touch func()) error {
	var h [headerLen]byte
	var buf, plain []byte
	for {
		if _, err := io.ReadFull(src, h[:]); err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		kind := h[0]
		size := int(binary.BigEndian.Uint16(h[1:]))
		packed := int(binary.BigEndian.Uint16(h[3:]))
		pad := int(binary.BigEndian.Uint16(h[5:]))
		if kind == finish && size+packed+pad == 0 && !udp {
			if tcp, ok := dst.(*net.TCPConn); ok {
				return tcp.CloseWrite()
			}
			return nil
		}
		if kind >= finish || size > maxBlock || (!udp && size == 0) || packed > size || pad > maxPad ||
			(kind == rawBlock && packed != size) || (kind != rawBlock && (packed == 0 || packed >= size)) {
			return errFrame
		}
		if cap(buf) < packed+pad {
			buf = make([]byte, packed+pad)
		}
		if _, err := io.ReadFull(src, buf[:packed+pad]); err != nil {
			return err
		}
		body := buf[:packed]
		if kind != rawBlock {
			if cap(plain) < size {
				plain = make([]byte, size)
			}
			var err error
			if kind == s2Block {
				n, e := s2.DecodedLen(body)
				if e != nil || n != size {
					return errFrame
				}
				body, err = s2.Decode(plain[:0:size], body)
			} else {
				dec, e := decoder()
				if e != nil {
					return e
				}
				body, err = dec.DecodeAll(body, plain[:0:size])
			}
			if err != nil || len(body) != size {
				return errFrame
			}
		}
		if err := writeRecord(dst, body); err != nil {
			return err
		}
		c.account(size, headerLen+packed+pad, pad, kind)
		touch()
	}
}

// Measure encodes local input using exactly the same TCP framing and
// compression decisions as a live stream. No sockets or output files.
func Measure(src io.Reader, mode string, padding int) (Traffic, error) {
	switch mode {
	case "auto", "s2", "zstd", "off":
	default:
		return Traffic{}, errors.New("invalid compression")
	}
	if padding < 0 || padding > maxPad+1 {
		return Traffic{}, errors.New("invalid padding")
	}
	var totals counters
	w := writer{mode: mode, pad: padding}
	err := w.send(io.Discard, src, false, &totals, func() {})
	return totals.stats(), err
}

package transport

import (
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"testing"
)

// Include the initial allocation and the end record for every flow.
func BenchmarkFrameWrite(b *testing.B) {
	for _, size := range []int{4 << 10, 1 << 20} {
		data := make([]byte, size)
		rng := rand.New(rand.NewPCG(1, 2))
		for i := range data {
			data[i] = byte(rng.Uint64())
		}
		for _, mode := range []string{"off", "auto"} {
			b.Run(fmt.Sprintf("%s/%dKiB", mode, size>>10), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(size))
				for b.Loop() {
					w := writer{mode: mode}
					if e := w.send(io.Discard, bytes.NewReader(data), false, &counters{}, func() {}); e != nil {
						b.Fatal(e)
					}
				}
			})
		}
	}
}

func BenchmarkParallelCompression(b *testing.B) {
	data := bytes.Repeat([]byte("event: link opened\n"), 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := Measure(bytes.NewReader(data), "auto", 0); err != nil {
				b.Fatal(err)
			}
		}
	})
}

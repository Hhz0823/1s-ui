package xengine

import (
	"io"
	"sync/atomic"
)

// Slot belongs to one running pair, not to the process. New connections
// immediately observe a stopped or replaced Xray.
type Slot = atomic.Pointer[Runtime]

type Runtime struct {
	io.Closer
	active map[string]*atomic.Int64
}

// Only current dispatches, never a destination, credential or client record.
func (r *Runtime) RouteCounts() map[string]int {
	if r == nil {
		return nil
	}
	counts := make(map[string]int, len(r.active))
	for tag, n := range r.active {
		counts[tag] = int(n.Load())
	}
	return counts
}

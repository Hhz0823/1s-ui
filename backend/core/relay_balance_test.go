package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
)

type relayTestOutbound struct{ adapter.Outbound }

func (relayTestOutbound) Network() []string { return []string{"tcp"} }
func TestRelayCapacityAndRTT(t *testing.T) {
	load := &relayLoad{counts: map[uint]int{}}
	makeGroup := func(prefix string) *relayBalance {
		b := &relayBalance{load: load, history: urltest.NewHistoryStorage(), opt: RelayBalanceOptions{Limit: 1, Interval: 10}}
		for i, p := range []RelayCandidate{{Tag: prefix + "slow", Relay: 2}, {Tag: prefix + "quick", Relay: 1}, {Tag: prefix + "alternate", Relay: 1}} {
			b.opt.Paths = append(b.opt.Paths, p)
			b.paths = append(b.paths, relayTestOutbound{})
			b.history.StoreURLTestHistory(p.Tag, &adapter.URLTestHistory{Time: time.Now(), Delay: []uint16{90, 20, 30}[i]})
		}
		return b
	}
	a, b := makeGroup("landing-a-"), makeGroup("landing-b-")
	_, id, free := a.reserve("tcp", nil)
	if id != 1 {
		t.Fatal("fastest full chain was not selected")
	}
	_, id, free2 := b.reserve("tcp", nil)
	if id != 2 {
		t.Fatal("caps must span protocols and landings")
	}
	if node, _, _ := a.reserve("tcp", nil); node != nil {
		t.Fatal("admitted above cap")
	}
	free()
	free()
	free2()
	for _, p := range a.opt.Paths {
		a.history.StoreURLTestHistory(p.Tag, &adapter.URLTestHistory{Time: time.Now().Add(-time.Hour), Delay: 1})
	}
	if node, _, _ := a.reserve("tcp", nil); node != nil {
		t.Fatal("stale path selected")
	}
	if node, _, _ := b.reserve("udp", nil); node != nil {
		t.Fatal("incompatible UDP path selected")
	}
	var wg sync.WaitGroup
	hold := make(chan struct{})
	acquired := make(chan uint, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, id, r := b.reserve("tcp", nil)
			acquired <- id
			<-hold
			if r != nil {
				r()
			}
		}()
	}
	counts := map[uint]int{}
	for i := 0; i < 64; i++ {
		counts[<-acquired]++
	}
	close(hold)
	wg.Wait()
	if counts[1] != 1 || counts[2] != 1 || counts[0] != 62 {
		t.Fatalf("concurrent reservation crossed capacity: %v", counts)
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, _, release := b.reserve("tcp", nil)
	packet := &relayPacket{pc, release}
	_ = packet.Close()
	_ = packet.Close()
	if load.counts[1] != 0 {
		t.Fatal("packet closure did not release the reservation exactly once")
	}
}

type namedTestRelay struct {
	relayTestOutbound
	tag string
}

func (p namedTestRelay) Tag() string { return p.tag }

func TestRelayFailoverAcrossConnections(t *testing.T) {
	b := &relayBalance{
		load:    &relayLoad{counts: map[uint]int{}},
		history: urltest.NewHistoryStorage(),
		opt:     RelayBalanceOptions{Limit: 1, Interval: 60},
		check:   make(chan struct{}, 1),
	}
	for i, name := range []string{"fast", "backup"} {
		b.opt.Paths = append(b.opt.Paths, RelayCandidate{Tag: name, Relay: uint(i + 1)})
		b.paths = append(b.paths, namedTestRelay{tag: name})
		b.history.StoreURLTestHistory(name, &adapter.URLTestHistory{Time: time.Now(), Delay: uint16(10 + i*20)})
	}
	var attempts []string
	dial := func(o adapter.Outbound) (string, error) {
		attempts = append(attempts, o.Tag())
		if o.Tag() == "fast" {
			return "", errors.New("relay down")
		}
		return o.Tag(), nil
	}
	for i := 0; i < 3; i++ {
		name, err := relayDial(context.Background(), b, "tcp", dial, func(s string, release func()) string { release(); return s })
		if err != nil || name != "backup" {
			t.Fatalf("connection %d: %q, %v", i, name, err)
		}
	}
	if got := fmt.Sprint(attempts); got != "[fast backup backup backup]" || len(b.check) != 1 {
		t.Fatalf("attempts %s, queued probes %d", got, len(b.check))
	}
	if b.load.counts[1] != 0 || b.load.counts[2] != 0 {
		t.Fatal("leaked capacity")
	}
}

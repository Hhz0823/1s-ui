package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const networkGuardKey = "networkGuard.v1"

type GuardPolicy struct {
	WebRPS    int      `json:"web_rps"`
	UDPPorts  []uint16 `json:"udp_ports"`
	PerSource int      `json:"per_source"`
	Total     int      `json:"total"`
}
type GuardRequest struct {
	Action   string      `json:"action"`
	Policy   GuardPolicy `json:"policy"`
	Revision uint64      `json:"revision"`
}
type GuardState struct {
	Policy   GuardPolicy `json:"policy"`
	Revision uint64      `json:"revision"`
	Blocked  uint64      `json:"blocked"`
	NFT      bool        `json:"nft"`
	UDPError string      `json:"udp_error,omitempty"`
	Preview  string      `json:"preview,omitempty"`
}

var guardMu sync.Mutex
var guardState GuardState
var webGuard atomic.Pointer[requestGuard]

type requestGuard struct {
	mu       sync.Mutex
	rps      int
	clients  map[netip.Addr]*rate.Limiter
	overflow *rate.Limiter
	blocked  atomic.Uint64
}

func newRequestGuard(rps int) *requestGuard {
	if rps == 0 {
		return nil
	}
	return &requestGuard{rps: rps, clients: make(map[netip.Addr]*rate.Limiter), overflow: rate.NewLimiter(rate.Limit(rps), rps*3)}
}

func (g *requestGuard) allow(ip netip.Addr, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	lim := g.clients[ip]
	if lim == nil {
		// Bound memory and share a bucket on overflow rather than evict active clients.
		if len(g.clients) >= 16384 {
			lim = g.overflow
		} else {
			lim = rate.NewLimiter(rate.Limit(g.rps), max(60, g.rps*3))
			g.clients[ip] = lim
		}
	}
	if lim.AllowN(now, 1) {
		return true
	}
	g.blocked.Add(1)
	return false
}

func cfNetwork(ip net.IP) bool {
	for _, cidr := range cloudflareNetworks {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func requestPeer(r *http.Request) netip.Addr {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip, _ := netip.ParseAddr(host)
	if h := r.Header.Get("CF-Connecting-IP"); h != "" && cfNetwork(ip.AsSlice()) {
		if client, err := netip.ParseAddr(h); err == nil && client.Zone() == "" {
			return client.Unmap()
		}
	}
	return ip.Unmap()
}

// Limit before creating sessions or compressing a response. Never trust forwarded
// addresses from arbitrary peers. The local control socket has a separate server.
func GuardHTTP(c *gin.Context) {
	if g := webGuard.Load(); g != nil && !g.allow(requestPeer(c.Request), time.Now()) {
		c.Header("Retry-After", "1")
		c.AbortWithStatus(http.StatusTooManyRequests)
		return
	}
	c.Next()
}

func readNetworkSetting(key string, dst any) error {
	saved, err := (&SettingService{}).getSetting(key)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(saved.Value), dst)
}

func (p *GuardPolicy) validate() error {
	if p.WebRPS < 0 || p.WebRPS > 10000 || len(p.UDPPorts) > 64 {
		return errors.New("invalid HTTP rate or too many UDP ports")
	}
	if len(p.UDPPorts) == 0 {
		p.Total = 0
		p.PerSource = 0
		return nil
	}
	if p.PerSource < 1 || p.Total < p.PerSource || p.Total > 10000000 {
		return errors.New("require 1 <= UDP per-source <= total <= 10000000")
	}
	slices.Sort(p.UDPPorts)
	p.UDPPorts = slices.Compact(p.UDPPorts)
	if p.UDPPorts[0] == 0 {
		return errors.New("invalid UDP port")
	}
	return nil
}

// One atomic nft transaction. No shell, no modifications to other tables or TCP.
func guardRules(p GuardPolicy) string {
	const reset = "add table inet sui_guard_v1\ndelete table inet sui_guard_v1\n"
	if len(p.UDPPorts) == 0 {
		return reset
	}
	ports := make([]string, len(p.UDPPorts))
	for i, n := range p.UDPPorts {
		ports[i] = strconv.Itoa(int(n))
	}
	return reset + fmt.Sprintf(`table inet sui_guard_v1 {
 set sources4 { type ipv4_addr; flags dynamic,timeout; timeout 30s; size 16384; }
 set sources6 { type ipv6_addr; flags dynamic,timeout; timeout 30s; size 16384; }
 chain protected_udp {
  limit rate over %d/second burst %d packets counter drop
  update @sources4 { ip saddr limit rate over %d/second burst %d packets } counter drop
  update @sources6 { ip6 saddr limit rate over %d/second burst %d packets } counter drop
 }
 chain input {
  type filter hook input priority -10; policy accept;
  iifname "lo" return
  ct direction reply return
  udp dport { %s } jump protected_udp
 }
}
`, p.Total, p.Total, p.PerSource, p.PerSource, p.PerSource, p.PerSource, strings.Join(ports, ", "))
}

func nftAvailable() bool {
	_, err := exec.LookPath("nft")
	return runtime.GOOS == "linux" && err == nil
}

func runGuardRules(rules string, check bool) error {
	if !nftAvailable() {
		return errors.New("UDP protection requires Linux, nftables and CAP_NET_ADMIN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	args := []string{"-f", "-"}
	if check {
		args = append([]string{"-c"}, args...)
	}
	cmd := exec.CommandContext(ctx, "nft", args...)
	cmd.Stdin = strings.NewReader(rules)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("nft: %w: %.320s", err, stderr.String())
	}
	return nil
}

func LocalGuard(r GuardRequest) (GuardState, error) {
	guardMu.Lock()
	defer guardMu.Unlock()
	state := guardState
	state.NFT = nftAvailable()
	if g := webGuard.Load(); g != nil {
		state.Blocked = g.blocked.Load()
	}
	if r.Action == "status" {
		return state, nil
	}
	if r.Action != "preview" && r.Action != "apply" {
		return state, errors.New("unknown protection operation")
	}
	if err := r.Policy.validate(); err != nil {
		return state, err
	}
	if r.Action == "apply" && r.Revision != state.Revision {
		return state, errors.New("policy changed, preview again")
	}
	udp := len(state.Policy.UDPPorts) > 0 || len(r.Policy.UDPPorts) > 0
	if udp {
		state.Preview = guardRules(r.Policy)
		if err := runGuardRules(state.Preview, true); err != nil {
			return state, err
		}
	}
	if r.Action == "preview" {
		return state, nil
	}
	next := GuardState{Policy: r.Policy, Revision: state.Revision + 1}
	data, err := json.Marshal(next)
	if err != nil {
		return state, err
	}
	if udp {
		if err = runGuardRules(state.Preview, false); err != nil {
			return state, err
		}
	}
	if err = (&SettingService{}).saveSetting(networkGuardKey, string(data)); err != nil {
		if udp {
			if rollback := runGuardRules(guardRules(state.Policy), false); rollback != nil {
				guardState.UDPError = rollback.Error()
				return state, errors.Join(err, rollback)
			}
		}
		return state, err
	}
	guardState = next
	if state.Policy.WebRPS != next.Policy.WebRPS {
		webGuard.Store(newRequestGuard(next.Policy.WebRPS))
	} else {
		next.Blocked = state.Blocked
	}
	next.NFT = state.NFT
	return next, nil
}

func StartNetworkCenter(ctx context.Context) {
	guardMu.Lock()
	var state GuardState
	if err := readNetworkSetting(networkGuardKey, &state); err != nil {
		logger.Warning("load network protection: ", err)
	} else if err = state.Policy.validate(); err != nil {
		logger.Warning("invalid network protection: ", err)
	} else {
		guardState = GuardState{Revision: state.Revision, Policy: state.Policy}
		webGuard.Store(newRequestGuard(state.Policy.WebRPS))
		if len(state.Policy.UDPPorts) > 0 {
			if err = runGuardRules(guardRules(state.Policy), false); err != nil {
				guardState.UDPError = err.Error()
				logger.Warning("restore UDP protection: ", err)
			}
		}
	}
	guardMu.Unlock()
	startEdgeServices(ctx)
	startHostTuning()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				sdwanTuningMu.Lock()
				if ctx.Err() == nil {
					checkHostTuningLocked(now)
				}
				sdwanTuningMu.Unlock()
				if g := webGuard.Load(); g != nil {
					g.mu.Lock()
					for ip, lim := range g.clients {
						if lim.TokensAt(now) >= float64(lim.Burst()) {
							delete(g.clients, ip)
						}
					}
					g.mu.Unlock()
				}
			}
		}
	}()
}

package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/logger"
	"golang.org/x/net/ipv4"
)

const networkEdgeKey = "networkEdge.v1"
const lanGroup = "239.255.83.49:38659"
const announcement = "1S-UI/1 "

type EdgeOptions struct {
	LAN      bool     `json:"lan"`
	Mainland bool     `json:"mainland,omitempty"`
	Probes   []uint   `json:"probes,omitempty"`
	Targets  []string `json:"targets"`
}
type LANPeer struct {
	Address string `json:"address"`
	Seen    int64  `json:"seen"`
}
type EdgeState struct {
	Options   EdgeOptions  `json:"options"`
	Peers     []LANPeer    `json:"peers"`
	LANError  string       `json:"lan_error,omitempty"`
	Listening int          `json:"listening"`
	Results   []EdgeResult `json:"results"`
	Testing   bool         `json:"testing"`
}

var edgeMu sync.RWMutex
var edgeState EdgeState
var edgeRoot context.Context
var edgeCancel context.CancelFunc
var edgeRun context.Context

func startEdgeServices(ctx context.Context) {
	var options EdgeOptions
	if err := readNetworkSetting(networkEdgeKey, &options); err != nil {
		logger.Warning("network edge settings: ", err)
		options = EdgeOptions{}
	}
	edgeMu.Lock()
	defer edgeMu.Unlock()
	edgeRoot = ctx
	restartEdge(options)
}

func ReadEdges() EdgeState {
	edgeMu.RLock()
	defer edgeMu.RUnlock()
	state := edgeState
	state.Peers = nil
	for _, p := range edgeState.Peers {
		if time.Now().Unix()-p.Seen < 35 {
			state.Peers = append(state.Peers, p)
		}
	}
	return state
}

func SaveEdges(options EdgeOptions) error {
	if len(options.Targets) > 8 {
		return errors.New("select up to 8 CDN domain/port pairs")
	}
	if !options.Mainland || len(options.Targets) == 0 {
		options.Probes = nil
		options.Mainland = false
	} else {
		slices.Sort(options.Probes)
		options.Probes = slices.Compact(options.Probes)
		if len(options.Probes) < 1 || len(options.Probes) > 3 {
			return errors.New("select one to three mainland probes")
		}
		for _, id := range options.Probes {
			if id != 0 && !readyEdgeProbe(id) {
				return errors.New("mainland measurement requires an online managed WSS panel with network.edge.v1")
			}
		}
	}
	sort.Strings(options.Targets)
	options.Targets = slices.Compact(options.Targets)
	if len(options.Targets) != 0 {
		available, err := CDNTargets()
		if err != nil {
			return err
		}
		for _, target := range options.Targets {
			if !slices.Contains(available, target) {
				return errors.New("CDN target is not a configured TLS node")
			}
		}
	}
	data, err := json.Marshal(options)
	if err != nil {
		return err
	}
	edgeMu.Lock()
	defer edgeMu.Unlock()
	if edgeRoot == nil || edgeRoot.Err() != nil {
		return errors.New("network service not running")
	}
	if options.LAN == edgeState.Options.LAN && options.Mainland == edgeState.Options.Mainland && slices.Equal(options.Probes, edgeState.Options.Probes) && slices.Equal(options.Targets, edgeState.Options.Targets) && edgeState.LANError == "" {
		return nil
	}
	if err = (&SettingService{}).saveSetting(networkEdgeKey, string(data)); err != nil {
		return err
	}
	restartEdge(options)
	return nil
}

func restartEdge(options EdgeOptions) {
	if edgeCancel != nil {
		edgeCancel()
	}
	edgeRun, edgeCancel = context.WithCancel(edgeRoot)
	edgeState = EdgeState{Options: options}
	if options.LAN {
		go announceLAN(edgeRun)
	}
	if len(options.Targets) > 0 {
		edgeState.Testing = true
		go runCF(edgeRun, options)
	}
}

func RetestEdges() error {
	edgeMu.Lock()
	defer edgeMu.Unlock()
	if edgeRun == nil || edgeRun.Err() != nil || len(edgeState.Options.Targets) == 0 {
		return errors.New("save at least one CDN domain first")
	}
	if edgeState.Testing {
		return nil
	}
	for _, r := range edgeState.Results {
		if time.Now().Unix()-r.At < 30 {
			return errors.New("wait 30 seconds before another check")
		}
	}
	edgeState.Testing = true
	go testCF(edgeRun, edgeState.Options)
	return nil
}

// A beacon is only a hint for the enrollment dialog, never proof of identity.
// The sender cannot supply a URL or a different IP. No packets are sent to peers.
func parseBeacon(raw string, source net.IP, subnet *net.IPNet) string {
	if !source.IsPrivate() || !subnet.Contains(source) || source.Equal(subnet.IP) || !strings.HasPrefix(raw, announcement) {
		return ""
	}
	port, err := strconv.ParseUint(strings.TrimPrefix(raw, announcement), 10, 16)
	if err != nil || port == 0 {
		return ""
	}
	return net.JoinHostPort(source.String(), strconv.Itoa(int(port)))
}

func recordPeer(ctx context.Context, address string) {
	edgeMu.Lock()
	defer edgeMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	now := time.Now().Unix()
	edgeState.Peers = slices.DeleteFunc(edgeState.Peers, func(p LANPeer) bool { return now-p.Seen >= 35 || p.Address == address })
	if len(edgeState.Peers) < 128 {
		edgeState.Peers = append(edgeState.Peers, LANPeer{address, now})
	}
}

func announceLAN(ctx context.Context) {
	panel, err := (&SettingService{}).PanelListenAddress()
	host, port, _ := net.SplitHostPort(panel)
	group, _ := net.ResolveUDPAddr("udp4", lanGroup)
	interfaces, listErr := net.Interfaces()
	count := 0
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, address := range addrs {
			subnet, ok := address.(*net.IPNet)
			if !ok || subnet.IP.To4() == nil || !subnet.IP.IsPrivate() {
				continue
			}
			conn, joinErr := net.ListenMulticastUDP("udp4", &iface, group)
			if joinErr != nil {
				err = joinErr
				continue
			}
			packet := ipv4.NewPacketConn(conn)
			if e := packet.SetMulticastInterface(&iface); e != nil {
				conn.Close()
				err = e
				continue
			}
			if e := packet.SetMulticastTTL(1); e != nil {
				conn.Close()
				err = e
				continue
			}
			count++
			send := port != "" && (host == "" || net.ParseIP(host).IsUnspecified() || subnet.IP.Equal(net.ParseIP(host)))
			go listenLAN(ctx, conn, group, subnet, port, send)
			break
		}
	}
	edgeMu.Lock()
	defer edgeMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	edgeState.Listening = count
	if err != nil {
		edgeState.LANError = err.Error()
	} else if listErr != nil {
		edgeState.LANError = listErr.Error()
	} else if count == 0 {
		edgeState.LANError = "no private IPv4 multicast interface"
	}
}

func listenLAN(ctx context.Context, conn *net.UDPConn, group *net.UDPAddr, subnet *net.IPNet, port string, send bool) {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	var buf [64]byte
	for ctx.Err() == nil {
		if send {
			if _, err := conn.WriteToUDP([]byte(announcement+port), group); err != nil {
				edgeMu.Lock()
				if ctx.Err() == nil {
					edgeState.LANError = err.Error()
				}
				edgeMu.Unlock()
			}
		}
		deadline := time.Now().Add(10 * time.Second)
		conn.SetReadDeadline(deadline)
		for time.Now().Before(deadline) {
			n, src, err := conn.ReadFromUDP(buf[:])
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					break
				}
				return
			}
			if addr := parseBeacon(string(buf[:n]), src.IP, subnet); addr != "" {
				recordPeer(ctx, addr)
			}
		}
	}
}

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/proxyprobe"
)

// These are projections, never raw agent reports, outbound options or relay exports.
type TopologyNode struct {
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Protocol string  `json:"protocol,omitempty"`
	ServerID uint    `json:"server_id,omitempty"`
	Region   string  `json:"region,omitempty"`
	Group    string  `json:"group,omitempty"`
	Online   bool    `json:"online,omitempty"`
	Managed  bool    `json:"managed,omitempty"`
	CPU      float64 `json:"cpu,omitempty"`
	Memory   float64 `json:"memory,omitempty"`
	LastSeen int64   `json:"last_seen,omitempty"`
}
type TopologyPath struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Nodes       []string `json:"nodes"`
	State       string   `json:"state"`
	Family      string   `json:"family,omitempty"`
	Group       string   `json:"group,omitempty"`
	RTT         int64    `json:"rtt_ms,omitempty"`
	EntryRTT    int64    `json:"entry_rtt_ms,omitempty"`
	ExitRTT     int64    `json:"exit_rtt_ms,omitempty"`
	ConnectMS   *int64   `json:"connect_ms,omitempty"`
	At          int64    `json:"at,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Active      *int     `json:"active,omitempty"`
	EntryActive *int     `json:"entry_active,omitempty"`
	Probes      int      `json:"probes,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}
type TopologyEdge struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	From string `json:"from"`
	To   string `json:"to"`
}
type Topology struct {
	SampledAt int64                   `json:"sampled_at"`
	Nodes     map[string]TopologyNode `json:"nodes"`
	Paths     []TopologyPath          `json:"paths"`
	Edges     []TopologyEdge          `json:"edges"`
	Overlay   *TopologyOverlay        `json:"overlay,omitempty"`
}

func newTopology() *Topology {
	return &Topology{SampledAt: time.Now().Unix(), Nodes: map[string]TopologyNode{}, Paths: []TopologyPath{}, Edges: []TopologyEdge{}}
}
func agentID(id uint) string { return fmt.Sprintf("server:%d", id) }

// Preserve path identity on BOTH legs. Two entries sharing a relay can never
// exchange their exits when a client expands the graph.
func (g *Topology) add(p TopologyPath) {
	g.Paths = append(g.Paths, p)
	for i := 1; i < len(p.Nodes); i++ {
		g.Edges = append(g.Edges, TopologyEdge{fmt.Sprintf("%s/%d", p.ID, i), p.ID, p.Nodes[i-1], p.Nodes[i]})
	}
}

func (s *SdwanService) Topology() (*Topology, error) {
	mode, err := (&SettingService{}).GetControllerModeStatus()
	if err != nil {
		return nil, err
	}
	g := newTopology()
	g.Overlay, err = readTopologyOverlay(mode.Profile)
	if err != nil {
		return nil, err
	}
	g.Nodes["local"] = TopologyNode{Kind: "local", Online: true}
	if mode.Enabled {
		nodes, err := s.nodes()
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			id := agentID(n.Id)
			node := TopologyNode{
				Kind: "server", Label: n.Name, ServerID: n.Id, Region: n.Region, Group: n.Group,
				Online: n.Online, Managed: n.Managed && mode.CanControl, CPU: n.Report.CPUPercent, LastSeen: n.LastSeen,
			}
			if m := n.Report.Memory; m.Total > 0 {
				node.Memory = 100 * float64(m.Used) / float64(m.Total)
			}
			g.Nodes[id] = node
			p := TopologyPath{ID: "control:" + id, Kind: "control", Nodes: []string{"local", id}, State: "offline", At: n.Latency.UpdatedAt}
			if n.Online {
				p.State = "online"
				if n.Latency.LastMS != nil {
					p.RTT = *n.Latency.LastMS
				}
			}
			g.add(p)
		}
		if mode.MonitorOnly {
			return g, nil
		}
		// Reuse this request's agent snapshot without a second fleet query.
		cached := *s
		cached.listNodes = func() ([]AgentNodeView, error) { return nodes, nil }
		state, err := cached.SdwanState()
		if err != nil {
			return nil, err
		}
		if state.CanControl {
			g.sdwan(state)
		}
	}
	rows, err := s.config.RelayTopology()
	if err != nil {
		return nil, err
	}
	g.relays("local", rows)
	return g, nil
}

func (g *Topology) server(id uint) string {
	key := agentID(id)
	if _, ok := g.Nodes[key]; !ok {
		g.Nodes[key] = TopologyNode{Kind: "server", Label: fmt.Sprintf("#%d", id), ServerID: id}
	}
	return key
}

func (g *Topology) sdwan(s *SdwanState) {
	choice := func(kind string, id uint, options []sdwanChoice) string {
		key := fmt.Sprintf("%s:%d", kind, id)
		n := TopologyNode{Kind: kind, Label: fmt.Sprintf("#%d", id)}
		for _, c := range options {
			if c.ID == id {
				n.Label, n.Protocol = c.Tag, c.Type
				break
			}
		}
		g.Nodes[key] = n
		return key
	}
	if d := s.DomainDNS; d != nil {
		for _, r := range d.Config.Routes {
			entry := "dns:" + r.Domain
			g.Nodes[entry] = TopologyNode{Kind: "entry", Label: net.JoinHostPort(r.Domain, strconv.Itoa(int(r.Port))), Protocol: "DNS"}
			exit := choice("exit", r.Landing, s.LandingExits)
			for _, id := range r.Relays {
				via := g.server(id)
				p := TopologyPath{ID: fmt.Sprintf("%s:%d:%d:%d", entry, r.Port, id, r.Landing), Kind: "dns", Nodes: []string{entry, via, exit}, State: "pending", Limit: d.Config.Limit}
				for _, m := range d.Paths[r.Domain] {
					if m.Node != id {
						continue
					}
					p.At, p.RTT, p.EntryRTT, p.ExitRTT = m.At, m.RTT, m.EntryRTT, m.ExitRTT
					p.Reason = m.Error
					if m.Error == "" || m.ExitRTT > 0 {
						p.Active, p.EntryActive, p.Probes = &m.Active, m.EntryActive, m.Probes
					}
					ip := net.ParseIP(m.IP)
					switch {
					case m.At > d.SampledAt || d.SampledAt-m.At >= 60:
						p.State = "stale"
					case m.Error != "" || ip == nil || m.RTT <= 0:
						p.State = "failed"
					case m.Active >= p.Limit:
						p.State = "full"
					case slices.Contains(d.Answers[r.Domain], id):
						p.State = "selected"
						p.Family = "AAAA"
						if ip.To4() != nil {
							p.Family = "A"
						}
					default:
						p.State = "backup"
					}
					break
				}
				if !d.Config.Enabled {
					p.State = "disabled"
				} else if !d.Listening || d.Error != "" {
					p.State = "failed"
					p.Reason = "dns"
				}
				g.add(p)
			}
		}
	}
	bound := map[uint]bool{}
	for _, b := range s.Settings.Landings {
		bound[b.InboundID] = true
		entry := choice("entry", b.InboundID, s.LandingEntries)
		exit := choice("exit", b.OutboundID, s.LandingExits)
		// The balancer reports one row per protocol. Show each physical relay once.
		paths := s.LandingPaths[b.OutboundID]
		for _, m := range s.Members {
			tcp, udp, quic := false, false, false
			via := g.server(m.NodeID)
			p := TopologyPath{ID: entry + ":" + via + ":" + exit, Kind: "binding", Nodes: []string{entry, via, exit}, State: "pending", Limit: s.Settings.RelayLimit}
			for _, sample := range paths {
				if sample.Relay != m.NodeID {
					continue
				}
				p.Active = &sample.Active
				if s.Settings.Mode == SdwanModeSplit {
					if sample.Network == "tcp" {
						tcp = sample.RTT != nil
					}
					if sample.Network == "udp" {
						udp = sample.UDP != nil
						quic = sample.QUIC != nil
						continue
					}
				}
				if sample.RTT != nil && (p.RTT == 0 || int64(*sample.RTT) < p.RTT) {
					p.RTT = int64(*sample.RTT)
				}
			}
			switch {
			case !s.Settings.Enabled:
				p.State = "disabled"
			case p.Active != nil && *p.Active >= p.Limit:
				p.State = "full"
			case s.Settings.Mode == SdwanModeSplit && !(tcp && udp && quic):
				if tcp || udp || quic {
					p.State = "partial"
				} else if !m.Online {
					p.State = "offline"
				}
			case p.RTT > 0:
				p.State = "available"
			case !m.Online:
				p.State = "offline"
			}
			g.add(p)
		}
		if len(s.Members) == 0 {
			state, reason := "failed", "relay"
			if !s.Settings.Enabled {
				state, reason = "disabled", ""
			}
			g.add(TopologyPath{ID: entry + ":" + exit, Kind: "binding", Nodes: []string{entry, exit}, State: state, Reason: reason})
		}
	}
	// Unpinned gateway rules have a group selection but no fixed landing.
	for _, e := range s.LandingEntries {
		if bound[e.ID] || !slices.Contains(s.Settings.EntryInbounds, e.Tag) {
			continue
		}
		entry := choice("entry", e.ID, s.LandingEntries)
		for _, m := range s.Members {
			via := g.server(m.NodeID)
			p := TopologyPath{ID: "policy:" + entry + ":" + via, Kind: "policy", Nodes: []string{entry, via}, State: "pending"}
			for _, h := range m.Paths {
				if h.Disabled || h.Delay == nil {
					continue
				}
				if p.RTT == 0 || int64(*h.Delay) < p.RTT || h.Selected {
					p.RTT = int64(*h.Delay)
					p.At = h.DelayAt
				}
				if h.Selected {
					break
				}
			}
			switch {
			case !s.Settings.Enabled:
				p.State = "disabled"
			case s.Active && m.Selected:
				p.State = "preferred"
			case p.RTT > 0:
				p.State = "backup"
			case !m.Online:
				p.State = "offline"
			}
			g.add(p)
		}
	}
}

// Remote agents return only the fields used by the graph.
type RelayBinding struct {
	Pool      uint   `json:"pool"`
	Name      string `json:"name"`
	Inbound   uint   `json:"inbound"`
	Protocol  string `json:"protocol"`
	Port      int    `json:"port"`
	Exit      string `json:"exit"`
	Failed    bool   `json:"failed"`
	Active    *int   `json:"active,omitempty"`
	ConnectMS *int64 `json:"connect_ms,omitempty"`
}

func relayBindings(pools []model.RelayPool, counts map[core.RouteTags]int) ([]RelayBinding, error) {
	rows := []RelayBinding{}
	for _, pool := range pools {
		var items []model.RelayItem
		if json.Unmarshal(pool.Items, &items) != nil {
			return nil, errors.New("invalid relay pool data")
		}
		for _, item := range items {
			if item.UpstreamServer == "" || item.UpstreamPort < 1 {
				continue
			}
			row := RelayBinding{Pool: pool.Id, Name: pool.Name, Inbound: item.InboundID, Protocol: item.Protocol, Port: item.ListenPort, Exit: net.JoinHostPort(item.UpstreamServer, strconv.Itoa(item.UpstreamPort)), Failed: pool.ApplyError != ""}
			if row.Protocol == "" {
				row.Protocol = pool.Protocol
			}
			if counts != nil && (pool.CoreType == "" || pool.CoreType == model.CoreTypeSingBox) && item.InboundTag != "" && item.OutboundTag != "" {
				count := counts[core.RouteTags{Inbound: item.InboundTag, Outbound: item.OutboundTag}]
				row.Active = &count
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *ConfigService) RelayTopology() ([]RelayBinding, error) {
	pools, err := s.GetRelayPools()
	if err != nil {
		return nil, err
	}
	db := database.GetDB()
	var socks []model.Outbound
	if err := db.Where("type = ?", "socks").Find(&socks).Error; err != nil {
		return nil, err
	}
	if len(pools) == 0 && len(socks) == 0 {
		return []RelayBinding{}, nil
	}
	counts := corePtr.RouteCounts()
	rows, err := relayBindings(pools, counts)
	if err != nil || len(socks) == 0 {
		return rows, err
	}
	config, err := s.SettingService.GetConfig()
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Route struct{ Rules []map[string]any }
	}
	if err := json.Unmarshal([]byte(config), &cfg); err != nil {
		return nil, err
	}
	var ins []model.Inbound
	if err := db.Select("id", "tag", "type", "core_type", "options").Find(&ins).Error; err != nil {
		return nil, err
	}
	return appendSocksRoutes(rows, cfg.Route.Rules, ins, socks, counts), nil
}

// Only project unconditional inbound -> SOCKS5 rules. A pool already owns
// its generated rules. Pool ID zero is reserved for ordinary route bindings.
func appendSocksRoutes(rows []RelayBinding, rules []map[string]any, ins []model.Inbound, socks []model.Outbound, counts map[core.RouteTags]int) []RelayBinding {
	exits := make(map[string]string)
	for _, out := range socks {
		var o struct {
			Server  string `json:"server"`
			Port    int    `json:"server_port"`
			Version string `json:"version"`
			Detour  string `json:"detour"`
		}
		if json.Unmarshal(out.Options, &o) != nil || (o.Version != "" && o.Version != "5") || o.Detour != "" ||
			validateUpstream(RelayUpstream{Server: o.Server, Port: o.Port}) != nil {
			continue
		}
		exits[out.Tag] = net.JoinHostPort(strings.Trim(o.Server, "[]"), strconv.Itoa(o.Port))
	}
	seen := map[uint]bool{}
	for _, r := range rows {
		seen[r.Inbound] = true
	}
	byTag := map[string]model.Inbound{}
	for _, in := range ins {
		if in.RuntimeCore() == model.CoreTypeSingBox && !seen[in.Id] {
			byTag[in.Tag] = in
		}
	}
	for _, rule := range rules {
		tag, _ := rule["outbound"].(string)
		action, explicit := rule["action"]
		if tag == "" || (explicit && action != "route") {
			continue
		}
		unconditional := len(rule) == 2 && !explicit || len(rule) == 3 && explicit
		for _, inbound := range relayRuleTargetInbounds(rule, byTag) {
			// An earlier conditional or non-SOCKS route can split the traffic.
			in, ok := byTag[inbound]
			delete(byTag, inbound)
			if !ok || !unconditional || exits[tag] == "" {
				continue
			}
			row := RelayBinding{Name: in.Tag, Inbound: in.Id, Protocol: in.Type, Port: relayListenPort(in), Exit: exits[tag]}
			if row.Port < 1 {
				continue
			}
			if counts != nil {
				count := counts[core.RouteTags{Inbound: in.Tag, Outbound: tag}]
				row.Active = &count
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// Only an explicit remote snapshot probes the relay's own configured exits.
// Never dial addresses supplied by the controller or during dashboard polling.
func (s *ConfigService) ProbeRelayTopology(ctx context.Context, structured bool) ([]RelayBinding, error) {
	rows, err := s.RelayTopology()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	times := map[string]*int64{}
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
schedule:
	for _, row := range rows {
		if times[row.Exit] != nil {
			continue
		}
		select {
		case <-ctx.Done():
			break schedule
		case slots <- struct{}{}:
		}
		ms := new(int64)
		times[row.Exit] = ms
		wg.Go(func() {
			defer func() { <-slots }()
			// Zero denotes a failed connection. Missing means no measurement.
			if elapsed, err := proxyprobe.ConnectTime(ctx, row.Exit); err == nil {
				*ms = elapsed
			}
		})
	}
	wg.Wait()
	for i := range rows {
		r := &rows[i]
		r.ConnectMS = times[r.Exit]
		// v1.8.5 controllers only render the exit label and discard new fields.
		if !structured && r.ConnectMS != nil {
			if *r.ConnectMS > 0 {
				r.Exit += fmt.Sprintf(" · TCP %d ms", *r.ConnectMS)
			} else {
				r.Exit += " · TCP ×"
			}
		}
	}
	return rows, nil
}

func (g *Topology) relays(server string, rows []RelayBinding) {
	for _, r := range rows {
		scope := fmt.Sprintf("pool:%s:%d:%d", server, r.Pool, r.Inbound)
		entry, exit := scope+":in", scope+":out"
		g.Nodes[entry] = TopologyNode{Kind: "entry", Label: fmt.Sprintf("%s · %d", strings.ToUpper(r.Protocol), r.Port), Protocol: r.Protocol}
		g.Nodes[exit] = TopologyNode{Kind: "exit", Label: r.Exit, Protocol: "SOCKS5"}
		p := TopologyPath{ID: scope, Kind: "pool", Group: r.Name, Nodes: []string{entry, server, exit}, State: "configured", EntryActive: r.Active}
		p.ConnectMS = r.ConnectMS
		if r.Active != nil || r.ConnectMS != nil {
			p.At = g.SampledAt
		}
		if r.Failed || r.ConnectMS != nil && *r.ConnectMS == 0 {
			p.State = "failed"
		}
		g.add(p)
	}
}

func (s *SdwanService) RemoteTopology(id uint, actor string) (*Topology, error) {
	if err := (&SettingService{}).RequireControllerControl(); err != nil {
		return nil, err
	}
	n, err := s.node(id)
	if err != nil {
		return nil, err
	}
	if n == nil || !n.Managed || !n.Online {
		return nil, errors.New("managed server unavailable")
	}
	var rows []RelayBinding
	if slices.Contains(n.Report.Panel.Capabilities, agent.CapabilityTopology) {
		reply, err := s.dispatch(id, agent.RPCMethodRelayTopology, map[string]bool{"connect_ms": true}, actor)
		if err != nil {
			return nil, err
		}
		if reply == nil || json.Unmarshal(reply.Payload, &rows) != nil {
			return nil, errors.New("invalid relay topology")
		}
	} else {
		// Old nodes only support a full relay export. Never fetch credentials over plaintext.
		reply, err := s.agents.dispatchRPC(id, agent.RPCMethodRelayGet, struct{}{}, actor, true)
		if err != nil {
			return nil, err
		}
		var data RelayData
		if reply == nil || json.Unmarshal(reply.Payload, &data) != nil {
			return nil, errors.New("invalid relay data")
		}
		rows, err = relayBindings(data.Pools, nil)
		if err != nil {
			return nil, err
		}
	}
	g := newTopology()
	g.relays(agentID(id), rows)
	return g, nil
}

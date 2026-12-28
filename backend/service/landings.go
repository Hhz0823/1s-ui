package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/geoip"
	"gorm.io/gorm"
)

// Collected on the child by the existing cached capabilities call. Never
// resolve a domain, probe an exit or return a tag, host, port or credential.
func landingReport() *agent.LandingReport {
	db := database.GetDB()
	if db == nil || !startCoreMu.TryRLock() {
		return nil
	}
	defer startCoreMu.RUnlock()
	result, err := readLandings(db, corePtr.LandingCounts(), xrayPtr.RouteCounts())
	if err != nil {
		return nil
	}
	return result
}

func readLandings(db *gorm.DB, sing, xray map[string]int) (*agent.LandingReport, error) {
	result := &agent.LandingReport{At: time.Now().Unix(), Exits: []agent.Landing{}}
	var exits []model.Outbound
	if err := db.Order("id").Find(&exits).Error; err != nil {
		return nil, err
	}
	if len(exits) == 0 {
		return result, nil
	}
	var entries []model.Inbound
	if err := db.Select("id", "tag", "core_type").Find(&entries).Error; err != nil {
		return nil, err
	}
	var config model.Setting
	if err := db.Where("key = ?", "config").Find(&config).Error; err != nil {
		return nil, err
	}
	var cfg struct {
		Route struct {
			Rules []map[string]any
			Final string
		}
	}
	if config.Value != "" {
		if err := json.Unmarshal([]byte(config.Value), &cfg); err != nil {
			return nil, err
		}
	}
	xrRules, err := readXrayRoutes(db)
	if err != nil {
		return nil, err
	}
	sd, err := loadSdwanSettings(db)
	if err != nil {
		return nil, err
	}
	sb, xr := map[string]bool{}, map[string]bool{}
	pinned := map[uint]uint{}
	for _, bind := range sd.Landings {
		pinned[bind.InboundID] = bind.OutboundID
	}
	byID := map[uint]string{}
	groups := map[string][]string{}
	for _, o := range exits {
		byID[o.Id] = o.Tag
		if o.Type == "selector" || o.Type == "urltest" {
			groups[o.Tag] = routeNames(mapFromRaw(o.Options)["outbounds"])
		}
	}
	const singRoute = 1
	const xrayRoute = 2
	used, groupOnly := map[string]int{}, map[string]bool{}
	var mark func(string, int, bool)
	mark = func(tag string, engine int, member bool) {
		if tag == "" {
			return
		}
		if !member || used[tag] == 0 {
			groupOnly[tag] = member
		}
		if used[tag]&engine != 0 {
			return
		} // also bounds a malformed group cycle
		used[tag] |= engine
		for _, child := range groups[tag] {
			mark(child, engine, true)
		}
	}
	for _, in := range entries {
		switch in.RuntimeCore() {
		case model.CoreTypeSingBox:
			if id := pinned[in.Id]; id != 0 {
				if sd.Enabled {
					mark(byID[id], singRoute, false)
				}
			} else {
				sb[in.Tag] = true
			}
		case model.CoreTypeXray:
			xr[in.Tag] = true
		}
	}
	// Conditional routes are possibilities. An unconditional terminal rule
	// removes its entries from later rules and from the implicit default.
	for _, r := range cfg.Route.Rules {
		if len(sb) == 0 {
			break
		}
		action, _ := r["action"].(string)
		if action != "" && action != "route" && action != "reject" && action != "hijack-dns" {
			continue
		}
		targets := relayRuleTargetInbounds(r, sb)
		_, scoped := r["inbound"]
		if scoped && len(targets) == 0 && r["invert"] != true {
			continue
		}
		if action == "" || action == "route" {
			tag, _ := r["outbound"].(string)
			mark(tag, singRoute, false)
		}
		final := true
		for k := range r {
			if k != "inbound" && k != "outbound" && k != "action" && k != "method" {
				final = false
				break
			}
		}
		if final {
			if !scoped {
				clear(sb)
			}
			for _, name := range targets {
				delete(sb, name)
			}
		}
	}
	if len(sb) > 0 {
		tag := cfg.Route.Final
		if tag == "" {
			tag = exits[0].Tag
		}
		mark(tag, singRoute, false)
	}
	for _, r := range xrRules {
		if !slices.ContainsFunc(r.Inbound, func(tag string) bool { return xr[tag] }) {
			continue
		}
		if r.Action == "route" {
			mark(r.Outbound, xrayRoute, false)
		}
		if len(r.Network)+len(r.Domain)+len(r.Suffix)+len(r.IP)+len(r.Port)+len(r.PortRange) == 0 {
			for _, tag := range r.Inbound {
				delete(xr, tag)
			}
		}
	}
	activePaths := map[string]int{}
	if len(sd.Landings) > 0 {
		for tag, count := range sing {
			if name, _, ok := strings.Cut(tag, "-via-"); ok && strings.HasPrefix(name, "sdwan-landing-") {
				activePaths[name] += count
			}
		}
	}
	for _, o := range exits {
		if !landingType(o.Type) && o.Type != "xray" {
			continue
		}
		n := sing[o.Tag]
		n += activePaths[landingTag(o.Id)]
		m := xray[fmt.Sprintf("panel-exit-%d", o.Id)]
		if n > 0 {
			used[o.Tag] |= singRoute
		}
		if m > 0 {
			used[o.Tag] |= xrayRoute
		}
		if used[o.Tag] == 0 {
			continue
		}
		var opt struct{ Server, Version string }
		if json.Unmarshal(o.Options, &opt) != nil {
			continue
		}
		proto := o.Type
		if o.Type == "xray" {
			spec, err := panelNativeExit(o)
			if err != nil {
				continue
			}
			proto, _ = spec.config["protocol"].(string)
			settings, _ := spec.config["settings"].(map[string]any)
			opt.Server, _ = settings["address"].(string)
			for _, key := range []string{"servers", "vnext"} {
				if peers, _ := settings[key].([]any); opt.Server == "" && len(peers) == 1 {
					peer, _ := peers[0].(map[string]any)
					opt.Server, _ = peer["address"].(string)
				}
			}
		} else if opt.Server == "" {
			continue
		}
		if proto == "socks" {
			switch opt.Version {
			case "", "5":
				proto = "socks5"
			case "4", "4a":
				proto += opt.Version
			default:
				continue
			}
		}
		row := agent.Landing{ID: o.Id, Protocol: proto, Engine: []string{"", "sing-box", "xray", "both"}[used[o.Tag]], Group: groupOnly[o.Tag], Active: n + m, Region: geoip.Country(opt.Server)}
		if row.Engine == "sing-box" && o.Type == "xray" {
			row.Bridge = true
		}
		if row.Engine == "xray" && o.Type != "xray" {
			_, native := nativeXrayExit(o)
			row.Bridge = !native
		}
		result.Exits = append(result.Exits, row)
	}
	if len(result.Exits) > agent.MaxLandings {
		slices.SortStableFunc(result.Exits, func(a, b agent.Landing) int { return b.Active - a.Active })
		result.Omitted = len(result.Exits) - agent.MaxLandings
		result.Exits = result.Exits[:agent.MaxLandings]
	}
	return result, nil
}

func validRegion(code string) bool {
	return len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' && code != "ZZ"
}

// A malformed optional extension must not take down heartbeats from the node.
func cleanLandings(r *agent.LandingReport, now int64, online bool) *agent.LandingReport {
	if r == nil || r.At <= 0 || len(r.Exits) > agent.MaxLandings || r.Omitted < 0 || r.Omitted > 1<<24 {
		return nil
	}
	seen := map[uint]bool{}
	for i, x := range r.Exits {
		if x.ID == 0 || uint64(x.ID) > 1<<32-1 || seen[x.ID] || x.Active < 0 || x.Active > 1<<24 {
			return nil
		}
		seen[x.ID] = true
		if x.Engine != "sing-box" && x.Engine != "xray" && x.Engine != "both" {
			return nil
		}
		if !landingType(x.Protocol) && x.Protocol != "masque" && x.Protocol != "wireguard" && x.Protocol != "socks5" && x.Protocol != "socks4" && x.Protocol != "socks4a" {
			return nil
		}
		if x.Region != "" && !validRegion(x.Region) {
			return nil
		}
		if !online || r.At < now-75 || r.At > now+15 {
			r.Exits[i].Active = 0
		}
	}
	return r
}

// Notes belong to the controller, never to an agent report or a routing rule.
type LandingNote struct {
	ID       uint   `json:"id"`
	Protocol string `json:"protocol"`
	Region   string `json:"region,omitempty"`
	Name     string `json:"name,omitempty"`
}

func (s *AgentService) updateLanding(id uint, n LandingNote) (*AgentNodeView, error) {
	n.Name = strings.TrimSpace(n.Name)
	n.Region = strings.ToUpper(strings.TrimSpace(n.Region))
	if n.ID == 0 || utf8.RuneCountInString(n.Name) > 40 || strings.IndexFunc(n.Name, unicode.IsControl) >= 0 || n.Region != "" && !validRegion(n.Region) {
		return nil, errors.New("invalid landing name or region")
	}
	db := database.GetDB()
	var node model.AgentNode
	if err := db.First(&node, id).Error; err != nil {
		return nil, err
	}
	view := agentNodeView(node, time.Now(), false)
	r := view.Report.Panel.Landings
	if r == nil || !slices.ContainsFunc(r.Exits, func(x agent.Landing) bool { return x.ID == n.ID && x.Protocol == n.Protocol }) {
		return nil, errors.New("landing changed; refresh before editing")
	}
	notes := map[uint]LandingNote{}
	if node.LandingNotes != "" && (json.Unmarshal([]byte(node.LandingNotes), &notes) != nil || notes == nil) {
		return nil, errors.New("invalid stored landing notes")
	}
	if n.Name == "" && n.Region == "" {
		delete(notes, n.ID)
	} else {
		notes[n.ID] = n
	}
	if len(notes) > 1024 {
		return nil, errors.New("too many landing notes")
	}
	data, err := json.Marshal(notes)
	if err != nil {
		return nil, err
	}
	saved := db.Model(&model.AgentNode{}).Where("id = ? AND landing_notes = ?", id, node.LandingNotes).Update("landing_notes", string(data))
	if saved.Error != nil {
		return nil, saved.Error
	}
	if saved.RowsAffected != 1 {
		return nil, errors.New("landing notes changed; refresh before editing")
	}
	return s.Get(id)
}

package service

import (
	"encoding/json"
	"fmt"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
	"strings"
)

type SdwanLanding struct {
	InboundID  uint `json:"inbound_id"`
	OutboundID uint `json:"outbound_id"`
}
type sdwanChoice struct {
	DNSProtocol bool   `json:"dns_protocol" gorm:"-"`
	ID          uint   `json:"id"`
	Tag         string `json:"tag"`
	Type        string `json:"type"`
}

func landingTag(id uint) string { return fmt.Sprintf("sdwan-landing-%d", id) }
func landingType(t string) bool {
	switch t {
	case "socks", "http", "shadowsocks", "vmess", "vless", "trojan", "hysteria", "hysteria2", "tuic", "anytls", "naive", "ssh":
		return true
	}
	return false
}
func landingChoices(db *gorm.DB) (entries, exits []sdwanChoice, err error) {
	if err = db.Model(&model.Inbound{}).Select("id,tag,type").Where("core_type = ? OR core_type = '' OR core_type IS NULL", model.CoreTypeSingBox).Order("id").Scan(&entries).Error; err != nil {
		return
	}
	filtered := entries[:0]
	for _, e := range entries {
		if !isSdwanUplinkTag(e.Tag) {
			filtered = append(filtered, e)
		}
	}
	entries = filtered
	if err = db.Model(&model.Outbound{}).Select("id,tag,type").Order("id").Scan(&exits).Error; err != nil {
		return
	}
	filtered = exits[:0]
	for _, e := range exits {
		if landingType(e.Type) {
			e.DNSProtocol = dnsLandingType(e.Type)
			filtered = append(filtered, e)
		}
	}
	exits = filtered
	return
}
func normalizeLandings(s *SdwanSettings) error {
	if s.RelayLimit == 0 {
		s.RelayLimit = 100
	}
	if s.RelayLimit < 1 || s.RelayLimit > 100000 || len(s.Landings) > 32 {
		return fmt.Errorf("relay capacity must be 1–100000, with at most 32 landing bindings")
	}
	seen := map[uint]bool{}
	for _, b := range s.Landings {
		if b.InboundID == 0 || b.OutboundID == 0 || seen[b.InboundID] {
			return fmt.Errorf("select one landing per unique entry inbound")
		}
		seen[b.InboundID] = true
	}
	return nil
}
func checkLandingIDs(db *gorm.DB, s SdwanSettings) error {
	if len(s.Landings) == 0 {
		return nil
	}
	es, xs, err := landingChoices(db)
	if err != nil {
		return err
	}
	entries, exits := map[uint]bool{}, map[uint]bool{}
	for _, e := range es {
		entries[e.ID] = true
	}
	for _, x := range xs {
		exits[x.ID] = true
	}
	for _, b := range s.Landings {
		if !entries[b.InboundID] || !exits[b.OutboundID] {
			return fmt.Errorf("landing binding requires a sing-box entry and an existing proxy outbound")
		}
	}
	return nil
}

// Apply last so a legacy/direct/custom route cannot bypass the chosen exit.
// When no candidate can be built the entry explicitly rejects connections.
func applyLandingRoutes(db *gorm.DB, c *SingBoxConfig) error {
	s, err := loadSdwanSettings(db)
	if err != nil {
		return err
	}
	if !s.Enabled || len(s.Landings) == 0 {
		return nil
	}
	entries, exits, err := landingChoices(db)
	if err != nil {
		return err
	}
	names, exitNames := map[uint]string{}, map[uint]string{}
	for _, e := range entries {
		names[e.ID] = e.Tag
	}
	for _, e := range exits {
		exitNames[e.ID] = e.Tag
	}
	taken := configTags(c.Outbounds)
	for k, v := range configTags(c.Endpoints) {
		taken[k] = v
	}
	raw := map[string]json.RawMessage{}
	for _, o := range c.Outbounds {
		var h struct{ Tag string }
		if err = json.Unmarshal(o, &h); err != nil {
			return err
		}
		raw[h.Tag] = o
	}
	add := func(tag string, value any) error {
		if _, ok := taken[tag]; ok {
			return fmt.Errorf("reserved SD-WAN tag already used: %s", tag)
		}
		r, e := json.Marshal(value)
		if e == nil {
			c.Outbounds = append(c.Outbounds, r)
			taken[tag] = "generated"
		}
		return e
	}
	var members []model.SdwanMember
	if err = db.Order("node_id").Find(&members).Error; err != nil {
		return err
	}
	var hops []core.RelayCandidate
	for _, m := range members {
		for _, p := range memberPaths(m) {
			if p.Disabled || !sdwanProtocolAvailable(p.Protocol) {
				continue
			}
			// Only reuse the uplink actually generated for this member, never a user's colliding tag.
			tag := sdwanPathTag(m.NodeId, p.Protocol)
			expected, e := sdwanMemberOutbound(tag, p.Outbound)
			if e != nil || string(raw[tag]) != string(expected) || taken[SdwanGroupTag] != "urltest" {
				continue
			}
			hops = append(hops, core.RelayCandidate{Tag: tag, Relay: m.NodeId})
		}
	}
	groups := map[uint]string{}
	var rules []any
	for _, b := range s.Landings {
		entry := names[b.InboundID]
		if entry == "" {
			continue
		}
		dest := groups[b.OutboundID]
		if dest == "" && len(hops) > 0 && exitNames[b.OutboundID] != "" {
			var x map[string]any
			if err = json.Unmarshal(raw[exitNames[b.OutboundID]], &x); err != nil {
				return err
			}
			if !landingType(fmt.Sprint(x["type"])) {
				return fmt.Errorf("unsupported landing")
			}
			dest = landingTag(b.OutboundID)
			candidates := make([]core.RelayCandidate, 0, len(hops))
			for _, h := range hops {
				tag := dest + "-via-" + h.Tag
				x["tag"] = tag
				x["detour"] = h.Tag
				if err = add(tag, x); err != nil {
					return err
				}
				candidates = append(candidates, core.RelayCandidate{Tag: tag, Relay: h.Relay})
			}
			opt := map[string]any{"tag": dest, "type": core.RelayBalanceType, "paths": candidates, "url": s.TestURL, "interval": s.Interval, "limit": s.RelayLimit}
			if err = add(dest, opt); err != nil {
				return err
			}
			groups[b.OutboundID] = dest
		}
		rule := map[string]any{"inbound": []string{entry}, "action": "reject"}
		if dest != "" {
			rule["action"] = "route"
			rule["outbound"] = dest
		}
		rules = append(rules, rule)
	}
	var route map[string]any
	if len(c.Route) > 0 && strings.TrimSpace(string(c.Route)) != "" {
		if err = json.Unmarshal(c.Route, &route); err != nil {
			return err
		}
	}
	if route == nil {
		route = map[string]any{}
	}
	// Keep sniffing and DNS interception, then pin before any traffic-routing action.
	old, _ := route["rules"].([]any)
	i := 0
	for ; i < len(old); i++ {
		r, _ := old[i].(map[string]any)
		switch r["action"] {
		case "sniff", "hijack-dns", "resolve", "route-options":
			continue
		}
		break
	}
	updated := append([]any{}, old[:i]...)
	updated = append(updated, rules...)
	route["rules"] = append(updated, old[i:]...)
	c.Route, err = json.Marshal(route)
	return err
}

// Bound entries are also hot editable. A rename or core change before the
// matching route is installed would let traffic escape to the default exit.
func usesLanding(db *gorm.DB, id uint, entry bool) (bool, error) {
	s, err := loadSdwanSettings(db)
	if err != nil {
		return false, err
	}
	if s.Enabled {
		for _, b := range s.Landings {
			if entry && b.InboundID == id || !entry && b.OutboundID == id {
				return true, nil
			}
		}
	}
	return false, nil
}

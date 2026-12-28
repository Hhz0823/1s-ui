package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	"gorm.io/gorm"
)

type RouteSample struct {
	Inbound     string `json:"inbound"`
	Network     string `json:"network"`
	Destination string `json:"destination"`
	Port        uint16 `json:"port"`
	Protocol    string `json:"protocol,omitempty"`
	User        string `json:"user,omitempty"`
	Source      string `json:"source,omitempty"`
	SourcePort  uint16 `json:"source_port,omitempty"`
}

type RoutePreviewRequest struct {
	Revision *uint64         `json:"revision"`
	Core     string          `json:"core"`
	Route    json.RawMessage `json:"route"`
	Sample   RouteSample     `json:"sample"`
}

type RouteStep struct {
	Number   int    `json:"number"` // Generated SD-WAN rules have no editor row.
	Action   string `json:"action"`
	State    string `json:"state"`
	Outbound string `json:"outbound,omitempty"`
}

type RoutePreview struct {
	Steps    []RouteStep `json:"steps"`
	State    string      `json:"state"`
	Action   string      `json:"action"`
	Outbound string      `json:"outbound,omitempty"`
	Number   int         `json:"number"`
}

func (s RouteSample) metadata() (adapter.InboundContext, error) {
	var m adapter.InboundContext
	if s.Inbound == "" || s.Port == 0 || s.Network != "tcp" && s.Network != "udp" || len(s.Destination) > 253 || len(s.User) > 256 || len(s.Protocol) > 32 {
		return m, errors.New("invalid routing sample")
	}
	m.Inbound, m.Network, m.Protocol, m.User = s.Inbound, s.Network, s.Protocol, s.User
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s.Destination), "."))
	if addr, err := netip.ParseAddr(host); err == nil && addr.Zone() == "" {
		m.Destination = M.Socksaddr{Addr: addr.Unmap(), Port: s.Port}
		m.IPVersion = 6
		if m.Destination.Addr.Is4() {
			m.IPVersion = 4
		}
	} else if M.IsDomainName(host) {
		m.Destination = M.Socksaddr{Fqdn: host, Port: s.Port}
	} else {
		return m, errors.New("invalid destination host")
	}
	if s.Source != "" {
		a, err := netip.ParseAddr(s.Source)
		if err != nil || a.Zone() != "" {
			return m, errors.New("invalid source IP")
		}
		m.Source.Addr = a.Unmap()
	}
	m.Source.Port = s.SourcePort
	return m, nil
}

// Keep editor row numbers through the same SD-WAN and fixed-exit insertion
// used at startup. Proxy-client-only rules never match a panel entry.
func previewRoute(db *gorm.DB, request RoutePreviewRequest) ([]map[string]any, string, error) {
	var route struct {
		Rules []map[string]any `json:"rules"`
		Final string           `json:"final"`
	}
	if err := json.Unmarshal(request.Route, &route); err != nil || route.Rules == nil || len(route.Rules) > 4096 {
		return nil, "", errors.New("invalid route or too many rules")
	}
	for i, r := range route.Rules {
		if r == nil {
			return nil, "", errors.New("empty rule")
		}
		r["_row"] = i + 1
	}
	if request.Core == model.CoreTypeXray {
		var body struct {
			Rules json.RawMessage `json:"rules"`
		}
		if err := json.Unmarshal(request.Route, &body); err != nil {
			return nil, "", err
		}
		rules, err := parseXrayRoutes(body.Rules)
		if err != nil {
			return nil, "", err
		}
		if _, _, err = compileXrayRoutes(db, rules); err != nil {
			return nil, "", err
		}
		return route.Rules, "direct", nil
	}
	var cfg SingBoxConfig
	cfg.Route = mustJSON(route)
	var entries []model.Inbound
	if err := db.Select("tag", "type").Where("core_type=? OR core_type='' OR core_type IS NULL", model.CoreTypeSingBox).Find(&entries).Error; err != nil {
		return nil, "", err
	}
	for _, in := range entries {
		cfg.Inbounds = append(cfg.Inbounds, mustJSON(map[string]string{"tag": in.Tag, "type": in.Type}))
	}
	var err error
	cfg.Outbounds, err = (&OutboundService{}).GetAllConfig(db)
	if err != nil {
		return nil, "", err
	}
	cfg.Endpoints, err = (&EndpointService{}).GetAllConfig(db)
	if err != nil {
		return nil, "", err
	}
	applySdwanConfig(db, &cfg)
	if err = applyLandingRoutes(db, &cfg); err != nil {
		return nil, "", err
	}
	route.Rules = nil
	if err = json.Unmarshal(cfg.Route, &route); err != nil {
		return nil, "", err
	}
	exits := configTags(cfg.Outbounds)
	for tag, kind := range configTags(cfg.Endpoints) {
		exits[tag] = kind
	}
	if route.Final != "" && exits[route.Final] == "" {
		return nil, "", errors.New("默认出站不存在 / unknown final outbound")
	}
	for _, rule := range route.Rules {
		if out, _ := rule["outbound"].(string); out != "" && exits[out] == "" {
			return nil, "", errors.New("规则出站不存在 / unknown outbound")
		}
	}
	if route.Final == "" && len(cfg.Outbounds) > 0 {
		route.Final, _ = mapFromRaw(cfg.Outbounds[0])["tag"].(string)
	}
	if route.Final == "" {
		route.Final = "direct"
	}
	return route.Rules, route.Final, nil
}

// Offline matching uses the native sing-box parser and matcher. A decision
// requiring live system state, DNS or a rule-set is never shown as a hit.
func needsRuntime(r map[string]any, s RouteSample) bool {
	for field, v := range r {
		switch field {
		case "type", "mode", "invert", "action", "outbound", "inbound", "network", "domain", "domain_suffix", "domain_keyword", "domain_regex", "port", "port_range", "ip_cidr", "ip_is_private", "method", "no_drop", "sniffer", "timeout", "strategy", "server", "udp_connect", "udp_timeout", "udp_disable_domain_unmapping":
		case "rules":
			if nested, ok := v.([]any); ok {
				for _, item := range nested {
					child, _ := item.(map[string]any)
					if needsRuntime(child, s) {
						return true
					}
				}
			}
		case "protocol":
			if s.Protocol == "" {
				return true
			}
		case "ip_version":
			if _, err := netip.ParseAddr(s.Destination); err != nil {
				return true
			}
		case "auth_user":
			if s.User == "" {
				return true
			}
		case "source_ip_cidr", "source_ip_is_private":
			if s.Source == "" {
				return true
			}
		case "source_port", "source_port_range":
			if s.SourcePort == 0 {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func (svc *ConfigService) previewSnapshot(ctx context.Context, request RoutePreviewRequest, m *adapter.InboundContext) ([]map[string]any, string, error) {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	rev, err := svc.CurrentRevision()
	if err != nil {
		return nil, "", err
	}
	if request.Revision == nil || rev != *request.Revision {
		return nil, "", errors.New("配置已更新，请刷新后再试 / configuration changed")
	}
	db := database.GetDB().WithContext(ctx)
	var inbound model.Inbound
	if err = db.Select("id", "type", "core_type").Where("tag = ?", m.Inbound).First(&inbound).Error; err != nil || inbound.RuntimeCore() != request.Core {
		return nil, "", errors.New("inbound unavailable for selected core")
	}
	m.InboundType = inbound.Type
	return previewRoute(db, request)
}

func (svc *ConfigService) PreviewRoute(ctx context.Context, request RoutePreviewRequest) (RoutePreview, error) {
	report := RoutePreview{Steps: []RouteStep{}}
	s := request.Sample
	m, err := s.metadata()
	if err != nil {
		return report, err
	}
	if request.Core != model.CoreTypeSingBox && request.Core != model.CoreTypeXray {
		return report, errors.New("unsupported route core")
	}
	rules, final, err := svc.previewSnapshot(ctx, request, &m)
	if err != nil {
		return report, err
	}
	for _, r := range rules {
		if err = ctx.Err(); err != nil {
			return report, err
		}
		n, _ := r["_row"].(float64)
		if i, ok := r["_row"].(int); ok {
			n = float64(i)
		}
		delete(r, "_row")
		action, _ := r["action"].(string)
		if action == "" {
			action = "route"
		}
		out, _ := r["outbound"].(string)
		step := RouteStep{Number: int(n), State: "miss", Action: action, Outbound: out}
		if action == "direct" && request.Core == model.CoreTypeXray {
			r["action"], r["outbound"] = "route", "direct"
		}
		var opt option.Rule
		if err = opt.UnmarshalJSONContext(ctx, mustJSON(r)); err != nil {
			return report, fmt.Errorf("规则 #%d 格式无效 / invalid rule", step.Number)
		}
		invert, _ := r["invert"].(bool)
		scoped := func(k, v string) bool {
			values := routeNames(r[k])
			return len(values) > 0 && !slices.Contains(values, v)
		}
		if !invert && (scoped("inbound", s.Inbound) || scoped("network", s.Network)) {
			report.Steps = append(report.Steps, step)
			continue
		}
		if needsRuntime(r, s) {
			step.State = "unknown"
		} else {
			rule, err := R.NewRule(ctx, log.NewNOPFactory().Logger(), opt, true)
			if err != nil {
				return report, fmt.Errorf("规则 #%d 条件无效 / invalid conditions", step.Number)
			}
			m.ResetRuleCache()
			hit := rule.Match(&m)
			_ = rule.Close()
			if hit {
				switch action {
				case "sniff", "route-options":
					step.State = "continue"
				case "resolve":
					if m.Destination.IsFqdn() {
						step.State = "unknown"
					} else {
						step.State = "continue"
					}
				case "bypass":
					step.State = "unknown"
				default:
					step.State = "hit"
				}
			}
		}
		report.Steps = append(report.Steps, step)
		if step.State == "hit" || step.State == "unknown" {
			report.Number, report.State, report.Action = step.Number, step.State, step.Action
			if step.State == "hit" {
				report.Outbound = out
			}
			return report, nil
		}
	}
	report.State, report.Outbound, report.Action = "final", final, "route"
	return report, nil
}

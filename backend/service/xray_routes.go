package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	M "github.com/sagernet/sing/common/metadata"
	"gorm.io/gorm"
)

const xrayRoutesKey = "routing.xray.v1"

// Xray routes have their own scope. Only store references, never a copy of
// credentials. At runtime a compatible exit is compiled into an Xray outbound.
type XrayRoute struct {
	Inbound   []string `json:"inbound"`
	Action    string   `json:"action"`
	Outbound  string   `json:"outbound,omitempty"`
	Network   []string `json:"network,omitempty"`
	Domain    []string `json:"domain,omitempty"`
	Suffix    []string `json:"domain_suffix,omitempty"`
	IP        []string `json:"ip_cidr,omitempty"`
	Port      []uint16 `json:"port,omitempty"`
	PortRange []string `json:"port_range,omitempty"`
}

func parseXrayRoutes(raw []byte) ([]XrayRoute, error) {
	var rules []XrayRoute
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > 1<<20 || !json.Valid(raw) || d.Decode(&rules) != nil || rules == nil || len(rules) > 512 {
		return nil, errors.New("invalid Xray route list (maximum 512 rules)")
	}
	return rules, nil
}

func readXrayRoutes(db *gorm.DB) ([]XrayRoute, error) {
	var row model.Setting
	if err := db.Where("key = ?", xrayRoutesKey).Find(&row).Error; err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return []XrayRoute{}, nil
	}
	return parseXrayRoutes([]byte(row.Value))
}

func saveXrayRoutes(tx *gorm.DB, act string, data json.RawMessage) error {
	rules, err := parseXrayRoutes(data)
	if err != nil {
		return err
	}
	if act != "set" || (len(rules) > 0 && panelXrayVersion() == "") {
		return errors.New("Xray-core is unavailable for routing")
	}
	if _, _, err = compileXrayRoutes(tx, rules); err != nil {
		return err
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	return tx.Where(model.Setting{Key: xrayRoutesKey}).Assign(model.Setting{Value: string(b)}).FirstOrCreate(&model.Setting{}).Error
}

// Reject unsupported dial settings rather than dropping e.g. detour or TLS.
func nativeXrayExit(row model.Outbound) (map[string]any, bool) {
	if row.Type != "socks" && row.Type != "http" {
		return nil, false
	}
	opts := mapFromRaw(row.Options)
	for k, v := range opts {
		switch k {
		case "server", "server_port", "username", "password":
		case "version":
			if row.Type != "socks" || v != "5" {
				return nil, false
			}
		case "tls":
			m, ok := v.(map[string]any)
			if !ok || len(m) > 0 && !(len(m) == 1 && m["enabled"] == false) {
				return nil, false
			}
		case "headers":
			if m, ok := v.(map[string]any); !ok || len(m) > 0 {
				return nil, false
			}
		case "network":
			if row.Type != "http" || v != "tcp" {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	addr, _ := opts["server"].(string)
	n, _ := opts["server_port"].(float64)
	port := int(n)
	if float64(port) != n {
		return nil, false
	}
	user, _ := opts["username"].(string)
	pass, _ := opts["password"].(string)
	if addr == "" || port < 1 || port > 65535 || (user == "") != (pass == "") {
		return nil, false
	}
	settings := map[string]any{"address": addr, "port": port}
	if user != "" {
		settings["user"], settings["pass"] = user, pass
	}
	return map[string]any{"protocol": row.Type, "tag": fmt.Sprintf("panel-exit-%d", row.Id), "settings": settings}, true
}

type xrayExitSpec struct {
	config  map[string]any
	network string
}

func sharedXrayExits() bool {
	return xengine.Enabled() && !config.IsXrayDisabled() && !lowResourceExclusiveCoreMode()
}

// A native exit is owned by Xray. Only a reference is passed to sing-box.
// Never accept another bridge, a complete instance, or untracked proxy tags.
func panelNativeExit(row model.Outbound) (xrayExitSpec, error) {
	var spec xrayExitSpec
	var opt struct {
		Config  map[string]any `json:"config"`
		Network string         `json:"network"`
	}
	d := json.NewDecoder(bytes.NewReader(row.Options))
	d.DisallowUnknownFields()
	d.UseNumber()
	if len(row.Options) > 256<<10 || d.Decode(&opt) != nil || opt.Config == nil ||
		opt.Network != "" && opt.Network != "tcp" && opt.Network != "udp" {
		return spec, errors.New("expected one native Xray outbound and an optional network")
	}
	for k := range opt.Config {
		switch k {
		case "protocol", "tag", "settings", "streamSettings", "mux", "sendThrough", "targetStrategy":
		default:
			return spec, errors.New("unsupported Xray outbound field or chained reference")
		}
	}
	stream, _ := opt.Config["streamSettings"].(map[string]any)
	sockopt, _ := stream["sockopt"].(map[string]any)
	if sockopt["dialerProxy"] != nil {
		return spec, errors.New("dialerProxy is not a managed exit")
	}
	if _, ok := opt.Config["settings"].(map[string]any); !ok {
		return spec, errors.New("missing native Xray outbound settings")
	}
	switch opt.Config["protocol"] {
	case "socks", "vmess", "vless", "trojan", "shadowsocks", "hysteria", "masque", "wireguard":
	case "http":
		if opt.Network == "udp" {
			return spec, errors.New("HTTP requires TCP")
		}
		opt.Network = "tcp"
	default:
		return spec, errors.New("unsupported native Xray proxy protocol")
	}
	opt.Config["tag"] = fmt.Sprintf("panel-exit-%d", row.Id)
	spec.config, spec.network = opt.Config, opt.Network
	return spec, nil
}

func singExitConfig(o model.Outbound) ([]byte, error) {
	if o.Type != "xray" {
		return o.MarshalJSON()
	}
	if !sharedXrayExits() {
		return nil, errors.New("native Xray exits require integrated, concurrent 1S-Core")
	}
	spec, err := panelNativeExit(o)
	if err != nil {
		return nil, err
	}
	ref := map[string]any{"type": "xray", "tag": o.Tag, "outbound": spec.config["tag"]}
	if spec.network != "" {
		ref["network"] = spec.network
	}
	return json.Marshal(ref)
}

func xrayExit(row model.Outbound, share bool) (xrayExitSpec, bool) {
	if row.Type == "xray" && share {
		spec, err := panelNativeExit(row)
		return spec, err == nil
	}
	if native, ok := nativeXrayExit(row); ok {
		spec := xrayExitSpec{config: native}
		if row.Type == "http" {
			spec.network = "tcp"
		}
		return spec, true
	}
	if !share || !(landingType(row.Type) || row.Type == "tsubasa" || row.Type == "selector" || row.Type == "urltest" || row.Type == "tor") {
		return xrayExitSpec{}, false
	}
	// Do not translate or duplicate the dialer settings. The sing-box outbound
	// already owns the transport, TLS, detours, credentials and group selection.
	spec := xrayExitSpec{config: map[string]any{
		"tag": fmt.Sprintf("panel-exit-%d", row.Id), "protocol": "sing-box",
		"settings": map[string]any{"outbound": row.Tag},
	}}
	opts := mapFromRaw(row.Options)
	if allowed := routeNames(opts["network"]); len(allowed) == 1 {
		spec.network = allowed[0]
	}
	switch row.Type {
	case "http", "ssh", "tor":
		spec.network = "tcp"
	case "naive":
		uot, _ := opts["udp_over_tcp"].(map[string]any)
		if opts["udp_over_tcp"] != true && uot["enabled"] != true {
			spec.network = "tcp"
		}
	case "socks":
		if v, _ := opts["version"].(string); v == "4" || v == "4a" {
			spec.network = "tcp"
		}
	}
	return spec, true
}

func (r XrayRoute) compile(entries map[string]bool, exits map[string]xrayExitSpec) (map[string]any, error) {
	if len(r.Inbound) == 0 {
		return nil, errors.New("choose at least one Xray entry")
	}
	for _, name := range r.Inbound {
		if !entries[name] {
			return nil, errors.New("missing or incompatible Xray entry")
		}
	}
	m := map[string]any{"type": "field", "inboundTag": r.Inbound}
	if len(r.Network) > 1 || len(r.Network) == 1 && r.Network[0] != "tcp" && r.Network[0] != "udp" {
		return nil, errors.New("invalid transport network")
	}
	if len(r.Network) == 1 {
		m["network"] = r.Network[0]
	}
	switch r.Action {
	case "reject", "direct":
		if r.Outbound != "" {
			return nil, errors.New("unexpected exit for direct or reject")
		}
		m["outboundTag"] = "direct"
		if r.Action == "reject" {
			m["outboundTag"] = "block"
		}
	case "route":
		exit := exits[r.Outbound]
		if exit.config == nil {
			return nil, errors.New("select an available Xray exit (shared exits require integrated 1S-Core)")
		}
		if exit.network != "" && m["network"] != exit.network {
			return nil, fmt.Errorf("this exit requires %s", strings.ToUpper(exit.network))
		}
		m["outboundTag"] = exit.config["tag"]
	default:
		return nil, errors.New("unknown Xray routing action")
	}
	var domains []string
	for _, item := range []struct {
		names  []string
		prefix string
	}{{r.Domain, "full:"}, {r.Suffix, "domain:"}} {
		for _, name := range item.names {
			if !M.IsDomainName(name) || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.ContainsAny(name, "*:/ ") {
				return nil, errors.New("invalid destination domain")
			}
			domains = append(domains, item.prefix+strings.ToLower(name))
		}
	}
	if len(domains) > 0 {
		m["domain"] = domains
	}
	if len(r.IP) > 0 {
		if len(domains) > 0 {
			return nil, errors.New("use separate Xray rules for domains and IP networks")
		}
		for _, ip := range r.IP {
			a, e := netip.ParseAddr(ip)
			if e == nil && a.Zone() == "" {
				continue
			}
			if _, e = netip.ParsePrefix(ip); e != nil {
				return nil, errors.New("invalid IP or CIDR")
			}
		}
		m["ip"] = r.IP
	}
	var ports []string
	for _, p := range r.Port {
		if p == 0 {
			return nil, errors.New("invalid port")
		}
		ports = append(ports, strconv.Itoa(int(p)))
	}
	for _, s := range r.PortRange {
		l, h, _ := strings.Cut(s, ":")
		lo, e1 := strconv.ParseUint(l, 10, 16)
		hi, e2 := strconv.ParseUint(h, 10, 16)
		if e1 != nil || e2 != nil || lo == 0 || hi < lo {
			return nil, errors.New("invalid port range")
		}
		ports = append(ports, fmt.Sprintf("%d-%d", lo, hi))
	}
	if len(ports) > 0 {
		m["port"] = strings.Join(ports, ",")
	}
	return m, nil
}

func compileXrayRoutes(db *gorm.DB, rules []XrayRoute) ([]map[string]any, []map[string]any, error) {
	compiled := make([]map[string]any, 0, len(rules))
	var used []map[string]any
	var names []string
	if err := db.Model(&model.Inbound{}).Where("core_type = ?", model.CoreTypeXray).Pluck("tag", &names).Error; err != nil {
		return nil, nil, err
	}
	entries := map[string]bool{}
	for _, tag := range names {
		entries[tag] = true
	}
	var rows []model.Outbound
	if err := db.Where("type = ? OR tag IN ?", "xray", routeExits(rules)).Order("id").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	share := sharedXrayExits()
	exits := map[string]xrayExitSpec{}
	seen := map[string]bool{}
	for _, row := range rows {
		x, ok := xrayExit(row, share)
		if row.Type == "xray" {
			if !ok {
				return nil, nil, errors.New("invalid native Xray outbound or unavailable 1S-Core")
			}
			used = append(used, x.config)
			seen[row.Tag] = true
		}
		if ok {
			exits[row.Tag] = x
		}
	}
	for i, r := range rules {
		m, err := r.compile(entries, exits)
		if err != nil {
			return nil, nil, fmt.Errorf("Xray #%d: %w", i+1, err)
		}
		compiled = append(compiled, m)
		if r.Action == "route" && !seen[r.Outbound] {
			seen[r.Outbound] = true
			used = append(used, exits[r.Outbound].config)
		}
	}
	return compiled, used, nil
}

func routeExits(rules []XrayRoute) []string {
	var names []string
	for _, rule := range rules {
		if rule.Action == "route" {
			names = append(names, rule.Outbound)
		}
	}
	return names
}

func xrayUsesExit(tx *gorm.DB, tag string) (bool, error) {
	rules, err := readXrayRoutes(tx)
	return slices.ContainsFunc(rules, func(r XrayRoute) bool { return r.Outbound == tag && r.Action == "route" }), err
}

type RoutingInfo struct {
	Xray     []XrayRoute     `json:"xray"`
	Exits    []uint          `json:"exits"`
	Shared   bool            `json:"shared"`
	Networks map[uint]string `json:"networks,omitempty"`
	Bridges  []uint          `json:"bridges,omitempty"`
}

func ReadRoutingInfo() (RoutingInfo, error) {
	db := database.GetDB()
	rules, err := readXrayRoutes(db)
	info := RoutingInfo{Xray: rules, Exits: []uint{}, Shared: sharedXrayExits(), Networks: map[uint]string{}}
	if err != nil {
		return info, err
	}
	var exits []model.Outbound
	if err = db.Order("id").Find(&exits).Error; err != nil {
		return info, err
	}
	for _, row := range exits {
		if spec, ok := xrayExit(row, info.Shared); ok {
			if spec.network != "" {
				info.Networks[row.Id] = spec.network
			}
			if spec.config["protocol"] == "sing-box" {
				info.Bridges = append(info.Bridges, row.Id)
			}
			info.Exits = append(info.Exits, row.Id)
		}
	}
	return info, nil
}

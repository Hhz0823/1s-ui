package service

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
)

func routeNames(v any) []string {
	switch names := v.(type) {
	case string:
		if names != "" {
			return []string{names}
		}
	case []any:
		result := make([]string, 0, len(names))
		for _, n := range names {
			if name, ok := n.(string); ok && name != "" {
				result = append(result, name)
			}
		}
		return result
	}
	return nil
}

// Follow references at their documented positions, without inspecting arbitrary
// headers, host names, credentials or other string values as if they were tags.
func configReferences(db *gorm.DB, tag string, entry bool) ([]string, error) {
	var setting model.Setting
	if err := db.Where("key = ?", "config").Find(&setting).Error; err != nil {
		return nil, err
	}
	if setting.Id == 0 {
		setting.Value = defaultConfig
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(setting.Value), &config); err != nil {
		return nil, err
	}
	var refs []string
	var visit func(any, string, int)
	visit = func(v any, path string, depth int) {
		if depth > 64 {
			return
		}
		switch val := v.(type) {
		case []any:
			for i, item := range val {
				visit(item, fmt.Sprintf("%s[%d]", path, i), depth+1)
			}
		case map[string]any:
			for key, item := range val {
				next := path + "." + key
				target := key == "inbound" || next == "experimental.v2ray_api.stats.inbounds"
				if !entry {
					target = key == "outbound" || key == "download_detour" || key == "detour" || key == "preferred_by" || next == "route.final" ||
						next == "experimental.clash_api.external_ui_download_detour" ||
						next == "experimental.v2ray_api.stats.outbounds"
				}
				if target && slices.Contains(routeNames(item), tag) {
					refs = append(refs, next)
				}
				switch key {
				case "rules", "rule_set", "servers", "clients", "dial_fields", "clash_api", "v2ray_api", "stats":
					visit(item, next, depth+1)
				}
			}
		}
	}
	for _, k := range []string{"route", "dns", "ntp", "http_clients", "experimental"} {
		visit(config[k], k, 0)
	}
	xr, err := readXrayRoutes(db)
	if err != nil {
		return nil, err
	}
	for i, r := range xr {
		if (entry && slices.Contains(r.Inbound, tag)) || (!entry && r.Outbound == tag) {
			refs = append(refs, fmt.Sprintf("Xray #%d", i+1))
		}
	}
	slices.Sort(refs)
	return refs, nil
}

func checkInboundReferences(tx *gorm.DB, tag string) error {
	refs, err := configReferences(tx, tag, true)
	if err != nil {
		return err
	}
	s, err := loadSdwanSettings(tx)
	if err != nil {
		return err
	}
	if slices.Contains(s.EntryInbounds, tag) {
		refs = append(refs, "SD-WAN")
	}
	var dependent model.Inbound
	if err = tx.Select("tag").Where("tag <> ? AND json_extract(options,'$.detour') = ?", tag, tag).Limit(1).Find(&dependent).Error; err != nil {
		return err
	}
	if dependent.Tag != "" {
		refs = append(refs, dependent.Tag+".detour")
	}
	if len(refs) > 0 {
		return fmt.Errorf("入口 %s 仍被引用 / entry in use: %s", tag, strings.Join(refs, ", "))
	}
	return nil
}

func exitGraph(tx *gorm.DB) (map[string][]string, error) {
	nodes := map[string][]string{}
	for _, kind := range []any{&model.Outbound{}, &model.Endpoint{}} {
		var rows []struct {
			Tag     string
			Options json.RawMessage
		}
		if err := tx.Model(kind).Select("tag", "options").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			opts := mapFromRaw(row.Options)
			nodes[row.Tag] = append(routeNames(opts["outbounds"]), routeNames(opts["detour"])...)
		}
	}
	return nodes, nil
}

func dependents(nodes map[string][]string, tag string) []string {
	var refs []string
	for name, members := range nodes {
		if name != tag && slices.Contains(members, tag) {
			refs = append(refs, name)
		}
	}
	slices.Sort(refs)
	return refs
}

// Check the changed component only. Previously imported, unrelated entries may
// be incomplete and must remain editable. Visiting state detects indirect loops.
func validateExitLinks(nodes map[string][]string, root string) error {
	state := map[string]uint8{}
	var check func(string) error
	check = func(tag string) error {
		switch state[tag] {
		case 1:
			return fmt.Errorf("出站循环引用 / circular outbound dependency: %s", tag)
		case 2:
			return nil
		}
		members, ok := nodes[tag]
		if !ok {
			return fmt.Errorf("出站不存在 / unknown outbound: %s", tag)
		}
		state[tag] = 1
		for _, member := range members {
			if err := check(member); err != nil {
				return err
			}
		}
		state[tag] = 2
		return nil
	}
	return check(root)
}

func checkRouteReferences(tx *gorm.DB, kind string, tag string) error {
	if tag == "" {
		return nil
	}
	refs, err := configReferences(tx, tag, false)
	if err != nil {
		return err
	}
	if kind == "endpoint" {
		// A listening endpoint is both a route entry and an exit.
		var entries int64
		if err := tx.Model(&model.Inbound{}).Where("tag = ?", tag).Count(&entries).Error; err != nil {
			return err
		}
		if entries == 0 {
			used, err := configReferences(tx, tag, true)
			if err != nil {
				return err
			}
			if len(used) > 0 {
				return fmt.Errorf("endpoint [%s] is used by %s", tag, strings.Join(used, ", "))
			}
		}
	}
	nodes, err := exitGraph(tx)
	if err != nil {
		return err
	}
	refs = append(refs, dependents(nodes, tag)...)
	if len(refs) == 0 {
		return nil
	}
	var outbounds, endpoints int64
	if err = tx.Model(model.Outbound{}).Where("tag = ?", tag).Count(&outbounds).Error; err != nil {
		return err
	}
	if err = tx.Model(model.Endpoint{}).Where("tag = ?", tag).Count(&endpoints).Error; err != nil {
		return err
	}
	if outbounds+endpoints > 1 {
		return nil
	}
	return fmt.Errorf("%s [%s] is used by %s; update the route first", kind, tag, strings.Join(refs, ", "))
}

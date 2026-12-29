package service

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/tsubasa"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type OutboundService struct{}

func (o *OutboundService) GetAll() (*[]map[string]interface{}, error) {
	db := database.GetDB()
	outbounds := []*model.Outbound{}
	err := db.Model(model.Outbound{}).Order("id").Scan(&outbounds).Error
	if err != nil {
		return nil, err
	}
	var data []map[string]interface{}
	for _, outbound := range outbounds {
		outData := map[string]interface{}{
			"id":   outbound.Id,
			"type": outbound.Type,
			"tag":  outbound.Tag,
		}
		if outbound.Type == tsubasa.Scheme {
			// A Tsubasa link is a credential. The editor only needs the endpoint.
			link, _ := mapFromRaw(outbound.Options)["link"].(string)
			if n, err := tsubasa.Parse(link); err == nil {
				outData["server"], outData["server_port"] = n.Host, n.Port
			}
		} else if outbound.Options != nil {
			var restFields map[string]json.RawMessage
			if err := json.Unmarshal(outbound.Options, &restFields); err != nil {
				return nil, err
			}
			for k, v := range restFields {
				outData[k] = v
			}
		}
		data = append(data, outData)
	}
	return &data, nil
}

func (o *OutboundService) GetAllConfig(db *gorm.DB) ([]json.RawMessage, error) {
	var outboundsJson []json.RawMessage
	var outbounds []*model.Outbound
	err := db.Model(model.Outbound{}).Order("id").Scan(&outbounds).Error
	if err != nil {
		return nil, err
	}
	for _, outbound := range outbounds {
		outboundJson, err := singExitConfig(*outbound)
		if err != nil {
			return nil, err
		}
		// Older releases stored share-link pins and "fastopen" verbatim; sing-box
		// rejects those keys and would refuse to start the whole config.
		if normalized, normalizeErr := util.NormalizeSingBoxOutboundJSON(outboundJson); normalizeErr == nil {
			outboundJson = normalized
		}
		outboundsJson = append(outboundsJson, outboundJson)
	}
	return outboundsJson, nil
}

// Defer hot replacement until references and both candidate configurations
// have been checked. Groups cache member objects and require a full reload.
type runtimeEdit struct {
	remove  string
	config  []byte
	reload  bool
	xray    bool
	native  bool
	tsubasa bool
}

func (op *runtimeEdit) apply(kind string) error {
	remove, add := corePtr.RemoveOutbound, corePtr.AddOutbound
	switch kind {
	case "services":
		remove, add = corePtr.RemoveService, corePtr.AddService
	case "endpoints":
		remove, add = corePtr.RemoveEndpoint, corePtr.AddEndpoint
	case "outbounds":
	default:
		return common.NewError("invalid runtime operation")
	}
	if op.remove != "" {
		if err := remove(op.remove); err != nil && err != os.ErrInvalid {
			return err
		}
	}
	if op.config != nil {
		return add(op.config)
	}
	return nil
}

func (s *OutboundService) prepareSave(tx *gorm.DB, act string, data json.RawMessage, op *runtimeEdit) error {
	var err error

	switch act {
	case "new", "edit":
		data, err = util.NormalizeSingBoxOutboundJSON(data)
		if err != nil {
			return err
		}
		var outbound model.Outbound
		err = outbound.UnmarshalJSON(data)
		if err != nil {
			return err
		}
		if err = validateOutboundLiteFeature(&outbound); err != nil {
			return err
		}

		if strings.TrimSpace(outbound.Tag) == "" || outbound.Tag != strings.TrimSpace(outbound.Tag) || (act == "new") != (outbound.Id == 0) {
			return common.NewError("invalid outbound tag or ID")
		}
		var duplicate int64
		if err = tx.Model(&model.Endpoint{}).Where("tag = ?", outbound.Tag).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return common.NewError("tag is already used by an endpoint")
		}
		op.native = outbound.Type == "xray"
		op.tsubasa = outbound.Type == tsubasa.Scheme
		var oldTag string
		var existing model.Outbound
		if act == "edit" {
			if err := tx.First(&existing, outbound.Id).Error; err != nil {
				return err
			}
			oldTag = existing.Tag
			op.xray = existing.Type == "xray"
			if !landingType(outbound.Type) {
				if bound, e := usesLanding(tx, outbound.Id, false); e != nil {
					return e
				} else if bound {
					return common.NewError("a bound SD-WAN landing requires a proxy outbound")
				}
			}
			if oldTag != outbound.Tag {
				if err := checkRouteReferences(tx, "outbound", oldTag); err != nil {
					return err
				}
			}
		}
		if op.tsubasa {
			opt := mapFromRaw(outbound.Options)
			link, ok := opt["link"].(string)
			if !ok || len(opt) != 1 {
				return common.NewError("Tsubasa 出站只接受分享链接")
			}
			if link == "" && existing.Type == tsubasa.Scheme {
				link, _ = mapFromRaw(existing.Options)["link"].(string)
			}
			n, e := tsubasa.Parse(strings.TrimSpace(link))
			if e != nil {
				return e
			}
			outbound.Options = mustJSON(map[string]string{"link": n.URI()})
			tx = tx.Session(&gorm.Session{Logger: gormlogger.Discard})
		}
		if err = tx.Save(&outbound).Error; err != nil {
			return err
		}
		configData, err := singExitConfig(outbound)
		if err != nil {
			return err
		}
		if err := core.ValidateOutboundJSON(configData); err != nil {
			return err
		}
		op.remove, op.config = oldTag, configData
		op.xray = op.xray || op.native
		graph, err := exitGraph(tx)
		if err != nil {
			return err
		}
		if outbound.Type == "selector" || outbound.Type == "urltest" {
			members := routeNames(mapFromRaw(outbound.Options)["outbounds"])
			if len(members) == 0 {
				return common.NewError("choose at least one outbound for the group")
			}
			if def, _ := mapFromRaw(outbound.Options)["default"].(string); def != "" && !slices.Contains(members, def) {
				return common.NewError("default is not a group member")
			}
		}
		if err = validateExitLinks(graph, outbound.Tag); err != nil {
			return err
		}
		if act == "edit" {
			bound, err := usesLanding(tx, outbound.Id, false)
			if err != nil {
				return err
			}
			op.reload = bound || len(dependents(graph, outbound.Tag)) > 0
			referenced, err := xrayUsesExit(tx, outbound.Tag)
			if err != nil {
				return err
			}
			if referenced {
				op.xray = true
				if _, ok := xrayExit(outbound, sharedXrayExits()); !ok {
					return common.NewError("该出站用于 Xray 路由，请先解除引用 / incompatible Xray exit")
				}
			}
			// Replacing the implicit first outbound by remove/add can silently
			// select the next entry. Rebuild it in database order.
			var first model.Outbound
			if err = tx.Select("id").Order("id").First(&first).Error; err != nil {
				return err
			}
			op.reload = op.reload || first.Id == outbound.Id
		}
	case "del":
		var tag string
		err = json.Unmarshal(data, &tag)
		if err != nil {
			return err
		}
		var record model.Outbound
		if err := tx.Select("id", "type").Where("tag = ?", tag).Find(&record).Error; err != nil {
			return err
		}
		if tag == "" || record.Id == 0 {
			return common.NewError("outbound does not exist")
		}
		if bound, e := usesLanding(tx, record.Id, false); e != nil {
			return e
		} else if bound {
			return common.NewError("remove the SD-WAN landing binding before deleting this exit")
		}
		if err := checkRouteReferences(tx, "outbound", tag); err != nil {
			return err
		}
		var first model.Outbound
		if err = tx.Select("id").Order("id").First(&first).Error; err != nil {
			return err
		}
		op.reload = first.Id == record.Id
		op.remove = tag
		op.xray = record.Type == "xray"
		err = tx.Where("tag = ?", tag).Delete(model.Outbound{}).Error
		if err != nil {
			return err
		}
	default:
		return common.NewErrorf("unknown action: %s", act)
	}
	return nil
}

// OutboundGroup reads the live selection and cached measurements only. It never
// runs a URL test. Do not expose internal relay groups via arbitrary tags.
func (s *ConfigService) OutboundGroup(id uint) (*core.OutboundGroupStatus, error) {
	if !startCoreMu.TryLock() {
		return nil, common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	var group model.Outbound
	if err := database.GetDB().Select("tag").Where("id = ? AND type IN ?", id, []string{"selector", "urltest"}).First(&group).Error; err != nil {
		return nil, common.NewError("outbound group unavailable")
	}
	return corePtr.GroupStatus(group.Tag)
}

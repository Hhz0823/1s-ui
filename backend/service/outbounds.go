package service

import (
	"encoding/json"
	"os"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
)

type OutboundService struct{}

func (o *OutboundService) GetAll() (*[]map[string]interface{}, error) {
	db := database.GetDB()
	outbounds := []*model.Outbound{}
	err := db.Model(model.Outbound{}).Scan(&outbounds).Error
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
		if outbound.Options != nil {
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
	err := db.Model(model.Outbound{}).Scan(&outbounds).Error
	if err != nil {
		return nil, err
	}
	for _, outbound := range outbounds {
		outboundJson, err := outbound.MarshalJSON()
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

func (s *OutboundService) Save(tx *gorm.DB, act string, data json.RawMessage) error {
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

		var oldTag string
		if act == "edit" {
			var existing model.Outbound
			if err := tx.Select("tag").First(&existing, outbound.Id).Error; err != nil {
				return err
			}
			oldTag = existing.Tag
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
		configData, err := outbound.MarshalJSON()
		if err != nil {
			return err
		}
		if err := core.ValidateOutboundJSON(configData); err != nil {
			return err
		}
		if corePtr != nil && corePtr.IsRunning() {
			if act == "edit" {
				err = corePtr.RemoveOutbound(oldTag)
				if err != nil && err != os.ErrInvalid {
					return err
				}
			}
			err = corePtr.AddOutbound(configData)
			if err != nil {
				return err
			}
		}

		err = tx.Save(&outbound).Error
		if err != nil {
			return err
		}
	case "del":
		var tag string
		err = json.Unmarshal(data, &tag)
		if err != nil {
			return err
		}
		var record model.Outbound
		if err := tx.Select("id").Where("tag = ?", tag).Find(&record).Error; err != nil {
			return err
		}
		if bound, e := usesLanding(tx, record.Id, false); e != nil {
			return e
		} else if bound {
			return common.NewError("remove the SD-WAN landing binding before deleting this exit")
		}
		if err := checkRouteReferences(tx, "outbound", tag); err != nil {
			return err
		}
		if corePtr != nil && corePtr.IsRunning() {
			err = corePtr.RemoveOutbound(tag)
			if err != nil && err != os.ErrInvalid {
				return err
			}
		}
		err = tx.Where("tag = ?", tag).Delete(model.Outbound{}).Error
		if err != nil {
			return err
		}
	default:
		return common.NewErrorf("unknown action: %s", act)
	}
	return nil
}

package service

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
)

type EndpointService struct {
	WarpService
}

func (o *EndpointService) GetAll() (*[]map[string]interface{}, error) {
	db := database.GetDB()
	endpoints := []*model.Endpoint{}
	err := db.Model(model.Endpoint{}).Scan(&endpoints).Error
	if err != nil {
		return nil, err
	}
	var data []map[string]interface{}
	for _, endpoint := range endpoints {
		epData := map[string]interface{}{
			"id":   endpoint.Id,
			"type": endpoint.Type,
			"tag":  endpoint.Tag,
			"ext":  endpoint.Ext,
		}
		if endpoint.Options != nil {
			var restFields map[string]json.RawMessage
			if err := json.Unmarshal(endpoint.Options, &restFields); err != nil {
				return nil, err
			}
			for k, v := range restFields {
				epData[k] = v
			}
		}
		data = append(data, epData)
	}
	return &data, nil
}

func (o *EndpointService) GetAllConfig(db *gorm.DB) ([]json.RawMessage, error) {
	var endpointsJson []json.RawMessage
	var endpoints []*model.Endpoint
	err := db.Model(model.Endpoint{}).Scan(&endpoints).Error
	if err != nil {
		return nil, err
	}
	for _, endpoint := range endpoints {
		endpointJson, err := endpoint.MarshalJSON()
		if err != nil {
			return nil, err
		}
		endpointsJson = append(endpointsJson, endpointJson)
	}
	return endpointsJson, nil
}

func (s *EndpointService) Save(tx *gorm.DB, act string, data json.RawMessage) error {
	var err error

	switch act {
	case "new", "edit":
		var endpoint model.Endpoint
		err = endpoint.UnmarshalJSON(data)
		if err != nil {
			return err
		}
		if err = validateEndpointLiteFeature(&endpoint); err != nil {
			return err
		}

		if endpoint.Tag == "" || strings.TrimSpace(endpoint.Tag) != endpoint.Tag || (act == "new") != (endpoint.Id == 0) {
			return common.NewError("invalid endpoint tag or ID")
		}
		var duplicate int64
		if err = tx.Model(&model.Outbound{}).Where("tag = ?", endpoint.Tag).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return common.NewError("tag is already used by an outbound")
		}
		if endpoint.Type == "warp" {
			if act == "new" {
				err = s.WarpService.RegisterWarp(&endpoint)
				if err != nil {
					return err
				}
			} else {
				var old_license string
				err = tx.Model(model.Endpoint{}).Select("json_extract(ext, '$.license_key')").Where("id = ?", endpoint.Id).Find(&old_license).Error
				if err != nil {
					return err
				}
				err = s.WarpService.SetWarpLicense(old_license, &endpoint)
				if err != nil {
					return err
				}
			}
		}

		var oldTag string
		if act == "edit" {
			var existing model.Endpoint
			if err := tx.Select("tag").First(&existing, endpoint.Id).Error; err != nil {
				return err
			}
			oldTag = existing.Tag
			if oldTag != endpoint.Tag {
				if err := checkRouteReferences(tx, "endpoint", oldTag); err != nil {
					return err
				}
			}
		}
		configData, err := endpoint.MarshalJSON()
		if err != nil {
			return err
		}
		if err := core.ValidateEndpointJSON(configData); err != nil {
			return err
		}
		if err = tx.Save(&endpoint).Error; err != nil {
			return err
		}
		graph, err := exitGraph(tx)
		if err != nil {
			return err
		}
		if err = validateExitLinks(graph, endpoint.Tag); err != nil {
			return err
		}
		if corePtr != nil && corePtr.IsRunning() {
			if act == "edit" {
				err = corePtr.RemoveEndpoint(oldTag)
				if err != nil && err != os.ErrInvalid {
					return err
				}
			}
			err = corePtr.AddEndpoint(configData)
			if err != nil {
				return err
			}
		}

	case "del":
		var tag string
		err = json.Unmarshal(data, &tag)
		if err != nil {
			return err
		}
		if err := checkRouteReferences(tx, "endpoint", tag); err != nil {
			return err
		}
		if corePtr != nil && corePtr.IsRunning() {
			err = corePtr.RemoveEndpoint(tag)
			if err != nil && err != os.ErrInvalid {
				return err
			}
		}
		err = tx.Where("tag = ?", tag).Delete(model.Endpoint{}).Error
		if err != nil {
			return err
		}
	default:
		return common.NewErrorf("unknown action: %s", act)
	}
	return nil
}

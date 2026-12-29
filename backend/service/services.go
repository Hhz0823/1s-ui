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

type ServicesService struct{}

func (s *ServicesService) GetAll() (*[]map[string]interface{}, error) {
	db := database.GetDB()
	services := []model.Service{}
	err := db.Model(model.Service{}).Scan(&services).Error
	if err != nil {
		return nil, err
	}
	var data []map[string]interface{}
	for _, srv := range services {
		srvData := map[string]interface{}{
			"id":     srv.Id,
			"type":   srv.Type,
			"tag":    srv.Tag,
			"tls_id": srv.TlsId,
		}
		if srv.Options != nil {
			var restFields map[string]json.RawMessage
			if err := json.Unmarshal(srv.Options, &restFields); err != nil {
				return nil, err
			}
			for k, v := range restFields {
				srvData[k] = v
			}
		}

		data = append(data, srvData)
	}
	return &data, nil
}

func (s *ServicesService) GetAllConfig(db *gorm.DB) ([]json.RawMessage, error) {
	var servicesJson []json.RawMessage
	var services []*model.Service
	err := db.Model(model.Service{}).Preload("Tls").Find(&services).Error
	if err != nil {
		return nil, err
	}
	for _, srv := range services {
		srvJson, err := srv.MarshalJSON()
		if err != nil {
			return nil, err
		}
		servicesJson = append(servicesJson, srvJson)
	}
	return servicesJson, nil
}

func (s *ServicesService) prepareSave(tx *gorm.DB, act string, data json.RawMessage, op *runtimeEdit) error {
	var err error

	switch act {
	case "new", "edit":
		var srv model.Service
		err = srv.UnmarshalJSON(data)
		if err != nil {
			return err
		}

		if srv.Tag == "" || strings.TrimSpace(srv.Tag) != srv.Tag || (act == "new") != (srv.Id == 0) {
			return common.NewError("invalid service tag or ID")
		}
		var old model.Service
		if act == "edit" {
			if err := tx.Select("tag").First(&old, srv.Id).Error; err != nil {
				return err
			}
		}
		if srv.TlsId > 0 {
			if err := tx.Where("id = ?", srv.TlsId).First(&srv.Tls).Error; err != nil {
				return err
			}
		}
		configData, err := srv.MarshalJSON()
		if err != nil {
			return err
		}
		if err = core.ValidateServiceJSON(configData); err != nil {
			return err
		}
		if err = tx.Save(&srv).Error; err != nil {
			return err
		}
		op.remove, op.config = old.Tag, configData
	case "del":
		var tag string
		err = json.Unmarshal(data, &tag)
		if err != nil {
			return err
		}
		if err := tx.Select("id").Where("tag = ?", tag).First(&model.Service{}).Error; err != nil {
			return err
		}
		op.remove = tag
		err = tx.Where("tag = ?", tag).Delete(model.Service{}).Error
		if err != nil {
			return err
		}
	default:
		return common.NewErrorf("unknown action: %s", act)
	}
	return nil
}

func (s *ServicesService) RestartServices(tx *gorm.DB, ids []uint) error {
	if !corePtr.IsRunning() {
		return nil
	}
	var services []*model.Service
	err := tx.Model(model.Service{}).Preload("Tls").Where("id in ?", ids).Find(&services).Error
	if err != nil {
		return err
	}
	for _, srv := range services {
		err = corePtr.RemoveService(srv.Tag)
		if err != nil && err != os.ErrInvalid {
			return err
		}
		srvConfig, err := srv.MarshalJSON()
		if err != nil {
			return err
		}
		err = corePtr.AddService(srvConfig)
		if err != nil {
			return err
		}
	}
	return nil
}

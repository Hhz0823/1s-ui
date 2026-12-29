package service

import (
	"encoding/json"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
)

type TlsService struct {
	InboundService
	ServicesService
}

func (s *TlsService) GetAll() ([]model.Tls, error) {
	db := database.GetDB()
	tlsConfig := []model.Tls{}
	err := db.Model(model.Tls{}).Scan(&tlsConfig).Error
	if err != nil {
		return nil, err
	}

	return tlsConfig, nil
}

func (s *TlsService) Save(tx *gorm.DB, action string, data json.RawMessage, hostname string) error {
	var err error

	switch action {
	case "new", "edit":
		var tls model.Tls
		err = json.Unmarshal(data, &tls)
		if err != nil {
			return err
		}
		if (action == "new") != (tls.Id == 0) {
			return common.NewError("invalid TLS ID")
		}
		if action == "edit" {
			if err := tx.Select("id").First(&model.Tls{}, tls.Id).Error; err != nil {
				return err
			}
		}
		if err = validateTlsLiteFeature(&tls); err != nil {
			return err
		}
		if _, _, _, err = normalizeGeneratedTLSPin(&tls); err != nil {
			return err
		}
		err = tx.Save(&tls).Error
		if err != nil {
			return err
		}
		if action == "edit" {
			var inbounds []model.Inbound
			err = tx.Model(model.Inbound{}).Preload("Tls").Where("tls_id = ?", tls.Id).Find(&inbounds).Error
			if err != nil {
				return err
			}
			if len(inbounds) > 0 {
				err = s.ClientService.UpdateLinksByInboundChange(tx, &inbounds, hostname, "")
				if err != nil {
					return err
				}
				var inboundIds []uint
				for _, inbound := range inbounds {
					inboundIds = append(inboundIds, inbound.Id)
				}
				err = s.InboundService.UpdateOutJsons(tx, inboundIds, hostname)
				if err != nil {
					return common.NewError("unable to update out_json of inbounds: ", err.Error())
				}
				err = s.InboundService.RestartInbounds(tx, inboundIds)
				if err != nil {
					return err
				}
			}
			var serviceIds []uint
			err = tx.Model(model.Service{}).Where("tls_id = ?", tls.Id).Scan(&serviceIds).Error
			if err != nil {
				return err
			}
			if len(serviceIds) > 0 {
				err = s.ServicesService.RestartServices(tx, serviceIds)
				if err != nil {
					return err
				}
			}
		}
	case "del":
		var id uint
		err = json.Unmarshal(data, &id)
		if err != nil {
			return err
		}
		var inboundCount int64
		err = tx.Model(model.Inbound{}).Where("tls_id = ?", id).Count(&inboundCount).Error
		if err != nil {
			return err
		}
		var serviceCount int64
		err = tx.Model(model.Service{}).Where("tls_id = ?", id).Count(&serviceCount).Error
		if err != nil {
			return err
		}
		if inboundCount > 0 || serviceCount > 0 {
			return common.NewError("tls in use")
		}
		result := tx.Where("id = ?", id).Delete(model.Tls{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return common.NewError("TLS configuration does not exist")
		}
		err = tx.Where("tls_id = ?", id).Delete(model.TlsAuthority{}).Error
		if err != nil {
			return err
		}
	case "renew":
		// A new server certificate from the configuration's CA. Links and
		// outbounds trust the CA, so only the running inbounds change.
		var id uint
		if err = json.Unmarshal(data, &id); err != nil {
			return err
		}
		if err = renewAuthorityTLS(tx, id, time.Now()); err != nil {
			return err
		}
		var inboundIds, serviceIds []uint
		if err = tx.Model(model.Inbound{}).Where("tls_id = ?", id).Pluck("id", &inboundIds).Error; err != nil {
			return err
		}
		if len(inboundIds) > 0 {
			if err = s.InboundService.RestartInbounds(tx, inboundIds); err != nil {
				return err
			}
		}
		if err = tx.Model(model.Service{}).Where("tls_id = ?", id).Pluck("id", &serviceIds).Error; err != nil {
			return err
		}
		if len(serviceIds) > 0 {
			if err = s.ServicesService.RestartServices(tx, serviceIds); err != nil {
				return err
			}
		}
	default:
		return common.NewErrorf("unknown action: %s", action)
	}

	return nil
}

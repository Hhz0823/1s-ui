//go:build openwrt_lite

package service

import "gorm.io/gorm"

func (s *ConfigService) HasXrayInbounds() (bool, error) {
	return false, nil
}

func (s *ConfigService) GetXrayConfig() (*[]byte, error) {
	rawConfig := []byte("{}")
	return &rawConfig, nil
}

func (s *ConfigService) getXrayConfig(_ *gorm.DB) (*[]byte, error) { return s.GetXrayConfig() }

func (s *ConfigService) validatedXrayConfig(db *gorm.DB) (*[]byte, error) {
	return nil, nil
}

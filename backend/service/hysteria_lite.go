//go:build openwrt_lite

package service

import (
	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
)

func hyInstalled() bool                                                       { return false }
func hyHasTracked() bool                                                      { return false }
func reconcileHy(*gorm.DB, bool) error                                        { return nil }
func prepareHy(*gorm.DB, map[uint]bool) (func() (func() error, error), error) { return nil, nil }
func stopHy()                                                                 {}
func hyStatus() map[string]any                                                { return nil }
func hyStats() []model.Stats                                                  { return nil }

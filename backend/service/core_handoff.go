package service

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database/model"
	"gorm.io/gorm"
)

// inboundHandoffPlan describes an inbound DB mutation prepared inside a
// transaction before any live core listener is released or bound.
type inboundHandoffPlan struct {
	hadOld        bool
	oldID         uint
	oldTag        string
	oldCore       string
	oldLimit      core.InboundBandwidthLimit
	oldSingBoxCfg []byte

	hasNew        bool
	newID         uint
	newTag        string
	newCore       string
	newLimit      core.InboundBandwidthLimit
	newSingBoxCfg []byte
}

func dbNeedsXray(db *gorm.DB) (bool, error) {
	var count int64
	err := db.Model(model.Inbound{}).
		Where("core_type = ?", model.CoreTypeXray).
		Count(&count).Error
	if err == nil && count == 0 {
		err = db.Model(&model.Outbound{}).Where("type = ?", "xray").Count(&count).Error
	}
	if err == nil && count == 0 && sharedXrayExits() {
		exits, err := clientXrayExits(db)
		return len(exits) > 0, err
	}
	return count > 0, err
}

func inboundIDsContainHy(tx *gorm.DB, ids []uint) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var count int64
	err := tx.Model(model.Inbound{}).
		Where("id IN ? AND core_type = ?", ids, model.CoreTypeHysteria).
		Count(&count).Error
	return count > 0, err
}

func filterInboundIDsByCore(tx *gorm.DB, ids []uint, coreType string) ([]uint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var matched []uint
	query := tx.Model(model.Inbound{}).Where("id IN ?", ids)
	if coreType == model.CoreTypeSingBox {
		query = query.Where("core_type = ? OR core_type = '' OR core_type IS NULL", model.CoreTypeSingBox)
	} else {
		query = query.Where("core_type = ?", coreType)
	}
	err := query.Pluck("id", &matched).Error
	return matched, err
}

func tlsChangeAffectsHy(tx *gorm.DB, act string, data json.RawMessage) (bool, error) {
	id, err := tlsActionID(act, data)
	if err != nil || id == 0 {
		return false, err
	}
	var count int64
	err = tx.Model(model.Inbound{}).
		Where("tls_id = ? AND core_type = ?", id, model.CoreTypeHysteria).
		Count(&count).Error
	return count > 0, err
}

func tlsActionID(act string, data json.RawMessage) (uint, error) {
	switch act {
	case "new", "edit":
		var tls model.Tls
		if err := json.Unmarshal(data, &tls); err != nil {
			return 0, err
		}
		return tls.Id, nil
	case "renew":
		var id uint
		if err := json.Unmarshal(data, &id); err != nil {
			return 0, err
		}
		return id, nil
	default:
		return 0, nil
	}
}

func tlsAffectedSingBoxResources(db *gorm.DB, act string, data json.RawMessage) ([]uint, []uint, error) {
	if act != "edit" && act != "renew" {
		return nil, nil, nil
	}
	id, err := tlsActionID(act, data)
	if err != nil || id == 0 {
		return nil, nil, err
	}
	var inboundIDs, serviceIDs []uint
	if err := db.Model(model.Inbound{}).
		Where("tls_id = ? AND (core_type = ? OR core_type = '' OR core_type IS NULL)", id, model.CoreTypeSingBox).
		Pluck("id", &inboundIDs).Error; err != nil {
		return nil, nil, err
	}
	if err := db.Model(model.Service{}).Where("tls_id = ?", id).Pluck("id", &serviceIDs).Error; err != nil {
		return nil, nil, err
	}
	return inboundIDs, serviceIDs, nil
}

func xrayShouldApplyLive(xrayRunning, hasNewXray bool) bool {
	if xrayPtr == nil || config.IsXrayDisabled() {
		return false
	}
	if xrayRunning {
		return true
	}
	return hasNewXray && !config.IsXrayOnDemand() && !config.IsSkipCore()
}

func hyShouldRunLive(singBoxRunning, xrayRunning bool) bool {
	return !config.IsSkipCore() || singBoxRunning || xrayRunning || hyHasTracked()
}

func runRollbackStack(stack []func() error) error {
	var rollbackErr error
	for i := len(stack) - 1; i >= 0; i-- {
		if fn := stack[i]; fn != nil {
			if err := fn(); err != nil {
				rollbackErr = errors.Join(rollbackErr, err)
			}
		}
	}
	return rollbackErr
}

// executeInboundHandoff coordinates listener handoff across sing-box, Xray, and
// official Hysteria 2 for an inbound create/edit/delete operation:
//  1. Pre-flight validate all target core configurations before touching live listeners.
//  2. Release the previous core's listener first without stopping unrelated services.
//  3. Bind the target core's listener second.
//  4. Return a LIFO undo closure that releases any newly bound listener before
//     restoring the previous listener if a later step or DB commit fails.
func (s *ConfigService) executeInboundHandoff(tx *gorm.DB, plan *inboundHandoffPlan) (undo func() error, xrayApplied bool, xrayStopped bool, err error) {
	if plan == nil {
		return nil, false, false, nil
	}
	oldCore := ""
	if plan.hadOld {
		oldCore = plan.oldCore
	}
	newCore := ""
	if plan.hasNew {
		newCore = plan.newCore
	}

	affectsXray := oldCore == model.CoreTypeXray || newCore == model.CoreTypeXray
	affectsHy := oldCore == model.CoreTypeHysteria || newCore == model.CoreTypeHysteria
	singBoxRunning := corePtr != nil && corePtr.IsRunning()
	xrayRunning := xrayPtr != nil && xrayPtr.IsRunning()

	var (
		oldXrayConfig *[]byte
		newXrayConfig *[]byte
		applyXray     bool
		stopXray      bool
	)

	// Pre-flight validation before releasing any live listener.
	if affectsXray {
		if err = s.validateXrayConfig(tx); err != nil {
			return nil, false, false, err
		}
		hasNewXray, countErr := dbNeedsXray(tx)
		if countErr != nil {
			return nil, false, false, countErr
		}
		if newCore == model.CoreTypeXray {
			applyXray = xrayShouldApplyLive(xrayRunning, hasNewXray)
		} else {
			applyXray = xrayRunning && xrayPtr != nil && !config.IsXrayDisabled()
		}
		if applyXray {
			if xrayRunning {
				oldXrayConfig, err = s.GetXrayConfig()
				if err != nil {
					return nil, false, false, err
				}
			}
			stopXray = !hasNewXray && (isSingboxOnlyRuntime() || config.IsXrayOnDemand())
			if !stopXray {
				newXrayConfig, err = s.getXrayConfig(tx)
				if err != nil {
					return nil, false, false, err
				}
			}
		}
	}

	// An offline edit can be staged, but a live migration must not silently
	// remove a working listener when its destination is intentionally stopped.
	if oldCore == model.CoreTypeSingBox && singBoxRunning && newCore == model.CoreTypeXray && !applyXray {
		return nil, false, false, errors.New("start Xray before migrating a live sing-box listener")
	}
	if oldCore == model.CoreTypeXray && xrayRunning && newCore == model.CoreTypeSingBox && !singBoxRunning {
		return nil, false, false, errors.New("start sing-box before migrating a live Xray listener")
	}

	if plan.hadOld && oldCore != newCore && newCore == model.CoreTypeSingBox {
		candidate, buildErr := s.GetConfigWithDB("", tx)
		if buildErr != nil {
			return nil, false, false, buildErr
		}
		if err = core.ValidateConfig(*candidate); err != nil {
			return nil, false, false, err
		}
	}

	var applyHy func() (func() error, error)
	if affectsHy {
		id := plan.newID
		if oldCore == model.CoreTypeHysteria {
			id = plan.oldID
		}
		applyHy, err = prepareHy(tx, map[uint]bool{id: true})
		if err != nil {
			return nil, false, false, err
		}
	}

	var rollbacks []func() error
	pushRollback := func(fn func() error) {
		if fn != nil {
			rollbacks = append(rollbacks, fn)
		}
	}
	failWithRollback := func(cause error) (func() error, bool, bool, error) {
		if rbErr := runRollbackStack(rollbacks); rbErr != nil {
			return nil, false, false, errors.Join(cause, rbErr)
		}
		return nil, false, false, cause
	}

	// Phase 1: release previous listener before binding any target core.
	if plan.hadOld {
		switch oldCore {
		case model.CoreTypeSingBox:
			if corePtr != nil {
				oldTag := plan.oldTag
				oldLimit := plan.oldLimit
				oldCfg := plan.oldSingBoxCfg
				if singBoxRunning {
					if remErr := corePtr.RemoveInbound(oldTag); remErr != nil && remErr != os.ErrInvalid {
						return failWithRollback(remErr)
					}
					if inst := corePtr.GetInstance(); inst != nil {
						inst.ConnTracker().CloseConnByInbound(oldTag)
					}
				}
				if !plan.hasNew || newCore != model.CoreTypeSingBox || oldTag != plan.newTag {
					corePtr.RemoveInboundLimit(oldTag)
				}
				pushRollback(func() error {
					corePtr.SetInboundLimit(oldTag, oldLimit)
					if singBoxRunning && oldCfg != nil {
						return corePtr.AddInbound(oldCfg)
					}
					return nil
				})
			}
		case model.CoreTypeHysteria:
			if newCore != model.CoreTypeHysteria && applyHy != nil {
				undoHy, hyErr := applyHy()
				if hyErr != nil {
					return failWithRollback(hyErr)
				}
				pushRollback(undoHy)
			}
		case model.CoreTypeXray:
			if newCore != model.CoreTypeXray && applyXray {
				pushRollback(func() error {
					if oldXrayConfig != nil {
						return xrayPtr.Restart(*oldXrayConfig)
					}
					return xrayPtr.Stop()
				})
				if stopXray {
					if stopErr := xrayPtr.Stop(); stopErr != nil {
						return failWithRollback(stopErr)
					}
					xrayStopped = true
				} else {
					if restartErr := xrayPtr.Restart(*newXrayConfig); restartErr != nil {
						return failWithRollback(restartErr)
					}
				}
				xrayApplied = true
			}
		}
	}

	// Phase 2: bind new listener on the target core (old listener already released).
	if plan.hasNew {
		switch newCore {
		case model.CoreTypeSingBox:
			if corePtr != nil {
				newTag := plan.newTag
				corePtr.SetInboundLimit(newTag, plan.newLimit)
				if !plan.hadOld || oldCore != model.CoreTypeSingBox || plan.oldTag != newTag {
					pushRollback(func() error {
						corePtr.RemoveInboundLimit(newTag)
						return nil
					})
				}
				if singBoxRunning && plan.newSingBoxCfg != nil {
					if addErr := corePtr.AddInbound(plan.newSingBoxCfg); addErr != nil {
						return failWithRollback(addErr)
					}
					pushRollback(func() error {
						remErr := corePtr.RemoveInbound(newTag)
						if remErr == os.ErrInvalid {
							remErr = nil
						}
						if inst := corePtr.GetInstance(); inst != nil {
							inst.ConnTracker().CloseConnByInbound(newTag)
						}
						return remErr
					})
				}
			}
		case model.CoreTypeXray:
			if applyXray {
				pushRollback(func() error {
					if oldXrayConfig != nil {
						return xrayPtr.Restart(*oldXrayConfig)
					}
					return xrayPtr.Stop()
				})
				if restartErr := xrayPtr.Restart(*newXrayConfig); restartErr != nil {
					return failWithRollback(restartErr)
				}
				xrayApplied = true
			}
		case model.CoreTypeHysteria:
			if applyHy != nil {
				undoHy, hyErr := applyHy()
				if hyErr != nil {
					return failWithRollback(hyErr)
				}
				pushRollback(undoHy)
			}
		}
	}

	return func() error {
		return runRollbackStack(rollbacks)
	}, xrayApplied, xrayStopped, nil
}

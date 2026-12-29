package service

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util/common"
	"gorm.io/gorm"
)

var (
	LastUpdate  atomic.Int64
	corePtr     *core.Core
	xrayPtr     *core.XrayRuntime
	startCoreMu sync.RWMutex

	configSaveMu sync.Mutex

	lastStartFailTime time.Time
	startCooldown     = 15 * time.Second
)

type ConfigService struct {
	ClientService
	TlsService
	SettingService
	InboundService
	OutboundService
	ServicesService
	EndpointService
}

type ConfigRevisionConflictError struct {
	Expected uint64
	Current  uint64
}

func (e *ConfigRevisionConflictError) Error() string {
	return "configuration changed; reload before saving"
}

// ConfigApplyError means the database transaction committed before a follow-up operation failed.
type ConfigApplyError struct{ Err error }

func (e *ConfigApplyError) Error() string { return e.Err.Error() }
func (e *ConfigApplyError) Unwrap() error { return e.Err }

type SingBoxConfig struct {
	Log                  json.RawMessage   `json:"log"`
	Dns                  json.RawMessage   `json:"dns"`
	Ntp                  json.RawMessage   `json:"ntp"`
	Inbounds             []json.RawMessage `json:"inbounds"`
	Outbounds            []json.RawMessage `json:"outbounds"`
	Services             []json.RawMessage `json:"services"`
	Endpoints            []json.RawMessage `json:"endpoints"`
	Route                json.RawMessage   `json:"route"`
	Experimental         json.RawMessage   `json:"experimental"`
	Certificate          json.RawMessage   `json:"certificate,omitempty"`
	CertificateProviders json.RawMessage   `json:"certificate_providers,omitempty"`
	HTTPClients          json.RawMessage   `json:"http_clients,omitempty"`
	NetworkNamespaces    json.RawMessage   `json:"network_namespaces,omitempty"`
}

func NewConfigService(singCore *core.Core) *ConfigService {
	corePtr = singCore
	xrayPtr = core.NewXrayRuntime(corePtr)
	service := &ConfigService{}
	if err := service.SyncCoreBandwidthLimits(database.GetDB()); err != nil {
		logger.Warning("load inbound bandwidth limits: ", err)
	}
	return service
}

func (s *ConfigService) startSingBox(config []byte) error {
	return s.startSingBoxWithDB(config, database.GetDB())
}

func (s *ConfigService) startSingBoxWithDB(config []byte, db *gorm.DB) error {
	if err := s.SyncCoreBandwidthLimits(db); err != nil {
		return err
	}
	return corePtr.Start(config)
}

func (s *ConfigService) GetConfig(data string) (*[]byte, error) {
	return s.GetConfigWithDB(data, database.GetDB())
}

// GetConfigWithDB builds a complete sing-box configuration using the supplied
// database handle. Relay pool creation uses a transaction here so the new
// routes and resources can be validated by a core restart before committing.
func (s *ConfigService) GetConfigWithDB(data string, db *gorm.DB) (*[]byte, error) {
	var err error
	if len(data) == 0 {
		var setting model.Setting
		err = db.Where("key = ?", "config").First(&setting).Error
		if database.IsNotFound(err) {
			data = defaultConfig
			err = nil
		} else if err == nil {
			data = setting.Value
		}
		if err != nil {
			return nil, err
		}
	}
	singboxConfig := SingBoxConfig{}
	err = json.Unmarshal([]byte(data), &singboxConfig)
	if err != nil {
		return nil, err
	}

	singboxConfig.Inbounds, err = s.InboundService.GetAllConfig(db)
	if err != nil {
		return nil, err
	}
	singboxConfig.Outbounds, err = s.OutboundService.GetAllConfig(db)
	if err != nil {
		return nil, err
	}
	singboxConfig.Services, err = s.ServicesService.GetAllConfig(db)
	if err != nil {
		return nil, err
	}
	singboxConfig.Endpoints, err = s.EndpointService.GetAllConfig(db)
	if err != nil {
		return nil, err
	}
	applySdwanConfig(db, &singboxConfig)
	applyProxyClientConfig(db, &singboxConfig)
	if err = applyLandingRoutes(db, &singboxConfig); err != nil {
		return nil, err
	}
	rawConfig, err := json.Marshal(singboxConfig)
	if err != nil {
		return nil, err
	}
	return &rawConfig, nil
}

func (s *ConfigService) StartCore() error {
	if !startCoreMu.TryLock() {
		return common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	return s.startCoreWithOpHeld()
}

func (s *ConfigService) startCoreWithOpHeld() error {
	// When Xray owns the low-memory runtime slot, an automatic sing-box start
	// must not create a second resident core. Xray remains active until the
	// administrator explicitly switches back to sing-box.
	exclusive := xrayOwnsExclusiveRuntime(lowResourceExclusiveCoreMode(), xrayPtr != nil && xrayPtr.IsRunning())
	if !exclusive && corePtr != nil && !corePtr.IsRunning() {
		if time.Since(lastStartFailTime) < startCooldown {
			remaining := startCooldown - time.Since(lastStartFailTime)
			logger.Info("start core cooldown ", remaining.Round(time.Second))
			return common.NewErrorf("core restart cooldown active: %s remaining", remaining.Round(time.Second))
		}

		logger.Info("starting core")
		rawConfig, err := s.GetConfig("")
		if err != nil {
			return err
		}
		err = s.startSingBox(*rawConfig)
		if err != nil {
			lastStartFailTime = time.Now()
			logger.Error("start sing-box err:", err.Error())
			return err
		}
		lastStartFailTime = time.Time{}
		logger.Info("sing-box started")
	}

	err := s.ensureXrayCore(false, false)
	err = errors.Join(err, syncHopRules(database.GetDB()))
	if hyErr := reconcileHy(database.GetDB(), true); hyErr != nil {
		err = errors.Join(err, hyErr)
	}
	return err
}

func (s *ConfigService) RestartCore() error {
	if xrayOwnsExclusiveRuntime(lowResourceExclusiveCoreMode(), xrayPtr != nil && xrayPtr.IsRunning()) {
		return s.RestartSingBoxCore()
	}
	startCoreMu.Lock()
	defer startCoreMu.Unlock()
	if err := s.stopCoreWithOpHeld(); err != nil {
		return err
	}
	lastStartFailTime = time.Time{}
	return s.startCoreWithOpHeld()
}

// RestartSingBoxCore leaves concurrent Xray and Hysteria sessions intact.
func (s *ConfigService) RestartSingBoxCore() error {
	if !startCoreMu.TryLock() {
		return common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	return s.restartSingBoxCoreWithOpHeld()
}

func (s *ConfigService) restartSingBoxCoreWithOpHeld() error {
	rawConfig, err := s.GetConfig("")
	if err != nil {
		return err
	}
	xrayWasRunning := lowResourceExclusiveCoreMode() && xrayPtr != nil && xrayPtr.IsRunning()
	var xrayConfig *[]byte
	if xrayWasRunning {
		xrayConfig, err = s.GetXrayConfig()
		if err != nil {
			return err
		}
		if err := xrayPtr.Stop(); err != nil {
			return err
		}
	}
	if corePtr == nil {
		if xrayWasRunning && xrayConfig != nil {
			_ = xrayPtr.Start(*xrayConfig)
		}
		return common.NewError("sing-box runtime is unavailable")
	}
	if corePtr.IsRunning() {
		if err := corePtr.Stop(); err != nil {
			return err
		}
	}
	if err := s.startSingBox(*rawConfig); err != nil {
		if xrayWasRunning && xrayConfig != nil {
			if restoreErr := xrayPtr.Start(*xrayConfig); restoreErr != nil {
				return common.NewErrorf("sing-box start failed: %v; Xray-core rollback also failed: %v", err, restoreErr)
			}
			return common.NewErrorf("sing-box start failed and Xray-core was restored: %v", err)
		}
		return err
	}
	return nil
}

func (s *ConfigService) StopCore() error {
	startCoreMu.Lock()
	defer startCoreMu.Unlock()
	return s.stopCoreWithOpHeld()
}

func (s *ConfigService) stopCoreWithOpHeld() error {
	stopHy()
	result := applyHopRules("")
	if xrayPtr != nil {
		if err := xrayPtr.Stop(); err != nil {
			logger.Warning("stop xray err:", err)
			result = err
		}
	}
	if corePtr != nil {
		if err := corePtr.Stop(); err != nil {
			result = err
		}
	}
	logger.Info("sing-box stopped")
	return result
}

func (s *ConfigService) RestartXrayCoreIfNeeded() error {
	return s.restartXrayCore(false)
}

func (s *ConfigService) RestartXrayCore() error {
	return s.restartXrayCore(true)
}

func (s *ConfigService) restartXrayCore(manual bool) error {
	if !startCoreMu.TryLock() {
		return common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	return s.ensureXrayCore(true, manual)
}

func (s *ConfigService) StartXrayCoreIfNeeded() error {
	if !startCoreMu.TryLock() {
		return common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	return s.ensureXrayCore(false, false)
}

func (s *ConfigService) ensureXrayCore(restart bool, manual bool) error {
	if config.IsXrayDisabled() {
		if xrayPtr != nil && xrayPtr.IsRunning() {
			if err := s.stopXrayCoreAndRestoreSingBox(); err != nil {
				return err
			}
		}
		if manual {
			return common.NewError("Xray-core is disabled on this low-resource server; use sing-box")
		}
		return nil
	}
	// Low-memory installations may have an Xray binary for compatibility, but
	// keep it stopped until the administrator explicitly starts it. If it is
	// already running, automatic config checks still apply updates to it.
	if config.IsXrayOnDemand() && !manual && (xrayPtr == nil || !xrayPtr.IsRunning()) {
		return nil
	}
	if xrayPtr == nil {
		xrayPtr = core.NewXrayRuntime(corePtr)
	}
	// The watchdog runs every five seconds. A healthy concurrent instance
	// already holds the validated configuration applied by the editor.
	if !restart && xrayPtr.IsRunning() && !config.IsXrayOnDemand() && !isSingboxOnlyRuntime() {
		return nil
	}
	hasXray, err := dbNeedsXray(database.GetDB())
	if err != nil {
		return err
	}
	// An installed concurrent core can wait for its first inbound without opening a port.
	if !hasXray && (isSingboxOnlyRuntime() || config.IsXrayOnDemand()) {
		if xrayPtr.IsRunning() {
			return s.stopXrayCoreAndRestoreSingBox()
		}
		if manual {
			return common.NewError("no Xray-core inbound configured; create an inbound with Core = Xray-core first")
		}
		return nil
	}
	if !restart && xrayPtr.IsRunning() {
		return nil
	}
	rawConfig, err := s.GetXrayConfig()
	if err != nil {
		return err
	}
	switchedFromSingBox := manual && shouldSwitchToXrayExclusively(lowResourceExclusiveCoreMode(), corePtr != nil && corePtr.IsRunning())
	if switchedFromSingBox {
		logger.Warning("low-resource exclusive core mode: stopping sing-box before starting Xray")
		if err := corePtr.Stop(); err != nil {
			return common.NewErrorf("could not stop sing-box before starting Xray-core: %v", err)
		}
	}
	var startErr error
	if restart {
		startErr = xrayPtr.Restart(*rawConfig)
	} else if !xrayPtr.IsRunning() {
		startErr = xrayPtr.Start(*rawConfig)
	}
	if startErr != nil && switchedFromSingBox {
		singConfig, configErr := s.GetConfig("")
		if configErr == nil {
			configErr = s.startSingBox(*singConfig)
		}
		if configErr != nil {
			return common.NewErrorf("Xray-core start failed: %v; sing-box restore failed: %v", startErr, configErr)
		}
		return common.NewErrorf("Xray-core start failed and sing-box was restored: %v", startErr)
	}
	return startErr
}

func shouldSwitchToXrayExclusively(lowResource, singBoxRunning bool) bool {
	return lowResource && singBoxRunning
}

func xrayOwnsExclusiveRuntime(lowResource, xrayRunning bool) bool {
	return lowResource && xrayRunning
}

func shouldRestoreSingBoxAfterXrayStop(lowResource, xrayWasRunning, singBoxRunning, skipCore bool) bool {
	return lowResource && xrayWasRunning && !singBoxRunning && !skipCore
}

func (s *ConfigService) StopXrayCore() error {
	if !startCoreMu.TryLock() {
		return common.NewError("core operation already in progress")
	}
	defer startCoreMu.Unlock()
	return s.stopXrayCoreAndRestoreSingBox()
}

// stopXrayCoreAndRestoreSingBox runs with the core-operation lock held. On a
// low-memory host, stopping the currently selected Xray runtime switches the
// single runtime slot back to sing-box unless the panel is in safe mode.
func (s *ConfigService) stopXrayCoreAndRestoreSingBox() error {
	if xrayPtr == nil {
		return nil
	}
	wasRunning := xrayPtr.IsRunning()
	shouldRestore := shouldRestoreSingBoxAfterXrayStop(
		lowResourceExclusiveCoreMode(),
		wasRunning,
		corePtr != nil && corePtr.IsRunning(),
		config.IsSkipCore(),
	)
	var singConfig *[]byte
	var xrayConfig *[]byte
	var err error
	if shouldRestore {
		if corePtr == nil {
			return common.NewError("sing-box runtime is unavailable")
		}
		singConfig, err = s.GetConfig("")
		if err != nil {
			return common.NewErrorf("cannot switch from Xray-core to sing-box: %v", err)
		}
		if xrayConfig, err = s.GetXrayConfig(); err != nil {
			return common.NewErrorf("cannot prepare Xray-core rollback: %v", err)
		}
	}
	if err := xrayPtr.Stop(); err != nil {
		return err
	}
	if !shouldRestore {
		return nil
	}
	if err := s.startSingBox(*singConfig); err != nil {
		if xrayConfig != nil {
			if restoreErr := xrayPtr.Start(*xrayConfig); restoreErr != nil {
				return common.NewErrorf("sing-box start failed: %v; Xray-core rollback also failed: %v", err, restoreErr)
			}
			return common.NewErrorf("sing-box start failed and Xray-core was restored: %v", err)
		}
		return common.NewErrorf("Xray-core stopped, but sing-box could not be restored: %v", err)
	}
	logger.Info("low-resource exclusive core mode: sing-box restored after stopping Xray")
	return nil
}

func (s *ConfigService) CheckOutbound(tag string, link string) core.CheckOutboundResult {
	if tag == "" {
		return core.CheckOutboundResult{Error: "missing query parameter: tag"}
	}
	if corePtr == nil || !corePtr.IsRunning() {
		return core.CheckOutboundResult{Error: "core not running"}
	}
	return corePtr.CheckOutbound(corePtr.GetCtx(), tag, link)
}

func (s *ConfigService) CheckWarp(tag string, link string) core.CheckWarpResult {
	if tag == "" {
		return core.CheckWarpResult{Error: "missing query parameter: tag"}
	}
	if corePtr == nil || !corePtr.IsRunning() {
		return core.CheckWarpResult{Error: "core not running"}
	}
	return corePtr.CheckWarp(corePtr.GetCtx(), tag, link)
}

// RefreshClientAccess applies expiry and quota changes committed outside the editor.
func (s *ConfigService) RefreshClientAccess(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	startCoreMu.Lock()
	defer startCoreMu.Unlock()
	db := database.GetDB()
	result := s.InboundService.RestartInbounds(db, ids)
	if xrayPtr != nil && xrayPtr.IsRunning() {
		affected, err := inboundIDsContainXray(db, ids)
		if err == nil && affected {
			err = s.ensureXrayCore(true, false)
		}
		result = errors.Join(result, err)
	}
	hyAffected, hyCheckErr := inboundIDsContainHy(db, ids)
	if hyCheckErr != nil {
		result = errors.Join(result, hyCheckErr)
	} else if hyAffected {
		result = errors.Join(result, reconcileHy(db, false))
	}
	return result
}

func inboundIDsContainXray(tx *gorm.DB, ids []uint) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var count int64
	err := tx.Model(model.Inbound{}).
		Where("id IN ? AND core_type = ?", ids, model.CoreTypeXray).
		Count(&count).Error
	return count > 0, err
}

func inboundChangeAffectsXray(tx *gorm.DB, act string, data json.RawMessage) (bool, error) {
	switch act {
	case "new", "edit":
		var inbound model.Inbound
		if err := inbound.UnmarshalJSON(data); err != nil {
			return false, err
		}
		if err := checkListenConflict(tx, &inbound, act == "edit"); err != nil {
			return false, err
		}
		if inbound.RuntimeCore() == model.CoreTypeXray {
			return true, nil
		}
		if act == "new" {
			return false, nil
		}
		var oldInbound model.Inbound
		err := tx.Model(model.Inbound{}).Select("core_type").Where("id = ?", inbound.Id).First(&oldInbound).Error
		return oldInbound.RuntimeCore() == model.CoreTypeXray, err
	case "del":
		var tag string
		if err := json.Unmarshal(data, &tag); err != nil {
			return false, err
		}
		var inbound model.Inbound
		err := tx.Model(model.Inbound{}).Select("core_type").Where("tag = ?", tag).First(&inbound).Error
		return inbound.RuntimeCore() == model.CoreTypeXray, err
	default:
		return false, nil
	}
}

func tlsChangeAffectsXray(tx *gorm.DB, act string, data json.RawMessage) (bool, error) {
	var tls model.Tls
	switch act {
	case "new", "edit":
		if err := json.Unmarshal(data, &tls); err != nil {
			return false, err
		}
	case "renew":
		if err := json.Unmarshal(data, &tls.Id); err != nil {
			return false, err
		}
	default:
		return false, nil
	}
	if tls.Id == 0 {
		return false, nil
	}
	var count int64
	err := tx.Model(model.Inbound{}).
		Where("tls_id = ? AND core_type = ?", tls.Id, model.CoreTypeXray).
		Count(&count).Error
	return count > 0, err
}

func (s *ConfigService) CurrentRevision() (uint64, error) {
	var revision uint64
	err := database.GetDB().Model(&model.Changes{}).Select("COALESCE(MAX(id), 0)").Scan(&revision).Error
	return revision, err
}

func (s *ConfigService) SaveWithRevision(expected uint64, obj string, act string, data json.RawMessage, initUsers string, loginUser string, hostname string) ([]string, uint64, error) {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	current, err := s.CurrentRevision()
	if err != nil {
		return nil, current, err
	}
	if current != expected {
		return nil, current, &ConfigRevisionConflictError{Expected: expected, Current: current}
	}
	objs, err := s.saveLocked(obj, act, data, initUsers, loginUser, hostname)
	if err != nil {
		if len(objs) != 0 {
			current, _ = s.CurrentRevision()
		}
		return objs, current, err
	}
	current, err = s.CurrentRevision()
	return objs, current, err
}

func (s *ConfigService) Save(obj string, act string, data json.RawMessage, initUsers string, loginUser string, hostname string) (objs []string, err error) {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	return s.saveLocked(obj, act, data, initUsers, loginUser, hostname)
}

func (s *ConfigService) saveLocked(obj string, act string, data json.RawMessage, initUsers string, loginUser string, hostname string) (objs []string, err error) {
	objs = []string{obj}
	restartXray := false
	affectsHy := false
	restartWithConfig := false
	runtimeMayHaveChanged := false
	frontendEntryChanged := false
	clearTrafficStats := false
	statsPersistenceLocked := false
	var oldSingBoxConfig, oldXrayConfig, candidateXrayConfig *[]byte
	xrayApplied := false
	handoffXrayApplied := false
	handoffXrayStopped := false
	singBoxChanged := false
	var inboundPlan *inboundHandoffPlan
	var editPlan runtimeEdit
	var undoHandoff func() error
	var undoHy func() error
	var applyHy func() (func() error, error)
	var clientSingBoxInbounds []uint
	var restoreSingBoxInboundIDs []uint
	var restoreSingBoxServiceIDs []uint
	var hyStrictIDs map[uint]bool

	// Serialize listener changes with lifecycle operations and the health check.
	startCoreMu.Lock()
	defer startCoreMu.Unlock()

	db := database.GetDB()
	tx := db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	committed := false
	previousHops := activeHopRules
	defer func() {
		if statsPersistenceLocked {
			statsPersistenceMu.Unlock()
		}
		if !committed {
			if previousHops != activeHopRules {
				err = errors.Join(err, applyHopRules(previousHops))
			}
			if rollbackErr := tx.Rollback().Error; rollbackErr != nil && err == nil {
				err = rollbackErr
			}
			if undoHandoff != nil {
				if rbErr := undoHandoff(); rbErr != nil {
					err = common.NewErrorf("%v; runtime rollback failed: %v", err, rbErr)
				}
			}
			if undoHy != nil {
				if rbErr := undoHy(); rbErr != nil {
					err = common.NewErrorf("%v; Hysteria 2 rollback failed: %v", err, rbErr)
				}
			}
			if xrayApplied {
				var restoreErr error
				if oldXrayConfig != nil {
					restoreErr = xrayPtr.Restart(*oldXrayConfig)
				} else {
					restoreErr = xrayPtr.Stop()
				}
				if restoreErr != nil {
					err = common.NewErrorf("%v; Xray rollback failed: %v", err, restoreErr)
				}
			}
			if len(restoreSingBoxInboundIDs) > 0 && corePtr != nil && corePtr.IsRunning() {
				if rbErr := s.InboundService.RestartInbounds(db, restoreSingBoxInboundIDs); rbErr != nil {
					logger.Error("restore sing-box inbounds after failed save:", rbErr)
					err = common.NewErrorf("%v; failed to restore sing-box inbounds: %v", err, rbErr)
				}
			}
			if len(restoreSingBoxServiceIDs) > 0 && corePtr != nil && corePtr.IsRunning() {
				if rbErr := s.ServicesService.RestartServices(db, restoreSingBoxServiceIDs); rbErr != nil {
					logger.Error("restore sing-box services after failed save:", rbErr)
					err = common.NewErrorf("%v; failed to restore sing-box services: %v", err, rbErr)
				}
			}
			if singBoxChanged {
				var restoreErr error
				if oldSingBoxConfig != nil {
					restoreErr = s.restoreSingBoxConfig(*oldSingBoxConfig)
				} else if corePtr != nil && corePtr.IsRunning() {
					restoreErr = corePtr.Stop()
				}
				if restoreErr != nil {
					logger.Error("restore sing-box after failed config save:", restoreErr)
					err = common.NewErrorf("%v; failed to restore sing-box: %v", err, restoreErr)
				}
			} else if err != nil && runtimeMayHaveChanged && corePtr != nil && corePtr.IsRunning() {
				if restoreErr := s.restartSingBoxCoreWithOpHeld(); restoreErr != nil {
					logger.Error("restore core after failed save:", restoreErr)
					err = common.NewErrorf("%v; failed to restore core: %v", err, restoreErr)
				}
			}
		}
	}()

	switch obj {
	case "clients":
		var inboundIds []uint
		inboundIds, err = s.ClientService.Save(tx, act, data, hostname)
		if err == nil && len(inboundIds) > 0 {
			objs = append(objs, "inbounds")
			clientSingBoxInbounds, err = filterInboundIDsByCore(tx, inboundIds, model.CoreTypeSingBox)
			if err == nil {
				restartXray, err = inboundIDsContainXray(tx, inboundIds)
			}
			if err == nil {
				var hyIds []uint
				hyIds, err = filterInboundIDsByCore(tx, inboundIds, model.CoreTypeHysteria)
				if err == nil && len(hyIds) > 0 {
					affectsHy = true
					hyStrictIDs = make(map[uint]bool, len(hyIds))
					for _, id := range hyIds {
						hyStrictIDs[id] = true
					}
				}
			}
		}
	case "tls":
		var tlsInbounds, tlsServices []uint
		tlsInbounds, tlsServices, err = tlsAffectedSingBoxResources(db, act, data)
		if err == nil {
			restoreSingBoxInboundIDs = tlsInbounds
			restoreSingBoxServiceIDs = tlsServices
			err = s.TlsService.Save(tx, act, data, hostname)
		}
		if err == nil {
			restartXray, err = tlsChangeAffectsXray(tx, act, data)
		}
		if err == nil {
			affectsHy, err = tlsChangeAffectsHy(tx, act, data)
			if err == nil && affectsHy {
				if tlsID, idErr := tlsActionID(act, data); idErr == nil && tlsID > 0 {
					var hyIds []uint
					if err = tx.Model(model.Inbound{}).
						Where("tls_id = ? AND core_type = ?", tlsID, model.CoreTypeHysteria).
						Pluck("id", &hyIds).Error; err == nil && len(hyIds) > 0 {
						hyStrictIDs = make(map[uint]bool, len(hyIds))
						for _, id := range hyIds {
							hyStrictIDs[id] = true
						}
					}
				}
			}
		}
		objs = append(objs, "clients", "inbounds")
	case "inbounds":
		inboundPlan, err = s.InboundService.prepareInboundSave(tx, act, data, initUsers, hostname)
		objs = append(objs, "clients")
	case "xrayRoutes":
		err = saveXrayRoutes(tx, act, data)
		restartXray = err == nil
	case "outbounds":
		err = s.OutboundService.prepareSave(tx, act, data, &editPlan)
		restartWithConfig, restartXray = editPlan.reload, editPlan.xray
	case "services":
		err = s.ServicesService.prepareSave(tx, act, data, &editPlan)
	case "endpoints":
		err = s.EndpointService.prepareSave(tx, act, data, &editPlan)
		restartWithConfig = editPlan.reload
	case "config":
		err = s.SettingService.SaveConfig(tx, data)
		if err != nil {
			return nil, err
		}
		restartWithConfig = true
	case "settings":
		frontendEntryChanged, err = frontendEntrySettingsChanged(data)
		if err == nil {
			var settings map[string]string
			if err = json.Unmarshal(data, &settings); err == nil {
				clearTrafficStats = settings["trafficAge"] == "0"
				if clearTrafficStats {
					statsPersistenceMu.Lock()
					statsPersistenceLocked = true
				}
			}
		}
		if err == nil {
			err = s.SettingService.Save(tx, data)
		}
	default:
		return nil, common.NewError("unknown object: ", obj)
	}
	if err != nil {
		return nil, err
	}

	if obj != "inbounds" {
		if restartXray {
			if candidateXrayConfig, err = s.validatedXrayConfig(tx); err != nil {
				return nil, err
			}
		}
		if affectsHy {
			if applyHy, err = prepareHy(tx, hyStrictIDs); err != nil {
				return nil, err
			}
		}
	}

	history := data
	if editPlan.native {
		history = json.RawMessage(`{"type":"xray"}`)
	} else if editPlan.tsubasa {
		history = json.RawMessage(`{"type":"tsubasa"}`)
	}
	dt := time.Now().Unix()
	err = tx.Create(&model.Changes{
		DateTime: dt,
		Actor:    loginUser,
		Key:      obj,
		Action:   act,
		Obj:      history,
	}).Error
	if err != nil {
		return nil, err
	}

	if obj == "inbounds" {
		undoHandoff, handoffXrayApplied, handoffXrayStopped, err = s.executeInboundHandoff(tx, inboundPlan)
		if err != nil {
			return nil, err
		}
	}

	if (editPlan.remove != "" || editPlan.config != nil) && !restartWithConfig && corePtr.IsRunning() {
		runtimeMayHaveChanged = true
		if err = editPlan.apply(obj); err != nil {
			return nil, err
		}
	}

	if obj == "clients" && len(clientSingBoxInbounds) > 0 && corePtr != nil && corePtr.IsRunning() {
		restoreSingBoxInboundIDs = clientSingBoxInbounds
		if err = s.InboundService.RestartInbounds(tx, clientSingBoxInbounds); err != nil {
			return nil, common.NewErrorf("failed to update users for inbounds: %v", err)
		}
	}

	if restartWithConfig {
		var newConfig *[]byte
		source := ""
		if obj == "config" {
			source = string(data)
		}
		if newConfig, err = s.GetConfigWithDB(source, tx); err != nil {
			return nil, err
		}
		if err = core.ValidateConfig(*newConfig); err != nil {
			return nil, err
		}
		singBoxRunning := corePtr != nil && corePtr.IsRunning()
		exclusiveXray := xrayOwnsExclusiveRuntime(lowResourceExclusiveCoreMode(), xrayPtr != nil && xrayPtr.IsRunning())
		if corePtr != nil && !exclusiveXray && (!config.IsSkipCore() || singBoxRunning) {
			if singBoxRunning {
				oldSingBoxConfig, err = s.GetConfig("")
				if err != nil {
					return nil, err
				}
			}
			singBoxChanged = true
			if singBoxRunning {
				if err = corePtr.Stop(); err != nil {
					return nil, err
				}
			}
			if err = s.startSingBoxWithDB(*newConfig, tx); err != nil {
				return nil, err
			}
		}
	}

	// Xray -test checks syntax but never binds ports. Apply the candidate
	// before committing so an external listener cannot leave a broken DB.
	if obj != "inbounds" && restartXray {
		hasNewXray := candidateXrayConfig != nil
		xrayRunning := xrayPtr != nil && xrayPtr.IsRunning()
		if xrayShouldApplyLive(xrayRunning, hasNewXray) {
			if xrayRunning {
				oldXrayConfig, err = s.GetXrayConfig()
				if err != nil {
					return nil, err
				}
			}
			if !hasNewXray && (isSingboxOnlyRuntime() || config.IsXrayOnDemand()) {
				xrayApplied = true
				if err = xrayPtr.Stop(); err != nil {
					return nil, err
				}
			} else {
				if !hasNewXray {
					// Keep a resident core running after deleting its last listener.
					if candidateXrayConfig, err = s.getXrayConfig(tx); err != nil {
						return nil, err
					}
				}
				xrayApplied = true
				if err = xrayPtr.Restart(*candidateXrayConfig); err != nil {
					return nil, err
				}
			}
		}
	}

	if applyHy != nil {
		undoHy, err = applyHy()
		if err != nil {
			return nil, err
		}
	}

	if obj == "inbounds" {
		if err = syncHopRules(tx); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit().Error; err != nil {
		return nil, err
	}
	committed = true
	if clearTrafficStats {
		invalidatePersistedInboundTraffic()
		statsPersistenceMu.Unlock()
		statsPersistenceLocked = false
	}
	LastUpdate.Store(time.Now().UnixMilli())
	if frontendEntryChanged {
		if err = MarkFrontendEntryApplyRequired(); err != nil {
			return objs, &ConfigApplyError{common.NewErrorf("settings saved, but the frontend entry could not be marked for apply: %v", err)}
		}
	}

	if handoffXrayApplied || xrayApplied {
		if handoffXrayStopped && lowResourceExclusiveCoreMode() && corePtr != nil && !corePtr.IsRunning() && !config.IsSkipCore() {
			if err = s.startCoreWithOpHeld(); err != nil {
				return objs, &ConfigApplyError{common.NewErrorf("configuration saved, but core update failed: %v", err)}
			}
		}
		return objs, nil
	}
	if restartWithConfig {
		if singBoxChanged {
			logger.Info("sing-box restarted with new config")
			err = s.ensureXrayCore(false, false)
		}
	} else if corePtr != nil && !corePtr.IsRunning() {
		if shouldReloadRunningXray(restartXray, xrayPtr != nil && xrayPtr.IsRunning()) {
			err = s.ensureXrayCore(true, false)
		} else if config.IsSkipCore() {
			logger.Info("configuration saved in safe mode; proxy core remains stopped")
			if restartXray && xrayPtr != nil && xrayPtr.IsRunning() {
				err = s.ensureXrayCore(true, false)
			}
		} else {
			err = s.startCoreWithOpHeld()
		}
	} else if restartXray {
		err = s.ensureXrayCore(true, false)
	}
	if err != nil {
		return objs, &ConfigApplyError{common.NewErrorf("configuration saved, but core update failed: %v", err)}
	}
	return objs, nil
}

func shouldReloadRunningXray(configurationChanged, xrayRunning bool) bool {
	return configurationChanged && xrayRunning
}

func (s *ConfigService) CheckChanges(lu string) (bool, error) {
	if lu == "" {
		return true, nil
	}
	intLu, err := strconv.ParseInt(lu, 10, 64)
	if err != nil {
		return false, err
	}
	lastUpdate := LastUpdate.Load()
	if lastUpdate == 0 {
		db := database.GetDB()
		var count int64
		changeTime := intLu
		if changeTime > 1_000_000_000_000 {
			changeTime /= 1000
		}
		err = db.Model(model.Changes{}).Where("date_time > ?", changeTime).Count(&count).Error
		if err == nil {
			LastUpdate.Store(time.Now().UnixMilli())
		}
		return count > 0, err
	}
	return lastUpdate > intLu, nil
}

func (s *ConfigService) GetChanges(actor string, chngKey string, count string) []model.Changes {
	c, _ := strconv.Atoi(count)
	db := database.GetDB()
	query := db.Model(model.Changes{}).Where("id > ?", 0)
	if len(actor) > 0 {
		query = query.Where("actor = ?", actor)
	}
	if len(chngKey) > 0 {
		query = query.Where("key = ?", chngKey)
	}
	if c > 0 {
		query = query.Limit(c)
	}
	var chngs []model.Changes
	err := query.Order("id desc").Scan(&chngs).Error
	if err != nil {
		logger.Warning(err)
	}
	return chngs
}

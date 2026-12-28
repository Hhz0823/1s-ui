package service

import (
	"strings"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util/common"
	"gorm.io/gorm"
)

const (
	controllerModeKey      = "controllerMode"
	controllerModeAuto     = "auto"
	controllerModeEnabled  = "enabled"
	controllerModeDisabled = "disabled"

	ControllerProfileClient     = "client"
	ControllerProfileFull       = "full"
	ControllerProfileMonitor    = "monitor"
	ControllerWorkspaceCommerce = "commerce"
)

type ControllerModeStatus struct {
	Mode           string `json:"mode"`
	Profile        string `json:"profile"`
	Enabled        bool   `json:"enabled"`
	MonitorOnly    bool   `json:"monitor_only"`
	CanControl     bool   `json:"can_control"`
	Configured     string `json:"configured"`
	Inherited      bool   `json:"inherited"`
	CanEnable      bool   `json:"can_enable"`
	AgentCount     int    `json:"agent_count"`
	CPUCores       int    `json:"cpu_cores"`
	MemoryBytes    uint64 `json:"memory_bytes"`
	MinCPUCores    int    `json:"min_cpu_cores"`
	MinMemoryBytes uint64 `json:"min_memory_bytes"`
	// Legacy fields remain in the API for older clients.
	Lite               bool   `json:"lite"`
	SingboxOnly        bool   `json:"singbox_only"`
	LiteMinCPUCores    int    `json:"lite_min_cpu_cores"`
	LiteMinMemoryBytes uint64 `json:"lite_min_memory_bytes"`
}

// controllerCapacity reports the host's CPU cores and memory. Tests replace it.
var controllerCapacity = currentClusterCapacity

func (s *SettingService) GetControllerModeStatus() (*ControllerModeStatus, error) {
	configured, err := s.getString(controllerModeKey)
	if err != nil {
		return nil, err
	}
	configured = strings.ToLower(strings.TrimSpace(configured))

	agentCount := 0
	if db := database.GetDB(); db != nil {
		var count int64
		if err := db.Model(&model.AgentNode{}).Count(&count).Error; err != nil {
			return nil, err
		}
		agentCount = int(count)
	}
	enrollmentHash, _ := s.getString(agentEnrollmentKey)
	legacyController := agentCount > 0 || len(strings.TrimSpace(enrollmentHash)) == 64 || config.IsControllerModeRequested()
	profile := ControllerProfileClient
	inherited := false
	switch configured {
	case ControllerProfileFull, controllerModeEnabled, ControllerWorkspaceCommerce:
		profile = ControllerProfileFull
	case ControllerProfileMonitor:
		profile = ControllerProfileMonitor
	case ControllerProfileClient, controllerModeDisabled:
		profile = ControllerProfileClient
	default:
		configured = controllerModeAuto
		if legacyController {
			profile = ControllerProfileFull
			inherited = true
		}
	}
	enabled := profile != ControllerProfileClient
	cpuCount, memoryBytes := controllerCapacity()

	mode := "client"
	if enabled {
		mode = "controller"
	}
	return &ControllerModeStatus{
		Mode:           mode,
		Profile:        profile,
		Enabled:        enabled,
		MonitorOnly:    profile == ControllerProfileMonitor,
		CanControl:     profile == ControllerProfileFull,
		Configured:     configured,
		Inherited:      inherited,
		CanEnable:      meetsClusterRequirements(cpuCount, memoryBytes),
		AgentCount:     agentCount,
		CPUCores:       cpuCount,
		MemoryBytes:    memoryBytes,
		MinCPUCores:    MinClusterCPUCores,
		MinMemoryBytes: MinClusterMemBytes,

		Lite:               false,
		SingboxOnly:        singboxOnlyRuntime(),
		LiteMinCPUCores:    MinClusterCPUCores,
		LiteMinMemoryBytes: MinClusterMemBytes,
	}, nil
}

func (s *SettingService) IsControllerModeEnabled() (bool, error) {
	status, err := s.GetControllerModeStatus()
	if err != nil {
		return false, err
	}
	return status.Enabled, nil
}

func (s *SettingService) RequireControllerMode() error {
	enabled, err := s.IsControllerModeEnabled()
	if err != nil {
		return err
	}
	if !enabled {
		return common.NewError("controller mode is disabled; enable it in panel settings first")
	}
	return nil
}

func (s *SettingService) RequireControllerControl() error {
	status, err := s.GetControllerModeStatus()
	if err != nil {
		return err
	}
	if !status.CanControl {
		return common.NewError("controller profile does not allow remote control")
	}
	return nil
}

func (s *SettingService) SetControllerMode(enabled bool) (*ControllerModeStatus, error) {
	profile := ControllerProfileClient
	configured := controllerModeDisabled
	if enabled {
		profile = ControllerProfileFull
		configured = controllerModeEnabled
	}
	return s.setControllerProfile(profile, configured)
}

func (s *SettingService) SetControllerProfile(profile string) (*ControllerModeStatus, error) {
	profile = strings.ToLower(strings.TrimSpace(profile))
	return s.setControllerProfile(profile, profile)
}

func validateControllerProfile(profile string) error {
	switch profile {
	case ControllerProfileClient:
		return nil
	case ControllerProfileMonitor, ControllerProfileFull, ControllerWorkspaceCommerce:
		cpu, memory := controllerCapacity()
		return controllerHostError(cpu, memory)
	default:
		return common.NewError("unknown controller profile")
	}
}

// Persist the role and invalidate outstanding enrollment credentials together.
func storeControllerProfile(tx *gorm.DB, profile, configured string) error {
	if err := tx.Where(&model.Setting{Key: controllerModeKey}).Assign(model.Setting{Value: configured}).FirstOrCreate(&model.Setting{}).Error; err != nil {
		return err
	}
	if profile != ControllerProfileClient {
		return nil
	}
	if err := tx.Model(&model.Setting{}).Where("key = ?", agentEnrollmentKey).Update("value", "").Error; err != nil {
		return err
	}
	return tx.Model(&model.AgentNode{}).Where("1 = 1").Updates(map[string]interface{}{
		"pair_code_hash": "", "pair_expires_at": 0,
	}).Error
}

func (s *SettingService) setControllerProfile(profile, configured string) (*ControllerModeStatus, error) {
	if err := validateControllerProfile(profile); err != nil {
		return nil, err
	}
	if err := database.GetDB().Transaction(func(tx *gorm.DB) error { return storeControllerProfile(tx, profile, configured) }); err != nil {
		return nil, err
	}
	s.CloseAgentAddressPairing()
	invalidateHostRequirementsCache()
	status, err := s.GetControllerModeStatus()
	if err != nil {
		return nil, err
	}
	if status.MonitorOnly {
		StopTsubasa()
		StopLinks()
	}
	if !status.CanControl {
		domainDNS.change.Lock()
		_ = domainDNS.configure(DNSConfig{}, false)
		domainDNS.change.Unlock()
	} else if !(&SdwanService{}).DNSState().Listening {
		if err := StartDomainDNS(); err != nil {
			return status, common.NewErrorf("profile saved; DNS startup failed: %v", err)
		}
	}
	return status, nil
}

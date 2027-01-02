package service

import (
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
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

// GetControllerModeStatus reports the unified default proxy + monitoring panel
// status. Runtime role switching has been removed; every standard panel
// provides both proxy management and server monitoring out of the box.
func (s *SettingService) GetControllerModeStatus() (*ControllerModeStatus, error) {
	agentCount := 0
	if db := database.GetDB(); db != nil {
		var count int64
		if err := db.Model(&model.AgentNode{}).Count(&count).Error; err != nil {
			return nil, err
		}
		agentCount = int(count)
	}
	cpuCount, memoryBytes := controllerCapacity()

	return &ControllerModeStatus{
		Mode:           "controller",
		Profile:        ControllerProfileFull,
		Enabled:        true,
		MonitorOnly:    false,
		CanControl:     true,
		Configured:     ControllerProfileFull,
		Inherited:      false,
		CanEnable:      true,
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
	return true, nil
}

func (s *SettingService) RequireControllerMode() error {
	return nil
}

func (s *SettingService) RequireControllerControl() error {
	return nil
}

// SetControllerMode is retained as a backwards-compatible endpoint for older
// clients; the panel always operates in unified proxy + monitor mode.
func (s *SettingService) SetControllerMode(_ bool) (*ControllerModeStatus, error) {
	return s.ensureUnifiedPanelMode()
}

// SetControllerProfile is retained as a backwards-compatible endpoint for older
// clients; the panel always operates in unified proxy + monitor mode.
func (s *SettingService) SetControllerProfile(_ string) (*ControllerModeStatus, error) {
	return s.ensureUnifiedPanelMode()
}

func (s *SettingService) ensureUnifiedPanelMode() (*ControllerModeStatus, error) {
	invalidateHostRequirementsCache()
	status, err := s.GetControllerModeStatus()
	if err != nil {
		return nil, err
	}
	if !(&SdwanService{}).DNSState().Listening {
		if err := StartDomainDNS(); err != nil {
			return status, err
		}
	}
	return status, nil
}

package service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	panelutil "github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

type ServerService struct{}

func (s *ServerService) GetStatus(request string) *map[string]interface{} {
	status := make(map[string]interface{}, 0)
	requests := strings.Split(request, ",")
	for _, req := range requests {
		switch req {
		case "cpu":
			status["cpu"] = s.GetCpuPercent()
		case "lod":
			status["lod"] = s.GetLoadInfo()
		case "mem":
			status["mem"] = s.GetMemInfo()
		case "dsk":
			status["dsk"] = s.GetDiskInfo()
		case "dio":
			status["dio"] = s.GetDiskIO()
		case "swp":
			status["swp"] = s.GetSwapInfo()
		case "net":
			status["net"] = s.GetNetInfo()
		case "sys":
			status["sys"] = s.GetSystemInfo()
		case "sbd":
			status["sbd"] = s.GetSingboxInfo()
			status["sub"] = s.GetSubInfo()
		case "sub":
			status["sub"] = s.GetSubInfo()
		case "xry":
			xray := s.GetXrayInfo()
			available := panelXrayVersion() != ""
			if available {
				xray["missing_protocols"] = missingXrayProtocols()
			}
			xray["binary_available"] = available
			status["xry"] = xray
			status["hy2"] = hyStatus()
		case "db":
			status["db"] = s.GetDatabaseInfo()
		case "dpl", "deployment":
			status["deployment"] = (&SettingService{}).GetDeploymentStatus()
		}
	}
	return &status
}

func (s *ServerService) GetCpuPercent() float64 {
	percents, err := cpu.Percent(0, false)
	if err != nil {
		logger.Warning("get cpu percent failed:", err)
		return 0
	}
	if len(percents) == 0 {
		return 0
	}
	return percents[0]
}

// GetLoadInfo returns the 1/5/15-minute load averages with the logical CPU
// count, from which the panel derives BaoTa's load gauge (load1 against twice
// the CPU count). Systems without load averages report only the CPU count.
func (s *ServerService) GetLoadInfo() map[string]interface{} {
	info := map[string]interface{}{"cpus": runtime.NumCPU()}
	if count, err := cpu.Counts(true); err == nil && count > 0 {
		info["cpus"] = count
	}
	average, err := load.Avg()
	if err != nil {
		return info
	}
	info["load1"] = average.Load1
	info["load5"] = average.Load5
	info["load15"] = average.Load15
	return info
}

func (s *ServerService) GetMemInfo() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	memInfo, err := mem.VirtualMemory()
	if err != nil {
		logger.Warning("get virtual memory failed:", err)
	} else {
		info["current"] = memInfo.Used
		info["total"] = memInfo.Total
	}
	return info
}

func (s *ServerService) GetDiskInfo() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	diskInfo, err := disk.Usage("/")
	if err != nil {
		logger.Warning("get disk usage failed:", err)
	} else {
		info["current"] = diskInfo.Used
		info["total"] = diskInfo.Total
	}
	return info
}

func (s *ServerService) GetDiskIO() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	ioStats, err := disk.IOCounters()
	if err != nil {
		logger.Warning("get disk io counters failed:", err)
	} else if len(ioStats) > 0 {
		infoR, infoW := uint64(0), uint64(0)
		for _, ioStat := range ioStats {
			infoR += ioStat.ReadBytes
			infoW += ioStat.WriteBytes
		}
		info["read"] = infoR
		info["write"] = infoW
	} else {
		logger.Warning("can not find disk io counters")
	}
	return info
}

func (s *ServerService) GetSwapInfo() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	swapInfo, err := mem.SwapMemory()
	if err != nil {
		logger.Warning("get swap memory failed:", err)
	} else {
		info["current"] = swapInfo.Used
		info["total"] = swapInfo.Total
	}
	return info
}

func (s *ServerService) GetNetInfo() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	ioStats, err := net.IOCounters(false)
	if err != nil {
		logger.Warning("get io counters failed:", err)
	} else if len(ioStats) > 0 {
		ioStat := ioStats[0]
		info["sent"] = ioStat.BytesSent
		info["recv"] = ioStat.BytesRecv
		info["psent"] = ioStat.PacketsSent
		info["precv"] = ioStat.PacketsRecv
	} else {
		logger.Warning("can not find io counters")
	}
	return info
}

type SubServerStatus struct {
	Running     bool   `json:"running"`
	Retrying    bool   `json:"retrying"`
	Listen      string `json:"listen,omitempty"`
	Port        int    `json:"port,omitempty"`
	Address     string `json:"address,omitempty"`
	TLS         bool   `json:"tls"`
	LastError   string `json:"last_error,omitempty"`
	Attempts    int    `json:"attempts,omitempty"`
	LastAttempt int64  `json:"last_attempt,omitempty"`
	NextRetry   int64  `json:"next_retry,omitempty"`
}

var subServerState = struct {
	sync.RWMutex
	status SubServerStatus
}{}

func SetSubServerStatus(status SubServerStatus) {
	subServerState.Lock()
	subServerState.status = status
	subServerState.Unlock()
}

func GetSubServerStatus() SubServerStatus {
	subServerState.RLock()
	defer subServerState.RUnlock()
	return subServerState.status
}

func (s *ServerService) GetSubInfo() map[string]interface{} {
	st := GetSubServerStatus()
	return map[string]interface{}{
		"running":      st.Running,
		"retrying":     st.Retrying,
		"listen":       st.Listen,
		"port":         st.Port,
		"address":      st.Address,
		"tls":          st.TLS,
		"last_error":   st.LastError,
		"attempts":     st.Attempts,
		"last_attempt": st.LastAttempt,
		"next_retry":   st.NextRetry,
	}
}

// Sample just the requested memory class. Reading the entire allocator
// snapshot on each dashboard poll would stop every worker in both engines.
func runtimeBytes(name string) uint64 {
	sample := [1]metrics.Sample{{Name: name}}
	metrics.Read(sample[:])
	return sample[0].Value.Uint64()
}

// Polling pages only need the failure message. Avoid sampling the Go heap or
// building the full status tree for every open panel tab.
func (s *ServerService) LastCoreError() string {
	if corePtr != nil && corePtr.IsRunning() {
		return ""
	}
	if logs := logger.GetLogs(1, "error"); len(logs) > 0 {
		return logs[0]
	}
	return ""
}

func (s *ServerService) GetSingboxInfo() map[string]interface{} {
	instance := corePtr.GetInstance()
	uptime := uint32(0)
	if instance != nil {
		uptime = instance.Uptime()
	}
	return map[string]interface{}{
		"running": instance != nil,
		"stats": map[string]interface{}{
			"NumGoroutine": uint32(runtime.NumGoroutine()),
			"Alloc":        runtimeBytes("/memory/classes/heap/objects:bytes"),
			"Uptime":       uptime,
		},
	}
}

func (s *ServerService) GetXrayInfo() map[string]interface{} {
	exclusiveRun := lowResourceExclusiveCoreMode()
	hasXray := false
	if database.GetDB() != nil {
		hasXray, _ = (&ConfigService{}).HasXrayInbounds()
	}
	if config.IsXrayDisabled() {
		return map[string]interface{}{
			"running":       false,
			"disabled":      true,
			"has_inbounds":  hasXray,
			"exclusive_run": exclusiveRun,
			"last_error":    "",
			"notice":        "Xray-core is disabled; enable it from Settings when needed",
			"stats": map[string]interface{}{
				"Uptime": uint32(0),
			},
		}
	}
	if xrayPtr == nil {
		return map[string]interface{}{
			"running":       false,
			"disabled":      false,
			"has_inbounds":  hasXray,
			"exclusive_run": exclusiveRun,
			"last_error":    "",
			"stats": map[string]interface{}{
				"Uptime": uint32(0),
			},
		}
	}
	status := xrayPtr.Status()
	status["disabled"] = false
	status["exclusive_run"] = exclusiveRun
	if config.IsXrayOnDemand() {
		status["on_demand"] = true
	}
	status["has_inbounds"] = hasXray
	if !hasXray && status["running"] == false {
		if config.IsXrayOnDemand() {
			status["notice"] = "Xray-core is installed in on-demand mode; sing-box remains the default"
		} else {
			status["notice"] = "no Xray-core inbound configured"
		}
	}
	return status
}

// Linux guests sold as 512 MiB often report less in MemTotal after kernel reservations.
// Keep the existing reported-memory floor without changing the controller's capabilities.
const (
	MinClusterCPUCores          = 1
	MinClusterMemBytes          = 512 << 20
	minReportedControllerMemory = 400 << 20
	LowResourceCoreMemBytes     = 1536 * 1024 * 1024
	hostRequirementsCacheTTL    = 15 * time.Second
)

var hostRequirementsCache = struct {
	sync.Mutex
	loadedAt time.Time
	value    map[string]interface{}
}{}

const clusterCapacityCacheTTL = 60 * time.Second

var clusterCapacityCache = struct {
	sync.Mutex
	loadedAt time.Time
	cpuCount int
	memTotal uint64
}{}

func currentClusterCapacity() (int, uint64) {
	clusterCapacityCache.Lock()
	if !clusterCapacityCache.loadedAt.IsZero() && time.Since(clusterCapacityCache.loadedAt) < clusterCapacityCacheTTL {
		cpus, memBytes := clusterCapacityCache.cpuCount, clusterCapacityCache.memTotal
		clusterCapacityCache.Unlock()
		return cpus, memBytes
	}
	clusterCapacityCache.Unlock()

	cpuCount := runtime.NumCPU()
	var memTotal uint64
	if memInfo, err := mem.VirtualMemory(); err == nil {
		memTotal = memInfo.Total
	}
	limits := make([]uint64, 0, 2)
	paths := []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"}
	if membership, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		for _, line := range strings.Split(string(membership), "\n") {
			sub, ok := strings.CutPrefix(line, "0::/")
			if !ok {
				continue
			}
			for d := filepath.Clean("/" + sub); d != "/"; d = filepath.Dir(d) {
				paths = append(paths, filepath.Join("/sys/fs/cgroup", d, "memory.max"))
			}
		}
	}
	for _, limitPath := range paths {
		content, err := os.ReadFile(limitPath)
		if err != nil {
			continue
		}
		value := strings.TrimSpace(string(content))
		if value == "" || value == "max" {
			continue
		}
		limit, err := strconv.ParseUint(value, 10, 64)
		if err == nil {
			limits = append(limits, limit)
		}
	}
	memTotal = effectiveMemoryTotal(memTotal, limits...)
	clusterCapacityCache.Lock()
	clusterCapacityCache.cpuCount = cpuCount
	clusterCapacityCache.memTotal = memTotal
	clusterCapacityCache.loadedAt = time.Now()
	clusterCapacityCache.Unlock()
	return cpuCount, memTotal
}

func effectiveMemoryTotal(hostTotal uint64, limits ...uint64) uint64 {
	effective := hostTotal
	for _, limit := range limits {
		// Very large v1 values represent an unlimited cgroup.
		if limit == 0 || limit >= 1<<60 {
			continue
		}
		if effective == 0 || limit < effective {
			effective = limit
		}
	}
	return effective
}

func lowResourceExclusiveCoreMode() bool {
	_, memoryBytes := currentClusterCapacity()
	return config.IsXrayOnDemand() && isLowResourceCoreMemory(memoryBytes)
}

func isLowResourceCoreMemory(memoryBytes uint64) bool {
	return memoryBytes > 0 && memoryBytes < LowResourceCoreMemBytes
}

func meetsClusterRequirements(cpuCount int, memTotal uint64) bool {
	return cpuCount >= MinClusterCPUCores && memTotal >= minReportedControllerMemory
}

// singboxOnlyRuntime reports whether Xray-core cannot run on this panel, so
// sing-box is the only proxy core. Tests replace it.
var singboxOnlyRuntime = isSingboxOnlyRuntime

func controllerHostError(cpuCount int, memTotal uint64) error {
	if meetsClusterRequirements(cpuCount, memTotal) {
		return nil
	}
	return common.NewErrorf("full controller requires a 1 vCPU / 512 MiB host; detected %d CPUs and %d MiB of usable RAM", cpuCount, memTotal>>20)
}

func buildHostRequirements(cpuCount int, memTotal uint64, agentCount int) map[string]interface{} {
	okCPU := cpuCount >= MinClusterCPUCores
	okMem := memTotal >= minReportedControllerMemory
	meetsCluster := meetsClusterRequirements(cpuCount, memTotal)
	applies := agentCount > 0
	ok := !applies || meetsCluster
	return map[string]interface{}{
		"mode":               map[bool]string{true: "cluster", false: "panel"}[applies],
		"applies":            applies,
		"agent_count":        agentCount,
		"min_cpu_cores":      MinClusterCPUCores,
		"min_mem_bytes":      uint64(MinClusterMemBytes),
		"min_mem_gb":         float64(MinClusterMemBytes) / (1 << 30),
		"cpu_cores":          cpuCount,
		"mem_total_bytes":    memTotal,
		"ok_cpu":             okCPU,
		"ok_mem":             okMem,
		"ok":                 ok,
		"can_enable_agents":  meetsCluster,
		"meets_cluster_rec":  meetsCluster,
		"lite_min_cpu_cores": MinClusterCPUCores,
		"lite_min_mem_bytes": uint64(MinClusterMemBytes),
	}
}

func cloneHostRequirements(value map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func invalidateHostRequirementsCache() {
	hostRequirementsCache.Lock()
	hostRequirementsCache.loadedAt = time.Time{}
	hostRequirementsCache.value = nil
	hostRequirementsCache.Unlock()
}

// GetHostRequirements reports host capacity vs the cluster-server minimum.
// Resource warnings apply only when the controller role is enabled.
func (s *ServerService) GetHostRequirements() map[string]interface{} {
	hostRequirementsCache.Lock()
	defer hostRequirementsCache.Unlock()
	if hostRequirementsCache.value != nil && time.Since(hostRequirementsCache.loadedAt) < hostRequirementsCacheTTL {
		return cloneHostRequirements(hostRequirementsCache.value)
	}

	cpuCount, memTotal := currentClusterCapacity()
	agentCount := 0
	if db := database.GetDB(); db != nil {
		var n int64
		if err := db.Model(&model.AgentNode{}).Count(&n).Error; err == nil {
			agentCount = int(n)
		}
	}
	controllerStatus, err := (&SettingService{}).GetControllerModeStatus()
	controllerEnabled := agentCount > 0
	controllerProfile := ControllerProfileFull
	if err != nil {
		controllerEnabled = agentCount > 0
	} else {
		controllerEnabled = controllerStatus.Enabled
		controllerProfile = controllerStatus.Profile
	}
	value := buildHostRequirements(cpuCount, memTotal, agentCount)
	singboxOnly := singboxOnlyRuntime()
	value["controller_enabled"] = controllerEnabled
	value["controller_profile"] = controllerProfile
	value["mode"] = map[bool]string{true: "cluster", false: "panel"}[controllerEnabled]
	value["applies"] = controllerEnabled
	value["singbox_only"] = singboxOnly
	value["lite"] = false // Kept for older clients.
	value["ok"] = !controllerEnabled || controllerHostError(cpuCount, memTotal) == nil
	hostRequirementsCache.value = value
	hostRequirementsCache.loadedAt = time.Now()
	return cloneHostRequirements(value)
}

func (s *ServerService) GetSystemInfo() map[string]interface{} {
	info := make(map[string]interface{}, 0)
	info["appMem"] = runtimeBytes("/memory/classes/total:bytes")
	info["appThreads"] = uint32(runtime.NumGoroutine())
	cpuInfo, err := cpu.Info()
	if err == nil && len(cpuInfo) > 0 {
		info["cpuType"] = cpuInfo[0].ModelName
	}
	info["cpuCount"] = runtime.NumCPU()
	if memInfo, err := mem.VirtualMemory(); err == nil {
		info["memTotal"] = memInfo.Total
		info["memUsed"] = memInfo.Used
	}
	info["hostName"], _ = os.Hostname()
	info["appVersion"] = config.GetVersion()
	info["requirements"] = s.GetHostRequirements()
	ipv4 := make([]string, 0)
	ipv6 := make([]string, 0)
	// get ip address
	netInterfaces, _ := net.Interfaces()
	for i := 0; i < len(netInterfaces); i++ {
		if len(netInterfaces[i].Flags) > 2 && netInterfaces[i].Flags[0] == "up" && netInterfaces[i].Flags[1] != "loopback" {
			addrs := netInterfaces[i].Addrs

			for _, address := range addrs {
				if strings.Contains(address.Addr, ".") {
					ipv4 = append(ipv4, address.Addr)
				} else if address.Addr != "" && !strings.HasPrefix(address.Addr, "fe80::") {
					ipv6 = append(ipv6, address.Addr)
				}
			}
		}
	}
	info["ipv4"] = ipv4
	info["ipv6"] = ipv6
	info["bootTime"], _ = host.BootTime()
	if hostInfo, err := host.Info(); err == nil {
		info["os"] = strings.TrimSpace(hostInfo.Platform + " " + hostInfo.PlatformVersion)
		info["kernel"] = hostInfo.KernelVersion
		info["arch"] = hostInfo.KernelArch
	}

	return info
}

func (s *ServerService) GetLogs(count string, level string) []string {
	c, err := strconv.Atoi(count)
	if err != nil {
		c = 10
	}
	return logger.GetLogs(c, level)
}

func (s *ServerService) GenKeypair(keyType string, options string) []string {
	if len(keyType) == 0 {
		return []string{"No keypair to generate"}
	}

	switch keyType {
	case "ech":
		return s.generateECHKeyPair(options)
	case "tls":
		return s.generateTLSKeyPair(options)
	case "reality":
		return s.generateRealityKeyPair()
	case "wireguard":
		return s.generateWireGuardKey(options)
	}

	return []string{"Failed to generate keypair"}
}

func (s *ServerService) generateECHKeyPair(serverName string) []string {
	configPem, keyPem, err := tls.ECHKeygenDefault(serverName)
	if err != nil {
		return []string{"Failed to generate ECH keypair: ", err.Error()}
	}
	return append(strings.Split(configPem, "\n"), strings.Split(keyPem, "\n")...)
}

func (s *ServerService) generateTLSKeyPair(serverName string) []string {
	now := time.Now()
	privateKeyPem, publicKeyPem, err := panelutil.GenerateSelfSignedTLS(serverName, now, now.AddDate(0, 12, 0))
	if err != nil {
		return []string{"Failed to generate TLS keypair: ", err.Error()}
	}
	return append(strings.Split(string(privateKeyPem), "\n"), strings.Split(string(publicKeyPem), "\n")...)
}

func (s *ServerService) generateRealityKeyPair() []string {
	privateKey, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		return []string{"Failed to generate Reality keypair: ", err.Error()}
	}
	publicKey := privateKey.PublicKey()
	return []string{"PrivateKey: " + base64.RawURLEncoding.EncodeToString(privateKey[:]), "PublicKey: " + base64.RawURLEncoding.EncodeToString(publicKey[:])}
}

func (s *ServerService) generateWireGuardKey(pk string) []string {
	if len(pk) > 0 {
		key, _ := wgtypes.ParseKey(pk)
		return []string{key.PublicKey().String()}
	}
	wgKeys, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		return []string{"Failed to generate wireguard keypair: ", err.Error()}
	}
	return []string{"PrivateKey: " + wgKeys.String(), "PublicKey: " + wgKeys.PublicKey().String()}
}

func (s *ServerService) GetDatabaseInfo() map[string]int64 {
	db := database.GetDB()
	if db == nil {
		return nil
	}

	var row struct {
		Clients    int64
		Inbounds   int64
		Outbounds  int64
		Services   int64
		Endpoints  int64
		ClientUp   int64
		ClientDown int64
	}
	if err := db.Raw(`SELECT
		(SELECT COUNT(*) FROM clients) AS clients,
		(SELECT COUNT(*) FROM inbounds) AS inbounds,
		(SELECT COUNT(*) FROM outbounds) AS outbounds,
		(SELECT COUNT(*) FROM services) AS services,
		(SELECT COUNT(*) FROM endpoints) AS endpoints,
		(SELECT COALESCE(SUM(up + total_up), 0) FROM clients) AS client_up,
		(SELECT COALESCE(SUM(down + total_down), 0) FROM clients) AS client_down`).Scan(&row).Error; err != nil {
		return map[string]int64{}
	}

	return map[string]int64{
		"clients":    row.Clients,
		"inbounds":   row.Inbounds,
		"outbounds":  row.Outbounds,
		"services":   row.Services,
		"endpoints":  row.Endpoints,
		"clientUp":   row.ClientUp,
		"clientDown": row.ClientDown,
	}
}

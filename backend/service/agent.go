package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/geoip"
	"github.com/Hhz0823/1s-ui/util/common"
	"gorm.io/gorm"
)

const (
	agentOnlineWindow    = 45 * time.Second
	agentHistoryLimit    = 120
	agentDefaultInterval = 15
	agentPairingTTL      = 15 * time.Minute
	agentAddressPairTTL  = 5 * time.Minute
	agentEnrollmentKey   = "agentEnrollmentKeyHash"
)

type AgentNodeView struct {
	Id           uint                 `json:"id"`
	Name         string               `json:"name"`
	CreatedAt    int64                `json:"created_at"`
	LastSeen     int64                `json:"last_seen"`
	RemoteIP     string               `json:"remote_ip"`
	PublicHost   string               `json:"public_host"`
	Version      string               `json:"version"`
	Online       bool                 `json:"online"`
	ConnMode     string               `json:"conn_mode,omitempty"`
	Report       agent.Report         `json:"report"`
	History      []AgentMetricSample  `json:"history,omitempty"`
	WSConnected  bool                 `json:"ws_connected,omitempty"`
	WSSecure     bool                 `json:"ws_secure"`
	Controllable bool                 `json:"controllable"`
	Commands     []agentCommandLog    `json:"commands,omitempty"`
	Latency      AgentLatencyView     `json:"latency"`
	Managed      bool                 `json:"managed"`
	LatencyLog   []AgentLatencyPoint  `json:"latency_history,omitempty"`
	Traffic      AgentTrafficView     `json:"traffic"`
	NextDueAt    int64                `json:"next_due_at,omitempty"`
	NextDue      string               `json:"next_due,omitempty"`
	GeoRegion    string               `json:"geo_region,omitempty"`
	LandingNotes map[uint]LandingNote `json:"landing_notes,omitempty"`
	AgentNodeMeta
}

// AgentNodeMeta is the display metadata an admin sets for a server.
type AgentNodeMeta struct {
	Group            string  `json:"group"`
	Tags             string  `json:"tags"`
	Region           string  `json:"region"`
	Remark           string  `json:"remark"`
	Price            float64 `json:"price"`
	Currency         string  `json:"currency"`
	BillingCycle     int     `json:"billing_cycle"`
	ExpireAt         int64   `json:"expire_at"`
	MonthlyDueDay    int     `json:"monthly_due_day"`
	MonthlyDueTime   string  `json:"monthly_due_time"`
	RenewalURL       string  `json:"renewal_url"`
	SortWeight       int     `json:"sort_weight"`
	TrafficLimit     uint64  `json:"traffic_limit"`
	TrafficLimitType string  `json:"traffic_limit_type"`
	TrafficResetDay  int     `json:"traffic_reset_day"`
}

type AgentEnrollment struct {
	Node          AgentNodeView `json:"node"`
	Token         string        `json:"token"`
	PairCode      string        `json:"pair_code"`
	PairExpiresAt int64         `json:"pair_expires_at"`
}

type AgentMetricSample struct {
	Time         int64   `json:"time"`
	CPUPercent   float64 `json:"cpu_percent"`
	MemPercent   float64 `json:"mem_percent"`
	SwapPercent  float64 `json:"swap_percent"`
	DiskPercent  float64 `json:"disk_percent"`
	ProcessCount int     `json:"process_count"`
	NetSent      uint64  `json:"net_sent_rate"`
	NetRecv      uint64  `json:"net_recv_rate"`
	Load1        float64 `json:"load1"`
	TCPConns     int     `json:"tcp_conns"`
	UDPConns     int     `json:"udp_conns"`
}

type AgentService struct {
	capacityProvider func() (int, uint64)
}

var (
	agentHistoryMu      sync.RWMutex
	agentHistory        = map[uint][]AgentMetricSample{}
	agentWSMu           sync.RWMutex
	agentWSLive         = map[uint]bool{}
	agentAddressPairing = struct {
		sync.Mutex
		expiresAt    time.Time
		targetNodeID uint
	}{}
)

func (s *AgentService) List() ([]AgentNodeView, error) {
	var nodes []model.AgentNode
	if err := database.GetDB().Order("name ASC, id ASC").Find(&nodes).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	warmPeriodTrafficCache(nodes, now)
	result := make([]AgentNodeView, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, agentNodeView(node, now, false))
	}
	return result, nil
}

func (s *AgentService) Get(id uint) (*AgentNodeView, error) {
	var node model.AgentNode
	if err := database.GetDB().First(&node, id).Error; err != nil {
		return nil, err
	}
	view := agentNodeView(node, time.Now(), true)
	view.Commands = getAgentCommandLogs(id)
	return &view, nil
}

func (s *AgentService) Create(name string) (*AgentEnrollment, error) {
	return s.create(name, true, nil)
}

// CreateConnected creates a node whose token is returned directly to an
// authenticated enrollment client. It does not leave an unused pairing code.
func (s *AgentService) CreateConnected(name string) (*AgentEnrollment, error) {
	return s.create(name, false, nil)
}

// OpenAgentAddressPairing allows exactly one address-only enrollment. Keeping
// the window in memory makes a restart revoke it automatically.
func (s *SettingService) OpenAgentAddressPairing(targetNodeID uint) int64 {
	agentAddressPairing.Lock()
	defer agentAddressPairing.Unlock()
	agentAddressPairing.expiresAt = time.Now().Add(agentAddressPairTTL)
	agentAddressPairing.targetNodeID = targetNodeID
	return agentAddressPairing.expiresAt.Unix()
}

func (s *SettingService) ConsumeAgentAddressPairing() (uint, error) {
	agentAddressPairing.Lock()
	defer agentAddressPairing.Unlock()
	if agentAddressPairing.expiresAt.IsZero() || time.Now().After(agentAddressPairing.expiresAt) {
		agentAddressPairing.expiresAt = time.Time{}
		agentAddressPairing.targetNodeID = 0
		return 0, common.NewError("address connection window is closed or expired")
	}
	targetNodeID := agentAddressPairing.targetNodeID
	agentAddressPairing.expiresAt = time.Time{}
	agentAddressPairing.targetNodeID = 0
	return targetNodeID, nil
}

func (s *SettingService) CloseAgentAddressPairing() {
	agentAddressPairing.Lock()
	agentAddressPairing.expiresAt = time.Time{}
	agentAddressPairing.targetNodeID = 0
	agentAddressPairing.Unlock()
}

func (s *AgentService) CreateWithMeta(name string, meta *AgentNodeMeta) (*AgentEnrollment, error) {
	return s.create(name, true, meta)
}

func (s *AgentService) create(name string, includePairing bool, initial *AgentNodeMeta) (*AgentEnrollment, error) {
	name, err := normalizeAgentName(name)
	if err != nil {
		return nil, err
	}
	cpuCount, memTotal := currentClusterCapacity()
	if s.capacityProvider != nil {
		cpuCount, memTotal = s.capacityProvider()
	}
	if err := controllerHostError(cpuCount, memTotal); err != nil {
		return nil, err
	}
	token, hash, err := newAgentToken()
	if err != nil {
		return nil, err
	}
	var pairCode, pairHash string
	var pairExpiresAt int64
	if includePairing {
		pairCode, pairHash, err = newAgentToken()
		if err != nil {
			return nil, err
		}
		pairExpiresAt = time.Now().Add(agentPairingTTL).Unix()
	}
	node := model.AgentNode{
		Name: name, TokenHash: hash, PairCodeHash: pairHash, PairExpiresAt: pairExpiresAt,
		CreatedAt: time.Now().Unix(), Report: json.RawMessage(`{}`),
	}
	if initial != nil {
		meta, e := normalizeAgentMeta(*initial)
		if e != nil {
			return nil, e
		}
		node.Group, node.Tags, node.Region, node.Remark = meta.Group, meta.Tags, meta.Region, meta.Remark
		node.Price, node.Currency, node.BillingCycle, node.ExpireAt, node.SortWeight = meta.Price, meta.Currency, meta.BillingCycle, meta.ExpireAt, meta.SortWeight
		node.MonthlyDueDay, node.MonthlyDueTime, node.RenewalURL = meta.MonthlyDueDay, meta.MonthlyDueTime, meta.RenewalURL
		node.TrafficLimit, node.TrafficLimitType, node.TrafficResetDay = meta.TrafficLimit, meta.TrafficLimitType, meta.TrafficResetDay
	}
	if err := database.GetDB().Create(&node).Error; err != nil {
		return nil, err
	}
	invalidateHostRequirementsCache()
	view := agentNodeView(node, time.Now(), false)
	return &AgentEnrollment{Node: view, Token: token, PairCode: pairCode, PairExpiresAt: pairExpiresAt}, nil
}

func (s *AgentService) Rotate(id uint) (*AgentEnrollment, error) {
	if err := (&SettingService{}).RequireControllerControl(); err != nil {
		return nil, err
	}
	return s.rotateToken(id, true)
}

// Reconnect rotates an existing node only after an authenticated administrator
// has opened and the child has consumed its address-only connection window.
func (s *AgentService) Reconnect(id uint) (*AgentEnrollment, error) {
	return s.rotateToken(id, false)
}

func (s *AgentService) rotateToken(id uint, includePairing bool) (*AgentEnrollment, error) {
	var node model.AgentNode
	if err := database.GetDB().First(&node, id).Error; err != nil {
		return nil, err
	}
	token, hash, err := newAgentToken()
	if err != nil {
		return nil, err
	}
	var pairCode, pairHash string
	var pairExpiresAt int64
	if includePairing {
		pairCode, pairHash, err = newAgentToken()
		if err != nil {
			return nil, err
		}
		pairExpiresAt = time.Now().Add(agentPairingTTL).Unix()
	}
	if err := database.GetDB().Model(&node).Updates(map[string]interface{}{
		"token_hash": hash, "pair_code_hash": pairHash, "pair_expires_at": pairExpiresAt, "last_seen": 0,
	}).Error; err != nil {
		return nil, err
	}
	s.DisconnectNode(node.Id, "agent token rotated")
	node.TokenHash = hash
	node.PairCodeHash = pairHash
	node.PairExpiresAt = pairExpiresAt
	node.LastSeen = 0
	view := agentNodeView(node, time.Now(), false)
	return &AgentEnrollment{Node: view, Token: token, PairCode: pairCode, PairExpiresAt: pairExpiresAt}, nil
}

// ConsumePairingCode exchanges a short-lived, single-use code for a fresh
// Agent token. Rotating during the exchange invalidates the temporary token
// shown by older controller UIs.
func (s *AgentService) ConsumePairingCode(code string) (*AgentEnrollment, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, common.NewError("missing agent pairing code")
	}
	if len(code) < 32 || len(code) > 128 {
		return nil, common.NewError("invalid or expired agent pairing code")
	}

	token, tokenHash, err := newAgentToken()
	if err != nil {
		return nil, err
	}
	pairHash := hashAgentToken(code)
	now := time.Now().Unix()
	var node model.AgentNode
	err = database.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("pair_code_hash = ? AND pair_expires_at >= ?", pairHash, now).First(&node).Error; err != nil {
			return common.NewError("invalid or expired agent pairing code")
		}
		result := tx.Model(&model.AgentNode{}).
			Where("id = ? AND pair_code_hash = ? AND pair_expires_at >= ?", node.Id, pairHash, now).
			Updates(map[string]interface{}{
				"token_hash": tokenHash, "pair_code_hash": "", "pair_expires_at": 0, "last_seen": 0,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return common.NewError("invalid or expired agent pairing code")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.DisconnectNode(node.Id, "agent re-paired")
	node.TokenHash = tokenHash
	node.PairCodeHash = ""
	node.PairExpiresAt = 0
	node.LastSeen = 0
	view := agentNodeView(node, time.Now(), false)
	return &AgentEnrollment{Node: view, Token: token}, nil
}

var ErrBillingConflict = common.NewError("billing data changed; refresh before editing")

// Billing is controller metadata only, including in the monitor-only profile.
// Never permit an address, token, traffic limit or remote command through this path.
func (s *AgentService) UpdateBilling(id uint, before, next AgentNodeMeta) (*AgentNodeView, error) {
	if err := (&SettingService{}).RequireControllerMode(); err != nil {
		return nil, err
	}
	normalized, err := normalizeAgentMeta(next)
	if err != nil {
		return nil, err
	}
	fields := func(m AgentNodeMeta) map[string]any {
		return map[string]any{
			"renewal_url": m.RenewalURL, "price": m.Price, "currency": m.Currency, "billing_cycle": m.BillingCycle,
			"expire_at": m.ExpireAt, "monthly_due_day": m.MonthlyDueDay, "monthly_due_time": m.MonthlyDueTime,
		}
	}
	result := database.GetDB().Model(&model.AgentNode{}).Where("id = ?", id).Where(fields(before)).Updates(fields(normalized))
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrBillingConflict
	}
	return s.Get(id)
}

// AgentUpdate is an edit to a server's name, address and display metadata.
// Nil metadata leaves the stored values unchanged, so older clients that only
// send a name and address keep working.
type AgentUpdate struct {
	Landing    *LandingNote   `json:"landing,omitempty"`
	Name       string         `json:"name"`
	PublicHost string         `json:"public_host"`
	Meta       *AgentNodeMeta `json:"meta,omitempty"`
}

func (s *AgentService) Update(id uint, request AgentUpdate) (*AgentNodeView, error) {
	if err := (&SettingService{}).RequireControllerControl(); err != nil {
		return nil, err
	}
	if request.Landing != nil {
		return s.updateLanding(id, *request.Landing)
	}
	name, err := normalizeAgentName(request.Name)
	if err != nil {
		return nil, err
	}
	publicHost, err := normalizeAgentPublicHost(request.PublicHost)
	if err != nil {
		return nil, err
	}
	var node model.AgentNode
	if err := database.GetDB().First(&node, id).Error; err != nil {
		return nil, err
	}
	updates := map[string]interface{}{"name": name, "public_host": publicHost}
	if request.Meta != nil {
		meta, err := normalizeAgentMeta(*request.Meta)
		if err != nil {
			return nil, err
		}
		for key, value := range map[string]interface{}{
			"group": meta.Group, "tags": meta.Tags, "region": meta.Region, "remark": meta.Remark,
			"price": meta.Price, "currency": meta.Currency, "billing_cycle": meta.BillingCycle,
			"monthly_due_day": meta.MonthlyDueDay, "monthly_due_time": meta.MonthlyDueTime, "renewal_url": meta.RenewalURL,
			"expire_at": meta.ExpireAt, "sort_weight": meta.SortWeight, "traffic_limit": meta.TrafficLimit,
			"traffic_limit_type": meta.TrafficLimitType, "traffic_reset_day": meta.TrafficResetDay,
		} {
			updates[key] = value
		}
	}
	if err := database.GetDB().Model(&node).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := database.GetDB().First(&node, id).Error; err != nil {
		return nil, err
	}
	agentTrafficMu.Lock()
	delete(agentTrafficCache, id)
	agentTrafficMu.Unlock()
	view := agentNodeView(node, time.Now(), true)
	return &view, nil
}

func normalizeAgentMeta(meta AgentNodeMeta) (AgentNodeMeta, error) {
	clean := func(value string, limit int) (string, error) {
		value = strings.TrimSpace(value)
		if len([]rune(value)) > limit {
			return "", common.NewError("server metadata field is too long")
		}
		for _, r := range value {
			if unicode.IsControl(r) {
				return "", common.NewError("server metadata contains control characters")
			}
		}
		return value, nil
	}
	var err error
	if meta.Group, err = clean(meta.Group, 40); err != nil {
		return meta, err
	}
	if meta.Tags, err = clean(meta.Tags, 255); err != nil {
		return meta, err
	}
	if meta.Remark, err = clean(meta.Remark, 255); err != nil {
		return meta, err
	}
	if meta.RenewalURL, err = clean(meta.RenewalURL, 1024); err != nil {
		return meta, err
	}
	if meta.RenewalURL != "" {
		u, e := url.Parse(meta.RenewalURL)
		if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(meta.RenewalURL, " \\") {
			return meta, common.NewError("invalid renewal URL")
		}
	}
	if meta.MonthlyDueDay < 0 || meta.MonthlyDueDay > 31 {
		return meta, common.NewError("monthly due day must be 1-31 or unset")
	}
	if meta.MonthlyDueDay == 0 {
		meta.MonthlyDueTime = ""
	} else {
		if meta.MonthlyDueTime == "" {
			meta.MonthlyDueTime = "23:59"
		}
		if _, e := time.Parse("15:04", meta.MonthlyDueTime); e != nil || len(meta.MonthlyDueTime) != 5 {
			return meta, common.NewError("invalid monthly due time")
		}
	}
	if meta.Currency, err = clean(meta.Currency, 8); err != nil {
		return meta, err
	}
	meta.Region = strings.ToUpper(strings.TrimSpace(meta.Region))
	if meta.Region != "" && (len(meta.Region) != 2 || meta.Region[0] < 'A' || meta.Region[0] > 'Z' || meta.Region[1] < 'A' || meta.Region[1] > 'Z') {
		return meta, common.NewError("region must be a two-letter country code")
	}
	if math.IsNaN(meta.Price) || math.IsInf(meta.Price, 0) || meta.Price < -1 || meta.Price > 1e9 {
		return meta, common.NewError("invalid price")
	}
	if meta.BillingCycle == 0 {
		meta.BillingCycle = 30
	}
	if meta.BillingCycle < -1 || meta.BillingCycle > 36500 {
		return meta, common.NewError("invalid billing cycle")
	}
	if meta.ExpireAt < 0 {
		meta.ExpireAt = 0
	}
	switch meta.TrafficLimitType {
	case "":
		meta.TrafficLimitType = "sum"
	case "sum", "max", "min", "up", "down":
	default:
		return meta, common.NewError("invalid traffic limit type")
	}
	if meta.TrafficResetDay == 0 {
		meta.TrafficResetDay = 1
	}
	if meta.TrafficResetDay < 1 || meta.TrafficResetDay > 31 {
		return meta, common.NewError("traffic reset day must be between 1 and 31")
	}
	return meta, nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return string(runes)
}

func (s *AgentService) Delete(id uint) error {
	if err := (&SettingService{}).RequireControllerControl(); err != nil {
		return err
	}
	result := database.GetDB().Delete(&model.AgentNode{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return common.NewError("agent node not found")
	}
	s.DisconnectNode(id, "agent deleted")
	invalidateHostRequirementsCache()
	forgetAgentMetrics(id)
	agentHistoryMu.Lock()
	delete(agentHistory, id)
	agentHistoryMu.Unlock()
	agentWSMu.Lock()
	delete(agentWSLive, id)
	agentWSMu.Unlock()
	agentCmdLogMu.Lock()
	delete(agentCmdLogs, id)
	agentCmdLogMu.Unlock()
	agentLatencyMu.Lock()
	delete(agentLatencies, id)
	delete(agentLatencyViews, id)
	agentLatencyMu.Unlock()
	return nil
}

func (s *AgentService) Heartbeat(token, remoteIP string, report agent.Report) (*agent.HeartbeatResponse, error) {
	nodeID, err := s.applyReport(token, remoteIP, report)
	if err != nil {
		return nil, err
	}
	_ = nodeID
	return &agent.HeartbeatResponse{
		ServerTime:      time.Now().Unix(),
		IntervalSeconds: agentDefaultInterval,
	}, nil
}

func (s *AgentService) applyReport(token, remoteIP string, report agent.Report) (uint, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, common.NewError("missing agent token")
	}
	if len(report.Hostname) > 255 || len(report.AgentVersion) > 64 || len(report.OS) > 32 || len(report.Arch) > 32 {
		return 0, common.NewError("invalid agent report")
	}
	if report.ConnMode != "" && report.ConnMode != "http" && report.ConnMode != "ws" {
		return 0, common.NewError("invalid agent conn_mode")
	}
	report.Panel.Landings = cleanLandings(report.Panel.Landings, time.Now().Unix(), true)
	report.CPUModel = truncateRunes(report.CPUModel, 128)
	report.Platform = truncateRunes(report.Platform, 128)
	report.Kernel = truncateRunes(report.Kernel, 128)
	report.Virtualization = truncateRunes(report.Virtualization, 32)
	payload, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}
	hash := hashAgentToken(token)
	var node model.AgentNode
	if err := database.GetDB().Where("token_hash = ?", hash).First(&node).Error; err != nil {
		return 0, common.NewError("invalid agent token")
	}
	// Read the previous counters before Updates overwrites node.Report.
	var sentDelta, recvDelta uint64
	if node.LastSeen > 0 && len(node.Report) > 0 {
		var previous agent.Report
		if json.Unmarshal(node.Report, &previous) == nil {
			sentDelta = counterDelta(previous.Network.Sent, report.Network.Sent)
			recvDelta = counterDelta(previous.Network.Recv, report.Network.Recv)
		}
	}
	result := database.GetDB().Model(&node).Updates(map[string]interface{}{
		"last_seen": time.Now().Unix(),
		"remote_ip": strings.TrimSpace(remoteIP),
		"version":   report.AgentVersion,
		"report":    payload,
	})
	if result.Error != nil {
		return 0, result.Error
	}
	appendAgentHistory(node.Id, report)
	recordAgentMetric(node.Id, report, sentDelta, recvDelta)
	return node.Id, nil
}

func (s *AgentService) AuthenticateToken(token string) (uint, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, common.NewError("missing agent token")
	}
	hash := hashAgentToken(token)
	var node model.AgentNode
	if err := database.GetDB().Select("id").Where("token_hash = ?", hash).First(&node).Error; err != nil {
		return 0, common.NewError("invalid agent token")
	}
	return node.Id, nil
}

func (s *AgentService) SetWSConnected(id uint, connected bool) {
	agentWSMu.Lock()
	defer agentWSMu.Unlock()
	if connected {
		agentWSLive[id] = true
	} else {
		delete(agentWSLive, id)
	}
}

func appendAgentHistory(id uint, report agent.Report) {
	sample := AgentMetricSample{
		Time:         time.Now().Unix(),
		CPUPercent:   report.CPUPercent,
		ProcessCount: report.ProcessCount,
		NetSent:      report.NetRate.Sent,
		NetRecv:      report.NetRate.Recv,
		Load1:        report.Load.Load1,
		TCPConns:     report.TCPConns,
		UDPConns:     report.UDPConns,
	}
	if report.Memory.Total > 0 {
		sample.MemPercent = float64(report.Memory.Used) * 100 / float64(report.Memory.Total)
	}
	if report.Swap.Total > 0 {
		sample.SwapPercent = float64(report.Swap.Used) * 100 / float64(report.Swap.Total)
	}
	if report.Disk.Total > 0 {
		sample.DiskPercent = float64(report.Disk.Used) * 100 / float64(report.Disk.Total)
	}
	agentHistoryMu.Lock()
	defer agentHistoryMu.Unlock()
	history := append(agentHistory[id], sample)
	if len(history) > agentHistoryLimit {
		history = history[len(history)-agentHistoryLimit:]
	}
	agentHistory[id] = history
}

func getAgentHistory(id uint) []AgentMetricSample {
	agentHistoryMu.RLock()
	defer agentHistoryMu.RUnlock()
	src := agentHistory[id]
	if len(src) == 0 {
		return nil
	}
	out := make([]AgentMetricSample, len(src))
	copy(out, src)
	return out
}

func agentNodeView(node model.AgentNode, now time.Time, withHistory bool) AgentNodeView {
	view := AgentNodeView{
		Id: node.Id, Name: node.Name, CreatedAt: node.CreatedAt, LastSeen: node.LastSeen,
		RemoteIP: node.RemoteIP, PublicHost: node.PublicHost, Version: node.Version,
	}
	if len(node.Report) > 0 {
		_ = json.Unmarshal(node.Report, &view.Report)
		view.ConnMode = view.Report.ConnMode
	}
	view.Online = node.LastSeen > 0 && now.Sub(time.Unix(node.LastSeen, 0)) <= agentOnlineWindow
	view.Report.Panel.Landings = cleanLandings(view.Report.Panel.Landings, now.Unix(), view.Online)
	if node.Region == "" {
		view.GeoRegion = geoip.Country(ManagedNodePublicHost(&view))
	}
	if node.LandingNotes != "" && view.Report.Panel.Landings != nil {
		notes := map[uint]LandingNote{}
		if json.Unmarshal([]byte(node.LandingNotes), &notes) == nil {
			for _, exit := range view.Report.Panel.Landings.Exits {
				if n, ok := notes[exit.ID]; ok && n.Protocol == exit.Protocol {
					if view.LandingNotes == nil {
						view.LandingNotes = map[uint]LandingNote{}
					}
					view.LandingNotes[exit.ID] = n
				}
			}
		}
	}
	agentHubMu.RLock()
	session := agentSessions[node.Id]
	live := session != nil
	view.WSSecure = live && session.secure
	agentHubMu.RUnlock()
	view.WSConnected = live
	view.Controllable = live
	view.Managed = live && view.Report.Panel.ControlAvailable
	view.Latency = getAgentLatency(node.Id)
	view.Traffic = periodTraffic(node, now)
	if node.MonthlyDueDay > 0 {
		due := nextMonthlyDue(now, node.MonthlyDueDay, node.MonthlyDueTime)
		view.NextDue = due.Format("2006-01-02 15:04 MST")
		view.NextDueAt = due.Unix()
	}
	view.AgentNodeMeta = AgentNodeMeta{
		Group: node.Group, Tags: node.Tags, Region: node.Region, Remark: node.Remark,
		Price: node.Price, Currency: node.Currency, BillingCycle: node.BillingCycle, ExpireAt: node.ExpireAt,
		MonthlyDueDay: node.MonthlyDueDay, MonthlyDueTime: node.MonthlyDueTime, RenewalURL: node.RenewalURL,
		SortWeight: node.SortWeight, TrafficLimit: node.TrafficLimit, TrafficLimitType: node.TrafficLimitType,
		TrafficResetDay: node.TrafficResetDay,
	}
	if withHistory {
		view.History = getAgentHistory(node.Id)
		view.LatencyLog = getAgentLatencyLog(node.Id)
	}
	return view
}

// ManagedNodePublicHost returns the address other machines should use to reach
// a managed server: the configured public host, else its best public IP.
func ManagedNodePublicHost(node *AgentNodeView) string {
	if node == nil {
		return ""
	}
	if value := strings.TrimSpace(node.PublicHost); value != "" {
		return strings.Trim(value, "[]")
	}
	candidates := append([]string{node.RemoteIP}, node.Report.IPv4...)
	candidates = append(candidates, node.Report.IPv6...)
	for _, candidate := range candidates {
		candidate = strings.Trim(strings.TrimSpace(candidate), "[]")
		ip := net.ParseIP(candidate)
		if ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() {
			return candidate
		}
	}
	for _, candidate := range candidates {
		candidate = strings.Trim(strings.TrimSpace(candidate), "[]")
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func normalizeAgentPublicHost(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) > 255 || strings.ContainsAny(value, " /?#@\t\r\n") {
		return "", common.NewError("public host must be a hostname or IP address without scheme, path, or port")
	}
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
	}
	if strings.Contains(value, ":") && net.ParseIP(value) == nil {
		return "", common.NewError("public host must not include a port")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", common.NewError("public host contains control characters")
		}
	}
	return value, nil
}

func normalizeAgentName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > 80 {
		return "", common.NewError("agent name must contain 1-80 characters")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", common.NewError("agent name contains control characters")
		}
	}
	return value, nil
}

func newAgentToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate agent token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashAgentToken(token), nil
}

func hashAgentToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *SettingService) RotateAgentEnrollmentKey() (string, error) {
	token, hash, err := newAgentToken()
	if err != nil {
		return "", err
	}
	if err := s.setString(agentEnrollmentKey, hash); err != nil {
		return "", err
	}
	return token, nil
}

func (s *SettingService) ValidateAgentEnrollmentKey(token string) error {
	token = strings.TrimSpace(token)
	if !validAgentCredential(token) {
		return common.NewError("invalid controller enrollment key")
	}
	expected, err := s.getString(agentEnrollmentKey)
	if err != nil || len(expected) != sha256.Size*2 {
		return common.NewError("invalid controller enrollment key")
	}
	actual := hashAgentToken(token)
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return common.NewError("invalid controller enrollment key")
	}
	return nil
}

// HasAgentEnrollmentKey reports whether a reusable enrollment key is active.
// Only its hash is stored, so the key itself is shown once when generated.
func (s *SettingService) HasAgentEnrollmentKey() bool {
	hash, err := s.getString(agentEnrollmentKey)
	return err == nil && len(strings.TrimSpace(hash)) == sha256.Size*2
}

// RevokeAgentEnrollmentKey stops new enrollments with the reusable key.
// Servers that already enrolled keep their own per-node tokens.
func (s *SettingService) RevokeAgentEnrollmentKey() error {
	return s.setString(agentEnrollmentKey, "")
}

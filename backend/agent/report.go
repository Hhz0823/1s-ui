package agent

type ResourceUsage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type NetworkUsage struct {
	Sent uint64 `json:"sent"`
	Recv uint64 `json:"recv"`
}

type LoadAverage struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

type CoreStatus struct {
	SingBoxRunning bool   `json:"singbox_running"`
	XrayRunning    bool   `json:"xray_running"`
	XrayVersion    string `json:"xray_version,omitempty"`
	XrayDisabled   bool   `json:"xray_disabled,omitempty"`
	XrayAvailable  *bool  `json:"xray_available,omitempty"`
}

// Landing contains only a local numeric reference and aggregate evidence.
// Tags, addresses, user names and raw protocol options never cross this boundary.
type Landing struct {
	ID       uint   `json:"id"`
	Protocol string `json:"protocol"`
	Region   string `json:"region,omitempty"`
	Engine   string `json:"engine"`
	Bridge   bool   `json:"bridge,omitempty"`
	Active   int    `json:"active,omitempty"`
	Group    bool   `json:"group,omitempty"`
}

const MaxLandings = 256 // Fits the 64 KiB HTTP heartbeat alongside system metrics.

type LandingReport struct {
	At      int64     `json:"at"`
	Exits   []Landing `json:"exits"`
	Omitted int       `json:"omitted,omitempty"`
}

type PanelStatus struct {
	Landings         *LandingReport `json:"landings,omitempty"`
	Installed        bool           `json:"installed"`
	Version          string         `json:"version,omitempty"`
	PublicURL        string         `json:"public_url,omitempty"`
	ControlAvailable bool           `json:"control_available"`
	ProtocolVersion  int            `json:"protocol_version,omitempty"`
	Capabilities     []string       `json:"capabilities,omitempty"`
	Cores            *CoreStatus    `json:"cores,omitempty"`
}

// Report is the telemetry and capability payload agents push to the panel.
type Report struct {
	Hostname     string  `json:"hostname"`
	OS           string  `json:"os"`
	Arch         string  `json:"arch"`
	AgentVersion string  `json:"agent_version"`
	Uptime       uint64  `json:"uptime"`
	CPUPercent   float64 `json:"cpu_percent"`
	CPUCores     int     `json:"cpu_cores,omitempty"`
	// Static host facts; empty when an older agent does not report them.
	CPUModel       string        `json:"cpu_model,omitempty"`
	Platform       string        `json:"platform,omitempty"`
	Kernel         string        `json:"kernel,omitempty"`
	Virtualization string        `json:"virtualization,omitempty"`
	Memory         ResourceUsage `json:"memory"`
	Swap           ResourceUsage `json:"swap,omitempty"`
	Disk           ResourceUsage `json:"disk"`
	Network        NetworkUsage  `json:"network"`
	// NetRate is bytes/sec estimated from consecutive samples on the agent side.
	NetRate      NetworkUsage `json:"net_rate,omitempty"`
	Load         LoadAverage  `json:"load"`
	ProcessCount int          `json:"process_count,omitempty"`
	// Sockets in use, from /proc/net/sockstat on Linux.
	TCPConns int         `json:"tcp_conns,omitempty"`
	UDPConns int         `json:"udp_conns,omitempty"`
	IPv4     []string    `json:"ipv4,omitempty"`
	IPv6     []string    `json:"ipv6,omitempty"`
	Cores    CoreStatus  `json:"cores"`
	Panel    PanelStatus `json:"panel,omitempty"`
	// ConnMode is set by the agent: "http" or "ws".
	ConnMode string `json:"conn_mode,omitempty"`
}

// HeartbeatResponse is returned after a successful report (HTTP or WS ack).
type HeartbeatResponse struct {
	ServerTime      int64 `json:"server_time"`
	IntervalSeconds int   `json:"interval_seconds,omitempty"`
}

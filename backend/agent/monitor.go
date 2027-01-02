package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"time"
)

// Desktop metrics travel one way. Do not send host names, local addresses,
// panel credentials or control capabilities, or open a command socket.
type MonitorReading struct {
	Uptime  uint64        `json:"uptime"`
	CPU     float64       `json:"cpu_percent"`
	Cores   int           `json:"cpu_cores"`
	Memory  ResourceUsage `json:"memory"`
	Disk    ResourceUsage `json:"disk"`
	Network NetworkUsage  `json:"network"`
	Rate    NetworkUsage  `json:"net_rate"`
}

func ReadMonitor() MonitorReading {
	return monitorUsage(collectUsage())
}
func monitorUsage(r Report) MonitorReading {
	return MonitorReading{r.Uptime, r.CPUPercent, r.CPUCores, r.Memory, r.Disk, r.Network, r.NetRate}
}

type MonitorSystem struct {
	OS        string        `json:"os"`
	Arch      string        `json:"arch"`
	Kernel    string        `json:"kernel"`
	Platform  string        `json:"platform"`
	Model     string        `json:"cpu_model"`
	Swap      ResourceUsage `json:"swap"`
	Load      LoadAverage   `json:"load"`
	Processes int           `json:"process_count"`
	TCP       int           `json:"tcp_conns"`
	UDP       int           `json:"udp_conns"`
	Cores     *MonitorCores `json:"cores,omitempty"`
}

// Independent processes and detected 1S-UI panel runtime.
type MonitorCores struct {
	SingBox bool `json:"singbox_running"`
	Xray    bool `json:"xray_running"`
	Panel   bool `json:"panel_running,omitempty"`
}

// Additional host metrics are opt-in. The default heartbeat remains byte-compatible.
type MonitorPacket struct {
	MonitorReading
	System *MonitorSystem `json:"system,omitempty"`
	IPs    []string       `json:"ips,omitempty"`
}

func monitorPacket(extended bool) MonitorPacket {
	if !extended {
		return MonitorPacket{MonitorReading: ReadMonitor()}
	}
	r := collectUsage()
	applyHostFacts(&r)
	n, status := runningProcesses()
	v4, v6 := localAddresses()
	return MonitorPacket{MonitorReading: monitorUsage(r), IPs: PublicMonitorIPs(append(v4, v6...)),
		System: &MonitorSystem{OS: runtime.GOOS, Arch: runtime.GOARCH, Kernel: r.Kernel, Platform: r.Platform, Model: r.CPUModel,
			Swap: r.Swap, Load: r.Load, Processes: n, TCP: r.TCPConns, UDP: r.UDPConns,
			Cores: &MonitorCores{SingBox: status.SingBoxRunning, Xray: status.XrayRunning}}}
}

// Remote addresses are for display only. Never expose private network interfaces,
// loopback, link-local or Tailscale addresses, even from a malformed heartbeat.
func PublicMonitorIPs(fields []string) []string {
	var result []string
	seen := make(map[netip.Addr]bool)
	for _, field := range fields {
		ip, err := netip.ParseAddr(field)
		if err != nil || ip.Zone() != "" {
			continue
		}
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || Tailnet.Contains(ip) || seen[ip] {
			continue
		}
		seen[ip] = true
		result = append(result, ip.String())
		if len(result) >= 256 {
			break
		}
	}
	return result
}

type MonitorProfile struct {
	Extended    bool   `json:"-"`
	Address     string `json:"address"`
	Certificate []byte `json:"certificate"`
	Token       string `json:"token"`
}

const MonitorInvite = "1sui-agent:"

var Tailnet = netip.MustParsePrefix("100.64.0.0/10")

func (p MonitorProfile) client() (*http.Client, error) {
	endpoint, err := netip.ParseAddrPort(p.Address)
	roots := x509.NewCertPool()
	if err != nil || (!Tailnet.Contains(endpoint.Addr()) && !endpoint.Addr().IsLoopback()) ||
		endpoint.Port() == 0 || len(p.Token) < 32 || len(p.Token) > 128 || !roots.AppendCertsFromPEM(p.Certificate) {
		return nil, errors.New("invalid monitor profile")
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
			IdleConnTimeout: time.Minute, MaxIdleConnsPerHost: 1,
		},
	}, nil
}

func PairMonitor(ctx context.Context, invite string) (MonitorProfile, error) {
	var p MonitorProfile
	if !strings.HasPrefix(invite, MonitorInvite) || len(invite) > 8192 {
		return p, errors.New("invalid pairing code")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(invite, MonitorInvite))
	if err != nil || json.Unmarshal(raw, &p) != nil {
		return MonitorProfile{}, errors.New("invalid pairing code")
	}
	client, err := p.client()
	if err != nil {
		return MonitorProfile{}, err
	}
	defer client.CloseIdleConnections()
	data, _ := json.Marshal(map[string]string{"code": p.Token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Address+"/agent/v1/pair", bytes.NewReader(data))
	if err != nil {
		return MonitorProfile{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return MonitorProfile{}, err
	}
	defer res.Body.Close()
	var result struct {
		Obj struct {
			Token string `json:"token"`
		} `json:"obj"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&result) != nil || len(result.Obj.Token) < 32 || len(result.Obj.Token) > 128 {
		return MonitorProfile{}, errors.New("pairing denied or expired")
	}
	p.Token = result.Obj.Token
	return p, nil
}

func (p MonitorProfile) report(ctx context.Context, client *http.Client, r MonitorPacket) error {
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Address+"/agent/v1/heartbeat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+p.Token)
	request.Header.Set("Content-Type", "application/json")
	res, err := client.Do(request)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("heartbeat rejected: " + res.Status)
	}
	var response struct {
		Success bool `json:"success"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&response) != nil || !response.Success {
		return errors.New("heartbeat not acknowledged")
	}
	return nil
}

func (p MonitorProfile) Run(ctx context.Context, once bool) error {
	client, err := p.client()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		err = p.report(ctx, client, monitorPacket(p.Extended))
		if once {
			return err
		}
		if err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "heartbeat unavailable, retrying in 15s")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

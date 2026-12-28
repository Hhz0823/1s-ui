package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/speedtest"
)

func (d *Desk) Tune(id string, target uint, req service.HostTuneRequest, grant string) (service.HostTuneReport, error) {
	var result service.HostTuneReport
	p, err := d.panel(id)
	if err != nil {
		return result, err
	}
	switch req.Action {
	case "status":
		req.Mode, req.Token, grant = "", "", ""
	case "preview", "apply":
		if !strings.HasPrefix(grant, "1sui-tune:") || len(grant) != 53 || strings.ContainsAny(grant, " \t\r\n") {
			return result, errors.New("请粘贴主控签发的桌面调优授权码")
		}
		if req.Action == "apply" && req.Token == "" {
			return result, errors.New("请先预览本次变更")
		}
	default:
		return result, errors.New("调优操作无效")
	}
	body := struct {
		Target uint `json:"target"`
		service.HostTuneRequest
	}{target, req}
	err = p.monitorRequest(d.ctx, "tuning", body, grant, &result)
	if err == nil && (result.Mode == "" || req.Action == "preview" && result.Token == "") {
		return result, errors.New("调优响应不完整，请检查主控版本")
	}
	return result, err
}

type LineReport struct {
	TCP      speedtest.PingStats        `json:"tcp"`
	UDP      *speedtest.PingStats       `json:"udp,omitempty"`
	Down     *speedtest.ThroughputStats `json:"down,omitempty"`
	Up       *speedtest.ThroughputStats `json:"up,omitempty"`
	Warnings []string                   `json:"warnings,omitempty"`
	Port     int                        `json:"port"`
}

// The selected panel host is trusted explicitly. Other addresses supplied
// by a panel must be public IPs. Never open a route to a local service on
// instruction from a remote panel.
func testHosts(panel string, local bool, hosts []string) []string {
	var candidates []string
	u, err := url.Parse(panel)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	if local {
		candidates = append(candidates, u.Hostname())
	}
	for _, host := range hosts {
		ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
		if err != nil {
			continue
		}
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
			continue
		}
		if !slices.Contains(candidates, ip.String()) {
			candidates = append(candidates, ip.String())
		}
		if len(candidates) >= 4 {
			break
		}
	}
	return candidates
}

func (d *Desk) TestLine(id string, target uint, bandwidth bool) (LineReport, error) {
	var result LineReport
	p, err := d.panel(id)
	if err != nil {
		return result, err
	}
	if !d.probeMu.TryLock() {
		return result, errors.New("已有线路测试进行中")
	}
	defer d.probeMu.Unlock()
	ctx, cancel := context.WithTimeout(d.ctx, 35*time.Second)
	defer cancel()
	var session service.SpeedtestTarget
	if err = p.monitorRequest(ctx, fmt.Sprintf("servers/%d/speedtest", target), struct{}{}, "", &session); err != nil {
		return result, err
	}
	result.Port = session.Port
	hosts := testHosts(p.URL, target == 0, session.Hosts)
	if len(hosts) == 0 {
		return result, errors.New("目标没有可用的公网测试地址")
	}
	client, err := speedtest.Connect(ctx, session.Token, session.Port, hosts)
	if err != nil {
		return result, fmt.Errorf("无法连接测速端口 %d，请检查防火墙和主控的测速设置", session.Port)
	}
	result.TCP, err = client.TCPPing(ctx, 6)
	if err != nil || result.TCP.Received == 0 {
		return result, errors.New("测速握手未通过，请确认端口和版本")
	}
	if stats, e := client.UDPPing(ctx, 10); e == nil {
		result.UDP = &stats
	} else {
		result.Warnings = append(result.Warnings, "UDP 测试未完成，请检查 UDP 端口")
	}
	if bandwidth && ctx.Err() == nil {
		if stats, e := client.TCPDownload(ctx, 2*time.Second, 1); e == nil {
			result.Down = &stats
		} else {
			result.Warnings = append(result.Warnings, "单连接下载未完成")
		}
		if stats, e := client.TCPUpload(ctx, 2*time.Second, 1); e == nil {
			result.Up = &stats
		} else {
			result.Warnings = append(result.Warnings, "单连接上传未完成")
		}
	}
	if ctx.Err() != nil {
		result.Warnings = append(result.Warnings, "测试已中止，保留完成的项目")
	}
	return result, nil
}

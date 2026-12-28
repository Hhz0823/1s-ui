package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/service"
)

const tuneUsage = `s-ui tune [status|once|auto] [adaptive|bbr|balanced|tcp|quic] [--confirm|--yes]
s-ui tune pause|resume|restore [--confirm|--yes]
默认只检测。--confirm 交互确认，--yes 直接应用。auto 每 15 分钟核对一次。`

// Use the running panel's private socket: one owner for the database,
// the restore snapshot, authorization checks and the scheduled policy.
func tune(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(tuneUsage)
		return nil
	}
	yes := len(args) > 0 && args[len(args)-1] == "--yes"
	confirm := len(args) > 0 && args[len(args)-1] == "--confirm"
	if yes || confirm {
		args = args[:len(args)-1]
	}
	mode, profile := "status", "adaptive"
	if len(args) > 0 {
		mode = args[0]
	}
	if len(args) > 1 {
		profile = args[1]
	}
	if len(args) > 2 || !slices.Contains([]string{"status", "once", "auto", "pause", "resume", "restore"}, mode) ||
		!slices.Contains([]string{"adaptive", "bbr", "balanced", "tcp", "quic"}, profile) ||
		(len(args) > 1 && !slices.Contains([]string{"status", "once", "auto"}, mode)) || (mode == "status" && (yes || confirm)) {
		return errors.New(tuneUsage)
	}
	req := service.HostTuneRequest{Action: "preview", Mode: mode, Profile: profile}
	if mode == "status" {
		req.Action, req.Mode = "status", ""
	}
	call := func() (service.HostTuneReport, error) {
		var state service.HostTuneReport
		data, err := json.Marshal(req)
		if err != nil {
			return state, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		res := agent.CallLocalRPC(ctx, "", agent.RPCRequest{ID: "local-tune", Method: agent.RPCMethodHostTuning, Payload: data})
		if !res.OK {
			return state, fmt.Errorf("调优请求失败，请检查面板服务及权限。%s", res.Error)
		}
		if json.Unmarshal(res.Payload, &state) != nil || state.Mode == "" {
			return state, errors.New("面板未返回有效的调优状态")
		}
		return state, nil
	}
	plan, err := call()
	if err != nil {
		return err
	}
	fmt.Printf("方案 %s  ·  模式 %s  ·  TCP %s  ·  队列 %s  ·  内存 %d MiB\n", plan.Profile, plan.Mode, plan.Congestion, plan.Qdisc, plan.Memory>>20)
	fmt.Printf("可用算法 %s  ·  TCP 入口 %d  ·  UDP 入口 %d\n", strings.Join(plan.Algorithms, ", "), plan.TCP, plan.UDP)
	if plan.BBRModule {
		fmt.Println("应用 BBR 时会尝试加载 tcp_bbr 模块")
	}
	if !plan.Supported {
		fmt.Println("当前环境不支持写入", plan.Reason)
	}
	if plan.LastError != "" {
		fmt.Println("最近异常", plan.LastError)
	}
	changes := 0
	for _, row := range plan.Rows {
		fmt.Printf("  %-36s %s → %s  [%s]\n", row.Key, row.Current, row.Target, row.Status)
		if row.Status == "change" {
			changes++
		}
	}
	if mode == "status" {
		return nil
	}
	if (mode == "once" || mode == "auto") && changes == 0 {
		if profile == "bbr" && !strings.HasPrefix(plan.Congestion, "bbr") {
			return errors.New("本机无法安全启用 BBR，未修改设置")
		}
		fmt.Println("无需更改，未写入任何参数")
		return nil
	}
	if confirm {
		fmt.Print("确认执行本次预览？[y/N] ")
		in := bufio.NewScanner(os.Stdin)
		if !in.Scan() || !strings.EqualFold(strings.TrimSpace(in.Text()), "y") {
			fmt.Println("已取消")
			return nil
		}
	} else if !yes {
		fmt.Println("仅预览，确认后使用相同命令并追加 --yes")
		return nil
	}
	if plan.Token == "" {
		return errors.New("预览缺少确认凭据，未执行")
	}
	req.Action, req.Token = "apply", plan.Token
	after, err := call()
	if err != nil {
		return err
	}
	fmt.Printf("已验证  ·  模式 %s  ·  TCP %s  ·  队列 %s\n", after.Mode, after.Congestion, after.Qdisc)
	return nil
}

//go:build openwrt_lite

package core

import "fmt"

type XrayRuntime struct{}

func (r *XrayRuntime) RouteCounts() map[string]int { return nil }

func NewXrayRuntime(*Core) *XrayRuntime {
	return &XrayRuntime{}
}

func (r *XrayRuntime) Validate(rawConfig []byte) error {
	return nil
}

func (r *XrayRuntime) Version() (string, error) {
	return "", fmt.Errorf("Xray-core is disabled in OpenWrt Lite build")
}

func (r *XrayRuntime) Start(rawConfig []byte) error {
	return nil
}

func (r *XrayRuntime) Stop() error {
	return nil
}

func (r *XrayRuntime) Restart(rawConfig []byte) error {
	return nil
}

func (r *XrayRuntime) HasInbound(string) bool { return false }

func (r *XrayRuntime) IsRunning() bool {
	return false
}

func (r *XrayRuntime) Status() map[string]interface{} {
	return map[string]interface{}{
		"running":     false,
		"path":        "",
		"config_path": "",
		"last_error":  "Xray-core is disabled in OpenWrt Lite build",
		"last_output": "",
		"stats": map[string]interface{}{
			"Uptime": uint32(0),
		},
	}
}

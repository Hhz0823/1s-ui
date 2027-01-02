//go:build !openwrt_lite

package core

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/logger"
)

type XrayRuntime struct {
	lifecycleMu sync.Mutex
	mu          sync.Mutex
	entries    map[string]bool
	embedded   bool
	native     *xengine.Runtime
	sing       *Core
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	done       chan struct{}
	startedAt  time.Time
	xrayPath   string
	configPath string
	lastError  string
	lastOutput string
}

func NewXrayRuntime(sing *Core) *XrayRuntime {
	return &XrayRuntime{
		sing:       sing,
		embedded:   xengine.Enabled(),
		xrayPath:   config.GetXrayPath(),
		configPath: config.GetXrayConfigPath(),
	}
}

func (r *XrayRuntime) RouteCounts() map[string]int {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.native.RouteCounts()
}

func (r *XrayRuntime) Validate(rawConfig []byte) error {
	if r.embedded {
		return xengine.Validate(rawConfig)
	}
	r.mu.Lock()
	if err := r.validateBinaryLocked(); err != nil {
		r.mu.Unlock()
		return err
	}
	xrayPath := r.xrayPath
	configDir := filepath.Dir(r.configPath)
	r.mu.Unlock()

	if err := os.MkdirAll(configDir, 0750); err != nil {
		return err
	}
	file, err := os.CreateTemp(configDir, "xray-validate-*.json")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	if _, err = file.Write(rawConfig); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, xrayPath, "run", "-test", "-config", tempPath).CombinedOutput()
	if err == nil {
		return nil
	}
	message := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		message = ctx.Err().Error()
	} else if message == "" {
		message = err.Error()
	}
	validationErr := fmt.Errorf("xray config validation failed: %s", message)
	r.mu.Lock()
	r.lastError = validationErr.Error()
	r.lastOutput = strings.TrimSpace(string(output))
	r.mu.Unlock()
	return validationErr
}

func (r *XrayRuntime) Version() (string, error) {
	if r.embedded {
		return "Xray " + xengine.Version() + " (1S-Core)", nil
	}
	r.mu.Lock()
	if err := r.validateBinaryLocked(); err != nil {
		r.mu.Unlock()
		return "", err
	}
	xrayPath := r.xrayPath
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, xrayPath, "version").CombinedOutput()
	message := strings.TrimSpace(string(output))
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if message != "" {
			err = fmt.Errorf("%w: %s", err, message)
		}
		r.mu.Lock()
		r.lastError = err.Error()
		r.lastOutput = message
		r.mu.Unlock()
		return "", err
	}
	if line, _, ok := strings.Cut(message, "\n"); ok {
		message = strings.TrimSpace(line)
	}
	return message, nil
}

func (r *XrayRuntime) Start(rawConfig []byte) error {
	r.mu.Lock()

	if r.isRunningLocked() {
		r.mu.Unlock()
		return nil
	}
	// Remember only the tags that belong to the running configuration.
	var active struct{ Inbounds []struct{ Tag string } }
	_ = json.Unmarshal(rawConfig, &active)
	r.entries = make(map[string]bool, len(active.Inbounds))
	for _, entry := range active.Inbounds {
		r.entries[entry.Tag] = true
	}
	if r.embedded {
		defer r.mu.Unlock()
		instance, err := xengine.Start(rawConfig, r.sing.resolveExit)
		if err != nil {
			r.lastError = "1S-Core: Xray start failed"
			return err
		}
		r.native = instance
		if r.sing != nil {
			r.sing.xray.Store(instance)
		}
		r.startedAt = time.Now()
		r.lastError, r.lastOutput = "", ""
		return nil
	}

	if err := r.validateBinaryLocked(); err != nil {
		r.mu.Unlock()
		return err
	}

	if err := os.MkdirAll(filepath.Dir(r.configPath), 0750); err != nil {
		r.lastError = err.Error()
		r.mu.Unlock()
		return err
	}
	if err := os.WriteFile(r.configPath, rawConfig, 0600); err != nil {
		r.lastError = err.Error()
		r.mu.Unlock()
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, r.xrayPath, "run", "-config", r.configPath)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		r.lastError = err.Error()
		r.mu.Unlock()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		r.lastError = err.Error()
		r.mu.Unlock()
		return err
	}

	if err := cmd.Start(); err != nil {
		cancel()
		r.lastError = err.Error()
		r.mu.Unlock()
		return err
	}

	r.cmd = cmd
	r.cancel = cancel
	r.done = make(chan struct{})
	r.startedAt = time.Now()
	r.lastError = ""
	r.lastOutput = ""
	done := r.done
	r.mu.Unlock()

	// Panel configs use the warning log level. Xray emits its startup notice
	// after binding listeners. A slow failed bind can outlive a fixed delay.
	ready := make(chan struct{}, 1)
	var readers sync.WaitGroup
	readers.Go(func() { r.logPipe(stdout, ready) })
	readers.Go(func() { r.logPipe(stderr, ready) })
	go func() {
		readers.Wait()
		err := cmd.Wait()
		cancel()
		r.mu.Lock()
		if err != nil {
			r.lastError = err.Error()
			if r.lastOutput != "" {
				r.lastError += ": " + r.lastOutput
			}
			logger.Warning("xray stopped: ", err)
		} else {
			logger.Info("xray stopped")
		}
		r.cmd = nil
		r.cancel = nil
		close(done)
		r.mu.Unlock()
	}()

	select {
	case <-ready:
		logger.Info("xray started")
		return nil
	case <-done:
		r.mu.Lock()
		lastError := r.lastError
		r.mu.Unlock()
		if lastError != "" {
			return fmt.Errorf("xray exited immediately: %s", lastError)
		}
		return fmt.Errorf("xray exited before startup")
	case <-time.After(10 * time.Second):
		cancel()
		// A wrapper might have left an inherited pipe open.
		stdout.Close()
		stderr.Close()
		<-done
		return fmt.Errorf("xray did not confirm startup within 10 seconds")
	}
}

func (r *XrayRuntime) Stop() error {
	r.mu.Lock()
	if r.native != nil {
		defer r.mu.Unlock()
		inst := r.native
		if r.sing != nil {
			r.sing.xray.CompareAndSwap(inst, nil)
		}
		r.native = nil
		return inst.Close()
	}
	if !r.isRunningLocked() {
		r.mu.Unlock()
		return nil
	}
	cancel := r.cancel
	cmd := r.cmd
	done := r.done
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	select {
	case <-done:
		return nil
	case <-time.After(2 * time.Second):
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
			return nil
		case <-time.After(3 * time.Second):
			return fmt.Errorf("xray process did not exit after kill")
		}
	}
}

func (r *XrayRuntime) Restart(rawConfig []byte) error {
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	if err := r.Stop(); err != nil {
		logger.Warning("stop xray during restart: ", err)
	}
	return r.Start(rawConfig)
}

func (r *XrayRuntime) HasInbound(tag string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isRunningLocked() && r.entries[tag]
}

func (r *XrayRuntime) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isRunningLocked()
}

func (r *XrayRuntime) Status() map[string]interface{} {
	r.mu.Lock()
	defer r.mu.Unlock()

	uptime := uint32(0)
	if r.isRunningLocked() {
		uptime = uint32(time.Since(r.startedAt).Seconds())
	}
	path, configPath := r.xrayPath, r.configPath
	if r.embedded {
		path, configPath = "1S-Core", ""
	}
	return map[string]interface{}{
		"integrated":  r.embedded,
		"running":     r.isRunningLocked(),
		"path":        path,
		"config_path": configPath,
		"last_error":  r.lastError,
		"last_output": r.lastOutput,
		"stats": map[string]interface{}{
			"Uptime": uptime,
		},
	}
}

func (r *XrayRuntime) validateBinaryLocked() error {
	info, err := os.Stat(r.xrayPath)
	if err != nil {
		if os.IsNotExist(err) {
			err = fmt.Errorf("xray binary not found: %s", r.xrayPath)
		}
		r.lastError = err.Error()
		return err
	}
	if info.IsDir() {
		err := fmt.Errorf("xray binary path is a directory: %s", r.xrayPath)
		r.lastError = err.Error()
		return err
	}
	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		err := fmt.Errorf("xray binary is not executable: %s", r.xrayPath)
		r.lastError = err.Error()
		return err
	}
	return nil
}

func (r *XrayRuntime) isRunningLocked() bool {
	return r.native != nil || (r.cmd != nil && r.cmd.Process != nil)
}

func (r *XrayRuntime) logPipe(pipe io.Reader, ready chan<- struct{}) {
	scanner := bufio.NewScanner(pipe)
	for scanner.Scan() {
		line := scanner.Text()
		r.mu.Lock()
		r.lastOutput = line
		r.mu.Unlock()
		if strings.Contains(line, "core: Xray ") && strings.HasSuffix(strings.TrimSpace(line), " started") {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
		logger.Info("xray: ", line)
	}
	if scanner.Err() != nil {
		_, _ = io.Copy(io.Discard, pipe)
	}
}

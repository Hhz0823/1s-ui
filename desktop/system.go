package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func writeJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if filepath.Base(path) == "servers.json" && len(data) > inventoryLimit {
		return errors.New("本地服务器清单超过大小限制")
	}
	return writePrivateFile(path, data)
}

func writePrivateFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".desktop-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type systemConfig struct {
	Service string         `json:"service"`
	Values  map[string]any `json:"values"`
}
type systemJournal struct {
	Before, Applied systemConfig
}

// Tests substitute an in-memory OS configuration.
var querySystem = readSystem
var applySystem = writeSystem

type systemProxy struct {
	path    string
	journal *systemJournal
	owned   bool
}
type SystemState struct {
	Active  bool   `json:"active"`
	Pending bool   `json:"pending"`
	Warning string `json:"warning"`
}

// Store the former values before enabling the OS proxy. Touch only settings
// still equal to the values this instance installed, on the same service.
func (p *systemProxy) load(dir string) error {
	p.path = filepath.Join(dir, "system-proxy.json")
	data, err := os.ReadFile(p.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var j systemJournal
	if json.Unmarshal(data, &j) != nil || j.Before.Service == "" || j.Before.Service != j.Applied.Service ||
		j.Before.Values == nil || len(j.Applied.Values) == 0 {
		return errors.New("系统代理备份无效，未修改系统设置")
	}
	p.journal = &j
	return nil
}

func (p *systemProxy) claim(port int) error {
	if p.journal != nil {
		return errors.New("请先恢复上次的系统代理设置")
	}
	if port < 1 || port > 65535 {
		return errors.New("本机代理端口无效")
	}
	before, err := querySystem("")
	if err != nil {
		return err
	}
	after := desiredSystem(before, port)
	if reflect.DeepEqual(before, after) {
		return errors.New("系统已经使用相同的代理，未接管")
	}
	journal := systemJournal{Before: before, Applied: after}
	if err = writeJSON(p.path, journal); err != nil {
		return err
	}
	p.journal = &journal
	if err = applySystem(before, after); err != nil {
		// Some OS APIs can commit a change before reporting an apply error.
		_ = p.restore()
		return err
	}
	p.owned = true
	return nil
}
func (p *systemProxy) clear() error {
	if err := os.Remove(p.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	p.journal = nil
	p.owned = false
	return nil
}
func (p *systemProxy) restore() error {
	if p.journal == nil {
		return nil
	}
	current, err := querySystem(p.journal.Applied.Service)
	if err != nil {
		return err
	}
	switch {
	case reflect.DeepEqual(current, p.journal.Before):
		return p.clear()
	case reflect.DeepEqual(current, p.journal.Applied):
		if err = applySystem(current, p.journal.Before); err != nil {
			return err
		}
		return p.clear()
	default:
		p.owned = false
		return errors.New("系统代理已被其他程序修改，未覆盖。请先检查系统设置，再解除接管")
	}
}
func (p *systemProxy) status() SystemState {
	if p.journal == nil {
		return SystemState{}
	}
	current, err := querySystem(p.journal.Applied.Service)
	if err != nil {
		return SystemState{Pending: true, Warning: err.Error()}
	}
	if !reflect.DeepEqual(current, p.journal.Applied) {
		return SystemState{Pending: true, Warning: "检测到系统代理设置变化，未覆盖其他程序的修改"}
	}
	if !p.owned {
		return SystemState{Pending: true, Warning: "上次未正常退出，请先恢复系统代理"}
	}
	return SystemState{Active: true}
}
func (d *Desk) SystemProxy(action string) (SystemState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var err error
	switch action {
	case "enable":
		state, e := d.client.Runtime()
		if e != nil {
			return SystemState{}, e
		}
		if !state.Applied || !state.Settings.Enabled || state.Settings.MixedListen != "local" || state.Settings.MixedUsername != "" || state.Settings.MixedPassword != "" {
			return d.system.status(), errors.New("先启用无认证的本机代理端口，再接管系统代理")
		}
		err = d.system.claim(state.Settings.MixedPort)
	case "restore":
		err = d.system.restore()
	case "detach":
		if j := d.system.journal; j != nil {
			current, e := querySystem(j.Applied.Service)
			if e != nil {
				return d.system.status(), e
			}
			if reflect.DeepEqual(current, j.Applied) {
				return d.system.status(), errors.New("代理仍由本程序接管，请使用恢复")
			}
			err = d.system.clear()
		}
	case "status":
	default:
		return SystemState{}, errors.New("无效的系统代理操作")
	}
	if err == nil && action != "status" {
		d.notice = ""
	}
	return d.system.status(), err
}

func validSite(site string) bool {
	return !strings.ContainsAny(site, "\x00\r\n\\") && len(site) <= 2048
}

package main

/*
#cgo LDFLAGS: -framework Cocoa -framework SystemConfiguration -framework Security -framework UniformTypeIdentifiers
#include <stdlib.h>
char* copySettings(char*);
int setSettings(char*,char*);
int saveCredential(char*,char*);
char* getCredential(char*);
int removeCredential(char*);
void installMenu(void);
*/
import "C"

import (
	"encoding/json"
	"errors"
	"io/fs"
	"unsafe"
)

func freeStr(v *C.char) { C.free(unsafe.Pointer(v)) }
func storeKey(_ string, id, key string) error {
	a, b := C.CString(id), C.CString(key)
	defer freeStr(a)
	defer freeStr(b)
	if C.saveCredential(a, b) != 0 {
		return errors.New("钥匙串写入失败，可取消记住密钥后连接")
	}
	return nil
}
func readKey(_ string, id string) (string, error) {
	a := C.CString(id)
	defer freeStr(a)
	k := C.getCredential(a)
	if k == nil {
		return "", errors.New("无法访问钥匙串")
	}
	defer freeStr(k)
	return C.GoString(k), nil
}
func deleteKey(_ string, id string) error {
	a := C.CString(id)
	defer freeStr(a)
	if C.removeCredential(a) != 0 {
		return errors.New("钥匙串删除失败")
	}
	return nil
}
func readSystem(id string) (systemConfig, error) {
	var v systemConfig
	s := C.CString(id)
	defer freeStr(s)
	raw := C.copySettings(s)
	if raw == nil {
		return v, errors.New("没有找到可用的主网络服务")
	}
	defer freeStr(raw)
	if json.Unmarshal([]byte(C.GoString(raw)), &v) != nil || v.Service == "" || v.Values == nil {
		return v, errors.New("读取系统代理失败")
	}
	return v, nil
}
func desiredSystem(prev systemConfig, port int) systemConfig {
	v := map[string]any{"ProxyAutoConfigEnable": float64(0), "ProxyAutoDiscoveryEnable": float64(0)}
	for _, kind := range []string{"HTTP", "HTTPS", "SOCKS"} {
		v[kind+"Enable"] = float64(1)
		v[kind+"Proxy"] = "127.0.0.1"
		v[kind+"Port"] = float64(port)
	}
	return systemConfig{Service: prev.Service, Values: v}
}
func writeSystem(prev, next systemConfig) error {
	a, _ := json.Marshal(prev)
	b, _ := json.Marshal(next)
	x, y := C.CString(string(a)), C.CString(string(b))
	defer freeStr(x)
	defer freeStr(y)
	switch C.setSettings(x, y) {
	case 0:
		return nil
	case 2:
		return errors.New("网络服务已变更，请刷新后再试")
	default:
		return errors.New("无法应用系统代理。请检查 macOS 网络设置授权")
	}
}
func (*Desk) runEdge(fs.FS) error    { return errors.New("Windows only") }
func useEdgeWindow() bool            { return false }
func showStartupError(string, error) {}
func trayAvailable() bool            { return true }
func installTray()                   { C.installMenu() }

//export desktopMenu
func desktopMenu(action C.int) { trayAction(int(action)) }

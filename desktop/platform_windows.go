package main

/*
#cgo LDFLAGS: -lwininet -luser32
#include <windows.h>
#include <wininet.h>

static int hasTaskbar(void) {
 return FindWindowW(L"Shell_TrayWnd",NULL)!=NULL;
}

static int readProxy(DWORD *flags, LPWSTR *server) {
 INTERNET_PER_CONN_OPTIONW vals[2] = {0};
 vals[0].dwOption=INTERNET_PER_CONN_FLAGS_UI;
 vals[1].dwOption=INTERNET_PER_CONN_PROXY_SERVER;
 INTERNET_PER_CONN_OPTION_LISTW list={sizeof(list),NULL,2,0,vals};
 DWORD len=sizeof(list);
 if(!InternetQueryOptionW(NULL,INTERNET_OPTION_PER_CONNECTION_OPTION,&list,&len)){
   vals[0].dwOption=INTERNET_PER_CONN_FLAGS;
   len=sizeof(list);
   if(!InternetQueryOptionW(NULL,INTERNET_OPTION_PER_CONNECTION_OPTION,&list,&len))return 0;
 }
 *flags=vals[0].Value.dwValue;
 *server=vals[1].Value.pszValue;
 return 1;
}
static int setProxy(DWORD flags,LPWSTR server){
 INTERNET_PER_CONN_OPTIONW vals[2] = {0};
 vals[0].dwOption=INTERNET_PER_CONN_FLAGS;
 vals[0].Value.dwValue=flags;
 vals[1].dwOption=INTERNET_PER_CONN_PROXY_SERVER;
 vals[1].Value.pszValue=server;
 INTERNET_PER_CONN_OPTION_LISTW list={sizeof(list),NULL,2,0,vals};
 if(!InternetSetOptionW(NULL,INTERNET_OPTION_PER_CONNECTION_OPTION,&list,sizeof(list)))return 0;
 InternetSetOptionW(NULL,INTERNET_OPTION_SETTINGS_CHANGED,NULL,0);
 InternetSetOptionW(NULL,INTERNET_OPTION_REFRESH,NULL,0);
 return 1;
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/energye/systray"
	"golang.org/x/sys/windows"
)

func protect(raw []byte, encrypt bool) ([]byte, error) {
	// Allow SSH private keys up to 64 KiB plus JSON serialization and DPAPI overhead.
	if len(raw) == 0 || len(raw) > 160<<10 {
		return nil, errors.New("密钥长度无效")
	}
	in := windows.DataBlob{Size: uint32(len(raw)), Data: &raw[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}
func storeKey(home, id, key string) error {
	b, err := protect([]byte(key), true)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(home, id+".dpapi"), b)
}
func readKey(home, id string) (string, error) {
	b, err := os.ReadFile(filepath.Join(home, id+".dpapi"))
	if err != nil {
		return "", err
	}
	var raw []byte
	if err = json.Unmarshal(b, &raw); err != nil {
		return "", err
	}
	plain, err := protect(raw, false)
	return string(plain), err
}
func deleteKey(home, id string) error {
	err := os.Remove(filepath.Join(home, id+".dpapi"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func readSystem(id string) (systemConfig, error) {
	var flags C.DWORD
	var server C.LPWSTR
	if id != "" && id != "WinINet" || C.readProxy(&flags, &server) == 0 {
		return systemConfig{}, errors.New("读取系统代理失败")
	}
	value := ""
	if server != nil {
		defer C.GlobalFree(C.HGLOBAL(unsafe.Pointer(server)))
		value = windows.UTF16PtrToString((*uint16)(unsafe.Pointer(server)))
	}
	return systemConfig{Service: "WinINet", Values: map[string]any{"flags": float64(flags), "server": value}}, nil
}
func desiredSystem(_ systemConfig, port int) systemConfig {
	return systemConfig{Service: "WinINet", Values: map[string]any{"flags": float64(C.PROXY_TYPE_DIRECT | C.PROXY_TYPE_PROXY), "server": fmt.Sprintf("127.0.0.1:%d", port)}}
}
func writeSystem(prev, next systemConfig) error {
	cur, err := readSystem(prev.Service)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(prev, cur) {
		return errors.New("系统代理已改变，请刷新后重试")
	}
	flags, valid := next.Values["flags"].(float64)
	server, ok := next.Values["server"].(string)
	text, e := windows.UTF16PtrFromString(server)
	if !valid || !ok || e != nil || flags < 0 || flags > 15 || C.setProxy(C.DWORD(flags), C.LPWSTR(unsafe.Pointer(text))) == 0 {
		return errors.New("Windows 未能修改系统代理")
	}
	return nil
}

var trayReady atomic.Bool

func trayAvailable() bool {
	return trayReady.Load() && C.hasTaskbar() != 0
}

// Explorer may be absent in a remote or restricted desktop. Never hide a
// window unless the tray was actually registered with a running taskbar.
var installTray = sync.OnceFunc(func() {
	if len(os.Args) == 2 && os.Args[1] == "--desktop-window" {
		fmt.Println(windowReady)
	}
	if C.hasTaskbar() == 0 {
		return
	}
	go func() {
		// The tray's message pump belongs to the OS thread that created its HWND.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() {
			icon, err := web.ReadFile("web/icon.ico")
			if err == nil {
				systray.SetIcon(icon)
			}
			systray.SetTooltip("1S-UI")
			systray.SetOnClick(func(menu systray.IMenu) { trayAction(0) })
			systray.SetOnRClick(func(menu systray.IMenu) {
				if menu != nil {
					menu.ShowMenu()
				}
			})
			for i, label := range []string{"服务器监控", "本机代理", "启动或停止本机代理", "恢复系统代理", "退出 1S-UI"} {
				if i == 2 || i == 4 {
					systray.AddSeparator()
				}
				systray.AddMenuItem(label, label).Click(func() { trayAction(i) })
			}
			trayReady.Store(true)
		}, func() { trayReady.Store(false) })
	}()
})

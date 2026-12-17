package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	trayEvent = 0x8001
	reopen    = 0x8002
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName   = "TongTing"
)

type notifyIcon struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}

var shell = windows.NewLazySystemDLL("shell32.dll")
var taskbarCreated, appIcon uintptr
var trayVisible bool

func notify(op uintptr) bool {
	n := notifyIcon{window: hwnd, id: 1, flags: 7, callback: trayEvent, icon: appIcon}
	n.size = uint32(unsafe.Sizeof(n))
	tip := "同听 · 左键打开，右键设置"
	if active {
		tip = "同听 · 正在共享默认输出"
	}
	text, _ := windows.UTF16FromString(tip)
	copy(n.tip[:], text)
	return invoke(shell, "Shell_NotifyIconW", op, uintptr(unsafe.Pointer(&n))) != 0
}
func installTray() {
	trayVisible = notify(0)
	if !trayVisible {
		trayVisible = notify(1)
	}
}
func trayStart() bool { return len(os.Args) == 2 && os.Args[1] == "--tray" }
func startupCommand(path string) (string, error) {
	cmd := `"` + path + `" --tray`
	units, err := windows.UTF16FromString(cmd)
	if err != nil || path == "" || strings.Contains(path, `"`) || len(units) > 260 {
		return "", fmt.Errorf("请将程序移到较短的固定路径")
	}
	return cmd, nil
}
func autoEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	cmd, _, err := key.GetStringValue(runName)
	return err == nil && cmd != ""
}
func toggleAuto() error {
	if autoEnabled() {
		key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		err = key.DeleteValue(runName)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd, err := startupCommand(path)
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(runName, cmd)
}

func showPanel() {
	if done == nil {
		if split {
			refreshApps()
		} else {
			refresh()
		}
	}
	if invoke(user, "IsIconic", hwnd) != 0 {
		invoke(user, "ShowWindow", hwnd, 9)
	}
	invoke(user, "ShowWindow", hwnd, 5)
	invoke(user, "SetForegroundWindow", hwnd)
	redraw()
}

func trayMenu() {
	invoke(user, "SetForegroundWindow", hwnd)
	check := -1
	if autoEnabled() {
		check = 2
	}
	route := "应用分流"
	if done != nil {
		route = "停止同听"
	}
	pick := popup([]string{"打开同听", route, "登录时启动", "系统声音设置", "退出同听"}, check)
	invoke(user, "PostMessageW", hwnd, 0, 0, 0)
	switch pick {
	case 0:
		split = false
		showPanel()
	case 1:
		if done != nil {
			action()
		} else {
			split = true
			showPanel()
		}
	case 2:
		if err := toggleAuto(); err != nil {
			invoke(user, "MessageBoxW", hwnd, uintptr(unsafe.Pointer(str("更改启动项失败。"+err.Error()))), uintptr(unsafe.Pointer(str("同听"))), 0x10)
		}
	case 3:
		invoke(shell, "ShellExecuteW", hwnd, uintptr(unsafe.Pointer(str("open"))), uintptr(unsafe.Pointer(str("ms-settings:sound"))), 0, 0, 1)
	case 4:
		invoke(user, "DestroyWindow", hwnd)
	}
}

package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type appSession struct {
	pid                uint32
	name, path, output string
}

var sessionManager = guid("77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F")
var sessionControl = guid("BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D")
var combase = windows.NewLazySystemDLL("combase.dll")
var policyIDs = []*windows.GUID{guid("AB3D4648-E242-459F-B02F-541C70306324"), guid("2A59116D-6C4F-45E0-A74F-707E3FEF9258")}

func executable(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	path := make([]uint16, 32768)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(path[:n])
}
func sessionsOn(e *object, d device, apps map[uint32]appSession) error {
	var endpoint, manager, enum *object
	if err := e.call(5, uintptr(unsafe.Pointer(str(d.id))), uintptr(unsafe.Pointer(&endpoint))); err != nil {
		return err
	}
	defer endpoint.release()
	if err := endpoint.call(3, uintptr(unsafe.Pointer(sessionManager)), 1, 0, uintptr(unsafe.Pointer(&manager))); err != nil {
		return err
	}
	defer manager.release()
	if err := manager.call(5, uintptr(unsafe.Pointer(&enum))); err != nil {
		return err
	}
	defer enum.release()
	var n uint32
	if err := enum.call(3, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	for i := uint32(0); i < n; i++ {
		var base, control *object
		if enum.call(4, uintptr(i), uintptr(unsafe.Pointer(&base))) != nil {
			continue
		}
		err := base.call(0, uintptr(unsafe.Pointer(sessionControl)), uintptr(unsafe.Pointer(&control)))
		base.release()
		if err != nil {
			continue
		}
		var pid, state uint32
		ok := control.call(3, uintptr(unsafe.Pointer(&state))) == nil && state == 1 && control.call(14, uintptr(unsafe.Pointer(&pid))) == nil
		control.release()
		if !ok || pid == 0 || pid == windows.GetCurrentProcessId() {
			continue
		}
		path := executable(pid)
		if path == "" {
			continue
		}
		apps[pid] = appSession{pid: pid, name: filepath.Base(path), path: path, output: d.name}
	}
	return nil
}
func scanApps() ([]appSession, error) {
	e, err := newEnum()
	if err != nil {
		return nil, err
	}
	defer e.release()
	apps := map[uint32]appSession{}
	var last error
	successes := 0
	for _, d := range list {
		if err := sessionsOn(e, d, apps); err != nil {
			last = err
		} else {
			successes++
		}
	}
	if successes == 0 && last != nil {
		return nil, last
	}
	var result []appSession
	for _, a := range apps {
		result = append(result, a)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].name == result[j].name {
			return result[i].pid < result[j].pid
		}
		return result[i].name < result[j].name
	})
	return result, nil
}

func hstring(s string) (uintptr, error) {
	if s == "" {
		return 0, nil
	}
	buf, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	returnValue := invoke(combase, "WindowsCreateString", uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)-1), uintptr(unsafe.Pointer(&h)))
	return h, hr(returnValue)
}
func drop(h uintptr) {
	if h != 0 {
		invoke(combase, "WindowsDeleteString", h)
	}
}

// Windows does not publish a stable setter for per-app routing. Only use
// the two known IInspectable layouts. An unsupported OS can use Settings.
func routeApp(app appSession, id string) error {
	if !strings.EqualFold(executable(app.pid), app.path) {
		return fmt.Errorf("应用已退出，请刷新")
	}
	if err := hr(invoke(combase, "RoInitialize", 0)); err != nil {
		return err
	}
	defer invoke(combase, "RoUninitialize")
	className, err := hstring("Windows.Media.Internal.AudioPolicyConfig")
	if err != nil {
		return err
	}
	defer drop(className)
	var policy *object
	for _, iid := range policyIDs {
		if hr(invoke(combase, "RoGetActivationFactory", className, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&policy)))) == nil && policy != nil {
			break
		}
		policy = nil
	}
	if policy == nil {
		return fmt.Errorf("此系统不支持直接分流，请用下方系统混音器")
	}
	defer policy.release()
	endpoint := ""
	if id != "" {
		endpoint = `\\?\SWD#MMDEVAPI#` + id + "#{e6327cad-dcec-4949-ae8a-991e976a79d2}"
	}
	target, err := hstring(endpoint)
	if err != nil {
		return err
	}
	defer drop(target)
	// IInspectable (6 methods) + 19 policy methods. Only change render
	// preferences for console and multimedia, never communications or input.
	var old uintptr
	if err := policy.call(26, uintptr(app.pid), 0, 1, uintptr(unsafe.Pointer(&old))); err != nil {
		return fmt.Errorf("无法读取原输出，请用系统混音器")
	}
	defer drop(old)
	if err := policy.call(25, uintptr(app.pid), 0, 1, target); err != nil {
		return err
	}
	if err := policy.call(25, uintptr(app.pid), 0, 0, target); err != nil {
		if policy.call(25, uintptr(app.pid), 0, 1, old) != nil {
			return fmt.Errorf("部分设置已更改，请在系统混音器检查应用输出")
		}
		return err
	}
	return nil
}

var split bool
var apps []appSession
var appFirst int
var feedback string

func refreshApps() {
	refresh()
	appFirst = 0
	feedback = ""
	apps = nil
	if note != "" {
		return
	}
	var err error
	apps, err = scanApps()
	if err != nil {
		note = err.Error()
	}
}
func popup(options []string, selected int) int {
	menu := invoke(user, "CreatePopupMenu")
	if menu == 0 {
		return -1
	}
	defer invoke(user, "DestroyMenu", menu)
	for i, s := range options {
		flags := uintptr(0)
		if i == selected {
			flags = 8
		}
		invoke(user, "AppendMenuW", menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(str(strings.ReplaceAll(s, "&", "&&")))))
	}
	var pt point
	invoke(user, "GetCursorPos", uintptr(unsafe.Pointer(&pt)))
	return int(invoke(user, "TrackPopupMenu", menu, 0x102, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)) - 1
}
func chooseApp(i int) {
	if i < 0 || i >= len(apps) {
		return
	}
	a := apps[i]
	names := []string{"跟随系统默认"}
	for _, d := range list {
		names = append(names, d.name+d.detail)
	}
	pick := popup(names, -1)
	if pick < 0 || pick >= len(names) {
		return
	}
	id := ""
	if pick > 0 {
		id = list[pick-1].id
	}
	feedback = ""
	note = ""
	if err := routeApp(a, id); err != nil {
		note = err.Error()
	} else {
		for j := range apps {
			if apps[j].path == a.path {
				apps[j].output = "已设置 → " + names[pick]
			}
		}
		feedback = "已保存，若未切换请重启该应用。"
	}
	redraw()
}
func appPage(step int) {
	if appFirst+step >= 0 && appFirst+step < len(apps) {
		appFirst += step
		redraw()
	}
}
func splitClick(x, y int) {
	switch {
	case y >= 25 && y <= 82 && x >= 354:
		split = false
		refresh()
		redraw()
	case y >= 100 && y <= 136:
		if x >= 427 {
			refreshApps()
			redraw()
		} else if x >= 214 && x < 280 {
			appPage(-3)
		} else if x >= 342 && x < 407 {
			appPage(3)
		}
	case y >= 145 && y < 371 && (y-145)%76 < 68:
		chooseApp(appFirst + (y-145)/76)
	case y >= 477 && y <= 525 && x >= 300:
		if invoke(windows.NewLazySystemDLL("shell32.dll"), "ShellExecuteW", hwnd, uintptr(unsafe.Pointer(str("open"))), uintptr(unsafe.Pointer(str("ms-settings:apps-volume"))), 0, 0, 1) <= 32 {
			note = "请打开系统设置中的音量混合器"
			redraw()
		}
	}
}
func drawApps() {
	label("为每个应用选择播放设备", 98, 56, 250, 24, 14, 400, muted, false)
	box(354, 32, 130, 40, 12, pale, teal)
	label("返回多人同听", 354, 32, 130, 40, 14, 600, teal, true)
	label("应用分流", 26, 101, 180, 32, 17, 600, ink, false)
	if appFirst > 0 {
		label("上一页", 215, 101, 65, 32, 14, 500, teal, true)
	}
	if len(apps) > 3 {
		label(fmt.Sprintf("%d / %d", appFirst/3+1, (len(apps)+2)/3), 281, 101, 60, 32, 13, 400, muted, true)
	}
	if appFirst+3 < len(apps) {
		label("下一页", 342, 101, 65, 32, 14, 500, teal, true)
	}
	label("刷新", 427, 101, 56, 32, 14, 500, teal, true)
	if len(apps) == 0 {
		label("请先播放音乐或视频，再点击刷新。", 26, 195, 458, 84, 15, 400, muted, true)
	}
	for i := appFirst; i < min(appFirst+3, len(apps)); i++ {
		a := apps[i]
		y := 145 + 76*(i-appFirst)
		box(26, y, 458, 68, 13, white, border)
		label(fmt.Sprintf("%s    ·    PID %d", a.name, a.pid), 44, y+9, 310, 25, 15, 600, ink, false)
		label(a.output, 44, y+35, 310, 24, 13, 400, muted, false)
		box(366, y+16, 102, 36, 11, pale, pale)
		label("选择耳机  ▾", 366, y+16, 102, 36, 14, 600, teal, true)
	}
	label("选择后立即保存到 Windows，退出同听后仍然有效。", 26, 386, 458, 25, 14, 400, muted, false)
	label("要撤销时选择“跟随系统默认”。同一应用可能共用设置。", 26, 411, 458, 25, 14, 400, muted, false)
	box(26, 454, 458, 1, 0, border, border)
	msg, c := "也可以在系统混音器中调音量", muted
	if feedback != "" {
		msg = feedback
		c = teal
	}
	if note != "" {
		msg = note
		c = 0xb43235
	}
	label(msg, 26, 475, 267, 48, 13, 500, c, false)
	box(300, 477, 184, 48, 13, teal, teal)
	label("打开系统混音器", 300, 477, 184, 48, 15, 600, white, true)
}

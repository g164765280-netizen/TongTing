package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"unsafe"
)

var user = windows.NewLazySystemDLL("user32.dll")
var gdi = windows.NewLazySystemDLL("gdi32.dll")
var kernel = windows.NewLazySystemDLL("kernel32.dll")
var procs = map[string]*windows.LazyProc{}

//go:uintptrescapes
func invoke(lib *windows.LazyDLL, name string, args ...uintptr) uintptr {
	p := procs[name]
	if p == nil {
		p = lib.NewProc(name)
		procs[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}
func str(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }
type message struct {
	hwnd    uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	pt      point
	private uint32
}
type class struct {
	style                         uint32
	proc                          uintptr
	cls, win                      int32
	instance, icon, cursor, brush uintptr
	menu, name                    *uint16
}
type paintInfo struct {
	dc           uintptr
	erase        int32
	area         rect
	restore, inc int32
	reserved     [32]byte
}

var hwnd, dc uintptr
var dpi = 96

func px(i int) uintptr  { return uintptr(i * dpi / 96) }
func rgb(c int) uintptr { return uintptr((c&255)<<16 | (c & 0xff00) | (c>>16)&255) }

const (
	ink    = 0x172438
	teal   = 0x007064
	pale   = 0xe6f7f2
	muted  = 0x566678
	bg     = 0xf7f9fb
	white  = 0xffffff
	border = 0xdbe2e9
)

func box(x, y, w, h, r, fill, stroke int) {
	brush := invoke(gdi, "CreateSolidBrush", rgb(fill))
	pen := invoke(gdi, "CreatePen", 0, px(1), rgb(stroke))
	b := invoke(gdi, "SelectObject", dc, brush)
	p := invoke(gdi, "SelectObject", dc, pen)
	invoke(gdi, "RoundRect", dc, px(x), px(y), px(x+w), px(y+h), px(r*2), px(r*2))
	invoke(gdi, "SelectObject", dc, b)
	invoke(gdi, "SelectObject", dc, p)
	invoke(gdi, "DeleteObject", brush)
	invoke(gdi, "DeleteObject", pen)
}
func label(s string, x, y, w, h, size, weight, color int, center bool) {
	font := invoke(gdi, "CreateFontW", 0-px(size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(str("Microsoft YaHei UI"))))
	prev := invoke(gdi, "SelectObject", dc, font)
	invoke(gdi, "SetTextColor", dc, rgb(color))
	r := rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
	flags := uintptr(0x800 | 0x20 | 4 | 0x8000)
	if center {
		flags |= 1
	}
	invoke(user, "DrawTextW", dc, uintptr(unsafe.Pointer(str(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	invoke(gdi, "SelectObject", dc, prev)
	invoke(gdi, "DeleteObject", font)
}

var list []device
var selected = map[string]bool{}
var first, focus int
var note string
var stop, ready chan struct{}
var done chan error
var active, stopping bool

func refresh() {
	var err error
	list, err = devices()
	note = ""
	if err != nil {
		note = err.Error()
	}
	focus = 1
	first = 0
	if len(list) > 0 {
		delete(selected, list[0].id)
	}
}
func chosen() []device {
	var out []device
	for i, d := range list {
		if i == 0 || selected[d.id] {
			out = append(out, d)
		}
	}
	return out
}
func redraw() { invoke(user, "InvalidateRect", hwnd, 0, 0) }
func toggle(i int) {
	if done == nil && i > 0 && i < len(list) {
		focus = i
		d := list[i]
		selected[d.id] = !selected[d.id]
		note = ""
		redraw()
	}
}
func action() {
	if done != nil {
		if !stopping {
			close(stop)
			stopping = true
			redraw()
		}
		return
	}
	out := chosen()
	if len(out) < 2 {
		return
	}
	stop = make(chan struct{})
	ready = make(chan struct{})
	done = make(chan error, 1)
	note = ""
	invoke(user, "SetTimer", hwnd, 1, 180, 0)
	go func() { done <- mirror(out, stop, ready) }()
	redraw()
}
func update() {
	select {
	case <-ready:
		active = true
		if trayVisible {
			notify(1)
		}
		ready = nil
		redraw()
	case err := <-done:
		done = nil
		ready = nil
		active = false
		invoke(user, "KillTimer", hwnd, 1)
		if trayVisible {
			notify(1)
		}
		stopping = false
		refresh()
		if err != nil {
			note = err.Error()
		}
		redraw()
	default:
	}
}

const (
	W = 510
	H = 552
)

func draw() {
	var ps paintInfo
	screen := invoke(user, "BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	dc = invoke(gdi, "CreateCompatibleDC", screen)
	bitmap := invoke(gdi, "CreateCompatibleBitmap", screen, px(W), px(H))
	old := invoke(gdi, "SelectObject", dc, bitmap)
	invoke(gdi, "SetBkMode", dc, 1)
	box(0, 0, W, H, 0, bg, bg)
	box(26, 24, 58, 58, 16, ink, ink)
	for i, h := range []int{12, 23, 34, 18, 27, 12} {
		c := white
		if i == 2 {
			c = 0x00ceb1
		}
		box(36+i*7, 53-h/2, 4, h, 2, c, c)
	}
	label("同听", 98, 22, 200, 34, 25, 700, ink, false)
	if split {
		drawApps()
	} else {
		label("让多副耳机播放同一段声音", 98, 56, 270, 24, 14, 400, muted, false)
		state := "待连接"
		color := muted
		fill := 0xe9edf1
		if done != nil {
			state = "连接中"
			if active {
				state = "同听中"
				color = teal
				fill = pale
			}
			if stopping {
				state = "停止中"
			}
		}
		if done == nil {
			box(354, 32, 130, 40, 12, pale, teal)
			label("应用分流  →", 354, 32, 130, 40, 14, 600, teal, true)
		} else {
			box(395, 36, 89, 32, 16, fill, fill)
			label("●  "+state, 395, 36, 89, 32, 13, 500, color, true)
		}
		label(fmt.Sprintf("输出设备   %d", len(list)), 26, 101, 152, 32, 16, 600, ink, false)
		if len(list) > 3 {
			if first > 0 {
				label("上一页", 215, 101, 65, 32, 14, 500, teal, true)
			}
			label(fmt.Sprintf("%d / %d", first/3+1, (len(list)+2)/3), 281, 101, 60, 32, 13, 400, muted, true)
			if first+3 < len(list) {
				label("下一页", 342, 101, 65, 32, 14, 500, teal, true)
			}
		}
		if done == nil {
			label("刷新", 427, 101, 56, 32, 14, 500, teal, true)
		}
		for i := first; i < min(len(list), first+3); i++ {
			d := list[i]
			y := 145 + 76*(i-first)
			checked := i == 0 || selected[d.id]
			sub := "点击添加到同听"
			fill, stroke := white, border
			if checked {
				fill, stroke = pale, teal
				sub = "附加输出"
			}
			if i == 0 {
				sub = "系统默认  ·  声音来源"
			}
			if i == focus && done == nil {
				stroke = ink
			}
			box(26, y, 458, 68, 13, fill, stroke)
			label(fmt.Sprintf("%02d", i+1), 34, y, 42, 68, 15, 600, muted, true)
			if i > 0 && checked {
				label(d.name, 82, y+9, 235, 25, 16, 600, ink, false)
				box(322, y+17, 104, 34, 10, white, border)
				label(modeNames[modes[d.id]]+" ▾", 322, y+17, 104, 34, 13, 500, teal, true)
			} else {
				label(d.name, 82, y+9, 344, 25, 16, 600, ink, false)
			}
			label(sub+d.detail, 82, y+35, 344, 24, 13, 400, muted, false)
			if checked {
				box(440, y+23, 22, 22, 11, teal, teal)
				label("✓", 439, y+21, 24, 25, 16, 700, white, true)
			} else {
				box(440, y+23, 22, 22, 11, white, 0x9aabb8)
			}
		}
		if len(list) < 2 {
			label("请连接更多耳机，然后点击刷新。", 26, 250, 458, 44, 15, 400, muted, true)
		}
		if note != "" {
			r := rect{int32(px(26)), int32(px(385)), int32(px(484)), int32(px(448))}
			font := invoke(gdi, "CreateFontW", 0-px(14), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(str("Microsoft YaHei UI"))))
			prev := invoke(gdi, "SelectObject", dc, font)
			invoke(gdi, "SetTextColor", dc, rgb(0xb43235))
			invoke(user, "DrawTextW", dc, uintptr(unsafe.Pointer(str(note))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x810)
			invoke(gdi, "SelectObject", dc, prev)
			invoke(gdi, "DeleteObject", font)
		} else {
			label("请先把第一副耳机设为系统默认输出，再勾选其他耳机。", 26, 386, 458, 25, 14, 400, muted, false)
			label("开始前请调低各设备音量。蓝牙耳机可能有延迟差。", 26, 411, 458, 25, 14, 400, muted, false)
		}
		box(26, 454, 458, 1, 0, border, border)
		n := len(chosen())
		label(fmt.Sprintf("已选 %d 台设备", n), 26, 475, 230, 27, 17, 600, ink, false)
		hint := "至少选择两台"
		btn := "开始同听"
		bc := muted
		if n >= 2 {
			hint = "可以开始同听"
			bc = teal
		}
		if done != nil {
			btn = "停止同听"
			bc = ink
			hint = "正在连接设备"
			if active {
				hint = "正在共享系统声音"
			}
		}
		label(hint, 26, 502, 240, 24, 13, 400, muted, false)
		box(322, 477, 162, 48, 13, bc, bc)
		label(btn, 322, 477, 162, 48, 16, 600, white, true)
	}
	invoke(gdi, "BitBlt", screen, 0, 0, px(W), px(H), dc, 0, 0, 0xCC0020)
	invoke(gdi, "SelectObject", dc, old)
	invoke(gdi, "DeleteObject", bitmap)
	invoke(gdi, "DeleteDC", dc)
	invoke(user, "EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
}
func page(delta int) {
	if split {
		appPage(delta)
		return
	}
	if first+delta >= 0 && first+delta < len(list) {
		first += delta
		focus = max(1, first)
		redraw()
	}
}
func wnd(h, m, w, l uintptr) uintptr {
	if taskbarCreated != 0 && m == taskbarCreated && hwnd != 0 {
		installTray()
		if !trayVisible {
			invoke(user, "ShowWindow", hwnd, 5)
		}
		return 0
	}
	switch m {
	case trayEvent:
		switch l {
		case 0x202:
			showPanel()
		case 0x205:
			trayMenu()
		}
		return 0
	case reopen:
		showPanel()
		return 0
	case 0x10:
		if trayVisible {
			invoke(user, "ShowWindow", h, 0)
			return 0
		}
	case 0x112:
		if w&0xfff0 == 0xf020 && trayVisible {
			invoke(user, "ShowWindow", h, 0)
			return 0
		}

	case 0x0f:
		if hwnd != 0 {
			draw()
			return 0
		}
	case 0x14:
		return 1
	case 0x113:
		update()
		return 0
	case 0x202:
		x, y := int(int16(l))*96/dpi, int(int16(l>>16))*96/dpi
		if x < 26 || x > 484 {
			return 0
		}
		if split {
			splitClick(x, y)
			return 0
		}
		switch {
		case x >= 354 && y >= 32 && y <= 72 && done == nil:
			split = true
			refreshApps()
			redraw()
		case y >= 101 && y < 136:
			if x >= 427 && done == nil {
				refresh()
				redraw()
			} else if x >= 215 && x < 280 {
				page(-3)
			} else if x >= 342 && x < 407 {
				page(3)
			}
		case y >= 145 && y < 371 && (y-145)%76 < 68:
			i := first + (y-145)/76
			if done == nil && i > 0 && i < len(list) && selected[list[i].id] && x >= 322 && x <= 426 {
				id := list[i].id
				if mode := popup(modeNames, modes[id]); mode >= 0 && mode < len(modeNames) {
					modes[id] = mode
					redraw()
				}
			} else {
				toggle(i)
			}
		case x >= 322 && y >= 477 && y <= 525:
			action()
		}
		return 0
	case 0x20a:
		if int16(w>>16) > 0 {
			page(-3)
		} else {
			page(3)
		}
		return 0
	case 0x100:
		if l&(1<<30) != 0 {
			return 0
		}
		if split {
			switch w {
			case 27:
				split = false
				refresh()
				redraw()
			case 116:
				refreshApps()
				redraw()
			case 38:
				page(-3)
			case 40:
				page(3)
			}
			return 0
		}
		switch w {
		case 13:
			action()
		case 32:
			toggle(focus)
		case 116:
			if done == nil {
				refresh()
				redraw()
			}
		case 38, 40:
			if w == 38 {
				focus--
			} else {
				focus++
			}
			focus = max(1, min(len(list)-1, focus))
			first = focus / 3 * 3
			redraw()
		}
		return 0
	case 2:
		if trayVisible {
			notify(2)
			trayVisible = false
		}
		if done != nil {
			if !stopping {
				close(stop)
			}
			<-done
		}
		invoke(user, "PostQuitMessage", 0)
		return 0
	}
	return invoke(user, "DefWindowProcW", h, m, w, l)
}
func main() {
	runtime.LockOSThread()
	mutex, err := windows.CreateMutex(nil, false, str("Local\\TongTing.Output.v1"))
	if err == windows.ERROR_ALREADY_EXISTS {
		if !trayStart() {
			other := invoke(user, "FindWindowW", uintptr(unsafe.Pointer(str("TongTingAudio"))), 0)
			if other != 0 {
				invoke(user, "PostMessageW", other, reopen, 0, 0)
			}
		}
		return
	}
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	invoke(user, "SetProcessDPIAware")
	hdc := invoke(user, "GetDC", 0)
	dpi = int(invoke(gdi, "GetDeviceCaps", hdc, 88))
	invoke(user, "ReleaseDC", 0, hdc)
	if dpi < 96 {
		dpi = 96
	}
	var work rect
	if invoke(user, "SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&work)), 0) == 0 {
		work.right = int32(invoke(user, "GetSystemMetrics", 0))
		work.bottom = int32(invoke(user, "GetSystemMetrics", 1))
	}
	dpi = min(dpi, max(72, int(work.bottom-work.top-60)*96/H), max(72, int(work.right-work.left-20)*96/W))
	if err := windows.CoInitializeEx(0, 2); err != nil {
		panic(err)
	}
	defer windows.CoUninitialize()
	if !trayStart() {
		refresh()
	}
	instance := invoke(kernel, "GetModuleHandleW", 0)
	appIcon = invoke(user, "LoadIconW", instance, 2)
	if appIcon == 0 {
		appIcon = invoke(user, "LoadIconW", 0, 32512)
	}
	taskbarCreated = invoke(user, "RegisterWindowMessageW", uintptr(unsafe.Pointer(str("TaskbarCreated"))))
	cls := class{proc: syscall.NewCallback(wnd), instance: instance, icon: appIcon, cursor: invoke(user, "LoadCursorW", 0, 32512), name: str("TongTingAudio")}
	if invoke(user, "RegisterClassW", uintptr(unsafe.Pointer(&cls))) == 0 {
		panic("注册窗口失败")
	}
	style := uintptr(0xca0000)
	rc := rect{0, 0, int32(px(W)), int32(px(H))}
	invoke(user, "AdjustWindowRect", uintptr(unsafe.Pointer(&rc)), style, 0)
	width, height := uintptr(rc.right-rc.left), uintptr(rc.bottom-rc.top)
	x := uintptr(int(work.left) + max(0, int(work.right-work.left)-int(width)-int(px(12))))
	y := uintptr(int(work.top) + max(0, int(work.bottom-work.top)-int(height)-int(px(12))))
	hwnd = invoke(user, "CreateWindowExW", 0, uintptr(unsafe.Pointer(cls.name)), uintptr(unsafe.Pointer(str("同听"))), style, x, y, width, height, 0, 0, instance, 0)
	if hwnd == 0 {
		panic("创建窗口失败")
	}
	installTray()
	if !trayStart() || !trayVisible {
		if trayStart() {
			refresh()
		}
		invoke(user, "ShowWindow", hwnd, 5)
	}
	var msg message
	for int32(invoke(user, "GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		invoke(user, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		invoke(user, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
}

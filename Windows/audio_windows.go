package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var ole = windows.NewLazySystemDLL("ole32.dll")

func guid(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

var (
	enumerator = guid("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iidEnum    = guid("A95664D2-9614-4F35-A746-DE8DB63617E6")
	iidAudio   = guid("1CB9AD4C-DBFA-4C32-B178-C2F568A703B2")
	iidCapture = guid("C8ADBD64-E71E-48A0-A4DE-185C395CD317")
	iidRender  = guid("F294ACFC-3146-4483-A7BF-ADDCA7C260E2")
)

type object struct{ vt *[28]uintptr }

func hr(code uintptr) error {
	if int32(code) < 0 {
		return fmt.Errorf("音频服务错误 0x%08X", uint32(code))
	}
	return nil
}

//go:uintptrescapes
func (o *object) call(i int, args ...uintptr) error {
	var params [8]uintptr
	params[0] = uintptr(unsafe.Pointer(o))
	copy(params[1:], args)
	r, _, _ := syscall.SyscallN(o.vt[i], params[:len(args)+1]...)
	runtime.KeepAlive(o)
	return hr(r)
}
func (o *object) release() { o.call(2) }
func newEnum() (*object, error) {
	var e *object
	r, _, _ := ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(enumerator)), 0, 1, uintptr(unsafe.Pointer(iidEnum)), uintptr(unsafe.Pointer(&e)))
	return e, hr(r)
}

type device struct{ id, name, detail string }

func idOf(d *object) (string, error) {
	var p *uint16
	if err := d.call(5, uintptr(unsafe.Pointer(&p))); err != nil {
		return "", err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p), nil
}
func defaultID(e *object) (string, error) {
	var d *object
	if err := e.call(4, 0, 0, uintptr(unsafe.Pointer(&d))); err != nil {
		return "", fmt.Errorf("请先设置系统默认输出设备")
	}
	defer d.release()
	return idOf(d)
}

var friendly = struct {
	key windows.GUID
	id  uint32
}{*guid("A45C254E-DF1C-4EFD-8020-67D146A850E0"), 14}

func nameOf(d *object) string {
	var props *object
	if d.call(4, 0, uintptr(unsafe.Pointer(&props))) != nil {
		return ""
	}
	defer props.release()
	var v struct {
		kind     uint16
		reserved [3]uint16
		str      *uint16
		extra    uintptr
	}
	if props.call(5, uintptr(unsafe.Pointer(&friendly)), uintptr(unsafe.Pointer(&v))) != nil {
		return ""
	}
	defer ole.NewProc("PropVariantClear").Call(uintptr(unsafe.Pointer(&v)))
	if v.kind != 31 || v.str == nil {
		return ""
	}
	return windows.UTF16PtrToString(v.str)
}
func devices() ([]device, error) {
	e, err := newEnum()
	if err != nil {
		return nil, err
	}
	defer e.release()
	primary, err := defaultID(e)
	if err != nil {
		return nil, err
	}
	var collection *object
	if err = e.call(3, 0, 1, uintptr(unsafe.Pointer(&collection))); err != nil {
		return nil, err
	}
	defer collection.release()
	var count uint32
	if err = collection.call(3, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	var result []device
	for i := uint32(0); i < count; i++ {
		var d *object
		if collection.call(4, uintptr(i), uintptr(unsafe.Pointer(&d))) != nil {
			continue
		}
		id, err := idOf(d)
		name := nameOf(d)
		d.release()
		if err != nil {
			continue
		}
		if name == "" {
			name = fmt.Sprintf("音频输出 %d", i+1)
		}
		info := device{id: id, name: name}
		if ac, err := client(e, id); err == nil {
			var f *format
			if ac.call(8, uintptr(unsafe.Pointer(&f))) == nil && f != nil {
				info.detail = fmt.Sprintf("  ·  %d 声道  ·  %g kHz", f.channels, float64(f.rate)/1000)
				windows.CoTaskMemFree(unsafe.Pointer(f))
			}
			ac.release()
		}
		if id == primary {
			result = append([]device{info}, result...)
		} else {
			result = append(result, info)
		}
	}
	if len(result) == 0 || result[0].id != primary {
		return nil, fmt.Errorf("找不到默认设备，请刷新")
	}
	return result, nil
}

type format struct {
	tag, channels      uint16
	rate, bytes        uint32
	width, bits, extra uint16
}

func client(e *object, id string) (*object, error) {
	var d, ac *object
	p, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return nil, err
	}
	if err = e.call(5, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&d))); err != nil {
		return nil, err
	}
	defer d.release()
	err = d.call(3, uintptr(unsafe.Pointer(iidAudio)), 1, 0, uintptr(unsafe.Pointer(&ac)))
	return ac, err
}

type sink struct {
	mode       int
	ac, render *object
	capacity   uint32
	q          *fifo
	name       string
}

func (s *sink) write(p []byte, n int) error {
	var padding uint32
	if err := s.ac.call(6, uintptr(unsafe.Pointer(&padding))); err != nil {
		return err
	}
	if padding > s.capacity {
		return fmt.Errorf("设备缓冲区异常")
	}
	if n > 0 {
		s.q.add(p, n, int(padding))
	}
	if s.q.frames() == 0 {
		return nil
	}
	if padding == 0 {
		// Re-prime after a quiet period, without looping stale audio.
		lead := min(s.q.rate/40, int(s.capacity)/2)
		var dest *byte
		if err := s.render.call(3, uintptr(lead), uintptr(unsafe.Pointer(&dest))); err != nil {
			return err
		}
		if err := s.render.call(4, uintptr(lead), 2); err != nil {
			return err
		}
		padding = uint32(lead)
	}
	take := min(s.q.frames(), int(s.capacity-padding))
	if take == 0 {
		return nil
	}
	var dest *byte
	if err := s.render.call(3, uintptr(take), uintptr(unsafe.Pointer(&dest))); err != nil {
		return err
	}
	buf := unsafe.Slice(dest, take*s.q.width)
	copy(buf, s.q.data)
	channels(buf, s.mode)
	if err := s.render.call(4, uintptr(take), 0); err != nil {
		return err
	}
	s.q.consume(take)
	return nil
}
func capture(cap *object, sinks []*sink, width int) error {
	for packets := 0; packets < 32; packets++ {
		var n, flags uint32
		var data *byte
		if err := cap.call(5, uintptr(unsafe.Pointer(&n))); err != nil {
			return err
		}
		if n == 0 {
			break
		}
		if err := cap.call(3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&flags)), 0, 0); err != nil {
			return err
		}
		if n == 0 {
			break
		}
		var p []byte
		if flags&2 == 0 && data != nil {
			p = unsafe.Slice(data, int(n)*width)
		}
		var problem error
		for _, s := range sinks {
			if err := s.write(p, int(n)); err != nil {
				problem = fmt.Errorf("%s 播放失败，%w", s.name, err)
				break
			}
		}
		if err := cap.call(4, uintptr(n)); err != nil {
			return err
		}
		if problem != nil {
			return problem
		}
	}
	for _, s := range sinks {
		if s.q.frames() > 0 {
			if err := s.write(nil, 0); err != nil {
				return err
			}
		}
	}
	return nil
}
func mirror(list []device, stop <-chan struct{}, ready chan<- struct{}) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, 0); err != nil {
		return err
	}
	defer windows.CoUninitialize()
	e, err := newEnum()
	if err != nil {
		return err
	}
	defer e.release()
	check := func() error {
		id, err := defaultID(e)
		if err != nil {
			return err
		}
		if id != list[0].id {
			return fmt.Errorf("系统默认输出已改变，请重新选择设备。")
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	src, err := client(e, list[0].id)
	if err != nil {
		return err
	}
	defer src.release()
	var f *format
	if err = src.call(8, uintptr(unsafe.Pointer(&f))); err != nil {
		return err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(f))
	if f.rate < 8000 || f.rate > 768000 || f.width == 0 || f.width > 256 {
		return fmt.Errorf("不支持此设备的音频格式")
	}
	// Shared-mode WASAPI loopback, 100ms capacity. Format includes the
	// original WAVEFORMATEXTENSIBLE tail allocated by GetMixFormat.
	if err = src.call(3, 0, 0x20000, 1000000, 0, uintptr(unsafe.Pointer(f)), 0); err != nil {
		return err
	}
	var cap *object
	if err = src.call(14, uintptr(unsafe.Pointer(iidCapture)), uintptr(unsafe.Pointer(&cap))); err != nil {
		return err
	}
	defer cap.release()
	var sinks []*sink
	for _, d := range list[1:] {
		if d.id == list[0].id {
			return fmt.Errorf("请勿重复选择默认设备")
		}
		ac, err := client(e, d.id)
		if err != nil {
			return err
		}
		defer ac.release()
		// AUTOCONVERTPCM | SRC_DEFAULT_QUALITY handles different rates/layouts.
		if err = ac.call(3, 0, 0x88000000, 1000000, 0, uintptr(unsafe.Pointer(f)), 0); err != nil {
			return fmt.Errorf("无法打开 %s，%w", d.name, err)
		}
		mode := modes[d.id]
		if mode != 0 {
			isFloat := f.tag == 3 || (f.tag == 0xfffe && f.extra >= 22 && *(*uint32)(unsafe.Add(unsafe.Pointer(f), 24)) == 3)
			if !isFloat || f.bits != 32 || f.width != 8 || f.channels != 2 {
				return fmt.Errorf("自定义声道需要默认输出为双声道浮点格式。请选择立体声原样转播。")
			}
		}
		s := &sink{mode: mode, ac: ac, name: d.name, q: newFIFO(int(f.rate), int(f.width))}
		if err = ac.call(4, uintptr(unsafe.Pointer(&s.capacity))); err != nil {
			return err
		}
		if err = ac.call(14, uintptr(unsafe.Pointer(iidRender)), uintptr(unsafe.Pointer(&s.render))); err != nil {
			return err
		}
		defer s.render.release()
		if err = ac.call(10); err != nil {
			return err
		}
		defer ac.call(11)
		sinks = append(sinks, s)
	}
	if err = src.call(10); err != nil {
		return err
	}
	defer src.call(11)
	close(ready)
	pump := time.NewTicker(4 * time.Millisecond)
	defer pump.Stop()
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-poll.C:
			if err = check(); err != nil {
				return err
			}
			for _, s := range sinks {
				var n uint32
				if err = s.ac.call(6, uintptr(unsafe.Pointer(&n))); err != nil {
					return fmt.Errorf("%s 已断开，请重新连接。", s.name)
				}
			}
		case <-pump.C:
			if err = capture(cap, sinks, int(f.width)); err != nil {
				return err
			}
		}
	}
}

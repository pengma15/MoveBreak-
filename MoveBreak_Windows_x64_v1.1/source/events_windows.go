//go:build windows && amd64

package main

import (
	"syscall"
	"unsafe"
)

type iconData struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	infoTitle           [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloonIcon         uintptr
}

// Old-format tray callback is intentional, since it covers both left click
// and the legacy right-click menu without relying on a shell version query.
func trayOp(op uintptr) bool {
	d := iconData{hwnd: window.hwnd, id: 1, flags: 7, callback: WM_TRAY, icon: smallIcon}
	d.size = uint32(unsafe.Sizeof(d))
	copy(d.tip[:], syscall.StringToUTF16("动一动  ·  "+a.state()+"\n"+names[a.Phase]+"   "+clock(a.Left)))
	ok, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
	return ok != 0
}
func updateTray(recreate bool) {
	if quitting {
		return
	}
	if recreate || a.tray {
		if recreate {
			a.tray = trayOp(0) || trayOp(1)
		} else if !trayOp(1) {
			a.tray = trayOp(0)
		}
		if !a.tray {
			if !window.visible {
				openMain()
			}
			window.refresh()
		}
	}
}
func trayMenu() {
	menu, _, _ := user.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	appendItem := user.NewProc("AppendMenuW")
	add := func(cmd uintptr, s string) { appendItem.Call(menu, 0, cmd, uintptr(unsafe.Pointer(u(s)))) }
	add(100, "显示主窗口")
	appendItem.Call(menu, 0x800, 0, 0)
	add(uintptr(toggle), a.toggleTitle())
	add(uintptr(next), "下一项  ·  "+names[(a.Phase+1)%3])
	add(uintptr(reset), "重置")
	appendItem.Call(menu, 0x800, 0, 0)
	voice := "开启提示音"
	if a.sound {
		voice = "关闭提示音"
	}
	add(uintptr(sound), voice)
	mode := "切换为智能计时"
	if a.idleMinutes > 0 {
		mode = "切换为连续计时"
	}
	add(uintptr(smartToggle), mode)
	add(uintptr(settings), "计时设置")
	appendItem.Call(menu, 0x800, 0, 0)
	add(uintptr(quit), "退出程序")
	var p point
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	foreground.Call(window.hwnd)
	result, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x0102, uintptr(p.x), uintptr(p.y), 0, window.hwnd, 0)
	user.NewProc("PostMessageW").Call(window.hwnd, 0, 0, 0)
	switch result {
	case 100:
		openMain()
	case uintptr(settings):
		openMain()
		if !a.settings {
			run(settings)
		}
	default:
		run(action(result))
	}
}

func (s *surface) changeCursor() {
	if s.hover != nothing {
		setCursor.Call(hand)
	} else {
		setCursor.Call(arrow)
	}
}
func (s *surface) mouse(msg, l uintptr) {
	x, y := s.xy(int(int16(l)), int(int16(l>>16)))
	id := s.at(x, y)
	switch msg {
	case 0x200: // WM_MOUSEMOVE
		if !s.mouseIn {
			tm := track{flags: 2, hwnd: s.hwnd}
			tm.size = uint32(unsafe.Sizeof(tm))
			user.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&tm)))
			s.mouseIn = true
		}
		if id != s.hover {
			s.hover = id
			s.refresh()
		}
		s.changeCursor()
	case 0x201:
		s.down = id
		s.focus = nothing
		if id != nothing {
			user.NewProc("SetCapture").Call(s.hwnd)
		}
		s.refresh()
	case 0x202:
		press := s.down
		s.down = nothing
		if press != nothing {
			user.NewProc("ReleaseCapture").Call()
		}
		if id == press && press != nothing {
			run(id)
		}
		if !quitting {
			s.refresh()
		}
	case 0x215: // WM_CAPTURECHANGED
		s.down = nothing
		s.refresh()
	case 0x2a3:
		s.hover = nothing
		s.mouseIn = false
		s.refresh()
	}
}
func (s *surface) tab() {
	shift, _, _ := user.NewProc("GetKeyState").Call(0x10)
	backwards := shift&0x8000 != 0
	n := len(s.hits)
	if n == 0 {
		return
	}
	i := -1
	for j, h := range s.hits {
		if h.id == s.focus {
			i = j
			break
		}
	}
	if backwards {
		if i < 0 {
			i = 0
		}
		i = (i + n - 1) % n
	} else {
		i = (i + 1) % n
	}
	s.focus = s.hits[i].id
	a.field = -1
	a.entry = ""
	if s.focus >= field0 && s.focus <= field2 {
		a.field = int(s.focus - field0)
	}
	s.refresh()
}
func (s *surface) key(key int, repeated bool) bool {
	switch key {
	case 27:
		if !repeated {
			if a.settings {
				run(cancel)
			} else {
				hideMain()
			}
		}
	case 9:
		s.tab()
	case 13, 32:
		if repeated {
			return true
		}
		if s.focus != nothing && (s.focus < field0 || s.focus > field2) {
			run(s.focus)
		} else if a.settings {
			run(save)
		} else {
			run(toggle)
		}
	default:
		if a.settings && a.field >= 0 {
			if key >= 0x60 && key <= 0x69 {
				key = key - 0x60 + '0'
			}
			if key == 0x26 || key == 0x28 {
				delta := 1
				if key == 0x28 {
					delta = -1
				}
				a.draft[a.field] = max(1, min(maxMinutes, a.draft[a.field]+delta))
				a.entry = ""
			} else {
				a.editKey(key)
			}
			s.refresh()
		} else {
			return false
		}
	}
	return true
}

func wndProc(hwnd, msg, w, l uintptr) uintptr {
	var s *surface
	if window != nil && hwnd == window.hwnd {
		s = window
	} else if pop != nil && hwnd == pop.hwnd {
		s = pop
	}
	if s == nil || quitting {
		value, _, _ := defWindow.Call(hwnd, msg, w, l)
		return value
	}
	if taskbarCreated != 0 && msg == taskbarCreated && s == window {
		updateTray(true)
		s.refresh()
		return 0
	}
	switch msg {
	case 0x0f:
		s.paint()
		return 0
	case 0x14:
		return 1
	case 0x05: // WM_SIZE
		if s == window && w == 1 && a.tray {
			hideMain()
			return 0
		}
		if s == window && w == 0 {
			s.visible = true
		}
	case 0x0112: // WM_SYSCOMMAND
		if s == window && w&0xfff0 == 0xf020 && a.tray {
			hideMain()
			return 0
		}
	case 0x10: // WM_CLOSE
		if s == pop {
			run(dismiss)
		} else if a.tray {
			hideMain()
		} else {
			run(quit)
		}
		return 0
	case 0x02:
		if s == window {
			quitting = true
			user.NewProc("KillTimer").Call(hwnd, 1)
			if registered {
				wts.NewProc("WTSUnRegisterSessionNotification").Call(hwnd)
			}
			if a.tray {
				trayOp(2)
			}
			if pop != nil {
				user.NewProc("DestroyWindow").Call(pop.hwnd)
			}
			user.NewProc("PostQuitMessage").Call(0)
		}
		return 0
	case 0x113:
		if s == window && w == 1 {
			pulse()
			return 0
		}
	case 0x0218: // WM_POWERBROADCAST
		if s == window {
			if w == 4 {
				systemPause(false, true)
			}
			if w == 7 || w == 18 {
				systemPause(false, false)
			}
		}
		return 1
	case 0x02b1:
		if s == window && (w == 7 || w == 8) {
			systemPause(true, w == 7)
		}
		return 0
	case WM_OPEN:
		openMain()
		return 0
	case WM_TRAY:
		switch l & 0xffff {
		case 0x202, 0x203, 0x400, 0x401:
			openMain()
		case 0x205, 0x7b:
			trayMenu()
		}
		return 0
	case 0x21:
		if s == pop {
			return 3
		} // MA_NOACTIVATE
	case 0x20:
		if l&0xffff == 1 {
			s.changeCursor()
			return 1
		}
	case 0x200, 0x201, 0x202, 0x215, 0x2a3:
		s.mouse(msg, l)
		return 0
	case 0x100:
		if s == window && s.key(int(w), l&(1<<30) != 0) {
			return 0
		}
	}
	value, _, _ := defWindow.Call(hwnd, msg, w, l)
	return value
}

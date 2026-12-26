//go:build windows && amd64

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// All window handles, timers and GDI objects live on the one message thread.
var (
	kernel       = syscall.NewLazyDLL("kernel32.dll")
	user         = systemLibrary("user32.dll")
	gdi          = systemLibrary("gdi32.dll")
	shell        = systemLibrary("shell32.dll")
	wts          = systemLibrary("wtsapi32.dll")
	createWindow = user.NewProc("CreateWindowExW")
	defWindow    = user.NewProc("DefWindowProcW")
	drawText     = user.NewProc("DrawTextW")
	setColor     = gdi.NewProc("SetTextColor")
	selectObj    = gdi.NewProc("SelectObject")
	deleteObj    = gdi.NewProc("DeleteObject")
	invalidate   = user.NewProc("InvalidateRect")
	setCursor    = user.NewProc("SetCursor")
	showWindow   = user.NewProc("ShowWindow")
	foreground   = user.NewProc("SetForegroundWindow")
	notifyIcon   = shell.NewProc("Shell_NotifyIconW")
	lastInput    = user.NewProc("GetLastInputInfo")
	ticks64      = kernel.NewProc("GetTickCount64")

	arrow, hand, instance, icon, smallIcon, taskbarCreated uintptr
	window, pop                                            *surface
	a                                                      *app
	file                                                   string
	registered, quitting                                   bool
	shown                                                  *notice
	callback                                               syscall.Handle
)

// Resolve optional components by absolute path from the system directory.
func systemLibrary(name string) *syscall.LazyDLL {
	var dir [1024]uint16
	n, _, _ := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		panic("Windows system directory unavailable")
	}
	return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(dir[:n]), name))
}

func u(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

const (
	cls      = "MoveBreak.Window.014C2"
	popupCls = "MoveBreak.Notice.014C2"
	style    = 0x00ca0000
	WM_TRAY  = 0x8000 + 22
	WM_OPEN  = 0x8000 + 23
)

type point struct{ x, y int32 }
type rect struct{ l, t, r, b int32 }
type message struct {
	hwnd    uintptr
	msg     uint32
	w, l    uintptr
	ms      uint32
	cursor  point
	private uint32
}
type windowClass struct {
	size, style                           uint32
	proc                                  uintptr
	classExtra, windowExtra               int32
	hinstance, hicon, hcursor, background uintptr
	menu, name                            *uint16
	small                                 uintptr
}
type paintStruct struct {
	dc                   uintptr
	erase                int32
	area                 rect
	restore, incremental int32
	reserved             [32]byte
}
type bitmapInfo struct {
	size               uint32
	width, height      int32
	planes, bits       uint16
	compression, bytes uint32
	x, y               int32
	used, important    uint32
}
type monitorInfo struct {
	size         uint32
	screen, work rect
	flags        uint32
}
type track struct {
	size, flags uint32
	hwnd        uintptr
	ms          uint32
}
type fontKey struct {
	height, weight int
	latin          bool
}
type surface struct {
	hwnd uintptr
	*canvas
	dc, bm, old uintptr
	fonts       map[fontKey]uintptr
	visible     bool
	mouseIn     bool
}

// Compile-time checks of the Windows x64 structure layouts.
var (
	_ [80]byte  = [unsafe.Sizeof(windowClass{})]byte{}
	_ [72]byte  = [unsafe.Sizeof(paintStruct{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(bitmapInfo{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(monitorInfo{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(message{})]byte{}
	_ [24]byte  = [unsafe.Sizeof(track{})]byte{}
	_ [976]byte = [unsafe.Sizeof(iconData{})]byte{}
)

func workRect(hwnd uintptr) rect {
	var m monitorInfo
	m.size = uint32(unsafe.Sizeof(m))
	mon, _, _ := user.NewProc("MonitorFromWindow").Call(hwnd, 2)
	if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&m))); ok != 0 {
		return m.work
	}
	r := rect{0, 0, 1024, 720}
	user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&r)), 0)
	return r
}
func clientScale(bounds rect) float64 {
	dc, _, _ := user.NewProc("GetDC").Call(0)
	dpi, _, _ := gdi.NewProc("GetDeviceCaps").Call(dc, 88)
	user.NewProc("ReleaseDC").Call(0, dc)
	scale := max(1., float64(dpi)/96)
	return max(.65, min(scale, float64(bounds.b-bounds.t)/(mainH+66), float64(bounds.r-bounds.l)/(mainW+24)))
}
func localText(zh, en string) string {
	if a == nil {
		return en
	}
	return a.tr(zh, en)
}

func showError(msg string) {
	user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(u(msg))), uintptr(unsafe.Pointer(u(a.windowTitle()))), 0x10)
}
func register(name string, popup bool) bool {
	wc := windowClass{proc: uintptr(callback), hinstance: instance, hicon: icon, hcursor: arrow, name: u(name), small: smallIcon}
	wc.size = uint32(unsafe.Sizeof(wc))
	if popup {
		wc.style = 0x20000
	} // CS_DROPSHADOW
	ret, _, _ := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	return ret != 0
}

func newSurface(popup bool, bounds rect, scale float64) *surface {
	w, h, class, ex, st := mainW, mainH, cls, uintptr(0), uintptr(style)
	if popup {
		w, h, class, ex, st = noteW, noteH, popupCls, 0x08000088, 0x80000000
	}
	s := &surface{canvas: canvasFor(w, h, scale), fonts: make(map[fontKey]uintptr)}
	width, height := s.Bounds().Dx(), s.Bounds().Dy()
	r := rect{0, 0, int32(width), int32(height)}
	user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), st, 0, ex)
	ww, wh := r.r-r.l, r.b-r.t
	x := bounds.l + (bounds.r-bounds.l-ww)/2
	y := bounds.t + (bounds.b-bounds.t-wh)/2
	s.hwnd, _, _ = createWindow.Call(ex, uintptr(unsafe.Pointer(u(class))), uintptr(unsafe.Pointer(u(a.windowTitle()))), st,
		uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, instance, 0)
	if s.hwnd == 0 {
		return nil
	}
	dc, _, _ := user.NewProc("GetDC").Call(s.hwnd)
	s.dc, _, _ = gdi.NewProc("CreateCompatibleDC").Call(dc)
	s.bm, _, _ = gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(width), uintptr(height))
	user.NewProc("ReleaseDC").Call(s.hwnd, dc)
	if s.dc == 0 || s.bm == 0 {
		return nil
	}
	s.old, _, _ = selectObj.Call(s.dc, s.bm)
	gdi.NewProc("SetBkMode").Call(s.dc, 1)
	return s
}
func (s *surface) close() {
	if s == nil {
		return
	}
	selectObj.Call(s.dc, s.old)
	deleteObj.Call(s.bm)
	gdi.NewProc("DeleteDC").Call(s.dc)
	for _, font := range s.fonts {
		deleteObj.Call(font)
	}
}
func (s *surface) refresh() {
	if s.visible {
		invalidate.Call(s.hwnd, 0, 0)
	}
}
func (s *surface) font(l label) uintptr {
	// Choose the font per text run, including the Chinese control on the
	// English dashboard. A language switch must not reuse the wrong typeface.
	latin := true
	for _, r := range l.value {
		if r > 0x2fff {
			latin = false
			break
		}
	}
	k := fontKey{s.px(l.size), l.weight, latin}
	if f, ok := s.fonts[k]; ok {
		return f
	}
	name := "Microsoft YaHei UI"
	if k.latin {
		name = "Segoe UI"
	}
	f, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-k.height), 0, 0, 0, uintptr(k.weight),
		0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u(name))))
	s.fonts[k] = f
	return f
}
func (s *surface) paint() {
	var ps paintStruct
	dc, _, _ := user.NewProc("BeginPaint").Call(s.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer user.NewProc("EndPaint").Call(s.hwnd, uintptr(unsafe.Pointer(&ps)))
	if s == window {
		s.mainView(a, time.Now())
	} else {
		s.notification(a.notice, a)
	}
	w, h := s.Bounds().Dx(), s.Bounds().Dy()
	bmi := bitmapInfo{size: 40, width: int32(w), height: -int32(h), planes: 1, bits: 32}
	gdi.NewProc("SetDIBitsToDevice").Call(s.dc, 0, 0, uintptr(w), uintptr(h), 0, 0, 0, uintptr(h),
		uintptr(unsafe.Pointer(&s.Pix[0])), uintptr(unsafe.Pointer(&bmi)), 0)
	for _, l := range s.labels {
		r := rect{int32(s.px(l.x)), int32(s.px(l.y)), int32(s.px(l.x + l.w)), int32(s.px(l.y + l.h))}
		old, _, _ := selectObj.Call(s.dc, s.font(l))
		setColor.Call(s.dc, uintptr(l.fg.ref()))
		drawText.Call(s.dc, uintptr(unsafe.Pointer(u(l.value))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(0x824|l.align))
		selectObj.Call(s.dc, old)
	}
	gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(w), uintptr(h), s.dc, 0, 0, 0x00cc0020)
}
func openMain() {
	if enabled, err := loginStatus(); err == nil {
		a.login = enabled
	}
	window.visible = true
	showWindow.Call(window.hwnd, 9) // SW_RESTORE also recovers a minimized window
	foreground.Call(window.hwnd)
	window.refresh()
}
func hideMain() {
	if a.tray {
		window.visible = false
		showWindow.Call(window.hwnd, 0)
	} else {
		showWindow.Call(window.hwnd, 6)
	}
}
func syncNotice() {
	n := a.notice
	if n == shown {
		if n != nil {
			pop.refresh()
		}
		return
	}
	shown = n
	if n == nil {
		pop.visible = false
		showWindow.Call(pop.hwnd, 0)
		return
	}
	active, _, _ := user.NewProc("GetForegroundWindow").Call()
	bounds := workRect(active)
	w, h := pop.Bounds().Dx(), pop.Bounds().Dy()
	x, y := int(bounds.r)-w-pop.px(18), int(bounds.b)-h-pop.px(18)
	pop.hover = nothing
	pop.down = nothing
	pop.visible = true
	user.NewProc("SetWindowPos").Call(pop.hwnd, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x0050)
	pop.refresh()
	user.NewProc("UpdateWindow").Call(pop.hwnd)
	if a.sound {
		user.NewProc("MessageBeep").Call(0x40)
	}
}
func run(id action) {
	if id == nothing {
		return
	}
	if id == quit {
		user.NewProc("DestroyWindow").Call(window.hwnd)
		return
	}
	if id == loginToggle {
		want := !a.login
		if err := setLogin(want); err != nil {
			showError(a.tr("未能更改登录自启。\n", "Could not change Start at sign-in.\n") + err.Error())
		} else if status, err := loginStatus(); err != nil || status != want {
			showError(a.tr("无法确认登录自启状态，请检查当前用户的启动文件夹。", "Could not verify Start at sign-in. Please check your Windows Startup folder."))
		} else {
			a.login = status
		}
		window.refresh()
		return
	}
	before := a.settings
	a.act(id, time.Now())
	if id == languageToggle {
		for _, view := range []*surface{window, pop} {
			user.NewProc("SetWindowTextW").Call(view.hwnd, uintptr(unsafe.Pointer(u(a.windowTitle()))))
		}
	}
	if a.dirtyPrefs {
		a.dirtyPrefs = false
		if file == "" || a.prefs().save(file) != nil {
			showError(a.tr("设置已生效，但无法保存。下次启动时将使用上次保存的设置。", "Your changes are active for this session. MoveBreak could not save them for the next launch."))
		}
	}
	if before != a.settings {
		window.focus = nothing
		window.hover = nothing
	}
	window.refresh()
	syncNotice()
	updateTray(false)
}

// Query just the age of the current Windows session's last input.
// There are no keyboard hooks, mouse hooks or OS-wide input listeners.
func idleDuration() time.Duration {
	var last struct{ Size, Stamp uint32 }
	last.Size = uint32(unsafe.Sizeof(last))
	if ok, _, _ := lastInput.Call(uintptr(unsafe.Pointer(&last))); ok == 0 {
		return -1
	}
	now, _, _ := ticks64.Call()
	return elapsedInput(uint32(now), last.Stamp)
}

func pulse() {
	now := time.Now()
	before, prev, state := seconds(a.Left), a.notice, a.state()
	if a.idleMinutes > 0 && !a.locked && !a.asleep && (a.Running || a.waiting || !a.awaySince.IsZero()) {
		a.observe(now, idleDuration())
	}
	changed := a.tick(now)
	if prev != a.notice {
		syncNotice()
	}
	if before != seconds(a.Left) || changed || state != a.state() {
		if !a.settings {
			window.refresh()
		}
		updateTray(false)
	}
}
func systemPause(lock, on bool) {
	a.systemPause(lock, on, time.Now())
	syncNotice()
	window.refresh()
	updateTray(false)
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	fromLogin := len(os.Args) == 2 && os.Args[1] == loginArgument
	find := user.NewProc("FindWindowW")
	if existing, _, _ := find.Call(uintptr(unsafe.Pointer(u(cls))), 0); existing != 0 {
		if !fromLogin {
			user.NewProc("PostMessageW").Call(existing, WM_OPEN, 0, 0)
		}
		return
	}
	if dir, err := os.UserConfigDir(); err == nil {
		file = filepath.Join(dir, "MoveBreak", "settings.json")
	}
	lang, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call()
	a = newApp(loadUserPreferences(file, uint16(lang)))
	for _, previous := range []string{"MoveBreak.Window.014C1", "MoveBreak.Window.014C0"} {
		if old, _, _ := find.Call(uintptr(unsafe.Pointer(u(previous))), 0); old != 0 {
			user.NewProc("PostMessageW").Call(old, WM_OPEN, 0, 0)
			showError(a.tr("旧版动一动仍在运行。请先在旧版点“退出程序”，再打开新版。", "An older version of MoveBreak is running. Choose Exit (退出程序) in that window and reopen this version."))
			return
		}
	}
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	arrow, _, _ = user.NewProc("LoadCursorW").Call(0, 32512)
	hand, _, _ = user.NewProc("LoadCursorW").Call(0, 32649)
	icon, _, _ = user.NewProc("LoadImageW").Call(instance, 1, 1, 32, 32, 0x8000)
	smallIcon, _, _ = user.NewProc("LoadImageW").Call(instance, 1, 1, 16, 16, 0x8000)
	if icon == 0 {
		icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	if smallIcon == 0 {
		smallIcon = icon
	}
	callback = syscall.Handle(syscall.NewCallback(wndProc))
	taskbarCreated, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(u("TaskbarCreated"))))
	if !register(cls, false) || !register(popupCls, true) {
		showError(a.tr("无法创建窗口类。", "Windows could not register the application window."))
		return
	}
	bounds := workRect(0)
	scale := clientScale(bounds)
	window = newSurface(false, bounds, scale)
	pop = newSurface(true, bounds, scale)
	if window == nil || pop == nil {
		showError(a.tr("无法创建提醒窗口。", "Could not create the reminder window."))
		return
	}
	defer window.close()
	defer pop.close()
	if id, _, _ := user.NewProc("SetTimer").Call(window.hwnd, 1, 500, 0); id == 0 {
		showError(a.tr("Windows 未能启动计时器。", "Windows could not start the timer."))
		return
	}
	if ok, _, _ := wts.NewProc("WTSRegisterSessionNotification").Call(window.hwnd, 0); ok != 0 {
		registered = true
	}
	idle := time.Duration(0)
	if fromLogin && a.idleMinutes > 0 {
		idle = idleDuration()
	}
	a.launch(time.Now(), fromLogin, idle)
	updateTray(true)
	if !fromLogin || !a.tray {
		openMain()
	}

	var m message
	get := user.NewProc("GetMessageW")
	trans := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	for {
		ret, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		trans.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

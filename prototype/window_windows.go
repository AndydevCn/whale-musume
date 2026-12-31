//go:build windows

package main

import (
	"fmt"
	"image"
	"log"
	"math"
	"syscall"
	"time"
	"unsafe"
)

// This file deliberately uses only Win32 + the Go standard library (plus
// x/image for WebP). No CGO, no WebView, no Wails, no third-party UI toolkit.
// The pet is a borderless per-pixel-alpha layered window updated by
// UpdateLayeredWindow 60+ times a second.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput             = user32.NewProc("AttachThreadInput")
	procGetWindowThreadProcessID      = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procBringWindowToTop              = user32.NewProc("BringWindowToTop")
	procSetFocus                      = user32.NewProc("SetFocus")
	procSwitchToThisWindow            = user32.NewProc("SwitchToThisWindow")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procTrackPopupMenuEx              = user32.NewProc("TrackPopupMenuEx")
	procClientToScreen                = user32.NewProc("ClientToScreen")
	procCheckMenuItem                 = user32.NewProc("CheckMenuItem")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")

	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
	procTimeBeginPeriod    = winmm.NewProc("timeBeginPeriod")
	procTimeEndPeriod      = winmm.NewProc("timeEndPeriod")
)

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsExLayered    = 0x00080000
	wsExTopmost    = 0x00000008
	wsExTool       = 0x00000080
	wsExNoActivate = 0x08000000

	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmDPICHANGED     = 0x02E0
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmMouseMove      = 0x0200
	wmRButtonUp      = 0x0205
	wmCaptureChanged = 0x0215

	ulwAlpha          = 0x00000002
	acSrcAlpha        = 0x01
	spiGetWorkArea    = 0x0030
	timerID           = 1
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	idMenuFeed          = 1
	idMenuPoke          = 2
	idMenuPraise        = 3
	idMenuSize          = 4
	idMenuReset         = 5
	idMenuClose         = 6
	idMenuExit          = 7
	idMenuStartup       = 8
	idMenuDoubao        = 9
	idMenuXiaoliu       = 10
	idMenuOpenDSH       = 11
	idMenuOpenWorkBuddy = 12
	idMenuOpenChatGPT   = 13
	mfString            = 0x00000000
	mfSeparator         = 0x00000800
	mfChecked           = 0x00000008
	tpmRightButton      = 0x0002
	gwlExStyle          = uintptr(0xFFFFFFEC) // -20, sign-extended as int
	swpNoSize           = 0x0001
	swpNoMove           = 0x0002
	swpNoZOrder         = 0x0004
	swpNoActivate       = 0x0010
	swpFrameChanged     = 0x0020
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type size struct{ CX, CY int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type winApp struct {
	pet     *Pet
	hwnd    uintptr
	procPtr uintptr

	// readCursor returns the desktop cursor in physical screen pixels. It is a
	// field only so tests can inject a fake cursor; production uses cursorPos.
	readCursor func() (int, int)

	hdcMem     uintptr
	hbmp       uintptr
	oldObj     uintptr
	dib        []byte // points straight into the DIB section (top-down BGRA)
	frame      *image.RGBA
	started    time.Time
	exitAfter  time.Duration
	paintErr   bool
	pendingDPI int
	// resetAfterDPI: 回到原位 was requested while the window is on a monitor
	// with a different DPI. Finish the primary-DPI rescale first, then place
	// at the primary work-area bottom-right in one shot (avoids a visible
	// shrink-then-grow ping-pong).
	resetAfterDPI bool
	// feishuJumping is true while a PowerShell UI Automation helper is looking
	// for / switching to a Feishu sidebar tab. feishuPending records which
	// entry was requested so its notices are shown when the helper finishes.
	feishuJumping bool
	feishuPending *feishuEntry
	// appOpening is true while a local-app shortcut is resolving/launching and
	// placing its window. appPending records the requested entry for notices.
	appOpening bool
	appPending *appEntry
}

var activeApp *winApp

func enableDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == HANDLE(-4).
	// Falling back keeps the demo usable on older Windows 10 builds.
	if r, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3)); r != 0 {
		return
	}
	procSetProcessDPIAware.Call()
}

// getDPIScale returns the system DPI factor (1.0 at 96 DPI). It is called
// after enableDPIAwareness so the value is real rather than virtualised.
func getDPIScale() float64 {
	if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
		return float64(r) / 96
	}
	return 1
}

func getWindowDPI(hwnd uintptr) int {
	if r, _, _ := procGetDpiForWindow.Call(hwnd); r != 0 {
		return int(r)
	}
	return int(math.Round(getDPIScale() * 96))
}

func getWorkArea() rect {
	var wa rect
	if r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0); r != 0 &&
		wa.Right > wa.Left && wa.Bottom > wa.Top {
		return wa
	}
	w, _, _ := procGetSystemMetrics.Call(0)
	h, _, _ := procGetSystemMetrics.Call(1)
	if w == 0 || h == 0 {
		w, h = 1280, 720
	}
	return rect{0, 0, int32(w), int32(h)}
}

// getVirtualScreenRect returns the bounding box of every monitor in physical
// screen pixels. Negative Left/Top are normal when a secondary monitor is
// placed left of or above the primary. This is the drag boundary; 回到原位
// still uses the primary work-area rectangle from getWorkArea.
func getVirtualScreenRect() rect {
	x, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	if w == 0 || h == 0 {
		return getWorkArea()
	}
	// GetSystemMetrics returns a 32-bit signed int in a 64-bit return slot;
	// sign-extend explicitly so a secondary monitor left of / above the
	// primary yields negative virtual coordinates correctly.
	xi := int(int32(uint32(x)))
	yi := int(int32(uint32(y)))
	return rect{
		Left:   int32(xi),
		Top:    int32(yi),
		Right:  int32(xi + int(w)),
		Bottom: int32(yi + int(h)),
	}
}

func cursorPos() (int, int) {
	var cp point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cp)))
	return int(cp.X), int(cp.Y)
}

func lparamXY(l uintptr) (int, int) {
	x := int(int16(uint16(l & 0xffff)))
	y := int(int16(uint16((l >> 16) & 0xffff)))
	return x, y
}

func newWinApp(pet *Pet, exitAfter time.Duration) *winApp {
	return &winApp{
		pet:        pet,
		readCursor: cursorPos,
		started:    time.Now(),
		exitAfter:  exitAfter,
		frame:      image.NewRGBA(image.Rect(0, 0, pet.winW, pet.winH)),
	}
}

func (a *winApp) initGraphics() error {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)

	hdc, _, _ := procCreateCompatibleDC.Call(screenDC)
	if hdc == 0 {
		return fmt.Errorf("CreateCompatibleDC failed")
	}
	bmi := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       int32(a.pet.winW),
		biHeight:      -int32(a.pet.winH), // negative = top-down DIB
		biPlanes:      1,
		biBitCount:    32,
		biCompression: 0, // BI_RGB
		biSizeImage:   uint32(a.pet.winW * a.pet.winH * 4),
	}
	var bits unsafe.Pointer
	hbmp, _, err := procCreateDIBSection.Call(
		screenDC,
		uintptr(unsafe.Pointer(&bmi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbmp == 0 || bits == nil {
		procDeleteDC.Call(hdc)
		return fmt.Errorf("CreateDIBSection failed: %v", err)
	}
	old, _, _ := procSelectObject.Call(hdc, hbmp)
	a.hdcMem, a.hbmp, a.oldObj = hdc, hbmp, old
	a.dib = unsafe.Slice((*byte)(bits), a.pet.winW*a.pet.winH*4)
	return nil
}

func (a *winApp) closeGraphics() {
	if a.oldObj != 0 {
		procSelectObject.Call(a.hdcMem, a.oldObj)
	}
	if a.hbmp != 0 {
		procDeleteObject.Call(a.hbmp)
	}
	if a.hdcMem != 0 {
		procDeleteDC.Call(a.hdcMem)
	}
	a.hdcMem, a.hbmp, a.oldObj = 0, 0, 0
}

func (a *winApp) run() error {
	if err := a.initGraphics(); err != nil {
		return err
	}
	defer a.closeGraphics()

	className, _ := syscall.UTF16PtrFromString("DSHWhaleGoPetDemo")
	title, _ := syscall.UTF16PtrFromString("Whale Pet - pure Go layered-window demo")
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, 32649) // IDC_HAND
	a.procPtr = syscall.NewCallback(wndProc)
	activeApp = a

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   a.procPtr,
		hInstance:     hInstance,
		hCursor:       cursor,
		lpszClassName: className,
	}
	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return fmt.Errorf("RegisterClassExW failed: %v", err)
	}

	const style = uint32(wsPopup | wsVisible)
	const exStyle = uint32(wsExLayered | wsExTopmost | wsExTool | wsExNoActivate)
	hwnd, _, err := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style),
		uintptr(a.pet.winX),
		uintptr(a.pet.winY),
		uintptr(a.pet.winW),
		uintptr(a.pet.winH),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %v", err)
	}
	a.hwnd = hwnd

	// 1 ms multimedia timer resolution makes the 10 ms frame timer land near
	// 60-100 Hz instead of the default ~15.6 ms tick.
	procTimeBeginPeriod.Call(1)
	defer procTimeEndPeriod.Call(1)

	if timer, _, _ := procSetTimer.Call(hwnd, timerID, 10, 0); timer == 0 {
		return fmt.Errorf("SetTimer failed")
	}
	defer procKillTimer.Call(hwnd, timerID)

	a.log("window created: hwnd=%#x pos=(%d,%d) size=%dx%d", hwnd, a.pet.winX, a.pet.winY, a.pet.winW, a.pet.winH)
	a.paint(time.Now()) // first frame: UpdateLayeredWindow also shows the window

	var m msg
	for {
		r, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return fmt.Errorf("GetMessageW failed: %v", err)
		}
		if r == 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func (a *winApp) log(format string, args ...any) {
	if a.pet.verbose {
		log.Printf(format, args...)
	}
}

func (a *winApp) onTimer() {
	now := time.Now()
	if a.exitAfter > 0 && now.Sub(a.started) >= a.exitAfter {
		a.log("exit-after reached")
		a.exitAfter = 0
		procPostMessageW.Call(a.hwnd, wmClose, 0, 0)
		return
	}
	// Always sync from GetCursorPos (absolute screen pixels). In particular,
	// never rebuild the drag cursor from WM_MOUSEMOVE's window-relative lParam:
	// this window moves itself while dragging, so queued mouse messages can
	// carry coordinates relative to an older window position. Adding them to
	// the new winX/winY feeds stale deltas back into the position and makes the
	// pet jump/flash across the screen. GetCursorPos is immune to that.
	a.syncPointer(now)
	// Per-monitor DPI: WM_DPICHANGED only records the new DPI; apply it here on
	// the next timer tick (also polling GetDpiForWindow as a fallback in case
	// the message arrived during window creation or was not delivered).
	dpi := a.pendingDPI
	a.pendingDPI = 0
	if dpi == 0 {
		dpi = getWindowDPI(a.hwnd)
	}
	if dpi > 0 && int(math.Round(a.pet.dpiScale*96)) != dpi {
		a.applyDPI(dpi)
	}
	a.pet.tick(now)
	a.pet.updateGaze()
	a.paint(now)
}

// syncPointer samples the one authoritative cursor position. Both the frame
// timer and WM_MOUSEMOVE call this, so mouse-message backlog cannot affect the
// drag position or velocity.
func (a *winApp) syncPointer(now time.Time) (int, int) {
	cx, cy := a.readCursor()
	a.pet.updatePointer(now, cx, cy)
	return cx, cy
}

// showContextMenu fixes the old behaviour where right-click immediately quit
// (which looked exactly like a crash). The popup menu stays open until the
// user picks an item or clicks elsewhere; only the explicit "退出" item quits.
func (a *winApp) showContextMenu(hwnd uintptr, clientX, clientY int) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	// Two shortcut groups (Feishu tabs, then local apps) are at the top; all
	// original interactions/settings follow them.
	items := contextMenuItems()
	for _, item := range items {
		if item.id == 0 {
			if r, _, _ := procAppendMenuW.Call(menu, mfSeparator, 0, 0); r == 0 {
				return
			}
			continue
		}
		label, err := syscall.UTF16PtrFromString(item.label)
		if err != nil {
			return
		}
		if r, _, _ := procAppendMenuW.Call(menu, mfString, item.id, uintptr(unsafe.Pointer(label))); r == 0 {
			return
		}
	}
	if enabled, err := startupEnabled(); err != nil {
		a.log("startup read failed: %v", err)
	} else if enabled {
		procCheckMenuItem.Call(menu, idMenuStartup, mfChecked)
	}

	pt := point{X: int32(clientX), Y: int32(clientY)}
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt))); r == 0 {
		return
	}

	// Required so the popup menu is dismissed when clicking outside it; the
	// trailing WM_NULL is the documented workaround for menu-close quirks.
	// WS_EX_NOACTIVATE normally keeps the pet from stealing focus, but Windows
	// then refuses to make it foreground for the modal menu. Lift the style
	// only for the lifetime of this menu, then put it back.
	prevForeground, _, _ := procGetForegroundWindow.Call()
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	toggledStyle := exStyle != 0 && exStyle&wsExNoActivate != 0
	if toggledStyle {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, exStyle&^uintptr(wsExNoActivate))
		procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	}
	fgResult := a.forceForeground(hwnd)
	a.log("SetForegroundWindow -> %d", fgResult)
	a.log("context menu opened at screen (%d,%d)", pt.X, pt.Y)
	procTrackPopupMenuEx.Call(
		menu,
		tpmRightButton,
		uintptr(pt.X),
		uintptr(pt.Y),
		hwnd,
		0,
	)
	procPostMessageW.Call(hwnd, 0, 0, 0)
	if toggledStyle {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, exStyle)
		procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	}
	// Do not keep keyboard focus after a dismissed menu: hand it back to the
	// window the user was working in, but only if we are still foreground.
	if cur, _, _ := procGetForegroundWindow.Call(); cur == hwnd && prevForeground != 0 && prevForeground != hwnd {
		procSetForegroundWindow.Call(prevForeground)
	}
	a.log("context menu closed")
}

type menuItem struct {
	id    uintptr
	label string
}

// contextMenuItems defines the right-click menu order. The two shortcut groups
// (Feishu jumps, then local apps) are intentionally at the top; the original
// interaction/settings/exit groups follow.
func contextMenuItems() []menuItem {
	return []menuItem{
		{idMenuDoubao, "跳转到豆包工作"},
		{idMenuXiaoliu, "跳转到小刘"},
		{0, ""}, // separator: end of Feishu shortcut group
		{idMenuOpenDSH, deepSeekHarnessApp.menuLabel},
		{idMenuOpenWorkBuddy, workBuddyApp.menuLabel},
		{idMenuOpenChatGPT, chatGPTApp.menuLabel},
		{0, ""}, // separator: end of local-app shortcut group
		{idMenuFeed, "投喂小点心"},
		{idMenuPoke, "戳一下"},
		{idMenuPraise, "夸夸 鲸鱼娘"},
		{0, ""}, // separator
		{idMenuSize, "桌宠尺寸 ⇄ 切换 (小/中/大/自适应)"},
		{idMenuReset, "回到原位"},
		{idMenuStartup, "开机自启动"},
		{0, ""}, // separator
		{idMenuClose, "关闭菜单"},
		{idMenuExit, "退出"},
	}
}

// forceForeground makes our no-activate tool window the foreground window
// just long enough for the popup menu to behave like a normal menu. Windows
// normally refuses SetForegroundWindow from a background process, so if the
// first attempt fails we briefly attach to the foreground thread's input
// queue (the standard Win32 workaround) and retry. Without this the menu can
// stay on screen when the user clicks an unrelated window.
func (a *winApp) forceForeground(hwnd uintptr) uintptr {
	if r, _, _ := procSetForegroundWindow.Call(hwnd); r != 0 {
		return r
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return 0
	}
	fgThread, _, _ := procGetWindowThreadProcessID.Call(fg, 0)
	curThread, _, _ := procGetCurrentThreadID.Call()
	a.log("forceForeground: fg=%#x fgThread=%d curThread=%d", fg, fgThread, curThread)
	if fgThread == 0 || fgThread == curThread {
		// Same input queue already (or no usable foreground thread); the
		// SwitchToThisWindow fallback below is still worth one try.
	} else {
		attached, _, _ := procAttachThreadInput.Call(curThread, fgThread, 1)
		a.log("AttachThreadInput -> %d", attached)
		if attached != 0 {
			procBringWindowToTop.Call(hwnd)
			procSetFocus.Call(hwnd)
			r, _, _ := procSetForegroundWindow.Call(hwnd)
			procAttachThreadInput.Call(curThread, fgThread, 0)
			a.log("forceForeground retry -> %d", r)
			if r != 0 {
				return r
			}
		}
	}
	// Final fallback for hosts where attaching to the foreground thread is
	// not permitted.
	procSwitchToThisWindow.Call(hwnd, 1)
	nowForeground, _, _ := procGetForegroundWindow.Call()
	a.log("SwitchToThisWindow -> foreground now %#x", nowForeground)
	if nowForeground == hwnd {
		return 1
	}
	return 0
}

func (a *winApp) paint(now time.Time) {
	renderFrame(a.pet, now, a.frame)
	blitToDIB(a.frame, a.dib)
	a.updateLayered()
}

func (a *winApp) updateLayered() {
	ptDst := point{X: int32(a.pet.winX), Y: int32(a.pet.winY)}
	sz := size{CX: int32(a.pet.winW), CY: int32(a.pet.winH)}
	var src point
	blend := blendFunction{SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	r, _, err := procUpdateLayeredWindow.Call(
		a.hwnd,
		0,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		a.hdcMem,
		uintptr(unsafe.Pointer(&src)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
	if r == 0 && !a.paintErr {
		a.paintErr = true
		log.Printf("UpdateLayeredWindow failed: %v", err)
	}
}

// cycleSize advances the 自适应 → 小 → 中 → 大 preset and resizes both the
// pose cache and the layered-window backing bitmap in place.
func (a *winApp) cycleSize() {
	newSize, name := a.pet.nextSize()
	a.log("menu: size -> %s (%dpx)", name, newSize)
	if newSize == a.pet.size {
		return
	}
	if err := a.pet.resizePose(newSize); err != nil {
		log.Printf("resize pose failed: %v", err)
		return
	}
	if err := a.rebuildGraphics(); err != nil {
		log.Printf("rebuild graphics failed: %v", err)
		return
	}
	a.log("window resized to %dx%d at (%d,%d)", a.pet.winW, a.pet.winH, a.pet.winX, a.pet.winY)
}

// rebuildGraphics replaces the fixed-size frame/DIB after a pose-size change.
func (a *winApp) rebuildGraphics() error {
	a.closeGraphics()
	a.frame = image.NewRGBA(image.Rect(0, 0, a.pet.winW, a.pet.winH))
	if err := a.initGraphics(); err != nil {
		return err
	}
	a.paint(time.Now())
	return nil
}

// applyDPI reacts to a monitor DPI change. The pet keeps the same apparent
// (logical/CSS) size: pixels are rescaled by newDPI/oldDPI, which automatically
// covers the pose, geometry offsets, breathing/motion amplitudes and bubble.
func (a *winApp) applyDPI(dpi int) {
	if dpi <= 0 {
		return
	}
	if a.pet.changeDPI(dpi) {
		a.log("monitor dpi -> %d (%.3fx), rescale to size=%d window=%dx%d at (%d,%d)",
			dpi, float64(dpi)/96, a.pet.size, a.pet.winW, a.pet.winH, a.pet.winX, a.pet.winY)
		if a.resetAfterDPI {
			a.resetAfterDPI = false
			a.pet.resetPosition()
			a.log("deferred reset position -> (%d,%d)", a.pet.winX, a.pet.winY)
		}
		if err := a.rebuildGraphics(); err != nil {
			log.Printf("rebuild graphics after DPI change failed: %v", err)
		}
	}
}

func (a *winApp) handleMenuCommand(id uint32) {
	now := time.Now()
	switch id {
	case idMenuFeed:
		a.log("menu: feed")
		a.pet.feed(now)
	case idMenuPoke:
		a.log("menu: poke")
		a.pet.poke(now)
	case idMenuPraise:
		a.log("menu: praise")
		a.pet.praise(now)
	case idMenuSize:
		a.cycleSize()
	case idMenuReset:
		a.log("menu: reset position")
		// 回到原位 always targets the primary monitor's bottom-right. If the
		// window sits on a different-DPI monitor, first move there with the
		// current size; WM_DPICHANGED (or the GetDpiForWindow poll) then calls
		// applyDPI, which sees resetAfterDPI and re-places at the new size.
		if primaryDPI := int(math.Round(getDPIScale() * 96)); primaryDPI > 0 &&
			int(math.Round(a.pet.dpiScale*96)) != primaryDPI {
			a.resetAfterDPI = true
		}
		a.pet.resetPosition()
	case idMenuStartup:
		a.toggleStartup()
	case idMenuDoubao:
		a.jumpToFeishu(doubaoWorkEntry, now)
	case idMenuXiaoliu:
		a.jumpToFeishu(xiaoliuEntry, now)
	case idMenuOpenDSH:
		a.openApp(deepSeekHarnessApp, now)
	case idMenuOpenWorkBuddy:
		a.openApp(workBuddyApp, now)
	case idMenuOpenChatGPT:
		a.openApp(chatGPTApp, now)
	case idMenuClose:
		a.log("menu: close selected")
	case idMenuExit:
		a.log("menu: exit selected")
		procPostMessageW.Call(a.hwnd, wmClose, 0, 0)
	}
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	a := activeApp
	switch uint32(message) {
	case wmTimer:
		if a != nil && a.hwnd == hwnd {
			a.onTimer()
		}
		return 0
	case wmLButtonDown:
		if a != nil && a.hwnd == hwnd {
			a.resetAfterDPI = false
			x, y := lparamXY(lParam)
			cx, cy := a.readCursor()
			a.pet.mouseDown(time.Now(), cx, cy, x, y)
			procSetCapture.Call(hwnd)
		}
		return 0
	case wmMouseMove:
		if a != nil && a.hwnd == hwnd && a.pet.pressing {
			a.syncPointer(time.Now())
		}
		return 0
	case wmLButtonUp:
		if a != nil && a.hwnd == hwnd {
			now := time.Now()
			cx, cy := a.syncPointer(now)
			a.pet.mouseUp(now, cx, cy)
			procReleaseCapture.Call()
		}
		return 0
	case wmCaptureChanged:
		if a != nil && a.hwnd == hwnd {
			a.pet.cancelMouse()
		}
		return 0
	case wmRButtonUp:
		if a != nil && a.hwnd == hwnd {
			if !a.pet.pressing {
				x, y := lparamXY(lParam)
				a.showContextMenu(hwnd, x, y)
			}
		}
		return 0
	case wmCommand:
		if a != nil && a.hwnd == hwnd {
			a.handleMenuCommand(uint32(wParam & 0xffff))
		}
		return 0
	case wmFeishuJumpDone:
		if a != nil && a.hwnd == hwnd {
			a.finishFeishuJump(int(wParam))
		}
		return 0
	case wmAppOpenDone:
		if a != nil && a.hwnd == hwnd {
			a.finishAppOpen(int(wParam))
		}
		return 0
	case wmDPICHANGED:
		if a != nil && a.hwnd == hwnd {
			// wParam low word = new X DPI (high word = Y DPI, normally equal).
			// Defer the actual rescale to onTimer so it never re-enters
			// UpdateLayeredWindow from inside the notification.
			dpi := int(wParam & 0xffff)
			if dpi == 0 {
				dpi = int((wParam >> 16) & 0xffff)
			}
			a.pendingDPI = dpi
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

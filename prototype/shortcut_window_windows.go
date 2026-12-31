//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Shared Win32 helpers for the right-click shortcut group: monitor lookup,
// top-level window/process inspection, and placing a target application's
// window on the same monitor as the desktop pet.

var (
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procEnumWindows                = user32.NewProc("EnumWindows")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
	procIsIconic                   = user32.NewProc("IsIconic")
	procIsZoomed                   = user32.NewProc("IsZoomed")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW       = user32.NewProc("GetWindowTextLengthW")
	procGetClassNameW              = user32.NewProc("GetClassNameW")
	procGetWindow                  = user32.NewProc("GetWindow")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

const (
	swRestore   = 9
	swMaximized = 3
	gwOwner     = 4
)

// monitorInfoW mirrors MONITORINFO. cbSize must be sizeof(monitorInfoW).
type monitorInfoW struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

// windowInfo is one visible, titled top-level window (possibly minimized).
type windowInfo struct {
	hwnd   uintptr
	title  string
	class  string
	pid    uint32
	rect   rect
	iconic bool
	zoomed bool
}

var (
	enumWindowsMu   sync.Mutex
	enumWindowsRows []windowInfo
	enumWindowsProc = syscall.NewCallback(collectEnumWindow)
)

func collectEnumWindow(hwnd, _ uintptr) uintptr {
	if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
		return 1
	}
	if r, _, _ := procGetWindowTextLengthW.Call(hwnd); r == 0 {
		return 1
	}
	// Skip tool windows and windows owned by another window (popups, menus,
	// hidden helper windows). Application main windows have neither property.
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	if exStyle&wsExTool != 0 {
		return 1
	}
	if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner != 0 {
		return 1
	}

	titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if titleLen == 0 {
		return 1
	}
	titleBuf := make([]uint16, int(titleLen)+1)
	titleN, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), titleLen+1)
	title := syscall.UTF16ToString(titleBuf[:titleN])

	classBuf := make([]uint16, 128)
	classN, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&classBuf[0])), 128)
	className := syscall.UTF16ToString(classBuf[:classN])

	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	iconic, _, _ := procIsIconic.Call(hwnd)
	zoomed, _, _ := procIsZoomed.Call(hwnd)

	enumWindowsRows = append(enumWindowsRows, windowInfo{
		hwnd:   hwnd,
		title:  title,
		class:  className,
		pid:    pid,
		rect:   wr,
		iconic: iconic != 0,
		zoomed: zoomed != 0,
	})
	return 1
}

// listTopLevelWindows returns every visible, titled top-level application window.
func listTopLevelWindows() []windowInfo {
	enumWindowsMu.Lock()
	defer enumWindowsMu.Unlock()
	enumWindowsRows = enumWindowsRows[:0]
	procEnumWindows.Call(enumWindowsProc, 0)
	out := make([]windowInfo, len(enumWindowsRows))
	copy(out, enumWindowsRows)
	return out
}

// processImagePath returns the full executable path for pid, or "" on failure.
func processImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := procOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 || n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// monitorWorkAreaForWindow returns the work area (rect excluding the taskbar)
// of the monitor nearest to hwnd, in physical screen pixels. If the monitor
// cannot be queried it falls back to the primary work area.
func monitorWorkAreaForWindow(hwnd uintptr) rect {
	hmon, _, _ := procMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	if hmon != 0 {
		var mi monitorInfoW
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r != 0 &&
			mi.rcWork.Right > mi.rcWork.Left && mi.rcWork.Bottom > mi.rcWork.Top {
			return mi.rcWork
		}
	}
	return getWorkArea()
}

// presentWindowMaximized moves a target application window to the given
// monitor's work area and maximizes it, then brings it to the foreground.
// An existing window that is already maximized on that monitor is only
// foregrounded. Minimized windows are restored first; windows minimized while
// maximized need two restores before their normal bounds are available.
func (a *winApp) presentWindowMaximized(hwnd uintptr, work rect) bool {
	if hwnd == 0 || work.Right <= work.Left || work.Bottom <= work.Top {
		a.log("present: invalid window %#x or work area %v", hwnd, work)
		return false
	}
	iconic, _, _ := procIsIconic.Call(hwnd)
	zoomed, _, _ := procIsZoomed.Call(hwnd)
	if iconic == 0 && zoomed != 0 {
		if cur := monitorWorkAreaForWindow(hwnd); cur == work {
			a.forceForeground(hwnd)
			a.log("present: %#x already maximized on (%d,%d)-(%d,%d)", hwnd, work.Left, work.Top, work.Right, work.Bottom)
			return true
		}
	}
	if iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	if r, _, _ := procIsZoomed.Call(hwnd); r != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	var wr rect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r == 0 {
		a.log("present: GetWindowRect(%#x) failed", hwnd)
		return false
	}
	w := wr.Right - wr.Left
	h := wr.Bottom - wr.Top
	ww := work.Right - work.Left
	wh := work.Bottom - work.Top
	if w <= 0 || h <= 0 {
		w, h = ww, wh
	}
	x := work.Left + (ww-w)/2
	if x < work.Left {
		x = work.Left
	}
	y := work.Top + (wh-h)/2
	if y < work.Top {
		y = work.Top
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
	procShowWindow.Call(hwnd, swMaximized)

	// WM_DPICHANGED / the maximize animation may settle asynchronously.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
			break
		}
		if time.Now().After(deadline) {
			a.log("present: %#x did not enter the maximized state", hwnd)
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	fg := a.forceForeground(hwnd)
	got := monitorWorkAreaForWindow(hwnd)
	a.log("present: hwnd=%#x maximized on (%d,%d)-(%d,%d) foreground=%d", hwnd, got.Left, got.Top, got.Right, got.Bottom, fg)
	return got == work
}

// windowsPowerShell locates Windows PowerShell 5.1 (the helper/runtime used by
// the UI Automation shortcut and start-menu discovery). It is also a variable
// point in tests in the sense that the path lookup is a small pure function.
func windowsPowerShell() (string, error) {
	if root := os.Getenv("SystemRoot"); root != "" {
		p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return exec.LookPath("powershell.exe")
}

// windowLooksLikeMain returns true when the window should be considered an
// application main window (visible, titled, not owned, not a tool window).
func windowLooksLikeMain(w windowInfo) bool {
	if w.hwnd == 0 || w.title == "" {
		return false
	}
	if strings.TrimSpace(w.class) == "" {
		return false
	}
	return true
}

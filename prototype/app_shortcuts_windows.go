//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Private window message used to report an app-open result to the UI thread.
	wmAppOpenDone = 0x8002

	appResultOK       = 0
	appResultNotFound = 2
	appResultFailed   = 3
	appResultTimeout  = 4
)

// appEntry describes one local application shortcut. Discovery hints are
// product identifiers (display names, executable basenames, package prefix),
// never installation paths; resolved targets live only in the per-user cache.
type appEntry struct {
	key            string
	menuLabel      string
	displayName    string
	openingNotice  string
	openedNotice   string
	notFoundNotice string
	failedNotice   string

	// Discovery hints.
	uninstallName    string
	exeNames         []string
	startAppName     string
	startAppIDPrefix string

	// Window identification hints.
	windowExeNames     []string
	windowPathContains string
}

var (
	deepSeekHarnessApp = &appEntry{
		key:            "deepseek-harness",
		menuLabel:      "打开 DeepSeek Harness",
		displayName:    "DeepSeek Harness",
		openingNotice:  "正在打开 DeepSeek Harness...",
		openedNotice:   "已打开 DeepSeek Harness",
		notFoundNotice: "未找到 DeepSeek Harness",
		failedNotice:   "打开 DeepSeek Harness 失败",
		uninstallName:  "DeepSeek Harness",
		exeNames:       []string{"DeepSeek Harness.exe"},
		startAppName:   "DeepSeek Harness",
		windowExeNames: []string{"DeepSeek Harness.exe"},
	}
	workBuddyApp = &appEntry{
		key:            "workbuddy",
		menuLabel:      "打开 WorkBuddy",
		displayName:    "WorkBuddy",
		openingNotice:  "正在打开 WorkBuddy...",
		openedNotice:   "已打开 WorkBuddy",
		notFoundNotice: "未找到 WorkBuddy",
		failedNotice:   "打开 WorkBuddy 失败",
		uninstallName:  "WorkBuddy",
		exeNames:       []string{"WorkBuddy.exe", "WorkBuddy-app.exe"},
		startAppName:   "WorkBuddy",
		windowExeNames: []string{"WorkBuddy-app.exe", "WorkBuddy.exe"},
	}
	chatGPTApp = &appEntry{
		key:                "chatgpt",
		menuLabel:          "打开 ChatGPT",
		displayName:        "ChatGPT",
		openingNotice:      "正在打开 ChatGPT...",
		openedNotice:       "已打开 ChatGPT",
		notFoundNotice:     "未找到 ChatGPT",
		failedNotice:       "打开 ChatGPT 失败",
		startAppName:       "ChatGPT",
		startAppIDPrefix:   "OpenAI.Codex_",
		windowExeNames:     []string{"ChatGPT.exe"},
		windowPathContains: `\windowsapps\openai.codex_`,
	}
)

func (e *appEntry) matchesWindowPath(path string) bool {
	if e == nil || path == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(path))
	matched := false
	for _, name := range e.windowExeNames {
		if base == strings.ToLower(name) {
			matched = true
			break
		}
	}
	if !matched {
		return false
	}
	if e.windowPathContains != "" && !strings.Contains(strings.ToLower(path), strings.ToLower(e.windowPathContains)) {
		return false
	}
	return true
}

// appOpener performs the potentially slow resolve/launch/window wait off the
// UI thread. Tests replace it with a fake.
var appOpener = runOpenApp

var appPostResult = func(hwnd uintptr, code int) {
	procPostMessageW.Call(hwnd, wmAppOpenDone, uintptr(code), 0)
}

// openApp starts an app-shortcut action asynchronously. Only one shortcut
// (Feishu jump or app open) may run at a time; clicks while one is running are
// ignored so two actions cannot fight over the foreground window.
func (a *winApp) openApp(entry *appEntry, now time.Time) {
	if entry == nil {
		return
	}
	if a.feishuJumping || a.appOpening {
		a.log("app %s: another shortcut is already running", entry.key)
		return
	}
	work := monitorWorkAreaForWindow(a.hwnd)
	a.appOpening = true
	a.appPending = entry
	a.log("app %s: opening on work area (%d,%d)-(%d,%d)", entry.key, work.Left, work.Top, work.Right, work.Bottom)
	a.pet.showNotice(entry.openingNotice, now)
	go func() {
		code, detail := appOpener(a, entry, work)
		if detail != "" {
			a.log("app %s helper: code=%d detail=%s", entry.key, code, truncateDiagnostic(detail, 500))
		} else {
			a.log("app %s helper: code=%d", entry.key, code)
		}
		appPostResult(a.hwnd, code)
	}()
}

// finishAppOpen runs on the UI thread from WM_APP+2 and shows the result in
// the shared speech bubble.
func (a *winApp) finishAppOpen(code int) {
	entry := a.appPending
	if entry == nil {
		entry = deepSeekHarnessApp
	}
	a.appOpening = false
	a.appPending = nil
	notice := entry.failedNotice
	switch code {
	case appResultOK:
		notice = entry.openedNotice
	case appResultNotFound:
		notice = entry.notFoundNotice
	}
	a.pet.showNotice(notice, time.Now())
	a.log("app %s: %s (result code=%d)", entry.key, notice, code)
}

// runOpenApp resolves the app (caching the result), reuses an existing main
// window when present, otherwise launches it and waits for its window; then
// moves/maximizes it on the pet's monitor.
func runOpenApp(a *winApp, entry *appEntry, work rect) (int, string) {
	target, resolveErr := resolveAppTarget(entry)
	if resolveErr != nil {
		a.log("app %s: resolve failed: %v", entry.key, resolveErr)
	} else {
		a.log("app %s: target kind=%s source=%s target=%s", entry.key, target.Kind, target.Source, target.Target)
	}

	hwnd := findMainWindowForEntry(entry)
	if hwnd == 0 {
		if resolveErr != nil {
			return appResultNotFound, resolveErr.Error()
		}
		if err := launchAppTarget(target); err != nil {
			forgetAppTarget(entry.key)
			return appResultFailed, "launch: " + err.Error()
		}
		var ok bool
		hwnd, ok = waitForAppWindow(entry, 15*time.Second)
		if !ok || hwnd == 0 {
			forgetAppTarget(entry.key)
			return appResultTimeout, "application window did not appear after launch"
		}
	}
	if !a.presentWindowMaximized(hwnd, work) {
		return appResultFailed, fmt.Sprintf("could not present window %#x", hwnd)
	}
	return appResultOK, ""
}

// launchAppTarget starts an executable or activates an AppsFolder/MSIX app.
func launchAppTarget(target appTarget) error {
	switch target.Kind {
	case "exe":
		st, err := os.Stat(target.Target)
		if err != nil {
			return fmt.Errorf("executable not found: %w", err)
		}
		if st.IsDir() {
			return fmt.Errorf("target is a directory: %s", target.Target)
		}
		cmd := exec.Command(target.Target)
		cmd.Dir = filepath.Dir(target.Target)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	case "aumid":
		if strings.TrimSpace(target.Target) == "" {
			return fmt.Errorf("empty AppsFolder ID")
		}
		cmd := exec.Command("explorer.exe", "shell:AppsFolder\\"+target.Target)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	default:
		return fmt.Errorf("unknown launch target kind %q", target.Kind)
	}
}

// findMainWindowForEntry finds the best visible, titled, unowned window whose
// process image matches the entry's product/process rules.
func findMainWindowForEntry(entry *appEntry) uintptr {
	if entry == nil {
		return 0
	}
	var best uintptr
	bestScore := -1
	for _, w := range listTopLevelWindows() {
		if !windowLooksLikeMain(w) {
			continue
		}
		if !entry.matchesWindowPath(processImagePath(w.pid)) {
			continue
		}
		score := 0
		if strings.EqualFold(w.class, "Chrome_WidgetWin_1") {
			score += 1000000
		}
		if w.rect.Right > w.rect.Left && w.rect.Bottom > w.rect.Top {
			area := int64(w.rect.Right-w.rect.Left) * int64(w.rect.Bottom-w.rect.Top)
			if area > 300000000 {
				area = 300000000
			}
			score += int(area / 1000)
		}
		if w.zoomed {
			score += 500
		}
		if score > bestScore {
			bestScore = score
			best = w.hwnd
		}
	}
	return best
}

func waitForAppWindow(entry *appEntry, timeout time.Duration) (uintptr, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if hwnd := findMainWindowForEntry(entry); hwnd != 0 {
			return hwnd, true
		}
		if time.Now().After(deadline) {
			return 0, false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

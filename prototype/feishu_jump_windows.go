//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

const (
	// Private window message used to report the helper result back to the UI thread.
	wmFeishuJumpDone = 0x8001

	feishuResultOK       = 0
	feishuResultNotFound = 2
	feishuResultFailed   = 3
	feishuResultTimeout  = 4

	// feishuTargetPlaceholder is replaced by a PowerShell array of quoted tab
	// names when building the helper script for one entry.
	feishuTargetPlaceholder = "__FEISHU_TARGET_NAMES__"
)

// feishuEntry describes one tab in Feishu's left navigation that the
// right-click menu can jump to.
type feishuEntry struct {
	key            string   // short name for logs
	label          string   // display name used in messages
	tabNames       []string // UIA TabItem names, matched exactly
	openingNotice  string
	openedNotice   string
	notFoundNotice string
	failedNotice   string
}

var (
	doubaoWorkEntry = &feishuEntry{
		key:            "doubao",
		label:          "豆包工作",
		tabNames:       []string{"豆包工作", "Doubao Work"},
		openingNotice:  "正在打开豆包工作...",
		openedNotice:   "已切换到豆包工作",
		notFoundNotice: "未找到豆包工作入口",
		failedNotice:   "打开豆包工作失败",
	}
	xiaoliuEntry = &feishuEntry{
		key:            "xiaoliu",
		label:          "小刘",
		tabNames:       []string{"小刘"},
		openingNotice:  "正在打开小刘...",
		openedNotice:   "已切换到小刘",
		notFoundNotice: "未找到小刘入口",
		failedNotice:   "打开小刘失败",
	}
)

// feishuWorkLauncher runs the UIA helper for one entry and returns its exit
// code + diagnostic. It is a variable so tests can replace the slow external
// process.
var feishuWorkLauncher = runFeishuUIA

var feishuPostResult = func(hwnd uintptr, code int) {
	procPostMessageW.Call(hwnd, wmFeishuJumpDone, uintptr(code), 0)
}

// jumpToFeishu starts the helper asynchronously so the pet's 10ms animation
// and message loop never freeze while PowerShell and Feishu start up. Only one
// helper may run at a time; clicks on either entry are ignored while it runs.
func (a *winApp) jumpToFeishu(entry *feishuEntry, now time.Time) {
	if entry == nil || len(entry.tabNames) == 0 {
		return
	}
	if a.feishuJumping || a.appOpening {
		a.log("feishu %s: another shortcut is already running", entry.key)
		return
	}
	work := monitorWorkAreaForWindow(a.hwnd)
	a.feishuJumping = true
	a.feishuPending = entry
	a.log("feishu %s: locating sidebar tab on work area (%d,%d)-(%d,%d)", entry.key, work.Left, work.Top, work.Right, work.Bottom)
	a.pet.showNotice(entry.openingNotice, now)
	go func() {
		code, detail := feishuWorkLauncher(a, entry, work)
		if detail != "" {
			a.log("feishu %s helper: code=%d detail=%s", entry.key, code, truncateDiagnostic(detail, 500))
		} else {
			a.log("feishu %s helper: code=%d", entry.key, code)
		}
		feishuPostResult(a.hwnd, code)
	}()
}

// finishFeishuJump runs on the UI thread from WM_APP+1 and shows the result in
// the same speech bubble used for dialogue and startup feedback.
func (a *winApp) finishFeishuJump(code int) {
	entry := a.feishuPending
	if entry == nil {
		entry = doubaoWorkEntry
	}
	a.feishuJumping = false
	a.feishuPending = nil
	notice := entry.failedNotice
	switch code {
	case feishuResultOK:
		notice = entry.openedNotice
	case feishuResultNotFound:
		notice = entry.notFoundNotice
	}
	a.pet.showNotice(notice, time.Now())
	a.log("feishu %s: %s (helper code=%d)", entry.key, notice, code)
}

func truncateDiagnostic(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", " "))
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func encodePowerShell(script string) string {
	u := utf16.Encode([]rune(strings.ReplaceAll(script, "\r\n", "\n")))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// runFeishuUIA launches Windows PowerShell (5.1) with the embedded UI
// Automation helper. 0 = switched to the tab, 2 = no such tab before timeout,
// 3 = helper/Feishu could not be started, 4 = helper timed out.
func runFeishuUIA(a *winApp, entry *feishuEntry, work rect) (int, string) {
	if entry == nil || len(entry.tabNames) == 0 {
		return feishuResultFailed, "no target tab configured"
	}
	ps, err := windowsPowerShell()
	if err != nil {
		return feishuResultFailed, "Windows PowerShell not found: " + err.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 32*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ps,
		"-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(feishuUIAScript(entry.tabNames)))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return feishuResultTimeout, "UI Automation helper timed out"
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if code == 0 {
				code = 1
			}
			return code, stderr.String()
		}
		return feishuResultFailed, err.Error() + " " + stderr.String()
	}
	hwnd, ok := parseFeishuWindowHandle(stdout.String())
	if !ok {
		return feishuResultFailed, "helper did not report a window handle: " + truncateDiagnostic(stderr.String()+stdout.String(), 300)
	}
	if !a.presentWindowMaximized(hwnd, work) {
		return feishuResultFailed, "could not maximize the helper's Feishu window"
	}
	return feishuResultOK, ""
}

// parseFeishuWindowHandle extracts the selected Feishu top-level window from
// the helper's stdout so Go can move/maximize exactly that window (the helper
// itself only performs the DPI-sensitive UI Automation selection).
func parseFeishuWindowHandle(out string) (uintptr, bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "FEISHU_HWND=") {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, "FEISHU_HWND=")), 10, 64)
		if err == nil && n != 0 {
			return uintptr(n), true
		}
	}
	return 0, false
}

// feishuUIAScript builds the Windows PowerShell 5.1 UI Automation helper for
// one Feishu tab. It is sent as UTF-16LE Base64 via -EncodedCommand so the
// Chinese tab label is never affected by the active ANSI code page.
func feishuUIAScript(tabNames []string) string {
	quoted := make([]string, 0, len(tabNames))
	for _, name := range tabNames {
		quoted = append(quoted, "'"+strings.ReplaceAll(name, "'", "''")+"'")
	}
	return strings.ReplaceAll(feishuUIAScriptTemplate, feishuTargetPlaceholder, strings.Join(quoted, ", "))
}

const feishuUIAScriptTemplate = `$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Continue'
try {
    Add-Type -AssemblyName UIAutomationClient
    Add-Type -AssemblyName UIAutomationTypes
} catch {
    exit 3
}

$targetNames = @(__FEISHU_TARGET_NAMES__)
$deadline = (Get-Date).AddSeconds(25)
$startedFeishu = $false
while ((Get-Date) -lt $deadline) {
    $feishuProcs = @(Get-Process -Name Feishu -ErrorAction SilentlyContinue)
    if ($feishuProcs.Count -eq 0) {
        if (-not $startedFeishu) {
            $startedFeishu = $true
            try {
                $cmd = (Get-ItemProperty -Path 'Registry::HKEY_CLASSES_ROOT\feishu\shell\open\command' -ErrorAction Stop).'(default)'
                if ($cmd -match '^"([^"]+)"') {
                    Start-Process -FilePath $Matches[1] | Out-Null
                } else {
                    Start-Process -FilePath 'feishu://' | Out-Null
                }
            } catch {
                exit 3
            }
        }
        Start-Sleep -Milliseconds 500
        continue
    }
    $feishuPids = @($feishuProcs | ForEach-Object { $_.Id })
    try {
        $desktop = [System.Windows.Automation.AutomationElement]::RootElement
        $windows = $desktop.FindAll([System.Windows.Automation.TreeScope]::Children,
            [System.Windows.Automation.Condition]::TrueCondition)
    } catch {
        Start-Sleep -Milliseconds 350
        continue
    }
    for ($j = 0; $j -lt $windows.Count; $j++) {
        $win = $windows.Item($j)
        try {
            if ($feishuPids -notcontains $win.Current.ProcessId) { continue }
            $els = $win.FindAll([System.Windows.Automation.TreeScope]::Descendants,
                [System.Windows.Automation.Condition]::TrueCondition)
        } catch { continue }
        for ($i = 0; $i -lt $els.Count; $i++) {
            $e = $els.Item($i)
            try {
                if ($e.Current.ControlType -eq [System.Windows.Automation.ControlType]::TabItem -and
                    $targetNames -contains $e.Current.Name) {
                    $pattern = $e.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern)
                    $pattern.Select()
                    Write-Output ("FEISHU_HWND=" + $win.Current.NativeWindowHandle)
                    exit 0
                }
            } catch { }
        }
    }
    Start-Sleep -Milliseconds 350
}
exit 2
`

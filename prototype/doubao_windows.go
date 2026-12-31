//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

const (
	// Private window message used to report the helper result back to the UI thread.
	wmDoubaoWorkDone = 0x8001

	doubaoResultOK       = 0
	doubaoResultNotFound = 2
	doubaoResultFailed   = 3
	doubaoResultTimeout  = 4
	doubaoOpeningNotice  = "正在打开豆包工作..."
	doubaoOpenedNotice   = "已切换到豆包工作"
	doubaoNotFoundNotice = "未找到豆包工作入口"
	doubaoFailedNotice   = "打开豆包工作失败"
)

// doubaoWorkLauncher runs the UIA helper and returns its exit code + diagnostic.
// It is a variable so tests can replace the slow external process.
var doubaoWorkLauncher = runDoubaoWorkUIA
var doubaoPostResult = func(hwnd uintptr, code int) {
	procPostMessageW.Call(hwnd, wmDoubaoWorkDone, uintptr(code), 0)
}

// openDoubaoWork starts the helper asynchronously so the pet's 10ms animation
// and message loop never freeze while PowerShell and Feishu start up.
func (a *winApp) openDoubaoWork(now time.Time) {
	if a.doubaoOpening {
		a.log("doubao work: helper already running")
		return
	}
	a.doubaoOpening = true
	a.log("doubao work: locating Feishu sidebar tab")
	a.pet.showNotice(doubaoOpeningNotice, now)
	go func() {
		code, detail := doubaoWorkLauncher()
		if detail != "" {
			a.log("doubao work helper: code=%d detail=%s", code, truncateDiagnostic(detail, 500))
		} else {
			a.log("doubao work helper: code=%d", code)
		}
		doubaoPostResult(a.hwnd, code)
	}()
}

// finishDoubaoWork runs on the UI thread from WM_APP+1 and shows the result
// in the same speech bubble used for dialogue and startup feedback.
func (a *winApp) finishDoubaoWork(code int) {
	a.doubaoOpening = false
	notice := doubaoOpenedNotice
	switch code {
	case doubaoResultOK:
		notice = doubaoOpenedNotice
	case doubaoResultNotFound:
		notice = doubaoNotFoundNotice
	default:
		notice = doubaoFailedNotice
	}
	a.pet.showNotice(notice, time.Now())
	a.log("doubao work: %s (helper code=%d)", notice, code)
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

func doubaoWorkPowerShell() (string, error) {
	if root := os.Getenv("SystemRoot"); root != "" {
		p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return exec.LookPath("powershell.exe")
}

// runDoubaoWorkUIA launches Windows PowerShell (5.1) with the embedded UI
// Automation helper. 0 = switched to the tab, 2 = no such tab before timeout,
// 3 = helper/Feishu could not be started, 4 = helper timed out.
func runDoubaoWorkUIA() (int, string) {
	ps, err := doubaoWorkPowerShell()
	if err != nil {
		return doubaoResultFailed, "Windows PowerShell not found: " + err.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 32*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ps,
		"-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(doubaoUIAScript))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return doubaoResultTimeout, "UI Automation helper timed out"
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
		return doubaoResultFailed, err.Error() + " " + stderr.String()
	}
	return doubaoResultOK, ""
}

// doubaoUIAScript is the Windows PowerShell 5.1 UI Automation helper. It is
// sent as UTF-16LE Base64 via -EncodedCommand so the Chinese tab label is
// never affected by the active ANSI code page.
const doubaoUIAScript = `$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Continue'
try {
    Add-Type -AssemblyName UIAutomationClient
    Add-Type -AssemblyName UIAutomationTypes
    Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
public static class DoubaoWindowNative {
    [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
}
"@
} catch {
    exit 3
}

$targetNames = @('豆包工作', 'Doubao Work')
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
                    try {
                        $wp = $win.GetCurrentPattern([System.Windows.Automation.WindowPattern]::Pattern)
                        if ($wp.Current.WindowVisualState -eq [System.Windows.Automation.WindowVisualState]::Minimized) {
                            $wp.SetWindowVisualState([System.Windows.Automation.WindowVisualState]::Normal)
                        }
                    } catch { }
                    [DoubaoWindowNative]::SetForegroundWindow([IntPtr]$win.Current.NativeWindowHandle) | Out-Null
                    exit 0
                }
            } catch { }
        }
    }
    Start-Sleep -Milliseconds 350
}
exit 2
`

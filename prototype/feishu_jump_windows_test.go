//go:build windows

package main

import (
	"encoding/base64"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

func TestFeishuJumpResultNotices(t *testing.T) {
	for _, entry := range []*feishuEntry{doubaoWorkEntry, xiaoliuEntry} {
		a := &winApp{pet: &Pet{}}
		cases := []struct {
			code int
			want string
		}{
			{feishuResultOK, entry.openedNotice},
			{feishuResultNotFound, entry.notFoundNotice},
			{feishuResultFailed, entry.failedNotice},
			{feishuResultTimeout, entry.failedNotice},
			{99, entry.failedNotice},
		}
		for _, c := range cases {
			now := time.Now()
			a.feishuJumping = true
			a.feishuPending = entry
			a.finishFeishuJump(c.code)
			if a.feishuJumping || a.feishuPending != nil {
				t.Fatalf("%s finish(%d) left jump state active", entry.key, c.code)
			}
			if a.pet.bubbleText != c.want {
				t.Fatalf("%s finish(%d): bubble=%q want %q", entry.key, c.code, a.pet.bubbleText, c.want)
			}
			if a.pet.bubbleStart.Before(now) || a.pet.bubbleHideAt.Sub(a.pet.bubbleStart) != bubbleHold {
				t.Fatalf("%s finish(%d): timing start=%v hide=%v", entry.key, c.code, a.pet.bubbleStart, a.pet.bubbleHideAt)
			}
		}
	}
}

func TestFeishuJumpIsAsynchronousAndGuardsDoubleClick(t *testing.T) {
	oldLauncher, oldPost := feishuWorkLauncher, feishuPostResult
	t.Cleanup(func() { feishuWorkLauncher, feishuPostResult = oldLauncher, oldPost })
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	feishuWorkLauncher = func(_ *winApp, entry *feishuEntry, _ rect) (int, string) {
		if entry != doubaoWorkEntry {
			t.Errorf("launcher got entry %v, want doubaoWorkEntry", entry.key)
		}
		calls.Add(1)
		close(started)
		<-release
		return feishuResultOK, ""
	}
	results := make(chan int, 2)
	feishuPostResult = func(_ uintptr, code int) { results <- code }

	a := &winApp{pet: &Pet{}}
	now := time.Now()
	a.jumpToFeishu(doubaoWorkEntry, now)
	if !a.feishuJumping || a.feishuPending != doubaoWorkEntry || a.pet.bubbleText != doubaoWorkEntry.openingNotice {
		t.Fatalf("opening state jumping=%v pending=%v bubble=%q", a.feishuJumping, a.feishuPending, a.pet.bubbleText)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("launcher did not start asynchronously")
	}
	// A second click while the helper is still running must not spawn another
	// PowerShell process or overwrite the opening notice.
	a.jumpToFeishu(doubaoWorkEntry, now.Add(time.Second))
	// Meanwhile clicking the *other* entry must also be ignored; only one
	// helper may run at a time and the pending result must stay with the first.
	a.jumpToFeishu(xiaoliuEntry, now.Add(2*time.Second))
	if calls.Load() != 1 || a.feishuPending != doubaoWorkEntry || a.pet.bubbleText != doubaoWorkEntry.openingNotice {
		t.Fatalf("double click: calls=%d pending=%v bubble=%q", calls.Load(), a.feishuPending, a.pet.bubbleText)
	}
	close(release)
	select {
	case code := <-results:
		if code != feishuResultOK {
			t.Fatalf("posted code=%d, want %d", code, feishuResultOK)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("launcher result was not posted")
	}
	if calls.Load() != 1 {
		t.Fatalf("launcher calls=%d, want 1", calls.Load())
	}
	a.finishFeishuJump(feishuResultOK)
	if a.feishuJumping || a.feishuPending != nil || a.pet.bubbleText != doubaoWorkEntry.openedNotice {
		t.Fatalf("after finish: jumping=%v pending=%v bubble=%q", a.feishuJumping, a.feishuPending, a.pet.bubbleText)
	}
}

func TestXiaoliuEntryJumpsAndShowsItsOwnNotices(t *testing.T) {
	oldLauncher, oldPost := feishuWorkLauncher, feishuPostResult
	t.Cleanup(func() { feishuWorkLauncher, feishuPostResult = oldLauncher, oldPost })
	posted := make(chan int, 1)
	feishuWorkLauncher = func(_ *winApp, entry *feishuEntry, _ rect) (int, string) {
		if entry != xiaoliuEntry {
			return feishuResultFailed, "wrong entry"
		}
		return feishuResultNotFound, "test not found"
	}
	feishuPostResult = func(_ uintptr, code int) { posted <- code }

	a := &winApp{pet: &Pet{}}
	a.jumpToFeishu(xiaoliuEntry, time.Now())
	if a.feishuPending != xiaoliuEntry || a.pet.bubbleText != xiaoliuEntry.openingNotice {
		t.Fatalf("opening: pending=%v bubble=%q", a.feishuPending, a.pet.bubbleText)
	}
	select {
	case code := <-posted:
		if code != feishuResultNotFound {
			t.Fatalf("posted code=%d, want %d", code, feishuResultNotFound)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("xiaoliu launcher result was not posted")
	}
	a.finishFeishuJump(feishuResultNotFound)
	if a.feishuJumping || a.feishuPending != nil || a.pet.bubbleText != xiaoliuEntry.notFoundNotice {
		t.Fatalf("after finish: jumping=%v pending=%v bubble=%q", a.feishuJumping, a.feishuPending, a.pet.bubbleText)
	}
	if a.pet.bubbleText == doubaoWorkEntry.notFoundNotice {
		t.Fatal("xiaoliu result used the doubao notice")
	}
}

func decodeFeishuUIAScript(t *testing.T, entry *feishuEntry) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encodePowerShell(feishuUIAScript(entry.tabNames)))
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	return string(utf16.Decode(units))
}

func TestFeishuUIACommandEncodesTargetsAndRoute(t *testing.T) {
	common := []string{
		"SelectionItemPattern",
		"UIAutomationClient",
		"HKEY_CLASSES_ROOT\\feishu\\shell\\open\\command",
		"FEISHU_HWND=",
	}
	for _, entry := range []*feishuEntry{doubaoWorkEntry, xiaoliuEntry} {
		script := decodeFeishuUIAScript(t, entry)
		for _, need := range entry.tabNames {
			if !strings.Contains(script, "'"+need+"'") {
				t.Errorf("%s script is missing target %q", entry.key, need)
			}
		}
		for _, need := range common {
			if !strings.Contains(script, need) {
				t.Errorf("%s script is missing %q", entry.key, need)
			}
		}
		if strings.Contains(script, feishuTargetPlaceholder) {
			t.Errorf("%s script still contains the target placeholder", entry.key)
		}
		if strings.ContainsRune(script, '\r') {
			t.Errorf("%s script should use LF line endings", entry.key)
		}
	}
	if script := feishuUIAScript(doubaoWorkEntry.tabNames); strings.Contains(script, "小刘") {
		t.Error("doubao script should not contain the xiaoliu tab name")
	}
	if script := feishuUIAScript(xiaoliuEntry.tabNames); strings.Contains(script, "豆包工作") {
		t.Error("xiaoliu script should not contain the doubao tab name")
	}
	if script := feishuUIAScript([]string{"a'b"}); !strings.Contains(script, "@('a''b')") {
		t.Error("single quotes in tab names should be escaped for PowerShell")
	}
}

func TestParseFeishuWindowHandle(t *testing.T) {
	h, ok := parseFeishuWindowHandle("noise\r\nFEISHU_HWND=123456\r\n")
	if !ok || h != 123456 {
		t.Fatalf("parseFeishuWindowHandle = %#x, %v; want 123456, true", h, ok)
	}
	if _, ok := parseFeishuWindowHandle("FEISHU_HWND=0"); ok {
		t.Fatal("zero window handle should be rejected")
	}
	if _, ok := parseFeishuWindowHandle("nothing here"); ok {
		t.Fatal("missing marker should be rejected")
	}
}

func TestWindowsPowerShellPathExists(t *testing.T) {
	ps, err := windowsPowerShell()
	if err != nil {
		t.Fatalf("Windows PowerShell lookup failed: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(ps), "powershell.exe") {
		t.Fatalf("unexpected helper executable: %q", ps)
	}
}

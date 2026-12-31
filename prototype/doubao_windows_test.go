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

func TestDoubaoWorkResultNotices(t *testing.T) {
	a := &winApp{pet: &Pet{}}
	cases := []struct {
		code int
		want string
	}{
		{doubaoResultOK, doubaoOpenedNotice},
		{doubaoResultNotFound, doubaoNotFoundNotice},
		{doubaoResultFailed, doubaoFailedNotice},
		{doubaoResultTimeout, doubaoFailedNotice},
		{99, doubaoFailedNotice},
	}
	for _, c := range cases {
		now := time.Now()
		a.doubaoOpening = true
		a.finishDoubaoWork(c.code)
		if a.doubaoOpening {
			t.Fatalf("finishDoubaoWork(%d) left doubaoOpening=true", c.code)
		}
		if a.pet.bubbleText != c.want {
			t.Fatalf("finishDoubaoWork(%d): bubble=%q want %q", c.code, a.pet.bubbleText, c.want)
		}
		if a.pet.bubbleStart.Before(now) || a.pet.bubbleHideAt.Sub(a.pet.bubbleStart) != bubbleHold {
			t.Fatalf("finishDoubaoWork(%d): timing start=%v hide=%v", c.code, a.pet.bubbleStart, a.pet.bubbleHideAt)
		}
	}
}

func TestOpenDoubaoWorkIsAsynchronousAndGuardsDoubleClick(t *testing.T) {
	oldLauncher, oldPost := doubaoWorkLauncher, doubaoPostResult
	t.Cleanup(func() { doubaoWorkLauncher, doubaoPostResult = oldLauncher, oldPost })
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	doubaoWorkLauncher = func() (int, string) {
		calls.Add(1)
		close(started)
		<-release
		return doubaoResultOK, ""
	}
	results := make(chan int, 2)
	doubaoPostResult = func(_ uintptr, code int) { results <- code }

	a := &winApp{pet: &Pet{}}
	now := time.Now()
	a.openDoubaoWork(now)
	if !a.doubaoOpening || a.pet.bubbleText != doubaoOpeningNotice {
		t.Fatalf("opening state=%v bubble=%q", a.doubaoOpening, a.pet.bubbleText)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("launcher did not start asynchronously")
	}
	// A second click while the helper is still running must not spawn another
	// PowerShell process or overwrite the opening notice.
	a.openDoubaoWork(now.Add(time.Second))
	if calls.Load() != 1 || a.pet.bubbleText != doubaoOpeningNotice {
		t.Fatalf("double click: calls=%d bubble=%q", calls.Load(), a.pet.bubbleText)
	}
	close(release)
	select {
	case code := <-results:
		if code != doubaoResultOK {
			t.Fatalf("posted code=%d, want %d", code, doubaoResultOK)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("launcher result was not posted")
	}
	if calls.Load() != 1 {
		t.Fatalf("launcher calls=%d, want 1", calls.Load())
	}
	a.finishDoubaoWork(doubaoResultOK)
	if a.doubaoOpening || a.pet.bubbleText != doubaoOpenedNotice {
		t.Fatalf("after finish: opening=%v bubble=%q", a.doubaoOpening, a.pet.bubbleText)
	}
}

func TestDoubaoUIACommandEncodesLabelAndRoute(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(encodePowerShell(doubaoUIAScript))
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	script := string(utf16.Decode(units))
	for _, need := range []string{
		"豆包工作",
		"Doubao Work",
		"SelectionItemPattern",
		"SetForegroundWindow",
		"UIAutomationClient",
		"HKEY_CLASSES_ROOT\\feishu\\shell\\open\\command",
	} {
		if !strings.Contains(script, need) {
			t.Errorf("encoded UIA script is missing %q", need)
		}
	}
	if strings.ContainsRune(doubaoUIAScript, '\r') {
		t.Error("UIA script should use LF line endings before UTF-16 encoding")
	}
}

func TestDoubaoWorkPowerShellPathExists(t *testing.T) {
	ps, err := doubaoWorkPowerShell()
	if err != nil {
		t.Fatalf("Windows PowerShell lookup failed: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(ps), "powershell.exe") {
		t.Fatalf("unexpected helper executable: %q", ps)
	}
}

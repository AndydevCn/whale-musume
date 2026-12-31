//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAppShortcutNotices(t *testing.T) {
	for _, entry := range []*appEntry{deepSeekHarnessApp, workBuddyApp, chatGPTApp} {
		a := &winApp{pet: &Pet{}}
		cases := []struct {
			code int
			want string
		}{
			{appResultOK, entry.openedNotice},
			{appResultNotFound, entry.notFoundNotice},
			{appResultFailed, entry.failedNotice},
			{appResultTimeout, entry.failedNotice},
			{99, entry.failedNotice},
		}
		for _, c := range cases {
			now := time.Now()
			a.appOpening = true
			a.appPending = entry
			a.finishAppOpen(c.code)
			if a.appOpening || a.appPending != nil {
				t.Fatalf("%s finish(%d) left state active", entry.key, c.code)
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

func TestAppOpenIsAsynchronousAndGuardsDoubleClick(t *testing.T) {
	oldOpener, oldPost := appOpener, appPostResult
	t.Cleanup(func() { appOpener, appPostResult = oldOpener, oldPost })
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	appOpener = func(_ *winApp, entry *appEntry, _ rect) (int, string) {
		if entry != deepSeekHarnessApp {
			t.Errorf("opener got entry %v, want deepSeekHarnessApp", entry.key)
		}
		calls.Add(1)
		close(started)
		<-release
		return appResultOK, ""
	}
	results := make(chan int, 2)
	appPostResult = func(_ uintptr, code int) { results <- code }

	a := &winApp{pet: &Pet{}}
	now := time.Now()
	a.openApp(deepSeekHarnessApp, now)
	if !a.appOpening || a.appPending != deepSeekHarnessApp || a.pet.bubbleText != deepSeekHarnessApp.openingNotice {
		t.Fatalf("opening state opening=%v pending=%v bubble=%q", a.appOpening, a.appPending, a.pet.bubbleText)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("app opener did not start asynchronously")
	}
	a.openApp(deepSeekHarnessApp, now.Add(time.Second))
	a.openApp(workBuddyApp, now.Add(2*time.Second))
	if calls.Load() != 1 || a.appPending != deepSeekHarnessApp || a.pet.bubbleText != deepSeekHarnessApp.openingNotice {
		t.Fatalf("double click: calls=%d pending=%v bubble=%q", calls.Load(), a.appPending, a.pet.bubbleText)
	}
	close(release)
	select {
	case code := <-results:
		if code != appResultOK {
			t.Fatalf("posted code=%d, want %d", code, appResultOK)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("app opener result was not posted")
	}
	a.finishAppOpen(appResultOK)
	if a.appOpening || a.appPending != nil || a.pet.bubbleText != deepSeekHarnessApp.openedNotice {
		t.Fatalf("after finish: opening=%v pending=%v bubble=%q", a.appOpening, a.appPending, a.pet.bubbleText)
	}

	// A Feishu jump in progress must also block app opens.
	a.feishuJumping = true
	a.openApp(workBuddyApp, now.Add(3*time.Second))
	if calls.Load() != 1 || a.appOpening || a.appPending != nil {
		t.Fatalf("app open was not blocked while Feishu jump runs: calls=%d opening=%v pending=%v", calls.Load(), a.appOpening, a.appPending)
	}
	a.feishuJumping = false
}

func TestAppShortcutMenuOrder(t *testing.T) {
	items := contextMenuItems()
	want := []string{
		"跳转到豆包工作",
		"跳转到小刘",
		"",
		"打开 DeepSeek Harness",
		"打开 WorkBuddy",
		"打开 ChatGPT",
		"",
		"投喂小点心",
		"戳一下",
		"夸夸 鲸鱼娘",
		"",
		"桌宠尺寸 ⇄ 切换 (小/中/大/自适应)",
		"回到原位",
		"开机自启动",
		"",
		"关闭菜单",
		"退出",
	}
	if len(items) != len(want) {
		t.Fatalf("menu has %d entries, want %d", len(items), len(want))
	}
	for i, item := range items {
		if item.label != want[i] {
			t.Fatalf("menu[%d].label=%q, want %q", i, item.label, want[i])
		}
		if want[i] == "" && item.id != 0 {
			t.Fatalf("menu[%d] is a separator label but id=%d", i, item.id)
		}
		if want[i] != "" && item.id == 0 {
			t.Fatalf("menu[%d] %q has separator id", i, item.label)
		}
	}
	if items[3].id != idMenuOpenDSH || items[4].id != idMenuOpenWorkBuddy || items[5].id != idMenuOpenChatGPT {
		t.Fatalf("app menu ids = %d,%d,%d", items[3].id, items[4].id, items[5].id)
	}
	if idMenuOpenDSH != 11 || idMenuOpenWorkBuddy != 12 || idMenuOpenChatGPT != 13 {
		t.Fatalf("unexpected app menu ids: %d,%d,%d", idMenuOpenDSH, idMenuOpenWorkBuddy, idMenuOpenChatGPT)
	}
}

func TestAppEntryMatchesWindowPath(t *testing.T) {
	cases := []struct {
		entry *appEntry
		path  string
		want  bool
	}{
		{deepSeekHarnessApp, `D:\Program Files\DeepSeek Harness\DeepSeek Harness.exe`, true},
		{deepSeekHarnessApp, `C:\Tools\deepseek harness.exe`, true},
		{deepSeekHarnessApp, `C:\Tools\notepad.exe`, false},
		{workBuddyApp, `D:\Program Files\WorkBuddy\versions\5.14.2\WorkBuddy-app.exe`, true},
		{workBuddyApp, `D:\Program Files\WorkBuddy\WorkBuddy.exe`, true},
		{workBuddyApp, `C:\Tools\WorkBuddy-other.exe`, false},
		{chatGPTApp, `C:\Program Files\WindowsApps\OpenAI.Codex_26.1218.14179.0_x64__2p2nqsd0c76g0\app\ChatGPT.exe`, true},
		{chatGPTApp, `C:\Users\me\AppData\Local\Programs\ChatGPT\ChatGPT.exe`, false},
		{chatGPTApp, `C:\Program Files\WindowsApps\Other.Package_1.0\app\ChatGPT.exe`, false},
	}
	for _, c := range cases {
		if got := c.entry.matchesWindowPath(c.path); got != c.want {
			t.Errorf("%s matchesWindowPath(%q)=%v, want %v", c.entry.key, c.path, got, c.want)
		}
	}
}

func TestStartAppsMatching(t *testing.T) {
	apps := []startApp{
		{Name: "ChatGPT", AppID: "OpenAI.Codex_2p2nqsd0c76g0!App"},
		{Name: "DeepSeek Harness", AppID: "com.deepseek.dsh"},
		{Name: "WorkBuddy", AppID: `D:\Program Files\WorkBuddy\WorkBuddy.exe`},
		{Name: "ChatGPT Classic", AppID: "classic"},
	}
	checks := []struct {
		entry  *appEntry
		kind   string
		target string
	}{
		{deepSeekHarnessApp, "aumid", "com.deepseek.dsh"},
		{workBuddyApp, "exe", `D:\Program Files\WorkBuddy\WorkBuddy.exe`},
		{chatGPTApp, "aumid", "OpenAI.Codex_2p2nqsd0c76g0!App"},
	}
	for _, c := range checks {
		got, ok := targetFromStartApps(apps, c.entry)
		if !ok {
			t.Fatalf("%s: no Start-apps match", c.entry.key)
		}
		if got.Kind != c.kind || got.Target != c.target {
			t.Fatalf("%s: target=%+v, want kind=%s target=%q", c.entry.key, got, c.kind, c.target)
		}
	}
	unknown := &appEntry{key: "unknown", startAppName: "Does Not Exist"}
	if _, ok := targetFromStartApps(apps, unknown); ok {
		t.Fatal("unknown app should not match")
	}
	// The ChatGPT entry must only accept the OpenAI.Codex package prefix, not
	// any unrelated app that happens to be called ChatGPT.
	if _, ok := targetFromStartApps([]startApp{{Name: "ChatGPT", AppID: "classic"}}, chatGPTApp); ok {
		t.Fatal("non-OpenAI.Codex ChatGPT-like app should not match")
	}
}

func TestExePathFromDisplayIcon(t *testing.T) {
	cases := []struct{ in, want string }{
		{`D:\Program Files\DeepSeek Harness\DeepSeek Harness.exe,0`, `D:\Program Files\DeepSeek Harness\DeepSeek Harness.exe`},
		{`"C:\Program Files\WorkBuddy\WorkBuddy.exe",0`, `C:\Program Files\WorkBuddy\WorkBuddy.exe`},
		{`C:\Apps\Foo.exe`, `C:\Apps\Foo.exe`},
		{`C:\Apps\web.dll,0`, ``},
		{``, ``},
	}
	for _, c := range cases {
		if got := exePathFromDisplayIcon(c.in); got != c.want {
			t.Errorf("exePathFromDisplayIcon(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestAppCacheRoundTripAndValidation(t *testing.T) {
	oldPath := appCacheFilePath
	t.Cleanup(func() { appCacheFilePath = oldPath })
	dir := t.TempDir()
	appCacheFilePath = func() (string, error) { return filepath.Join(dir, "whale-musume", "apps.json"), nil }

	exePath := filepath.Join(dir, "DeepSeek Harness.exe")
	if err := os.WriteFile(exePath, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := appTarget{Kind: "exe", Target: exePath, Source: "test"}
	if err := rememberAppTarget(deepSeekHarnessApp, target); err != nil {
		t.Fatalf("rememberAppTarget: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "whale-musume", "apps.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"deepseek-harness"`) || !strings.Contains(string(raw), `"kind": "exe"`) {
		t.Fatalf("cache JSON unexpected: %s", raw)
	}
	c := loadAppCache()
	if c.Version != 1 || c.Apps["deepseek-harness"] != target {
		t.Fatalf("cache round trip = %+v", c)
	}
	resolved, err := resolveAppTarget(deepSeekHarnessApp)
	if err != nil || resolved.Target != exePath || resolved.Kind != "exe" {
		t.Fatalf("resolveAppTarget cache hit = %+v, %v", resolved, err)
	}
	if !appTargetUsable(appTarget{Kind: "aumid", Target: "OpenAI.Codex_2p2nqsd0c76g0!App"}) {
		t.Fatal("valid aumid should be usable")
	}
	if appTargetUsable(appTarget{Kind: "exe", Target: filepath.Join(dir, "missing.exe")}) {
		t.Fatal("missing exe should be unusable")
	}
	if appTargetUsable(appTarget{Kind: "url", Target: "https://example.com"}) {
		t.Fatal("unknown kind should be unusable")
	}

	forgetAppTarget(deepSeekHarnessApp.key)
	if _, ok := loadAppCache().Apps[deepSeekHarnessApp.key]; ok {
		t.Fatal("forgetAppTarget did not remove the entry")
	}
	if err := os.WriteFile(filepath.Join(dir, "whale-musume", "apps.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadAppCache(); len(got.Apps) != 0 {
		t.Fatalf("broken cache should load empty, got %+v", got)
	}
}

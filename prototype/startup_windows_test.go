//go:build windows

package main

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memStartupStore struct {
	m map[string]string
}

func (m *memStartupStore) readString(keyPath, valueName string) (string, bool, error) {
	v, ok := m.m[keyPath+"\x00"+valueName]
	return v, ok, nil
}

func (m *memStartupStore) writeString(keyPath, valueName, value string) error {
	if m.m == nil {
		m.m = make(map[string]string)
	}
	m.m[keyPath+"\x00"+valueName] = value
	return nil
}

func (m *memStartupStore) deleteValue(keyPath, valueName string) error {
	delete(m.m, keyPath+"\x00"+valueName)
	return nil
}

func TestStartupToggleUsesQuotedCurrentPath(t *testing.T) {
	oldKey, oldName, oldExec, oldStore := startupRunKeyPath, startupValueName, startupExecutable, startupRegistry
	t.Cleanup(func() {
		startupRunKeyPath, startupValueName, startupExecutable, startupRegistry = oldKey, oldName, oldExec, oldStore
	})
	store := &memStartupStore{}
	startupRegistry = store
	startupRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupValueName = "DSHWhalePet"
	fake := filepath.Join(t.TempDir(), "whale pet.exe")
	startupExecutable = func() (string, error) { return fake, nil }

	enabled, err := startupEnabled()
	if err != nil || enabled {
		t.Fatalf("fresh store: enabled=%v err=%v, want false,nil", enabled, err)
	}
	if err := setStartupEnabled(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if enabled, err = startupEnabled(); err != nil || !enabled {
		t.Fatalf("after enable: enabled=%v err=%v, want true,nil", enabled, err)
	}
	got := store.m[startupRunKeyPath+"\x00"+startupValueName]
	wantCmd := `"` + filepath.Clean(fake) + `"`
	if got != wantCmd {
		t.Fatalf("Run value=%q, want quoted absolute path %q", got, wantCmd)
	}
	if !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) {
		t.Fatalf("Run value must be quoted for paths with spaces: %q", got)
	}

	// A stale value pointing elsewhere must show as not enabled; toggling on
	// overwrites it with the current executable path.
	store.m[startupRunKeyPath+"\x00"+startupValueName] = `"C:\old location\whale-pet.exe"`
	if enabled, err := startupEnabled(); err != nil || enabled {
		t.Fatalf("stale path: enabled=%v err=%v, want false,nil", enabled, err)
	}
	if err := setStartupEnabled(true); err != nil {
		t.Fatal(err)
	}
	if enabled, err := startupEnabled(); err != nil || !enabled {
		t.Fatalf("after rewrite: enabled=%v err=%v", enabled, err)
	}

	if err := setStartupEnabled(false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if enabled, err := startupEnabled(); err != nil || enabled {
		t.Fatalf("after disable: enabled=%v err=%v, want false,nil", enabled, err)
	}
	// Disabling again is harmless (value already gone).
	if err := setStartupEnabled(false); err != nil {
		t.Fatalf("disable twice: %v", err)
	}
	if _, ok := store.m[startupRunKeyPath+"\x00"+startupValueName]; ok {
		t.Fatal("Run value should be deleted")
	}
}

type errorStartupStore struct{ err error }

func (e errorStartupStore) readString(string, string) (string, bool, error) {
	return "", false, e.err
}
func (e errorStartupStore) writeString(string, string, string) error { return e.err }
func (e errorStartupStore) deleteValue(string, string) error         { return e.err }

func TestStartupErrorsPropagate(t *testing.T) {
	oldExec, oldStore := startupExecutable, startupRegistry
	t.Cleanup(func() { startupExecutable, startupRegistry = oldExec, oldStore })
	startupExecutable = func() (string, error) { return `C:\fake\whale-pet.exe`, nil }
	sentinel := errors.New("registry denied")
	startupRegistry = errorStartupStore{err: sentinel}
	if _, err := startupEnabled(); !errors.Is(err, sentinel) {
		t.Fatalf("startupEnabled error=%v, want sentinel", err)
	}
	if err := setStartupEnabled(true); !errors.Is(err, sentinel) {
		t.Fatalf("setStartupEnabled error=%v, want sentinel", err)
	}
	if err := setStartupEnabled(false); !errors.Is(err, sentinel) {
		t.Fatalf("setStartupEnabled(false) error=%v, want sentinel", err)
	}
}

func TestStartupCommandFailsCleanlyIfExecutableUnknown(t *testing.T) {
	oldExec, oldStore := startupExecutable, startupRegistry
	t.Cleanup(func() { startupExecutable, startupRegistry = oldExec, oldStore })
	startupRegistry = &memStartupStore{}
	startupExecutable = func() (string, error) { return "", errors.New("no exe path") }
	if _, err := startupEnabled(); err == nil {
		t.Fatal("startupEnabled should propagate the executable-path error")
	}
	if err := setStartupEnabled(true); err == nil {
		t.Fatal("setStartupEnabled(true) should fail without an executable path")
	}
}

func TestStartupMenuCommandTogglesOnThenOff(t *testing.T) {
	oldExec, oldStore := startupExecutable, startupRegistry
	t.Cleanup(func() { startupExecutable, startupRegistry = oldExec, oldStore })
	store := &memStartupStore{}
	startupRegistry = store
	startupExecutable = func() (string, error) { return `C:\fake dir\whale-pet.exe`, nil }
	a := &winApp{pet: &Pet{}}
	key := startupRunKeyPath + "\x00" + startupValueName

	before := time.Now()
	a.handleMenuCommand(idMenuStartup)
	if got := store.m[key]; got != `"C:\fake dir\whale-pet.exe"` {
		t.Fatalf("first click should enable startup with quoted path, got %q", got)
	}
	if a.pet.bubbleText != startupOnNotice {
		t.Fatalf("after enabling, feedback bubble=%q want %q", a.pet.bubbleText, startupOnNotice)
	}
	if a.pet.bubbleStart.Before(before) || a.pet.bubbleHideAt.Sub(a.pet.bubbleStart) != bubbleHold {
		t.Fatalf("startup feedback timing start=%v hide=%v, want now / now+%v", a.pet.bubbleStart, a.pet.bubbleHideAt, bubbleHold)
	}
	a.handleMenuCommand(idMenuStartup)
	if _, ok := store.m[key]; ok {
		t.Fatal("second click should disable startup and remove the value")
	}
	if a.pet.bubbleText != startupOffNotice {
		t.Fatalf("after disabling, feedback bubble=%q want %q", a.pet.bubbleText, startupOffNotice)
	}
	if a.pet.bubbleHideAt.Sub(a.pet.bubbleStart) != bubbleHold {
		t.Fatalf("disable feedback timing=%v, want %v", a.pet.bubbleHideAt.Sub(a.pet.bubbleStart), bubbleHold)
	}
}

func TestStartupFailureShowsNotice(t *testing.T) {
	oldExec, oldStore := startupExecutable, startupRegistry
	t.Cleanup(func() { startupExecutable, startupRegistry = oldExec, oldStore })
	startupExecutable = func() (string, error) { return `C:\fake dir\whale-pet.exe`, nil }
	startupRegistry = errorStartupStore{err: errors.New("registry denied")}
	a := &winApp{pet: &Pet{}}
	a.handleMenuCommand(idMenuStartup)
	if a.pet.bubbleText != startupErrorNotice {
		t.Fatalf("failed toggle feedback bubble=%q want %q", a.pet.bubbleText, startupErrorNotice)
	}
}

func TestStartupNoticesRenderInBubble(t *testing.T) {
	for _, text := range []string{startupOnNotice, startupOffNotice, startupErrorNotice} {
		p, err := newPet(350, false, false)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		dst := image.NewRGBA(image.Rect(0, 0, p.winW, p.winH))
		renderFrame(p, now, dst)
		before := countOpaque(dst)
		p.showNotice(text, now)
		if p.bubbleText != text || !p.bubbleHideAt.Equal(now.Add(bubbleHold)) || p.bubbleCache != nil {
			t.Fatalf("showNotice(%q): text=%q start=%v hide=%v cache=%v", text, p.bubbleText, p.bubbleStart, p.bubbleHideAt, p.bubbleCache)
		}
		renderFrame(p, now.Add(300*time.Millisecond), dst)
		if after := countOpaque(dst); after <= before+1500 {
			t.Fatalf("startup notice %q did not add visible bubble pixels: before=%d after=%d", text, before, after)
		}
		if p.bubbleCache == nil || p.bubbleCache.sprite == nil {
			t.Fatalf("startup notice %q did not build a bubble sprite", text)
		}
		p.tick(now.Add(bubbleHold + bubbleFadeOut + time.Millisecond))
		if p.bubbleText != "" {
			t.Fatalf("startup notice %q should clear after fade-out, still present", text)
		}
	}
}

// Opt-in against the real Run key; skipped in the normal unit run because the
// default sandbox denies registry writes. It uses a throwaway value name.
func TestRealRegistryStartupStoreOptIn(t *testing.T) {
	if os.Getenv("WHALE_PET_REAL_REGISTRY") != "1" {
		t.Skip("set WHALE_PET_REAL_REGISTRY=1 to exercise the real HKCU Run key")
	}
	store := winStartupStore{}
	name := fmt.Sprintf("DSHWhalePetStoreProbe-%d", os.Getpid())
	t.Cleanup(func() { _ = store.deleteValue(startupRunKeyPath, name) })
	want := `"C:\probe path\whale pet.exe"`
	if err := store.writeString(startupRunKeyPath, name, want); err != nil {
		t.Fatalf("real registry write: %v", err)
	}
	got, ok, err := store.readString(startupRunKeyPath, name)
	if err != nil || !ok || got != want {
		t.Fatalf("real registry read: got=%q ok=%v err=%v want=%q", got, ok, err, want)
	}
	if err := store.deleteValue(startupRunKeyPath, name); err != nil {
		t.Fatalf("real registry delete: %v", err)
	}
	if _, ok, err := store.readString(startupRunKeyPath, name); err != nil || ok {
		t.Fatalf("after delete: ok=%v err=%v", ok, err)
	}
}

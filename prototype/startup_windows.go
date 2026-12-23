//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Startup is stored in the per-user Run key (no elevation required):
//
//	HKCU\Software\Microsoft\Windows\CurrentVersion\Run
//	  DSHWhalePet = "C:\full\path\to\whale-pet.exe"
//
// These are variables rather than constants only so registry tests can use a
// throwaway key and a fake executable path.
var (
	startupRunKeyPath              = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupValueName               = "DSHWhalePet"
	startupExecutable              = os.Executable
	startupRegistry   startupStore = winStartupStore{}
)

// startupStore is the tiny slice of registry behaviour we need. Keeping it
// behind an interface lets unit tests run without touching the real Run key
// (and without requiring registry-write permission in the test sandbox).
type startupStore interface {
	readString(keyPath, valueName string) (string, bool, error)
	writeString(keyPath, valueName, value string) error
	deleteValue(keyPath, valueName string) error
}

type winStartupStore struct{}

func (winStartupStore) readString(keyPath, valueName string) (string, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	defer k.Close()
	value, _, err := k.GetStringValue(valueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	return value, true, nil
}

func (winStartupStore) writeString(keyPath, valueName, value string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil && errors.Is(err, registry.ErrNotExist) {
		k, _, err = registry.CreateKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	}
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(valueName, value)
}

func (winStartupStore) deleteValue(keyPath, valueName string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func startupCommandFor(exePath string) string {
	return `"` + exePath + `"`
}

func currentStartupCommand() (string, error) {
	exe, err := startupExecutable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	return startupCommandFor(filepath.Clean(exe)), nil
}

// startupEnabled reports whether the Run value exists and points at this
// executable. A stale value pointing at an old/missing copy shows unchecked;
// clicking the item then overwrites it with the current path.
func startupEnabled() (bool, error) {
	want, err := currentStartupCommand()
	if err != nil {
		return false, err
	}
	got, exists, err := startupRegistry.readString(startupRunKeyPath, startupValueName)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	return strings.EqualFold(strings.TrimSpace(got), want), nil
}

func setStartupEnabled(on bool) error {
	if on {
		cmd, err := currentStartupCommand()
		if err != nil {
			return err
		}
		return startupRegistry.writeString(startupRunKeyPath, startupValueName, cmd)
	}
	return startupRegistry.deleteValue(startupRunKeyPath, startupValueName)
}

const (
	startupOnNotice    = "开机自启动已开启"
	startupOffNotice   = "开机自启动已关闭"
	startupErrorNotice = "开机自启动设置失败"
)

// toggleStartup flips the Run entry, logs the resulting state, and shows a
// short bubble so the user gets immediate confirmation after the native menu
// closes. Menu check state is read fresh on every right-click, so it always
// reflects the registry as well.
func (a *winApp) toggleStartup() {
	now := time.Now()
	enabled, err := startupEnabled()
	if err != nil {
		a.log("menu: startup read failed: %v", err)
		a.pet.showNotice(startupErrorNotice, now)
		return
	}
	want := !enabled
	if err := setStartupEnabled(want); err != nil {
		a.log("menu: startup set %v failed: %v", want, err)
		a.pet.showNotice(startupErrorNotice, now)
		return
	}
	if want {
		a.log("menu: startup -> on")
		a.pet.showNotice(startupOnNotice, now)
	} else {
		a.log("menu: startup -> off")
		a.pet.showNotice(startupOffNotice, now)
	}
}

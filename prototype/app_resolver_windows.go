//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Local application discovery/cache.
//
// The program never embeds an installation directory. On the first shortcut
// click it resolves the application from Windows metadata, then stores the
// resolved target in the current user's cache file:
//
//	%LOCALAPPDATA%\whale-musume\apps.json
//
// Supported target kinds:
//   - "exe":   an absolute executable path
//   - "aumid": a Start-menu/AppsFolder application ID, launched through
//     explorer.exe shell:AppsFolder\<id> (used for MSIX/Store apps)
//
// The file can be edited manually to provide an override if automatic
// discovery cannot find an application on a particular machine.
// WHALE_PET_APPS_FILE can point the cache at a different file (used by tests
// and useful for portable setups).
const appCacheVersion = 1

type appTarget struct {
	Kind   string `json:"kind"`             // "exe" or "aumid"
	Target string `json:"target"`           // path or AppsFolder ID
	Source string `json:"source,omitempty"` // how it was discovered
}

type appCacheData struct {
	Version int                  `json:"version"`
	Apps    map[string]appTarget `json:"apps"`
}

var appCacheFilePath = defaultAppCacheFile

func defaultAppCacheFile() (string, error) {
	if p := strings.TrimSpace(os.Getenv("WHALE_PET_APPS_FILE")); p != "" {
		return filepath.Clean(p), nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "whale-musume", "apps.json"), nil
}

func loadAppCache() appCacheData {
	empty := appCacheData{Version: appCacheVersion, Apps: map[string]appTarget{}}
	path, err := appCacheFilePath()
	if err != nil {
		return empty
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var got appCacheData
	if err := json.Unmarshal(raw, &got); err != nil {
		return empty
	}
	if got.Apps == nil {
		got.Apps = map[string]appTarget{}
	}
	if got.Version == 0 {
		got.Version = appCacheVersion
	}
	return got
}

func saveAppCache(c appCacheData) error {
	path, err := appCacheFilePath()
	if err != nil {
		return err
	}
	if c.Version == 0 {
		c.Version = appCacheVersion
	}
	if c.Apps == nil {
		c.Apps = map[string]appTarget{}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "apps-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func appTargetUsable(t appTarget) bool {
	switch t.Kind {
	case "exe":
		if strings.TrimSpace(t.Target) == "" {
			return false
		}
		st, err := os.Stat(t.Target)
		return err == nil && !st.IsDir()
	case "aumid":
		s := strings.TrimSpace(t.Target)
		return s != "" && !strings.ContainsAny(s, "\r\n")
	default:
		return false
	}
}

func rememberAppTarget(entry *appEntry, target appTarget) error {
	if entry == nil {
		return nil
	}
	c := loadAppCache()
	c.Apps[entry.key] = target
	return saveAppCache(c)
}

func forgetAppTarget(key string) {
	c := loadAppCache()
	if _, ok := c.Apps[key]; !ok {
		return
	}
	delete(c.Apps, key)
	_ = saveAppCache(c)
}

// resolveAppTarget returns a usable cached target or discovers and caches one.
func resolveAppTarget(entry *appEntry) (appTarget, error) {
	if entry == nil {
		return appTarget{}, errors.New("nil app entry")
	}
	c := loadAppCache()
	if t, ok := c.Apps[entry.key]; ok && appTargetUsable(t) {
		if t.Source == "" {
			t.Source = "cache"
		}
		return t, nil
	}
	t, ok, err := discoverAppTarget(entry)
	if err != nil {
		return appTarget{}, err
	}
	if !ok {
		return appTarget{}, fmt.Errorf("未找到 %s；可在本地 apps.json 的 %q 条目填写 kind/target", entry.displayName, entry.key)
	}
	c = loadAppCache()
	c.Apps[entry.key] = t
	_ = saveAppCache(c)
	return t, nil
}

type startApp struct {
	Name  string `json:"Name"`
	AppID string `json:"AppID"`
}

type startAppsEnvelope struct {
	Apps []startApp `json:"apps"`
}

func targetFromStartApps(apps []startApp, entry *appEntry) (appTarget, bool) {
	for _, app := range apps {
		name := strings.TrimSpace(app.Name)
		id := strings.TrimSpace(app.AppID)
		if id == "" {
			continue
		}
		if entry.startAppIDPrefix != "" {
			if strings.HasPrefix(id, entry.startAppIDPrefix) {
				return appTargetFromAppID(id), true
			}
			continue
		}
		if entry.startAppName != "" && strings.EqualFold(name, entry.startAppName) {
			return appTargetFromAppID(id), true
		}
	}
	return appTarget{}, false
}

// appTargetFromAppID classifies a Start-app ID. Normal desktop apps are
// registered by their executable path; MSIX apps and some installers expose a
// shell AppsFolder ID instead.
func appTargetFromAppID(appID string) appTarget {
	id := strings.TrimSpace(appID)
	kind := "aumid"
	if strings.HasSuffix(strings.ToLower(id), ".exe") {
		kind = "exe"
	}
	return appTarget{Kind: kind, Target: id, Source: "start-apps"}
}

func discoverAppTarget(entry *appEntry) (appTarget, bool, error) {
	var errs []string

	// Prefer an executable path for normal desktop applications: launching an
	// exe directly is more predictable than going through the shell.
	if entry.uninstallName != "" {
		if t, ok, err := discoverAppTargetFromUninstall(entry); err != nil {
			errs = append(errs, err.Error())
		} else if ok {
			return t, true, nil
		}
	}

	if entry.startAppName != "" || entry.startAppIDPrefix != "" {
		apps, err := listStartApps()
		if err != nil {
			errs = append(errs, err.Error())
		} else if t, ok := targetFromStartApps(apps, entry); ok {
			return t, true, nil
		}
	}

	if len(errs) > 0 {
		return appTarget{}, false, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return appTarget{}, false, nil
}

// listStartApps asks Windows' Start-menu app list for Name/AppID pairs.
// PowerShell is used because enumerating AppsFolder/AppX registrations from
// Go would require additional COM/WinRT bindings; the result is cached.
func listStartApps() ([]startApp, error) {
	ps, err := windowsPowerShell()
	if err != nil {
		return nil, fmt.Errorf("Windows PowerShell not found: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	const script = `$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
$apps = @(Get-StartApps | ForEach-Object { [pscustomobject]@{ Name = [string]$_.Name; AppID = [string]$_.AppID } })
[pscustomobject]@{ apps = $apps } | ConvertTo-Json -Compress -Depth 4
`
	cmd := exec.CommandContext(ctx, ps,
		"-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, errors.New("Get-StartApps timed out")
	}
	if err != nil {
		return nil, fmt.Errorf("Get-StartApps: %v: %s", err, truncateDiagnostic(stderr.String(), 300))
	}
	out := bytes.TrimPrefix(stdout.Bytes(), []byte{0xEF, 0xBB, 0xBF})
	var env startAppsEnvelope
	if err := json.Unmarshal(out, &env); err != nil {
		return nil, fmt.Errorf("parse Get-StartApps output: %w", err)
	}
	return env.Apps, nil
}

var uninstallRoots = []string{
	`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
	`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
}

// discoverAppTargetFromUninstall scans per-machine/per-user uninstall entries
// for DisplayIcon/InstallLocation. No machine-specific install path is baked
// into the binary; only the product's DisplayName substring is matched.
func discoverAppTargetFromUninstall(entry *appEntry) (appTarget, bool, error) {
	if entry.uninstallName == "" {
		return appTarget{}, false, nil
	}
	want := strings.ToLower(entry.uninstallName)
	for _, root := range uninstallRoots {
		for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			key, err := registry.OpenKey(hive, root, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			names, err := key.ReadSubKeyNames(-1)
			_ = key.Close()
			if err != nil {
				continue
			}
			for _, name := range names {
				sub, err := registry.OpenKey(hive, root+`\`+name, registry.QUERY_VALUE)
				if err != nil {
					continue
				}
				displayName, _, _ := sub.GetStringValue("DisplayName")
				if displayName == "" || !strings.Contains(strings.ToLower(displayName), want) {
					_ = sub.Close()
					continue
				}
				icon, _, _ := sub.GetStringValue("DisplayIcon")
				location, _, _ := sub.GetStringValue("InstallLocation")
				_ = sub.Close()

				if p := exePathFromDisplayIcon(icon); p != "" {
					if st, err := os.Stat(p); err == nil && !st.IsDir() {
						return appTarget{Kind: "exe", Target: p, Source: "uninstall-registry"}, true, nil
					}
				}
				if location != "" {
					location = os.ExpandEnv(strings.Trim(strings.TrimSpace(location), `"`))
					for _, exe := range entry.exeNames {
						p := filepath.Join(location, exe)
						if st, err := os.Stat(p); err == nil && !st.IsDir() {
							return appTarget{Kind: "exe", Target: p, Source: "uninstall-registry"}, true, nil
						}
					}
				}
			}
		}
	}
	return appTarget{}, false, nil
}

// exePathFromDisplayIcon extracts the executable path from a registry
// DisplayIcon value such as `C:\Apps\X\X.exe,0` or `"C:\Apps\X\X.exe",0`.
func exePathFromDisplayIcon(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : 1+i]
		}
	} else if i := strings.Index(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4]
	} else {
		return ""
	}
	s = os.ExpandEnv(strings.TrimSpace(s))
	if s == "" || !strings.HasSuffix(strings.ToLower(s), ".exe") {
		return ""
	}
	return s
}

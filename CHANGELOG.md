# Changelog

All notable changes to whale-musume are recorded here. Dates are local
(Asia/Shanghai).

## v1.3.0 — 2026-12-31

### Added

- New right-click shortcuts **「打开 DeepSeek Harness」**, **「打开 WorkBuddy」** and
  **「打开 ChatGPT」** (menu ids 11–13). The ChatGPT entry targets the
  **OpenAI.Codex** MSIX desktop app (Start-menu display name / window title
  `ChatGPT`), not the command-line `codex`.
- All five shortcuts (the two Feishu jumps and these three local apps) now move
  the target's main window to the monitor where the pet currently is, maximize
  it, and bring it to the foreground. Existing windows are reused; if an app is
  not running it is launched and its window awaited. A window already maximized
  on the pet's monitor is only foregrounded.
- Local app discovery with a per-user cache and **no installation paths in the
  source**: uninstall-registry `DisplayName`/`DisplayIcon`/`InstallLocation`
  (DeepSeek Harness, WorkBuddy), Windows Start-menu app list via
  `Get-StartApps` (name for DeepSeek Harness / WorkBuddy; AppID prefix
  `OpenAI.Codex_` for ChatGPT), or manual override. Resolved targets are stored
  in `%LOCALAPPDATA%\whale-musume\apps.json` as `{"kind":"exe"|"aumid",
  "target":"..."}`; `WHALE_PET_APPS_FILE` can point elsewhere. Cached exe files
  are validated on use, invalid entries are rediscovered, and an AUMID cache
  entry is dropped when launching it produces no window.
- Local-app bubbles: `正在打开 X...` → `已打开 X` / `未找到 X` / `打开 X 失败`
  (X = DeepSeek Harness, WorkBuddy, ChatGPT).
- The right-click menu now puts **two shortcut groups at the very top**:
  Feishu jumps (2 items), then local apps (3 items), with separator lines
  between them and the original items. The original interaction / settings /
  close-exit groups follow unchanged. Menu is now 13 items and 5 sections.

### Changed

- The Feishu UI Automation helper now only selects the sidebar tab and reports
  the selected top-level window handle; the shared DPI-aware Go window helper
  moves / maximizes / foregrounds that exact window.
- Shared Windows helpers added in `shortcut_window_windows.go`
  (`MonitorFromWindow`/`GetMonitorInfoW` work area lookup, top-level window and
  process-path inspection, `presentWindowMaximized`); application discovery and
  cache live in `app_resolver_windows.go`, the three app entries and async
  opening in `app_shortcuts_windows.go`.
- Docs generalized from `docs/feishu-shortcuts.md` to `docs/shortcuts.md`
  (Feishu jumps, local apps, path discovery/cache, monitor/maximize behavior,
  limits). README menu table/feature list/tree/limitations updated; `menu.png`
  and `startup-menu.png` refreshed with the 13-item menu.
- Tests: **40 passed + 1 opt-in real-registry skip** (8 new tests: menu order,
  app notices/async guards, window-path matching, Start-apps matching,
  DisplayIcon parsing, cache round-trip/validation, Feishu window-handle
  parsing); `gofmt` and `go vet` clean.

### Verification / limitations

- Live E2E (debug build, test pet on the secondary 1920×1080 monitor whose work
  area is `2880,0–4800,1032`; Feishu, DeepSeek Harness, WorkBuddy and ChatGPT
  all running): command 9 (豆包工作) 1.38 s, command 10 (小刘) 1.25 s, command 11
  (DeepSeek Harness) 0.06 s, command 12 (WorkBuddy) 0.19 s, command 13 (ChatGPT)
  1.76 s including first-time discovery. Each was verified `IsZoomed=True`,
  target monitor work area, and foreground window == target; Feishu tab
  selection was also verified; the cache file contained all three targets;
  original window placements, minimized states and the original Feishu tab were
  restored afterwards.
- AUMID activation was verified separately: `explorer.exe
  shell:AppsFolder\OpenAI.Codex_2p2nqsd0c76g0!App` restored and foregrounded the
  existing ChatGPT window.
- All three local apps were running during the E2E, so the "not running → launch"
  cold path was not exercised for them (to avoid closing the user's apps), and
  Feishu cold start remains untested. Only window maximize is implemented, not
  an app's borderless fullscreen mode. Discovery is limited to the sources
  above plus manual override; elevated apps may refuse control by a normal
  privilege pet; apps may persist a moved window position.

## v1.2.0 — 2026-12-31

### Added

- New right-click shortcut **「跳转到小刘」** (menu id 10) below 「跳转到豆包工作」.
  It selects the **小刘** tab in Feishu's left navigation with the same Windows
  UI Automation helper used for 豆包工作. Feedback bubbles: 「正在打开小刘...」 →
  「已切换到小刘」 / 「未找到小刘入口」 / 「打开小刘失败」.
- The two Feishu shortcuts now form their own menu group: their position is
  unchanged (after 「开机自启动」, before 「关闭菜单」/「退出」), with a separator
  above the group and one below it.

### Changed

- Refactored the shared implementation into `prototype/feishu_jump_windows.go`
  (renamed from `doubao_windows.go`): `feishuEntry` definitions for
  `doubaoWorkEntry` (`豆包工作` / `Doubao Work`) and `xiaoliuEntry` (`小刘`), one
  asynchronous helper, and a PowerShell UIA script whose target tab names are
  injected then encoded as UTF-16LE Base64. Only one helper may run at a time
  across both entries; a click on the other entry while one is running is ignored
  so two helpers cannot race or overwrite each other's result.
- Docs generalized from `docs/doubao-work-entry.md` to
  `docs/feishu-shortcuts.md`, covering requirements, the menu group, both sets
  of bubbles, why no AppLink is used, and limits. README menu table/feature list
  updated; new `docs/images/xiaoliu-feedback.png`; `menu.png` and
  `startup-menu.png` refreshed with the 10-item, 3-section menu.
- Replaced the 4 doubao tests with 5 generic Feishu-shortcut tests in
  `prototype/feishu_jump_windows_test.go` (both entries' notices, async +
  double-click/cross-entry guard, 小刘-specific result, encoded targets/route,
  PowerShell lookup) → total **32 passed + 1 opt-in real-registry skip**.

### Verification / limitations

- Live E2E (debug build, Feishu running, starting from 「消息」): command id 9
  switched to 豆包工作 in ~1.00–1.06 s; command id 10 switched to 小刘 in ~1.09 s.
  UIA reported the target tab `IsSelected=True`, the foreground window was
  Feishu, and the process exited 0.
- The 小刘 entry exists only in accounts/tenants that have that app; elsewhere
  the helper reports 「未找到小刘入口」. Both shortcuts still depend on Feishu's
  UIA tab names/control structure, so a future Feishu redesign can break them.
- Cold-starting Feishu (Feishu not running) remains untested to avoid closing
  the user's running Feishu; only the embedded start logic and unit tests cover
  that path.

## v1.1.0 — 2026-12-31

### Added

- New right-click menu item **「跳转到豆包工作」**. It opens Feishu desktop (if
  needed) and selects the **豆包工作** entry in Feishu's left sidebar. When
  Feishu is already open it switches the existing window to that tab and brings
  Feishu to the foreground.
- Implementation is an asynchronous Windows UI Automation helper (embedded
  Windows PowerShell 5.1 + .NET `UIAutomationClient`, launched hidden with
  `-EncodedCommand` UTF-16LE). It enumerates all Feishu top-level windows and
  looks for a `TabItem` named `豆包工作` / `Doubao Work`, then uses
  `SelectionItemPattern.Select()`. It starts Feishu through the registered
  `feishu` protocol command if no process/window exists.
- Opening/success/failure feedback bubbles: 「正在打开豆包工作...」→
  「已切换到豆包工作」/「未找到豆包工作入口」/「打开豆包工作失败」. Repeated
  clicks while the helper runs are ignored; the UI thread never blocks.
- New `docs/doubao-work-entry.md` explains requirements, behavior, why the
  public web AppLink was not used, and limits.
- 4 new tests (result notices, async/double-click guard, encoded command label,
  PowerShell lookup) → total 31 passed + 1 opt-in real-registry skip.

### Requirements / limitations

- Windows 10/11, Feishu desktop V7.75+ installed and logged in, with the
  「豆包工作」 entry enabled by the account/organization.
- UI Automation is not an official Feishu deep-link API; it depends on the tab
  label and control type, so a future Feishu redesign can break it (the app
  then shows a failure bubble). Cold-starting Feishu was not auto-tested to
  avoid closing the currently running Feishu used by the user; the running-
  Feishu path was tested live, switching from another tab to 豆包工作.

## v1.0.2 — 2026-12-23

Documentation screenshots cleanup; no functional changes.

### Images

- Replaced the README screenshots `bubble.png`, `menu.png`, `startup-menu.png`
  and `interactions.png` with fresh captures on a clean desktop background
  (all open windows minimized). Removed the Doubao floating ball / green
  widget and the previous DSH chat / other desktop content from those images.
- Recaptured the 16-frame `contact-sheet.png` on the same clean background.
- Removed unused `hero.png` (it carried an old app window edge).
- The `startup-feedback.png` preview remains a clean renderFrame composite on a
  neutral background.
- Git history was rewritten to remove the old screenshot blobs; v1.0.2 is the
  current single-commit source snapshot. See `CHANGELOG` v1.0.1 for the
  AGPL-3.0 license change and v1.0.0 for the feature list.

## v1.0.1 — 2026-12-23

License and copyright update; no functional or behavioral changes.

### License

- Original whale-musume code and documentation are now licensed under the
  **GNU Affero General Public License v3.0 (AGPL-3.0)**, matching the GNU
  license used by the author's other public projects. Copyright © 2026
  AndydevCn and whale-musume contributors.
- Upstream `dsh-whale-musume` artwork/dialogue remain available under their
  MIT license; the upstream copyright and license text
  (`prototype/LICENSE-dsh-whale-musume.txt`) are retained.
- The executable was rebuilt from this release's commit; behavior is the
  same as v1.0.0. The binary hash changed because Go embeds the new VCS
  revision.

## v1.0.0 — 2026-12-23

First public release.

### Desktop pet

- Pure Go + Win32 per-pixel-alpha layered window; no Electron, WebView, CGO,
  or browser runtime. Windows 10/11 x64, single portable executable.
- 17 embedded 512×512 transparent WebP poses from `dsh-whale-musume`.
- Original motion language translated to Go: absolute-time animation sampling,
  affine transforms, breathing/swaying, squash-swap-pop transitions, particles.
- Left-click head / belly / tail reactions, 3 quick head pats celebration,
  drag with pickup tilt, throw, slide-back and bounce.
- Borderless, always-on-top, focus-preserving, hidden from the taskbar;
  transparent areas are click-through.

### Right-click menu and dialogue

- Menu: 投喂小点心 · 戳一下 · 夸夸 鲸鱼娘 · 桌宠尺寸 ⇄ 切换 (small / medium /
  large / auto) · 回到原位 · 开机自启动 · 关闭菜单 · 退出.
- Feed / poke / praise show the matching `eat` / `angry` / `tail-swing` pose
  for 3 seconds plus particles.
- GDI-drawn speech bubbles with 10 lines per interaction from the upstream
  `DIALOGUE.interact` pools. 220 ms pop → 4.5 s hold → 180 ms fade; a white
  rounded card with border, tail and soft shadow.

### Multi-monitor and HiDPI

- Drag/clamp bounds use the entire Windows virtual desktop (including
  negative-coordinate monitors); “回到原位” returns to the primary work-area
  bottom-right.
- Per-monitor DPI rescaling (`WM_DPICHANGED` + `GetDpiForWindow` fallback):
  e.g. 350 px at 175% becomes 200 px at 100%, with preset base, motion
  amplitudes and bubble geometry scaled by the same factor.
- Drag anchor is rescaled with the window; resetting from a different-DPI
  monitor lands at the primary bottom-right in one shot.

### Startup option

- Right-click「开机自启动」writes
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\DSHWhalePet` as a quoted
  absolute path to the current exe; toggling again removes only that value.
- Native menu check mark reflects the actual registry value (a stale path
  shows unchecked and is overwritten on enable).
- After toggling, a bubble on top of the pet confirms「开机自启动已开启」/
  「开机自启动已关闭」; a failure shows「开机自启动设置失败」. Uses the same
  bubble timing as dialogue.

### Verification

- `go test ./...`: 27 passed; one opt-in real-registry test is skipped by
  default and passes with `WHALE_PET_REAL_REGISTRY=1` on this machine.
- Actual menu clicks verified with real HKCU Run writes and live window
  screenshots for enable → check mark → disable, on both the debug build and
  the final release exe.
- Source is Windows-only. Tested on Windows 11 x64, Go 1.27.5.

### Known limitations

- Only 17 of the 92 upstream poses are embedded.
- Bubble is rendered as a full sentence (no typewriter); trailing emoji are
  omitted.
- No tray icon, settings panel, persistence, growth stats or mini-games.
- Executable is unsigned, so SmartScreen may prompt on first launch.

# Changelog

All notable changes to whale-musume are recorded here. Dates are local
(Asia/Shanghai).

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

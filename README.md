# whale-musume

**鲸鱼娘桌面宠物（看板娘 / desktop pet mascot）**，脱胎于 [dsh-whale-musume](https://github.com/Sutera-Diffusus/dsh-whale-musume) 的 dsh 插件，从 DeepSeek Harness 中剥离出来做成的桌面宠物。

她住在你的 Windows 桌面上：会呼吸、会摇晃、会回应摸头，可以拖到任意一块屏幕；右键投喂、戳一下或夸夸她时，会用原版台词池里的句子跟你说话。整个程序是一个用纯 Go + Win32 实现的单文件 exe——没有 Electron、WebView 或浏览器运行时。

[![Latest release](https://img.shields.io/github/v/release/AndydevCn/whale-musume?display_name=tag)](https://github.com/AndydevCn/whale-musume/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![Platform: Windows x64](https://img.shields.io/badge/platform-Windows%20x64-0078d4.svg)](#系统要求)

![鲸鱼娘投喂气泡](docs/images/bubble.png)

## 下载与运行

前往 **[Releases](https://github.com/AndydevCn/whale-musume/releases/latest)** 下载最新的 `whale-pet.exe`。

1. 双击 `whale-pet.exe`，鲸鱼娘会出现在主屏工作区右下角。
2. 右键点击她打开菜单；选择「退出」才会真正关闭程序。
3. 想让她下次登录 Windows 时自动出现：右键 →「开机自启动」，看到菜单项前出现 ✓，同时头顶会弹出「开机自启动已开启」。

### 首次运行出现 SmartScreen /「未知发布者」提示

exe **没有做代码签名**。从浏览器下载的 Release 文件可能带有 Mark-of-the-Web（`Zone.Identifier`），首次运行时 Windows SmartScreen 可能提示「Windows 已保护你的电脑」。建议先确认 SHA-256 与 Release 的 `SHA256SUMS.txt` 一致，然后任选一种方式解除该文件的锁定：

**PowerShell（推荐）：**

```powershell
Unblock-File -LiteralPath .\whale-pet.exe
Start-Process .\whale-pet.exe
```

**或资源管理器：** 右键 `whale-pet.exe` →「属性」→「常规」→ 勾选「解除锁定 / Unblock」→「应用」→「确定」，然后再双击运行。

`Unblock-File` 只删除这个文件的 `Zone.Identifier` 流，**不会改变 exe 的内容或 SHA-256**；`Get-AuthenticodeSignature` 仍会显示 `NotSigned`，这是正常的。重新从浏览器下载后需要再做一次。不要为此全局关闭 SmartScreen；如果仍被拦截，也可以点「更多信息 → 仍要运行」，或从源码用 Go 自行构建。

### 系统要求

- Windows 10 / 11 x64
- 无运行库、无安装步骤；单个 exe 约 4.3 MiB
- 源码构建需要 Go 1.27.5（见 [`prototype/go.mod`](prototype/go.mod)）

## 怎么玩

| 操作 | 反应 |
| --- | --- |
| 左键点**头** | 抱头 `react-head` + 弹跳 + 粒子，约 2.6 秒后回待机 |
| 左键点**肚子** | 开心挥手 `react-belly` |
| 左键点**尾巴** | 炸毛 `react-tail` |
| 2 秒内连点 3 次头 | 星星眼庆祝 + 360° 旋转 + 12 个粒子 |
| 左键按住拖动 | 拎起 `pick-up`，随拖动倾斜；松手滑行、回弹回正；可跨显示器拖动 |
| 右键 → 跳转到豆包工作 | 打开飞书桌面端并切换到左侧导航的「豆包工作」，同时把飞书窗口移到桌宠所在屏幕并最大化（需已登录飞书且账号/企业已开启入口）；气泡反馈正在打开/成功/失败 |
| 右键 → 跳转到小刘 | 打开飞书桌面端并切换到左侧导航的「小刘」应用，同时把飞书窗口移到桌宠所在屏幕并最大化（需本机飞书里存在该入口）；气泡反馈正在打开/成功/失败 |
| 右键 → 打开 DeepSeek Harness | 复用已运行窗口或启动它，移到桌宠所在屏幕并最大化；启动失败或找不到时气泡提示 |
| 右键 → 打开 WorkBuddy | 复用已运行窗口或启动它，移到桌宠所在屏幕并最大化；启动失败或找不到时气泡提示 |
| 右键 → 打开 ChatGPT | 复用或启动 OpenAI.Codex 的 ChatGPT 商店应用（不是命令行 codex），移到桌宠所在屏幕并最大化 |
| 右键 → 投喂小点心 | `eat` 姿势 + 粒子 + 随机气泡台词 |
| 右键 → 戳一下 | `angry` 姿势 + 粒子 + 随机气泡台词 |
| 右键 → 夸夸 鲸鱼娘 | `tail-swing` 姿势 + 粒子 + 随机气泡台词 |
| 右键 → 桌宠尺寸 ⇄ 切换 | 自适应 → 小 → 中 → 大 → 自适应，循环切换并保持窗口中心 |
| 右键 → 回到原位 | 回到主屏工作区右下角 |
| 右键 → 开机自启动 | 开关当前用户的登录启动项；已开启时项前有 ✓；点击后气泡反馈开启/关闭/失败 |
| 右键 → 关闭菜单 / 退出 | 「关闭菜单」只收起菜单；「退出」关闭程序 |

没有托盘图标、没有常驻任务栏按钮，这是有意的“桌面摆件”设计。所有操作都在右键菜单里。
右键菜单**最上方是两个快捷分组**：先「飞书跳转」（跳转到豆包工作 / 跳转到小刘），再「本地应用」（打开 DeepSeek Harness / WorkBuddy / ChatGPT），两个分组与其他项目之间都有分割线；其余互动、设置、关闭 / 退出排在后面。五个快捷入口都会把目标窗口移到**桌宠当前所在的显示器并最大化**；已运行则复用现有窗口，未运行才启动。这里的“全屏”是窗口最大化，不是无边框全屏。

### 更多预览

| 右键菜单 | 开启开机自启动后的菜单 |
| --- | --- |
| ![右键菜单](docs/images/menu.png) | ![开机自启动已勾选](docs/images/startup-menu.png) |

| 点击开机自启动后的气泡反馈 | 互动/尺寸截图拼版 |
| --- | --- |
| ![开机自启动反馈](docs/images/startup-feedback.png) | ![互动气泡](docs/images/interactions.png) |

| 跳转到豆包工作 | 跳转到小刘 |
| --- | --- |
| ![已切换到豆包工作](docs/images/doubao-feedback.png) | ![已切换到小刘](docs/images/xiaoliu-feedback.png) |

更完整的 16 个动作/姿势瞬间拼版见 [`docs/images/contact-sheet.png`](docs/images/contact-sheet.png)。

## 特性

- **原版表现语言**：动作、呼吸、摇摆、换图过渡用绝对时间采样 + 仿射矩阵还原；不是 Live2D，也不是逐帧动画，而是上游的 512×512 透明立绘 + CSS 动效翻译成 Go 的 CPU 渲染器。
- **原版台词池**：投喂 / 戳 / 夸夸的正向反馈台词取自 `dsh-whale-musume` 的 `DIALOGUE.interact.{feed,poke,praise}`，每组 10 条，随机抽取。
- **手绘感对话气泡**：GDI 中文测量与折行、圆角白底、灰边、小尾巴、柔和阴影；220ms 弹出 → 显示 4.5s → 180ms 淡出。气泡是窗口内自绘的，不是额外窗口。
- **多显示器**：拖拽范围是 Windows 虚拟桌面（包括负坐标副屏），不会被主屏工作区拉回；「回到原位」回主屏右下角。
- **每屏 DPI 自适应**：跨不同缩放比例的显示器时按目标屏 DPI 重新缩放（如 350px@175% ↔ 200px@100%），预设档位、位移幅度、气泡尺寸同步换算，视觉大小一致。
- **开机自启动**：只写当前用户 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\DSHWhalePet`，值为带引号的当前 exe 绝对路径，不需要管理员权限；再次点击即删除。开关只有当前 exe 与记录路径一致时才显示 ✓。
- **快捷入口（菜单最上方）**：飞书跳转用 Windows UI Automation 选中左侧导航标签；本地应用自动发现 exe / 商店 AUMID，并缓存到 `%LOCALAPPDATA%\whale-musume\apps.json`（不写死安装路径；可用 `WHALE_PET_APPS_FILE` 指定别的缓存文件，或手动编辑覆盖）。五个入口都会把目标窗口移到桌宠所在屏幕并最大化，复用已运行窗口；同一时间只运行一个操作。菜单里的「打开 ChatGPT」是 **OpenAI.Codex** 商店应用（开始菜单显示名 ChatGPT），不是命令行 `codex`。详见 [docs/shortcuts.md](docs/shortcuts.md)。
- **轻量、透明、置顶**：`UpdateLayeredWindow` 逐像素 alpha 的分层窗口；透明区域点击穿透，不抢焦点，不出现在任务栏。
- **纯 Go**：`CGO_ENABLED=0`；第三方依赖只有 `golang.org/x/image`（WebP 解码 + CatmullRom 预缩放）和 `golang.org/x/sys`（注册表，仅用于开机自启动）。

## 技术速览

```text
prototype/
├── main.go                 入口、DPI 感知、命令行参数
├── anim.go                 贝塞尔/关键帧、仿射矩阵、动作采样
├── pet.go                  桌宠状态机：mood/动作/拖拽/粒子/气泡/DPI
├── render.go               每帧 CPU 渲染：逆仿射采样、粒子、预乘 alpha
├── window_windows.go       Win32 窗口、WndProc、菜单、分层窗口
├── bubble_windows.go       GDI 文字量排 + 气泡/尾巴/阴影 sprite
├── dialogue.go             30 条原版互动台词
├── startup_windows.go      HKCU Run 开机自启动开关
├── feishu_jump_windows.go  飞书跳转（豆包工作 / 小刘）：UIA 选标签并回报窗口句柄
├── shortcut_window_windows.go  显示器/窗口查找、移到桌宠屏幕并最大化
├── app_resolver_windows.go     本地应用发现 + 本地缓存（无写死路径）
├── app_shortcuts_windows.go    打开 DeepSeek Harness / WorkBuddy / ChatGPT
├── assets.go               go:embed 17 张 WebP 立绘
└── *_test.go               40 个测试（动画/渲染/气泡/菜单/DPI/多屏/自启动/飞书跳转/应用入口与路径缓存）
```

渲染循环由 10ms 的 `WM_TIMER` 驱动：读取光标的**绝对屏幕坐标** → 状态推进 → 在复用的 RGBA 帧缓冲上做逆仿射双线性采样和预乘 alpha 合成 → 转 BGRA 写入 `UpdateLayeredWindow`。拖拽用绝对光标位置，所以窗口自身移动不会反馈成抖动。

想深入了解从上游 JS/CSS 到 Go 的逐项映射，见中文技术长文 **[docs/implementation-guide.md](docs/implementation-guide.md)**。

## 从源码构建

在 Windows 上（PowerShell）：

```powershell
cd prototype
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o ..\whale-pet.exe .
```

首次构建若需拉模块，`go mod download` 会根据 [`prototype/go.sum`](prototype/go.sum) 校验。`-H=windowsgui` 让双击时不弹控制台；需要看状态日志可自行去掉这个 flag（或加 `-v` 运行调试构建）。

### 命令行参数

```text
whale-pet.exe                    默认右下角、200 CSS px × 系统 DPI
whale-pet.exe -demo              循环展示全部姿势/动效（右键 → 退出）
whale-pet.exe -demo -exit-after 20s
whale-pet.exe -size 260          启动时的物理像素尺寸（跨屏按 DPI 等比换算）
whale-pet.exe -x 100 -y 100      窗口左上角（屏幕物理像素）
whale-pet.exe -v                 把状态变化输出到 stderr（调试构建）
whale-pet.exe -exit-after 10s    运行指定时间后自动退出
```

## 已知限制

- 仅 Windows（使用 Win32 API）；macOS / Linux 不在范围内。
- 原型只嵌入上游 92 张立绘中的 **17 张**（覆盖待机、反应、拖拽、庆祝、进食、生气等动作）。把其余 WebP 放进 `prototype/assets/` 重新构建，可自动被打包。
- 气泡是整句显示，没有逐字打字机；GDI 中文字体不渲染彩色 emoji，所以原版台词末尾的 emoji 已去掉。
- 没有设置面板、存档、好感成长、小游戏或托盘图标；位置/尺寸不持久化。
- exe 未签名；Windows 可能显示 SmartScreen 提示。
- 不同显示器需各自设置 Windows 的显示缩放比例；程序按各屏 DPI 保持同一逻辑大小，而不是按物理英寸做校色级校准。
- 开机自启动只对当前用户有效；移动 exe 后，如果菜单不再显示 ✓，点一下即可覆盖为新路径。
- 「跳转到豆包工作」/「跳转到小刘」依赖飞书桌面端的 UI Automation 导航（Windows PowerShell 5.1 + .NET UI Automation）：需要已登录飞书；豆包工作还要求飞书 V7.75+ 且账号/企业已开启该入口，小刘要求账号里存在该应用（没有时会显示「未找到小刘入口」）。飞书升级改动界面标签时可能失效（会显示失败气泡）。没有使用官方深链，因为公开 AppLink 的网页版只打开官网下载页，不是已登录工作台。
- 快捷入口的「全屏」是窗口最大化（保留标题栏/任务栏），不强制切换应用自己的无边框全屏。本地应用发现依赖 Windows 卸载注册表、开始菜单应用列表或手动缓存；绿色版/未注册开始菜单的应用需编辑缓存文件。三个本地应用在测试机上都处于已运行状态，所以自动验证覆盖的是复用窗口/最小化恢复/跨屏最大化，未关闭你的应用去测冷启动；AUMID 的 shell 激活方式已单独验证。以管理员身份运行的应用可能无法被普通权限的桌宠移动/前置。

## 致谢与许可

- 上游：[Sutera-Diffusus/dsh-whale-musume](https://github.com/Sutera-Diffusus/dsh-whale-musume)（MIT）——角色立绘、动作/动画语言、互动台词和气泡视觉来自这个 DSH 插件。分析基线为 `64e141df933ece74abfbde1e567a45985844d807`（本机 2.5.4）。
- 本项目是从 DeepSeek Harness 的 DSH 插件运行形态中剥离出来的**独立 Go 桌面程序**，不是 DeepSeek 官方产品，也不代表上游作者背书。
- **whale-musume 原创代码与文档：Copyright © 2026 AndydevCn and contributors**，以 [GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE) 发布。你可以再分发、修改，但分发/提供网络服务时须按 AGPL-3.0 开放相应源代码并保留版权与许可声明。
- 上游 `dsh-whale-musume` 的立绘、台词和受其启发的部分仍保留其 **MIT** 许可（完整原文在 [`prototype/LICENSE-dsh-whale-musume.txt`](prototype/LICENSE-dsh-whale-musume.txt)）；MIT 允许在更严格的 AGPL-3.0 下分发组合作品，本项目未移除上游版权声明。详情见 [NOTICE.md](NOTICE.md)。

如果你喜欢鲸鱼娘，欢迎去给上游项目点个 Star；如果这个独立桌面版有意思，也欢迎提 Issue 或 PR。

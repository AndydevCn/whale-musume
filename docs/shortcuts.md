# 快捷入口：飞书跳转 + 本地应用

右键菜单最上方现在有两个快捷分组：

1. **飞书跳转**：跳转到豆包工作 / 跳转到小刘
2. **本地应用**：打开 DeepSeek Harness / 打开 WorkBuddy / 打开 ChatGPT

其余互动、设置、关闭 / 退出都在它们后面。菜单结构：

```text
跳转到豆包工作
跳转到小刘
────────────
打开 DeepSeek Harness
打开 WorkBuddy
打开 ChatGPT
────────────
投喂小点心
戳一下
夸夸 鲸鱼娘
────────────
桌宠尺寸 ⇄ 切换 (小/中/大/自适应)
回到原位
开机自启动
────────────
关闭菜单
退出
```

![右键菜单](images/menu.png)

## 五个入口的共同行为

- **目标窗口会移到桌宠当前所在的显示器**（以点击菜单那一刻桌宠的窗口位置为准），在该显示器上**最大化**，并带到前台。
- 如果目标应用/飞书已经在运行，会**复用现有主窗口**，不会另开一个窗口。
- 目标应用未运行时会先启动，等待它的主窗口出现，再进行移动/最大化和前置。
- 同一时间只允许一个快捷操作运行；运行期间重复点击或点击其他入口会被忽略，避免抢焦点或结果互相覆盖。
- 这里的「全屏」是 **Windows 窗口最大化**（保留标题栏和任务栏），不是应用自己的无边框全屏模式。
- 若目标窗口本来就已经在桌宠所在屏幕上最大化，只会把它带到前台，不重复移动。

本机的端到端测试中，桌宠位于副屏（1920×1080，工作区 `2880,0–4800,1032`），五个入口都让目标窗口在副屏最大化并成为前台窗口。

## 飞书跳转：豆包工作 / 小刘

- 通过 Windows 自带 UI Automation 找到飞书主窗口左侧导航的 `TabItem`：
  - 豆包工作：匹配 `豆包工作` / `Doubao Work`；
  - 小刘：匹配 `小刘`（页面显示「嗨，我是小刘」）。
- 助手只负责选中标签并回报被选中的窗口句柄；由桌宠程序（DPI aware）把这个**同一个窗口**移到桌宠屏幕并最大化。
- 「豆包工作」「小刘」是飞书主窗口里的标签页，所以最大化的是**整个飞书主窗口**，不是单独把标签页变成独立全屏窗口。
- 需要 Windows 飞书桌面端、已登录；「豆包工作」要求飞书 V7.75+ 且账号/企业开启了入口；「小刘」要求当前账号有该应用。入口不存在时显示「未找到…入口」。
- 气泡文案：
  - 豆包工作：`正在打开豆包工作...` → `已切换到豆包工作` / `未找到豆包工作入口` / `打开豆包工作失败`
  - 小刘：`正在打开小刘...` → `已切换到小刘` / `未找到小刘入口` / `打开小刘失败`

![已切换到豆包工作](images/doubao-feedback.png)
![已切换到小刘](images/xiaoliu-feedback.png)

## 本地应用：自动发现 + 本地缓存

程序里**不写死任何安装路径**，只保留应用标识（产品显示名、进程名、包名前缀）。第一次打开某个应用（且缓存里没有可用目标）时按下面的顺序发现：

1. **卸载注册表**（HKCU/HKLM 的 Uninstall 项）：匹配 `DisplayName` 中的 `DeepSeek Harness` / `WorkBuddy`，从 `DisplayIcon` 或 `InstallLocation` 得到可执行文件并确认它存在。
   - WorkBuddy 的窗口进程是版本目录下的 `WorkBuddy-app.exe`，但缓存/启动的是位于安装根目录的启动器 `WorkBuddy.exe`，避免版本升级后缓存路径失效。
2. **Windows 开始菜单应用列表**（PowerShell `Get-StartApps`）：
   - `DeepSeek Harness`：得到 AppsFolder ID（例如 `com.deepseek.dsh`）；
   - `WorkBuddy`：通常直接得到 exe 路径；
   - ChatGPT：按 AppID 前缀 `OpenAI.Codex_` 匹配，得到 MSIX 应用的 AUMID。
3. **手动覆盖**：如果自动发现找不到，可以在本地缓存文件中为对应 key 填写 `kind` / `target`。

解析结果缓存到当前用户的本地文件（不写入程序目录，也不需要管理员权限）：

```text
%LOCALAPPDATA%\whale-musume\apps.json
```

结构示例（路径只是占位，实际由本机发现或手动填写）：

```json
{
  "version": 1,
  "apps": {
    "deepseek-harness": {"kind": "exe", "target": "<程序 exe 的绝对路径>", "source": "uninstall-registry"},
    "workbuddy": {"kind": "exe", "target": "<启动器 exe 的绝对路径>", "source": "uninstall-registry"},
    "chatgpt": {"kind": "aumid", "target": "OpenAI.Codex_...!App", "source": "start-apps"}
  }
}
```

- `kind` 支持 `exe`（直接启动可执行文件）和 `aumid`（通过 `explorer.exe shell:AppsFolder\<id>` 激活商店应用）。
- 每次使用前都会校验：`exe` 目标不存在就重新发现并覆盖缓存；`aumid` 启动后若等不到窗口，会删除该缓存条目，下次点击重新发现。
- 环境变量 `WHALE_PET_APPS_FILE` 可以把缓存文件指向别处（便携使用/测试用）。
- 当前用户的开始菜单里 `ChatGPT` 实际是 **OpenAI.Codex** 商店包：菜单项叫「打开 ChatGPT」，窗口标题为 ChatGPT，进程为包目录下的 `ChatGPT.exe`。它不是命令行 `codex`；本机 PATH 中没有 `codex` 命令。

### 本地应用的气泡反馈

| 入口 | 正在打开 | 成功 | 未找到 | 失败/超时 |
| --- | --- | --- | --- | --- |
| DeepSeek Harness | 正在打开 DeepSeek Harness... | 已打开 DeepSeek Harness | 未找到 DeepSeek Harness | 打开 DeepSeek Harness 失败 |
| WorkBuddy | 正在打开 WorkBuddy... | 已打开 WorkBuddy | 未找到 WorkBuddy | 打开 WorkBuddy 失败 |
| ChatGPT | 正在打开 ChatGPT... | 已打开 ChatGPT | 未找到 ChatGPT | 打开 ChatGPT 失败 |

## 使用要求

- Windows 10 / 11 x64；系统自带 Windows PowerShell 5.1。
- 飞书桌面端已安装并登录（豆包工作/小刘的入口条件见上）。
- DeepSeek Harness、WorkBuddy 通过常见安装器安装并注册了开始菜单/卸载项，或用户在缓存文件里手动指定路径。
- ChatGPT 指 OpenAI.Codex 商店应用；没有安装这个应用时会显示「未找到 ChatGPT」。
- 不需要管理员权限，不需要额外 token；飞书跳转只查找并选择标签，不读取聊天内容。

## 已知限制

- 「全屏」仅实现到窗口最大化；不会隐藏标题栏/任务栏，也不强制应用进入自己的全屏模式。
- 本地应用发现只覆盖卸载注册表、开始菜单应用列表和手动覆盖；绿色版/未注册开始菜单的应用需要手动填写 `apps.json`。
- 测试时三个本地应用都已经在运行，所以端到端测试覆盖的是**复用已运行窗口**（最小化恢复、跨屏移动、最大化）；完全未运行时点击启动的冷启动路径没有关闭你正在使用的应用去实测。AUMID 的 shell 激活方式已单独验证（会把已运行的 ChatGPT 恢复并前置）。
- 飞书未运行时的冷启动路径未自动测试（避免关闭正在使用的飞书）。
- 目标是飞书或应用的**主窗口**；若应用有多个顶层窗口，选择匹配进程/标题规则的主窗口。应用以管理员身份运行而桌宠是普通权限时，Windows 可能拒绝移动/前置它的窗口。
- 移动窗口会改变原来的位置/状态；应用可能在退出时记住新位置。
- UI Automation 不是官方 API，飞书升级改动标签名/控件结构后可能失效（会显示失败气泡，不影响桌宠运行）。
- 这三个本地应用和飞书都是 Windows 桌面应用；网页版、移动端和命令行 Codex 不在本功能范围内。

## 实现与测试

- `prototype/feishu_jump_windows.go`：飞书 UIA 助手（目标标签名注入、UTF-16LE Base64 `-EncodedCommand`），输出选中的窗口句柄；Go 侧对该窗口做移动/最大化。
- `prototype/shortcut_window_windows.go`：`MonitorFromWindow`/`GetMonitorInfoW` 取桌宠所在显示器工作区；枚举顶层窗口/进程路径；`presentWindowMaximized` 的恢复-移动-最大化-前置流程；`windowsPowerShell`。
- `prototype/app_resolver_windows.go`：卸载注册表 / `Get-StartApps` 发现、缓存读写与校验、`apps.json` 覆盖支持。
- `prototype/app_shortcuts_windows.go`：三个本地应用入口定义、异步打开、窗口匹配、启动目标（exe/AUMID）。
- `prototype/window_windows.go`：菜单顺序（两个快捷分组置顶）、菜单 id 9–13、结果消息。
- 单元测试：**40 PASS + 1 SKIP**（`app_resolver_windows_test.go`、`app_shortcuts_windows_test.go`、`feishu_jump_windows_test.go` 等）；`gofmt`、`go vet` 干净。
- 2026-12-31 端到端（debug 构建，测试桌宠在副屏）：5 个命令依次执行，均验证目标窗口 `IsZoomed=True`、窗口所在显示器工作区为副屏、前景窗口等于目标窗口；飞书标签选中验证通过；缓存文件生成并包含 3 个目标；结束后原始窗口位置/最小化状态/飞书原标签页全部恢复。

| 入口 | 实测耗时（首次/本次） |
| --- | --- |
| 跳转到豆包工作 | 约 1.38 秒 |
| 跳转到小刘 | 约 1.25 秒 |
| 打开 DeepSeek Harness | 约 0.06 秒（已最大化在同一屏，只前置） |
| 打开 WorkBuddy | 约 0.19 秒（从最小化恢复并最大化） |
| 打开 ChatGPT | 约 1.76 秒（首次通过开始菜单发现，之后走缓存） |

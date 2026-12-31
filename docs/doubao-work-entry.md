# 跳转到豆包工作（飞书桌面端）

右键菜单里的「**跳转到豆包工作**」会把飞书桌面端切到左侧导航的「豆包工作」页面。
它不是飞书官方 API，而是使用 Windows 自带的 UI Automation 选择飞书界面里的对应标签。

![已切换到豆包工作后的气泡反馈](images/doubao-feedback.png)

## 使用要求

- Windows 10 / 11 x64；系统自带 Windows PowerShell 5.1（`System32\WindowsPowerShell\v1.0\powershell.exe`）。
- 已安装并登录 **飞书桌面端**（官方帮助要求 V7.75+）。
- 当前飞书账号/企业已开启「豆包工作」入口。入口由飞书版本、组织配置和账号权限决定；
  如果左侧导航里看不到它，程序无法凭空打开，会显示失败气泡。
- 不需要管理员权限，不需要额外的飞书 token；不读取聊天内容，只查找并选择名为
  「豆包工作」（或英文 `Doubao Work`）的 `TabItem`。

## 行为

1. 点击右键菜单「跳转到豆包工作」→ 小气泡显示「正在打开豆包工作...」。
2. 后台启动一个隐藏的 Windows PowerShell 进程，加载 .NET `UIAutomationClient`。
3. 如果飞书没有运行，通过注册表 `feishu` 协议里的 exe 路径启动飞书，并等待窗口出现。
4. 枚举 **Feishu 进程拥有的全部顶层窗口**（不只 `MainWindowHandle`），在窗口后代里找
   `ControlType.TabItem`、名称匹配的标签。
5. 调 `SelectionItemPattern.Select()`；若窗口最小化则恢复，并调用 `SetForegroundWindow`
   把飞书带到前台。脚本通常约 1–2 秒返回（实测冷启动场景未计入）。
6. Go 侧通过私有窗口消息拿到结果后，同一气泡改为：
   - 成功：`已切换到豆包工作`
   - 25 秒内没有找到入口：`未找到豆包工作入口`
   - PowerShell/飞书启动失败或 32 秒超时：`打开豆包工作失败`
7. 运行期间重复点击会被忽略，避免启动多个 PowerShell 助手；主线程不阻塞，桌宠动画不冻结。

如果飞书里本来已经停在「豆包工作」，再点一次仍是成功（重新 Select 同一标签）。
如果飞书在后台的其它虚拟桌面或尚未登录，可能需要用户自行处理后再点。

## 为什么不用 URL / AppLink

调研了飞书公开 AppLink、注册协议和本机 8.13.8：

- 公开的
  `https://applink.feishu.cn/client/web_url/open?mode=sidebar-semi&url=https%3A%2F%2Fwww.doubao.com%2Fwork`
  实测会打开飞书侧栏网页，但只是「豆包工作」官网下载页（有“下载豆包工作”按钮），
  **不是**登录后的工作台/新工作任务页面。
- UI Automation 显示飞书原生入口是内部 `ahalet:doubao-feishu/doubao-feishu-chat`；
  `ahalet:` 没有注册成 Windows 协议，直接传给 `Feishu.exe -- --open-url=...` 实测无效。
- 注册表的 `doubaowork:` 独立客户端协议在当前机器指向不存在的 exe（重装独立客户端则
  它打开的是独立豆包工作，不是飞书内入口）。
- 官方帮助 [在飞书中使用豆包工作](https://www.feishu.cn/hc/zh-CN/articles/282796994123-%E5%9C%A8%E9%A3%9E%E4%B9%A6%E4%B8%AD%E4%BD%BF%E7%94%A8%E8%B1%86%E5%8C%85%E5%B7%A5%E4%BD%9C)
  只描述点击左侧导航栏或消息置顶，没有公开直达该原生页面的 AppLink。

所以选择 **UI Automation 选中侧栏标签**。等飞书以后公开稳定的 Deep Link 后，可以把它替换成
纯 URL 调用。

## 已知限制

- 这是 UI 自动化，不是官方接口：飞书升级若更改导航标签文案、控件类型或结构，可能失效。
  当前会在失败时显示气泡，不影响桌宠继续运行；更新代码后可以重新适配。
- 依赖 Windows PowerShell 5.1 的 .NET UI Automation；极简系统/被策略禁用 PowerShell 时
  会显示「打开豆包工作失败」。
- 只保证 Windows 飞书桌面端；网页版、移动端、其他品牌定制客户端未验证。
- 若多个飞书账号/窗口，脚本选择它找到的第一个含目标标签的飞书窗口。
- 进入「豆包工作」后如果需要登录或企业权限，页面会自行提示，这不属于跳转本身。

实现：`prototype/doubao_windows.go`（异步 Go 调用 + 内嵌 UTF-16LE Base64 PowerShell 脚本）、
`prototype/window_windows.go`（菜单项与 `WM_APP+1` 结果处理）、
`prototype/doubao_windows_test.go`（4 个单元测试）。

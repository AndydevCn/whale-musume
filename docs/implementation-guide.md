> **说明**：这是一份从开发过程中整理的中文技术拆解长文，偏重原理和代码走读。程序后续又加入了气泡对话、多屏/DPI 缩放、开机自启动等；个别中间状态描述可能落后，功能与操作以根目录 [README](../README.md) 和 [CHANGELOG](../CHANGELOG.md) 为准。

# 用 Go 做一个 dsh-whale-musume 同款桌宠

> 结论先行：**dsh-whale-musume 不是 Live2D、Spine，也不是逐帧序列帧动画。**
> 它是 **92 张静态全身立绘 + 一套“换图 + 位移/旋转/缩放 + 缓动曲线”的编排**：
> 表情是整张图切换，动作是同一张图在几十到几百毫秒内被 CSS 变换，呼吸是
> `translateY` 的无限循环，可爱感主要来自几组精心调过的 `cubic-bezier`。
> 因此用 Go 复刻时，**不需要动画师或 Go 动画引擎**，需要的是一张时间表、
> 一个状态机、一个把仿射变换画到屏幕上的渲染器。

本文基于本机安装的 **dsh-whale-musume 2.5.4**
（上游 commit `64e141df933ece74abfbde1e567a45985844d807`）的真实源码分析，
并附一份**已经编译、实机跑过的纯 Go 原型**：

| 看得到的效果 | 原版真实实现 | 纯 Go 原型中的对应实现 |
| --- | --- | --- |
| 92 种表情/姿态 | 92 个 512×512 RGBA WebP，按状态换整张图 | `go:embed` + `x/image/webp` 解码 → 点阵 → 换图 |
| 上下浮动（呼吸） | CSS `wm-breathe-soft`: 3.4s `ease-in-out` 无限循环，0 → -4px → 0 | `breatheY(now)`，每帧算位移，移动**图像像素**而不移动窗口 |
| 身体轻摇 | CSS `wm-sway-soft`: 6s `ease-in-out`，0 → +1.2° → 0，原点 50% 92% | `swayDeg(now)` + 旋转仿射 |
| 被摸头的 Q 弹 | `dsh-whale-react` 0.62s，过冲缓动，峰值 `translateY(-12px) scale(1.1,.9) rotate(-4°)` | `sampleAction(actionReact, p)` |
| 换姿势不闪黑 | “动势遮断”：140ms 压扁 → 在最低点换图 → 480ms 弹起 | `swapMotion(elapsed)` |
| 拖拽/松手惯性 | 切换 `pick-up` 立绘；角度 ±16°；松手一步位移 + 420ms 回正 | `updatePointer` / `finishDrag` / `settleState` |
| 爱心、星星粒子 | 临时 DOM 节点 + CSS `@keyframes`，约 0.9s 后移除 | `particle` 切片 + 程序化心形/星形覆盖 + 逐帧合成 |
| 状态联动 | JS 状态机 `computeState`，DOM 变化驱动 | 定时器 / 鼠标事件驱动（接口可替换为任意信号源） |

## 1. 先拆原版：它到底在动什么

素材目录是
`%USERPROFILE%\.dsh\profiles\desktop\node_modules\dsh-whale-musume\assets\generated\`。
逐个检查 92 个文件：**全部 512×512、RGBA、单帧 WebP**（`Pillow.Image.n_frames == 1`），
合计约 12.7 MB。例如 `dsh-whale-state-idle-cute.webp`、`…-blush.webp`、
`…-react-head.webp`、`…-pick-up.webp`、`…-star.webp`、`…-running.webp`。
也就是说：**没有骨骼、没有独立眼睛层、没有嘴型、没有序列帧**。

### 1.1 表情 / 姿势 = 状态到文件名的一一映射

`assets/whale-moe-core.js` 的 `POSES`（第 20 行起）是一张小字典：

```js
idle: "idle-cute",  thinking: "thinking",  tool: "running",
success: "success", failure: "failure",    curious: "curious",
afk: "afk", blush: "blush", ... hidden: null
```

换图逻辑在 `assets/dsh-whale-moe.js` 的 `setPose()`（第 197 行起）：

* DOM 里始终有两张叠在一起的 `<img data-dsh-whale-layer="a|b">`，默认 `opacity:0`；
* 只有带 `.dsh-whale-active` 的那张是 `opacity:1`，**同一时刻永远只显示一张**；
* 下个姿势先加载进另一层，加载完成再换 active class；
* `soft=true` 时**不做**透明度交叉淡化，而是走下面 1.3 的“动势遮断”；
* `soft=false`（调用方关闭 mood 动画时）直接换图。原版点击反应调用的是
  `showMood(..., 2600, true)`，所以它也会先做 soft 换图再叠上 react 弹跳；
  本原型的点击反馈简化成立刻换图 + react 弹跳（差异见 3.3 的说明）。

所以“表情”的粒度是**整张立绘**：`idle-cute` 双手合十，`react-head` 抱头，
`react-belly` 开心挥手，`react-tail` 炸毛，`blush` 脸红，`star` 星星眼，
`running` 抱电脑，`daily-coffee` 喝咖啡，`daily-stretch` 伸懒腰……
被点击后脸红、`blush` 等都是**不同的整图文件**，不是同一张脸换眼睛。

### 1.2 上下浮动：两段无限循环的 CSS keyframes

最终生效的是 CSS 后面的 “克制 ADV 动作” 区块
（`assets/dsh-whale-moe.css` 第 357–413 行；文件前面还有一套更夸张的旧值，
选择器优先级相同、后出现的覆盖前者，**移植时不要抄错第一套**）：

```css
/* 外层的整张立绘：呼吸 */
[data-dsh-whale-frame] { animation: wm-breathe-soft 3.4s ease-in-out infinite; }
@keyframes wm-breathe-soft {
  0%, 100% { transform: translateY(0); }
  50%      { transform: translateY(-4px); }
}

/* 内层：身体轻微摇摆 */
[data-dsh-whale-root][data-dsh-whale-mode="float"] [data-dsh-whale-layer],
[data-dsh-whale-root][data-dsh-whale-mode="side"] [data-dsh-whale-layer] {
  animation: wm-sway-soft 6s ease-in-out infinite;
}
@keyframes wm-sway-soft {
  0%, 100% { transform: rotate(0deg); }
  50%      { transform: rotate(1.2deg); }
}
```

要点：

* 3.4 秒一个周期，首尾 `0`、中点 `-4px`，每段用 `ease-in-out`
  （`cubic-bezier(0.42, 0, 0.58, 1)`），不是简谐振动而是一条调过的缓动曲线；
* 摇摆是 6 秒周期，**从 0 到 +1.2° 再回 0**（不是 ±1.2° 对称摆）；
* 两层变换是嵌套的：外层整体上下动，内层贴图绕原点旋转（这里的 layer
  规则显式写了 `transform-origin: 50% 92%`，不是 CSS 默认的 50% 50%）；
* 原版还有 `transition: transform 160ms ease-out` 和 `drop-shadow(...)` 阴影；
* 这些动画**不移动任何窗口**，只是让绘制内容在窗口内移动 4px / 旋转 1.2°。
  这点对桌宠特别重要：如果每 16ms 调 `SetWindowPos` 去上下抖 4px，
  会带来窗口边缘/阴影闪动、命中区域漂移、拖动冲突，也浪费合成成本。
  正确做法是**窗口位置不动，渲染时移动贴图**。

`assets/dsh-whale-moe.js` 第 3783–3802 行还有一个“注视跟随”：在页面
`pointermove` 时用 rAF 计算 `--wm-gaze-x/y/r`（±4px、±3px、小角度）。
这是锦上添花，Go 版可以按“鼠标相对宠物的位置”每帧算；不是核心动效。

### 1.3 换姿势的“动势遮断”：压扁 → 换图 → 弹起

`dsh-whale-moe.js` 第 237–327 行用 Web Animations API 做了两段动画：

```js
// 1) 旧图迅速压扁（140ms）
translateY(0) scale(1)  ->  translateY(12px) scale(0.86, 0.92)
// easing cubic-bezier(0.55, 0, 1, 0.45)
// onfinish 的瞬间才切换 active 层（也就是在这时换 <img src> 的显示层）

// 2) 新图从更扁的状态弹回来（480ms）
translateY(18px) scale(0.88, 0.94)  ->  translateY(0) scale(1)
// easing cubic-bezier(0.22, 1, 0.36, 1)
```

关键设计是**不做透明度交叉淡化**：两张图在最低点硬切，视觉上被形变遮住，
所以不会出现叠影或闪黑。源码里还有 `gen` 代际编号防止旧异步回调覆盖新
姿势，以及“后台标签页动画被暂停超过 1.6s 就直接落地”的兜底。
Go 用“耗时由 `now - startTime` 决定”的绝对时钟写法，天然不会因掉帧卡在
半路；只要在 `elapsed >= 140ms` 时切图、`>= 620ms` 时结束换图状态即可。

### 1.4 点击反应、三连击：四组可照抄的 keyframes

`dsh-whale-moe.css` 的最终生效值如下（所有 `px` 都是 200px 立绘的 CSS 像素）：

| 动作 | 时长 | 关键帧 | 缓动 |
| --- | --- | --- | --- |
| `hop` 轻跳 | 600ms | 0% 原样；40% `translateY(-8px)`；100% 原样 | `ease-out` |
| `squint` 挤压 | 560ms | 0% 原样；40% `translateY(-6px) scale(1.04, 0.94)`；100% 原样 | `ease-in-out` |
| `react` 被摸 | 620ms | 0% 原样；35% `translateY(-12px) scale(1.1, 0.9) rotate(-4deg)`；100% 原样 | `cubic-bezier(0.34, 1.56, 0.64, 1)`，**会过冲** |
| `spin` 三连庆祝 | 850ms | 0% 原样；50% `translateY(-12px) rotate(180deg) scale(1.04, 0.96)`；100% `rotate(360deg)` | `cubic-bezier(0.34, 1.4, 0.64, 1)` |

点击处理在 `patMascot()`（第 824–871 行）与 `HIT_ZONES`（core 第 169 行起）：

* 整张 512×512 画面的归一化坐标：**尾巴**是 `y >= 0.78`（整条横带，先判）；
  **头**是 `x∈[0.20,0.80], y∈[0,0.45]`；**肚子**是 `x∈[0.18,0.82], y∈[0.45,0.78]`；
  其余位置回退为头。命中判定用的是**完整方框**，不是 alpha 轮廓；
* 点尾巴 → `react-tail` 2.6s + `react` 动作 + emoji 飞出；点肚子 → `react-belly`；
  点头 → `react-head`；
* **只统计点头**：2 秒内凑够 3 次、距上次庆祝 ≥2.6s → `star` 姿势 2.2s +
  `spin` 动作 + `spawnParticles(12)`；庆祝期间 2.2s 内吞掉点击；
* 每次点击还会先给 motion 节点加 `dsh-whale-react`（先 `remove` 再强制
  `offsetWidth` 重排，以便连续点击也能重新触发动画）。

### 1.5 待机小动作：两个互相独立的随机计时器

`dsh-whale-moe.js` 第 3726–3772 行的 `setInterval(..., 3000)` 检查：

* **微动作**：每 18–28s 随机一次（在 idle 且没有 pending swap 时），
  随机给 motion 节点加 `dsh-whale-hop` 或 `dsh-whale-squint`，900ms 后移除；
* **大动作/心情姿势**：每 35–60s 随机抽一个 `IDLE_ACTION_POOL`
  （`daily-eat / daily-coffee / daily-stretch / daily-pajama / daily-shower /
  cool-shades / meme-smug / daily-picnic / daily-cooking / daily-fishing /
  daily-painting / daily-gaming / tail-swing / meme-music`），
  停留 **4.2–5.8s**，然后到期回到 idle（通过 soft 换图动画）；
* 工作中（busy）跳过这些随机动作，保证工作姿势稳定。

它背后还有一个状态机 `computeState()`（core 第 210 行起），优先级是
`hidden > error > tool > thinking > success 窗口(2s) > curious 窗口(6s) >
waiting > afk/idle`；输入来自 `MutationObserver` 看 DSH 的 DOM
（`data-chat-running`、`data-tool`、`data-state` 等），带 120ms debounce。
这套信号是 **DSH 特有**的，Go 桌宠只要留住“状态 → 姿势/台词”的接口，
信号源可以换成定时器、`GetLastInputInfo`（AFK）、前台窗口、托盘菜单，
或者 DSH 插件通过本地 IPC 推给桌宠。

### 1.6 拖拽与松手“惯性”：其实是公式化的一步位移

`onDrag` 第 520–644 行：

* 指针移动超过 **4px** 才算拖拽，之前不算点击；此时显示 `pick-up`（被拎起）立绘；
* 指针位移的 `dx = event.clientX - lastX`（**每个 pointermove 事件的增量**，
  不是除以 dt 的速度）→ `angle = clamp(dx * 1.1, -16, 16)` 度；
  拖拽时 motion 节点原点切到 `50% 14%`（头顶），
  `transform: translateY(3px) rotate(angle)`；窗口位置始终夹在
  `[8, innerWidth-width-8]`，保证不被拖出视口；
* 松手速度 `speed = hypot(vx,vy)`：
  * `< 6`：只做一次轻微回弹：`scale(1.05,0.96)` → 300ms 的
    `cubic-bezier(.34,1.3,.64,1)` 回 1；
  * 否则：**一步** `step = clamp(v*2.4, -70, 70)` 像素平移
    （不是逐帧积分的连续摩擦滑行），碰边则角度归 0；
    同时 `angle = clamp(vx*1.25, -20, 20)` 用 420ms 的
    `cubic-bezier(.2,.9,.3,1)` 回正；
* 位置在松手物理计算之后才落盘（`writeFloatPos`），所以存的是最终位置。

### 1.7 粒子：临时 DOM 节点 + 纯 CSS 的短命动画

* `spawnParticles(12, now)`（JS 第 928–945 行）创建
  `[data-dsh-whale-particle]` 节点，`className = dsh-particle-dot|spark|heart`，
  上限 `PARTICLE_MAX = 30`；起点在 root 中心、35% 高度，随机横向 drift
  `(random-0.5)*30`；动画 `wm-particle-rise 900ms ease-out forwards`：
  `translate(0,0) scale(.6) opacity 0` → 20% `opacity .9` →
  `translate(drift,-30px) scale(1) opacity 0`；
* 普通摸头走 `emojiBurst(["💖","✨","⭐"])`：每个 emoji 一个
  `wm-emoji-fly` 节点，按 `i` 设置 `--wm-dx/dy/rot` 与
  `animationDelay: i*55ms`；
* `animationend` 或超时 `remove()`，粒子不参与状态机。

## 2. Go 路线怎么选

### 路线 A：Wails（Go + WebView2 + HTML/CSS/JS）——最快做到 1:1

把原版那套“Web 动效语言”直接搬过来，Go 只做窗口/托盘/交互/系统集成：

* 用 Wails v2/v3 建一个 **无边框、置顶、透明背景** 的窗口；Windows 下选
  WebView2 后端。Wails v2 的 `windows.Options` 里有
  `WebviewIsTransparent`、`WindowIsTranslucent`、`DisableFramelessWindowDecorations`
  一类开关（v3 或新版本名字请以当时文档为准），主窗口 `Frameless: true`、
  背景色 alpha=0、页面 `html,body{background:transparent}`。
* 前端只放一个 `<div id="pet"><img></div>`，使用本指南 1.2/1.4 的 CSS
  keyframes 做 breather/sway/hop/react/swap；粒子仍然用临时 `<span>` + CSS。
  这些交给浏览器合成器，**CPU 几乎为零、支持亚像素、阴影滤镜现成**。
* **不要直接照搬 `dsh-whale-moe.js`**：它 3800 行里大半是 DSH 的 DOM 适配、
  localStorage 存档、气泡/小游戏、宿主事件；强依赖 DSH 而非通用前端。
  只需抄 CSS 的数值，在 JS 里重写 setPose、动作触发、拖拽（或用 Wails
  runtime 的窗口拖动 API），状态机由 Go 或 JS 自己维护。
* 还要处理：透明区是否拦截点击（WebView 整块矩形通常仍接收鼠标，
  需要用 Win32 hit-test 配合 `WindowSetIgnoreMouseEvents` 或自绘窗口）；
  拖动用 `WindowStartDragging`/手动 SetWindowPos；多显示器与 DPI。
* 代价：WebView2 运行时 + 常驻 Chromium 进程，内存通常几十 MB 起；
  需要 CGO/构建链，exe 通常也比自绘大。

**如果你想要“最像原版、最快出效果”，选这条路。**
原版 README 自己也写了：若只要“Live2D 级动画或独立桌面透明窗”，
她不是专攻这个方向，但作为静态立绘 + CSS 动效完全够用。

### 路线 B：纯 Go + Win32 分层透明窗（本报告原型）

窗口/GDI 全部直接 `syscall.NewLazyDLL` 调 user32/gdi32；第三方依赖只有
`golang.org/x/image`（WebP 解码 + CatmullRom 预缩放）和
`golang.org/x/sys/windows/registry`（仅 2026-12-21 新增的开机自启动开关用）。

* `CreateWindowExW` 创建 `WS_POPUP | WS_VISIBLE`，exStyle =
  `WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE`：
  无边框、不在任务栏、不抢焦点、永远置顶；
* 用 `CreateDIBSection` 建一个 top-down 32bpp BGRA 的内存 DIB；
* 每一帧在复用的一段 `image.RGBA` 上画好 → `blitToDIB` 转 BGRA →
  `UpdateLayeredWindow(..., AC_SRC_ALPHA)` 把**预乘 alpha** 的整张位图推给
  Windows 桌面合成器；
* **不需要 window region；`UpdateLayeredWindow` 的 alpha=0 像素天然穿透点击**
  （本机用 `WindowFromPoint` 验证：左上透明角返回的是底层窗口的 hwnd，
  身体中心返回的是宠物的 hwnd，见 CHANGELOG.md）；
* `SetTimer(hwnd, 1, 10ms)` 驱动 `WM_TIMER` → `tick(now)` → 渲染；
  `timeBeginPeriod(1)` 提高定时器分辨率到约 60–100Hz；动画全部用
  `now.Sub(start)` 计算，所以掉一帧不会改变动作进度。
* 没有托盘图标；右键弹出一个原生菜单，最终版含投喂/戳一下/夸夸、尺寸循环切换、
  回到原位、开机自启动、关闭菜单、退出（见 [CHANGELOG.md](../CHANGELOG.md)）。
  透明、点击、拖动、粒子、高 DPI、多屏 DPI 缩放、对话框气泡都在纯 Go 原型里。
  文字气泡自己做需要 GDI 量排 + 自绘 sprite（`bubble_windows.go`）；字体/emoji
  不如 DOM 方便，更复杂的 UI 应改走路线 A。

**实测产物**：`whale-pet.exe` 约 4.3 MiB（含 17 张立绘的 WebP），
双击即用，无运行时安装；`go test ./...` 27 个测试通过（另1个真实注册表 opt-in 默认跳过）。

### 其他 Go 选项

* **Ebiten**：很适合 60fps 循环、粒子、小游戏，但透明窗口/点击穿透/
  命中形状需要自己补 Win32 胶水，而且游戏引擎对窗口置顶/形状的支持不如
  直接 layered window 直接；如果要做复杂的“宠物+小游戏”，可考虑。
* **Fyne / Gio / GXUI**：做设置面板、托盘可以；做“异形透明、逐像素 alpha、
  像素级点击穿透”的桌宠要绕不少窗口系统的限制，不推荐作为主渲染层。
* 混合架构很常见：**Go 主进程 + 轻量 WebView 负责画 UI + 原生负责窗口**；
  或 Go 负责通知/状态/托盘，Ebiten/Wails 负责显示。不要为了“纯 Go”而排斥
  WebView——原版本就是 Web 动画。

## 3. 纯 Go 原型架构（对应 `prototype/` 下的代码）

```
                ┌──────────────────────────────┐
鼠标消息 ──────►│ window_windows.go            │
WM_TIMER ──────►│ WndProc → Pet.mouse*/tick    │
                └──────────────┬───────────────┘
                               ▼
            ┌────────────────────────────────────┐
            │ pet.go  行为状态机 / 时间表        │
            │  pose: base/mood/current           │
            │  moodUntil, swap, action, settle   │
            │  particles · hit zones · drag      │
            └──────────────┬─────────────────────┘
                           ▼
            ┌────────────────────────────────────┐
            │ anim.go  纯函数动画采样            │
            │  cubic-bezier · keyframes          │
            │  motionSample · affine 2D matrix   │
            └──────────────┬─────────────────────┘
                           ▼
            ┌────────────────────────────────────┐
            │ render.go  每帧 CPU 渲染            │
            │  poseMatrix(now) → 逆仿射双线性采样 │
            │  premultiplied RGBA over → particles│
            └──────────────┬─────────────────────┘
                           ▼
            image.RGBA → BGRA DIB → UpdateLayeredWindow
```

| 文件 | 作用 |
| --- | --- |
| [main.go](../prototype/main.go) | flag、DPI 感知、默认尺寸 `round(200×dpi)`、进入消息循环 |
| [anim.go](../prototype/anim.go) | 纯数学：cubic-bezier、动作/换图采样、仿射矩阵 |
| [pet.go](../prototype/pet.go) | 状态机：pose/mood/swap/action/settle/点击/拖拽/粒子生成 |
| [render.go](../prototype/render.go) | 逆向仿射采样、预乘 alpha 合成、爱心/星形/圆点粒子 |
| [window_windows.go](../prototype/window_windows.go) | Win32 窗口、DIB、`UpdateLayeredWindow`、WndProc |
| [bubble_windows.go](../prototype/bubble_windows.go) | 右键气泡：GDI 中文测量折行、圆角/尾巴/阴影 sprite、220ms pop→4.5s→180ms 淡出 |
| [dialogue.go](../prototype/dialogue.go) | 原版 `DIALOGUE.interact.{feed,poke,praise}` 的 30 条台词（去尾 emoji） |
| [startup_windows.go](../prototype/startup_windows.go) | 开机自启动：可替换 `startupStore` + x/sys registry 的 `winStartupStore`（HKCU Run）、引号绝对路径、陈旧值判定、`toggleStartup`；成功后 `showNotice` 显示已开启/已关闭/失败气泡 |
| [assets.go](../prototype/assets.go) | `go:embed` 读 WebP、解码、CatmullRom 预缩到目标尺寸 |
| [anim_test.go](../prototype/anim_test.go) | 8 个测试：关键帧、过冲、换图、命中区、仿射逆、拖拽、绝对光标同步、透明边角 |
| [menu_test.go](../prototype/menu_test.go) | 4 个测试：投喂/戳/夸夸 mood 与 3s 期限、到期回待机、尺寸 preset 循环、resize 几何重建与回原位 |
| [bubble_test.go](../prototype/bubble_test.go) | 3 个测试：台词池与 4.5s 时序、200/350 两档 sprite 能装入窗口、渲染/淡出/点气泡不摸头 |
| [multimonitor_test.go](../prototype/multimonitor_test.go) | 2 个测试：左副屏负坐标拖拽与虚拟桌面夹取、回到原位；虚拟桌面包含主工作区 |
| [dpi_test.go](../prototype/dpi_test.go) | 4 个测试：350@175%↔200@100% 等比与中心锚定、拖拽抓取点随窗口缩放、回原位跨 DPI、非法 DPI |
| [startup_windows_test.go](../prototype/startup_windows_test.go) | 6 个内存 store 测试（加引号路径/旧路径覆盖/关闭/错误/菜单命令连点+气泡文案时序/失败通知/三态渲染） + 1 个默认 skip 的真实 Run opt-in |

### 3.1 核心技巧 1：固定窗口，用 `poseMatrix` 把位图放到会动的位置

`pet.go` 的 `poseMatrix(now)` 就是原版 DOM 嵌套变换的 Go 版本：

1. `motionAt(now)` 取当前最高优先级的动作：拖拽 → 回正 settle → 轻弹 bounce →
   换图 swap → 一次性 action → 无；
2. 叠上 sway 旋转层（原点在 50% 92%）与 gaze 平移；
3. 叠上外层 breathe 的 `translateY`；
4. 所有平移/粒子半径乘 `unit = size / 200`，跟随 DPI/尺寸缩放幅度。

```go
// 伪代码（完整版见 anim.go / pet.go）
m := p.motionAt(now)
m.tx *= p.unit; m.ty *= p.unit
layer := affineRotate(swayDeg(now)+p.gazeRot, ox+0.50*s, oy+0.92*s)
layer = affineTranslate(p.gazeX, p.gazeY).mul(layer)
motion := affineTranslate(m.tx, m.ty).
    mul(affineRotate(m.rot, mpx, mpy)).
    mul(affineScale(m.sx, m.sy, mpx, mpy))
return affineTranslate(0, breatheY(now)*p.unit).
    mul(motion).mul(layer).mul(affineTranslate(ox, oy))
```

其中 `affine` 是 2×3 矩阵 `[a b c; d e f]`，`mul` 是矩阵乘法（右边的先作用）。
`affineRotate/Scale` 都把 pivot 包进矩阵，所以“绕 50% 92% 旋转”和
CSS `transform-origin` 是一回事。**要改一个动作幅度，只改这些采样函数即可，
不用碰 Win32。**

### 3.2 核心技巧 2：用二分求 cubic-bezier 的 x→y

CSS 的 `ease-in-out/cubic-bezier(...)` 给定的是控制点 `(x1,y1),(x2,y2)`，
进度 `x` 对应的参数 `s` 要先解 `B_x(s)=x`，再算 `B_y(s)`；
`y` 可以 >1（过冲），所以不能简单 `y=bezier(x)`。
`anim.go` 用 32 次二分求 `s`；每帧只采样几处，开销可忽略：

```go
func bezierEase(x1, y1, x2, y2 float64) func(float64) float64 {
    // B(t) = 3(1-t)^2 t p1 + 3(1-t)t^2 p2 + t^3
    return func(x float64) float64 {
        lo, hi := 0.0, 1.0
        for i := 0; i < 32; i++ {
            mid := (lo + hi) / 2
            if bezier(mid, x1, x2) < x { lo = mid } else { hi = mid }
        }
        return bezier((lo+hi)/2, y1, y2)
    }
}
```

`easeReact = bezierEase(.34, 1.56, .64, 1)` 会返回超过 1 的进度，
所以 `react` 会在 35% 附近短暂压过 -12px 的峰值再弹回，这就是 Q 弹的来源。
`sampleAction(kind, p)` 按 1.4 的表做分段插值（`p` 是 0..1 的归一化时间）；
`hop/react/...` 的 `tx,ty,rot,sx,sy` 全部来自这里。

### 3.3 核心技巧 3：换图过渡就是 140+480ms 的状态

```go
// elapsed < 140ms：easeHide 到 translateY(12) scale(.86,.92)
// elapsed >= 140ms：先在 tick 里 currentPose = swap.to，再以
//   translateY(18) scale(.88,.94) 为起点用 easePop 480ms 弹回 neutral
```

`swapMotion(elapsed)` 是纯函数；`tick` 负责在 140ms 时真正换 `currentPose`，
620ms 后把 `swap` 置 nil。新点击会替换 `swap`，不会出现旧回调覆盖新姿势
（Go 没有异步 onfinish；只信 `elapsed` 和当前 swap 指针即可）。
原型里点击反应**不走这段**：点击会立刻 `hardSetPose` 并开 `actionReact`，
“先弹一下，出现抱头图”，反馈更即时。

> 原版 `showMood(..., animate=true)` 的点击反应其实也会走 soft 换图，并
> 同时加 `react` class；原型为了让按下反馈更即时，把点击姿势设为
> `soft=false`，只保留 0.62s 的 react 弹跳。数值与触发条件仍一致。

### 3.4 核心技巧 4：拖拽状态机（逻辑像素 vs 物理像素）

```go
// 按下：记 grabDX = cursorScreenX - winX；存 down 本地坐标用于点击命中
// 移动超过 4px：dragging=true，清 mood/action/settle，换成 "pick-up" 姿势
//   每帧 / 每收到有位移的指针消息，都用 GetCursorPos 的绝对坐标：
//     vx = dx / unit, vy = dy / unit        // 逻辑像素/事件
//     angle = clamp(vx * 1.1, -16, 16)
//     winX = clamp(cursor - grabDX, ...), winY = ...
// 松手：speed<6 → bounce；否则 step = clamp(v*2.4, ±70)*unit 一步，
//        settle = clamp(vx*1.25, ±20)° 在 420ms 内回正；碰边则 0°
```

原版用 pointermove 事件的 `clientX/clientY`；自绘窗口**不能**照抄
`screen := winX + clientX`：拖动时窗口自己在移动，排队中的 `WM_MOUSEMOVE.lParam`
客户区坐标可能相对**旧**窗口位置，`winX + clientX` 会多算一段距离，下一帧窗口
继续被推走，随后漂移/回拉形成反馈振荡（2026-12-18 第一版正是这样全屏闪跳的，
见 [CHANGELOG.md](../CHANGELOG.md)）。修复后的唯一坐标源是 `GetCursorPos()` 的绝对
屏幕像素：帧定时器每 tick 调 `syncPointer(now)`，按住时收到的 `WM_MOUSEMOVE`
也只调它；同一光标被重复采样时 `dx==0 && dy==0` 直接 return，不会清零倾角/速度，
也不受“窗口自己移动诱发的零位移消息”影响。原型里 `unit` 把幅度与高 DPI 解耦：
窗口/图放大 1.65 倍时，位移和粒子也乘 1.65，角度不变。

**多显示器注意**：`SystemParametersInfo(SPI_GETWORKAREA)` 只是主屏工作区；拖拽边界
要用 `GetSystemMetrics(SM_XVIRTUALSCREEN / SM_YVIRTUALSCREEN / SM_CXVIRTUALSCREEN /
SM_CYVIRTUALSCREEN)` 的虚拟桌面矩形（注意左/上副屏的负坐标）并保存为一组
`moveLeft…` 边界；`SPI_GETWORKAREA` 留给“默认位置/回到原位”。这是 2026-12-21
修复“只能拖在主屏”的改动，详见 [CHANGELOG.md](../CHANGELOG.md)。

**右键气泡**：原版用 DOM `<div>` + CSS（白底圆角/尾巴/阴影、13px 字号、4.5s 显示、
220ms pop、180ms 淡出）。纯 Go 版没有 DOM：用 GDI 量中文文本并栅格化成 alpha
mask，自绘圆角/尾巴/阴影到预乘 RGBA sprite，复用同一个 `drawImageAlpha` 合成。
窗口需为气泡预留上方/左右透明空间（320u 宽、offsetY=120u）；气泡只用于右键
feed/poke/praise 三项，台词取自原版台词池。完整说明见
[CHANGELOG.md](../CHANGELOG.md)。

### 3.5 核心技巧 5：每帧的 CPU 渲染

```go
func drawPose(dst, src *image.RGBA, m affine) {
    inv, _ := m.invert()
    // 先用 4 个角算出变换后的包围盒，只遍历它
    for y ... for x ... {
        sx, sy := inv.apply(float64(x)+0.5, float64(y)+0.5) // 目标像素中心反算源位置
        r,g,b,a := bilinear(src, sx, sy)                    // 4 邻域双线性
        // 源和目标都预乘 alpha；over: out = src + dst*(1-srcA)
        out = r + dstR*(1-a/255) // 其余通道同理
    }
}
```

* **预乘 alpha** 是透明窗不出现白边/黑边的关键：`image.RGBA` 也是预乘的；
  `UpdateLayeredWindow` 用 `BLENDFUNCTION{AlphaFormat: AC_SRC_ALPHA,
  SourceConstantAlpha:255}`，DIB 像素顺序是 **B,G,R,A**（不是 RGBA）。
* 源图 512→目标尺寸只在启动时做一次 `CatmullRom.Scale`，每帧只是
  1:1 左右的旋转/平移双线性重采样，边缘稳定不闪；
* 每帧 48k–100k 像素，纯 Go 足够 60fps；`frame` 和 `dib` 复用不产生 GC 垃圾；
* 粒子最后画：`drawParticles` 按 `(now-born)/ttl` 求进度，
  `heart` 用隐式方程 `(x²+y²−1)³ − x²y³ ≤ 0`，`spark` 是五角星多边形，
  `dot` 是圆；每像素 2×2 超采样抗锯齿，向 RGBA 做 source-over；
  `len(particles)>=30` 时不再 spawn，TTL 到自动丢弃。

### 3.6 其他工程细节

* **命中区**用完整 200×200 方框归一化坐标（见 1.4），不是用渲染后的 alpha；
  点击坐标要先换算到 pose frame 局部坐标：`(clientX-offsetX)/size`。
* **DPI**：启动时 `SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2)`，
  用 `GetDpiForSystem()` 得 175%（本机）→ 默认 `size=round(200*1.75)=350px`；
  `unit=size/200`，所有位移/粒子半径一起乘。`-size N` 可强制物理像素。
  **2026-12-21 起支持每屏 DPI**：`WM_DPICHANGED` 记录 pendingDPI（onTimer 应用避免
  重入），另轮询 `GetDpiForWindow` 兜底；`Pet.changeDPI` 按
  `newDPI/oldDPI` 同时缩放 `size/sizeBase/unit/窗口几何` 并重载立绘，所以
  350px@175% → 200px@100% 视觉大小一致。拖拽中按新/旧窗口比缩放抓取偏移，
  `回到原位` 跨 DPI 时用 `resetAfterDPI` 在缩放完成后再落主屏右下角。
  细节与真实双屏探测见 [CHANGELOG.md](../CHANGELOG.md)。
* **开机自启动**：写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
  的 `DSHWhalePet = "<exe 绝对路径>"`（当前用户，无需管理员）；右键菜单每次打开
  重新读取并和当前 exe 路径比较，相同才 `CheckMenuItem(...MF_CHECKED)`。点击只切换
  这一个值：开→`SetStringValue`，关→`DeleteValue`，不碰其他启动项；点击后调用
  `Pet.showNotice` 在头顶气泡反馈「开机自启动已开启 / 已关闭 / 设置失败」（与台词气泡
  同款 4.5s 显示，不改姿势）。存储抽成
  `startupStore` 接口以便内存单测；真实实现用 `x/sys/windows/registry`。
  细节见 [CHANGELOG.md](../CHANGELOG.md)。
* **定时器**：`WM_TIMER` 只负责“喊一嗓子”；不要用“动画帧计数 ×16ms”累计时间，
  否则系统卡顿会慢放；所有状态都存 `time.Time`，每帧以绝对时间采样。
* **资源**：只 embed 用到的 17 张（本原型）→ exe 约 4.34MB；把完整 92 张都放进
  `assets/` 则 `go:embed assets/*.webp` 自动全收，启动时全部解码会多约
  十几 MB 内存；更好的做法是按需解码 + 空闲预加载（原版每 120ms 预取一张）。
* **授权**：上游是 MIT（`Copyright (c) 2026 Sutera-Diffusus`），原型内保留
  `prototype/LICENSE-dsh-whale-musume.txt`；再分发素材请保留版权与许可文本。
  whale-musume 原创代码与文档以 **AGPL-3.0** 发布（Copyright © 2026 AndydevCn
  and contributors，完整文本见根目录 `LICENSE`）。

## 4. 想再进一步可以做什么

当前原型只实现了“像她、会呼吸、会回应摸头、能拖拽、有粒子”。一个完整桌宠还可以：

* **气泡/对话**：路线 A 直接一个绝对定位 div；路线 B 可用第二个 layered
  window 画气泡，或 GDI+ `DrawString`/DirectWrite 到 RGBA 上叠加；打字机可
  用一个 `(now-start)/charDuration` 采样字符数；
* **工作联动**：用 `GetLastInputInfo` 判断离开/回来；用前台窗口标题/进程
  判断“写代码/开会”；或让 DSH 插件暴露本地 WebSocket/命名管道；
  状态机沿用原版 `computeState` 的优先级；
* **托盘与设置**：`Shell_NotifyIcon` + 右键菜单（显示/隐藏、大小、置顶、
  开机启动 `HKCU\…\Run`、置顶开关、退出）；配置写 `%APPDATA%\<app>\`;
* **表情更细**：选 `blush/star/sleep/...` 等整图；想做“眨眼”必须自己拆图：
  分层 PNG（身体/眼睛闭/眼睛开）或 Live2D/Spine；Go 没有成熟 Live2D 运行时，
  通常仍是在 WebView 里用 JS 库播放；
* **天气/节日/游戏**：原版的 weather FX 是 canvas/DOM 粒子；游戏是状态机；
  都可以独立像 `particle` 切片一样搬过来；
* **无边框拖动**：原型是手动跟随，不需要 `WM_NCHITTEST` 的 HTCAPTION hack；
  如果重新走 Wails 路线，可交给窗口拖动 API。

## 5. 原版源码索引（上游 commit `64e141d`）

* 仓库：<https://github.com/Sutera-Diffusus/dsh-whale-musume>
* CSS：<https://github.com/Sutera-Diffusus/dsh-whale-musume/blob/64e141df933ece74abfbde1e567a45985844d807/assets/dsh-whale-moe.css#L357-L439>
  （最终生效的呼吸/摇摆/动作/粒子，1.2–1.4 的关键帧来源）
* JS 换图：<https://github.com/Sutera-Diffusus/dsh-whale-musume/blob/64e141df933ece74abfbde1e567a45985844d807/assets/dsh-whale-moe.js#L197-L327>
* JS 点击：同文件 `L824-L871`；待机计时 `L3726-L3772`；拖拽 `L520-L644`；
  粒子 `L928-L945`；注视 `L3783-L3802`
* 核心状态机/命中区/姿态表：<https://github.com/Sutera-Diffusus/dsh-whale-musume/blob/64e141df933ece74abfbde1e567a45985844d807/assets/whale-moe-core.js>
  （`POSES` L20、`HIT_ZONES` L169、`computeState` L210）

复现原型、运行测试、截图验证见 [CHANGELOG.md](../CHANGELOG.md)；
所有产物与文件用途见 [CHANGELOG.md](../CHANGELOG.md)。

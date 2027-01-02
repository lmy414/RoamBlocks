# Mio 第一期 UI 与动效契约

本文定义 Mio 第一期暗色桌面工作台（Linear Inset 骨架）的完整界面、布局、交互状态机和动效数值。后续在 MyGo 原生客户端中复刻时，直接照本文参数和状态规则实现，不需要回猜 Web 样式。

## 定位与源码依据

本契约只约束前端表现、交互逻辑和动画数值，不定义服务端 API、持久化表结构或运行时通信协议。页面固定为纯暗色模式，移除所有亮暗切换入口，面向站长个人桌面使用。

| 模块 | 参考源文件 | 作用 |
| --- | --- | --- |
| 窗口与布局常量 | [layout.ts](../ui/tone/lab/layout.ts) | 栏宽上下限、磁吸阈值和防挤压计算 |
| 双栏弹簧骨架 | [Workspace.tsx](../ui/tone/lab/Workspace.tsx)、[Workspace.module.css](../ui/tone/lab/Workspace.module.css) | 三栏 Inset 网格、拖拽分隔线与双栏阻尼弹簧 |
| 左栏导航 | [Sidebar.tsx](../ui/tone/lab/Sidebar.tsx)、[Sidebar.module.css](../ui/tone/lab/Sidebar.module.css) | 顶栏、Mio 行、Bot 列表和 60 px 图标轨 |
| 悬浮身份胶囊 | [WorktreeSwitcher.tsx](../ui/tone/lab/WorktreeSwitcher.tsx)、[WorktreeSwitcher.module.css](../ui/tone/lab/WorktreeSwitcher.module.css) | 右栏开关与当前 Bot 专属工作树下拉 |
| 主聊卡与输入栏 | [ChatCard.tsx](../ui/tone/lab/ChatCard.tsx)、[ChatCard.module.css](../ui/tone/lab/ChatCard.module.css) | 消息流、工具行、输入栏、模型与用量浮层 |
| 右侧卡片入口 | [CardSlot.tsx](../ui/tone/lab/CardSlot.tsx)、[CardSlot.module.css](../ui/tone/lab/CardSlot.module.css) | 两级卡片入口、协议注册与滑动切换轨道 |
| 文件功能卡 | [FilesCard.tsx](../ui/tone/lab/FilesCard.tsx)、[FilesCard.module.css](../ui/tone/lab/FilesCard.module.css)、[fileData.ts](../ui/tone/lab/fileData.ts) | 按 Bot 隔离的目录树、预览、编辑、引用和撤销 |
| 命令面板与新建弹窗 | [CommandPalette.tsx](../ui/tone/lab/CommandPalette.tsx)、[CommandPalette.module.css](../ui/tone/lab/CommandPalette.module.css) | `Ctrl+K` 面板与原地新建工程 Bot 弹窗 |
| 入口与状态编排 | [Home.tsx](../ui/tone/lab/Home.tsx)、[demoData.ts](../ui/tone/lab/demoData.ts)、[main.tsx](../ui/tone/lab/main.tsx) | 跨组件状态、快捷键和分层 `Esc` 处理 |
| 图标与头像资产 | [kubai-line-icons.json](../apps/desktop/assets/kubai-line-icons.json)、[mio-avatar.jpg](../apps/desktop/assets/mio-avatar.jpg) | 24×24 线性图标（`strokeWidth = 1.6`）和 Mio 头像 |

同心圆角规则的通用检验方法见 [Mio 圆角与间距](Mio圆角与间距.md)，产品范围和权限边界见 [产品需求](产品需求.md)。

![第一期首页与右侧卡片入口](images/phase1-home-hub.png)

## 暗色视觉规范与设计令牌

### 表面、细线与文字色值

所有颜色直接取自 Tone 暗色色阶和预览层覆盖值，单位均为 CSS RGB / Hex。

| 语义名称 | 对应令牌 | 色值 | 使用位置 |
| --- | --- | --- | --- |
| 画布底板 | `--ground` / `--tone-bg` | `#0a0a0b` | 窗口根底色、左栏背景、状态圆点外描边 |
| 卡片表面 | `--tone-bg-surface` | `#171719` | 主聊卡、右卡片槽、文件预览与编辑区 |
| 目录区背景 | `42% #0a0a0b + 58% #171719` | `#111113`（近似） | 文件卡左侧 228 px 目录树背景 |
| 输入框底 | `--tone-bg-input` | `#121213` | 聊天输入盒、弹窗文本输入框、未绑定路径框 |
| 浮层表面 | `--tone-bg-popover` | `#1d1d20` | 下拉菜单、模型浮层、用量浮层、命令面板、撤销条 |
| 抬高层表面 | `--tone-bg-elevated` | `#222225` | 中栏顶部悬浮身份胶囊 |
| 悬浮填充 | `--tone-bg-hover` | `rgba(255, 255, 255, 0.065)` | 左栏行悬浮背景 |
| 选中填充 | `--tone-bg-selected` | `rgba(255, 255, 255, 0.10)` | 左栏当前联系人选中背景 |
| 卡片细线 | `--card-border` | `rgba(255, 255, 255, 0.08)` | 外卡片描边、内部分割线、输入盒常态边线 |
| 浮层细线 | 浮层边框 | `rgba(255, 255, 255, 0.09)` | 悬浮身份胶囊、命令面板、弹窗边框 |
| 主文字 | `--tone-ink` | `#fafafa` | 标题、正文、选中项文字 |
| 次文字 | `--tone-ink-secondary` | `#d4d4d8` | 未选中行、说明段落、代码次级信息 |
| 弱文字 | `--tone-ink-muted` | `#b4b4ba` | 图标、时间戳标签、工具触发器 |
| 更弱文字 | `--tone-ink-faint` | `#94949b` | 占位符、路径提示、行号、空闲态文字 |
| 主按钮底与字 | `--tone-primary` / `--tone-ink-on-primary` | `#fafafa` / `#0a0a0b` | 发送按钮、保存按钮、创建与关联按钮 |
| 信息 / 进行中 | `--tone-info-ink` | `#70b8ff` | `进行中` 状态点、键盘焦点环、RoamBlocks 头像主色 |
| 成功 / 在线 / 新增 | `--tone-success-ink` | `#1fd8a4` | Mio 在线圆点、文件 `A` 标记、Mix 头像主色 |
| 警告 / 待确认 / 修改 | `--tone-warning-ink` | `#ffca16` | `待确认` 状态、文件 `M` 标记、未保存圆点、Rrin 头像主色 |
| 危险 / 返工 | `--tone-danger-ink` | `#ff9592` | `返工` 状态、删除悬浮态、新建校验错误 |
| AI / 待审查 | `--tone-ai-ink` | `#b1a9ff` | `待审查` 状态、三视库头像主色 |

### 材质与阴影铁律

静态布局层（左栏、主聊卡、右卡片槽、文件树、预览区、工具行）一律零阴影，只靠色差和 `1 px` 细线建立层级，禁止卡片内再套带阴影的卡片。

只有浮在内容之上的临时或悬浮层使用柔和深影：

| 浮层 | 阴影值（CSS `box-shadow`） |
| --- | --- |
| 悬浮身份胶囊 | `0 6px 20px -4px rgba(0, 0, 0, 0.56), 0 2px 6px -1px rgba(0, 0, 0, 0.36)` |
| 展开左栏悬浮钮 | `0 2px 10px -2px rgba(0, 0, 0, 0.45)` |
| 模型 / 用量浮层 | `0 12px 32px -6px rgba(0, 0, 0, 0.58), 0 2px 8px -1px rgba(0, 0, 0, 0.42)` |
| 工作树下拉浮层 | `0 14px 36px -6px rgba(0, 0, 0, 0.64), 0 2px 8px -1px rgba(0, 0, 0, 0.45)` |
| 命令面板与新建弹窗 | `0 20px 48px -10px rgba(0, 0, 0, 0.65), 0 4px 14px -2px rgba(0, 0, 0, 0.48)` |
| 撤销删除提示条 | `0 8px 24px -6px rgba(0, 0, 0, 0.22)` |

### 圆角、曲率与字体

支持超椭圆时普通盒子优先使用 `superellipse(1.25)`，不支持的环境回退到标准圆角。圆形和胶囊始终保持 `round`。

| 元素 | 圆角 |
| --- | --- |
| 主聊卡、右卡片槽、命令面板、新建弹窗 | `12 px` |
| 左栏联系人行、用户气泡、输入盒、浮层、卡片入口项、空态图标底块 | `10 px` |
| 工具行、展开左栏钮、卡片入口图标底块 | `8 px` |
| 顶栏小按钮、模型选项、目录树行、按钮 | `6 px` |
| 文件区极小图标钮、操作钮、思考等级按钮 | `5 px` |
| 目录树行尾删除钮 | `4 px` |
| 悬浮身份胶囊、进度条、分隔线握柄 | `9999 px` |
| Mio 头像、在线点、状态圆点、未保存圆点 | `50%` |

字体只允许 `400`、`500`、`600` 三个字重，所有字号不小于 `12 px`。数字、宽度读数、文件数和代码行号启用 `tabular-nums`。滚动条宽度为 `6 px`，滑块色为 `rgba(250, 250, 250, 0.18)`，悬浮时为 `0.28`，轨道透明。

| 场景 | 字号 / 行高 | 字重 | 字体族 |
| --- | --- | --- | --- |
| 对话正文、输入框、左栏联系人名 | `14 px / 23 px`（输入 `21 px`，联系人 `20 px`） | `400`（Mio 名 `600`，Bot 名 `500`） | `--tone-font-sans` |
| 卡片标题、入口项标题、身份胶囊主名 | `13 px / 18 px` | `600` | `--tone-font-sans` |
| 用户气泡、Markdown 正文、弹窗输入 | `13 px / 20 px`（Markdown `21 px`） | `400` | `--tone-font-sans` |
| 目录树文件名、代码预览、代码编辑 | `12.5 px / 20 px`（树行 `18 px`） | `400`（选中树行 `500`） | 目录 sans，代码 mono |
| 辅助标签、路径、状态、时间戳、按钮 | `12 px / 16 px` | `400` 或 `500` | `--tone-font-sans`（分支与标识用 mono） |
| Markdown 一/二/三级标题 | `17/24`、`14/20`、`13/19 px` | `600` | `--tone-font-sans` |

## 三栏 Inset 布局几何与自动避让

窗口不设顶部标题栏。整窗采用单行 5 列网格：`[左栏] [左分隔槽] [主聊卡 1fr] [右分隔槽] [右卡片槽]`，四边外边距均为 `gap`。视口宽度 `< 590 px` 时 `gap = 4 px`，其余情况 `gap = 8 px`。可见分隔槽宽等于 `gap`，指针热区宽 `16 px`，中心指示条尺寸 `2 × 40 px`（常态透明，悬浮或聚焦时透明度 `0.45`，拖拽触及左栏磁吸阻力区时变为 `2 × 64 px` 且透明度 `0.85`）。

### 宽度常量与计算公式

| 常量或公式 | 数值或表达式 | 说明 |
| --- | --- | --- |
| `LEFT_DEFAULT` | `224 px` | 左栏默认展开宽，双击左分隔线复原到此值 |
| `LEFT_MIN` | `188 px` | 左栏展开态最小宽，低于后进入橡皮筋阻力区 |
| `LEFT_MAX` | `256 px` | 左栏展开态最大宽 |
| `LEFT_RAIL` | `60 px` | 左栏收起为图标轨的固定宽 |
| `LEFT_SNAP_IN` | `128 px` | 展开态向左拖过此值时磁吸为图标轨 |
| `LEFT_SNAP_OUT` | `150 px` | 图标轨向右拖过此值时弹回展开态 |
| `MIN_CENTER` | `320 px` | 中间主聊卡保底宽，任何时候不可低于此值 |
| `RIGHT_MIN` | `320 px` | 右卡片槽最小宽 |
| `defaultRight` | `clamp(round(viewport * 0.38), 420, 620)` | 右栏按视口自动计算的默认宽，双击右分隔线复原到此值 |
| `maxRight` | `max(320, viewport - gap * 3 - 320)` | 右栏最大可拖宽（以自动隐藏左栏为前提） |

打开右栏时，先计算两栏同时显示是否会挤压主聊卡：

```go
func wouldSqueezeCenter(viewport, leftWidth, rightWidth, gap float64) bool {
    return viewport-gap*4-leftWidth-rightWidth < 320
}
```

当 `rightOpen && leftMode != "hidden" && wouldSqueezeCenter(...)` 成立时，`autoFolded = true`，左栏临时变为 `hidden`，只保留中栏左上角 `32 × 32 px` 的 `[展开左栏]` 按钮。此时用户点击 `[展开左栏]` 会关闭右栏并让左栏恢复到原模式，双击右分隔线或直接关闭右栏也会自动恢复左栏。

| 视口宽（`gap = 8`） | 默认打开右栏（左 / 中 / 右） | 右栏拖至最大（左 / 中 / 右） |
| --- | --- | --- |
| `1024 px`（左栏原为展开） | 自动避让：`0 / 580 / 420` | `0 / 320 / 680` |
| `1024 px`（左栏原为图标轨） | 三栏同屏：`60 / 512 / 420` | `0 / 320 / 680` |
| `1440 px` | 三栏同屏：`224 / 645 / 547` | `0 / 320 / 1096` |
| `1920 px` | 三栏同屏：`224 / 1044 / 620` | `0 / 320 / 1576` |

## 物理弹簧与全部动效参数

### 双栏阻尼弹簧帧循环

左右两栏宽度不用 CSS 过渡，统一由一个按需启动的帧循环（Web 端为 `requestAnimationFrame`，MyGo 端为与刷新率同步的 `tick`）驱动。两栏都静止时停止调度，保证闲置 CPU 占用为 0。

```go
// 单帧推进，dt 以秒计，钳制上限避免切后台回来产生大步长
dt := math.Min((nowSec - lastSec), 0.05)

lForce := -st.Stiffness * (st.Width - st.Target)
lDamper := -st.Damping * st.Velocity
st.Velocity += (lForce + lDamper) * dt
st.Width += st.Velocity * dt
st.Gap += (st.TargetGap - st.Gap) * math.Min(1, dt*16)

rForce := -st.RStiffness * (st.RWidth - st.RTarget)
rDamper := -st.RDamping * st.RVelocity
st.RVelocity += (rForce + rDamper) * dt
st.RWidth += st.RVelocity * dt
st.RGap += (st.RTargetGap - st.RGap) * math.Min(1, dt*16)

// 静止收敛阈值：位置误差 < 0.15 px，速度 < 0.5 px/s，间隙误差 < 0.1 px
```

| 弹簧场景 | `stiffness` | `damping` | 目标与阻力规则 |
| --- | --- | --- | --- |
| 左栏常规切态（按钮 / 自动避让） | `320` | `26` | 目标在 `224 / 60 / 0` 间切换 |
| 左栏磁吸落位、回弹与双击复原 | `320` | `24` | 稍微更活泼的弹性收尾 |
| 左栏直拖跟随（`raw >= 188`） | `620` | `44` | 紧贴指针，`clamp(raw, 188, 256)` |
| 左栏橡皮筋区（`128 <= raw < 188`） | `460` | `34` | `188 - (188 - raw) * 0.35`，分隔线高亮 |
| 图标轨向右拉拽滞回（`raw <= 150`） | `480` | `32` | `60 + clamp((raw - 60) * 0.12, -3, 12)` |
| 右栏滑入展开 | `320` | `27` | 从 `0` 滑至 `sizes.right` |
| 右栏滑出收起 | `340` | `31` | 收尾更干脆，防止拖尾 |
| 右栏直拖跟随 | `620` | `44` | 紧贴指针，`clamp(raw, 320, maxRight)` |

松手时，如果左栏仍在 `expanded` 且指针处于 `raw < 188`，弹回 `sizes.left`（默认 `224 px`）。如果已跨越 `128 px` 切到 `rail`，锁定在 `60 px`。从 `rail` 拉过 `150 px` 后切回 `expanded` 并取 `clamp(round(raw), 188, 256)`。

### 弹簧进度插值公式

每一帧同时产出两个归一化进度变量，驱动内部透明度和位移：

- 左栏进度 `railProgress = clamp((188 - leftWidth) / (188 - 60), 0, 1)`：
  - 展开态文字透明度 `expandOp = clamp(1 - railProgress * 2.4, 0, 1)`，水平偏移 `translateX(-6 * railProgress px)`
  - 图标轨元素透明度 `railOp = clamp((railProgress - 0.55) / 0.45, 0, 1)`，底部快捷栏偏移 `translateY(10 * (1 - railOp) px)`，头像状态角标缩放 `0.4 + railOp * 0.6`
- 右栏进度 `rightProgress = clamp(rightWidth / max(1, rightBaseWidth), 0, 1)`：
  - 右栏内容容器始终保持固定宽度 `sizes.right`（避免展开过程中文字重排）
  - 透明度 `clamp(rightProgress * 1.35, 0, 1)`
  - 位移 `translateX((1 - rightProgress) * 24 px)`，缩放 `0.988 + rightProgress * 0.012`，变换原点为右边缘垂直中心

### 补间曲线与时长表

除双栏阻尼弹簧外，所有交互动效均不超过 `240 ms`。当系统开启减弱动效时，跳过所有弹簧积分和补间，直接应用终态并关闭 `will-change`。

| 动效目标 | 时长 | 缓动曲线 | 变化属性与起止值 |
| --- | --- | --- | --- |
| 右侧卡片入口 ↔ 具体卡片（`slotTrack`） | `240 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `translateX(0)` ↔ `translateX(-100%)` |
| 文件卡紧凑态目录 ↔ 预览（`track`） | `240 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `translateX(0)` ↔ `translateX(-100%)` |
| 文件卡跨 `600 px` 单/双栏切换（`treePane`） | `220 ms`（边线 `180 ms`） | `cubic-bezier(0.22, 1, 0.36, 1)` | `width`、`flex-basis` 和右分隔线颜色 |
| 文件夹展开/收起与新建栏折叠 | 高度 `190 ms` / 透明 `150 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `grid-template-rows: 0fr` ↔ `1fr`，`opacity: 0` ↔ `1` |
| 删除撤销条弹出（`toastUp`） | `180 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `opacity: 0`、`translateY(10 px)`、`scale(0.98)` → 终态 |
| 切换 Bot 目录树（`treeSwap`） | `160 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `opacity: 0`、`translateX(-6 px)` → 终态 |
| 切换文件或渲染模式（`contentIn`） | `150 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | `opacity: 0`、`translateY(4 px)` → 终态 |
| 图标旋转、右箭头轻移、按压微缩 | `140 ms` | `cubic-bezier(0.22, 1, 0.36, 1)` | 文件夹箭头 `0 ↔ 90°`，入口右箭头 `+2 px`，按钮 `:active` `scale(0.96)`，行 `:active` `scale(0.992)` |
| 悬浮颜色与边框高亮 | `110 ms`（输入盒 `140 ms`） | `cubic-bezier(0.23, 1, 0.32, 1)` | 背景色、文字色、边框色、透明度 |

## 前端功能与模块状态机

### 左栏导航（Sidebar）

左栏顶栏、Mio 行和 Bot 列表行共用同一条绝对图标中轴 `x = 30 px`（相对窗口左边缘为 `38 px`），从展开态 `224 px` 磁吸到 `60 px` 图标轨时，三类图标中心偏移必须为 `0.0 px`：

- 顶栏按钮容器外距 `6 px`、内边距 `10 px`，收起按钮宽 `28 px`，中心 `6 + 10 + 14 = 30 px`
- Mio 行外距 `6 px`、边框 `1 px`、内边距 `5 px`，头像宽 `36 px`，中心 `6 + 1 + 5 + 18 = 30 px`
- Bot 行外距 `6 px`、边框 `1 px`、内边距 `6 px`，头像宽 `34 px`，中心 `6 + 1 + 6 + 17 = 30 px`

顶栏只放 3 个按钮：左侧 `[收起/展开左栏]`，右侧 `[新建 Bot]` 和 `[搜索 Ctrl+K]`。收起为图标轨时，`[新建 Bot]` 与 `[搜索]` 在底部竖排展示，间距 `6 px`。Mio 行高 `52 px`，Bot 行高 `48 px`，两者之间用纯 `24 px` 纵向空白分隔，不放分组标题文字。Bot 行状态角标按优先级只显示一项：`待确认`（黄）> `返工`（红）> `进行中 / 待审查`（蓝），右侧保留至少 `6 px` 内边距（默认宽 `224 px` 实测右净距 `19 px`）。`leftMode` 取值 `expanded | rail | hidden`，持久化在本地配置键 `mio.lab.linear.leftMode`。

### 悬浮身份胶囊与工作树切换器（SessionCapsule）

胶囊悬浮在中栏顶部正中，`top: 12 px`，高 `36 px`，最大宽 `calc(100% - 104 px)`，确保在 `320 px` 窄主聊区下也不遮挡左上角 `32 × 32 px` 的 `[展开左栏]` 按钮。

- **左半身份区**：显示头像与当前联系人名，点击切换右侧卡片槽开关。打开时先进入「卡片入口」。
- **右半工作树切换区**：仅当当前 Bot 的工作树列表非空时显示。在 `Mio` 和无工作树的 Bot 下彻底隐藏，不出现全局跨 Bot 列表。
- **下拉菜单**：宽度 `min(304 px, 容器宽 - 16 px)`，最大高 `min(420 px, 100dvh - 96 px)`，只列当前 Bot 的 `主聊` 和该 Bot 所属工作树（标题、分支名、语义状态文字、当前选中勾选）。

### 主聊卡与一体式输入栏（ChatCard）

主聊卡没有实心顶栏，对话滚动区上内边距 `64 px` 避开悬浮胶囊。容器宽 `< 480 px` 时，对话区左右内边距从 `24 px` 收紧为 `16 px`，输入区左右内边距从 `20 px` 收紧为 `12 px`。消息列表和草稿文本均按 `selected` 键（`mio`、`bot:<id>` 或 `tree:<wtId>`）独立保存。

输入栏高度随内容自动在 `44..160 px` 之间增长。必须监听输入法组合状态（`IME composing`），组合期间按 `Enter` 不能发送。底部工具条左侧为模型选择触发器（显示当前模型与思考等级），向上弹出菜单同时提供模型单选与思考等级三档分段（`低 / 中 / 高`）。右侧为上下文用量圆环（`16 × 16`、`r = 6`、`strokeWidth = 1.8`、演示值 `38%`）和发送按钮。工具行标题保持单行不换行（`white-space: nowrap`），点击工具行直达关联卡片。

### 右侧两级卡片入口（CardSlot）

右栏默认收起。打开后分为两层，放在同一条水平滑动轨道 `.slotTrack` 上，禁止用 `display: none` 硬切：

- **第一层（卡片入口，`hub`）**：`44 px` 顶栏显示图标、`卡片` 和当前联系人名。内容区为自适应网格 `repeat(auto-fill, minmax(220 px, 1fr))`，间距 `10 px`，外边距 `14 px`。每项展示 `36 × 36 px` 图标底块、卡片标题、实时摘要、可选语义徽章和右箭头。
- **第二层（具体卡片，`card`）**：`44 px` 顶栏最左侧固定为 `26 × 26 px` 的 `[← 返回卡片入口]` 按钮，随后是卡片图标、标题、副标题和右上角 `[×]` 收起右栏钮。滑回入口期间保留上一张卡片的渲染引用，防止滑动中途出现空白。

每张挂载到右侧槽位的卡片遵循同一份协议：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `string` | 唯一标识，如 `files` |
| `title` | `string` | 入口与卡片顶栏标题 |
| `icon` | `CardIconName` | 对应 Kubai Line 图标键名 |
| `subtitle` | 可选字符串或函数 | 顶栏副标题，例如 `Mix · /demo/mix-audio` |
| `summary` | 函数 `(ctx) => string` | 卡片入口实时摘要，例如 `mix-audio · 6 个文件 · 2 处改动` |
| `badge` | 可选函数 | 入口右上角可选状态提示（`info / warning / danger`） |
| `flush` | 可选 `boolean` | 为 `true` 时移除内容区内边距并交给卡片自行滚动分栏 |
| `render` | 函数 `(ctx) => Node` | 卡片主体内容 |

### 首期文件功能卡（FilesCard）

第一期只注册一张真实功能卡 `文件`（`id: 'files'`、`flush: true`）。按 `ownerId` 隔离数据、选中文件、展开目录和删除撤销记录：`Mio` 对应 `mio`，工程 Bot 的主聊和其工作树共享该 Bot 的 `bot.id`。

![第一期文件卡片双栏暗色视图](images/phase1-files-split.png)

- **未关联目录空态**：新建 Bot 若未填目录，打开文件卡显示空态引导、路径输入框和 `[关联文件夹]` 按钮。提交后原地绑定，不弹系统对话框。
- **响应式单/双栏**：内容容器宽 `>= 600 px` 时并排显示 `228 px` 左侧目录树和右侧预览/编辑区，中间用 `1 px` 细线分隔并隐藏返回目录钮。宽 `< 600 px` 时同一条轨道按 `translateX(0 ↔ -100%)` 切换目录和预览，并在预览顶栏显示 `[← 目录]`。若当前无选中文件，紧凑态强制显示目录页（`effectiveMobileView = selectedFile ? mobileView : 'tree'`），防止停留在空预览页。
- **目录操作**：顶部 `36 px` 栏显示根文件夹名、文件总数（`tabular-nums`）、新建文件和新建文件夹按钮。筛选框实时按文件名和路径过滤，过滤非空时自动展开命中路径，按 `Esc` 先清空筛选且不关卡片。内联新建栏平滑展开，校验空名、路径分隔符（`/`、`\`）和同名冲突，错误原地显示。
- **预览、编辑与引用**：代码和文本文件使用等宽字体和 `tabular-nums` 行号栏（最小宽 `40 px`）。`.md` 文件默认渲染为排版视图（含 `# / ## / ###`、无序圆点列表 `list-style: disc`、代码块和段落），支持一键切回 `源码`。点 `编辑` 进入无边框等宽编辑态，未保存时面包屑旁显示黄色 `6 px` 圆点，`Ctrl+S` 保存并标记 `M`（新建项保持 `A`）。点 `复制路径` 复制完整路径并显示 `1.4 s` 对勾反馈。点 `引用` 向当前会话草稿追加 `@<相对路径> ` 并显示 `1.4 s` 的 `已插入` 反馈。
- **删除与撤销**：悬浮或聚焦行时显示 `20 × 20 px` 删除钮。点击后立即移除并在卡片底部弹出撤销条（保持 `6 s`），点 `撤销` 原位恢复，禁止使用 `alert` 或 `confirm`。

### 全局弹窗与快捷键矩阵

`Ctrl+K` 打开居中命令面板（最大宽 `520 px`），支持关键词过滤联系人、工程 Bot、工作树和布局动作（打开/收起卡片入口、直达文件卡、收起/展开左栏、新建工程 Bot）。`新建 Bot` 弹窗最大宽 `400 px`，包含必填名称和可选工作目录，创建后同步初始化空白独立文件区并切入该 Bot。

| 按键或操作 | 行为 |
| --- | --- |
| `Ctrl+K` / `Cmd+K` | 打开或关闭命令面板 |
| `Ctrl+\` / `Cmd+\` | 在展开态与隐藏态之间切换左栏 |
| `Enter` / `Shift+Enter`（聊天输入） | 非 IME 组合态下发送 / 换行 |
| `Ctrl+S` / `Cmd+S`（文件编辑） | 保存当前文件修改 |
| 分隔线 `ArrowLeft` / `ArrowRight` | 调整栏宽，步长 `16 px`（按住 `Shift` 为 `64 px`） |
| 分隔线 `Home` / `End` / 双击 | 最小宽 / 最大宽 / 复原到默认宽 |
| `Esc`（4 层消费顺序） | 1. 取消内联新建、清空筛选或退出文件编辑 2. 关闭浮层、下拉菜单、命令面板或新建弹窗 3. 从具体卡片退回卡片入口 4. 收起右卡片槽 |

## MyGo 原生复刻对照与验收清单

| Web 概念 | MyGo 原生实现要点 |
| --- | --- |
| 5 列网格 + 双栏弹簧 | 自定义布局容器保存 `springRef` 数值，在动画回调里用同一套 `dt` 公式更新三栏矩形。两栏静止时停止定时器 |
| `railProgress` / `rightProgress` | 绘制前直接映射透明度、位移和缩放。右栏子视图以固定宽度 `sizes.right` 排版，仅平移并裁切 |
| `container-type: inline-size` | 文件卡和身份胶囊按父容器实际分配宽度判定 `480 px` 和 `600 px` 断点，不读取窗口总宽 |
| `superellipse(1.25)` | 平台支持连续曲率时使用对应参数，否则回退至本契约列出的标准圆角数值 |
| `cubic-bezier(0.22, 1, 0.36, 1)` | 使用三次贝塞尔求值器驱动 `slotTrack`、文件 `track`、手风琴高度和入场动画 |
| 图标与头像 | 直接读取仓库同源 [kubai-line-icons.json](../apps/desktop/assets/kubai-line-icons.json) 和 [mio-avatar.jpg](../apps/desktop/assets/mio-avatar.jpg) |
| 无障碍与减弱动效 | 隐藏或离屏面板屏蔽焦点与点击（等效 `inert`），检测系统减弱动效时跳过弹簧和补间 |

复刻完成后按以下条目逐项核对：

1. 启动即纯暗色，页面和命令面板中无任何亮色切换入口。
2. 静态卡片与分割线零阴影，仅浮层带柔影。
3. 左栏默认 `224 px`，可拖范围 `188..256 px`，双击复原 `224 px`，状态角标右侧留白不少于 `6 px`。
4. 左栏展开态拖过 `128 px` 磁吸为 `60 px` 图标轨，拉过 `150 px` 弹回展开态，图标中轴偏移为 `0.0 px`。
5. 右栏默认宽为 `clamp(round(viewport * 0.38), 420, 620)`，可拖至 `viewport - gap * 3 - 320`，主聊卡任何时候不低于 `320 px`。
6. 右栏挤占主聊卡时左栏自动临时隐藏，点击左上 `[展开左栏]` 会关闭右栏并恢复左栏。
7. 右栏打开默认进入「卡片入口」，点击卡片按 `240 ms` 水平滑入并显示 `[←]` 返回入口。
8. 悬浮胶囊右半工作树切换器仅在当前 Bot 有工作树时显示，不混入跨 Bot 或全局项。
9. 文件卡在 `Mio` 与各 Bot 间完全隔离，切走再切回保留各自选中文件和展开目录。
10. 文件卡宽 `< 600 px` 单栏滑动切换，`>= 600 px` 双栏并行，文件夹展开/收起按 `190 ms` 平滑伸缩。
11. 文件筛选、内联新建、编辑保存、复制路径、`引用` 写入草稿和 6 秒撤销删除全部可用且无 `alert / confirm`。
12. `Esc` 严格按 4 层优先级消费，内联操作和浮层不会误关右栏。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

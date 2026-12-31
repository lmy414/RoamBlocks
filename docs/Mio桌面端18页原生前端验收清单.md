# Mio Windows 18 页原生前端验收清单

本清单由 #56 建立，对照 v12 定稿 18 页逐页记录范围、入口、验收路径、对应 Issue 与 PR、页面说明、原生截图、本机模拟数据边界和验证状态。页面标题取自各页 HTML 的 `<title>`。本期只搭建 Windows Go + MyGo Native UI 前端，使用本地模拟数据，不接入真实会话、数据或服务。页面状态以本清单为准，未标记站长验收的页面都不算交付。

**状态基线**：任务表、逐页表和阶段记录按最终界面提交 `ac30833`（2026-12-31 13:22 UTC+8）核对。该提交包含 18 页合入提交 `0c7ab6d`、全部公共模块、文档同步和跨页修复 PR #114、#119、#117、#99、#120、#123 和 #125，已核实 18 个页面实现、18 份应用模块说明与全部修复均已合入。主助手在隔离 Windows 原生窗口或独立候选、快照上的实测单独记录，不代表站长验收。站长尚未试用，未有页面标记站长验收。

## 本期范围与授权边界

- 站长正式授权本期搭建 Windows Go + MyGo Native UI 前端，按 18 页定稿逐页实现，允许并要求使用本地模拟数据，页面可交互。
- 不接入真实 Pi 会话、协调服务、GitHub、模型、终端主机、文件系统或外部渠道。不修改正式 Pi 窗口和原会话，不安装、不热更新正式环境。
- 不做 WebView，不用静态截图冒充原生界面。公开截图只用合成或脱敏数据。
- 本期授权只覆盖 Windows 桌面端 18 页原生前端与本地模拟数据，不扩大为其他项目或平台的长期授权。真实接入、远程部署和其他平台由站长另行决定。不安排 Android、macOS 或 iOS 适配，第 18 页只在 Windows 窗口核对。
- 18 页和公共模块已合入主线，仍只使用本地模拟数据，未有页面标记站长验收。v12 定稿供原生实现只读对照，不要求先提交入库，不修改设计稿等他人文件。

## 最短启动与探索路径

1. 按 [apps/desktop/README.md](../apps/desktop/README.md) 的「编译」和「启动」构建或运行客户端，首次默认进入 01 页、窗口 1440×900。普通启动可恢复上次窗口尺寸，显式传 `-width` 或 `-height` 时按指定尺寸打开。
2. 任意页按 `Ctrl+K` 打开命令面板（08 页本身），输入 `01` 至 `18` 的页码或别名后回车跳页。输入 `08` 会清空查询并留在命令面板。`Esc` 取消并回到进入前的页面。
3. 按 `Ctrl+\` 收起或展开 240px 侧栏，文本输入框聚焦时不触发。手动折叠状态保存在 `%AppData%\Mio\desktop-prefs.json`。
4. 窗口宽度不超过 768px 时切换为底部五栏导航和 84vw、上限 360px 的抽屉。缩到 390px 宽，或用 `-page 18 -width 390 -height 796` 打开 18 页，可核对窄窗对话、抽屉和任务详情三态。抽屉顶部仅在 01/02/05/09/10/17 提供「本页工具」，在 06/11 提供「本页详情」。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不提供该入口。

## 18 页共用的窗口与交互

- 最左侧 52px 工作台栏：折叠按钮、对话、看板、定时、记忆、版本更新、设置和站长，悬停或聚焦显示 Tooltip。
- 240px 会话或设置侧栏：`Ctrl+\` 或栏顶折叠按钮收起和展开，折叠状态重启或刷新后保留。侧栏收展动效按 v12 定稿，收起 220ms 立即淡出，展开延迟 260ms 后 240ms 淡入，减弱动效下 150ms ease 且宽度直接跳变，见[侧栏动效](../apps/desktop/docs/侧栏动效.md)。
- 右侧工具卡片：看板、历史、浏览器、终端和文件五个页签，打开后主区小于 560px 时自动收起 240px 侧栏，关闭面板后恢复。会话标签与右侧工具页签由 #62 提供。
- 主题：01 为浅色，02 至 18 为深色。页面统一使用 Mio 头像和 Kubai Line 图标，正文不小于 12px，数字使用等宽数字。
- 窄窗口：≤768px 时切换底部五栏导航，侧栏改为 84vw、上限 360px 的抽屉，支持遮罩和 Esc 关闭并还焦。#114（#94）在抽屉顶部为 01/02/05/09/10/17 补「本页工具」，为 06/11 补「本页详情」。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不提供入口。见[窄窗口工具](../apps/desktop/docs/窄窗口工具.md)。
- 键盘：`Ctrl+K` 打开命令面板，Esc 关闭浮层和菜单，方向键选择，Enter 打开。定稿中的 ⌘ 在 Windows 按 Ctrl 核对。
- 公共模块已全部合入主线：#57 原生窗口与路由、#58 组件、#59 图标头像、#60 演示数据、#61 外壳、#62 会话标签与右侧工具切换、#63 输入器和 #64 CI。未注册页面显示占位页，第 18 页自绘整窗，不套外壳。

## 任务状态与分工

统筹按具体需求点派发 #56 至 #82，首批基础工作是 #56 至 #60。下表按最终界面提交 `ac30833` 核对。所有页面均已合入主线，均未站长验收。

状态分为已合并和站长验收。已合并表示 PR 合入主线，站长验收表示站长确认可用。合入和技术检查都不等于验收。公共模块、18 页和全部跨页修复均已合入，全部未站长验收。

### 公共任务（#56 至 #64）

| Issue | 范围 | 状态 | 验收要点 |
| --- | --- | --- | --- |
| #56 | 18 页验收清单与必要文档同步 | 已合并（[PR #83](https://github.com/lmy414/RoamBlocks/pull/83)） | 核对 18 个 HTML 的真实标题、入口、对应 Issue、页面说明和模拟数据边界。纯文档，无截图 |
| #57 | Windows 原生窗口与页面注册入口 | 已合并（[PR #84](https://github.com/lmy414/RoamBlocks/pull/84)，未验收） | 从同仓 MyGo 启动 Windows 客户端，提供路由注册、页面切换和隔离验证入口，无外部服务依赖 |
| #58 | 原生界面主题与排版组件 | 已合并（[PR #86](https://github.com/lmy414/RoamBlocks/pull/86)，未验收） | 深浅色、文字、间距和常用原生控件，对照定稿核对主次、尺寸和状态 |
| #59 | 复用 Kubai Line 图标和 Mio 头像 | 已合并（[PR #89](https://github.com/lmy414/RoamBlocks/pull/89)，未验收） | 按名称和尺寸呈现图标与头像，保留许可，核对深浅主题和缩放 |
| #60 | 统一前端演示数据和本地状态 | 已合并（[PR #88](https://github.com/lmy414/RoamBlocks/pull/88)，未验收） | 合成数据连通联系人、会话、工作项和审批状态，核对页面一致性，无真实数据读写 |
| #61 | 自适应双卡片布局与工作台导航 | 已合并（[PR #92](https://github.com/lmy414/RoamBlocks/pull/92)，未验收） | 52px 工作台栏、可折叠会话和设置侧栏、主区与右栏联动，核对折叠、快捷键、窄窗口和还原 |
| #62 | 会话标签和右侧工具切换 | 已合并（[PR #100](https://github.com/lmy414/RoamBlocks/pull/100)，未验收） | 还原会话标签与看板、历史、浏览器、终端、文件工具标签，支持切换、关闭、重新打开、切换页面和状态联动 |
| #63 | 原生聊天输入和本地模拟回复 | 已合并（[PR #87](https://github.com/lmy414/RoamBlocks/pull/87)，未验收） | 共用输入器、输入法、草稿保留、发送、停止模拟回复、模型菜单和附件交互，只用本地状态 |
| #64 | 为 Windows 应用增加编译与测试检查 | 已合并（[PR #85](https://github.com/lmy414/RoamBlocks/pull/85)，未验收） | 在现有 Windows 环境检测桌面模块，验证同仓 MyGo 来源，构建和测试客户端，保留其他检查 |

公共代码为 Go 模块 `apps/desktop`，主包 `main`，页面代码平铺为 `apps/desktop/pageNN*.go`，页面说明统一为 `apps/desktop/docs/NN.md`（例如 `07.md`），公共模块说明整合在 [apps/desktop/README.md](../apps/desktop/README.md)。不建空的独立页面目录和短名表。模块使用 Go 1.27.3，`replace github.com/egoist/mygo => ../../vendor/mygo`，构建时设 `GOWORK=off` 和 `CGO_ENABLED=0`。每个需求点单独开 Issue、分支和 PR，先完成模块自测，依赖落地后再集成，不把其他单的改动带入自己的分支。

### 页面任务（#65 至 #82）

#65 至 #82 各对应一页，见逐页清单的「对应 Issue 与 PR」列。截至最终界面提交 `ac30833`，18 页均已合入主线，前置公共模块为 #56 至 #64。页面实现、测试、应用模块说明和原生截图见对应 PR、[apps/desktop/docs/](../apps/desktop/docs/) 与 `docs/images/desktop/`。页面状态和验收结论由统筹安排的清单维护人更新，未标记站长验收的页面都不算交付。

### 跨页修复与回归

| Issue | 范围 | 状态 | 说明 |
| --- | --- | --- | --- |
| #94 | 窄窗口抽屉提供当前页工具与详情入口 | 已合并（[PR #114](https://github.com/lmy414/RoamBlocks/pull/114)，未验收） | 01/02/05/09/10/17 显示「本页工具」，06/11 显示「本页详情」。说明见[窄窗口工具](../apps/desktop/docs/窄窗口工具.md)，截图见 [docs/images/desktop/issue-94.png](images/desktop/issue-94.png) |
| #116 | 第 17 页历史搜索跟随共享筛选 | 已合并（[PR #119](https://github.com/lmy414/RoamBlocks/pull/119)，未验收） | 02 页和 17 页共享历史查询与筛选，清空后恢复 128 条，说明见 [17.md](../apps/desktop/docs/17.md)，截图见 [docs/images/desktop/issue-116.png](images/desktop/issue-116.png) |
| #111 | 侧栏收展与减弱动效时序 | 已合并（[PR #117](https://github.com/lmy414/RoamBlocks/pull/117)，未验收） | 按 v12 定稿调整侧栏淡出、淡入延迟和减弱动效，说明见[侧栏动效](../apps/desktop/docs/侧栏动效.md)，截图见 [docs/images/desktop/issue-111.png](images/desktop/issue-111.png) |
| #115 | 18 页同窗跨页回归 | 已合并（[PR #120](https://github.com/lmy414/RoamBlocks/pull/120)，未验收） | `TestJourney18PagesSameWindow` 在同一 App 中走完 18 页、窄窗、缩放、草稿、审批和任务联动，说明见[跨页回归](../apps/desktop/docs/跨页回归.md) |
| #118 | 全宽工具焦点与辅助功能隔离 | 已合并（[PR #123](https://github.com/lmy414/RoamBlocks/pull/123)，未验收） | 390×796 第 09 页全宽终端和 05 全宽预览隔离底层聊天输入和按钮，在真实 Windows 窗口核对。截图见 [docs/images/desktop/issue-118.png](images/desktop/issue-118.png) |
| #122 | 第 08 页最小窗口高度下更新提示遮挡底部命令 | 已合并（[PR #125](https://github.com/lmy414/RoamBlocks/pull/125)，未验收） | 390×480 与 960×600 下为更新提示预留结果区底部空间，390×796 与 1440×900 默认面板几何不变且默认图与修复前逐字节一致。说明见 [08.md](../apps/desktop/docs/08.md)，截图见 [docs/images/desktop/issue-122.png](images/desktop/issue-122.png) |


## 18 页逐页清单

页面标题和入口按 `design/mio-ui/` 的 v12 HTML 核对。下表按最终界面提交 `ac30833` 实查各页 PR 和主线记录，列出各页对应 Issue、PR、状态、应用模块说明和原生截图。应用模块说明列为 `apps/desktop/docs/NN.md`，截图路径为仓库相对路径，链接指向 `docs/` 下的相对位置。

| 页 | 对应 Issue 与 PR | 定稿标题 | 入口与验收路径 | 范围与模拟数据边界 | 应用模块说明 | 原生截图 | 状态 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [01](../design/mio-ui/screens/01-bunny-main-light/01-Bunny-Main-Light.html) | [#71](https://github.com/lmy414/RoamBlocks/issues/71) / [PR #102](https://github.com/lmy414/RoamBlocks/pull/102) | Mio · 工具调用与无框看板 | 左侧栏「对话」→「Mio」，右侧卡片停在「看板」的 #12 任务。核对浅色主题、工具调用输出、展开剩余行、上下文压缩提示、输入区与任务卡，可点执行会话跳转和本地补充备注 | 浅色对话、工具输出展开、执行会话跳转、运行状态与右侧任务看板摘要。支持本地补充备注和发送消息，全部为合成数据 | [01](../apps/desktop/docs/01.md) | [docs/images/desktop/issue-71.png](images/desktop/issue-71.png) | 已合并（未验收） |
| [02](../design/mio-ui/screens/02-bot-direct-chat/02-Bot-Direct-Chat.html) | [#72](https://github.com/lmy414/RoamBlocks/issues/72) / [PR #112](https://github.com/lmy414/RoamBlocks/pull/112) | 统筹工具流 · 分页会话历史 | 左侧栏「对话」→ 项目 Bots「RoamBlocks 工程 Bot」→「统筹」，右侧卡片「历史」。核对工具流、停止生成、搜索筛选、范围切换、底部分页、选择会话和归档撤回提示 | 统筹会话、文件变更、工具结果和历史栏。支持历史查询、范围切换、分页、选择、归档撤销和停止模拟执行，全部为合成数据 | [02](../apps/desktop/docs/02.md) | [docs/images/desktop/issue-72.png](images/desktop/issue-72.png) | 已合并（未验收） |
| [03](../design/mio-ui/screens/03-bunny-approval-blocked/03-Bunny-Approval-Blocked.html) | [#73](https://github.com/lmy414/RoamBlocks/issues/73) / [PR #101](https://github.com/lmy414/RoamBlocks/pull/101) | 专注对话 · 独立审查与热更新确认 | 左侧栏「对话」→ 独立审查会话「独立审查 · #14」。核对审查内容、工具结果和热更新确认卡，点「拒绝」或「批准并热更新」同步待批列表，并可补充审查意见 | 审查内容、工具结果和热更新确认卡。支持本地批准、拒绝、同步待批列表和补充审查意见，不执行任何命令，只改演示状态 | [03](../apps/desktop/docs/03.md) | [docs/images/desktop/issue-73.png](images/desktop/issue-73.png) | 已合并（未验收） |
| [04](../design/mio-ui/screens/04-bunny-main-dark/04-Bunny-Main-Dark.html) | [#66](https://github.com/lmy414/RoamBlocks/issues/66) / [PR #109](https://github.com/lmy414/RoamBlocks/pull/109) | 全局看板 · 跨 Bot 任务与进度 | 左侧栏「看板」→ 全局看板。核对 21 项任务、全部 / 进行中 / 待审查 / 已完成筛选、固定底部分页、新建任务和打开 #12 详情后返回看板的状态 | 按状态分组展示 21 项本地任务，支持筛选、新建、打开详情和固定底部分页，核对回到看板时的状态。任务全部为合成数据 | [04](../apps/desktop/docs/04.md) | [docs/images/desktop/issue-66.png](images/desktop/issue-66.png) | 已合并（未验收） |
| [05](../design/mio-ui/screens/05-server-terminal/05-Server-Terminal.html) | [#74](https://github.com/lmy414/RoamBlocks/issues/74) / [PR #113](https://github.com/lmy414/RoamBlocks/pull/113) | RoamBlocks 工程 Bot · 内置浏览器与终端入口 | 左侧栏「对话」→ 工程 Bot → 右侧卡片「浏览器」。核对地址栏、桌面 / 手机视口、导航、截屏发给对话、全宽打开和「切至安全终端」 | 工程 Bot 对话和右侧本地模拟预览。支持视口切换、导航、截图反馈、展开和终端切换，不加载网页或联网，不嵌入 WebView | [05](../apps/desktop/docs/05.md) | [docs/images/desktop/issue-74.png](images/desktop/issue-74.png) | 已合并（未验收） |
| [06](../design/mio-ui/screens/06-memory-schedule/06-Memory-Schedule.html) | [#79](https://github.com/lmy414/RoamBlocks/issues/79) / [PR #90](https://github.com/lmy414/RoamBlocks/pull/90) | 定时与记忆 · 计划任务与长期记忆 | 左侧栏「定时」→ 定时计划，右侧卡片「长期记忆」。核对 3 项计划、Cron 摘要、执行历史、新建、暂停与撤销、搜索和展开更多 | 计划列表、执行历史和右侧记忆。支持新建、暂停、撤销、搜索和展开更多，只维护示例状态，不启动定时器执行任务 | [06](../apps/desktop/docs/06.md) | [docs/images/desktop/issue-79.png](images/desktop/issue-79.png) | 已合并（未验收） |
| [07](../design/mio-ui/screens/07-settings-budget/07-Settings-Budget.html) | [#65](https://github.com/lmy414/RoamBlocks/issues/65) / [PR #93](https://github.com/lmy414/RoamBlocks/pull/93) | 设置中心 · 角色与推理 | 左侧栏「设置」→ 模型与额度 →「角色与推理」。核对作用域切换、四个角色的模型与推理、降级开关和恢复默认弹窗 | 角色列表、作用域、模型和推理切换、预算内降级开关与就地重置确认。只改演示状态，不写入真实模型配置 | [07](../apps/desktop/docs/07.md) | [docs/images/desktop/issue-65.png](images/desktop/issue-65.png) | 已合并（未验收） |
| [08](../design/mio-ui/screens/08-system-overlays/08-System-Overlays.html) | [#78](https://github.com/lmy414/RoamBlocks/issues/78) / [PR #108](https://github.com/lmy414/RoamBlocks/pull/108) | 命令面板与系统入口 · ⌘K 与更新提示 | 任意页点顶栏搜索或按 Ctrl+K 打开命令面板。核对过滤搜索、键盘选中、执行、取消、Esc 关闭、焦点恢复和更新提示的「稍后 / 查看更新」 | 对话上叠加命令搜索和更新提示。支持键盘选中、过滤、执行、取消、焦点恢复、稍后提醒和查看更新，条目与版本提示均为演示数据 | [08](../apps/desktop/docs/08.md) | [docs/images/desktop/issue-78.png](images/desktop/issue-78.png) | 已合并（未验收） |
| [09](../design/mio-ui/screens/09-secure-terminal/09-Secure-Terminal.html) | [#75](https://github.com/lmy414/RoamBlocks/issues/75) / [PR #110](https://github.com/lmy414/RoamBlocks/pull/110) | 独立安全终端 · 密码直连 PTY | 左侧栏「对话」→ 工程 Bot → 右侧卡片「终端」。核对标签、终端固定演示内容、密码掩码、新建终端、清屏、窗口展开、「切至内置浏览器」和模拟输入状态 | 工程 Bot 对话及右侧终端面板。支持标签、窗口展开、浏览器切换和模拟输入状态，使用固定演示内容，不打开真实终端，不接收真实凭据 | [09](../apps/desktop/docs/09.md) | [docs/images/desktop/issue-75.png](images/desktop/issue-75.png) | 已合并（未验收） |
| [10](../design/mio-ui/screens/10-workspace-files-diff/10-Workspace-Files-Diff.html) | [#76](https://github.com/lmy414/RoamBlocks/issues/76) / [PR #103](https://github.com/lmy414/RoamBlocks/pull/103) | 项目文件与代码差异 · Worktree 目录与 Diff | 左侧栏「对话」→「开发 · 侧栏重构」→ 右侧卡片「文件」。核对文件范围、文件与变更列表、代码差异、展开剩余行、关联任务和独立工作树标识 | 开发会话与文件面板。支持切换文件范围、选择文件、展开差异和打开关联任务，数据完全来自演示模型 | [10](../apps/desktop/docs/10.md) | [docs/images/desktop/issue-76.png](images/desktop/issue-76.png) | 已合并（未验收） |
| [11](../design/mio-ui/screens/11-task-detail-timeline/11-Task-Detail-Timeline.html) | [#67](https://github.com/lmy414/RoamBlocks/issues/67) / [PR #107](https://github.com/lmy414/RoamBlocks/pull/107) | 任务详情与回溯 · 验收标准与多轮记录 | 左侧栏「看板」→ 任务 #12「侧栏与看板去杂乱」。核对第 2 轮状态、验收标准、多轮记录、交付检查、文件列表，勾选验收意见、退回修改或验收结案 | 从看板进入任务，核对责任人、工作树、检查和文件。支持勾选、展开历史、填写意见、退回或结案，变更同步回看板，不结真实任务 | [11](../apps/desktop/docs/11.md) | [docs/images/desktop/issue-67.png](images/desktop/issue-67.png) | 已合并（未验收） |
| [12](../design/mio-ui/screens/12-bot-create-edit/12-Bot-Create-Edit.html) | [#81](https://github.com/lmy414/RoamBlocks/issues/81) / [PR #104](https://github.com/lmy414/RoamBlocks/pull/104) | Bot 右键菜单与设置 · 身份、目录与改码授权 | 左侧栏项目 Bots 右键「RoamBlocks 工程 Bot」→ Bot 右键菜单 →「Bot 设置」。核对菜单项、头像选择、名称、示例项目目录、改码授权、独立审查开关、模型、保存和取消 | 从项目 Bot 右键进入设置。支持头像、名称、示例项目路径、权限和模型的本地编辑与取消，验证保存后侧栏和标签同步，不写真实目录或权限 | [12](../apps/desktop/docs/12.md) | [docs/images/desktop/issue-81.png](images/desktop/issue-81.png) | 已合并（未验收） |
| [13](../design/mio-ui/screens/13-memory-center/13-Memory-Center.html) | [#80](https://github.com/lmy414/RoamBlocks/issues/80) / [PR #97](https://github.com/lmy414/RoamBlocks/pull/97) | 独立记忆中心 · 偏好、事项与候选确认 | 左侧栏「记忆」→ 候选待确认和已生效记忆，右侧卡片「记忆详情」。核对分类筛选、确认或忽略与撤回、分页、归并、版本历史、编辑、恢复与遗忘 | 支持分类、确认或忽略候选、撤销、分页、归并、选中详情、编辑、恢复与遗忘，与定时页共享模拟状态，不改真实记忆 | [13](../apps/desktop/docs/13.md) | [docs/images/desktop/issue-80.png](images/desktop/issue-80.png) | 已合并（未验收） |
| [14](../design/mio-ui/screens/14-updates-approvals/14-Updates-Approvals.html) | [#68](https://github.com/lmy414/RoamBlocks/issues/68) / [PR #106](https://github.com/lmy414/RoamBlocks/pull/106) | 更新回退与审批队列 · 版本控制与待批事项 | 左侧栏「版本更新」→ 核对 v0.3.17 摘要、当前版本和快照，打开「回退到此版本」确认框，查看待批事项的「拒绝 / 批准 / 查看详情」并核对同步 | 版本摘要、快照和待批列表，验证就地回退确认和审批联动。版本变化只存在演示状态，不执行安装、回退或热更新 | [14](../apps/desktop/docs/14.md) | [docs/images/desktop/issue-68.png](images/desktop/issue-68.png) | 已合并（未验收） |
| [15](../design/mio-ui/screens/15-settings-providers-budget/15-Settings-Providers-Budget.html) | [#69](https://github.com/lmy414/RoamBlocks/issues/69) / [PR #96](https://github.com/lmy414/RoamBlocks/pull/96) | 设置中心 · 模型供应商与用量预算 | 左侧栏「设置」→ 模型与额度 →「模型供应商」。核对供应商列表、添加 / 配置 / 取消 / 校验、本月用量 42%、80% 提醒和超额暂停开关 | 供应商列表、月度用量和预算提醒开关。添加、配置、取消与校验都在本地模拟，不保存真实凭据，不连接外部服务 | [15](../apps/desktop/docs/15.md) | [docs/images/desktop/issue-69.png](images/desktop/issue-69.png) | 已合并（未验收） |
| [16](../design/mio-ui/screens/16-settings-nodes-channels/16-Settings-Nodes-Channels.html) | [#70](https://github.com/lmy414/RoamBlocks/issues/70) / [PR #95](https://github.com/lmy414/RoamBlocks/pull/95) | 设置中心 · 运行节点、终端与外部渠道 | 左侧栏「设置」→ 通用 →「服务器与登录」。核对本机节点、云端常驻节点、PTY 主机、GitHub、项目网站反馈和桌面通知，触发添加、编辑、诊断、测试和开关 | 节点、终端主机与监听渠道配置。添加、编辑、诊断、测试和开关只更新本地示例状态，不连接服务或启用真实监听 | [16](../apps/desktop/docs/16.md) | [docs/images/desktop/issue-70.png](images/desktop/issue-70.png) | 已合并（未验收） |
| [17](../design/mio-ui/screens/17-empty-error-recovery/17-Empty-Error-Recovery.html) | [#77](https://github.com/lmy414/RoamBlocks/issues/77) / [PR #98](https://github.com/lmy414/RoamBlocks/pull/98) | 边界与异常恢复 · 离线重连、报错与空状态 | 左侧栏「对话」→ 离线横幅、中断的工具输出、步骤重试和离线草稿，右侧卡片「历史」搜索 deploy-prod 的无匹配态和空工作区引导 | 离线提示、中断的工具输出和历史空结果。支持清除筛选、保留草稿、模拟重连与单步重试，防止重复发送，不连接本机服务 | [17](../apps/desktop/docs/17.md) | [docs/images/desktop/issue-77.png](images/desktop/issue-77.png) | 已合并（未验收） |
| [18](../design/mio-ui/screens/18-mobile-responsive-kit/18-Mobile-Responsive-Kit.html) | [#82](https://github.com/lmy414/RoamBlocks/issues/82) / [PR #105](https://github.com/lmy414/RoamBlocks/pull/105) | 移动端 390px 套页 · 对话、抽屉与折叠看板 | Windows 宽窗口允许把对话、会话抽屉、任务详情三态并列对照核对。窗口缩窄到 ≤768px 时，按设计基准 390×796 逐态核对对话、84vw 且上限 360px 的侧栏抽屉和任务详情，以及折叠、键盘关闭、模拟审批和返回 | 在 Windows 客户端还原 390 像素对话、会话抽屉和任务详情三态，支持切换、折叠、键盘关闭、模拟审批和返回，宽屏允许三态并列对照，窄窗按 ≤768px 核对布局。不安排其他平台适配 | [18](../apps/desktop/docs/18.md) | [docs/images/desktop/issue-82.png](images/desktop/issue-82.png) 和 [docs/images/desktop/issue-82-narrow.png](images/desktop/issue-82-narrow.png) | 已合并（未验收） |


## 阶段验证与隔离联测

- 主线验证以各页与公共模块 PR 的页面测试、模块测试、Windows GUI 构建和 CI `desktop` 任务为准。18 页随各自 PR 合入时均附脱敏原生截图，应用模块说明见 `apps/desktop/docs/NN.md`。技术检查通过不代表页面已完成验收。
- 2026-12-31 主助手在真实 Windows 隔离原生窗口完成以下实测。部分来自独立候选或快照，部分来自主线（含最终 `ac30833`）的独立 Windows 进程和模拟数据。这些是实测记录，不是站长验收，不改变上表的合并状态：
  - 04 页筛选「进行中」进入 11 页，把 #12 验收标准由 3/4 勾到 4/4 并结案。返回 04 页后仍保持同一筛选，「进行中」计数由 3 减至 2。
  - 03 页拒绝模拟热更新后，14 页状态一致。
  - 经命令面板打开 18 页并批准模拟热更新后，03、14 页状态一致，版本未变。14 页选择回退并取消后状态一致。
  - 06 页暂停、撤回和取消新建成功。07 页在 RoamBlocks 作用域重置成功。
  - 17 页离线发消息保留草稿，重连后手动发送，05、09 页显示同一模拟回复。
  - 390×796 下 18 页可切换详情、抽屉和对话，并完成模拟批准。
  - 05 页窄窗从抽屉进入本页工具，切到手机视口，发送模拟截屏，转到 09 页后保留消息。
  - 02 页搜索无结果后，17 页保持同一查询。清空后 02 页恢复 128 条历史。
  - 15 页关闭 80% 用量提醒，添加供应商留空提交显示必填错误。取消后到 16 页，本机诊断显示本地模拟，返回 15 页时提醒仍关闭。
  - 13 页纳入候选使计数由 18 变为 19，切到 06 页再回 13 页仍为 19，撤回后恢复 18。
  - 主线 `3c23de1` 导出 1440×900、390×796、390×480 三种窗口尺寸各 18 张不同的原生离屏截图，最小高度下发现 #122。
  - 第 08 页 `#122` 修复在独立 390×480 真实窗口验证：点击「稍后」、搜索 14 并进入更新页。原生默认图 390×796 与 1440×900 均与修复前逐字节一致。
  - 候选 #118 在真实窗口核对：第 09 页打开全宽终端后辅助功能树不含底层输入框和发送按钮，经新建终端、转内置浏览器、窄窗抽屉本页工具·浏览器、全宽、手机视口和退出全宽后返回原工具并保留视口，收起后回到聊天。
  - 12 页在主线 `3c23de1` 真实窗口测试编辑名称、取消恢复、再次编辑并保存后，侧栏、标签和页标题同步。右键菜单需要前台指针，未在真实窗口验证，使用 Tester 截图复核通过。
  - 10 页实测从 sidebar.css 切到 pager.tsx，展开剩余 27 行后按钮变为「收起完整文件」。
- 跨页修复与回归：#114（#94）覆盖 390 至 768px 抽屉工具入口与 sheet，#119（#116）覆盖第 17 页历史搜索跟随共享筛选，#117（#111）覆盖侧栏收展与减弱动效时序，#120（#115）在同一 App 中走完 18 页、窄窗、缩放、草稿、审批和任务联动，见[跨页回归](../apps/desktop/docs/跨页回归.md)。#123（#118）覆盖 05/09 全宽浮层焦点与辅助功能隔离，#125（#122）覆盖第 08 页短窗更新提示与结果区间距。
- 主助手从干净验收工作树复核最终提交 `ac30833`：启用全部 8 个截图输出变量后运行 `go test -count=1 -v -cover ./...`，262 个顶层测试通过、0 跳过、覆盖率 92.9%，`go vet ./...`、`go mod verify`、`gofmt` 和 `node scripts/guard.mjs all` 通过。Windows amd64、`CGO_ENABLED=0` 的单一程序导出 1440×900、390×796、960×600 和 390×480 各 18 张不同非空页面实图。该结果为该快照的最终交付证据，仍不代表站长验收。
- 真系统中文输入、读屏、多显示器、GPU 和系统缩放未专项验证。`Tester` 的输入法与缩放模拟不能写成真实设备验证。
- 尚无页面标记站长验收。站长尚未试用。真实会话、服务、模型、终端、文件和外部渠道接入未开始。

## 页面说明与公共模块文档

每个页面的应用模块说明统一写在 `apps/desktop/docs/NN.md`，18 页均已补齐，见逐页清单的「应用模块说明」列。公共说明另有[侧栏动效](../apps/desktop/docs/侧栏动效.md)（#111）、[窄窗口工具](../apps/desktop/docs/窄窗口工具.md)（#94）和[跨页回归](../apps/desktop/docs/跨页回归.md)（#115）。公共模块说明整合在 [apps/desktop/README.md](../apps/desktop/README.md)，记录编译、启动、最短探索路径、页面切换、模拟数据边界、折叠偏好隔离、截图、自测和公共模块位置。不另建多份零散公共说明。

## 本机模拟数据边界

- 只使用合成联系人、会话、任务、审批、记忆、用量和文件差异。页面里的名称、路径、数字和状态不得来自正式数据、日志或真实会话。
- 不读写 `.local/`、Pi Roam 数据、协调服务数据库、GitHub、模型接口、SSH、PTY、文件系统工作树或正式插件。除侧栏手动折叠偏好外，页面操作只修改前端演示状态，重启后按演示默认值恢复。
- 外壳只把用户手动折叠 240px 侧栏的状态保存在 `%AppData%\Mio\desktop-prefs.json`，路径来自 `os.UserConfigDir()`，不写入 Pi Roam 目录。测试二进制和 `-capture` 运行只保留内存状态，`MIO_DESKTOP_PREFS` 可显式指定隔离文件。做法见 [apps/desktop/README.md](../apps/desktop/README.md)。
- 页面之间共用的演示对象使用同一组标识，例如 #12 任务、#14 审查和 RoamBlocks 工程 Bot，由 #60 统一演示数据和本地状态。各页独立自测先完成，再与 #57 至 #64 集成。
- 界面全部原生绘制。浏览器和终端页只画模拟内容，不嵌入 WebView，不截取真实窗口或网页充作界面。
- 公开截图和 PR 附图只用隔离测试数据和虚构名字，存为 `docs/images/desktop/issue-编号.png`，裁掉无关窗口，PR 正文用分支 raw 链接引用。纯文档核对无需截图。
- 不安装、不热更新、不改正式 Pi 窗口和原会话，不向外部发送数据。

## 开发分工与交付纪律

- 统筹负责派发、审查和验证，执行者按具体需求点分工。每个需求点单独开 Issue、独立分支和 PR，经测试和门禁后由统筹合并，文档同步更新。
- 执行者只提交本单文件和指定分支，不审批、合并或安装，不创建额外代理，不对外发评论，不把其他单的改动带入自己的分支，不改其他工作树和正式环境，不接管他人的变更。
- 清单由统筹安排专人维护，执行者不并行修改本清单。页面状态和说明通过各自 PR 回报，由清单维护人统一更新对应行，避免多人同时改同一文件。
- 提交和 PR 按 #49 署名。提交用 `git -c user.name=Mio commit`，尾注取 `coordinator/attribution.ts` 的 `mioTrailer`，PR 正文用 `withMioBadge`，单独一行写 `Closes #编号`，并附实现依据、测试、未测项和回退方法。新增或修改的文档在底部放唯一 Mio 徽标。
- Go 改动按范围运行 `gofmt`、`go test` 和 `go build`。界面需求提供原生脱敏实际渲染截图，PR 正文引用分支 raw 链接。纯文档需求不要求截图。
- 未完成不得写成完成，技术检查通过不代表站长验收，只有站长确认后才标为站长验收。真实接入、远程部署和其他平台不在本期授权内，不得借本期委托扩大范围。

## 当前阶段

- 截至最终界面提交 `ac30833`（2026-12-31 13:22 UTC+8）：公共模块 #57 至 #64、18 页 #65 至 #82 均已合入主线，18 页合入提交为 `0c7ab6d`。跨页修复 #114（#94）、#119（#116）、#117（#111）、#120（#115）、#123（#118）和 #125（#122）均已合入，#99 文档同步已合入，#121 汇总完整清单、公共说明与体验记录。
- 站长尚未试用，全部页面未站长验收。
- 主助手在隔离 Windows 原生窗口和独立候选或快照上的实测见上节和[体验记录](体验记录.md)。这些实测不代表站长验收。
- 真实会话、协调服务、模型、文件、终端和渠道接入未开始，等站长另行决定。
- v12 定稿只读对照，不要求先提交入库，不接管设计稿等他人变更。
- 状态表以本清单为准，时间敏感，后续合并和验收由清单维护人更新。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

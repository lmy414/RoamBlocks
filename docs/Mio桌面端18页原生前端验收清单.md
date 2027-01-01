# Mio Windows 18 页原生前端验收清单

本清单由 #56 建立，保留第一阶段 Windows 原生 18 页的交付记录。页面标题取自设计稿，页面操作使用合成数据。正式应用的入口和验收见[第三阶段验收清单](Mio桌面端第三阶段验收清单.md)。

18 页首次全部合入时的提交是 `0c7ab6d`。最终界面快照 `ac30833` 另含跨页修复和文档同步。#121 汇总清单、公共说明和体验记录，随后由 [PR #124](https://github.com/lmy414/RoamBlocks/pull/124) 合入。18 页和公共模块均未通过站长验收。

## 本期范围与授权边界

第一阶段只验证 Windows Go + MyGo 原生界面的逐页交互，不接入真实会话、协调服务、模型、终端、项目文件或外部渠道。不用 WebView 或静态截图代替原生界面，不改正式 Pi 宿主。第二阶段在相同 Demo 之上扩展为连续交互，见[第二阶段验收清单](Mio桌面端第二阶段验收清单.md)。

## 最短启动与探索路径

从已隔离的 Demo 启动，入口见[原生客户端说明](../apps/desktop/README.md)。可用 `-page` 回归各页，例如 `-page 18 -width 390 -height 796` 检查窄窗三态。第一阶段的命令面板和窗口偏好属于该历史快照。不要用正式入口代替离线回归。

## 18 页共用的窗口与交互

- 最左侧 52px 工作台栏：折叠按钮、对话、看板、定时、记忆、版本更新、设置和站长，悬停或聚焦显示 Tooltip。
- 240px 会话或设置侧栏：`Ctrl+\` 或栏顶折叠按钮收起和展开，折叠状态重启或刷新后保留。侧栏收展动效按 v12 定稿，收起 220ms 立即淡出，展开延迟 260ms 后 240ms 淡入，减弱动效下 150ms ease 且宽度直接跳变，见[侧栏动效](../apps/desktop/docs/侧栏动效.md)。
- 右侧工具卡片：看板、历史、浏览器、终端和文件五个页签，打开后主区小于 560px 时自动收起 240px 侧栏，关闭面板后恢复。会话标签与右侧工具页签由 #62 提供。
- 主题：01 为浅色，02 至 18 为深色。页面统一使用 Mio 头像和 Kubai Line 图标，正文不小于 12px，数字使用等宽数字。
- 窄窗口：≤768px 时切换底部五栏导航，侧栏改为 84vw、上限 360px 的抽屉，支持遮罩和 Esc 关闭并还焦。#114（#94）在抽屉顶部为 01/02/05/09/10/17 补「本页工具」，为 06/11 补「本页详情」。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不提供入口。见[窄窗口工具](../apps/desktop/docs/窄窗口工具.md)。
- 键盘：`Ctrl+K` 打开命令面板，Esc 关闭浮层和菜单，方向键选择，Enter 打开。定稿中的 ⌘ 在 Windows 按 Ctrl 核对。
- 公共模块已全部合入主线：#57 原生窗口与路由、#58 组件、#59 图标头像、#60 演示数据、#61 外壳、#62 会话标签与右侧工具切换、#63 输入器和 #64 CI。未注册页面显示占位页，第 18 页自绘整窗，不套外壳。

## 任务状态与分工

第一批规划为 #56 至 #60，其余模块和页面按下表交付。已合并只表示通过对应 PR 进入主线。站长验收状态单独记录。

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

公共模块位于 `apps/desktop`。页面实现为 `pageNN*.go`，说明见下文各页链接。

### 页面任务（#65 至 #82）

#65 至 #82 各对应一页，见[18 页逐页清单](#18-页逐页清单)。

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

[第一阶段汇总实测](体验记录.md#2026-12-31--windows-18-页原生前端汇总与联测记录121)保留原生窗口操作、跨页状态联动及各候选的结果。第 12 页右键菜单只通过 Tester 核对，未在真实窗口点按。第 09 页全宽工具的焦点隔离经过真实窗口核对。

最终界面快照 `ac30833` 有 262 个顶层测试通过，零跳过，覆盖率 92.9%。在 4 种窗口尺寸下各导出 18 张非空原生实图。系统中文输入、读屏、多显示器、GPU 和系统缩放未专项验证。`Tester` 模拟不能替代真实设备操作。

## 页面说明与公共模块文档

每个页面的应用模块说明统一写在 `apps/desktop/docs/NN.md`，18 页均已补齐，见逐页清单的「应用模块说明」列。公共说明另有[侧栏动效](../apps/desktop/docs/侧栏动效.md)（#111）、[窄窗口工具](../apps/desktop/docs/窄窗口工具.md)（#94）和[跨页回归](../apps/desktop/docs/跨页回归.md)（#115）。公共模块说明整合在 [apps/desktop/README.md](../apps/desktop/README.md)，记录编译、启动、最短探索路径、页面切换、模拟数据边界、折叠偏好隔离、截图、自测和公共模块位置。不另建多份零散公共说明。

## 本机模拟数据边界

页面共用 #60 的合成联系人、会话、任务、审批和文件差异。第一阶段仅按外壳的折叠偏好做独立保存。浏览器和终端只绘制样例，不读取真实网页、文件或终端数据。各页原生截图记录当时的隔离验证画面。

## 开发分工与交付纪律

各页提交、PR 和截图留在上文。现行交付和署名规则见[工程规范](工程规范.md#一次改动怎么走)与[署名与徽标](../AGENTS.md#署名与徽标49)。

## 当前阶段

第一阶段的未验收状态保留。正式 Windows 应用已经进入试用，不能用这 18 页的记录代替其[验收清单](Mio桌面端第三阶段验收清单.md)。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

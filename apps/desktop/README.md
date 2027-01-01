# Mio Windows 原生客户端

Mio 是以 Go + MyGo 实现的 Windows 原生工作台。正式客户端连接本机 `services/mio`，不直接读取 Pi 模型配置，不用 Demo 数据填补未接线页面。

## 文档导航

| 用途 | 入口 |
| --- | --- |
| 正式 Windows 客户端 | 已首装并开始试用，尚未通过站长产品验收。日常打开开始菜单中的 Mio，见[使用与验收指南](docs/第三阶段试用指南.md)。发行版本和来源见[工程资产清单](../../docs/工程资产清单.md#版本与安装来源)。 |
| 第三阶段实现与验证 | [验收清单](../../docs/Mio桌面端第三阶段验收清单.md)、[安装与切版](docs/Windows安装与版本切换.md)、[稳定版构建](docs/Windows稳定版构建.md)。 |
| 第一阶段逐页回归 | [18 页验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)索引 `docs/01.md` 至 `docs/18.md` 的定稿、原生截图和初版验证记录。 |
| 第二阶段离线交互 Demo | [试用指南](docs/试用指南.md)、[八条隔离路径实测](docs/八条验收路径实测.md)和[分模块回归索引](../../docs/Mio桌面端第二阶段验收清单.md)。旧交办、记忆候选、模拟模型和升级操作仅在该期数据边界内复核。 |
| Pi 宿主与网页预览 | [Pi 原生界面与旧插件](../../docs/原生Pi界面.md)、[React 预览及工程基线](../../docs/工程规范.md#技术栈与构建)。两者不是独立客户端的试用入口。 |

站长确认的 v12 定稿另存。仓库的[设计文档](../../design/mio-ui/DESIGN.md)是较早的 v10。仓库不含 v12 的 `inset-shell.mjs`，不能重跑该定稿脚本。用 Go 源码、逐页测试和归档的原生截图复核桌面行为。

## 编译

模块使用 Go 1.27.3，主包为 `main`，通过 `replace github.com/egoist/mygo => ../../vendor/mygo` 引用同仓 MyGo。不要改回远程模块。构建时设置 `GOWORK=off` 和 `CGO_ENABLED=0`，CI 还使用 `GOTOOLCHAIN=local` 与 `GOFLAGS=-mod=readonly`。

在仓库根目录用 PowerShell 执行。编译前须已有锁定的 Go 工具链和模块缓存。

```powershell
Set-Location apps/desktop
$env:GOWORK = "off"
$env:GOTOOLCHAIN = "local"
$env:GOPROXY = "off"
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-mod=readonly"
go mod verify
go build -ldflags=-H=windowsgui -o "$env:TEMP\mio-desktop.exe" .
```

构建产物只放在临时目录或不入库的位置，不提交到仓库。非纯文档改动的 CI `desktop` 任务位于 [.github/workflows/ci.yml](../../.github/workflows/ci.yml)，在 `windows-latest` 上核对 `go list -m -json github.com/egoist/mygo` 指向同仓 `vendor/mygo`，运行 `go test ./...`、`go build -ldflags=-H=windowsgui`、`go mod verify` 和 `git diff --exit-code -- go.mod go.sum`。

## 启动

日常使用安装后的固定入口。开发联调用[仓库启动器](docs/一键启动与服务管理.md)。普通启动会尝试托管 Pi，也可显式配置服务或连接已有本机服务。隔离联调默认使用不含 `runtime` 的显式配置，并指定互不重叠的服务和客户端目录。仅换数据目录不会阻止默认托管查找现用模型源。

### Demo 与样例参数

`mio-desktop.exe [-page 1..18] [-width N] [-height N] [-capture out.png]`

- 无模式参数也无服务端口和令牌的程序直启进入 Demo。仅提供一项服务连接参数时启动报错，不降级为 Demo。
- `-page` 跳过服务连接，按页进入原生样例。`-capture` 只绘制一帧 PNG，不打开窗口。宽高参数必须为正数，显式指定尺寸时不恢复上次的窗口尺寸。
- 普通 Demo 首次打开第 01 页。再次打开可恢复演示存档中的会话、任务和工具。普通 Windows 窗口的默认尺寸受主屏工作区限制，最小 390 × 480 DIP。

### Demo 最短探索路径

按[第二阶段 Demo 指南](docs/试用指南.md)设置独立演示存档和偏好。用 `-page 18 -width 390 -height 796` 可直接核对窄窗三态。演示表单和回复只改变合成状态。

## 页面切换

真实模式用[会话导航](docs/真实会话导航.md)、[真实聊天](docs/真实聊天与历史定位.md)和[服务搜索](docs/全局搜索与历史定位.md)。切换项目时，右栏工具回到“历史”。工具页签出现不表示有可用项目或权限。

`route.go` 分开注册样例与真实内容。Demo 的 19 页站长和 20 页工作台偏好可从界面打开，不在 `-page` 范围内。第 08 页保留命令面板样例。日常 Demo 按 `Ctrl+K` 打开原位面板。页码组合及窄窗入口见[跨页回归](docs/跨页回归.md)和[窄窗统一流程](docs/窄窗统一流程.md)。

## 模拟数据与边界

`demo.go` 提供合成联系人、会话与业务记录。`demo_app.go` 为每个 App 保留独立状态，`workspace_store.go` 管理演示存档。读写、备份和坏档恢复见[本地演示存储](docs/本地演示存储.md)。`-capture` 和测试默认不读写用户演示文件。

Demo 任务、模型目录、文件、终端和审批都不接入本机服务，也不访问真实项目或模型。界面用 MyGo 原生绘制，不使用 WebView 或静态截图代替控件。

## 折叠偏好隔离

- 外壳偏好保存手动折叠左侧栏与[右栏宽度](docs/右栏宽度调整.md)，不保存右栏的收起状态。正式客户端使用 `MIO_CLIENT_DIR` 下的 `desktop-prefs.json`。普通 Demo 的默认文件在 `%AppData%\Mio`，与演示业务存档分开。
- 自动折叠不写入偏好文件。手动展开会把手动偏好写回 `false`，并在需要时临时覆盖自动折叠，直到窗口宽度或右栏状态变化。
- 测试二进制和 `-capture` 默认不读写外壳偏好。`MIO_DESKTOP_PREFS` 显式指定的路径优先。隔离验证不能把它指向现用档案。
- 隔离回归应指定单独的偏好文件。折叠左侧栏的偏好不代表右侧工具栏状态已持久化。

## 截图

- 用 `-capture` 调用页面真实绘制函数，默认 1440×900，可加 `-width`、`-height`。离屏模式不打开窗口，不读写演示文件。默认也不读写外壳偏好。
- 示例：

```powershell
Set-Location apps/desktop
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
go run . -page 6 -capture out.png
```

界面 PR 的截图按[工程规范](../../docs/工程规范.md#界面选版与截图)处理。阶段截图按上面的导航回查。

## 自测

在 `apps/desktop` 下运行：

```powershell
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-mod=readonly"
gofmt -l .
go vet ./...
go test -count=1 ./...
go build -ldflags=-H=windowsgui -o "$env:TEMP\mio-desktop.exe" .
go mod verify
```

- 公共测试覆盖参数解析、离屏截图、路由与占位页、外壳、会话标签与工具页签、组件、图标和头像、本地演示状态与输入器、窄窗抽屉工具入口和同窗跨页回归。第二阶段各模块测试覆盖任务流程、项目与会话、存储、审批、模型、动态 Bot、看板与轮次、计划、记忆、断线、历史会话、交办、项目工具、节点监听、用量预算、命令面板、快捷键、通知、消息操作与场景回复、主题与显示偏好、右栏滚轮命中、窄窗统一流程以及八条验收路径，见各模块说明和[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。
- 页面测试按页运行，例如 `go test -run 'TestP06' -count=1 ./...`，其余页对应 `TestP01` 至 `TestP18`。页面测试和截图都走 `ui.NewTester`，不读写用户折叠偏好与演示文件。
- 同窗跨页回归说明见 [docs/跨页回归.md](docs/跨页回归.md)，使用真实 `NewApp()` 在同一窗口走完 18 页、窄窗、缩放、草稿、审批和任务联动，并检查 `Untracked`、`StaticEffects`、`OwnedWrites` 和 `StoreWrites` 为空。
- 仓库门禁在仓库根目录运行 `node scripts/guard.mjs staged` 和 `node scripts/guard.mjs all`。先运行 `.local/node26` 的 Node 26 入口并把对应目录放到 PATH 前面。纯文档改动按[工程规范](../../docs/工程规范.md#纯文档改动)核实内容和差异。
- CI 的 `desktop` 任务执行来源核对、全量测试、Windows GUI 构建和模块文件检查。真实 Windows 窗口人工点按、真实系统输入法与显示缩放、真实数据接入和正式环境安装不在模块自测范围内。

## 公共模块定位

| 路径与符号 | 职责 | 来源 Issue |
| --- | --- | --- |
| `main.go`：`parseOptions`、`run`、`runWindow`、`captureApp`、`renderApp`、`windowStateKey` | 命令行参数、原生窗口、窗口状态键、演示存储挂载与离屏截图 | #57、#130 |
| `route.go`：`PageCount`、`App`、`NewApp`、`registerPage`、`registerPanel`、`registerShell`、`GoTo`、`Back`、`Local`、`DrawPage`、`openPalette` | 1 至 18 页路由、占位页、每 App 状态和命令面板入口 | #57、#127、#146 |
| `shell.go`、`shell_chrome.go`、`shell_sidebar.go`：`shellView`、`registerChrome`、`registerOverlay`、`TogglePanel`、`ToggleDrawer`、`ToggleFold`、折叠偏好 | 52px 工作台栏、240px 侧栏、主卡与 328px 右卡、窄窗底栏和抽屉、设置顶栏和回退顶栏、侧栏动效 | #61、#111 |
| `shell_mobile_tools.go`：`shellNarrowToolSpecFor`、`shellNarrowToolEntry`、`drawMobileDrawerToolEntry`、`drawMobileToolSheet` | 窄窗抽屉的「本页工具 / 本页详情」入口与左侧 sheet | #94 |
| `tabs.go`：`registerChrome` 回调、`tabsActiveSession`、`tabsActiveTool`、`tabsOpenTool`、`tabsClose`、`tabsRestore` | 主卡会话标签、右侧工具页签与关闭重开 | #62、#127 |
| `kit.go`、`kit_button.go`、`kit_input.go`、`kit_tag.go`、`kit_text.go`：`palette`、`kitTheme`、`kitButton*`、`kitInput`、`kitTextArea`、`kitSwitch`、`kitSegmented`、`kitTag`、`kitTitle`、`kitSectionTitle` | 深浅色调色板、主题、文字样式和常用原生控件 | #58 |
| `art.go`、`art_icons.go`、`assets/`：`icon`、`avatar`、`assets/kubai-line-icons.json`、`assets/LICENSE-ICONS`、`assets/THIRD-PARTY-NOTICES.txt` | Kubai Line 矢量图标、Mio 头像、RoamBlocks 工程 Bot 头像和许可 | #59 |
| `demo.go`、`demo_app.go`：`Demo`、`(*App).Demo`、`(*App).DemoVersion`、`(*App).DemoChanged`、`task_flow.go`、`project_*.go`、`history_sessions.go`、`model_config.go`、`usage.go`、`chat_memory.go`、`schedule.go` | 合成数据、跨页一致标识、任务生命周期、项目与会话、历史草稿、模型、用量、记忆与计划状态 | #60、#128、#129、#132、#135、#136、#139、#143 |
| `composer.go`：`composer`、`chatTurns` | 共用聊天输入器、草稿与本地发送、模拟回复与停止、模型菜单、模拟附件、交办入口与离线保护 | #63、#132、#136、#138、#140 |
| `workspace_store.go`：`WorkspaceStore`、`WorkspaceExtension`、`(*App).WorkspaceStore`、`RegisterWorkspaceExtension`、`Touch`、`Flush`、`Status`、`ResetWorkspace`、`ErrWorkspaceReadOnly` | 本地演示存储、扩展存取、去抖合并、坏数据只读保护、重置和测试收尾定时器清理 | #130、#164、#175、#204 |
| `workspace_pane.go`：`OpenSession`、`OpenSessionAt`、`workspaceActiveSessionID`、`workspaceCurrentSessionID` | 右栏独立工具保持会话，统一会话入口与样例兼容 | #127、#133 |
| `workspace_admin.go`、`page19_owner.go`、`page20_prefs.go`：`registerWorkbenchPrefsSection` | 19 页站长菜单、20 页工作台偏好、存储状态提示和安全重置界面 | #137 |
| `update_flow.go`、`update_flow_ui.go`、`update_flow_storage.go`：`Demo.UpdateFlow`、`UpdateFlowState`、`NormalizeUpdateFlow` | 审批通过后的模拟执行、失败重试、成功快照、回退与恢复 | #131 |
| `task_flow.go`、`task_actions.go`、`task_create.go`、`task_ui.go`、`project_ops.go`、`project_sessions.go`、`project_state.go` | 任务轮次、验收标准、看板详情操作、项目 Bot 与四角色会话、目录与生命周期 | #128、#129、#134 |
| `session_dynamic.go`：`OpenProjectMain`、`CurrentSessionID`、`CurrentSession`、`SessionRoute` | 新建项目 Bot、动态会话视图、角色会话与身份 | #133 |
| `session_workspace.go`、`session_manage.go` | 会话标签附属状态、独立草稿附件滚动、重命名归档恢复删除与工作台扩展 | #139 |
| `delegate_scene.go`、`delegate_ui.go`：`DelegateChat`、`TaskBinding`、`TaskProgress`、`TaskReports` | 显式交办、任务与执行会话绑定、后台推进与去重回报 | #140 |
| `project_tools.go`：`ProjectToolsProjectID`、`QueryProjectTools`、`OpenProjectFile`、`LocateTaskFile`、`LocateChatFile`、`ReturnToOrigin` | 按项目隔离浏览器、终端和文件现场，定位与返回原操作 | #141 |
| `nodes.go`：`nodesExtKey`、节点与监听服务 | 模拟主机与终端标签同步、渠道监听事件与去重派发 | #142 |
| `connection.go`、`connection_ui.go`：`connectionExtKey` | 共享断线重连、请求去重、失败重试与离线保护 | #138 |
| `command_search.go`、`command_registry.go` | 原位命令面板、跨对象搜索、稳定标识定位与全局命令注册 | #146 |
| `shortcuts.go`、`shortcuts_prefs.go`：`shortcutBind`、`shortcutExtKey`、`shortcutPrefsSection` | 快捷键登记、录制、冲突提示、持久化和 20 页偏好区块 | #147 |
| `notifications.go`、`notifications_ui.go`：`NotificationCenter`、`NotificationExtKey` | 六类通知汇总、去重、已读稍后、定位与审批队列同步 | #148 |
| `chat_messages.go`、`chat_ops.go`、`chat_scene.go`：`chatMessageDisplayMarkdown`、`composerEditAndResend`、`composerRegenerateMessage`、`chatSceneReply`、`MessageKind*` | 共享消息渲染与操作、业务消息保护、场景化模拟回复、长输出折叠、用量与压缩提示、回到最新 | #144 |
| `appearance.go`、`page20_prefs.go`：主题、字号、缩放与动效解析、`appearance` 扩展 | 全局主题、v12 对照、字号与缩放、减弱动效持久化和窄窗输入器分档 | #145 |
| `overlay_hit.go`、`shell.go`：`shellOverlayActive`、`IgnoreInput` | 未展开整窗浮层忽略输入，右栏工具与主聊滚轮各自命中 | #199 |
| `narrow_flow_test.go`、`page18.go`、`page06.go`、`page12.go`、`page16.go`、`usage_ui.go`、`tabs.go`：窄窗统一流程 | 第 18 页共享发送、待发附件、离线保护、本地用量和场景化回复，390×480 至桌面宽度临界宽度、弹层约束和小窗布局 | #149 |
| `journey_150_test.go`、`docs/八条验收路径实测.md` | 八条业务流程端到端回归、隔离存档同进程重建 App、跨进程复用同档实测记录和 180 张原生渲染检查 | #150 |
| `page01.go` 至 `page18.go`、`pageNN_test.go`、`docs/NN.md` | 第一、第二阶段 18 页界面、页面测试和应用模块说明，逐页合并状态见[第一阶段验收清单](../../docs/Mio桌面端18页原生前端验收清单.md) | #65 至 #82 |
| `journey_test.go`：`TestJourney18PagesSameWindow` | 同一原生窗口连续走完 18 页和跨页状态回归 | #115 |
| `docs/试用指南.md`、`docs/中文功能名.md` | 第二阶段分功能试用步骤和各模块说明，由[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)统一索引 | #127 至 #150 |
| `internal/miosvc/`、`docs/Mio服务客户端.md` | 本机 `127.0.0.1` HTTP 契约/RPC 与 WebSocket 事件/流客户端 | #208 |
| `live_client.go`、`live_chat.go`、`docs/实时主聊接入.md` | 真实模式主聊与专题、串行草稿、离线排队、恢复与事件补读去重 | #209 |
| `appearance.go`、`docs/主题与显示偏好.md` | 启动、会话与各页统一明暗主题，`MIO_CLIENT_DIR/appearance.json` 隔离 | #210 |
| `scripts/start-mio-desktop.cmd`、`scripts/mio-desktop-launcher.mjs`、`docs/一键启动与服务管理.md` | 开发启动、托管或连接已有本机服务 | #211 |
| `shell.go`、`pane_resize_test.go`、`docs/右栏宽度调整.md` | 右侧工具栏拖动调宽、随工作区钳位与独立偏好保存 | #212 |
| `live_projects.go`、`docs/实时项目与会话.md` | 项目与会话服务接线。正式选根和权限另见 [项目目录绑定](docs/项目目录绑定.md) | #213 |
| `gen_icon.go`、`rsrc_windows_*.syso`、`docs/应用图标.md` | Windows 可执行文件、任务栏与窗口多尺寸 Mio 应用图标 | #214 |
| `docs/第三阶段试用指南.md` | 正式安装与本机使用、候选验收及开发联调入口 | #236 |
| `go.mod`、`go.sum`、`docs/` | 模块声明、同仓 MyGo 替换、页面与公共说明 | #57 至 #82 |

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

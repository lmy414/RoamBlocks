# Mio Windows 原生客户端

Mio 是 Go + MyGo 构建的 Windows 原生工作台。正式模式连接本机 `services/mio`。客户端不直接读取 Pi 配置，也不以 Demo 数据补齐未接线页面。

使用安装后的 Mio，请先看[第三阶段使用与验收指南](docs/第三阶段试用指南.md)。安装和更新源码见[安装与版本切换](docs/Windows安装与版本切换.md)和[稳定版构建](docs/Windows稳定版构建.md)。正式版本与安装来源见[工程资产清单](../../docs/工程资产清单.md#版本与安装来源)。[第三阶段验收清单](../../docs/Mio桌面端第三阶段验收清单.md)区分主线接线、隔离预检和站长验收。

[第一阶段验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)和[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)保留原有 Demo 范围和待验收项。演示操作见[第二阶段试用指南](docs/试用指南.md)。以下为开发和回归入口。

## 编译

模块使用 Go 1.27.3，主包为 `main`，通过 `replace github.com/egoist/mygo => ../../vendor/mygo` 引用同仓 MyGo。不要改回远程模块。构建时设置 `GOWORK=off` 和 `CGO_ENABLED=0`，CI 还使用 `GOTOOLCHAIN=local` 与 `GOFLAGS=-mod=readonly`。

在仓库根目录打开 PowerShell：

```powershell
Set-Location apps/desktop
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-mod=readonly"
go mod verify
go build -ldflags=-H=windowsgui -o "$env:TEMP\mio-desktop.exe" .
```

构建产物只放在临时目录或不入库的位置，不提交到仓库。CI 的 `desktop` 任务位于 [.github/workflows/ci.yml](../../.github/workflows/ci.yml)，在 `windows-latest` 上核对 `go list -m -json github.com/egoist/mygo` 指向同仓 `vendor/mygo`，运行 `go test ./...`、`go build -ldflags=-H=windowsgui`、`go mod verify` 和 `git diff --exit-code -- go.mod go.sum`。

## 启动

开发使用仓库的 `scripts/start-mio-desktop.cmd`。普通启动托管隔离 Pi，复用本机模型源。显式 `MIO_CONFIG` 用于服务配置。已有本机服务用 `MIO_PORT` 和 `MIO_TOKEN` 接入。开发测试务必另指定服务与客户端目录。完整步骤见[开发与演示入口](docs/第三阶段试用指南.md#开发与演示入口)。正式使用不直接运行开发脚本或版本目录里的程序。

### Demo 与样例参数

```text
mio-desktop.exe [-page 1..18] [-width N] [-height N] [-capture out.png]
```

- 首次普通启动且没有演示文件时默认打开 01 页，窗口 1440×900，最小 390×480，标题为 `Mio`。普通启动使用 MyGo 的 `StateKey` `main` 记住窗口位置和大小。显式传入 `-width` 或 `-height` 时不用保存的窗口状态，按指定尺寸打开。
- 已有演示文件时，普通启动恢复上次的会话、工具和任务入口，不覆盖为样例页。首次启动、显式 `-page` 和 `-capture` 仍按参数打开样例页。`-page` 只接受 1 至 18。`-width` 和 `-height` 必须为正数。
- 在 `apps/desktop` 下也可以用 `go run . -page 6` 启动，运行前先设置上面的 `GOWORK` 和 `CGO_ENABLED`。
- 普通窗口默认把本地演示数据保存到 `%AppData%\Mio\desktop-demo.json`。设置 `MIO_DEMO_PATH` 可以指定隔离文件，便于试用和并行演示。该变量只对普通窗口生效，`NewApp()`、测试二进制和 `-capture` 不读也不写演示文件。
- `-capture out.png` 用 `ui.NewTester` 离屏渲染一帧 PNG，不打开窗口，不读写折叠偏好文件，目录不存在时会创建。
- 逐页状态以[第一阶段验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)为准。若某页未注册，仍显示公共占位页，保留返回和页面选择。18 页的应用模块说明为 `docs/01.md` 至 `docs/18.md`，第二阶段各功能模块说明见 `docs/中文功能名.md` 和[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。

### Demo 最短探索路径

1. 按上面的命令编译后运行 `& "$env:TEMP\mio-desktop.exe"`，先清除 `MIO_PORT`、`MIO_TOKEN`，再设置隔离路径启动：

```powershell
$env:MIO_DEMO_PATH = "$env:TEMP\mio-demo-isolated.json"
$env:MIO_DESKTOP_PREFS = "$env:TEMP\mio-demo-prefs-isolated.json"
& "$env:TEMP\mio-desktop.exe"
```

2. 左侧 52px 工作台栏依次是对话（01）、看板（04）、定时（06）、记忆（13）、版本更新（14）、设置（07）和站长头像（19）。设置侧栏另有外观与快捷键（20）、服务器与登录（16）、站长菜单（19）、模型供应商（15）、角色与推理（07）、用量与预算（15）、Bot 与权限（12）和渠道与监听（16）。
3. 任意页按当前命令面板绑定（默认 `Ctrl+K`）在当前视图上方原位打开命令面板，不改变当前会话、历史、草稿和窄窗抽屉。输入对象名称、命令或页码后回车定位，`Esc` 取消并恢复原焦点。08 页保留为定稿样例。
4. 按 `Ctrl+\` 收起或展开 240px 侧栏，文本输入框聚焦时不触发。手动折叠状态保存在 `%AppData%\Mio\desktop-prefs.json`，重启后保留。
5. 把窗口宽度缩到 768px 以下，或缩到 390px 宽，可核对底部五栏导航和 84vw、上限 360px 的抽屉。用 `-page 18 -width 390 -height 796` 可直接打开 18 页窄窗三态。抽屉顶部仅为 01/02/05/09/10/17 显示「本页工具」，为 06/11 显示「本页详情」。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不显示入口。
6. 完整的功能试用顺序见[试用指南](docs/试用指南.md)，包括新建项目 Bot、聊天交办与任务轮次、审批模拟执行与回退、右栏独立工具与项目现场、记忆与计划、模型与用量预算、断线重连与历史草稿、搜索快捷键通知窄窗、重启恢复与安全重置。

## 页面切换

真实模式见[会话导航](docs/真实会话导航.md)和[真实聊天](docs/真实聊天与历史定位.md)。下列页号和布局用于 Demo 及回归。

- 页面注册：`pageNN*.go` 在 `init()` 调用 `registerPage(id, title, draw)` 注册页面，有右栏的页面再调用 `registerPanel(id, draw)`。外壳由 `shell.go` 的 `init()` 调用 `registerShell` 注册。`NewApp` 创建时快照当前注册表，同一页重复注册或标题、绘制函数为空会 panic。第二阶段新增 19 页站长和 20 页工作台偏好，编号位于定稿 1 至 18 页之后，不改变原生页码。
- 路由：`App.GoTo(page)` 支持 1 至 18 页和 19、20 页，未注册页显示占位页并保留标题和 18 页选择按钮。`App.Back()` 返回上一页。`-page N` 指定首屏且不写入返回历史。`App.DrawPage(page)` 供测试或独立绘制按指定页画内容，不改变当前页和返回历史。
- 左侧 52px 工作台栏：对话进入 01，看板进入 04，定时进入 06，记忆进入 13，版本更新进入 14，设置进入 07，站长头像进入 19。设置侧栏路由到 20、16、15、07、14、19、12 等页面。会话侧栏的 Mio、RoamBlocks 工程 Bot、统筹、开发、独立审查和新建项目 Bot 分别进入 01、05、02、10、03、12。项目 Bot 主聊、监听、执行和独立审查动态会话经统一入口打开。窄窗从底部「设置」打开导航抽屉也能到达站长菜单。
- 外壳快捷键：`Ctrl+\` 收起或展开 240px 侧栏，文本输入框聚焦时不触发。窗口宽度不超过 768px 时切换为底部五栏导航和 84vw、上限 360px 的会话抽屉。侧栏与抽屉的动效和减弱动效规则见 [docs/侧栏动效.md](docs/侧栏动效.md)。
- 右栏与外壳钩子：`registerPanel` 注册后由外壳绘制 328px 右卡，切换页面时右卡恢复打开。主区不足 560px 时侧栏自动折叠，右卡改为浮层。`tabs.go` 通过 `registerChrome(top, tools)` 注册会话标签与右侧工具页签，`registerOverlay(id, fn)`、`TogglePanel`、`ToggleDrawer` 和 `ToggleFold` 供公共外壳联动使用。第二阶段 #127 把看板、历史、浏览器、终端和文件改为右栏独立工具，切换工具保持当前会话、对话、滚动和草稿，见 [docs/右栏独立.md](docs/右栏独立.md)。#199 让未展开的整窗浮层容器忽略输入，右栏切到浏览器或终端时主聊滚轮不被空容器吞掉，浮层展开时保持模态隔离，见 [docs/右栏滚轮命中.md](docs/右栏滚轮命中.md)。
- 命令面板：`Ctrl+K` 由 #146 改为在当前视图上方原位打开命令面板（`openPalette`），不切换页面、不写入返回历史。在 08 页样例本身按 `Ctrl+K` 仍关闭浮层并返回前页。08 页、`-page 8` 和页码回归保留。命令面板支持搜索 Bot、会话、任务、文件、记忆、计划、设置、模型和命令，以及 1 至 18 页页码或别名。`Esc` 关闭后恢复原焦点与草稿。见 [docs/命令面板与全局搜索.md](docs/命令面板与全局搜索.md)。
- 窄窗统一流程：#149 让第 18 页对话、抽屉和详情读取共享工作台状态，发送统一走共享输入器的提交链路，带待发附件、离线保护、本地用量和场景化回复。390×480 至桌面宽度的临界宽度、弹层约束和小窗布局见 [docs/窄窗统一流程.md](docs/窄窗统一流程.md)。
- 窄窗口抽屉工具入口：`#94` 已由 PR #114 修复。390 至 768px 下，抽屉顶部仅为 01/02/05/09/10/17 显示「本页工具」，为 06/11 显示「本页详情」，打开同宽左侧 sheet 并复用对应页面与工具页签。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不显示入口。详见 [docs/窄窗口工具.md](docs/窄窗口工具.md)。
- 原生页码回归：第二阶段保留 `-page 1..18`、`-capture`、逐页测试、窄窗抽屉入口和同窗跨页回归，20 页偏好和 19 页站长不进入 `-page` 范围。这些入口继续作为回归基线，见[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。

## 模拟数据与边界

- `demo.go` 只依赖 Go 标准库，提供合成联系人、会话、21 项任务、历史记录、待批事项和版本快照。默认值来自 v12 定稿，固定标识包括 `ContactMioID`、`ContactBotID`、`SessionMioMain`、`SessionBotMain`、`SessionCoord`、`SessionDev` 和 `SessionReview`。第二阶段由 #128 至 #148 扩展任务流程、多项目 Bot、历史会话、记忆、计划、审批流程、模型配置、用量预算、节点监听、通知和快捷键等本地模拟状态。
- `demo_app.go` 把唯一的 `Demo` 挂在 `App.Local("demo")`，通过 `DemoVersion` 信号通知重绘。页面自己的信号、弹层和临时状态放在各自的 `App.Local("pageNN")` 等键下，每次 `NewApp` 和每个测试实例互不影响。
- 18 条模拟记忆及其版本历史由 `page06_memory.go` 的 `MemoryStore` 单独提供，挂在 `App.Local("memory.store")`，06 页与 13 页共用。
- 本地演示存储由 #130 提供，实现见 `workspace_store.go` 和 [docs/本地演示存储.md](docs/本地演示存储.md)。#204 只为测试收尾停止演示存储去抖定时器并补回归说明，未改生产代码与正式客户端行为。普通窗口使用独立文件保存 `Demo` 导出字段和各模块显式注册的 JSON 扩展，扩展键包括 `memory`、`schedule`、`connection`、`projectTools`、`nodes`、`delegate`、`sessionWorkspace`、`notifications`、`shortcuts` 和 `appearance`。修改扩展状态后调用 `Touch()` 合并落盘，默认 250ms 去抖，窗口关闭和立即退出时 `Flush()`。文件损坏或版本过新时进入只读诊断状态，只有显式重置才备份并恢复初始数据。测试、`NewApp()` 和 `-capture` 不读写用户演示文件。
- 演示重置界面由 #137 提供：左侧站长头像进入 19 页「站长」，显示关于、偏好、存储状态、异常原因和安全重置确认。也可从设置侧栏「外观与快捷键」进入 20 页「工作台偏好」。#164 保证重置失败时保留原文件和扩展状态，#175 保证连续快速编辑按末次修改合并保存并丢弃过期回调。
- 发送消息、模拟回复、停止生成、附件、模型菜单、审批、任务、计划、历史、用量、预算、节点、监听、通知、快捷键和版本升级与回退都只修改本地演示状态，不访问真实项目文件、目录、工作树、Pi Roam 数据、协调服务数据库、GitHub、模型接口、SSH、PTY 或正式插件。
- 聊天消息由 #144 共享渲染与操作：Markdown、代码块复制、表格、引用、合成附件芯片、长输出展开、编辑重发、复制、重试、重新生成、停止生成、回到最新和场景化模拟回复。交办来源与回报、计划结果、通知和记忆来源等业务消息只保留复制并显示来源标签，编辑重发保留后续轮次。编辑重发与主动重新生成各记一笔本地模拟用量，见 [docs/消息操作与场景化模拟回复.md](docs/消息操作与场景化模拟回复.md) 和 [PM-015](../../postmortem/015-chat-edit-truncated-records.md)。
- 外观由 #145 的 `appearance` 扩展保存主题模式（浅色、深色、跟随系统、v12 定稿对照）、字号、界面缩放和减弱动效，重启恢复，站长页安全重置回到默认。聊天、外壳和窄窗共用解析后的调色板与字号，见 [docs/主题与显示偏好.md](docs/主题与显示偏好.md) 和 [docs/窄窗交办弹层.md](docs/窄窗交办弹层.md)。
- 存储文件不保存真实凭据、密码或终端输入。终端屏幕上键入的字符只存在当次内存。更新、回退、审批、热更新确认、节点连接和终端内容只作为演示状态，不执行命令或安装包。
- 界面全部原生绘制，不嵌入 WebView，不使用静态截图充当界面。公开截图只使用合成或脱敏数据。

## 折叠偏好隔离

- 外壳只持久化用户手动折叠 240px 侧栏的状态，字段为 `version` 和 `sidebarFolded`。普通窗口默认写入 `%AppData%\Mio\desktop-prefs.json`，路径通过 `os.UserConfigDir()` 取得，不写入 Pi Roam 目录。该文件与 #130 的 `desktop-demo.json` 分开。
- 自动折叠不写入偏好文件。手动展开会把手动偏好写回 `false`，并在需要时临时覆盖自动折叠，直到窗口宽度或右栏状态变化。
- 以下运行只在内存保留折叠状态，不读也不写用户偏好：测试二进制（`*.test`、`*.test.exe`）和带 `-capture` 的截图运行。`MIO_DESKTOP_PREFS` 可以显式指定偏好文件，供隔离验证使用。
- 删除 `%AppData%\Mio\desktop-prefs.json` 即可恢复默认展开。不要改动或清理 Pi Roam 的数据目录。

## 截图

- 用 `-capture` 调用页面真实绘制函数，默认 1440×900，可加 `-width`、`-height`。离屏模式不打开窗口，不读取或写入折叠偏好与演示文件。
- 示例：

```powershell
Set-Location apps/desktop
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
go run . -page 6 -capture out.png
```

- 界面 PR 把实际渲染截图存为 `docs/images/desktop/issue-编号.png`，在 PR 正文用分支 raw 链接引用。第一阶段逐页原生截图列在[第一阶段验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)。第二阶段原生脱敏截图共 24 张，涉及 23 个有截图的 Issue（#146 两张，#150 一张），包括 `issue-127.png`、`issue-128.png`、`issue-131.png` 至 `issue-150.png`、`issue-146-narrow.png` 和 `issue-199.png`，分别记录页面、回归和验收状态，不全是界面改动截图，具体操作和状态见各模块说明和[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。#126、#129、#130、#151、#164、#175 和 #204 没有独立界面截图。截图使用合成或脱敏数据，裁掉无关窗口。纯文档 PR 不需要截图。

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
| `shell.go`、`pane_resize_test.go`、`docs/右栏宽度调整.md` | 右侧工具栏分隔线拖动调宽（`280..720px`）与独立偏好保存 | #212 |
| `live_projects.go`、`docs/实时项目与会话.md` | 项目与会话服务接线。正式选根和权限另见 [项目目录绑定](docs/项目目录绑定.md) | #213 |
| `gen_icon.go`、`rsrc_windows_*.syso`、`docs/应用图标.md` | Windows 可执行文件、任务栏与窗口多尺寸 Mio 应用图标 | #214 |
| `docs/第三阶段试用指南.md` | 第三阶段一键启动、`MIO_PORT`/`MIO_TOKEN`、`MIO_CONFIG` 与试用流程 | #236 |
| `go.mod`、`go.sum`、`docs/` | 模块声明、同仓 MyGo 替换、页面与公共说明 | #57 至 #82 |

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

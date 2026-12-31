# Mio Windows 原生客户端

`apps/desktop` 是 Mio Windows 18 页原生前端的 Go 模块，主包为 `main`。界面全部由 MyGo Native UI 绘制，只使用本地模拟数据，不接入真实 Pi 会话、协调服务、模型、终端、文件或外部渠道。公共模块与 18 页均已合入主线，均未标记站长验收。逐页合并状态、入口、PR、应用模块说明、原生截图和验证边界见[验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)。

2026-12-31 站长授权第二阶段 Windows 本地完整交互原型，以第一阶段主线 `705f0b6` 为基线，解除固定样例页限制，保留 v12 风格和原生页码回归。第二阶段不访问真实项目文件、目录、模型、终端、后端或会话，允许写独立本地演示数据，范围、任务队列、八条验收流程和状态见[Mio Windows 第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。截至 #126 文档单，第二阶段代码尚未合入，本说明的编译、启动和页面模块仍对应第一阶段基线。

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

```text
mio-desktop.exe [-page 1..18] [-width N] [-height N] [-capture out.png]
```

- 默认打开 01 页，窗口 1440×900，最小 390×480，标题为 `Mio`。普通启动使用 MyGo 的 `StateKey` `main` 记住窗口位置和大小。显式传入 `-width` 或 `-height` 时不用保存的窗口状态，按指定尺寸打开。
- 在 `apps/desktop` 下也可以用 `go run . -page 6` 启动，运行前先设置上面的 `GOWORK` 和 `CGO_ENABLED`。
- `-page` 只接受 1 至 18。`-width` 和 `-height` 必须为正数。
- `-capture out.png` 用 `ui.NewTester` 离屏渲染一帧 PNG，不打开窗口，不读写折叠偏好文件，目录不存在时会创建。
- 逐页状态以[验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)为准。若某页未注册，仍显示公共占位页，保留返回和页面选择。18 页的应用模块说明为 `docs/01.md` 至 `docs/18.md`，公共说明为 [docs/侧栏动效.md](docs/侧栏动效.md)、[docs/窄窗口工具.md](docs/窄窗口工具.md) 和 [docs/跨页回归.md](docs/跨页回归.md)，均从验收清单链接。

### 最短探索路径

1. 按上面的命令编译后运行 `& "$env:TEMP\mio-desktop.exe" -page 1`，或在 `apps/desktop` 下运行 `go run . -page 1`。首屏为 01 页浅色主聊天。
2. 任意页按 `Ctrl+K` 打开命令面板（08 页本身），输入 `01` 至 `18` 的页码或别名后回车跳页。输入 `08` 会清空查询并留在命令面板。`Esc` 取消并回到进入前的页面。
3. 按 `Ctrl+\` 收起或展开 240px 侧栏，文本输入框聚焦时不触发。手动折叠状态保存在 `%AppData%\Mio\desktop-prefs.json`，重启后保留。
4. 把窗口宽度缩到 768px 以下，或缩到 390px 宽，可核对底部五栏导航和 84vw、上限 360px 的抽屉。用 `-page 18 -width 390 -height 796` 可直接打开 18 页窄窗三态。抽屉顶部仅为 01/02/05/09/10/17 显示「本页工具」，为 06/11 显示「本页详情」。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不显示入口。

## 页面切换

- 页面注册：`pageNN*.go` 在 `init()` 调用 `registerPage(id, title, draw)` 注册页面，有右栏的页面再调用 `registerPanel(id, draw)`。外壳由 `shell.go` 的 `init()` 调用 `registerShell` 注册。`NewApp` 创建时快照当前注册表，同一页重复注册或标题、绘制函数为空会 panic。
- 路由：`App.GoTo(page)` 支持 1 至 18 页，未注册页显示占位页并保留标题和 18 页选择按钮。`App.Back()` 返回上一页。`-page N` 指定首屏且不写入返回历史。`App.DrawPage(page)` 供测试或独立绘制按指定页画内容，不改变当前页和返回历史。
- 左侧 52px 工作台栏：对话进入 01，看板进入 04，定时进入 06，记忆进入 13，版本更新进入 14，设置进入 07。设置侧栏路由到 16、15、07、14、12 等页面，没有对应定稿的条目置灰并标注「未开放」。会话侧栏的 Mio、RoamBlocks 工程 Bot、统筹、开发、独立审查和新建项目 Bot 分别进入 01、05、02、10、03、12。
- 外壳快捷键：`Ctrl+\` 收起或展开 240px 侧栏，文本输入框聚焦时不触发。窗口宽度不超过 768px 时切换为底部五栏导航和 84vw、上限 360px 的会话抽屉。侧栏与抽屉的动效和减弱动效规则见 [docs/侧栏动效.md](docs/侧栏动效.md)。
- 右栏与外壳钩子：`registerPanel` 注册后由外壳绘制 328px 右卡，切换页面时右卡恢复打开。主区不足 560px 时侧栏自动折叠，右卡改为浮层。`tabs.go` 通过 `registerChrome(top, tools)` 注册会话标签与右侧工具页签，`registerOverlay(id, fn)`、`TogglePanel`、`ToggleDrawer` 和 `ToggleFold` 供公共外壳联动使用。`#62` 已合入，外壳保留回退顶栏和工具行，供隔离测试或尚未注册 chrome 时使用。
- 命令面板：`Ctrl+K` 由 08 页接管（`openPalette` 转到 08 页，已在 08 页时返回前页，无历史时回 01）。面板内可搜索 18 页、会话、任务和常用操作，`Esc` 关闭浮层并把焦点还给前页。18 页不套外壳，由页面绘制整个窗口。
- 窄窗口抽屉工具入口：`#94` 已由 PR #114 修复。390 至 768px 下，抽屉顶部仅为 01/02/05/09/10/17 显示「本页工具」，为 06/11 显示「本页详情」，打开同宽左侧 sheet 并复用对应页面与工具页签。13/14 窄窗内联详情，08/12 为整窗弹层，18 自绘整窗，均不显示入口。详见 [docs/窄窗口工具.md](docs/窄窗口工具.md)。
- 原生页码回归：第二阶段保留 `-page 1..18`、`-capture`、逐页测试、窄窗抽屉入口和同窗跨页回归。第二阶段扩展连续交互时，这些入口继续作为回归基线。详见[第二阶段验收清单](../../docs/Mio桌面端第二阶段验收清单.md)。


## 模拟数据与边界

- `demo.go` 只依赖 Go 标准库，提供合成联系人、会话、21 项任务、历史记录、待批事项和版本快照。默认值来自 v12 定稿，固定标识包括 `ContactMioID`、`ContactBotID`、`SessionMioMain`、`SessionBotMain`、`SessionCoord`、`SessionDev` 和 `SessionReview`。
- `demo_app.go` 把唯一的 `Demo` 挂在 `App.Local("demo")`，通过 `DemoVersion` 信号通知重绘。页面自己的信号、弹层和临时状态放在各自的 `App.Local("pageNN")` 等键下，每次 `NewApp` 和每个测试实例互不影响。
- 18 条模拟记忆及其版本历史由 `page06_memory.go` 的 `MemoryStore` 单独提供，挂在 `App.Local("memory.store")`，06 页与 13 页共用。
- 发送消息、模拟回复、停止生成、附件、模型菜单、审批、任务勾选、结案、看板筛选、历史分页、版本升级与回退都只修改内存状态。`composer.go` 的附件和模型列表是固定示例。第一阶段基线重启恢复演示默认值。第二阶段由 #130 接入版本化本地演示存储和底层重置接口，重启后恢复任务、审批、Bot、会话、草稿和选择状态，演示重置界面由 #137 提供。
- 不访问真实项目文件、目录和工作树，不读写仓库 `.local/`、Pi Roam 数据、协调服务数据库、GitHub、模型接口、SSH、PTY 或正式插件，不安装、不热更新。只在独立位置读写本地演示数据和工作台偏好。更新、回退、审批、热更新确认和终端内容只作为演示状态，不执行命令或安装包。
- 界面全部原生绘制，不嵌入 WebView，不使用静态截图充当界面。公开截图只使用合成或脱敏数据。
- 第二阶段本地演示存储的测试与截图运行不读写用户演示状态，存储不含真实凭据和终端输入，也不访问真实项目文件和目录。存储位置、格式、原子替换、坏数据保护和重置入口以 #130 的模块说明为准。

## 折叠偏好隔离

- 外壳只持久化用户手动折叠 240px 侧栏的状态，字段为 `version` 和 `sidebarFolded`。普通窗口默认写入 `%AppData%\Mio\desktop-prefs.json`，路径通过 `os.UserConfigDir()` 取得，不写入 Pi Roam 目录。
- 自动折叠不写入偏好文件。手动展开会把手动偏好写回 `false`，并在需要时临时覆盖自动折叠，直到窗口宽度或右栏状态变化。
- 以下运行只在内存保留折叠状态，不读也不写用户偏好：测试二进制（`*.test`、`*.test.exe`）和带 `-capture` 的截图运行。`MIO_DESKTOP_PREFS` 可以显式指定偏好文件，供隔离验证使用。
- 删除 `%AppData%\Mio\desktop-prefs.json` 即可恢复默认展开。不要改动或清理 Pi Roam 的数据目录。

## 截图

- 用 `-capture` 调用页面真实绘制函数，默认 1440×900，可加 `-width`、`-height`。离屏模式不打开窗口，不读取或写入折叠偏好。
- 示例：

```powershell
Set-Location apps/desktop
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
go run . -page 6 -capture out.png
```

- 界面 PR 把实际渲染截图存为 `docs/images/desktop/issue-编号.png`，在 PR 正文用分支 raw 链接引用。逐页原生截图已列在[验收清单](../../docs/Mio桌面端18页原生前端验收清单.md)的逐页表中。截图使用合成或脱敏数据，裁掉无关窗口，并写清对应操作和状态。纯文档 PR 不需要截图。

## 自测

在 `apps/desktop` 下运行：

```powershell
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-mod=readonly"
gofmt -l .
go vet ./...
go test ./...
go build -ldflags=-H=windowsgui -o "$env:TEMP\mio-desktop.exe" .
go mod verify
```

- 公共测试覆盖参数解析、离屏截图、路由与占位页（`TestGoToAndBack`、`TestPlaceholder`、`TestCtrlKWithOverlaysPage`）、外壳（`TestShellDesktopLayout`、`TestShellPrefsIsolation`、`TestShellNarrowAndResponsive`、`TestShellSidebarMotionTiming`、`TestShellSidebarReducedMotion` 等）、会话标签与工具页签（`TestTabs*`、`TestToolsSwitchPages`）、组件（`TestKit*`）、图标和头像（`TestKubaiLineIconsMatchSource`、`TestAvatarsRender`）、本地演示状态与输入器（`TestInitialDemoMatchesDesignScreens`、`TestApprovalSharedAcrossReviewCardAndQueue`、`TestComposer*` 等）、窄窗抽屉工具入口（`TestMobileTool*`）和同窗跨页回归（`TestJourney18PagesSameWindow`）。
- 页面测试按页运行，例如 `go test -run 'TestP06' -count=1 ./...`，其余页对应 `TestP01` 至 `TestP18`。第 17 页历史筛选同步见 `TestP17SearchFollowsSharedQuery` 和 `TestP17HistoryQueryCrossPages`。页面测试和截图都走 `ui.NewTester`，不读写用户折叠偏好。
- 同窗跨页回归说明见 [docs/跨页回归.md](docs/跨页回归.md)，使用真实 `NewApp()` 在同一窗口走完 18 页、窄窗、缩放、草稿、审批和任务联动，并检查 `Untracked`、`StaticEffects`、`OwnedWrites` 和 `StoreWrites` 为空。
- 仓库门禁在仓库根目录运行 `node scripts/guard.mjs staged` 和 `node scripts/guard.mjs all`。先运行 `.local/node26` 的 Node 26 入口并把对应目录放到 PATH 前面。
- CI 的 `desktop` 任务执行来源核对、全量测试、Windows GUI 构建和模块文件检查。真实 Windows 窗口人工点按、真实系统输入法与显示缩放、真实数据接入和正式环境安装不在模块自测范围内。

## 公共模块定位

| 路径与符号 | 职责 | 来源 Issue |
| --- | --- | --- |
| `main.go`：`parseOptions`、`run`、`runWindow`、`captureApp`、`renderApp`、`windowStateKey` | 命令行参数、原生窗口、窗口状态键和离屏截图 | #57 |
| `route.go`：`PageCount`、`App`、`NewApp`、`registerPage`、`registerPanel`、`registerShell`、`GoTo`、`Back`、`Local`、`DrawPage`、`openPalette` | 18 页路由、占位页、内置页面选择和每 App 状态 | #57 |
| `shell.go`、`shell_chrome.go`、`shell_sidebar.go`：`shellView`、`registerChrome`、`registerOverlay`、`TogglePanel`、`ToggleDrawer`、`ToggleFold`、折叠偏好 | 52px 工作台栏、240px 侧栏、主卡与 328px 右卡、窄窗底栏和抽屉、设置顶栏和回退顶栏、侧栏动效 | #61、#111 |
| `shell_mobile_tools.go`：`shellNarrowToolSpecFor`、`shellNarrowToolEntry`、`drawMobileDrawerToolEntry`、`drawMobileToolSheet` | 窄窗抽屉的「本页工具 / 本页详情」入口与左侧 sheet | #94 |
| `tabs.go`：`registerChrome` 回调、`tabsActiveSession`、`tabsActiveTool`、`tabsOpenTool`、`tabsClose`、`tabsRestore` | 主卡会话标签、右侧工具页签与关闭重开 | #62 |
| `kit.go`、`kit_button.go`、`kit_input.go`、`kit_tag.go`、`kit_text.go`：`palette`、`kitTheme`、`kitButton*`、`kitInput`、`kitTextArea`、`kitSwitch`、`kitSegmented`、`kitTag`、`kitTitle`、`kitSectionTitle` | 深浅色调色板、主题、文字样式和常用原生控件 | #58 |
| `art.go`、`art_icons.go`、`assets/`：`icon`、`avatar`、`assets/kubai-line-icons.json`、`assets/LICENSE-ICONS`、`assets/THIRD-PARTY-NOTICES.txt` | Kubai Line 矢量图标、Mio 头像、RoamBlocks 工程 Bot 头像和许可 | #59 |
| `demo.go`、`demo_app.go`：`Demo`、`(*App).Demo`、`(*App).DemoVersion`、`(*App).DemoChanged` | 合成数据、跨页一致标识和内存状态通知 | #60 |
| `composer.go`：`composer`、`chatTurns` | 共用聊天输入器、草稿与本地发送、模拟回复与停止、模型菜单和模拟附件 | #63 |
| `page06_memory.go`：`MemoryStore`、`Memory`、`MemoryVersion`、`memoryStoreFor` | 06 页和 13 页共用的模拟记忆存储 | #79 |
| `pageNN*.go`、`pageNN_test.go`、`docs/NN.md` | 各页界面、页面测试和应用模块说明，逐页合并状态见[验收清单](../../docs/Mio桌面端18页原生前端验收清单.md) | #65 至 #82 |
| `journey_test.go`：`TestJourney18PagesSameWindow` | 同一原生窗口连续走完 18 页和跨页状态回归 | #115 |
| `go.mod`、`go.sum`、`docs/` | 模块声明、同仓 MyGo 替换、页面与公共说明 | #57 至 #82 |

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

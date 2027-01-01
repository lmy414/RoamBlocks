# 新建项目 Bot 与多 Bot 动态会话（#133）

本功能让站长在 Windows 本地完整交互 Demo 中新建项目 Bot，并从侧栏继续独立主聊；新建与编辑分开，支持多个模拟目录、头像、源码权限、项目监听状态与新建统筹/执行/独立审查会话。全部只使用本地模拟数据：不连接真实模型、终端、文件、后端或会话，不安装、不热更新、不使用 WebView，也没有网络业务。

## 入口与实现

- 第 12 页：`apps/desktop/page12.go` 重写为「新建项目 Bot」与「Bot 设置」两种独立表单；`page12_menu.go` 的整窗右键菜单按被点击的 Bot 操作。
- 侧栏与窄窗抽屉：`apps/desktop/shell_sidebar.go` 统一列出全部项目 Bot、各自可收展的会话树、恢复行与新建入口；展开/收起状态保存在 `App.Local("shell.bots")`。
- 动态会话：新增 `apps/desktop/session_dynamic.go`，提供通用本地会话视图（身份上下文条、消息列、输入器）、`createProjectRoleSession` 与统一入口 `App.OpenSession` / `App.OpenSessionAt` / `App.CurrentSessionID` / `App.CurrentSession` / `App.SessionRoute` / `App.OpenProjectMain`。
- 同壳动态会话：`page05.go`、`page02.go`、`page03.go`、`page10.go` 按 `workspaceCurrentSessionID` 判断当前会话，不是定稿样例会话时绘制通用视图；`workspace_pane.go` 的 `workspaceActiveSessionID` 优先识别匹配当前页面的动态会话，Back / Ctrl+K / 截屏目标保留当前动态身份。`workspace_store.go` 的恢复路由同时映射监听会话（→ 05 页）与其他动态 Kind。
- 输入器与身份：`composer.go` 的会话解析改为 `composerSessionFor`（动态会话优先），草稿、模型、模拟回复作者与头像按会话所属 Bot 显示；`demo.go` 新增 `(*Demo).authorForSession` 并保留全局 `authorForSession(s)` 供 #135 等旧调用兼容；`schedule.go` 的投递也改用 Demo 方法。
- 数据与持久化：直接复用 #129 的 `CreateProject` / `UpdateProject` / `SetProjectDirs` / `SetProjectListenerPaused` / `ArchiveProject` / `RestoreProject` / `CreateSessionWith` 与 #132 的 `ModelConfig`（`ModelCatalog`、`ModelAvailable`、`GlobalDefaultModel`、`SetProjectRole`、`ResolveSessionModel`、`SetSessionModelField`）；没有第二套状态或临时占位。Demo 导出字段由 #130 存储自动保存与恢复。

## 行为说明

- **新建与编辑分开**：侧栏/抽屉「新建项目 Bot」打开创建表单（标题「新建项目 Bot · Bot 设置」，主按钮「创建 Bot」）；右键任意 Bot →「Bot 设置」或 12 页默认进入该 Bot 的编辑表单（标题「<名称> · Bot 设置」，主按钮「保存配置」）。
- **表单字段**：头像四选一；Bot 名称（空名称拒绝保存）；主目录可直接输入或从合成示例选择，另可「添加目录」添加多个模拟目录（可逐个移除，保存时去重并交给 #129 校验跨项目冲突）；独立 Git 工作树；源码修改权限（仅只读 / 允许改源码）；PR 强制独立审查；项目监听开关（写 `ProjectProfile.ListenerPaused`）；默认模型与推理档位读取共享模型目录并标注已停用模型，显式保留不静默切换。
- **模型与角色语义**：新建时若站长显式改了默认模型/推理，创建后一并调用 `SetProjectRole` 更新该项目的主聊与统筹角色并写在项目覆盖上；没有手选时保持继承全局默认，不污染角色。编辑时显式修改默认模型/推理同样更新主聊与统筹角色，但不会覆盖会话级显式指定（`SessionOverrides` 优先），也不改其他项目。保存后主聊输入器立即显示生效模型。
- **创建后直达主聊**：创建成功立即通过 `workspaceOpenSession` 进入该项目主会话（05 页动态视图），上下文条显示「日常主聊 · 名称 · 仅本地模拟」，输入器占位显示「发消息给 名称，@ 或 /」，模型与推理 pills 按共享配置解析。
- **多 Bot 管理**：侧栏与抽屉按 Demo 顺序显示全部未归档项目 Bot，每行保留原头像/名称/运行中计数，新增「已暂停」标记与展开/收起箭头（可键盘聚焦）；右键任意 Bot 打开定稿位置菜单（窄窗按指针位置并夹在窗口内）。菜单支持 Bot 设置、新建统筹会话（已有则打开，没有则为该 Bot 创建）、打开项目目录（显示该 Bot 模拟路径与合成条目）、独立安全终端（打开该 Bot 主会话的终端工具）、暂停/恢复监听与移除此 Bot。
- **移除与恢复**：移除改为 #129 本地归档（`ArchiveProject`），不删除联系人、会话、草稿、目录或配置；侧栏/抽屉/标签立即隐藏，12 页显示「已移除 <名称>」空态与恢复按钮，侧栏同时出现「恢复 <名称>」行（示例 Bot 保留原「恢复 RoamBlocks 工程 Bot」文案）。恢复调用 `RestoreProject`，原会话、草稿、角色与配置完整回来，不自动切换当前会话。
- **角色会话可达性**：编辑表单的「会话与角色」按钮可新建统筹、执行与独立审查会话并立即进入对应外壳页（02 / 10 / 03）的动态视图；新会话默认标题带 Bot 名称（如「统筹 · 松风工程组」），并在标签、侧栏树和会话页显示；三类会话各自保留草稿与消息，互不串线，也不影响内置五条会话。新 Bot 的历史按自己的项目身份过滤（`HistoryView` 随活动 Bot 切换）。
- **页首反馈与侧栏行**：从页首「创建 Bot」「保存配置」触发时，成功或失败提示直接替换页首副标题（任何窗口尺寸都可见，页脚原提示仍保留），不新增行挤掉页脚；侧栏 Bot 行保留内置名称、运行计数与独立可达的展开箭头，超长名称省略且不压数字和箭头，390×480、1440×820 与 1440×900/390×844 均有实际矩形断言。
- **恢复归一化**：沿用 #130 恢复流程中已经调用的 `d.NormalizeProjectState()`，本单没有重复调用；恢复后的动态会话通过 `workspaceRestoredPage` 映射回 05/02/10/03 页并由统一解析器恢复输入器、右栏工具与草稿。

## 对外接口（供后续任务对齐）

- 进入任意会话：`(*App).OpenSession(sessionID)`、`(*App).OpenSessionAt(sessionID, page)`、`(*App).OpenProjectMain(projectID)`。
- 当前会话与路由：`(*App).CurrentSessionID()`、`(*App).CurrentSession()`、`(*App).SessionRoute(sessionID)`；包内继续使用 `workspaceCurrentSessionID` / `workspaceActiveSessionID`。
- 作者兼容：全局 `authorForSession(s)` 保留原签名与原默认行为；需要动态 Bot 名称的调用使用 `d.authorForSession(s)`（`StartMockReply`、`AppendMockReply`、`AppendMessage` 与 #135 的定时投递已接入）。

## 最短试用步骤

1. 按[二期试用指南](试用指南.md)启动隔离 Demo，点击侧栏“新建项目 Bot”。本节只复核演示表单，正式入口和已确认的弹窗方向见[实时项目与会话](实时项目与会话.md)。
2. 选头像、填名称，点击「选择目录」选一个示例目录，再点「添加目录」添加第二个目录；切换仅只读、独立工作树、项目监听与默认模型/推理，点「创建 Bot」。
3. 立即进入新 Bot 主聊：输入并发送一条消息，查看回复署名与身份上下文条；输入一段草稿不发送。
4. 点击侧栏原「RoamBlocks 工程 Bot」，确认它的草稿、消息与右栏工具未受影响；再点回新 Bot，确认自己的草稿与消息仍在。
5. 右键新 Bot →「Bot 设置」，修改默认模型并保存；回到主聊确认输入器模型跟随，且若此前在输入器单独指定过模型则保持单独指定。
6. 右键新 Bot →「Bot 设置」→「新建统筹会话 / 新建执行会话 / 新建独立审查」，分别查看对应页面与草稿隔离；在侧栏用箭头收起/展开 Bot 会话树。
7. 右键新 Bot →「暂停监听 / 恢复监听」；再「移除此 Bot」，确认侧栏、标签隐藏且旧 Bot 正常；点击侧栏「恢复 <名称>」，确认会话、草稿与配置回来。
8. 用同一隔离 `MIO_DEMO_PATH` 重启，确认新 Bot、身份、目录、监听状态、会话与草稿恢复。

## 验证

在 `apps/desktop` 下，Go 1.27.3，`PATH` 前置 `.local/node26`，`GOWORK=off CGO_ENABLED=0 GOFLAGS=-mod=readonly`：

```sh
gofmt -l .
go vet ./...
go test -count=1 ./...
go build -ldflags=-H=windowsgui -o "$TEMP/mio-desktop-133.exe" .
go mod verify
```

- 全量 `go test -count=1 ./...` 通过（含原有 18 页、tabs、shell、workspace、#129/#132/#135 回归）；`go vet ./...`、`go build` 通过。
- 新增 `page12_bot_test.go`：
  - `TestBotCreateChatSwitchAndEdit`：1440×900 真实控件完成新建（头像、名称、两个模拟目录、仅只读、关闭工作树、暂停监听、直接选 GPT-5/低）→ 立即进入独立主聊与正确模型/署名 → 发送消息与草稿 → 同页切回旧 Bot 草稿/消息/工具/历史互不串 → 右键编辑修改模型（更新主聊、保留会话显式覆盖、旧 Bot 与其他项目不变）。
  - `TestBotRolesManagementExpandRemoveRestore`：新建 Bot 主聊、键盘可达的展开/收起、从编辑表单新建统筹/执行/独立审查会话并进入 02/10/03 动态视图、各自草稿一致隔离、标签与侧栏身份、右键暂停/恢复、菜单新建统筹、移除后侧栏/标签隐藏与恢复行还原（草稿保留）。
  - `TestBotDynamicBackScreenshotAndPersistence`：动态会话浏览器「截屏发给对话」归属当前 Bot、Ctrl+K/Esc Back 保留会话/草稿/工具/选中标签、MIO 临时存储 Flush 后新 App 恢复路由/输入器/侧栏/目录/作者。
  - `TestBotCreateValidationNarrow`：390×480 下顶部创建空名称错误文本与编辑保存成功提示都在客户区内。
  - `TestP133Showcase`：1440×900 全窗原生渲染双 Bot 侧栏与新 Bot 主聊（`MIO_CAPTURE_133` 写图）。
- 原生脱敏截图：`docs/images/desktop/issue-133.png`（1440×900，全部合成数据；两 Bot 侧栏、动态主聊上下文、GPT-5/低输入器与本地模拟草稿）。
- 未验证项：未在真实 Windows 窗口人工点按/输入法与 390×480 实机复核；未安装或热更新正式环境；#132/#135 以外未来任务对 `App.CurrentSessionID` 与角色会话标题的复用未联测；模型停用下的真实供应商行为未涉及（仅本地标注与保留选择）。
- 回退：撤销本单提交（`page12*.go`、`shell_sidebar.go`、`tabs.go`、`composer.go`、`page02.go`、`page03.go`、`page05.go`、`page10.go`、`workspace_pane.go`、`workspace_store.go`、`shell.go`、`demo.go`、`schedule.go`、新增 `session_dynamic.go` 与 `page12_bot_test.go`、`apps/desktop/docs/新建项目Bot.md`、`docs/images/desktop/issue-133.png`）即可回到 #127/#129/#131/#132 合并后的基线；没有独立存储格式或真实数据迁移。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

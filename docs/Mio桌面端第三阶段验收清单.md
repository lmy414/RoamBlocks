# Mio Windows 第三阶段客户端接线验收清单

本清单由 #236 建立，记录第三阶段 Windows Go + MyGo 原生桌面客户端接入本机 `services/mio` 独立服务的授权边界、基线、接线范围、#208 至 #236 任务队列、八条实测流程、试用入口与当前状态。第一阶段 18 页的合并记录与未验收状态保留在[Mio Windows 18 页原生前端验收清单](Mio桌面端18页原生前端验收清单.md)，第二阶段本地交互原型的合并记录与未验收状态保留在[Mio Windows 第二阶段验收清单](Mio桌面端第二阶段验收清单.md)，本清单不替代第一、第二阶段验收。

**状态基线**：第三阶段以第二阶段收尾主线提交 `94c25a2`（PR #207，#151 文档交付）为起点，截至本清单编写时的主线基线为 `8b54e21`（已合入 #208、#209、#210、#211、#212、#213、#214 共 7 项）。其余队列任务（#215 至 #234）处于并行开发或待合入状态，#236 为本轮文档交付。

## 本期授权与边界

- **站长明确授权进入第三期**：站长试用第二期后，明确授权 Windows Go/MyGo 原生桌面端接入已完成的本机 `services/mio` API，并处理交互问题，优先尽快可用。
- **沿用第二期界面与控件**：继续沿用 v12 视觉风格和正式原生控件，不做 WebView，不另做一套独立界面。
- **数据归属与模式隔离**：真实模式下业务数据以 `services/mio` 为准，严禁将本地演示数据混入真实模式；未接线的页面或右栏面板只显示「尚未接入实时服务」占位，不回退到演示数据。显式 `-page 1..18`、`-capture`、测试二进制以及未配置 `MIO_PORT` / `MIO_TOKEN` 的启动继续保留第二阶段本地 Demo 与隔离回归。
- **本机运行限制**：原任务「只用模拟数据」的限制不再套用在第三阶段，本期允许本机接入已实现的 `services/mio` 服务与隔离原生运行时，但仍只监听 `127.0.0.1`，继续禁止正式安装、对外运行、热更新、远程访问与修改 Pi Roam 基座。
- **区分四类状态**：
  - **数据服务**：本机独立启动 `services/mio`，可读写项目、会话、草稿、消息、任务、记忆与计划；无运行时时消息进入 `queued` 持久排队。
  - **原生受控模型实测**：在隔离临时目录挂载隔离 Pi Roam 与受控本机模型完成端到端联测，不代表日常模型或正式窗口已验收。
  - **日常模型**：实际外部模型或日常工作流模型配置（如 `MIO_NATIVE_MODELS`），需另行授权与验证。
  - **站长验收**：需站长在真实 Windows 环境中亲自试用并确认，技术实测与文档记录均不代替站长验收。

## 接线范围与数据归属

| 模块 / 层面 | 负责方 | 核心边界与实现依据 |
| --- | --- | --- |
| 本机传输与契约 | `apps/desktop/internal/miosvc`（#208） | 仅直连 `127.0.0.1:<port>`，禁用代理与 3xx 重定向，不发 `Origin` / `X-Forwarded-For`，携带 `Authorization: Bearer <MIO_TOKEN>` 与 `Idempotency-Key`；支持 `GET /v1/contract`、`POST /v1/rpc`、`WS /v1/events` 与 `WS /v1/stream` |
| 启动器与生命周期 | `scripts/start-mio-desktop.cmd`、`scripts/mio-desktop-launcher.mjs`（#211） | 统一一键启动入口；支持自管启动 `services/mio/configured.mjs` 或连接外部已有服务（`MIO_PORT` + `MIO_TOKEN`）；校验 `dataDir` 与 `clientDir` 不重叠、锁文件保护（不含 `token`）、退出清理服务，并剥离服务端专用凭据后再启动 GUI |
| 客户端状态隔离 | `apps/desktop/live_client.go`、`apps/desktop/appearance.go`（#209、#210） | 客户端目录 `MIO_CLIENT_DIR`（默认 `%LOCALAPPDATA%\Mio\client` 或 `UserConfigDir/Mio/live`）保存 `live-state.json`（`lastSeq`、活动会话、未完成发送幂等记录）、`appearance.json` 与 `desktop-prefs.json`，与 `%AppData%\Mio\desktop-demo.json` 完全隔离 |
| 真实模式主聊与项目 | `apps/desktop/live_chat.go`、`apps/desktop/live_projects.go`（#209、#213） | 私人主聊与专题、串行草稿与 `Idempotency-Key` 发送、排队/停止/未知核对（`message.recover`）、事件补读去重；项目 Bot 创建/编辑/状态切换、多目录根与 11 项能力授权、四角色会话路由 |
| 外壳与视觉一致 | `apps/desktop/shell.go`、`apps/desktop/appearance.go`、`apps/desktop/gen_icon.go`（#210、#212、#214） | 启动、会话与各页统一明暗主题（默认跟随系统），右栏宽度拖动（`280..720px`）与持久化，Windows `.rsrc` 多尺寸应用图标 |

## 任务队列与当前状态（#208 至 #236）

以下范围覆盖第三阶段全部规划任务。截至主线 `8b54e21`，#208 至 #214 已合入主线并完成模块技术实测，其余任务待后续合入主线后补充实测与交付记录。

| Issue | 任务范围 | 对应模块 / 交付物 | 当前状态（截至 `8b54e21`） |
| --- | --- | --- | --- |
| [#208](https://github.com/lmy414/RoamBlocks/issues/208) | `feat(desktop): 接入本机 Mio v1 契约、RPC 与实时订阅` | `apps/desktop/internal/miosvc/`、[Mio服务客户端](../apps/desktop/docs/Mio服务客户端.md) | 已合入（`446460c`），技术实测通过，待站长验收 |
| [#209](https://github.com/lmy414/RoamBlocks/issues/209) | `feat(desktop): 打通本机主聊、草稿和会话恢复` | `apps/desktop/live_client.go`、`live_chat.go`、[实时主聊接入](../apps/desktop/docs/实时主聊接入.md) | 已合入（`c9d08fd`），技术实测通过，待站长验收 |
| [#210](https://github.com/lmy414/RoamBlocks/issues/210) | `fix(desktop): 统一启动、会话和各页面的明暗主题` | `apps/desktop/appearance.go`、[主题与显示偏好](../apps/desktop/docs/主题与显示偏好.md) | 已合入（`0f2922f`），技术实测通过，待站长验收 |
| [#211](https://github.com/lmy414/RoamBlocks/issues/211) | `feat(desktop): 提供 Windows 一键启动与本机服务生命周期管理` | `scripts/start-mio-desktop.cmd`、`scripts/mio-desktop-launcher.mjs`、[一键启动与服务管理](../apps/desktop/docs/一键启动与服务管理.md) | 已合入（`db46afa`），技术实测通过，待站长验收 |
| [#212](https://github.com/lmy414/RoamBlocks/issues/212) | `fix(desktop): 支持拖动分隔线调整右侧工具栏宽度` | `apps/desktop/shell.go`、`pane_resize_test.go`、[右栏宽度调整](../apps/desktop/docs/右栏宽度调整.md) | 已合入（`ff073f2`），技术实测通过，待站长验收 |
| [#213](https://github.com/lmy414/RoamBlocks/issues/213) | `feat(desktop): 连接项目 Bot、目录权限和项目会话` | `apps/desktop/live_projects.go`、[实时项目与会话](../apps/desktop/docs/实时项目与会话.md) | 已合入（`8b54e21`），技术实测通过，待站长验收 |
| [#214](https://github.com/lmy414/RoamBlocks/issues/214) | `fix(desktop): 为 Mio 可执行文件、任务栏和窗口提供应用图标` | `apps/desktop/gen_icon.go`、`rsrc_windows_*.syso`、[应用图标](../apps/desktop/docs/应用图标.md) | 已合入（`5a1915c`），技术实测通过，待站长验收 |
| [#215](https://github.com/lmy414/RoamBlocks/issues/215) | `fix(desktop): 由 Mio 绘制跟随主题的 Windows 标题栏` | 自绘标题栏与窗口控件 | 规划 / 并行开发中（未合入当前基线） |
| [#216](https://github.com/lmy414/RoamBlocks/issues/216) | `feat(desktop): 接入交办、看板、进度与审查返工验收` | 实时交办、看板详情、审查与返工 | 规划 / 并行开发中（未合入当前基线） |
| [#219](https://github.com/lmy414/RoamBlocks/issues/219) | `feat(desktop): 接入记忆与定时计划的来源和回传` | 实时记忆与定时计划 | 规划 / 并行开发中（未合入当前基线） |
| [#220](https://github.com/lmy414/RoamBlocks/issues/220) | `feat(desktop): 连接通知、审批与版本回执` | 实时通知中心、审批与本机版本回执 | 规划 / 并行开发中（未合入当前基线） |
| [#221](https://github.com/lmy414/RoamBlocks/issues/221) | `feat(desktop): 连接模型设置、服务用量与预算` | 实时模型目录/覆盖、用量与预算策略 | 规划 / 并行开发中（未合入当前基线） |
| [#224](https://github.com/lmy414/RoamBlocks/issues/224) | `feat(desktop): 接入受限终端与输出回放` | 右栏终端 `/v1/stream` 订阅与回放 | 规划 / 并行开发中（未合入当前基线） |
| [#225](https://github.com/lmy414/RoamBlocks/issues/225) | `feat(desktop): 接入浏览器实时画面、视口和操作` | 右栏浏览器 `/v1/stream` 帧与操作 | 规划 / 并行开发中（未合入当前基线） |
| [#226](https://github.com/lmy414/RoamBlocks/issues/226) | `feat(desktop): 接入会话附件和消息操作` | 实时附件上传读取、编辑/隐藏/重试/停止 | 规划 / 并行开发中（未合入当前基线） |
| [#227](https://github.com/lmy414/RoamBlocks/issues/227) | `feat(desktop): 接入项目文件浏览、差异与受控编辑` | 右栏项目文件树、Diff 与版本化写入 | 规划 / 并行开发中（未合入当前基线） |
| [#230](https://github.com/lmy414/RoamBlocks/issues/230) | `feat(desktop): 接入节点监听、任务来源与交付凭据` | 实时节点监听、来源去重与交付核验 | 规划 / 并行开发中（未合入当前基线） |
| [#231](https://github.com/lmy414/RoamBlocks/issues/231) | `feat(desktop): 服务模式的全局搜索和历史定位` | 真实模式命令面板与全局搜索定位 | 规划 / 并行开发中（未合入当前基线） |
| [#233](https://github.com/lmy414/RoamBlocks/issues/233) | `fix(desktop): 从项目会话点击顶部 Mio 正确切回私人主聊` | 侧栏顶部 Mio 按钮切回私人主聊修复 | 规划 / 并行开发中（未合入当前基线） |
| [#234](https://github.com/lmy414/RoamBlocks/issues/234) | `fix(guard): 补齐临时目录与工程依赖绝对路径检查` | 门禁脚本检查增强 | 规划 / 并行开发中（未合入当前基线） |
| [#236](https://github.com/lmy414/RoamBlocks/issues/236) | `docs(desktop): 记录第三阶段客户端接线与本机试用步骤` | 第三阶段验收清单、试用指南与核心文档同步 | 本次文档交付 |

## 八条实测流程（客户端接线对应）

以下八条流程沿用[第二阶段验收清单](Mio桌面端第二阶段验收清单.md#八条验收流程)与[服务端前端接线说明](../services/mio/acceptance/README.md#八条流程)，明确每条流程在第三阶段对应的数据服务接口、桌面模块与当前已接线范围：

| 流程 | 场景 | 对应服务接口 | 对应桌面模块与当前状态（截至 `8b54e21`） |
| --- | --- | --- | --- |
| 1 | 新建项目进入对话、暂停监听并重启恢复 | `project.create`、`project.update`、`project.state`、`session.list`、`message.send` | #209 + #213 已接入；已支持隔离 Node 服务实测，项目、会话与消息重启可恢复 |
| 2 | 日常聊天不建单与显式交办后台执行 | `message.send`、`task.assign`、`task.progress` | #209 已接通主聊发送；#216 交办与进度回报待合入 |
| 3 | 查看项目文件差异、独立审查退回原线程返工与验收 | `workspace.files.diff`、`task.review`、`task.rework`、`task.accept` | #216（审查返工验收）与 #227（文件浏览与差异）待合入 |
| 4 | 多会话并行保留草稿与独立工具现场 | `draft.save`、`draft.get`、`workspace.browser.frames`、`workspace.terminal.output` | #209 + #213 已支持多会话与草稿隔离；#224（终端）与 #225（浏览器）待合入 |
| 5 | 从聊天确认记忆、创建定时计划与执行回传 | `memory.add`、`memory.change`、`plan.create`、`plan.runs` | #219（记忆与定时计划）待合入 |
| 6 | 模型目录继承、单会话覆盖与预算提醒 | `model.catalog`、`model.set`、`model.effective`、`budget.set`、`notification.list` | #221（模型与预算）与 #220（通知）待合入 |
| 7 | 断线保留草稿、重连去重与未知结果核对 | `service.status`、`events.read`、`message.send`、`message.recover` | #208 + #209 已接入并完成离线排队、幂等重试、`uncertain` 核对与事件补读去重实测 |
| 8 | 通知定位、审批通过与本机版本回执/回退 | `approval.decide`、`release.request`、`release.reconcile`、`delivery.verify` | #220（通知、审批与版本回执）与 #230（交付凭据）待合入 |

## 试用入口与边界

- **本机启动与配置**：详细参数、环境变量、`Start-Mio.cmd` / `scripts/start-mio-desktop.cmd`、`MIO_CONFIG`、运行时授权与恢复/退回步骤见[第三阶段试用指南](../apps/desktop/docs/第三阶段试用指南.md)。
- **演示模式保留**：显式 `-page 1..18`、`-capture out.png` 或未设置 `MIO_PORT`/`MIO_TOKEN` 的启动仍运行第二阶段本地 Demo，试用步骤见[第二阶段试用指南](../apps/desktop/docs/试用指南.md)。
- **状态口径**：本清单只记录已核对的接口、参数与截至 `8b54e21` 的合入状态；尚未合入的模块不预写「已通过」或「已验收」。所有已合入功能仍待站长在真实 Windows 环境试用验收。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

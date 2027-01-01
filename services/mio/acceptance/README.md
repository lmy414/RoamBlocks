# Mio 前端接线与隔离验收

本篇保存独立服务与隔离客户端的验收记录。正式 Windows 接线与试用范围见[第三阶段验收清单](../../../docs/Mio桌面端第三阶段验收清单.md)。

独立客户端只需连接 Mio 服务。当前接口见[接口清单](../API.md)和[机器契约](../api.v1.json)。每次启动用 `GET /v1/contract` 确认加载的模块。运行时和工作现场可用性由 `service.status` 返回。所有连接使用 `127.0.0.1`。

## 最短启动

在项目根目录用 PowerShell 启动。先按[服务说明](../README.md)准备 Node.js 26 和锁文件依赖。下面的命令创建新的隔离数据目录。通过本机受控方式将同一服务凭据交给客户端。

```powershell
cd services/mio
$data = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
$env:MIO_TOKEN = node -p "require('node:crypto').randomBytes(32).toString('hex')"
node cli.mjs $data.FullName
```

默认启动不连接模型，也不加载工作现场。控制台输出端口表示 HTTP 服务已监听。按以下顺序接入。

1. 用 `127.0.0.1:<端口>` 直连。HTTP 和 WebSocket 握手均携带 `Authorization: Bearer <MIO_TOKEN 的值>`。Host 必须与连接地址和端口一致。省略 `Origin` 和转发头。
2. 调用 `GET /v1/contract`，读取 `result` 中的接口。再用 `POST /v1/rpc` 调用 `service.status`。默认 `available:false`、`workspace:false`、`attachments.runtime:null`。连接原生运行时后用 `model.catalog` 查看模型。
3. 用 `session.list` 查私人主聊 `main`，再用 `message.list` 读取历史。项目调用在请求顶层传 `projectId`，再查该项目的主聊编号。
4. 发送时为 `message.send` 设置 `Idempotency-Key`。同一请求重试只复用原编号和参数。读取请求不传该头。用返回的消息编号调用 `message.get`。离线时显示排队，明确失败时显示 `failureCode`，未知结果用 `message.recover` 查原请求。
5. 用 `/v1/events` 订阅业务事件。断线后先读状态，再用 `events.read` 补读。按[首帧与重连示例](../README.md#websocket-订阅与重连)续订，终端和浏览器各用独立的 `/v1/stream` 连接。

### 启用模型和工具

先用 `project.create` 取得项目编号。由本机管理员配置[服务入口](../README.md)的第二个参数并重启同一数据目录。用 `project.update` 提交当前 `revision` 和 `changes`，设置项目根及权限。

- [原生运行时](../runtime/README.md)使用隔离 Pi、桥接插件和 `runtime` 配置。服务持有 `MIO_PI_TOKEN`，Pi 和服务共享 `MIO_BRIDGE_KEY`。客户端只使用 `MIO_TOKEN`。
- [工作现场](../workspace/README.md)需要 `workspace:true` 和 `trustedRoots`。文件、终端和浏览器按项目授权。实际工具还需配置 `terminal.executable`、`terminal.projects`、`browser.executable` 和 `browser.origins`。授权变更后重新读取 `workspace.roots` 和工具状态。

## 八条流程

这组独立客户端联测借用[第二阶段验收清单](../../../docs/Mio桌面端第二阶段验收清单.md#八条验收流程)组织测试场景，经 HTTP 和 WebSocket 调用另一进程中的 Mio 服务。服务端使用受控 Agent，工作现场测试使用临时文件、无头 Chromium 和 Windows ConPTY。这组结果不覆盖第二阶段离线 Demo 的界面试用，也不代替 Windows 正式应用验收。

| 场景 | 从客户端调用 | 隔离结果 |
| --- | --- | --- |
| 新建项目 | `project.create`、`session.list`、`message.send` | 重启后项目只出现一次，原会话编号与消息保留 |
| 会话发送与任务 RPC | `message.send`、`task.assign`、`task.progress` | 普通聊天不建单。客户端单独建单后，两处查询返回同一任务进度及证据索引 |
| 差异与返工 | `workspace.files.diff`、`task.review`、`task.rework`、`task.accept` | 原执行会话、分支和工作树一致，第二轮复审通过后验收 |
| 多会话与工具 | `draft.save`、`draft.get`、`workspace.browser.frames`、`workspace.terminal.output` | 两份草稿独立，浏览器和终端各有一条订阅，收到 JPEG 和控制台输出 |
| 记忆和计划 | `memory.add`、`memory.change`、`plan.create`、`plan.runs` | 测试分别调用记忆和计划接口。一次性计划回传原专题，重启只有一次记录 |
| 模型和预算 | `model.set`、`model.effective`、`budget.set`、`notification.list` | 全局、项目和会话覆盖依次生效，阈值触发通知 |
| 重连 | `service.status`、`events.read`、`message.send` | 复用原编号只有一条发送和一条回复，草稿仍在 |
| 升级与回退 | `release.request`、`approval.decide`、`release.reconcile` | 独立目录回执先失败，再成功，最后回退。原任务、草稿和项目文件仍在 |

`task.progress` 只返回状态和依据索引。客户端按 `stepId` 定位 `task.steps`。同一问题的各条反馈从 `watch.sources` 读取。交付核实和回访证据从 `delivery.list` 查询。只在站长验收后显示结案。

## 复测

在 `services/mio` 目录运行以下命令。配置 `MIO_BROWSER` 和 `MIO_TERMINAL` 的本机绝对路径后，第 4 条会打开真实工具。缺少配置时只查草稿。工具构建步骤见[工作现场](../workspace/README.md)。

```powershell
node --test acceptance/client.test.mjs
node contract.mjs --check
npm test
```

历史复测使用[整合提交](https://github.com/lmy414/RoamBlocks/commit/470c06669569770acd7d7a25f7d5e91ddbe3d211)，主服务 41 组、工作现场 8 组均通过，无跳过。独立客户端的 8 条流程全部通过。测试报告另计 1 个外层测试。

在该提交上，完整加载时 `GET /v1/contract` 的 `result` 与[当时的机器契约](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/api.v1.json)一致。102 个 RPC 和 2 个工作现场订阅均有[同提交的成功调用记录](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/api-evidence.json)。44 种业务事件按[同提交的接口清单](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/API.md)单独统计。实测业务事件就绪、补读、重复首帧断开，以及终端输出和浏览器 JPEG 订阅。

受控模型按任务轮次返回固定结论，版本切换由独立临时目录中的受控回执验证。这组接口联测未验证正式界面的工具切换、滚动位置和显示。

在 `services/mio/workspace` 目录另行运行 `node --test --test-concurrency=1`，核对文件、终端、浏览器与授权。主服务的 `npm test` 单独核验调用证据。

### Pi 原生联测

同一整合提交的原生复测共 9 组，全部通过，无失败和跳过。普通运行时 4 组，隔离 Pi 4 组，独立 CLI 1 组耗时 41.0 秒。桥接插件类型检查通过，临时 Pi 实际加载服务端和工作进程插件。

在 `services/mio` 目录执行。将 `MIO_TEST_PI` 指向本机 Pi 发行包根目录。缺少该变量时原生测试会跳过。各测试单独运行。

```powershell
node --test runtime/runtime.test.mjs
node --test runtime/isolated.test.mjs
node --test acceptance/pi.test.mjs
```

[原生隔离入口](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/runtime/isolated.test.mjs)使用 Pi 的 `testing.testServer`、临时所有者和受控本机模型。独立客户端通过 `cli.mjs` 启动服务。模型经本机 SSE 返回工具调用和审查结果。原生 Pi 负责会话和执行，Mio 负责申请、进度及账本。

原生联测核对私人聊天、原生提交、双轮审查、原工作树返工、任务进度查询、WebSocket 事件和重启恢复。只有临时仓库的 `sample.md` 获准写入。两次提交后，该文件为 `fixed`，原仓库仍为 `before`，受保护文件仍为 `protected`。两轮审查和执行使用三个不同的原生会话。

[续聊测试](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/runtime/isolated.test.mjs#L341-L367)检查模型请求中的附件正文和任务进度标识。重启后核对原请求，模型调用总数仍为 1。模拟附件上传返回 HTTP 503 时，模型调用为 0，重试后为 1。取消后恢复返回 `null`，调用次数不变。

独立 CLI 联测另在临时副本中观察模型输入。同一会话续聊时，最新输入包含只读任务编号、步骤编号、轮次、`acceptance` 状态和 `pass` 结论。这些字段由临时观测逐项核对。常驻续聊测试检查进度标识和附件正文，独立 CLI 测试另查任务状态、轮次和审查结论。临时副本已清理。

该记录只验证接口、受控执行和恢复。模型收到任务快照，不证明模型理解了进度。客户端直接调用 `task.assign` 或 `plan.create`，也不证明聊天助手会办理这些操作。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

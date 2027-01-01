# Mio 独立服务

本机客户端通过 HTTP 读写业务数据，通过 WebSocket 接收变更。服务独立保存项目、会话、草稿、附件、任务、记忆和计划。默认启动只提供本地数据服务。未配置原生运行时或连接暂时中断时，消息以 `queued` 状态留在原会话，等待运行时可用。站长可继续查看历史、管理项目或取消排队。

Windows 正式应用启动本机 Mio 服务和托管 Pi，入口与使用范围见[第三阶段试用指南](../../apps/desktop/docs/第三阶段试用指南.md)。下面的手工启动用于独立开发和隔离验证。

## 隔离启动

使用 Node.js 26.15.1 和本包锁文件。开发环境可用已备好的 `ws` 依赖。干净检出先在本目录按锁文件准备依赖，再运行测试。

```bash
cd services/mio
npm ci --ignore-scripts
npm ci --prefix workspace --ignore-scripts
npm test
node contract.mjs --check
```

在独立临时目录启动。以下示例使用 Bash，凭据只留在当前进程的环境中。

```bash
data=$(mktemp -d)
export MIO_TOKEN=$(node -p "require('node:crypto').randomBytes(32).toString('hex')")
node cli.mjs "$data"
```

隔离客户端连接控制台打印的端口。HTTP 和 WebSocket 握手使用 `Host: 127.0.0.1:<端口>` 和 `Authorization: Bearer <MIO_TOKEN 的值>`。使用本机直连，省略 `Origin` 和转发头。服务会拒绝 `localhost`、带 `Origin` 或 `X-Forwarded-For` 的请求。凭据只交给本机服务和客户端。Windows 启动步骤见[接线说明](acceptance/README.md)。

客户端先读 `GET /v1/contract`，再调用 `service.status`。以 `available` 判断运行时连接，以 `workspace` 判断工作现场是否加载。运行时可用后调用 `model.catalog` 查看可选模型，再用 `model.effective` 核对会话配置。服务能响应请求时，模型仍可能离线。

新建数据目录且未启用运行时和工具时，`service.status` 的成功响应如下。后续操作会改变游标。

```json
{
  "result": {
    "available": false,
    "reason": "运行时未连接",
    "workspace": false,
    "cursor": 1,
    "attachments": {
      "storage": {"maxFiles":20,"maxFileBytes":4194304,"maxTotalBytes":4194304},
      "runtime": null
    }
  }
}
```

### 服务配置

[独立启动入口](https://github.com/lmy414/RoamBlocks/blob/5e2a8d4/services/mio/cli.mjs#L9-L65) 的配置解析移入 `configured.mjs`。CLI 和托管入口共用 `startConfigured(dir, configFile)`。第二个参数可传服务端 JSON 配置文件路径。只加载本仓库固定模块。下列配置启用工作现场文件接口，`trustedRoots` 填站长指定的现有绝对路径。

```json
{"port":0,"workspace":true,"trustedRoots":[]}
```

先用 `project.create` 建项目，取得返回的 `id`。用 `project.update` 指定项目自己的根和权限。根与服务数据、配置文件、版本回执目录、程序及其他项目目录不能重叠。若需终端和浏览器，按[工作现场说明](workspace/README.md)构建受限终端，在配置文件补上以下字段并重启。可执行程序由本机管理员指定，地址按项目绑定。

```json
{
  "terminal":{"executable":"<绝对路径>","projects":["<项目编号>"]},
  "browser":{"executable":"<绝对路径>","origins":{"<项目编号>":["http://127.0.0.1:5173"]}}
}
```

客户端再按项目分别授予 `workspace.terminal` 或 `workspace.browser`。文件读写权限为 `workspace.files.read` 和 `workspace.files.write`。移除授权或暂停项目时，服务关闭相关订阅，释放工具进程。

### 原生会话与模型

按[原生运行时说明](runtime/README.md)准备适配器锁文件依赖，在隔离 Pi Roam 1.11.0 实例加载桥接插件。服务通过 `MIO_PI_TOKEN` 连接 Pi，Pi 和服务共享 `MIO_BRIDGE_KEY`。由本机管理员配置身份，客户端只需要服务身份 `MIO_TOKEN`。

在服务配置中加入 `runtime`，指定 `piRoot`、`dataDir`、`dir`、`origin` 和 `owner`。项目任务还需在 `runtime.projects` 中按项目编号限定仓库和文件。原生权限取服务授权与运行时配置的交集。可选托管入口由 `MIO_BRIDGE_START` 显式启用，使用固定端口。模型范围由 Pi 配置和 `MIO_NATIVE_MODELS` 控制。

Windows 的托管入口由 `scripts/mio-desktop-launcher.mjs` 和 `scripts/mio-desktop-pi.mjs` 配置。前面的手工配置适用于独立运行，不能代替正式桌面的启动方式。

连接暂时失败时，独立服务继续运行并重试连接。恢复后自动处理合法的排队项。投递结果未知时只核对原请求。

`runtime/index.mjs` 只给执行和审查请求传入授权文件。桥接插件的 `worker.ts` 按本轮授权过滤模型工具。日常主聊的工具列表为空。执行和审查只能用获准的 `mio_list`、`mio_read`，仅可写执行轮可用 `mio_replace`。

`project.create`、`task.assign`、`plan.create` 和 `memory.add` 是客户端 RPC，未作为主聊模型工具暴露。工作现场的浏览器、终端和文件也是单独的客户端接口。按钮可用或 RPC 联测通过，不能证明主聊会代站长操作。

### 附件与投递状态

`service.status` 返回 `attachments.storage` 和 `attachments.runtime`。存储层按会话保留普通附件，单件和同一草稿合计上限为 4 MiB，最多 20 件。运行时限制未声明时，`runtime` 为 `null`。客户端按当前适配器返回的能力提示用户。

[原生附件校验](https://github.com/lmy414/RoamBlocks/blob/470c06669569770acd7d7a25f7d5e91ddbe3d211/services/mio/runtime/pi.mjs#L27-L65) 提供 `attachmentLimits` 和 `validateAttachments`。CLI 直接传递适配器的限制和验证函数，离线时也能预检。原生提及支持非空 UTF-8 文本、Markdown、CSV 和 JSON。每件最多 2,000 行，文件名最多 128 个字符。文件数为 `n` 时，单件字节上限为 `min(maxBytesPerItem, floor(maxBytesTotal / n))`。当前单件上限为 51,200 字节，总量上限为 204,800 字节。

发送前校验失败时，HTTP 返回错误，草稿和附件保留。发送已排队后，若适配器确认提交前拒绝，消息变为 `failed`，客户端读取 `failureCode` 和 `reason`。服务仅在空草稿仍是本次发送产生的版本时恢复原内容。用户已修改或清空草稿时，可从原消息找回附件。调整后由用户重新发送。结果未知时保留 `uncertain`，只允许 `message.recover` 核对原请求。

运行 `node --test cli.test.mjs` 核对共享工厂与授权边界。运行 `node --test preflight.test.mjs` 验证离线预检、草稿版本、模型不可用、拒绝和重启。主服务独立测试使用受控适配器，隔离 Pi 联测验证了 PDF 拒绝和文本投递。

## 接口入口

`npm test` 从集成测试收集成功调用的方法和用例名称，双向核对契约和[实测记录](api-evidence.json)。受控工作现场替身的专用接口不计入证据。配置 `MIO_TERMINAL` 和 `MIO_BROWSER` 后运行 `node verify-api.mjs --record` 更新完整记录。普通 CI 验证可执行的接口，缺少本机工具时跳过其专用测试。


[中文接口清单](API.md)列出各接口、权限、事件、错误和验证状态。[机器契约](api.v1.json)包含全部内置接口和工作现场。开启 `workspace` 时，`GET /v1/contract` 与静态文件一致。关闭时省略 `workspace.*` 和现场订阅。`search.files` 仍在主服务注册，缺少现场时返回 `UNAVAILABLE`。HTTP 统一调用 `POST /v1/rpc`，请求体为 JSON。写操作须提供 `Idempotency-Key`，同一次请求始终使用原编号和原参数。

```json
{"method":"message.list","params":{"sessionId":"main","limit":20}}
```

项目方法额外传顶层 `projectId`。列表分页把上页的 `next` 传给 `after`。

当前方法和成功调用记录分别见静态契约与 `api-evidence.json`。业务事件类型见 `websocket.events.event.properties.type.enum`，按类型查阅[接口清单](API.md)。

以下是私人主聊的发送请求。写操作同时携带 `Idempotency-Key`。

```json
{"method":"message.send","params":{"sessionId":"main","text":"你好"}}
```

### 最短接线示例

在第二个终端用 `MIO_TOKEN` 和 `MIO_PORT` 分别设置同一凭据和服务打印的端口。以下示例用 Node 原生 HTTP 客户端，首次发送和断线重试复用同一个编号。

```js
const url = "http://127.0.0.1:" + process.env.MIO_PORT
const auth = {authorization:"Bearer " + process.env.MIO_TOKEN}
async function rpc(method, params, key, projectId) {
  const headers = {...auth, "content-type":"application/json"}
  if (key) headers["idempotency-key"] = key
  const response = await fetch(url + "/v1/rpc", {
    method:"POST", headers, body:JSON.stringify({method,params,projectId})
  })
  const data = await response.json()
  if (data.error) throw new Error(data.error.code)
  return data.result
}
const contract = await (await fetch(url + "/v1/contract", {headers:auth})).json()
if (contract.result?.version !== 1) throw new Error("请检查服务身份和接口版本")
const status = await rpc("service.status", {})
const sessions = await rpc("session.list", {})
const sessionId = sessions.items.find(s => s.id === "main").id
const params = {sessionId, text:"你好"}
const requestId = crypto.randomUUID()
const message = await rpc("message.send", params, requestId)
const current = await rpc("message.get", {sessionId,id:message.id})
console.log(status.available, current.state)
```

成功响应为 `{"result":...}`，失败为 `{"error":{"code":"...","message":"..."}}`。HTTP 请求体上限 8 MiB，WebSocket 单帧上限 4 MiB。读取请求不传幂等编号。写请求同号改参返回 `CONFLICT`。临时工具操作只保存摘要，重放时先核对现场，不自动再执行。

消息或任务处于 `uncertain` 时，分别调用 `message.recover` 或 `task.resume` 核对原请求。结果仍未知时继续显示待核实。任务处于 `queued` 或 `reviewQueued` 时，`task.resume` 会恢复排队，可能启动执行或审查。只想查看状态时调用 `task.get`。

### WebSocket 订阅与重连

客户端在每条连接握手后 10 秒内发送唯一一条 JSON 文本首帧。订阅新资源时另开连接。仅 `/v1/events` 先返回 `{"ready":true,"cursor":0}`，随后按全局序号推送 `{"event":...}`。首次连接发送 `{"after":0}`。每次应用事件后保存 `event.seq`，按服务和数据库分别记录游标。

断线后先读取当前业务状态，再调用 `events.read` 补读。以下请求从已应用的第 25 条之后开始。

```json
{"method":"events.read","params":{"after":25,"limit":50}}
```

按序应用 `result.items`。若 `result.more` 为真，用 `result.cursor` 继续补读。重新连接 `/v1/events` 时，将最后已应用的序号作为 `after`。例如已处理到第 30 条时发送 `{"after":30}`。

`/v1/stream` 直接推送 `{"event":...}`。每条连接只订阅一个项目资源。以下示例将 `projectId` 和 `params.id` 换成实际编号。

终端首帧使用 `workspace.terminal.open` 返回的终端编号。首次订阅从 0 开始，重连时传上一条已处理的终端输出序号。收到 `gap` 时重置终端视图。

```json
{"method":"workspace.terminal.output","projectId":"project-1","params":{"id":"terminal-1","after":0}}
```

浏览器首帧使用 `workspace.browser.open` 返回的标签编号。重连时重新订阅原标签，每张完整 JPEG 替换上一张画面。

```json
{"method":"workspace.browser.frames","projectId":"project-1","params":{"id":"tab-1"}}
```

### 退出与回退

停掉本机服务后备份独立数据目录。回到上一个候选时先核对数据库版本，使用与该候选对应的备份副本。不得覆盖现有库。当前版本遇到未知数据库格式会停止启动。工作现场运行中的浏览器和终端随服务关闭，已完成的文件修改保留。回退前保留原配置、授权和未完成的请求编号。

## 实现依据

| 本地入口 | 固定源码和适配 |
| --- | --- |
| `store.mjs`、`gateway.mjs` | [Ledger.change 与 accept](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/ledger.ts#L360-L532) 在写锁内核验身份和请求。沿用 SQLite 事务，改用独立记录和摘要。业务写入、事件和回执一起提交。 |
| `chat.mjs`、`projects.mjs`、`runtime.ts` | [原委托与回报](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/ledger.ts#L530-L621) 只在明确交办时建单。复用 `clean`，将私人主聊、专题及项目会话分别保存。项目角色分工按 #163，离线存储按 #167。 |
| `server.mjs`、`contract.mjs` | [ws 8.23.2 握手入口](https://github.com/websockets/ws/blob/8.23.2/lib/websocket-server.js#L236-L294) 核对升级请求。使用 MIT 依赖原包和附带许可，另加本机地址、身份、消息上限和事件游标校验。 |
| `fixture.mjs`、`gateway.test.mjs`、CI | [隔离就绪复盘](../../postmortem/012-isolated-readiness.md) 和 [存储失败复盘](../../postmortem/014-workspace-reset-integrity.md) 提醒区分启动与就绪、保留原档。测试等待实际监听，使用临时数据库并重启原服务。CI 复用仓库 Node 版本，单独检查服务锁文件和契约。 |
| `runner.mjs`、`tasks.mjs`、`runtime.test.mjs` | [原生绑定和交付回报](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/ledger.ts#L480-L499) 与 [结算](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/ledger.ts#L829-L878) 按原身份和轮次核对。独立服务只写一份任务状态，适配器返回原生绑定、证据和独立审查结论。未知投递只查原请求。 |
| `models.mjs` | 直接复用 [selectSetting](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/plugins/roamblocks-home/roles.ts#L244-L262) 和 [UsageStore](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/usage.ts#L727-L866)。服务把微单位报价转换为原账本金额，按调用编号去重。费用缺失标为未知。 |
| `memory.mjs` | [记忆授权和候选处理](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/plugins/roamblocks-home/memory.ts#L408-L463) 由站长控制共享和确认。复用 `preferenceKey` 去重，改按会话授权，保存版本和原消息索引。 |
| `plans.mjs`、`plans.test.mjs` | [长期计划定义](../../docs/Mio.md#谁决定长期计划) 区分单次调整与修改周期。[原型存储](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/apps/desktop/schedule.go#L83-L112) 保存下次运行索引。独立服务改用时间戳，触发、回传和后续时间在同一事务内提交。 |
| `operations.mjs`、`watch.mjs`、`search.mjs` | [事件身份](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/github-loop/events.mjs#L43-L56) 以摘要识别重复交付。[事件处理](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/github-loop/flow.mjs#L337-L443) 先核验授权。服务按项目、节点、来源去重，按问题合单。目录事件只记录变化，不读取文件正文。搜索只读当前账本。 |
| `operations.test.mjs` | [版本切换](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/scripts/release.mjs#L464-L510) 要求目标匹配，执行现场空闲。[回执核对](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/github-loop/publish.mjs#L47-L66) 校验实际版本。独立服务只向受控接入点提交审批编号并核对回执。 |
| `release.mjs`、`receipt.mjs` 和 `release.test.mjs` | [版本切换目标检查](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/scripts/release.mjs#L464-L490) 和 [激活回执](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/github-loop/publish.mjs#L47-L66) 要求来源和状态一致。交接改为可信目录中的独立请求与回执。未确认时保留待核实状态。 |
| `integration.test.mjs`、`api-list.mjs` 和 `contract.mjs` | [工作现场契约](https://github.com/lmy414/RoamBlocks/blob/c46cf48/services/mio/workspace/contract.mjs#L79-L150) 定义文件、终端及浏览器接口。主服务从相同定义生成完整契约，加载后经 HTTP 比对。 |
| `cli.mjs`、`connect.mjs` 和 `cli.test.mjs` | [原协调服务](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/coordinator/service.ts#L24-L81) 分开创建账本和原生会话。独立服务使用固定入口，异步建立连接。进程测试核对重启、离线和启动失败释放。 |

运行 `node --test operations.test.mjs` 验证目录监听、重复事件、审批、预算通知和版本回退。用临时目录和受控版本状态验证，未执行安装或激活。

### 本机版本交接

以下是服务的可选回执契约。Windows 正式安装、更新和回退另走[安装器契约](../../apps/desktop/docs/Windows安装与版本切换.md)。

配置文件可指定 `release.directory` 和 `release.manifests`。前者是服务端专用绝对路径，后者以版本号为键，值为同目录 `<版本>.manifest.json` 的 SHA-256 摘要。执行方维护 `state.json`，字段为 `current`、`previous` 和 `next`。未准备的目标用 `null`。

站长批准后，服务只创建一次 `<审批编号>.request.json`。独立执行方核实来源和目标，完成操作并更新实际状态，再由本机受信任的执行方调用下列工具。

```bash
node receipt.mjs "$config" "$approvalId" success
```

失败且原版本保留时使用 `failed`。客户端随后调用 `release.reconcile`，带原审批编号和最新记录修订号。没有回执时继续等待，禁止换编号重试。运行 `node --test release.test.mjs` 可在空目录验证交接、回执冲突和保留原版本。

### 交付和回访

[现有工程循环](https://github.com/lmy414/RoamBlocks/blob/bdd40f9/github-loop/flow.mjs#L882-L934) 将核验请求绑定到审查和交付证据。这里的 `delivery.mjs` 用任务、轮次、提交、证据摘要和项目授权版本定位同一次核验，按 `watch.sources` 保留各节点的来源。项目暂停或授权变化时旧请求不能继续使用。

项目须开启三个循环并授予 `watch`、`review` 和 `deliver`。配置 `release: "manual"` 时，站长调用 `delivery.request`，传任务 `id`、`revision` 和 `mode: "deliver"`。选择 `publish` 需额外授权。配置 `reviewed` 时，审查通过后自动准备交付核验请求。两种模式都只准备请求。

在服务端配置 `delivery: {"directory":"<可信目录>","projects":["<项目编号>"]}`。独立核验方读取 `delivery.list` 返回的请求，在配置目录写入 `<请求编号>.delivery.json`，不得由客户端提交回执正文。成功回执示例中的编号和摘要必须取自同一申请。

```json
{
  "id":"<请求编号>","projectId":"<项目编号>","taskId":"<任务编号>",
  "round":2,"proof":"<请求摘要>","mode":"deliver","outcome":"verified",
  "verifiedBy":"listener","version":"<实际版本>","evidence":"核对原题",
  "before":"修复前失败","after":"修复后通过","regression":"同一检查通过"
}
```

调用 `delivery.verify`，传申请 `id` 和 `revision`。服务核对回执和当前授权。缺少回执时保留待核实，失败时通知统筹。站长核对结果后再调用 `task.accept`。关联反馈或启用交付的任务须先核实交付。

每条来源独立回访。项目要有 `followup` 权限，原节点要启用 `reply`。验收后调用 `delivery.followup`，传来源记录 `id` 和 `revision`。回访回执的 `mode` 为 `followup`，`verifiedBy` 为 `planner`。失败只重试该来源，已验收任务不会重新执行。服务不发送外部消息。

运行 `node --test delivery.test.mjs` 验证来源去重、授权、回执核验和失败重试。受控执行方在隔离目录写回执，未执行发布或对外回访。

### 任务和记忆

客户端调用 `task.progress` 时，传入主聊的 `sessionId` 和 `taskId`。项目主聊另传顶层 `projectId`。响应的 `stepId` 指向 `task.steps` 的记录。站长能从任务详情读取执行和审查证据。

每次进度变化，服务在同一事务中向交办会话和项目主聊写入阶段、轮次、阻塞原因和依据编号。两个入口相同时只回传一次。普通聊天可读取最近 20 项进度，专题只读取自己交办的任务。进度摘要不包含执行和审查正文。运行时恢复只查询原请求身份。

[原账本回报](https://github.com/lmy414/RoamBlocks/blob/bdd40f9/services/mio/tasks.mjs#L443-L488) 在工作会话内保存审查依据。新增的 `reportProgress` 和 `progressFor` 沿用原步骤编号。运行 `node --test progress.test.mjs` 验证回传、去重、隔离和重启。

项目默认手动审查。设置 `reviewMode: "automatic"` 并开启开发、复盘和审查权限后，执行回报自动进入独立审查。审查退回时按 `maxReworks` 限次返工，最多 3 次。超出后等待站长决定。暂停和预算仍在每轮执行前核验。

遗忘移除记忆本身、历史版本和对应缓存。原聊天、原生运行时历史和已生成的回答仍按各自的权限保存。恢复时只查询原请求身份，不重新注入记忆或历史。

每轮独立审查都使用新会话，长期审查角色只保留回报。写任务的审查必须核对原工作树、分支和提交。站长从 `task.board` 查询全局进度，可按私人主聊、项目主聊或执行会话定位同一任务。任务仅在首次执行前可编辑，重开沿用原执行身份。

运行 `node --test plans.test.mjs` 验证记忆授权、当次改期、周期恢复和执行回传。运行 `node --test runtime.test.mjs` 核对独立审查、返工、暂停、重启查证、模型覆盖和预算。原生 Pi 联测方法和受控模型见[验收记录](acceptance/README.md)。

运行 `node --test gateway.test.mjs` 验证项目权限、重发、重启、事件补读和工作现场撤权。工作现场还需运行 `node --test integration.test.mjs`。配置 `MIO_TERMINAL` 和 `MIO_BROWSER` 后，验证真实终端和浏览器流。缺少程序路径时跳过流测试。

### 并发复测

首次并行运行工作现场独立测试时，Chromium 连续帧测试在 CDP 回执处返回 `UNAVAILABLE`。单独复测和串行全套通过，未定位瞬时故障原因。再用同一浏览器配置并发打开 3 个标签，分属 2 个项目。连续 3 次核对不同画面、正确标签编号和页面地址。跨项目关闭被拒，暂停一个项目只断开其订阅。退出后检查临时资料目录，未发现遗留的浏览器目录。

### 验收范围

| 场景 | 隔离结果 |
| --- | --- |
| 两个项目、不同授权、独立主聊与专题 | 真实 HTTP 读写，重启可恢复。断线重连可按同一游标接续。 |
| 任务写入、原会话返工和复审 | 独立客户端调用任务 RPC，隔离 Pi 使用受控模型执行。未验证主聊模型自行派发。 |
| 多会话草稿、文件、终端和浏览器 | 独立数据库和临时目录，真实 ConPTY 和无头 Chromium。 |
| 记忆、计划、预算、审批、重连 | 可控时钟、受控模型和本机文件回执，未连接实际供应商。 |

在[整合提交](https://github.com/lmy414/RoamBlocks/commit/470c06669569770acd7d7a25f7d5e91ddbe3d211) 验证主服务 41 组、工作现场 8 组、独立客户端八条流程和原生运行时 9 组。原生 Pi 联测与受控回执的验证范围见[验收记录](acceptance/README.md)。项目授权可自动派发缺陷和限次返工。外部渠道采集、合并发布和原渠道实际发送另行接入。上述整合提交的结果只覆盖服务和隔离运行时。Windows 接线及独立预检见[第三阶段验收清单](../../docs/Mio桌面端第三阶段验收清单.md)。这些结果不代替站长验收。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

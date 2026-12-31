# Mio 前端接线与隔离验收

客户端只需连接独立服务。先读[接口清单](../API.md)和[机器契约](../api.v1.json)。每次启动用 `GET /v1/contract` 确认加载的模块。运行时和工作现场可用性由 `service.status` 返回。所有连接使用 `127.0.0.1`。

## 最短启动

在项目根目录用 PowerShell 启动。先按[服务说明](../README.md)准备 Node.js 26 和锁文件依赖。下面的命令创建新的隔离数据目录，凭据只供当前进程使用。

```powershell
cd services/mio
$data = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
$env:MIO_TOKEN = node -p "require('node:crypto').randomBytes(32).toString('hex')"
node cli.mjs $data.FullName
```

客户端从标准输出获取端口。HTTP 和 WebSocket 握手携带同一 `Authorization` 请求头。先查 `session.list`，私人主聊为 `main`。写请求先生成 `Idempotency-Key`，按原编号补发。重连先读业务状态，再按最后处理的事件序号补读。运行时离线时，消息保留在原会话队列。

工作现场和原生 Pi 由本机配置启用。先建立项目，获取 `projectId`，再绑定本机目录、模型或工具。工具权限按项目逐项授权。授权变化后重新读取根和工具状态。

## 八条流程

以下调用顺序对应[第二阶段验收清单](../../../docs/Mio桌面端第二阶段验收清单.md#八条验收流程)。独立客户端只经 HTTP 和 WebSocket 通信，服务在另一进程运行。服务端使用受控 Agent，主机工具使用真实文件、无头 Chromium 和 Windows ConPTY。

| 场景 | 从客户端调用 | 隔离结果 |
| --- | --- | --- |
| 新建项目 | `project.create`、`session.list`、`message.send` | 重启后项目只出现一次，原会话编号与消息保留 |
| 主聊交办 | `message.send`、`task.assign`、`task.progress` | 日常聊天零任务，交办后两处查询返回相同进度和证据索引 |
| 差异与返工 | `workspace.files.diff`、`task.review`、`task.rework`、`task.accept` | 原执行会话、分支和工作树一致，第二轮复审通过后验收 |
| 多会话与工具 | `draft.save`、`draft.get`、`workspace.browser.frames`、`workspace.terminal.output` | 两份草稿独立，浏览器和终端各有一条订阅，收到 JPEG 和控制台输出 |
| 记忆和计划 | `memory.add`、`memory.change`、`plan.create`、`plan.runs` | 确认候选后创建一次性任务，回传原专题，重启只有一次记录 |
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

本机全加载测试通过 35 组，104 个方法和订阅都有成功调用证据。八条路径通过 8 个子测试。受控模型按任务轮次返回固定结论，版本切换由独立临时目录中的受控回执验证。工具切换、滚动位置和界面显示由前端接线后验收。

### Pi 原生联测

本轮使用 #187 的 `138992d` 和 #173 的 `de614b6`。分别从 Git 对象提取到临时组合目录。测试依赖本机 Pi 发行包和隔离插件。设置 `MIO_TEST_PI` 为 Pi 发行包根目录。两个模块都在同一检出后可直接运行。

```powershell
node --test acceptance/pi.test.mjs
```

[原生隔离入口](https://github.com/lmy414/RoamBlocks/blob/1ea0ff1/services/mio/runtime/isolated.test.mjs#L17-L130) 使用 `testing.testServer`、临时所有者和本机模型。这里由独立客户端启动正式入口 `cli.mjs`。测试向本机 OpenAI 兼容接口发请求，模型经 SSE 返回工具调用和审查结果。原生 Pi 负责会话和执行，Mio 负责申请、进度及账本。

实际验证私人聊天、原生提交、双轮审查、原工作树返工、任务进度查询、WebSocket 事件和重启恢复。只有临时仓库的 `sample.md` 获准写入。两次真实提交后，该文件为 `fixed`。原仓库仍为 `before`，受保护文件仍为 `protected`。两轮审查和执行使用三个不同的原生会话。

受控模型首次因判断条件重复退回，第二次按审查次数判断后通过。原生模型能否使用进度摘要取决于 #173 的提示词装配。此版本已核对服务端传入投影和客户端查询。真实模型理解、正式数据、桌面和手机接线、外部发布及站长验收另行验证。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

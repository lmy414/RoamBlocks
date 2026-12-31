# Mio 独立服务

本机客户端通过 HTTP 读写业务数据，通过 WebSocket 接收变更。服务独立保存项目、会话、草稿和附件。运行时离线时，发送的消息保留在原会话中等待执行。站长可继续查看历史、管理项目或取消排队。

## 隔离启动

使用 Node.js 26.15.1 和本包锁文件。开发环境可用已备好的 `ws` 依赖。干净检出先在本目录按锁文件准备依赖，再运行测试。

```bash
cd services/mio
npm ci --ignore-scripts
npm test
node contract.mjs --check
```

在独立临时目录启动。以下示例使用 Bash，凭据只留在当前进程的环境中。

```bash
data=$(mktemp -d)
export MIO_TOKEN=$(node -p "require('node:crypto').randomBytes(32).toString('hex')")
node cli.mjs "$data"
```

客户端连接控制台打印的本机端口。每个请求和 WebSocket 握手都携带 `Authorization: Bearer <凭据>`。服务拒绝带浏览器来源的请求。停止服务后，同一目录可再次启动。客户端按游标补读，不能用另一个库的游标。

## 接口入口

[机器契约](api.v1.json)列出所有内置方法。运行时请求 `GET /v1/contract` 可读取已加载模块的契约。HTTP 统一调用 `POST /v1/rpc`，请求体为 JSON。写操作须提供 `Idempotency-Key`，同一次请求始终使用原编号和原参数。

```json
{"method":"message.list","params":{"sessionId":"main","limit":20}}
```

项目方法额外传顶层 `projectId`。分页把上页的 `next` 传给 `after`。连接 `/v1/events` 后先发 `{"after":0}`，收到 `ready` 后按 `event.seq` 处理。每次应用事件后保存序号。重连时先用 `events.read` 补读，按原序号继续订阅。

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

运行 `node --test operations.test.mjs` 验证目录监听、重复事件、审批、预算通知和版本回退。用临时目录和受控版本状态验证，未执行安装或激活。
| `release.mjs`、`receipt.mjs` 和 `release.test.mjs` | [版本切换目标检查](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/scripts/release.mjs#L464-L490) 和 [激活回执](https://github.com/lmy414/RoamBlocks/blob/fed3f0b/github-loop/publish.mjs#L47-L66) 要求来源和状态一致。交接改为可信目录中的独立请求与回执。未确认时保留待核实状态。 |

### 本机版本交接

配置文件可指定 `release.directory` 和 `release.manifests`。前者是服务端专用绝对路径，后者以版本号为键，值为同目录 `<版本>.manifest.json` 的 SHA-256 摘要。执行方维护 `state.json`，字段为 `current`、`previous` 和 `next`。未准备的目标用 `null`。

站长批准后，服务只创建一次 `<审批编号>.request.json`。独立执行方核实来源和目标，完成操作并更新实际状态，再由本机受信任的执行方调用下列工具。

```bash
node receipt.mjs "$config" "$approvalId" success
```

失败且原版本保留时使用 `failed`。客户端随后调用 `release.reconcile`，带原审批编号和最新版本号。没有回执时继续等待，禁止换编号重试。运行 `node --test release.test.mjs` 可在空目录验证交接、回执冲突和保留原版本。

### 任务和记忆

项目默认手动审查。设置 `reviewMode: "automatic"` 并开启开发、复盘和审查权限后，执行回报自动进入独立审查。审查退回时按 `maxReworks` 限次返工，最多 3 次。超出后等待站长决定。暂停和预算仍在每轮执行前核验。

遗忘移除记忆本身、历史版本和对应缓存。原聊天、原生运行时历史和已生成的回答仍按各自的权限保存。恢复时只查询原请求身份，不重新注入记忆或历史。

每轮独立审查都使用新会话，长期审查角色只保留回报。写任务的审查必须核对原工作树、分支和提交。站长从 `task.board` 查询全局进度，可按私人主聊、项目主聊或执行会话定位同一任务。任务仅在首次执行前可编辑，重开沿用原执行身份。

运行 `node --test plans.test.mjs` 验证记忆授权、当次改期、周期恢复和执行回传。运行 `node --test runtime.test.mjs` 核对独立审查、返工、暂停、重启查证、模型覆盖和预算。受控运行时只提供原生接口回执，实际 Pi 联测另行安排。

运行 `node --test gateway.test.mjs` 验证项目权限、重发、重启、事件补读和工作现场撤权。工作现场使用受控模块。实际 Pi 适配、工作现场及客户端接线另行验证。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

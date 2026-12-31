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

运行 `node --test gateway.test.mjs` 验证项目权限、重发、重启、事件补读和工作现场撤权。工作现场使用受控模块。实际 Pi 适配、工作现场及客户端接线另行验证。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# Mio 独立服务 Go 客户端（#208）

## 入口与文件

- 包路径：`apps/desktop/internal/miosvc`
- HTTP 契约与 RPC 客户端：`apps/desktop/internal/miosvc/client.go`
- WebSocket 事件与工作现场流订阅：`apps/desktop/internal/miosvc/ws.go`
- 单元测试与边界回归：`apps/desktop/internal/miosvc/client_test.go`、`apps/desktop/internal/miosvc/ws_test.go`

## 统一接口与环境

- `miosvc.New(port int, token string) (*Client, error)`：校验本机端口范围（`1..65535`）与令牌格式（匹配 `^[A-Za-z0-9_-]{32,128}$`，与 `services/mio/server.mjs` 一致），绑定 `127.0.0.1:<port>`。
- `(*Client).Contract(ctx context.Context) (json.RawMessage, error)`：请求 `GET /v1/contract`，拒绝缺少 `result` 字段的 2xx 响应，直接返回解包后的 `result` 原始 JSON。
- `(*Client).Call(ctx context.Context, method, projectID string, params any, key string, out any) error`：请求 `POST /v1/rpc`，`projectID` 为空时省略 `projectId`，`params` 为 `nil` 时编码为空对象 `{}`；`key` 非空时设置 `Idempotency-Key`；支持将 `result` 解码到 `*json.RawMessage`、结构体或传入 `nil` 丢弃结果。
- `(*Client).Events(ctx context.Context, after int64, onEvent func(json.RawMessage) error) error`：连接 `WS /v1/events`，发送 `{"after": after}` 并严格等待 `ready: true` 首帧后，才将后续解包后的 `event` 原始 JSON 传入 `onEvent`；未就绪即收到事件、断线、服务端报错、回调出错或取消时返回 `error`。
- `(*Client).Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error`：连接 `WS /v1/stream`，发送 `{"method": ..., "projectId": ..., "params": ...}`，将每条解包后的 `event` 原始 JSON 传入 `onEvent`；断线或异常时返回 `error`。
- `(*Client).Close() error`：幂等关闭客户端、取消所有活跃订阅上下文并释放空闲连接。
- `miosvc.NewKey() string`：使用 `crypto/rand` 生成符合 Mio `id` 契约（`^[a-zA-Z0-9_-]+$`）的随机 UUID v4 幂等编号。
- `miosvc.Code(err error) string`：提取结构化 `*miosvc.Error` 的错误码（如 `INVALID_ARGUMENT`、`UNAUTHENTICATED`、`FORBIDDEN`、`NOT_FOUND`、`CONFLICT`、`LIMIT`、`CANCELLED`、`UNAVAILABLE`、`INTERNAL`），非结构化错误或 `nil` 返回空字符串。
- GUI 启动器环境：`ReadEnv()` 与 `FromEnv()` 读取 `MIO_PORT`、`MIO_TOKEN` 与独立客户端目录 `MIO_CLIENT_DIR`（与 Demo 状态无关）。

## 实现依据

- 服务契约与鉴权边界依据固定基线 `94c25a2` 下的 `services/mio/server.mjs`、`services/mio/gateway.mjs`、`services/mio/schema.mjs` 与 `services/mio/API.md`：
  - 仅允许 `127.0.0.1:<port>` 直连，`Host` 严格匹配目标地址，不发送 `Origin` 与 `X-Forwarded-For`，`http.Transport.Proxy` 显式设为 `nil`（不走系统代理），`CheckRedirect` 拒绝所有 3xx 重定向。
  - HTTP 请求与响应体上限 `8 MiB`（`MaxHTTPBodyBytes`），WebSocket 单帧与单消息上限 `4 MiB`（`MaxWSFrameBytes`）。
  - 凭据保护：`token` 为未导出字段，`Client` 与 `EnvConfig` 的 `String()` / `GoString()`、网络错误以及服务端回显在结构化 `Error.Message`/`Error.Details` 中的令牌均做脱敏替换。
  - 有界超时：拨号 10s、响应头 15s、未设截止时间的 RPC 默认 30s、WebSocket 握手 10s。
- WebSocket 协议实现参考同仓 `vendor/mygo/plugins/websocket/conn.go`（纯 Go 标准库 RFC 6455 客户端，未引入外部依赖，因此无需修改 `apps/desktop/go.mod` / `go.sum`）。

## 验证与未测项

在 `apps/desktop` 下（Go 1.27.3，`GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0 GOMAXPROCS=2 GOFLAGS=-mod=readonly`）：

- `gofmt -l internal/miosvc`：无输出。
- `go vet ./...`：通过。
- `go test -count=1 ./internal/miosvc/...`：`internal/miosvc` 12 组单测全部通过，0 跳过（覆盖契约、授权、项目范围、幂等编号与重放、结构化错误码、业务事件、独立工具流、断线、取消、越界地址、重定向、代理屏蔽、超限、2xx 缺 `result` 拒绝、未就绪事件拒绝与凭据脱敏）。
- `go test -count=1 ./...`：整包通过。
- `go build -ldflags=-H=windowsgui ./...`：通过。
- 隔离联调：在独立临时目录启动验收树 `services/mio/cli.mjs`（随机 `MIO_TOKEN`），实测 `Contract`、`service.status`、错误令牌 `UNAUTHENTICATED`、`message.send` 幂等重放与 `CONFLICT`，以及 `Events` 实时订阅首条业务事件（`session.created`），临时目录已清理。
- 未测项：尚未接入桌面 GUI 页面与真实 `/v1/stream` 终端/浏览器进程（待后续接线单完成）；未在真实 Windows 桌面窗口运行启动器环境注入流程。

## 回退

- 本单仅新增 `apps/desktop/internal/miosvc/` 与本说明文档，未修改现有 `apps/desktop/*.go` 页面或 `go.mod`/`go.sum`；回退只需删除 `apps/desktop/internal/miosvc/` 与本文件，不影响现有 Demo 与 `-page`/`-capture` 流程。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# 正常启动复用本机 Pi 模型（#248）

## 启动方式

日常从[正式安装的固定入口](第三阶段试用指南.md#首次安装与日常启动)打开。仓库开发启动使用 [`scripts/start-mio-desktop.cmd`](../../../scripts/start-mio-desktop.cmd)。开发联调默认使用无运行时的显式配置。另设服务与客户端目录并不隔离模型源。普通启动使用 `%LOCALAPPDATA%\Mio\service-pi-v1`，保留原试用版 `service-data`，不迁移或发出旧排队消息。重启沿用同一目录下的业务库、Pi 会话库和绑定库。客户端仍通过 Mio 服务读写业务数据，不读取 Pi 配置。

仓库内启动可按启动器的上级目录找到 `.local` 依赖。独立安装包可传入 `MIO_PI_ROOT` 和 `MIO_PI_MODELS`，分别指向 Pi 发行包根和已配置的模型文件。现行加载来源见[工程资产清单](../../../docs/工程资产清单.md#版本与安装来源)。两者使用规范绝对路径，不传模型密钥。在授权的隔离托管联测中，两项都应明确指向隔离依赖和合成回环模型清单。只传其中一项时，另一项仍可回落到自动发现。`MIO_PI_DEFAULT_MODEL` 可指定唯一的模型 ID。未指定时，按源清单顺序选首个 Pi 可用模型。Mio 显式会话模型仍优先。

`--config` 或 `MIO_CONFIG` 继续走显式服务配置。`--port` 或 `MIO_PORT` 继续连接已有服务，退出时不关闭它。`-page` 和 `-capture` 不启动或连接服务。Pi 或模型不可用时，普通启动仍连接业务数据服务，不切回演示。

## 实现依据

| 位置 | 固定版本和选用行为 |
| --- | --- |
| [托管进程](../../../scripts/mio-desktop-pi.mjs) | Pi Roam 1.11.0（`968e9384`）的 [CLI](https://github.com/earendil-works/pi/blob/968e9384/apps/roam/src/bin.ts) 以 `server --dir --port 0` 运行真实服务器，使用自有目录和回环端口。启动器在内存消费 [一次性 owner 授权](https://github.com/earendil-works/pi/blob/968e9384/apps/roam/plugins/sign-in/owner.ts)，再通过本仓库 bridge 核对身份。退出先关闭 Mio 服务，再撤销登录并调用 Pi `stop`。启动器失联时，Pi 根据父进程管道结束。 |
| [凭据读取](../../../scripts/mio-pi-models.mjs) | Pi 的 [ModelsFile](https://github.com/earendil-works/pi/blob/968e9384/apps/roam/plugins/providers/models-file.ts) 读取 JSONC。[模型凭据命令](https://github.com/earendil-works/pi/blob/968e9384/apps/roam/plugins/providers/key-commands.ts) 捕获定长输出，错误不显示原值。Mio 只读原文件，在专用 Pi 目录写无凭据模型清单。生成的命令由固定助手和字段编号组成，不执行原文件的命令。Windows 经环境展开固定路径的引号，不经命令行传值。 |
| [桥接限制](../../../plugins/roamblocks-bridge/server.ts) 与 [运行时](../../../services/mio/runtime/index.mjs) | 沿用 `4233b6a` 的原生 `SessionModels`、私有会话、请求回执和受限工具。自动托管只接受对应清单中的模型、协议和地址。支持同一回环源的 OpenAI Completions 与 Anthropic Messages，不跟随重定向。原服务 `selectModel` 未指定模型时返回空，由运行时选默认。 |

模型目录按 Pi 的清单刷新。凭据与来源 provider、字段及已核验的模型地址绑定。运行中 provider 不能改到其他端口。失效条目会从清单移除。目录和模型文件拒绝符号链接、硬链接或非本机路径。Windows 只设置新建 `pi`、`pi-bindings` 子目录的私有 ACL。既有目录只核对，不更改上级或源目录。桥接只复制固定文件，旧副本按摘要复核后才替换。安装路径变化不会改变 Pi 会话库或绑定库。

独立包须带齐 `scripts` 中启动器、托管和凭据助手模块，以及 `plugins/roamblocks-bridge/`。如包内含 `tools/mio-terminal.exe` 或 `tools/browser/chrome-headless-shell.exe`，启动器在自动模式把规范路径交给服务。显式服务配置不受影响。安装根和启动回执标识仍传给桌面端。未引入上游依赖或复制上游文件。

### 退出与更新

[启动器](../../../scripts/mio-desktop-launcher.mjs) 等待 Mio 服务确认关闭。
服务沿用 `7407ae5` 的 [`server.mjs` `close()`](../../../services/mio/server.mjs#L213)，先关闭监听和连接，再等待内部资源释放。
若关闭失败或等待超过 12 秒，启动器输出不含内部细节的提示，继续清理本次托管的 Pi 并释放锁。
桌面原本返回成功时，启动器改为返回非零。安装器据此保留旧版。已连接的外部服务不受影响。

## 验证与回退

使用 Node 26.15.1，给 `MIO_TEST_PI` 设置本机发行包根，并给 `MIO_TEST_TSC` 设置本机 TypeScript 的 `bin/tsc`，再运行：

```text
node --test --test-isolation=none scripts/mio-desktop-launcher.test.mjs scripts/mio-desktop-pi.test.mjs services/mio/runtime/runtime.test.mjs
node services/mio/runtime/typecheck.mjs
```

Windows 测试只使用临时数据和 `127.0.0.1` 合成模型端点。核对真实 Pi 进程的两种协议、默认模型、原生会话、安装路径变化后的续聊、目录刷新、缺失状态、拒绝重定向和退出。Go 1.27.3 的应用测试、`go vet` 与 Windows GUI 构建通过。没有界面改动，不附截图。

退出回归使用本机测试服务，覆盖正常关闭、关闭失败、超时和实例锁释放。另用独立 Node 子进程核对安装器可见的退出码。未操作正式安装或切版。

未使用日常模型或真实凭据，未打开站长窗口。实际模型、安装入口与工作现场以站长试用为准。运行时就绪检查核对 Pi 桥接和可选模型目录，不代发一次聊天来探测上游模型。遇到模型网关断开时，由现有发送和回执流程报告失败。

回退先关闭 Mio，再用上一版或显式服务配置启动。原试用版数据和正式 Pi 都不需迁移。保留 `service-pi-v1` 用于后续恢复，不删除原生会话库或绑定库。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

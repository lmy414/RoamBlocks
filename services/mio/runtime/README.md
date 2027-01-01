# Mio 原生运行时

本文说明独立服务适配隔离 Pi 的配置和验证。Windows 正式应用自带托管启动入口，见[独立服务说明](../README.md#原生会话与模型)。

## 源码依据

本模块的基线是 `4d56965`，接口按主线 `5e2a8d4` 的 [runtime.ts](../runtime.ts) 和 [CLI](../cli.mjs)。Mio 保存业务账本，适配器只保存原生绑定及请求身份。Pi Roam 1.11.0 按 `968e9384` 的源码和本机发行包核对。

| 场景 | 参考实现 | 适配与验证 |
| --- | --- | --- |
| 人和后台提交 | [原生会话](../../../plugins/roamblocks-home/isolated-chat.ts) 第 220 至 240 行在人的连接上用 `submit`、`abort`。 [监听](../../../plugins/roamblocks-home/wake.ts) 第 321 行起用 `SessionControl.send`。Pi 的 `plugins/sessions/agent-conversation.ts` 第 126 至 166 行按人加请求前缀，`session-control.ts` 第 60 至 77 行按插件加前缀 | 独立服务使用站长登录连接。桥接插件提交后台输入，按原请求号恢复，不能换号重试 |
| 会话权限 | [监听](../../../plugins/roamblocks-home/wake.ts) 第 215 至 255 行核对私有会话、主对话、所有者和 Agent。Pi 的 `plugins/sessions/session.ts` 第 19 至 51 行在创建时判断模型和机器 | 桥接插件只创建私有子会话，核对所有者、Agent 和位置。独立审查每轮新建 |
| 模型 | [监听](../../../plugins/roamblocks-home/listener.ts) 第 183 至 199 行取 `SessionModels.list` 和 `definition`。Pi 的 `plugins/sessions/choice-checks.ts` 第 29 至 56 行按会话核验可用性 | 默认只提供本机模型，调用前再次核对原生模型和实际地址 |
| 工具和用量 | [任务执行](../../../plugins/roamblocks-home/task-executor.ts) 第 162 至 293 行在会话工作进程内核对原输入，限制工具和模型地址。第 332 至 390 行按原生回执范围读助手消息 | `worker.ts` 约束工具调用，按输入和回答条目取用量。测试执行、取消、复审和重复恢复 |
| 附件 | Pi 的 `plugins/files/contract.ts` 第 301 至 306 行提供 `Files.attach`。同目录 `upload.ts` 第 1 至 12 行说明一次性地址和落盘顺序 | 只向该 Pi 的本机上传路由发字节，使用文件提及。验证受控模型接收内容 |
| Git | [工作树](../../../plugins/roamblocks-bunny/worktree.ts) 第 45 至 85 行隔离 Git 环境，第 207 至 239 行核实目录与分支，第 371 至 429 行登记并验证。 [项目工具](../../../coordinator/project.ts) 第 11 至 52 行逐段检查文件 | 直接复用 `TaskTrees` 和 `git`，在独立授权范围内读取和修改文本。测试分支及提交不符、越界路径和返工 |
| 隔离验证 | [进程测试](../../../plugins/roamblocks-home/worker.test.ts) 第 140 至 236 行启动受控本机模型和临时 Pi。Pi 的 `src/api/v1/testing/test-server.ts` 第 366 至 417、661 至 679 行说明插件目录和签名客户端 | 临时目录内启动完整测试服务器，隔离模型和目录。禁止自动接入正式环境 |

Pi Roam 作为外部运行时直接调用。桥接插件使用官方 API。测试从本机发行包加载，具体版本和启动方式见下文。
## 启动与授权

从仓库根目录启动 Mio。使用 Node 26.15.1。服务的 `ws` 和适配器的 Pi Roam 依赖分别由各自的锁文件声明。桥接插件使用 Pi 提供的 API。还需保留同仓的 `plugins/roamblocks-bunny/worktree.ts` 和 `coordinator/attribution.ts`。

独立入口是 `node services/mio/cli.mjs <服务数据目录> <配置文件>`。省略 `runtime` 可单独运行。开启原生运行时前，在单独的 Pi 实例中加载 [桥接插件](../../../plugins/roamblocks-bridge/plugin.json)。在服务环境中设置 `MIO_TOKEN` 和仅供本机连接的 `MIO_PI_TOKEN`。Pi 和服务各自设置同一随机 `MIO_BRIDGE_KEY`，至少 32 个字符。凭据由站长另行提供。禁止写入配置、日志和仓库。

配置只由可信的本机管理员写入。下例中的尖括号须换成实际值。目录使用规范绝对路径，不能互相重叠。服务数据、运行时绑定、Pi 数据和仓库分别放置。生产使用前要另行确认部署和授权。

```json
{
  "trustedRoots": ["<项目仓库>"],
  "runtime": {
    "piRoot": "<Pi Roam 包根>",
    "dataDir": "<隔离 Pi 数据目录>",
    "dir": "<独立绑定目录>",
    "origin": "http://127.0.0.1:5173",
    "owner": "<本机 Pi 站长身份>",
    "projects": {
      "<Mio 项目编号>": {
        "root": "<项目仓库>",
        "paths": ["docs/sample.md"],
        "write": true
      }
    }
  }
}
```

`piRoot` 必填，指向本地发行包的规范绝对路径。`dir` 可用 `directory` 别名。项目授权来自主服务和配置的交集。新项目先用独立服务创建，拿到该项目的编号后再配置。省略 `write` 即只读。私聊不需要项目根。

可选托管方式由 Pi 插件启动独立进程。只在可信本机环境中显式设置 `MIO_BRIDGE_START`。值为 JSON 对象，`entry` 指向 `services/mio/runtime/managed.mjs`，`directory` 指向服务数据目录，`config` 指向配置文件。各项均用规范绝对路径。托管入口和 CLI 共用 `configured.mjs` 的 `startConfigured`。托管模式要求固定端口。子进程核对实际监听端口和带身份的 `service.status` 后给父进程返回就绪回执。启动失败时返回 `UNAVAILABLE`，父进程释放子进程。插件卸载时先撤销工具授权，再通过进程间通信关闭子进程。超时 14 秒后终止子进程。

## 运行与恢复

[入口](index.mjs) 的 `createRuntime(options)` 返回适配器。主服务通过 `status()` 检查可用性，`models()` 读取最近一次探测的模型。连接失败时服务仍可使用。状态检查间隔至少 3 秒才发起新连接。主服务自动处理未发出的排队请求。原生请求结果不明时使用 `recover(job,context)` 查询原请求，缺少完成证据时返回 `null`。

`run` 先核对角色、项目、目录和原生身份。站长聊天走 `AgentConversation.submit`，后台任务和计划走 `SessionControl.send`。发送前用 `bound` 确认原生会话与工作树。只在确定消息尚未提交时设置 `beforeSubmit:true`。进入原生提交后保留未知结果的恢复路径。取消只针对原请求，已经结束的请求不能停止下一条消息。

绑定库只存会话和请求摘要、模型选择、工作树及提交身份。原生执行会话跨轮复用，复审每轮新建私有会话。恢复时只读取原始提交和原生回执，不重新上传附件、不发消息、不写文件。服务重启后，项目权限、分支、目录或原提交不符时拒绝恢复。只读任务进度随普通主聊消息传入，已有会话也接收最新快照。进度文字不能授予工具权限。

每次授权工具前确认原生工作进程已就绪。工作进程校验唯一放置的原请求，模型请求只保留允许的工具。项目工具 `mio_list`、`mio_read` 和 `mio_replace` 只访问明确列出的文本文件。只有执行和审查请求传入授权文件，审查只能查看。日常主聊的模型工具列表为空。项目创建、交办、定时计划和记忆写入仍走客户端接口，不由此桥接暴露。修改要求唯一原文，拒绝联接和多重硬链接。工作树由同仓 `TaskTrees` 建立。提交前核对分支、原提交、脏文件和差异，只有已变更且在授权内的文件才提交。失败保留现场，禁止代合并。每个请求单独授权，正常结束释放，失联超过 30 秒后工具授权失效。

## 模型与附件

模型目录来自 Pi 的 `SessionModels`，每次提交前再按原会话核验。默认只许可本机 `http://127.0.0.1:端口/v1`。多个模型时明确配置 `defaultModel` 或由主服务选择。推理档位依据模型声明和 `thinkingLevelMap`。费用从助手条目读取。缺少实际金额及有效估算时标记 `unknown`。

可在 Pi 环境中显式设置 `MIO_NATIVE_MODELS`，值为允许的模型数组。每项必须同时匹配 `provider`、`model`、`api` 和 `baseUrl`。支持的协议为 `openai-completions`、`openai-responses` 和 `anthropic-messages`。外部地址要求 HTTPS，须另行取得站长授权。此路径只做了代码检查，实测仅用本机受控模型。

[适配器入口](index.mjs) 和 [附件校验](pi.mjs) 导出 `attachmentLimits` 和同步 `validateAttachments(items)`。离线也可调用。附件数组每项含 `id`、`name`、`mime` 和 Base64 `data`。通过时返回空值，失败抛出 `INVALID_ARGUMENT` 或 `LIMIT` 并标记 `beforeSubmit:true`。仅聊天支持非空 UTF-8 文本、Markdown、CSV 和 JSON。每次最多 20 件，每件最多 2,000 行。单件上限为 50 KiB 与 200 KiB 除以件数向下取整后的较小值。

Pi 的 `plugins/files/attach.tsx` 第 148 行和 `plugins/mentions/contract.ts` 第 107 至 112 行定义文件提及。发送时带 `kind:"mention"`。同目录的 `expansion.ts` 第 47 至 50、118 至 123 行规定文本预算。Pi 的 `plugins/files/file-expansion.ts` 第 130 至 183 行识别 PNG、JPEG、GIF 和 WebP。图片依赖模型能力、内容识别和图像预算。本版预检拒绝图片、PDF、二进制和其他未声明格式。

## 隔离验证与回退

在仓库根目录设置环境变量，使用本机已经可用的依赖。以下为 PowerShell 示例。用实际路径替换占位值。每个原生测试单独运行，避免测试实例争用本机资源。

```powershell
$env:MIO_TEST_PI = '<Pi Roam 包根>'
$env:MIO_TEST_TSC = '<TypeScript 包根>/bin/tsc'
$env:NODE_PATH = '<本机依赖目录>'
node services/mio/runtime/typecheck.mjs
node --test services/mio/runtime/runtime.test.mjs
node --test services/mio/runtime/isolated.test.mjs
node --test services/mio/acceptance/pi.test.mjs
```

[原生测试](isolated.test.mjs) 使用 Pi 自带的 `testServer`、临时数据目录、受控本机模型和测试身份。Windows 用目录联接加载插件。Pi 启动时实际构建服务端和工作进程插件。依次核对原生回执、重启恢复、受限工具、工作树、复审、返工、附件、取消及 CLI 离线排队。缺少 `MIO_TEST_PI` 时跳过原生测试。独立的 [运行时测试](runtime.test.mjs) 在未配置 Pi 时仍验证拒绝、附件预检和托管进程退出。

[主线验收](../acceptance/pi.test.mjs) 用独立 CLI 运行真实原生会话、两轮任务、复审、事件订阅和重启。实测受控模型接收到附件正文，主目录保持原文，工作树提交和复审身份可核对。离线测试通过暂时拒绝桥接凭据模拟原生不可达，恢复后只提交一次。上述隔离测试未覆盖正式安装、外部模型、桌面接线及恶意并发替换目录。Windows 后续接线见[第三阶段验收清单](../../../docs/Mio桌面端第三阶段验收清单.md)。

回退先关闭托管或独立服务，移除运行时配置，按原入口重新启动。主服务的项目和任务仍可查阅。保留原生绑定库和工作树，待站长核对完成后单独处理。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

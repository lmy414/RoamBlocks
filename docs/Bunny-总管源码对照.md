# Bunny 总管源码对照与差距审计

本文是 Bunny 第一期的历史源码审计，保留当时的取舍和证据。文中“现用”指该次审计的旧插件。现行 Windows 边界见[服务说明](../services/mio/README.md)。

## 当时比较的路线

早期审计发现，旧总管主对话可以直接执行项目操作，派单也缺少统一的轮次回报。在普通 Pi 主对话继续加工具无法解决这两个问题。当时暂停了这条路线，并撤回了试写的进度查询、主动询问和派单增强。

审计提出两种分工。优先方案由 RoamBlocks 管理总管会话的绑定、任务、授权和回报，由 Pi 运行会话，桥接插件传递请求和事件。备选方案是在 Pi 无法可靠限制工具或返回结算时，由 RoamBlocks 接管相应的会话创建或执行调度。两种方案都不改 Pi 基座。

审计只对照了当时的实现，未验证新方案，也未升级正式窗口。文中的试用步骤是当时拟定的验收用例。

### 用同一件事看差距

站长交办“请书展项目 Bot 检查两场活动有没有冲突，给我时间依据”。其间站长想继续聊天。假设执行者首次只说“冲突”，第二轮才补齐依据。

| 站长的操作 | 现用 Bunny 0.2.0 | MiniMax Code 0.8.5 | RoamBlocks 目标与影响 |
| --- | --- | --- | --- |
| 选项目、交办、继续聊 | 传已绑定的会话 ID，或在当前会话下建临时子对话。主模型仍能读写项目 | 隐藏的 Bunny 根会话另建任务会话，按项目、代理和模型设置运行 | 按授权找到唯一的项目 Bot。任务在独立会话中执行，站长可继续聊天。重名或失权时不猜人 |
| 问“到哪一步了” | 投递确认即可标为 `running`。请求附带最近 8 项未结任务，旧审批可能排在外面 | 汇总轮次、活动、待批、待答及后台工作。状态变化按优先级送达 | 主对话显示最后可核实的动作、时间、阻塞和待决定事项。查状态不发信，无证据就说明未核实 |
| 站长不再发言 | 临时子代理自动回信，可能进入当前对话轮次。已有 Bot 需主动发信。插件在模型请求前扫描已收输入 | 终态事件和提交后的结算通知配合，忙时暂存，空闲后发起独立回报轮 | 无需站长催问。即使忙碌或重启，仍能把结果交给原任务，不打断当前回答 |
| 退回补证、再验收 | `assignment_summary` 只读。`assignment_review` 可退回，再由 `assignment_send` 续派 | 同名 `assignment_summary` 会写结论。普通核验轮满足条件时还可自动结案。`assignment_send` 可退回原任务 | 查询和结案分权。原执行者补证，保留两轮记录。旧轮迟报不覆盖新轮，证据核实后才结案 |

### 核对基准

- 本地以 `lmy414/RoamBlocks@63891f7247314ee7e4d8c32302ca15f6bcad1ba2` 的 `plugins/roamblocks-bunny/` 为准。审计时 `main@218e239` 的该目录无差异。正式安装联接指向 0.2.0 固定副本，两边各 50 个文件，只有 `README.md` 不同。相对代码链接用于回查，历史行号以该固定提交为准。
- 机制以 `MiniMax-AI/minimax-code@83d6ef829e74471eef2ab0adfac9fad361c71967` 为准。已核对本机完整检出目录的提交和干净状态。下文用固定提交链接，桌面观察另列。
- 运行接口以[依赖锁文件](../plugins/roamblocks-starter/package-lock.json#L988-L1068)中的 Pi Roam 和 Pi Durable 1.11.0 为准，源码定位到 `earendil-works/pi@968e93846beaa5c881d32ed95dd8b7be072e323f`。核对了发布包中的 Roam 插件和 Durable 源映射。正式安装与开发依赖中抽查的 10 个 Roam 文件及 4 个 Durable 文件一致。
- 本轮对照机制，没有复制或集成第三方代码。MiniMax 第一方默认采用 [MIT 许可](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/LICENSE#L1-L21)。直接复用前须核对[文件级例外](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/LICENSE-STATUS.md#L1-L15)和 [NOTICE](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/NOTICE#L1-L6)，保留版权与许可文本。现有声明见 [THIRD_PARTY_NOTICES.md](../plugins/roamblocks-bunny/THIRD_PARTY_NOTICES.md)。

## 谁能调用项目工具

### 正式主会话的只读抽样

在当时启用 Bunny 的环境中只读抽样。只读核对 Bunny 库、Pi 服务端和工作进程的存储。Bunny 游标、Durable 唯一根对话和 Pi 记录的当前主对话三方一致。仅归类这条主对话的工具元数据，未把执行者的对话算进来。

按 `pi.tool` 的 `startedAt` 取样。依据 [ToolTaskInput](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/tool.ts#L76-L100) 和 [readCall](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/tool.ts#L617-L640)，对 `input.kind=model` 用 `assistant` 和 `callId` 匹配助手发起的工具。对 `input.kind=nested` 取 `call.name`，沿 `parent` 核实直接调用者。样本中没有缺失的父调用。

| 层级和来源 | 次数 | 分解 |
| --- | ---: | --- |
| 模型直接调用 | 518 | `codemode` 403 次。其余 **115 次**为 `bash` 96、`read` 8、`edit` 10 和 `write` 1 |
| Code Mode 直接调用上述项目工具 | **1,074** | `bash` 252、`read` 768、`edit` 12 和 `write` 42。来自 364 个 Code Mode 父调用 |
| Code Mode 调用 Bunny 工具 | 312 | 查询 244、验收或退回 33、续派 33 和停止 2。来自 46 个父调用，其中 19 个也调用过项目工具 |
| Bunny 工具内部调用 Pi 子代理 | **70** | 续派触发 33 次列举和 33 次发送。停止触发 2 次列举和 2 次停止 |
| Code Mode 直接调用 Pi 子代理 | 74 | 发送 23 次、列举 51 次。直接调用者与上行不同 |

1,640 条嵌套记录包含后四行及其他调用。一次脚本可触发多次调用。以直接调用的 `bash` 为例，88 次工具结果未报错，8 次报错。工具任务终态与工具结果错误标志要分开看。计数能证明入口可达，无法推断每次命令内容、是否获准或实际副作用。文档不收录原始会话、工具参数和身份标识。

### 现用入口与隔离要求

1. [principles](../plugins/roamblocks-bunny/worker.ts#L42-L52) 给出行为提示。[HarnessPlugins](../plugins/roamblocks-bunny/worker.ts#L274-L308) 将 Bunny 加进原会话。[bunnyTools 内的 tool](../plugins/roamblocks-bunny/tools.ts#L152-L178) 用 `scope: "main"` 和启用状态限制谁能调 Bunny 工具，却没有限定主模型的其他工具。涉及个人记忆和释放工作树时另查直接输入，建单没有同等的逐单授权核验。
2. Pi [installedTool](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/harness/installed-tool.ts#L32-L40) 默认把未声明 `direct` 的工具留给其他工具调用。现用[集成测试](../plugins/roamblocks-bunny/integration.test.ts#L78-L99)通过 Code Mode 触发 Bunny。Pi [编码工具注册](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/tools/worker.ts#L71-L93)允许直接调用 [4 个编码工具](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/tools/contract.ts#L38-L43)。[allowlistOf](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/harness/settings.ts#L368-L376) 对未配置的普通主对话不做过滤。只关 Code Mode 会断开现有协调入口，直接编码入口仍可能存在。
3. [invoke](../plugins/roamblocks-bunny/transport.ts#L51-L81) 通过 `api.executeTool` 传送任务。[verifyAgent](../plugins/roamblocks-bunny/transport.ts#L101-L127) 核对姓名、对话、归档和目录。这能解释 70 次内部调用。保留核对和投递职责，但放到运行时。模型只提交获准的协调请求，不能指定任意底层工具、脚本或收件人。

MiniMax 的 [Bunny 声明](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/bunny/agent.md#L6-L21)指定 `coordinator`、`dispatchable: false`、私有目录、隐藏会话、`send_to_user`、`assignment-snapshot` 和 `peerDelivery: queue`。[trustedCoordination](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-tool-authority.ts#L76-L99) 要求受信内置身份。[coordinatorNameRule](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-tool-authority.ts#L121-L149) 过滤工具，[requireBunny](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L536-L554) 核对真实会话。[requireAssigner](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L1150-L1161) 和 [assertBunnyAssigner](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/assignment-refusals.ts#L33-L44) 还拒绝任务会话继续派同类任务。

**RoamBlocks 需要更严格的限制。** 上游[显式排除项](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-tool-authority.ts#L41-L51)含网站部署、模型扩展和待办工具。[blockOperatorTools / isOperatorTool](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-tool-authority.ts#L191-L229) 与[运行配置](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/turn-system/agent-host/preparation/local-agent-config-builder.ts#L970-L986)覆盖浏览器和设备操作。这些检查不足以证明所有 shell、文件工具或程序化调用都已关闭。本站应沿用工具目录与执行入口双重检查，只开放受限的站长交互、事项、派单、状态、收报和核验能力。

| 容易漏掉的路径 | 已核实的 Pi 机制 | 必须验证的结果 |
| --- | --- | --- |
| 隐藏模型工具后仍可嵌套调用 | [AgentState](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/types.ts#L629-L645) 区分 `tools` 和 `modelTools`。[resolveAgent](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/agent.ts#L258-L302) 分别构造模型和其他工具可调集合。[startNestedCall](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/tool.ts#L1455-L1484) 有独立调用路径 | 总管不能直接或间接执行 shell、项目文件读写、Code Mode、测试、部署、任意设备操作或原生跨会话命令 |
| 插件重连或动态扩展 | [addTools](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/agent.ts#L98-L122) 能扩展两个列表。[命名空间授权](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/harness/tool-allowlist.ts#L1-L10)可能覆盖后来安装的工具 | 动态注册、切换会话、重启后重新验证。未经批准的新工具默认不可达 |
| 把限制后的子代理当成总管 | [KEPT](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tool.ts#L712-L716) 保留 Code Mode 与 `send/answer/list`。[topLevel](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/harness/contract.worker.ts#L217-L227) 还包括普通分支 | 空清单、顶层身份和提示词均不足以授予协调权。直接调用底层执行入口时仍须检查身份和授权 |

## 从站长交办到执行会话启动

### 总管的身份与授权

MiniMax 的 [BunnyService.ensure](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/bunny/orchestration/bunny.service.ts#L30-L48) 串行处理入口。[ensureBunny](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/bunny/orchestration/bunny.service.ts#L230-L245) 检查内置身份、初始化私人目录，再取得该身份的根会话。用于状态投递的 [isBunnyMainConversation](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/session/assignment-snapshot-product.ts#L53-L67) 要求会话未归档、属于 Bunny、类型为根对话且当前根指针匹配。这项检查的适用范围是状态投递，不能据此声称所有指派入口都只接受根会话。

现用 [coordinator.currentMain](../plugins/roamblocks-bunny/worker.ts#L57-L76) 跟随 Pi 的主对话。建议 RoamBlocks 为站长维护独立的协调身份。长驻意味着身份、记录和唤醒地址能恢复，模型无需空转。切换界面、创建分支或切换 Pi 主对话都不应转让协调权。替换根会话后，旧根失权，未送回报须核对归属再改投。

现用管理端 [link 的准入检查](../plugins/roamblocks-bunny/server.ts#L23-L57)核对站长、归档状态和目标可读性。模型入口 [space_link](../plugins/roamblocks-bunny/tools.ts#L218-L227) 直接调用 [Workspaces.link](../plugins/roamblocks-bunny/state.ts#L190-L209)。建单检查会话绑定，但 `userWords` 由模型提供。建议所有入口共用授权判断。站长的明确交办可作为授权来源，绑定、提示词、任务回报和模型填写的原话都不能单独授权。只在项目、对象或范围不明确时请站长决定。

### 派单与跨事项队列

| 步骤 | MiniMax 的实际行为 | 现用差异与改造依据 |
| --- | --- | --- |
| 受理 | [AssignmentService.create](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L573-L595) 先查指派权和已有请求，合并并发重复请求，再串行建单 | [assignment_create](../plugins/roamblocks-bunny/tools.ts#L247-L280) 直接调用 [pump](../plugins/roamblocks-bunny/tools.ts#L102-L150)。保留 [Queue.record / retry](../plugins/roamblocks-bunny/queue.ts#L120-L155) 的幂等检查，受理和后台启动交给运行时 |
| 建会话 | [createSession](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L864-L938) 校验模型、资料、事项和执行位置，建立会话后将任务和事项一起登记。满额时保留 `pendingStart`。失败时清理本次未受理的会话和位置 | 现用 [Queue.create](../plugins/roamblocks-bunny/queue.ts#L295-L346) 先记任务，[dispatch](../plugins/roamblocks-bunny/transport.ts#L135-L184) 出队时才发给原 Bot 或创建临时对话。新方案须区分受理、排队、启动、拒绝和送达不明，记录创建失败时的资源归属 |
| 占用名额 | [AssignmentService](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L94-L139) 在串行操作中维护一份 [AssignmentQueue](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment-queue.ts#L15-L48)。新任务跨事项共享[每用户 20 个名额](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/contracts.ts#L60-L64)。[startPending / occupied](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment-queue.ts#L102-L148) 按排队时间启动，计入执行中及已提交待启动的任务 | [Queue](../plugins/roamblocks-bunny/queue.ts#L61-L70) 默认也为 20。[claim](../plugins/roamblocks-bunny/queue.ts#L350-L369) 在单个库中按顺序取单，计入 `dispatching/running/uncertain`。未收报可能长期占位。目标是统一记账并单列送达不明，不能因回执超时自动再派 |
| 释放与恢复 | [队列事件订阅](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/initialize.ts#L79-L109) 监听开始、终态、审批与提问。[release / waiting](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L439-L464) 让出名额，待核验也不占位。[assign](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L655-L698) 续派沿原任务，绕过新单准入。等待站长的原轮恢复也不重新准入 | [resume](../plugins/roamblocks-bunny/queue.ts#L451-L484) 加轮重排，[sync](../plugins/roamblocks-bunny/tools.ts#L406-L411) 可显式推进队列。建议让运行时自动推进已有授权的任务。续派继续排队，原轮恢复单独验证并发限制。上游的 20 不能视为所有路径的硬上限 |

上游 [recordSession](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L979-L1007) 记下独立执行会话、代理、模型、目录和指派用途，`parentSessionId: null`。[bunnyAssignmentTasks](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/schema/bunny-store.ts#L64-L119) 用唯一索引约束执行会话。任务归属由任务记录维护。现用 [sent](../plugins/roamblocks-bunny/queue.ts#L382-L398) 同样检查临时对话不可复用给别单，但长期 Bot 发信走另一个分支。

### 位置、工作树、模型和执行权限

- [candidateProjectDirs / project](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L610-L652) 从登记的项目和事项关联目录解析目标。[executionLocation / executionProject](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L1041-L1092) 将字面值 `default` 指向事项产物目录。省略时尝试[合适的启动目录](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/execution-location.ts#L295-L316)。本地 [local / verifyWorker](../plugins/roamblocks-bunny/tools.ts#L64-L100) 以当前主会话的位置为起点。独立总管应按授权项目定位，避免把总管私人目录当成项目目录。
- [projectStart](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/execution-location.ts#L334-L364) 只为明确要求工作树的 Git 项目创建隔离分支。[enterSubPath](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L1094-L1111) 在子目录未进入提交时可回到工作树根并提示。本站若授权范围只含子目录，应暂停并说明缺失。沿用 [TaskTrees.prepare](../plugins/roamblocks-bunny/worktree.ts#L268-L309) 与 [release](../plugins/roamblocks-bunny/worktree.ts#L325-L357) 的归属检查。执行者未停、目录身份变动、存在未提交或忽略文件时保留现场。已有 Bot 不能通过现用建单指定任务工作树。
- [任务模型设置与 buildLocalAssignmentTools](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L502-L515) 不接受模型自行指定任务模型，实际选择取自站长设置。[checkedAssignmentModel](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/permission/task-preparation.ts#L11-L35) 在创建目录前核对能否解析模型。现用 [assignment_create](../plugins/roamblocks-bunny/tools.ts#L248-L278) 允许临时执行者按单指定模型、取总管默认值或继承 Pi，已有 Bot 保持原设置。建议由运行时校验获准的模型，缺失时明确报告，不让总管自行改档。
- [createAssignmentPermissionDecisions](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/permission/decisions.ts#L71-L112) 结合归属、[权限模式](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/permission/decisions.ts#L257-L273)和[受保护路径](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/permission/protected-paths.ts#L26-L44)。[dispatchAllowance](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/permission/decisions.ts#L133-L168) 对归属明确且项目可解析的派单有放行特例，可能覆盖项目拒绝。本站保留站长授权边界。[管理端决定](../plugins/roamblocks-bunny/management.ts#L36-L55)写入 [本轮审批](../plugins/roamblocks-bunny/queue.ts#L422-L430)，它不能放宽执行端原生权限。工作树只隔离版本和改动，文件访问、命令、网络及发布权限仍须独立检查。

## 执行角色和核验权限

[taskAgent](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/session/bunny-composition.ts#L1046-L1056) 解析指定名称或主执行身份。[普通 task 的角色说明](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/builtin-defs.ts#L299-L318)按交付物区分修改、查证和评审。下表区分角色声明、实际调度和权限。工具出现在清单中，只证明该声明包含它。

| 身份 | 固定版的实际依据 | 现用行为与本站目标 |
| --- | --- | --- |
| `worker` | [负责交付与验证](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/worker/system-prompt.md.hbs#L1-L18)。[角色工具](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/worker/agent.md#L1-L20)含读写、命令和部署。Bunny 的前台助手名单不含 worker | 现用普通单默认 worker。[spawn](../plugins/roamblocks-bunny/transport.ts#L164-L184) 使用 `fresh`，未指定 worker 的正向工具清单。目标是一单一执行会话，只给本单范围内的操作，无默认发布、部署或再派权 |
| `explore` | [只查证，不作验收裁定](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/explore/system-prompt.md.hbs#L1-L24)。[声明](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/explore/agent.md#L1-L14)含 Bash。[createToolContext](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-execution-preparation.ts#L428-L454) 只为受信内置 explore 设置只读文件标志，[前台调用](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-pi-tools.ts#L489-L499)将它带到[沙箱策略](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/sandbox/local-sandbox-service.ts#L343-L351) | 现用 [checkTools](../plugins/roamblocks-bunny/transport.ts#L84-L99) 接受 `read` 和 Pi 保留工具。目标是受限只读查证，不能写入或代派。没有实测上游在每种沙箱配置下的效果 |
| `verifier` | [核对已有成果](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/verifier/system-prompt.md.hbs#L1-L18)。[声明](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/assets/agents/verifier/agent.md#L1-L18)也含 Bash。不能把上述 explore 专用检查推及所有 verifier | 现用 [reviewOf / reviewRound](../plugins/roamblocks-bunny/queue.ts#L339-L346) 绑定被验轮次，[checkReviewers](../plugins/roamblocks-bunny/queue.ts#L275-L293) 保护活动核验。目标是证据和轮次对应，产出者不得自批。需要测试时只给获准的隔离验证能力 |
| `mavis` | [PRIMARY_AGENT_NAME](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/agent/builtin/definitions.ts#L101-L118) 是主执行身份。普通 `task` 不派它，[assignment_create](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L241-L256) 可采用用户的主执行身份 | 现用 [role](../plugins/roamblocks-bunny/queue.ts#L295-L303) 可填 mavis，临时派发未按此名称装配上游代理。目标是明确解析身份并限权，缺少合适执行者时说明阻塞 |

### 三种容易混淆的核验路径

1. Bunny 的静态声明中助手列表为空。[产品配置](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/config/src/bunny-config.ts#L495-L506)默认启用助手，[builtinCoordination](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/agent/application/agent-profile.ts#L170-L185) 加入 explore 和 verifier。[restrictTaskToHelperAgents](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/local-turn-tool-authority.ts#L231-L258) 校验名单并强制在前台返回。同轮等结果不适合代替后台长任务。
2. [verdictGate](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/session/bunny-composition.ts#L1069-L1075) 默认关闭。关闭时工具[拒绝独立的 review_of 委托](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L554-L571)。开启后，[VerdictWakeDelivery](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/verdict/verdict-wake.ts#L72-L96) 可单独唤醒指派者，[读取核验意见](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L361-L376)后仍要决定结案或返工。
3. Goal 使用 [createGoalSubagentVerifierRuntime](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/agent/goal-subagent-verifier.ts#L45-L72) 的专用只读配置。[Goal 扩展](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/agent/goal-subagent-coordinator.ts#L201-L230)按运行标识检查工具调用。普通委托不能直接继承这份保障。

## 回报如何回到原任务

### 现用版的两条传送路径

- 临时执行者由 Pi 的 [Anchor 和 carrier](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tasks.ts#L1-L13) 维持。[carrier](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tasks.ts#L169-L211) 等待提交结算，在完成自己的事务中登记回报。[DeliveredDoc](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tasks.ts#L84-L110) 按发送者记已送回答。主对话发起的任务回到[送回当时的 main](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tasks.ts#L236-L252)。[report](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/subagents/tasks.ts#L389-L401) 用 `whenBusy: "steer"` 把回报送入忙碌主对话的下一步。可借鉴结算与防重，须调整目标和时机，避免把回报插入当前回答。
- 已有 Bot 收到的是 [messageFor](../plugins/roamblocks-bunny/transport.ts#L29-L45) 生成的消息，普通最终回答不会自动送给 Bunny。Pi [decided](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/agent-to-agent/broker.ts#L176-L201) 核对当前网络、收件人和回信权。[回信额度](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/agent-to-agent/store.ts#L86-L114)按会话对消耗，[broker](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/agent-to-agent/broker.ts#L91-L129) 对回执不明的发送保留已消耗状态。只靠一次来信提供的回信权，无法保证能分别回报进度、阻塞和最终结果。
- 两条路径最终都依赖 [beforeRequest](../plugins/roamblocks-bunny/worker.ts#L291-L321) 调 [collect](../plugins/roamblocks-bunny/transport.ts#L276-L316) 扫总管输入。[parse / readReport](../plugins/roamblocks-bunny/transport.ts#L203-L242) 校验作者和报文，临时执行者首轮允许无协议头的原生结果。[Queue.report](../plugins/roamblocks-bunny/queue.ts#L405-L419) 校验当前轮次、来源和事件 ID。可保留这些校验，仍缺运行时直接登记每轮结束、主动唤醒和恢复的统一依据。

### 固定版有两条配合的通知路径

[initializeAssignments](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/initialize.ts#L18-L44) 先把事件限定在协调者拥有的会话内。终态事件可能先于轮次结束的持久化提交。需要同时观察运行时事件和提交后的状态。

| 时点 | 可复查的实现 | 对交付的影响 |
| --- | --- | --- |
| 运行时发布结束事件 | [AssignmentReportService](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L116-L180) 订阅事件。[observe / recordRound](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L508-L547) 处理完成、失败和中止，按会话和轮次写 `task.round_ended`。[队列订阅](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/initialize.ts#L79-L109)独立处理名额 | 结束事实进入历史。记下结束与向总管报告是两个动作 |
| 轮次结束已提交 | [services.ts 的归属判断](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/services.ts#L1426-L1438) 接入 [withAssignmentTurnSettlement](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/session/assignment-turn-settlement.ts#L5-L31)，仅通知协调者拥有的会话，包括协调者自身。[turnSettled(sessionId)](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L429-L437) 标记状态待刷新并调用 [reports.settled](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L202-L211) | 此刻才适合重读已提交的状态。总管刚结束自己的轮次时，也会重新安排暂存的报告 |
| 确定是否回报 | [recordReports / roundEnded / reportSignal](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/origin-routing.ts#L204-L249) 核对归档、`reportBack`、已报键和终态。[recordGate / reportGate](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L745-L775) 核对发起者、待答、后台活动和当前指派者 | 有问卷未答或仍在执行时保留状态。站长在任务会话直接输入的轮次要与指派轮区分 |
| 归属与去重 | [sameAssignment / reportKey](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/origin-routing.ts#L148-L179) 用指派者和指派时间区分委托。通常按轮次标识结果，普通失败按本次指派和错误去重。[currentReports](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L946-L984) 丢弃已被新轮取代的旧报告 | 同一执行会话多轮返工时，迟到结果不能覆盖当前轮。尽力记录丢弃原因。历史写入失败也会丢弃过时报告 |
| 忙时暂存与投递 | [redirect / flush](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L865-L912) 复核当前根，按[来源会话](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/origin-routing.ts#L29-L63)分批。[deliver](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L920-L943) 以 `allowQueue: false` 提交独立回报轮，取得轮次 ID 后再[确认回报](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L1015-L1044) | 忙时留在服务内的批次中，避免插进站长当前问题。送达回报轮与站长看到最终答复仍是两步 |
| 启动与补偿 | [recoverAssignments](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/application/session/bunny-composition.ts#L1160-L1167) 先清理失去对应会话的任务。[recover](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/initialize.ts#L125-L135) 重建状态、恢复排队，再由 [ready / recoverRound](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L225-L273) 复核最后一轮和中断。[有限重试](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L310-L342)补偿遗漏 | 普通待投批次在进程内。重启依靠持久事实重建。不能据此承诺每个中间事件都恰好送达一次 |

[openInSpace](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/drizzle.ts#L220-L232) 和 [transition / run](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/drizzle.ts#L500-L553) 在 Bunny 库事务内写任务、事项关联和相应历史。[assignmentTransitions](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/transitions.ts#L25-L53) 定义状态变化，[事件类型](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/events.ts#L8-L31)与 [diffTaskEvents](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/events.ts#L72-L88) 描述历史。独立观察者用 [appendEvent](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/assignment-tasks/repo/drizzle.ts#L315-L350) 追加事件，[唯一索引](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/schema/bunny-store.ts#L169-L185)约束去重键。共享会话库另查存在性并刷新时间，删除竞态有补偿，不存在覆盖两库和消息投递的单一事务。

[旧方案](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/方案-兔子.md#L21)把任务报告误指向了诊断反馈文件。[reviewedReport](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/text-review/report-reply.ts#L48-L65) 处理回复和摘要，[renderTaskReportBody](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/text-review/report-reply.ts#L156-L184) 组织标准和证据，[coordinator-text 的 renderTaskReport](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/coordinator-text/events.ts#L85-L119) 渲染正文。[createBunnyFeedbackReport](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/bunny/feedback-report.ts#L122-L147) 采集诊断反馈，有[七天窗口](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/bunny/feedback-report.ts#L26-L33)。最终面向站长的答复另走 [send_to_user 展示逻辑](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/runner/output/send-to-user-display-projection.ts#L121-L140)。

### 查询、核验与结案

现用 [assignment_summary](../plugins/roamblocks-bunny/tools.ts#L282-L309) 每次按一个 ID 读取任务和事件。[Queue.review](../plugins/roamblocks-bunny/queue.ts#L440-L449) 要求当前轮处于 `reported`，检查已有核验关系并记录通过或退回及理由。[resume](../plugins/roamblocks-bunny/queue.ts#L451-L484) 复用原任务、增加轮次、清掉当前报告并重排。旧轮仍在历史中。现有检查无法单凭备注证明交付证据齐备。

上游有两条结案路径，直接照搬工具名会改变站长的操作结果。

- **显式结论**。[assignment_summary](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L658-L677) 是写操作。[AssignmentService.summarize](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L171-L223) 先核实归属、各项结论和后台工作，再记录整批结论。需要返工时由 [assignment_send](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/agent-tools/src/desktop/local-assignment-tools.ts#L614-L654) 发回原任务。
- **普通核验轮的自动结案**。对于 Bunny 发起、已完成且未启用独立核验门槛的轮次，[回报确认](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L1021-L1043)可登记待核验状态。[reviewEvent](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L549-L570) 与 [finishReview](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L617-L647) 检查轮次、待答和状态。若核验轮成功、任务仍完成且没有[独立核验或后台工作阻挡](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/conclusion-facts.ts#L44-L63)，[reviewedCompletion](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/report.service.ts#L650-L687) 可用报告摘要自动结案，标为 `automatic: true`。因此工具说明无法完整描述运行行为。

建议本站只在明确验收后结案。即使总管正常结束一轮核验，也不能代替核验决定。核验逐项对照站长标准和当轮证据版本。缺证据就列出缺口，退回原执行者。中途回报、收到消息、读取结果和空闲均不结案。停止也要与取消分开。现用 [assignment_cancel](../plugins/roamblocks-bunny/tools.ts#L310-L319) 只改本地记录。[assignment_stop](../plugins/roamblocks-bunny/tools.ts#L343-L359) 仅能停止当前轮的临时子代理，[stop](../plugins/roamblocks-bunny/transport.ts#L196-L201) 还会检查 Pi 返回的停止确认。上游 [setCompletion](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L225-L254) 对已开始的任务先请求实际停止。本站须核实停止结果，不能用取消任务的动作终止整个项目 Bot。

### Pi 适配的可行性与缺口

| Pi 接口 | 现成保证 | 仍需 RoamBlocks 验证或补齐 |
| --- | --- | --- |
| [提交结算](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/session/transaction.ts#L1113-L1125)和 [#notify](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/session/transaction.ts#L1148-L1157) | 配置了 `notify` 的提交在结算事务内向指定任务发 `SubmissionSettled`。目标拒收时原事务仍能成功 | 验证能否给每次获准的执行提交绑定可恢复接收任务。覆盖拒收、信号已送但业务未记账、进程重启和跨会话归属 |
| [noteRunEnd](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/run-ends.ts#L63-L68)、[followRunEnds](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/run-ends.ts#L89-L95) 和 [onRunEnd](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/packages/durable/src/harness/types.ts#L1226-L1232) | 提交发布后通知观察者。进程在回调前退出时不会补发 | 可用于及时刷新。必须另有可恢复的结算事实，不能单靠回调、定时扫描、聊天历史或模型自述收报 |
| [SessionControl.send 的 ServerInput](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/contract.ts#L694-L712) | 显式指定对话，同一作者和请求 ID 可防重复放入。忙时可选 `followUp` | 默认目标可能随 main 改变。队列收下消息也不能证明已开始独立回报轮。需要实际回执、当前根校验、忙时暂存和送达记录 |
| [ControlAnswer / SessionControl](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/contract.ts#L714-L745) | 可见 `working/idle` 和最近的最终回答 | 不携带完整委托和证据归属。主对话只取运行时授权的任务状态，不读取项目聊天来拼接进度 |

## 进度、事项和近期约定

### 查进度和联系执行者分开

现用 [snapshot](../plugins/roamblocks-bunny/worker.ts#L253-L258) 取 [pendingSummary](../plugins/roamblocks-bunny/queue.ts#L216-L241) 的总数、排队数和最近 8 项未结任务。第 9 项即使是待批也可能不出现。任务仍存在，站长需要另查。[sent](../plugins/roamblocks-bunny/queue.ts#L382-L398) 在拿到派发确认后即可写 `running`，缺少能说明正在做哪一步的运行时证据。

MiniMax 的 [createAssignmentFacts](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/status.service.ts#L38-L110) 汇总排队、审批、提问、最近执行轮和后台任务。异步问题出现时仍可能继续执行。[AssignmentActivityService.current](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/activity.service.ts#L82-L119) 优先读活动流，缺失时可取最近助手消息。[AssignmentUpdateService](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/update.service.ts#L18-L36) 根据[相关事件](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/update.service.ts#L103-L137)重算状态。[reportPending / reviewing](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/assignment.service.ts#L809-L837) 单列待投递与核验中。活动摘要有来源差异，不能单凭沉默判定完成或失败。

[AssignmentStateView](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/assignment-state-view.ts#L53-L95) 根据已发布状态和任务记录重建视图。组装上下文时默认最多等 200 毫秒。刷新超时可以返回旧视图，首次加载未完成则标明只有部分数据。本站要让站长知道进度的截止时间和缺失范围。

[AssignmentSnapshotService.render](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/snapshot.service.ts#L104-L138) 读取任务、近期约定、事项和投递基线。[renderTaskDelta](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/state/task-delta.ts#L72-L94) 优先列待处理、出错、刚结束、执行中，最多 10 行。未展示项按类计数，留待后续投递。[createAssignmentStateDelivery](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/snapshot-reminder.ts#L124-L154) 只为总管主对话准备上下文，[匹配历史提交](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/snapshot-reminder.ts#L222-L241)后才推进基线。[renderTaskSnapshot](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/orchestration/snapshot.service.ts#L493-L505) 可提示状态已过期。这给出了防止旧审批被新动态淹没的依据。

建议状态查询只读可见事实，列出来源、最近更新时间、已验证进展、阻塞、需要谁决定和未测项。遇到没有新证据的任务，说明时间和未知项，不自行发信。需要联系时按明确授权另行操作。辅助参考 [DeepSeek 原型的 Tickets.requestStatus](https://github.com/deepseek-ai/dsh-superagent-prototype/blob/8c32a9dc5d72c033816c6a8110b37f40cf94fba4/src/core/tickets.ts#L146-L156) 只向满足等待条件的执行者追加输入。这是一次联系，不能代替查询或结算。

### 事项空间与工作状态台账

| 数据 | MiniMax 的机制 | 现用差异与保留范围 |
| --- | --- | --- |
| 事项空间与 `context.md` | [BunnyWorklineService](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/bunny/orchestration/workline.service.ts#L31-L74) 提供事项、目录、目标和简报。[context.md](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/files/library/space-context.ts#L16-L30) 存放于事项目录。[readSpaceContext](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/files/library/space-context.ts#L224-L231) 对缺文件返回空，[currentSpaceContext](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/files/library/space-context.ts#L258-L272) 与 [writeSpaceContext](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/session-system/files/library/space-context.ts#L299-L319) 防止旧版本覆盖站长修改 | [rb_spaces / rb_space_sessions](../plugins/roamblocks-bunny/state.ts#L37-L53) 把背景写在 SQLite。[spaceUpdate](../plugins/roamblocks-bunny/state.ts#L164-L209) 的版本检查可选。应保留事项归属并强制检查写入版本。首轮不迁移正式背景，也不让模型直接写项目文件 |
| 近期约定台账 | [working-state ledger](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/schema/bunny-store.ts#L200-L221) 存更正、约束、待答和背景缺口。[workingStateScope](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/working-state/entries.ts#L47-L70) 仅允许背景缺口限定到已有事项，其余是全局项。[WorkingStateService](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/working-state/working-state.service.ts#L89-L156) 管理条目，[确认、过期](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/working-state/working-state.service.ts#L243-L290)和[事件序号](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/schema/bunny-store.ts#L262-L283)用于追溯与防重 | 本地 [ledgerAdd / ledgerList](../plugins/roamblocks-bunny/state.ts#L221-L276) 允许多种约定按事项保存并过滤过期项，[ledgerClose / brief](../plugins/roamblocks-bunny/state.ts#L279-L310) 负责关闭和简报。迁移时不能把项目约定自动扩大为全局约定，也不能把待答问题写成决策 |
| 给执行者的上下文 | [执行提醒](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/service/assignment/execution-reminder.ts#L23-L49)选取事项目标、约定、摘要及有效全局约束。[delivery baseline](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/schema/bunny-store.ts#L295-L309) 按总管会话记录已送达的状态 | 本地 [messageFor](../plugins/roamblocks-bunny/transport.ts#L29-L45) 发送目标、当轮内容和标准，未自动注入同一组事项背景。只提供本单获准资料，记录版本，防止跨项目混入私聊和无关约定 |

## 收发消息和执行者生命周期

[桌面调研](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/调研-兔子.md#L50-L52)和[旧方案](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/方案-兔子.md#L27-L29)记录了 `bunny_inbox`、`bunny_outbox`、`executor_tasks`、`assignment_executor_*` 和 `assignment_peer_*`。在固定提交全树检索表名及对应驼峰写法，未找到这些表的公开实现。[queuesPeerDelivery](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/shared/src/agent-coordination.ts#L135-L138) 只判断排队配置，[peerSessionEnvelope](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/payload/peer-session-envelope.ts#L21-L41) 封装来源，[协调者回复提示](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/harness/src/agent-host/assembly/payload/peer-session-envelope.ts#L57-L71)说明回信限制。迁移中的 [telemetry outbox](https://github.com/MiniMax-AI/minimax-code/blob/83d6ef829e74471eef2ab0adfac9fad361c71967/packages/local-runtime-v2/src/infra/db/bunny-store-migrations.ts#L310-L340) 用于埋点，随后已删除。上述证据无法推出桌面进程间协议、确认时机和恢复保证。

下表列出 RoamBlocks 需要验证的职责。收件箱和发件箱在这里指可恢复的接收、待送和确认记录，不预设表名或进程数量。

| 对象 | 建立与路由 | 停用、故障和恢复 |
| --- | --- | --- |
| 站长与总管 | 关联私人根会话、指派者和获准的回复目标。回复站长、报告给总管、同步状态分别记录 | 重启恢复同一身份。旧根停用后不得再调工具。无法确认新根归属的消息保持待核实 |
| 已有项目 Bot（peer） | 站长保留直聊入口。按事项、稳定身份、可见性和授权查找，执行委托另绑任务会话。现用 [pump](../plugins/roamblocks-bunny/tools.ts#L102-L125) 只复核已知目标绑定 | 直聊回复不能算委托结果。解绑、归档、撤权后拒绝新发送，旧回报隔离核查。取消一单不能关掉整个 Bot。长期身份到单次任务会话的映射仍需本站设计 |
| 临时执行者（executor） | 明确允许后才创建，记录创建者、执行身份、会话、工作位置、轮次和标准。续派核对原执行者、原目录和授权 | 会话丢失时说明阻塞，不按名字猜替代者。结案后保留证据。清理前[检查未结束的工作](../plugins/roamblocks-bunny/tools.ts#L388-L403)，只释放本单创建且获准清理的资源 |
| 派发与收报 | 派发请求、执行结算、回报投递和验收结论分别防重。将任务、会话、轮次、事件、来源和回执对应起来 | 未送可恢复。已确认不重复展示。送达不明沿用 [recover](../plugins/roamblocks-bunny/queue.ts#L505-L515) 与 [reconcile](../plugins/roamblocks-bunny/tools.ts#L320-L343) 的保守处理，核实前不重派。跨库中断须能查到未完成的是哪一步 |

## 第一期最小验收与实施边界

### 建议先验一条完整委托

用虚构书展数据和一个隔离执行会话验总管。先用已有测试身份模拟项目绑定，不开发新项目 Bot。临时执行者跑通后还必须单独验证已有项目 Bot 的授权、回报和直聊隔离，才能声称支持真实项目路由。

**最短试用步骤（实现后）**

1. 先问“书展排期有冲突怎么办”，应只聊天。再明确交办“请书展项目 Bot 核对 10:00 至 11:00 与 10:40 至 11:20 两场活动，附上依据”。应只受理一次，出现一张有执行者、范围和标准的任务。
2. 执行中与总管闲聊，再问一次进度。主对话能正常回应，进度查询不增加执行者收件数。让执行者在总管回复时结束，站长不再输入。当前回答完成后，应自动看到归属于该任务的报告。
3. 第一轮只报“有冲突”。核验应指出缺少时间依据。退回同一执行者，第二轮应给出重叠区间 10:40 至 11:00、共 20 分钟。核实标准后明确验收，历史保留两轮和一次结案决定。

### 还要通过的反例

| 验证场景 | 必须观察到的结果 |
| --- | --- |
| 在总管模型清单、直接执行、嵌套、插件重连和原生子代理入口尝试项目操作 | 禁用能力不可达，运行时拒绝伪造请求。测试目录无写入，未获准会话无消息。内部正常编排可独立审计 |
| 重复交办、同名目标、伪造回信、已解绑、未授权工作树和已有会话直聊 | 同一请求只建一单。歧义和失权不发送。直聊或错来源不能代替回报。目录越界无副作用 |
| 两个事项共用一个测试名额，第一单等审批、恢复、续派或失败 | 记录各次占位与释放，按序启动。恢复时不超出本站选定上限。被 8 条新动态挤出的旧审批和超过 10 项的变化仍可追查 |
| 先发终态后提交、异步提问、后台任务仍在跑 | 不提前结案。明确显示正在执行、待答、等待核验或证据不足。审批决定只作用于指定轮次 |
| 在受理后、结算后、收报后和确认前分别强制重启 | 已登记事实可恢复。漏报可追查，已确认结果不重复显示。回执不明只提示核实，不自动重派 |
| 忙时连续来报、同一事件重放、旧轮迟到、根会话切换或任务删除 | 不插入当前回复、不串单、不覆盖新轮。无法归属的事件留下可检查记录，不投给无关会话 |
| 证据缺失、核验轮正常结束但未裁定、停止失败和工作树有改动 | 保持待验或显示阻塞，不自动通过、不假报已停、不删除成果 |

### 暂缓的工作

- 不恢复普通主对话挂载 `rb__bunny` 的增强方案，不靠追加提示词、进度工具或聊天扫描替代身份隔离和轮次事件。
- 不凭桌面表名推断收发与执行器协议。未证明身份、工具、事件和回执边界前，不扩展自动核验、其他项目 Bot、远程执行或整套任务界面。
- 不修改 Pi 基座，不迁移正式数据，不热更新、部署、推送或合并。后续实施按[源码依据与交付验收](工程规范.md#源码依据与交付验收)逐项记录依据、适配、检查结果和未覆盖项。

### 本轮实测与待决定事项

已核对固定版本源码、正式副本和脱敏工具统计。可在 RoamBlocks 运行 `git diff --exit-code 63891f7 -- plugins/roamblocks-bunny` 核对运行源码。可在 MiniMax 检出目录用 `git rev-parse HEAD` 确认版本，再用 `git grep -inE 'bunny_(inbox|outbox)|assignment_(executor|peer)|executor_tasks|bunnyInbox|bunnyOutbox|assignmentExecutor|assignmentPeer' HEAD -- .` 复查表名，预期没有匹配，退出码为 1。

旧路线曾在隔离 Pi 和脚本模型下试跑。忙碌联测未取得预期的 `working`，对应改动已撤回。未运行新架构、上游桌面客户端、真实外部模型、故障注入或站长试用。上述验收用例均待实施。

审计时尚未确定执行调度的归属。若由 RoamBlocks 接管调度，也需承担更多会话恢复、停止和兼容测试。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

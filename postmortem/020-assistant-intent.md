# PM-020 聊天委托被做成了手动填表

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-020 |
| 级别 | P1 核心功能不可用 |
| 影响 | Windows 首版能聊天，但站长不能在 Mio 主聊中用对话派发任务或创建计划。 |
| 发生时间 | 第二阶段 Demo 使用显式模拟交办。第三阶段正式首版沿用手动操作，偏差于 2027 年 1 月 1 日首次试用时暴露。 |
| 修复 | 尚未实施。[#290](https://github.com/lmy414/RoamBlocks/issues/290) 只做复盘和文档修订。 |

## 发生了什么

站长原本只需在聊天中说清要办的事。Mio 应沿用前文，在授权范围内调用工具，把项目委托交给对应的项目负责人。正式版却要求站长从聊天点进交办页，再选项目并填写任务。首版也没有可从主聊调用的计划创建工具。

## 时间线

| 节点 | 可核对的记录 |
| --- | --- |
| #38 | [决策](https://github.com/lmy414/RoamBlocks/blob/c306e9a47960f68227355497456772f2037c2f86/docs/决策记录.md#L19-L23)明确以对话为入口。[当时的产品需求](https://github.com/lmy414/RoamBlocks/blob/c306e9a47960f68227355497456772f2037c2f86/docs/产品需求.md#L21-L25)已排除固定口令和派单表，也已区分讨论与委托。 |
| #140 | [第二阶段 Demo](https://github.com/lmy414/RoamBlocks/blob/d3d877ec07c840f10675c5d0920b055752c6f50c/apps/desktop/delegate_scene.go)用固定标记或显式界面操作触发模拟交办。它可验证任务进度和恢复，不能证明自然对话可以派单。 |
| #173 | [Pi 桥接](https://github.com/lmy414/RoamBlocks/commit/f255f6dcfdca2d8df51c0c4a7f691ec222141a81)接通原生会话、回执和受限文件工具。它解决了隔离执行的限制，没有提供主聊办理业务所需的工具。 |
| 第三阶段 | [#216](https://github.com/lmy414/RoamBlocks/commit/4a336668c6793c8469313555b1636769154e8b40)让手动交办调用真实服务。[#219](https://github.com/lmy414/RoamBlocks/commit/65e078d8d518cc11237fdb92d63bd0365dde583f)将记忆与定时计划页面接入服务。[#254](https://github.com/lmy414/RoamBlocks/commit/365a01396855ddc17b35b3ad6e598c67d9d18e12)统一真实聊天与历史定位，仍保留手动入口。[#255](https://github.com/lmy414/RoamBlocks/commit/aa0dda158a3a87f2cfddfae19c6040faebe29284)收窄手动交办的写入范围。页面接通后，Mio 仍不能在主聊办理这些业务。 |
| 首装与文档清理 | 首次试用暴露差距。[#289](https://github.com/lmy414/RoamBlocks/pull/289)为 #288 整理了 15 条反馈，订正产品描述和验收口径，未改实现。 |

## 根因

### 统筹在拆分和设计时换掉了执行者

本次统筹把站长的意图翻错了。拆分时把“站长在聊天里委托，Mio 实际调用工具”改成“站长填表，客户端调用服务”。第三阶段设计保留了 Demo 的显式操作方式，没有把助手执行、授权核验和结果回查作为主聊的交付条件。旧决定已经写清，无需站长重说。漏验让偏差进入首版，但偏差始于拆分与设计。

以下按[第三阶段交付源码 `bbaede8`](https://github.com/lmy414/RoamBlocks/tree/bbaede8368aefaab3af7c11c996634aa4ff5113d)核对。

| 位置 | 实际行为 |
| --- | --- |
| [桌面输入栏 `live_chat.go`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/apps/desktop/live_chat.go#L628-L689)和[任务表单 `live_tasks.go`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/apps/desktop/live_tasks.go#L673-L715) | 发送走 [`message.send`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/apps/desktop/live_client.go#L1588-L1596)。“交办”打开手动表单。站长选项目并填写标题、内容和验收条件后，`AssignTask` 调用 `task.assign`。 |
| [服务 `runner.mjs`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/services/mio/runner.mjs#L64-L107)和[运行时 `runtime/index.mjs`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/services/mio/runtime/index.mjs#L185-L224) | 普通 `chat` 的文件授权和路径清单为空，聊天可以获得[只读进度快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/services/mio/runtime/index.mjs#L6-L21)。运行时只给执行和审查轮次传入按授权解析的文件清单。 |
| [桥接 `server.ts`](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/plugins/roamblocks-bridge/server.ts#L229-L265)和 [worker.ts](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/plugins/roamblocks-bridge/worker.ts#L107-L201) | 服务端按会话、请求和路径核验授权。普通聊天的工具列表为空。获准的执行和审查轮次只可列出和读取授权文件，只有获准写入的执行轮次能替换文件内容。桥接未提供项目创建、交办、计划创建或记忆写入工具。 |

### 技术验证跳过了主聊主动派单

[原第三阶段验收清单第 38 行](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/Mio桌面端第三阶段验收清单.md#L38)要求先做普通对话，再由站长从输入栏点交办。该步骤核对普通聊天不建单、单笔任务、状态和依据一致、未验收不结案，却未要求 Mio 从对话发起派单。该行是验收步骤，不是站长通过记录。

[客户端联测第 121 行](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/services/mio/acceptance/client.test.mjs#L117-L131)先验证聊天不建单，随后由测试端另调 `task.assign`。[Pi 联测第 233 行](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/services/mio/acceptance/pi.test.mjs#L215-L245)也由测试端直接调用该接口。两者验证了建单后的进度、执行或审查，跳过了 Mio 从聊天发起操作的一步。正式载荷收到短回复，只证明回复通路可用。首轮试用还发现助手自称 Pi。短回复检查没有验证身份，也没验证办事。

## 站长受到的影响

以下按[首轮 15 条反馈](../docs/体验记录.md#站长反馈)区分主缺口和其他问题，不把它们归为同一故障。没有一项因文档修订而修复。

| 反馈 | 影响与已知范围 |
| --- | --- |
| 01、08 | 主缺口。输入栏、看板和任务详情都把交办交还给站长手动操作。已决定移除手动交办入口，保留跟进、审查和验收。 |
| 07、09 | 能力咨询暴露主聊不能调用项目 Bot 创建或计划创建工具。咨询应正常留存为聊天，不触发新建项目 Bot、任务或计划。这两条反馈没有验证明确委托后的办理结果。 |
| 04、10、11 | 已有独立产品取舍。新建 Bot 改为原地弹窗。移除手动记忆候选流程，关联菜单越界随入口移除，不单列修复。 |
| 03、05、06、15 | 分别是名称显示、模型切换入口、工具栏状态和文件空态布局问题。它们不能解释主聊不派单。 |
| 12 | 已核实未绑定项目时浏览器禁用。主聊授权方式待定。 |
| 02、13、14 | 目录被拒、终端不可用和文件功能不可用均未定位。复现后再查，不先放宽权限。 |

## 经验教训

界面能做的事不等于助手会做。交办从对话开始，验收也要从同一入口开始。用任务编号和实际结果核对谁发起、谁执行、用了什么授权。禁止用打开全部工具掩盖授权内的业务工具缺口。

## 预防措施

### 已落地的文档措施

- [x] #289 校正产品要求、反馈状态、工程任务与 PR 模板，要求说明入口、执行者和可观察结果。
- [x] #290 在[工程规范](../docs/工程规范.md#源码依据与交付验收)补充意图核对与验收证据要求。没有新增工具、权限或自动检查。

### 待办和回查

- [ ] 等站长定范围。后续统筹在拆分前写明对话入口、执行者、授权与预期结果，和既有决定冲突时先请站长确认。不把以下场景当成实施授权。
- [ ] 获准后，先用合成项目补正反例。先讨论方案或询问能否办，再用自然对话明确委托。讨论和咨询正常留存为聊天，不触发新建任务、计划等业务操作。明确委托后，由 Mio 调用获准工具。项目负责人收到一笔委托，主聊、项目 Bot 和看板可查同一任务编号、实际进度和审查结果，重开还能续查。测试端不得代建单。
- [ ] 核对计划、重复、失败和权限。明确授权才建提醒或周期计划，查得到下一次及执行结果。只改当次时保留后续安排，重启不重复触发。委托重试和重连沿用原编号，只建一笔。失败报出原因，送达不明先查，不声称完成。项目、范围或权限不明时先问，撤权后拒绝，不借用文件、终端或联网权限。
- [ ] 隔离检查通过后，站长从 Windows 正式入口试用[八条验收流程](../docs/Mio桌面端第三阶段验收清单.md#八条验收流程)。同时核对助手身份。代码、分项测试和文档都不能替代该验收。

## 相关文件

- [现行产品要求](../docs/产品需求.md#日常使用版的交付标准)和[长期计划场景](../docs/Mio.md#谁决定长期计划)
- [当前任务状态](../TASKS.md)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

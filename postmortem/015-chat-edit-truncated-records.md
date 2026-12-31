# PM-015 聊天编辑截断业务消息并覆盖交办回报

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-015 |
| 级别 | P0 丢数据（未合入隔离测试副本） |
| 影响 | 验收退回时两个独立本地测试副本里的 #22 合成任务聊天记录。8 条任务回报在聊天中消失，最后一条结案回报的消息编号所指向的内容被普通问答覆盖。没有正式窗口、正式数据、站长真实内容或其他工作树受影响。 |
| 发生时间 | 2027-01-01，验收退回复现时 |
| 修复 | 本单追加提交，提交信息 `fix(desktop): 保护业务消息并保留后续轮次` |

## 发生了什么

验收在真实 Windows 窗口使用已验收的 #22 合成任务复现，测试数据来自未合入分支的两个独立隔离副本。普通消息后发起交办，经过退回、复审和验收产生 8 条回报。

- 点击最后一条结案回报的「重新生成」后，该消息被普通问答重新流式覆盖，`delegate.reports` 的 `MessageIDs` 仍指向同一消息编号，账本与聊天正文不再一致。
- 编辑最早的普通站长消息并保存后，会话从 13 条消息只剩 4 条，8 项任务回报在聊天全部消失，任务账本和历史记录却没有同步变化。

两个副本都只存在于隔离测试环境，未写入正式工作台文件或用户数据。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 2027-01-01 | #144 初版合入候选分支，加入共享消息操作与场景回复 |
| 2027-01-01 | 验收退回，复现两处业务消息被普通消息操作改动 |
| 2027-01-01 | 本单增加业务消息来源保护、保留后续轮次、明确流式目标与用量记录，补集成测试和本复盘 |

## 根因

### 问题一：编辑重发静默截断后续消息

**位置**：`apps/desktop/chat_ops.go`

`RewriteUserMessage` 改写站长消息后直接截断其后的全部消息，没有检查后续是否包含交办来源、进度回报或其他业务记录。

问题代码：

```go
s.Messages = s.Messages[:idx+1]
```

修复后保留后续全部轮次，只改写目标普通站长消息：

```go
m.Blocks = []Block{prose(newText)}
// 不再改变 s.Messages 的长度与顺序
```

### 问题二：业务消息没有来源保护且暴露普通聊天操作

**位置**：`apps/desktop/chat_messages.go`、`apps/desktop/chat_ops.go`、`apps/desktop/delegate_scene.go`、`apps/desktop/schedule.go`、`apps/desktop/chat_memory.go`

共享消息列表对交办来源、交办回报、计划结果、通知和记忆来源等业务消息同样渲染「编辑重发」「重试」「重新生成」。`composerRegenerateMessage` 直接清空目标消息正文并重新流式写入，因此结案回报被普通问答覆盖，而 `DelegateReport.MessageIDs` 仍记录原消息编号。

修复后在消息上记录 `Kind` 业务来源，并以交办绑定与回报的 `MessageIDs`、计划执行记录的 `MessageID`、记忆来源与引用快照作为兜底，不按文案识别。普通聊天操作只允许作用于没有业务来源的普通问答，业务消息只保留复制并显示来源标签。逻辑入口同时拒绝操作，避免只靠隐藏按钮。

### 问题三：流式写入依赖隐式目标

**位置**：`apps/desktop/composer.go`、`apps/desktop/chat_ops.go`

`startStream` 只保存文本与请求编号，分批写入调用 `AppendMockReplyChunk` 查找流式消息。修复后为流式对象记录明确的目标消息编号，新增 `AppendMockReplyChunkFor`、`FinishMockReplyFor` 与 `StopGenerationFor`，非末条普通回复重新生成或停止时只作用于目标消息，不波及其他轮次和回报。

### 问题四：编辑与主动重新生成未记用量

**位置**：`apps/desktop/chat_ops.go`

#143 已合入 `SimulateChatUsage`，但编辑重发与重新生成没有记录请求编号。修复后编辑重发使用 `edit:<新回复编号>`，主动重新生成使用 `regen:<目标编号>:<序号>`，每次主动操作各计一笔，中断后的重试继续使用原 `chat:<请求编号>` 去重并保留引用。

## 站长受到的影响

仅在验收使用的隔离测试副本中丢失本地模拟聊天消息，没有真实数据、正式环境或用户文件受影响。问题在合入前修正，正式包未受污染。

## 经验教训

- 可编辑、可重试、可重新生成的共享消息组件必须携带来源保护，不能只凭消息外观判断。
- 编辑早期消息不能默认截断尾部，必须保留后续轮次和已存在的业务记录。
- 流式写入、停止和结束都要绑定明确的目标消息编号，不能依赖「最后一条」的隐式假设。
- 集成测试要覆盖聊天、交办、多轮回报、消息操作和重启的完整路径，并核对账本中的消息编号与聊天正文。

## 预防措施

已落地：

- [x] `apps/desktop/chat_messages.go` 增加 `MessageKind*`、`chatMessageProtection`、`chatMessageCanEdit`、`chatMessageCanRegenerate` 与 `chatMessageCanRetry`，业务消息来源标记与来源记录兜底识别不依赖文案。
- [x] `apps/desktop/delegate_scene.go`、`schedule.go`、`chat_memory.go` 创建业务消息时写入来源类型，已有交办来源消息在绑定建立时补标记。
- [x] `apps/desktop/chat_ops.go` 编辑重发保留后续轮次，重新生成与重试拒绝业务消息，流式读写按目标消息编号执行并记录 #143 用量。
- [x] `TestChatMessageOperationsProtectBusinessMessages` 覆盖交办来源与回报、计划结果、通知、记忆来源、旧存档无 `Kind` 兜底以及界面隐藏普通聊天操作。
- [x] `TestChatDelegateReportsSurviveEditAndRegenerateRestart` 覆盖普通聊天、交办两轮、8 条回报、尝试重新生成结案回报、编辑最早普通消息、对非末条普通回复重新生成、用量计数与重启后回报编号和文本全部保留。
- [x] `TestChatRewriteUserMessageKeepsAttachmentsAndLaterTurns` 覆盖编辑保留后续全部消息与附件。

待办：

- [ ] 后续新增计划、通知或其他业务消息类型时，必须在写入消息时设置消息来源类型或把消息编号登记到对应账本，并补同类保护测试。

## 相关文件

- `apps/desktop/chat_messages.go`
- `apps/desktop/chat_ops.go`
- `apps/desktop/composer.go`
- `apps/desktop/delegate_scene.go`
- `apps/desktop/schedule.go`
- `apps/desktop/chat_memory.go`
- `apps/desktop/chat_messages_test.go`
- `apps/desktop/chat_integration_test.go`
- `apps/desktop/docs/消息操作与场景化模拟回复.md`

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

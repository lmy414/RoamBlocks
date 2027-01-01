# PM-017 恢复旧消息时覆盖当前草稿

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-017 |
| 级别 | P0 丢数据（隔离验收候选） |
| 影响 | 当前会话里已保存的合成草稿被覆盖。 |
| 发生时间 | 2027-01-01，#226 实窗验收 |
| 修复 | #226 的追加修复提交 |

## 发生了什么

验收在隔离的 Windows 窗口使用合成数据。先发送并停止一条消息，再输入不同的草稿，等服务保存后点击旧消息的“恢复到草稿”。编辑框和服务端草稿都变成了旧消息，没有提示，也没有保留原草稿。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 2027-01-01 实窗验收 | 发现已保存草稿被覆盖，暂停创建 PR。 |
| 2027-01-01 修复复验 | 阻止覆盖，补原生控件和隔离服务回归。 |

## 根因

**位置**：[`apps/desktop/live_client.go`](../apps/desktop/live_client.go) 的 `RestoreMessageToDraft`。

旧实现直接把消息文本与附件写入 `draftText` 和 `draftAttachments`，再安排 `draft.save`。草稿版本用于校验写入顺序，却不能表示用户同意覆盖。

修复后，先校验消息归属，再确认草稿已读取且没有任何文本或附件。已有内容时只提示，不修改编辑框、待保存副本或服务端草稿。空草稿仍可恢复旧消息的文本和附件。

## 站长受到的影响

隔离验收中的合成草稿被覆盖，需要重新输入。未发现正式数据受影响。

## 经验教训

把历史内容带回编辑器前，要保护已有输入。只有附件的草稿也算非空。验收要同时检查编辑框和服务端草稿，不能只看按钮是否可点。

## 预防措施

- [x] `TestLiveRestoreDraftProtectsTextAndAttachmentOnlyInput` 点击真实 MyGo 控件，核对文本草稿、仅附件草稿和空草稿。
- [x] `TestLive226WithRealNodeService` 在隔离 Node 服务上确认阻止恢复后，草稿版本和附件没有变动。
- [ ] 由站长在隔离 Windows 窗口复验同一路径。

## 相关文件

- [`apps/desktop/live_chat.go`](../apps/desktop/live_chat.go)
- [`apps/desktop/live_attachments_test.go`](../apps/desktop/live_attachments_test.go)
- [`services/mio/chat.mjs`](../services/mio/chat.mjs)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

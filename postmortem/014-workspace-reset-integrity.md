# 事后分析：工作台重置失败后清空已打开扩展

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-014 |
| 级别 | P0 丢数据 |
| 影响 | 仅在一次性合成存档测试副本中复现：备份改名失败后用重置后的内存状态覆盖原档，丢失已打开扩展的数据，且没有生成备份。未影响实际用户和正式环境。 |
| 发生时间 | 2026-12-31 22:38 +08:00 |
| 修复 | Issue #164，分支 `mio/issue-164-s2resetfix`，基线 `2760f06` |

## 发生了什么

在 #137 的隔离原生窗口预验中，用一份合成工作台存档打开定时页和记忆页，并让测试进程占用文件：允许共享读写但不允许改名。触发工作台重置后，界面提示备份改名失败，但定时页的两条执行记录已经消失，记忆候选从 4 条变成默认 3 条。解除占用并正常关闭窗口后，原演示文件也被写入空的执行历史，没有生成备份。全程只涉及一次性测试副本，未触碰真实用户存档。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 22:38 | #137 隔离原生窗口预验复现备份改名失败：已打开的定时与记忆扩展被重置，关窗后原文件写入重置状态 |

## 根因

### 问题一

**位置**：`apps/desktop/workspace_store.go` 的 `WorkspaceStore.Reset`（基线 `2760f06` 第 499 行起）

问题代码：

```go
for _, ext := range exts {
	if err := callWorkspaceReset(ext); err != nil {
		resetErrs = append(resetErrs, fmt.Sprintf("%s: %v", ext.Key, err))
	}
}
// 扩展已重置；随后才备份已有文件。
backup, err := quarantineWorkspaceFile(path)
if err != nil {
	return finish(fmt.Errorf("workspace: reset preserve existing file: %w", err))
}
```

`ScheduleStore`（Key `schedule`）和 `MemoryStore`（Key `memory`）先被 `Reset` 成默认值，随后 `quarantineWorkspaceFile` 改名失败。失败分支只记录 `LastError`，没有恢复已重置的扩展和 Demo，也没有设置只读。于是内存里留下半重置状态，关闭钩子 `flushWorkspaceOnExit` 调用 `Flush` 把它当作正常状态写回原路径，覆盖原文件且没有备份。

### 问题二

**位置**：同上，扩展 `Reset` 部分成功与去抖保存窗口

问题代码：

```go
s.resetting = true
s.stopTimerLocked()
s.pending = nil
s.dirty = false
```

扩展 `Reset` 没有事前快照：一个扩展成功、另一个失败时，成功扩展无法恢复。重置开始时还直接清除去抖保存状态；即使备份成功，备份只会保存磁盘旧快照，刚修改但未到 250ms 保存延迟的 Demo 和扩展状态会丢失。现有 `TestWorkspaceResetFailureIsReported` 只验证单个 panic 扩展返回错误和原文件未变，没有覆盖两个真实扩展、备份改名失败、关窗写回以及未落盘修改。

## 站长受到的影响

无。问题仅在一次性合成存档测试副本中复现，未影响实际用户数据或正式环境。

## 经验教训

- 重置这类破坏性操作要先做可恢复快照，再触发任何扩展副作用；失败路径必须恢复内存状态并阻止关闭时的延迟保存覆盖原档。
- 原子备份不能等到新状态写盘后再考虑失败；原始文件字节在事务完成前不能被待写快照替换。
- 测试要覆盖真实扩展接口和多个失败点，而不只验证一个 panic 返回错误。

## 预防措施

已落地：

- [x] `WorkspaceStore.Reset` 入口快照 Demo、已注册扩展与未落盘修改；扩展 Reset 失败时按快照恢复已变更扩展，Demo 未变化不重建，保留页面持有的会话指针，见 `apps/desktop/workspace_store.go` 的 `captureWorkspaceResetSnapshot`、`restoreWorkspaceExtension`、`workspaceDemoSnapshotUnchanged`。
- [x] 备份改名、新文件写入或备份写入失败时恢复精确原字节（含只读坏档和未来版本），保留已有备份，标记只读并阻止关窗覆盖；修复后可重试，见 `workspace_store.go` 的 `rollbackQuarantinedFile` 和 `Flush` 只读分支。
- [x] 备份成功且存在未落盘修改时，新文件写好后再把重置前最新状态原子写入本次新备份，见 `workspace_store.go` 的 `workspaceResetDocument`。
- [x] 自动化回归：`TestWorkspaceResetRollsBackExtensionFailureWithRealStores`、`TestWorkspaceResetBackupRenameFailurePreservesRealStores`、`TestWorkspaceResetFreshWriteFailureKeepsOriginalAndPending`、`TestWorkspaceResetFailureRestoresReadOnlyBadFileBytes`，覆盖真实 `ScheduleStore` 与 `MemoryStore`、失败扩展、改名失败、写新文件失败、未落盘修改、已有备份和重试。说明见 `apps/desktop/docs/本地演示存储.md`。

待办：

- [ ] #137 站长菜单重置界面接入安全 `Reset` 后，在隔离原生窗口重新验证失败提示、解除占用重试和关窗不覆盖。

## 相关文件

- `apps/desktop/workspace_store.go`
- `apps/desktop/workspace_store_test.go`
- `apps/desktop/schedule.go`
- `apps/desktop/page06_memory.go`
- `apps/desktop/docs/本地演示存储.md`
- `postmortem/013-native-candidate.md`

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

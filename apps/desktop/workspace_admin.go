package main

// 站长菜单、工作台偏好与演示重置的共享逻辑（#137）。
//
// 本文件只操作本地演示状态：安全重置走 #130 的 WorkspaceStore
// （a.ResetWorkspace），先由底层按扩展顺序调用 Reset，再改名保留旧文件为
// 可恢复备份并恢复 Demo 初始数据。重置前后的关联缓存清理集中在这里，避免
// 旧窗口的模拟回复定时器、审批执行回调、页面草稿和工具选择在重置后写回旧
// 内容。所有状态和提示都在本机内存，不连接真实模型、终端、文件或后端。

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	// ownerPage 是站长菜单页，编号位于定稿 1..18 页之后，不改变原生页码回归。
	ownerPage = 19
	// prefsPage 是工作台偏好页，给外观与快捷键提供可复用的设置入口。
	prefsPage = 20

	adminLocalKey = "admin.state"
)

// adminState 是站长页与重置确认弹层的每 App 状态。
type adminState struct {
	confirmOpen *ui.Signal[bool]
	notice      *ui.Signal[string]
	noticeTone  *ui.Signal[kitTone]
	rev         *ui.Signal[uint64]
}

func newAdminState() *adminState {
	return &adminState{
		confirmOpen: ui.NewSignal(false),
		notice:      ui.NewSignal(""),
		noticeTone:  ui.NewSignal(kitToneNeutral),
		rev:         ui.NewSignal(uint64(0)),
	}
}

func adminStateFor(a *App) *adminState {
	if a == nil {
		return newAdminState()
	}
	if st, ok := a.Local(adminLocalKey, func() any { return newAdminState() }).(*adminState); ok && st != nil {
		return st
	}
	return newAdminState()
}

func adminBump(a *App) {
	if a == nil {
		return
	}
	st := adminStateFor(a)
	if st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

// adminStorageAbnormal 报告本地存储是否处于需要提示的状态：只读诊断或最近
// 一次读写/保存失败。
func adminStorageAbnormal(st WorkspaceStatus) bool {
	return st.ReadOnly || strings.TrimSpace(st.LastError) != ""
}

// adminStorageFileLabel 只显示文件名，避免在公开截图或界面里暴露本机用户目录。
func adminStorageFileLabel(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return "未写入文件（内存模式）"
	}
	return filepath.Base(p)
}

// adminFriendlyStorageError 把底层存储诊断转成普通用户能看懂的中文，不暴露
// 临时文件、本机用户目录或 os.Rename 的源目标路径。
func adminFriendlyStorageError(msg string) string {
	lower := strings.ToLower(strings.TrimSpace(msg))
	switch {
	case lower == "":
		return ""
	case strings.Contains(lower, "corrupt file"),
		strings.Contains(lower, "invalid demo state"),
		strings.Contains(lower, "missing demo state"),
		strings.Contains(lower, "invalid"):
		return "本地演示文件已损坏或格式不完整，无法读取。"
	case strings.Contains(lower, "future version"), strings.Contains(lower, "version"):
		return "本地演示文件版本与本程序不匹配。"
	case strings.Contains(lower, "is a directory"), strings.Contains(lower, "directory"):
		return "存储位置是一个目录，无法作为演示文件使用。"
	case strings.Contains(lower, "preserve existing file"),
		strings.Contains(lower, "backup"),
		strings.Contains(lower, "rename"):
		return "旧文件暂时无法改名备份，可能被占用或无法访问，原文件保持不变，可处理后重试。"
	case strings.Contains(lower, "reset write"), strings.Contains(lower, "reset encode"):
		return "无法写入新的初始演示文件，原文件已回滚保留。"
	case strings.Contains(lower, "reset extensions"), strings.Contains(lower, "extension"):
		return "扩展数据重置失败，已回滚保留原数据。"
	case strings.Contains(lower, "write "):
		return "无法写入本地演示文件，请检查文件是否被占用。"
	case strings.Contains(lower, "read "):
		return "无法读取本地演示文件，请检查文件权限。"
	default:
		return "本地演示存储暂时无法读写，请检查文件是否被占用或目录权限。"
	}
}

func adminStorageWrites(n int) string {
	return strconv.Itoa(n)
}

// adminCancelTransient 取消旧窗口中仍在等待的模拟回调和审批执行计时器。
// 它只取消定时器，不改 Demo 数据，可在重置失败时安全保留现场。
func adminCancelTransient(a *App) {
	if a == nil || a.locals == nil {
		return
	}
	for key, val := range a.locals {
		switch {
		case strings.HasPrefix(key, "composer/"):
			if conv, ok := val.(*composerConv); ok && conv != nil {
				conv.cancelStream()
			}
		case key == "update-flow-runner":
			if r, ok := val.(*updateFlowRunner); ok && r != nil {
				if r.cancel != nil {
					r.cancel()
					r.cancel = nil
				}
				r.request = ""
			}
		}
	}
}

// workspaceExtensionKeys 返回存储里已注册的扩展键集合。
func workspaceExtensionKeys(st *WorkspaceStore) map[string]bool {
	out := map[string]bool{}
	if st == nil {
		return out
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for key := range st.extensions {
		out[key] = true
	}
	return out
}

// adminClearCachesAfterReset 清理与旧演示状态关联的页面缓存。持久存储、
// 壳层折叠偏好和已注册扩展的存储对象保留，其余页面临时状态、页面草稿、
// 附件、标签关闭记录和右侧工具选择缓存全部回到初始值。
func adminClearCachesAfterReset(a *App) {
	if a == nil || a.locals == nil {
		return
	}
	adminCancelTransient(a)

	// Composer：保留信号对象并复位，避免已挂载的输入器仍盯着旧草稿。
	if a.Demo() != nil {
		for key, val := range a.locals {
			if conv, ok := val.(*composerConv); ok && conv != nil {
				conv.cancelStream()
				conv.replies = 0
				draft := ""
				running := false
				if sess := a.Demo().Session(conv.session); sess != nil {
					draft = sess.Draft
					running = sess.Running
				}
				if conv.draft != nil {
					conv.draft.Set(draft)
				}
				if conv.sending != nil {
					conv.sending.Set(running)
				}
				if conv.attach != nil {
					conv.attach.Set(nil)
				}
				if conv.stream != nil {
					conv.stream = nil
				}
				_ = key
			}
		}
	}

	// 会话标签与草稿附属状态由 #139 的 sessionWorkspace 扩展 Reset 恢复初始
	// 标签；这里只通知仍挂载的顶栏重新读取重置后的标签状态。
	if st, ok := a.locals["tabs.state"].(*tabsState); ok && st != nil {
		st.bump()
	}
	// 右侧工具切换版本：让仍挂载的外壳重新读取重置后的工具。
	if st, ok := a.locals["workspace.pane"].(*workspacePaneState); ok && st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
	// 窄窗抽屉和当前页工具 sheet 不跨重置保留，折叠偏好保持原样。
	if st, ok := a.locals["shell.state"].(*shellState); ok && st != nil {
		if st.drawerOpen != nil {
			st.drawerOpen.Set(false)
		}
		if st.toolViewOpen != nil {
			st.toolViewOpen.Set(false)
		}
		st.pendingTool = 0
	}

	ext := workspaceExtensionKeys(a.WorkspaceStore())
	keep := map[string]bool{
		"demo":            true,
		"demo-version":    true,
		"workspace.store": true,
		// #139 的持久化扩展对象键以 .store 结尾，由扩展 Reset 复位后保留，
		// 避免下一次绘制重复注册同一扩展键。
		"session.workspace.store": true,
		"shell.state":             true,
		adminLocalKey:             true,
		"workspace.pane":          true,
		"tabs.state":              true,
		"update-flow-runner":      true,
	}
	for key := range a.locals {
		if keep[key] {
			continue
		}
		if strings.HasPrefix(key, "composer/") {
			if _, ok := a.locals[key].(*composerConv); ok {
				continue
			}
			delete(a.locals, key)
			continue
		}
		switch key {
		case "memory.store":
			if ext["memory"] {
				continue
			}
			delete(a.locals, key)
			continue
		case "schedule.store":
			if ext["schedule"] {
				continue
			}
			delete(a.locals, key)
			continue
		}
		// 其他扩展存储由各自扩展的 Reset 处理，未识别时不擅自删除。
		if strings.HasSuffix(key, ".store") {
			continue
		}
		delete(a.locals, key)
	}
}

// adminResetDemoData 走原存储接口重置本地演示数据，然后清理关联缓存。
//
// #130 与 #164 的安全接口负责快照 Demo、扩展和未落盘修改，备份失败或扩展
// 失败时回滚并把存储标为只读，关窗不会覆盖原档。本入口在失败时不取消旧定时
// 回调、不清页面缓存，原错误原样返回；只有重置成功后才停止旧回调并清理缓存。
func adminResetDemoData(a *App) error {
	if a == nil {
		return nil
	}
	if err := a.ResetWorkspace(); err != nil {
		adminBump(a)
		return err
	}
	adminCancelTransient(a)
	adminClearCachesAfterReset(a)
	adminBump(a)
	return nil
}

// adminRetryFlush 尝试重新保存当前演示数据，用于可重试的写入异常。
func adminRetryFlush(a *App, st *adminState) {
	if a == nil || st == nil {
		return
	}
	ws := a.WorkspaceStore()
	status := ws.Status()
	if err := ws.Flush(); err != nil {
		st.noticeTone.Set(kitToneErr)
		st.notice.Set("保存失败：" + adminFriendlyStorageError(err.Error()))
		adminBump(a)
		return
	}
	st.noticeTone.Set(kitToneOK)
	if status.Memory {
		st.notice.Set("当前为内存模式，未写入文件。")
	} else {
		st.notice.Set("已重新保存本地演示数据。")
	}
	adminBump(a)
}

// adminPerformReset 是确认弹层里的最终动作。关闭确认框后调用原存储接口，
// 成功或失败都在站长页提示；失败时保留原文件与现场，不伪装成功。
func adminPerformReset(a *App, st *adminState) {
	if a == nil || st == nil {
		return
	}
	st.confirmOpen.Set(false)
	err := adminResetDemoData(a)
	status := a.WorkspaceStore().Status()
	if err != nil {
		st.noticeTone.Set(kitToneErr)
		st.notice.Set("重置失败：" + adminFriendlyStorageError(err.Error()))
		adminBump(a)
		return
	}
	st.noticeTone.Set(kitToneOK)
	if status.BackupPath != "" {
		st.notice.Set("已重置本地演示数据，初始数据已恢复，已保留可恢复备份：" + filepath.Base(status.BackupPath))
	} else {
		st.notice.Set("已重置本地演示数据，初始数据已恢复（内存模式无文件备份）。")
	}
	adminBump(a)
}

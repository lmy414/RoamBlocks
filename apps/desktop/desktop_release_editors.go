package main

import "github.com/egoist/mygo/ui"

// The version workflow consumes these guards through App.Local. Each guard
// reads only the module's current edit state and releases its own lock before
// the updater checks the next module or makes any service request.
func (st *liveMemoryPlanStore) desktopRestartBlock() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.planModalOpen.Peek() || st.planFormBusy {
		return "请先保存或取消计划编辑，再重试。"
	}
	if st.memEditActive || st.proposeOpen.Peek() || st.proposeBusy {
		return "请先保存或取消记忆编辑，再重试。"
	}
	return ""
}

func (st *liveModelState) desktopRestartBlock() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.budgetDirty || st.budgetWriting {
		return "有预算修改尚未保存。请先保存，再重试。"
	}
	return ""
}

func (st *liveFilesState) desktopRestartBlock() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.actionBusy || st.actionMode != "" {
		return "有文件操作尚未完成。请完成或取消后再重启。"
	}
	if st.isNewFile || st.editText.Peek() != st.baseText || st.candidateText != st.baseText || st.conflictMsg != "" {
		return "项目文件有未保存的编辑。请先保存或取消编辑，再重启。"
	}
	return ""
}

// Node and feedback dialogs are unmounted on navigation but keep their open
// signals in App.Local. Closing a dialog cancels that draft; reopening resets
// its fields. A write can outlive the dialog, so check busy independently.
func (st *liveEventsState) desktopRestartBlock() string {
	if st.busy {
		return "节点或反馈操作尚未完成。请等待操作结束后再重启。"
	}
	if st.nodeDlgOpen.Peek() {
		return "监听节点尚未保存。请保存或取消编辑后再重启。"
	}
	if st.ingestOpen.Peek() {
		return "反馈尚未提交。请提交或取消录入后再重启。"
	}
	return ""
}

// #231 keeps this title when the inline editor is hidden or history is left.
// Unlike a canceled modal, hiding the field does not discard the draft.
func desktopReleaseHasTopicDraft(a *App) bool {
	title, _ := a.locals["live.history.newtopic.title"].(*ui.Signal[string])
	return title != nil && title.Peek() != ""
}

package main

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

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

package main

// #131 · 审批与模拟执行状态的恢复边界。
//
// #130 的本地演示存储从零值 Demo 反序列化旧版本存档。本文件不定义 Demo 的
// 反序列化方法，也不改动其他字段或 observer；审批专用读取入口返回补全后的
// 只读视图，操作入口与显式归一化入口才写回业务状态，绘制期间不写。
//
// 旧存档没有 UpdateFlow 字段时补回默认状态；存档里仍处于「模拟执行中」的
// 请求没有本进程的计时器（updateFlowLive 未随 JSON 保存），读取时显示为可
// 重试的失败，避免卡在执行中。仍在当前进程运行的请求保留执行中状态。

import "strings"

// updateApprovalSafe 在不受信任的旧存档上安全查找热更新审批，跳过空项。
func (d *Demo) updateApprovalSafe() *Approval {
	for _, a := range d.Approvals {
		if a != nil && a.ID == UpdateApprovalID {
			return a
		}
	}
	return nil
}

// UpdateFlowState 返回补全默认值后的审批与模拟执行视图，不修改 Demo。
func (d *Demo) UpdateFlowState() UpdateFlow {
	if d == nil {
		return newUpdateFlow(UpdateState{}, "#14")
	}
	return d.normalizeUpdateFlow(d.UpdateFlow, d.updateFlowLive)
}

// NormalizeUpdateFlow 按需补全并写回 UpdateFlow（供恢复路径或操作前调用）。
// 返回是否发生变化。不会改动 Demo 的其他字段或 observer。
func (d *Demo) NormalizeUpdateFlow() bool {
	if d == nil {
		return false
	}
	f := d.normalizeUpdateFlow(d.UpdateFlow, d.updateFlowLive)
	if f == d.UpdateFlow {
		return false
	}
	d.UpdateFlow = f
	return true
}

// ensureUpdateFlowLocked 在操作入口补全 UpdateFlow；调用方负责 bump。
func (d *Demo) ensureUpdateFlowLocked() {
	if d == nil {
		return
	}
	d.UpdateFlow = d.normalizeUpdateFlow(d.UpdateFlow, d.updateFlowLive)
}

// normalizeUpdateFlow 回填旧存档缺失字段并处理没有本进程计时器的进行中请求。
func (d *Demo) normalizeUpdateFlow(in UpdateFlow, live bool) UpdateFlow {
	a := d.updateApprovalSafe()
	taskID := "#14"
	if a != nil && strings.TrimSpace(a.TaskID) != "" {
		taskID = a.TaskID
	}
	f := in
	if strings.TrimSpace(f.ApprovalID) == "" {
		// 旧存档完全没有 UpdateFlow：按当前审批与版本补默认值。
		f = newUpdateFlow(d.Update, taskID)
		if a != nil {
			switch a.Status {
			case ApprovalRejected:
				f.Phase = UpdateFlowRejected
			case ApprovalApproved:
				switch {
				case strings.TrimSpace(d.Update.AvailableVersion) == "":
					f.Phase = UpdateFlowSucceeded
					f.LastOutcome = UpdateOutcomeSuccess
					f.CompletedVersion = d.Update.CurrentVersion
				default:
					// 旧存档已批准但没有模拟执行记录：转成可重试的失败。
					f.Phase = UpdateFlowFailed
					f.LastError = "上次模拟执行未完成，可重试"
				}
			}
		}
	}
	if strings.TrimSpace(f.ApprovalID) == "" {
		f.ApprovalID = UpdateApprovalID
	}
	if strings.TrimSpace(f.TaskID) == "" {
		f.TaskID = taskID
	}
	if strings.TrimSpace(f.Outcome) != UpdateOutcomeFailure {
		f.Outcome = UpdateOutcomeSuccess
	}
	if strings.TrimSpace(f.BaseVersion) == "" {
		f.BaseVersion = d.Update.CurrentVersion
	}
	if strings.TrimSpace(f.TargetVersion) == "" {
		if strings.TrimSpace(d.Update.AvailableVersion) != "" {
			f.TargetVersion = d.Update.AvailableVersion
		} else {
			f.TargetVersion = d.Update.CurrentVersion
		}
	}
	if strings.TrimSpace(f.Phase) == "" {
		f.Phase = UpdateFlowIdle
		if a != nil {
			switch a.Status {
			case ApprovalRejected:
				f.Phase = UpdateFlowRejected
			case ApprovalApproved:
				if strings.TrimSpace(d.Update.AvailableVersion) == "" {
					f.Phase = UpdateFlowSucceeded
					f.LastOutcome = UpdateOutcomeSuccess
					f.CompletedVersion = d.Update.CurrentVersion
				} else {
					f.Phase = UpdateFlowFailed
					f.LastError = "上次模拟执行未完成，可重试"
				}
			}
		}
	}
	if f.Phase == UpdateFlowRunning && !live {
		// 重新打开的存档没有原窗口计时器：转为清晰可重试的失败。
		f.Phase = UpdateFlowFailed
		f.RequestID = ""
		f.LastOutcome = ""
		f.LastError = "上次模拟执行中断，可重试"
		f.Snoozed = false
	}
	return f
}

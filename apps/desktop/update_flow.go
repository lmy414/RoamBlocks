package main

// #131 · 审批热更新与模拟执行流程。
//
// 本文件是页面 03、08、14、18 共用的本地模拟状态：批准只表示站长同意应用
// 更新，随后进入「模拟执行中」。只有模拟执行为成功时才切换当前版本并写入
// 新快照；失败时当前版本和快照保持不变，可以重试。所有状态只存在内存中的
// Demo 导出结构里，不执行命令、不写文件、不安装、不热更新、不联网。

import (
	"fmt"
	"strings"
)

// UpdateApprovalID 是热更新审批与模拟执行共用的审批记录标识。
const UpdateApprovalID = "hot-update-14"

// 模拟执行阶段。批准状态仍由 Approval.Status 表示，二者分开显示。
const (
	UpdateFlowIdle       = "待批准"
	UpdateFlowRunning    = "模拟执行中"
	UpdateFlowSucceeded  = "模拟执行成功"
	UpdateFlowFailed     = "模拟执行失败"
	UpdateFlowRejected   = "已拒绝"
	UpdateFlowRolledBack = "已回退"
	UpdateFlowStale      = "请求已过期"

	UpdateOutcomeSuccess = "success"
	UpdateOutcomeFailure = "failure"
)

// UpdateFlow 是审批之后的模拟执行状态；挂在 Demo.UpdateFlow 导出字段里，
// 供 03、08、14、18 页读取同一份结果。
type UpdateFlow struct {
	ApprovalID        string // 关联审批记录
	TaskID            string // 关联任务，如 "#14"
	Phase             string // UpdateFlowIdle / Running / Succeeded / Failed / Rejected / RolledBack / Stale
	Outcome           string // 受控的下一次模拟结果：UpdateOutcomeSuccess / UpdateOutcomeFailure
	LastOutcome       string // 最近一次完成的模拟结果
	LastError         string // 失败原因或过期说明
	RequestID         string // 当前模拟请求标识，用于拒绝过期与重复完成
	Sequence          int    // 请求序号，每次批准或重试递增
	Attempts          int    // 已开始的模拟尝试次数
	BaseVersion       string // 本次模拟开始时的当前版本
	TargetVersion     string // 本次模拟目标版本
	CompletedVersion  string // 成功完成后的版本；失败为空
	RolledBackVersion string // 最近回退到的版本
	Snoozed           bool   // 「稍后」提醒，08 更新提示与 18 确认卡共用
}

// newUpdateFlow 按默认演示版本建立初始流程：待批准、默认模拟成功。
func newUpdateFlow(u UpdateState, taskID string) UpdateFlow {
	return UpdateFlow{
		ApprovalID:    UpdateApprovalID,
		TaskID:        taskID,
		Phase:         UpdateFlowIdle,
		Outcome:       UpdateOutcomeSuccess,
		BaseVersion:   u.CurrentVersion,
		TargetVersion: u.AvailableVersion,
	}
}

// SetUpdateOutcome 设置下一次模拟执行的结果，供本地演示复现成功和失败。
// 模拟执行中不能改动结果。
func (d *Demo) SetUpdateOutcome(outcome string) bool {
	outcome = strings.TrimSpace(outcome)
	if outcome != UpdateOutcomeSuccess && outcome != UpdateOutcomeFailure {
		return false
	}
	before := d.UpdateFlowState()
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	if f.Phase == UpdateFlowRunning {
		if before != *f {
			d.bump()
		}
		return false
	}
	if f.Outcome != outcome {
		f.Outcome = outcome
	}
	if before != *f {
		d.bump()
	}
	return true
}

// SetUpdateSnoozed 设置「稍后」提醒；不改变审批决定和版本状态。
func (d *Demo) SetUpdateSnoozed(snoozed bool) bool {
	before := d.UpdateFlowState()
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	f.Snoozed = snoozed
	if before != *f {
		d.bump()
	}
	return true
}

// UpdateSnoozed 报告当前是否处于「稍后」提醒。
func (d *Demo) UpdateSnoozed() bool { return d.UpdateFlowState().Snoozed }

// beginUpdateAttemptLocked 为已批准的审批开始一次模拟请求，不递增版本号。
func (d *Demo) beginUpdateAttemptLocked() bool {
	a := d.Approval(UpdateApprovalID)
	if a == nil || a.Status != ApprovalApproved {
		return false
	}
	target := strings.TrimSpace(d.Update.AvailableVersion)
	if target == "" {
		return false
	}
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	f.ApprovalID = UpdateApprovalID
	if a.TaskID != "" {
		f.TaskID = a.TaskID
	}
	f.Sequence++
	f.Attempts++
	f.RequestID = fmt.Sprintf("%s#%d", UpdateApprovalID, f.Sequence)
	f.Phase = UpdateFlowRunning
	f.BaseVersion = d.Update.CurrentVersion
	f.TargetVersion = target
	f.LastOutcome = ""
	f.LastError = ""
	f.CompletedVersion = ""
	f.RolledBackVersion = ""
	f.Snoozed = false
	d.updateFlowLive = true
	return true
}

// CompleteUpdateExecution 完成指定请求的模拟执行。只有请求仍为当前进行中的
// 请求才生效；重复完成、旧请求号或版本已变化的过期请求返回 false 且不改状态。
// 成功才切换当前版本并写入新快照；失败时版本和快照保持不变。
func (d *Demo) CompleteUpdateExecution(requestID string) bool {
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	requestID = strings.TrimSpace(requestID)
	if f.Phase != UpdateFlowRunning || requestID == "" || f.RequestID != requestID || !d.updateFlowLive {
		return false
	}
	if d.Update.AvailableVersion != f.TargetVersion || d.Update.CurrentVersion != f.BaseVersion {
		f.Phase = UpdateFlowStale
		f.RequestID = ""
		f.LastOutcome = ""
		f.LastError = "版本状态已变化，过期请求未重复执行"
		f.Snoozed = false
		d.updateFlowLive = false
		d.bump()
		return false
	}
	if f.Outcome == UpdateOutcomeFailure {
		f.Phase = UpdateFlowFailed
		f.RequestID = ""
		f.LastOutcome = UpdateOutcomeFailure
		f.LastError = "插件校验未通过（本地模拟）"
		f.CompletedVersion = ""
		f.Snoozed = false
		d.updateFlowLive = false
		d.appendUpdateTaskEvent("模拟热更新失败，版本保持 " + d.Update.CurrentVersion)
		d.bump()
		return true
	}

	oldVersion := d.Update.CurrentVersion
	newVersion := d.Update.AvailableVersion
	d.Update.CurrentVersion = newVersion
	d.Update.AvailableVersion = ""
	for _, s := range d.Update.Snapshots {
		if s.Version == oldVersion && s.State == SnapshotCurrent {
			s.State = SnapshotRollback
		}
	}
	d.Update.Snapshots = append([]*Snapshot{
		{Version: newVersion, State: SnapshotCurrent, Meta: "刚刚 · 仅本机演示安装"},
	}, d.Update.Snapshots...)

	f.Phase = UpdateFlowSucceeded
	f.RequestID = ""
	f.LastOutcome = UpdateOutcomeSuccess
	f.LastError = ""
	f.CompletedVersion = newVersion
	f.BaseVersion = oldVersion
	f.TargetVersion = newVersion
	f.RolledBackVersion = ""
	f.Snoozed = false
	d.updateFlowLive = false
	d.appendUpdateTaskEvent("模拟热更新成功：已更新到 " + newVersion)
	d.bump()
	return true
}

// RetryUpdateExecution 在模拟失败或过期后开始新的请求；旧请求号随之失效，
// 重复点击或旧请求完成不会再次执行。
func (d *Demo) RetryUpdateExecution() bool {
	d.ensureUpdateFlowLocked()
	f := &d.UpdateFlow
	if f.Phase != UpdateFlowFailed && f.Phase != UpdateFlowStale {
		return false
	}
	if !d.beginUpdateAttemptLocked() {
		return false
	}
	d.appendUpdateTaskEvent("重试模拟热更新")
	d.bump()
	return true
}

// appendUpdateTaskEvent 把模拟执行结果写进关联任务的时间线，保持版本变化与
// 任务事件一致。
func (d *Demo) appendUpdateTaskEvent(text string) {
	taskID := strings.TrimSpace(d.UpdateFlow.TaskID)
	if taskID == "" {
		return
	}
	if t := d.Task(taskID); t != nil {
		appendTaskEvent(t, "mio", "Mio", text, EventViewBoth)
	}
}

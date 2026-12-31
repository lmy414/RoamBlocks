package main

// #131 · 审批与模拟执行的页面辅助：绑定窗口计时器、启动/重试模拟执行，
// 以及 03、08、14、18 页共用的状态文案和受控结果选择器。
//
// 计时器只在事件处理或计时回调里写业务状态，绘制期间只读 UpdateFlowState()。
// 所有流程只改本地演示状态，不执行命令、不安装、不热更新、不联网。

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// updateFlowSimDelay 是模拟执行从「执行中」到结果出现的演示时长。
const updateFlowSimDelay = 650 * time.Millisecond

// updateFlowRunner 挂在 App.Local 上，保存当前窗口上下文与计时器。
type updateFlowRunner struct {
	ctx      *ui.Context
	cancel   func()
	request  string
	attached bool
}

func updateFlowRunnerFor(a *App) *updateFlowRunner {
	if a == nil {
		return &updateFlowRunner{}
	}
	return a.Local("update-flow-runner", func() any {
		return &updateFlowRunner{}
	}).(*updateFlowRunner)
}

// updateFlowBind 记录当前窗口上下文，并在恢复的进行中请求缺少计时器时补排
// 计时。只在绘制时读上下文与流程状态，不写业务字段。
func updateFlowBind(a *App) {
	if a == nil {
		return
	}
	r := updateFlowRunnerFor(a)
	r.ctx = ui.Current()
	r.attached = true
	d := a.Demo()
	if d == nil {
		return
	}
	flow := d.UpdateFlowState()
	if flow.Phase == UpdateFlowRunning && flow.RequestID != "" && r.request != flow.RequestID {
		updateFlowSchedule(a)
	}
}

// updateFlowSchedule 为当前进行中的模拟请求安排一次完成回调；同一请求只排
// 一次，旧计时器会先取消。requestID 在完成时再次核对，过期回调不生效。
func updateFlowSchedule(a *App) {
	if a == nil {
		return
	}
	d := a.Demo()
	if d == nil {
		return
	}
	flow := d.UpdateFlowState()
	if flow.Phase != UpdateFlowRunning || flow.RequestID == "" {
		return
	}
	r := updateFlowRunnerFor(a)
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.request = flow.RequestID
	if r.ctx == nil {
		return
	}
	req := flow.RequestID
	r.cancel = r.ctx.After(updateFlowSimDelay, func() {
		r.cancel = nil
		if r.request != req {
			return
		}
		r.request = ""
		if dd := a.Demo(); dd != nil {
			dd.CompleteUpdateExecution(req)
		}
	})
}

// updateFlowApprove 是 03、14、18 页批准热更新的统一入口：批准后进入模拟
// 执行并安排结果回调。
func updateFlowApprove(a *App, approvalID string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil || !d.ResolveApproval(approvalID, true) {
		return false
	}
	updateFlowSchedule(a)
	return true
}

// updateFlowRetry 从失败或过期状态开始新的模拟请求。
func updateFlowRetry(a *App) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil || !d.RetryUpdateExecution() {
		return false
	}
	updateFlowSchedule(a)
	return true
}

// updateFlowReject 是各页拒绝热更新的统一入口。
func updateFlowReject(a *App, approvalID string) bool {
	if a == nil {
		return false
	}
	d := a.Demo()
	if d == nil {
		return false
	}
	return d.ResolveApproval(approvalID, false)
}

// updateFlowApprovalHint 统一审批前后提示，明确本地演示不执行真实命令。
func updateFlowApprovalHint(pending bool) string {
	if pending {
		return "本地演示：批准只进入模拟执行，不执行真实命令，不改动正式环境"
	}
	return "本地演示：未执行任何命令，不执行真实命令或热更新"
}

// updateFlowStatus 返回当前模拟执行的可见结果文案与色调。
func updateFlowStatus(d *Demo) (string, kitTone) {
	if d == nil {
		return "", kitToneNeutral
	}
	flow := d.UpdateFlowState()
	switch flow.Phase {
	case UpdateFlowRunning:
		return "模拟执行中 · 正在模拟应用 " + flow.TargetVersion, kitToneLive
	case UpdateFlowSucceeded:
		return "模拟执行成功 · 当前运行 " + d.Update.CurrentVersion + "，" + flow.BaseVersion + " 可回退", kitToneOK
	case UpdateFlowFailed:
		msg := "模拟执行失败 · 版本保持 " + d.Update.CurrentVersion
		if flow.LastError != "" {
			msg += " · " + flow.LastError
		}
		return msg, kitToneErr
	case UpdateFlowStale:
		msg := "请求已过期 · 版本保持 " + d.Update.CurrentVersion
		if flow.LastError != "" {
			msg += " · " + flow.LastError
		}
		return msg, kitToneWarn
	case UpdateFlowRolledBack:
		return "已回退 · 当前运行 " + d.Update.CurrentVersion + "（本地模拟）", kitToneNeutral
	case UpdateFlowRejected:
		return "已拒绝 · 未进入模拟执行", kitToneErr
	default:
		return "", kitToneNeutral
	}
}

// updateFlowRollbackNote 按当前演示版本与模拟执行阶段生成回退说明，不写死样例
// 版本，旧存档载入后同样准确。
func updateFlowRollbackNote(d *Demo) string {
	if d == nil {
		return ""
	}
	current := strings.TrimSpace(d.Update.CurrentVersion)
	available := strings.TrimSpace(d.Update.AvailableVersion)
	flow := d.UpdateFlowState()
	switch flow.Phase {
	case UpdateFlowRunning:
		return "模拟执行中，成功后才写入 " + flow.TargetVersion + " 快照，失败保持 " + current
	case UpdateFlowSucceeded:
		return "当前运行 " + current + "，可在更新与审批队列回退到 " + flow.BaseVersion
	case UpdateFlowRolledBack:
		return "当前运行 " + current + "，历史快照保留"
	case UpdateFlowRejected:
		return "未执行模拟，版本保持 " + current
	}
	if available != "" {
		return "模拟成功后才更新到 " + available + " 并保留 " + current + " 可回退，失败保持 " + current + " 不变"
	}
	return "版本保持 " + current + "，历史快照保留"
}

// updateOutcomeRow 是受控模拟结果选择器：站长可在批准前或重试前选择下一次
// 模拟成功还是失败，用于复现两条结果路径。
func updateOutcomeRow(light bool, d *Demo) ui.Element {
	p := palette(light)
	flow := d.UpdateFlowState()
	pick := func(label, outcome string) ui.Element {
		kind := kitBtnGhost
		if flow.Outcome == outcome {
			kind = kitBtnSecondary
		}
		el := kitButtonWith(light, kind, label, func() { d.SetUpdateOutcome(outcome) }, func() {
			if flow.Outcome == outcome {
				kitDot(light, kitToneLive)
			}
			ui.Text(label)
		})
		return el.Style(s.Height(24), s.Padding(0, 8), s.Gap(4))
	}
	return ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Wrap(true),
	).Children(func() {
		ui.Text("模拟结果").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		pick("模拟成功", UpdateOutcomeSuccess)
		pick("模拟失败", UpdateOutcomeFailure)
	})
}

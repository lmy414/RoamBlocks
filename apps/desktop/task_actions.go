package main

// 第 11 页任务详情的流程操作、验收条件与执行记录（#134）。
//
// 本文件只画界面并调用 #128 的模拟任务账本方法：开始执行、暂停 / 恢复、取消、
// 模拟提交、审查 / 复审通过或退回、验收结案（按 TaskAcceptance 阻断）与重新
// 打开。所有可见证据来自 Demo.ExecutionRecords 与 TaskAcceptance，不连接真实
// 模型、终端、文件、会话或网络。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p11CloseActionPopovers 收起详情页上的所有就地操作弹层，保证同时只打开一个。
func p11CloseActionPopovers(st *p11State) {
	st.returnOpen.Set(false)
	st.acceptOpen.Set(false)
	st.cancelOpen.Set(false)
	st.reopenOpen.Set(false)
	st.reviewRejectOpen.Set(false)
}

// p11ToggleActionPopover 切换指定操作弹层并关闭其他弹层。
func p11ToggleActionPopover(st *p11State, open *ui.Signal[bool]) {
	was := open.Peek()
	p11CloseActionPopovers(st)
	open.Set(!was)
}

// p11OpInput 是操作弹层里的可选原因 / 意见输入框，绑定独立的 opNote 草稿。
func p11OpInput(st *p11State, placeholder, label string, c Colors) *ui.TextInputElement {
	in := ui.TextInput(st.opNote).Placeholder(placeholder)
	in.Label(label).Style(
		s.Width(s.Fill), s.Height(kitInputHeight), s.Padding(0, 10), s.Radius(kitRadiusField),
		s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(c.Ink), s.PlaceholderColor(c.Subtle),
		s.CaretColor(c.Ink), s.SelectionColor(c.Ink.Alpha(0.2)),
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Focused(s.BorderColor(c.Ink.Alpha(0.55))),
	)
	return in
}

// p11FlowOps 画新流程任务的「任务操作」区：按当前状态展示合法操作，编辑任务
// 打开共享编辑弹层，取消 / 重新打开 / 审查退回在就地弹层内确认并填写可选原因。
func p11FlowOps(a *App, d *Demo, t *Task, st *p11State, c Colors) {
	if !taskIsFlow(t) {
		return
	}
	round := roundAtLeastOne(t.Round)
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
		kitSectionTitle(false, "任务操作").Style(s.LineHeight(1.5))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			editBtn := kitButton(false, kitBtnSecondary, "编辑任务", func() {
				taskEditOpen(a, d, t.ID)
			})
			if t.Status == TaskCancelled {
				editBtn.Style(s.Opacity(0.45))
				editBtn.Disabled(true)
			}
			taskEditPopover(a, t, editBtn, c)

			switch t.Status {
			case TaskQueued:
				kitButton(false, kitBtnPrimary, "开始执行", func() {
					st.opNotice.Set("")
					if !d.StartTask(t.ID) {
						st.opNotice.Set("当前状态不能开始执行")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				kitButton(false, kitBtnSecondary, "暂停任务", func() {
					st.opNotice.Set("")
					if !d.PauseTask(t.ID, "") {
						st.opNotice.Set("当前状态不能暂停")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				p11CancelButton(a, d, t, st, c)
			case TaskDoing:
				kitButton(false, kitBtnPrimary, "模拟提交", func() {
					st.opNotice.Set("")
					if !d.SimulateTaskExecution(t.ID) {
						reason := d.TaskExecutionBudgetBlocked(t.ID)
						if reason == "" {
							reason = "当前状态不能模拟提交"
						}
						st.opNotice.Set(reason)
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				kitButton(false, kitBtnSecondary, "暂停任务", func() {
					st.opNotice.Set("")
					if !d.PauseTask(t.ID, "") {
						st.opNotice.Set("当前状态不能暂停")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				p11CancelButton(a, d, t, st, c)
			case TaskPaused:
				kitButton(false, kitBtnPrimary, "恢复任务", func() {
					st.opNotice.Set("")
					if !d.ResumeTask(t.ID) {
						st.opNotice.Set("当前状态不能恢复")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				p11CancelButton(a, d, t, st, c)
			case TaskReviewing:
				passLabel, rejectLabel, confirmLabel := "审查通过", "审查退回", "确认审查退回"
				if round > 1 {
					passLabel, rejectLabel, confirmLabel = "复审通过", "复审退回", "确认复审退回"
				}
				kitButton(false, kitBtnPrimary, passLabel, func() {
					st.opNotice.Set("")
					if !d.ReviewTask(t.ID, round, true, "") {
						reason := d.TaskReviewBudgetBlocked(t.ID, round)
						if reason == "" {
							reason = "当前状态不能审查通过"
						}
						st.opNotice.Set(reason)
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				rejectBtn := kitButton(false, kitBtnSecondary, rejectLabel, func() {
					p11ToggleActionPopover(st, st.reviewRejectOpen)
				})
				p11ReviewRejectPopover(a, d, t, st, rejectBtn, round, rejectLabel, confirmLabel, c)
				kitButton(false, kitBtnSecondary, "暂停任务", func() {
					st.opNotice.Set("")
					if !d.PauseTask(t.ID, "") {
						st.opNotice.Set("当前状态不能暂停")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				p11CancelButton(a, d, t, st, c)
			case TaskAwaitingAcceptance:
				kitButton(false, kitBtnSecondary, "暂停任务", func() {
					st.opNotice.Set("")
					if !d.PauseTask(t.ID, "") {
						st.opNotice.Set("当前状态不能暂停")
					} else {
						delegateSyncAfterTask(a, t.ID)
					}
				})
				p11CancelButton(a, d, t, st, c)
			case TaskDone:
				reopenBtn := kitButton(false, kitBtnPrimary, "重新打开", func() {
					p11ToggleActionPopover(st, st.reopenOpen)
				})
				p11ReopenPopover(a, d, t, st, reopenBtn, round, c)
			case TaskCancelled:
				ui.Text("任务已取消，保留当前轮执行现场与证据，不能编辑、退回或重新打开。").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
			}
		})
		if t.Status == TaskQueued || t.Status == TaskDoing || t.Status == TaskPaused || t.Status == TaskReviewing {
			ui.Dynamic(func() {
				_ = a.DemoVersion().Get()
				usageBlockedNotice(a, t.ID, false, c)
			})
		}
		ui.Dynamic(func() {
			if msg := st.opNotice.Get(); msg != "" {
				ui.Text("操作未执行："+msg).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneErr)),
				)
			}
		})
	})
}

func p11CancelButton(a *App, d *Demo, t *Task, st *p11State, c Colors) ui.Element {
	btn := kitButton(false, kitBtnSecondary, "取消任务", func() {
		p11ToggleActionPopover(st, st.cancelOpen)
	})
	ui.Popover(btn, st.cancelOpen, func(panel ui.Element) {
		p11ConfirmPanel(panel, c)
		ui.Text("取消任务？").Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("取消后为终态，保留当前轮执行现场与证据，不能重新打开。").Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		confirm := func() {
			note := strings.TrimSpace(st.opNote.Peek())
			st.cancelOpen.Set(false)
			st.opNote.Set("")
			st.opNotice.Set("")
			if !d.CancelTask(t.ID, note) {
				st.opNotice.Set("当前状态不能取消任务")
			} else {
				delegateSyncAfterTask(a, t.ID)
			}
		}
		p11OpInput(st, "取消原因（可选）", "取消原因", c).OnSubmit(confirm)
		ui.Row().Style(s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			p11PopCancel("取消", st.cancelOpen)
			p11PopConfirm("确认取消任务", confirm)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
	return btn
}

func p11ReopenPopover(a *App, d *Demo, t *Task, st *p11State, btn ui.Element, round int, c Colors) {
	ui.Popover(btn, st.reopenOpen, func(panel ui.Element) {
		p11ConfirmPanel(panel, c)
		ui.Text("重新打开任务？").Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(fmt.Sprintf("将开启第 %d 轮排队并沿用原执行会话；验收标准需重新勾选，旧轮记录保留。", round+1)).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		confirm := func() {
			note := strings.TrimSpace(st.opNote.Peek())
			st.reopenOpen.Set(false)
			st.opNote.Set("")
			st.opNotice.Set("")
			if !d.ReopenTask(t.ID, note) {
				st.opNotice.Set("当前状态不能重新打开")
			} else {
				delegateSyncAfterTask(a, t.ID)
			}
		}
		p11OpInput(st, "重新打开原因（可选）", "重新打开原因", c).OnSubmit(confirm)
		ui.Row().Style(s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			p11PopCancel("取消", st.reopenOpen)
			p11PopConfirm("确认重新打开", confirm)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

func p11ReviewRejectPopover(a *App, d *Demo, t *Task, st *p11State, btn ui.Element, round int, rejectLabel, confirmLabel string, c Colors) {
	ui.Popover(btn, st.reviewRejectOpen, func(panel ui.Element) {
		p11ConfirmPanel(panel, c)
		title := "审查退回？"
		if round > 1 {
			title = "复审退回？"
		}
		ui.Text(title).Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(fmt.Sprintf("将退回第 %d 轮并沿用原执行会话开启第 %d 轮返工，旧轮记录保留；本轮验收标准需重新勾选。", round, round+1)).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		confirm := func() {
			note := strings.TrimSpace(st.opNote.Peek())
			st.reviewRejectOpen.Set(false)
			st.opNote.Set("")
			st.opNotice.Set("")
			if !d.ReviewTask(t.ID, round, false, note) {
				reason := d.TaskReviewBudgetBlocked(t.ID, round)
				if reason == "" {
					reason = "当前状态不能" + rejectLabel
				}
				st.opNotice.Set(reason)
			} else {
				delegateSyncAfterTask(a, t.ID)
			}
		}
		p11OpInput(st, "审查意见（可选）", "审查意见", c).OnSubmit(confirm)
		ui.Row().Style(s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			p11PopCancel("取消", st.reviewRejectOpen)
			p11PopConfirm(confirmLabel, confirm)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

// taskAcceptanceAttemptKey 把被拒绝的验收点击绑定到任务、状态与轮次；状态、
// 轮次或任务变化后旧提示自动失效，同一状态下条件变化时按当前 TaskAcceptance
// 重新计算原因，满足条件时显示可以验收。
func taskAcceptanceAttemptKey(t *Task) string {
	if t == nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%d", t.ID, t.Status, roundAtLeastOne(t.Round))
}

// p11AcceptanceConditions 展示 TaskAcceptance 的当前轮条件与未满足原因。
// 排队中或任何未满足条件都会在这里列出，验收结案按钮据此阻断确认弹层。
func p11AcceptanceConditions(a *App, d *Demo, t *Task, st *p11State, c Colors) {
	if !taskIsFlow(t) || t.Status == TaskDone || t.Status == TaskCancelled {
		return
	}
	acc := d.TaskAcceptance(t.ID)
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
		kitSectionTitle(false, "验收条件").Style(s.LineHeight(1.5))
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
			for _, cond := range acc.Conditions {
				cond := cond
				ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(7)).Children(func() {
					if cond.OK {
						icon("check", 12, kitToneColor(false, kitToneOK))
					} else {
						icon("x", 12, kitToneColor(false, kitToneErr))
					}
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
						ui.Text(cond.Label).Style(
							s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
							s.TextColor(c.Ink),
						)
						if cond.Detail != "" {
							ui.Text(cond.Detail).Style(
								s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
							)
						}
					})
				})
			}
		})
		if !acc.Ready {
			ui.Text("未满足条件："+strings.Join(acc.Blockers, "；")).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneWarn)),
			)
		}
		ui.Dynamic(func() {
			if st.acceptAttempt.Get() != taskAcceptanceAttemptKey(t) {
				return
			}
			if acc.Ready {
				ui.Text("验收条件已满足，可以验收结案。").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(kitToneText(false, kitToneOK)),
				)
				return
			}
			ui.Text("不能验收："+strings.Join(acc.Blockers, "；")).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(kitToneText(false, kitToneErr)),
			)
		})
	})
}

// p11ExecutionRecords 显示每轮真实的模拟执行记录（新轮在前）：会话 / 分支 /
// 工作树、步骤、自动检查、改动文件、模拟提交、独立审查、退回原因和验收信息。
func p11ExecutionRecords(d *Demo, t *Task, c Colors) {
	if !taskIsFlow(t) {
		return
	}
	records := d.ExecutionRecords(t.ID)
	if len(records) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		kitSectionTitle(false, fmt.Sprintf("执行记录（%d 轮）", len(records))).Style(s.LineHeight(1.5), s.MarginBottom(12))
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14)).Children(func() {
			for i := len(records) - 1; i >= 0; i-- {
				rec := records[i]
				if rec == nil {
					continue
				}
				p11ExecutionRecordCard(t, rec, c)
			}
		})
	})
}

func p11ExecutionRecordCard(t *Task, rec *TaskExecutionRecord, c Colors) {
	state := taskExecutionStateLabel(rec.State)
	sessionID := rec.SessionID
	if sessionID == "" {
		sessionID = t.SessionID
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4), s.Padding(10, 0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(fmt.Sprintf("第 %d 轮 · %s", roundAtLeastOne(rec.Round), state)).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			if sessionID != "" {
				ui.Text("会话 "+sessionID).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.SingleLine(true),
				)
			}
			if rec.ContactID != "" {
				ui.Text("负责人 "+rec.ContactID).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.SingleLine(true),
				)
			}
		})
		meta := strings.TrimSpace(strings.Join([]string{
			func() string {
				if rec.Branch != "" {
					return "分支 " + rec.Branch
				}
				return ""
			}(),
			func() string {
				if rec.Worktree != "" {
					return "工作树 " + rec.Worktree
				}
				return ""
			}(),
		}, " · "))
		if strings.TrimSpace(meta) != "·" && meta != "" {
			ui.Text(meta).Style(kitMonoStyle(false), s.LineHeight(1.5), s.Wrap(true))
		}
		if rec.StartedAt != "" || rec.SubmittedAt != "" {
			parts := make([]string, 0, 2)
			if rec.StartedAt != "" {
				parts = append(parts, "开始 "+rec.StartedAt)
			}
			if rec.SubmittedAt != "" {
				parts = append(parts, "提交 "+rec.SubmittedAt)
			}
			ui.Text(strings.Join(parts, " · ")).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.FontFeatures("tnum"),
			)
		}
		if rec.Summary != "" {
			ui.Text("摘要："+rec.Summary).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(c.Muted),
			)
		}
		if len(rec.Steps) == 0 && rec.State == ExecutionQueued {
			ui.Text("尚未开始执行。").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
		}
		for _, step := range rec.Steps {
			if step == nil || step.Text == "" {
				continue
			}
			timePrefix := ""
			if step.Time != "" {
				timePrefix = "[" + step.Time + "] "
			}
			ui.Text("· "+timePrefix+step.Text).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(c.Muted),
			)
		}
		for _, chk := range rec.Checks {
			if chk == nil {
				continue
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text("检查 "+chk.Name).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				)
				ui.Text(chk.Result).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.FontFeatures("tnum"),
					s.TextColor(kitToneText(false, map[bool]kitTone{true: kitToneOK, false: kitToneErr}[chk.OK])),
					s.NoShrink(true), s.SingleLine(true),
				)
			})
		}
		for _, f := range rec.Files {
			if f == nil {
				continue
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text("改动 "+f.Path).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				)
				ui.Text(fmt.Sprintf("+%d -%d", f.Add, f.Del)).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.NoShrink(true),
				)
			})
		}
		for _, cm := range rec.Commits {
			if cm == nil {
				continue
			}
			line := "提交 " + cm.ID
			if cm.Message != "" {
				line += " · " + cm.Message
			}
			ui.Text(line).Style(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(c.Muted),
				s.Wrap(true),
			)
			if len(cm.Files) > 0 {
				ui.Text("提交文件："+strings.Join(cm.Files, "、")).Style(
					s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.Wrap(true),
				)
			}
		}
		if rec.Review != nil {
			line := fmt.Sprintf("独立审查：%s", taskReviewStateLabel(rec.Review.Passed))
			if rec.Review.Reviewer != "" {
				line += " · " + rec.Review.Reviewer
			}
			if rec.Review.Note != "" {
				line += " · " + rec.Review.Note
			}
			ui.Text(line).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(c.Muted), s.Wrap(true),
			)
		}
		if rec.ReturnReason != "" || rec.ReturnedBy != "" {
			line := "退回"
			if rec.ReturnedBy != "" {
				line += " · " + rec.ReturnedBy
			}
			if rec.ReturnReason != "" {
				line += "：" + rec.ReturnReason
			}
			if rec.ReturnedAt != "" {
				line += "（" + rec.ReturnedAt + "）"
			}
			ui.Text(line).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
				s.TextColor(kitToneText(false, kitToneWarn)), s.Wrap(true),
			)
		}
		if rec.AcceptedAt != "" || rec.AcceptedBy != "" || rec.AcceptanceNote != "" {
			line := "验收"
			if rec.AcceptedBy != "" {
				line += " · " + rec.AcceptedBy
			}
			if rec.AcceptanceNote != "" {
				line += "：" + rec.AcceptanceNote
			}
			if rec.AcceptedAt != "" {
				line += "（" + rec.AcceptedAt + "）"
			}
			ui.Text(line).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
				s.TextColor(kitToneText(false, kitToneOK)), s.Wrap(true),
			)
		}
	})
}

package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func liveTaskText(c Colors, text string, color s.Color) {
	ui.Text(text).Style(s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(color))
}

func liveTaskButton(c Colors, label string, primary, disabled bool, action func()) ui.Element {
	bg, fg := c.Elevated, c.Ink
	if primary {
		bg, fg = c.Ink, c.OnAccent()
	}
	return ui.Button(label).Disabled(disabled).Style(s.Of(
		s.MaxWidth(s.Fill), s.MinHeight(34), s.Padding(5, 10), s.Radius(kitRadiusInner),
		s.Background(bg), s.TextColor(fg), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer),
	)).OnClick(action)
}

func liveTaskActions(build func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(8))).Children(build)
}

func liveTaskHeading(c Colors, title string) {
	ui.Text(title).Style(s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(17)), s.FontWeight(s.Semibold), s.TextColor(c.Ink))
}

func liveTaskLine(c Colors, label, content string) {
	if content == "" {
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 0), s.Gap(4), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line))).Children(func() {
		ui.Text(label).Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
		liveTaskText(c, content, c.Ink)
	})
}

func liveTaskPageDraw(a *App) {
	lc, st := liveFor(a), liveTasksFor(a)
	if lc == nil || st == nil {
		return
	}
	c := palette(false)
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 18, 24))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(14))).Children(func() {
				ui.Dynamic(func() {
					_ = st.Watch()
					snap := st.Snapshot()
					blocked := snap.OpInFlight || snap.PendingOp != nil
					liveTaskActions(func() {
						liveTaskButton(c, "返回看板", false, false, func() { a.GoTo(4) })
						if snap.DetailMode != "assign" {
							liveTaskButton(c, "新建交办", false, false, func() { st.SetDetailMode("assign") })
						} else if snap.ActiveTask != nil {
							liveTaskButton(c, "查看当前任务", false, false, func() { st.SetDetailMode("detail") })
						}
					})
					switch {
					case snap.OpInFlight:
						liveTaskText(c, "正在提交…", c.Muted)
					case snap.PendingOp != nil:
						liveTaskText(c, "上次提交结果待确认。请重试原操作。", c.Ink)
						liveTaskButton(c, "重试原操作", true, false, st.RetryPendingOp)
					case snap.Error != "":
						liveTaskText(c, snap.Error, kitToneText(false, kitToneErr))
					}
					if snap.DetailMode == "assign" {
						liveTaskAssignView(a, st, snap, c, blocked)
					} else if snap.ActiveTask != nil {
						liveTaskDetailView(a, lc, st, snap, c, *snap.ActiveTask, blocked)
					} else if snap.LoadingDetail {
						liveTaskText(c, "正在读取任务…", c.Muted)
					} else {
						liveTaskText(c, "任务不可用。", c.Muted)
						if snap.Error != "" {
							liveTaskButton(c, "重试读取", false, false, st.retryDetail)
						}
					}
				})
			})
		})
	})
}

func liveTaskFieldStyle(c Colors, height int) s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(height), s.Padding(7, 10), s.Radius(kitRadiusInner),
		s.Background(c.Well), s.TextColor(c.Ink), s.BorderWidth(1), s.BorderColor(c.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)))
}

func liveTaskFields(c Colors, f *liveTaskFormSignals, blocked bool) {
	ui.TextInput(f.title).Label("任务标题").Placeholder("任务标题").ReadOnly(blocked).Style(liveTaskFieldStyle(c, 36))
	ui.TextArea(f.text).Label("委托内容").Placeholder("委托内容").ReadOnly(blocked).Style(liveTaskFieldStyle(c, 72))
	ui.TextArea(f.criteria).Label("验收条件").Placeholder("验收条件").ReadOnly(blocked).Style(liveTaskFieldStyle(c, 62))
}

func liveTaskAssignView(a *App, st *liveTaskStore, snap liveTaskSnapshot, c Colors, blocked bool) {
	f := liveTaskAssignFormFor(a, snap.AssignProjectID)
	project := liveTaskProjectFor(snap.Projects, snap.AssignProjectID)
	liveTaskHeading(c, "新建交办")
	liveTaskText(c, "目标项目", c.Muted)
	var count int
	liveTaskActions(func() {
		for _, p := range snap.Projects {
			if p.canAssign() {
				count++
				liveTaskButton(c, liveTaskProjectName(snap.Projects, p.ID), false, blocked, func() { st.SetAssignProjectID(p.ID) }).
					AccessSelected(p.ID == snap.AssignProjectID).Style(s.BorderWidth(1), s.BorderColor(func() s.Color {
					if p.ID == snap.AssignProjectID {
						return c.Ink
					}
					return c.Line
				}()))
			}
		}
	})
	if count == 0 {
		if snap.LoadingBoard {
			liveTaskText(c, "正在读取项目…", c.Muted)
		} else {
			liveTaskText(c, "暂无可交办的项目。", c.Muted)
			liveTaskButton(c, "前往项目", false, false, func() { a.GoTo(12) })
		}
	} else if !project.canAssign() {
		liveTaskText(c, "请选择项目。", c.Muted)
	}
	ui.Column().Key("assign-" + snap.AssignProjectID).Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		liveTaskFields(c, f, blocked)
	})
	ui.Dynamic(func() {
		write := f.write.Get()
		liveTaskActions(func() {
			if write {
				liveTaskButton(c, "改为只读", false, blocked, func() {
					f.clearTaskFiles()
					f.write.Set(false)
				})
			} else {
				ui.Text("只读").Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
			}
			if !write && project.canChooseFiles() {
				liveTaskButton(c, "选择写入文件", false, blocked, func() {
					f.write.Set(true)
					st.loadTaskFiles(project, f, "")
				})
			}
		})
		if write {
			liveTaskFilePickerDraw(st, project, f, c, blocked)
		}
		v := f.files.Get()
		complete := strings.TrimSpace(f.title.Get()) != "" && strings.TrimSpace(f.text.Get()) != "" && strings.TrimSpace(f.criteria.Get()) != ""
		canWrite := project.canChooseFiles() && v.grantVersion == project.GrantVersion && !v.busy && len(v.selected) > 0
		liveTaskActions(func() {
			liveTaskButton(c, "确认交办", true, blocked || !complete || !project.canAssign() || (write && !canWrite), func() {
				input := f.input()
				st.AssignTask(project.ID, input[0], input[1], input[2], f.write.Peek(), f.files.Peek().selected...)
			})
			if f.title.Get() != "" || f.text.Get() != "" || f.criteria.Get() != "" || write {
				liveTaskButton(c, "清空草稿", false, blocked, f.reset)
			}
		})
	})
}

func liveTaskValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func liveTaskVerdict(value *string) string {
	switch liveTaskValue(value) {
	case "pass":
		return "通过"
	case "revise":
		return "需返工"
	case "hold":
		return "暂缓"
	default:
		return ""
	}
}

func liveTaskDetailView(a *App, lc *liveClient, st *liveTaskStore, snap liveTaskSnapshot, c Colors, t liveTask, blocked bool) {
	liveTaskHeading(c, t.Title)
	liveTaskActions(func() {
		liveTaskBadge(false, liveTaskStateLabel(t.State, t.Paused), liveTaskStateTone(t.State, t.Paused))
		ui.Text(fmt.Sprintf("第 %d 轮 · %s", t.Round, liveTaskProjectName(snap.Projects, t.ProjectID))).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
	})
	if reason := liveTaskValue(t.Reason); reason != "" {
		liveTaskText(c, reason, c.Muted)
	}
	liveTaskActions(func() {
		open := func(id string) { lc.OpenSession(t.ProjectID, id); a.GoTo(1) }
		if t.SessionID != "" {
			liveTaskButton(c, "打开执行会话", false, false, func() { open(t.SessionID) })
		}
		if id := liveTaskValue(t.ReviewSessionID); id != "" {
			liveTaskButton(c, "打开审查会话", false, false, func() { open(id) })
		}
		// #220 keeps approval decisions in the single project-scoped queue.
		liveTaskButton(c, "审批队列", false, false, func() { openLiveApprovalQueue(a, t.ProjectID, "") })
	})
	liveTaskLine(c, "委托内容", t.Text)
	liveTaskLine(c, "验收条件", t.Criteria)
	if t.Write && len(t.Paths) > 0 {
		liveTaskLine(c, "本次写入文件", strings.Join(t.Paths, "\n"))
	} else if !t.Write {
		liveTaskLine(c, "文件权限", "只读")
	}
	if verdict := liveTaskVerdict(t.Verdict); verdict != "" {
		text := verdict
		if review := liveTaskValue(t.Review); review != "" {
			text += " · " + review
		}
		liveTaskLine(c, "独立审查", text)
	}
	liveTaskDetailActions(a, st, c, t, blocked || snap.LoadingDetail)
	liveTaskTimeline(a, c, t, snap.ActiveSteps)
}

func liveTaskStaleInput(a *App, t liveTask) (edits []*liveTaskFormSignals, notes []*ui.Signal[string]) {
	prefix := t.ID + "|"
	forms, _ := a.locals["live.task.editForms"].(map[string]*liveTaskFormSignals)
	for key, form := range forms {
		if key != liveTaskEditKey(t) && strings.HasPrefix(key, prefix) && form.dirty() {
			edits = append(edits, form)
		}
	}
	drafts, _ := a.locals["live.task.notes"].(map[string]*ui.Signal[string])
	for key, note := range drafts {
		if key != liveTaskActionNoteKey(t) && strings.HasPrefix(key, prefix) && note.Get() != "" {
			notes = append(notes, note)
		}
	}
	return
}

func liveTaskDetailActions(a *App, st *liveTaskStore, c Colors, t liveTask, blocked bool) {
	note := liveTaskActionNoteSig(a, t)
	edit := liveTaskEditFormFor(a, t)
	editable := t.State == "queued" && t.Round == 1 && !t.Paused
	rework := !t.Paused && (t.State == "rework" || t.State == "acceptance" || t.State == "hold")
	accept := !t.Paused && t.State == "acceptance" && liveTaskValue(t.Verdict) == "pass" && liveTaskValue(t.Evidence) != ""
	reopen := !t.Paused && t.State == "closed"
	ui.Dynamic(func() {
		if edits, notes := liveTaskStaleInput(a, t); len(edits)+len(notes) > 0 {
			liveTaskText(c, "任务已变化，旧草稿尚未提交。", c.Muted)
			liveTaskButton(c, "清除旧草稿", false, blocked, func() {
				for _, form := range edits {
					form.reset()
				}
				for _, old := range notes {
					old.Set("")
				}
				st.bump()
			})
		}
		if rework || accept || reopen || note.Get() != "" {
			label := "返工理由"
			if accept {
				label = "验收依据或返工理由"
			}
			if reopen {
				label = "重开理由"
			}
			ui.TextInput(note).Label(label).Placeholder(label).ReadOnly(blocked).Style(liveTaskFieldStyle(c, 36))
		}
		liveTaskActions(func() {
			if editable {
				liveTaskButton(c, "编辑委托", false, blocked, func() { edit.open.Set(true) })
			}
			if !t.Paused && slices.Contains([]string{"queued", "running", "reviewQueued", "reviewing"}, t.State) {
				liveTaskButton(c, "暂停", false, blocked, func() { st.PauseTask(t) })
			}
			if (t.Paused || t.State == "uncertain" || liveTaskValue(t.Reason) != "") &&
				slices.Contains([]string{"queued", "reviewQueued", "uncertain"}, t.State) {
				label := "恢复"
				if t.State == "uncertain" {
					label = "核实并恢复"
				}
				liveTaskButton(c, label, true, blocked, func() { st.ResumeTask(t) })
			}
			if !t.Paused && (t.State == "reviewReady" || t.State == "hold") {
				label := "提交审查"
				if t.Round > 1 || t.State == "hold" {
					label = "提交复审"
				}
				liveTaskButton(c, label, true, blocked, func() { st.SubmitReview(t) })
			}
			missing := strings.TrimSpace(note.Get()) == ""
			if rework {
				liveTaskButton(c, "退回原会话返工", false, blocked || missing, func() { st.ReworkTask(t, note.Peek()) })
			}
			if accept {
				liveTaskButton(c, "验收结案", true, blocked || missing, func() { st.AcceptTask(t, note.Peek()) })
			}
			if reopen {
				liveTaskButton(c, "重开（沿用原会话）", true, blocked || missing, func() { st.ReopenTask(t, note.Peek()) })
			}
			if note.Get() != "" {
				liveTaskButton(c, "清空备注", false, blocked, func() { note.Set("") })
			}
		})
		if edit.open.Get() {
			liveTaskFields(c, edit, blocked || !editable)
			liveTaskActions(func() {
				liveTaskButton(c, "保存修改", true, blocked || !editable, func() {
					input := edit.input()
					st.EditTask(t, input[0], input[1], input[2])
				})
				liveTaskButton(c, "取消编辑", false, blocked, edit.reset)
			})
		}
	})
}

type liveTaskEvidenceKey struct {
	projectID, taskID, stepID string
}

func liveTaskEvidenceOpen(a *App, task liveTask, step liveTaskStep) *ui.Signal[bool] {
	// Local display preferences survive event-driven re-renders, not app restarts.
	state := a.Local("live.task.evidence", func() any {
		return map[liveTaskEvidenceKey]*ui.Signal[bool]{}
	}).(map[liveTaskEvidenceKey]*ui.Signal[bool])
	key := liveTaskEvidenceKey{projectID: task.ProjectID, taskID: task.ID, stepID: step.ID}
	if state[key] == nil {
		state[key] = ui.NewSignal(false)
	}
	return state[key]
}

func liveTaskStepEvidence(a *App, c Colors, task liveTask, step liveTaskStep, index int) {
	evidence := liveTaskValue(step.Evidence)
	if evidence == "" {
		return
	}
	open := liveTaskEvidenceOpen(a, task, step)
	name := fmt.Sprintf("证据：第 %d 轮 · 步骤 %d", step.Round, index+1)
	parts := ui.CollapsibleBase(open)
	parts.Trigger.Label(name).Style(s.Of(
		s.AlignSelf(s.Start), s.Align(s.Center), s.Gap(5), s.MinHeight(36), s.Padding(4, 8), s.Radius(kitRadiusInner),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(c.Elevated)),
	)).Children(func() {
		ui.Dynamic(func() {
			if open.Get() {
				icon("chevron-down", 14, c.Muted)
			} else {
				icon("chevron-right", 14, c.Muted)
			}
		})
		ui.Text("证据").Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
	})
	parts.Panel(func(panel ui.Element) {
		panel.Role(ui.RoleRegion).Label(name + "原文").Style(s.Of(s.Width(s.Fill), s.Padding(4, 8, 6)))
		parts.Trigger.Controls(panel)
		liveTaskText(c, evidence, c.Ink)
	})
}

func liveTaskTimeline(a *App, c Colors, task liveTask, items []liveTaskStep) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		ui.Text("进度").Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
		if len(items) == 0 {
			liveTaskText(c, "暂无进度记录。", c.Muted)
			return
		}
		// task.steps returns ledger order; latest entries are nearest the actions.
		for index, item := range slices.Backward(items) {
			stamp := time.UnixMilli(item.CreatedAt).Format("01-02 15:04")
			label := fmt.Sprintf("第 %d 轮 · %s · %s", item.Round, liveTaskStateLabel(item.State, false), stamp)
			ui.Column().Key(item.ID).Style(s.Of(s.Width(s.Fill), s.Padding(8, 0), s.Gap(4),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line))).Children(func() {
				ui.Text(label).Style(s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted))
				text := item.Text
				if text == "" {
					text = liveTaskVerdict(item.Verdict)
				}
				if text != "" {
					liveTaskText(c, text, c.Ink)
				}
				liveTaskStepEvidence(a, c, task, item, index)
			})
		}
	})
}

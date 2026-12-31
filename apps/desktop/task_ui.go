package main

// 任务界面公共组件（#134）。
//
// 本文件为第 04 页看板和第 11 页详情提供一致的状态标记、进度摘要、选择器和
// 任务编辑弹层。所有读写都落在 Demo 的本地模拟任务账本（Task 与 Task.Flow）
// 上，不访问真实模型、终端、文件、会话或网络。编辑弹层只调用 #128 已合入的
// SetTaskTitle、AddTaskCriterion、EditTaskCriterion、RemoveTaskCriterion。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// taskStatusLabel 返回任务状态在列表、详情和移动样例页共用的文案与语义色。
// 排队中使用中性色，避免与已完成任务的绿色圆点混淆。
func taskStatusLabel(t *Task) (string, kitTone) {
	if t == nil {
		return "", kitToneNeutral
	}
	switch t.Status {
	case TaskQueued:
		return "排队中", kitToneNeutral
	case TaskDoing:
		return FilterDoing, kitToneLive
	case TaskPaused:
		return "已暂停", kitToneWarn
	case TaskReviewing:
		return FilterReviewing, kitToneWarn
	case TaskAwaitingAcceptance:
		return "待验收", kitToneLive
	case TaskDone:
		return FilterDone, kitToneOK
	case TaskCancelled:
		return "已取消", kitToneNeutral
	default:
		if t.Status != "" {
			return t.Status, kitToneNeutral
		}
		return FilterDoing, kitToneNeutral
	}
}

// taskQueuedMark 是排队中的空心圆环：中性描边，不使用已完成任务的绿色实心点。
func taskQueuedMark(c Colors) ui.Element {
	return ui.Box().Style(
		s.Width(6), s.Height(6), s.Radius(kitRadiusPill), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(c.Subtle), s.Background(s.Transparent),
	)
}

// taskStatusMark 画状态圆点 / 旋转环 / 呼吸点：排队中空心、进行中旋转环、
// 已暂停与待审查呼吸点、待验收蓝色圆点、已完成绿色圆点、已取消中性圆点。
func taskStatusMark(t *Task, c Colors) {
	if t == nil {
		return
	}
	switch t.Status {
	case TaskQueued:
		taskQueuedMark(c)
	case TaskDoing:
		kitSpinRing()
	case TaskPaused:
		kitDot(false, kitToneWarn)
	case TaskReviewing:
		kitBeacon(false, kitToneWarn)
	case TaskAwaitingAcceptance:
		kitDot(false, kitToneLive)
	case TaskDone:
		kitDot(false, kitToneOK)
	case TaskCancelled:
		kitDot(false, kitToneNeutral)
	default:
		kitDot(false, kitToneNeutral)
	}
}

// taskStatusText 返回「状态 · 第 N 轮」的页头文字。
func taskStatusText(t *Task) string {
	label, _ := taskStatusLabel(t)
	return fmt.Sprintf("%s · 第 %d 轮", label, roundAtLeastOne(t.Round))
}

// taskIsFlow 报告任务是否已进入 #128 的新流程账本。旧演示任务 Flow 为 nil，
// 继续沿用原有退回与结案行为。
func taskIsFlow(t *Task) bool {
	return t != nil && t.Flow != nil
}

// taskCriteriaDone 统计已完成验收标准数。
func taskCriteriaDone(criteria []Criterion) int {
	n := 0
	for _, cr := range criteria {
		if cr.Done {
			n++
		}
	}
	return n
}

// taskProgressSummary 返回当前轮进度：轮次、验收标准勾选与自动检查通过数。
func taskProgressSummary(d *Demo, t *Task) string {
	if t == nil {
		return ""
	}
	round := roundAtLeastOne(t.Round)
	done := taskCriteriaDone(t.Criteria)
	text := fmt.Sprintf("第 %d 轮 · 验收 %d/%d", round, done, len(t.Criteria))
	if d == nil {
		return text
	}
	rec := d.ExecutionRecord(t.ID, round)
	if rec != nil && len(rec.Checks) > 0 {
		passed := 0
		for _, chk := range rec.Checks {
			if chk != nil && chk.OK {
				passed++
			}
		}
		text += fmt.Sprintf(" · 检查 %d/%d", passed, len(rec.Checks))
	}
	return text
}

// taskExecutionStateLabel 把执行记录的英文状态映射为界面文案。
func taskExecutionStateLabel(state string) string {
	switch state {
	case ExecutionQueued:
		return "排队中"
	case ExecutionRunning:
		return "进行中"
	case ExecutionSubmitted:
		return "已提交待审查"
	case ExecutionReviewPassed:
		return "审查通过"
	case ExecutionReviewFailed:
		return "审查退回"
	case ExecutionReturned:
		return "站长退回"
	case ExecutionAccepted:
		return "已验收"
	case ExecutionCancelled:
		return "已取消"
	default:
		if state == "" {
			return "未开始"
		}
		return state
	}
}

// taskReviewStateLabel 返回审查记录的通过 / 退回文案。
func taskReviewStateLabel(passed bool) string {
	if passed {
		return "通过"
	}
	return "退回"
}

// taskChoice 是项目、负责人等下拉选项，Value 始终是稳定保留 ID。
type taskChoice struct {
	Value string
	Label string
}

// taskContactChoices 返回可承担任务的未归档联系人：项目 Bot 在前，Mio 个人在后。
func taskContactChoices(d *Demo) []taskChoice {
	out := make([]taskChoice, 0, 3)
	if d == nil {
		return out
	}
	d.initProjectModel()
	for _, c := range d.ProjectBots() {
		if c == nil || c.ID == "" {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = c.ID
		}
		out = append(out, taskChoice{Value: c.ID, Label: name})
	}
	if c := d.Contact(ContactMioID); c != nil {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = "Mio"
		}
		out = append(out, taskChoice{Value: ContactMioID, Label: name + "（个人）"})
	}
	return out
}

// taskOwnerChoices 返回负责人选项：未归档项目 Bot 与 Mio。
func taskOwnerChoices(d *Demo) []taskChoice {
	out := make([]taskChoice, 0, 3)
	if d == nil {
		return out
	}
	d.initProjectModel()
	for _, c := range d.ProjectBots() {
		if c == nil || c.ID == "" {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = c.ID
		}
		out = append(out, taskChoice{Value: c.ID, Label: name})
	}
	if c := d.Contact(ContactMioID); c != nil {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = "Mio"
		}
		out = append(out, taskChoice{Value: ContactMioID, Label: name})
	}
	return out
}

// taskDefaultContactID 选择新建任务的默认项目 / 负责人：优先第一个未归档项目 Bot。
func taskDefaultContactID(d *Demo) string {
	if d != nil {
		if bots := d.ProjectBots(); len(bots) > 0 && bots[0] != nil && bots[0].ID != "" {
			return bots[0].ID
		}
	}
	return ContactMioID
}

// taskOwnerChoicesForProject 返回所选项目允许的负责人：项目 Bot 由对应 Bot
// 负责，Mio 个人任务由 Mio 负责；不允许把任务串到其他项目或其他 Bot。
func taskOwnerChoicesForProject(d *Demo, projectID string) []taskChoice {
	if d == nil {
		return nil
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || projectID == ContactMioID {
		if c := d.Contact(ContactMioID); c != nil {
			name := strings.TrimSpace(c.Name)
			if name == "" {
				name = "Mio"
			}
			return []taskChoice{{Value: c.ID, Label: name}}
		}
		return nil
	}
	d.initProjectModel()
	c := d.Contact(projectID)
	if c == nil || c.Kind != ContactKindBot {
		return nil
	}
	if c.Profile != nil && c.Profile.Archived {
		return nil
	}
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = c.ID
	}
	return []taskChoice{{Value: c.ID, Label: name}}
}

// taskChoiceLabel 返回选项显示文字，找不到时返回原值。
func taskChoiceLabel(options []taskChoice, value string) string {
	for _, o := range options {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// taskSelect 画一个 32px 高的下拉选择器，沿用 #58 的字段外观与 #07/#12 的
// SelectBase 交互（点击、方向键、回车、Esc 与点外面）。返回部件以便绑定 OnChange。
func taskSelect(sig *ui.Signal[string], label string, options func() []taskChoice, width float32, c Colors) *ui.SelectParts[string] {
	sel := ui.SelectBase(sig)
	sel.Trigger.Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Height(kitInputHeight), s.MinWidth(width), s.Padding(0, 8), s.NoShrink(false),
		s.Radius(kitRadiusField), s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink), s.Cursor(s.CursorPointer),
		p04Wash,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
	).Children(func() {
		ui.Text(func() string { return taskChoiceLabel(options(), sig.Get()) }).
			Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		icon("chevron-down", 13, c.Ink)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(4), s.Radius(10), s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans), s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, opt := range options() {
			opt := opt
			sel.Item(opt.Value).Label(label+"选项 "+opt.Label).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(0, 8), s.MinHeight(28), s.Radius(6),
				s.Cursor(s.CursorPointer), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Ink), p04Wash,
				s.Focused(s.Background(c.Veil(0.08))),
			).Children(func() {
				ui.Box().Style(
					s.Width(12), s.Height(12), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Opacity(func() float64 {
						if sig.Get() == opt.Value {
							return 1
						}
						return 0
					}),
				).Children(func() { icon("check", 12, c.Ink) })
				ui.Text(opt.Label).Style(s.SingleLine(true))
			})
		}
	})
	return sel
}

// taskEditRows 是编辑弹层里验收标准草稿的信号列表；每个输入框绑定到稳定的
// 信号指针，增删行时只替换列表本身，不丢失已有输入。
type taskEditRows struct {
	Rows []*ui.Signal[string]
}

// taskUIState 是第 04 / 11 页共用的任务编辑弹层状态，挂在 App.Local("task.ui")。
type taskUIState struct {
	editOpen   map[string]*ui.Signal[bool]
	editTaskID string
	editTitle  *ui.Signal[string]
	editRows   *ui.Signal[*taskEditRows]
	editNew    *ui.Signal[string]
	editErr    *ui.Signal[string]
}

func newTaskUIState() *taskUIState {
	return &taskUIState{
		editOpen:  map[string]*ui.Signal[bool]{},
		editTitle: ui.NewSignal(""),
		editRows:  ui.NewSignal(&taskEditRows{}),
		editNew:   ui.NewSignal(""),
		editErr:   ui.NewSignal(""),
	}
}

func taskUIOf(a *App) *taskUIState {
	if st, ok := a.Local("task.ui", func() any { return newTaskUIState() }).(*taskUIState); ok && st != nil {
		return st
	}
	return newTaskUIState()
}

func (st *taskUIState) editSignal(taskID string) *ui.Signal[bool] {
	sig, ok := st.editOpen[taskID]
	if !ok {
		sig = ui.NewSignal(false)
		st.editOpen[taskID] = sig
	}
	return sig
}

// taskEditOpen 为指定任务准备编辑草稿并打开弹层；同一时间只保留一个任务编辑。
func taskEditOpen(a *App, d *Demo, taskID string) {
	st := taskUIOf(a)
	for _, sig := range st.editOpen {
		if sig.Get() {
			sig.Set(false)
		}
	}
	t := d.Task(taskID)
	if t == nil {
		return
	}
	st.editTaskID = t.ID
	st.editTitle.Set(t.Title)
	rows := make([]*ui.Signal[string], 0, len(t.Criteria))
	for _, cr := range t.Criteria {
		rows = append(rows, ui.NewSignal(cr.Text))
	}
	st.editRows.Set(&taskEditRows{Rows: rows})
	st.editNew.Set("")
	st.editErr.Set("")
	st.editSignal(t.ID).Set(true)
}

// taskEditClose 关闭任务编辑弹层并清掉错误提示。
func taskEditClose(a *App, taskID string) {
	st := taskUIOf(a)
	st.editErr.Set("")
	st.editSignal(taskID).Set(false)
}

func taskEditAddRow(st *taskUIState) {
	text := strings.TrimSpace(st.editNew.Peek())
	if text == "" {
		st.editErr.Set("验收标准不能为空")
		return
	}
	rows := st.editRows.Peek()
	next := &taskEditRows{}
	if rows != nil {
		for _, sig := range rows.Rows {
			if strings.TrimSpace(sig.Peek()) == text {
				st.editErr.Set("验收标准不能重复")
				return
			}
			next.Rows = append(next.Rows, sig)
		}
	}
	next.Rows = append(next.Rows, ui.NewSignal(text))
	st.editRows.Set(next)
	st.editNew.Set("")
	st.editErr.Set("")
}

func taskEditRemoveRow(st *taskUIState, index int) {
	rows := st.editRows.Peek()
	if rows == nil || index < 0 || index >= len(rows.Rows) {
		return
	}
	next := &taskEditRows{Rows: make([]*ui.Signal[string], 0, len(rows.Rows)-1)}
	next.Rows = append(next.Rows, rows.Rows[:index]...)
	next.Rows = append(next.Rows, rows.Rows[index+1:]...)
	st.editRows.Set(next)
	st.editErr.Set("")
}

// taskEditPlan 是按编辑表单预先校验好的最终标题与验收标准。
type taskEditPlan struct {
	title    string
	texts    []string
	doneText map[string]bool
	locked   bool
}

// taskEditValidate 在任何写入之前统一校验最终表单：标题非空、任务未取消、
// 验收标准无重复；返回最终文本与各条原有勾选状态（按文本匹配，用于重排或重建
// 时保留未改文字的勾选）。校验失败时不修改任务。
func taskEditValidate(st *taskUIState, t *Task) (taskEditPlan, string) {
	plan := taskEditPlan{title: strings.TrimSpace(st.editTitle.Peek())}
	if t == nil {
		return plan, "任务不存在"
	}
	if plan.title == "" {
		return plan, "任务标题不能为空"
	}
	if t.Status == TaskCancelled {
		return plan, "已取消任务不可编辑"
	}
	plan.doneText = make(map[string]bool, len(t.Criteria))
	for _, cr := range t.Criteria {
		if cr.Done {
			plan.doneText[cr.Text] = true
		}
	}
	if t.Status == TaskDone {
		plan.locked = true
		return plan, ""
	}
	rows := st.editRows.Peek()
	seen := map[string]bool{}
	if rows != nil {
		for _, sig := range rows.Rows {
			text := strings.TrimSpace(sig.Peek())
			if text == "" {
				continue // 清空的行在保存时移除
			}
			if seen[text] {
				return plan, "验收标准不能重复"
			}
			seen[text] = true
			plan.texts = append(plan.texts, text)
		}
	}
	return plan, ""
}

// taskCriteriaSameOrder 报告当前验收标准文本顺序是否已与最终表单一致。
func taskCriteriaSameOrder(current []Criterion, texts []string) bool {
	if len(current) != len(texts) {
		return false
	}
	for i := range texts {
		if current[i].Text != texts[i] {
			return false
		}
	}
	return true
}

// taskEditSave 按最终表单先统一校验，再写入标题与验收标准。验收标准发生删除、
// 换序或改文时按最终顺序重建并恢复未改文字项的勾选，改文项与新项保持未勾选；
// 任何校验失败都在写入前返回，原任务保持不变。
func taskEditSave(a *App, st *taskUIState, taskID string) {
	d := a.Demo()
	t := d.Task(taskID)
	plan, problem := taskEditValidate(st, t)
	if problem != "" {
		st.editErr.Set(problem)
		return
	}
	if !d.SetTaskTitle(t.ID, plan.title) {
		st.editErr.Set("任务标题无法保存")
		return
	}
	if !plan.locked && !taskCriteriaSameOrder(t.Criteria, plan.texts) {
		// 先清空再按最终顺序加入，避免 EditTaskCriterion 在原地换序或删首项时
		// 撞上临时重复文本；重排后按原文本恢复勾选，改文项保持未勾选。
		for i := len(t.Criteria) - 1; i >= 0; i-- {
			if !d.RemoveTaskCriterion(t.ID, i) {
				st.editErr.Set("无法删除验收标准")
				return
			}
		}
		for _, text := range plan.texts {
			if !d.AddTaskCriterion(t.ID, text) {
				st.editErr.Set("无法添加验收标准")
				return
			}
		}
		for i, text := range plan.texts {
			if plan.doneText[text] && !d.SetCriterion(t.ID, i, true) {
				st.editErr.Set("无法恢复验收标准勾选")
				return
			}
		}
	}
	st.editErr.Set("")
	st.editSignal(t.ID).Set(false)
}

// taskEditPopover 把任务编辑弹层挂到 anchor 上。整张表单可滚动，底部按钮固定，
// 短窗下按钮仍留在弹层与窗口内。看板行和详情操作栏共用同一套草稿、校验和保存
// 路径，保证两处修改结果一致。
func taskEditPopover(a *App, t *Task, anchor ui.Element, c Colors) {
	if t == nil {
		return
	}
	st := taskUIOf(a)
	taskID := t.ID
	ui.Popover(anchor, st.editSignal(taskID), func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label("编辑任务 " + taskID)
		panel.Style(
			s.Width(340), s.MaxWidth(s.Percent(94)), s.Padding(14), s.Radius(10),
			s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Gap(8), s.Font(kitFontSans), s.Direction(s.Vertical), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		ui.Text("编辑任务 "+taskID).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(c.Ink), s.SingleLine(true), s.NoShrink(true),
		)
		locked := t.Status == TaskDone || t.Status == TaskCancelled
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("编辑任务表单").Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
				in := kitInput(false, st.editTitle, "任务标题")
				in.Label("任务标题")
				in.Style(s.Width(s.Fill), s.NoShrink(false))
				in.AutoFocus()

				ui.Text("验收标准").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				if locked {
					if len(t.Criteria) == 0 {
						ui.Text("暂无验收标准。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
						)
					} else {
						for _, cr := range t.Criteria {
							ui.Text("· "+cr.Text).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
								s.TextColor(c.Muted), s.SingleLine(true),
							)
						}
					}
					ui.Text("已完成或已取消任务的验收标准已锁定，只能修改标题。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					)
				} else {
					ui.Dynamic(func() {
						rows := st.editRows.Get()
						if rows == nil || len(rows.Rows) == 0 {
							ui.Text("暂无验收标准，可在下方添加。").Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
							)
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
							for i, sig := range rows.Rows {
								i, sig := i, sig
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
									rowInput := kitInput(false, sig, "验收标准")
									rowInput.Label(fmt.Sprintf("验收标准 %d", i+1))
									rowInput.Style(s.Grow(1), s.MinWidth(0))
									remove := ui.ButtonBase().Label(fmt.Sprintf("删除标准 %d", i+1)).Style(
										s.Height(kitInputHeight), s.Padding(0, 8), s.Radius(kitRadiusField),
										s.Background(c.Veil(0.06)), s.Cursor(s.CursorPointer),
										s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
										s.Hover(s.Background(c.Veil(0.10)), s.TextColor(c.Ink)),
										s.Pressed(s.Scale(0.96)), s.NoShrink(true),
									).OnClick(func() { taskEditRemoveRow(st, i) })
									remove.Children(func() { ui.Text("删除").Style(s.SingleLine(true)) })
								})
							}
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						addInput := kitInput(false, st.editNew, "新验收标准")
						addInput.Label("新验收标准")
						addInput.Style(s.Grow(1), s.MinWidth(0))
						addInput.OnSubmit(func() { taskEditAddRow(st) })
						kitButton(false, kitBtnSecondary, "添加标准", func() { taskEditAddRow(st) }).
							Style(s.Height(kitInputHeight), s.Padding(0, 10))
					})
					ui.Text("修改标准文字会清除该项勾选，新文字须与其他标准不同。").Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					)
				}
				ui.Dynamic(func() {
					if msg := st.editErr.Get(); msg != "" {
						ui.Text(msg).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(kitToneText(false, kitToneErr)),
						)
					}
				})
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Gap(6),
			s.PaddingTop(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消编辑", func() { taskEditClose(a, taskID) })
			kitButton(false, kitBtnPrimary, "保存任务", func() { taskEditSave(a, st, taskID) })
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

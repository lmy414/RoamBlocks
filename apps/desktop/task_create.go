package main

// 第 04 页新建任务表单（#134）。
//
// 表单在本地模拟任务账本上建单：标题、所属项目、负责人和验收标准全部通过
// 稳定 ID 绑定（项目与负责人为 Contact.ID，关联会话取负责人的主会话 Session.ID），
// 交给 #128 的 Demo.CreateTaskFlow，再逐条添加验收标准。项目由对应 Bot 负责，
// 负责人可选范围只包含所选项目，避免跨项目串单。新任务默认排队中，不自动勾选
// 任何验收标准，不连接真实模型、终端、文件、会话或网络。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// taskCreateCriteria 是新建表单里的验收标准草稿列表。
type taskCreateCriteria struct {
	Items []string
}

// taskCreateFinalCriteria 汇总已添加的标准与输入框中尚未点「添加标准」的最后
// 一条；重复时返回明确提示，不静默丢弃也不重复添加。
func taskCreateFinalCriteria(st *p04State) ([]string, string) {
	var out []string
	seen := map[string]bool{}
	cur := st.criteria.Peek()
	if cur != nil {
		for _, item := range cur.Items {
			text := strings.TrimSpace(item)
			if text == "" {
				continue
			}
			if seen[text] {
				return nil, "验收标准不能重复"
			}
			seen[text] = true
			out = append(out, text)
		}
	}
	if pending := strings.TrimSpace(st.criterionInput.Peek()); pending != "" {
		if seen[pending] {
			return nil, "验收标准不能重复"
		}
		out = append(out, pending)
	}
	return out, ""
}

func taskCreateAddCriterion(st *p04State) {
	text := strings.TrimSpace(st.criterionInput.Peek())
	if text == "" {
		st.errorMsg.Set("验收标准不能为空")
		return
	}
	cur := st.criteria.Peek()
	next := &taskCreateCriteria{}
	if cur != nil {
		for _, item := range cur.Items {
			if item == text {
				st.errorMsg.Set("验收标准不能重复")
				return
			}
			next.Items = append(next.Items, item)
		}
	}
	next.Items = append(next.Items, text)
	st.criteria.Set(next)
	st.criterionInput.Set("")
	st.errorMsg.Set("")
}

func taskCreateRemoveCriterion(st *p04State, index int) {
	cur := st.criteria.Peek()
	if cur == nil || index < 0 || index >= len(cur.Items) {
		return
	}
	next := &taskCreateCriteria{Items: make([]string, 0, len(cur.Items)-1)}
	next.Items = append(next.Items, cur.Items[:index]...)
	next.Items = append(next.Items, cur.Items[index+1:]...)
	st.criteria.Set(next)
	st.errorMsg.Set("")
}

// p04CreateOpen 准备空白草稿并打开新建任务浮层；默认项目取第一个未归档
// 项目 Bot，负责人随项目确定为同一 Bot，没有项目时回落到 Mio。
func p04CreateOpen(a *App, st *p04State) {
	d := a.Demo()
	def := taskDefaultContactID(d)
	st.title.Set("")
	st.criterionInput.Set("")
	st.criteria.Set(&taskCreateCriteria{})
	st.errorMsg.Set("")
	st.project.Set(def)
	st.owner.Set(def)
	st.createOpen.Set(true)
}

// p04CreatePopover 是新建任务的就地浮层：标题、项目、负责人、关联会话提示、
// 可增删的验收标准，以及取消 / 新建。整张表单可滚动，底部按钮固定，短窗与
// 长标准列表下按钮始终留在弹层与窗口内；输入框在静态分支里，DemoChanged 不会
// 重建正在输入的标题或标准。
func p04CreatePopover(a *App, st *p04State, anchor ui.Element, c Colors) {
	ui.Popover(anchor, st.createOpen, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label("新建任务")
		panel.Style(
			s.Width(340), s.MaxWidth(s.Percent(94)), s.Padding(14), s.Radius(10),
			s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Gap(8), s.Font(kitFontSans), s.Direction(s.Vertical), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		ui.Text("新建任务").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(c.Ink), s.NoShrink(true),
		)
		d := a.Demo()
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label("新建任务表单").Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(8)).Children(func() {
				in := kitInput(false, st.title, "任务标题")
				in.Label("任务标题")
				in.Style(s.Width(s.Fill), s.NoShrink(false))
				in.AutoFocus()
				in.OnSubmit(func() { p04Create(a, st) })

				labelStyle := s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				ui.Text("项目").Style(labelStyle)
				projSel := taskSelect(st.project, "项目", func() []taskChoice { return taskContactChoices(d) }, 0, c)
				projSel.Trigger.Style(s.Width(s.Fill))
				projSel.Trigger.OnChange(func() {
					if v := strings.TrimSpace(st.project.Peek()); v != "" && st.owner.Peek() != v {
						st.owner.Set(v)
					}
				})
				ui.Text("负责人").Style(labelStyle)
				ownerSel := taskSelect(st.owner, "负责人", func() []taskChoice {
					return taskOwnerChoicesForProject(d, st.project.Peek())
				}, 0, c)
				ownerSel.Trigger.Style(s.Width(s.Fill))
				ui.Text("项目由对应 Bot 负责，切换项目会同步负责人和关联会话。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
				ui.Text(func() string {
					ownerID := st.owner.Get()
					sess := d.PrimarySession(ownerID)
					if sess == nil {
						return "关联会话：无可用会话"
					}
					title := sess.Title
					if title == "" {
						title = sess.ID
					}
					return fmt.Sprintf("关联会话：%s（%s）", title, sess.ID)
				}).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.SingleLine(true),
				)

				ui.Text("验收标准").Style(labelStyle)
				ui.Dynamic(func() {
					list := st.criteria.Get()
					if list == nil || len(list.Items) == 0 {
						ui.Text("暂无验收标准，可在下方添加（之后也可编辑）。").Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
						)
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4)).Children(func() {
						for i, text := range list.Items {
							i, text := i, text
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text("· "+text).Style(
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
									s.TextColor(c.Muted), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
								)
								remove := ui.ButtonBase().Label(fmt.Sprintf("移除标准 %d", i+1)).Style(
									s.Height(24), s.Padding(0, 6), s.Radius(kitRadiusSmall),
									s.Background(s.Transparent), s.Cursor(s.CursorPointer),
									s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
									s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
									s.Pressed(s.Scale(0.96)), s.NoShrink(true),
								).OnClick(func() { taskCreateRemoveCriterion(st, i) })
								remove.Children(func() { ui.Text("移除").Style(s.SingleLine(true)) })
							})
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					addInput := kitInput(false, st.criterionInput, "新验收标准")
					addInput.Label("新验收标准")
					addInput.Style(s.Grow(1), s.MinWidth(0))
					addInput.OnSubmit(func() { taskCreateAddCriterion(st) })
					kitButton(false, kitBtnSecondary, "添加标准", func() { taskCreateAddCriterion(st) }).
						Style(s.Height(kitInputHeight), s.Padding(0, 10))
				})
				ui.Dynamic(func() {
					if msg := st.errorMsg.Get(); msg != "" {
						ui.Text(msg).Style(
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(kitToneText(false, kitToneErr)),
						)
					}
				})
				ui.Text("新任务进入「排队中」，需手动开始执行，并按验收条件结案。").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				)
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Gap(6),
			s.PaddingTop(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() {
				st.title.Set("")
				st.criterionInput.Set("")
				st.criteria.Set(&taskCreateCriteria{})
				st.errorMsg.Set("")
				st.createOpen.Set(false)
			})
			kitButton(false, kitBtnPrimary, "新建", func() { p04Create(a, st) }).
				Style(s.Disabled(s.Opacity(0.45))).
				Disabled(func() bool { return strings.TrimSpace(st.title.Get()) == "" })
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

// p04Create 新建一条本地演示任务：先校验标题、项目归属、负责人范围与最终
// 验收标准（含输入框中尚未添加的最后一条），再交给 Demo.CreateTaskFlow 并按
// ID 添加验收标准；建好后切到「全部」并跳到它所在的页，随后清空并关闭浮层。
func p04Create(a *App, st *p04State) {
	title := strings.TrimSpace(st.title.Peek())
	if title == "" {
		return
	}
	d := a.Demo()
	projectID := strings.TrimSpace(st.project.Peek())
	if projectID == "" {
		projectID = taskDefaultContactID(d)
	}
	allowed := taskOwnerChoicesForProject(d, projectID)
	ownerID := strings.TrimSpace(st.owner.Peek())
	if ownerID == "" && len(allowed) > 0 {
		ownerID = allowed[0].Value
	}
	validOwner := false
	for _, opt := range allowed {
		if opt.Value == ownerID {
			validOwner = true
			break
		}
	}
	if !validOwner {
		st.errorMsg.Set("负责人必须属于所选项目")
		return
	}
	sess := d.PrimarySession(ownerID)
	if sess == nil {
		st.errorMsg.Set("负责人没有可用会话")
		return
	}
	texts, problem := taskCreateFinalCriteria(st)
	if problem != "" {
		st.errorMsg.Set(problem)
		return
	}
	t := d.CreateTaskFlow(title, ownerID, sess.ID)
	if t == nil {
		st.errorMsg.Set("无法创建任务：项目已归档或负责人不可用")
		return
	}
	for _, text := range texts {
		d.AddTaskCriterion(t.ID, text)
	}
	st.title.Set("")
	st.criterionInput.Set("")
	st.criteria.Set(&taskCreateCriteria{})
	st.errorMsg.Set("")
	st.createOpen.Set(false)
	d.SetBoardFilter(FilterAll)
	if page := p04TaskPage(d, t.ID); page > 1 {
		d.SetBoardPage(page)
	}
}

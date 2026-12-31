package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 第 11 页「任务详情与多轮记录」。
//
// 定稿：design/mio-ui v12 的 11-Task-Detail-Timeline.html 与参考实图
// 11.webp（1440×900，深色）。#61 外壳提供应用骨架、主栏高 52 的标签栏和
// 右侧面板卡片；本页只画主区内容（页头 + 可滚动的任务内容与时间线）和
// 右栏面板（交付与检查，自带高 52 的标题行）。
//
// 数据全部来自 #60 的本地演示状态：打开的任务取 d.ActiveTask()，为空时
// 回落到 #12；勾选、填写意见、退回修改、验收结案都调用 Demo 的写方法，
// 因此看板和其他页面读取同一份记录。返回看板用 d.BackToBoard() 后
// a.GoTo(4)。不读写任何真实服务、文件系统或网络。

func init() {
	registerPage(11, "任务详情", p11Draw)
	registerPanel(11, p11DrawPanel)
}

const (
	// p11DefaultTaskID 是 d.ActiveTask() 为空时的回落任务，与定稿 11 页一致。
	p11DefaultTaskID = "#12"
	// p11InitialEvents 是时间线默认显示的最新几条；点击「再显示 N 条」展开全部。
	p11InitialEvents = 3
)

// p11FoldMask 复现定稿 .fold-mask 的遮罩：
// mask-image: linear-gradient(to bottom, #000 calc(100% - 72px), transparent 100%)。
// 渐隐窗口高 72 DIP 且贴住内容底部：内容高 h 超过 72 时顶部保留 (h-72)/h
// 的实心段；h 不超过 72 时 72 高的窗口向上越出内容，可见区域顶部已是
// h/72 的不透明度，整段渐隐到 0。折叠区最高 84，按估算行数求 h。
func p11FoldMask(text string, width float32) ui.LinearGradient {
	const (
		maxHeight = float32(84)
		fade      = float32(72)
		lineH     = float32(kitSizeCaption) * 1.65
	)
	lines := p11EstimatedLines(text, width)
	h := float32(lines) * lineH
	if h > maxHeight {
		h = maxHeight
	}
	if h > fade {
		solid := (h - fade) / h
		return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: s.RGB(0, 0, 0), At: 0},
			{Color: s.RGB(0, 0, 0), At: solid},
			{Color: s.Transparent, At: 1},
		}}
	}
	return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, h/fade), At: 0},
		{Color: s.Transparent, At: 1},
	}}
}

// p11EstimatedLines 估算文本在给定宽度文档流里的行数：中日韩字符按 12 DIP，
// 西文按 6.4 DIP，空格按 3.5 DIP，换行符分段。只用来决定折叠遮罩比例。
func p11EstimatedLines(text string, width float32) int {
	lines, x := 1, float32(0)
	for _, r := range text {
		if r == '\n' {
			lines++
			x = 0
			continue
		}
		var w float32
		switch {
		case r == ' ':
			w = 3.5
		case r >= 0x2E80:
			w = kitSizeCaption
		default:
			w = 6.4
		}
		if x+w > width {
			lines++
			x = 0
		}
		x += w
	}
	return lines
}

// p11Compact 报告窗口是否处于 <= 768 的紧凑（移动）外壳布局：此时右栏卡片
// 不显示，本页需要把意见输入放进主区，并让页头折行。
func p11Compact() bool {
	return ui.Current().Size().Get().Width <= 768
}

// p11TextWidth 是文档流的大致可用宽度，用于估算背景说明换行数：定稿
// 1440×900 下为 720 居中；紧凑布局下主区满宽、左右各 16 内边距。
func p11TextWidth() float32 {
	w := ui.Current().Size().Get().Width
	if w <= 768 {
		if w-32 < 160 {
			return 160
		}
		return w - 32
	}
	return 720
}

// p11State 是本页的本地交互状态，挂在 App.Local("page11") 上，切页后保留。
type p11State struct {
	note       *ui.Signal[string] // 右栏底部「添加验收意见或退回原因…」
	descOpen   *ui.Signal[bool]   // 背景说明是否展开
	eventsAll  *ui.Signal[bool]   // 时间线是否已显示全部
	returnOpen *ui.Signal[bool]   // 退回修改确认弹层
	acceptOpen *ui.Signal[bool]   // 验收结案确认弹层

	// #134 流程操作弹层与提示：暂停恢复开始直接执行，取消 / 重新打开 /
	// 审查退回在就地弹层里确认并填写可选原因，操作提示显示被拒绝的原因。
	opNote           *ui.Signal[string]
	opNotice         *ui.Signal[string]
	acceptAttempt    *ui.Signal[string]
	cancelOpen       *ui.Signal[bool]
	reopenOpen       *ui.Signal[bool]
	reviewRejectOpen *ui.Signal[bool]
}

func p11NewState() *p11State {
	return &p11State{
		note:             ui.NewSignal(""),
		descOpen:         ui.NewSignal(false),
		eventsAll:        ui.NewSignal(false),
		returnOpen:       ui.NewSignal(false),
		acceptOpen:       ui.NewSignal(false),
		opNote:           ui.NewSignal(""),
		opNotice:         ui.NewSignal(""),
		acceptAttempt:    ui.NewSignal(""),
		cancelOpen:       ui.NewSignal(false),
		reopenOpen:       ui.NewSignal(false),
		reviewRejectOpen: ui.NewSignal(false),
	}
}

// p11StateOf 取本页状态，第一次调用时由 App.Local 建好。
func p11StateOf(a *App) *p11State {
	st, _ := a.Local("page11", func() any { return p11NewState() }).(*p11State)
	return st
}

// p11Task 返回当前要展示的任务：ActiveTask 为空时回落到 #12。
func p11Task(d *Demo) *Task {
	if t := d.ActiveTask(); t != nil {
		return t
	}
	return d.Task(p11DefaultTaskID)
}

// p11StatusLabel 返回任务状态在页头的文案与语义色，与看板共用同一映射。
func p11StatusLabel(t *Task) (string, kitTone) {
	return taskStatusLabel(t)
}

// p11ChecksSummary 返回右栏标题旁的整体检查结论与语义色。
func p11ChecksSummary(t *Task) (string, kitTone) {
	if len(t.Checks) == 0 {
		return "暂无检查", kitToneNeutral
	}
	if t.ChecksOK {
		return "全部通过", kitToneOK
	}
	return "有待处理", kitToneWarn
}

// p11ToneText 把语义色映射为可读的文字颜色。
func p11ToneText(tone kitTone, c Colors) s.Color {
	if tone == kitToneNeutral {
		return c.Subtle
	}
	return kitToneText(false, tone)
}

// p11DoneCount 统计已完成验收标准数。
func p11DoneCount(criteria []Criterion) int {
	n := 0
	for _, cr := range criteria {
		if cr.Done {
			n++
		}
	}
	return n
}

// p11Back 返回看板：先让演示状态回到看板列表，再切到第 4 页。
func p11Back(a *App) {
	a.Demo().BackToBoard()
	a.GoTo(4)
}

// p11SessionPage 返回关联会话对应的页面：Mio 1、统筹 2、独立审查 3、开发 10。
func p11SessionPage(d *Demo, sessionID string) int {
	sess := d.Session(sessionID)
	if sess == nil {
		return 1
	}
	switch sess.Kind {
	case SessionKindMio:
		return 1
	case SessionKindCoord:
		return 2
	case SessionKindReview:
		return 3
	case SessionKindDev:
		return 10
	default:
		return 1
	}
}

// p11OpenRelated 打开任务关联会话并切到对应页面，保留该会话记住的右栏工具
// 与草稿（#127）。
func p11OpenRelated(a *App, d *Demo, t *Task) {
	if t.SessionID == "" {
		return
	}
	if d.Session(t.SessionID) == nil {
		return
	}
	a.OpenSessionAt(t.SessionID, p11SessionPage(d, t.SessionID))
}

// p11SubmitNote 把右栏输入的意见写入任务记录并清空输入。
func p11SubmitNote(d *Demo, t *Task, st *p11State) {
	text := strings.TrimSpace(st.note.Peek())
	if text == "" || t == nil {
		return
	}
	if d.AddTaskNote(t.ID, text) {
		st.note.Set("")
	}
}

// p11Draw 画第 11 页主区：页头（返回看板、编号与标题、状态、操作）与
// 可滚动的任务内容（核对信息、验收标准、多轮执行与补证）。
func p11Draw(a *App) {
	st := p11StateOf(a)
	c := palette(false)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		t := p11Task(d)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(c.Card), s.MinHeight(0),
		).Children(func() {
			if t == nil {
				p11MissingPage(a, c)
				return
			}
			p11Head(a, d, t, st, c)
			p11Body(a, d, t, st, c)
		})
	})
}

// p11MissingPage 是没有可展示任务时的兜底：仍保留返回看板入口。
func p11MissingPage(a *App, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(18, 28, 14), s.Align(s.Center), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line), s.NoShrink(true),
	).Children(func() {
		p11BackButton(a, c)
		ui.Text("/").Style(s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(c.Strong))
		ui.Text("任务不存在").Style(
			s.FontSize(kitFont(17)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.34), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Padding(20, 28, 24)).Children(func() {
		ui.Text("未找到任务记录，请返回看板重新选择。").Style(
			s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
	})
}

// p11BackButton 是页头左侧的「← 看板」按钮（.btn-ghost，padding 0 4 0 0）。
func p11BackButton(a *App, c Colors) ui.Element {
	back := kitButtonWith(false, kitBtnGhost, "返回看板", func() { p11Back(a) }, func() {
		icon("arrow-left", 14, c.Muted)
		ui.Text("看板").Style(s.SingleLine(true))
	})
	return back.Style(s.Padding(0, 4, 0, 0))
}

// p11Head 是 .page-head：返回看板 / 标题 / 状态在左，退回与结案在右。
// 紧凑外壳宽度（<= 768）下右栏隐藏，页头折成标题行与状态/操作行两行，
// 保证标题不被挤出，退回与结案始终可点。
func p11Head(a *App, d *Demo, t *Task, st *p11State, c Colors) {
	compact := p11Compact()
	titleStyle := []s.Attr{
		s.FontSize(kitFont(17)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.34), s.LineHeight(1.5),
		s.TextColor(c.Ink), s.FontFeatures("tnum"), s.SingleLine(true), s.MinWidth(0),
	}
	actions := func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true),
		).Children(func() {
			p11ReturnButton(a, d, t, st, c)
			p11AcceptButton(a, d, t, st, c)
		})
	}
	if compact {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10),
			s.Padding(14, 16, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
			s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Width(s.Fill), s.MinWidth(0),
			).Children(func() {
				p11BackButton(a, c)
				ui.Text("/").Style(s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(c.Strong), s.NoShrink(true))
				ui.Text(t.ID + " " + t.Title).Style(titleStyle...)
			})
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Gap(8), s.Width(s.Fill),
			).Children(func() {
				p11Status(t, c)
				actions()
			})
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(18, 28, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10),
			s.Grow(1), s.MinWidth(0),
		).Children(func() {
			p11BackButton(a, c)
			ui.Text("/").Style(s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(c.Strong), s.NoShrink(true))
			ui.Text(t.ID + " " + t.Title).Style(titleStyle...)
			p11Status(t, c)
		})
		actions()
	})
}

// p11Status 是页头的状态标记：进行中为旋转环加扫光文字，待审查为呼吸点，
// 排队中为中性空心环，待验收为蓝色圆点，已完成为绿色圆点，后跟「第 N 轮」。
func p11Status(t *Task, c Colors) ui.Element {
	label, tone := p11StatusLabel(t)
	text := fmt.Sprintf("%s · 第 %d 轮", label, roundAtLeastOne(t.Round))
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
	).Children(func() {
		switch tone {
		case kitToneLive:
			if t.Status == TaskDoing {
				kitSpinRing()
				shimmer := ui.Loop(2400*time.Millisecond, ui.EaseInOut)
				ui.Text(text).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(func() s.Color {
						k := float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(shimmer.Get())))
						return c.Muted.Mix(c.Ink, k)
					}),
					s.NoWrap(true), s.MaxLines(1),
				)
				return
			}
			kitDot(false, kitToneLive)
			ui.Text(text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.NoWrap(true), s.MaxLines(1))
		case kitToneWarn:
			if t.Status == TaskReviewing {
				kitBeacon(false, kitToneWarn)
			} else {
				kitDot(false, kitToneWarn)
			}
			ui.Text(text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.NoWrap(true), s.MaxLines(1))
		case kitToneOK:
			kitDot(false, kitToneOK)
			ui.Text(text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.NoWrap(true), s.MaxLines(1))
		default:
			if t.Status == TaskQueued {
				taskQueuedMark(c)
			} else if t.Status == TaskCancelled {
				kitDot(false, kitToneNeutral)
			}
			ui.Text(text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.NoWrap(true), s.MaxLines(1))
		}
	})
}

// p11ReturnButton 是「退回修改」次按钮，就地弹出确认弹层。新流程任务只在
// 进行中、待审查或待验收时允许退回，其他状态禁用；退回沿用原执行会话。
func p11ReturnButton(a *App, d *Demo, t *Task, st *p11State, c Colors) ui.Element {
	flow := taskIsFlow(t)
	allowed := true
	if flow {
		switch t.Status {
		case TaskDoing, TaskReviewing, TaskAwaitingAcceptance:
		default:
			allowed = false
		}
	}
	btn := kitButton(false, kitBtnSecondary, "退回修改", func() {
		if !allowed {
			return
		}
		open := st.returnOpen.Peek()
		st.acceptOpen.Set(false)
		st.cancelOpen.Set(false)
		st.reopenOpen.Set(false)
		st.reviewRejectOpen.Set(false)
		st.returnOpen.Set(!open)
	})
	if !allowed {
		btn.Style(s.Opacity(0.45))
		btn.Disabled(true)
	}
	confirm := func() {
		if !allowed {
			return
		}
		note := st.note.Peek()
		st.returnOpen.Set(false)
		st.note.Set("")
		if flow {
			if d.ReturnTaskRound(t.ID, t.Round, note) {
				delegateSyncAfterTask(a, t.ID)
			}
		} else {
			d.ReturnTask(t.ID, note)
		}
	}
	ui.Popover(btn, st.returnOpen, func(panel ui.Element) {
		p11ConfirmPanel(panel, c)
		ui.Text("退回修改？").Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		hint := "状态将回到进行中，轮次 +1。"
		if flow {
			hint = "状态将回到进行中，轮次 +1，沿用原执行会话；本轮验收标准需重新勾选。"
		}
		ui.Text(hint).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		p11PopInput(st, "退回原因（可选）", "退回原因", c).OnSubmit(confirm)
		ui.Row().Style(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			p11PopCancel("取消", st.returnOpen)
			p11PopConfirm("确认退回", confirm)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
	return btn
}

// p11AcceptButton 是「验收结案」主按钮，就地弹出确认弹层。新流程任务按
// TaskAcceptance 条件校验：不满足时拒绝弹出误导确认并展示未满足条件；已完成
// 或已取消时禁用。
func p11AcceptButton(a *App, d *Demo, t *Task, st *p11State, c Colors) ui.Element {
	flow := taskIsFlow(t)
	done := t.Status == TaskDone
	cancelled := t.Status == TaskCancelled
	disabled := done || cancelled
	btn := kitButtonWith(false, kitBtnPrimary, "验收结案", func() {
		if disabled {
			return
		}
		st.returnOpen.Set(false)
		st.cancelOpen.Set(false)
		st.reopenOpen.Set(false)
		st.reviewRejectOpen.Set(false)
		if flow {
			acc := d.TaskAcceptance(t.ID)
			if !acc.Ready {
				st.acceptOpen.Set(false)
				st.acceptAttempt.Set(taskAcceptanceAttemptKey(t))
				return
			}
		}
		st.acceptAttempt.Set("")
		st.acceptOpen.Set(!st.acceptOpen.Peek())
	}, func() {
		icon("check", 13, c.OnAccent())
		ui.Text("验收结案").Style(s.SingleLine(true))
	})
	if disabled {
		btn.Style(s.Opacity(0.45))
	}
	btn.Disabled(disabled)
	confirm := func() {
		if disabled {
			return
		}
		note := st.note.Peek()
		if flow {
			acc := d.TaskAcceptance(t.ID)
			if !acc.Ready {
				st.acceptOpen.Set(false)
				st.acceptAttempt.Set(taskAcceptanceAttemptKey(t))
				return
			}
		}
		st.acceptOpen.Set(false)
		st.note.Set("")
		if flow {
			if d.AcceptTaskRound(t.ID, t.Round, note) {
				delegateSyncAfterTask(a, t.ID)
			}
		} else {
			d.AcceptTask(t.ID, note)
		}
	}
	ui.Popover(btn, st.acceptOpen, func(panel ui.Element) {
		p11ConfirmPanel(panel, c)
		ui.Text("验收结案？").Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		text := "全部验收标准标记为完成，状态改为已完成。"
		if flow {
			text = "全部验收条件已满足，状态改为已完成。"
		}
		ui.Text(text).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		p11PopInput(st, "验收意见（可选）", "验收意见", c).OnSubmit(confirm)
		ui.Row().Style(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(6), s.MarginTop(2)).Children(func() {
			p11PopCancel("取消", st.acceptOpen)
			p11PopConfirm("确认结案", confirm)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
	return btn
}

// p11ConfirmPanel 是就地确认弹层的面壳，沿用 reset 弹层的底色、描边与阴影。
func p11ConfirmPanel(panel ui.Element, c Colors) {
	panel.Role(ui.RoleAlertDialog)
	panel.Style(
		s.Width(268), s.Padding(14), s.Radius(10),
		s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		s.Gap(10),
	)
}

// p11PopInput 是弹层里的意见 / 原因输入框，与右栏底部输入共用同一份草稿，
// 因此在紧凑宽度（右栏隐藏）时也能先填意见再退回或结案；回车即确认。
func p11PopInput(st *p11State, placeholder, label string, c Colors) *ui.TextInputElement {
	in := ui.TextInput(st.note).Placeholder(placeholder)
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

// p11PopCancel 是弹层的次按钮，默认获得焦点以让 Esc/回车安全取消。
func p11PopCancel(label string, open *ui.Signal[bool]) {
	c := palette(false)
	btn := ui.ButtonBase().Label(label).AutoFocus()
	btn.Style(
		s.Height(28), s.Padding(0, 10), s.Radius(kitRadiusSmall),
		s.Background(c.Veil(0.06)), s.Cursor(s.CursorPointer),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Muted),
		s.Hover(s.Background(c.Veil(0.10)), s.TextColor(c.Ink)),
		s.Pressed(s.Scale(0.96)),
	).OnClick(func() { open.Set(false) }).Children(func() {
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// p11PopConfirm 是弹层的主按钮。
func p11PopConfirm(label string, onClick func()) {
	c := palette(false)
	btn := ui.ButtonBase().Label(label)
	btn.Style(
		s.Height(28), s.Padding(0, 10), s.Radius(kitRadiusSmall),
		s.Background(c.Ink), s.Cursor(s.CursorPointer),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.LineHeight(1.5), s.TextColor(c.Ground),
		s.Hover(s.Opacity(0.9)),
		s.Pressed(s.Scale(0.96)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// p11Body 是 .page-scroll：纵向滚动，内容 720 居中，依次为核对信息、
// 验收标准（含折叠的背景说明）与多轮执行与补证。
func p11Body(a *App, d *Demo, t *Task, st *p11State, c Colors) {
	compact := p11Compact()
	pad := []s.Attr{s.Padding(20, 28, 24)}
	if compact {
		pad = []s.Attr{s.Padding(16, 16, 24)}
	}
	ui.ScrollView().Style(append([]s.Attr{
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
	}, pad...)...).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Direction(s.Vertical), s.Gap(20),
		).Children(func() {
			p11Facts(a, d, t, c)
			if taskIsFlow(t) {
				p11FlowOps(a, d, t, st, c)
			}
			p11Criteria(d, t, st, c)
			if taskIsFlow(t) {
				p11AcceptanceConditions(a, d, t, st, c)
			}
			if compact {
				// 紧凑宽度下右栏不显示，把意见输入放进主区，退回与结案
				// 的弹层也各自带输入框，任何宽度都能填写意见后再操作。
				ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
					kitSectionTitle(false, "验收意见").Style(s.LineHeight(1.5))
					p11NoteInput(d, t, st, c)
				})
			}
			if taskIsFlow(t) {
				p11ExecutionRecords(d, t, c)
			}
			p11Timeline(d, t, st, c)
		})
	})
}

// p11Facts 是 .kv-table：负责人、关联会话、工作树、独立审查。
func p11Facts(a *App, d *Demo, t *Task, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10),
		s.Padding(14, 0), s.BorderWidth(1, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		p11KVRow("负责人", c, func() {
			if t.OwnerID != "" || t.Owner != "" {
				avatar(t.OwnerID == ContactMioID || t.Owner == "Mio", 16)
			}
			owner := t.Owner
			if owner == "" {
				owner = "—"
			}
			ui.Text(owner).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
				s.TextColor(c.Ink), s.SingleLine(true),
			)
		})
		p11KVRow("关联会话", c, func() {
			if t.RelatedLabel == "" || t.SessionID == "" {
				ui.Text("—").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted))
				return
			}
			link := ui.ButtonBase().Label("打开关联会话 " + t.RelatedLabel).OnClick(func() {
				p11OpenRelated(a, d, t)
			})
			link.Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(6),
				s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ic := t.SessionIcon
				if ic == "" {
					ic = "git-branch"
				}
				icon(ic, 13, c.Muted)
				ui.Text(t.RelatedLabel).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Ink), s.SingleLine(true),
				)
				icon("arrow-up-right", 12, c.Muted)
			})
		})
		if taskIsFlow(t) {
			p11KVRow("执行进度", c, func() {
				ui.Text(taskProgressSummary(d, t)).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted),
					s.FontFeatures("tnum"), s.SingleLine(true),
				)
			})
		}
		p11KVRow("工作树", c, func() {
			if t.Worktree == "" {
				ui.Text("—").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted))
				return
			}
			ui.Text(t.Worktree).Style(
				kitMonoStyle(false), s.LineHeight(1.5), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			)
		})
		p11KVRow("独立审查", c, func() {
			tone := kitToneNeutral
			line := t.ReviewLine
			if line == "" {
				line = "未开始"
			} else if t.ReviewOK {
				tone = kitToneOK
			} else {
				tone = kitToneWarn
			}
			kitDot(false, tone)
			ui.Text(line).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Muted))
		})
	})
}

// p11KVRow 是一行核对信息：左标签宽 82，右值区域占满剩余宽度，间距 12。
func p11KVRow(label string, c Colors, children func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
	).Children(func() {
		ui.Box().Style(s.Width(82), s.NoShrink(true)).Children(func() {
			ui.Text(label).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.SingleLine(true),
			)
		})
		ui.Row().Style(
			s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		).Children(children)
	})
}

// p11Criteria 是「验收标准」区：标题计数、可勾选清单与折叠的背景说明。
func p11Criteria(d *Demo, t *Task, st *p11State, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		title := fmt.Sprintf("验收标准（%d / %d）", p11DoneCount(t.Criteria), len(t.Criteria))
		kitSectionTitle(false, title).Style(s.LineHeight(1.5))
		if taskIsFlow(t) {
			ui.Text("每轮需重新勾选全部验收标准，修改标准文字会清除该项勾选。").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
		}
		if len(t.Criteria) == 0 {
			ui.Text("暂无验收标准。").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.Padding(10, 0),
			)
		} else {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
				for i := range t.Criteria {
					p11CriterionRow(d, t, i, c)
				}
			})
		}
		if t.Background != "" {
			p11BackgroundBlock(t, st, c)
		}
	})
}

// p11CriterionRow 是一条可勾选的验收标准，点击整行切换完成状态。
func p11CriterionRow(d *Demo, t *Task, index int, c Colors) {
	cr := t.Criteria[index]
	row := ui.ButtonBase().Label(cr.Text).Role(ui.RoleCheckBox).Checked(cr.Done)
	row.Style(
		s.Width(s.Fill), s.NoShrink(false), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.Start), s.Gap(9), s.Padding(9, 0), s.Radius(0),
		s.Background(s.Transparent), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		d.ToggleCriterion(t.ID, index)
	}).Children(func() {
		box := []s.Attr{
			s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(4), s.BorderWidth(1),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		}
		if cr.Done {
			box = append(box, s.Background(s.RGBA(82, 196, 138, 0.12)), s.BorderColor(s.RGBA(82, 196, 138, 0.35)))
		} else {
			box = append(box, s.BorderColor(c.Strong))
		}
		ui.Box().Style(box...).Children(func() {
			if cr.Done {
				icon("check", 11, kitToneColor(false, kitToneOK))
			}
		})
		color := c.Ink
		if !cr.Done {
			color = c.Muted
		}
		ui.Text(cr.Text).Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Regular), s.LineHeight(1.5),
			s.TextColor(color), s.Grow(1), s.MinWidth(0),
		)
	})
}

// p11BackgroundBlock 是折叠的背景说明：收起时高 84 并在最后 72 DIP 渐隐，
// 「展开完整说明 / 收起说明」切换全文。
func p11BackgroundBlock(t *Task, st *p11State, c Colors) {
	open := st.descOpen.Get()
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.MarginTop(12),
	).Children(func() {
		textStyle := []s.Attr{
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.65), s.TextColor(c.Subtle),
		}
		if open {
			ui.Box().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
				ui.Text(t.Background).Style(append(textStyle, s.Width(s.Fill))...)
			})
		} else {
			ui.Box().Style(
				s.Width(s.Fill), s.Direction(s.Vertical), s.MaxHeight(84), s.Overflow(s.Clip),
			).Mask(ui.Mask{Image: p11FoldMask(t.Background, p11TextWidth())}).Children(func() {
				ui.Text(t.Background).Style(append(textStyle, s.Width(s.Fill))...)
			})
		}
		label, chevron := "展开完整说明", "chevron-down"
		if open {
			label, chevron = "收起说明", "chevron-up"
		}
		fold := ui.ButtonBase().Label(label).OnClick(func() { st.descOpen.Set(!open) })
		fold.Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(5),
			s.Padding(4, 0), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0),
			s.Cursor(s.CursorPointer), s.AlignSelf(s.Start),
		).Children(func() {
			icon(chevron, 12, c.Muted)
			ui.Text(label).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
				s.TextColor(c.Muted), s.SingleLine(true),
			)
		})
	})
}

// p11Timeline 是「多轮执行与补证」：按视角 round 取新→旧的时间线，
// 默认显示最新 3 条，「再显示 N 条」展开其余全部。
func p11Timeline(d *Demo, t *Task, st *p11State, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		kitSectionTitle(false, "多轮执行与补证").Style(s.LineHeight(1.5), s.MarginBottom(12))
		events := d.TaskEvents(t.ID, EventViewRound)
		if len(events) == 0 {
			ui.Text("还没有执行记录。").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.Padding(4, 0),
			)
			return
		}
		shown := len(events)
		if len(events) > p11InitialEvents && !st.eventsAll.Get() {
			shown = p11InitialEvents
		}
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14)).Children(func() {
			for _, ev := range events[:shown] {
				p11EventRow(ev, c)
			}
		})
		if shown < len(events) {
			label := fmt.Sprintf("再显示 %d 条", len(events)-shown)
			more := ui.ButtonBase().Label(label).OnClick(func() { st.eventsAll.Set(true) })
			more.Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(5),
				s.Padding(4, 0), s.MarginTop(12), s.Background(s.Transparent), s.BorderWidth(0),
				s.Radius(0), s.Cursor(s.CursorPointer), s.AlignSelf(s.Start),
			).Children(func() {
				icon("chevron-down", 12, c.Muted)
				ui.Text(label).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
					s.TextColor(c.Muted), s.SingleLine(true),
				)
			})
		}
	})
}

// p11EventRow 是时间线的一条：20px 头像、作者与时间、正文。
func p11EventRow(ev TaskEvent, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10),
	).Children(func() {
		p11AuthorAvatar(ev.AuthorID, 20, c)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.SpaceBetween), s.Gap(8),
			).Children(func() {
				ui.Text(ev.Author).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
					s.TextColor(c.Ink), s.SingleLine(true), s.MinWidth(0),
				)
				ui.Text(ev.Time).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.FontFeatures("tnum"), s.NoShrink(true),
				)
			})
			ui.Text(ev.Text).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted), s.LineHeight(1.55), s.MarginTop(2),
			)
		})
	})
}

// p11AuthorAvatar 按作者画头像：Mio 用徽记头像，工程 Bot 用工程头像，
// 站长与其他作者用 20px 圆形墨色徽标（同 .owner-av 的 M）。
func p11AuthorAvatar(authorID string, size float32, c Colors) {
	switch authorID {
	case ContactMioID:
		avatar(true, size)
	case ContactBotID:
		avatar(false, size)
	default:
		ui.Box().Style(
			s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(c.Ink),
		).Children(func() {
			ui.Text("M").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Semibold), s.TextColor(c.Ground), s.SingleLine(true),
			)
		})
	}
}

// p11DrawPanel 画第 11 页右栏「交付与检查」：自带高 52 的标题行
// （标题 + 检查结论），主体是自动检查与改动文件，底部是意见输入。
func p11DrawPanel(a *App) {
	st := p11StateOf(a)
	c := palette(false)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		t := p11Task(d)
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(c.Card), s.MinHeight(0),
		).Children(func() {
			p11PanelHead(t, c)
			p11PanelBody(a, t, c)
			if t != nil {
				p11PanelFoot(d, t, st, c)
			}
		})
	})
}

// p11PanelHead 是右栏 52 高标题行：左侧「交付与检查」，右侧检查结论。
func p11PanelHead(t *Task, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.Padding(0, 16), s.Direction(s.Horizontal),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line), s.NoShrink(true),
	).Children(func() {
		ui.Text("交付与检查").Style(
			s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Semibold), s.LineHeight(1.5),
			s.TextColor(c.Ink), s.SingleLine(true),
		)
		if t == nil {
			ui.Text("—").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle))
			return
		}
		label, tone := p11ChecksSummary(t)
		ui.Text(label).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.FontFeatures("tnum"),
			s.TextColor(p11ToneText(tone, c)), s.NoShrink(true), s.SingleLine(true),
		)
	})
}

// p11PanelBody 是右栏可滚动主体：自动检查与改动文件两组列表。
func p11PanelBody(a *App, t *Task, c Colors) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(14, 16),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(14)).Children(func() {
			if t == nil {
				ui.Text("未找到任务记录。").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle))
				return
			}
			p11ChecksSection(t, c)
			p11FilesSectionWithApp(a, t, c)
		})
	})
}

// p11ChecksSection 是「自动检查」列表：左名称、右结果（12px 等宽数字）。
func p11ChecksSection(t *Task, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		kitSectionTitle(false, "自动检查").Style(s.LineHeight(1.5))
		if len(t.Checks) == 0 {
			p11PanelEmpty("暂无检查记录", c)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			for _, chk := range t.Checks {
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(20), s.Padding(10, 0),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
				).Children(func() {
					ui.Text(chk.Name).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Ink),
						s.SingleLine(true), s.MinWidth(0),
					)
					col := c.Muted
					if t.ChecksOK {
						col = kitToneText(false, kitToneOK)
					}
					ui.Text(chk.Result).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.FontFeatures("tnum"),
						s.TextColor(col), s.NoShrink(true), s.SingleLine(true),
					)
				})
			}
		})
	})
}

// p11FilesSection 是「改动文件（N）」列表：等宽路径与 +增 -删 统计。
func p11FilesSection(t *Task, c Colors) {
	p11FilesSectionWithApp(nil, t, c)
}

func p11FilesSectionWithApp(a *App, t *Task, c Colors) {
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
		kitSectionTitle(false, fmt.Sprintf("改动文件（%d）", len(t.Files))).Style(s.LineHeight(1.5))
		if len(t.Files) == 0 {
			p11PanelEmpty("暂无改动文件", c)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical)).Children(func() {
			for _, f := range t.Files {
				f := f
				row := ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(20), s.Padding(10, 0),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(c.Hover())),
				)
				if a != nil {
					row = row.Role(ui.RoleButton).Focusable().Label(f.Path).Tooltip("在文件面板查看 Diff").
						OnClick(func() { a.LocateTaskFile(t.ID, f.Path) })
				}
				row.Children(func() {
					ui.Text(f.Path).Style(
						s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(c.Muted), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					)
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
					).Children(func() {
						ui.Text("+"+strconv.Itoa(f.Add)).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.FontFeatures("tnum"), s.TextColor(kitToneColor(false, kitToneOK)),
						)
						ui.Text("-"+strconv.Itoa(f.Del)).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.FontFeatures("tnum"), s.TextColor(kitToneColor(false, kitToneErr)),
						)
					})
				})
			}
		})
	})
}

// p11PanelEmpty 是右栏列表的空态行，保持与数据行相同的底边分隔。
func p11PanelEmpty(text string, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(10, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle))
	})
}

// p11NoteInput 是「添加验收意见或退回原因…」输入行：圆形加号提交意见，
// 回车同样提交。右栏底部与紧凑宽度的主区共用同一组件与同一份草稿。
func p11NoteInput(d *Demo, t *Task, st *p11State, c Colors) ui.Element {
	return ui.Row().Style(
		s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Direction(s.Horizontal),
		s.Align(s.Center), s.Gap(8), s.Radius(8), s.Background(c.Elevated),
		s.BorderWidth(1), s.BorderColor(c.Line),
	).Children(func() {
		plus := ui.ButtonBase().Label("添加验收意见").OnClick(func() {
			p11SubmitNote(d, t, st)
		})
		plus.Style(
			s.Width(22), s.Height(22), s.Radius(kitRadiusSmall), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(c.Hover())), s.Pressed(s.Scale(0.96)),
		).Children(func() {
			icon("plus", 14, c.Subtle)
		})
		input := ui.TextInput(st.note).Placeholder("添加验收意见或退回原因…").OnSubmit(func() {
			p11SubmitNote(d, t, st)
		})
		input.Label("添加验收意见或退回原因").Style(
			s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.TextColor(c.Ink), s.PlaceholderColor(c.Subtle),
			s.CaretColor(c.Ink), s.SelectionColor(c.Ink.Alpha(0.2)),
		)
	})
}

// p11PanelFoot 是右栏底部输入区：上边一条分隔线包住意见输入行。
func p11PanelFoot(d *Demo, t *Task, st *p11State, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(10, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		s.NoShrink(true),
	).Children(func() {
		p11NoteInput(d, t, st, c)
	})
}

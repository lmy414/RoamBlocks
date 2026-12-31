package main

// 第 6 页「定时与记忆」：左侧定时计划与执行记录，右栏长期记忆。
//
// 定稿：design/mio-ui v12 的 06-Memory-Schedule.html（1440×900，深色）。
// 主卡片顶栏由 #62 绘制（52px），本页在其下画页面标题区、可滚动的计划与
// 执行历史，以及底部的撤销提示条；右栏由本页 registerPanel 注册，自绘
// 52px「长期记忆」标题行、搜索框和记忆列表（#61 不对 06 页绘制工具页签）。
//
// 计划与执行模型见 schedule.go（#135）：统一一次性与周期计划，支持编辑、
// 暂停/恢复、撤销、仅调整下一次、取消、立即模拟执行和失败重试。所有操作
// 只改本地模拟状态，不启动系统定时器，不读写真实文件或会话；模拟执行结果
// 写入共享 Demo 会话消息，可在对应会话中读到。右栏记忆模型见 page06_memory.go。

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(6, "定时与记忆 · 计划任务与长期记忆", p06Draw)
	registerPanel(6, p06Panel)
}

// p06State 是第 6 页的本地界面状态（弹层输入、展开与搜索），保存在
// App.Local("page06")。计划与执行状态来自 ScheduleStore。
type p06State struct {
	showAllRuns *ui.Signal[bool]
	showAllMem  *ui.Signal[bool]
	query       *ui.Signal[string]

	// focusPlanID 是命令面板等入口按稳定 ID 定位到的计划，用于高亮和滚动到可见处；
	// revealPlanSeq 让同一次定位只滚动一次，后续重绘不抢走用户滚动。
	focusPlanID     *ui.Signal[string]
	revealPlanSeq   *ui.Signal[uint64]
	revealPlanID    string
	revealedPlanSeq uint64

	newOpen    *ui.Signal[bool]
	newName    *ui.Signal[string]
	newCron    *ui.Signal[string]
	newType    *ui.Signal[int] // 0 周期，1 一次性
	newAt      *ui.Signal[string]
	newSession *ui.Signal[string]
	newOutcome *ui.Signal[int] // 0 成功，1 失败
	newErr     *ui.Signal[string]

	editOpen    *ui.Signal[bool]
	editID      *ui.Signal[string]
	editName    *ui.Signal[string]
	editCron    *ui.Signal[string]
	editType    *ui.Signal[int]
	editAt      *ui.Signal[string]
	editSession *ui.Signal[string]
	editOutcome *ui.Signal[int]
	editErr     *ui.Signal[string]

	adjustOpen *ui.Signal[bool]
	adjustID   *ui.Signal[string]
	adjustAt   *ui.Signal[string]
	adjustErr  *ui.Signal[string]
}

func newP06State() *p06State {
	return &p06State{
		showAllRuns:   ui.NewSignal(false),
		showAllMem:    ui.NewSignal(false),
		query:         ui.NewSignal(""),
		focusPlanID:   ui.NewSignal(""),
		revealPlanSeq: ui.NewSignal(uint64(0)),
		newOpen:       ui.NewSignal(false),
		newName:       ui.NewSignal(""),
		newCron:       ui.NewSignal(""),
		newType:       ui.NewSignal(0),
		newAt:         ui.NewSignal(""),
		newSession:    ui.NewSignal(SessionMioMain),
		newOutcome:    ui.NewSignal(0),
		newErr:        ui.NewSignal(""),
		editOpen:      ui.NewSignal(false),
		editID:        ui.NewSignal(""),
		editName:      ui.NewSignal(""),
		editCron:      ui.NewSignal(""),
		editType:      ui.NewSignal(0),
		editAt:        ui.NewSignal(""),
		editSession:   ui.NewSignal(SessionMioMain),
		editOutcome:   ui.NewSignal(0),
		editErr:       ui.NewSignal(""),
		adjustOpen:    ui.NewSignal(false),
		adjustID:      ui.NewSignal(""),
		adjustAt:      ui.NewSignal(""),
		adjustErr:     ui.NewSignal(""),
	}
}

func p06StateOf(a *App) *p06State {
	if st, ok := a.Local("page06", func() any { return newP06State() }).(*p06State); ok && st != nil {
		return st
	}
	return newP06State()
}

// p06FocusPlan 按稳定 ID 选中一条计划并请求滚动到可见处；计划不存在时返回 false。
func p06FocusPlan(a *App, planID string) bool {
	if a == nil || strings.TrimSpace(planID) == "" {
		return false
	}
	sched := scheduleStoreFor(a)
	if sched == nil || sched.findPlan(planID) == nil {
		return false
	}
	st := p06StateOf(a)
	if st.focusPlanID == nil {
		st.focusPlanID = ui.NewSignal("")
	}
	st.focusPlanID.Set(planID)
	if st.revealPlanSeq == nil {
		st.revealPlanSeq = ui.NewSignal(uint64(0))
	}
	st.revealPlanID = planID
	st.revealPlanSeq.Set(st.revealPlanSeq.Peek() + 1)
	return true
}

// p06PlanRevealPending reports whether this plan row should scroll into view once
// for the latest locate request.
func p06PlanRevealPending(st *p06State, planID string) bool {
	if st == nil || st.revealPlanSeq == nil || st.revealPlanID == "" || st.revealPlanID != planID {
		return false
	}
	seq := st.revealPlanSeq.Peek()
	if seq == 0 || seq == st.revealedPlanSeq {
		return false
	}
	st.revealedPlanSeq = seq
	return true
}

type p06SessionOption struct {
	ID    string
	Label string
	Owner string
}

func p06SessionOptions(a *App) []p06SessionOption {
	out := make([]p06SessionOption, 0, 5)
	if a != nil {
		d := a.Demo()
		seen := map[string]int{}
		for _, sess := range d.Sessions {
			if sess == nil {
				continue
			}
			label, owner := p06SessionLabel(d, sess)
			seen[label]++
			if seen[label] > 1 {
				label += " · " + sess.ID
			}
			out = append(out, p06SessionOption{ID: sess.ID, Label: label, Owner: owner})
		}
	}
	if len(out) == 0 {
		out = append(out, p06SessionOption{ID: SessionMioMain, Label: "Mio · 主对话", Owner: "mio"})
	}
	return out
}

// p06SessionLabel 按项目名和角色区分会话，避免多个项目 Bot 的同名会话混淆。
func p06SessionLabel(d *Demo, sess *Session) (string, string) {
	if sess.Kind == SessionKindMio {
		label := "Mio · 主对话"
		if t := strings.TrimSpace(sess.Title); t != "" && t != "Mio" {
			label += " · " + t
		}
		if sess.Archived {
			label += "（已归档）"
		}
		return label, "mio"
	}
	project := "项目 Bot"
	if d != nil {
		if c := d.Contact(sess.ContactID); c != nil {
			if strings.TrimSpace(c.Name) != "" {
				project = c.Name
			} else if c.ID != "" {
				project = c.ID
			}
		}
	}
	role := strings.TrimSpace(sess.RoleLabel)
	if role == "" {
		switch sess.Kind {
		case SessionKindBot:
			role = "主聊"
		case SessionKindListener:
			role = "项目监听"
		case SessionKindCoord:
			role = "统筹"
		case SessionKindDev:
			role = "开发"
		case SessionKindReview:
			role = "独立审查"
		default:
			role = "会话"
		}
	}
	detail := strings.TrimSpace(sess.Title)
	switch {
	case detail == role || detail == project:
		detail = ""
	case strings.HasPrefix(detail, role+" · "):
		detail = strings.TrimSpace(strings.TrimPrefix(detail, role+" · "))
	case strings.HasPrefix(detail, role+"·"):
		detail = strings.TrimSpace(strings.TrimPrefix(detail, role+"·"))
	}
	core := role
	if detail != "" {
		core += " · " + detail
	}
	label := project + " · " + core
	if sess.Archived {
		label += "（已归档）"
	}
	return label, "eng"
}

func p06SessionByID(opts []p06SessionOption, id string) (p06SessionOption, bool) {
	for _, o := range opts {
		if o.ID == id {
			return o, true
		}
	}
	return p06SessionOption{}, false
}

func p06SessionOptionLabel(opts []p06SessionOption, id string) string {
	if o, ok := p06SessionByID(opts, id); ok {
		return o.Label
	}
	return "选择回传会话"
}

// p06SessionSelect 画回传会话下拉：按项目与角色区分，支持多会话、长名称和键盘操作。
func p06SessionSelect(sig *ui.Signal[string], label string, opts []p06SessionOption, c Colors) {
	sel := ui.SelectBase(sig)
	sel.Trigger.Label(label).Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(kitRadiusField), s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.BorderColor(c.Ink.Alpha(0.28))),
		s.Pressed(s.Scale(0.99)),
	).Children(func() {
		ui.Text(func() string { return p06SessionOptionLabel(opts, sig.Get()) }).Style(
			s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1),
		)
		icon("chevron-down", 13, c.Ink)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.MaxWidth(344), s.Padding(4), s.Radius(10), s.Background(c.Elevated),
			s.Font(kitFontSans), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
		)
		for _, opt := range opts {
			opt := opt
			sel.Item(opt.ID).Label(opt.Label).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Width(s.Fill), s.MinHeight(28), s.Padding(0, 8), s.Radius(6),
				s.Cursor(s.CursorPointer), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Ink), kitButtonMotion,
				s.Focused(s.Background(c.Veil(0.08))),
			).Children(func() {
				ui.Box().Style(
					s.Width(12), s.Height(12), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Opacity(func() float64 {
						if sig.Get() == opt.ID {
							return 1
						}
						return 0
					}),
				).Children(func() { icon("check", 12, c.Ink) })
				ui.Text(opt.Label).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.MaxLines(1))
			})
		}
	})
}

func p06OpenNew(st *p06State, sched *ScheduleStore) {
	st.newName.Set("")
	st.newCron.Set("")
	st.newType.Set(0)
	st.newAt.Set(formatScheduleTimeInput(sched.Now.Add(time.Hour)))
	st.newSession.Set(SessionMioMain)
	st.newOutcome.Set(0)
	st.newErr.Set("")
	st.newOpen.Set(true)
}

func p06CreatePlan(a *App, st *p06State, sched *ScheduleStore) {
	name := strings.TrimSpace(st.newName.Peek())
	if name == "" {
		st.newErr.Set("计划名称不能为空")
		return
	}
	kind := scheduleKindRepeat
	cron := ""
	var at time.Time
	if st.newType.Peek() == 1 {
		kind = scheduleKindOnce
		t, err := parseScheduleTime(st.newAt.Peek())
		if err != nil {
			st.newErr.Set(err.Error())
			return
		}
		at = t
	} else {
		cron = strings.TrimSpace(st.newCron.Peek())
		if cron == "" {
			cron = "0 9 * * 1-5"
		}
	}
	opts := p06SessionOptions(a)
	sess, ok := p06SessionByID(opts, st.newSession.Peek())
	if !ok {
		st.newErr.Set("回传会话不存在")
		return
	}
	outcome := scheduleOutcomeOK
	if st.newOutcome.Peek() == 1 {
		outcome = scheduleOutcomeErr
	}
	if _, err := sched.CreatePlan(name, kind, cron, at, sess.ID, sess.Owner, outcome); err != nil {
		st.newErr.Set(err.Error())
		return
	}
	st.newErr.Set("")
	st.newOpen.Set(false)
}

func p06OpenEdit(a *App, st *p06State, sched *ScheduleStore, p *SchedulePlan) {
	if p == nil {
		return
	}
	st.editID.Set(p.ID)
	st.editName.Set(p.Title)
	if p.Kind == scheduleKindOnce {
		st.editType.Set(1)
	} else {
		st.editType.Set(0)
	}
	st.editCron.Set(p.Cron)
	at := p.NextAt
	if at.IsZero() {
		at = p.At
	}
	if at.IsZero() {
		at = sched.Now.Add(time.Hour)
	}
	st.editAt.Set(formatScheduleTimeInput(at))
	st.editSession.Set(p.SessionID)
	if p.Outcome == scheduleOutcomeErr {
		st.editOutcome.Set(1)
	} else {
		st.editOutcome.Set(0)
	}
	st.editErr.Set("")
	st.editOpen.Set(true)
}

func p06SaveEdit(a *App, st *p06State, sched *ScheduleStore) {
	id := st.editID.Peek()
	name := strings.TrimSpace(st.editName.Peek())
	if name == "" {
		st.editErr.Set("计划名称不能为空")
		return
	}
	kind := scheduleKindRepeat
	cron := ""
	var at time.Time
	if st.editType.Peek() == 1 {
		kind = scheduleKindOnce
		t, err := parseScheduleTime(st.editAt.Peek())
		if err != nil {
			st.editErr.Set(err.Error())
			return
		}
		at = t
	} else {
		cron = strings.TrimSpace(st.editCron.Peek())
		if cron == "" {
			st.editErr.Set("Cron 表达式不能为空")
			return
		}
	}
	opts := p06SessionOptions(a)
	sess, ok := p06SessionByID(opts, st.editSession.Peek())
	if !ok {
		st.editErr.Set("回传会话不存在")
		return
	}
	outcome := scheduleOutcomeOK
	if st.editOutcome.Peek() == 1 {
		outcome = scheduleOutcomeErr
	}
	if err := sched.UpdatePlan(id, name, kind, cron, at, sess.ID, sess.Owner, outcome); err != nil {
		st.editErr.Set(err.Error())
		return
	}
	st.editErr.Set("")
	st.editOpen.Set(false)
}

func p06CancelPlanFromEdit(st *p06State, sched *ScheduleStore) {
	if sched.CancelPlan(st.editID.Peek()) {
		st.editErr.Set("")
		st.editOpen.Set(false)
	}
}

func p06OpenAdjust(st *p06State, sched *ScheduleStore, planID string) {
	p := sched.findPlan(planID)
	if p == nil {
		return
	}
	at := p.NextAt
	if at.IsZero() {
		at = p.At
	}
	if at.IsZero() {
		at = sched.Now.Add(time.Hour)
	}
	st.adjustID.Set(p.ID)
	st.adjustAt.Set(formatScheduleTimeInput(at))
	st.adjustErr.Set("")
	st.editOpen.Set(false)
	st.adjustOpen.Set(true)
}

func p06SaveAdjust(st *p06State, sched *ScheduleStore) {
	t, err := parseScheduleTime(st.adjustAt.Peek())
	if err != nil {
		st.adjustErr.Set(err.Error())
		return
	}
	if err := sched.AdjustNext(st.adjustID.Peek(), t); err != nil {
		st.adjustErr.Set(err.Error())
		return
	}
	st.adjustErr.Set("")
	st.adjustOpen.Set(false)
}

func p06Avatar(owner string, size float32) {
	if owner == "mio" {
		avatar(true, size)
		return
	}
	avatar(false, size)
}

// p06Draw 画主卡片里第 6 页的内容（顶栏 52px 由 #62 画）。
func p06Draw(a *App) {
	st := p06StateOf(a)
	sched := scheduleStoreFor(a)
	c := palette(false)

	ui.Dynamic(func() {
		narrow := ui.Current().Size().Get().Width <= shellNarrowMax
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			s.Direction(s.Vertical), s.Background(c.Card),
			s.Font(kitFontSans), s.Overflow(s.Clip),
		).Children(func() {
			p06Head(a, st, sched, c, narrow)
			p06Scroll(a, st, sched, c, narrow)
			ui.Dynamic(func() {
				_ = sched.Version().Get()
				if sched.Undo != nil && sched.Undo.Text != "" {
					p06Dock(sched, c)
				}
			})
		})

		p06NewDialog(a, st, sched, c)
		p06EditDialog(a, st, sched, c)
		p06AdjustDialog(st, sched, c)
	})
}

func p06Head(a *App, st *p06State, sched *ScheduleStore, c Colors, narrow bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(22, 28, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Text("定时计划").Style(
				s.FontSize(kitFont(18)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.36),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			)
			ui.Text(func() string {
				_ = sched.Version().Get()
				return fmt.Sprintf("%d 项", len(sched.Plans))
			}).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			if !narrow {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					icon("clock", 13, c.Subtle)
					ui.Text(func() string {
						_ = sched.Version().Get()
						return "模拟 " + formatScheduleClock(sched.Now)
					}).Style(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
						s.FontFeatures("tnum"), s.NoWrap(true),
					)
				})
				adv := kitButtonWith(false, kitBtnSecondary, "推进到下次", func() {
					sched.AdvanceToNextDue()
				}, func() { ui.Text("推进到下次") })
				adv.Style(s.Height(30), s.Padding(0, 10))
			}
			btn := kitButtonWith(false, kitBtnPrimary, "新建计划", func() { p06OpenNew(st, sched) }, func() {
				icon("plus", 13, c.OnAccent())
				ui.Text("新建计划")
			})
			btn.Style(s.Height(30), s.Padding(0, 12), s.Gap(5))
		})
	})
}

func p06ClockRow(sched *ScheduleStore, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(10), s.Padding(0, 4, 10),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			icon("clock", 13, c.Subtle)
			ui.Text(func() string {
				_ = sched.Version().Get()
				return "模拟时钟 " + formatScheduleClock(sched.Now)
			}).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true),
			)
		})
		adv := kitButtonWith(false, kitBtnSecondary, "推进到下次", func() {
			sched.AdvanceToNextDue()
		}, func() { ui.Text("推进到下次") })
		adv.Style(s.Height(26), s.Padding(0, 9))
	})
}

func p06Scroll(a *App, st *p06State, sched *ScheduleStore, c Colors, narrow bool) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 28, 20),
	).Label("计划与执行记录").Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Direction(s.Vertical),
		).Children(func() {
			if narrow {
				p06ClockRow(sched, c)
			}
			ui.Dynamic(func() {
				_ = sched.Version().Get()
				if st.focusPlanID != nil {
					_ = st.focusPlanID.Get()
				}
				if st.revealPlanSeq != nil {
					_ = st.revealPlanSeq.Get()
				}
				for _, p := range sched.Plans {
					p06PlanRow(a, st, sched, p, c, narrow)
				}
			})
			p06History(st, sched, c)
		})
	})
}

func p06PlanInfo(sched *ScheduleStore, p *SchedulePlan, c Colors) ui.Element {
	metaColor := c.Subtle
	if p.LastStatus == scheduleStatusErr && !p.Cancelled {
		metaColor = kitToneText(false, kitToneErr)
	}
	return ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4), s.Direction(s.Vertical)).Children(func() {
		ui.Text(p.Title).Style(
			s.FontSize(kitFont(14)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
			p06Avatar(p.Owner, 16)
			ui.Text(p.scheduleText()).Style(
				kitMonoStyle(false), s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
			)
			ui.Text("·").Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			)
			ui.Text(func() string { return sched.metaText(p) }).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(metaColor),
				s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
			)
		})
		ui.Text(func() string { return sched.nextLabel(p) }).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
			s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
		)
	})
}

func p06DrawPlanActions(a *App, st *p06State, sched *ScheduleStore, p *SchedulePlan, c Colors) {
	edit := kitButtonWith(false, kitBtnGhost, "编辑："+p.Title, func() {
		p06OpenEdit(a, st, sched, p)
	}, func() { ui.Text("编辑") })
	edit.Style(s.Height(26), s.Padding(0, 6))
	run := kitButtonWith(false, kitBtnGhost, "立即模拟执行："+p.Title, func() {
		sched.RunNow(p.ID)
	}, func() { ui.Text("立即执行") })
	run.Style(s.Height(26), s.Padding(0, 6))
	if p.Cancelled || p.Completed {
		run.Disabled(true)
	}
}

func p06PlanRow(a *App, st *p06State, sched *ScheduleStore, p *SchedulePlan, c Colors, narrow bool) {
	if p == nil {
		return
	}
	focused := st != nil && st.focusPlanID != nil && st.focusPlanID.Peek() == p.ID
	focusedStyle := func(attrs ...s.Attr) []s.Attr {
		if focused {
			attrs = append(attrs, s.Background(c.Active()))
		}
		return attrs
	}
	if narrow {
		row := ui.Column().Style(focusedStyle(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6),
			s.Padding(15, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		)...).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Text(p.Title).Style(
					s.FontSize(kitFont(14)), s.FontWeight(s.Medium), s.LineHeight(1.5),
					s.TextColor(c.Ink), s.MinWidth(0), s.Grow(1),
				)
				p06PlanSwitch(sched, p)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
				p06Avatar(p.Owner, 16)
				ui.Text(p.scheduleText()).Style(
					kitMonoStyle(false), s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
				)
				ui.Text("·").Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle))
				ui.Text(func() string { return sched.metaText(p) }).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1), s.MinWidth(0), s.Grow(1),
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Text(func() string { return sched.nextLabel(p) }).Style(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
					s.FontFeatures("tnum"), s.MinWidth(0), s.Grow(1),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					p06DrawPlanActions(a, st, sched, p, c)
				})
			})
		})
		if p06PlanRevealPending(st, p.ID) {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
		return
	}
	row := ui.Row().Style(focusedStyle(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16),
		s.Padding(15, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)...).Children(func() {
		p06PlanInfo(sched, p, c)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			p06DrawPlanActions(a, st, sched, p, c)
			p06PlanSwitch(sched, p)
		})
	})
	if p06PlanRevealPending(st, p.ID) {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
}

func p06PlanSwitch(sched *ScheduleStore, p *SchedulePlan) {
	sw := kitSwitch(false, sched.ActiveSignal(p))
	sw.Label(p.Title)
	sw.OnChange(func() { sched.TogglePaused(p.ID) })
	if !p.isOpen() {
		sw.Disabled(true)
	}
	return
}

// p06Run 是一条合成示例执行历史（定稿默认 16 条，默认显示前 4 条）。
type p06Run struct {
	Tone kitTone
	Name string
	Note string
	Time string
}

const p06RunsInitial = 4

var p06Runs = []p06Run{
	{kitToneOK, "每日构建与依赖检查", "通过 · 42s", "今天 09:00"},
	{kitToneOK, "会话归档与记忆整理", "归档 4 条", "昨天 23:00"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 39s", "昨天 09:00"},
	{kitToneWarn, "会话归档与记忆整理", "跳过 1 条锁文件", "2 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 41s", "3 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 3 条", "3 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 44s", "4 天前"},
	{kitToneWarn, "周报摘要与待验收汇总", "跳过：无待验收项", "4 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 40s", "5 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 5 条", "5 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 43s", "6 天前"},
	{kitToneWarn, "会话归档与记忆整理", "跳过 1 条锁文件", "6 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 38s", "7 天前"},
	{kitToneOK, "周报摘要与待验收汇总", "已生成周报", "7 天前"},
	{kitToneOK, "每日构建与依赖检查", "通过 · 45s", "8 天前"},
	{kitToneOK, "会话归档与记忆整理", "归档 2 条", "8 天前"},
}

// p06RunView 是执行历史里的一行（新模拟记录或合成示例）。
type p06RunView struct {
	Tone     kitTone
	Name     string
	Note     string
	Time     string
	RetryID  string
	RetryKey string
	RunID    string
}

func p06History(st *p06State, sched *ScheduleStore, c Colors) {
	ui.Dynamic(func() {
		_ = sched.Version().Get()
		views := make([]p06RunView, 0, len(sched.Runs)+len(p06Runs))
		for i := len(sched.Runs) - 1; i >= 0; i-- {
			r := sched.Runs[i]
			if r == nil {
				continue
			}
			tone := kitToneOK
			if r.Status == scheduleStatusErr {
				tone = kitToneErr
			}
			timeLabel := formatScheduleLabel(r.At, sched.Now)
			v := p06RunView{Tone: tone, Name: r.PlanTitle, Note: r.Note, Time: timeLabel}
			if r.Status == scheduleStatusErr && !r.Retried {
				v.RetryID = r.ID
				v.RetryKey = fmt.Sprintf("重试：%s（%s）", r.PlanTitle, timeLabel)
			}
			views = append(views, v)
		}
		for _, r := range p06Runs {
			views = append(views, p06RunView{Tone: r.Tone, Name: r.Name, Note: r.Note, Time: r.Time})
		}
		ui.Column().Style(s.Width(s.Fill), s.PaddingTop(26), s.Direction(s.Vertical)).Children(func() {
			ui.Text("最近执行").Style(
				s.Width(s.Fill), s.Padding(0, 4, 8),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5),
				s.TextColor(c.Subtle),
			)
			show := p06RunsInitial
			if show > len(views) {
				show = len(views)
			}
			for _, v := range views[:show] {
				p06RunRow(v, sched, c)
			}
			ui.Show(st.showAllRuns, func() {
				if show < len(views) {
					for _, v := range views[show:] {
						p06RunRow(v, sched, c)
					}
				}
			})
			if len(views) > p06RunsInitial {
				p06FoldButton(false,
					func() bool { return st.showAllRuns.Get() },
					func() string {
						if st.showAllRuns.Get() {
							return "收起"
						}
						return fmt.Sprintf("再显示 %d 条", len(views)-p06RunsInitial)
					},
					func() { st.showAllRuns.Set(!st.showAllRuns.Peek()) },
					s.Margin(10, 4, 0), s.AlignSelf(s.Start),
				)
			}
		})
	})
}

func p06RunRow(run p06RunView, sched *ScheduleStore, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(11, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Box().Style(s.Width(12), s.NoShrink(true)).Children(func() {
			kitDot(false, run.Tone)
		})
		ui.Text(run.Name).Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true), s.MaxLines(1),
		)
		noteColor := c.Subtle
		if run.Tone == kitToneErr {
			noteColor = kitToneText(false, kitToneErr)
		}
		ui.Text(run.Note).Style(
			s.Width(128), s.NoShrink(true), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(noteColor), s.TextAlign(s.End), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
		ui.Text(run.Time).Style(
			s.Width(72), s.NoShrink(true), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), s.TextAlign(s.End), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
		if run.RetryID != "" {
			btn := kitButtonWith(false, kitBtnGhost, run.RetryKey, func() {
				if sched != nil {
					sched.RetryRun(run.RetryID)
				}
			}, func() { ui.Text("重试") })
			btn.Style(
				s.Height(24), s.Padding(0, 6), s.TextColor(kitToneText(false, kitToneErr)),
				s.Hover(s.Background(c.Veil(0.08)), s.TextColor(kitToneText(false, kitToneErr))),
			)
		}
	})
}

// p06FoldButton 画「再显示 N 条 / 收起」：12px 图标加 12px 中等字重文字。
func p06FoldButton(light bool, open func() bool, label func() string, onClick func(), extra ...s.Attr) ui.Element {
	c := palette(light)
	attrs := []s.Attr{
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(4, 0),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.TextColor(c.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.TextColor(c.Ink)),
	}
	attrs = append(attrs, extra...)
	el := ui.Button("").Style(attrs...).Label(label).OnClick(onClick)
	el.Children(func() {
		ui.Box().Style(
			s.Width(12), s.Height(12), s.NoShrink(true),
			s.Rotate(func() float64 {
				if open() {
					return 180
				}
				return 0
			}),
		).Children(func() {
			icon("chevron-down", 12, c.Muted)
		})
		ui.Text(label)
	})
	return el
}

// p06Dock 是底部居中的撤销提示条（.composer-dock + .undo-toast）。
func p06Dock(sched *ScheduleStore, c Colors) {
	u := sched.Undo
	if u == nil {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(10, 28, 16),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.Height(36),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
			s.Padding(0, 12), s.Radius(8),
			s.Background(c.Elevated), s.BorderWidth(1), s.BorderColor(c.Strong),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				icon("clock", 14, c.Ink)
				ui.Text(u.Text).Style(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Ink))
			})
			undo := ui.Button("").Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
				s.Height(24), s.Padding(0, 9), s.Radius(5), s.NoShrink(true),
				s.Background(c.Veil(0.08)), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(c.Veil(0.14))),
			).Label("撤回").OnClick(func() { sched.UndoLast() })
			undo.Children(func() {
				icon("undo-2", 12, c.Ink)
				ui.Text("撤回")
			})
		})
	})
}

func p06FormLabel(text string, c Colors) ui.Element {
	return ui.Text(text).Style(
		s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Muted),
	)
}

func p06ErrorText(sig *ui.Signal[string], c Colors) {
	ui.Show(func() bool { return strings.TrimSpace(sig.Get()) != "" }, func() {
		ui.Text(func() string { return sig.Get() }).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(kitToneText(false, kitToneErr)),
		)
	})
}

const (
	p06DialogWidth       = float32(380)
	p06DialogMargin      = float32(24)
	p06NewDialogFixed    = float32(186)
	p06EditDialogFixed   = float32(182)
	p06AdjustDialogFixed = float32(158)
)

func p06DialogBodyMax(fixed float32) float32 {
	h := ui.Current().Size().Get().Height
	if h <= 0 {
		return 600 - fixed
	}
	max := h - p06DialogMargin - fixed
	if max < 120 {
		max = 120
	}
	return max
}

func p06DialogScroll(fixed float32, label string, children func()) {
	ui.ScrollView().Style(
		s.Width(s.Fill), s.MinHeight(0),
		s.MaxHeight(func() float32 { return p06DialogBodyMax(fixed) }),
	).Label(label).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10),
		).Children(children)
	})
}

func p06DialogTitle(title, desc string, c Colors) {
	ui.Text(title).Style(
		s.FontSize(kitFont(15)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(c.Ink),
	)
	ui.Text(desc).Style(
		s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
	)
}

// p06NewDialog 是「新建计划」的本地模拟弹层：表单可滚动，底栏固定。
func p06NewDialog(a *App, st *p06State, sched *ScheduleStore, c Colors) {
	opts := p06SessionOptions(a)
	ui.Dialog(st.newOpen, func(panel ui.Element) {
		panel.Label("新建计划").Style(
			s.Width(s.Fill), s.MaxWidth(p06DialogWidth), s.Direction(s.Vertical),
			s.Padding(18), s.Gap(10), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
			s.MaxHeight(func() float32 {
				h := ui.Current().Size().Get().Height
				if h <= 0 {
					return 640
				}
				max := h - p06DialogMargin
				if max < 320 {
					max = 320
				}
				return max
			}),
		)
		p06DialogTitle("新建计划", "仅保存本地模拟状态，不启动系统定时器；执行只写回本地演示会话。", c)
		p06DialogScroll(p06NewDialogFixed, "计划表单", func() {
			p06FormLabel("计划名称（必填）", c)
			name := kitInput(false, st.newName, "例如：每日依赖巡检")
			name.Style(s.Width(s.Fill))
			name.Label("计划名称")

			p06FormLabel("计划类型", c)
			ui.Dynamic(func() {
				kitSegmented(false, []string{"周期", "一次性"}, st.newType)
				if st.newType.Get() == 1 {
					p06FormLabel("执行时间（YYYY-MM-DD HH:MM）", c)
					at := kitInput(false, st.newAt, "YYYY-MM-DD HH:MM")
					at.Style(s.Width(s.Fill))
					at.Label("执行时间")
				} else {
					p06FormLabel("执行周期（Cron）", c)
					cron := kitInput(false, st.newCron, "例如：0 9 * * 1-5")
					cron.Style(s.Width(s.Fill))
					cron.Label("Cron 表达式")
				}
			})

			p06FormLabel("回传会话", c)
			p06SessionSelect(st.newSession, "回传会话", opts, c)

			p06FormLabel("模拟结果", c)
			kitSegmented(false, []string{"成功", "失败"}, st.newOutcome)
		})
		p06ErrorText(st.newErr, c)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() {
				st.newErr.Set("")
				st.newOpen.Set(false)
			})
			create := kitButton(false, kitBtnPrimary, "创建计划", func() { p06CreatePlan(a, st, sched) })
			create.Disabled(func() bool { return strings.TrimSpace(st.newName.Get()) == "" })
		})
	})
}

// p06EditDialog 是「编辑计划」弹层：表单可滚动并限制高度，底栏固定。
func p06EditDialog(a *App, st *p06State, sched *ScheduleStore, c Colors) {
	opts := p06SessionOptions(a)
	ui.Dialog(st.editOpen, func(panel ui.Element) {
		panel.Label("编辑计划").Style(
			s.Width(s.Fill), s.MaxWidth(p06DialogWidth), s.Direction(s.Vertical),
			s.Padding(18), s.Gap(10), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
			s.MaxHeight(func() float32 {
				h := ui.Current().Size().Get().Height
				if h <= 0 {
					return 640
				}
				max := h - p06DialogMargin
				if max < 320 {
					max = 320
				}
				return max
			}),
		)
		p06DialogTitle("编辑计划", "保存只修改本地模拟计划；周期计划按模拟时钟重新计算下次执行。", c)
		p06DialogScroll(p06EditDialogFixed, "计划表单", func() {
			p06FormLabel("计划名称（必填）", c)
			name := kitInput(false, st.editName, "计划名称")
			name.Style(s.Width(s.Fill))
			name.Label("编辑计划名称")

			p06FormLabel("计划类型", c)
			ui.Dynamic(func() {
				kitSegmented(false, []string{"周期", "一次性"}, st.editType)
				if st.editType.Get() == 1 {
					p06FormLabel("执行时间（YYYY-MM-DD HH:MM）", c)
					at := kitInput(false, st.editAt, "YYYY-MM-DD HH:MM")
					at.Style(s.Width(s.Fill))
					at.Label("编辑执行时间")
				} else {
					p06FormLabel("执行周期（Cron）", c)
					cron := kitInput(false, st.editCron, "例如：0 9 * * 1-5")
					cron.Style(s.Width(s.Fill))
					cron.Label("编辑 Cron 表达式")
				}
			})

			p06FormLabel("回传会话", c)
			p06SessionSelect(st.editSession, "回传会话", opts, c)

			p06FormLabel("模拟结果", c)
			kitSegmented(false, []string{"成功", "失败"}, st.editOutcome)
		})
		p06ErrorText(st.editErr, c)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(8), s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Dynamic(func() {
					if p := sched.findPlan(st.editID.Get()); p != nil && p.isOpen() {
						adjust := kitButton(false, kitBtnSecondary, "仅调整下一次", func() {
							p06OpenAdjust(st, sched, st.editID.Peek())
						})
						adjust.Style(s.Height(28), s.Padding(0, 8))
					}
				})
				ui.Dynamic(func() {
					if p := sched.findPlan(st.editID.Get()); p != nil && p.isOpen() {
						cancel := kitButton(false, kitBtnDanger, "取消计划", func() {
							p06CancelPlanFromEdit(st, sched)
						})
						cancel.Style(s.Height(28), s.Padding(0, 8), s.TextColor(kitToneText(false, kitToneErr)))
					}
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kitButton(false, kitBtnSecondary, "取消", func() {
					st.editErr.Set("")
					st.editOpen.Set(false)
				}).Style(s.Height(28))
				save := kitButton(false, kitBtnPrimary, "保存修改", func() { p06SaveEdit(a, st, sched) })
				save.Style(s.Height(28))
				save.Disabled(func() bool { return strings.TrimSpace(st.editName.Get()) == "" })
			})
		})
	})
}

// p06AdjustDialog 只调整下一次执行时间，不修改周期规则。
func p06AdjustDialog(st *p06State, sched *ScheduleStore, c Colors) {
	ui.Dialog(st.adjustOpen, func(panel ui.Element) {
		panel.Label("仅调整下一次").Style(
			s.Width(s.Fill), s.MaxWidth(p06DialogWidth), s.Direction(s.Vertical),
			s.Padding(18), s.Gap(10), s.Radius(16),
			s.Background(c.Card), s.BorderWidth(1), s.BorderColor(c.Strong),
			s.Font(kitFontSans),
			s.MaxHeight(func() float32 {
				h := ui.Current().Size().Get().Height
				if h <= 0 {
					return 640
				}
				max := h - p06DialogMargin
				if max < 320 {
					max = 320
				}
				return max
			}),
		)
		p06DialogTitle("仅调整下一次", "只改下一次执行时间，周期规则保持不变。", c)
		p06DialogScroll(p06AdjustDialogFixed, "计划表单", func() {
			p06FormLabel("时间格式：YYYY-MM-DD HH:MM", c)
			in := kitInput(false, st.adjustAt, "YYYY-MM-DD HH:MM")
			in.Style(s.Width(s.Fill))
			in.Label("下次执行时间")
		})
		p06ErrorText(st.adjustErr, c)
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			kitButton(false, kitBtnSecondary, "取消", func() {
				st.adjustErr.Set("")
				st.adjustOpen.Set(false)
			})
			kitButton(false, kitBtnPrimary, "保存下次", func() { p06SaveAdjust(st, sched) })
		})
	})
}

// p06Panel 画右栏「长期记忆」：自绘 52px 标题行、搜索框和可展开的记忆列表。
func p06Panel(a *App) {
	st := p06StateOf(a)
	store := memoryStoreFor(a)
	c := palette(false)

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(c.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				icon("brain", 14, c.Ink)
				ui.Text("长期记忆").Style(
					s.FontSize(kitFont(13)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(c.Ink),
				)
			})
			ui.Text(func() string { return p06MemCount(store, st) }).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"),
			)
		})

		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 16),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(kitInputHeight), s.Align(s.Center), s.Gap(8),
				s.Padding(0, 10), s.Radius(kitRadiusField), s.Background(c.Veil(0.035)),
			).Children(func() {
				icon("search", 14, c.Subtle)
				in := ui.TextInput(st.query).Placeholder("搜索记忆…")
				in.Style(
					s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0),
					s.Background(s.Transparent), s.BorderWidth(0),
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
					s.PlaceholderColor(c.Subtle), s.CaretColor(c.Ink),
					s.SelectionColor(c.Ink.Alpha(0.2)),
				)
				in.Label("搜索记忆")
			})
		})

		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(6, 16, 14),
		).Label("记忆列表").Children(func() {
			ui.Dynamic(func() {
				_ = store.Version().Get()
				q := strings.TrimSpace(st.query.Get())
				if q != "" {
					matches := store.Search(q)
					if len(matches) == 0 {
						ui.Text("没有匹配的记忆").Style(
							s.Padding(13, 0), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
							s.TextColor(c.Subtle),
						)
						return
					}
					for _, m := range matches {
						p06MemItem(m, c)
					}
					return
				}
				items := store.All()
				showAll := st.showAllMem.Get()
				shown := items
				if !showAll && len(shown) > 4 {
					shown = shown[:4]
				}
				for _, m := range shown {
					p06MemItem(m, c)
				}
				if len(items) > 4 {
					p06FoldButton(false,
						func() bool { return st.showAllMem.Get() },
						func() string {
							if st.showAllMem.Get() {
								return "收起"
							}
							return fmt.Sprintf("再显示 %d 条", len(items)-4)
						},
						func() { st.showAllMem.Set(!st.showAllMem.Peek()) },
						s.MarginTop(10), s.AlignSelf(s.Start),
					)
				}
			})
		})
	})
}

func p06MemCount(store *MemoryStore, st *p06State) string {
	_ = store.Version().Get()
	total := store.Count()
	q := strings.TrimSpace(st.query.Get())
	if q == "" {
		return fmt.Sprintf("%d 条", total)
	}
	return fmt.Sprintf("%d / %d 条", len(store.Search(q)), total)
}

func p06MemItem(m *Memory, c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
		s.Padding(13, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(m.Title).Style(
			s.FontSize(kitFont(13)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text(m.Summary).Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
		)
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.MarginTop(2),
		).Children(func() {
			ui.Text(m.ShortCategory()+" · "+m.Recency).Style(
				s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
			)
		})
	})
}

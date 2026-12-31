package main

// #76 · 第 10 页「工作区文件与 Diff」。
//
// 定稿：design/mio-ui v12 的 10-workspace-files-diff/10-Workspace-Files-Diff.html
// （1440×900 深色）与本机参考实图 10.webp。01 浅色、其余深色，本页固定深色。
//
// #61 提供 52px 工作台栏、可折叠侧栏、主卡片与 328px 右栏卡片；#62 画主区 52px
// 会话标签和右栏 52px 工具页签（看板/历史/浏览器/终端/文件，文件为当前页）；
// #63 提供底部本地输入器与本地新消息/模拟回复。本页只画：
//
//   - 主卡片主体：36px 上下文条（工作树、已修改文件数、开发中、关联任务 #12）、
//     680px 居中会话列（开发 · 侧栏重构 的定稿消息 + chatTurns）和 composer；
//   - 右栏主体：工作树条（分支名 + 变更/全部文件分段）、文件列表、Diff 视图
//     （路径与编码、带行类型着色的差异、展开/收起完整文件）和底部状态条。
//
// 全部数据来自 #60 的本地演示模型：开发会话 dev 的种子消息、草稿、模型、推理
// 强度与右侧文件数；关联任务 #12（wt/sidebar-cleanup、三个改动文件）。文件差异
// 行与「全部文件」列表是 page10_files.go 里的本地合成样本，不读取磁盘、不调用
// 任何真实 Git 或网络；点击关联任务走 App.GoTo(11)，切至内置浏览器只切换当前
// 会话的右栏工具（#127）。

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p10Page      = 10
	p10Title     = "工作区文件与 Diff"
	p10SessionID = SessionDev

	// 定稿几何（10-Workspace-Files-Diff.html 的 CSS）。
	p10ChatMaxWidth  = 680
	p10ChatPadTop    = 20
	p10ChatPadH      = 28
	p10ChatPadBot    = 12
	p10ChatGap       = 18
	p10BodyIndent    = 32 // .msg-body padding-left
	p10AvatarSize    = 24 // .msg-head avatar
	p10UserBubbleMax = 530
	p10TextLineH     = 1.55 // .msg-user line-height
	p10ProseLineH    = 1.65 // .prose line-height
	p10ContextH      = 36   // .ctx-strip height
	p10ContextPadH   = 24
)

// 定稿深色正文色（.prose color:#E4E4E7）。
var p10ProseInk = s.Hex("#E4E4E7")

// p10Wash 是行、图标按钮与折叠条的 140ms 颜色过渡。
var p10Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// p10RetryReply 是「重试」追加的本地模拟回复正文：明确只是前端演示，不连接模型。
const p10RetryReply = "本地模拟重试：仅追加演示回复，未连接真实模型，也不会改动真实会话或文件。"

// p10State 是一个项目的文件面板交互状态（#141 按项目隔离），挂在
// projectToolsStore 上并随 #130 工作台扩展保存。每个项目分别保留选中的
// 范围、文件和展开状态。
type p10State struct {
	scope    *ui.Signal[int]
	selected *ui.Signal[string]
	expanded *ui.Signal[string]
	extra    []string
	onChange func()
}

func newP10State(defaultSelected string, onChange func()) *p10State {
	return &p10State{
		scope:    ui.NewSignal(0),
		selected: ui.NewSignal(defaultSelected),
		expanded: ui.NewSignal(""),
		onChange: onChange,
	}
}

func p10StateFromSnapshot(snap *p10FilesSnapshot, defaultSelected string, onChange func()) *p10State {
	if snap == nil {
		return newP10State(defaultSelected, onChange)
	}
	selected := strings.TrimSpace(snap.Selected)
	if selected == "" {
		selected = defaultSelected
	}
	st := &p10State{
		scope:    ui.NewSignal(snap.Scope),
		selected: ui.NewSignal(selected),
		expanded: ui.NewSignal(strings.TrimSpace(snap.Expanded)),
		extra:    append([]string(nil), snap.ExtraPaths...),
		onChange: onChange,
	}
	if st.scope.Peek() != 0 && st.scope.Peek() != 1 {
		st.scope.Set(0)
	}
	return st
}

// p10StateFor 返回当前会话所属项目的文件面板现场（#141）。
func p10StateFor(a *App) *p10State {
	if a == nil {
		return newP10State(p10DefaultFile, nil)
	}
	return projectToolsStoreFor(a).filesFor(projectToolsProjectID(a))
}

func (st *p10State) touchStore() {
	if st != nil && st.onChange != nil {
		st.onChange()
	}
}

func (st *p10State) setScope(v int) bool {
	if st == nil || (v != 0 && v != 1) || st.scope.Peek() == v {
		return false
	}
	st.scope.Set(v)
	st.touchStore()
	return true
}

func (st *p10State) selectedPath() string {
	if st == nil || st.selected == nil {
		return ""
	}
	return st.selected.Peek()
}

func (st *p10State) addExtraPath(path string) bool {
	path = strings.TrimSpace(path)
	if st == nil || path == "" {
		return false
	}
	for _, p := range st.extra {
		if p == path {
			return false
		}
	}
	if len(st.extra) >= 64 {
		return false
	}
	st.extra = append(st.extra, path)
	st.touchStore()
	return true
}

func (st *p10State) selectAndCollapse(path string) bool {
	if st == nil {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	changed := false
	if st.selected == nil || st.selected.Peek() != path {
		if st.selected == nil {
			st.selected = ui.NewSignal(path)
		} else {
			st.selected.Set(path)
		}
		changed = true
	}
	if st.expanded != nil && st.expanded.Peek() != "" {
		st.expanded.Set("")
		changed = true
	}
	if changed {
		st.touchStore()
	}
	return true
}

func (st *p10State) snapshot() *p10FilesSnapshot {
	if st == nil {
		return nil
	}
	return &p10FilesSnapshot{
		Scope:      st.scope.Peek(),
		Selected:   st.selected.Peek(),
		Expanded:   st.expanded.Peek(),
		ExtraPaths: append([]string(nil), st.extra...),
	}
}

func (st *p10State) resetTo(defaultSelected string) {
	if st == nil {
		return
	}
	st.extra = nil
	if st.scope == nil {
		st.scope = ui.NewSignal(0)
	} else {
		st.scope.Set(0)
	}
	if st.selected == nil {
		st.selected = ui.NewSignal(defaultSelected)
	} else {
		st.selected.Set(defaultSelected)
	}
	if st.expanded == nil {
		st.expanded = ui.NewSignal("")
	} else {
		st.expanded.Set("")
	}
}

func (st *p10State) queryState() ProjectFilesState {
	if st == nil {
		return ProjectFilesState{}
	}
	return ProjectFilesState{
		Scope:      st.scope.Peek(),
		Selected:   st.selected.Peek(),
		Expanded:   st.expanded.Peek(),
		ExtraPaths: append([]string(nil), st.extra...),
	}
}

func init() {
	registerPage(p10Page, p10Title, p10Draw)
	registerPanel(p10Page, p10PanelDraw)
}

// ---------------------------------------------------------------------------
// 主卡片：上下文条、开发会话与输入器

// p10Draw 画第 10 页主卡片顶栏以下的内容：36px 上下文条、可滚动会话列和
// #63 的底部输入器。定稿种子消息由本页负责，本地新消息与模拟回复由 chatTurns
// 画在会话末尾。
func p10Draw(a *App) {
	ui.DynamicOn(func() string {
		_ = a.DemoVersion().Get()
		return workspaceCurrentSessionID(a)
	}, func(sessionID string) {
		if sess := dynamicSessionOf(a); sess != nil && sessionID != p10SessionID {
			drawDynamicSession(a, sess)
			return
		}
		c := palette(false)
		sess := a.Demo().Session(p10SessionID)
		placeholder := "发消息，@ 或 /"
		if sess != nil && sess.Placeholder != "" {
			placeholder = sess.Placeholder
		}
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
			s.Background(c.Card), s.Font(kitFontSans),
		).Children(func() {
			p10ContextStrip(a, c)
			p10Chat(a, c, sess)
			composer(a, placeholder)
		})
	})
}

// p10ContextStrip 订阅演示状态里的关联任务与工作树字段：任务文件数、工作树名
// 或会话任务链接变化时只重画这条 36px 上下文条。
func p10ContextStrip(a *App, c Colors) {
	key := func() string {
		a.DemoVersion().Get()
		d := a.Demo()
		projectID := projectToolsProjectID(a)
		sess := d.Session(p10SessionID)
		selected := p10StateFor(a).selectedPath()
		task := p10TaskForProject(a, projectID, selected)
		var b strings.Builder
		if sess != nil {
			fmt.Fprintf(&b, "%s|%s|", sess.TaskID, sess.TaskLink)
		}
		fmt.Fprintf(&b, "p=%s|w=%s|", projectID, p10WorktreeForProject(a, projectID, task))
		for _, f := range p10ChangedFilesFor(a, projectID) {
			fmt.Fprintf(&b, "%s:%d:%d;", f.Path, f.Add, f.Del)
		}
		return b.String()
	}
	ui.DynamicOn(key, func(string) {
		p10ContextStripBody(a, c)
	})
}

// p10ContextStripBody 画上下文条（.ctx-strip）：左侧工作树、文件数、旋转环与
// 「开发中」微光；右侧是打开关联任务 #12 的链接。桌面宽度下为 36px 单行；
// 窄窗（<= 768px）下改成两行，第二行右对齐保留任务链接，避免文字互相重叠。
func p10ContextStripBody(a *App, c Colors) {
	d := a.Demo()
	projectID := projectToolsProjectID(a)
	sess := d.Session(p10SessionID)
	if projectID != ContactBotID {
		if cur := d.Session(projectToolsActiveSessionID(a)); cur != nil && projectToolsKeyForSession(d, cur.ID) == projectID {
			sess = cur
		} else if s := d.PrimarySession(projectID); s != nil {
			sess = s
		}
	}
	task := p10TaskForProject(a, projectID, p10StateFor(a).selectedPath())
	worktree := p10WorktreeForProject(a, projectID, task)
	count := len(p10ChangedFilesFor(a, projectID))
	link := p10TaskLink(sess, task)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= shellNarrowMax }

	ui.Show(narrow, func() {
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(6),
			s.PaddingTop(8), s.PaddingBottom(8),
			s.PaddingLeft(p10ContextPadH), s.PaddingRight(p10ContextPadH),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			p10ContextStripLeft(c, worktree, count)
			if link != "" {
				ui.Row().Style(
					s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End),
				).Children(func() {
					p10TaskLinkButton(a, c, link)
				})
			}
		})
	}, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Height(p10ContextH), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
			s.PaddingLeft(p10ContextPadH), s.PaddingRight(p10ContextPadH),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		).Children(func() {
			p10ContextStripLeft(c, worktree, count)
			if link != "" {
				p10TaskLinkButton(a, c, link)
			}
		})
	})
}

// p10ContextStripLeft 画上下文条左侧：工作树图标与分支名、圆点、已修改文件数、
// 旋转环与「开发中」微光。
func p10ContextStripLeft(c Colors, worktree string, count int) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
	).Children(func() {
		icon("git-branch", 13, c.Muted)
		ui.Text(worktree).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.TextColor(c.Ink), s.NoWrap(true), s.MaxLines(1),
		)
		ui.Text("·").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle), s.NoWrap(true),
		)
		ui.Text(fmt.Sprintf("%d 个文件已修改", count)).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			s.FontFeatures("tnum"), s.NoWrap(true),
		)
		kitSpinRing().Style(s.MarginLeft(4))
		p10Shimmer("开发中", c)
	})
}

// p10Shimmer 是「开发中」的 2.4s 扫光（定稿 .live-shimmer）：在二级与一级
// 文字色之间往复；减少动态时 ui.Loop 停在初始值。
func p10Shimmer(text string, c Colors) ui.Element {
	wave := ui.Loop(2400*time.Millisecond, ui.Linear)
	return ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(func() s.Color {
			k := 1 - math.Abs(2*float64(wave.Get())-1)
			return c.Muted.Mix(c.Ink, float32(k))
		}),
		s.NoWrap(true),
	)
}

// p10TaskLinkButton 是上下文条右侧的关联任务链接「#12 侧栏与看板去杂乱 ↗」，
// 点击打开任务并进入第 11 页。
func p10TaskLinkButton(a *App, c Colors, link string) {
	btn := ui.ButtonBase().Label(link).Tooltip("打开关联任务").OnClick(func() { p10OpenTask(a) })
	btn.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
		s.Padding(0), s.Background(s.Transparent),
		s.BorderWidth(0), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer), p10Wash,
	).Children(func() {
		ui.Text(link).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			s.FontFeatures("tnum"), s.NoWrap(true), s.MaxLines(1),
		)
		icon("arrow-up-right", 13, c.Muted)
	})
}

// p10OpenTask 打开开发会话关联的任务（#12）并切到第 11 页任务详情。
func p10OpenTask(a *App) {
	d := a.Demo()
	if d == nil {
		a.GoTo(11)
		return
	}
	projectID := projectToolsProjectID(a)
	task := p10TaskForProject(a, projectID, p10StateFor(a).selectedPath())
	if task == nil && projectID == ContactBotID {
		task = d.Task(p10DefaultTaskID)
	}
	if task != nil {
		d.OpenTask(task.ID)
	}
	a.GoTo(11)
}

// p10OpenBrowser 把当前会话的右栏切换到内置浏览器工具（#127）：不切换主页
// 面、会话、消息、滚动或草稿，也不加载任何网页。
func p10OpenBrowser(a *App) {
	projectToolsSelectTool(a, PaneBrowser)
}

// p10Chat 画可滚动的会话区（.chat-scroll）：左右 28、上 20、下 12，内容列最大
// 宽 680 居中，块间距 18。
func p10Chat(a *App, c Colors, sess *Session) {
	title := "开发 · 侧栏重构"
	if sess != nil && sess.Title != "" {
		title = sess.Title
	}
	sessionID := SessionDev
	if sess != nil && sess.ID != "" {
		sessionID = sess.ID
	}
	sessionChatScroll(a, sessionID, ui.ScrollView().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(p10ChatPadTop), s.PaddingLeft(p10ChatPadH),
		s.PaddingRight(p10ChatPadH), s.PaddingBottom(p10ChatPadBot),
	).Label(title+" 会话")).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(p10ChatMaxWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(p10ChatGap),
		).Children(func() {
			p10SeedMessages(a, c, sess)
			chatTurns(a)
		})
	})
}

// p10SeedMessages 画本页的定稿示例消息（OriginSeed 且编号以 m10- 开头）。
// 开发会话的本地新消息与模拟回复由 chatTurns 统一画在会话末尾。
func p10SeedMessages(a *App, c Colors, sess *Session) {
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m == nil || m.Origin != OriginSeed || !strings.HasPrefix(m.ID, "m10-") {
			continue
		}
		p10SeedMessage(a, c, sess, m)
	}
}

func p10SeedMessage(a *App, c Colors, sess *Session, m *Message) {
	if m.FromUser {
		text := p10MessageProse(m)
		if text == "" {
			return
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End),
		).Children(func() {
			ui.Text(text).Selectable().Style(
				s.MaxWidth(p10UserBubbleMax), s.Background(c.Elevated), s.Padding(10, 14), s.Radius(12),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(p10TextLineH), s.TextColor(c.Ink),
			)
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			p10Avatar(a, sess, p10AvatarSize)
			ui.Text(m.Author).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.NoWrap(true),
			)
			ui.Text(m.Time).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true),
			)
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingLeft(p10BodyIndent), s.Gap(10),
		).Children(func() {
			for _, b := range m.Blocks {
				p10Block(a, c, b)
			}
			p10MsgActions(a, m, c)
		})
	})
}

// p10MessageProse 拼接消息里的正文段落，供站长气泡与复制使用。
func p10MessageProse(m *Message) string {
	if m == nil {
		return ""
	}
	var parts []string
	for _, b := range m.Blocks {
		if b.Kind == BlockProse && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// p10Avatar 画消息作者头像：联系人 Avatar 为 "mio" 用 Mio 头像，其余用工程
// Bot 头像（#59 的 avatar 无返回值，直接加到当前父节点）。
func p10Avatar(a *App, sess *Session, size float32) {
	mio := false
	if sess != nil && a.Demo() != nil {
		if ct := a.Demo().Contact(sess.ContactID); ct != nil {
			mio = ct.Avatar == "mio" || ct.Kind == ContactKindMio
		}
	}
	avatar(mio, size)
}

func p10Block(a *App, c Colors, b Block) {
	switch b.Kind {
	case BlockToolRow:
		p10ToolRow(c, b)
	case BlockProse:
		p10Prose(c, b.Text)
	case BlockActions:
		// 定稿 10 的回复没有内联操作胶囊；保留正文和复制/重试动作行。
		if b.Text != "" {
			p10Prose(c, b.Text)
		}
	default:
		if b.Text != "" {
			ui.Text(b.Text).Selectable().Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(p10ProseLineH), s.TextColor(proseInkFor(c)),
			)
		}
	}
}

// p10ToolRow 画折叠的工具调用行（.tool-row）：14px 图标、等宽命令、右侧结果
// 与状态图标；最小高 30、内边距 4×8、圆角 6、悬停浅色底。
func p10ToolRow(c Colors, b Block) {
	ui.Row().Style(
		s.Width(s.Fill), s.MinHeight(30), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.Radius(6), s.Background(s.Transparent), p10Wash,
		s.Hover(s.Background(c.Hover())),
	).Children(func() {
		iconName := b.Icon
		if iconName == "" {
			iconName = "file-code"
		}
		icon(iconName, 14, c.Muted)
		ui.Text(b.Text).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Muted), s.Grow(1), s.Shrink(1), s.MinWidth(0),
			s.SingleLine(true), s.Ellipsis("…"),
		)
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
					s.FontFeatures("tnum"), s.NoWrap(true),
				)
			}
			switch b.State {
			case "ok":
				icon("check", 13, c.Subtle)
			case "error":
				icon("x", 13, kitToneText(false, kitToneErr))
			}
		})
	})
}

// p10CodeSpanRe 匹配正文里按定稿排成行内代码的片段：含斜杠的路径（wt/sidebar-cleanup、
// ui/tone/sidebar.css）、带扩展名的文件名与 px 尺寸（42px）。
var p10CodeSpanRe = regexp.MustCompile(`(?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+|[A-Za-z0-9_.-]+\.(?:css|tsx|ts|go|md|json)\b|\b\d+px\b`)

// p10Prose 画正文（.prose）：13px、行高 1.65、深色正文色 #E4E4E7；路径与
// px 尺寸按定稿排成行内代码（等宽 12px、6% 浅色底、4px 圆角、1×5 内边距）。
func p10Prose(c Colors, text string) {
	if text == "" {
		return
	}
	codeStyle := s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Ink),
		s.Background(c.Veil(0.06)), s.Padding(1, 5), s.Radius(4),
	)
	ui.RichText(func() {
		offset := 0
		for _, loc := range p10CodeSpanRe.FindAllStringIndex(text, -1) {
			if loc[0] > offset {
				ui.Text(text[offset:loc[0]])
			}
			ui.Text(text[loc[0]:loc[1]]).Style(codeStyle)
			offset = loc[1]
		}
		if offset < len(text) {
			ui.Text(text[offset:])
		}
	}).Selectable().Style(
		s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		s.LineHeight(p10ProseLineH), s.TextColor(proseInkFor(c)),
	)
}

// p10MsgActions 是 Bot 种子消息下方的复制与重试（.msg-actions）：复制把正文
// 写入系统剪贴板；重试调用演示模型追加一条明确为本地模拟的回复。
func p10MsgActions(a *App, m *Message, c Colors) {
	ctx := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(4), s.MarginTop(2),
	).Children(func() {
		text := p10MessageProse(m)
		p10ActionButton(c, "复制", "copy", func() {
			ctx.WriteClipboard(text)
		})
		p10ActionButton(c, "重试", "rotate-ccw", func() {
			d := a.Demo()
			sess := d.Session(p10SessionID)
			if sess == nil || sess.Running {
				return
			}
			d.AppendMockReply(p10SessionID, p10RetryReply)
		})
	})
}

// p10ActionButton 是 26×26 的轻量图标按钮（消息下方的复制/重试）。
func p10ActionButton(c Colors, label, iconName string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(
		s.Width(26), s.Height(26), s.Radius(8), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
		s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
		s.Cursor(s.CursorPointer), p10Wash,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink), s.Scale(0.96)),
	).Children(func() {
		icon(iconName, 14, c.Subtle)
	})
}

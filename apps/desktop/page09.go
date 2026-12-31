package main

// 第 9 页「独立安全终端 · 密码直连 PTY」。
//
// 定稿：design/mio-ui v12 的 09-Secure-Terminal.html（1440×900，深色）与
// 参考实图 9.webp。主区是 RoamBlocks 工程 Bot 的对话（m09 两条定稿消息 +
// #63 的本地后续消息与输入器），右栏是本页注册的终端面板。
//
// 全部内容都是本地模拟：不打开真实终端、不连接任何主机、不执行命令、
// 不写日志或文件。终端里的按键只改本页 App.Local("page09") 的内存状态；
// 密码状态固定显示 8 个演示圆点，不保存、不回显任何输入字符。

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerPage(9, "独立安全终端 · 密码直连 PTY", p09Draw)
	registerPanel(9, p09DrawPanel)
	registerOverlay(9, p09DrawOverlay)
}

// 定稿里与终端面板相关的颜色和尺寸（09-Secure-Terminal.html 的 CSS）。
var (
	p09ScreenBG   = s.Hex("#0A0A0B") // .term-screen background
	p09PlainColor = s.Hex("#D4D4D8") // .term-screen color
	p09DimColor   = s.Hex("#71717A") // .t-dim
	p09OKColor    = s.Hex("#52C48A") // .t-ok
	p09AccColor   = s.Hex("#60A5FA") // .t-acc
	p09HiColor    = s.Hex("#F4F4F5") // .t-hi
	p09ProseColor = s.Hex("#E4E4E7") // .prose
	p09NoticeBG   = s.RGBA(255, 255, 255, 0.025)
	p09CodeBG     = s.RGBA(255, 255, 255, 0.06)
)

const (
	p09FontMono   = "JetBrains Mono, SFMono-Regular, Menlo, Consolas, Courier New, monospace" // 定稿 --mono 的 Windows 回退顺序
	p09LineHeight = 20.64                                                                     // 12px × 1.72
	p09BubbleMax  = 530                                                                       // 680 × 78%, .msg-user max-width
	p09MaxInput   = 96                                                                        // 演示输入上限（rune）
	p09MaxLines   = 200                                                                       // 每个终端保留的行数
	p09MaxTerms   = 4                                                                         // 演示终端标签上限

	// p09PasswordMask 是密码状态的固定演示点阵；不随输入变化。
	p09PasswordMask = "••••••••"

	p09ModePrompt   = 0
	p09ModePassword = 1
)

// p09Tone 是终端文本的语义色。
type p09Tone int

const (
	p09TonePlain p09Tone = iota
	p09ToneDim
	p09ToneAcc
	p09ToneOK
	p09ToneHi
)

func p09ToneColor(tone p09Tone) s.Color {
	switch tone {
	case p09ToneDim:
		return p09DimColor
	case p09ToneAcc:
		return p09AccColor
	case p09ToneOK:
		return p09OKColor
	case p09ToneHi:
		return p09HiColor
	default:
		return p09PlainColor
	}
}

// p09Span is one coloured run of a terminal line.
type p09Span struct {
	Text string
	Tone p09Tone
}

// p09Line is one line of terminal output (or a blank line with no spans).
type p09Line []p09Span

// p09Term is one locally simulated terminal tab. It has no field for a
// password: in password mode text goes nowhere.
type p09Term struct {
	id      string
	label   string
	hostID  string // 绑定的模拟主机（page16 节点配置）；本地新建终端为空
	user    string
	path    string
	lines   []p09Line
	mode    int
	input   string // 普通提示符下的模拟输入，仅存在内存里
	preedit string // 输入法组合中的临时显示
}

// p09State 是一个项目的终端现场（#141 按项目隔离），由 projectToolsStore
// 按项目创建并随 #130 工作台扩展保存。只保存标签元数据和当前标签，不保存
// 任何屏幕内容、密码或用户键入的字符。
type p09State struct {
	rev      *ui.Signal[int]
	expanded *ui.Signal[bool]
	terms    []*p09Term
	active   int
	onChange func()
}

func newP09State() *p09State { return newP09StateWith(nil, nil) }

func newP09StateWith(snap *p09TerminalSnapshot, onChange func()) *p09State {
	if snap == nil {
		return &p09State{
			rev:      ui.NewSignal(0),
			expanded: ui.NewSignal(false),
			terms:    []*p09Term{p09InitialTerm()},
			onChange: onChange,
		}
	}
	terms := make([]*p09Term, 0, len(snap.Tabs))
	for _, tab := range snap.Tabs {
		term := &p09Term{
			id:     tab.ID,
			label:  tab.Label,
			hostID: tab.HostID,
			user:   tab.User,
			path:   tab.Path,
			mode:   p09ModePrompt,
		}
		if term.user == "" {
			term.user = "demo@local"
		}
		if term.path == "" {
			term.path = "~/app"
		}
		if tab.ID == "term-prod" {
			base := p09InitialTerm()
			if term.hostID == "" {
				term.hostID = base.hostID
			}
			term.user = base.user
			term.path = base.path
			term.mode = base.mode
			term.lines = append([]p09Line(nil), base.lines...)
		}
		terms = append(terms, term)
	}
	if len(terms) == 0 {
		terms = []*p09Term{p09InitialTerm()}
	}
	active := snap.Active
	if active < 0 || active >= len(terms) {
		active = 0
	}
	return &p09State{
		rev:      ui.NewSignal(0),
		expanded: ui.NewSignal(false),
		terms:    terms,
		active:   active,
		onChange: onChange,
	}
}

func p09StateOf(a *App) *p09State {
	if a == nil {
		return newP09State()
	}
	return projectToolsStoreFor(a).terminalFor(projectToolsProjectID(a))
}

func (st *p09State) snapshot() *p09TerminalSnapshot {
	if st == nil {
		return nil
	}
	out := &p09TerminalSnapshot{Active: st.active, Tabs: make([]p09TerminalTabSnapshot, 0, len(st.terms))}
	for _, t := range st.terms {
		if t == nil {
			continue
		}
		out.Tabs = append(out.Tabs, p09TerminalTabSnapshot{
			ID: t.id, Label: t.label, HostID: t.hostID, User: t.user, Path: t.path,
		})
	}
	return out
}

func (st *p09State) resetTo(_ *p09TerminalSnapshot) {
	if st == nil {
		return
	}
	st.terms = []*p09Term{p09InitialTerm()}
	st.active = 0
	st.touch()
}

// p09TabsChanged 在标签结构变化时通知工作台存储落盘（只含标签元数据）。
func (st *p09State) tabsChanged() {
	if st != nil && st.onChange != nil {
		st.onChange()
	}
}

func (st *p09State) queryState() ProjectTerminalState {
	if st == nil {
		return ProjectTerminalState{}
	}
	out := ProjectTerminalState{Active: st.active}
	for i, t := range st.terms {
		if t == nil {
			continue
		}
		out.Tabs = append(out.Tabs, ProjectTerminalTab{
			ID: t.id, Label: t.label, HostID: t.hostID, User: t.user, Path: t.path, Active: i == st.active,
		})
	}
	return out
}

func (st *p09State) touch() {
	if st != nil && st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *p09State) setExpanded(v bool) {
	if st != nil && st.expanded != nil && st.expanded.Peek() != v {
		st.expanded.Set(v)
	}
}

func (st *p09State) activeTerm() *p09Term {
	if len(st.terms) == 0 {
		return nil
	}
	if st.active < 0 || st.active >= len(st.terms) {
		st.active = 0
	}
	return st.terms[st.active]
}

// p09InitialTerm is the design's fixed terminal: prod-srv · zsh with the
// cached status output and the fixed demo sudo password dots.
func p09InitialTerm() *p09Term {
	return &p09Term{
		id:     "term-prod",
		label:  "prod-srv · zsh",
		hostID: "prod-srv",
		user:   "demo@local",
		path:   "~/app",
		mode:   p09ModePassword,
		lines: []p09Line{
			{{Text: "demo@local ", Tone: p09ToneDim}, {Text: "~/app", Tone: p09ToneAcc}, {Text: " $ systemctl status pi-roam", Tone: p09TonePlain}},
			{{Text: "● ", Tone: p09ToneOK}, {Text: "pi-roam.service", Tone: p09ToneHi}, {Text: " - Pi Roam Workbench", Tone: p09TonePlain}},
			{{Text: "   Loaded: loaded (pi-roam.service; enabled)", Tone: p09TonePlain}},
			{{Text: "   Active: ", Tone: p09TonePlain}, {Text: "active (running)", Tone: p09ToneOK}, {Text: " since 14:12:08 CST", Tone: p09TonePlain}},
			{{Text: "  Address: 127.0.0.1:4173", Tone: p09TonePlain}},
			{{Text: "   Memory: 186.4M", Tone: p09TonePlain}},
			{},
			{{Text: "demo@local ", Tone: p09ToneDim}, {Text: "~/app", Tone: p09ToneAcc}, {Text: " $ sudo systemctl restart pi-roam", Tone: p09TonePlain}},
		},
	}
}

func p09NewMockTerm(n int) *p09Term {
	label := "local · zsh"
	if n > 1 {
		label = fmt.Sprintf("local-%d · zsh", n)
	}
	return &p09Term{
		id:    fmt.Sprintf("term-local-%d", n),
		label: label,
		user:  "demo@local",
		path:  "~/app",
		mode:  p09ModePrompt,
	}
}

func p09TruncateLines(lines []p09Line, add ...p09Line) []p09Line {
	lines = append(lines, add...)
	if len(lines) > p09MaxLines {
		lines = lines[len(lines)-p09MaxLines:]
	}
	return lines
}

func p09PromptLine(t *p09Term, raw string) p09Line {
	return p09Line{
		{Text: t.user + " ", Tone: p09ToneDim},
		{Text: t.path, Tone: p09ToneAcc},
		{Text: " $ " + raw, Tone: p09TonePlain},
	}
}

func p09StatusLines() []p09Line {
	return []p09Line{
		{{Text: "● ", Tone: p09ToneOK}, {Text: "pi-roam.service", Tone: p09ToneHi}, {Text: " - Pi Roam Workbench", Tone: p09TonePlain}},
		{{Text: "   Loaded: loaded (pi-roam.service; enabled)", Tone: p09TonePlain}},
		{{Text: "   Active: ", Tone: p09TonePlain}, {Text: "active (running)", Tone: p09ToneOK}, {Text: " since 14:12:08 CST", Tone: p09TonePlain}},
		{{Text: "  Address: 127.0.0.1:4173", Tone: p09TonePlain}},
		{{Text: "   Memory: 186.4M", Tone: p09TonePlain}},
	}
}

func p09RestartLines() []p09Line {
	return []p09Line{
		{{Text: "● ", Tone: p09ToneOK}, {Text: "pi-roam.service", Tone: p09ToneHi}, {Text: " - Pi Roam Workbench", Tone: p09TonePlain}},
		{{Text: "   Active: ", Tone: p09TonePlain}, {Text: "active (running)", Tone: p09ToneOK}, {Text: " since 14:12:08 CST", Tone: p09TonePlain}},
		{{Text: "   （本地演示：仅模拟重启响应，未连接主机或执行命令）", Tone: p09ToneDim}},
	}
}

func p09HelpLines() []p09Line {
	return []p09Line{
		{{Text: "本地演示终端：仅模拟面板与响应，不连接主机、不执行命令。", Tone: p09ToneDim}},
		{{Text: "演示命令：systemctl status pi-roam / sudo systemctl restart pi-roam / clear", Tone: p09TonePlain}},
	}
}

// ---------------------------------------------------------------------------
// Local interactions (all in memory; nothing is executed or logged)

func p09NewTerminal(st *p09State) {
	if len(st.terms) >= p09MaxTerms {
		return
	}
	n := len(st.terms)
	if n < 1 {
		n = 1
	}
	for {
		term := p09NewMockTerm(n)
		dup := false
		for _, t := range st.terms {
			if t != nil && t.id == term.id {
				dup = true
				break
			}
		}
		if !dup {
			st.terms = append(st.terms, term)
			break
		}
		n++
	}
	st.active = len(st.terms) - 1
	st.touch()
	st.tabsChanged()
}

func p09SelectTerm(st *p09State, idx int) {
	if idx < 0 || idx >= len(st.terms) || idx == st.active {
		return
	}
	st.active = idx
	st.touch()
	st.tabsChanged()
}

func p09ClearTerm(st *p09State) {
	t := st.activeTerm()
	if t == nil {
		return
	}
	t.lines = nil
	t.input = ""
	t.preedit = ""
	t.mode = p09ModePrompt
	st.touch()
}

func p09InsertText(st *p09State, text string) {
	t := st.activeTerm()
	if t == nil || text == "" {
		return
	}
	if t.mode == p09ModePassword {
		// 密码态不保存、不回显任何输入字符。
		return
	}
	t.preedit = ""
	cur := []rune(t.input)
	if len(cur) >= p09MaxInput {
		return
	}
	add := []rune(text)
	if room := p09MaxInput - len(cur); len(add) > room {
		add = add[:room]
	}
	t.input += string(add)
	st.touch()
}

func p09ComposeText(st *p09State, text string) {
	t := st.activeTerm()
	if t == nil || t.mode == p09ModePassword {
		return
	}
	if t.preedit == text {
		return
	}
	t.preedit = text
	st.touch()
}

func p09EndCompose(st *p09State) {
	t := st.activeTerm()
	if t == nil || t.preedit == "" {
		return
	}
	t.preedit = ""
	st.touch()
}

func p09Backspace(st *p09State) {
	t := st.activeTerm()
	if t == nil || t.mode == p09ModePassword {
		return
	}
	if t.preedit != "" {
		r := []rune(t.preedit)
		t.preedit = string(r[:len(r)-1])
		st.touch()
		return
	}
	if t.input == "" {
		return
	}
	r := []rune(t.input)
	t.input = string(r[:len(r)-1])
	st.touch()
}

func p09Enter(st *p09State) {
	t := st.activeTerm()
	if t == nil {
		return
	}
	if t.mode == p09ModePassword {
		// 只提交固定演示点阵，不读取、不记录任何密码字符。
		t.lines = p09TruncateLines(t.lines,
			p09Line{{Text: "[sudo] password for owner: " + p09PasswordMask, Tone: p09TonePlain}})
		t.lines = p09TruncateLines(t.lines, p09RestartLines()...)
		t.mode = p09ModePrompt
		t.input = ""
		t.preedit = ""
		st.touch()
		return
	}
	raw := t.input
	t.preedit = ""
	t.input = ""
	cmd := strings.TrimSpace(raw)
	echo := p09PromptLine(t, raw)
	switch cmd {
	case "":
		t.lines = p09TruncateLines(t.lines, echo)
	case "clear":
		t.lines = nil
	case "help":
		t.lines = p09TruncateLines(t.lines, echo)
		t.lines = p09TruncateLines(t.lines, p09HelpLines()...)
	case "systemctl status pi-roam":
		t.lines = p09TruncateLines(t.lines, echo)
		t.lines = p09TruncateLines(t.lines, p09StatusLines()...)
	case "sudo systemctl restart pi-roam":
		t.lines = p09TruncateLines(t.lines, echo)
		t.mode = p09ModePassword
	default:
		t.lines = p09TruncateLines(t.lines, echo)
		t.lines = p09TruncateLines(t.lines,
			p09Line{{Text: "本地演示：未执行该命令，不连接主机、不运行系统命令。", Tone: p09ToneDim}})
	}
	st.touch()
}

// p09ScreenKey handles Enter/Backspace and swallows printable keys in
// password mode. Escape and Tab are left to the window so the full-width
// modal can close and move the focus inside itself. Printable keys in prompt
// mode go to the input method and arrive through TextClient.InsertText.
func p09ScreenKey(st *p09State, k ui.KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyEnter:
		p09Enter(st)
		return true
	case ui.KeyBackspace:
		p09Backspace(st)
		return true
	case ui.KeyEscape, ui.KeyTab:
		return false
	}
	t := st.activeTerm()
	if t != nil && t.mode == p09ModePassword {
		return true
	}
	return false
}

// p09TextClient is the terminal's own editor: typed and composed text goes
// into the active terminal (never into state while in password mode).
type p09TextClient struct{ st *p09State }

func (c p09TextClient) InsertText(text string, replace bool, from, to int) {
	p09InsertText(c.st, text)
}

func (c p09TextClient) Compose(text string, caret int, replace bool, from, to int) {
	p09ComposeText(c.st, text)
}

func (c p09TextClient) EndComposition() { p09EndCompose(c.st) }

func (c p09TextClient) TextInputState() ui.TextInputState {
	t := c.st.activeTerm()
	if t == nil || t.mode == p09ModePassword {
		return ui.TextInputState{Caret: ui.Rect{W: 7, H: 14}}
	}
	text := t.input + t.preedit
	n := utf8.RuneCountInString(text)
	return ui.TextInputState{
		Caret: ui.Rect{W: 7, H: 14},
		Text:  text, Start: n, End: n,
	}
}

func (c p09TextClient) RefusesComposition() bool {
	t := c.st.activeTerm()
	return t != nil && t.mode == p09ModePassword
}

// ---------------------------------------------------------------------------
// Main card: RoamBlocks 工程 Bot conversation

func p09Draw(a *App) {
	st := p09StateOf(a)
	p := palette(false)
	size := ui.Current().Size()
	narrow := func() bool { return size.Get().Width <= shellNarrowMax }

	scrollSession := projectToolsActiveSessionID(a)
	if scrollSession == "" {
		scrollSession = SessionBotMain
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	)).Children(func() {
		sessionChatScroll(a, scrollSession, ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
			s.PaddingTop(20), s.PaddingBottom(12),
			s.PaddingLeft(func() float32 {
				if narrow() {
					return 14
				}
				return 28
			}),
			s.PaddingRight(func() float32 {
				if narrow() {
					return 14
				}
				return 28
			}),
		))).Label("对话记录").Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(680), s.AlignSelf(s.Center),
				s.Direction(s.Vertical), s.Gap(18),
			)).Children(func() {
				p09SeedMessages(a, narrow)
				// 窄窗（≤768px）时外壳不显示右栏，聊天区保留进入本地
				// 安全终端演示的入口（全宽浮层），并可切回第 05 页。
				ui.Show(narrow, func() {
					p09NarrowEntry(st, p)
				})
				if projectToolsActiveSessionID(a) == SessionBotMain {
					chatTurns(a)
				}
			})
		})
		composer(a, "发消息，@ 或 /")
	})
}

// p09SeedMessages draws the page's two fixed conversation turns from the
// shared demo (#60): user m09-1 and bot m09-2.
func p09SeedMessages(a *App, narrow func() bool) {
	d := a.Demo()
	if d == nil {
		return
	}
	sess := projectToolsPageSession(a, SessionBotMain)
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m == nil || m.Origin != OriginSeed || !strings.HasPrefix(m.ID, "m09-") {
			continue
		}
		p09SeedTurn(m, narrow)
	}
}

func p09SeedTurn(m *Message, narrow func() bool) {
	p := palette(false)
	if m.FromUser {
		text := p09MessageText(m)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End))).Children(func() {
			ui.Text(text).Style(s.Of(
				s.MaxWidth(p09BubbleMax), s.Background(p.Elevated), s.TextColor(p.Ink),
				s.Padding(10, 14), s.Radius(12),
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.LineHeight(1.55),
			))
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			avatar(m.Author == "Mio", 24)
			ui.Text(m.Author).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(13)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
			))
			ui.Text(m.Time).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(12)), s.TextColor(p.Subtle), s.FontFeatures("tnum"),
			))
		})
		ui.Column().Style(s.Of(
			s.Direction(s.Vertical), s.Gap(10),
			s.PaddingLeft(func() float32 {
				if narrow() {
					return 0
				}
				return 32
			}),
		)).Children(func() {
			for _, b := range m.Blocks {
				if b.Kind == BlockProse && b.Text != "" {
					p09Prose(b.Text)
				}
			}
		})
	})
}

func p09MessageText(m *Message) string {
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

// p09Prose is running bot text (13px, 1.65, #E4E4E7) with the design's
// inline code chip for "active (running)".
func p09Prose(text string) {
	p := palette(false)
	const mark = "active (running)"
	el := ui.RichText(func() {
		if i := strings.Index(text, mark); i >= 0 {
			if before := text[:i]; before != "" {
				ui.Text(before)
			}
			ui.Text(mark).Style(s.Of(
				s.Font(p09FontMono), s.FontSize(kitFont(12)), s.Background(func() s.Color {
					if p.IsLight() {
						return p.Veil(0.06)
					}
					return p09CodeBG
				}()),
				s.Padding(1, 5), s.Radius(4), s.TextColor(p.Ink),
			))
			if after := text[i+len(mark):]; after != "" {
				ui.Text(after)
			}
			return
		}
		ui.Text(text)
	})
	el.Style(s.Of(
		s.Font(kitFontSans), s.FontSize(kitFont(13)), s.LineHeight(1.65), s.TextColor(proseInkFor(p)),
	))
}

func p09NarrowEntry(st *p09State, p Colors) {
	btn := kitButtonWith(false, kitBtnSecondary, "打开安全终端", func() { st.setExpanded(true) }, func() {
		icon("terminal", 14, p.Muted)
		ui.Text("打开安全终端")
	})
	btn.Style(s.Of(s.AlignSelf(s.Start), s.Height(32), s.Padding(0, 12), s.Gap(6)))
}

// p09OpenBrowser switches the current session's right-pane tool to the
// built-in browser preview (#127) without changing the main page, session,
// messages, scroll or draft.
func p09OpenBrowser(a *App, st *p09State) {
	if st != nil {
		st.setExpanded(false)
	}
	projectToolsSelectTool(a, PaneBrowser)
}

// ---------------------------------------------------------------------------
// Right panel: local simulated secure terminal

func p09DrawPanel(a *App) {
	st := p09StateOf(a)
	p := palette(false)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p.Card),
		s.Font(kitFontSans), s.Overflow(s.Clip),
	)).Children(func() {
		p09TermBody(a, st, p, false)
	})
}

func p09TermBody(a *App, st *p09State, p Colors, full bool) {
	ui.Dynamic(func() {
		st.rev.Get()
		if sig := p09NodeVersion(a); sig != nil {
			_ = sig.Get()
		}
		p09TermBar(a, st, p, full)
	})
	p09TermNotice(p)
	blink := ui.Loop(1050*time.Millisecond, ui.Linear)
	p09TermScreen(a, st, blink, full)
	p09StatusBar(a, st, p, full)
}

const (
	// p09TabChipMaxW 限制单个主机标签的可见宽度，长主机名在标签内省略；
	// p09TabChipMaxFullW 是全宽终端浮层里更宽的标签上限。
	p09TabChipMaxW     = 140
	p09TabChipMaxFullW = 260
)

func p09TermStatusMark(host p16Host, linked bool) {
	if linked && host.ConnState != NodeConnConnected {
		tone := kitToneNeutral
		if host.ConnState == NodeConnDisconnected {
			tone = kitToneWarn
		}
		kitDot(false, tone)
		return
	}
	kitBeacon(false, kitToneOK)
}

func p09TermBar(a *App, st *p09State, p Colors, full bool) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(40), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(12), s.PaddingRight(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		// 单终端保留定稿默认主机行；多个终端进入可横向滚动的标签条，
		// 标签名按宽度省略，完整名称仍由 RoleTab.Label 暴露，当前标签自动滚入可见范围。
		if len(st.terms) <= 1 {
			t := st.terms[0]
			host, linked := p09TermHost(a, t)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
				s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip),
			)).Children(func() {
				p09TermStatusMark(host, linked)
				ui.Text(t.label).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(12)), s.FontWeight(s.Medium),
					s.TextColor(p.Ink), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
					s.MinWidth(0), s.Shrink(1),
				))
				if linked {
					ui.Text(nodeConnLabel(host.ConnState)).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.NoShrink(true),
						s.TextColor(p.Subtle), s.NoWrap(true),
					))
				}
			})
		} else {
			strip := ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center),
				s.Grow(1), s.MinWidth(0), s.Height(26), s.Overflow(s.ScrollX),
			)).Scrollbars(false)
			var activeEl ui.Element
			strip.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
					s.Height(26), s.NoShrink(true),
				)).Role(ui.RoleTabList).Label("终端主机标签").Children(func() {
					for i, t := range st.terms {
						chip := p09TermChip(a, st, p, t, i, full)
						if i == st.active {
							activeEl = chip
						}
					}

				})
			})
			if activeEl.Valid() {
				activeEl.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
			}
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
		)).Children(func() {
			// 全宽浮层里不加悬停提示层：键盘焦点上的提示层会先吞掉 Esc；
			// 按钮名称仍由 Label 暴露给辅助技术。
			tip := !full
			p09ToolButton(p, "新建终端", "plus", 14, tip, func() { p09NewTerminal(st) })
			p09ToolButton(p, "清屏", "rotate-ccw", 13, tip, func() { p09ClearTerm(st) })
			if full {
				p09ToolButton(p, "退出全宽", "x", 14, tip, func() { st.setExpanded(false) })
			} else {
				p09ToolButton(p, "全宽打开", "expand", 14, tip, func() { st.setExpanded(true) })
			}
		})
	})
}

func p09TermChip(a *App, st *p09State, p Colors, t *p09Term, idx int, full bool) ui.Element {
	active := idx == st.active
	bg := s.Transparent
	fg := p.Muted
	hoverBg := p.Hover()
	if active {
		bg = p.Active()
		fg = p.Ink
		hoverBg = p.Active()
	}
	maxW := float32(p09TabChipMaxW)
	if full {
		maxW = p09TabChipMaxFullW
	}
	chip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.Height(26), s.Padding(0, 7), s.Radius(6), s.NoShrink(true), s.MaxWidth(maxW),
		s.Background(bg), s.TextColor(fg),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(hoverBg), s.TextColor(p.Ink)),
	)).Role(ui.RoleTab).Label(t.label).Checked(active).Focusable().
		OnClick(func() { p09SelectTerm(st, idx) })
	chip.Children(func() {
		host, linked := p09TermHost(a, t)
		p09TermStatusMark(host, linked)
		ui.Text(t.label).Style(s.Of(
			s.MinWidth(0), s.Shrink(1), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
	})
	return chip
}

// p09ToolButton is the 26×26 quiet icon button of .term-tools.
func p09ToolButton(p Colors, label, iconName string, iconSize float32, tip bool, onClick func()) {
	el := ui.Row().Style(s.Of(
		s.Width(26), s.Height(26), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink), s.Scale(0.96)),
	)).Label(label).Role(ui.RoleButton).Focusable().OnClick(onClick)
	if tip {
		el = el.Tooltip(label)
	}
	el.Children(func() { icon(iconName, iconSize, p.Muted) })
}

func p09TermNotice(p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(32), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7),
		s.Padding(0, 12), s.Background(p09NoticeBG),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		icon("shield", 13, p.Muted)
		ui.Text("独立 PTY · 密码与按键不写入模型上下文").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.TextColor(p.Muted), s.NoWrap(true), s.MaxLines(1),
		))
	})
}

func p09TermScreen(a *App, st *p09State, blink *ui.Animated, full bool) {
	el := ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Background(p09ScreenBG),
		// 定稿 .term-screen padding:16px 14px + overflow:auto 在右缘按
		// padding box 裁剪（卡片右缘），溢出的行尾进入右侧留白至卡片边。
		s.PaddingTop(16), s.PaddingBottom(16), s.PaddingLeft(14),
		s.Font(p09FontMono), s.FontSize(kitFont(12)), s.TextColor(p09PlainColor),
	)).Label("安全终端输出").TextClient(p09TextClient{st: st}).OnKey(func(k ui.KeyEvent) bool {
		return p09ScreenKey(st, k)
	})
	if full {
		// In the full-width modal the terminal takes the keys directly, so
		// typing (or the fixed password mask state) never lands on the chat
		// composer behind it.
		el.AutoFocus()
	}
	el.Children(func() {
		ui.Dynamic(func() {
			st.rev.Get()
			if sig := p09NodeVersion(a); sig != nil {
				_ = sig.Get()
			}
			t := st.activeTerm()
			if t == nil {
				return
			}
			for _, ln := range t.lines {
				p09LineRow(ln, false, blink)
			}
			p09LineRow(p09ActiveLine(t), true, blink)
			if host, linked := p09TermHost(a, t); linked && host.ConnState != NodeConnConnected {
				p09LineRow(p09Line{{Text: "本地演示：" + host.Name + " " + nodeConnLabel(host.ConnState) + "，未建立真实 SSH 或 PTY 连接。", Tone: p09ToneDim}}, false, blink)
			}
		})
	})
}

// p09ActiveLine is the line being edited: a shell prompt with the typed
// text, or the fixed demo password mask.
func p09ActiveLine(t *p09Term) p09Line {
	if t.mode == p09ModePassword {
		return p09Line{
			{Text: "[sudo] password for owner: ", Tone: p09TonePlain},
			{Text: p09PasswordMask, Tone: p09TonePlain},
		}
	}
	line := p09Line{
		{Text: t.user + " ", Tone: p09ToneDim},
		{Text: t.path, Tone: p09ToneAcc},
		{Text: " $ " + t.input + t.preedit, Tone: p09TonePlain},
	}
	return line
}

func p09LineRow(line p09Line, cursor bool, blink *ui.Animated) {
	// 每行按定稿 .term-screen 的 white-space: pre 画：整行一并排版，保留
	// 行首和跨段空格；各段用 Span 的字重和颜色。每行同时以 Label 暴露完整
	// 文本，右栏里被裁掉的后半段仍可被辅助技术读到，也可用「全宽打开」看全。
	full := ""
	spans := make([]ui.Span, 0, len(line))
	for _, sp := range line {
		full += sp.Text
		weight := s.Regular
		if sp.Tone == p09ToneHi {
			weight = s.Medium
		}
		spans = append(spans, ui.Span{
			Text: sp.Text,
			Style: s.Of(
				s.Font(p09FontMono), s.FontSize(kitFont(12)), s.FontWeight(weight),
				s.TextColor(p09ToneColor(sp.Tone)),
			),
		})
	}
	base := s.Of(
		s.Font(p09FontMono), s.FontSize(kitFont(12)), s.LineHeight(1.72), s.TextColor(p09PlainColor),
	)
	var layout *ui.TextLayout
	if len(spans) > 0 {
		layout = ui.ShapeRichText(spans, base, 0)
	}

	box := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(p09LineHeight), s.NoShrink(true),
		s.Position(s.Relative), s.Overflow(s.Clip),
	))
	if full != "" {
		box = box.Role(ui.RoleText).Label(full)
	}
	box.Children(func() {
		// 文本画在内层并受外层裁剪，超出行宽的尾部按定稿 white-space:pre
		// 与 overflow:auto 的初始视口裁掉；完整内容在 Label 与全宽视图里。
		paint := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill),
		))
		paint.Draw(func(p *ui.Painter, r ui.Rect) {
			if layout != nil {
				p.TextSpans(layout, spans, r.X, r.Y, p09PlainColor)
			}
		})
		if cursor {
			left := float32(0)
			top := float32((p09LineHeight - 14) / 2)
			if layout != nil {
				left = layout.Width + 2
				if len(layout.Lines) > 0 {
					top = layout.Lines[0].Baseline - 12
				}
			}
			p09Cursor(blink, left, top)
		}
	})
}

func p09Cursor(blink *ui.Animated, left, top float32) {
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(left), s.Top(top),
		s.Width(7), s.Height(14), s.NoShrink(true),
		s.Background(p09HiColor),
		s.Opacity(func() float32 {
			if blink == nil {
				return 1
			}
			if blink.Get() < 0.5 {
				return 1
			}
			return 0
		}),
	))
}

func p09StatusBar(a *App, st *p09State, p Colors, full bool) {
	browserLabel := shortcutChipLabelFunc(a, shortcutActionToggleBrowser, "切至内置浏览器")
	browserTip := shortcutToolLabelFunc(a, shortcutActionToggleBrowser, "切至内置浏览器")
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(32), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Dynamic(func() {
			st.rev.Get()
			if sig := p09NodeVersion(a); sig != nil {
				_ = sig.Get()
			}
			statusText := "SSH · 127.0.0.1 · 24×80"
			if host, linked := p09TermHost(a, st.activeTerm()); linked && host.ConnState != NodeConnConnected {
				statusText = "SSH · " + nodeConnLabel(host.ConnState) + " · 24×80（本地模拟）"
			}
			ui.Text(statusText).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
			))
		})

		chip := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			s.Height(24), s.Padding(0, 4), s.Radius(5), s.NoShrink(true),
			s.Background(s.Transparent), s.TextColor(p.Muted),
			s.Cursor(s.CursorPointer), kitButtonMotion,
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		)).Label(browserLabel).
			Role(ui.RoleButton).Focusable().OnClick(func() { p09OpenBrowser(a, st) })
		if !full {
			chip = chip.Tooltip(browserTip)
		}
		chip.Children(func() {
			icon("globe", 12, p.Muted)
			ui.Text(browserLabel).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.NoWrap(true),
			))
		})
	})
}

// ---------------------------------------------------------------------------
// Full-window terminal overlay (全宽打开 / narrow-window entry)

// p09DrawOverlay keeps the full-width terminal in its own modal layer rather
// than in the page tree: assistive technology sees only the terminal, the
// pointer and Tab cannot reach the chat behind it, Escape or Ctrl+K closes
// it, and the focus returns to the control that opened it. Ctrl+B still
// switches to the browser page, since window shortcuts outside the modal
// wait while it is open.
//
// 源码依据（MyGo 固定 e7379af5，vendor/mygo）：ui.Overlay（ui/overlay.go）、
// Element.Modal 与 OverlayShortcut（ui/inputmore.go）建立独占层与还焦
// （ui/layer.go popLayer），辅助功能树从 topModal 起读（ui/access.go
// accessTreeIn）。细节见 docs/09.md。
func p09DrawOverlay(a *App) {
	st := p09StateOf(a)
	ui.Show(st.expanded.Get, func() {
		ui.Overlay(func() {
			// #147 弹层内按当前快捷键登记：自定义后仍能先收起全宽终端、打开命令面板或切到浏览器。
			shortcutBind(a, shortcutActionOpenPalette, func() {
				st.setExpanded(false)
				a.openPalette()
			})
			shortcutBind(a, shortcutActionToggleBrowser, func() { p09OpenBrowser(a, st) })
			p := palette(false)
			root := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Ground),
				s.Padding(kitInsetGap), s.Direction(s.Horizontal), s.Align(s.Stretch),
				s.Overflow(s.Clip),
			)).Modal().Role(ui.RoleDialog).Label("独立安全终端 · 本地演示").
				OverlayShortcut(0, ui.KeyEscape, func() { st.setExpanded(false) }).
				OnClick(func() {})
			root.Children(func() {
				ui.Column().Style(s.Of(
					kitCardStyle(false), s.Grow(1), s.Width(s.Fill), s.Height(s.Fill),
					s.Direction(s.Vertical),
				)).Children(func() {
					p09OverlayHeader(p)
					p09TermBody(a, st, p, true)
				})
			})
		})
	})
}

func p09OverlayHeader(p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(kitCardHeaderHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
				s.Height(30), s.Padding(0, 8), s.Radius(9), s.NoShrink(true),
				s.Background(p.Active()), s.TextColor(p.Ink),
			)).Children(func() {
				icon("terminal", 12, p.Ink)
				ui.Text("终端").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				))
			})
			ui.Text("独立安全终端 · 本地演示").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.NoWrap(true), s.MaxLines(1),
			))
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		)).Children(func() {
			kitKbd(false, "Esc")
			ui.Text("返回对话").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			))
		})
	})
}

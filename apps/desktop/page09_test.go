package main

// Tests for page 09 (#75): the fixed RoamBlocks 工程 Bot conversation and
// the locally simulated secure terminal panel. Everything is local demo
// state: no real terminal, host, network or credential is touched.

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// p09TestPage draws page 9's main card content at width × height.
func p09TestPage(a *App, width, height float32) *ui.Tester {
	a.startAt(9)
	return ui.NewTester(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Dynamic(func() {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
			)).Children(func() {
				a.DrawPage(9)
			})
		})
	}, width, height)
}

// p09TestPanel draws page 9's registered right panel (below the shared
// 52px tools row) into the 328 wide card.
func p09TestPanel(a *App) *ui.Tester {
	a.startAt(9)
	return ui.NewTester(func() {
		ui.Current().SetTheme(kitTheme(false))
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(palette(false).Card),
			s.Direction(s.Vertical),
		)).Children(func() {
			a.DrawPanel()
		})
	}, kitPaneWidth, 832)
}

// p09FullApp mounts a fresh App's whole view at width × height.
func p09FullApp(t *testing.T, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	a := NewApp()
	a.startAt(9)
	tt := ui.NewTesterWith(a.View, width, height,
		ui.TesterOptions{Now: time.Date(2026, 12, 31, 19, 26, 0, 0, time.Local)})
	t.Cleanup(tt.Close)
	return a, tt
}

func p09CheckClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once outside bindings: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("effects that read no signal: %v", s)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signal writes inside bindings: %v", w)
	}
}

// TestP09PageDefaults checks the fixed conversation turns of page 09 and
// that only the m09 seed turns are drawn (not pages 05/17 of the shared
// bot-main session), plus the shared composer at page 09's 33%.
func TestP09PageDefaults(t *testing.T) {
	a := NewApp()
	tt := p09TestPage(a, 804, 832)
	t.Cleanup(tt.Close)

	for _, want := range []string{
		"帮我重启一下服务，应该要输 sudo 密码。",
		"RoamBlocks 工程 Bot",
		"19:26",
		"已打开右侧「终端」。按键直连独立 PTY，密码不会写入聊天上下文或日志。",
		"active (running)",
		"告诉我一声我继续做联调检查。",
		"模型：Claude Sonnet 4",
		"推理档位：中",
		"上下文用量 33%",
		"发送",
	} {
		if !tt.HasText(want) {
			t.Errorf("page 09 missing %q; texts %q", want, tt.Texts())
		}
	}
	if !tt.HasExactText("消息") {
		t.Errorf("composer field missing: %q", tt.Texts())
	}
	for _, other := range []string{
		"在右侧内置浏览器打开本地预览",
		"跑一遍 Mio 单元测试",
		"打开安全终端",
	} {
		if tt.HasText(other) {
			t.Errorf("page 09 shows %q from another page/width", other)
		}
	}
	// User bubble is right aligned, elevated, and the bot body is indented
	// 32 DIPs past the 24px avatar column.
	if r, ok := tt.Find("帮我重启一下服务，应该要输 sudo 密码。"); !ok {
		t.Error("user bubble not found")
	} else if r.X < 400 || r.X+r.W > 804-14 {
		t.Errorf("user bubble at %+v, not right aligned inside the column", r)
	}
	p09CheckClean(t, tt)
}

// TestP09PageNarrowEntry checks the narrow-width chat entry (≤768px):
// the shell hides the right card there, so the chat column offers the
// local full-window terminal instead. At wide widths it is absent.
func TestP09PageNarrowEntry(t *testing.T) {
	a := NewApp()
	tt := p09TestPage(a, 390, 754)
	defer tt.Close()
	if !tt.HasText("打开安全终端") {
		t.Fatalf("narrow chat has no terminal entry: %q", tt.Texts())
	}
	if r, ok := tt.Find("帮我重启一下服务，应该要输 sudo 密码。"); !ok {
		t.Error("user bubble not found at 390")
	} else if r.X < 0 || r.X+r.W > 390 {
		t.Errorf("user bubble overflows 390 width: %+v", r)
	}
	st := p09StateOf(a)
	if st.expanded.Peek() {
		t.Fatal("terminal overlay starts expanded")
	}
	if err := tt.Click("打开安全终端"); err != nil {
		t.Fatalf("click terminal entry: %v", err)
	}
	if !st.expanded.Peek() {
		t.Error("clicking 打开安全终端 did not open the local terminal overlay")
	}
	p09CheckClean(t, tt)
}

// TestP09PanelDefaults checks the right panel's fixed demo content, the
// panel geometry from the design CSS, and that clipped line tails remain
// reachable as full accessible text.
func TestP09PanelDefaults(t *testing.T) {
	a := NewApp()
	tt := p09TestPanel(a)
	t.Cleanup(tt.Close)

	for _, want := range []string{
		"prod-srv · zsh",
		"新建终端",
		"清屏",
		"全宽打开",
		"独立 PTY · 密码与按键不写入模型上下文",
		"安全终端输出",
		"demo@local ~/app $ systemctl status pi-roam",
		"pi-roam.service",
		"Loaded: loaded (pi-roam.service; enabled)",
		"   Active: active (running) since 14:12:08 CST",
		"Address: 127.0.0.1:4173",
		"Memory: 186.4M",
		"demo@local ~/app $ sudo systemctl restart pi-roam",
		"[sudo] password for owner: ••••••••",
		"SSH · 127.0.0.1 · 24×80",
		"切至内置浏览器 ⌘B",
	} {
		if !tt.HasText(want) {
			t.Errorf("panel missing %q; texts %q", want, tt.Texts())
		}
	}

	// Geometry: 26×26 tools, 32px notice and status bars, 40px term bar,
	// 328-wide screen filling the rest of the 832 body.
	for _, b := range []string{"新建终端", "清屏", "全宽打开"} {
		r, ok := tt.Find(b)
		if !ok {
			t.Fatalf("tool %q not found", b)
		}
		if !near(r.W, 26) || !near(r.H, 26) {
			t.Errorf("%s size = %g×%g, want 26×26", b, r.W, r.H)
		}
	}
	screen, ok := tt.Find("安全终端输出")
	if !ok {
		t.Fatal("terminal screen not found")
	}
	if !near(screen.W, 328) || !near(screen.H, 832-40-32-32) || !near(screen.Y, 72) {
		t.Errorf("terminal screen at %+v, want 328×728 at y=72", screen)
	}
	// Each line is 12px × 1.72 = 20.64 high; the password line carries the
	// fixed 8-dot demo mask and a blinking cursor after it.
	pw, ok := tt.Find("[sudo] password for owner: ••••••••")
	if !ok {
		t.Fatal("password line not found")
	}
	if !near(pw.H, 20.64) || !near(pw.W, 328-14) {
		t.Errorf("password line at %+v, want height 20.64 width 314", pw)
	}
	if !strings.HasSuffix(p09PasswordMask, "••••••••") || len([]rune(p09PasswordMask)) != 8 {
		t.Errorf("password mask = %q, want fixed 8 demo dots", p09PasswordMask)
	}
	p09CheckClean(t, tt)
}

// TestP09ClearAndSimulatedInput drives the local terminal: clear, typing,
// backspace, Enter on known and unknown demo commands, and IME composition.
func TestP09ClearAndSimulatedInput(t *testing.T) {
	a := NewApp()
	tt := p09TestPanel(a)
	t.Cleanup(tt.Close)
	st := p09StateOf(a)
	term := st.activeTerm()

	if err := tt.Click("安全终端输出"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("安全终端输出") {
		t.Fatal("terminal screen did not take focus on click")
	}

	// 清屏 clears the local screen to a fresh prompt (no real command runs).
	if err := tt.Click("清屏"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("Memory: 186.4M") {
		t.Error("清屏 left the old output on screen")
	}
	if term.mode != p09ModePrompt || len(term.lines) != 0 {
		t.Errorf("清屏 state: mode %d lines %d", term.mode, len(term.lines))
	}

	tt.Focus("安全终端输出")
	tt.Type("systemctl status pi-roam")
	if term.input != "systemctl status pi-roam" {
		t.Fatalf("typed input = %q", term.input)
	}
	if !tt.HasText("demo@local ~/app $ systemctl status pi-roam") {
		t.Errorf("typed input not shown: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if term.input != "" {
		t.Errorf("input after Enter = %q, want empty", term.input)
	}
	if !tt.HasText("   Memory: 186.4M") || !tt.HasText("   Active: active (running) since 14:12:08 CST") {
		t.Errorf("simulated status output missing: %q", tt.Texts())
	}
	if !tt.HasText("demo@local ~/app $ ") {
		t.Errorf("prompt not restored after command: %q", tt.Texts())
	}

	// Backspace edits only the in-memory prompt input.
	tt.Type("abc")
	tt.Key(0, ui.KeyBackspace)
	if term.input != "ab" {
		t.Errorf("after Backspace input = %q, want ab", term.input)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if term.input != "" {
		t.Errorf("after two more Backspace input = %q", term.input)
	}

	// Unknown commands only print a local notice, never execute anything.
	clear := len(term.lines)
	tt.Type("rm -rf /")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("本地演示：未执行该命令，不连接主机、不运行系统命令。") {
		t.Errorf("unknown command notice missing: %q", tt.Texts())
	}
	if len(term.lines) != clear+2 {
		t.Errorf("lines after unknown command = %d, want %d", len(term.lines), clear+2)
	}

	// help lists the simulated commands.
	tt.Type("help")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("本地演示终端：仅模拟面板与响应，不连接主机、不执行命令。") {
		t.Errorf("help text missing: %q", tt.Texts())
	}

	// IME composition shows a preedit only in the local prompt and commits
	// into the same buffer.
	tt.Compose("zhong", 5)
	if !tt.HasText("zhong") {
		t.Errorf("preedit not shown: %q", tt.Texts())
	}
	tt.Type("中")
	if term.input != "中" {
		t.Errorf("committed composition input = %q, want 中", term.input)
	}
	if term.preedit != "" {
		t.Errorf("preedit after commit = %q", term.preedit)
	}
	p09CheckClean(t, tt)
}

// TestP09PasswordMaskFixed checks that password mode never collects or
// echoes typed characters: the mask stays the fixed demo dots, no state
// field keeps the typed secret, and Enter only prints a simulated result.
func TestP09PasswordMaskFixed(t *testing.T) {
	a := NewApp()
	tt := p09TestPanel(a)
	t.Cleanup(tt.Close)
	st := p09StateOf(a)
	term := st.activeTerm()

	if err := tt.Click("安全终端输出"); err != nil {
		t.Fatal(err)
	}
	if term.mode != p09ModePassword {
		t.Fatal("initial terminal is not in the design's password state")
	}
	tt.Type("hunter2!")
	tt.Compose("secret", 6)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeySpace)
	if term.input != "" || term.preedit != "" {
		t.Errorf("password state stored input %q / preedit %q", term.input, term.preedit)
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, "hunter2") || strings.Contains(s, "secret") {
			t.Errorf("typed secret echoed in UI: %q", s)
		}
	}
	if !tt.HasExactText("[sudo] password for owner: ••••••••") {
		t.Errorf("password line changed: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEnter)
	if term.mode != p09ModePrompt {
		t.Errorf("mode after password Enter = %d, want prompt", term.mode)
	}
	if !tt.HasText("（本地演示：仅模拟重启响应，未连接主机或执行命令）") {
		t.Errorf("simulated restart result missing: %q", tt.Texts())
	}
	if !tt.HasExactText("[sudo] password for owner: ••••••••") {
		t.Errorf("committed password line is not the fixed mask: %q", tt.Texts())
	}
	// Nothing in the page state keeps any typed password characters.
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "hunter2") {
		t.Error("typed secret leaked into texts after Enter")
	}

	// Restarting the simulation again from the prompt returns to the mask.
	tt.Type("sudo systemctl restart pi-roam")
	tt.Key(0, ui.KeyEnter)
	if term.mode != p09ModePassword {
		t.Fatalf("restart command did not enter password mode: %d", term.mode)
	}
	if !tt.HasExactText("[sudo] password for owner: ••••••••") {
		t.Errorf("password prompt not shown: %q", tt.Texts())
	}
	tt.Type("my-real-password")
	if term.input != "" {
		t.Errorf("password text stored: %q", term.input)
	}
	p09CheckClean(t, tt)
}

// TestP09NewTerminalTabs checks 新建终端: local terminal tabs appear in the
// host slot, the new terminal starts at a fresh prompt, each terminal keeps
// its own output, and clicking a tab switches back.
func TestP09NewTerminalTabs(t *testing.T) {
	a := NewApp()
	tt := p09TestPanel(a)
	t.Cleanup(tt.Close)
	st := p09StateOf(a)

	if got := len(st.terms); got != 1 {
		t.Fatalf("initial terminals = %d, want 1", got)
	}
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	if len(st.terms) != 2 || st.active != 1 {
		t.Fatalf("after 新建终端: %d terminals, active %d", len(st.terms), st.active)
	}
	if !tt.HasText("local · zsh") || !tt.HasText("prod-srv · zsh") {
		t.Errorf("terminal tabs missing: %q", tt.Texts())
	}
	if tt.HasText("Memory: 186.4M") {
		t.Error("the new terminal shows the old terminal's output")
	}
	tt.Focus("安全终端输出")
	tt.Type("systemctl status pi-roam")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("   Memory: 186.4M") {
		t.Errorf("simulated output missing in the new terminal: %q", tt.Texts())
	}

	// Switch back to the original prod-srv terminal: its own screen returns
	// in the password state.
	if err := tt.Click("prod-srv · zsh"); err != nil {
		t.Fatal(err)
	}
	if st.active != 0 {
		t.Fatalf("active after tab click = %d, want 0", st.active)
	}
	if !tt.HasExactText("[sudo] password for owner: ••••••••") {
		t.Errorf("original terminal password line missing: %q", tt.Texts())
	}
	if len(st.terms[0].lines) != 8 || len(st.terms[1].lines) != 6 {
		t.Errorf("per-terminal line counts = %d / %d, want 8 / 6", len(st.terms[0].lines), len(st.terms[1].lines))
	}

	// A third terminal gets its own local label.
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	if len(st.terms) != 3 || !tt.HasText("local-2 · zsh") {
		t.Errorf("third terminal: %d terminals, texts %q", len(st.terms), tt.Texts())
	}
	p09CheckClean(t, tt)
}

// TestP09FullWindowExpandAndBrowser checks the full-window terminal overlay
// (全宽打开 / 退出全宽 / Esc) and switching to the browser preview (05).
func TestP09FullWindowExpandAndBrowser(t *testing.T) {
	a, tt := p09FullApp(t, 1440, 900)
	st := p09StateOf(a)

	// #62's shared tabs: the RoamBlocks 工程 Bot session tab and the 终端
	// tool tab are active on page 09, with all five tool tabs shown.
	if got := tabsActiveSession(9); got != SessionBotMain {
		t.Errorf("active session tab on 09 = %q, want %q", got, SessionBotMain)
	}
	if got := tabsActiveTool(9); got != PaneTerminal {
		t.Errorf("active tool tab on 09 = %q, want %q", got, PaneTerminal)
	}
	for _, tab := range []string{"看板", "历史", "浏览器", "终端", "文件"} {
		if _, ok := tt.Find(tab); !ok {
			t.Errorf("right-card tool tab %q missing at 1440", tab)
		}
	}
	if !tt.Checked("终端") {
		t.Error("the 终端 tool tab is not selected on page 09")
	}

	if err := tt.Click("全宽打开"); err != nil {
		t.Fatalf("click 全宽打开: %v", err)
	}
	if !st.expanded.Peek() {
		t.Fatal("全宽打开 did not open the overlay")
	}
	for _, want := range []string{
		"独立安全终端 · 本地演示",
		"退出全宽",
		"Memory: 186.4M",
		"[sudo] password for owner: ••••••••",
		"切至内置浏览器 ⌘B",
	} {
		if !tt.HasText(want) {
			t.Errorf("expanded overlay missing %q", want)
		}
	}
	if err := tt.Click("退出全宽"); err != nil {
		t.Fatalf("click 退出全宽: %v", err)
	}
	if st.expanded.Peek() || tt.HasText("独立安全终端 · 本地演示") {
		t.Errorf("退出全宽 did not close the overlay (expanded %v)", st.expanded.Peek())
	}

	// Esc also leaves the overlay.
	if err := tt.Click("全宽打开"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if st.expanded.Peek() {
		t.Error("Esc did not close the expanded terminal")
	}

	// #62's 浏览器 tool tab switches to page 05; Back returns to 09.
	if err := tt.Click("浏览器"); err != nil {
		t.Fatalf("click 浏览器 tool tab: %v", err)
	}
	if got := a.Page(); got != 5 {
		t.Errorf("page after 浏览器 tool tab = %d, want 5", got)
	}
	a.Back()
	tt.Frame()
	if got := a.Page(); got != 9 {
		t.Fatalf("page after Back = %d, want 9", got)
	}

	// The page's own browser chip switches to page 05 and keeps Demo's
	// session/pane selection in step with #62.
	if err := tt.Click("切至内置浏览器 ⌘B"); err != nil {
		t.Fatalf("click browser chip: %v", err)
	}
	if got := a.Page(); got != 5 {
		t.Errorf("page after browser chip = %d, want 5", got)
	}
	if sess := a.Demo().Session(SessionBotMain); sess == nil || sess.PaneTab != PaneBrowser {
		t.Errorf("bot-main pane after browser switch = %+v", sess)
	}
	p09CheckClean(t, tt)
}

// TestP09CtrlBSwitchesToBrowser checks the page-scoped Ctrl+B shortcut
// (the design's ⌘B on Windows).
func TestP09CtrlBSwitchesToBrowser(t *testing.T) {
	a, tt := p09FullApp(t, 1440, 900)
	tt.Key(ui.Cmd, ui.KeyB)
	if got := a.Page(); got != 5 {
		t.Errorf("page after Ctrl+B = %d, want 5", got)
	}
}

// TestP09Narrow390Flow checks the 390×844 flow: from the chat column into
// the local terminal overlay (the shell hides the right card at ≤768px),
// the synthetic output, the fixed password mask, and switching back to the
// browser preview #05.
func TestP09Narrow390Flow(t *testing.T) {
	a, tt := p09FullApp(t, 390, 844)
	st := p09StateOf(a)

	if tt.HasText("Memory: 186.4M") {
		t.Fatal("the right panel should not show at 390 width")
	}
	if !tt.HasText("帮我重启一下服务，应该要输 sudo 密码。") {
		t.Errorf("narrow chat missing the seed message: %q", tt.Texts())
	}
	if !tt.HasText("打开安全终端") {
		t.Fatalf("narrow chat missing the terminal entry: %q", tt.Texts())
	}
	if err := tt.Click("打开安全终端"); err != nil {
		t.Fatalf("click 打开安全终端 at 390: %v", err)
	}
	if !st.expanded.Peek() {
		t.Fatal("narrow entry did not open the terminal overlay")
	}
	for _, want := range []string{
		"独立安全终端 · 本地演示",
		"退出全宽",
		"prod-srv · zsh",
		"Memory: 186.4M",
		"[sudo] password for owner: ••••••••",
		"切至内置浏览器 ⌘B",
	} {
		if !tt.HasText(want) {
			t.Errorf("390 overlay missing %q; texts %q", want, tt.Texts())
		}
	}
	chip, ok := tt.Find("切至内置浏览器 ⌘B")
	if !ok {
		t.Fatal("browser chip not found at 390")
	}
	if chip.X < 0 || chip.X+chip.W > 390 {
		t.Errorf("browser chip outside 390 width: %+v", chip)
	}

	// Typing in the synthetic terminal never stores password characters,
	// even at the narrow layout.
	if err := tt.Click("安全终端输出"); err != nil {
		t.Fatal(err)
	}
	tt.Type("narrow-secret")
	if p09StateOf(a).activeTerm().input != "" {
		t.Error("narrow terminal stored password input")
	}
	if tt.HasText("narrow-secret") {
		t.Error("narrow terminal echoed password input")
	}

	// Back to the built-in browser preview (#05).
	if err := tt.Click("切至内置浏览器 ⌘B"); err != nil {
		t.Fatalf("click browser chip in 390 overlay: %v", err)
	}
	if got := a.Page(); got != 5 {
		t.Errorf("page after narrow browser switch = %d, want 5", got)
	}
	if st.expanded.Peek() || tt.HasText("独立安全终端 · 本地演示") {
		t.Errorf("overlay stayed open after switching to 05 (expanded %v)", st.expanded.Peek())
	}
	// Back returns to page 09's chat with its narrow entry, overlay closed.
	a.Back()
	tt.Frame()
	if got := a.Page(); got != 9 {
		t.Fatalf("page after Back = %d, want 9", got)
	}
	if !tt.HasText("打开安全终端") || tt.HasText("独立安全终端 · 本地演示") {
		t.Errorf("after Back page 09 state wrong: expanded %v", st.expanded.Peek())
	}
}

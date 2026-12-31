package main

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func testerFor(t *testing.T, a *App, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.View, width, height)
	t.Cleanup(tt.Close)
	return tt
}

func checkViewClean(t *testing.T, tt *ui.Tester) {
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

func expectPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected a panic", name)
		}
	}()
	fn()
}

func countText(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

func TestPlaceholder(t *testing.T) {
	a := newApp(newRouteTable())
	if got := a.Page(); got != 1 {
		t.Fatalf("new app page = %d, want 1", got)
	}
	tt := testerFor(t, a, 1000, 800)
	for _, want := range []string{
		"Mio", "原生桌面端 · 基础骨架", "01 / 18", "01 · Mio 主聊天",
		"本页尚未接入。", "打开页面选择  Ctrl+K", "返回上一页",
		"已注册 0 / 18", "全部页面",
	} {
		if !tt.HasText(want) {
			t.Errorf("placeholder missing %q; texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)
}

func TestGoToAndBack(t *testing.T) {
	a := newApp(newRouteTable())
	tt := testerFor(t, a, 1000, 800)

	a.GoTo(2)
	tt.Frame()
	if a.Page() != 2 || !tt.HasText("02 · 统筹会话与历史") {
		t.Fatalf("after GoTo(2): page %d, texts %q", a.Page(), tt.Texts())
	}
	a.GoTo(18)
	tt.Frame()
	if a.Page() != 18 || !tt.HasText("18 · 窄窗口") {
		t.Fatalf("after GoTo(18): page %d, texts %q", a.Page(), tt.Texts())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 2 {
		t.Fatalf("first Back: page %d, want 2", a.Page())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("second Back: page %d, want 1", a.Page())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("Back with empty history: page %d, want 1", a.Page())
	}
	a.GoTo(0)
	a.GoTo(19)
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("invalid GoTo changed page to %d", a.Page())
	}
	checkViewClean(t, tt)
}

func TestPlaceholderButtons(t *testing.T) {
	a := newApp(newRouteTable())
	tt := testerFor(t, a, 1000, 1000)

	label := pageButtonLabel(a, 5)
	if err := tt.Click(label); err != nil {
		t.Fatalf("click directory button %q: %v", label, err)
	}
	if a.Page() != 5 || !tt.HasText("05 · 内置浏览器与终端入口") {
		t.Fatalf("after directory click: page %d, texts %q", a.Page(), tt.Texts())
	}
	if len(a.history) != 1 || a.history[0] != 1 {
		t.Fatalf("history after GoTo(5) = %v, want [1]", a.history)
	}
	if info, ok := tt.AccessNamed("返回上一页"); !ok || info.Disabled {
		t.Fatalf("back button with history: ok=%v info=%+v", ok, info)
	}
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatalf("click back: %v", err)
	}
	if a.Page() != 1 || len(a.history) != 0 || !tt.HasText("01 · Mio 主聊天") {
		t.Fatalf("after back click: page %d history %v texts %q", a.Page(), a.history, tt.Texts())
	}
	// With no history the back button reports disabled through the
	// accessibility tree. Tester.Click still delivers the press, so check the
	// disabled semantics and that the route and history have no side effects.
	info, ok := tt.AccessNamed("返回上一页")
	if !ok || !info.Disabled {
		t.Fatalf("back button without history: ok=%v disabled=%v", ok, info.Disabled)
	}
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatalf("click disabled back: %v", err)
	}
	if a.Page() != 1 || len(a.history) != 0 || a.canBack.Peek() || tt.Focused("返回上一页") {
		t.Errorf("disabled back had side effects: page %d history %v canBack %v focused %v",
			a.Page(), a.history, a.canBack.Peek(), tt.Focused("返回上一页"))
	}
	checkViewClean(t, tt)
}

func TestRegisteredPage(t *testing.T) {
	r := newRouteTable()
	r.pages[7] = pageDef{id: 7, title: "自定义设置页", draw: func(a *App) {
		ui.Column().Children(func() { ui.Text("自定义设置内容") })
	}}
	a := newApp(r)
	tt := testerFor(t, a, 800, 600)
	a.GoTo(7)
	tt.Frame()
	if a.Page() != 7 || !tt.HasText("自定义设置内容") {
		t.Fatalf("registered page not shown: page %d, texts %q", a.Page(), tt.Texts())
	}
	if tt.HasText("本页尚未接入。") {
		t.Errorf("registered page still shows the placeholder")
	}
	if got := a.pageTitle(7); got != "自定义设置页" {
		t.Errorf("pageTitle(7) = %q", got)
	}
	a.GoTo(8)
	tt.Frame()
	if !tt.HasText("08 · 系统浮层") || !tt.HasText("本页尚未接入。") {
		t.Errorf("unregistered page 08 did not show the placeholder: %q", tt.Texts())
	}
	checkViewClean(t, tt)
}

func TestBuiltinPagePicker(t *testing.T) {
	a := newApp(newRouteTable())
	tt := testerFor(t, a, 1000, 800)

	tt.Key(ui.Cmd, ui.KeyK)
	if !tt.HasText("前往页面") {
		t.Fatalf("Ctrl+K did not open the page picker: %q", tt.Texts())
	}
	label := pageButtonLabel(a, 5)
	if err := tt.Click(label); err != nil {
		t.Fatalf("click picker button %q: %v", label, err)
	}
	if a.Page() != 5 {
		t.Fatalf("picker click left page at %d, want 5", a.Page())
	}
	if tt.HasText("前往页面") {
		t.Errorf("page picker stayed open after choosing a page")
	}
	if !tt.HasText("05 · 内置浏览器与终端入口") {
		t.Errorf("page 05 placeholder missing: %q", tt.Texts())
	}

	a.Back()
	tt.Frame()
	if a.Page() != 1 {
		t.Fatalf("Back after picker = %d, want 1", a.Page())
	}

	// The placeholder's button uses the same entry.
	if err := tt.Click("打开页面选择  Ctrl+K"); err != nil {
		t.Fatalf("click page picker button: %v", err)
	}
	if !tt.HasText("前往页面") {
		t.Fatalf("placeholder picker button did not open the picker")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("前往页面") || a.Page() != 1 {
		t.Errorf("Escape did not close the picker: page %d, texts %q", a.Page(), tt.Texts())
	}

	// Ctrl+K toggles the picker closed while it is open.
	tt.Key(ui.Cmd, ui.KeyK)
	if !tt.HasText("前往页面") {
		t.Fatalf("Ctrl+K did not reopen the picker")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if tt.HasText("前往页面") {
		t.Errorf("Ctrl+K did not close the open picker")
	}
	checkViewClean(t, tt)
}

func TestCtrlKWithOverlaysPage(t *testing.T) {
	r := newRouteTable()
	r.pages[1] = pageDef{id: 1, title: "主聊天", draw: func(a *App) {
		ui.Column().Children(func() { ui.Text("主聊天内容") })
	}}
	r.pages[8] = pageDef{id: 8, title: "系统浮层", draw: func(a *App) {
		ui.Column().Children(func() { ui.Text("系统浮层内容") })
	}}

	a := newApp(r)
	tt := testerFor(t, a, 1000, 800)
	tt.Key(ui.Cmd, ui.KeyK)
	if a.Page() != 1 || !tt.HasText("主聊天内容") {
		t.Fatalf("Ctrl+K with page 08 registered: page %d, texts %q", a.Page(), tt.Texts())
	}
	if _, ok := tt.Find("命令面板"); !ok {
		t.Errorf("Ctrl+K did not open the in-place command palette")
	}
	if !tt.Focused(p08SearchLabel) {
		t.Errorf("Ctrl+K did not focus the command search")
	}
	if tt.HasText("前往页面") {
		t.Errorf("built-in picker opened even though page 08 is registered")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if a.Page() != 1 || !tt.HasText("主聊天内容") {
		t.Fatalf("Ctrl+K did not close the in-place palette: page %d, texts %q", a.Page(), tt.Texts())
	}
	if _, ok := tt.Find("命令面板"); ok {
		t.Errorf("command palette stayed open after Ctrl+K")
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("Back after closing the palette went to %d, want 1", a.Page())
	}

	// Started directly on 08 (-page 8): no history, Ctrl+K still returns to 1
	// without leaving 08 in history.
	b := newApp(r)
	b.startAt(8)
	tb := testerFor(t, b, 1000, 800)
	if b.Page() != 8 || !tb.HasText("系统浮层内容") {
		t.Fatalf("startAt(8): page %d, texts %q", b.Page(), tb.Texts())
	}
	tb.Key(ui.Cmd, ui.KeyK)
	if b.Page() != 1 || !tb.HasText("主聊天内容") {
		t.Fatalf("Ctrl+K from -page 8: page %d, texts %q", b.Page(), tb.Texts())
	}
	b.Back()
	tb.Frame()
	if b.Page() != 1 {
		t.Errorf("Back after closing started-on-08 went to %d, want 1", b.Page())
	}
	tb.Key(ui.Cmd, ui.KeyK)
	if b.Page() != 1 {
		t.Errorf("Ctrl+K from page 1 with 08 registered changed page to %d, want 1", b.Page())
	}
	if _, ok := tb.Find("命令面板"); !ok {
		t.Errorf("Ctrl+K from page 1 did not open the in-place palette")
	}
	tb.Key(ui.Cmd, ui.KeyK)
	tb.Frame()
	// The placeholder's button uses the same in-place entry.
	b.GoTo(2)
	tb.Frame()
	if b.Page() != 2 {
		t.Fatalf("GoTo(2): page %d", b.Page())
	}
	if err := tb.Click("打开页面选择  Ctrl+K"); err != nil {
		t.Fatalf("click palette entry on unregistered page: %v", err)
	}
	if b.Page() != 2 {
		t.Errorf("picker entry with 08 registered changed page to %d, want 2", b.Page())
	}
	if _, ok := tb.Find("命令面板"); !ok {
		t.Errorf("picker entry with 08 registered did not open the in-place palette")
	}
	if tb.HasText("前往页面") {
		t.Errorf("built-in picker opened even though page 08 is registered")
	}
	tb.Key(ui.Cmd, ui.KeyK)
	tb.Frame()
	checkViewClean(t, tb)
}

func TestShellFollowsPage(t *testing.T) {
	r := newRouteTable()
	r.shell = func(a *App, next func()) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() { ui.Textf("外壳页 %d", a.Page()) })
			next()
		})
	}
	a := newApp(r)
	tt := testerFor(t, a, 1000, 900)

	if !tt.HasText("外壳页 1") || !tt.HasText("01 · Mio 主聊天") {
		t.Fatalf("initial shell/page: %q", tt.Texts())
	}
	a.GoTo(7)
	tt.Frame()
	if !tt.HasText("外壳页 7") || tt.HasText("外壳页 1") || !tt.HasText("07 · 设置 · 角色与推理") {
		t.Fatalf("after GoTo(7): %q", tt.Texts())
	}
	a.GoTo(18)
	tt.Frame()
	if !tt.HasText("外壳页 18") || !tt.HasText("18 · 窄窗口") {
		t.Fatalf("after GoTo(18): %q", tt.Texts())
	}
	a.Back()
	tt.Frame()
	if !tt.HasText("外壳页 7") || !tt.HasText("07 · 设置 · 角色与推理") {
		t.Fatalf("after Back to 7: %q", tt.Texts())
	}
	a.Back()
	tt.Frame()
	if !tt.HasText("外壳页 1") || !tt.HasText("01 · Mio 主聊天") {
		t.Fatalf("after Back to 1: %q", tt.Texts())
	}
	a.Back()
	tt.Frame()
	if !tt.HasText("外壳页 1") {
		t.Errorf("Back with empty history changed shell: %q", tt.Texts())
	}
	checkViewClean(t, tt)
}

func TestPanelsAndDrawPage(t *testing.T) {
	r := newRouteTable()
	r.pages[1] = pageDef{id: 1, title: "主聊天", draw: func(a *App) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Text("背景主聊天")
		})
	}}
	r.pages[8] = pageDef{id: 8, title: "系统浮层", draw: func(a *App) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.DrawPage(1)
			ui.Text("浮层内容")
		})
	}}
	r.pages[9] = pageDef{id: 9, title: "空页背景", draw: func(a *App) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.DrawPage(3)
		})
	}}
	r.panels[8] = func(a *App) { ui.Text("面板内容") }
	r.shell = func(a *App, next func()) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				ui.Text("外壳标记")
				next()
			})
			ui.Show(func() bool { return a.HasPanel() }, func() {
				ui.Column().Style(s.Width(220)).Children(func() {
					ui.Text("面板容器")
					a.DrawPanel()
				})
			})
		})
	}
	a := newApp(r)
	tt := testerFor(t, a, 1000, 800)

	if a.HasPanel() {
		t.Errorf("page 1 reports a panel")
	}
	if tt.HasText("面板容器") || tt.HasText("面板内容") {
		t.Errorf("page 1 shows a panel: %q", tt.Texts())
	}
	a.GoTo(8)
	tt.Frame()
	if !a.HasPanel() {
		t.Errorf("page 8 reports no panel")
	}
	for _, want := range []string{"外壳标记", "背景主聊天", "浮层内容", "面板容器", "面板内容"} {
		if !tt.HasText(want) {
			t.Errorf("page 8 missing %q: %q", want, tt.Texts())
		}
	}
	if got := countText(tt.Texts(), "外壳标记"); got != 1 {
		t.Errorf("shell drawn %d times on page 08, want 1 (DrawPage must not redraw the shell)", got)
	}
	if a.Page() != 8 {
		t.Errorf("DrawPage changed the current page to %d", a.Page())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 || tt.HasText("面板内容") || !tt.HasText("背景主聊天") {
		t.Errorf("after Back: page %d, texts %q", a.Page(), tt.Texts())
	}

	// DrawPage on an unregistered page draws its placeholder content without
	// changing route or history.
	a.GoTo(9)
	tt.Frame()
	if !tt.HasText("03 · 独立审查与热更新确认") || !tt.HasText("本页尚未接入。") {
		t.Errorf("DrawPage placeholder missing on page 09: %q", tt.Texts())
	}
	if a.Page() != 9 {
		t.Errorf("DrawPage placeholder changed the current page to %d", a.Page())
	}
	a.Back()
	tt.Frame()
	if a.Page() != 1 {
		t.Errorf("Back from 09 went to %d, want 1", a.Page())
	}
	checkViewClean(t, tt)
}

func TestLocal(t *testing.T) {
	a := newApp(newRouteTable())
	calls := 0
	type state struct{ N int }
	v := a.Local("demo", func() any {
		calls++
		return &state{N: 1}
	})
	if calls != 1 {
		t.Fatalf("init called %d times", calls)
	}
	s, ok := v.(*state)
	if !ok || s.N != 1 {
		t.Fatalf("Local returned %#v", v)
	}
	again := a.Local("demo", func() any {
		calls++
		return &state{N: 2}
	})
	if again != v || calls != 1 {
		t.Errorf("second Local call = %#v, init calls %d", again, calls)
	}
	if got := a.Local("nil", func() any { calls++; return nil }); got != nil {
		t.Errorf("nil Local = %#v", got)
	}
	if got := a.Local("nil", func() any { calls++; return "x" }); got != nil {
		t.Errorf("cached nil Local = %#v", got)
	}
	if calls != 2 {
		t.Errorf("nil init calls counted %d, want 2", calls)
	}
	b := newApp(newRouteTable())
	if got := b.Local("demo", func() any { return "other" }); got != "other" {
		t.Errorf("another App Local = %#v, want other", got)
	}
	expectPanic(t, "Local empty key", func() { a.Local("", func() any { return nil }) })
}

func TestFallbackPageTitles(t *testing.T) {
	a := newApp(newRouteTable())
	want := map[int]string{
		2:  "统筹会话与历史",
		3:  "独立审查与热更新确认",
		5:  "内置浏览器与终端入口",
		18: "窄窗口",
	}
	for id, title := range want {
		if got := a.pageTitle(id); got != title {
			t.Errorf("pageTitle(%d) = %q, want %q", id, got, title)
		}
	}
	for id := 1; id <= PageCount; id++ {
		if desktopPageTitles[id] == "" {
			t.Errorf("fallback title %d is empty", id)
		}
	}
	if got := a.pageTitle(99); got != "页面 99" {
		t.Errorf("pageTitle(99) = %q", got)
	}
}

func TestRegisterGlobalPageAndPanel(t *testing.T) {
	pageID := 9101
	dupID := 9102
	panelID := 9103
	cleanup := func() {
		desktopRegistryMu.Lock()
		delete(desktopRegistry.pages, pageID)
		delete(desktopRegistry.pages, dupID)
		delete(desktopRegistry.pages, panelID)
		delete(desktopRegistry.panels, pageID)
		delete(desktopRegistry.panels, dupID)
		delete(desktopRegistry.panels, panelID)
		desktopRegistryMu.Unlock()
	}
	cleanup()
	t.Cleanup(cleanup)

	registerPage(pageID, "注册测试页", func(a *App) {
		ui.Column().Children(func() { ui.Text("注册测试内容") })
	})
	registerPanel(pageID, func(a *App) { ui.Text("注册测试面板") })

	a := NewApp()
	if got := a.pageTitle(pageID); got != "注册测试页" {
		t.Errorf("registered title = %q", got)
	}
	a.startAt(pageID)
	tt := testerFor(t, a, 800, 600)
	if a.Page() != pageID || !tt.HasText("注册测试内容") {
		t.Fatalf("global registered page not shown: page %d, texts %q", a.Page(), tt.Texts())
	}
	if !a.HasPanel() {
		t.Errorf("global registered panel not reported on its page")
	}
	if a.pageTitle(pageID) == "" || !strings.Contains(a.pageTitle(pageID), "注册") {
		t.Errorf("page title %q", a.pageTitle(pageID))
	}

	registerPage(dupID, "重复页", func(a *App) {})
	expectPanic(t, "duplicate page", func() {
		registerPage(dupID, "再次注册", func(a *App) {})
	})
	registerPanel(dupID, func(a *App) {})
	expectPanic(t, "duplicate panel", func() {
		registerPanel(dupID, func(a *App) {})
	})

	expectPanic(t, "page id zero", func() { registerPage(0, "x", func(a *App) {}) })
	expectPanic(t, "empty page title", func() { registerPage(9998, "", func(a *App) {}) })
	expectPanic(t, "nil page draw", func() { registerPage(9998, "x", nil) })
	expectPanic(t, "panel id zero", func() { registerPanel(0, func(a *App) {}) })
	expectPanic(t, "nil panel draw", func() { registerPanel(9998, nil) })
	expectPanic(t, "nil shell", func() { registerShell(nil) })

	// The registered page can be reached from outside 1..18, while unknown ids
	// are still ignored.
	b := newApp(newRouteTable())
	if b.validTarget(pageID) {
		t.Errorf("isolated app accepts unregistered page %d", pageID)
	}
	if b.validTarget(19) {
		t.Errorf("isolated app accepts unregistered page 19")
	}
	if !b.validTarget(18) || !b.validTarget(1) {
		t.Errorf("1..18 must always be valid targets")
	}
}

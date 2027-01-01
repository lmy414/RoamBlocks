package main

import (
	"fmt"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PageCount is the number of pages in the Mio desktop design (01..18).
const PageCount = 18

const (
	// defaultPage is the page a new App starts on: 01 Mio main chat.
	defaultPage = 1
	// overlaysPage is the page that owns the system overlays (Ctrl+K, notices).
	overlaysPage = 8
)

// pageDef is one page registered by a page file's init.
type pageDef struct {
	id    int
	title string
	draw  func(*App)
}

// routeTable is the set of pages, page panels and the optional shell an App
// draws. NewApp snapshots the package registry, so an App sees every page
// registered before it was made.
type routeTable struct {
	pages          map[int]pageDef
	panels         map[int]func(*App)
	livePages      map[int]func(*App)
	livePanels     map[string]func(*App)
	livePagePanels map[int]func(*App)
	shell          func(*App, func())
}

func newRouteTable() routeTable {
	return routeTable{
		pages:          map[int]pageDef{},
		panels:         map[int]func(*App){},
		livePages:      map[int]func(*App){},
		livePanels:     map[string]func(*App){},
		livePagePanels: map[int]func(*App){},
	}
}

func (r routeTable) clone() routeTable {
	out := newRouteTable()
	for id, p := range r.pages {
		out.pages[id] = p
	}
	for id, draw := range r.panels {
		out.panels[id] = draw
	}
	for id, draw := range r.livePages {
		out.livePages[id] = draw
	}
	for tab, draw := range r.livePanels {
		out.livePanels[tab] = draw
	}
	for id, draw := range r.livePagePanels {
		out.livePagePanels[id] = draw
	}
	out.shell = r.shell
	return out
}

var (
	desktopRegistryMu sync.RWMutex
	desktopRegistry   = newRouteTable()
)

// registerPage registers page id with its title and draw function. Page files
// call it from init; NewApp snapshots the registry. Registering the same id
// twice, or with an empty title or nil draw, panics so integration conflicts
// show up immediately.
func registerPage(id int, title string, draw func(*App)) {
	if id <= 0 {
		panic(fmt.Sprintf("desktop: page id %d must be positive", id))
	}
	if title == "" {
		panic(fmt.Sprintf("desktop: page %d title is empty", id))
	}
	if draw == nil {
		panic(fmt.Sprintf("desktop: page %d draw is nil", id))
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if _, exists := desktopRegistry.pages[id]; exists {
		panic(fmt.Sprintf("desktop: page %d is already registered", id))
	}
	desktopRegistry.pages[id] = pageDef{id: id, title: title, draw: draw}
}

// registerPanel registers the secondary panel of page id. The shell or the
// page draws it with App.HasPanel and App.DrawPanel. Registering the same id
// twice, or with a nil draw, panics.
func registerPanel(id int, draw func(*App)) {
	if id <= 0 {
		panic(fmt.Sprintf("desktop: panel page id %d must be positive", id))
	}
	if draw == nil {
		panic(fmt.Sprintf("desktop: panel %d draw is nil", id))
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if _, exists := desktopRegistry.panels[id]; exists {
		panic(fmt.Sprintf("desktop: panel %d is already registered", id))
	}
	desktopRegistry.panels[id] = draw
}

// livePanelKey normalizes a right-panel tab identifier (either a Pane* constant
// or its Chinese display label) to the canonical Pane* key.
func livePanelKey(tab string) string {
	switch tab {
	case PaneBoard, "看板":
		return PaneBoard
	case PaneHistory, "历史":
		return PaneHistory
	case PaneBrowser, "浏览器":
		return PaneBrowser
	case PaneTerminal, "终端":
		return PaneTerminal
	case PaneFiles, "文件":
		return PaneFiles
	default:
		return tab
	}
}

// registerLivePage registers the live-mode draw function for page id. Sibling
// wiring issues call it from init; live mode never falls back to Demo pages.
func registerLivePage(page int, draw func(*App)) {
	if page <= 0 {
		panic(fmt.Sprintf("desktop: live page id %d must be positive", page))
	}
	if draw == nil {
		panic(fmt.Sprintf("desktop: live page %d draw is nil", page))
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if _, exists := desktopRegistry.livePages[page]; exists {
		panic(fmt.Sprintf("desktop: live page %d is already registered", page))
	}
	desktopRegistry.livePages[page] = draw
}

// registerLivePanel registers the live-mode right-panel draw function for tab
// (e.g. PaneBoard/PaneHistory/PaneBrowser/PaneTerminal/PaneFiles or Chinese
// label). Live mode never falls back to Demo panels.
func registerLivePanel(tab string, draw func(*App)) {
	key := livePanelKey(tab)
	if key == "" {
		panic("desktop: live panel tab is empty")
	}
	if draw == nil {
		panic(fmt.Sprintf("desktop: live panel %q draw is nil", key))
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if _, exists := desktopRegistry.livePanels[key]; exists {
		panic(fmt.Sprintf("desktop: live panel %q is already registered", key))
	}
	desktopRegistry.livePanels[key] = draw
}

// registerLivePagePanel registers the live-mode right-panel draw function for
// a self-titled page (such as page 14) that does not use the shared tool tabs.
func registerLivePagePanel(page int, draw func(*App)) {
	if page <= 0 {
		panic(fmt.Sprintf("desktop: live page panel id %d must be positive", page))
	}
	if draw == nil {
		panic(fmt.Sprintf("desktop: live page panel %d draw is nil", page))
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if _, exists := desktopRegistry.livePagePanels[page]; exists {
		panic(fmt.Sprintf("desktop: live page panel %d is already registered", page))
	}
	desktopRegistry.livePagePanels[page] = draw
}

// registerShell registers the optional app shell that wraps every page: shell
// receives the app and next, and calls next where the current page content
// belongs. The next function binds the page to a Dynamic group, so switching
// pages remakes the page content without rebuilding the shell. Registering a
// shell twice, or with nil, panics.
func registerShell(shell func(*App, func())) {
	if shell == nil {
		panic("desktop: shell is nil")
	}
	desktopRegistryMu.Lock()
	defer desktopRegistryMu.Unlock()
	if desktopRegistry.shell != nil {
		panic("desktop: shell is already registered")
	}
	desktopRegistry.shell = shell
}

// App is one Mio desktop window: its page route, history, per-page panel and
// per-app state cache. All methods run on the main thread.
type App struct {
	routes  routeTable
	page    *ui.Signal[int]
	palette *ui.Signal[bool]
	canBack *ui.Signal[bool]
	history []int
	locals  map[string]any
}

// NewApp returns an App with a snapshot of the routes registered so far. It
// starts on page 01 with no history.
func NewApp() *App {
	desktopRegistryMu.RLock()
	routes := desktopRegistry.clone()
	desktopRegistryMu.RUnlock()
	a := newApp(routes)
	// 共享连接模块在 App 创建时初始化一次，工作台扩展随 #130 存储挂载与读取。
	_ = connectionStoreFor(a)
	// #147 快捷键扩展在 App 创建时注册一次，重启恢复与退出 Flush 跟随工作台存储。
	_ = shortcutStoreFor(a)
	// 节点与监听服务（#142）同样在首次初始化时注册一次工作台扩展。
	_ = p16StateOf(a)
	return a
}

func newApp(routes routeTable) *App {
	return &App{
		routes:  routes,
		page:    ui.NewSignal(defaultPage),
		palette: ui.NewSignal(false),
		canBack: ui.NewSignal(false),
		locals:  map[string]any{},
	}
}

// View makes the window's native interface: the optional shell around the
// current page, the page itself (or its placeholder), and the built-in page
// picker while it is open. Pass it to ui.View.
func (a *App) View() {
	st := appearanceFor(a)
	appearanceSetActive(st)
	// #140: 先恢复交办场景扩展再绘制任何页面，重启后不打开交办弹层也能在
	// 聊天右栏与任务操作里读取绑定并同步进度。恢复只读存档，不重放事件。
	_ = delegateSceneFor(a)
	shortcutBind(a, shortcutActionOpenPalette, a.openPalette)
	shortcutBind(a, shortcutActionToggleBrowser, func() { shortcutToggleBrowser(a) })
	shortcutBind(a, shortcutActionNewBot, func() { shortcutRunCommand(a, "cmd:new-bot") })
	shortcutBind(a, shortcutActionOpenSettings, func() { shortcutRunCommand(a, "cmd:settings") })
	c := ui.Current()
	// Keep the window itself following the system appearance so the system
	// mode can read its dark flag; the app theme is applied by the Themed
	// wrapper below and the shell per page.
	applySystemThemes(c, st)

	ui.DynamicOnFunc(func() appearanceKey {
		var rev uint64
		if st != nil && st.rev != nil {
			rev = st.rev.Get()
		}
		dark := false
		if st != nil && st.Theme() == appearanceThemeSystem {
			dark = c.Theme().Dark
		}
		return appearanceKey{rev: rev, systemDark: dark}
	}, func(key appearanceKey) {
		appearanceSetActive(st)
		applyAppearanceWindow(a, st, key)
		drawCurrent := func() {
			ui.Dynamic(func() {
				a.drawPageContent(a.page.Get())
			})
		}
		ui.Themed(appearanceRootTheme(st)).Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background),
		)).Children(func() {
			if a.routes.shell != nil {
				a.routes.shell(a, drawCurrent)
			} else {
				drawCurrent()
			}
			a.drawPalette()
		})
	}, func(x, y appearanceKey) bool { return x == y })
}

// Page returns the page the app shows. In a binding, such as a shell's
// ui.Dynamic, it reads the page signal so the shell follows route changes;
// event handlers that act on the current page may use the unexported signal
// with Peek.
func (a *App) Page() int { return a.page.Get() }

// GoTo shows page. Targets 1..18 may be shown even when no page is registered
// yet (the placeholder gives a usable entry); any other id must be registered.
// Changing page pushes the old page on the back history. Unknown targets are
// ignored.
func (a *App) GoTo(page int) {
	a.goToPage(page, true)
}

// goToPage is the shared page navigation. sample applies the page's design
// sample session/pane/nav (for -page, Ctrl+K page numbers and direct GoTo);
// session activation passes false to keep the target session's remembered
// right-pane tool (#127).
func (a *App) goToPage(page int, sample bool) {
	if !a.validTarget(page) {
		return
	}
	a.palette.Set(false)
	cur := a.page.Peek()
	if page == cur {
		return
	}
	if sample && liveFor(a) == nil {
		workspaceSyncSample(a, page)
	}
	a.history = append(a.history, cur)
	a.canBack.Set(true)
	a.page.Set(page)
}

// Back returns to the page shown before the current one. With no history it
// does nothing.
func (a *App) Back() {
	a.palette.Set(false)
	if len(a.history) == 0 {
		return
	}
	last := len(a.history) - 1
	prev := a.history[last]
	a.history = a.history[:last]
	a.canBack.Set(len(a.history) > 0)
	// Back restores the previous page's conversation without reapplying
	// single-page sample defaults (#127), so returning from the palette or
	// another page keeps that session's remembered tool and draft.
	if liveFor(a) == nil {
		workspaceSyncSessionForPage(a, prev)
	}
	a.page.Set(prev)
}

// Local returns the value cached in this App under key. The first call runs
// init, stores its result (even nil) and returns it; later calls return the
// stored value. Pages use it for their demo state and signals, so every App
// (and every test) gets its own.
func (a *App) Local(key string, init func() any) any {
	if key == "" {
		panic("desktop: Local key is empty")
	}
	if v, ok := a.locals[key]; ok {
		return v
	}
	var v any
	if init != nil {
		v = init()
	}
	a.locals[key] = v
	return v
}

// HasPanel reports whether the current page registered a panel. Called inside
// a binding (for example ui.Show) it follows the page signal.
func (a *App) HasPanel() bool {
	page := a.page.Get()
	if liveFor(a) != nil {
		return shellPageHasTools(page) || a.routes.livePagePanels[page] != nil
	}
	_, ok := a.routes.panels[page]
	return ok
}

// DrawPanel draws the right-pane body for the current page into the current
// parent. Tool pages (#127) reuse the panel of the active tool 01/02/05/09/10
// instead of the fixed page panel, so switching tools works on any tool page;
// self-titled pages keep their own panel. It does nothing when the current
// page has no right pane.
func (a *App) DrawPanel() {
	page := a.page.Peek()
	if lc := liveFor(a); lc != nil {
		if !shellPageHasTools(page) {
			if draw, ok := a.routes.livePagePanels[page]; ok {
				draw(a)
				return
			}
			return
		}
		tab := livePanelKey(lc.ActivePanelTab())
		if draw, ok := a.routes.livePanels[tab]; ok {
			draw(a)
			return
		}
		a.drawLiveUnwiredPanel(tab)
		return
	}
	if panelPage := workspacePanelPageNow(a, page); panelPage != 0 {
		if draw, ok := a.routes.panels[panelPage]; ok {
			draw(a)
			return
		}
	}
	if draw, ok := a.routes.panels[page]; ok {
		draw(a)
	}
}

// DrawPage draws the content of page without the shell, without changing the
// current page or the history, for page 08 to place another page behind its
// overlays. An unregistered page draws the same placeholder as the page route.
func (a *App) DrawPage(page int) {
	a.drawPageContent(page)
}

// drawPageContent draws the registered page or the placeholder. It does not
// touch the current page, the history or the shell.
func (a *App) drawPageContent(page int) {
	if a != nil {
		if st := appearanceFor(a); st != nil {
			appearanceSetActive(st)
		}
		if liveFor(a) != nil {
			if draw, ok := a.routes.livePages[page]; ok {
				draw(a)
				return
			}
			a.drawLiveUnwiredPage(page)
			return
		}
	}
	if p, ok := a.routes.pages[page]; ok {
		p.draw(a)
		return
	}
	a.drawPlaceholder(page)
}

// openPalette is the Ctrl+K action. Once page 08 is registered it owns the
// in-place command palette (#146): Ctrl+K opens and closes the palette above
// the current view without changing the page, history, focus context or narrow
// drawer. On the page-08 design sample itself Ctrl+K keeps closing the overlay
// by returning to the previous page. Before 08 is registered, Ctrl+K opens and
// closes the built-in page picker.
func (a *App) openPalette() {
	if liveFor(a) != nil {
		if _, ok := a.routes.livePages[overlaysPage]; !ok {
			a.GoTo(overlaysPage)
			return
		}
		if a.page.Peek() == overlaysPage {
			a.closeOverlays()
			return
		}
		a.palette.Set(!a.palette.Peek())
		return
	}
	if _, ok := a.routes.pages[overlaysPage]; ok {
		if a.page.Peek() == overlaysPage {
			a.closeOverlays()
			return
		}
		next := !a.palette.Peek()
		if next {
			p08WarmSources(a)
		}
		a.palette.Set(next)
		return
	}
	a.palette.Set(!a.palette.Peek())
}

// closeOverlays leaves page 08: back to the previous page, or to page 01
// without touching history when the app started on 08 (for example -page 8).
func (a *App) closeOverlays() {
	a.palette.Set(false)
	if len(a.history) > 0 {
		a.Back()
		return
	}
	a.page.Set(defaultPage)
	a.canBack.Set(false)
}

func (a *App) validTarget(page int) bool {
	if page < 1 {
		return false
	}
	if page <= PageCount {
		return true
	}
	_, ok := a.routes.pages[page]
	return ok
}

// startAt sets the first page without adding history, for the -page flag.
// Every -page sample, including -page 1, restores its design session/pane/nav
// so single-page captures and native regressions keep their default tool
// (#127). Ordinary window startup restores a persisted workspace by setting
// the page directly (#130) and does not go through startAt.
func (a *App) startAt(page int) {
	if a.validTarget(page) {
		workspaceSyncSample(a, page)
		a.page.Set(page)
	}
}

func (a *App) isRegistered(page int) bool {
	_, ok := a.routes.pages[page]
	return ok
}

func (a *App) pageTitle(page int) string {
	if p, ok := a.routes.pages[page]; ok && p.title != "" {
		return p.title
	}
	if page >= 1 && page <= PageCount {
		if title := desktopPageTitles[page]; title != "" {
			return title
		}
	}
	return fmt.Sprintf("页面 %d", page)
}

func (a *App) registeredCount() int {
	n := 0
	for page := range a.routes.pages {
		if page >= 1 && page <= PageCount {
			n++
		}
	}
	return n
}

func pageButtonLabel(a *App, page int) string {
	return fmt.Sprintf("%02d  %s", page, a.pageTitle(page))
}

// desktopPageTitles are the fallback titles of the 18 design pages, used for
// the placeholder and the page picker before a page registers its own title.
var desktopPageTitles = [PageCount + 1]string{
	1:  "Mio 主聊天",
	2:  "统筹会话与历史",
	3:  "独立审查与热更新确认",
	4:  "全局看板",
	5:  "内置浏览器与终端入口",
	6:  "定时与记忆",
	7:  "设置 · 角色与推理",
	8:  "系统浮层",
	9:  "独立安全终端",
	10: "工作区文件与 Diff",
	11: "任务详情与时间线",
	12: "Bot 右键菜单与设置",
	13: "记忆中心",
	14: "更新与审批队列",
	15: "设置 · 模型供应商与预算",
	16: "设置 · 节点与渠道",
	17: "空态与异常恢复",
	18: "窄窗口",
}

// desktopTheme is the scaffold theme: the v12 dark palette (#0A0A0B ground,
// #141416 card) expressed through MyGo's theme so widgets follow it.
func desktopTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#0A0A0B")
	t.Surface = s.Hex("#141416")
	t.SurfaceHover = s.Hex("#1C1C1F")
	t.SurfacePressed = s.Hex("#242428")
	t.Border = s.Hex("#26262B")
	t.Text = s.Hex("#F4F4F5")
	t.TextMuted = s.Hex("#8E8E96")
	t.Accent = s.Hex("#F4F4F5")
	t.AccentHover = s.Hex("#FFFFFF")
	t.AccentPressed = s.Hex("#D4D4D8")
	t.AccentText = s.Hex("#0A0A0B")
	t.Focus = s.RGBA(244, 244, 245, 0.55)
	t.Selection = s.RGBA(244, 244, 245, 0.22)
	t.Radius = 12
	return t
}

// drawPlaceholder shows an honest scaffold page for a page that is not
// registered yet, with working navigation: back, the page picker and every
// one of the 18 pages.
func (a *App) drawPlaceholder(page int) {
	title := a.pageTitle(page)
	current := a.page.Peek()
	registered := a.registeredCount()

	ui.Themed(desktopTheme()).Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				s.Padding(28), s.Gap(14), s.Radius(20),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("Mio").Style(s.FontSize(kitFont(16)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
					ui.Text("原生桌面端 · 基础骨架").Style(s.FontSize(kitFont(12)), s.TextColor(s.Palette.TextMuted))
					ui.Spacer()
					ui.Textf("%02d / %d", page, PageCount).Style(s.FontSize(kitFont(12)), s.TextColor(s.Palette.TextMuted))
				})

				ui.Textf("%02d · %s", page, title).Style(
					s.FontSize(kitFont(28)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text),
				)
				ui.Text("本页尚未接入。").Style(s.FontSize(kitFont(14)), s.TextColor(s.Palette.Text))
				ui.Text("这里提供可用的通用入口：返回上一页、打开页面选择，或直接进入 18 页中的任意一页。页面实现接入后由对应页面替换本占位。").Style(
					s.FontSize(kitFont(13)), s.TextColor(s.Palette.TextMuted), s.MaxWidth(720),
				)

				pickerLabel := "打开页面选择"
				if key := shortcutBindingOptionalNow(a, shortcutActionOpenPalette); key != "" {
					pickerLabel += "  " + key
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.PrimaryButton(pickerLabel).OnClick(a.openPalette)
					ui.Button("返回上一页").Disabled(func() bool { return !a.canBack.Get() }).OnClick(a.Back)
					ui.Textf("已注册 %d / %d", registered, PageCount).Style(s.FontSize(kitFont(12)), s.TextColor(s.Palette.TextMuted))
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

				ui.Text("全部页面").Style(s.FontSize(kitFont(12)), s.TextColor(s.Palette.TextMuted))
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Start)).Children(func() {
						for id := 1; id <= PageCount; id++ {
							target := id
							label := pageButtonLabel(a, id)
							var button ui.Element
							if id == current {
								button = ui.PrimaryButton(label)
							} else {
								button = ui.Button(label)
							}
							button.Style(s.Width(236)).OnClick(func() { a.GoTo(target) })
						}
					})
				})
			})
		})
	})
}

// drawPalette draws the in-place command palette when page 08 is registered
// and otherwise the built-in page picker dialog while it is open.
func (a *App) drawPalette() {
	if _, ok := a.routes.pages[overlaysPage]; ok {
		a.drawCommandPalette()
		return
	}
	ui.Dialog(a.palette, func(panel ui.Element) {
		panel.Label("页面选择").Style(s.Padding(20), s.Gap(12), s.Radius(16))
		shortcutBind(a, shortcutActionOpenPalette, func() { a.palette.Set(false) })

		ui.Text("前往页面").Style(s.FontSize(kitFont(18)), s.FontWeight(s.Bold))
		current := a.page.Peek()
		closeHint := "按 Esc 或点击空白处关闭。"
		if key := shortcutBindingOptionalNow(a, shortcutActionOpenPalette); key != "" {
			closeHint = "按 Esc、" + key + " 或点击空白处关闭。"
		}
		ui.Textf("共 %d 页，当前页 %02d · %s。%s", PageCount, current, a.pageTitle(current), closeHint).Style(
			s.FontSize(kitFont(12)), s.TextColor(s.Palette.TextMuted),
		)
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(420)).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(6), s.Align(s.Start)).Children(func() {
				for id := 1; id <= PageCount; id++ {
					target := id
					label := pageButtonLabel(a, id)
					ui.Button(label).Style(s.Width(236)).OnClick(func() {
						a.palette.Set(false)
						a.GoTo(target)
					})
				}
			})
		})
	})
}

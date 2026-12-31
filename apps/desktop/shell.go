package main

// Mio desktop shell (#61).
//
// The shell draws the overall layout of the 18 design pages (v12, 1440×900):
//
//   - a 52px workbench rail on the window ground (fold button, chat/board/
//     schedule/memory, update/settings/owner);
//   - a 240px collapsible session/settings sidebar next to it, folded by hand
//     (kept across launches as a local demo preference) or automatically when
//     the main card would drop below 560px;
//   - an inset stage holding the main card and, when the page registered a
//     panel, the 328px right card; when the pane still leaves the main card
//     under 560px it floats over the stage instead;
//   - the narrow layout (<= 768px): rail and sidebar hidden, the main card
//     fills the window, a 56px five-tab bar sits at its foot and a 84vw
//     (<= 360px) session drawer opens over a scrim;
//   - page 18 draws the whole window itself, with no shell at all.
//
// The app view calls the shell once (registerShell). Everything that changes
// with the page lives under DynamicOn(a.Page), so switching pages, theme
// (page 01 is light, the rest dark) and panel chrome follow the page signal;
// widths, fold and panel state follow the window size and shell signals.
//
// The shell owns these hooks for the other desktop units:
//
//   - registerChrome(top, tools): #62 draws the 52px main header row (every
//     page except settings 07/15/16 and page 18) and the 52px right-card
//     header row (pages 01/02/05/08/09/10/17);
//   - registerOverlay(id, fn): pages 08 and 12 draw a full-window layer over
//     the shell, so their overlays are not clipped by the main card;
//   - TogglePanel/PanelOpen: the right-card toggle, closing restores the main
//     card width and changing page resets the panel to open;
//   - ToggleDrawer/DrawerOpen: the narrow-window drawer opened by the header's
//     menu button;
//   - ToggleFold/SidebarFolded: the manual fold state.
//
// Nothing here reads or writes Pi Roam state. The only file touched is the
// local demo preference for the sidebar fold state, and tests, capture runs
// (CLI -capture) and MIO_DESKTOP_PREFS keep it away from the user's profile.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// shellPageKit is page 18 (the mobile responsive kit): it draws the whole
	// window itself and is never wrapped by the shell.
	shellPageKit = 18

	// shellMainMinWidth is the least width the main card keeps before the
	// sidebar folds itself and, failing that, the right card floats over the
	// stage (design/source/inset-shell.mjs applyLayout).
	shellMainMinWidth = 560
	// shellNarrowMax is the <= 768px single-column layout.
	shellNarrowMax = 768
	// shellMobileBarH is the five-tab bar at the foot of the narrow layout.
	shellMobileBarH = 56
	// shellDrawerMaxW caps the narrow session drawer (84vw, at most 360px).
	shellDrawerMaxW = 360
	// shellPaneOverlayZ is the z-index of the floating right card.
	shellPaneOverlayZ = 40
	// shellOverlayZ is the z-index of a registered page overlay (08, 12).
	shellOverlayZ = 90

	// Sidebar content fade (design v12 inset-shell.mjs .sb-inner): folding
	// fades out at once over 220ms with cubic-bezier(0.4, 0, 1, 1), unfolding
	// waits 260ms then fades in over 240ms with the inset curve, and reduced
	// motion fades over 150ms ease both ways with the width jumping at once.
	shellFadeOutDur     = 220 * time.Millisecond
	shellFadeInDur      = 240 * time.Millisecond
	shellFadeInDelay    = 260 * time.Millisecond
	shellFadeReducedDur = 150 * time.Millisecond
	shellPaneFadeDur    = 220 * time.Millisecond
)

// Page roles the shell keys on. The numbers follow the design's 01..18,
// plus the #137 owner (19) and workbench preferences (20) pages that reuse the
// settings layout and sidebar.
func isSettingsPage(page int) bool {
	return page == 7 || page == 15 || page == 16 || page == ownerPage || page == prefsPage
}

// shellPageHasTools reports whether the right card shows the shared tools
// header (the Bot panel tabs of #62) rather than letting the panel draw its
// own title: 01, 02, 05, 08, 09, 10 and 17.
func shellPageHasTools(page int) bool {
	switch page {
	case 1, 2, 5, 8, 9, 10, 17:
		return true
	}
	return false
}

// shellRailSection maps a page to the workbench rail entry it highlights.
func shellRailSection(page int) string {
	switch page {
	case 1, 2, 3, 5, 8, 9, 10, 12, 17:
		return "chat"
	case 4, 11:
		return "board"
	case 6:
		return "schedule"
	case 13:
		return "memory"
	case 14:
		return "update"
	case 7, 15, 16, 19, 20:
		return "settings"
	}
	return ""
}

// shellColors bundles the palette of one appearance with its light flag.
type shellColors struct {
	light bool
	p     Colors
}

func newShellColors(light bool) shellColors {
	return shellColors{light: light, p: palette(light)}
}

// shellHoverMotion is the 140ms background/color wash of rows and icon
// buttons (design --sb-ease rows: background-color 140ms ease).
var shellHoverMotion = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// shellSidebarMotion animates the 240px <-> 0px sidebar width over 580ms with
// the design's inset curve. Under reduce motion the framework jumps it to its
// target at once, so nothing slides or scales.
var shellSidebarMotion = ui.Animate(&ui.Transition{
	Width:     true,
	Animation: ui.Animation{Duration: kitDurReveal, Ease: kitEaseInset()},
})

// shellSidebarFadeOutMotion fades the sidebar content out at once over 220ms
// with the design's fold curve (cubic-bezier(0.4, 0, 1, 1), no delay). It is
// the base transition of the sidebar, which applies while folded.
var shellSidebarFadeOutMotion = ui.Animate(&ui.Transition{
	Opacity:   true,
	Animation: ui.Animation{Duration: shellFadeOutDur, Ease: ui.CubicBezier(0.4, 0, 1, 1)},
})

// shellSidebarFadeInMotion fades the sidebar content in over 240ms after the
// 260ms delay while it opens, with the inset curve (design .sb-inner).
var shellSidebarFadeInMotion = ui.Animate(&ui.Transition{
	Opacity:   true,
	Animation: ui.Animation{Duration: shellFadeInDur, Delay: shellFadeInDelay, Ease: kitEaseInset()},
})

// shellSidebarReducedFadeMotion is the sidebar content fade while the desktop
// asks for less motion: 150ms ease (CSS ease, cubic-bezier(0.25, 0.1, 0.25, 1))
// both ways, no delay and no movement (design prefers-reduced-motion).
var shellSidebarReducedFadeMotion = ui.Animate(&ui.Transition{
	Opacity:   true,
	Animation: ui.Animation{Duration: shellFadeReducedDur, Ease: ui.CubicBezier(0.25, 0.1, 0.25, 1)},
})

// shellPaneMotion animates the right card's width as the panel opens and
// closes, and keeps the floating overlay border/shadow changes smooth.
var shellPaneMotion = ui.Animate(&ui.Transition{
	Width:     true,
	Shadow:    true,
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurReveal, Ease: kitEaseInset()},
})

// shellPaneFadeMotion fades the right card's content over 220ms (the design
// transitions .pane-card opacity 220ms ease).
var shellPaneFadeMotion = ui.Animate(&ui.Transition{
	Opacity:   true,
	Animation: ui.Animation{Duration: shellPaneFadeDur, Ease: ui.EaseOut},
})

// ---------------------------------------------------------------------------
// Registries shared with #62 and the overlay pages (08, 12)

var (
	shellRegMu       sync.RWMutex
	shellTopChrome   func(*App)
	shellToolsChrome func(*App)
	shellOverlayFns  = map[int]func(*App){}
)

// registerChrome registers the two chrome rows #62 draws. top draws the whole
// 52px header row inside the main card for every page except the settings
// pages (07/15/16) and page 18; tools draws the whole 52px header row at the
// top of the right card for pages 01/02/05/08/09/10/17. The shell adds no
// padding around either row.
func registerChrome(top func(*App), tools func(*App)) {
	shellRegMu.Lock()
	defer shellRegMu.Unlock()
	shellTopChrome = top
	shellToolsChrome = tools
}

// registerOverlay registers fn to draw a full-window layer above the shell
// for page id. Pages 08 and 12 use it so their overlays are not clipped by the
// main card; the shell still draws the card layout beneath.
func registerOverlay(id int, fn func(*App)) {
	if id <= 0 {
		panic("desktop: overlay page id must be positive")
	}
	if fn == nil {
		panic("desktop: overlay function is nil")
	}
	shellRegMu.Lock()
	defer shellRegMu.Unlock()
	shellOverlayFns[id] = fn
}

func shellChromeFns() (top, tools func(*App)) {
	shellRegMu.RLock()
	defer shellRegMu.RUnlock()
	return shellTopChrome, shellToolsChrome
}

func shellToolsFn() func(*App) {
	shellRegMu.RLock()
	defer shellRegMu.RUnlock()
	return shellToolsChrome
}

func shellOverlayFor(page int) func(*App) {
	shellRegMu.RLock()
	defer shellRegMu.RUnlock()
	return shellOverlayFns[page]
}

// ---------------------------------------------------------------------------
// Shell state and the local demo preference

// shellUnfoldKey remembers a manual override that expanded a sidebar the auto
// layout had folded: it holds only while the window width and panel state
// stay as they were when the user asked, like the design JS clearing
// data-auto-folded until the next applyLayout.
type shellUnfoldKey struct {
	width float32
	pane  bool
}

// shellState is the shell's per-App state, stored once in App.Local so every
// App (and every test) gets its own signals.
type shellState struct {
	folded       *ui.Signal[bool] // hand-folded preference, persisted
	drawerOpen   *ui.Signal[bool] // narrow-window drawer
	toolViewOpen *ui.Signal[bool] // narrow-window current-page tools/details sheet
	closedPage   *ui.Signal[int]  // page whose right card the user closed (0 none)
	unfoldKey    *ui.Signal[shellUnfoldKey]

	// pendingTool is the page whose narrow tools/details sheet opens once the
	// drawer has closed (so the sheet captures the page's focus to restore).
	pendingTool int
	// keepToolPage is the page whose newly opened narrow tool sheet must stay
	// open across the page switch of a file locate action (#141); 0 means none.
	keepToolPage int

	prefsPath string
	prefsMu   sync.Mutex

	// lastWidth is the last window width the shell laid out, kept as a plain
	// field for ToggleFold/SidebarFolded called from handlers.
	lastWidth float32
}

func shellStateFor(a *App) *shellState {
	return a.Local("shell.state", func() any { return newShellState() }).(*shellState)
}

func newShellState() *shellState {
	path := shellPrefsPath()
	return &shellState{
		folded:       ui.NewSignal(readShellFolded(path)),
		drawerOpen:   ui.NewSignal(false),
		toolViewOpen: ui.NewSignal(false),
		closedPage:   ui.NewSignal(0),
		unfoldKey:    ui.NewSignal(shellUnfoldKey{}),
		prefsPath:    path,
	}
}

// shellPrefs is the JSON of the desktop demo preference file. Only the manual
// sidebar fold state is kept; it is a local UI preference, never Pi data.
type shellPrefs struct {
	Version       int  `json:"version"`
	SidebarFolded bool `json:"sidebarFolded"`
}

// shellPrefsPath returns the local demo preference file, or "" when this run
// must not touch a real preference:
//
//   - MIO_DESKTOP_PREFS names a file explicitly (tests, isolated runs);
//   - test binaries (MAKE/BINARY ending .test) keep state in memory only, so
//     tests and screenshots never read or write a user's preference;
//   - the screenshot CLI (-capture ...) is isolated the same way;
//   - otherwise the desktop app uses os.UserConfigDir()/Mio/desktop-prefs.json
//     (on Windows %AppData%\Mio\desktop-prefs.json), never a Pi Roam path.
func shellPrefsPath() string {
	if p := strings.TrimSpace(os.Getenv("MIO_DESKTOP_PREFS")); p != "" {
		return p
	}
	if shellIsTestBinary() || shellArgsCapture(os.Args[1:]) {
		return ""
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Mio", "desktop-prefs.json")
}

func shellIsTestBinary() bool {
	name := strings.ToLower(filepath.Base(os.Args[0]))
	return strings.HasSuffix(name, ".test") || strings.HasSuffix(name, ".test.exe")
}

func shellArgsCapture(args []string) bool {
	for _, arg := range args {
		if arg == "-capture" || arg == "--capture" ||
			strings.HasPrefix(arg, "-capture=") || strings.HasPrefix(arg, "--capture=") {
			return true
		}
	}
	return false
}

func readShellFolded(path string) bool {
	if path == "" {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var prefs shellPrefs
	if err := json.Unmarshal(data, &prefs); err != nil {
		return false
	}
	return prefs.SidebarFolded
}

func (st *shellState) persistFolded(folded bool) {
	if st == nil || st.prefsPath == "" {
		return
	}
	data, err := json.Marshal(shellPrefs{Version: 1, SidebarFolded: folded})
	if err != nil {
		return
	}
	st.prefsMu.Lock()
	defer st.prefsMu.Unlock()
	if dir := filepath.Dir(st.prefsPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
	}
	tmp := st.prefsPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, st.prefsPath); err != nil {
		_ = os.Remove(tmp)
	}
}

// ---------------------------------------------------------------------------
// Layout geometry

// shellGeom is the layout resolved for one window width and state.
type shellGeom struct {
	narrow       bool
	paneShown    bool
	autoFold     bool
	folded       bool // effective: manual or automatic
	sidebarWidth float32
	paneOverlay  bool
	paneWidth    float32 // width of the right card when shown, 0 when closed
}

// shellGeomAt mirrors applyLayout of design/mio-ui/source/inset-shell.mjs:
//
//	pw = pane open ? 328 : 0
//	gaps = pw ? 16 : 8
//	autoFold = pw > 0 && w-52-240-pw-gaps < 560 || pw == 0 && w-52-240-8 < 560
//	overlay  = pw > 0 && w-52-pw-gaps < 560
func shellGeomAt(width float32, userFolded, paneShown bool, unfold shellUnfoldKey) shellGeom {
	g := shellGeom{paneShown: paneShown}
	if width <= shellNarrowMax {
		g.narrow = true
		return g
	}
	paneW := float32(0)
	if paneShown {
		paneW = kitPaneWidth
	}
	gaps := float32(kitInsetGap)
	if paneW > 0 {
		gaps = 2 * kitInsetGap
	}
	g.autoFold = (paneW > 0 && width-kitRailWidth-kitSidebarWidth-paneW-gaps < shellMainMinWidth) ||
		(paneW == 0 && width-kitRailWidth-kitSidebarWidth-kitInsetGap < shellMainMinWidth)
	suppressed := unfold.width == width && unfold.pane == paneShown
	g.folded = userFolded || (g.autoFold && !suppressed)
	if !g.folded {
		g.sidebarWidth = kitSidebarWidth
	}
	g.paneOverlay = paneW > 0 && width-kitRailWidth-paneW-gaps < shellMainMinWidth
	if paneShown {
		if g.paneOverlay {
			stage := width - kitRailWidth - g.sidebarWidth
			w := stage - 2*kitInsetGap
			if w > kitPaneWidth {
				w = kitPaneWidth
			}
			if w < 0 {
				w = 0
			}
			g.paneWidth = w
		} else {
			g.paneWidth = kitPaneWidth
		}
	}
	return g
}

// geom resolves the geometry inside a binding: it reads the window size, the
// fold signals, the panel state and the current page signal.
func (st *shellState) geom(a *App, page int, width float32) shellGeom {
	st.lastWidth = width
	paneOpen := a.HasPanel() && st.closedPage.Get() != page
	return shellGeomAt(width, st.folded.Get(), paneOpen, st.unfoldKey.Get())
}

// geomNow resolves the geometry outside a binding (from an API call), reading
// the values as they are.
func (st *shellState) geomNow(a *App, page int) shellGeom {
	width := st.lastWidth
	if width <= 0 {
		width = 1440
	}
	paneOpen := a.HasPanel() && st.closedPage.Peek() != page
	return shellGeomAt(width, st.folded.Peek(), paneOpen, st.unfoldKey.Peek())
}

// ---------------------------------------------------------------------------
// Public shell API used by the app and #62

// PanelOpen reports whether the current page has a registered panel and it is
// shown. It follows the page and panel signals when read in a binding, so #62
// can bind its toggle button to it.
func (a *App) PanelOpen() bool {
	if !a.HasPanel() {
		return false
	}
	st := shellStateFor(a)
	return st.closedPage.Get() != a.Page()
}

// TogglePanel opens or closes the right card of the current page. Closing it
// restores the width of the main card; changing page resets the panel to open
// (see shellView).
func (a *App) TogglePanel() {
	st := shellStateFor(a)
	if st.lastWidth > 0 && st.lastWidth <= shellNarrowMax {
		// The right card is hidden on narrow windows; the tools/details
		// sheet closes through this toggle and never changes the desktop
		// panel state, so widening restores the original layout.
		st.pendingTool = 0
		if st.toolViewOpen.Peek() {
			st.toolViewOpen.Set(false)
		}
		return
	}
	if !a.HasPanel() {
		return
	}
	page := a.Page()
	if st.closedPage.Peek() == page {
		st.closedPage.Set(0)
	} else {
		st.closedPage.Set(page)
	}
	// Re-evaluate the automatic fold from scratch, as applyLayout does.
	st.unfoldKey.Set(shellUnfoldKey{})
}

// DrawerOpen reports whether the narrow-window drawer is open.
func (a *App) DrawerOpen() bool {
	return shellStateFor(a).drawerOpen.Get()
}

// ToggleDrawer opens or closes the narrow-window session/settings drawer. The
// menu button of the narrow header calls it.
func (a *App) ToggleDrawer() {
	st := shellStateFor(a)
	st.drawerOpen.Set(!st.drawerOpen.Peek())
}

// SidebarFolded reports whether the sidebar is folded right now, by hand or
// because the layout folded it.
func (a *App) SidebarFolded() bool {
	st := shellStateFor(a)
	return st.geomNow(a, a.Page()).folded
}

// ToggleFold flips the sidebar: folded by hand and persisted when open, or
// unfolded by hand (clearing the manual preference and, while the layout had
// folded it automatically, asking the auto layout to step aside until the
// width or panel changes).
func (a *App) ToggleFold() {
	st := shellStateFor(a)
	page := a.Page()
	g := st.geomNow(a, page)
	if g.folded {
		if st.folded.Peek() {
			st.folded.Set(false)
			st.persistFolded(false)
		}
		if g.autoFold {
			width := st.lastWidth
			if width <= 0 {
				width = 1440
			}
			st.unfoldKey.Set(shellUnfoldKey{width: width, pane: g.paneShown})
		}
		return
	}
	st.folded.Set(true)
	st.persistFolded(true)
	st.unfoldKey.Set(shellUnfoldKey{})
}

// ---------------------------------------------------------------------------
// View entry

func init() {
	registerShell(shellView)
}

// shellView is the shell registered with the router (#57). The router calls it
// once and passes next, which draws the current page dynamically.
func shellView(a *App, next func()) {
	st := shellStateFor(a)
	size := ui.Current().Size()

	// Changing page resets the right card to open (design: switching pages
	// leaves the panel at its default).
	ui.Watch(func() int { return a.Page() }, func(page, prev int) {
		if prev != 0 && page != prev {
			st.closedPage.Set(0)
			// A page switch closes the narrow tools/details sheet and returns
			// to the page's original layout, unless a #141 file locate just
			// opened this page to show its tool sheet.
			st.pendingTool = 0
			if st.keepToolPage == page && st.toolViewOpen.Peek() {
				st.keepToolPage = 0
				st.drawerOpen.Set(false)
				return
			}
			st.keepToolPage = 0
			if st.toolViewOpen.Peek() {
				st.toolViewOpen.Set(false)
				st.drawerOpen.Set(false)
			}
		}
	})
	// Leaving the narrow layout closes the drawer and the tools/details
	// sheet so neither reopens by itself on the way back, and widening
	// restores the desktop right card.
	ui.Watch(func() bool { return size.Get().Width <= shellNarrowMax }, func(narrow, prev bool) {
		if !narrow {
			st.drawerOpen.Set(false)
			st.pendingTool = 0
			st.keepToolPage = 0
			st.toolViewOpen.Set(false)
		}
	})

	ui.DynamicOn(a.Page, func(page int) {
		if page == shellPageKit {
			// Page 18 draws the whole window itself: no shell at all.
			next()
			return
		}
		drawShell(a, st, page, next)
	})
}

func shellFoldShortcut(a *App) {
	// Ignore the fold chord while a text field has the focus (and so while an
	// input method composes in it), as the design JS ignores editable targets.
	if ui.Current().FocusTakesText() {
		return
	}
	a.ToggleFold()
}

func shellFoldKeyLabel() string {
	if runtime.GOOS == "darwin" {
		return "⌘\\"
	}
	return "Ctrl+\\"
}

func drawShell(a *App, st *shellState, page int, next func()) {
	c := ui.Current()
	size := c.Size()
	safe := c.SafeArea()
	light := page == 1
	th := newShellColors(light)

	// Ctrl+\ (and Super+\ as the design's metaKey || ctrlKey) folds the
	// sidebar; registered inside the page-scoped branch so it exists exactly
	// while a shell page shows.
	ui.Shortcut(ui.Ctrl, ui.KeyBackslash, func() { shellFoldShortcut(a) })
	ui.Shortcut(ui.Super, ui.KeyBackslash, func() { shellFoldShortcut(a) })

	ui.Themed(kitTheme(light)).Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(th.p.Ground),
	)).Children(func() {
		ui.ZStack().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Direction(s.Stacked), s.Background(th.p.Ground), s.Overflow(s.Clip),
		)).Children(func() {
			ui.Show(func() bool {
				w := size.Get().Width
				st.lastWidth = w
				return w <= shellNarrowMax
			}, func() {
				drawMobileShell(a, st, page, next, th, size, safe)
			}, func() {
				drawDesktopShell(a, st, page, next, th, size)
			})
			// Page overlays (08 palette, 12 Bot menu) plus the overlays of the
			// active right-pane tool (browser full preview 05, terminal full
			// screen 09) so tools work on any page, not only their sample page
			// (#127). Each overlay registration is drawn once.
			ui.Dynamic(func() {
				workspaceWatch(a)
				for _, id := range workspaceOverlayPagesNow(a, page) {
					overlay := shellOverlayFor(id)
					if overlay == nil {
						continue
					}
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
						s.ZIndex(shellOverlayZ),
					)).Children(func() { overlay(a) })
				}
			})
		})
		// Notification panel (#148) sits above the shell on every page.
		notificationDialog(a, light)
	})
}

// drawDesktopShell lays out the rail, sidebar, stage and its two cards for
// windows wider than 768px.
func drawDesktopShell(a *App, st *shellState, page int, next func(), th shellColors, size ui.Reader[ui.Size]) {
	geom := func() shellGeom {
		return st.geom(a, page, size.Get().Width)
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal),
		s.Background(th.p.Ground), s.Overflow(s.Clip),
	)).Children(func() {
		drawRail(a, th, st, page, geom)
		drawSidebar(a, th, page, geom)
		ui.Box().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
			s.Direction(s.Stacked), s.Align(s.Stretch), s.Justify(s.Stretch),
			s.Padding(kitInsetGap, kitInsetGap, kitInsetGap, 0),
			s.Position(s.Relative), s.Overflow(s.Clip),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(kitInsetGap),
			)).Children(func() {
				drawMainCard(a, st, page, next, th, size)
				ui.Show(func() bool { return a.HasPanel() }, func() {
					drawPaneCard(a, st, page, th, size, geom)
				})
			})
			// Floating right card (window too narrow for the 560px main card
			// beside the pane): clicking the uncovered stage closes it, Escape
			// closes it, and the self-titled panels (06/11/13/14, with no
			// header of their own to carry a close button) get a visible close
			// control just outside the card. The side-by-side layout keeps
			// the design unchanged.
			ui.Show(func() bool {
				g := geom()
				return g.paneShown && g.paneOverlay
			}, func() {
				ui.Shortcut(0, ui.KeyEscape, func() { a.TogglePanel() })
			})
			drawPaneOverlayDismiss(a, th, page, size, geom)
		})
	})
}

// drawMainCard draws the floating main card and its header.
func drawMainCard(a *App, st *shellState, page int, next func(), th shellColors, size ui.Reader[ui.Size]) {
	ui.Column().Style(s.Of(
		kitCardStyle(th.light),
		s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
	)).Children(func() {
		drawMainHeader(a, page, th, size)
		// 共享连接横幅（#138）：断线或重连失败时显示在所有页面的主卡片顶部。
		connectionBannerDynamic(a, th.light)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Direction(s.Vertical), s.Overflow(s.Clip),
		)).Children(next)
	})
}

// drawPaneOverlayDismiss adds the dismiss affordances of the floating right
// card (overlay mode only, when the window is too narrow for the 560px main
// card beside the pane): a press on the stage outside the card, handled by a
// transparent backdrop under the card, and, for the self-titled panels
// (06/11/13/14) whose own header has no close button, a visible 36px close
// control floating just outside the card's top-left corner. Escape is bound
// to the overlay state in drawDesktopShell. None of this shows in the
// side-by-side layout.
func drawPaneOverlayDismiss(a *App, th shellColors, page int, size ui.Reader[ui.Size], geom func() shellGeom) {
	p := th.p
	overlayOpen := func() bool {
		g := geom()
		return g.paneShown && g.paneOverlay
	}

	// Transparent backdrop over the stage under the floating card: presses on
	// the uncovered main card close the card. Inert and hidden from the
	// pointer and assistive technology whenever the floating card is not up.
	scrim := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0),
		// Stop at the floating card's left edge: the pane card stays above
		// the dismiss scrim for pointer input too, so its tools, tabs and
		// body remain clickable on a mid-width floating layout (#127).
		s.Right(func() float32 {
			if !overlayOpen() {
				return 0
			}
			return geom().paneWidth
		}),
		s.ZIndex(shellPaneOverlayZ-1), s.Background(s.Transparent),
	))
	scrim.IgnoreInput(func() bool { return !overlayOpen() })
	scrim.AccessHidden(func() bool { return !overlayOpen() })
	scrim.OnClick(func() { a.TogglePanel() })

	if shellPageHasTools(page) {
		// 01/02/05/08/09/10/17 show the shared tools header (#62), which
		// carries its own close button in overlay mode too.
		return
	}

	closeBtn := ui.Row().Style(s.Of(
		s.Position(s.Absolute), s.ZIndex(shellPaneOverlayZ+1),
		s.Top(func() float32 { return 16 }),
		s.Right(func() float32 {
			g := geom()
			return kitInsetGap + g.paneWidth + kitInsetGap
		}),
		s.Width(36), s.Height(36), s.Radius(kitRadiusInner), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.22)}),
		s.Cursor(s.CursorPointer), shellHoverMotion,
		s.Hover(s.BorderColor(p.Ink.Alpha(0.28)), s.TextColor(p.Ink)),
		s.Invisible(func() bool { return !overlayOpen() }),
	)).Label("收起右侧面板").Role(ui.RoleButton).Focusable().OnClick(a.TogglePanel).Tooltip("收起右侧面板")
	closeBtn.Children(func() { icon("x", 16, p.Muted) })
}

// drawPaneCard draws the right card: the page's panel when it has one. Width,
// floating overlay placement and the open state follow the shell geometry, so
// closing the panel restores the main card width and the auto-folded sidebar
// comes back.
func drawPaneCard(a *App, st *shellState, page int, th shellColors, size ui.Reader[ui.Size], geom func() shellGeom) {
	p := th.p
	open := func() bool {
		g := geom()
		return g.paneShown
	}
	overlay := func() bool { return geom().paneOverlay }

	card := ui.Column().Style(s.Of(
		s.Direction(s.Vertical), s.NoShrink(true),
		s.Background(p.Card), s.Radius(kitRadiusCard), s.Overflow(s.Clip),
		// Open in flow next to the main card; floating over the stage when
		// the main card would drop under 560px; out of flow while closed so
		// the main card regains its full width with no stray gap.
		s.Position(func() s.PositionMode {
			g := geom()
			if g.paneOverlay || !g.paneShown {
				return s.Absolute
			}
			return s.Relative
		}),
		// Absolute placement resolves against the stage row, whose right edge
		// is inset 8px from the window and whose top edge is 8px below it, so
		// the floating card sits at inset 0 within the row.
		s.Top(func() float32 { return 0 }),
		s.Right(func() float32 { return 0 }),
		s.Width(func() float32 { return geom().paneWidth }),
		s.Height(func() s.Length {
			g := geom()
			if !g.paneShown {
				return s.Px(0)
			}
			if g.paneOverlay {
				h := size.Get().Height - 2*kitInsetGap
				if h < 0 {
					h = 0
				}
				return s.Px(h)
			}
			return s.Fill
		}),
		s.Opacity(func() float32 {
			if geom().paneShown {
				return 1
			}
			return 0
		}),
		s.ZIndex(func() int {
			if overlay() {
				return shellPaneOverlayZ
			}
			return 0
		}),
		s.BorderWidth(func() float32 {
			if overlay() {
				return 1
			}
			return 0
		}),
		s.BorderColor(p.Strong),
		s.Shadow(func() []s.BoxShadow {
			if overlay() {
				return []s.BoxShadow{{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.45)}}
			}
			if th.light {
				return []s.BoxShadow{{Spread: 1, Color: p.Line}}
			}
			return nil
		}),
		shellPaneMotion,
	))
	card.IgnoreInput(func() bool { return !open() })
	card.AccessHidden(func() bool { return !open() })
	card.Children(func() {
		inner := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
			s.Opacity(func() float32 {
				if open() {
					return 1
				}
				return 0
			}),
			shellPaneFadeMotion,
		))
		inner.Children(func() {
			body := func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Direction(s.Vertical), s.Overflow(s.Clip),
				)).Children(a.DrawPanel)
			}
			if shellPageHasTools(page) {
				// #62 draws the 52px tools row; the body and selected tab
				// follow the current session's tool and rerender only when
				// that tool or the active session identity changes (#127/#133).
				ui.DynamicOn(func() string {
					workspaceWatch(a)
					_ = a.DemoVersion().Get()
					tool := workspaceActiveToolNow(a, page)
					return workspaceCurrentSessionID(a) + "|" + tool
				}, func(string) {
					if tools := shellToolsFn(); tools != nil {
						tools(a)
					} else {
						drawPaneToolsFallback(a, th)
					}
					body()
				})
			} else {
				// Pages 06, 11, 13 and 14 let the panel draw its own title
				// row and keep their fixed page panel.
				body()
			}
		})
	})
}

// drawMobileShell is the <= 768px layout: the main card fills the window, the
// five-tab bar sits at its foot and the drawer opens over a scrim.
func drawMobileShell(a *App, st *shellState, page int, next func(), th shellColors, size ui.Reader[ui.Size], safe ui.Reader[ui.Insets]) {
	p := th.p
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(p.Ground), s.Overflow(s.Clip),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
			s.Background(p.Card), s.Overflow(s.Clip),
		)).Children(func() {
			drawMainHeader(a, page, th, size)
			// 窄窗顶部同样显示共享连接横幅，断线限制与桌面一致。
			connectionBannerDynamic(a, th.light)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				s.Direction(s.Vertical), s.Overflow(s.Clip),
			)).Children(next)
			drawMobileBar(a, th, page, safe)
		})
	})
	drawMobileDrawer(a, st, page, th, size, safe)
	if shellNarrowToolAvailable(a, page) {
		drawMobileToolSheet(a, st, page, th, size, safe)
	}
}

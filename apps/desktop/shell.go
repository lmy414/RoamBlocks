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
	"math"
	"os"
	"path/filepath"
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
	// User resizing can take up to 80% of the stage (excluding rail,
	// sidebar, and gaps). The v12 default remains 328 DIPs.
	shellPaneMinWidth = 280
	shellPaneMaxShare = 0.8
	shellPaneHandleW  = kitInsetGap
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

// Real project and version pages are settings destinations. Keep the sample
// page roles intact for -page/-capture and the isolated demo.
func shellIsSettingsPage(a *App, page int) bool {
	return isSettingsPage(page) || (liveFor(a) != nil && (page == 12 || page == 14))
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

func shellNavSection(a *App, page int) string {
	if shellIsSettingsPage(a, page) {
		return "settings"
	}
	return shellRailSection(page)
}

// shellColors bundles the palette of one appearance with its light flag.
type shellColors struct {
	light bool
	p     Colors
}

func newShellColors(light bool) shellColors {
	p := palette(light)
	return shellColors{light: p.IsLight(), p: p}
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
	folded       *ui.Signal[bool]    // hand-folded preference, persisted
	paneWidth    *ui.Signal[float32] // custom right-card width (0 = default kitPaneWidth), persisted
	paneDragging *ui.Signal[bool]    // true while dragging the right-pane divider
	drawerOpen   *ui.Signal[bool]    // narrow-window drawer
	toolViewOpen *ui.Signal[bool]    // narrow-window current-page tools/details sheet
	closedPage   *ui.Signal[int]     // page whose right card the user closed (0 none)
	unfoldKey    *ui.Signal[shellUnfoldKey]

	// pendingTool is the page whose narrow tools/details sheet opens once the
	// drawer has closed (so the sheet captures the page's focus to restore).
	pendingTool int
	// keepToolPage is the page whose newly opened narrow tool sheet must stay
	// open across the page switch of a file locate action (#141); 0 means none.
	keepToolPage int

	prefsPath string
	prefsMu   sync.Mutex

	// The settings selection distinguishes the two entries sharing page 15.
	liveBudgetSelected *ui.Signal[bool]
	// Restore focus to the workbench header after leaving settings.
	liveFocusWorkbench bool

	// lastWidth is the last window width the shell laid out, kept as a plain
	// field for ToggleFold/SidebarFolded called from handlers.
	lastWidth float32
}

func shellStateFor(a *App) *shellState {
	return a.Local("shell.state", func() any { return newShellState() }).(*shellState)
}

func newShellState() *shellState {
	path := shellPrefsPath()
	prefs := readShellPrefs(path)
	return &shellState{
		folded:             ui.NewSignal(prefs.SidebarFolded),
		paneWidth:          ui.NewSignal(normalizeStoredPaneWidth(prefs.PaneWidth)),
		paneDragging:       ui.NewSignal(false),
		drawerOpen:         ui.NewSignal(false),
		toolViewOpen:       ui.NewSignal(false),
		closedPage:         ui.NewSignal(0),
		unfoldKey:          ui.NewSignal(shellUnfoldKey{}),
		prefsPath:          path,
		liveBudgetSelected: ui.NewSignal(false),
	}
}

// shellPrefs is the JSON of the desktop UI preference file. Only local UI
// preferences (manual sidebar fold state and custom right-pane width) are
// kept; it is never Pi or business demo data.
type shellPrefs struct {
	Version       int     `json:"version"`
	SidebarFolded bool    `json:"sidebarFolded"`
	PaneWidth     float32 `json:"paneWidth,omitempty"`
}

// shellPrefsPath returns the local UI preference file, or "" when this run
// must not touch a real preference:
//
//   - MIO_DESKTOP_PREFS names a file explicitly (tests, isolated samples);
//   - test binaries (MAKE/BINARY ending .test) keep state in memory only, so
//     tests and screenshots never read or write a user's preference;
//   - the screenshot CLI (-capture ...) is isolated the same way;
//   - MIO_CLIENT_DIR places real-mode UI prefs under the real client directory
//     rather than falling back to the legacy demo profile;
//   - otherwise the desktop app uses os.UserConfigDir()/Mio/desktop-prefs.json
//     (on Windows %AppData%\Mio\desktop-prefs.json), never a Pi Roam path.
func shellPrefsPath() string {
	return shellPrefsPathFor(os.Getenv, shellIsTestBinary(), shellArgsCapture(os.Args[1:]), os.UserConfigDir)
}

func shellPrefsPathFor(
	getenv func(string) string,
	isTest, isCapture bool,
	userConfigDir func() (string, error),
) string {
	if p := strings.TrimSpace(getenv("MIO_DESKTOP_PREFS")); p != "" {
		return p
	}
	if isTest || isCapture {
		return ""
	}
	if clientDir := strings.TrimSpace(getenv("MIO_CLIENT_DIR")); clientDir != "" {
		return filepath.Join(clientDir, "desktop-prefs.json")
	}
	dir, err := userConfigDir()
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

func readShellPrefs(path string) shellPrefs {
	if path == "" {
		return shellPrefs{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return shellPrefs{}
	}
	var prefs shellPrefs
	if err := json.Unmarshal(data, &prefs); err != nil {
		return shellPrefs{}
	}
	return prefs
}

func normalizeStoredPaneWidth(w float32) float32 {
	if w <= 0 || math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) {
		return 0
	}
	return max(w, shellPaneMinWidth)
}

func normalizePaneTargetWidth(w float32) float32 {
	if w = normalizeStoredPaneWidth(w); w == 0 {
		return kitPaneWidth
	}
	return w
}

func (st *shellState) persistPrefs() {
	if st == nil || st.prefsPath == "" {
		return
	}
	data, err := json.Marshal(shellPrefs{
		Version:       1,
		SidebarFolded: st.folded.Peek(),
		PaneWidth:     normalizeStoredPaneWidth(st.paneWidth.Peek()),
	})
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

func (st *shellState) persistFolded(_ bool) {
	st.persistPrefs()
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

// Resolve the upper bound without using the current auto-fold state. Otherwise
// a drag is capped by the expanded sidebar before it can reach the threshold
// that folds it. An explicit unfold override does reserve the sidebar space.
func shellPaneMaxFor(width float32, keepSidebar bool) float32 {
	stage := width - kitRailWidth - 2*kitInsetGap
	if keepSidebar {
		stage -= kitSidebarWidth
	}
	return max(0, stage*shellPaneMaxShare)
}

func shellClampPaneWidth(w, limit float32) float32 {
	return min(max(w, shellPaneMinWidth), limit)
}

// shellGeomAt mirrors applyLayout of design/mio-ui/source/inset-shell.mjs
// with the default 328px right-card width.
func shellGeomAt(width float32, userFolded, paneShown bool, unfold shellUnfoldKey) shellGeom {
	return shellGeomAtWidth(width, userFolded, paneShown, unfold, kitPaneWidth)
}

// shellGeomAtWidth keeps the v12 default layout and floating threshold.
// Above that threshold, an explicitly wider pane first folds the session
// sidebar, then shares the stage with the main card instead of covering it.
func shellGeomAtWidth(width float32, userFolded, paneShown bool, unfold shellUnfoldKey, desiredPaneW float32) shellGeom {
	g := shellGeom{paneShown: paneShown, narrow: width <= shellNarrowMax}
	if g.narrow {
		return g
	}
	suppressed := unfold.width == width && unfold.pane == paneShown
	if paneShown {
		keepSidebar := suppressed && !userFolded
		g.paneWidth = shellClampPaneWidth(normalizePaneTargetWidth(desiredPaneW), shellPaneMaxFor(width, keepSidebar))
		// A wide tool must not move over the main card just because the drag
		// crosses the 560-DIP comfort threshold. Float only when the v12
		// default panel (or a deliberately narrower one) cannot sit beside it.
		g.paneOverlay = width-kitRailWidth-2*kitInsetGap-min(g.paneWidth, kitPaneWidth) < shellMainMinWidth
	}
	gaps := float32(kitInsetGap)
	if paneShown {
		gaps += kitInsetGap
	}
	g.autoFold = width-kitRailWidth-kitSidebarWidth-gaps-g.paneWidth < shellMainMinWidth ||
		(paneShown && g.paneWidth > shellPaneMaxFor(width, true))
	g.folded = userFolded || (g.autoFold && !suppressed)
	if !g.folded {
		g.sidebarWidth = kitSidebarWidth
	}
	return g
}

func shellToolSheetWidth(width float32) float32 {
	return min(width*0.84, shellDrawerMaxW)
}

// geom resolves the geometry inside a binding: it reads the window size, the
// fold signals, the panel state and the current page signal.
func (st *shellState) geom(a *App, page int, width float32) shellGeom {
	paneOpen := a.HasPanel() && st.closedPage.Get() != page
	return shellGeomAtWidth(width, st.folded.Get(), paneOpen, st.unfoldKey.Get(), st.paneWidth.Get())
}

// geomNow resolves the geometry outside a binding (from an API call), reading
// the values as they are.
func (st *shellState) geomNow(a *App, page int) shellGeom {
	width := st.lastWidth
	if width <= 0 {
		width = 1440
	}
	paneOpen := a.HasPanel() && st.closedPage.Peek() != page
	return shellGeomAtWidth(width, st.folded.Peek(), paneOpen, st.unfoldKey.Peek(), st.paneWidth.Peek())
}

// ---------------------------------------------------------------------------
// Public shell API used by the app and #62

// PaneWidth returns the current target width of the right card in DIPs
// (default kitPaneWidth = 328).
func (a *App) PaneWidth() float32 {
	return normalizePaneTargetWidth(shellStateFor(a).paneWidth.Get())
}

// EffectivePaneWidth returns the resolved content width (not the saved
// preference) at the given logical window width. Tools that need the actual
// viewport inside the card, including transitions, should read Element.Size.
func (a *App) EffectivePaneWidth(width float32) float32 {
	st := shellStateFor(a)
	if width <= shellNarrowMax {
		if width > 0 && st.toolViewOpen.Get() {
			return shellToolSheetWidth(width)
		}
		return 0
	}
	g := st.geom(a, a.Page(), width)
	if g.paneOverlay {
		return max(0, g.paneWidth-2) // floating card has a 1-DIP border on each side
	}
	return g.paneWidth
}

// SetPaneWidth updates the saved width in DIPs. Layout applies the current
// window limit without overwriting this preference when the window shrinks.
func (a *App) SetPaneWidth(w float32) {
	st := shellStateFor(a)
	st.paneWidth.Set(normalizeStoredPaneWidth(w))
	st.persistPrefs()
}

// ResetPaneWidth restores the right card to its default width (328 DIPs) and
// persists the reset in the local UI preference file.
func (a *App) ResetPaneWidth() {
	st := shellStateFor(a)
	st.paneWidth.Set(0)
	st.unfoldKey.Set(shellUnfoldKey{})
	st.persistPrefs()
}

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
	if lc := liveFor(a); lc != nil {
		watchLiveSidebarProjects(a, lc)
		tabsWatchLiveScope(a, lc)
	}

	// Changing page resets the right card to open (design: switching pages
	// leaves the panel at its default).
	ui.Watch(func() int { return a.Page() }, func(page, prev int) {
		if prev != 0 && page != prev {
			st.closedPage.Set(0)
			if liveFor(a) != nil {
				st.drawerOpen.Set(false)
				if page != 15 {
					st.liveBudgetSelected.Set(false)
				}
			}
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

func drawShell(a *App, st *shellState, page int, next func()) {
	c := ui.Current()
	size := c.Size()
	safe := c.SafeArea()
	light := page == 1
	th := newShellColors(light)

	// #147 统一快捷键：折叠侧栏只在外壳页面生效，文本输入与中文组词期间跳过。
	shortcutBind(a, shortcutActionFoldSidebar, func() {
		if liveFor(a) != nil && st.lastWidth > 0 && st.lastWidth <= shellNarrowMax {
			a.ToggleDrawer()
			return
		}
		a.ToggleFold()
	})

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
					// #199 未展开的浮层容器不参与命中，避免吞掉聊天滚轮；
					// 展开时仍由模态层隔离输入，不透传。
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
						s.ZIndex(shellOverlayZ),
					)).IgnoreInput(func() bool {
						return !shellOverlayActive(a, id)
					}).Children(func() { overlay(a) })
				}
			})
		})
		// The local notification fixture belongs to Demo only.
		if liveFor(a) == nil {
			notificationDialog(a, light)
		}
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
		drawSidebar(a, th, page, geom, st.paneDragging.Get)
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
			drawPaneResizeHandle(a, st, th, size, geom)
		})
	})
}

// drawPaneResizeHandle draws the interactive divider handle on the left edge
// of the right card, inside the inset gap. Its position tracks the same
// width as the card; only actual horizontal motion changes the preference.
func drawPaneResizeHandle(a *App, st *shellState, th shellColors, size ui.Reader[ui.Size], geom func() shellGeom) {
	p := th.p
	visible := func() bool {
		g := geom()
		return g.paneShown && g.paneWidth > 0
	}
	dragging := func() bool { return st.paneDragging.Get() }

	var (
		activeDrag bool
		changed    bool
		startX     float32
		startW     float32
		startWinW  float32
	)
	finish := func() {
		if !activeDrag {
			return
		}
		activeDrag = false
		st.paneDragging.Set(false)
		if changed {
			st.persistPrefs()
		}
	}
	ui.OnCleanup(finish)

	handle := ui.Box().Style(s.Of(
		s.Position(s.Absolute),
		s.Top(0), s.Bottom(0),
		s.Width(shellPaneHandleW),
		s.Right(func() float32 {
			g := geom()
			if !g.paneShown {
				return 0
			}
			return kitInsetGap + g.paneWidth
		}),
		s.ZIndex(shellPaneOverlayZ+2),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent),
		s.Cursor(s.CursorResizeEW),
		s.Invisible(func() bool { return !visible() }),
	)).Label("调整右侧栏宽度").Tooltip("拖动调整宽度 · 双击恢复默认").Group()

	handle.IgnoreInput(func() bool { return !visible() })
	handle.AccessHidden(func() bool { return !visible() })
	handle.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks >= 2 {
				activeDrag = false
				st.paneDragging.Set(false)
				a.ResetPaneWidth()
				return
			}
			g := st.geomNow(a, a.Page())
			if !g.paneShown || g.narrow {
				return
			}
			activeDrag = true
			changed = false
			startX = ev.Window.X
			startW = g.paneWidth
			startWinW = size.Peek().Width
			st.paneDragging.Set(true)
		case ui.PointerMove:
			if !activeDrag {
				return
			}
			winW := size.Peek().Width
			if !visible() || winW <= shellNarrowMax {
				finish()
				return
			}
			unfold := st.unfoldKey.Peek()
			keepSidebar := !st.folded.Peek() && unfold.width == winW && unfold.pane
			// Anchor the drag to the card's right edge, not to the stage's
			// left edge (which moves as the session sidebar folds).
			delta := (startX - ev.Window.X) + (winW - startWinW)
			if delta != 0 || changed {
				nextW := shellClampPaneWidth(startW+delta, shellPaneMaxFor(winW, keepSidebar))
				if nextW != st.paneWidth.Peek() {
					st.paneWidth.Set(nextW)
					changed = true
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			finish()
		}
	})

	handle.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(func() float32 {
				if dragging() {
					return 3
				}
				return 2
			}),
			s.Height(func() float32 {
				if dragging() {
					return 48
				}
				return 36
			}),
			s.Radius(999),
			s.Background(func() s.Color {
				if dragging() {
					return p.Ink.Alpha(0.55)
				}
				return p.Strong
			}),
			shellHoverMotion,
			s.GroupHover(s.Width(3), s.Height(48), s.Background(p.Muted)),
		))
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
		if liveFor(a) == nil {
			connectionBannerDynamic(a, th.light)
		}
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
			return kitInsetGap + geom().paneWidth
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
		s.When(func() bool { return st.paneDragging.Get() }, ui.Animate(nil)),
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
				// that tool or the active session identity changes (#127/#133/#243).
				ui.DynamicOn(func() string {
					return shellRightPaneKey(a, page)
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

// shellRightPaneKey returns the dependency key for the right-pane tools header
// and body. In live mode it tracks only the active project/session scope and
// active panel tab so unrelated lc.bumpUI refreshes (such as draft receipts)
// do not rebuild the panel or drop button press/focus.
func shellRightPaneKey(a *App, page int) string {
	if lc := liveFor(a); lc != nil {
		return lc.WatchScope() + "|" + lc.WatchPanelTab()
	}
	workspaceWatch(a)
	_ = a.DemoVersion().Get()
	tool := workspaceActiveToolNow(a, page)
	return workspaceCurrentSessionID(a) + "|" + tool
}

// shellNarrowWatchTool subscribes the calling binding to active tool changes
// for the narrow drawer entry and sheet label in both live and demo modes.
func shellNarrowWatchTool(a *App) {
	if lc := liveFor(a); lc != nil {
		_ = lc.WatchPanelTab()
		return
	}
	workspaceWatch(a)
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
			if liveFor(a) == nil {
				connectionBannerDynamic(a, th.light)
			}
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

package main

// 主题与显示偏好（#145、#210）。
//
// 本模块把外观偏好挂在工作台存储的 "appearance" 扩展上，同时提供不依赖 Demo
// 存储的 InitAppearance 初始化接口供真实模式与 main 使用；首次初始化时注册
// 一次，不随每次绘制重复注册。所有值都只是显示偏好，不保存凭据或会话内容。
// 默认模式为跟随系统（system），启动、会话、浮层、设置与窄窗全局一致，不随
// 路由页面编号变色；旧 v12 分页特例（01 浅色，02 至 18 深色）仅限显式样例
// 或截屏与「v12 定稿对照」手动入口，且不覆盖用户手动主题。

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	appearanceLocalKey     = "appearance.store"
	appearanceExtKey       = "appearance"
	appearanceLegacySchema = 1
	appearanceSchema       = 2
)

const (
	appearanceThemeV12    = "v12"
	appearanceThemeLight  = "light"
	appearanceThemeDark   = "dark"
	appearanceThemeSystem = "system"
)

const (
	appearanceMotionSystem  = "system"
	appearanceMotionReduced = "reduce"
	appearanceMotionFull    = "full"
)

const (
	appearanceDefaultFontPercent = 100
	appearanceDefaultZoomPercent = 100
)

var (
	appearanceFontPercents = []int{100, 112, 125}
	appearanceZoomPercents = []int{100, 110, 125}
)

// AppearancePrefs 是写入存储或通过独立初始化传入/回传的外观偏好结构。
type AppearancePrefs = appearanceSettings

// appearanceSettings 是写入工作台扩展的 JSON 结构，只保存显示偏好。
type appearanceSettings struct {
	Version     int    `json:"version"`
	Theme       string `json:"theme"`
	FontPercent int    `json:"fontPercent"`
	ZoomPercent int    `json:"zoomPercent"`
	Motion      string `json:"motion"`
}

func defaultAppearanceSettings() appearanceSettings {
	return appearanceSettings{
		Version:     appearanceSchema,
		Theme:       appearanceThemeSystem,
		FontPercent: appearanceDefaultFontPercent,
		ZoomPercent: appearanceDefaultZoomPercent,
		Motion:      appearanceMotionSystem,
	}
}

func validAppearanceTheme(v string) bool {
	switch v {
	case appearanceThemeV12, appearanceThemeLight, appearanceThemeDark, appearanceThemeSystem:
		return true
	}
	return false
}

func validAppearanceMotion(v string) bool {
	switch v {
	case appearanceMotionSystem, appearanceMotionReduced, appearanceMotionFull:
		return true
	}
	return false
}

func validPercent(v int, options []int) bool {
	for _, n := range options {
		if v == n {
			return true
		}
	}
	return false
}

func normalizeAppearanceSettings(in appearanceSettings) appearanceSettings {
	out := in
	out.Version = appearanceSchema
	if !validAppearanceTheme(out.Theme) {
		out.Theme = appearanceThemeSystem
	}
	if !validPercent(out.FontPercent, appearanceFontPercents) {
		out.FontPercent = appearanceDefaultFontPercent
	}
	if !validPercent(out.ZoomPercent, appearanceZoomPercents) {
		out.ZoomPercent = appearanceDefaultZoomPercent
	}
	if !validAppearanceMotion(out.Motion) {
		out.Motion = appearanceMotionSystem
	}
	return out
}

// migrateAppearanceSettings 校验版本并执行旧偏好迁移：
// v1 中默认的 "v12" 迁移为默认跟随系统（"system"），v1 中手动选择过的
// "light" / "dark" / "system" 原样保留；v2 保留所有合法主题值。
func migrateAppearanceSettings(in appearanceSettings) (appearanceSettings, error) {
	if in.Version < appearanceLegacySchema || in.Version > appearanceSchema {
		return appearanceSettings{}, fmt.Errorf("appearance: unsupported version %d", in.Version)
	}
	if in.Version == appearanceLegacySchema {
		if in.Theme == appearanceThemeV12 || !validAppearanceTheme(in.Theme) {
			in.Theme = appearanceThemeSystem
		}
	}
	return normalizeAppearanceSettings(in), nil
}

// appearanceState 是一个 App 的外观偏好状态，保存在 App.Local 的
// "appearance.store" 键下，后缀 .store 使 #137 重置后保留同一对象，避免
// 重复注册扩展。字段用互斥锁保护，因为工作台去抖保存会在定时器线程读取。
type appearanceState struct {
	app *App
	mu  sync.RWMutex

	theme       string
	fontPercent int
	zoomPercent int
	motion      string

	// systemLight 是系统外观解析结果（由 App.View 在绘制前更新）。
	systemLight bool
	// appliedZoom 记录上次应用到窗口的缩放百分比，0 表示尚未应用。
	appliedZoom int
	// initializing 在首次注册扩展并同步应用旧数据时为 true，避免在视图
	// body 内写信号触发 MyGo 的 owned write 诊断。
	initializing bool
	// hasPersisted 标记是否已从存储/外部配置恢复或由用户手动修改过主题，
	// 用于防止显式 -page 样例覆盖用户手动主题。
	hasPersisted bool
	// onChange 是不依赖 Demo 工作台存储的偏好变更回调（供真实模式使用）。
	onChange func(AppearancePrefs)

	rev *ui.Signal[uint64]
}

// appearanceFor 返回当前 App 的外观偏好。首次调用创建状态并注册一次
// WorkspaceExtension（Key "appearance"）；之后的绘制只读取同一对象。
func appearanceFor(a *App) *appearanceState {
	if a == nil {
		return nil
	}
	if st, ok := a.Local(appearanceLocalKey, func() any { return newAppearanceState(a) }).(*appearanceState); ok && st != nil {
		return st
	}
	return newAppearanceState(a)
}

func newAppearanceState(a *App) *appearanceState {
	def := defaultAppearanceSettings()
	st := &appearanceState{
		app:          a,
		theme:        def.Theme,
		fontPercent:  def.FontPercent,
		zoomPercent:  def.ZoomPercent,
		motion:       def.Motion,
		initializing: true,
		rev:          ui.NewSignal(uint64(0)),
	}
	_ = a.RegisterWorkspaceExtension(WorkspaceExtension{
		Key:   appearanceExtKey,
		Save:  func() (any, error) { return st.Settings(), nil },
		Load:  func(raw json.RawMessage) error { return st.Restore(raw) },
		Reset: func() { st.Reset() },
	})
	st.mu.Lock()
	st.initializing = false
	st.mu.Unlock()
	return st
}

// Settings 返回当前外观设置快照。
func (st *appearanceState) Settings() appearanceSettings {
	if st == nil {
		return defaultAppearanceSettings()
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return appearanceSettings{
		Version:     appearanceSchema,
		Theme:       st.theme,
		FontPercent: st.fontPercent,
		ZoomPercent: st.zoomPercent,
		Motion:      st.motion,
	}
}

// Restore 从工作台扩展恢复外观设置；版本或类型不符时返回错误，由存储保护。
func (st *appearanceState) Restore(raw json.RawMessage) error {
	var in appearanceSettings
	if err := json.Unmarshal(raw, &in); err != nil {
		return fmt.Errorf("appearance: decode: %w", err)
	}
	norm, err := migrateAppearanceSettings(in)
	if err != nil {
		return err
	}
	return st.applyNormalized(norm, true)
}

func (st *appearanceState) applyNormalized(norm appearanceSettings, persisted bool) error {
	st.mu.Lock()
	st.theme = norm.Theme
	st.fontPercent = norm.FontPercent
	st.zoomPercent = norm.ZoomPercent
	st.motion = norm.Motion
	if persisted {
		st.hasPersisted = true
	}
	init := st.initializing
	st.mu.Unlock()
	if !init {
		st.bump()
	}
	return nil
}

// Reset 恢复默认外观，供工作台安全重置调用。
func (st *appearanceState) Reset() {
	if st == nil {
		return
	}
	def := defaultAppearanceSettings()
	st.mu.Lock()
	st.theme = def.Theme
	st.fontPercent = def.FontPercent
	st.zoomPercent = def.ZoomPercent
	st.motion = def.Motion
	st.hasPersisted = false
	cb := st.onChange
	st.mu.Unlock()
	st.bump()
	if cb != nil {
		cb(def)
	}
}

func (st *appearanceState) bump() {
	if st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *appearanceState) touch() {
	if st.app != nil && liveFor(st.app) == nil {
		_ = st.app.WorkspaceStore().Touch()
	}
	st.mu.RLock()
	cb := st.onChange
	st.mu.RUnlock()
	if cb != nil {
		cb(st.Settings())
	}
}

func (st *appearanceState) Theme() string {
	if st == nil {
		return appearanceThemeSystem
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.theme
}

func (st *appearanceState) FontPercent() int {
	if st == nil {
		return appearanceDefaultFontPercent
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.fontPercent
}

func (st *appearanceState) ZoomPercent() int {
	if st == nil {
		return appearanceDefaultZoomPercent
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.zoomPercent
}

func (st *appearanceState) Motion() string {
	if st == nil {
		return appearanceMotionSystem
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.motion
}

func (st *appearanceState) SetTheme(theme string) {
	if !validAppearanceTheme(theme) || st == nil {
		return
	}
	st.mu.Lock()
	changed := st.theme != theme
	st.theme = theme
	st.hasPersisted = true
	st.mu.Unlock()
	if !changed {
		return
	}
	st.bump()
	st.touch()
}

func (st *appearanceState) SetFontPercent(percent int) {
	if !validPercent(percent, appearanceFontPercents) || st == nil {
		return
	}
	st.mu.Lock()
	if st.fontPercent == percent {
		st.mu.Unlock()
		return
	}
	st.fontPercent = percent
	st.mu.Unlock()
	st.bump()
	st.touch()
}

func (st *appearanceState) SetZoomPercent(percent int) {
	if !validPercent(percent, appearanceZoomPercents) || st == nil {
		return
	}
	st.mu.Lock()
	if st.zoomPercent == percent {
		st.mu.Unlock()
		return
	}
	st.zoomPercent = percent
	st.mu.Unlock()
	st.bump()
	st.touch()
}

func (st *appearanceState) SetMotion(motion string) {
	if !validAppearanceMotion(motion) || st == nil {
		return
	}
	st.mu.Lock()
	if st.motion == motion {
		st.mu.Unlock()
		return
	}
	st.motion = motion
	st.mu.Unlock()
	st.bump()
	st.touch()
}

// AppearanceOptions 用于不依赖 Demo 工作台存储初始化外观偏好（供真实模式与 main 使用）。
type AppearanceOptions struct {
	// Initial 可选初始偏好；传入 Version=1 时会自动迁移到当前版本。
	Initial *AppearancePrefs
	// Raw 可选初始偏好 JSON；优先级高于 Initial。
	Raw json.RawMessage
	// OnChange 在主题、字号、缩放、动效修改或重置时触发，不依赖 WorkspaceStore。
	OnChange func(AppearancePrefs)
}

// InitAppearance 为 App 初始化外观偏好，不依赖 Demo 的 WorkspaceStore。
// 真实模式可在连接服务或读取独立配置后调用，保留主题解析、缩放与动效绑定。
func InitAppearance(a *App, opts AppearanceOptions) (*appearanceState, error) {
	st := appearanceFor(a)
	if st == nil {
		return nil, fmt.Errorf("appearance: app is nil")
	}
	if opts.OnChange != nil {
		st.mu.Lock()
		st.onChange = opts.OnChange
		st.mu.Unlock()
	}
	if len(opts.Raw) > 0 {
		if err := st.Restore(opts.Raw); err != nil {
			return st, err
		}
		return st, nil
	}
	if opts.Initial != nil {
		norm, err := migrateAppearanceSettings(*opts.Initial)
		if err != nil {
			return st, err
		}
		_ = st.applyNormalized(norm, true)
	}
	return st, nil
}

// applySampleAppearance 仅用于显式 -page 样例启动或 -capture 截屏：
// 当尚未恢复或设置用户手动主题时切到 v12 分页样例，且不覆盖用户手动主题。
func applySampleAppearance(a *App) {
	st := appearanceFor(a)
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.hasPersisted {
		st.mu.Unlock()
		return
	}
	changed := st.theme != appearanceThemeV12
	st.theme = appearanceThemeV12
	st.mu.Unlock()
	if changed {
		st.bump()
	}
}

// AppearanceThemeInfo 描述当前解析后的主题状态，供自绘标题栏、浮层、设置、
// 窄窗与真实模式主窗口统一读取主题来源。
type AppearanceThemeInfo struct {
	Mode    string // 当前偏好模式："system" | "light" | "dark" | "v12"
	IsLight bool   // 当前解析是否为浅色
	IsDark  bool   // 当前解析是否为深色
	Colors  Colors // 解析后的 Mio 调色板
}

// appearanceThemeInfo 返回 App 当前解析后的主题信息；在全局模式下各页一致，
// 仅在 v12 对照模式下按当前页（01 浅色、其余深色）解析。
func appearanceThemeInfo(a *App) AppearanceThemeInfo {
	st := activeAppearanceState()
	page := defaultPage
	if a != nil {
		st = appearanceFor(a)
		if p := a.Page(); p > 0 {
			page = p
		}
	}
	mode := appearanceThemeSystem
	if st != nil {
		mode = st.Theme()
	}
	var light bool
	if mode == appearanceThemeV12 {
		light = page == 1
	} else {
		light = appearanceGlobalLight(st)
	}
	return AppearanceThemeInfo{
		Mode:    mode,
		IsLight: light,
		IsDark:  !light,
		Colors:  paletteBase(light),
	}
}

// appearanceTitlebarTheme 返回自绘标题栏与窗口图标应遵循的主题信息。
func appearanceTitlebarTheme(a *App) AppearanceThemeInfo {
	return appearanceThemeInfo(a)
}

const appearanceClientFileName = "appearance.json"

// clientAppearancePath 返回真实模式独立外观配置文件路径（不碰 Demo 存储）。
func clientAppearancePath(clientDir string) string {
	dir := strings.TrimSpace(clientDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Clean(dir), appearanceClientFileName)
}

// attachClientAppearance 在真实模式（MIO_CLIENT_DIR 非空）下从独立文件读取并
// 持久化外观偏好（主题、字号、缩放与减弱动效），不依赖也不触碰 Demo 存储。
func attachClientAppearance(a *App, clientDir string) error {
	path := clientAppearancePath(clientDir)
	if path == "" {
		return nil
	}
	var raw json.RawMessage
	var readErr error
	data, err := os.ReadFile(path)
	if err == nil {
		raw = json.RawMessage(data)
	} else if !os.IsNotExist(err) {
		readErr = fmt.Errorf("read %s: %w", path, err)
	}
	var initErr error
	_, initErr = InitAppearance(a, AppearanceOptions{
		Raw: raw,
		OnChange: func(prefs AppearancePrefs) {
			_ = writeAppearanceFile(path, prefs)
		},
	})
	if readErr != nil {
		return readErr
	}
	return initErr
}

func writeAppearanceFile(path string, prefs AppearancePrefs) error {
	return writeClientPrefsFile(path, prefs)
}

// writeClientPrefsFile atomically replaces one client-only preference file.
func writeClientPrefsFile(path string, prefs any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".prefs-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ResetThemeV12 是「v12 定稿对照」入口：只恢复主题到定稿映射，保留字号、
// 缩放与减弱动效偏好。
func (st *appearanceState) ResetThemeV12() {
	st.SetTheme(appearanceThemeV12)
}

func (st *appearanceState) systemIsLight() bool {
	if st == nil {
		return false
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.systemLight
}

func (st *appearanceState) setSystemLight(light bool) {
	if st == nil {
		return
	}
	st.mu.Lock()
	st.systemLight = light
	st.mu.Unlock()
}

// ---------------------------------------------------------------------------
// 活动外观（供 palette 与 kit 在绘制期解析）

var activeAppearance *appearanceState

func appearanceSetActive(st *appearanceState) {
	activeAppearance = st
}

// appearanceResetActive 清空活动外观，测试清理时使用。
func appearanceResetActive() {
	activeAppearance = nil
}

func activeAppearanceState() *appearanceState {
	return activeAppearance
}

// effectiveLight 解析页面请求的设计明暗（v12：01 浅色，其余深色）与全局
// 主题的关系：定稿模式保持入参，浅色/深色/跟随系统覆盖所有页面。
func effectiveLight(light bool) bool {
	st := activeAppearance
	if st == nil {
		return light
	}
	switch st.Theme() {
	case appearanceThemeLight:
		return true
	case appearanceThemeDark:
		return false
	case appearanceThemeSystem:
		return st.systemIsLight()
	default:
		return light
	}
}

// appearanceFontScale 返回当前字号倍率（标准 1.0）。
func appearanceFontScale() float32 {
	st := activeAppearance
	if st == nil {
		return 1
	}
	return float32(st.FontPercent()) / 100
}

// kitFont 按字号偏好缩放定稿字号，保留两位小数以减少布局抖动。
func kitFont(px float32) float32 {
	scale := appearanceFontScale()
	if scale == 1 {
		return px
	}
	return float32(math.Round(float64(px*scale)*100)) / 100
}

// appearanceResolvedLight 返回当前页面的实际明暗（用于 shell/页面判断）。
func appearanceResolvedLight(light bool) bool {
	return palette(light).IsLight()
}

// appearanceGlobalLight 返回全局模式下的明暗；v12 模式以深色为根默认，
// 具体页面由 shell 与 page18 的 Themed 按页面解析。
func appearanceGlobalLight(st *appearanceState) bool {
	if st == nil {
		return false
	}
	switch st.Theme() {
	case appearanceThemeLight:
		return true
	case appearanceThemeDark:
		return false
	case appearanceThemeSystem:
		return st.systemIsLight()
	default:
		return false
	}
}

// appearanceKey 是顶层重建键：外观版本变化或系统明暗变化时重建界面。
type appearanceKey struct {
	rev        uint64
	systemDark bool
}

// applyAppearanceWindow 在绘制前应用窗口主题、缩放与减弱动效。主题使用
// Themed 包裹根内容，窗口本身始终跟随即时系统明暗，便于「跟随系统」解析。
func applyAppearanceWindow(a *App, st *appearanceState, key appearanceKey) {
	if st == nil {
		return
	}
	c := ui.Current()
	st.setSystemLight(!key.systemDark)

	zoom := st.ZoomPercent()
	st.mu.RLock()
	applied := st.appliedZoom
	st.mu.RUnlock()
	if zoom != applied {
		z := float32(zoom) / 100
		if z <= 0 {
			z = 1
		}
		c.SetZoom(z)
		st.mu.Lock()
		st.appliedZoom = zoom
		st.mu.Unlock()
	}
	switch st.Motion() {
	case appearanceMotionReduced:
		c.SetMotion(ui.MotionReduced)
	case appearanceMotionFull:
		c.SetMotion(ui.MotionFull)
	default:
		c.SetMotion(ui.MotionSystem)
	}
}

// appearanceRootTheme 返回根容器使用的主题，随全局主题与字号变化。
func appearanceRootTheme(st *appearanceState) *ui.Theme {
	light := appearanceGlobalLight(st)
	return kitThemeFor(paletteBase(light), appearanceFontScale())
}

// applySystemThemes 让窗口跟随系统外观，用于读取系统明暗与系统主题变化。
func applySystemThemes(c *ui.Context, st *appearanceState) {
	scale := float32(1)
	if st != nil {
		scale = float32(st.FontPercent()) / 100
	}
	c.SetThemes(kitThemeFor(lightColors, scale), kitThemeFor(darkColors, scale))
}

// ---------------------------------------------------------------------------
// 外观设置区块（page20 的 appearance 键）

func init() {
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: "appearance", Title: "外观", Draw: p20AppearanceSection,
	})
}

// DrawAppearancePrefs renders the shared appearance group without business data.
func DrawAppearancePrefs(a *App, c Colors) {
	p20AppearanceSection(a, c)
}

// DrawAppearancePrefsPage is the real-mode settings page. Only Demo's page
// adds the unrelated workspace storage controls to the shared layout.
func DrawAppearancePrefsPage(a *App) {
	c := palette(false)
	drawPrefsPage(c, func() {
		drawPrefsGroup(c, "外观", func() { DrawAppearancePrefs(a, c) })
		drawPrefsGroup(c, "快捷键", func() { shortcutPrefsSection(a, c) })
	})
}

func drawPrefsPage(c Colors, content func()) {
	size := ui.Current().Size()
	ui.ScrollView().Label("工作台偏好").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(c.Card), s.Font(kitFontSans),
		s.Dynamic(func() s.Attr {
			if size.Get().Width <= shellNarrowMax {
				return s.Padding(16, 16, 32)
			}
			return s.Padding(32, 40, 40)
		}),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(16)).Children(func() {
			kitHeading(c.IsLight(), "工作台偏好").Style(s.FontSize(kitFont(20)))
			content()
		})
	})
}

func drawPrefsGroup(c Colors, title string, content func()) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(c.IsLight(), title).Style(
			s.PaddingBottom(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
		)
		content()
	})
}

// prefsRow uses the same layout for selections and shortcut recordings.
func prefsRow(c Colors, label string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.MinHeight(56), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Gap(8), s.Padding(5, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink))
		control()
	})
}

func prefsControlWidth() s.Attr {
	size := ui.Current().Size()
	return s.Width(func() float32 {
		if size.Get().Width <= shellNarrowMax {
			return 152
		}
		return 176
	})
}

func prefsSelect(c Colors, label, current string, values []string, name func(string) string, onChange func(string)) {
	selected := ui.NewSignal(current)
	prefsRow(c, label, func() {
		ui.SelectNamed(selected, values, name).Label(label).Style(
			prefsControlWidth(), s.NoShrink(true), s.Height(44), s.Radius(kitRadiusInner),
			s.Background(c.Elevated), s.BorderColor(c.Strong),
			s.FontSize(kitFont(kitSizeBody)), s.FontFeatures("tnum"),
		).OnChange(func() { onChange(selected.Peek()) })
	})
}

func prefsPercentSelect(c Colors, label string, percent int, options []int, name func(string) string, set func(int)) {
	values := make([]string, 0, len(options))
	for _, n := range options {
		values = append(values, strconv.Itoa(n))
	}
	prefsSelect(c, label, strconv.Itoa(percent), values, name, func(value string) {
		if n, err := strconv.Atoi(value); err == nil {
			set(n)
		}
	})
}

// p20AppearanceSection keeps the three motion modes, including the system
// default, so a binary switch cannot accidentally force motion back on.
func p20AppearanceSection(a *App, c Colors) {
	st := appearanceFor(a)
	ui.Dynamic(func() {
		_ = st.rev.Get()
		prefs := st.Settings()
		theme := prefs.Theme
		if theme == appearanceThemeV12 {
			// The internal sample theme is not a user preference option.
			if c.IsLight() {
				theme = appearanceThemeLight
			} else {
				theme = appearanceThemeDark
			}
		}
		prefsSelect(c, "主题模式", theme, []string{appearanceThemeSystem, appearanceThemeLight, appearanceThemeDark}, func(value string) string {
			switch value {
			case appearanceThemeLight:
				return "浅色"
			case appearanceThemeDark:
				return "深色"
			default:
				return "跟随系统"
			}
		}, st.SetTheme)
		prefsPercentSelect(c, "字号", prefs.FontPercent, appearanceFontPercents, func(value string) string {
			label := "标准"
			switch value {
			case "112":
				label = "大"
			case "125":
				label = "特大"
			}
			return label + " · " + value + "%"
		}, st.SetFontPercent)
		prefsPercentSelect(c, "界面缩放", prefs.ZoomPercent, appearanceZoomPercents, func(value string) string { return value + "%" }, st.SetZoomPercent)
		prefsSelect(c, "动效", prefs.Motion, []string{appearanceMotionSystem, appearanceMotionReduced, appearanceMotionFull}, func(value string) string {
			switch value {
			case appearanceMotionReduced:
				return "减弱动效"
			case appearanceMotionFull:
				return "完整动效"
			default:
				return "系统默认"
			}
		}, st.SetMotion)
	})
}

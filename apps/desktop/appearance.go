package main

// 主题与显示偏好（#145）。
//
// 本模块把外观偏好挂在工作台存储的 "appearance" 扩展上，首次初始化时注册
// 一次，不随每次绘制重复注册；所有值都只是本地模拟设置，不保存凭据或会话
// 内容。App.View 在开始绘制前应用窗口主题、字号、界面缩放与减弱动效，并按
// 外观版本重建界面，使各页、工具、弹层与窄窗使用同一套解析后的调色板。
// 默认模式是 v12 定稿对照（01 浅色，02 至 18 深色），保留第一阶段回归。

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	appearanceLocalKey = "appearance.store"
	appearanceExtKey   = "appearance"
	appearanceSchema   = 1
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
		Theme:       appearanceThemeV12,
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
		out.Theme = appearanceThemeV12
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
	if in.Version != appearanceSchema {
		return fmt.Errorf("appearance: unsupported version %d", in.Version)
	}
	norm := normalizeAppearanceSettings(in)
	st.mu.Lock()
	st.theme = norm.Theme
	st.fontPercent = norm.FontPercent
	st.zoomPercent = norm.ZoomPercent
	st.motion = norm.Motion
	st.mu.Unlock()
	st.mu.RLock()
	init := st.initializing
	st.mu.RUnlock()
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
	st.mu.Unlock()
	st.bump()
}

func (st *appearanceState) bump() {
	if st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

func (st *appearanceState) touch() {
	if st.app != nil {
		_ = st.app.WorkspaceStore().Touch()
	}
}

func (st *appearanceState) Theme() string {
	if st == nil {
		return appearanceThemeV12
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
	if st.theme == theme {
		st.mu.Unlock()
		return
	}
	st.theme = theme
	st.mu.Unlock()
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

func appearanceThemeSummary(st *appearanceState) string {
	if st == nil {
		return "01 浅色，02 至 18 深色"
	}
	switch st.Theme() {
	case appearanceThemeLight:
		return "所有页面浅色"
	case appearanceThemeDark:
		return "所有页面深色"
	case appearanceThemeSystem:
		if st.systemIsLight() {
			return "跟随系统（当前浅色）"
		}
		return "跟随系统（当前深色）"
	default:
		return "01 浅色，02 至 18 深色"
	}
}

func appearanceFontLabel(percent int) string {
	switch percent {
	case 112:
		return "大 · 112%"
	case 125:
		return "特大 · 125%"
	default:
		return "标准 · 100%"
	}
}

func appearanceMotionLabel(motion string) string {
	switch motion {
	case appearanceMotionReduced:
		return "减弱动效"
	case appearanceMotionFull:
		return "完整动效"
	default:
		return "跟随系统"
	}
}

func appearanceChoiceButton(light bool, selected bool, label string, onClick func()) ui.Element {
	kind := kitBtnSecondary
	if selected {
		kind = kitBtnPrimary
	}
	el := kitButton(light, kind, label, onClick)
	el.Checked(selected)
	return el
}

func appearanceInfoRow(label, value string, mono bool, c Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(4, 0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)).Children(func() {
		ui.Text(label).Style(
			s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		style := []s.Attr{
			s.NoShrink(true), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(c.Muted), s.FontFeatures("tnum"),
		}
		if mono {
			style[1] = s.Font(kitFontMono)
		}
		ui.Text(value).Style(style...)
	})
}

func appearanceChoiceRow(light bool, title string, c Colors, children func()) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Wrap(true),
	)).Children(func() {
		ui.Text(title).Style(
			s.Width(64), s.NoShrink(true), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Row().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Gap(6), s.Align(s.Center),
		)).Children(children)
	})
}

// p20AppearanceSection 是第 20 页「外观」区块的正式内容：主题模式（含 v12
// 对照入口）、字号、界面缩放与减弱动效，全部即时生效并持久化。
func p20AppearanceSection(a *App, c Colors) {
	st := appearanceFor(a)
	light := c.IsLight()
	ui.Dynamic(func() {
		if st != nil && st.rev != nil {
			_ = st.rev.Get()
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			appearanceInfoRow("当前主题", appearanceThemeSummary(st), false, c)
			appearanceChoiceRow(light, "主题模式", c, func() {
				theme := st.Theme()
				appearanceChoiceButton(light, theme == appearanceThemeLight, "浅色", func() { st.SetTheme(appearanceThemeLight) })
				appearanceChoiceButton(light, theme == appearanceThemeDark, "深色", func() { st.SetTheme(appearanceThemeDark) })
				appearanceChoiceButton(light, theme == appearanceThemeSystem, "跟随系统", func() { st.SetTheme(appearanceThemeSystem) })
				appearanceChoiceButton(light, theme == appearanceThemeV12, "v12 定稿对照", func() { st.ResetThemeV12() })
			})
			appearanceChoiceRow(light, "字号", c, func() {
				font := st.FontPercent()
				appearanceChoiceButton(light, font == 100, "标准", func() { st.SetFontPercent(100) })
				appearanceChoiceButton(light, font == 112, "大", func() { st.SetFontPercent(112) })
				appearanceChoiceButton(light, font == 125, "特大", func() { st.SetFontPercent(125) })
			})
			appearanceChoiceRow(light, "界面缩放", c, func() {
				zoom := st.ZoomPercent()
				appearanceChoiceButton(light, zoom == 100, "100%", func() { st.SetZoomPercent(100) })
				appearanceChoiceButton(light, zoom == 110, "110%", func() { st.SetZoomPercent(110) })
				appearanceChoiceButton(light, zoom == 125, "125%", func() { st.SetZoomPercent(125) })
			})
			appearanceChoiceRow(light, "减弱动效", c, func() {
				motion := st.Motion()
				appearanceChoiceButton(light, motion == appearanceMotionSystem, "系统默认", func() { st.SetMotion(appearanceMotionSystem) })
				appearanceChoiceButton(light, motion == appearanceMotionReduced, "减弱动效", func() { st.SetMotion(appearanceMotionReduced) })
				appearanceChoiceButton(light, motion == appearanceMotionFull, "完整动效", func() { st.SetMotion(appearanceMotionFull) })
			})
			ui.Text("当前："+appearanceFontLabel(st.FontPercent())+" · 缩放 "+
				strings.TrimSpace(fmt.Sprintf("%d%%", st.ZoomPercent()))+" · "+appearanceMotionLabel(st.Motion())+
				"。偏好保存在本地演示存储，重启恢复；v12 定稿对照保持 01 浅色，02 至 18 深色。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.MarginTop(4),
			)
		})
	})
}

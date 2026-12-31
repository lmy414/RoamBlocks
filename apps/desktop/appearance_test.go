package main

// #145 主题与显示偏好回归：外观区块的真实控件、全局明暗/系统主题、
// 字号/缩放/减弱动效、重启恢复、v12 对照入口、重置边界与窄窗输入器。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func appearanceTestApp(t *testing.T) *App {
	t.Helper()
	t.Cleanup(appearanceResetActive)
	return NewApp()
}

func appearanceFrameBG(t *testing.T, tt *ui.Tester) (r, g, b uint8) {
	t.Helper()
	img := tt.Image()
	c := img.RGBAAt(2, 2)
	return c.R, c.G, c.B
}

func appearanceGround(c Colors) (uint8, uint8, uint8) {
	return c.Ground.R, c.Ground.G, c.Ground.B
}

func appearanceSameGround(r, g, b uint8, c Colors) bool {
	gr, gg, gb := appearanceGround(c)
	return r == gr && g == gg && b == gb
}

func TestAppearanceSectionControlsAndV12Entry(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()

	for _, want := range []string{
		"外观", "当前主题", "01 浅色，02 至 18 深色",
		"主题模式", "浅色", "深色", "跟随系统", "v12 定稿对照",
		"字号", "标准", "大", "特大", "界面缩放", "100%", "110%", "125%",
		"减弱动效", "系统默认", "减弱动效", "完整动效",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("appearance section missing %q; texts %q", want, tt.Texts())
		}
	}
	checkViewClean(t, tt)

	// 深色覆盖所有页面：当前页（20 深色设计）与原本浅色的 01 页都是深色。
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click 深色: %v", err)
	}
	tt.Frame()
	st := appearanceFor(a)
	if st.Theme() != appearanceThemeDark {
		t.Fatalf("theme = %q, want dark", st.Theme())
	}
	if palette(false).IsLight() || palette(true).IsLight() {
		t.Errorf("dark mode did not resolve both palettes to dark")
	}
	if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(false)) {
		t.Errorf("dark 20 page ground = %02x%02x%02x, want light / dark", r, g, b)
	}

	// 浅色覆盖所有页面，包括原本深色的 02、08、18 与窄窗。
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色: %v", err)
	}
	tt.Frame()
	if st.Theme() != appearanceThemeLight || !palette(false).IsLight() || !palette(true).IsLight() {
		t.Fatalf("light mode not resolved: %q", st.Theme())
	}
	for _, page := range []int{1, 2, 8, 14, 18, prefsPage, ownerPage} {
		a.GoTo(page)
		tt.Frame()
		if !palette(false).IsLight() {
			t.Errorf("page %d did not use the light palette", page)
		}
		if page == 8 {
			if _, ok := tt.Find("命令面板"); !ok {
				t.Errorf("page 08 command palette missing in light mode")
			}
			continue
		}
		if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(true)) {
			t.Errorf("page %d light ground = %02x%02x%02x", page, r, g, b)
		}
	}
	// 切页不改变全局主题的底色。
	a.GoTo(1)
	tt.Frame()
	r1, g1, b1 := appearanceFrameBG(t, tt)
	a.GoTo(2)
	tt.Frame()
	r2, g2, b2 := appearanceFrameBG(t, tt)
	if r1 != r2 || g1 != g2 || b1 != b2 {
		t.Errorf("page switch changed ground in light mode: %02x%02x%02x vs %02x%02x%02x", r1, g1, b1, r2, g2, b2)
	}

	// v12 定稿对照入口恢复 01 浅色、其余深色。
	a.GoTo(prefsPage)
	tt.Frame()
	if err := tt.Click("v12 定稿对照"); err != nil {
		t.Fatalf("click v12 定稿对照: %v", err)
	}
	tt.Frame()
	if st.Theme() != appearanceThemeV12 {
		t.Fatalf("theme = %q, want v12", st.Theme())
	}
	a.GoTo(1)
	tt.Frame()
	if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(true)) {
		t.Errorf("v12 page 01 ground = %02x%02x%02x, want light", r, g, b)
	}
	a.GoTo(2)
	tt.Frame()
	if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(false)) {
		t.Errorf("v12 page 02 ground = %02x%02x%02x, want dark", r, g, b)
	}
}

func TestAppearanceSystemThemeFollowsDesktop(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(appearanceThemeSystem)
	a.startAt(2)
	tt := testerFor(t, a, 1000, 800)
	tt.SetDark(true)
	tt.Frame()
	if palette(false).IsLight() {
		t.Errorf("system dark mode resolved light")
	}
	if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(false)) {
		t.Errorf("system dark ground = %02x%02x%02x", r, g, b)
	}
	tt.SetDark(false)
	tt.Frame()
	if !palette(false).IsLight() {
		t.Errorf("system light mode resolved dark")
	}
	if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, paletteBase(true)) {
		t.Errorf("system light ground = %02x%02x%02x", r, g, b)
	}
}

func TestAppearancePersistenceRestartAndReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop-demo.json")
	a := appearanceTestApp(t)
	ws := attachWorkspaceStore(a, path)
	st := appearanceFor(a)
	if got := st.Settings(); got.Theme != appearanceThemeV12 || got.FontPercent != 100 || got.ZoomPercent != 100 || got.Motion != appearanceMotionSystem {
		t.Fatalf("default settings = %+v", got)
	}

	st.SetTheme(appearanceThemeLight)
	st.SetFontPercent(125)
	st.SetZoomPercent(110)
	st.SetMotion(appearanceMotionReduced)
	if err := ws.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace: %v", err)
	}
	var doc workspaceDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}
	raw, ok := doc.Extensions[appearanceExtKey]
	if !ok {
		t.Fatalf("appearance extension missing from %s", data)
	}
	var saved appearanceSettings
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode appearance: %v", err)
	}
	if saved.Theme != appearanceThemeLight || saved.FontPercent != 125 || saved.ZoomPercent != 110 || saved.Motion != appearanceMotionReduced {
		t.Fatalf("saved appearance = %+v", saved)
	}
	if strings.Contains(string(data), "token") || strings.Contains(string(data), "password") {
		t.Errorf("appearance storage contains unexpected secrets")
	}

	// 重启恢复：新 App 挂同一演示文件，外观在首次绘制前恢复。
	b := appearanceTestApp(t)
	ws2 := attachWorkspaceStore(b, path)
	st2 := appearanceFor(b)
	if ws2 == nil {
		t.Fatal("attach workspace failed")
	}
	a.startAt(prefsPage)
	tt := testerFor(t, b, 1440, 900)
	tt.Frame()
	got := st2.Settings()
	if got.Theme != appearanceThemeLight || got.FontPercent != 125 || got.ZoomPercent != 110 || got.Motion != appearanceMotionReduced {
		t.Fatalf("restored settings = %+v", got)
	}
	st2.mu.RLock()
	appliedZoom := st2.appliedZoom
	st2.mu.RUnlock()
	if appliedZoom != 110 {
		t.Errorf("restored zoom not applied to window: %d", appliedZoom)
	}
	if !palette(false).IsLight() {
		t.Errorf("restored light theme not active")
	}

	// #137 站点重置调用扩展 Reset 后回到默认外观，并保留同一扩展对象，
	// 之后继续绘制或再次取用不会重复注册。
	before := st2
	if err := b.ResetWorkspace(); err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if appearanceFor(b) != before {
		t.Errorf("appearance store object changed across reset")
	}
	after := st2.Settings()
	if after.Theme != appearanceThemeV12 || after.FontPercent != 100 || after.ZoomPercent != 100 || after.Motion != appearanceMotionSystem {
		t.Errorf("settings after reset = %+v", after)
	}
	tt.Frame()
	if palette(false).IsLight() {
		t.Errorf("reset appearance did not return to v12 dark page default")
	}
	checkViewClean(t, tt)
}

func TestAppearanceNormalizesInvalidValues(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	if err := st.Restore(json.RawMessage(`{"version":1,"theme":"bogus","fontPercent":999,"zoomPercent":-5,"motion":"fast"}`)); err != nil {
		t.Fatalf("restore invalid values: %v", err)
	}
	got := st.Settings()
	if got.Theme != appearanceThemeV12 || got.FontPercent != 100 || got.ZoomPercent != 100 || got.Motion != appearanceMotionSystem {
		t.Errorf("normalized = %+v", got)
	}
	if err := st.Restore(json.RawMessage(`{"version":9,"theme":"light"}`)); err == nil {
		t.Errorf("unsupported version accepted")
	}
	if err := st.Restore(json.RawMessage(`{`)); err == nil {
		t.Errorf("malformed JSON accepted")
	}
}

func TestAppearanceNarrowComposerAndDisplayPrefs(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	a.startAt(1)
	tt := testerFor(t, a, 390, 480)
	tt.Frame()

	// 390×480 窗口加 125% 缩放与最大字号时，发送按钮必须完整留在窗口内，
	// 不被输入器挤掉，且能真实点按发送。Find 返回窗口 DIPs。
	const contentW, contentH = float32(390), float32(480)
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatalf("send button missing at 390x480 with max font/zoom; texts %q", tt.Texts())
	}
	if send.W <= 0 || send.H <= 0 || send.X < 0 || send.Y < 0 || send.X+send.W > contentW || send.Y+send.H > contentH {
		t.Errorf("send button squeezed/outside 390x480 at max prefs: %+v", send)
	}
	if send.W < 20 || send.H < 20 {
		t.Errorf("send button too small at max prefs: %+v", send)
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatalf("focus composer at max prefs: %v", err)
	}
	tt.Type("窄窗最大偏好发送")
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("click send at max prefs: %v", err)
	}
	tt.Frame()
	if got := a.Demo().Draft(SessionMioMain); got != "" {
		t.Errorf("draft after narrow send = %q, want empty", got)
	}
	found := false
	for _, m := range a.Demo().Session(SessionMioMain).Messages {
		if m != nil && strings.Contains(composerMessageText(m), "窄窗最大偏好发送") {
			found = true
		}
	}
	if !found {
		t.Errorf("clicked send did not append the message")
	}

	// 从设置的外观区块恢复标准字号与 100% 缩放。
	a.GoTo(prefsPage)
	tt.Frame()
	ownerClickScrolled(t, tt, "标准", contentW, contentH)
	tt.Frame()
	if st.FontPercent() != 100 {
		t.Errorf("font percent after 标准 = %d, want 100", st.FontPercent())
	}
	ownerClickScrolled(t, tt, "100%", 390/1.25, contentH)
	tt.Frame()
	if st.ZoomPercent() != 100 {
		t.Errorf("zoom percent after 100%% = %d, want 100", st.ZoomPercent())
	}
	// 110% 与减小动效控件也可点按。
	ownerClickScrolled(t, tt, "110%", contentW, contentH)
	tt.Frame()
	if st.ZoomPercent() != 110 {
		t.Errorf("zoom percent after click = %d, want 110", st.ZoomPercent())
	}
	ownerClickScrolled(t, tt, "减弱动效", 390/1.1, 480/1.1)
	tt.Frame()
	if st.Motion() != appearanceMotionReduced {
		t.Errorf("motion after click = %q, want reduce", st.Motion())
	}
	checkViewClean(t, tt)
}

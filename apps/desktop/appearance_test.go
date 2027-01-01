package main

// #145 主题与显示偏好回归：外观区块的真实控件、全局明暗/系统主题、
// 字号/缩放/减弱动效、重启恢复、v12 对照入口、重置边界与窄窗输入器。

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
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

func prefsTestChoose(t *testing.T, tt *ui.Tester, label, option string, width, height float32) {
	t.Helper()
	ownerClickScrolled(t, tt, label, width, height)
	if err := tt.Click(option); err != nil {
		t.Fatalf("select %q in %q: %v", option, label, err)
	}
	tt.Frame()
}

func TestAppearanceSectionControlsAndV12Entry(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()

	for _, want := range []string{
		"外观", "主题模式", "跟随系统", "字号", "标准 · 100%", "界面缩放", "100%", "动效", "系统默认",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("appearance section missing %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasExactText("v12 定稿对照") {
		t.Errorf("normal appearance UI should not expose v12 定稿对照 entry")
	}
	checkViewClean(t, tt)

	// 深色覆盖所有页面：当前页（20 深色设计）与原本浅色的 01 页都是深色。
	prefsTestChoose(t, tt, "主题模式", "深色", 1440, 900)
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
	prefsTestChoose(t, tt, "主题模式", "浅色", 1440, 900)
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

	// 独立样例回归仍可通过内部 v12 映射验证（01 浅色、其余深色）。
	st.ResetThemeV12()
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
	ws := wsTestAttachOn(t, a, path)
	st := appearanceFor(a)
	if got := st.Settings(); got.Version != appearanceSchema || got.Theme != appearanceThemeSystem || got.FontPercent != 100 || got.ZoomPercent != 100 || got.Motion != appearanceMotionSystem {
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
	ws2 := wsTestAttachOn(t, b, path)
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
	if after.Theme != appearanceThemeSystem || after.FontPercent != 100 || after.ZoomPercent != 100 || after.Motion != appearanceMotionSystem {
		t.Errorf("settings after reset = %+v", after)
	}
	tt.SetDark(true)
	tt.Frame()
	if palette(false).IsLight() {
		t.Errorf("reset appearance did not follow system dark default")
	}
	tt.SetDark(false)
	tt.Frame()
	if !palette(false).IsLight() {
		t.Errorf("reset appearance did not follow system light default")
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
	if got.Version != appearanceSchema || got.Theme != appearanceThemeSystem || got.FontPercent != 100 || got.ZoomPercent != 100 || got.Motion != appearanceMotionSystem {
		t.Errorf("normalized = %+v", got)
	}
	if err := st.Restore(json.RawMessage(`{"version":0,"theme":"light"}`)); err == nil {
		t.Errorf("version 0 accepted")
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
	// #140 交办入口与发送按钮在 390×480、特大字与 125% 缩放下都留在客户区且互不重叠。
	delegate := delegateUIButtonBounds(t, tt, "交办任务")
	delegateUIInside(t, "交办任务按钮", delegate, 390, 480)
	if delegateUIOverlap(delegate, send) {
		t.Errorf("交办按钮与发送按钮重叠：交办 %+v 发送 %+v", delegate, send)
	}
	if err := tt.Click("交办任务"); err != nil {
		t.Fatalf("点击交办任务: %v", err)
	}
	tt.Frame()
	if !tt.HasText("请明确选择目标项目，不会自动选首个项目。") {
		t.Errorf("max prefs narrow did not open delegate dialog: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("请明确选择目标项目，不会自动选首个项目。") {
		if err := tt.Click("交办任务"); err != nil {
			t.Fatalf("close delegate dialog: %v", err)
		}
		tt.Frame()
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
	prefsTestChoose(t, tt, "字号", "标准 · 100%", contentW, contentH)
	tt.Frame()
	if st.FontPercent() != 100 {
		t.Errorf("font percent after 标准 = %d, want 100", st.FontPercent())
	}
	prefsTestChoose(t, tt, "界面缩放", "100%", 390/1.25, contentH)
	tt.Frame()
	if st.ZoomPercent() != 100 {
		t.Errorf("zoom percent after 100%% = %d, want 100", st.ZoomPercent())
	}
	// 110% 与减小动效控件也可点按。
	prefsTestChoose(t, tt, "界面缩放", "110%", contentW, contentH)
	tt.Frame()
	if st.ZoomPercent() != 110 {
		t.Errorf("zoom percent after click = %d, want 110", st.ZoomPercent())
	}
	prefsTestChoose(t, tt, "动效", "减弱动效", 390/1.1, 480/1.1)
	tt.Frame()
	if st.Motion() != appearanceMotionReduced {
		t.Errorf("motion after click = %q, want reduce", st.Motion())
	}
	checkViewClean(t, tt)
}

func appearanceOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W-0.5 && b.X < a.X+a.W-0.5 && a.Y < b.Y+b.H-0.5 && b.Y < a.Y+a.H-0.5
}

// TestAppearanceBoundaryWidthsAndDisabledModelComposer 覆盖 560/561/601 与
// 390 宽度下输入器控件的客户区边界，并核对停用模型提示在宽窄窗和放大后
// 都可见且发送被拒绝、草稿保留。
func TestAppearanceBoundaryWidthsAndDisabledModelComposer(t *testing.T) {
	widths := []struct {
		name string
		w, h float32
		font int
		zoom int
	}{
		{"561-标准", 561, 700, 100, 100},
		{"561-特大放大", 561, 700, 125, 125},
		{"560-特大放大", 560, 700, 125, 125},
		{"601-标准", 601, 700, 100, 100},
		{"390-标准", 390, 480, 100, 100},
	}
	for _, tc := range widths {
		t.Run(tc.name, func(t *testing.T) {
			a := appearanceTestApp(t)
			st := appearanceFor(a)
			st.SetFontPercent(tc.font)
			st.SetZoomPercent(tc.zoom)
			a.startAt(1)
			tt := testerFor(t, a, tc.w, tc.h)
			tt.Frame()
			send := delegateUIButtonBounds(t, tt, "发送")
			delegate := delegateUIButtonBounds(t, tt, "交办任务")
			attach := delegateUIButtonBounds(t, tt, "添加附件")
			delegateUIInside(t, "发送按钮", send, tc.w, tc.h)
			delegateUIInside(t, "交办任务按钮", delegate, tc.w, tc.h)
			delegateUIInside(t, "添加附件按钮", attach, tc.w, tc.h)
			if appearanceOverlap(delegate, send) || appearanceOverlap(attach, send) || appearanceOverlap(attach, delegate) {
				t.Fatalf("输入器按钮重叠：附件 %+v 交办 %+v 发送 %+v", attach, delegate, send)
			}
			if info, ok := tt.AccessNamed("模型：Claude Sonnet 4"); ok {
				delegateUIInside(t, "模型按钮", info.Bounds, tc.w, tc.h)
				if appearanceOverlap(info.Bounds, delegate) || appearanceOverlap(info.Bounds, send) {
					t.Errorf("模型按钮与交办或发送重叠：模型 %+v 交办 %+v 发送 %+v", info.Bounds, delegate, send)
				}
			} else {
				t.Errorf("模型按钮缺失；文字 %q", tt.Texts())
			}
		})
	}

	disabledCases := []struct {
		name string
		w, h float32
		font int
		zoom int
	}{
		{"1440-标准", 1440, 900, 100, 100},
		{"561-标准", 561, 700, 100, 100},
		{"561-特大放大", 561, 700, 125, 125},
		{"390-标准", 390, 480, 100, 100},
		{"390-特大放大", 390, 480, 125, 125},
	}
	for _, tc := range disabledCases {
		t.Run("停用模型-"+tc.name, func(t *testing.T) {
			a := appearanceTestApp(t)
			st := appearanceFor(a)
			st.SetFontPercent(tc.font)
			st.SetZoomPercent(tc.zoom)
			d := a.Demo()
			if err := d.SaveModelProvider(ModelProvider{
				Name: "本地测试", URL: "http://127.0.0.1:9000/v1", Models: "Demo Model A / Demo Model B",
			}); err != nil {
				t.Fatal(err)
			}
			if err := d.SetGlobalRole(RoleMain, "Demo Model A", "high"); err != nil {
				t.Fatal(err)
			}
			if err := d.SetModelDisabled("Demo Model A", true); err != nil {
				t.Fatal(err)
			}
			a.startAt(1)
			tt := testerFor(t, a, tc.w, tc.h)
			tt.Frame()
			warn, ok := tt.Find("模型已停用")
			if !ok {
				t.Fatalf("停用模型提示缺失；文字 %q", tt.Texts())
			}
			delegateUIInside(t, "停用模型提示", warn, tc.w, tc.h)
			send := delegateUIButtonBounds(t, tt, "发送")
			delegate := delegateUIButtonBounds(t, tt, "交办任务")
			delegateUIInside(t, "发送按钮", send, tc.w, tc.h)
			delegateUIInside(t, "交办任务按钮", delegate, tc.w, tc.h)
			if appearanceOverlap(warn, send) || appearanceOverlap(warn, delegate) {
				t.Errorf("停用提示与按钮重叠：提示 %+v 交办 %+v 发送 %+v", warn, delegate, send)
			}
			if err := tt.Focus("消息"); err != nil {
				t.Fatal(err)
			}
			tt.Type("停用模型不发")
			before := len(a.Demo().Session(SessionMioMain).Messages)
			if err := tt.Click("发送"); err != nil {
				t.Fatalf("点击发送：%v", err)
			}
			tt.Frame()
			if got := a.Demo().Draft(SessionMioMain); got != "停用模型不发" {
				t.Errorf("停用模型发送后草稿 = %q，期望保留", got)
			}
			if len(a.Demo().Session(SessionMioMain).Messages) != before {
				t.Errorf("停用模型仍发送了消息")
			}
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if got := a.Demo().Draft(SessionMioMain); got != "停用模型不发" {
				t.Errorf("停用模型回车后草稿 = %q，期望保留", got)
			}
			if len(a.Demo().Session(SessionMioMain).Messages) != before {
				t.Errorf("停用模型回车仍发送了消息")
			}
		})
	}
}

// TestAppearanceCapture145 在设置 MIO_CAPTURE_145 时写出 PR 使用的原生脱敏
// 截图 docs/images/desktop/issue-145.png：1440×900，全局浅色下的第 20 页
// 工作台偏好，展示外观控件与 v12 定稿对照入口，全部为本地模拟数据。
func TestAppearanceCapture145(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_145")
	if out == "" {
		t.Skip("set MIO_CAPTURE_145=<path.png> to write the issue #145 screenshot")
	}
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(appearanceThemeLight)
	a.startAt(prefsPage)
	img := renderApp(a, 1440, 900)
	if img.Bounds().Dx() != 1440 || img.Bounds().Dy() != 900 {
		t.Fatalf("image size = %v", img.Bounds())
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%dx%d)", out, img.Bounds().Dx(), img.Bounds().Dy())
}

// TestAppearanceNewModulesThemeResolution 核对 #139/#143/#146 合入后的窄窗
// 搜索与命令面板、预算页面与交办弹层都跟随全局浅色或深色解析，并保留 v12
// 定稿对照映射（01 浅色，其余页面深色）。
func TestAppearanceNewModulesThemeResolution(t *testing.T) {
	cases := []struct {
		name       string
		theme      string
		paletteLit bool
		dialogLit  bool
	}{
		{"浅色", appearanceThemeLight, true, true},
		{"深色", appearanceThemeDark, false, false},
		{"v12定稿对照", appearanceThemeV12, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := appearanceTestApp(t)
			st := appearanceFor(a)
			st.SetTheme(tc.theme)
			a.startAt(1)
			tt := testerFor(t, a, 390, 480)
			tt.Frame()

			// #146 窄窗抽屉搜索入口与就地命令面板跟随全局主题。
			if err := tt.Click("打开导航菜单"); err != nil {
				t.Fatalf("打开窄窗导航: %v", err)
			}
			tt.Frame()
			if _, ok := tt.AccessNamed("搜索"); !ok {
				t.Fatalf("窄窗抽屉缺少搜索入口: %q", tt.Texts())
			}
			if err := tt.Click("搜索"); err != nil {
				t.Fatalf("点击窄窗搜索: %v", err)
			}
			tt.Advance(400 * time.Millisecond)
			panel, ok := tt.Find("命令面板")
			if !ok {
				t.Fatalf("窄窗搜索未打开命令面板: %q", tt.Texts())
			}
			pal := palette(false)
			if tc.paletteLit {
				pal = paletteBase(true)
			} else {
				pal = paletteBase(false)
			}
			img := tt.Image()
			if got := img.RGBAAt(int(panel.X)+8, int(panel.Y)+8); !nearColor(got, page08PopupBG(pal), 3) {
				t.Errorf("命令面板底色 = %v，期望 %v", got, page08PopupBG(pal))
			}
			if !tt.HasText("搜索会话、任务或命令") {
				t.Errorf("命令面板搜索提示缺失")
			}
			for _, pair := range []struct {
				name   string
				fg, bg s.Color
			}{
				{"面板正文", pal.Ink, page08PopupBG(pal)},
				{"面板次级", pal.Muted, page08PopupBG(pal)},
			} {
				if ratio := contrast(pair.fg, pair.bg); ratio < 4.5 {
					t.Errorf("%s 对比度 %.2f < 4.5", pair.name, ratio)
				}
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if _, ok := tt.Find("命令面板"); ok {
				t.Errorf("Esc 未关闭命令面板")
			}
			if a.DrawerOpen() {
				a.ToggleDrawer()
				tt.Frame()
			}

			// 放大窗口验证 #143 预算页面与 #140 交办弹层的主题解析。
			tt.Resize(1000, 800)
			tt.Frame()
			a.GoTo(15)
			tt.Frame()
			for _, want := range []string{"月度预算与熔断", "本月已用额度", "月度预算", "任务默认预算", "80% 用量提醒"} {
				if !tt.HasText(want) {
					t.Errorf("预算页面缺少 %q", want)
				}
			}
			if got := tt.Image().RGBAAt(960, 120); !nearColor(got, pal.Card, 3) {
				t.Errorf("预算页面底色 = %v，期望 %v", got, pal.Card)
			}
			for _, pair := range []struct {
				name   string
				fg, bg s.Color
			}{
				{"预算正文", pal.Ink, pal.Card},
				{"预算次级", pal.Muted, pal.Card},
				{"预算三级", pal.Subtle, pal.Card},
			} {
				if ratio := contrast(pair.fg, pair.bg); ratio < 4.5 {
					t.Errorf("%s 对比度 %.2f < 4.5", pair.name, ratio)
				}
			}

			a.GoTo(1)
			tt.Frame()
			if err := tt.Click("交办任务"); err != nil {
				t.Fatalf("打开交办弹层: %v", err)
			}
			tt.Frame()
			info, ok := tt.AccessByRole(ui.RoleDialog, "交办任务")
			if !ok {
				t.Fatalf("交办弹层未打开: %q", tt.Texts())
			}
			dialogPal := paletteBase(false)
			if tc.dialogLit {
				dialogPal = paletteBase(true)
			}
			if got := tt.Image().RGBAAt(int(info.Bounds.X)+8, int(info.Bounds.Y)+8); !nearColor(got, dialogPal.Elevated, 4) {
				t.Errorf("交办弹层底色 = %v，期望 %v（rect %+v）", got, dialogPal.Elevated, info.Bounds)
			}
			if ratio := contrast(dialogPal.Ink, dialogPal.Elevated); ratio < 4.5 {
				t.Errorf("交办弹层正文对比度 %.2f < 4.5", ratio)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()

			// #148 通知面板背景与正文跟随当前主题，面板可打开和关闭。
			if err := tt.Click("通知"); err != nil {
				t.Fatalf("打开通知面板: %v", err)
			}
			tt.Frame()
			notif, ok := tt.AccessByRole(ui.RoleDialog, "通知中心")
			if !ok || !tt.HasText("通知中心") {
				t.Fatalf("通知面板未打开: %q", tt.Texts())
			}
			if got := tt.Image().RGBAAt(int(notif.Bounds.X)+8, int(notif.Bounds.Y)+8); !nearColor(got, dialogPal.Card, 4) {
				t.Errorf("通知面板底色 = %v，期望 %v（rect %+v）", got, dialogPal.Card, notif.Bounds)
			}
			for _, pair := range []struct {
				name   string
				fg, bg s.Color
			}{
				{"通知正文", dialogPal.Ink, dialogPal.Card},
				{"通知次级", dialogPal.Muted, dialogPal.Card},
				{"通知三级", dialogPal.Subtle, dialogPal.Card},
			} {
				if ratio := contrast(pair.fg, pair.bg); ratio < 4.5 {
					t.Errorf("%s 对比度 %.2f < 4.5", pair.name, ratio)
				}
			}
			if err := tt.Click("关闭通知"); err != nil {
				t.Fatalf("关闭通知面板: %v", err)
			}
			tt.Frame()

			// #147 快捷键录制在浅色、深色与 v12 下真实可点，录制、取消与焦点保持。
			a.GoTo(prefsPage)
			tt.Frame()
			if got := tt.Image().RGBAAt(960, 120); !nearColor(got, pal.Card, 3) {
				t.Errorf("快捷键偏好页面底色 = %v，期望 %v", got, pal.Card)
			}
			ownerClickScrolled(t, tt, "折叠或展开侧栏 快捷键", 1000, 800)
			tt.Frame()
			if !tt.CapturingKeys() || !tt.Focused("折叠或展开侧栏 快捷键") {
				t.Errorf("快捷键录制控件未进入录制或失焦")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if tt.CapturingKeys() || !tt.Focused("折叠或展开侧栏 快捷键") {
				t.Errorf("快捷键 Esc 取消后仍录制或失去焦点")
			}
			if !tt.HasText("恢复默认快捷键") || !tt.HasText("折叠或展开侧栏") {
				t.Errorf("快捷键区块内容缺失")
			}

			// #142 节点校验提示与状态色纳入当前主题解析。
			a.GoTo(16)
			tt.Frame()
			p16 := p16StateOf(a)
			p16.openAdd()
			p16.edName.Set("cred-host")
			p16.edDesc.Set("https://cloud.example.invalid/?token=abc123")
			tt.Frame()
			if err := tt.Click("添加"); err != nil {
				t.Fatalf("提交非法节点说明: %v", err)
			}
			tt.Frame()
			if !tt.HasExactText("连接说明不能包含密码、令牌、私钥或带凭据的链接") {
				t.Errorf("缺少节点校验错误提示: %q", tt.Texts())
			}
			for _, pair := range []struct {
				name string
				fg   s.Color
			}{
				{"节点错误提示", kitToneText(false, kitToneErr)},
				{"节点正常状态", kitToneText(false, kitToneOK)},
				{"节点警告状态", kitToneText(false, kitToneWarn)},
			} {
				if ratio := contrast(pair.fg, pal.Card); ratio < 4.5 {
					t.Errorf("%s 对比度 %.2f < 4.5", pair.name, ratio)
				}
			}
			p16.edOpen.Set(false)
			tt.Frame()
			checkViewClean(t, tt)
		})
	}
}

// TestAppearanceLegacyMigrationV1ToV2 核对旧偏好迁移：
// v1 默认的 "v12" 迁移为默认跟随系统（"system"），v1 中手动选过的
// light / dark / system 保留，字号、缩放与动效同步保留；v2 保留所有合法值。
func TestAppearanceLegacyMigrationV1ToV2(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want AppearancePrefs
	}{
		{
			name: "v1-default-v12-migrates-to-system",
			raw:  `{"version":1,"theme":"v12","fontPercent":112,"zoomPercent":110,"motion":"reduce"}`,
			want: AppearancePrefs{Version: 2, Theme: appearanceThemeSystem, FontPercent: 112, ZoomPercent: 110, Motion: appearanceMotionReduced},
		},
		{
			name: "v1-manual-light-preserved",
			raw:  `{"version":1,"theme":"light","fontPercent":125,"zoomPercent":100,"motion":"full"}`,
			want: AppearancePrefs{Version: 2, Theme: appearanceThemeLight, FontPercent: 125, ZoomPercent: 100, Motion: appearanceMotionFull},
		},
		{
			name: "v1-manual-dark-preserved",
			raw:  `{"version":1,"theme":"dark","fontPercent":100,"zoomPercent":125,"motion":"system"}`,
			want: AppearancePrefs{Version: 2, Theme: appearanceThemeDark, FontPercent: 100, ZoomPercent: 125, Motion: appearanceMotionSystem},
		},
		{
			name: "v2-v12-preserved",
			raw:  `{"version":2,"theme":"v12","fontPercent":100,"zoomPercent":100,"motion":"system"}`,
			want: AppearancePrefs{Version: 2, Theme: appearanceThemeV12, FontPercent: 100, ZoomPercent: 100, Motion: appearanceMotionSystem},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := appearanceTestApp(t)
			st := appearanceFor(a)
			if err := st.Restore(json.RawMessage(tc.raw)); err != nil {
				t.Fatalf("restore %s: %v", tc.name, err)
			}
			if got := st.Settings(); got != tc.want {
				t.Errorf("got = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestAppearanceOrdinaryLaunchFollowsSystem 核对普通启动首次跟随系统：
// 在 01、02、04、08、13、18、20 各页与会话切换时不随路由变色，系统明暗切换时
// 全局同步更新。
func TestAppearanceOrdinaryLaunchFollowsSystem(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(defaultPage)
	tt := testerFor(t, a, 1280, 800)

	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		tt.Frame()
		wantPal := paletteBase(!dark)
		for _, page := range []int{1, 2, 4, 13, 18, prefsPage} {
			a.GoTo(page)
			tt.Frame()
			if r, g, b := appearanceFrameBG(t, tt); !appearanceSameGround(r, g, b, wantPal) {
				t.Errorf("dark=%v page %d ground = %02x%02x%02x, want %02x%02x%02x",
					dark, page, r, g, b, wantPal.Ground.R, wantPal.Ground.G, wantPal.Ground.B)
			}
		}
	}
}

// TestAppearanceSampleDoesNotOverrideUserTheme 核对显式样例只在未恢复用户
// 主题时使用 v12 分页映射，不会覆盖用户手动保存或设置的浅色/深色/系统主题。
func TestAppearanceSampleDoesNotOverrideUserTheme(t *testing.T) {
	// 无用户偏好时，显式样例启用 v12 分页映射。
	a1 := appearanceTestApp(t)
	applySampleAppearance(a1)
	if got := appearanceFor(a1).Theme(); got != appearanceThemeV12 {
		t.Fatalf("sample theme without user pref = %q, want v12", got)
	}

	// 已从存储恢复用户手动主题时，applySampleAppearance 不覆盖。
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.json")
	a2 := appearanceTestApp(t)
	ws := wsTestAttachOn(t, a2, path)
	appearanceFor(a2).SetTheme(appearanceThemeDark)
	if err := ws.Flush(); err != nil {
		t.Fatal(err)
	}

	a3 := appearanceTestApp(t)
	_ = wsTestAttachOn(t, a3, path)
	applySampleAppearance(a3)
	a3.startAt(1)
	if got := appearanceFor(a3).Theme(); got != appearanceThemeDark {
		t.Fatalf("sample overrode user dark theme: got %q", got)
	}
}

// TestAppearanceRealModeClientDirPersistence 核对真实模式（MIO_CLIENT_DIR 非空）
// 下不依赖 Demo 存储读取、迁移与持久化外观偏好，且 DrawAppearancePrefsPage
// 无 Demo 业务依赖可直接绘制。
func TestAppearanceRealModeClientDirPersistence(t *testing.T) {
	clientDir := t.TempDir()
	demoSentinel := filepath.Join(clientDir, WorkspaceFileName)

	// 首次启动：无文件，默认跟随系统，不创建 Demo 文件。
	a1 := appearanceTestApp(t)
	if err := attachClientAppearance(a1, clientDir); err != nil {
		t.Fatalf("attachClientAppearance initial: %v", err)
	}
	st1 := appearanceFor(a1)
	if got := st1.Theme(); got != appearanceThemeSystem {
		t.Fatalf("initial real-mode theme = %q, want system", got)
	}
	st1.SetTheme(appearanceThemeDark)
	st1.SetFontPercent(112)
	st1.SetZoomPercent(125)
	st1.SetMotion(appearanceMotionReduced)

	if _, err := os.Stat(demoSentinel); !os.IsNotExist(err) {
		t.Fatalf("real mode unexpectedly touched demo workspace file %s", demoSentinel)
	}
	cfgPath := clientAppearancePath(clientDir)
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("real mode appearance file missing: %v", err)
	}

	// 重启新 App：从独立文件恢复，不需要 Demo 存储。
	a2 := appearanceTestApp(t)
	if err := attachClientAppearance(a2, clientDir); err != nil {
		t.Fatalf("attachClientAppearance reload: %v", err)
	}
	got := appearanceFor(a2).Settings()
	if got.Theme != appearanceThemeDark || got.FontPercent != 112 || got.ZoomPercent != 125 || got.Motion != appearanceMotionReduced {
		t.Fatalf("reloaded real-mode settings = %+v", got)
	}

	// 复用的无 Demo 独立外观页可直接渲染与交互。
	a3 := appearanceTestApp(t)
	_, err := InitAppearance(a3, AppearanceOptions{
		Initial: &AppearancePrefs{Version: 1, Theme: appearanceThemeV12, FontPercent: 100, ZoomPercent: 100, Motion: appearanceMotionSystem},
	})
	if err != nil {
		t.Fatalf("InitAppearance v1 migration: %v", err)
	}
	if gotTheme := appearanceFor(a3).Theme(); gotTheme != appearanceThemeSystem {
		t.Fatalf("InitAppearance v1 v12 theme = %q, want system", gotTheme)
	}
	tt := ui.NewTester(func() { DrawAppearancePrefsPage(a3) }, 960, 720)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasExactText("工作台偏好") || !tt.HasExactText("主题模式") || !tt.HasExactText("跟随系统") || !tt.HasExactText("快捷键") {
		t.Errorf("DrawAppearancePrefsPage missing controls: %q", tt.Texts())
	}
	if tt.HasExactText("v12 定稿对照") || tt.HasExactText("管理本地演示存储") {
		t.Errorf("DrawAppearancePrefsPage leaked v12 or demo controls: %q", tt.Texts())
	}
}

// TestAppearanceTitlebarThemeSource 核对自绘标题栏主题查询接口在各种模式下
// 返回与主窗口一致的 Mode、IsLight、IsDark 与 Colors。
func TestAppearanceTitlebarThemeSource(t *testing.T) {
	a := appearanceTestApp(t)
	a.startAt(2)
	tt := testerFor(t, a, 1000, 700)

	tt.SetDark(true)
	tt.Frame()
	info := appearanceTitlebarTheme(a)
	if info.Mode != appearanceThemeSystem || !info.IsDark || info.IsLight || info.Colors != paletteBase(false) {
		t.Errorf("titlebar system dark = %+v", info)
	}

	tt.SetDark(false)
	tt.Frame()
	info = appearanceTitlebarTheme(a)
	if info.Mode != appearanceThemeSystem || info.IsDark || !info.IsLight || info.Colors != paletteBase(true) {
		t.Errorf("titlebar system light = %+v", info)
	}

	st := appearanceFor(a)
	st.SetTheme(appearanceThemeDark)
	tt.Frame()
	info = appearanceTitlebarTheme(a)
	if info.Mode != appearanceThemeDark || !info.IsDark || info.Colors != paletteBase(false) {
		t.Errorf("titlebar dark = %+v", info)
	}

	st.SetTheme(appearanceThemeLight)
	tt.Frame()
	info = appearanceTitlebarTheme(a)
	if info.Mode != appearanceThemeLight || !info.IsLight || info.Colors != paletteBase(true) {
		t.Errorf("titlebar light = %+v", info)
	}
}

// TestAppearanceCapture210 在设置 MIO_CAPTURE_210 时写出 #210 原生脱敏实图
// docs/images/desktop/issue-210.png：1440×900，默认跟随系统（浅色）下的第 20 页
// 工作台偏好，展示统一后的常规外观控件（无 v12 定稿对照入口）。
func TestAppearanceCapture210(t *testing.T) {
	out := os.Getenv("MIO_CAPTURE_210")
	if out == "" {
		t.Skip("set MIO_CAPTURE_210=<path.png> to write the issue #210 screenshot")
	}
	a := appearanceTestApp(t)
	a.startAt(prefsPage)
	tt := testerFor(t, a, 1440, 900)
	tt.SetDark(false)
	tt.Frame()
	img := tt.Image()
	if img.Bounds().Dx() != 1440 || img.Bounds().Dy() != 900 {
		t.Fatalf("image size = %v", img.Bounds())
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%dx%d)", out, img.Bounds().Dx(), img.Bounds().Dy())
}

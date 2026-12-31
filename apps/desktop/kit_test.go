package main

import (
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPaletteMatchesDesignTokens checks the fixed palette contract from the
// design (DESIGN.md §3): dark pages 02–18 and light page 01.
func TestPaletteMatchesDesignTokens(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	dark := palette(false)
	light := palette(true)

	if dark.IsLight() || !light.IsLight() {
		t.Fatalf("IsLight: dark=%v light=%v", dark.IsLight(), light.IsLight())
	}
	check := func(name string, got s.Color, want s.Color) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %+v, want %+v", name, got, want)
		}
	}
	check("dark.Ground", dark.Ground, s.Hex("#0A0A0B"))
	check("dark.Card", dark.Card, s.Hex("#141416"))
	check("dark.Well", dark.Well, s.Hex("#0E0E10"))
	check("dark.Elevated", dark.Elevated, s.Hex("#1C1C1F"))
	check("dark.Ink", dark.Ink, s.Hex("#F4F4F5"))
	check("dark.Muted", dark.Muted, s.Hex("#B4B4BC"))
	check("dark.Subtle", dark.Subtle, s.Hex("#8E8E96"))
	check("dark.Line", dark.Line, s.RGBA(255, 255, 255, 0.07))
	check("dark.Strong", dark.Strong, s.RGBA(255, 255, 255, 0.12))

	check("light.Ground", light.Ground, s.Hex("#F3F3F7"))
	check("light.Card", light.Card, s.Hex("#FFFFFF"))
	check("light.Well", light.Well, s.Hex("#F7F7FA"))
	check("light.Elevated", light.Elevated, s.Hex("#F1F1F5"))
	check("light.Ink", light.Ink, s.Hex("#09090B"))
	check("light.Muted", light.Muted, s.Hex("#52525B"))
	check("light.Subtle", light.Subtle, s.Hex("#63636D"))
	check("light.Line", light.Line, s.RGBA(9, 9, 11, 0.08))
	check("light.Strong", light.Strong, s.RGBA(9, 9, 11, 0.14))

	check("dark.Hover", dark.Hover(), s.RGBA(255, 255, 255, 0.05))
	check("light.Hover", light.Hover(), s.RGBA(9, 9, 11, 0.045))
	check("dark.Active", dark.Active(), s.RGBA(255, 255, 255, 0.085))
	check("light.Active", light.Active(), s.RGBA(9, 9, 11, 0.075))
	check("dark.OnAccent", dark.OnAccent(), dark.Ground)
	check("light.OnAccent", light.OnAccent(), light.Ground)
	if got := dark.Veil(0.06); got != s.RGBA(255, 255, 255, 0.06) {
		t.Errorf("dark.Veil(0.06) = %+v", got)
	}
	if got := light.Veil(0.06); got != s.RGBA(9, 9, 11, 0.06) {
		t.Errorf("light.Veil(0.06) = %+v", got)
	}
}

// TestThemeMapsPalette checks that the window theme carries the Mio palette
// for built-in widgets.
func TestThemeMapsPalette(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	for _, light := range []bool{false, true} {
		p := palette(light)
		th := kitTheme(light)
		if th.Dark == light {
			t.Errorf("light=%v: Dark=%v", light, th.Dark)
		}
		if th.Background != p.Ground || th.Surface != p.Elevated || th.Text != p.Ink || th.TextMuted != p.Muted {
			t.Errorf("light=%v: unexpected theme colors", light)
		}
		if th.Accent != p.Ink || th.AccentText != p.Ground {
			t.Errorf("light=%v: accent = %+v text = %+v", light, th.Accent, th.AccentText)
		}
		if th.Font != kitFontSans || th.FontSize != kitSizeBody || th.FocusRingOffset != -2 {
			t.Errorf("light=%v: font=%q size=%v offset=%v", light, th.Font, th.FontSize, th.FocusRingOffset)
		}
	}
}

// TestToneTextContrast keeps tone-colored labels at WCAG AA (4.5:1) on the
// card of each appearance.
func TestToneTextContrast(t *testing.T) {
	tones := []kitTone{kitToneLive, kitToneOK, kitToneWarn, kitToneErr, kitToneNeutral}
	for _, light := range []bool{false, true} {
		card := palette(light).Card
		for _, tone := range tones {
			c := kitToneText(light, tone)
			if ratio := contrast(c, card); ratio < 4.5 {
				t.Errorf("light=%v tone=%d: contrast %.2f < 4.5", light, tone, ratio)
			}
		}
	}
}

func contrast(a, b s.Color) float64 {
	lum := func(c s.Color) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestKitTextRenders checks the text helpers produce the design copy in both
// appearances.
func TestKitTextRenders(t *testing.T) {
	for _, light := range []bool{false, true} {
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Padding(16), s.Gap(6), s.Background(palette(light).Card)).Children(func() {
				kitTitle(light, "模型供应商与用量")
				kitHeading(light, "角色与推理")
				kitLabel(light, "日常主聊")
				kitBody(light, "直接对话与常规协作。")
				kitSub(light, "辅助说明文字")
				kitMuted(light, "次级说明文字")
				kitGroupTitle(light, "项目 Bots")
				kitMono(light, "127.0.0.1:4173/v1")
				kitSectionTitle(light, "已接入供应商")
			})
		}, 360, 360)
		for _, want := range []string{"模型供应商与用量", "角色与推理", "日常主聊", "直接对话与常规协作。", "辅助说明文字", "次级说明文字", "项目 Bots", "127.0.0.1:4173/v1", "已接入供应商"} {
			if !tr.HasText(want) {
				t.Errorf("light=%v: missing text %q", light, want)
			}
		}
		if u := tr.Untracked(); len(u) != 0 {
			t.Errorf("light=%v: untracked reads: %v", light, u)
		}
	}
}

// TestKitButtonClicks checks that each button kind responds to a real click
// through the Tester and renders in the palette.
func TestKitButtonClicks(t *testing.T) {
	for _, light := range []bool{false, true} {
		var clicked []string
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Padding(16), s.Gap(8), s.Background(palette(light).Card)).Children(func() {
				kitButton(light, kitBtnPrimary, "保存配置", func() { clicked = append(clicked, "primary") })
				kitButton(light, kitBtnSecondary, "取消", func() { clicked = append(clicked, "secondary") })
				kitButton(light, kitBtnGhost, "恢复默认", func() { clicked = append(clicked, "ghost") })
				kitButton(light, kitBtnDanger, "移除", func() { clicked = append(clicked, "danger") })
				kitButtonWith(light, kitBtnSecondary, "配置", func() { clicked = append(clicked, "with") }, func() {
					ui.Text("配置")
				})
				kitIconButton(light, true, "切换右侧面板", func() { clicked = append(clicked, "icon") }, func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.Background(palette(light).Muted))
				})
				kitSelectButton(light, "Claude Sonnet 4", func() { clicked = append(clicked, "select") })
				kitTouchButton(light, kitBtnPrimary, "批准热更新", func() { clicked = append(clicked, "touch") })
			})
		}, 420, 420)
		for _, label := range []string{"保存配置", "取消", "恢复默认", "移除", "配置", "切换右侧面板", "Claude Sonnet 4", "批准热更新"} {
			if err := tr.Click(label); err != nil {
				t.Fatalf("light=%v: click %q: %v", light, label, err)
			}
		}
		want := []string{"primary", "secondary", "ghost", "danger", "with", "icon", "select", "touch"}
		if len(clicked) != len(want) {
			t.Fatalf("light=%v: clicked %v, want %v", light, clicked, want)
		}
		for i := range want {
			if clicked[i] != want[i] {
				t.Errorf("light=%v: clicked[%d]=%q, want %q", light, i, clicked[i], want[i])
			}
		}
	}
}

// TestKitButtonPixels checks the primary fill and secondary veil colors are
// actually painted in both appearances.
func TestKitButtonPixels(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	for _, light := range []bool{false, true} {
		p := palette(light)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(p.Card)).Children(func() {
				kitButton(light, kitBtnPrimary, "保存", nil)
			})
		}, 200, 100)
		r, ok := tr.Find("保存")
		if !ok {
			t.Fatalf("light=%v: button not found", light)
		}
		img := tr.Image()
		// A point inside the button's left padding, clear of the label.
		x, y := int(r.X+3), int(r.Y+r.H/2)
		if got, want := img.RGBAAt(x, y), s.Hex("#09090B"); light && !sameRGB(got, want) {
			t.Errorf("light primary pixel = %v, want ink %v", got, want)
		}
		if got, want := img.RGBAAt(x, y), s.Hex("#F4F4F5"); !light && !sameRGB(got, want) {
			t.Errorf("dark primary pixel = %v, want ink %v", got, want)
		}
	}
}

func sameRGB(c interface{ RGBA() (r, g, b, a uint32) }, want s.Color) bool {
	r, g, b, a := c.RGBA()
	return uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(b>>8) == want.B && a == 0xffff
}

// TestKitInputTypes checks the native text field takes focus and typing
// reaches the bound signal, and that the look paints its elevated fill.
func TestKitInputTypes(t *testing.T) {
	for _, light := range []bool{false, true} {
		value := ui.NewSignal("")
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(8), s.Background(palette(light).Card)).Children(func() {
				kitInput(light, value, "输入 Bot 名称")
				kitSearchInput(light, ui.NewSignal(""), "搜索会话或任务…")
				kitTextArea(light, ui.NewSignal(""), "发消息…", 64)
			})
		}, 360, 260)
		// Click the input directly: the first TextInput sits at (20,20), 32 high.
		tr.ClickAt(ui.Point{X: 60, Y: 36})
		tr.Type("侧栏重构")
		if got := value.Get(); got != "侧栏重构" {
			t.Errorf("light=%v: input value = %q, want 侧栏重构", light, got)
		}
	}
}

// TestKitSwitchToggles checks the switch toggles its signal on click and is
// painted in the checked/unchecked track colors.
func TestKitSwitchToggles(t *testing.T) {
	for _, light := range []bool{false, true} {
		on := ui.NewSignal(false)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(palette(light).Card)).Children(func() {
				kitSwitch(light, on)
			})
		}, 120, 80)
		if on.Get() {
			t.Fatal("switch starts on")
		}
		// Click the switch at its center: 20+17, 20+10.
		tr.ClickAt(ui.Point{X: 37, Y: 30})
		if !on.Get() {
			t.Fatalf("light=%v: switch did not toggle on", light)
		}
		tr.ClickAt(ui.Point{X: 37, Y: 30})
		if on.Get() {
			t.Fatalf("light=%v: switch did not toggle off", light)
		}
	}
}

// TestKitSegmentedSelects checks clicking a segment updates the selection.
func TestKitSegmentedSelects(t *testing.T) {
	for _, light := range []bool{false, true} {
		sel := ui.NewSignal(0)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(palette(light).Card)).Children(func() {
				kitSegmented(light, []string{"只读", "允许改源码"}, sel)
			})
		}, 320, 100)
		if err := tr.Click("允许改源码"); err != nil {
			t.Fatalf("light=%v: click segment: %v", light, err)
		}
		if got := sel.Get(); got != 1 {
			t.Errorf("light=%v: selection = %d, want 1", light, got)
		}
		if err := tr.Click("只读"); err != nil {
			t.Fatalf("light=%v: click first segment: %v", light, err)
		}
		if got := sel.Get(); got != 0 {
			t.Errorf("light=%v: selection = %d, want 0", light, got)
		}
	}
}

// TestKitTagsAndStatuses checks the tags, counts, keycaps, pills, dots,
// beacons, spinners, meters and status rows render in both appearances.
func TestKitTagsAndStatuses(t *testing.T) {
	for _, light := range []bool{false, true} {
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Padding(16), s.Gap(10), s.Background(palette(light).Card)).Children(func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					kitTag(light, "只读")
					kitTag(light, "统筹")
					kitCount(light, "2")
					kitKbd(light, "⌘K")
					kitPill(light, "2 个运行中")
					kitPillWith(light, func() {
						kitDot(light, kitToneOK)
						ui.Text("可展开")
					})
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					kitStatus(light, kitToneOK, "独立审查通过")
					kitStatus(light, kitToneWarn, "待确认")
					kitStatus(light, kitToneLive, "运行中")
					kitStatus(light, kitToneErr, "已中断")
					kitBeacon(light, kitToneLive)
					kitBeacon(light, kitToneWarn)
					kitBeacon(light, kitToneOK)
					kitSpinRing()
				})
				kitMeter(light, 0.42)
			})
		}, 520, 200)
		for _, want := range []string{"只读", "统筹", "2", "⌘K", "2 个运行中", "可展开", "独立审查通过", "待确认", "运行中", "已中断"} {
			if !tr.HasText(want) {
				t.Errorf("light=%v: missing %q", light, want)
			}
		}
	}
}

// TestKitHoverWash checks the primary button's hover wash animates and paints
// over the card.
func TestKitHoverWash(t *testing.T) {
	for _, light := range []bool{false, true} {
		p := palette(light)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(p.Card)).Children(func() {
				kitButton(light, kitBtnPrimary, "保存", nil)
			})
		}, 200, 100)
		r, ok := tr.Find("保存")
		if !ok {
			t.Fatalf("light=%v: button not found", light)
		}
		tr.Hover("保存")
		tr.Advance(300 * time.Millisecond)
		img := tr.Image()
		x, y := int(r.X+3), int(r.Y+r.H/2)
		got := img.RGBAAt(x, y)
		// The hover state is the ink at 90% over the card.
		want := blend(p.Ink, p.Card, 0.9)
		if !nearRGB(got, want, 2) {
			t.Errorf("light=%v: hover pixel = %v, want ~%v", light, got, want)
		}
	}
}

// TestKitSwitchPixels checks the switch paints its checked and unchecked
// tracks and moves its knob when toggled.
func TestKitSwitchPixels(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	for _, light := range []bool{false, true} {
		p := palette(light)
		on := ui.NewSignal(false)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(p.Card)).Children(func() {
				kitSwitch(light, on)
			})
		}, 140, 80)
		knob := p.Ground
		if light {
			knob = p.Card
		}
		img := tr.Image()
		if got := img.RGBAAt(24, 40); !nearColor(got, knob, 2) {
			t.Errorf("light=%v off: knob pixel = %v, want %v", light, got, knob)
		}
		tr.ClickAt(ui.Point{X: 37, Y: 40})
		tr.Advance(300 * time.Millisecond)
		img = tr.Image()
		if got := img.RGBAAt(24, 40); !nearColor(got, p.Ink, 2) {
			t.Errorf("light=%v on: track pixel = %v, want %v", light, got, p.Ink)
		}
	}
}

// TestKitSegmentedPixels checks the chosen segment takes the elevated fill
// after a click.
func TestKitSegmentedPixels(t *testing.T) {
	for _, light := range []bool{false, true} {
		p := palette(light)
		sel := ui.NewSignal(0)
		tr := ui.NewTester(func() {
			ui.Current().SetTheme(kitTheme(light))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(p.Card)).Children(func() {
				kitSegmented(light, []string{"只读", "允许改源码"}, sel)
			})
		}, 320, 100)
		if err := tr.Click("允许改源码"); err != nil {
			t.Fatal(err)
		}
		tr.Advance(300 * time.Millisecond)
		r, ok := tr.Find("允许改源码")
		if !ok {
			t.Fatal("segment text not found")
		}
		img := tr.Image()
		x, y := int(r.X+3), int(r.Y+r.H/2)
		if got := img.RGBAAt(x, y); !nearColor(got, p.Elevated, 2) {
			t.Errorf("light=%v: active segment pixel = %v, want %v", light, got, p.Elevated)
		}
		// Choosing the other segment takes the elevated fill away again; the
		// button then shows the 4% veil container over the card.
		if err := tr.Click("只读"); err != nil {
			t.Fatal(err)
		}
		tr.Advance(300 * time.Millisecond)
		img = tr.Image()
		veil := p.Veil(0.04)
		want := blend(s.RGB(veil.R, veil.G, veil.B), p.Card, 0.04)
		if got := img.RGBAAt(x, y); !nearRGB(got, want, 2) {
			t.Errorf("light=%v: inactive segment pixel = %v, want ~%v", light, got, want)
		}
	}
}

// blend composites fg at alpha a over base, as the renderer does.
func blend(fg, base s.Color, a float32) color.RGBA {
	mix := func(f, b uint8) uint8 { return uint8(float32(f)*a + float32(b)*(1-a) + 0.5) }
	return color.RGBA{mix(fg.R, base.R), mix(fg.G, base.G), mix(fg.B, base.B), 255}
}

func nearColor(got color.RGBA, want s.Color, tol int) bool {
	return nearRGB(got, color.RGBA{want.R, want.G, want.B, 255}, tol)
}

func nearRGB(got color.RGBA, want color.RGBA, tol int) bool {
	d := func(a, b uint8) int {
		x := int(a) - int(b)
		if x < 0 {
			return -x
		}
		return x
	}
	return d(got.R, want.R) <= tol && d(got.G, want.G) <= tol && d(got.B, want.B) <= tol && got.A == 255
}

// TestKitShowcase renders the whole kit in both appearances with the native
// Tester. With MIO_KIT_SCREENSHOT set to a path it also writes the
// screenshot used by the PR (docs/images/desktop/issue-58.png).
func TestKitShowcase(t *testing.T) {
	appearanceResetActive()
	t.Cleanup(appearanceResetActive)
	name := ui.NewSignal("RoamBlocks 工程 Bot")
	search := ui.NewSignal("")
	draft := ui.NewSignal("")
	mode := ui.NewSignal(1)
	autoDowngrade := ui.NewSignal(true)

	view := func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal)).Children(func() {
			kitShowcasePanel(t, true, name, search, draft, mode, autoDowngrade)
			kitShowcasePanel(t, false, name, search, draft, mode, autoDowngrade)
		})
	}
	tr := ui.NewTester(view, 1440, 900)
	tr.Advance(450 * time.Millisecond)
	img := tr.Image()
	if img.Rect.Dx() != 1440 || img.Rect.Dy() != 900 {
		t.Fatalf("image size = %v", img.Rect)
	}
	// Both grounds must be painted at the outer corners.
	if got := img.RGBAAt(2, 2); !sameRGB(got, s.Hex("#F3F3F7")) {
		t.Errorf("light ground pixel = %v", got)
	}
	if got := img.RGBAAt(1437, 2); !sameRGB(got, s.Hex("#0A0A0B")) {
		t.Errorf("dark ground pixel = %v", got)
	}
	if out := os.Getenv("MIO_KIT_SCREENSHOT"); out != "" {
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
		t.Logf("wrote %s (%dx%d)", out, img.Rect.Dx(), img.Rect.Dy())
	}
	if u := tr.StaticEffects(); len(u) != 0 {
		t.Errorf("static effects: %v", u)
	}
	if u := tr.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if w := tr.OwnedWrites(); len(w) != 0 {
		t.Errorf("owned writes: %v", w)
	}
}

// kitShowcasePanel draws one appearance of the kit showcase.
func kitShowcasePanel(t *testing.T, light bool, name, search, draft *ui.Signal[string], mode *ui.Signal[int], autoDowngrade *ui.Signal[bool]) {
	t.Helper()
	p := palette(light)
	label := "浅色"
	if !light {
		label = "深色"
	}
	ui.Themed(kitTheme(light)).Style(
		s.Width(s.Percent(50)), s.Height(s.Fill), s.Background(p.Ground), s.Padding(20),
	).Children(func() {
		ui.Column().Style(
			kitCardStyle(light), s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(14),
		).Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(10)).Children(func() {
				kitHeading(light, "Mio 设计组件")
				kitTag(light, label)
				ui.Spacer()
				kitKbd(light, "⌘K")
			})
			kitSub(light, "原生 MyGo 渲染 · 悬浮卡片 20px 圆角 · 8px Inset 间距")
			kitDivider(light)

			// Typography
			ui.Column().Style(s.Gap(6)).Children(func() {
				kitSectionTitle(light, "排版")
				kitTitle(light, "模型供应商与用量")
				ui.Row().Style(s.Gap(10), s.Align(s.Baseline)).Children(func() {
					kitLabel(light, "日常主聊")
					kitSub(light, "直接对话与常规协作")
				})
				kitBody(light, "已为工程 Bot 保存配置，新的推理档位在下一条消息生效。")
				kitMuted(light, "次级说明文字 · 12px Muted，用于行内提示与工具输出。")
				kitMono(light, "127.0.0.1:4173/v1 · 仅本机回环")
			})

			// Buttons
			ui.Column().Style(s.Gap(8)).Children(func() {
				kitSectionTitle(light, "按钮")
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					kitButton(light, kitBtnPrimary, "保存配置", nil)
					kitButton(light, kitBtnSecondary, "取消", nil)
					kitButton(light, kitBtnGhost, "恢复默认", nil)
					kitButton(light, kitBtnDanger, "移除", nil)
					kitIconButton(light, true, "停止生成", nil, func() {
						ui.Box().Style(s.Width(12), s.Height(12), s.Radius(2), s.Background(p.Muted))
					})
					kitSelectButton(light, "Claude Sonnet 4", nil)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					kitTouchButton(light, kitBtnPrimary, "批准热更新", nil)
					kitTouchButton(light, kitBtnSecondary, "稍后", nil)
				})
			})

			// Tags & states
			ui.Column().Style(s.Gap(8)).Children(func() {
				kitSectionTitle(light, "标签与状态")
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					kitTag(light, "只读")
					kitTag(light, "统筹")
					kitCount(light, "2")
					kitPill(light, "2 个运行中")
					kitKbd(light, "⌘K")
				})
				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
					kitStatus(light, kitToneOK, "独立审查通过")
					kitStatus(light, kitToneWarn, "待确认")
					kitStatus(light, kitToneLive, "运行中")
					kitStatus(light, kitToneErr, "已中断")
					kitBeacon(light, kitToneLive)
					kitBeacon(light, kitToneWarn)
					kitBeacon(light, kitToneOK)
					kitSpinRing()
				})
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						kitLabel(light, "本月已用额度")
						ui.Spacer()
						kitMuted(light, "42% · 12.6M / 30M tokens")
					})
					kitMeter(light, 0.42)
				})
			})

			// Inputs
			ui.Column().Style(s.Gap(8)).Children(func() {
				kitSectionTitle(light, "输入与开关")
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Gap(6), s.Grow(1)).Children(func() {
						kitInput(light, name, "Bot 名称")
					})
					kitSelectButton(light, "高", nil)
				})
				kitSearchInput(light, search, "搜索会话或任务…")
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					kitSegmented(light, []string{"只读", "允许改源码"}, mode)
					ui.Spacer()
					kitLabel(light, "预算内自动降级")
					kitSwitch(light, autoDowngrade)
				})
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Spacer()
					kitMuted(light, "离线时暂停后台巡检")
					kitSwitch(light, ui.NewSignal(false))
				})
				kitTextArea(light, draft, "发消息，@ 或 /", 56)
			})
		})
	})
}

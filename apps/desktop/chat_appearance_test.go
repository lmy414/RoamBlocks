package main

// #144 × #145 主题、字号与窄窗放大下的共享消息渲染回归。
// 全部使用内存剪贴板与 ui.Tester 离屏渲染，不读写真实系统剪贴板或用户文件。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestChatMarkdownOptionsFollowAppearance 核对共享消息的 Markdown 选项按 #145
// 解析后的浅深色板与字号缓存：v12 对照、全局浅色、全局深色和字号变化不会
// 复用错误的旧缓存。
func TestChatMarkdownOptionsFollowAppearance(t *testing.T) {
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(appearanceThemeV12)
	a.startAt(1)
	tt := testerFor(t, a, 1440, 900)
	tt.Frame()

	optsLight := chatMarkdownOptions(a, true)
	optsDark := chatMarkdownOptions(a, false)
	if optsLight == optsDark {
		t.Fatal("浅色与深色消息 Markdown 选项不应共用同一缓存")
	}
	if optsLight.Theme.Text != paletteBase(true).Ink || optsLight.Theme.CodeBlockBackground != paletteBase(true).Well {
		t.Errorf("v12 浅色消息色板 = %+v，期望浅色 Ink/Well", optsLight.Theme)
	}
	if optsDark.Theme.Text != paletteBase(false).Ink || optsDark.Theme.CodeBlockBackground != paletteBase(false).Well {
		t.Errorf("v12 深色消息色板 = %+v，期望深色 Ink/Well", optsDark.Theme)
	}
	if optsLight.Theme.FontSize != kitFont(kitSizeBody) {
		t.Errorf("默认字号 = %v，期望 %v", optsLight.Theme.FontSize, kitFont(kitSizeBody))
	}

	// 全局浅色覆盖 02 页等深色页面提示；缓存键按解析后的明暗切换。
	st.SetTheme(appearanceThemeLight)
	tt.Frame()
	optsGlobalLight := chatMarkdownOptions(a, false)
	if optsGlobalLight == optsDark {
		t.Error("全局浅色仍复用深色缓存")
	}
	if optsGlobalLight.Theme.Text != paletteBase(true).Ink || optsGlobalLight.Theme.QuoteBar != paletteBase(true).Strong {
		t.Errorf("全局浅色消息色板 = %+v，期望浅色", optsGlobalLight.Theme)
	}

	// 字号与缩放变化重建选项，字号使用 kitFont 缩放，颜色仍跟随全局浅色。
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	tt.Frame()
	optsBig := chatMarkdownOptions(a, false)
	if optsBig == optsGlobalLight {
		t.Error("字号变化仍复用标准字号缓存")
	}
	wantFont := kitFont(kitSizeBody)
	if wantFont <= kitSizeBody {
		t.Fatalf("125%% 字号倍率未生效：%v", wantFont)
	}
	if optsBig.Theme.FontSize != wantFont {
		t.Errorf("放大字号 = %v，期望 %v", optsBig.Theme.FontSize, wantFont)
	}
	if optsBig.Theme.Text != paletteBase(true).Ink {
		t.Errorf("放大后浅色正文色 = %+v", optsBig.Theme.Text)
	}

	// 全局深色覆盖 01 页浅色提示。
	st.SetTheme(appearanceThemeDark)
	tt.Frame()
	optsGlobalDark := chatMarkdownOptions(a, true)
	if optsGlobalDark.Theme.Text != paletteBase(false).Ink || optsGlobalDark.Theme.CodeBlockBackground != paletteBase(false).Well {
		t.Errorf("全局深色消息色板 = %+v，期望深色", optsGlobalDark.Theme)
	}

	// 回到 v12 对照后，01 页重新使用浅色选项。
	st.SetTheme(appearanceThemeV12)
	tt.Frame()
	optsV12 := chatMarkdownOptions(a, true)
	if optsV12.Theme.Text != paletteBase(true).Ink {
		t.Errorf("v12 对照 01 页正文色 = %+v", optsV12.Theme.Text)
	}
}

func chatNarrowZoomApp(t *testing.T, theme string) (*App, *appearanceState) {
	t.Helper()
	a := appearanceTestApp(t)
	st := appearanceFor(a)
	st.SetTheme(theme)
	st.SetFontPercent(125)
	st.SetZoomPercent(125)
	appearanceSetActive(st)
	return a, st
}

func chatAssertButtonInsideWindow(t *testing.T, tt *ui.Tester, label string, w, h float32) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("窄窗放大缺少按钮 %q：%q", label, tt.Texts())
	}
	b := info.Bounds
	if b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > w+0.5 || b.Y+b.H > h+0.5 {
		t.Errorf("窄窗放大按钮 %q 超出 %.0f×%.0f：%+v", label, w, h, b)
	}
	return info
}

// TestChatMessageActionsNarrowZoom 核对 390×480 窄窗叠加特大字号 125% 与
// 125% 缩放下，共享消息的复制、重新生成等动作可见可点，来源徽标仍只有一枚，
// 业务来源站长消息不开放编辑重发。
func TestChatMessageActionsNarrowZoom(t *testing.T) {
	const w, h = float32(390), float32(480)

	t.Run("source-user", func(t *testing.T) {
		a, _ := chatNarrowZoomApp(t, appearanceThemeLight)
		a.GoTo(1)
		msg := &Message{
			ID: "narrow-zoom-user", Origin: OriginUser, FromUser: true, Author: "站长", Time: "刚刚",
			Blocks: []Block{prose("窄窗放大来源站长消息")}, Kind: MessageKindMemorySource,
		}
		if !a.Demo().AppendMessage(SessionMioMain, msg) {
			t.Fatal("追加窄窗来源消息失败")
		}
		tt := ui.NewTesterWith(chatTestNarrowView(a, true, []*Message{msg}, msg.ID), w, h,
			ui.TesterOptions{Now: chatIntegrationNow()})
		defer tt.Close()
		tt.SetZoom(1.25)
		tt.Frame()
		if got := chatCountExactText(tt, "记忆来源"); got != 1 {
			t.Errorf("窄窗放大来源徽标 = %d，期望 1：%q", got, tt.Texts())
		}
		if tt.HasText("编辑重发") || tt.HasText("重试") || tt.HasText("重新生成") {
			t.Errorf("窄窗放大业务来源消息不应出现编辑重试重新生成：%q", tt.Texts())
		}
		chatAssertButtonInsideWindow(t, tt, "复制", w, h)
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("窄窗放大点击复制失败：%v", err)
		}
		if got := tt.Clipboard(); got != "窄窗放大来源站长消息" {
			t.Errorf("窄窗放大复制内容 = %q", got)
		}
	})

	t.Run("protected-report", func(t *testing.T) {
		a, _ := chatNarrowZoomApp(t, appearanceThemeLight)
		a.GoTo(1)
		msg := &Message{
			ID: "narrow-zoom-report", Origin: OriginMock, Author: "Mio", Time: "刚刚",
			Blocks: []Block{prose("窄窗放大交办回报，业务消息只保留复制。")}, Kind: MessageKindDelegateReport,
		}
		if !a.Demo().AppendMessage(SessionMioMain, msg) {
			t.Fatal("追加窄窗回报失败")
		}
		tt := ui.NewTesterWith(chatTestNarrowView(a, true, []*Message{msg}, ""), w, h,
			ui.TesterOptions{Now: chatIntegrationNow()})
		defer tt.Close()
		tt.SetZoom(1.25)
		tt.Frame()
		if !tt.HasText("交办回报") || tt.HasText("编辑重发") || tt.HasText("重试") || tt.HasText("重新生成") {
			t.Errorf("窄窗放大交办回报标签或保护不符：%q", tt.Texts())
		}
		chatAssertButtonInsideWindow(t, tt, "复制", w, h)
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("窄窗放大点击回报复制失败：%v", err)
		}
		if got := tt.Clipboard(); got != "窄窗放大交办回报，业务消息只保留复制。" {
			t.Errorf("窄窗放大回报复制内容 = %q", got)
		}
		if msg.Kind != MessageKindDelegateReport || msg.Streaming {
			t.Errorf("窄窗放大复制改动了回报：%+v", msg)
		}
	})

	t.Run("ordinary-reply", func(t *testing.T) {
		a, _ := chatNarrowZoomApp(t, appearanceThemeDark)
		a.GoTo(1)
		reply := a.Demo().AppendMockReply(SessionMioMain, "窄窗放大普通回复")
		tt := ui.NewTesterWith(chatTestNarrowView(a, false, []*Message{reply}, ""), w, h,
			ui.TesterOptions{Now: chatIntegrationNow()})
		defer tt.Close()
		tt.SetZoom(1.25)
		tt.Frame()
		chatAssertButtonInsideWindow(t, tt, "复制", w, h)
		chatAssertButtonInsideWindow(t, tt, "重试", w, h)
		chatAssertButtonInsideWindow(t, tt, "重新生成", w, h)
		if err := tt.Click("复制"); err != nil {
			t.Fatalf("窄窗放大点击回复复制失败：%v", err)
		}
		if got := tt.Clipboard(); got != "窄窗放大普通回复" {
			t.Errorf("窄窗放大回复复制内容 = %q", got)
		}
		if err := tt.Click("重新生成"); err != nil {
			t.Fatalf("窄窗放大点击重新生成失败：%v", err)
		}
		tt.Frame()
		if !reply.Streaming {
			t.Errorf("窄窗放大重新生成未启动：%+v", reply)
		}
		chatAssertButtonInsideWindow(t, tt, "停止生成", w, h)
		if err := tt.Click("停止生成"); err != nil {
			t.Fatalf("窄窗放大点击停止生成失败：%v", err)
		}
		tt.Frame()
		if reply.Streaming || !reply.Stopped {
			t.Errorf("窄窗放大停止后状态 = %+v", reply)
		}
	})
}

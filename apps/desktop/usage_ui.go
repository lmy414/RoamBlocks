package main

// #143 · 顶栏用量提醒：达到 80% 或预算超限时在会话顶栏轻提示，不中断当前任务。
// 只在宽屏顶栏显示，窄窗与设置页保留同一信息在各自布局中；点击可进入 15 页
// 查看预算与暂停记录。

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func usageTopReminder(a *App, p Colors) {
	if a == nil || a.Demo() == nil {
		return
	}
	rem := a.Demo().UsageReminder()
	if strings.TrimSpace(rem.Text) == "" {
		return
	}
	tone := kitToneWarn
	if rem.Level == UsageLevelError {
		tone = kitToneErr
	}
	el := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Height(28), s.Padding(0, 10), s.Radius(kitRadiusSmall),
		s.Background(p.Veil(0.06)), s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(p.Veil(0.10))),
	)).Role(ui.RoleButton).Focusable().Label("用量提醒：" + rem.Text).
		OnClick(func() { a.GoTo(15) })
	el.Children(func() {
		kitDot(false, tone)
		ui.Text(rem.Text).Style(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
			s.TextColor(kitToneText(false, tone)), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
	})
}

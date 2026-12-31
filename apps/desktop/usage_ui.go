package main

// #143 · 顶栏用量提醒：达到 80% 或预算超限时在会话顶栏轻提示，不中断当前任务。
// 只在宽屏顶栏显示，窄窗与设置页保留同一信息在各自布局中；点击可进入 15 页
// 查看预算与暂停记录。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// usageBlockedNotice 在交办确认、最近交办与任务详情显示后台推进受限原因和
// 解除路径，只读取共享用量账本的只读阻断原因，不改变任务或预算状态。
func usageBlockedNotice(a *App, taskID string, light bool, c Colors) {
	if a == nil || a.Demo() == nil {
		return
	}
	id := normalizeTaskID(taskID)
	reason := strings.TrimSpace(a.Demo().TaskBlockReason(id))
	if reason == "" {
		return
	}
	label := "前往用量与预算解除"
	if id != "" {
		label += " " + id
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(5), s.Padding(6, 0),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(6),
		).Children(func() {
			kitDot(light, kitToneErr)
			ui.Text(reason).Style(
				s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.LineHeight(1.5), s.TextColor(kitToneText(light, kitToneErr)), s.FontFeatures("tnum"),
			)
		})
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Wrap(true),
		).Children(func() {
			btn := kitButton(light, kitBtnGhost, label, func() { a.GoTo(15) })
			btn.Style(s.Height(24), s.Padding(0, 6))
			ui.Text("解除暂停后可继续，指定模型不会自动更换。").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle),
			)
		})
	})
}

// usageTopReminderCompact 是窄窗顶栏的紧凑用量提醒：保留与宽屏相同的
// 无障碍名称、完整提示和点击进入第 15 页的行为，只缩短可见文字，避免
// 挤占窄窗顶栏空间。
func usageTopReminderCompact(a *App, p Colors) {
	if a == nil || a.Demo() == nil {
		return
	}
	rem := a.Demo().UsageReminder()
	if strings.TrimSpace(rem.Text) == "" {
		return
	}
	tone := kitToneWarn
	short := fmt.Sprintf("用量 %d%%", a.Demo().MonthlyBudgetStatus().Percent)
	if rem.Level == UsageLevelError {
		tone = kitToneErr
		short = "预算超限"
	}
	el := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.Height(36), s.Padding(0, 8), s.Radius(kitRadiusSmall),
		s.Background(p.Veil(0.06)), s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(p.Veil(0.10))),
	)).Role(ui.RoleButton).Focusable().Label("用量提醒：" + rem.Text).Tooltip(rem.Text).
		OnClick(func() { a.GoTo(15) })
	el.Children(func() {
		kitDot(false, tone)
		ui.Text(short).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(kitToneText(false, tone)), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
	})
}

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
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(kitToneText(false, tone)), s.FontFeatures("tnum"),
			s.NoWrap(true), s.MaxLines(1),
		)
	})
}

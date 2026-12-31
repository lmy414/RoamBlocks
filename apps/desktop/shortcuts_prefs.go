package main

// 第 20 页「工作台偏好」的快捷键设置区块（#147）。
//
// 本文件用 #137 的 registerWorkbenchPrefsSection 接管 shortcuts 区块，提供
// 查阅当前绑定、逐项修改、取消绑定、恢复默认和冲突提示。录制使用 MyGo 原生
// ui.ShortcutRecorder：录制期间按键由控件独占，不会触发侧栏折叠或命令面板，
// Esc 取消后焦点仍留在控件上；冲突由 Validate 行内拒绝并显示占用动作名称。
// 设置页只操作本地模拟绑定，修改立即生效并随 #130 工作台存储保存。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const shortcutPrefsLocalKey = "shortcuts.ui"

type shortcutPrefsState struct {
	notice *ui.Signal[string]
	tone   *ui.Signal[kitTone]
}

func newShortcutPrefsState() *shortcutPrefsState {
	return &shortcutPrefsState{
		notice: ui.NewSignal(""),
		tone:   ui.NewSignal(kitToneNeutral),
	}
}

func shortcutPrefsFor(a *App) *shortcutPrefsState {
	if a == nil {
		return newShortcutPrefsState()
	}
	st, _ := a.Local(shortcutPrefsLocalKey, func() any { return newShortcutPrefsState() }).(*shortcutPrefsState)
	if st == nil {
		return newShortcutPrefsState()
	}
	return st
}

func init() {
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: "shortcuts", Title: "快捷键", Draw: shortcutPrefsSection,
	})
}

func shortcutSetNotice(st *shortcutPrefsState, text string, tone kitTone) {
	if st == nil {
		return
	}
	st.notice.Set(text)
	st.tone.Set(tone)
}

// shortcutPrefsSection 绘制快捷键区块正文：说明、逐项录制控件、固定快捷键、
// 恢复存档冲突提示、操作结果和恢复默认按钮。
func shortcutPrefsSection(a *App, c Colors) {
	st := shortcutStoreFor(a)
	uiState := shortcutPrefsFor(a)
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Text("修改后立即生效并写入本地演示数据，重启后保持。点击按键框后按下新组合，Esc 取消，Backspace 清除绑定。").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), s.PaddingBottom(4),
		))
		for _, act := range shortcutActionsSnapshot() {
			act := act
			if act.Fixed {
				shortcutFixedRow(act, c)
				continue
			}
			shortcutEditableRow(a, st, uiState, act, c)
		}
		ui.Show(func() bool { _ = st.Version().Get(); return len(st.ConflictNotes()) > 0 }, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
				s.Padding(10, 12), s.Radius(8), s.Background(c.Well),
				s.BorderWidth(1), s.BorderColor(c.Line),
			)).Children(func() {
				for _, note := range st.ConflictNotes() {
					ui.Text(note).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(kitToneText(c.IsLight(), kitToneWarn)),
					))
				}
			})
		})
		ui.Show(func() bool { return uiState.notice.Get() != "" }, func() {
			ui.Text(func() string { return uiState.notice.Get() }).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(func() s.Color { return kitToneText(c.IsLight(), uiState.tone.Get()) }),
			)).Role(ui.RoleStatus)
		})
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12), s.PaddingTop(12),
		)).Children(func() {
			kitButton(c.IsLight(), kitBtnSecondary, "恢复默认快捷键", func() {
				if st.ResetDefaults() {
					shortcutSetNotice(uiState, "已恢复默认快捷键。", kitToneOK)
				} else {
					shortcutSetNotice(uiState, "当前已是默认快捷键。", kitToneNeutral)
				}
			}).Disabled(func() bool { return !st.HasCustomLive() })
			ui.Text("恢复默认只重置本区块的快捷键。").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(c.Subtle), s.NoWrap(true),
			))
		})
		ui.Text("输入状态与中文组词时不触发折叠；弹窗打开时窗口快捷键让位于弹层。" +
			"快捷键只保存在本地演示数据，不保存凭据或终端输入。").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(c.Subtle), s.MarginTop(10),
		))
	})
}

func shortcutRowStyle(c Colors) s.Attr {
	return s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(12, 0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)
}

func shortcutFixedRow(act shortcutAction, c Colors) {
	ui.Row().Style(shortcutRowStyle(c)).Children(func() {
		ui.Column().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(2),
		)).Children(func() {
			ui.Text(act.Label).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.LineHeight(1.5), s.TextColor(c.Ink),
			))
			if act.Description != "" {
				ui.Text(act.Description).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				))
			}
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		)).Children(func() {
			kitKbd(false, shortcutBindingText(act.Default))
			kitTag(false, "固定")
		})
	})
}

func shortcutEditableRow(a *App, st *ShortcutStore, uiState *shortcutPrefsState, act shortcutAction, c Colors) {
	sig := st.SignalFor(act.ID)
	ui.Row().Style(shortcutRowStyle(c)).Children(func() {
		ui.Column().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Gap(2),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Text(act.Label).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
					s.LineHeight(1.5), s.TextColor(c.Ink),
				))
				ui.Show(func() bool { return st.IsCustomLive(act.ID) }, func() {
					kitTag(false, "自定义")
				})
			})
			if act.Description != "" {
				ui.Text(act.Description).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
					s.TextColor(c.Subtle),
				))
			}
		})
		rec := ui.ShortcutRecorder(sig).Label(act.Label + " 快捷键").Placeholder("未绑定")
		rec.Validate(func(k ui.KeyShortcut) error {
			if err := shortcutValidateBinding(k); err != nil {
				return err
			}
			return st.ConflictError(act.ID, k)
		})
		rec.OnChange(func() {
			want := sig.Peek()
			if err := st.SetBinding(act.ID, want); err != nil {
				st.SyncSignals()
				shortcutSetNotice(uiState, "快捷键未修改："+err.Error(), kitToneErr)
				return
			}
			if want.IsZero() {
				shortcutSetNotice(uiState, "已清除「"+act.Label+"」的绑定。", kitToneOK)
			} else {
				shortcutSetNotice(uiState, "已更新「"+act.Label+"」为 "+want.String()+"。", kitToneOK)
			}
		})
		rec.Style(s.Width(176))
	})
}

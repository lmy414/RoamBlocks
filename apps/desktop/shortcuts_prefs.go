package main

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerWorkbenchPrefsSection(workbenchPrefsSection{
		Key: "shortcuts", Title: "快捷键", Draw: shortcutPrefsSection,
	})
}

func shortcutPrefsSection(a *App, c Colors) {
	st := shortcutStoreFor(a)
	saveError := ui.NewSignal("")
	for _, act := range shortcutActionsSnapshot() {
		if act.Fixed {
			prefsRow(c, act.Label, func() { kitKbd(c.IsLight(), shortcutBindingText(act.Default)) })
			continue
		}
		shortcutEditableRow(st, saveError, act, c)
	}
	ui.Dynamic(func() {
		_ = st.Version().Get()
		for _, note := range st.ConflictNotes() {
			shortcutPrefsError(c, note)
		}
		if st.clientPath != "" && st.loadErr != nil {
			shortcutPrefsError(c, st.loadErr.Error())
		}
		if msg := saveError.Get(); msg != "" {
			shortcutPrefsError(c, msg)
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.PaddingTop(10)).Children(func() {
		kitButton(c.IsLight(), kitBtnSecondary, "恢复默认快捷键", func() {
			if _, err := st.resetUserBindings(); err != nil {
				saveError.Set(err.Error())
				return
			}
			saveError.Set("")
		}).Disabled(func() bool {
			_ = st.Version().Get()
			return !st.HasCustom() && len(st.notes) == 0
		})
	})
}

func shortcutPrefsError(c Colors, msg string) {
	ui.Text(msg).Role(ui.RoleAlert).Style(
		s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(kitToneText(c.IsLight(), kitToneErr)), s.Padding(4, 0),
	)
}

func shortcutEditableRow(st *ShortcutStore, saveError *ui.Signal[string], act shortcutAction, c Colors) {
	sig := st.SignalFor(act.ID)
	conflict := ui.NewSignal("")
	prefsRow(c, act.Label, func() {
		rec := ui.ShortcutRecorder(sig).Label(act.Label + " 快捷键").Placeholder("未绑定")
		rec.Validate(func(k ui.KeyShortcut) error {
			if err := shortcutValidateBinding(k); err != nil {
				return err
			}
			if err := st.ConflictError(act.ID, k); err != nil {
				// Put the full, potentially long action name below the row so
				// it remains readable at narrow widths and large text sizes.
				conflict.Set(err.Error())
				return errors.New("组合键已占用")
			}
			return nil
		})
		rec.OnRecording(func(recording bool) {
			if !recording && conflict.Peek() != "" {
				conflict.Set("")
			}
		})
		rec.OnChange(func() {
			if err := st.SetBinding(act.ID, sig.Peek()); err != nil {
				st.SyncSignals()
				saveError.Set(err.Error())
				return
			}
			saveError.Set("")
		})
		rec.Style(prefsControlWidth(), s.Height(44))
	})
	ui.Dynamic(func() {
		if msg := conflict.Get(); msg != "" {
			shortcutPrefsError(c, msg)
		}
	})
}

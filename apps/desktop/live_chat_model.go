package main

import (
	"encoding/json"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func liveChatModel(a *App, lc *liveClient, read func() liveSnapshot) *ui.Signal[string] {
	label := ui.NewSignal("")
	type request struct{ project, session string }
	var seq uint64
	key := func() request {
		snap := read()
		if snap.Status.Available && lc.HasMethod("model.effective") {
			return request{snap.ProjectID, snap.SessionID}
		}
		return request{}
	}
	load := func(req request) {
		seq++
		n := seq
		label.Set("")
		if req.session == "" {
			return
		}
		lc.Call("model.effective", req.project, map[string]any{"sessionId": req.session}, "", func(raw json.RawMessage, err error) {
			if err != nil || n != seq || key() != req {
				return
			}
			var res struct {
				Model json.RawMessage `json:"model"`
			}
			if json.Unmarshal(raw, &res) != nil {
				return
			}
			if string(res.Model) == "null" {
				label.Set("跟随 Pi")
				return
			}
			var configured struct{ Model, Provider, Thinking string }
			if json.Unmarshal(res.Model, &configured) != nil || configured.Model == "" || configured.Provider == "" {
				return
			}
			name := configured.Model
			if effort := EffortLabel(configured.Thinking); effort != "" {
				name += " · " + effort
			}
			label.Set(name)
		})
	}
	ui.Watch(key, func(req, _ request) { load(req) })
	unsubscribe := lc.SubscribeEvents(func(raw json.RawMessage) {
		var ev liveEventEnvelope
		if json.Unmarshal(raw, &ev) != nil || (ev.Type != "model.created" && ev.Type != "model.changed") {
			return
		}
		if req := key(); req.session != "" && (ev.ProjectID == nil || *ev.ProjectID == req.project) {
			load(req)
		}
	})
	ui.OnCleanup(func() { seq++; unsubscribe() })
	return label
}

func liveChatModelButton(a *App, light bool, p Colors, model *ui.Signal[string]) {
	ui.Show(func() bool { return model.Get() != "" }, func() {
		style := s.Of(kitMutedStyle(light), s.MinWidth(0), s.MaxWidth(188), s.SingleLine(true))
		if _, ok := a.routes.livePages[7]; !ok {
			ui.Text(model.Get).Style(style)
			return
		}
		ui.ButtonBase().Style(s.Of(s.Height(28), s.MinWidth(0), s.MaxWidth(206), s.Gap(4), s.Shrink(1), s.NoShrink(false),
			s.Padding(0, 4), s.Radius(kitRadiusSmall), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover())),
		)).Label("模型设置").Tooltip(model.Get).OnClick(func() { a.GoTo(7) }).Children(func() {
			ui.Text(model.Get).Style(style)
			icon("chevron-down", 11, p.Muted)
		})
	})
}

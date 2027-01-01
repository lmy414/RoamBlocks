package main

import (
	"encoding/json"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerLivePage(ownerPage, liveOwnerDraw)
}

type liveOwnerModelItem struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type liveOwnerStatus struct {
	Available *bool  `json:"available"`
	Reason    string `json:"reason"`
	Workspace *bool  `json:"workspace"`
}

type liveOwnerView struct {
	checking bool
	status   liveOwnerStatus
	models   []liveOwnerModelItem
}

// The page probes on entry and on request. Only the UI thread consumes the
// results, and leaving the page drops its pending callbacks.
func liveOwnerDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	view := ui.NewSignal(&liveOwnerView{checking: true})
	active, pending := true, false
	ui.OnCleanup(func() { active = false })
	check := func() {
		if !active || pending {
			return
		}
		pending = true
		view.Set(&liveOwnerView{checking: true})
		finish := func(v liveOwnerView) {
			pending = false
			view.Set(&v)
		}
		lc.Call("service.status", "", nil, "", func(raw json.RawMessage, err error) {
			if !active {
				return
			}
			var status liveOwnerStatus
			if err != nil || json.Unmarshal(raw, &status) != nil || status.Available == nil || status.Workspace == nil {
				finish(liveOwnerView{})
				return
			}
			if !*status.Available {
				finish(liveOwnerView{status: status})
				return
			}
			lc.Call("model.catalog", "", nil, "", func(raw json.RawMessage, err error) {
				if !active {
					return
				}
				var models []liveOwnerModelItem
				if err != nil || json.Unmarshal(raw, &models) != nil {
					models = nil
				}
				finish(liveOwnerView{status: status, models: models})
			})
		})
	}
	ui.Current().Post(check)

	c := palette(false)
	ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Padding(20, 18, 28), s.Background(c.Card), s.Font(kitFontSans),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(640), s.AlignSelf(s.Center), s.Gap(14),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true),
			)).Children(func() {
				ui.Text("服务器与登录").Style(s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.TextColor(c.Ink))
				kitButton(false, kitBtnPrimary, "重新连接", func() {
					status := lc.Snapshot().Status
					if !status.Connecting && (!status.Connected || view.Peek().status.Available == nil) {
						lc.Refresh()
					}
					check()
				}).Style(s.Height(kitTouchHeight)).Disabled(func() bool { return view.Get().checking })
			})
			ui.Dynamic(func() { drawLiveOwnerStatus(*view.Get(), c) })
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Wrap(true))).Children(func() {
				kitButton(false, kitBtnSecondary, "模型设置", func() { a.GoTo(7) }).Style(s.Height(kitTouchHeight))
				kitButton(false, kitBtnSecondary, "用量与预算", func() {
					shellStateFor(a).liveBudgetSelected.Set(true)
					a.GoTo(15)
				}).Style(s.Height(kitTouchHeight))
				kitButton(false, kitBtnSecondary, "外观与快捷键", func() { a.GoTo(prefsPage) }).Style(s.Height(kitTouchHeight))
				kitButton(false, kitBtnGhost, "回到当前会话", func() { shellReturnToWorkbench(a) }).Style(s.Height(kitTouchHeight))
			})
		})
	})
}

func drawLiveOwnerStatus(v liveOwnerView, c Colors) {
	data, pi, model, tools := "未连接", "未核对", "未核对", "未核对"
	dataTone, piTone, modelTone, toolsTone := kitToneErr, kitToneNeutral, kitToneNeutral, kitToneNeutral
	note := "未发出的消息留在草稿中。"
	switch {
	case v.checking:
		data, dataTone = "正在连接", kitToneNeutral
		note = ""
	case v.status.Available != nil:
		data, dataTone = "已连接", kitToneOK
		tools = "未启用"
		if *v.status.Workspace {
			tools, toolsTone = "已启用", kitToneOK
		}
		switch {
		case *v.status.Available:
			pi, piTone = "已连接", kitToneOK
			switch {
			case v.models == nil:
				model, modelTone = "暂未读到", kitToneWarn
				note = "可重新连接，再核对 Pi 模型。"
			case len(v.models) == 0:
				model, modelTone = "无可用模型", kitToneWarn
				note = "请先确认 Pi 中有可用模型，再重新连接。"
			default:
				model, modelTone = fmt.Sprintf("可用 %d 个", len(v.models)), kitToneOK
				note = ""
			}
		case v.status.Reason == "Pi 无可用默认模型":
			pi, piTone = "已连接", kitToneOK
			model, modelTone = "无可用默认模型", kitToneWarn
			note = "普通启动沿用 Pi 的模型。请先确认 Pi 中有可用模型。"
		case v.status.Reason == "Pi 未连接" || v.status.Reason == "运行时未连接":
			pi, piTone = "未连接", kitToneWarn
			note = "Pi 未连接时，服务收到的消息会排队。"
		default:
			pi, piTone = "暂不可用", kitToneWarn
			note = "可重新连接，再核对 Pi 和模型状态。"
		}
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(0, 12, 6), s.Radius(10), s.Background(c.Well),
	)).Children(func() {
		drawLiveOwnerRow("数据服务", data, dataTone, c, nil)
		drawLiveOwnerRow("Pi", pi, piTone, c, nil)
		drawLiveOwnerRow("模型", model, modelTone, c, liveOwnerModelLabels(v.models))
		drawLiveOwnerRow("项目工具", tools, toolsTone, c, nil)
		if note != "" {
			liveOwnerText(note, c.Muted).Style(s.Padding(4, 0, 6))
		}
	})
}

func drawLiveOwnerRow(label, status string, tone kitTone, c Colors, details []string) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 0), s.Gap(3), s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true))).Children(func() {
			liveOwnerText(label, c.Ink).Style(s.FontWeight(s.Medium))
			kitStatus(false, tone, status)
		})
		for _, detail := range details {
			liveOwnerText(detail, c.Muted).Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.Clip), s.NoWrap(true))
		}
	})
}

func liveOwnerText(text string, color s.Color) ui.Element {
	return ui.Text(text).Style(s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(color))
}

// Only display short model identifiers, not URLs, paths or arbitrary diagnostics.
func liveOwnerModelLabels(models []liveOwnerModelItem) []string {
	labels := make([]string, 0, 4)
	for _, m := range models {
		if !liveOwnerModelID(m.Provider) || !liveOwnerModelID(m.Model) {
			continue
		}
		labels = append(labels, m.Provider+" / "+m.Model)
		if len(labels) == 3 {
			break
		}
	}
	if len(labels) > 0 && len(models) > len(labels) {
		labels = append(labels, fmt.Sprintf("另有 %d 个模型", len(models)-len(labels)))
	}
	return labels
}

func liveOwnerModelID(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

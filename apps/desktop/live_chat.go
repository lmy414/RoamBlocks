package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerLivePage(1, liveChatDraw)
	registerLivePage(prefsPage, DrawAppearancePrefsPage)
	registerLivePanel(PaneHistory, liveHistoryPanelDraw)
}

func (a *App) drawLiveUnwiredPage(page int) {
	light := page == 1
	p := palette(light)
	title := fmt.Sprintf("页面 %02d", page)
	if def, ok := a.routes.pages[page]; ok && def.title != "" {
		title = def.title
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(32), s.Gap(12), s.Background(p.Card),
	)).Children(func() {
		ui.Text(title).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(18)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
		)
		ui.Text("该模块尚未接入实时服务，真实模式下不展示演示数据。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Muted),
		)
		ui.Button("返回主聊").Style(s.Of(
			s.Padding(8, 16), s.Radius(kitRadiusInner),
			s.Background(p.Ink), s.TextColor(p.OnAccent()),
			s.Cursor(s.CursorPointer),
		)).OnClick(func() { a.GoTo(1) })
	})
}

func (a *App) drawLiveUnwiredPanel(tab string) {
	light := a.Page() == 1
	p := palette(light)
	label := tab
	for _, spec := range tabsToolSpecs {
		if spec.pane == tab {
			label = spec.label
			break
		}
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(20), s.Gap(8), s.Background(p.Card),
	)).Children(func() {
		ui.Text(label).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
		)
		ui.Text("该工具面板尚未接入实时服务。").Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
		)
	})
}

func liveChatDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	light := a.Page() == 1
	p := palette(light)

	snap0 := lc.Snapshot()
	curScope0 := liveScopeKey(snap0.ProjectID, snap0.SessionID)
	draftScope := a.Local("live.draft.scope", func() any {
		s := curScope0
		return &s
	}).(*string)
	draftSig := a.Local("live.draft.sig", func() any {
		return ui.NewSignal(snap0.DraftText)
	}).(*ui.Signal[string])
	if *draftScope != curScope0 || (!lc.isDraftDirty() && draftSig.Peek() != snap0.DraftText) {
		*draftScope = curScope0
		if draftSig.Peek() != snap0.DraftText {
			draftSig.Set(snap0.DraftText)
		}
	}

	ui.Watch(lc.Watch, func(_, _ uint64) {
		snap := lc.Snapshot()
		curScope := liveScopeKey(snap.ProjectID, snap.SessionID)
		if *draftScope != curScope {
			*draftScope = curScope
			if draftSig.Peek() != snap.DraftText {
				draftSig.Set(snap.DraftText)
			}
			return
		}
		if !lc.isDraftDirty() && draftSig.Peek() != snap.DraftText {
			draftSig.Set(snap.DraftText)
		}
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical), s.Background(p.Card), s.MinHeight(0),
	)).Children(func() {
		ui.Dynamic(func() {
			_ = lc.Watch()
			snap := lc.Snapshot()
			liveChatStatusBanner(lc, light, p, snap)
		})

		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Shrink(1),
			s.Padding(16, 28, 12),
		)).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center),
				s.Direction(s.Vertical), s.Gap(16),
			)).Children(func() {
				ui.Show(func() bool {
					_ = lc.Watch()
					for _, m := range lc.Snapshot().Messages {
						if !m.Hidden {
							return false
						}
					}
					return true
				}, func() {
					ui.Dynamic(func() {
						_ = lc.Watch()
						liveChatEmptyState(p, lc.Snapshot())
					})
				})
				ui.For(func() []liveMessage {
					_ = lc.Watch()
					snap := lc.Snapshot()
					out := make([]liveMessage, 0, len(snap.Messages))
					for _, m := range snap.Messages {
						if !m.Hidden {
							out = append(out, m)
						}
					}
					return out
				}, func(m liveMessage) string {
					return m.ID
				}, func(m liveMessage) {
					msgID := m.ID
					ui.DynamicOn(func() string {
						_ = lc.Watch()
						snap := lc.Snapshot()
						for _, cur := range snap.Messages {
							if cur.ID == msgID {
								prog := ""
								if cur.State == "running" && cur.JobID != nil {
									prog = snap.ProgressByJob[*cur.JobID]
								}
								return fmt.Sprintf("%d:%s:%d", cur.Revision, cur.State, len(prog))
							}
						}
						return ""
					}, func(string) {
						snap := lc.Snapshot()
						for _, cur := range snap.Messages {
							if cur.ID == msgID {
								liveChatMessageRow(a, lc, light, p, cur, snap.ProgressByJob)
								return
							}
						}
					})
				})
			})
		})

		ui.Dynamic(func() {
			_ = lc.Watch()
			snap := lc.Snapshot()
			if snap.DraftConflict != "" {
				liveChatDraftConflictBar(lc, light, p, snap)
			}
			if snap.SendError != "" {
				liveChatSendErrorBar(lc, light, p, snap)
			}
		})

		liveChatComposer(a, lc, light, p, draftSig)
	})
}

func (lc *liveClient) isDraftDirty() bool {
	if lc == nil {
		return false
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.draftDirty
}

func liveChatStatusBanner(lc *liveClient, light bool, p Colors, snap liveSnapshot) {
	st := snap.Status
	if st.Connected && st.Available && st.LastError == "" {
		return
	}
	var bg, fg s.Color
	var msg string
	showRetry := false
	switch {
	case st.Connecting && !st.Connected:
		bg = p.Elevated
		fg = p.Muted
		msg = "正在连接本机 Mio 服务..."
	case !st.Connected:
		fg = kitToneText(light, kitToneErr)
		bg = fg.Alpha(0.1)
		if st.LastError != "" {
			msg = "服务未连接：" + st.LastError
		} else {
			msg = "服务未连接，等待重连"
		}
		showRetry = true
	case !st.Available:
		fg = kitToneText(light, kitToneWarn)
		bg = fg.Alpha(0.1)
		reason := strings.TrimSpace(st.Reason)
		if reason == "" {
			reason = "运行时未连接"
		}
		msg = "运行时未配置或未连接（" + reason + "）：可查看历史、编辑草稿，发送消息将留在服务端排队。"
	case st.LastError != "":
		fg = kitToneText(light, kitToneErr)
		bg = fg.Alpha(0.1)
		msg = st.LastError
		showRetry = true
	}
	if msg == "" {
		return
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Padding(8, 20), s.Background(bg),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Text(msg).Style(
			s.Grow(1), s.MinWidth(0),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(fg),
		)
		if showRetry {
			ui.Button("重试连接").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(p.Card), s.TextColor(p.Ink),
				s.BorderWidth(1), s.BorderColor(p.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(lc.Refresh)
		}
	})
}

func liveChatEmptyState(p Colors, snap liveSnapshot) {
	text := "当前会话暂无消息，输入内容并点击发送即可开始。"
	if !snap.Status.Connected {
		text = "等待连接本机 Mio 服务后加载会话历史。"
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(40, 16), s.Align(s.Center), s.Gap(6),
	)).Children(func() {
		ui.Text(text).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Subtle),
		)
	})
}

func liveChatMessageRow(a *App, lc *liveClient, light bool, p Colors, m liveMessage, progress map[string]string) {
	isOwner := m.Role == "owner"
	displayText := m.Text
	if m.State == "running" && m.JobID != nil {
		if prog, ok := progress[*m.JobID]; ok && prog != "" {
			displayText = prog
		}
	}

	if isOwner {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.End), s.Gap(4),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.MaxWidth(p01UserBubbleMax),
				s.Padding(10, 14), s.Radius(14),
				s.Background(p.Elevated),
			)).Children(func() {
				ui.Text(displayText).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
					s.LineHeight(1.55), s.TextColor(p.Ink),
				)
			})
			liveMessageMetaRow(lc, light, p, m, displayText, true)
		})
		return
	}

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(6),
	)).Children(func() {
		if displayText != "" {
			chatMarkdownView(a, light, displayText, m.State == "running")
		} else if m.State == "running" {
			ui.Text("正在生成回复...").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Muted),
			)
		} else if m.State == "queued" {
			ui.Text("已排队等待处理").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.TextColor(p.Muted),
			)
		}
		liveMessageMetaRow(lc, light, p, m, displayText, false)
	})
}

func liveMessageMetaRow(lc *liveClient, light bool, p Colors, m liveMessage, copyText string, alignEnd bool) {
	justify := s.Start
	if alignEnd {
		justify = s.End
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(justify), s.Gap(8), s.Wrap(true),
	)).Children(func() {
		switch m.State {
		case "queued":
			kitStatus(light, kitToneWarn, "排队中")
			liveInlineAction(p, "取消排队", func() { lc.StopMessage(m.ID, m.Revision) })
		case "running":
			kitStatus(light, kitToneLive, "生成中")
			liveInlineAction(p, "停止", func() { lc.StopMessage(m.ID, m.Revision) })
		case "stopped":
			kitStatus(light, kitToneNeutral, "已停止")
		case "failed":
			label := "发送失败"
			if m.FailureCode != "" {
				label = "失败 · " + m.FailureCode
			}
			if m.Reason != nil && *m.Reason != "" {
				label += "：" + *m.Reason
			}
			kitStatus(light, kitToneErr, label)
		case "uncertain":
			kitStatus(light, kitToneWarn, "投递结果未知")
			liveInlineAction(p, "核对结果", func() { lc.RecoverMessage(m.ID, m.Revision) })
		}
		if copyText != "" {
			c := ui.Current()
			liveInlineAction(p, "复制", func() {
				c.WriteClipboard(copyText)
			})
		}
	})
}

func liveInlineAction(p Colors, label string, onClick func()) {
	ui.Button(label).Style(s.Of(
		s.Padding(2, 8), s.Radius(kitRadiusInner),
		s.Background(s.Transparent), s.TextColor(p.Muted),
		s.BorderWidth(1), s.BorderColor(p.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).OnClick(onClick)
}

func liveChatDraftConflictBar(lc *liveClient, light bool, p Colors, snap liveSnapshot) {
	warnCol := kitToneText(light, kitToneWarn)
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.MarginBottom(8), s.Radius(kitRadiusInner),
		s.Background(warnCol.Alpha(0.1)),
	)).Children(func() {
		ui.Text(snap.DraftConflict+"（"+snap.DraftConflictText+"）").Style(
			s.Grow(1), s.MinWidth(0), s.MaxLines(2),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(warnCol),
		)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6), s.NoShrink(true))).Children(func() {
			ui.Button("保留本地").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(p.Card), s.TextColor(p.Ink),
				s.BorderWidth(1), s.BorderColor(p.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(lc.ResolveDraftConflictKeepLocal)
			ui.Button("采用服务端").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(p.Card), s.TextColor(p.Ink),
				s.BorderWidth(1), s.BorderColor(p.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(lc.ResolveDraftConflictUseServer)
		})
	})
}

func liveChatSendErrorBar(lc *liveClient, light bool, p Colors, snap liveSnapshot) {
	errCol := kitToneText(light, kitToneErr)
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(8, 12), s.MarginBottom(8), s.Radius(kitRadiusInner),
		s.Background(errCol.Alpha(0.1)),
	)).Children(func() {
		ui.Text("发送失败："+snap.SendError).Style(
			s.Grow(1), s.MinWidth(0),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(errCol),
		)
		if snap.PendingSend != nil {
			ui.Button("重试原发送").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(p.Card), s.TextColor(p.Ink),
				s.BorderWidth(1), s.BorderColor(p.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(lc.RetryPendingSend)
		}
	})
}

func liveChatComposer(a *App, lc *liveClient, light bool, p Colors, draftSig *ui.Signal[string]) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.PaddingTop(8), s.PaddingLeft(composerGutter), s.PaddingRight(composerGutter), s.PaddingBottom(composerBottom),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.Height(composerHeight), s.NoShrink(true),
			s.Direction(s.Vertical),
			s.PaddingTop(12), s.PaddingRight(12), s.PaddingBottom(8), s.PaddingLeft(12), s.Gap(12),
			s.Radius(composerRadius),
			s.Background(p.Elevated),
			s.BorderWidth(1), s.BorderColor(p.Strong),
		)).Children(func() {
			field := ui.TextArea(draftSig).Placeholder("发消息，@ 或 /")
			field.Label("消息")
			field.Style(s.Of(
				s.Width(s.Fill), s.Height(composerInputH), s.MinHeight(0), s.MinWidth(0), s.NoShrink(true),
				s.Padding(0, 4), s.Radius(0), s.Overflow(s.Clip),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Hover(s.BorderColor(s.Transparent)),
				s.Focused(s.BorderColor(s.Transparent)),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.5), s.TextColor(p.Ink),
				s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
			))
			field.OnChange(func() {
				lc.UpdateDraftText(draftSig.Peek())
			})
			field.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || (k.Mods != 0 && k.Mods != ui.Cmd) {
					return false
				}
				txt := k.Text()
				if strings.TrimSpace(txt) == "" {
					return true
				}
				lc.SendMessage(txt)
				return true
			})

			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Height(composerBarH), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
				)).Children(func() {
					ui.Button("交办").Style(s.Of(
						s.Height(28), s.Padding(0, 10), s.Radius(kitRadiusInner),
						s.Background(p.Card), s.TextColor(p.Ink),
						s.BorderWidth(1), s.BorderColor(p.Line),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.Cursor(s.CursorPointer),
					)).Label("交办").OnClick(func() { a.GoTo(11) })

					ui.Text(func() string {
						_ = lc.Watch()
						snap := lc.Snapshot()
						if !snap.Status.Connected {
							return "未连接"
						}
						if snap.Status.Available {
							return "运行时就绪"
						}
						return "仅数据排队"
					}).Style(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						s.NoWrap(true),
					)
				})

				ui.DynamicOn(func() string {
					_ = lc.Watch()
					snap := lc.Snapshot()
					for i := len(snap.Messages) - 1; i >= 0; i-- {
						if snap.Messages[i].State == "running" {
							return fmt.Sprintf("%s:%d", snap.Messages[i].ID, snap.Messages[i].Revision)
						}
					}
					return ""
				}, func(runningKey string) {
					if runningKey != "" {
						snap := lc.Snapshot()
						var rm liveMessage
						for i := len(snap.Messages) - 1; i >= 0; i-- {
							if snap.Messages[i].State == "running" {
								rm = snap.Messages[i]
								break
							}
						}
						ui.Button("停止").Style(s.Of(
							s.Height(28), s.Padding(0, 14), s.Radius(kitRadiusInner),
							s.Background(kitToneColor(light, kitToneErr)), s.TextColor(p.OnAccent()),
							s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
							s.Cursor(s.CursorPointer),
						)).Label("停止").OnClick(func() {
							lc.StopMessage(rm.ID, rm.Revision)
						})
						return
					}
					canSend := func() bool {
						_ = lc.Watch()
						snap := lc.Snapshot()
						return !snap.SendInFlight && strings.TrimSpace(draftSig.Get()) != ""
					}
					ui.Button("发送").Style(s.Of(
						s.Height(28), s.Padding(0, 14), s.Radius(kitRadiusInner),
						s.Background(func() s.Color {
							if canSend() {
								return p.Ink
							}
							return p.Card
						}),
						s.TextColor(func() s.Color {
							if canSend() {
								return p.OnAccent()
							}
							return p.Subtle
						}),
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
						s.Cursor(s.CursorPointer),
					)).Label("发送").Disabled(func() bool { return !canSend() }).OnClick(func() {
						lc.SendMessage(draftSig.Peek())
					})
				})
			})
		})
	})
}

func liveHistoryPanelDraw(a *App) {
	lc := liveFor(a)
	if lc == nil {
		return
	}
	light := a.Page() == 1
	p := palette(light)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Padding(14), s.Gap(10), s.Background(p.Card),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		)).Children(func() {
			ui.Text("服务端会话").Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.FontWeight(s.Semibold), s.TextColor(p.Ink),
			)
			ui.Button("刷新").Style(s.Of(
				s.Padding(4, 10), s.Radius(kitRadiusInner),
				s.Background(p.Elevated), s.TextColor(p.Ink),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer),
			)).OnClick(lc.Refresh)
		})

		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		)).Children(func() {
			ui.Dynamic(func() {
				_ = lc.Watch()
				snap := lc.Snapshot()
				sessions := snap.Sessions
				hasMain := false
				for _, sess := range sessions {
					if sess.ID == liveDefaultSession {
						hasMain = true
						break
					}
				}
				if !hasMain {
					sessions = append([]liveSession{{
						ID:    liveDefaultSession,
						Title: "Mio 主聊",
						Role:  "private",
					}}, sessions...)
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4),
				)).Children(func() {
					for _, sess := range sessions {
						if sess.Archived {
							continue
						}
						sess := sess
						title := liveSessionDisplayTitle(sess)
						projID := ""
						if sess.ProjectID != nil {
							projID = *sess.ProjectID
						}
						active := sess.ID == snap.SessionID && projID == snap.ProjectID
						bg := s.Transparent
						if active {
							bg = p.Active()
						}
						ui.Row().Style(s.Of(
							s.Width(s.Fill), s.Padding(8, 10), s.Radius(kitRadiusInner),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
							s.Background(bg), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(p.Hover())),
						)).OnClick(func() {
							lc.OpenSession(projID, sess.ID)
							a.GoTo(1)
						}).Children(func() {
							ui.Text(title).Style(
								s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
								s.TextColor(p.Ink), s.MaxLines(1),
							)
							ui.Text(liveRoleLabel(sess.Role)).Style(
								s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
							)
						})
					}
				})
			})
		})
	})
}

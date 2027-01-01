package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown"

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

	snapshot := ui.NewMemoFunc(func() liveSnapshot {
		_ = lc.Watch()
		return lc.Snapshot()
	}, nil)
	draft := a.Local("live.draft.sig", func() any { return ui.NewSignal(snapshot.Peek().DraftText) }).(*ui.Signal[string])
	// Watch applies the current draft on mount and subsequent scope/text
	// changes. Remounting after settings must not write from the view body.
	ui.Watch(func() struct{ scope, text string } {
		snap := snapshot.Get()
		return struct{ scope, text string }{liveScopeKey(snap.ProjectID, snap.SessionID), snap.DraftText}
	}, func(next, _ struct{ scope, text string }) {
		if draft.Peek() != next.text {
			draft.Set(next.text)
		}
	})
	location := liveChatLocationFor(a)
	activeLocation := func() liveChatLocation {
		loc := location.Get()
		if loc.Scope == lc.WatchScope() {
			return loc
		}
		return liveChatLocation{}
	}
	windowKey := func() string {
		key := lc.WatchScope()
		if loc := activeLocation(); loc.Window != nil {
			key += "/" + loc.ID
		}
		return key
	}
	scroll := func(key string) *ui.ScrollState {
		return a.Local("live.chat.scroll/"+key, func() any { return ui.NewScrollState() }).(*ui.ScrollState)
	}
	width := ui.Current().Size()
	narrow := func() bool { return width.Get().Width <= shellNarrowMax }
	gutter := s.Dynamic(func() s.Attr {
		pad := float32(composerGutter)
		if narrow() {
			pad = 14
		}
		return s.Of(s.PaddingLeft(pad), s.PaddingRight(pad))
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(p.Card)).Children(func() {
		ui.DynamicOn(func() liveChatStatus { return liveChatStatusFor(lc, snapshot.Get()) }, func(status liveChatStatus) {
			liveChatStatusBanner(lc, light, p, status)
		})
		ui.DynamicOn(windowKey, func(key string) {
			readLocation := func() liveChatLocation { return activeLocation() }
			liveChatTimeline(a, lc, light, p, narrow, gutter, scroll(key), snapshot.Get, readLocation)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), gutter,
			s.PaddingBottom(composerBottom), s.Gap(8),
		)).Children(func() {
			chatLatestButton(light, func() bool {
				return activeLocation().Window != nil || !chatScrollAtLatest(scroll(windowKey()))
			}, func() {
				location.Set(liveChatLocation{Seq: location.Peek().Seq + 1})
				chatScrollToLatest(scroll(windowKey()))
			})
			ui.DynamicOnFunc(func() liveChatFeedback { return liveChatFeedbackFor(snapshot.Get()) },
				func(feedback liveChatFeedback) {
					snap := snapshot.Peek()
					if feedback.conflict != "" {
						liveChatDraftConflictBar(lc, light, p, snap)
					} else if feedback.sendError != "" || feedback.pending {
						liveChatSendErrorBar(lc, light, p, snap)
					}
					snap.AttachmentNotice = ""
					liveChatDraftAttachmentsBar(lc, light, p, snap)
				}, func(m, n liveChatFeedback) bool { return reflect.DeepEqual(m, n) })
			liveChatComposer(a, lc, light, p, draft, narrow, snapshot.Get)
		})
	})
}

type liveChatFeedback struct {
	conflict, conflictText, sendError, attachmentError string
	pending                                            bool
	attachments                                        []liveChatAttachmentView
}

type liveChatAttachmentView struct{ id, name, meta, problem string }

func liveChatAttachmentViews(snap liveSnapshot, ids []string) []liveChatAttachmentView {
	if len(ids) == 0 {
		return nil
	}
	views := make([]liveChatAttachmentView, 0, len(ids))
	for _, id := range ids {
		name, meta, problem := liveAttachmentLabel(snap, id)
		views = append(views, liveChatAttachmentView{id, name, meta, problem})
	}
	return views
}

func liveChatFeedbackFor(snap liveSnapshot) liveChatFeedback {
	return liveChatFeedback{snap.DraftConflict, snap.DraftConflictText, snap.SendError,
		snap.AttachmentError, snap.PendingSend != nil && !snap.SendInFlight,
		liveChatAttachmentViews(snap, snap.DraftAttachments)}
}

type liveChatStatus struct {
	text  string
	tone  kitTone
	retry bool
}

func liveChatStatusFor(lc *liveClient, snap liveSnapshot) liveChatStatus {
	st := snap.Status
	switch {
	case !st.Connected && st.Connecting:
		return liveChatStatus{"正在连接 Mio…", kitToneNeutral, false}
	case !st.Connected:
		return liveChatStatus{"Mio 已离线", kitToneWarn, true}
	case !st.Available:
		if lc.HasMethod("message.send") {
			return liveChatStatus{"Pi 未连接 · 消息将排队", kitToneWarn, true}
		}
		return liveChatStatus{"Pi 未连接", kitToneWarn, true}
	case st.LastError != "":
		return liveChatStatus{"暂时无法同步会话", kitToneWarn, true}
	default:
		return liveChatStatus{}
	}
}

func liveChatStatusBanner(lc *liveClient, light bool, p Colors, status liveChatStatus) {
	if status.text == "" {
		return
	}
	fg := kitToneText(light, status.tone)
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8),
		s.Padding(6, 14), s.Background(fg.Alpha(0.08)),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		kitDot(light, status.tone)
		ui.Text(status.text).Style(kitMutedStyle(light), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
		if status.retry {
			liveInlineAction(p, "立即重连", lc.Refresh)
		}
	})
}

type liveChatRowView struct {
	message             liveMessage
	attachments         []liveChatAttachmentView
	stop, recover, hide bool
}

func liveChatTimeline(a *App, lc *liveClient, light bool, p Colors, narrow func() bool, gutter s.Attr, scroll *ui.ScrollState, read func() liveSnapshot, readLocation func() liveChatLocation) {
	locSig := liveChatLocationFor(a)
	readRows := ui.NewMemoFunc(func() []liveMessage {
		snap := read()
		messages := snap.Messages
		if loc := readLocation(); loc.Window != nil {
			messages = loc.Window.Items
			// Apply newer state to IDs already in that window. Do not join
			// the newest messages to a disjoint history window.
			current := make(map[string]liveMessage, len(snap.Messages)+len(snap.HiddenMessages))
			for _, batch := range [][]liveMessage{snap.Messages, snap.HiddenMessages} {
				for _, m := range batch {
					current[m.ID] = m
				}
			}
			messages = slices.Clone(messages)
			for i, m := range messages {
				if update, ok := current[m.ID]; ok && update.Revision >= m.Revision {
					messages[i] = update
				}
			}
		}
		out := make([]liveMessage, 0, len(messages))
		for _, m := range messages {
			if !m.Hidden {
				out = append(out, m)
			}
		}
		return out
	}, nil)
	byID := ui.NewMemoFunc(func() map[string]liveMessage {
		rows := readRows.Get()
		out := make(map[string]liveMessage, len(rows))
		for _, m := range rows {
			out[m.ID] = m
		}
		return out
	}, nil)
	finalJobs := ui.NewMemoFunc(func() map[string]bool {
		out := map[string]bool{}
		for _, m := range readRows.Get() {
			if m.Role == "assistant" && m.JobID != nil {
				out[*m.JobID] = true
			}
		}
		return out
	}, nil)
	displayAuthor := ui.NewMemo(func() liveChatAuthor { return liveChatAuthorFor(a, lc, read().ProjectID) })
	byIDElements := map[string]ui.Element{}
	var preserveID string
	loadOlder := func() {
		if rows := readRows.Peek(); len(rows) > 0 {
			preserveID = rows[0].ID
		}
		if loc := locSig.Peek(); loc.Window != nil && loc.Window.Next != nil {
			if !loc.Loading {
				loc.Loading = true
				locSig.Set(loc)
				loadLiveChatLocation(lc, locSig, loc, lc.ProjectID(), lc.SessionID(), loc.Window.Next)
			}
			return
		}
		lc.LoadMoreMessages()
	}
	ui.ScrollView().FollowEnd().TrackScroll(scroll).Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Shrink(1),
		s.PaddingTop(16), s.PaddingBottom(12), gutter,
	)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(p01ChatWidth), s.AlignSelf(s.Center), s.Gap(16)).Children(func() {
			ui.DynamicOn(func() [2]int {
				snap, loc := read(), readLocation()
				if loc.Window != nil && loc.Window.Next != nil || loc.Window == nil && snap.HasMoreMessages && snap.MsgNewest {
					if loc.Loading || snap.MsgLoadingMore {
						return [2]int{1, 1}
					}
					if !snap.Status.Connected || snap.Status.Connecting {
						return [2]int{1, 2}
					}
					return [2]int{1, 0}
				}
				return [2]int{}
			}, func(state [2]int) {
				if state[0] != 0 {
					liveChatOlderButton(light, state[1], loadOlder)
				}
			})
			ui.DynamicOn(func() string {
				snap, loc := read(), readLocation()
				switch {
				case loc.Error != "":
					return loc.Error
				case loc.Loading && loc.Window == nil:
					return "正在定位消息…"
				case snap.MsgPageError != "":
					return snap.MsgPageError
				case len(readRows.Get()) == 0 && snap.MessagesLoaded:
					return "还没有消息"
				default:
					return ""
				}
			}, func(text string) {
				if text != "" {
					ui.Text(text).Style(kitSubStyle(light), s.AlignSelf(s.Center), s.MarginTop(12))
				}
			})
			ui.Show(func() bool { return len(read().HiddenMessages) > 0 }, func() {
				ui.DynamicOnFunc(read, func(snap liveSnapshot) { liveChatHiddenBanner(a, lc, light, p, snap) }, func(m, n liveSnapshot) bool {
					return m.LastHiddenID == n.LastHiddenID && reflect.DeepEqual(m.HiddenMessages, n.HiddenMessages)
				})
			})
			ui.For(func() []string {
				rows := readRows.Get()
				ids := make([]string, len(rows))
				for i, m := range rows {
					ids[i] = m.ID
				}
				return ids
			}, func(id string) string { return id }, func(id string) {
				row := ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Dynamic(func() s.Attr {
					if readLocation().ID == id && !readLocation().Loading && readLocation().Error == "" {
						return s.Of(s.Background(p.Veil(0.035)), s.Radius(kitRadiusInner))
					}
					return s.Background(s.Transparent)
				})).Children(func() {
					ui.DynamicOnFunc(func() liveChatRowView {
						m, snap := byID.Get()[id], read()
						return liveChatRowView{m, liveChatAttachmentViews(snap, m.Attachments),
							lc.HasMethod("message.stop"), lc.HasMethod("message.recover"), lc.HasMethod("message.hide")}
					}, func(view liveChatRowView) {
						liveChatMessageRow(a, lc, light, p, narrow, displayAuthor, view, read())
					}, func(m, n liveChatRowView) bool { return reflect.DeepEqual(m, n) })
					liveChatStream(a, light, p, displayAuthor, narrow, func() liveChatStreamView {
						m, snap := byID.Get()[id], read()
						if m.Role != "owner" || m.JobID == nil || finalJobs.Get()[*m.JobID] ||
							(!liveMessageKeepsProgress(m) && m.State != "completed") {
							return liveChatStreamView{}
						}
						return liveChatStreamView{snap.ProgressByJob[*m.JobID], m.State == "running" && snap.Status.Connected && snap.Status.Available}
					})
				})
				byIDElements[id] = row
				ui.OnCleanup(func() { delete(byIDElements, id) })
				ui.Watch(func() uint64 {
					loc := readLocation()
					if loc.ID == id && !loc.Loading && loc.Error == "" {
						return loc.Seq
					}
					return 0
				}, func(seq, _ uint64) {
					if seq > 0 {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true})
					}
				})
			})
			ui.Watch(func() string {
				if rows := readRows.Get(); len(rows) > 0 {
					return rows[0].ID
				}
				return ""
			}, func(first, _ string) {
				if preserveID != "" && first != preserveID {
					byIDElements[preserveID].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true})
					preserveID = ""
				}
			})
			// An older API only accepts an ascending cursor. Keep its manual
			// paging action rather than trying to enumerate all history.
			ui.DynamicOn(func() [2]bool {
				snap := read()
				return [2]bool{snap.HasMoreMessages && !snap.MsgNewest, snap.MsgLoadingMore}
			}, func(state [2]bool) {
				if state[0] {
					liveChatLoadMoreMessagesBar(lc, p, liveSnapshot{HasMoreMessages: true, MsgLoadingMore: state[1]})
				}
			})
		})
	})
}

func liveChatOlderButton(light bool, state int, click func()) {
	label := "加载更早消息"
	if state == 1 {
		label = "正在加载…"
	}
	kitButton(light, kitBtnGhost, label, click).Style(s.AlignSelf(s.Center)).Disabled(state != 0)
}

type liveChatAuthor struct{ name, avatar string }

func liveChatAuthorFor(a *App, lc *liveClient, project string) liveChatAuthor {
	if project == "" {
		return liveChatAuthor{name: "Mio"}
	}
	// The shell already loads project identity. Do not fetch on each chunk.
	if st, ok := a.locals[liveProjectsLocalKey].(*liveProjectsState); ok && st.lc == lc {
		st.watch()
		st.mu.Lock()
		defer st.mu.Unlock()
		if p := st.findProjectLocked(project); p != nil {
			return liveChatAuthor{name: p.BotName, avatar: p.Avatar}
		}
	}
	return liveChatAuthor{name: "项目 Bot", avatar: p12AvatarEng}
}

func liveChatAuthorHeader(p Colors, who liveChatAuthor, at int64) {
	timeLabel := ""
	if at > 0 {
		timeLabel = time.UnixMilli(at).Local().Format("15:04")
	}
	chatAuthorLine(p, who.name, timeLabel, func() {
		if who.name == "Mio" {
			avatar(true, 24)
		} else {
			p12Avatar(who.avatar, 24)
		}
	}, nil)
}

func liveChatReplyBody(narrow func() bool, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Dynamic(func() s.Attr {
		if narrow() {
			return s.PaddingLeft(0)
		}
		return s.PaddingLeft(32)
	})).Children(body)
}

func liveChatMessageRow(a *App, lc *liveClient, light bool, p Colors, narrow func() bool, author *ui.Memo[liveChatAuthor], view liveChatRowView, snap liveSnapshot) {
	m := view.message
	if m.Role == "owner" {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(4)).Children(func() {
			chatUserBubble(p, func() {
				if m.Text != "" {
					ui.Text(m.Text).Style(kitBodyStyle(light))
				}
				liveChatMessageAttachments(lc, p, snap, m)
			})
			liveMessageMetaRow(a, lc, light, p, view, true)
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.DynamicOn(author.Get, func(who liveChatAuthor) {
			if m.Role == "system" {
				who = liveChatAuthor{name: "系统消息", avatar: p12AvatarEng}
			}
			liveChatAuthorHeader(p, who, m.CreatedAt)
		})
		liveChatReplyBody(narrow, func() {
			if m.Text != "" {
				chatMarkdownView(a, light, m.Text, false)
			}
			liveChatMessageAttachments(lc, p, snap, m)
			liveMessageMetaRow(a, lc, light, p, view, false)
		})
	})
}

type liveChatStreamView struct {
	text      string
	streaming bool
}

func liveChatStream(a *App, light bool, p Colors, author *ui.Memo[liveChatAuthor], narrow func() bool, source func() liveChatStreamView) {
	view := ui.NewMemo(source)
	ui.Show(func() bool { v := view.Get(); return v.streaming || v.text != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.DynamicOn(author.Get, func(who liveChatAuthor) { liveChatAuthorHeader(p, who, 0) })
			liveChatReplyBody(narrow, func() {
				ui.Show(func() bool { return view.Get().text != "" }, func() {
					// Update the native Markdown view in place; do not append a
					// cursor to the source (it would contaminate code copies).
					markdown.View(func() string { return view.Get().text }, chatMarkdownOptions(a, light))
				})
				ui.Show(func() bool { return view.Get().streaming }, func() {
					ui.Text("正在回复…").Style(kitSubStyle(light))
				})
			})
		})
	})
}

func liveMessageMetaRow(a *App, lc *liveClient, light bool, p Colors, view liveChatRowView, alignEnd bool) {
	m := view.message
	justify := s.Start
	if alignEnd {
		justify = s.End
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(justify), s.Gap(4), s.Wrap(true))).Children(func() {
		switch m.State {
		case "queued":
			kitStatus(light, kitToneWarn, "排队中")
			if view.stop {
				liveInlineAction(p, "取消排队", func() { lc.StopMessage(m.ID, m.Revision) })
			}
		case "stopped":
			kitStatus(light, kitToneNeutral, "已停止")
		case "failed":
			label := "发送失败"
			if m.Reason != nil && *m.Reason != "" {
				label = *m.Reason
			}
			ui.Text(label).Style(kitSubStyle(light), s.MaxLines(2), s.TextColor(kitToneText(light, kitToneErr)))
		case "uncertain":
			kitStatus(light, kitToneWarn, "结果待核对")
			if view.recover {
				liveInlineAction(p, "核对结果", func() { lc.RecoverMessage(m.ID, m.Revision) })
			}
		}
		if m.Role == "owner" && (m.State == "stopped" || m.State == "failed") {
			liveInlineAction(p, "恢复到草稿", func() { lc.RestoreMessageToDraft(m) })
		}
		if m.Text != "" {
			c := ui.Current()
			chatActionButton(light, "复制", "copy", func() { c.WriteClipboard(m.Text) })
		}
		if view.hide && m.State != "queued" && m.State != "running" && m.State != "uncertain" {
			liveInlineAction(p, "隐藏", func() { lc.HideMessage(m.ID, m.Revision, true) })
		}
		for _, hook := range liveMessageActionHooks {
			hook(a, lc, light, p, m)
		}
	})
}

func liveInlineAction(p Colors, label string, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(
		s.Padding(3, 8), s.Radius(kitRadiusInner), s.Background(s.Transparent), s.TextColor(p.Muted),
		s.BorderWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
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
		label := snap.SendError
		if label == "" {
			label = "上一条发送结果未知，可重试原发送"
		}
		ui.Text(label).Style(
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

type liveRunningMessage struct {
	id       string
	revision int64
}

func liveChatComposer(a *App, lc *liveClient, light bool, p Colors, draft *ui.Signal[string], narrow func() bool, read func() liveSnapshot) {
	running := ui.NewMemo(func() liveRunningMessage {
		snap := read()
		for i := len(snap.Messages) - 1; i >= 0; i-- {
			m := snap.Messages[i]
			if m.Role == "owner" && m.State == "running" && !m.Hidden {
				return liveRunningMessage{m.ID, m.Revision}
			}
		}
		return liveRunningMessage{}
	})
	canSend := func() bool {
		snap := read()
		return running.Get().id == "" && lc.HasMethod("message.send") && !snap.SendInFlight &&
			!snap.UploadInFlight && snap.DraftConflict == "" && snap.PendingSend == nil &&
			(strings.TrimSpace(draft.Get()) != "" || len(snap.DraftAttachments) > 0)
	}
	model := liveChatModel(a, lc, read)
	composerCard(p, func() {
		field := composerTextArea(draft, p, "发消息…", kitFont(kitSizeBody))
		field.Style(s.FontSize(func() float32 {
			if narrow() {
				return max(kitFont(kitSizeBody), 16)
			}
			return kitFont(kitSizeBody)
		}))
		field.OnChange(func() { lc.UpdateDraftText(draft.Peek()) })
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || (k.Mods != 0 && k.Mods != ui.Cmd) {
				return false
			}
			if canSend() {
				lc.SendMessage(k.Text())
			}
			return true
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(composerBarH), s.Align(s.Center), s.Gap(6)).Children(func() {
			liveChatAttachButton(lc, light, p)
			if _, ready := a.routes.livePages[11]; ready {
				liveInlineAction(p, "交办", func() {
					if st := liveTasksFor(a); st != nil {
						st.SetDetailMode("assign")
						a.GoTo(11)
					}
				}).Style(s.Height(28), s.NoShrink(true))
			}
			ui.Box().Style(s.Grow(1), s.MinWidth(0))
			liveChatModelButton(a, light, p, model)
			composerPrimary(p, func() bool { return running.Get().id != "" }, func() bool {
				if running.Get().id != "" {
					return lc.HasMethod("message.stop")
				}
				return canSend()
			}, "停止生成", 32, func() {
				if m := running.Peek(); m.id != "" {
					lc.StopMessage(m.id, m.revision)
				} else if canSend() {
					lc.SendMessage(draft.Peek())
				}
				field.Focus()
			})
		})
	})
}

func liveHistoryPanelDraw(a *App) {
	liveHistorySearchPanelDraw(a)
}

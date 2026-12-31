package main

// #136 · 从聊天确认记忆并追溯引用与版本。
//
// 本文件把 Mio 聊天页面的消息入口接到共享记忆存储：
//   - 每条 Mio 消息下方的「记入记忆」打开原生弹层，由站长明确填写标题、内容、
//     范围和所属项目，生成一条待确认候选（不自动推断私人偏好）。
//   - 待确认候选只在 13 页或聊天提示条里经站长明确确认后才进入已确认记忆，
//     未确认项不参与模拟回复引用。
//   - 模拟回复通过 RecallMemories 只召回已确认且项目范围匹配的记忆，并把
//     MemoryCitation 快照写进消息，展示标题、版本、来源和详情摘要。
//   - 点击引用跳回 13 页对应记忆，点击来源通过 #127 的 workspaceOpenSession
//     回到原始会话消息并高亮来源标记；被删除的来源明确失效。
//
// 所有内容都是本地模拟数据，不连接真实模型、会话、文件或网络。

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const chatMemoryLocalKey = "memory.chatEntry"

type chatMemoryNotice struct {
	Text        string
	CandidateID string
	MemoryID    string
	Confirmed   bool
}

type chatMemoryState struct {
	open   *ui.Signal[bool]
	title  *ui.Signal[string]
	detail *ui.Signal[string]
	scope  *ui.Signal[int]
	// project 是候选所属项目，个人范围时忽略。
	project *ui.Signal[string]
	notice  *ui.Signal[chatMemoryNotice]
	// sourceSession/sourceMessage 记录来源会话消息，用于追溯与跳回。
	sourceSession string
	sourceMessage string
	// revealSeq 在来源跳转时递增，让对应消息滚动到可见位置一次。
	revealTarget string
	revealSeq    *ui.Signal[uint64]
	revealedSeq  uint64
}

func chatMemoryStateFor(a *App) *chatMemoryState {
	return a.Local(chatMemoryLocalKey, func() any {
		return &chatMemoryState{
			open:      ui.NewSignal(false),
			title:     ui.NewSignal(""),
			detail:    ui.NewSignal(""),
			scope:     ui.NewSignal(2),
			project:   ui.NewSignal(""),
			notice:    ui.NewSignal(chatMemoryNotice{}),
			revealSeq: ui.NewSignal(uint64(0)),
		}
	}).(*chatMemoryState)
}

// memoryRequestReveal 请求 01 页在下一帧把指定来源消息滚动到可见位置。
func memoryRequestReveal(a *App, messageID string) {
	if a == nil || strings.TrimSpace(messageID) == "" {
		return
	}
	st := chatMemoryStateFor(a)
	st.revealTarget = messageID
	if st.revealSeq == nil {
		st.revealSeq = ui.NewSignal(uint64(0))
	}
	st.revealSeq.Set(st.revealSeq.Peek() + 1)
}

// memoryRevealWatch 让当前绑定订阅来源滚动请求；在消息绘制绑定里调用一次，
// memoryRevealPending 本身只读取当前值，避免在非绑定位置误读信号。
func memoryRevealWatch(a *App) {
	if a == nil {
		return
	}
	if st := chatMemoryStateFor(a); st.revealSeq != nil {
		_ = st.revealSeq.Get()
	}
}

// memoryRevealPending 在消息绘制时报告是否应把这条来源消息滚到可见处，
// 同一次跳转只滚动一次，后续重绘不会抢走用户滚动。
func memoryRevealPending(a *App, messageID string) bool {
	if a == nil || messageID == "" {
		return false
	}
	st := chatMemoryStateFor(a)
	if st.revealSeq == nil {
		return false
	}
	seq := st.revealSeq.Peek()
	if seq == 0 || seq == st.revealedSeq || st.revealTarget != messageID {
		return false
	}
	st.revealedSeq = seq
	return true
}

// memoryChatSourceLabel 返回聊天来源在候选和记忆里的展示名称，站长本人消息
// 标明「站长」以便来源跳转时能回到对应消息。
func memoryChatSourceLabel(d *Demo, sessionID, messageID string) string {
	base := "本地对话"
	if d != nil {
		if sess := d.Session(sessionID); sess != nil {
			if sess.Kind == SessionKindMio {
				base = "Mio 主对话"
			} else if title := strings.TrimSpace(sess.Title); title != "" {
				base = title
			}
			for _, m := range sess.Messages {
				if m != nil && m.ID == messageID && m.FromUser {
					return "站长 · " + base
				}
			}
		}
	}
	return base
}

func memoryCandidateTitleForMessage(m *Message) string {
	text := strings.TrimSpace(composerMessageText(m))
	if text == "" {
		return "来自对话的记忆"
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	runes := []rune(text)
	if len(runes) > 18 {
		return string(runes[:18]) + "…"
	}
	return text
}

// chatMemoryOpen 打开「从消息生成记忆候选」弹层，只预填来源消息文字，不自动
// 判定为个人偏好，范围默认取中性的事项并等待站长显式选择。
func chatMemoryOpen(a *App, m *Message, sessionID string) *chatMemoryState {
	st := chatMemoryStateFor(a)
	if m == nil {
		return st
	}
	st.sourceSession = sessionID
	st.sourceMessage = m.ID
	st.title.Set(memoryCandidateTitleForMessage(m))
	st.detail.Set(strings.TrimSpace(composerMessageText(m)))
	st.scope.Set(2)
	st.project.Set(MemoryProjectForSession(a.Demo(), sessionID))
	st.open.Set(true)
	return st
}

func chatMemorySave(a *App) bool {
	st := chatMemoryStateFor(a)
	title := strings.TrimSpace(st.title.Peek())
	detail := strings.TrimSpace(st.detail.Peek())
	if title == "" || detail == "" {
		return false
	}
	scope := MemoryScopeByIndex(st.scope.Peek())
	projectID := ""
	if scope != MemoryScopePersonal {
		projectID = strings.TrimSpace(st.project.Peek())
		if projectID == "" {
			return false
		}
	}
	store := memoryStoreFor(a)
	source := memoryChatSourceLabel(a.Demo(), st.sourceSession, st.sourceMessage)
	cand := store.AddCandidate(MemoryCandidate{
		Title: title, Summary: memorySummaryFromDetail(detail), Detail: detail,
		Category: MemoryCategoryForScope(scope), Scope: scope, ProjectID: projectID,
		Source: source, SourceSessionID: st.sourceSession, SourceMessageID: st.sourceMessage,
		Time: "刚刚",
	})
	st.open.Set(false)
	st.notice.Set(chatMemoryNotice{
		Text: "已生成记忆候选：" + title, CandidateID: cand.ID,
	})
	if m, _ := chatFindMessage(a.Demo().Session(st.sourceSession), st.sourceMessage); m != nil && m.Kind == "" {
		m.Kind = MessageKindMemorySource
		a.Demo().Touch()
	}
	return true
}

func chatMemoryConfirm(a *App, candID string) {
	store := memoryStoreFor(a)
	cand := store.Candidate(candID)
	if cand == nil || cand.Status != p13CandPending {
		return
	}
	p13ConfirmCandidate(p13StateFor(a), candID)
	if cand.Status == p13CandConfirmed {
		st := chatMemoryStateFor(a)
		st.notice.Set(chatMemoryNotice{
			Text: "已纳入记忆：" + cand.Title, CandidateID: cand.ID,
			MemoryID: cand.MemoryID, Confirmed: true,
		})
	}
}

func chatMemoryUndo(a *App) {
	store := memoryStoreFor(a)
	st := chatMemoryStateFor(a)
	n := st.notice.Peek()
	if n.CandidateID == "" {
		return
	}
	cand := store.Candidate(n.CandidateID)
	if cand == nil {
		return
	}
	p13st := p13StateFor(a)
	if cand.Status == p13CandConfirmed {
		p13UndoToast(p13st)
	}
	if cand.Status == p13CandPending {
		st.notice.Set(chatMemoryNotice{
			Text: "已生成记忆候选：" + cand.Title, CandidateID: cand.ID,
		})
	}
}

// chatMemoryDock 在 Mio 输入器上方显示候选创建与确认提示条。
func chatMemoryDock(a *App, light bool) {
	st := chatMemoryStateFor(a)
	ui.Dynamic(func() {
		n := st.notice.Get()
		if strings.TrimSpace(n.Text) == "" {
			return
		}
		p := palette(light)
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(composerMaxWidth), s.AlignSelf(s.Center),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			s.Padding(6, 10), s.Radius(8),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		)).Role(ui.RoleStatus).Children(func() {
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0))).Children(func() {
				icon("brain", 13, p.Muted)
				ui.Text(n.Text).Style(s.Of(
					s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Ink),
					s.MaxLines(1), s.Ellipsis("…"),
				))
			})
			ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
				if n.Confirmed {
					view := kitButton(false, kitBtnGhost, "查看记忆", func() {
						store := memoryStoreFor(a)
						if c, ok := store.Cite(n.MemoryID, 0); ok {
							OpenMemoryCitation(a, c)
						}
					})
					view.Style(s.Height(24))
					undo := kitButton(false, kitBtnGhost, "撤回", func() { chatMemoryUndo(a) })
					undo.Style(s.Height(24))
					return
				}
				confirm := kitButton(false, kitBtnPrimary, "确认纳入", func() {
					chatMemoryConfirm(a, n.CandidateID)
				})
				confirm.Style(s.Height(24), s.Padding(0, 10))
				confirm.Label("确认纳入：" + n.Text)
				review := kitButton(false, kitBtnSecondary, "查看候选", func() {
					a.GoTo(13)
				})
				review.Style(s.Height(24))
			})
		})
	})
}

// chatMemoryDialog 画「生成记忆候选」弹层；仅在 01 页打开。
func chatMemoryDialog(a *App, light bool) {
	if a == nil || a.Page() != 1 {
		return
	}
	st := chatMemoryStateFor(a)
	if !st.open.Get() {
		return
	}
	p := palette(light)
	w, h := memoryDialogSize(420, 560)
	formMax := memoryDialogFormHeight(h)
	ui.Dialog(st.open, func(panel ui.Element) {
		panel.Label("生成记忆候选").Style(
			s.Width(w), s.MaxHeight(h), s.Direction(s.Vertical), s.Padding(18), s.Gap(12), s.Radius(16),
			s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.Strong), s.Font(kitFontSans),
		)
		ui.Text("生成记忆候选").Style(
			s.FontSize(kitFont(15)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(p.Ink),
		)
		ui.Text("只生成待确认候选，确认前不参与模拟回复引用。不会自动推断个人偏好。").Style(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
		)
		ui.ScrollView().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MaxHeight(formMax),
		).Label("记忆候选表单").Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10)).Children(func() {
				ui.Text("候选标题（必填）").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
				title := kitInput(light, st.title, "例如：交付前先在隔离环境自测")
				title.Style(s.Width(s.Fill))
				title.Label("候选标题")
				ui.Text("候选内容（必填）").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
				detail := kitTextArea(light, st.detail, "从消息带入的内容，可继续修改", 96)
				detail.Style(s.Width(s.Fill))
				detail.Label("候选内容")
				ui.Text("记忆范围").Style(
					s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Muted),
				)
				kitSegmented(light, MemoryScopeOptions, st.scope)
				ui.Dynamic(func() {
					if st.scope.Get() == 0 {
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6)).Children(func() {
						ui.Text("所属项目（必填）").Style(
							s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Muted),
						)
						projects := MemoryProjectOptions(a.Demo())
						if len(projects) == 0 {
							ui.Text("暂无可选项目 Bot，请先创建项目或改选个人范围。").Style(
								s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
							)
							return
						}
						memoryProjectPicker(light, st.project, projects)
					})
				})
			})
		})
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
		).Children(func() {
			kitButton(light, kitBtnSecondary, "取消", func() { st.open.Set(false) })
			save := kitButton(light, kitBtnPrimary, "生成候选", func() { chatMemorySave(a) })
			save.Disabled(func() bool {
				if strings.TrimSpace(st.title.Get()) == "" || strings.TrimSpace(st.detail.Get()) == "" {
					return true
				}
				if st.scope.Get() != 0 && strings.TrimSpace(st.project.Get()) == "" {
					return true
				}
				return false
			})
		})
	})
}

// memoryDialogSize 把弹层宽度和高度限制在当前客户区内，窄窗 390×480 下也
// 不会超出窗口。
func memoryDialogSize(defW, defH float32) (float32, float32) {
	sz := ui.Current().Size().Get()
	w, h := defW, defH
	if sz.Width > 0 {
		if max := sz.Width - 32; max < w {
			w = max
		}
		if w < 240 {
			w = 240
		}
	}
	if sz.Height > 0 {
		if max := sz.Height - 24; max < h {
			h = max
		}
		if h < 180 {
			h = 180
		}
	}
	return w, h
}

// memoryDialogFormHeight 为固定标题和底部按钮预留空间，表单区域超出时在
// ScrollView 内滚动，保证保存和取消按钮始终可见。
func memoryDialogFormHeight(dialogH float32) float32 {
	h := dialogH - 200
	if h < 120 {
		h = 120
	}
	return h
}

// memoryProjectPicker 是弹层里的项目选择菜单：显示当前项目名和下拉箭头，
// 未选择时显示「未指定项目」，点击菜单项写入 selected。
func memoryProjectPicker(light bool, selected *ui.Signal[string], projects []*Contact) ui.Element {
	p := palette(light)
	current := func() string {
		id := selected.Peek()
		for _, c := range projects {
			if c != nil && c.ID == id {
				return c.Name
			}
		}
		return "未指定项目"
	}
	return ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Height(32), s.MinWidth(136), s.Padding(0, 10), s.Radius(kitRadiusField),
		s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Ink),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
		s.Hover(s.BorderColor(p.Ink.Alpha(0.28))),
	)).Role(ui.RoleButton).Focusable().
		Label(func() string { return "所属项目：" + current() }).
		PopoverMenuButton(func(m *ui.Menu) {
			for _, c := range projects {
				if c == nil {
					continue
				}
				name := c.Name
				m.Item(name).Checked(selected.Peek() == c.ID).OnClick(func() {
					selected.Set(c.ID)
				})
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Offset: 6}}).Children(func() {
		ui.Text(func() string { return current() }).Style(s.Of(
			s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
		))
		icon("chevron-down", 13, p.Muted)
	})
}

// renderMemoryCitations 在模拟回复下方展示引用记忆的版本、来源与详情摘要。
// 点击引用打开 13 页对应记忆，点击「查看来源」通过统一入口回到原消息。
func renderMemoryCitations(a *App, light bool, citations []MemoryCitation) {
	if len(citations) == 0 {
		return
	}
	p := palette(light)
	store := memoryStoreFor(a)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Radius(8),
		s.Background(p.Veil(0.03)), s.BorderWidth(1), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(6))).Children(func() {
			icon("brain", 12, p.Muted)
			ui.Text("引用记忆").Style(s.Of(
				s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Muted),
			))
		})
		for _, c := range citations {
			c := c
			exists := store != nil && store.Get(c.MemoryID) != nil
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(2),
				s.Padding(6, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
			)).Children(func() {
				if exists {
					btn := ui.ButtonBase().Label("查看引用：" + c.Title + " v" + strconv.Itoa(c.Version)).OnClick(func() {
						OpenMemoryCitation(a, c)
					})
					btn.Style(s.Of(
						s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.Gap(2),
						s.Padding(4, 6), s.Radius(6), s.Background(s.Transparent), s.BorderWidth(0),
						s.Cursor(s.CursorPointer), kitButtonMotion,
						s.Hover(s.Background(p.Hover())),
					)).Children(func() {
						ui.Text(c.Title + " · v" + strconv.Itoa(c.Version)).Style(s.Of(
							s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Ink),
						))
						ui.Text("来源：" + c.SourceLabel()).Style(s.Of(
							s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
						))
						if strings.TrimSpace(c.Detail) != "" {
							ui.Text(c.Detail).Style(s.Of(
								s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
							))
						}
					})
				} else {
					ui.Text(c.Title + " · v" + strconv.Itoa(c.Version)).Style(s.Of(
						s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(p.Subtle),
					))
					ui.Text("来源：" + c.SourceLabel() + " · 来源记忆已删除").Style(s.Of(
						s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
					))
				}
				if exists && c.SourceSessionID != "" {
					src := ui.ButtonBase().Label("查看引用来源：" + c.Title).OnClick(func() {
						OpenMemoryCitationSource(a, c)
					})
					src.Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.AlignSelf(s.Start),
						s.Height(22), s.Padding(0, 6), s.Radius(6), s.Background(s.Transparent),
						s.BorderWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
						s.TextColor(p.Subtle), s.Cursor(s.CursorPointer), kitButtonMotion,
						s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
					)).Children(func() {
						icon("arrow-up-right", 11, p.Subtle)
						ui.Text("查看来源")
					})
				}
			})
		}
	})
}

// chatMemoryActionButton 是 Mio 消息下方的「记入记忆」文字按钮。
func chatMemoryActionButton(a *App, light bool, m *Message, sessionID string) {
	if a == nil || m == nil || strings.TrimSpace(composerMessageText(m)) == "" {
		return
	}
	p := palette(light)
	msg := m
	sess := sessionID
	label := fmt.Sprintf("记入记忆：%s", m.ID)
	btn := ui.ButtonBase().Label(label).Tooltip("从这条消息生成记忆候选").OnClick(func() {
		chatMemoryOpen(a, msg, sess)
	})
	btn.Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(26), s.Padding(0, 8),
		s.Radius(8), s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(p.Subtle),
		s.Cursor(s.CursorPointer), kitButtonMotion,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Children(func() {
		icon("brain", 13, p.Subtle)
		ui.Text("记入记忆").Style(s.Of(s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5)))
	})
}

// memorySourceBadge 在来源消息旁标记「记忆来源」，让来源跳转有明确落点。
func memorySourceBadge(light bool) {
	kitTag(palette(light).IsLight(), "记忆来源")
}

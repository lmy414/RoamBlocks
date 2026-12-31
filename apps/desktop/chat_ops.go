package main

// #144 · 消息操作逻辑与回到最新。
//
// 消息操作都只改本地演示状态：编辑重发会把被编辑的站长消息改写为新正文，
// 丢弃它之后的旧对话，再启动一条新的场景化模拟回复；重新生成在原模拟回复
// 位置重新流式输出；重试与停止沿用 #63/#138 的请求绑定与定时器取消；复制
// 只写本机剪贴板。断线（#138）期间不能发送、编辑重发或重新生成，原有内容
// 与草稿保持不变。
//
// 「回到最新」按会话保存 ui.ScrollState，滚动离开底部时显示浮动按钮，
// 点击后滚动到底部。每个会话独立，不串到其他会话或页面。

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const chatLatestThreshold float32 = 24

// chatFindMessage 返回消息与会话中的位置。
func chatFindMessage(sess *Session, id string) (*Message, int) {
	if sess == nil || id == "" {
		return nil, -1
	}
	for i, m := range sess.Messages {
		if m != nil && m.ID == id {
			return m, i
		}
	}
	return nil, -1
}

// RewriteUserMessage 改写一条站长消息并移除它之后的所有消息，供编辑重发
// 使用。返回被移除消息的编号列表。正在生成的会话拒绝改写，已有合成附件
// 保留在消息上，不读写真实文件。
func (d *Demo) RewriteUserMessage(sessionID, messageID, newText string) ([]string, bool) {
	if d == nil {
		return nil, false
	}
	newText = strings.TrimSpace(newText)
	if newText == "" {
		return nil, false
	}
	s := d.Session(sessionID)
	if s == nil || s.Running {
		return nil, false
	}
	m, idx := chatFindMessage(s, messageID)
	if m == nil || (!m.FromUser && m.Origin != OriginUser) {
		return nil, false
	}
	// 保留结构化附件，并把旧的正文附件行升级成结构化字段，避免重复。
	if atts := chatMessageAttachments(m); len(atts) > 0 && len(m.Attachments) == 0 {
		m.Attachments = atts
	}
	var removed []string
	for _, tail := range s.Messages[idx+1:] {
		if tail != nil && tail.ID != "" {
			removed = append(removed, tail.ID)
		}
	}
	m.Blocks = []Block{prose(newText)}
	m.Stopped = false
	m.Interrupted = false
	m.Streaming = false
	s.Messages = s.Messages[:idx+1]
	s.Running = false
	d.bump()
	return removed, true
}

// chatForgetRequests 在编辑重发裁掉旧消息后清理关联的模拟发送请求，
// 让后续发送按新请求处理，不残留指向已删除消息的中断记录。
func chatForgetRequests(a *App, sessionID string, ids []string) {
	if a == nil || len(ids) == 0 {
		return
	}
	conn := connectionStoreFor(a)
	drop := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			drop[id] = true
		}
	}
	var requestIDs []string
	for _, r := range conn.Requests {
		if r == nil || r.SessionID != sessionID {
			continue
		}
		if drop[r.UserMsgID] || drop[r.ReplyID] {
			requestIDs = append(requestIDs, r.ID)
		}
	}
	for _, id := range requestIDs {
		conn.CompleteRequest(id)
	}
}

// composerCanStartReply 是编辑重发与重新生成共用的可发送条件：在线、不在
// 生成中且当前会话模型未被停用。
func composerCanStartReply(a *App, conv *composerConv) (*Session, bool) {
	if a == nil || conv == nil {
		return nil, false
	}
	d := a.Demo()
	sess := d.Session(conv.session)
	if sess == nil || sess.Running || conv.sending.Peek() || composerOffline(a) {
		return nil, false
	}
	if cfg, _ := d.ResolveSessionModel(conv.session); cfg.Model != "" && !d.ModelAvailable(cfg.Model) {
		return nil, false
	}
	return sess, true
}

// chatReplyForTurn 选择一条模拟回复正文：有已确认记忆引用时沿用 #136 的
// 引用文案，否则按联系人、任务与工具上下文生成场景化 Markdown 回复。
func chatReplyForTurn(a *App, sessionID, query string, attachments []string, citations []MemoryCitation, turn int) string {
	if reply := composerCitationReply(citations); reply != "" {
		return reply
	}
	return chatSceneReply(a.Demo(), sessionID, query, attachments, turn)
}

// composerQueryContext 返回某条模拟回复之前最近的站长消息正文与合成附件，
// 供场景化重试与重新生成复用上下文。
func composerQueryContext(sess *Session, reply *Message) (string, []string) {
	if sess == nil {
		return "", nil
	}
	idx := len(sess.Messages) - 1
	if reply != nil {
		if _, i := chatFindMessage(sess, reply.ID); i >= 0 {
			idx = i
		}
	}
	for i := idx - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m != nil && (m.FromUser || m.Origin == OriginUser) {
			return strings.TrimSpace(chatMessageDisplayMarkdown(m)), chatAttachmentNames(m)
		}
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m != nil && (m.FromUser || m.Origin == OriginUser) {
			return strings.TrimSpace(chatMessageDisplayMarkdown(m)), chatAttachmentNames(m)
		}
	}
	return "", nil
}

// composerEditAndResend 实现「编辑重发」：改写站长消息、移除旧回复并从
// 该位置重新生成一条本地模拟回复。成功返回 true。
func composerEditAndResend(a *App, conv *composerConv, messageID, newText string) bool {
	sess, ok := composerCanStartReply(a, conv)
	if !ok {
		return false
	}
	prev, idx := chatFindMessage(sess, messageID)
	if prev == nil || idx < 0 || (!prev.FromUser && prev.Origin != OriginUser) {
		return false
	}
	removed, ok := a.Demo().RewriteUserMessage(conv.session, messageID, newText)
	if !ok {
		return false
	}
	chatForgetRequests(a, conv.session, append([]string{messageID}, removed...))
	query := strings.TrimSpace(chatMessageDisplayMarkdown(prev))
	attachments := chatAttachmentNames(prev)
	conv.cancelStream()
	citations := RecallMemories(memoryStoreFor(a), a.Demo(), conv.session, query, 2)
	msg := a.Demo().StartMockReply(conv.session)
	if msg == nil {
		return true
	}
	if len(citations) > 0 {
		msg.Citations = append([]MemoryCitation(nil), citations...)
		a.Demo().Touch()
	}
	conv.replies++
	text := chatReplyForTurn(a, conv.session, query, attachments, citations, conv.replies)
	conv.startStream(a, text, "")
	return true
}

// composerRegenerateMessage 实现「重新生成」：在原模拟回复位置清空已输出
// 内容并重新流式生成，保留作者与原用户消息上下文；断线时拒绝并保留原文。
func composerRegenerateMessage(a *App, conv *composerConv, target *Message) bool {
	sess, ok := composerCanStartReply(a, conv)
	if !ok || target == nil {
		return false
	}
	m, idx := chatFindMessage(sess, target.ID)
	if m == nil || idx < 0 || m.FromUser || m.Origin == OriginUser {
		return false
	}
	var query string
	var attachments []string
	for i := idx - 1; i >= 0; i-- {
		prev := sess.Messages[i]
		if prev != nil && (prev.FromUser || prev.Origin == OriginUser) {
			query = strings.TrimSpace(chatMessageDisplayMarkdown(prev))
			attachments = chatAttachmentNames(prev)
			break
		}
	}
	conv.cancelStream()
	chatForgetRequests(a, conv.session, []string{m.ID})
	var citations []MemoryCitation
	if query != "" {
		citations = RecallMemories(memoryStoreFor(a), a.Demo(), conv.session, query, 2)
	}
	m.Blocks = []Block{prose("")}
	m.Streaming = true
	m.Stopped = false
	m.Interrupted = false
	m.Citations = nil
	if len(citations) > 0 {
		m.Citations = append([]MemoryCitation(nil), citations...)
	}
	m.Time = "刚刚"
	sess.Running = true
	a.Demo().Touch()
	conv.replies++
	text := chatReplyForTurn(a, conv.session, query, attachments, citations, conv.replies)
	conv.startStream(a, text, "")
	return true
}

// startSceneReply 启动一条按上下文生成的场景化模拟回复（供后续接入共享
// 输入器与重试路径使用）。
func (conv *composerConv) startSceneReply(a *App, query string, attachments []string, requestID string) {
	conv.replies++
	text := chatSceneReply(a.Demo(), conv.session, query, attachments, conv.replies)
	conv.startStream(a, text, requestID)
}

// ---------------------------------------------------------------------------
// 回到最新
// ---------------------------------------------------------------------------

// chatScrollStateFor 返回某个会话的聊天滚动状态，复用 #139 工作台的每会话
// ui.ScrollState，与持久化滚动绑定和解绑共用同一对象；「回到最新」按钮与
// 页面滚动容器因此总是同步。
func chatScrollStateFor(a *App, sessionID string) *ui.ScrollState {
	if a == nil || sessionID == "" {
		return ui.NewScrollState()
	}
	return sessionWorkspaceFor(a).chatScrollState(sessionID)
}

// chatScrollAtLatest 报告滚动容器是否在底部附近（24 DIP 以内）。
func chatScrollAtLatest(st *ui.ScrollState) bool {
	if st == nil {
		return true
	}
	return st.MaxY()-st.Y() <= chatLatestThreshold
}

// chatScrollToLatest 把会话滚动到底部。
func chatScrollToLatest(st *ui.ScrollState) {
	if st == nil {
		return
	}
	st.ScrollTo(0, math.MaxFloat32)
}

// chatBackToLatestButton 在会话滚动离开底部时显示「回到最新」浮动按钮，
// 点击后回到底部并自动隐藏。按钮随滚动状态显示/隐藏，不改变其他会话。
func chatBackToLatestButton(a *App, light bool, sessionID string) {
	st := chatScrollStateFor(a, sessionID)
	p := palette(light)
	ui.Show(func() bool { return !chatScrollAtLatest(st) }, func() {
		ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(30),
			s.Padding(0, 12), s.Radius(kitRadiusPill), s.Background(p.Elevated),
			s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.28)}),
			s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Muted),
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		)).Role(ui.RoleButton).Focusable().Label("回到最新").Tooltip("滚动到最新消息").
			OnClick(func() { chatScrollToLatest(st) }).Children(func() {
			icon("chevron-down", 13, p.Muted)
			ui.Text("回到最新").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5), s.TextColor(p.Muted),
			))
		})
	})
}

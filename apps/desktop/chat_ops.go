package main

// #144 · 消息操作逻辑与回到最新。
//
// 消息操作都只改本地演示状态：编辑重发只改写普通聊天问答里的站长消息，
// 保留该消息之后的全部轮次，再追加一条新的场景化模拟回复；重新生成只允许
// 对普通聊天问答的本地模拟回复在原位置重新流式输出；重试与停止沿用
// #63/#138 的请求绑定与定时器取消；复制只写本机剪贴板。业务消息（交办来源
// 与回报、计划结果、通知、记忆来源等）由 chatMessageProtection 保护，不能
// 编辑、重新生成或被重试覆盖，不依赖文案识别。
//
// 编辑重发与主动重新生成的模拟请求各记一笔 #143 用量，中断后的重试沿用
// 原请求编号去重。流式写入按明确的目标消息编号追加，不再默认写到最后一条
// 流式消息，非末条回复重新生成时不会波及其他轮次或业务回报。
//
// 「回到最新」按会话复用 #139 的 ui.ScrollState，滚动离开底部时显示浮动
// 按钮，点击后滚动到底部。每个会话独立，不串到其他会话或页面。

import (
	"fmt"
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

// RewriteUserMessage 改写一条普通聊天问答的站长消息，保留该消息之后的全部
// 轮次、业务消息与来源记录，不做任何静默截断。正在生成的会话、业务消息与
// 空正文拒绝改写，已有合成附件保留在消息上，不读写真实文件。
func (d *Demo) RewriteUserMessage(sessionID, messageID, newText string) bool {
	if d == nil {
		return false
	}
	newText = strings.TrimSpace(newText)
	if newText == "" {
		return false
	}
	s := d.Session(sessionID)
	if s == nil || s.Running {
		return false
	}
	m, idx := chatFindMessage(s, messageID)
	if m == nil || idx < 0 || (!m.FromUser && m.Origin != OriginUser) || m.Kind != "" {
		return false
	}
	// 保留结构化附件，并把旧的正文附件行升级成结构化字段，避免重复。
	if atts := chatMessageAttachments(m); len(atts) > 0 && len(m.Attachments) == 0 {
		m.Attachments = atts
	}
	m.Blocks = []Block{prose(newText)}
	m.Stopped = false
	m.Interrupted = false
	m.Streaming = false
	d.bump()
	return true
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

// composerReplySource 返回某条模拟回复所回应的站长消息。优先使用消息上的
// ReplyTo，避免编辑重发或非末条重新生成后因后续轮次插入而找错上下文；
// 旧消息没有 ReplyTo 时回退到它之前最近的站长消息。
func composerReplySource(sess *Session, reply *Message) *Message {
	if sess == nil {
		return nil
	}
	if reply != nil && reply.ReplyTo != "" {
		if m, _ := chatFindMessage(sess, reply.ReplyTo); m != nil && (m.FromUser || m.Origin == OriginUser) {
			return m
		}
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
			return m
		}
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m != nil && (m.FromUser || m.Origin == OriginUser) {
			return m
		}
	}
	return nil
}

// composerQueryContext 返回某条模拟回复所回应的站长消息正文与合成附件，
// 供场景化重试、重新生成与引用保留复用上下文。
func composerQueryContext(sess *Session, reply *Message) (string, []string) {
	src := composerReplySource(sess, reply)
	if src == nil {
		return "", nil
	}
	return strings.TrimSpace(chatMessageDisplayMarkdown(src)), chatAttachmentNames(src)
}

// nextChatOpRequestID 返回跨重启递增且不与已有用量记录冲突的主动操作请求
// 编号。序号持久保存在 Demo.NextChatOp，重启后不复用旧的 #143 请求编号。
func (d *Demo) nextChatOpRequestID(prefix string) string {
	if d == nil {
		return prefix + ":1"
	}
	for {
		d.NextChatOp++
		if d.NextChatOp < 1 {
			d.NextChatOp = 1
		}
		id := fmt.Sprintf("%s:%d", prefix, d.NextChatOp)
		if !d.usageRequestIDExists(id) {
			d.Touch()
			return id
		}
	}
}

func (d *Demo) usageRequestIDExists(id string) bool {
	if d == nil || d.Usage == nil {
		return false
	}
	for _, r := range d.Usage.Records {
		if r != nil && r.RequestID == id {
			return true
		}
	}
	return false
}

// composerEditAndResend 实现「编辑重发」：只改写普通聊天问答的站长消息，
// 保留后续全部轮次与业务记录，再追加一条新的本地模拟回复并记一笔用量。
// 成功返回 true。
func composerEditAndResend(a *App, conv *composerConv, messageID, newText string) bool {
	sess, ok := composerCanStartReply(a, conv)
	if !ok {
		return false
	}
	prev, idx := chatFindMessage(sess, messageID)
	if prev == nil || idx < 0 || !chatMessageCanEdit(a, conv.session, prev) {
		return false
	}
	d := a.Demo()
	if !d.RewriteUserMessage(conv.session, messageID, newText) {
		return false
	}
	query := strings.TrimSpace(chatMessageDisplayMarkdown(prev))
	attachments := chatAttachmentNames(prev)
	citations := RecallMemories(memoryStoreFor(a), d, conv.session, query, 2)
	msg := d.StartMockReply(conv.session)
	if msg == nil {
		return true
	}
	msg.ReplyTo = messageID
	if len(citations) > 0 {
		msg.Citations = append([]MemoryCitation(nil), citations...)
		d.Touch()
	}
	conv.replies++
	text := chatReplyForTurn(a, conv.session, query, attachments, citations, conv.replies)
	// #143：每次主动编辑重发计一笔，请求编号绑定新回复，重启与重复回调不重计。
	d.SimulateChatUsage(conv.session, "edit:"+msg.ID)
	conv.startStreamFor(a, text, "", msg.ID)
	return true
}

// composerRegenerateMessage 实现「重新生成」：只允许普通聊天问答的本地
// 模拟回复在原位置清空已输出内容并重新流式生成，保留作者、前一条用户消息
// 的上下文与已确认记忆引用；写入明确绑定目标消息编号，非末条回复不会波及
// 后续业务消息或回报。断线、业务消息或正在生成时拒绝并保留原文。
func composerRegenerateMessage(a *App, conv *composerConv, target *Message) bool {
	sess, ok := composerCanStartReply(a, conv)
	if !ok || target == nil {
		return false
	}
	m, idx := chatFindMessage(sess, target.ID)
	if m == nil || idx < 0 || !chatMessageCanRegenerate(a, conv.session, m) {
		return false
	}
	src := composerReplySource(sess, m)
	query := ""
	var attachments []string
	if src != nil {
		query = strings.TrimSpace(chatMessageDisplayMarkdown(src))
		attachments = chatAttachmentNames(src)
		if m.ReplyTo == "" {
			m.ReplyTo = src.ID
		}
	}
	conv.cancelStream()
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
	reqID := a.Demo().nextChatOpRequestID("regen:" + m.ID)
	// #143：每次主动重新生成计一笔，请求编号跨重启持久递增，不重复计费。
	a.Demo().SimulateChatUsage(conv.session, reqID)
	text := chatReplyForTurn(a, conv.session, query, attachments, citations, conv.replies)
	conv.startStreamFor(a, text, "", m.ID)
	return true
}

// startSceneReply 启动一条按上下文生成的场景化模拟回复（供共享输入器与
// 重试路径使用）。
func (conv *composerConv) startSceneReply(a *App, query string, attachments []string, requestID string) {
	conv.startSceneReplyFor(a, query, attachments, requestID, "")
}

// startSceneReplyFor 启动场景化模拟回复并明确流式写入的目标消息编号。
func (conv *composerConv) startSceneReplyFor(a *App, query string, attachments []string, requestID, targetID string) {
	conv.replies++
	text := chatSceneReply(a.Demo(), conv.session, query, attachments, conv.replies)
	conv.startStreamFor(a, text, requestID, targetID)
}

// ---------------------------------------------------------------------------
// 明确目标消息的流式写入（#144）
// ---------------------------------------------------------------------------

// AppendMockReplyChunkFor 只向指定编号的流式模拟回复追加文本；messageID 为
// 空时沿用最后一条流式回复的兼容逻辑。
func (d *Demo) AppendMockReplyChunkFor(sessionID, messageID, text string) bool {
	if messageID == "" {
		return d.AppendMockReplyChunk(sessionID, text)
	}
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	m, _ := chatFindMessage(s, messageID)
	if m == nil || !m.Streaming {
		return false
	}
	appended := false
	for i := range m.Blocks {
		if m.Blocks[i].Kind == BlockProse {
			m.Blocks[i].Text += text
			appended = true
			break
		}
	}
	if !appended {
		m.Blocks = append(m.Blocks, prose(text))
	}
	d.bump()
	return true
}

// FinishMockReplyFor 只结束指定编号的流式模拟回复；messageID 为空时沿用
// 原有结束逻辑。
func (d *Demo) FinishMockReplyFor(sessionID, messageID string) bool {
	if messageID == "" {
		return d.FinishMockReply(sessionID)
	}
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	changed := false
	anyStreaming := false
	for _, m := range s.Messages {
		if m == nil {
			continue
		}
		if m.ID == messageID && m.Streaming {
			m.Streaming = false
			changed = true
		}
		if m.Streaming {
			anyStreaming = true
		}
	}
	if !anyStreaming && s.Running {
		s.Running = false
		changed = true
	}
	if changed {
		d.bump()
	}
	return changed
}

// StopGenerationFor 只停止指定编号的流式模拟回复并保留已输出内容；
// messageID 为空时沿用原有停止逻辑。
func (d *Demo) StopGenerationFor(sessionID, messageID string) bool {
	if messageID == "" {
		return d.StopGeneration(sessionID)
	}
	s := d.Session(sessionID)
	if s == nil {
		return false
	}
	changed := false
	if s.Running {
		s.Running = false
		changed = true
	}
	for _, m := range s.Messages {
		if m != nil && m.ID == messageID && m.Streaming {
			m.Streaming = false
			m.Stopped = true
			changed = true
		}
	}
	if changed {
		d.bump()
	}
	return changed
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
	chatLatestButton(light, func() bool { return !chatScrollAtLatest(chatScrollStateFor(a, sessionID)) }, func() {
		chatScrollToLatest(chatScrollStateFor(a, sessionID))
	})
}

func chatLatestButton(light bool, visible func() bool, jump func()) {
	p := palette(light)
	ui.Show(visible, func() {
		ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(30),
			s.Padding(0, 12), s.Radius(kitRadiusPill), s.Background(p.Elevated),
			s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.28)}),
			s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Muted),
			s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		)).Role(ui.RoleButton).Focusable().Label("回到最新").Tooltip("滚动到最新消息").
			OnClick(jump).Children(func() {
			icon("chevron-down", 13, p.Muted)
			ui.Text("回到最新").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
			))
		})
	})
}

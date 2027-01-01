package main

// #144 · 共享消息内容渲染与消息操作界面。
//
// 本模块把聊天消息的内容渲染集中到一处：Markdown 正文、代码块与代码复制、
// 表格、引用、本地合成附件、长输出折叠，站长消息与模拟回复的复制，以及
// 普通聊天问答的编辑重发、重试、重新生成。内容全部来自本地演示数据
// （Demo 里的消息与合成附件），
// 不读取真实文件、模型、会话或网络。
//
// 渲染基于 MyGo 原生 markdown 视图：正文、列表、引用、表格、行内代码与代码
// 高亮都由原生控件绘制，文本保持可选。代码块使用自定义顶栏，提供中文
// 「复制代码」按钮。Markdown 链接被拦截，不会打开外部地址。

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 消息块的新类型（#144）：结构化代码、表格与引用也可直接作为块存放。
const (
	BlockCode       = "code"
	BlockTable      = "table"
	BlockQuote      = "quote"
	BlockAttachment = "attachment"
)

// 业务消息类型（#144）。普通聊天问答的 Kind 为空；下列业务消息不允许
// 编辑重发、重新生成或重试，避免覆盖已有来源记录。
const (
	MessageKindDelegateSource = "delegate-source" // 交办来源消息
	MessageKindDelegateReport = "delegate-report" // 交办进度与结案回报
	MessageKindScheduleResult = "schedule-result" // 定时计划模拟执行结果
	MessageKindNotice         = "notice"          // 通知消息
	MessageKindMemorySource   = "memory-source"   // 记忆候选或已确认记忆的来源消息
)

func chatMessageKindLabel(kind string) string {
	switch kind {
	case MessageKindDelegateSource:
		return "交办来源"
	case MessageKindDelegateReport:
		return "交办回报"
	case MessageKindScheduleResult:
		return "计划结果"
	case MessageKindNotice:
		return "通知"
	case MessageKindMemorySource:
		return "记忆来源"
	case "":
		return ""
	}
	return "业务记录"
}

// chatMessageProtection 返回消息的业务来源类型与显示标签。优先读消息自身的
// Kind，同时核对已加载的交办绑定与回报、计划执行记录、记忆来源和引用快照，
// 让旧存档里没有 Kind 的业务消息同样受到保护，不依赖文案识别。
func chatMessageProtection(a *App, sessionID string, m *Message) (string, string) {
	if m == nil {
		return "", ""
	}
	if m.Kind != "" {
		return m.Kind, chatMessageKindLabel(m.Kind)
	}
	if a == nil || sessionID == "" {
		return "", ""
	}
	if v, ok := a.locals[delegateLocalKey]; ok {
		if s, ok := v.(*DelegateScene); ok && s != nil {
			for _, b := range s.Bindings {
				if b != nil && b.SourceSessionID == sessionID && b.SourceMessageID == m.ID {
					return MessageKindDelegateSource, chatMessageKindLabel(MessageKindDelegateSource)
				}
			}
			for _, r := range s.Reports {
				if r != nil && r.MessageIDs != nil && r.MessageIDs[sessionID] == m.ID {
					return MessageKindDelegateReport, chatMessageKindLabel(MessageKindDelegateReport)
				}
			}
		}
	}
	if v, ok := a.locals[scheduleLocalKey]; ok {
		if s, ok := v.(*ScheduleStore); ok && s != nil {
			for _, run := range s.Runs {
				if run != nil && run.SessionID == sessionID && run.MessageID == m.ID {
					return MessageKindScheduleResult, chatMessageKindLabel(MessageKindScheduleResult)
				}
			}
		}
	}
	if v, ok := a.locals["memory.store"]; ok {
		if s, ok := v.(*MemoryStore); ok && s != nil {
			for _, mem := range s.items {
				if mem != nil && mem.SourceSessionID == sessionID && mem.SourceMessageID == m.ID {
					return MessageKindMemorySource, chatMessageKindLabel(MessageKindMemorySource)
				}
			}
			for _, cand := range s.candidates {
				if cand != nil && cand.SourceSessionID == sessionID && cand.SourceMessageID == m.ID {
					return MessageKindMemorySource, chatMessageKindLabel(MessageKindMemorySource)
				}
			}
		}
	}
	if d := a.Demo(); d != nil {
		for _, sess := range d.Sessions {
			if sess == nil {
				continue
			}
			for _, msg := range sess.Messages {
				if msg == nil {
					continue
				}
				for _, c := range msg.Citations {
					if c.SourceSessionID == sessionID && c.SourceMessageID == m.ID {
						return MessageKindMemorySource, chatMessageKindLabel(MessageKindMemorySource)
					}
				}
			}
		}
	}
	return "", ""
}

func chatMessageProtected(a *App, sessionID string, m *Message) bool {
	kind, _ := chatMessageProtection(a, sessionID, m)
	return kind != ""
}

// chatMessageCanEdit 只允许普通聊天问答里的站长消息编辑重发。
func chatMessageCanEdit(a *App, sessionID string, m *Message) bool {
	if m == nil || m.Streaming || (m.Kind != "" && chatMessageProtected(a, sessionID, m)) {
		return false
	}
	if !m.FromUser && m.Origin != OriginUser {
		return false
	}
	if chatMessageProtected(a, sessionID, m) {
		return false
	}
	if m.Kind != "" {
		return false
	}
	return true
}

// chatMessageCanRegenerate 只允许普通聊天问答的本地模拟回复重新生成。
func chatMessageCanRegenerate(a *App, sessionID string, m *Message) bool {
	if m == nil || m.Streaming || m.FromUser || m.Origin == OriginUser {
		return false
	}
	if m.Origin != OriginMock && m.Origin != OriginCustom {
		return false
	}
	if m.Kind != "" || chatMessageProtected(a, sessionID, m) {
		return false
	}
	return true
}

// chatMessageCanRetry 只允许普通聊天问答的本地模拟回复重试，避免误触业务
// 消息后追加普通问答覆盖已有业务记录。
func chatMessageCanRetry(a *App, sessionID string, m *Message) bool {
	if m == nil || m.Streaming || m.FromUser || m.Origin == OriginUser {
		return false
	}
	if m.Origin != OriginMock && m.Origin != OriginCustom {
		return false
	}
	if m.Kind != "" || chatMessageProtected(a, sessionID, m) {
		return false
	}
	return true
}

// MessageAttachment 是消息携带的本地合成附件（只含名称与大小说明）。
type MessageAttachment struct {
	Name string `json:"name"`
	Meta string `json:"meta,omitempty"`
}

const (
	chatAttachmentLinePrefix = "附件："
	chatLongOutputMaxLines   = 24
)

// chatMessageAttachmentsFromChat 把工作台会话附件转成消息携带的合成附件。
func chatMessageAttachmentsFromChat(atts []ChatAttachment) []MessageAttachment {
	if len(atts) == 0 {
		return nil
	}
	out := make([]MessageAttachment, 0, len(atts))
	for _, at := range atts {
		if strings.TrimSpace(at.Name) == "" {
			continue
		}
		out = append(out, MessageAttachment{Name: at.Name, Meta: at.Meta})
	}
	return out
}

// chatMessageAttachments 收集一条消息的合成附件：优先使用结构化字段，同时
// 兼容旧输入器写入正文末尾的「附件：a、b」行与附件块。
func chatMessageAttachments(m *Message) []MessageAttachment {
	if m == nil {
		return nil
	}
	var out []MessageAttachment
	seen := map[string]bool{}
	add := func(name, meta string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		if meta == "" {
			for _, sample := range composerSamples {
				if sample.Name == name {
					meta = sample.Meta
					break
				}
			}
		}
		out = append(out, MessageAttachment{Name: name, Meta: meta})
	}
	for _, at := range m.Attachments {
		add(at.Name, at.Meta)
	}
	for _, b := range m.Blocks {
		switch b.Kind {
		case BlockAttachment:
			add(b.Text, b.Meta)
		case BlockProse:
			for _, line := range strings.Split(b.Text, "\n") {
				trimmed := strings.TrimSpace(line)
				if !strings.HasPrefix(trimmed, chatAttachmentLinePrefix) {
					continue
				}
				names := strings.TrimSpace(strings.TrimPrefix(trimmed, chatAttachmentLinePrefix))
				for _, name := range strings.FieldsFunc(names, func(r rune) bool {
					return r == '、' || r == ',' || r == '，' || r == ';' || r == '；'
				}) {
					add(name, "")
				}
			}
		}
	}
	return out
}

// chatAttachmentNames 返回消息附件的名称列表，供模拟回复引用。
func chatAttachmentNames(m *Message) []string {
	atts := chatMessageAttachments(m)
	if len(atts) == 0 {
		return nil
	}
	names := make([]string, 0, len(atts))
	for _, at := range atts {
		names = append(names, at.Name)
	}
	return names
}

// stripChatAttachmentLines 从正文里去掉旧的「附件：…」行，避免与附件芯片重复。
func stripChatAttachmentLines(text string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), chatAttachmentLinePrefix) {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// chatMessageDisplayMarkdown 返回消息正文的 Markdown 文本：合并正文、代码、
// 表格、引用块，并去掉已由附件芯片展示的旧附件行。
func chatMessageDisplayMarkdown(m *Message) string {
	if m == nil {
		return ""
	}
	var parts []string
	for _, b := range m.Blocks {
		switch b.Kind {
		case BlockProse:
			if text := stripChatAttachmentLines(b.Text); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		case BlockCode:
			code := strings.TrimRight(b.Text, "\n")
			if strings.TrimSpace(code) == "" {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(code), "```") {
				parts = append(parts, code)
				continue
			}
			lang := strings.TrimSpace(b.Meta)
			parts = append(parts, "```"+lang+"\n"+code+"\n```")
		case BlockTable, BlockQuote:
			if strings.TrimSpace(b.Text) == "" {
				continue
			}
			if b.Kind == BlockQuote && !strings.HasPrefix(strings.TrimSpace(b.Text), ">") {
				lines := strings.Split(strings.TrimRight(b.Text, "\n"), "\n")
				for i, line := range lines {
					lines[i] = "> " + line
				}
				parts = append(parts, strings.Join(lines, "\n"))
			} else {
				parts = append(parts, b.Text)
			}
		case BlockAttachment:
			// 附件由芯片行展示。
		default:
			// 页面自有的工具、审批等块仍由对应页面绘制；共享渲染只显示正文文字，
			// 避免把工具输出误当成 Markdown。
			if b.Kind == "" && strings.TrimSpace(b.Text) != "" {
				parts = append(parts, b.Text)
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

// chatMessageCopyText 是「复制」写入剪贴板的文本：正文与合成附件名。
func chatMessageCopyText(m *Message) string {
	text := chatMessageDisplayMarkdown(m)
	atts := chatMessageAttachments(m)
	if len(atts) == 0 {
		return text
	}
	names := make([]string, 0, len(atts))
	for _, at := range atts {
		names = append(names, at.Name)
	}
	if strings.TrimSpace(text) != "" {
		text += "\n"
	}
	return text + chatAttachmentLinePrefix + strings.Join(names, "、")
}

// chatMarkdownOptions 返回按 #145 解析后的明暗外观与字号缓存的 Markdown
// 选项；每个 App 每种外观与字号复用一份，修改在 App.Local 中随 App 生命周期
// 保存。v12 对照、全局浅色、全局深色与系统主题都按实际调色板解析。
func chatMarkdownOptions(a *App, light bool) *markdown.Options {
	p := palette(light)
	fontPx := kitFont(kitSizeBody)
	key := fmt.Sprintf("chat.markdown.options/%t/%.2f", p.IsLight(), fontPx)
	return a.Local(key, func() any {
		p := p
		opts := &markdown.Options{
			PreserveLineBreaks: true,
			OnLink:             func(string) bool { return true },
			Theme: &markdown.Theme{
				FontSize:            fontPx,
				Font:                kitFontSans,
				CodeFont:            kitFontMono,
				LineHeight:          1.62,
				CodeLineHeight:      1.5,
				Text:                p.Ink,
				Muted:               p.Muted,
				Strong:              p.Ink,
				Link:                p.Ink,
				Code:                p.Ink,
				CodeBackground:      p.Veil(0.07),
				CodeSize:            0.9,
				InlineCodeSize:      0.9,
				InlineCodeMargin:    0.12,
				InlineCodePadding:   0.35,
				BlockSpacing:        0.85,
				ItemSpacing:         0.28,
				QuoteBar:            p.Strong,
				QuoteText:           p.Muted,
				QuoteBarWidth:       3,
				Rule:                p.Line,
				CodeBlockBackground: p.Well,
				CodeBlockBorder:     p.Line,
				CodeBlockRadius:     10,
				CodeBlockPadding:    0.85,
				TableBorder:         p.Line,
				TableHeader:         p.Veil(0.04),
				TableCellPadding:    [2]float32{0.62, 0.42},
				TableMaxColumn:      24,
			},
			CodeBlock: func(b *markdown.CodeBlockView) {
				chatCodeBlockView(p, b)
			},
		}
		return opts
	}).(*markdown.Options)
}

// chatCodeBlockView 是自定义代码块：语言标签与「复制代码」按钮，再加原生
// 高亮代码正文，文本可选中复制。
func chatCodeBlockView(p Colors, b *markdown.CodeBlockView) {
	lang := strings.TrimSpace(b.Language)
	label := "代码"
	if lang != "" {
		label = lang
	}
	box := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Background(p.Well), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(p.Line), s.Overflow(s.Clip),
	)).Role(ui.RoleGroup).Label("代码块 " + label)
	box.Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Padding(4, 10, 0, 10),
		)).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Subtle), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
			chatCodeCopyButton(p, b)
		})
		b.Body()
	})
}

// chatCodeCopyButton 把代码块内容写入本机剪贴板，短暂显示「已复制」。
func chatCodeCopyButton(p Colors, b *markdown.CodeBlockView) ui.Element {
	ctx := ui.Current()
	copied := ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	btn := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(22),
		s.Padding(0, 6), s.Radius(6), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.TextColor(p.Muted), s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label("复制代码").Tooltip("复制代码")
	btn.OnClick(func() {
		ctx.WriteClipboard(b.Code())
		copied.Set(true)
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(2*time.Second, func() { copied.Set(false) })
	})
	btn.Children(func() {
		ui.Show(copied, func() {
			icon("check", 12, p.Muted)
			ui.Text("已复制").Style(s.Of(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted)))
		}, func() {
			icon("copy", 12, p.Muted)
			ui.Text("复制代码").Style(s.Of(s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted)))
		})
	})
	return btn
}

// chatMarkdownView 显示消息的 Markdown 正文。流式生成时在末尾显示光标符号。
func chatMarkdownView(a *App, light bool, src string, streaming bool) {
	if streaming {
		if src == "" {
			ui.Text("正在生成…").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65), s.TextColor(palette(light).Subtle),
			))
			return
		}
		src += " ▍"
	}
	opts := chatMarkdownOptions(a, light)
	markdown.View(src, opts)
}

// chatAttachmentChipRow 渲染消息携带的本地合成附件芯片。
func chatAttachmentChipRow(light bool, atts []MessageAttachment) ui.Element {
	p := palette(light)
	return ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center),
	)).Children(func() {
		for _, at := range atts {
			at := at
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(26),
				s.Padding(0, 8), s.Radius(kitRadiusSmall), s.Background(p.Elevated),
				s.BorderWidth(1), s.BorderColor(p.Line),
			)).Label("合成附件：" + at.Name).Children(func() {
				icon("paperclip", 12, p.Muted)
				ui.Text(at.Name).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Ink),
				))
				if at.Meta != "" {
					ui.Text(at.Meta).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(p.Subtle), s.FontFeatures("tnum"),
					))
				}
			})
		}
	})
}

// chatFoldText 把长输出按非空行折叠，返回显示前缀与折叠的剩余行数。空行不
// 触发折叠，截断保留原有 Markdown 结构；若截断落在未闭合的代码围栏内，会
// 补上闭合围栏，避免把整段代码误当成正文渲染。
func chatFoldText(text string, maxLines int) (string, int) {
	if maxLines <= 0 {
		maxLines = chatLongOutputMaxLines
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	nonEmpty, cut := 0, -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		nonEmpty++
		if nonEmpty > maxLines {
			cut = i
			break
		}
	}
	if cut < 0 {
		return text, 0
	}
	shown := append([]string(nil), lines[:cut]...)
	fences := 0
	for _, line := range shown {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fences++
		}
	}
	if fences%2 == 1 {
		shown = append(shown, "```")
	}
	hidden := 0
	for _, line := range lines[cut:] {
		if strings.TrimSpace(line) != "" {
			hidden++
		}
	}
	return strings.Join(shown, "\n"), hidden
}

// chatFoldStore 保存每条消息长输出的展开状态（只在本 App 内存里）。
type chatFoldStore struct {
	open map[string]*ui.Signal[bool]
}

func chatFoldFor(a *App) *chatFoldStore {
	return a.Local("chat.fold.state", func() any {
		return &chatFoldStore{open: map[string]*ui.Signal[bool]{}}
	}).(*chatFoldStore)
}

func (st *chatFoldStore) signal(key string) *ui.Signal[bool] {
	if sig, ok := st.open[key]; ok {
		return sig
	}
	sig := ui.NewSignal(false)
	st.open[key] = sig
	return sig
}

// chatMessageContent 绘制一条消息的共享正文：长输出折叠、Markdown/代码/表格/
// 引用、流式状态与合成附件芯片。
func chatMessageContent(a *App, conv *composerConv, light bool, m *Message) {
	p := palette(light)
	text := chatMessageDisplayMarkdown(m)
	atts := chatMessageAttachments(m)
	if m.Streaming {
		chatMarkdownView(a, light, text, true)
	} else {
		key := conv.session + "/" + m.ID
		sig := chatFoldFor(a).signal(key)
		shown, remaining := chatFoldText(text, chatLongOutputMaxLines)
		if remaining > 0 {
			ui.Dynamic(func() {
				if sig.Get() {
					chatMarkdownView(a, light, text, false)
					chatFoldButton(light, "收起输出", func() { sig.Set(false) })
				} else {
					chatMarkdownView(a, light, shown, false)
					chatFoldButton(light, fmt.Sprintf("展开全部输出（剩余 %d 行）", remaining), func() { sig.Set(true) })
				}
			})
		} else if strings.TrimSpace(text) != "" {
			chatMarkdownView(a, light, text, false)
		}
	}
	if len(atts) > 0 {
		chatAttachmentChipRow(light, atts)
	}
	if m.Interrupted {
		ui.Text("连接中断，已保留已输出内容").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
		))
	} else if m.Stopped {
		ui.Text("已停止生成").Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Subtle),
		))
	}
}

// chatFoldButton 是长输出的渐隐折叠/展开按钮，文案按定稿「展开全部输出（剩余 N 行）」。
func chatFoldButton(light bool, label string, onClick func()) {
	p := palette(light)
	btn := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.AlignSelf(s.Start),
		s.Height(26), s.Padding(0, 8), s.Radius(6), s.Background(p.Elevated),
		s.BorderWidth(1), s.BorderColor(p.Line), s.Cursor(s.CursorPointer), kitButtonMotion,
		s.TextColor(p.Muted), s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label(label).OnClick(onClick)
	btn.Children(func() {
		icon("chevron-down", 12, p.Subtle)
		ui.Text(label).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5), s.TextColor(p.Muted),
		))
	})
}

// chatActionButton 是消息下方 26px 的安静图标按钮（复制、重试、重新生成、
// 编辑重发）。标签与提示使用完整中文动作名。
func chatActionButton(light bool, label, iconName string, onClick func()) {
	p := palette(light)
	ui.Box().Style(s.Of(
		s.Width(26), s.Height(26), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), kitButtonMotion, s.TextColor(p.Subtle),
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Pressed(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		icon(iconName, 14, p.Subtle)
	})
}

// chatMessageCopyAction 是站长消息与模拟回复共用的「复制」按钮。
func chatMessageCopyAction(light bool, conv *composerConv, m *Message) {
	chatActionButton(light, "复制", "copy", func() {
		if conv.ctx != nil {
			conv.ctx.WriteClipboard(chatMessageCopyText(m))
		}
		conv.focusDraft()
	})
}

// chatMessageItem 绘制一条完整的共享消息：站长气泡或带作者头像的回复，
// 以及内容、引用、状态、操作和行内编辑重发。站长消息与回复消息都保留
// 「复制」。来源定位高亮与消息自身业务类型同为「记忆来源」时只画一枚同名
// 徽标，避免同一行重复。
func chatUserBubble(p Colors, children func()) {
	ui.Column().Style(s.Of(
		s.MaxWidth(composerBubbleMax), s.Background(p.Elevated),
		s.Padding(10, 14), s.Radius(12),
	)).Children(children)
}

func chatAuthorLine(p Colors, author, at string, drawAvatar, badges func()) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
		drawAvatar()
		ui.Text(author).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(p.Ink), s.MinWidth(0), s.SingleLine(true),
		))
		if at != "" {
			ui.Text(at).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
				s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoShrink(true),
			))
		}
		if badges != nil {
			badges()
		}
	})
}

func chatMessageItem(a *App, conv *composerConv, light bool, m *Message, focused bool) {
	if a == nil || conv == nil || m == nil {
		return
	}
	if conv.ctx == nil {
		conv.ctx = ui.Current()
	}
	p := palette(light)
	st := chatEditFor(a)
	kind, kindLabel := chatMessageProtection(a, conv.session, m)
	reveal := memoryRevealPending(a, m.ID)
	if m.FromUser || m.Origin == OriginUser {
		row := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6), s.Align(s.End),
		)).Children(func() {
			ui.Dynamic(func() {
				if kind == "" && st.editing(m.ID) {
					chatEditBox(a, conv, light, m, st)
					return
				}
				chatUserBubble(p, func() {
					chatMessageContent(a, conv, light, m)
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					if focused && kindLabel != "记忆来源" {
						memorySourceBadge(light)
					}
					chatMessageCopyAction(light, conv, m)
					if kind != "" {
						kitTag(light, kindLabel)
						return
					}
					chatActionButton(light, "编辑重发", "file-text", func() {
						st.begin(m)
					})
					if conv.session == SessionMioMain {
						chatMemoryActionButton(a, light, m, conv.session)
					}
				})
			})
		})
		if reveal {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		}
		return
	}
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		chatAuthorLine(p, m.Author, m.Time, func() { composerAuthorAvatar(a, conv.session, m, 24) }, func() {
			if focused && kindLabel != "记忆来源" {
				memorySourceBadge(light)
			}
			if kind != "" {
				kitTag(light, kindLabel)
			}
		})
		ui.Column().Style(s.Of(s.PaddingLeft(32), s.Gap(10))).Children(func() {
			chatMessageContent(a, conv, light, m)
			if len(m.Citations) > 0 {
				renderMemoryCitations(a, light, m.Citations)
			}
			if !m.Streaming {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					chatMessageCopyAction(light, conv, m)
					if kind != "" {
						return
					}
					if chatMessageCanRetry(a, conv.session, m) {
						chatActionButton(light, "重试", "rotate-ccw", func() {
							composerRetryMessage(a, conv, m)
							conv.focusDraft()
						})
					}
					if chatMessageCanRegenerate(a, conv.session, m) {
						chatActionButton(light, "重新生成", "rotate-ccw", func() {
							composerRegenerateMessage(a, conv, m)
							conv.focusDraft()
						})
					}
					if conv.session == SessionMioMain {
						chatMemoryActionButton(a, light, m, conv.session)
					}
				})
			}
		})
	})
	if reveal {
		col.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
	}
}

// ---------------------------------------------------------------------------
// 行内编辑重发状态
// ---------------------------------------------------------------------------

type chatEditState struct {
	msgID *ui.Signal[string]
	text  *ui.Signal[string]
	note  *ui.Signal[string]
}

func chatEditFor(a *App) *chatEditState {
	return a.Local("chat.edit.state", func() any {
		return &chatEditState{
			msgID: ui.NewSignal(""),
			text:  ui.NewSignal(""),
			note:  ui.NewSignal(""),
		}
	}).(*chatEditState)
}

func (st *chatEditState) editing(id string) bool {
	return st.msgID.Get() == id
}

func (st *chatEditState) begin(m *Message) {
	if m == nil {
		return
	}
	st.note.Set("")
	st.msgID.Set(m.ID)
	st.text.Set(chatMessageDisplayMarkdown(m))
}

func (st *chatEditState) cancel() {
	st.msgID.Set("")
	st.text.Set("")
	st.note.Set("")
}

// chatEditBox 是用户消息的行内编辑器：原生多行输入保留系统输入法与中文
// 组词，提供「保存并重发」与「取消」。
func chatEditBox(a *App, conv *composerConv, light bool, m *Message, st *chatEditState) {
	p := palette(light)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(composerBubbleMax), s.Direction(s.Vertical), s.Gap(8),
	)).Children(func() {
		field := ui.TextArea(st.text).Placeholder("修改这条消息后重新发送")
		field.Label("编辑消息")
		field.Style(s.Of(
			s.Width(s.Fill), s.MinHeight(64), s.Padding(8, 10), s.Radius(10),
			s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.55),
			s.TextColor(p.Ink), s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink),
			s.SelectionColor(p.Ink.Alpha(0.2)),
		))
		field.Focus()
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Dynamic(func() {
				if note := st.note.Get(); note != "" {
					ui.Text(note).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
						s.TextColor(kitToneText(light, kitToneWarn)),
					))
				}
			})
			ui.ButtonBase().Label("取消").OnClick(func() { st.cancel() }).Style(s.Of(
				s.Height(28), s.Padding(0, 10), s.Radius(6), s.Background(s.Transparent),
				s.BorderWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.TextColor(p.Muted), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
			))
			ui.ButtonBase().Label("保存并重发").OnClick(func() {
				text := strings.TrimSpace(st.text.Peek())
				if text == "" {
					st.note.Set("消息不能为空")
					return
				}
				if !composerEditAndResend(a, conv, m.ID, text) {
					st.note.Set("当前离线、正在生成或模型已停用，暂时无法重发")
					return
				}
				st.cancel()
				conv.focusDraft()
			}).Style(s.Of(
				s.Height(28), s.Padding(0, 10), s.Radius(6), s.Background(p.Ink),
				s.BorderWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.FontWeight(s.Medium), s.TextColor(p.OnAccent()), s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(p.Ink.Alpha(0.9))),
			))
		})
	})
}

// chatMessageSummary 用于文档与测试的简短摘要：作者加正文首行。
func chatMessageSummary(m *Message) string {
	if m == nil {
		return ""
	}
	text := strings.TrimSpace(chatMessageDisplayMarkdown(m))
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	if len([]rune(text)) > 24 {
		text = string([]rune(text)[:24]) + "…"
	}
	if m.Author == "" {
		return text
	}
	return m.Author + "：" + text
}

// chatMessageLineCount 返回消息显示文本的行数，供长输出折叠测试核对。
func chatMessageLineCount(m *Message) int {
	text := strings.TrimRight(chatMessageDisplayMarkdown(m), "\n")
	if text == "" {
		return 0
	}
	return len(strings.Split(text, "\n"))
}

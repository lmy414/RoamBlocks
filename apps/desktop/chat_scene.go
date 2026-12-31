package main

// #144 · 场景化模拟回复与长会话用量/压缩提示。
//
// 回复正文按联系人、会话角色、关联任务、当前工具现场和合成附件生成，全部是
// 本地模拟的 Markdown 文本（可含列表、引用、表格与代码块），不连接真实模型、
// 终端、文件或网络。用量按当前会话的本地消息估算，长会话超过阈值时给出
// 「上下文已压缩 · Xk → 48k」提示，数值只用于界面验证。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	chatContextLimitTokens     = 200_000
	chatCompactThresholdTokens = 184_000
	chatCompactTargetTokens    = 48_000
	chatContextWarnPercent     = 80
)

// ChatScene 是一条本地模拟回复的上下文快照。
type ChatScene struct {
	SessionID    string
	ContactID    string
	ContactName  string
	ContactKind  string
	SessionKind  string
	SessionTitle string
	Role         string
	TaskID       string
	TaskTitle    string
	TaskStatus   string
	TaskRound    int
	TaskOwner    string
	Tool         string // 当前右栏工具页签（PaneTab）
	ToolLabel    string
	LastTool     string // 最近一条工具步骤文本
	Attachments  []string
	Query        string
}

// chatSceneFor 从 Demo 的本地状态提取回复上下文；缺字段时保持零值，不补造
// 真实项目、任务或工具信息。
func chatSceneFor(d *Demo, sessionID, query string, attachments []string) ChatScene {
	sc := ChatScene{SessionID: sessionID, Query: strings.TrimSpace(query)}
	if d == nil {
		sc.ContactName = "Mio"
		sc.ContactKind = ContactKindMio
		sc.Role = "Mio"
		return sc
	}
	sess := d.Session(sessionID)
	if sess == nil {
		sc.ContactName = "Mio"
		sc.ContactKind = ContactKindMio
		sc.Role = "Mio"
		return sc
	}
	sc.SessionKind = sess.Kind
	sc.SessionTitle = sess.Title
	sc.ContactID = sess.ContactID
	if c := d.Contact(sess.ContactID); c != nil {
		sc.ContactName = c.Name
		sc.ContactKind = c.Kind
	}
	if sc.ContactName == "" {
		sc.ContactName = d.authorForSession(sess)
	}
	sc.Role = strings.TrimSpace(sess.RoleLabel)
	if sc.Role == "" {
		sc.Role = chatRoleLabel(sess)
	}
	var task *Task
	if strings.TrimSpace(sess.TaskID) != "" {
		task = d.Task(sess.TaskID)
	}
	if task == nil {
		for _, t := range d.Tasks {
			if t != nil && t.SessionID == sess.ID {
				task = t
				break
			}
		}
	}
	if task != nil {
		sc.TaskID = task.ID
		sc.TaskTitle = task.Title
		sc.TaskStatus = task.Status
		sc.TaskRound = roundAtLeastOne(task.Round)
		sc.TaskOwner = task.Owner
		if sc.TaskOwner == "" {
			sc.TaskOwner = task.OwnerID
		}
	}
	sc.Tool = sess.PaneTab
	sc.ToolLabel = chatToolLabel(sc.Tool)
	if sc.ToolLabel == "" {
		sc.ToolLabel = chatToolLabelFromQuery(sc.Query)
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m == nil {
			continue
		}
		for _, b := range m.Blocks {
			if (b.Kind == BlockToolRow || b.Kind == BlockToolBlock) && strings.TrimSpace(b.Text) != "" {
				sc.LastTool = strings.TrimSpace(b.Text)
				break
			}
		}
		if sc.LastTool != "" {
			break
		}
	}
	if len(attachments) == 0 {
		for i := len(sess.Messages) - 1; i >= 0; i-- {
			m := sess.Messages[i]
			if m != nil && (m.FromUser || m.Origin == OriginUser) {
				attachments = chatAttachmentNames(m)
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, name := range attachments {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		sc.Attachments = append(sc.Attachments, name)
	}
	return sc
}

func chatRoleLabel(sess *Session) string {
	if sess == nil {
		return ""
	}
	switch sess.Kind {
	case SessionKindMio:
		return "Mio 主对话"
	case SessionKindBot:
		return "项目主聊"
	case SessionKindCoord:
		return "统筹"
	case SessionKindDev:
		return "开发"
	case SessionKindReview:
		return "独立审查"
	}
	if strings.TrimSpace(sess.Role) != "" {
		return sess.Role
	}
	return sess.Title
}

func chatToolLabel(pane string) string {
	switch pane {
	case PaneBoard:
		return "看板"
	case PaneHistory:
		return "历史"
	case PaneBrowser:
		return "浏览器"
	case PaneTerminal:
		return "终端"
	case PaneFiles:
		return "文件"
	}
	return ""
}

func chatToolLabelFromQuery(query string) string {
	switch {
	case strings.Contains(query, "看板"):
		return "看板"
	case strings.Contains(query, "历史"):
		return "历史"
	case strings.Contains(query, "浏览器"):
		return "浏览器"
	case strings.Contains(query, "终端"):
		return "终端"
	case strings.Contains(query, "文件") || strings.Contains(query, "diff") || strings.Contains(query, "Diff"):
		return "文件"
	}
	return ""
}

func chatSceneIdentity(sc ChatScene) string {
	contact := strings.TrimSpace(sc.ContactName)
	if contact == "" {
		contact = "Mio"
	}
	role := strings.TrimSpace(sc.Role)
	if role == "" || role == "Mio 主对话" || role == "项目主聊" || role == contact {
		return contact
	}
	return role + " · " + contact
}

func chatSceneExcerpt(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "（空消息）"
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return string(runes)
}

func chatSceneWantsTable(sc ChatScene) bool {
	q := sc.Query
	if strings.Contains(q, "表格") || strings.Contains(q, "对比") || strings.Contains(q, "汇总") ||
		strings.Contains(q, "状态") || strings.Contains(q, "任务") {
		return true
	}
	return sc.Role == "统筹" || sc.Role == "开发" || sc.Role == "独立审查"
}

func chatSceneWantsCode(sc ChatScene) bool {
	q := sc.Query
	if strings.Contains(q, "代码") || strings.Contains(q, "diff") || strings.Contains(q, "Diff") ||
		strings.Contains(q, "示例") || strings.Contains(q, "补丁") {
		return true
	}
	switch sc.Tool {
	case PaneFiles:
		return true
	case PaneTerminal:
		return true
	}
	return sc.Role == "开发"
}

func chatSceneWantsLong(sc ChatScene) bool {
	q := sc.Query
	return strings.Contains(q, "长输出") || strings.Contains(q, "详细输出") ||
		strings.Contains(q, "全部输出") || strings.Contains(q, "长会话")
}

func chatSceneCodeBlock(sc ChatScene) string {
	switch sc.Tool {
	case PaneTerminal:
		return "```sh\n# 本地模拟命令，不会执行真实终端或改动服务\nnode scripts/guard.mjs staged\n```"
	case PaneFiles:
		return "```diff\n--- a/ui/tone/sidebar.css\n+++ b/ui/tone/sidebar.css\n@@ 本地模拟 diff @@\n- border: 1px solid var(--line);\n+ border-bottom: 1px solid var(--line);\n```"
	}
	switch sc.Role {
	case "开发":
		return "```diff\n--- a/ui/tone/sidebar.css\n+++ b/ui/tone/sidebar.css\n@@ 本地模拟 diff @@\n- border: 1px solid var(--line);\n+ border-bottom: 1px solid var(--line);\n```"
	}
	return "```go\n// 本地模拟示例，不会写入真实文件\nfunc localDemo() string { return \"仅本机演示\" }\n```"
}

func chatSceneClosing(sc ChatScene) string {
	switch sc.Role {
	case "统筹":
		return "统筹只整理本地模拟任务账本与依赖，不派发真实任务，审批和验收仍由站长确认。"
	case "开发":
		return "开发改动只出现在本地演示状态里，不写入真实工作树、文件或分支。"
	case "独立审查":
		return "独立审查只核对本地模拟证据，不运行真实命令，也不改动正式环境。"
	case "项目主聊":
		return "项目 Bot 只回应本地模拟上下文，不读取真实项目目录、监听或外部渠道。"
	case "Mio 主对话", "Mio":
		return "可以继续追问、编辑重发或重新生成本条本地模拟回复；不会连接真实模型或真实会话。"
	}
	return "这条回复只在本地演示状态中生成，不连接真实模型、终端、文件或网络。"
}

// chatSceneReply 生成一条本地场景化模拟回复（Markdown）。turn 为本次会话
// 已启动的模拟回复序号，用于标明本地演示轮次。
func chatSceneReply(d *Demo, sessionID, query string, attachments []string, turn int) string {
	sc := chatSceneFor(d, sessionID, query, attachments)
	var b strings.Builder
	identity := chatSceneIdentity(sc)
	fmt.Fprintf(&b, "本地模拟回复（%s）：收到「%s」。这里只演示本机界面，不连接真实模型、真实会话、终端、文件或网络。",
		identity, chatSceneExcerpt(sc.Query, 36))
	if turn > 0 {
		fmt.Fprintf(&b, "（第 %d 条本地模拟回复）", turn)
	}
	b.WriteString("\n\n")
	if sc.TaskID != "" {
		fmt.Fprintf(&b, "> 任务 %s「%s」· %s · 第 %d 轮", sc.TaskID, sc.TaskTitle, chatSceneOr(sc.TaskStatus, "进行中"), max(1, sc.TaskRound))
		if sc.TaskOwner != "" {
			fmt.Fprintf(&b, " · 负责人 %s", sc.TaskOwner)
		}
		b.WriteString("\n\n")
	}
	if sc.ToolLabel != "" || sc.LastTool != "" {
		b.WriteString("当前上下文：")
		if sc.ToolLabel != "" {
			fmt.Fprintf(&b, "工具「%s」（本地模拟，不访问真实服务）", sc.ToolLabel)
		}
		if sc.LastTool != "" {
			if sc.ToolLabel != "" {
				b.WriteString("；")
			}
			fmt.Fprintf(&b, "最近步骤 `%s`", sc.LastTool)
		}
		b.WriteString("。\n\n")
	}
	if len(sc.Attachments) > 0 {
		fmt.Fprintf(&b, "> 合成附件：%s（仅本地模拟，不读取真实文件内容）\n\n", strings.Join(sc.Attachments, "、"))
	}
	if chatSceneWantsTable(sc) {
		b.WriteString("| 上下文 | 本地模拟值 |\n| --- | --- |\n")
		fmt.Fprintf(&b, "| 联系人 | %s |\n", chatSceneOr(sc.ContactName, "Mio"))
		if sc.Role != "" {
			fmt.Fprintf(&b, "| 角色 | %s |\n", sc.Role)
		}
		if sc.TaskID != "" {
			fmt.Fprintf(&b, "| 任务 | %s %s · %s · 第 %d 轮 |\n", sc.TaskID, sc.TaskTitle, chatSceneOr(sc.TaskStatus, "进行中"), max(1, sc.TaskRound))
		} else {
			b.WriteString("| 任务 | 当前未关联任务 |\n")
		}
		fmt.Fprintf(&b, "| 工具 | %s |\n", chatSceneOr(sc.ToolLabel, "对话"))
		if len(sc.Attachments) > 0 {
			fmt.Fprintf(&b, "| 合成附件 | %s |\n", strings.Join(sc.Attachments, "、"))
		} else {
			b.WriteString("| 合成附件 | 无 |\n")
		}
		fmt.Fprintf(&b, "| 模拟回复序号 | %d |\n\n", max(1, turn))
	}
	if chatSceneWantsCode(sc) {
		b.WriteString(chatSceneCodeBlock(sc))
		b.WriteString("\n\n")
	}
	if chatSceneWantsLong(sc) {
		b.WriteString("本地模拟长输出明细（展开后可见全部行）：\n\n")
		for i := 1; i <= 30; i++ {
			fmt.Fprintf(&b, "%d. 第 %02d 行：本地模拟检查记录，不读取真实文件或服务。\n", i, i)
		}
		b.WriteString("\n")
	}
	b.WriteString(chatSceneClosing(sc))
	return b.String()
}

func chatSceneOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// ---------------------------------------------------------------------------
// 长会话用量与压缩提示
// ---------------------------------------------------------------------------

// ChatUsage 是一个会话的本地模拟上下文用量。
type ChatUsage struct {
	UsedTokens  int    // 当前计入的模拟 token
	RawTokens   int    // 压缩前的模拟 token
	LimitTokens int    // 模拟上限
	Percent     int    // 0–100 的显示百分比
	Compacted   bool   // 是否已超过阈值并模拟压缩
	FromTokens  int    // 压缩前数值
	ToTokens    int    // 压缩后数值
	Hint        string // 压缩提示或接近上限提示
}

func chatTokenEstimate(text string) int {
	if text == "" {
		return 0
	}
	n := 0
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		n++
	}
	return n
}

// chatUsageForSession 按会话的基线百分比与本地新增消息估算用量。短消息不会
// 改变整数百分比（保留各页定稿初始值），长会话超过 184k 阈值后模拟压缩为
// 48k 起步，并给出「上下文已压缩 · Xk → 48k」提示。
func chatUsageForSession(d *Demo, sessionID string, basePercent int) ChatUsage {
	u := ChatUsage{LimitTokens: chatContextLimitTokens}
	var sess *Session
	if d != nil {
		sess = d.Session(sessionID)
	}
	if basePercent <= 0 && sess != nil {
		basePercent = sess.ContextPct
	}
	if basePercent < 0 {
		basePercent = 0
	}
	baseTokens := basePercent * u.LimitTokens / 100
	localTokens := 0
	if sess != nil {
		for _, m := range sess.Messages {
			if m == nil || m.Origin == OriginSeed {
				continue
			}
			localTokens += chatTokenEstimate(chatMessageDisplayMarkdown(m))
			for _, at := range chatMessageAttachments(m) {
				localTokens += 4 + chatTokenEstimate(at.Name)
			}
		}
	}
	raw := baseTokens + localTokens
	used := raw
	if raw >= chatCompactThresholdTokens {
		u.Compacted = true
		used = chatCompactTargetTokens + (raw - chatCompactThresholdTokens)
	}
	percent := 0
	if u.LimitTokens > 0 {
		percent = used * 100 / u.LimitTokens
	}
	if percent > 100 {
		percent = 100
	}
	u.UsedTokens = used
	u.RawTokens = raw
	u.Percent = percent
	if u.Compacted {
		u.FromTokens = raw
		u.ToTokens = used
		u.Hint = fmt.Sprintf("上下文已压缩 · %s → %s", chatTokenK(raw), chatTokenK(used))
	} else if percent >= chatContextWarnPercent {
		u.Hint = fmt.Sprintf("上下文已用 %d%% · 接近上限，本地模拟将在 %s 时压缩", percent, chatTokenK(chatCompactThresholdTokens))
	}
	return u
}

func chatTokenK(tokens int) string {
	if tokens >= 1000 {
		return fmt.Sprintf("%dk", tokens/1000)
	}
	return fmt.Sprintf("%d", tokens)
}

// chatUsageHint 返回会话当前应显示的压缩/用量提示文本（无提示时为空）。
func chatUsageHint(d *Demo, sessionID string, basePercent int) string {
	return chatUsageForSession(d, sessionID, basePercent).Hint
}

// chatCompactionRule 绘制「上下文已压缩 · 184k → 48k」样式分隔提示。
func chatCompactionRule(light bool, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	p := palette(light)
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Gap(10), s.Padding(2, 0), s.NoShrink(true),
	)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.Line))
		ui.Text(text).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitSizeCaption), s.LineHeight(1.5),
			s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.NoWrap(true),
		))
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.Line))
	})
}

// chatUsageCompactionNotice 在长会话消息列表顶部显示压缩/接近上限提示。
func chatUsageCompactionNotice(a *App, light bool, sessionID string, basePercent int) {
	if a == nil {
		return
	}
	u := chatUsageForSession(a.Demo(), sessionID, basePercent)
	if u.Hint == "" {
		return
	}
	chatCompactionRule(light, u.Hint)
}

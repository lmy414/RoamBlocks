package main

// 第 17 页「边界与异常恢复 · 离线重连、报错与空状态」（#77）。
//
// 定稿：design/mio-ui/screens/17-empty-error-recovery/17-Empty-Error-Recovery.html
// （v12，1440×900 深色）与本机参考实图 17.webp。
//
// #61 提供 52px 工作台栏、可折叠侧栏、主卡片与 328px 右栏卡片；#62 画主区
// 52px 会话标签与右栏 52px 工具页签（本页「历史」高亮）。本页只画：
//
//   - 主区：离线横幅（默认离线，可「立即重连」）、可滚动的工程 Bot 会话
//     （定稿站长消息、工具步骤、含「已中断」错误边框与「重试此步骤」的工具块），
//     以及 #63 的共享底部输入器（离线占位、草稿保留、发送与附件由 #63 与 #60
//     的 bot-main 状态驱动，与 05、09 共享）；
//   - 右栏：历史搜索（默认筛选 deploy-prod 无结果）、无匹配空态、「清空筛选」
//     后显示 #60 的真实合成历史列表（每页 25 条）与底部空工作区引导条。
//
// 全部为本地模拟数据：离线/重连、单步重试、搜索筛选和新建项目 Bot 提示只改
// 前端演示状态，不连接本机桥接、模型、真实工作树或历史记录。#63 的 composer、
// chatTurns 负责输入器与本地新增消息；本页不改公共接口文件。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p17Page      = 17
	p17Title     = "边界与异常恢复 · 离线重连、报错与空状态"
	p17SessionID = SessionBotMain

	// 定稿文案与初始筛选。
	p17DefaultQuery       = "deploy-prod"
	p17OfflinePlaceholder = "离线草稿已本地保存，重连后可继续发送…"
	p17OnlinePlaceholder  = "发消息，@ 或 /"
	p17OfflineBannerText  = "本机桥接暂时离线（127.0.0.1:4173）· 已保留当前会话与草稿"
	p17ReconnectLabel     = "立即重连"
	p17ErrorHint          = "桥接连接断开，已完成输出已保留（不会自动无限重试）"
	p17RetryStepLabel     = "重试此步骤"
	p17RecoveredHint      = "已重连并重试此步骤，后续输出已补齐（仅在本地演示）"
	p17RecoveredLine      = "PASS  integration-tests (19/19)"
	p17EmptyTitle         = "没有匹配的会话记录"
	p17EmptyDescFormat    = "当前筛选「%s」下无结果，原有历史会话未受影响。"
	p17OnboardText        = "空工作区引导：尚无项目 Bot 时"
	p17NewBotLabel        = "新建项目 Bot"

	// 定稿几何（17-Empty-Error-Recovery.html 的 CSS）。
	p17ChatMaxWidth    = 680
	p17ChatPadTop      = 20
	p17ChatPadH        = 28
	p17ChatPadBot      = 12
	p17ChatGap         = 18
	p17BodyIndent      = 32
	p17AvatarSize      = 24
	p17UserBubbleMax   = 530
	p17BannerHeight    = 38
	p17BannerPadH      = 20
	p17ToolHeadHeight  = 34
	p17HistoryToolPadV = 12

	// 右栏「历史」工具的垂直内边距（.hist-tools padding: 12px 14px 10px）。
	p17HistoryToolsPadBottom = 10
)

// 定稿里固定的深色数值：离线横幅的琥珀底/边、错误工具块的边框与页脚、
// 恢复后的成功页脚、正文与空态等。
var (
	p17OfflineBg   = s.RGBA(217, 164, 65, 0.08)
	p17OfflineLine = s.RGBA(217, 164, 65, 0.20)
	p17ErrBorder   = s.RGBA(224, 108, 117, 0.28)
	p17ErrFootBg   = s.RGBA(224, 108, 117, 0.06)
	p17ErrFootInk  = s.Hex("#E5A0A0")
	p17OKFootBg    = s.RGBA(82, 196, 138, 0.06)
	p17OKFootInk   = s.Hex("#9EDBB9")
	p17ProseInk    = s.Hex("#E4E4E7")
	p17OnboardBg   = s.RGBA(255, 255, 255, 0.02)
	p17SearchBg    = s.RGBA(255, 255, 255, 0.04)
)

// p17HoverMotion 是定稿 140ms 的底色与文字色过渡（按钮、附件、行）。
var p17HoverMotion = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// p17State 是本页的本地交互状态，保存在 App.Local("p17.state") 上。
// 它不复制 #60 的数据：搜索词、消息、草稿和附件都以 Demo 与 #63 为准，
// 这里只记单步重试是否完成、搜索输入信号和新建 Bot 提示层的开关。
type p17State struct {
	query   *ui.Signal[string]
	seedRev *ui.Signal[uint64]
	steps   map[string]bool
	seeded  bool
	botOpen *ui.Signal[bool]
}

func p17StateOf(a *App) *p17State {
	return a.Local("p17.state", func() any {
		return &p17State{
			query:   ui.NewSignal(""),
			seedRev: ui.NewSignal(uint64(0)),
			steps:   map[string]bool{},
			botOpen: ui.NewSignal(false),
		}
	}).(*p17State)
}

func init() {
	registerPage(p17Page, p17Title, p17Draw)
	registerPanel(p17Page, p17DrawPanel)
}

// p17Offline 返回本页输入器的离线信号（#63 的每页离线开关，页面 17 默认离线）。
func p17Offline(a *App) *ui.Signal[bool] {
	return composerOfflineFor(a, p17Page)
}

// p17EnsureHistorySeed 在页面首次显示时把 #60 的共享历史查询设为定稿的
// deploy-prod，让右栏呈现无匹配空态；只播一次，之后保留用户的筛选状态。
// 用 Watch 的 apply 写信号，避免在视图构建里直接写绑定之外的信号。
func p17EnsureHistorySeed(a *App, st *p17State) {
	ui.Watch(func() bool { return a.Page() == p17Page }, func(active, _ bool) {
		if !active || st.seeded {
			return
		}
		st.seeded = true
		if d := a.Demo(); d != nil && d.HistoryQuery != p17DefaultQuery {
			d.SetHistoryQuery(p17DefaultQuery)
		}
	})
}

// p17Draw 画主卡片 52px 顶栏以下的内容：离线横幅、可滚动会话和 #63 输入器。
// 离线横幅与输入器占位只绑定离线信号，不订阅每次按键都会变化的演示版本，
// 避免输入草稿时重建输入框。
func p17Draw(a *App) {
	p := palette(false)
	st := p17StateOf(a)
	offline := p17Offline(a)
	p17EnsureHistorySeed(a, st)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.MinHeight(0),
		s.Background(p.Card), s.Font(kitFontSans), s.Overflow(s.Clip),
	)).Children(func() {
		ui.Show(func() bool { return offline.Get() }, func() {
			p17OfflineBanner(a, p)
		})
		p17Chat(a, p, st)
		ui.Dynamic(func() {
			placeholder := p17OnlinePlaceholder
			if offline.Get() {
				placeholder = p17OfflinePlaceholder
			}
			composer(a, placeholder)
		})
	})
}

// p17OfflineBanner 是 38px 的离线提示条（.offline-strip）：警告灯、提示文字和
// 「立即重连」次级按钮。重连只把本页输入器的离线开关关掉，不触碰真实桥接。
func p17OfflineBanner(a *App, p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p17BannerHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.PaddingLeft(p17BannerPadH), s.PaddingRight(p17BannerPadH),
		s.Background(p17OfflineBg), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p17OfflineLine),
	)).Role(ui.RoleStatus).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Grow(1), s.MinWidth(0),
		)).Children(func() {
			kitBeacon(false, kitToneWarn)
			ui.Text(p17OfflineBannerText).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
			))
		})
		reconnect := ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Height(26), s.PaddingLeft(10), s.PaddingRight(10), s.Radius(kitRadiusSmall),
			s.NoShrink(true), s.Background(p.Veil(0.06)), s.TextColor(p.Muted),
			s.Cursor(s.CursorPointer), p17HoverMotion,
			s.Hover(s.Background(p.Veil(0.10)), s.TextColor(p.Ink)),
			s.Pressed(s.Background(p.Veil(0.14)), s.TextColor(p.Ink), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(p17ReconnectLabel).OnClick(func() {
			composerSetOffline(a, false)
		})
		reconnect.Children(func() {
			icon("rotate-ccw", 12, p.Muted)
			ui.Text(p17ReconnectLabel).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted), s.NoWrap(true),
			))
		})
	})
}

// p17Chat 是可滚动会话区（.chat-scroll）：680 宽居中列，先画 17 页定稿消息，
// 末尾调用 #63 的 chatTurns 画本地新发送的消息和模拟回复。
func p17Chat(a *App, p Colors, st *p17State) {
	ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.PaddingTop(p17ChatPadTop), s.PaddingLeft(p17ChatPadH),
		s.PaddingRight(p17ChatPadH), s.PaddingBottom(p17ChatPadBot),
	)).Label("RoamBlocks 工程 Bot 会话").Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(p17ChatMaxWidth), s.AlignSelf(s.Center),
			s.Direction(s.Vertical), s.Gap(p17ChatGap),
		)).Children(func() {
			p17SeedMessages(a, p, st)
			chatTurns(a)
		})
	})
}

// p17SeedMessages 只画 17 页自己的定稿消息（m17- 前缀）。05/09/17 共用
// bot-main 会话，各页只画自己的示例，本地新消息由 chatTurns 统一追加。
func p17SeedMessages(a *App, p Colors, st *p17State) {
	sess := a.Demo().Session(p17SessionID)
	if sess == nil {
		return
	}
	for _, m := range sess.Messages {
		if m == nil || m.Origin != OriginSeed || !strings.HasPrefix(m.ID, "m17-") {
			continue
		}
		p17SeedMessage(a, p, st, m)
	}
}

func p17SeedMessage(a *App, p Colors, st *p17State, m *Message) {
	if m.FromUser {
		p17UserBubble(p, p17MessageText(m))
		return
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			avatar(false, p17AvatarSize)
			ui.Text(m.Author).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.TextColor(p.Ink), s.NoWrap(true),
			))
			ui.Text(m.Time).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"), s.NoWrap(true),
			))
		})
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingLeft(p17BodyIndent), s.Gap(10),
		)).Children(func() {
			// 定稿的工具块页脚已写明同一条断线提示；#60 种子里紧跟其后的同文
			// 正文块不再重复画出，保持与定稿一致。
			lastHint := ""
			for i, b := range m.Blocks {
				if b.Kind == BlockProse && lastHint != "" && b.Text == lastHint {
					continue
				}
				p17Block(a, p, st, m.ID, i, b)
				if b.Kind == BlockToolBlock {
					lastHint = b.Hint
				}
			}
		})
	})
}

func p17MessageText(m *Message) string {
	if m == nil {
		return ""
	}
	var parts []string
	for _, b := range m.Blocks {
		if b.Kind == BlockProse && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// p17UserBubble 是右对齐的站长气泡（.msg-user-wrap / .msg-user）：最大宽
// 530（680 的 78%）、叠加底、12 圆角、内边距 10×14、13px/1.55。
func p17UserBubble(p Colors, text string) {
	if text == "" {
		return
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.End),
	)).Children(func() {
		ui.Text(text).Selectable().Style(s.Of(
			s.MaxWidth(p17UserBubbleMax), s.Background(p.Elevated), s.Padding(10, 14),
			s.Radius(12), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.LineHeight(1.55), s.TextColor(p.Ink),
		))
	})
}

func p17Block(a *App, p Colors, st *p17State, msgID string, index int, b Block) {
	switch b.Kind {
	case BlockToolRow:
		p17ToolRow(p, b)
	case BlockToolBlock:
		p17ToolBlock(a, p, st, msgID, index, b)
	case BlockProse:
		if b.Text == "" {
			return
		}
		ui.Text(b.Text).Selectable().Style(s.Of(
			s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.LineHeight(1.65), s.TextColor(proseInkFor(p)),
		))
	default:
		if b.Text != "" {
			ui.Text(b.Text).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.65),
				s.TextColor(p17Ink(p)),
			))
		}
	}
}

func p17Ink(p Colors) s.Color {
	if p.IsLight() {
		return p.Ink
	}
	return p17ProseInk
}

// p17ToolRow 是折叠的工具步骤行（.tool-row）：14px 图标、等宽命令、右侧
// 「已保留」与对勾。定稿为不可展开的展示行，本页只还原外观。
func p17ToolRow(p Colors, b Block) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.MinHeight(30), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.Radius(6), s.Background(s.Transparent),
		p17HoverMotion, s.Hover(s.Background(p.Hover())),
	)).Children(func() {
		iconName := b.Icon
		if iconName == "" {
			iconName = "file-code"
		}
		icon(iconName, 14, p.Muted)
		ui.Text(b.Text).Style(s.Of(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
		)).Children(func() {
			if b.Meta != "" {
				ui.Text(b.Meta).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
				))
			}
			icon("check", 13, p.Subtle)
		})
	})
}

// p17StepKey 为定稿工具块生成稳定的本地重试键。
func p17StepKey(msgID string, index int, b Block) string {
	return fmt.Sprintf("%s:%d:%s", msgID, index, b.Text)
}

// p17ToolBlock 是带中断输出的工具块（.tool-block）：34px 头部、等宽输出和
// 错误页脚。离线时点「重试此步骤」不写状态也不追加消息；重连后点击只把
// 这一步骤标为已恢复并补上最后一行输出，不改 Demo 消息也不重复发送。
func p17ToolBlock(a *App, p Colors, st *p17State, msgID string, index int, b Block) {
	key := p17StepKey(msgID, index, b)
	ui.Dynamic(func() {
		_ = st.seedRev.Get()
		done := st.steps[key]
		failed := b.State == "error" && !done
		border := p.Line
		if failed {
			border = p17ErrBorder
		}
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(8), s.Background(p.Well),
			s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip),
		)).Children(func() {
			p17ToolBlockHead(p, b, done)
			lines := append([]string(nil), b.Output...)
			if done {
				lines = append(lines, p17RecoveredLine)
			}
			if len(lines) > 0 {
				ui.Text(strings.Join(lines, "\n")).Selectable().Style(s.Of(
					s.Width(s.Fill), s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)),
					s.LineHeight(1.65), s.Padding(10, 12), s.TextColor(p.Muted),
				))
			}
			if b.Hint != "" || b.ActionLabel != "" {
				p17ToolBlockFoot(a, p, st, key, b, done)
			}
		})
	})
}

func p17ToolBlockHead(p Colors, b Block, done bool) {
	meta := b.Meta
	metaColor := p.Subtle
	if done {
		meta = "已恢复"
		metaColor = kitToneText(false, kitToneOK)
	} else if b.State == "error" {
		metaColor = kitToneColor(false, kitToneErr)
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p17ToolHeadHeight), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 12),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		iconName := b.Icon
		if iconName == "" {
			iconName = "terminal"
		}
		icon(iconName, 14, p.Muted)
		ui.Text(b.Text).Style(s.Of(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		))
		if meta != "" {
			ui.Text(meta).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(metaColor),
				s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
			))
		}
	})
}

func p17ToolBlockFoot(a *App, p Colors, st *p17State, key string, b Block, done bool) {
	bg := s.Transparent
	ink := p.Subtle
	if done {
		bg = p17OKFootBg
		ink = p17OKFootInk
		if p.IsLight() {
			ink = kitToneText(true, kitToneOK)
		}
	} else if b.State == "error" {
		bg = p17ErrFootBg
		ink = p17ErrFootInk
		if p.IsLight() {
			ink = kitToneText(true, kitToneErr)
		}
	}
	hint := b.Hint
	if done {
		hint = p17RecoveredHint
	}
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(10), s.Padding(8, 12),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line), s.Background(bg),
	)).Children(func() {
		ui.Text(hint).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
			s.TextColor(ink), s.Grow(1), s.MinWidth(0),
		))
		if done {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.NoShrink(true),
			)).Children(func() {
				icon("check", 12, ink)
				ui.Text("本步骤已重试").Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(ink), s.NoWrap(true),
				))
			})
			return
		}
		label := b.ActionLabel
		if label == "" {
			label = p17RetryStepLabel
		}
		retry := ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Height(24), s.PaddingLeft(10), s.PaddingRight(10), s.Radius(kitRadiusSmall),
			s.NoShrink(true), s.Background(p.Veil(0.06)), s.TextColor(p.Ink),
			s.Cursor(s.CursorPointer), p17HoverMotion,
			s.Hover(s.Background(p.Veil(0.10))),
			s.Pressed(s.Background(p.Veil(0.14)), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
			p17RetryStep(a, st, key)
		})
		retry.Children(func() {
			icon("rotate-ccw", 12, p.Ink)
			ui.Text(label).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink), s.NoWrap(true),
			))
		})
	})
}

// p17RetryStep 单步重试打断的工具步骤。离线或已重试时直接返回：不追加任何
// 消息，不动草稿与附件，也不改变工具块；重连后首次点击只标记本步骤完成。
func p17RetryStep(a *App, st *p17State, key string) {
	if p17Offline(a).Peek() || st.steps[key] {
		return
	}
	st.steps[key] = true
	st.seedRev.Set(st.seedRev.Peek() + 1)
}

// ---------------------------------------------------------------------------
// 右栏「历史」：deploy-prod 无匹配态、清空筛选后的真实合成列表和空工作区引导

// p17DrawPanel 画右栏 #62 工具页签下的内容：历史搜索、空态或列表、底部引导条。
func p17DrawPanel(a *App) {
	p := palette(false)
	st := p17StateOf(a)
	p17EnsureHistorySeed(a, st)

	// 其它页或测试改了 Demo 的共享查询时，把本地输入框同步过来。
	// 读 DemoVersion 信号才能订阅共享查询的变化；只在值不同步时写本地
	// 输入信号，不重建输入框，因此正在编辑的焦点与光标保持不动。
	ui.Watch(func() string {
		_ = a.DemoVersion().Get()
		return a.Demo().HistoryQuery
	}, func(q, _ string) {
		if st.query.Peek() != q {
			st.query.Set(q)
		}
	})

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Background(p.Card), s.Font(kitFontSans),
	)).Children(func() {
		p17HistoryTools(a, p, st)
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			v := a.Demo().HistoryView()
			if len(v.Items) == 0 {
				p17HistoryEmpty(a, p, string(st.query.Get()), v.Query)
			} else {
				p17HistoryList(p, v)
			}
		})
		p17OnboardStrip(a, p, st)
	})
	p17NewBotDialog(a, p, st)
}

func p17HistoryTools(a *App, p Colors, st *p17State) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true),
		s.PaddingTop(p17HistoryToolPadV), s.PaddingLeft(14), s.PaddingRight(14),
		s.PaddingBottom(p17HistoryToolsPadBottom), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Height(kitInputHeight), s.NoShrink(true),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.PaddingLeft(10), s.PaddingRight(10), s.Radius(kitRadiusField),
			s.Background(p17SearchBg),
		)).Children(func() {
			icon("search", 14, p.Subtle)
			in := ui.TextInput(st.query).Placeholder("搜索会话…")
			in.Label("搜索会话")
			in.Style(s.Of(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.MinHeight(0), s.Padding(0),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Hover(s.BorderColor(s.Transparent)),
				s.Focused(s.BorderColor(s.Transparent)),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
				s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
			))
			in.OnChange(func() {
				a.Demo().SetHistoryQuery(st.query.Peek())
			})
			ui.Show(func() bool { return st.query.Get() != "" }, func() {
				clear := ui.Box().Style(s.Of(
					s.Width(20), s.Height(20), s.Radius(kitRadiusSmall), s.NoShrink(true),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Cursor(s.CursorPointer), p17HoverMotion,
					s.Hover(s.Background(p.Hover())),
				)).Role(ui.RoleButton).Focusable().Label("清空搜索").OnClick(func() {
					p17ClearHistory(a, st)
				})
				clear.Children(func() {
					icon("x", 12, p.Subtle)
				})
			})
		})
	})
}

// p17ClearHistory 清空筛选：写空本地输入与 Demo 查询，让右栏显示真实合成列表。
func p17ClearHistory(a *App, st *p17State) {
	st.query.Set("")
	a.Demo().SetHistoryQuery("")
}

func p17HistoryEmpty(a *App, p Colors, localQuery, demoQuery string) {
	q := strings.TrimSpace(localQuery)
	if q == "" {
		q = strings.TrimSpace(demoQuery)
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(10), s.Padding(28, 24),
	)).Role(ui.RoleStatus).Children(func() {
		icon("search", 24, p.Subtle)
		ui.Text(p17EmptyTitle).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
			s.TextColor(p.Ink), s.TextAlign(s.Center),
		))
		desc := "暂无历史会话记录。"
		if q != "" {
			desc = fmt.Sprintf(p17EmptyDescFormat, q)
		}
		ui.Text(desc).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55),
			s.MaxWidth(240), s.TextAlign(s.Center), s.TextColor(p.Subtle),
		))
		btn := kitButton(false, kitBtnSecondary, "清空筛选", func() { p17ClearHistory(a, p17StateOf(a)) })
		btn.Style(s.MarginTop(4))
	})
}

// p17HistoryList 把 #60 的真实合成历史列表画在可滚动区域（每页 25 条），
// 清空筛选后就显示这些条目；不新建任何假数据。
func p17HistoryList(p Colors, v HistoryView) {
	ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
	)).Label("会话历史列表").Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical),
		)).Children(func() {
			for _, e := range v.Items {
				p17HistoryRow(p, e)
			}
		})
	})
}

func p17HistoryRow(p Colors, e HistoryEntry) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical), s.Gap(4),
		s.Padding(12, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(10),
		)).Children(func() {
			ui.Text(e.Title).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium),
				s.TextColor(p.Ink), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				s.Ellipsis("…"),
			))
			ui.Text(e.Time).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true), s.MaxLines(1),
			))
		})
		ui.Text(e.Desc).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		))
	})
}

// p17OnboardStrip 是右栏底部空工作区引导条（.onboard-strip）：说明尚无项目
// Bot 时的入口，「新建项目 Bot」只打开本地说明弹层，不创建真实 Bot。
func p17OnboardStrip(a *App, p Colors, st *p17State) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Padding(12, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
		s.Background(p17OnboardBg),
	)).Children(func() {
		ui.Text(p17OnboardText).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		))
		btn := ui.Box().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
			s.Height(26), s.PaddingLeft(10), s.PaddingRight(10), s.Radius(kitRadiusSmall),
			s.NoShrink(true), s.Background(p.Ink), s.TextColor(p.OnAccent()),
			s.Cursor(s.CursorPointer), p17HoverMotion,
			s.Hover(s.Background(p.Ink.Alpha(0.9))),
			s.Pressed(s.Background(p.Ink.Alpha(0.82)), s.Scale(0.96)),
		)).Role(ui.RoleButton).Focusable().Label(p17NewBotLabel).OnClick(func() {
			st.botOpen.Set(true)
		})
		btn.Children(func() {
			icon("plus", 12, p.OnAccent())
			ui.Text(p17NewBotLabel).Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(p.OnAccent()), s.NoWrap(true),
			))
		})
	})
}

// p17NewBotDialog 说明「新建项目 Bot」在本期只做本地演示，不创建真实目录、
// Bot 或权限。Esc 或按钮关闭。
func p17NewBotDialog(a *App, p Colors, st *p17State) {
	ui.Dialog(st.botOpen, func(panel ui.Element) {
		panel.Label("新建项目 Bot").Style(s.Of(
			s.Width(360), s.Direction(s.Vertical), s.Padding(18), s.Gap(12),
			s.Radius(16), s.Background(p.Card), s.BorderWidth(1), s.BorderColor(p.Strong),
			s.Font(kitFontSans),
		))
		ui.Text("新建项目 Bot").Style(s.Of(
			s.FontSize(kitFont(15)), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextColor(p.Ink),
		))
		ui.Text("本期只演示原生界面：不会创建真实项目 Bot、目录或权限，也不连接本机桥接。").Style(s.Of(
			s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.55), s.TextColor(p.Subtle),
		))
		ui.Row().Style(s.Of(
			s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.MarginTop(4),
		)).Children(func() {
			kitButton(false, kitBtnPrimary, "知道了", func() { st.botOpen.Set(false) })
		})
	})
}

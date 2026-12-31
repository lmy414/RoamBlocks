package main

// 第 8 页「命令面板与系统入口 · ⌘K 与更新提示」（#78）。
//
// 定稿：design/mio-ui v12 的 08-system-overlays/08-System-Overlays.html 与本机
// 参考实图 8.webp（1440×900，深色）。页面结构：
//
//   - 主区：还原 08 定稿的暗色简略对话背景，只画前两条简讯（站长提问与 Mio
//     的回复，含行内代码 1px）和底部输入器，不画完整 01 的工具块、压缩提示、
//     运行中浮条、消息操作或任务看板摘要；
//   - 右栏：registerPanel(8, p08DrawPanel) 只画任务 #12 的标题与状态行
//     （#12 侧栏与看板去杂乱 / 进行中 18:40），与定稿 08 的 rp-body 一致；
//   - 整窗浮层：registerOverlay(8, p08Overlay) 在窗口级 Overlay 上画命令面板
//     （560 宽、圆角 12、#16161A 底、遮罩 rgba(0,0,0,0.56)、顶部 112）和右下
//     更新提示条（v0.3.17 可用 · 修复终端缩放 · 稍后 / 查看更新）。
//
// 命令面板空查询保持定稿 9 条（快速跳转 3、常用操作 4、最近任务 2）；输入任意
// 内容后可按页码（1..18、01、p8、page 8、第8页）或别名搜索全部 18 页，也可搜
// 会话与常用操作。Up/Down 选中、Enter 或点击执行、Esc / 点击遮罩 / Ctrl+K 取消
// 并返回前页；面板是窗口级 Modal 层，焦点进入搜索框、Tab 限制在面板与提示条内，
// 关闭后把焦点还给前页（前一页默认焦点如 #63 输入器）。「稍后」只隐藏本次 App
// 的提示条并把焦点还给搜索框；「查看更新」进入第 14 页并同步 Demo 导航到更新。
//
// 数据全部来自 #60 的本地演示状态与设计定稿文案，不访问网络、文件或真实会话。

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// p08Page is the overlay page id (route.go overlaysPage).
	p08Page = 8
	// p08Title is the design <title> of screen 08.
	p08Title = "命令面板与系统入口 · ⌘K 与更新提示"

	p08SearchPlaceholder = "搜索会话、任务或命令…"
	p08SearchLabel       = "搜索会话、任务或命令"
	p08FootHint          = "↑↓ 选择 · ↵ 打开 · Esc 关闭"
	p08EmptyTitle        = "没有匹配的会话、任务或页面"
	p08EmptyHint         = "试试页码（如 14）或名称（如 看板）"
	p08ResultsGroup      = "搜索结果"
	p08UpdateNote        = "修复终端缩放"

	p08PaletteW    = 560
	p08PaletteTop  = 112
	p08SearchH     = 48
	p08ItemH       = 36
	p08FootH       = 34
	p08ResultsMinH = 120
	p08BottomGap   = 24

	// Update toast geometry (.update-toast): 20px from the bottom and sides,
	// 44px high. While it shows, the command results keep this bottom inset.
	p08ToastInset = 20
	p08ToastH     = 44
	p08ToastGap   = 12

	// Entrance durations of design screen 08: mio-pop-in 160ms and
	// mio-toast-in 200ms (both cubic-bezier(0.16,1,0.3,1)).
	p08PopDur   = 160 * time.Millisecond
	p08ToastDur = 200 * time.Millisecond
)

var (
	p08PaletteBG = s.Hex("#16161A")
	p08ToastBG   = s.Hex("#1C1C20")
	p08Scrim     = s.RGBA(0, 0, 0, 0.56)
	// p08ProseColor is the dark .prose text color #E4E4E7 of the design.
	p08ProseColor = s.Hex("#E4E4E7")
)

// The two simplified background messages of design screen 08 (the backdrop
// only shows these lines, not the full conversation of page 01).
const (
	p08BackdropUser = "把侧栏和看板里的边框卡片清掉，顺便让工程 Bot 跑一遍 UI 检查看有没有溢出。"
	p08BackdropBot  = "已让工程 Bot 去掉嵌套边框并改用底色差与 1px 细线，检查全部通过。"
)

// p08Wash is the design's 140ms background/color wash for command items.
var p08Wash = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: kitDurFast, Ease: ui.EaseOut},
})

// Entrance motion of design screen 08 (08-System-Overlays.html):
//
//	.pop-confirm,.cmd-palette{animation:mio-pop-in 160ms cubic-bezier(0.16,1,0.3,1) both;}
//	.undo-toast,.update-toast{animation:mio-toast-in 200ms cubic-bezier(0.16,1,0.3,1) both;}
//
// mio-pop-in comes from opacity 0, translateY(-4px) scale(0.98); mio-toast-in
// from opacity 0, translateY(8px). The page honors prefers-reduced-motion
// (animation:none !important) by dropping the Enter style with s.When.
var (
	p08PopMotion = ui.Animate(&ui.Transition{
		Opacity: true, Pose: true,
		Animation: ui.Animation{Duration: p08PopDur, Ease: ui.CubicBezier(0.16, 1, 0.3, 1)},
	})
	p08ToastMotion = ui.Animate(&ui.Transition{
		Opacity: true, Pose: true,
		Animation: ui.Animation{Duration: p08ToastDur, Ease: ui.CubicBezier(0.16, 1, 0.3, 1)},
	})
)

// p08PaletteWidth is the design's width: 560px, at most calc(100vw - 32px).
func p08PaletteWidth(windowW float32) float32 {
	w := float32(p08PaletteW)
	if windowW-32 < w {
		w = windowW - 32
	}
	if w < 0 {
		w = 0
	}
	return w
}

// p08PageSpec describes one of the 18 design pages searchable from the palette.
// The icon is a Kubai Line name; aliases are the Chinese/English words the
// acceptance checklist uses for the page.
type p08PageSpec struct {
	page    int
	icon    string
	aliases []string
}

// p08PageSpecs lists all 18 pages in design order for page-number and alias
// searches.
var p08PageSpecs = []p08PageSpec{
	{1, "message-square", []string{"mio", "对话", "主聊天", "聊天", "chat"}},
	{2, "history", []string{"统筹", "历史", "会话历史", "直聊", "bot 直聊"}},
	{3, "shield", []string{"审查", "独立审查", "审批", "热更新", "确认"}},
	{4, "kanban", []string{"看板", "全局看板", "任务", "进度"}},
	{5, "globe", []string{"浏览器", "内置浏览器", "预览", "视口", "终端入口", "工程 bot"}},
	{6, "clock", []string{"定时", "计划", "计划任务", "记忆", "cron", "调度"}},
	{7, "settings", []string{"设置", "角色", "推理", "预算", "模型"}},
	{8, "search", []string{"命令面板", "系统入口", "⌘k", "ctrl+k", "更新提示", "搜索", "浮层"}},
	{9, "terminal", []string{"终端", "安全终端", "pty", "密码", "secure terminal"}},
	{10, "folder", []string{"工作区", "文件", "diff", "差异", "代码差异", "worktree", "侧栏重构", "开发"}},
	{11, "file-text", []string{"任务详情", "时间线", "回溯", "验收", "任务", "#12"}},
	{12, "app-window", []string{"bot", "右键菜单", "bot 设置", "新建项目 bot", "身份", "授权", "改码授权"}},
	{13, "brain", []string{"记忆中心", "记忆", "候选", "偏好", "事项", "归并"}},
	{14, "download", []string{"更新", "版本更新", "回退", "审批", "审批队列", "版本", "快照", "升级"}},
	{15, "sliders", []string{"设置", "供应商", "模型供应商", "用量", "预算", "模型"}},
	{16, "cpu", []string{"设置", "节点", "运行节点", "服务器", "登录", "渠道", "外部渠道", "终端主机", "github", "通知"}},
	{17, "rotate-ccw", []string{"空态", "异常", "异常恢复", "离线", "重连", "错误", "恢复", "边界"}},
	{18, "smartphone", []string{"移动端", "手机", "窄窗口", "390", "响应式", "抽屉", "折叠"}},
}

// p08Entry is one command palette row: either one of the nine design defaults
// or one of the 18 pages.
type p08Entry struct {
	id       string // stable id, e.g. "quick:mio", "op:terminal", "task:12", "page:14"
	group    string // 快速跳转 / 常用操作 / 最近任务 / 全部页面
	label    string
	meta     string
	icon     string // Kubai Line icon name (empty for avatars)
	avatar   string // "mio" | "eng" | ""
	page     int    // target page, 1..18
	keywords []string
	tokens   []string // page number forms, e.g. "14", "p14", "第14页"
}

// p08State is the page's local state kept in App.Local so every App (and every
// test) has its own. query and sel are made fresh each time the overlay mounts
// so re-entering the palette always starts from the empty query.
type p08State struct {
	query     *ui.Signal[string]
	sel       *ui.Signal[int]
	dismissed *ui.Signal[bool] // update toast hidden by 稍后
	search    ui.Element       // command search field, for focus restore
	items     map[string]ui.Element
	// drawn records that this App's page 08 is this implementation, so the
	// globally registered overlay stays dormant when an isolated test swaps
	// page 08 for another draw function.
	drawn bool
}

func p08StateFor(a *App) *p08State {
	st, _ := a.Local("page08", func() any {
		return &p08State{
			query:     ui.NewSignal(""),
			sel:       ui.NewSignal(0),
			dismissed: ui.NewSignal(false),
			items:     map[string]ui.Element{},
		}
	}).(*p08State)
	return st
}

func init() {
	registerPage(p08Page, p08Title, p08Draw)
	registerPanel(p08Page, p08DrawPanel)
	registerOverlay(p08Page, p08Overlay)
}

// p08Draw is the main card content of page 08: the simplified dark 01
// conversation backdrop of the design (only the first two messages and the
// composer; no tool blocks, running pill or board summary).
func p08Draw(a *App) {
	if a == nil {
		return
	}
	p08StateFor(a).drawn = true
	p := palette(false)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(p.Card), s.MinHeight(0),
	)).Children(func() {
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(20, 28, 12),
		)).Label("对话消息").Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(680), s.AlignSelf(s.Center),
				s.Direction(s.Vertical), s.Gap(18),
			)).Children(func() {
				p08BackdropMessages(p)
			})
		})
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.PaddingTop(8), s.Gap(8),
		)).Children(func() {
			composer(a, "发消息，@ 或 /")
		})
	})
}

// p08BackdropMessages draws the two design messages: the user's bubble and
// Mio's reply with the inline code 1px.
func p08BackdropMessages(p Colors) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.End))).Children(func() {
		ui.Text(p08BackdropUser).Style(s.Of(
			s.MaxWidth(530), s.Background(p.Elevated), s.Padding(10, 14), s.Radius(12),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.LineHeight(1.55), s.TextColor(p.Ink),
		))
	})
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			avatar(true, 24)
			ui.Text("Mio").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Medium), s.TextColor(p.Ink),
			))
			ui.Text("19:04").Style(s.Of(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
				s.FontFeatures("tnum"),
			))
		})
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.PaddingLeft(32),
		)).Children(func() {
			p08Prose(p, p08BackdropBot)
		})
	})
}

// p08Prose draws the dark .prose line (13px, line-height 1.65, #E4E4E7) with
// the 1px inline code chip (mono 12px, 6% veil fill, 4px corners, 1×5 padding).
func p08Prose(p Colors, text string) {
	codeStyle := s.Of(
		s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
		s.Background(p.Veil(0.06)), s.Padding(1, 5), s.Radius(4),
	)
	ui.RichText(func() {
		before, after, found := strings.Cut(text, "1px")
		if !found {
			ui.Text(text)
			return
		}
		if before != "" {
			ui.Text(before)
		}
		ui.Text("1px").Style(codeStyle)
		if after != "" {
			ui.Text(after)
		}
	}).Style(s.Of(
		s.Width(s.Fill), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
		s.LineHeight(1.65), s.TextColor(proseInkFor(p)),
	))
}

// p08DrawPanel draws the right card body of page 08: only the task #12 title
// and status row of the design's simplified backdrop (no criteria, timeline or
// note field of page 01). The 52px tools tab row above is drawn by #62/#61.
func p08DrawPanel(a *App) {
	if a == nil {
		return
	}
	p := palette(false)
	ui.Dynamic(func() {
		_ = a.DemoVersion().Get()
		d := a.Demo()
		taskID := "#12"
		title, status, tm := "侧栏与看板去杂乱", TaskDoing, "18:40"
		if d != nil {
			if sess := d.Session(SessionMioMain); sess != nil && sess.TaskID != "" {
				taskID = sess.TaskID
			}
			if t := d.Task(taskID); t != nil {
				if t.Title != "" {
					title = t.Title
				}
				if t.Status != "" {
					status = t.Status
				}
				if t.Time != "" {
					tm = t.Time
				}
			}
		}
		ui.ScrollView().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Padding(14, 16),
		)).Label("任务看板").Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					ui.Text(taskID).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Medium),
						s.TextColor(p.Subtle), s.FontFeatures("tnum"), s.LineHeight(1.4),
					))
					ui.Text(title).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(15)), s.FontWeight(s.Semibold),
						s.LetterSpacing(-0.15), s.TextColor(p.Ink), s.LineHeight(1.4), s.SingleLine(true),
					))
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
					kitDot(false, p08StatusTone(status))
					ui.Text(status).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Muted),
					))
					ui.Text(tm).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
						s.FontFeatures("tnum"),
					))
				})
			})
		})
	})
}

// p08StatusTone maps a task status to the kit's semantic tone.
func p08StatusTone(status string) kitTone {
	switch status {
	case TaskDoing:
		return kitToneLive
	case TaskReviewing:
		return kitToneWarn
	case TaskDone:
		return kitToneOK
	}
	return kitToneNeutral
}

// ---------------------------------------------------------------------------
// Entries, search and execution

// p08Entries builds the searchable catalog: the nine design defaults (reading
// live labels from the shared demo) followed by all 18 pages.
func p08Entries(a *App) []p08Entry {
	d := a.Demo()
	mioName := "Mio"
	botName := "RoamBlocks 工程 Bot"
	coordMeta := "运行中"
	if d != nil {
		if c := d.Contact(ContactMioID); c != nil && c.Name != "" {
			mioName = c.Name
		}
		if c := d.Contact(ContactBotID); c != nil && c.Name != "" {
			botName = c.Name
		}
		if sess := d.Session(SessionCoord); sess != nil && !sess.Running {
			coordMeta = "已停止"
		}
	}
	id12, title12, status12 := "#12", "侧栏与看板去杂乱", TaskDoing
	id14, title14, status14 := "#14", "导航焦点与热更新", TaskReviewing
	if d != nil {
		if t := d.Task("#12"); t != nil {
			if t.Title != "" {
				title12 = t.Title
			}
			if t.Status != "" {
				status12 = t.Status
			}
		}
		if t := d.Task("#14"); t != nil {
			if t.Title != "" {
				title14 = t.Title
			}
			if t.Status != "" {
				status14 = t.Status
			}
		}
	}
	entries := []p08Entry{
		{
			id: "quick:mio", group: "快速跳转", label: mioName, meta: "常驻",
			avatar: "mio", page: 1,
			keywords: []string{"mio", "对话", "主聊天", "聊天", "chat", "mio-main"},
		},
		{
			id: "quick:bot", group: "快速跳转", label: botName, meta: "项目 Bot",
			avatar: "eng", page: 5,
			keywords: []string{"roamblocks", "工程 bot", "工程bot", "项目 bot", "bot"},
		},
		{
			id: "quick:coord", group: "快速跳转", label: "统筹 · 侧栏重构", meta: coordMeta,
			icon: "git-branch", page: 2,
			keywords: []string{"统筹", "侧栏重构", "coord", "会话"},
		},
		{
			id: "op:new-bot", group: "常用操作", label: "新建项目 Bot", meta: "⌘N",
			icon: "plus", page: 12,
			keywords: []string{"新建", "创建", "项目 bot", "bot", "new"},
		},
		{
			id: "op:terminal", group: "常用操作", label: "打开独立安全终端", meta: "⌘\\",
			icon: "terminal", page: 9,
			keywords: []string{"安全终端", "终端", "pty", "terminal"},
		},
		{
			id: "op:browser", group: "常用操作", label: "打开内置浏览器", meta: "⌘B",
			icon: "globe", page: 5,
			keywords: []string{"浏览器", "内置浏览器", "browser", "预览"},
		},
		{
			id: "op:settings", group: "常用操作", label: "进入设置", meta: "⌘,",
			icon: "settings", page: 7,
			keywords: []string{"设置", "settings", "偏好", "模型"},
		},
		{
			id: "task:12", group: "最近任务", label: id12 + " " + title12, meta: status12,
			icon: "kanban", page: 11,
			keywords: []string{"任务", "看板", "侧栏", "去杂乱", "#12", "12"},
		},
		{
			id: "task:14", group: "最近任务", label: id14 + " " + title14, meta: status14,
			icon: "shield", page: 11,
			keywords: []string{"任务", "审查", "热更新", "导航焦点", "#14", "14"},
		},
	}
	for _, spec := range p08PageSpecs {
		entries = append(entries, p08Entry{
			id:       fmt.Sprintf("page:%02d", spec.page),
			group:    "全部页面",
			label:    fmt.Sprintf("%02d · %s", spec.page, p08PageTitle(a, spec.page)),
			meta:     "页面",
			icon:     spec.icon,
			page:     spec.page,
			keywords: spec.aliases,
			tokens:   p08PageTokens(spec.page),
		})
	}
	return entries
}

// p08PageTitle returns the registered or fallback title of a page.
func p08PageTitle(a *App, page int) string {
	if a != nil {
		if title := a.pageTitle(page); title != "" {
			return title
		}
	}
	if page >= 1 && page <= PageCount {
		if title := desktopPageTitles[page]; title != "" {
			return title
		}
	}
	return fmt.Sprintf("页面 %d", page)
}

// p08PageTokens lists the page-number spellings a search can use.
func p08PageTokens(page int) []string {
	return []string{
		strconv.Itoa(page),
		fmt.Sprintf("%02d", page),
		fmt.Sprintf("p%d", page),
		fmt.Sprintf("p%02d", page),
		fmt.Sprintf("page %d", page),
		fmt.Sprintf("page%d", page),
		fmt.Sprintf("第%d页", page),
		fmt.Sprintf("第%02d页", page),
	}
}

// p08NormalizeQuery lowercases and trims a search query.
func p08NormalizeQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}

// p08ParsePageNumber reads a query that names a page by number: 14, 08, p8,
// p08, page 8, page8, 第8页 or 第 8 页. A leading # is a task id (#12), not a
// page number.
func p08ParsePageNumber(q string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(q))
	if s == "" {
		return 0, false
	}
	switch {
	case strings.HasPrefix(s, "page"):
		s = strings.TrimSpace(s[len("page"):])
	case strings.HasPrefix(s, "p"):
		s = strings.TrimSpace(s[len("p"):])
	case strings.HasPrefix(s, "第"):
		s = strings.TrimSpace(s[len("第"):])
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "页"))
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > PageCount {
		return 0, false
	}
	return n, true
}

// p08QueryDigits returns the digits of a page-number query, or "".
func p08QueryDigits(q string) string {
	lower := strings.ToLower(strings.TrimSpace(q))
	switch {
	case strings.HasPrefix(lower, "page"):
		lower = strings.TrimSpace(lower[len("page"):])
	case strings.HasPrefix(lower, "p"):
		lower = strings.TrimSpace(lower[len("p"):])
	case strings.HasPrefix(lower, "第"):
		lower = strings.TrimSpace(lower[len("第"):])
	}
	lower = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(lower), "页"))
	for _, r := range lower {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return lower
}

// p08IsPageEntry reports whether e is one of the 18 page entries (rather than
// a default command that happens to land on a page).
func p08IsPageEntry(e p08Entry) bool {
	return strings.HasPrefix(e.id, "page:")
}

// p08MatchScore scores one entry against a normalized, non-empty query. A
// higher score is a better match; 0 means no match.
func p08MatchScore(e p08Entry, q string, num int, hasNum bool, digits string) int {
	best := 0
	raise := func(v int) {
		if v > best {
			best = v
		}
	}
	if p08IsPageEntry(e) && hasNum {
		two := fmt.Sprintf("%02d", e.page)
		switch {
		case e.page == num:
			raise(1000)
		case digits != "" && strings.HasPrefix(two, digits):
			// "1" also lists pages 10–18 after page 1.
			raise(450)
		}
	}
	match := func(text string, score int) {
		if text == "" {
			return
		}
		lower := strings.ToLower(text)
		switch {
		case lower == q:
			raise(score + 80)
		case strings.Contains(lower, q):
			raise(score)
		}
	}
	match(e.label, 400)
	match(e.meta, 180)
	match(e.group, 120)
	for _, kw := range e.keywords {
		match(kw, 320)
	}
	for _, tk := range e.tokens {
		match(tk, 260)
	}
	return best
}

// p08Filter returns the entries shown for query. An empty query keeps the nine
// design results in design order; any other query searches the defaults and
// all 18 pages, sorted by match score (ties keep catalog order).
func p08Filter(entries []p08Entry, query string) []p08Entry {
	q := p08NormalizeQuery(query)
	defaults := entries
	if len(defaults) > len(p08PageSpecs) && len(entries) >= 9 {
		defaults = entries[:9]
	}
	if q == "" {
		return defaults
	}
	num, hasNum := p08ParsePageNumber(q)
	digits := p08QueryDigits(q)
	type scored struct {
		entry p08Entry
		score int
		order int
	}
	var hits []scored
	for i, e := range entries {
		if sc := p08MatchScore(e, q, num, hasNum, digits); sc > 0 {
			hits = append(hits, scored{entry: e, score: sc, order: i})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].order < hits[j].order
	})
	out := make([]p08Entry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

// p08Results lists the entries for a query against the app's catalog.
func p08Results(a *App, query string) []p08Entry {
	return p08Filter(p08Entries(a), query)
}

// p08ClampSel keeps the selected index inside 0..n-1, defaulting to the first
// row when the query shrank the list.
func p08ClampSel(sel, n int) int {
	if n <= 0 {
		return -1
	}
	if sel < 0 || sel >= n {
		return 0
	}
	return sel
}

// p08MoveSelection moves the active row up or down, wrapping at both ends,
// and scrolls it into view.
func p08MoveSelection(a *App, st *p08State, delta int) {
	if st == nil || st.query == nil || st.sel == nil {
		return
	}
	res := p08Results(a, st.query.Peek())
	n := len(res)
	if n == 0 {
		return
	}
	cur := p08ClampSel(st.sel.Peek(), n)
	next := (cur + delta) % n
	if next < 0 {
		next += n
	}
	st.sel.Set(next)
	if el, ok := st.items[res[next].id]; ok && el.Valid() {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
}

// p08Activate runs the selected row of the current query.
func p08Activate(a *App, st *p08State) {
	if st == nil || st.query == nil || st.sel == nil {
		return
	}
	res := p08Results(a, st.query.Peek())
	idx := p08ClampSel(st.sel.Peek(), len(res))
	if idx < 0 {
		return
	}
	p08Execute(a, res[idx])
}

// p08Execute runs one palette entry. Demo session/panel/navigation state is
// kept in step with the page shown; the route itself always goes through
// App.GoTo.
func p08Execute(a *App, e p08Entry) {
	if a == nil {
		return
	}
	d := a.Demo()
	switch e.id {
	case "quick:mio":
		if d != nil {
			d.OpenSession(SessionMioMain)
			d.SelectPane(PaneBoard)
		}
		p08Navigate(a, 1)
	case "quick:bot":
		if d != nil {
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneBrowser)
		}
		p08Navigate(a, 5)
	case "quick:coord":
		if d != nil {
			d.OpenSession(SessionCoord)
			d.SelectPane(PaneHistory)
		}
		p08Navigate(a, 2)
	case "op:new-bot":
		p08Navigate(a, 12)
	case "op:terminal":
		if d != nil {
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneTerminal)
		}
		p08Navigate(a, 9)
	case "op:browser":
		if d != nil {
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneBrowser)
		}
		p08Navigate(a, 5)
	case "op:settings":
		if d != nil {
			d.SelectNav(NavSettings)
		}
		p08Navigate(a, 7)
	case "task:12":
		if d != nil {
			d.OpenTask("#12")
		}
		p08Navigate(a, 11)
	case "task:14":
		if d != nil {
			d.OpenTask("#14")
		}
		p08Navigate(a, 11)
	default:
		if e.page > 0 {
			p08GoPage(a, e.page)
		}
	}
}

// p08GoPage opens any of the 18 pages from the palette, syncing the shared demo
// session, pane or nav the page shows.
func p08GoPage(a *App, page int) {
	if page < 1 || page > PageCount {
		return
	}
	if page == p08Page {
		// Choosing the overlay page itself keeps the palette open and clears
		// the query, as a fresh open.
		if st := p08StateFor(a); st != nil {
			if st.query != nil {
				st.query.Set("")
			}
			if st.sel != nil {
				st.sel.Set(0)
			}
			p08FocusSearch(st)
		}
		return
	}
	d := a.Demo()
	if d != nil {
		switch page {
		case 1:
			d.OpenSession(SessionMioMain)
			d.SelectPane(PaneBoard)
		case 2:
			d.OpenSession(SessionCoord)
			d.SelectPane(PaneHistory)
		case 3:
			d.OpenSession(SessionReview)
		case 4:
			d.BackToBoard()
		case 5:
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneBrowser)
		case 6:
			d.SelectNav(NavSchedule)
		case 7, 15, 16:
			d.SelectNav(NavSettings)
		case 9:
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneTerminal)
		case 10:
			d.OpenSession(SessionDev)
			d.SelectPane(PaneFiles)
		case 11:
			if d.TaskID == "" {
				d.OpenTask("#12")
			}
		case 13:
			d.SelectNav(NavMemory)
		case 14:
			d.SelectNav(NavUpdate)
		case 17:
			d.OpenSession(SessionBotMain)
			d.SelectPane(PaneHistory)
		}
	}
	p08Navigate(a, page)
}

// p08Navigate leaves the overlay page and lands on page without keeping page 08
// in the back history: closeOverlays returns to the page that opened the
// palette (or page 1 when the app started on 08) and GoTo pushes that page, so
// Back from the target returns to where the user came from.
func p08Navigate(a *App, page int) {
	if a == nil || page == p08Page {
		return
	}
	if a.Page() == p08Page {
		a.closeOverlays()
	}
	if a.Page() != page {
		a.GoTo(page)
	}
}

// p08Close cancels the palette and returns to the previous page (route.go's
// closeOverlays: Back, or page 1 with no history).
func p08Close(a *App) {
	if a == nil {
		return
	}
	a.closeOverlays()
}

// p08FocusSearch gives the keyboard focus back to the mounted command search.
func p08FocusSearch(st *p08State) {
	if st != nil && st.search.Valid() {
		st.search.Focus()
	}
}

// ---------------------------------------------------------------------------
// Overlay: scrim, command palette, update toast

// p08Overlay draws the full-window layer registered for page 08: a modal
// window-level overlay with the command palette and the update toast above the
// dimmed conversation.
func p08Overlay(a *App) {
	if a == nil {
		return
	}
	st := p08StateFor(a)
	if !st.drawn {
		// An isolated route table replaced page 08 with its own draw function:
		// leave that page free of this overlay.
		return
	}
	// Each visit starts with an empty query and the first row selected.
	updateFlowBind(a)
	st.query = ui.NewSignal("")
	st.sel = ui.NewSignal(0)
	st.items = map[string]ui.Element{}
	st.search = ui.Element{}
	ui.Overlay(func() {
		p08Layer(a, st)
	})
}

// p08Layer builds the modal layer content. Each animated panel is a direct
// child of the overlay layer (the toast inside Show, whose group the engine
// looks through) so MyGo's Enter transition runs when the layer opens over an
// existing frame, as the design's pop-in and toast-in animations do.
func p08Layer(a *App, st *p08State) {
	p := palette(false)
	c := ui.Current()
	motionOn := func() bool { return !c.Preferences().ReduceMotion }

	// The scrim has no animation in the design and closes the palette when
	// pressed. Modal gives the layer focus confinement and focus restore.
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(p08Scrim),
	)).Modal().
		OverlayShortcut(0, ui.KeyEscape, func() { p08Close(a) }).
		OverlayShortcut(ui.Cmd, ui.KeyK, func() { p08Close(a) }).
		OnClick(func() { p08Close(a) })

	p08Palette(a, st, p, c, motionOn)
	ui.Show(func() bool {
		return p08ToastShown(a, st)
	}, func() {
		p08UpdateToast(a, st, p, motionOn)
	})
}

// p08Palette draws the 560-wide command palette: search row, dynamic result
// list and count footer. It is positioned absolutely like the design's
// centered .cmd-palette and enters with mio-pop-in (160ms).
func p08Palette(a *App, st *p08State, p Colors, c *ui.Context, motionOn func() bool) {
	panel := ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Top(p08PaletteTop),
		s.Left(func() float32 {
			w := c.Size().Get().Width
			return (w - p08PaletteWidth(w)) / 2
		}),
		s.Width(func() float32 { return p08PaletteWidth(c.Size().Get().Width) }),
		s.Direction(s.Vertical), s.Background(page08PopupBG(p)),
		s.Radius(12), s.BorderWidth(1), s.BorderColor(p.Strong), s.Overflow(s.Clip),
		s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.58)}),
		p08PopMotion,
		s.When(motionOn, s.Enter(s.Opacity(0), s.Y(-4), s.Scale(0.98))),
	)).Role(ui.RoleDialog).Label("命令面板").OnClick(func() {})
	panel.Children(func() {
		p08SearchRow(a, st, p)
		ui.Dynamic(func() {
			q := st.query.Get()
			toast := p08ToastShown(a, st)
			results := p08Filter(p08Entries(a), q)
			n := len(results)
			st.items = map[string]ui.Element{}
			p08ResultsBody(a, st, p, results, q, toast)
			p08Footer(n, p)
		})
	})
}

// p08SearchRow is the 48px header: search icon, native input and the Esc key
// chip. The input is made once here so typing never remakes it.
func p08SearchRow(a *App, st *p08State, p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p08SearchH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Line),
	)).Children(func() {
		icon("search", 16, p.Subtle)
		input := ui.TextInput(st.query)
		input.Label(p08SearchLabel)
		input.Placeholder(p08SearchPlaceholder)
		input.Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Height(24), s.Padding(0), s.Radius(0),
			s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Hover(s.BorderColor(s.Transparent)), s.Focused(s.BorderColor(s.Transparent)),
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeHeading)), s.TextColor(p.Ink),
			s.PlaceholderColor(p.Subtle), s.CaretColor(p.Ink), s.SelectionColor(p.Ink.Alpha(0.2)),
		))
		input.OnChange(func() { st.sel.Set(0) })
		input.OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyUp:
				p08MoveSelection(a, st, -1)
				return true
			case ui.KeyDown:
				p08MoveSelection(a, st, 1)
				return true
			case ui.KeyEnter:
				p08Activate(a, st)
				return true
			case ui.KeyEscape:
				p08Close(a)
				return true
			}
			return false
		})
		input.Focus()
		st.search = input.Element
		kitKbd(false, "Esc")
	})
}

// p08ToastShown reports whether the update toast is shown for this App.
// Call it in a binding: it reads the demo version and the shared snooze state.
func p08ToastShown(a *App, st *p08State) bool {
	if a == nil || st == nil {
		return false
	}
	_ = a.DemoVersion().Get()
	d := a.Demo()
	if d == nil {
		return false
	}
	flow := d.UpdateFlowState()
	if flow.Snoozed || flow.Phase == UpdateFlowRejected {
		return false
	}
	if ap := d.Approval(UpdateApprovalID); ap != nil && ap.Status == ApprovalRejected {
		return false
	}
	return d.Update.AvailableVersion != ""
}

// p08ResultsMaxHeight bounds the result list so the palette fits the window.
// While the update toast shows, its 20px bottom inset, 44px height and a 12px
// gap stay clear above it; once dismissed only the 24px window inset remains.
func p08ResultsMaxHeight(windowH float32, toast bool) float32 {
	bottom := float32(p08BottomGap)
	if toast {
		bottom = p08ToastInset + p08ToastH + p08ToastGap
	}
	m := windowH - p08PaletteTop - bottom - p08SearchH - p08FootH
	if m < p08ResultsMinH {
		m = p08ResultsMinH
	}
	return m
}

// p08ResultsBody draws the scrollable result list: the three design groups
// for an empty query, one 搜索结果 group for a query, or an empty state.
func p08ResultsBody(a *App, st *p08State, p Colors, results []p08Entry, query string, toast bool) {
	emptyQuery := p08NormalizeQuery(query) == ""
	body := ui.ScrollView().Style(s.Of(
		s.Width(s.Fill), s.MinWidth(0),
		s.MaxHeight(func() float32 {
			return p08ResultsMaxHeight(ui.Current().Size().Get().Height, toast)
		}),
	)).Label("命令结果").Scrollbars(false)
	body.Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(6), s.Padding(8),
		)).Children(func() {
			n := len(results)
			if n == 0 {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Center),
					s.Gap(4), s.Padding(24, 10),
				)).Children(func() {
					ui.Text(p08EmptyTitle).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
						s.TextColor(p.Muted),
					))
					ui.Text(p08EmptyHint).Style(s.Of(
						s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
					))
				})
				return
			}
			if emptyQuery {
				lastGroup := ""
				for i, e := range results {
					if e.group != lastGroup {
						lastGroup = e.group
						p08GroupLabel(e.group, p)
					}
					el := p08Item(a, st, e, i, n, p)
					st.items[e.id] = el
				}
				return
			}
			p08GroupLabel(p08ResultsGroup, p)
			for i, e := range results {
				el := p08Item(a, st, e, i, n, p)
				st.items[e.id] = el
			}
		})
	})
}

// p08GroupLabel is the 12px medium subtle group heading (.cmd-group-label).
func p08GroupLabel(label string, p Colors) {
	ui.Text(label).Style(s.Of(
		s.Padding(6, 10, 2), s.NoShrink(true), s.LineHeight(1.5),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium), s.TextColor(p.Subtle),
	))
}

// p08Item draws one 36px command row: glyph, label, trailing meta. Selection
// follows the signal so moving with the keyboard updates the active wash.
func p08Item(a *App, st *p08State, e p08Entry, idx, n int, p Colors) ui.Element {
	el := ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p08ItemH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Padding(0, 10), s.Radius(kitRadiusField),
		s.Background(s.Transparent), s.TextColor(p.Muted),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)), s.FontWeight(s.Regular), s.LineHeight(1.5),
		s.Cursor(s.CursorPointer), p08Wash,
		s.Hover(s.Background(p.Hover()), s.TextColor(p.Ink)),
		s.Checked(s.Background(p.Active()), s.TextColor(p.Ink)),
	)).Label(e.label).Role(ui.RoleButton).Focusable().
		Checked(func() bool { return p08ClampSel(st.sel.Get(), n) == idx }).
		OnClick(func() { p08Execute(a, e) }).
		OnHover(func(on bool) {
			if on {
				st.sel.Set(idx)
			}
		}).
		OnFocus(func(on bool) {
			if on && p08ClampSel(st.sel.Peek(), n) != idx {
				st.sel.Set(idx)
			}
		}).
		OnKey(func(k ui.KeyEvent) bool {
			switch k.Key {
			case ui.KeyUp:
				p08MoveSelection(a, st, -1)
				p08FocusSearch(st)
				return true
			case ui.KeyDown:
				p08MoveSelection(a, st, 1)
				p08FocusSearch(st)
				return true
			case ui.KeyEscape:
				p08Close(a)
				return true
			}
			return false
		})
	el.Children(func() {
		p08ItemGlyph(st, e, idx, n, p)
		ui.Text(e.label).Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"),
		))
		ui.Text(e.meta).Style(s.Of(
			s.NoShrink(true), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		))
	})
	return el
}

// p08ItemGlyph draws the leading Mio/engineering Bot avatar or the entry's
// Kubai Line icon tinted with the row's active ink.
func p08ItemGlyph(st *p08State, e p08Entry, idx, n int, p Colors) {
	switch {
	case e.avatar == "mio":
		avatar(true, 18)
	case e.avatar == "eng":
		avatar(false, 18)
	case e.icon != "":
		ui.Box().Style(s.Of(s.Width(15), s.Height(15), s.NoShrink(true))).Children(func() {
			ui.Dynamic(func() {
				col := p.Muted
				if p08ClampSel(st.sel.Get(), n) == idx {
					col = p.Ink
				}
				icon(e.icon, 15, col)
			})
		})
	}
}

// p08Footer is the 34px footer: keyboard hints on the left and the result count
// on the right.
func p08Footer(n int, p Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Height(p08FootH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Padding(0, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
	)).Children(func() {
		ui.Text(p08FootHint).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
		))
		ui.Text(fmt.Sprintf("%d 项结果", n)).Style(s.Of(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle),
			s.FontFeatures("tnum"),
		))
	})
}

// p08UpdateToast draws the bottom-right update reminder above the scrim:
// download icon, the pending/running/failed update state and its actions.
func p08UpdateToast(a *App, st *p08State, p Colors, motionOn func() bool) {
	ui.Row().Style(s.Of(
		s.Position(s.Absolute), s.Right(p08ToastInset), s.Bottom(p08ToastInset), s.ZIndex(30),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
		s.Height(p08ToastH), s.Padding(0, 12, 0, 14), s.Radius(10),
		s.Background(page08ToastBGFor(p)), s.BorderWidth(1), s.BorderColor(p.Strong),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.45)}),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Ink),
		p08ToastMotion,
		s.When(motionOn, s.Enter(s.Opacity(0), s.Y(8))),
	)).Role(ui.RoleStatus).OnClick(func() {}).Children(func() {
		icon("download", 14, p.Ink)
		ui.Dynamic(func() {
			_ = a.DemoVersion().Get()
			d := a.Demo()
			if d == nil {
				return
			}
			flow := d.UpdateFlowState()
			title := d.Update.AvailableVersion + " 可用"
			note := p08UpdateNote
			switch flow.Phase {
			case UpdateFlowRunning:
				title = "正在模拟执行 " + d.Update.AvailableVersion
				note = "本地模拟"
			case UpdateFlowFailed, UpdateFlowStale:
				title = d.Update.AvailableVersion + " 更新失败"
				note = "版本保持 " + d.Update.CurrentVersion
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Bold),
					s.TextColor(p.Ink), s.NoWrap(true),
				))
				ui.Text(" · " + note).Style(s.Of(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p.Subtle), s.NoWrap(true),
				))
			})
			switch flow.Phase {
			case UpdateFlowFailed, UpdateFlowStale:
				kitButton(false, kitBtnSecondary, "重试", func() {
					updateFlowRetry(a)
					p08FocusSearch(st)
				}).Style(s.Height(24), s.Padding(0, 8))
				kitButton(false, kitBtnPrimary, "查看更新", func() {
					d.SelectNav(NavUpdate)
					p08Navigate(a, 14)
				}).Style(s.Height(24), s.Padding(0, 8))
			case UpdateFlowRunning:
				kitButton(false, kitBtnPrimary, "查看更新", func() {
					d.SelectNav(NavUpdate)
					p08Navigate(a, 14)
				}).Style(s.Height(24), s.Padding(0, 8))
			default:
				kitButton(false, kitBtnSecondary, "稍后", func() {
					d.SetUpdateSnoozed(true)
					p08FocusSearch(st)
				}).Style(s.Height(24), s.Padding(0, 8))
				kitButton(false, kitBtnPrimary, "查看更新", func() {
					d.SelectNav(NavUpdate)
					p08Navigate(a, 14)
				}).Style(s.Height(24), s.Padding(0, 8))
			}
		})
	})
}

func page08PopupBG(p Colors) s.Color {
	if p.IsLight() {
		return p.Elevated
	}
	return p08PaletteBG
}

func page08ToastBGFor(p Colors) s.Color {
	if p.IsLight() {
		return p.Elevated
	}
	return p08ToastBG
}

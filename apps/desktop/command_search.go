package main

// 全局命令面板的对象目录、搜索与定位执行（#146）。
//
// Ctrl+K 在当前页面之上打开命令面板，不改变当前页面、返回历史、会话、工具、
// 草稿或窄窗抽屉。目录由三部分组成：
//   - 空查询保留的 9 条定稿默认项（快速跳转 3、常用操作 4、最近任务 2）；
//   - 当前共享 Demo、记忆存储、定时计划与各项目文件里的全部对象；
//   - 全局命令注册表中的静态命令与当前可用模型命令。
//
// 所有条目都有稳定 ID（bot:、session:、task:、file:、memory:、plan:、
// setting:、page:、cmd:、model:），执行时按 ID 重新读取当前对象，页面切换
// 沿用 App.GoTo / App.OpenSession / #141 的文件定位入口。数据全部来自本地
// 模拟状态，不访问真实模型、终端、文件、后端或会话。

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	// p08DefaultCount is the number of design default rows shown for an empty
	// query (快速跳转 3 + 常用操作 4 + 最近任务 2).
	p08DefaultCount = 9
)

// p08WatchSources subscribes the palette's dynamic list to every local source
// whose changes add, remove or rename a searchable object.
func p08WatchSources(a *App) {
	if a == nil {
		return
	}
	_ = a.DemoVersion().Get()
	_ = memoryStoreFor(a).Version().Get()
	_ = scheduleStoreFor(a).Version().Get()
	_ = projectToolsStoreFor(a).version.Get()
	_ = workspacePaneStateFor(a).rev.Get()
	_ = shortcutStoreFor(a).Version().Get()
}

// p08WarmSources initializes the local stores before the palette binding first
// reads them, so opening the palette never registers an extension in a binding.
func p08WarmSources(a *App) {
	if a == nil {
		return
	}
	_ = memoryStoreFor(a)
	_ = scheduleStoreFor(a)
	_ = projectToolsStoreFor(a)
	_ = shortcutStoreFor(a)
}

// shortcutCommandActions 映射命令面板常用命令与 #147 快捷键动作，面板后缀
// 总是显示当前实际绑定，不再是定稿里的占位 ⌘ 标记。
var shortcutCommandActions = map[string]string{
	"cmd:new-bot":  shortcutActionNewBot,
	"cmd:browser":  shortcutActionToggleBrowser,
	"cmd:settings": shortcutActionOpenSettings,
}

// shortcutCommandMeta 返回命令行的当前绑定文本；无快捷键动作的命令返回
// 非按键说明，避免显示未生效的按键。
func shortcutCommandMeta(a *App, cmdID, fallback string) string {
	if actionID, ok := shortcutCommandActions[cmdID]; ok {
		return shortcutBindingDisplayNow(a, actionID)
	}
	return fallback
}

// p08Entries builds the searchable catalog: the nine design defaults first,
// then the 18 pages, live objects, settings, model commands and registered
// commands. IDs are unique and stable across redraws.
func p08Entries(a *App) []p08Entry {
	entries := p08DefaultEntries(a)
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.id != "" {
			seen[e.id] = true
		}
	}
	add := func(e p08Entry) {
		if e.id == "" || seen[e.id] {
			return
		}
		seen[e.id] = true
		entries = append(entries, e)
	}

	for _, spec := range p08PageSpecs {
		add(p08PageEntry(a, spec))
	}
	d := a.Demo()
	if d != nil {
		for _, c := range d.Contacts {
			if c == nil {
				continue
			}
			add(p08BotEntry(d, c))
		}
		for _, sess := range d.Sessions {
			if sess == nil {
				continue
			}
			add(p08SessionEntry(d, sess))
		}
		for _, t := range d.Tasks {
			if t == nil {
				continue
			}
			add(p08TaskEntry(d, t))
		}
		projectSeen := map[string]bool{}
		for _, c := range d.Contacts {
			if c == nil || c.Kind != ContactKindBot || projectSeen[c.ID] {
				continue
			}
			projectSeen[c.ID] = true
			for _, f := range p08ProjectFiles(a, c.ID) {
				add(p08FileEntry(d, c.ID, f))
			}
		}
		if !projectSeen[ContactBotID] {
			for _, f := range p08ProjectFiles(a, ContactBotID) {
				add(p08FileEntry(d, ContactBotID, f))
			}
		}
	}
	store := memoryStoreFor(a)
	for _, m := range store.Active() {
		if m != nil {
			add(p08MemoryEntry(m))
		}
	}
	sched := scheduleStoreFor(a)
	if sched != nil {
		for _, p := range sched.Plans {
			if p != nil {
				add(p08PlanEntry(p))
			}
		}
	}
	for _, e := range p08SettingEntries() {
		add(e)
	}
	for _, e := range p08ModelEntries(a) {
		add(e)
	}
	for _, cmd := range commandSnapshot() {
		add(p08CommandToEntry(cmd, "", "", ""))
	}
	return entries
}

// p08DefaultEntries returns the nine design defaults read from the shared
// local demo so labels and statuses follow edits without changing the layout.
func p08DefaultEntries(a *App) []p08Entry {
	d := a.Demo()
	mioName := p08ContactName(d, ContactMioID, "Mio")
	botName := p08ContactName(d, ContactBotID, "RoamBlocks 工程 Bot")
	coordMeta := "运行中"
	if d != nil {
		if sess := d.Session(SessionCoord); sess != nil && !sess.Running {
			coordMeta = "已停止"
		}
	}
	return []p08Entry{
		{
			id: "bot:mio", group: "快速跳转", label: mioName, meta: "常驻",
			avatar:   "mio",
			keywords: []string{"bot:mio", "mio", "对话", "主聊天", "聊天", "chat", "mio-main", "bot", "常驻"},
		},
		{
			id: "bot:roamblocks", group: "快速跳转", label: botName, meta: "项目 Bot",
			avatar:   "eng",
			keywords: []string{"bot:roamblocks", "roamblocks", "工程 bot", "工程bot", "项目 bot", "bot"},
		},
		{
			id: "session:coord", group: "快速跳转", label: "统筹 · 侧栏重构", meta: coordMeta,
			icon:     "git-branch",
			keywords: []string{"session:coord", "统筹", "侧栏重构", "coord", "会话"},
		},
		p08DefaultCommandEntry(a, "cmd:new-bot", "常用操作", "新建项目 Bot", "页面", "plus",
			[]string{"新建", "创建", "项目 bot", "bot", "new", "new-bot"}),
		p08DefaultCommandEntry(a, "cmd:terminal", "常用操作", "打开独立安全终端", "页面", "terminal",
			[]string{"安全终端", "终端", "pty", "terminal"}),
		p08DefaultCommandEntry(a, "cmd:browser", "常用操作", "打开内置浏览器", "页面", "globe",
			[]string{"浏览器", "内置浏览器", "browser", "预览"}),
		p08DefaultCommandEntry(a, "cmd:settings", "常用操作", "进入设置", "页面", "settings",
			[]string{"设置", "settings", "偏好", "模型"}),
		p08DefaultTaskEntry(d, "#12", "kanban", "侧栏与看板去杂乱", TaskDoing,
			[]string{"任务", "看板", "侧栏", "去杂乱", "#12", "12"}),
		p08DefaultTaskEntry(d, "#14", "shield", "导航焦点与热更新", TaskReviewing,
			[]string{"任务", "审查", "热更新", "导航焦点", "#14", "14"}),
	}
}

func p08ContactName(d *Demo, id, fallback string) string {
	if d != nil {
		if c := d.Contact(id); c != nil && strings.TrimSpace(c.Name) != "" {
			return strings.TrimSpace(c.Name)
		}
	}
	return fallback
}

func p08DefaultCommandEntry(a *App, id, group, label, meta, iconName string, keywords []string) p08Entry {
	meta = shortcutCommandMeta(a, id, meta)
	if cmd, ok := commandByID(id); ok {
		if strings.TrimSpace(cmd.Label) != "" && label == "" {
			label = cmd.Label
		}
		if strings.TrimSpace(cmd.Meta) != "" && meta == "" {
			meta = cmd.Meta
		}
		if strings.TrimSpace(cmd.Icon) != "" && iconName == "" {
			iconName = cmd.Icon
		}
		keywords = append(append([]string{}, cmd.Keywords...), keywords...)
	}
	keywords = append([]string{id, strings.TrimPrefix(id, "cmd:")}, keywords...)
	return p08Entry{id: id, group: group, label: label, meta: meta, icon: iconName, keywords: keywords}
}

func p08DefaultTaskEntry(d *Demo, id, iconName, titleFallback, statusFallback string, extra []string) p08Entry {
	var e p08Entry
	if d != nil {
		if t := d.Task(id); t != nil {
			e = p08TaskEntry(d, t)
		}
	}
	if e.id == "" {
		e = p08Entry{
			id:       "task:" + id,
			label:    id + " " + titleFallback,
			meta:     statusFallback,
			icon:     "kanban",
			keywords: []string{"task:" + id, id, "任务", "看板"},
		}
	}
	e.group = "最近任务"
	e.icon = iconName
	e.keywords = append(e.keywords, extra...)
	return e
}

func p08PageEntry(a *App, spec p08PageSpec) p08Entry {
	return p08Entry{
		id:       fmt.Sprintf("page:%02d", spec.page),
		group:    "全部页面",
		label:    fmt.Sprintf("%02d · %s", spec.page, p08PageTitle(a, spec.page)),
		meta:     "页面",
		icon:     spec.icon,
		page:     spec.page,
		keywords: append([]string{fmt.Sprintf("page:%02d", spec.page)}, spec.aliases...),
		tokens:   p08PageTokens(spec.page),
	}
}

func p08BotEntry(d *Demo, c *Contact) p08Entry {
	if c == nil || c.ID == "" {
		return p08Entry{}
	}
	label := strings.TrimSpace(c.Name)
	if label == "" {
		label = c.ID
	}
	avatar := "eng"
	meta := "项目 Bot"
	keywords := []string{"bot:" + c.ID, c.ID, "bot", "项目", c.Kind, label}
	if c.Kind == ContactKindMio {
		avatar = "mio"
		meta = "常驻"
		keywords = append(keywords, "mio", "对话", "主聊天", "chat", "mio-main")
	} else if c.Profile != nil {
		if c.Profile.Dir != "" {
			keywords = append(keywords, c.Profile.Dir)
		}
		keywords = append(keywords, c.Profile.Dirs...)
		if c.Profile.Archived {
			meta = "已归档"
			keywords = append(keywords, "归档", "archived", "移除")
		}
	}
	return p08Entry{
		id: "bot:" + c.ID, group: "Bot", label: label, meta: meta,
		avatar: avatar, keywords: keywords,
	}
}

func p08SessionEntry(d *Demo, sess *Session) p08Entry {
	if sess == nil || sess.ID == "" {
		return p08Entry{}
	}
	role := d.SessionRole(sess.ID)
	roleLabel := SessionRoleDisplay(role)
	label := p08SessionLabel(d, sess, role, roleLabel)
	meta := roleLabel
	if meta == "" {
		meta = "会话"
	}
	archived := sess.Archived || sessionProjectArchived(d, sess)
	if archived {
		meta = "已归档"
	} else if sess.Running {
		meta = "运行中"
	}
	keywords := []string{
		"session:" + sess.ID, sess.ID, "会话", "session",
		sess.Title, sess.RoleLabel, sess.Kind, sess.ContactID,
		sess.TaskID, sess.TaskLink, role, roleLabel,
	}
	if c := d.Contact(sess.ContactID); c != nil {
		keywords = append(keywords, c.Name)
	}
	return p08Entry{
		id: "session:" + sess.ID, group: "会话", label: label, meta: meta,
		icon: dynamicRoleIcon(role), keywords: keywords,
	}
}

func p08SessionLabel(d *Demo, sess *Session, role, roleLabel string) string {
	title := strings.TrimSpace(sess.Title)
	name := p08ContactName(d, sess.ContactID, "")
	if sess.Kind == SessionKindMio {
		if title == "" || title == "Mio" || (name != "" && title == name) {
			return "Mio · 主对话"
		}
		return title
	}
	if sess.ID == SessionBotMain || role == RoleMain || (sess.Kind == SessionKindBot && (title == "" || title == name)) {
		if name != "" {
			return name + " · 主聊"
		}
		return "项目主聊"
	}
	if name != "" && title != "" && !strings.Contains(title, name) {
		switch sess.ID {
		case SessionCoord, SessionDev, SessionReview:
			return title
		default:
			return name + " · " + title
		}
	}
	if title != "" {
		return title
	}
	if roleLabel != "" && roleLabel != "会话" {
		return roleLabel
	}
	return sess.ID
}

func p08TaskEntry(d *Demo, t *Task) p08Entry {
	if t == nil || t.ID == "" {
		return p08Entry{}
	}
	label := strings.TrimSpace(t.ID + " " + t.Title)
	keywords := []string{
		"task:" + t.ID, t.ID, strings.TrimPrefix(t.ID, "#"),
		"任务", "task", "board", t.Title, t.Status,
		t.Owner, t.OwnerID, t.Requester, t.RequesterID,
		t.SessionLabel, t.SessionID, t.Worktree,
	}
	return p08Entry{
		id: "task:" + t.ID, group: "任务", label: label, meta: t.Status,
		icon: "kanban", keywords: keywords,
		detail: []string{t.Standard, t.Background},
	}
}

func p08ProjectFiles(a *App, projectID string) []p10File {
	changed := p10ChangedFilesFor(a, projectID)
	byPath := make(map[string]p10File, len(changed))
	for _, f := range changed {
		byPath[f.Path] = f
	}
	order := p10WorkspaceOrderForProject(a, projectID)
	out := make([]p10File, 0, len(order)+len(changed))
	seen := make(map[string]bool, len(order))
	for _, path := range order {
		seen[path] = true
		if f, ok := byPath[path]; ok {
			out = append(out, f)
			continue
		}
		sample := p10SampleFor(path)
		out = append(out, p10File{Path: path, Diff: sample.Diff, More: sample.More})
	}
	for _, f := range changed {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	for _, path := range p08ProjectExtraPaths(a, projectID) {
		if strings.TrimSpace(path) == "" || seen[path] {
			continue
		}
		seen[path] = true
		sample := p10SampleFor(path)
		out = append(out, p10File{Path: path, Diff: sample.Diff, More: sample.More})
	}
	return out
}

// p08ProjectExtraPaths reads files located into a project without creating the
// project tool state during a binding.
func p08ProjectExtraPaths(a *App, projectID string) []string {
	if a == nil || projectID == "" {
		return nil
	}
	store := projectToolsStoreFor(a)
	if store == nil {
		return nil
	}
	if p := store.projects[projectID]; p != nil && p.files != nil {
		return append([]string(nil), p.files.extra...)
	}
	if snap, ok := store.pending[projectID]; ok && snap.Files != nil {
		return append([]string(nil), snap.Files.ExtraPaths...)
	}
	return nil
}

func p08FileEntry(d *Demo, projectID string, f p10File) p08Entry {
	if f.Path == "" {
		return p08Entry{}
	}
	projectName := projectID
	if d != nil {
		if c := d.Contact(projectID); c != nil && strings.TrimSpace(c.Name) != "" {
			projectName = strings.TrimSpace(c.Name)
		}
	}
	meta := projectName
	if f.Changed {
		meta = fmt.Sprintf("%s · +%d -%d", projectName, f.Add, f.Del)
	}
	base := f.Path
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	keywords := []string{
		"file:" + projectID + ":" + f.Path, f.Path, base, projectID, projectName,
		"文件", "file", "diff", "工作区",
	}
	keywords = append(keywords, strings.Split(f.Path, "/")...)
	return p08Entry{
		id: "file:" + projectID + ":" + f.Path, group: "文件", label: f.Path, meta: meta,
		icon: p10FileIcon(f.Path), keywords: keywords,
	}
}

func p08MemoryEntry(m *Memory) p08Entry {
	if m == nil || m.ID == "" {
		return p08Entry{}
	}
	meta := m.LongCategory()
	if meta == "" {
		meta = "记忆"
	}
	keywords := []string{
		"memory:" + m.ID, m.ID, "记忆", "memory",
		m.Title, m.Summary, m.ShortCategory(), m.LongCategory(),
		m.ScopeLabel(), m.Scope, m.ProjectID, m.Source, m.Recency,
	}
	detail := []string{m.Detail}
	for _, v := range m.Versions {
		detail = append(detail, v.Title, v.Note, v.Detail)
	}
	return p08Entry{
		id: "memory:" + m.ID, group: "记忆", label: m.Title, meta: meta,
		icon: "brain", keywords: keywords, detail: detail,
	}
}

func p08PlanEntry(p *SchedulePlan) p08Entry {
	if p == nil || p.ID == "" {
		return p08Entry{}
	}
	meta := "已启用"
	switch {
	case p.Cancelled:
		meta = "已取消"
	case p.Completed:
		meta = "已完成"
	case p.Paused:
		meta = "已暂停"
	}
	detail := []string{p.LastResult, p.LastStatus}
	if !p.NextAt.IsZero() {
		detail = append(detail, p.NextAt.Format("2006-01-02 15:04"))
	}
	return p08Entry{
		id: "plan:" + p.ID, group: "计划", label: p.Title, meta: meta,
		icon: "clock",
		keywords: []string{
			"plan:" + p.ID, p.ID, "计划", "定时", "schedule", "cron",
			p.Title, p.Cron, p.SessionID, p.Owner, p.Kind,
		},
		detail: detail,
	}
}

func p08SettingEntries() []p08Entry {
	return []p08Entry{
		{
			id: "setting:roles", group: "设置", label: "角色与推理", meta: "设置",
			icon: "settings", page: 7,
			keywords: []string{"setting:roles", "设置", "角色", "推理", "模型", "作用域", "权限", "settings", "role"},
		},
		{
			id: "setting:providers", group: "设置", label: "模型供应商与用量", meta: "设置",
			icon: "sliders", page: 15,
			keywords: []string{"setting:providers", "设置", "供应商", "模型", "预算", "用量", "余额", "provider", "budget"},
		},
		{
			id: "setting:nodes", group: "设置", label: "服务器、节点与渠道", meta: "设置",
			icon: "cpu", page: 16,
			keywords: []string{"setting:nodes", "设置", "节点", "服务器", "渠道", "外部渠道", "github", "通知", "node", "channel"},
		},
		{
			id: "setting:prefs", group: "设置", label: "工作台偏好与主题", meta: "设置",
			icon: "sliders", page: prefsPage,
			keywords: []string{"setting:prefs", "设置", "偏好", "外观", "主题", "快捷键", "显示", "缩放", "字号", "减弱动效", "appearance", "theme", "prefs"},
		},
		{
			id: "setting:owner", group: "设置", label: "站长与演示数据", meta: "设置",
			icon: "settings", page: ownerPage,
			keywords: []string{"setting:owner", "设置", "站长", "演示数据", "重置", "存储", "关于", "owner", "reset"},
		},
	}
}

func p08ModelEntries(a *App) []p08Entry {
	if a == nil || a.Demo() == nil {
		return nil
	}
	d := a.Demo()
	sessionID := a.CurrentSessionID()
	if sessionID == "" {
		sessionID = d.SessionID
	}
	if sessionID == "" || d.Session(sessionID) == nil {
		return nil
	}
	cur, _ := d.ResolveSessionModel(sessionID)
	current := strings.TrimSpace(cur.Model)
	out := make([]p08Entry, 0, len(d.EnabledModels())+1)
	for _, model := range d.EnabledModels() {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		meta := "当前会话"
		if strings.EqualFold(model, current) {
			meta = "当前"
		}
		out = append(out, p08Entry{
			id: "model:" + model, group: "命令 · 模型", label: "模型：" + model, meta: meta,
			icon: "cpu",
			keywords: []string{
				"model:" + model, "模型", "切换模型", "model", model, sessionID,
			},
		})
	}
	if d.SessionModelOverridden(sessionID) {
		out = append(out, p08Entry{
			id: "model:inherit", group: "命令 · 模型", label: "模型：恢复继承默认", meta: "清除会话指定",
			icon: "rotate-ccw",
			keywords: []string{
				"model:inherit", "模型", "继承", "恢复", "默认", "model", "inherit",
			},
		})
	}
	return out
}

func p08CommandToEntry(cmd paletteCommand, group, label, meta string) p08Entry {
	if group == "" {
		group = cmd.Group
	}
	if label == "" {
		label = cmd.Label
	}
	if meta == "" {
		meta = cmd.Meta
	}
	keywords := append([]string{cmd.ID, strings.TrimPrefix(cmd.ID, "cmd:")}, cmd.Keywords...)
	return p08Entry{
		id: cmd.ID, group: group, label: label, meta: meta, icon: cmd.Icon,
		keywords: keywords,
	}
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
	for _, body := range e.detail {
		match(body, 220)
	}
	return best
}

// p08Filter returns the entries shown for query. An empty query keeps the nine
// design results in design order; any other query searches the whole catalog,
// sorted by match score (ties keep catalog order).
func p08Filter(entries []p08Entry, query string) []p08Entry {
	q := p08NormalizeQuery(query)
	if q == "" {
		n := len(entries)
		if n > p08DefaultCount {
			n = p08DefaultCount
		}
		return entries[:n]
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

// p08PrepareAction closes the palette (or the page-08 sample overlay) before
// an entry changes the workbench, so commands never leave page 08 in history.
// Cancelling uses p08Close instead, which keeps the narrow drawer and focus.
func p08PrepareAction(a *App) {
	if a == nil {
		return
	}
	if a.Page() == p08Page {
		a.closeOverlays()
		return
	}
	a.palette.Set(false)
}

// p08CloseDrawerAfterAction closes an obscuring narrow drawer after an entry
// succeeds. It leaves a tool sheet opened by the action itself (for example a
// #141 file locate) untouched so the located tool stays visible.
func p08CloseDrawerAfterAction(a *App) {
	if a == nil {
		return
	}
	st := shellStateFor(a)
	if st != nil && st.drawerOpen != nil && st.drawerOpen.Peek() {
		st.drawerOpen.Set(false)
	}
}

// p08Execute runs one palette entry by its stable ID, re-reading the current
// object at execution time so renamed or moved objects still resolve. Only a
// successful entry closes the obscuring narrow drawer; cancelling never does.
func p08Execute(a *App, e p08Entry) {
	if a == nil || e.id == "" {
		return
	}
	if e.id == fmt.Sprintf("page:%02d", p08Page) && a.Page() == p08Page {
		// Choosing page 08 from the page-08 sample itself clears the query and
		// keeps the palette open, as the design regression expects.
		p08GoPage(a, p08Page)
		return
	}
	p08PrepareAction(a)
	done := false
	switch {
	case strings.HasPrefix(e.id, "cmd:"):
		if cmd, ok := commandByID(e.id); ok {
			cmd.Run(a)
			done = true
		}
	case e.id == "model:inherit":
		done = p08ApplyModelCommand(a, "", true)
	case strings.HasPrefix(e.id, "model:"):
		done = p08ApplyModelCommand(a, strings.TrimPrefix(e.id, "model:"), false)
	case strings.HasPrefix(e.id, "bot:"):
		done = p08OpenBotByID(a, strings.TrimPrefix(e.id, "bot:"))
	case strings.HasPrefix(e.id, "session:"):
		done = a.OpenSession(strings.TrimPrefix(e.id, "session:"))
	case strings.HasPrefix(e.id, "task:"):
		done = p08OpenTaskByID(a, strings.TrimPrefix(e.id, "task:"))
	case strings.HasPrefix(e.id, "file:"):
		done = p08OpenFileByID(a, strings.TrimPrefix(e.id, "file:"))
	case strings.HasPrefix(e.id, "memory:"):
		done = p08OpenMemoryByID(a, strings.TrimPrefix(e.id, "memory:"))
	case strings.HasPrefix(e.id, "plan:"):
		done = p08OpenPlanByID(a, strings.TrimPrefix(e.id, "plan:"))
	case strings.HasPrefix(e.id, "setting:"), strings.HasPrefix(e.id, "page:"):
		if e.page > 0 && a.validTarget(e.page) {
			p08GoPage(a, e.page)
			done = true
		}
	default:
		if e.page > 0 && a.validTarget(e.page) {
			p08GoPage(a, e.page)
			done = true
		}
	}
	if done {
		p08CloseDrawerAfterAction(a)
	}
}

func p08OpenBotByID(a *App, id string) bool {
	id = strings.TrimSpace(id)
	if a == nil || id == "" || a.Demo() == nil {
		return false
	}
	d := a.Demo()
	c := d.Contact(id)
	if c == nil {
		return false
	}
	if c.Kind == ContactKindMio {
		if main := d.PrimarySession(id); main != nil && a.OpenSession(main.ID) {
			return true
		}
		return a.OpenSession(SessionMioMain)
	}
	if !d.ProjectArchived(id) && a.OpenProjectMain(id) {
		return true
	}
	p12OpenEdit(a, id)
	return true
}

func p08OpenTaskByID(a *App, id string) bool {
	id = normalizeTaskID(id)
	if a == nil || id == "" || a.Demo() == nil {
		return false
	}
	d := a.Demo()
	if d.Task(id) == nil || !d.OpenTask(id) {
		return false
	}
	p08Navigate(a, 11)
	return true
}

func p08OpenFileByID(a *App, rest string) bool {
	if a == nil {
		return false
	}
	projectID, path, ok := strings.Cut(rest, ":")
	if !ok || strings.TrimSpace(projectID) == "" || strings.TrimSpace(path) == "" {
		return false
	}
	if _, found := a.QueryProjectFile(projectID, path); !found {
		return false
	}
	return a.OpenProjectFile(projectID, path)
}

func p08OpenMemoryByID(a *App, id string) bool {
	if a == nil || strings.TrimSpace(id) == "" {
		return false
	}
	m := memoryStoreFor(a).Get(strings.TrimSpace(id))
	if m == nil {
		return false
	}
	citation, ok := MemoryCitationFromMemory(m)
	if !ok {
		return false
	}
	return OpenMemoryCitation(a, citation)
}

func p08OpenPlanByID(a *App, id string) bool {
	id = strings.TrimSpace(id)
	if a == nil || id == "" {
		return false
	}
	// Select the plan by stable ID on page 06, highlight it and scroll its row
	// into view, even when several plans share the same title.
	if !p06FocusPlan(a, id) {
		return false
	}
	p08Navigate(a, 6)
	return true
}

func p08ApplyModelCommand(a *App, name string, inherit bool) bool {
	if a == nil || a.Demo() == nil {
		return false
	}
	d := a.Demo()
	sessionID := a.CurrentSessionID()
	if sessionID == "" {
		sessionID = d.SessionID
	}
	if sessionID == "" || d.Session(sessionID) == nil {
		return false
	}
	if inherit {
		return d.InheritSessionModel(sessionID) == nil
	}
	if !d.ModelAvailable(name) {
		return false
	}
	return d.SetSessionModelField(sessionID, true, name) == nil
}

// p08GoPage opens any registered page from the palette, syncing the shared demo
// session, pane or nav the page shows. Page 08 itself keeps the palette open
// and clears the query only when the palette already sits on the page 08 sample.
func p08GoPage(a *App, page int) {
	if a == nil || page < 1 || !a.validTarget(page) {
		return
	}
	if page == p08Page {
		if a.Page() == p08Page {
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
		a.palette.Set(false)
		a.GoTo(p08Page)
		p08CloseDrawerAfterAction(a)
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

// p08Navigate leaves the overlay and lands on page without keeping page 08 in
// the back history: closing the overlay returns to the page that opened it (or
// page 1 when the app started on 08) and GoTo pushes that page, so Back from the
// target returns to where the user came from.
func p08Navigate(a *App, page int) {
	if a == nil || page == p08Page {
		return
	}
	if a.Page() == p08Page {
		a.closeOverlays()
	} else {
		a.palette.Set(false)
	}
	if a.Page() != page {
		a.GoTo(page)
	}
	p08CloseDrawerAfterAction(a)
}

// p08Close cancels the palette. From the page-08 sample it returns to the
// previous page as before; from the in-place palette it only closes the layer
// so the current page, its focus and any open narrow drawer stay intact.
func p08Close(a *App) {
	if a == nil {
		return
	}
	if a.Page() == p08Page {
		a.closeOverlays()
		return
	}
	a.palette.Set(false)
}

// p08FocusSearch gives the keyboard focus back to the mounted command search.
func p08FocusSearch(st *p08State) {
	if st != nil && st.search.Valid() {
		st.search.Focus()
	}
}

// p08ResetState starts each palette visit with an empty query, the first row
// selected and a fresh item map, keeping the per-App toast snooze state.
func p08ResetState(a *App) *p08State {
	updateFlowBind(a)
	st := p08StateFor(a)
	st.query = ui.NewSignal("")
	st.sel = ui.NewSignal(0)
	st.items = map[string]ui.Element{}
	st.search = ui.Element{}
	return st
}

// drawCommandPalette draws the in-place command palette above the current
// page when page 08 is registered. The page-08 sample draws its own overlay
// through registerOverlay(8, …), so the root layer stays out of its way.
func (a *App) drawCommandPalette() {
	if a == nil {
		return
	}
	if _, ok := a.routes.pages[overlaysPage]; !ok {
		return
	}
	ui.Show(func() bool {
		return a.palette.Get() && a.page.Get() != overlaysPage
	}, func() {
		st := p08ResetState(a)
		ui.Overlay(func() {
			p08Layer(a, st)
		})
	})
}

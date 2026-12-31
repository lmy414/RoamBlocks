package main

// #76 · 第 10 页右栏「项目文件与 Diff」。
//
// 画在 #62 的 52px 工具页签（看板/历史/浏览器/终端/文件）之下：
//
//   - wt-bar：工作树分支名与 变更 N / 全部文件 分段；
//   - file-list：变更文件（来自 Demo 任务 #12 的 Files）或合成的全部文件列表，
//     行内有文件图标、路径与等宽 +N -M 统计，可选中；
//   - diff-pane：diff-head（路径 + UTF-8）、可滚动的 diff-body（按定稿着色的
//     hunk/ctx/del/add 行）与 fold-btn（展开/收起完整文件）；
//   - br-status-bar：owner/RoamBlocks · 独立工作树 与「切至内置浏览器 ⌘B」。
//
// 「全部文件」列表、每个文件的差异行与展开后的完整文件行都是本文件里的本地
// 合成样本，不读取磁盘、不调用 Git 或网络。变更文件列表、路径、增删数和分支名
// 来自 #60 演示模型的任务 #12；新增/删除数用 Demo 的值，差异内容按路径取样本。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	p10DefaultTaskID = "#12"
	p10DefaultFile   = "ui/tone/sidebar.css"
	p10DefaultTree   = "wt/sidebar-cleanup"
	p10DefaultRepo   = "owner/RoamBlocks · 独立工作树"
	p10UTF8          = "UTF-8"
	p10BrowserChip   = "切至内置浏览器"
	p10FoldExpanded  = "收起完整文件"

	// 右栏几何（10-Workspace-Files-Diff.html 的 CSS）。
	p10WtBarH    = 40 // .wt-bar height
	p10WtBarPadH = 12
	p10FileRowH  = 34 // .file-row height
	p10DiffHeadH = 34 // .diff-head height
	p10FoldH     = 34 // .fold-btn height
	p10StatusH   = 32 // .br-status-bar height
	p10PanelPadH = 12 // 右栏各行的左右内边距
)

// 定稿里固定的深色 Diff 与统计颜色（#52C48A/#E06C75/#60A5FA/#9EDBB9/#E5A0A0）。
var (
	p10StatAdd = s.Hex("#52C48A")
	p10StatDel = s.Hex("#E06C75")
	p10HunkInk = s.Hex("#60A5FA")
	p10AddInk  = s.Hex("#9EDBB9")
	p10DelInk  = s.Hex("#E5A0A0")
	p10AddBg   = s.RGBA(82, 196, 138, 0.09)
	p10DelBg   = s.RGBA(224, 108, 117, 0.09)
)

// p10DiffLine 是 Diff 视图里的一行：hunk（@@ 头）、ctx（上下文）、add（新增）、
// del（删除）。Text 保留定稿的前导空格与 +/- 前缀。
type p10DiffLine struct {
	Kind string
	Text string
}

// p10Sample 是一个合成文件样本：Diff 是折叠时显示的差异/预览行，More 是展开
// 完整文件时追加的行（按上下文行渲染并缩进两格）。
type p10Sample struct {
	Diff []p10DiffLine
	More []string
}

// p10File 是文件列表与 Diff 视图使用的一条文件记录。
type p10File struct {
	Path    string
	Add     int
	Del     int
	Changed bool
	Diff    []p10DiffLine
	More    []string
}

func p10Hunk(t string) p10DiffLine { return p10DiffLine{Kind: "hunk", Text: t} }
func p10Ctx(t string) p10DiffLine  { return p10DiffLine{Kind: "ctx", Text: t} }
func p10Add(t string) p10DiffLine  { return p10DiffLine{Kind: "add", Text: t} }
func p10Del(t string) p10DiffLine  { return p10DiffLine{Kind: "del", Text: t} }

// p10WorkspaceOrder 是「全部文件」范围的合成工作区顺序：三个变更文件与定稿
// 任务 #12 的 Files 对应，其余为同工作树的合成静态文件。
var p10WorkspaceOrder = []string{
	"ui/tone/sidebar.css",
	"ui/tone/pager.tsx",
	"ui/tone/board.css",
	"ui/tone/tokens.css",
	"plugins/bridge/client.ts",
	"plugins/bridge/protocol.ts",
	"plugins/bridge/README.md",
}

// p10Samples 是各文件的合成差异与完整文件续行（不来自磁盘）。
var p10Samples = map[string]p10Sample{
	"ui/tone/sidebar.css": {
		Diff: []p10DiffLine{
			p10Hunk("@@ -18,14 +18,13 @@ .mio-zone {"),
			p10Ctx("  padding: 2px 6px 10px;"),
			p10Del("- border: 1px solid var(--line-strong);"),
			p10Del("- border-radius: 10px;"),
			p10Add("+ border-bottom: 1px solid var(--line);"),
			p10Add("+ margin-bottom: 4px;"),
			p10Ctx(" }"),
			p10Hunk("@@ -44,10 +43,12 @@ .bot-row {"),
			p10Ctx("  display: flex;"),
			p10Del("- background: var(--bg-elevated);"),
			p10Add("+ background: transparent;"),
			p10Add("+ transition: background-color 140ms ease;"),
			p10Ctx(" }"),
			p10Add(".bot-row:hover { background: var(--bg-hover); }"),
		},
		More: p10SidebarMore,
	},
	"ui/tone/pager.tsx": {
		Diff: []p10DiffLine{
			p10Hunk("@@ -1,11 +1,15 @@ export function Pager(props: PagerProps) {"),
			p10Ctx("   const { page, pages, total } = props;"),
			p10Del("-  const start = page * 10 + 1;"),
			p10Del("-  const end = Math.min(start + 9, total);"),
			p10Add("+  const from = (page - 1) * 10 + 1;"),
			p10Add("+  const to = Math.min(from + 9, total);"),
			p10Add("+  const onPage = (next: number) => {"),
			p10Add("+    if (next >= 1 && next <= pages) props.onPage(next);"),
			p10Add("+  };"),
			p10Ctx("   return ("),
			p10Del("-    <div className=\"pager\">"),
			p10Del("-      <span>{start}–{end} / {total}</span>"),
			p10Add("+    <nav className=\"pager\" aria-label=\"分页\">"),
			p10Add("+      <button className=\"pg-btn\" disabled={page <= 1} onClick={() => onPage(page - 1)}>"),
			p10Add("+        <ChevronLeft size={12} />"),
			p10Add("+      </button>"),
			p10Add("+      <span className=\"pager-info tnum\">{from}–{to} / {total}</span>"),
			p10Add("+      <button className=\"pg-btn\" disabled={page >= pages} onClick={() => onPage(page + 1)}>"),
			p10Add("+        <ChevronRight size={12} />"),
			p10Add("+      </button>"),
			p10Add("+    </nav>"),
			p10Ctx("   );"),
			p10Ctx(" }"),
		},
		More: []string{
			"",
			"function pageSlots(page: number, pages: number): Array<number | '…'> {",
			"  if (pages <= 5) return range(1, pages);",
			"  if (page <= 3) return [1, 2, 3, 4, '…', pages];",
			"  if (page >= pages - 2) return [1, '…', pages - 3, pages - 2, pages - 1, pages];",
			"  return [1, '…', page - 1, page, page + 1, '…', pages];",
			"}",
			"",
			"function range(from: number, to: number): number[] {",
			"  const out: number[] = [];",
			"  for (let i = from; i <= to; i++) out.push(i);",
			"  return out;",
			"}",
			"",
			"function PagerSlot(props: { slot: number | '…'; page: number; onPage: (p: number) => void }) {",
			"  if (props.slot === '…') return <span className=\"pg-ellipsis\">…</span>;",
			"  const slot = props.slot;",
			"  return (",
			"    <button",
			"      className={slot === props.page ? 'pg-btn current' : 'pg-btn'}",
			"      aria-current={slot === props.page ? 'page' : undefined}",
			"      onClick={() => props.onPage(slot)}",
			"    >",
			"      {slot}",
			"    </button>",
			"  );",
			"}",
		},
	},
	"plugins/bridge/client.ts": {
		Diff: []p10DiffLine{
			p10Hunk("@@ -12,9 +12,8 @@ export class BridgeClient {"),
			p10Ctx("   private readonly pending = new Map<string, Pending>();"),
			p10Ctx(""),
			p10Del("-  async request<T>(route: string, body: unknown): Promise<T> {"),
			p10Del("-    const res = await fetch(`${this.base}/v1${route}`, {"),
			p10Del("-      method: \"POST\","),
			p10Del("-      body: JSON.stringify(body),"),
			p10Del("-    });"),
			p10Del("-    return (await res.json()) as T;"),
			p10Add("+  async request<T>(route: string, body: unknown): Promise<T> {"),
			p10Add("+    const res = await this.transport.send(route, body);"),
			p10Add("+    if (!res.ok) throw new BridgeError(res.status, res.message);"),
			p10Add("+    return res.data as T;"),
			p10Ctx("   }"),
			p10Ctx(" }"),
		},
		More: []string{
			"",
			"export class BridgeClient {",
			"  constructor(private readonly transport: BridgeTransport) {}",
			"",
			"  async ping(): Promise<boolean> {",
			"    const res = await this.transport.send('/ping', {});",
			"    return res.ok;",
			"  }",
			"",
			"  async subscribe(topic: string, onEvent: (ev: BridgeEvent) => void): Promise<() => void> {",
			"    const id = await this.transport.subscribe(topic, onEvent);",
			"    return () => this.transport.unsubscribe(id);",
			"  }",
			"",
			"  close(): void {",
			"    this.pending.clear();",
			"    this.transport.close();",
			"  }",
			"}",
		},
	},
	"ui/tone/board.css": {
		Diff: []p10DiffLine{
			p10Ctx("  .board-grid { display: flex; gap: 10px; }"),
			p10Ctx("  .board-col { flex: 1; min-width: 0; }"),
			p10Ctx("  .board-card { padding: 10px 12px; border-radius: 10px; }"),
			p10Ctx("  .board-card:hover { background: var(--bg-hover); }"),
			p10Ctx("  .board-meta { font-size: 12px; color: var(--ink-3); }"),
		},
		More: []string{
			".board-head { height: 52px; padding: 8px 12px; }",
			".board-title { font-size: 14px; font-weight: 600; }",
			".board-count { font-size: 12px; color: var(--ink-3); }",
			".board-tag { height: 20px; padding: 0 7px; border-radius: 4px; }",
			".board-tag { background: rgba(255, 255, 255, 0.05); }",
			".board-owner { display: inline-flex; align-items: center; gap: 6px; }",
			".board-row { height: 44px; padding: 0 12px; }",
			".board-row:hover { background: var(--bg-hover); }",
			".board-empty { padding: 24px 14px; color: var(--ink-3); }",
			"@media (max-width: 768px) {",
			"  .board-grid { flex-direction: column; }",
			"  .board-row { min-height: 44px; }",
			"}",
			".board-foot { border-top: 1px solid var(--line); }",
			".board-foot .pager { padding-inline: 12px; }",
		},
	},
	"ui/tone/tokens.css": {
		Diff: []p10DiffLine{
			p10Ctx("  :root {"),
			p10Ctx("    --bg-ground: #0A0A0B;"),
			p10Ctx("    --bg-card: #141416;"),
			p10Ctx("    --bg-well: #0E0E10;"),
			p10Ctx("    --bg-elevated: #1C1C1F;"),
			p10Ctx("    --line: rgba(255, 255, 255, 0.07);"),
			p10Ctx("    --ink: #F4F4F5;"),
			p10Ctx("    --ink-2: #B4B4BC;"),
			p10Ctx("    --ink-3: #8E8E96;"),
			p10Ctx("  }"),
		},
		More: []string{
			"",
			":root {",
			"  --bg-hover: rgba(255, 255, 255, 0.05);",
			"  --bg-active: rgba(255, 255, 255, 0.085);",
			"  --line-strong: rgba(255, 255, 255, 0.12);",
			"  --accent: #F4F4F5;",
			"  --accent-ink: #0A0A0B;",
			"  --dot-live: #60A5FA;",
			"  --dot-ok: #52C48A;",
			"  --dot-warn: #D9A441;",
			"  --dot-err: #E06C75;",
			"  --rail-w: 52px;",
			"  --sb-w: 240px;",
			"  --pane-w: 328px;",
			"  --card-r: 20px;",
			"  --inner-r: 12px;",
			"}",
		},
	},
	"plugins/bridge/protocol.ts": {
		Diff: []p10DiffLine{
			p10Ctx("  export type BridgeRequest = {"),
			p10Ctx("    id: string;"),
			p10Ctx("    method: string;"),
			p10Ctx("    params: Record<string, unknown>;"),
			p10Ctx("  };"),
		},
		More: []string{
			"",
			"export type BridgeResponse =",
			"  | { ok: true; data: unknown }",
			"  | { ok: false; status: number; message: string };",
			"",
			"export type BridgeEvent = {",
			"  topic: string;",
			"  seq: number;",
			"  payload: unknown;",
			"};",
			"",
			"export const BRIDGE_VERSION = 1;",
			"export const BRIDGE_PREFIX = '/v1';",
		},
	},
	"plugins/bridge/README.md": {
		Diff: []p10DiffLine{
			p10Ctx("  # bridge"),
			p10Ctx(""),
			p10Ctx("  本地桥接协议说明（合成示例）。"),
			p10Ctx(""),
			p10Ctx("  - 请求与响应都带唯一 id"),
		},
		More: []string{
			"- 所有调用只在内存中模拟",
			"- 不访问网络与真实服务",
			"",
			"## 消息",
			"",
			"1. `request` 发送一个方法调用",
			"2. `response` 返回结果或错误",
			"3. `event` 推送订阅更新",
			"",
			"完整类型见 `protocol.ts`。",
		},
	},
}

// p10SidebarMore 是 ui/tone/sidebar.css 展开完整文件时追加的 48 行合成内容，
// 与定稿 fold-btn 的「剩余 48 行」一致。
var p10SidebarMore = []string{
	"/* sidebar list */",
	".sb-scroll { padding: 0 10px 12px; }",
	".sb-group-title { height: 32px; }",
	".sb-row { height: 36px; padding-inline: 10px; }",
	".sb-row:hover { background: var(--bg-hover); }",
	".sb-row.active { background: var(--bg-active); }",
	".sb-ico { width: 18px; height: 18px; }",
	".sb-lbl { margin-inline-start: 10px; }",
	".sb-count { height: 20px; min-width: 20px; }",
	".sb-tree { margin-inline-start: 21px; }",
	".sb-tree { padding-inline-start: 10px; }",
	".sb-workers { margin-inline-start: 14px; }",
	".sb-sub { height: 36px; padding-inline: 10px; }",
	".sb-sub:hover { background: var(--bg-hover); }",
	".sb-sub.active { background: var(--bg-active); }",
	".sb-dot { width: 6px; height: 6px; }",
	".owner-av { width: 18px; height: 18px; }",
	".rail-ico-btn { width: 36px; height: 36px; }",
	".rail-ico-btn:hover { background: var(--bg-hover); }",
	".rail-ico-btn.active { background: var(--bg-active); }",
	"#mio-fold-btn { margin-bottom: 12px; }",
	".sb-inner { border-inline-start: 1px solid var(--line); }",
	".sb-head { height: 52px; padding: 8px 10px; }",
	".sb-fade { opacity: 1; }",
	".search-row { color: var(--ink-3); }",
	".search-row:hover { color: var(--ink-2); }",
	".sb-kbd { font-size: 12px; color: var(--ink-3); }",
	".bot-row { gap: 8px; }",
	".bot-row:hover { background: var(--bg-hover); }",
	".bot-row .sb-count { margin-inline-start: auto; }",
	".mio-zone { display: flex; }",
	".mio-zone .sb-tree { margin-bottom: 4px; }",
	"@media (prefers-reduced-motion: reduce) {",
	"  .sidebar { transition: opacity 150ms ease; }",
	"  .sb-inner { transition: opacity 150ms ease; }",
	"}",
	".pane-card .pager { padding-inline: 10px; }",
	".pane-card .pager-info { white-space: nowrap; }",
	".pane-card .pg-btn { width: 24px; height: 24px; }",
	".pane-card .pg-ellipsis { width: 12px; }",
	".pager { height: 42px; }",
	".pager { border-top: 1px solid var(--line); }",
	".pager { background: var(--bg-panel); }",
	".pg-btn { min-width: 24px; }",
	".pg-btn.current { background: var(--ink); }",
	".pg-btn.current { color: var(--bg-chrome); }",
	".pg-btn.current { font-weight: 600; }",
	".pg-ellipsis { color: var(--ink-3); }",
}

// p10Task 返回当前 Demo 会话关联的任务；优先当前会话 TaskID 且属于同一
// 项目，其次取当前项目含改动/执行记录的任务，默认项目回落到 #12。
func p10Task(d *Demo) *Task {
	if d == nil {
		return nil
	}
	sessionID := d.SessionID
	if sessionID == "" {
		sessionID = p10SessionID
	}
	projectID := projectToolsKeyForSession(d, sessionID)
	sess := d.Session(sessionID)
	if sess != nil && sess.TaskID != "" {
		if t := d.Task(sess.TaskID); t != nil && p10TaskBelongsToProject(d, t, projectID) {
			return t
		}
	}
	if projectID == ContactBotID && d.Session(p10SessionID) != nil {
		if t := d.Task(p10DefaultTaskID); t != nil {
			return t
		}
	}
	if t := p10ProjectTask(d, projectID); t != nil {
		return t
	}
	if projectID == ContactBotID {
		return d.Task(p10DefaultTaskID)
	}
	return nil
}

func p10TaskBelongsToProject(d *Demo, t *Task, projectID string) bool {
	if d == nil || t == nil {
		return false
	}
	if projectID == "" {
		projectID = ContactBotID
	}
	pid := d.taskProjectID(t)
	if pid == "" {
		if c := d.Contact(t.OwnerID); c != nil && c.Kind == ContactKindBot {
			pid = c.ID
		}
	}
	if pid == "" {
		pid = projectToolsKeyForSession(d, t.SessionID)
	}
	return pid == projectID
}

func p10TaskHasExecutionFiles(t *Task) bool {
	if t == nil {
		return false
	}
	if len(t.Files) > 0 {
		return true
	}
	if t.Flow != nil {
		for _, rec := range t.Flow.Executions {
			if rec != nil && len(rec.Files) > 0 {
				return true
			}
		}
	}
	return false
}

// p10ProjectTask 返回项目最近一条含改动/执行记录的任务，没有时取最近任务。
func p10ProjectTask(d *Demo, projectID string) *Task {
	if d == nil {
		return nil
	}
	var withFiles, latest *Task
	for _, t := range d.Tasks {
		if t == nil || t.Status == TaskCancelled || !p10TaskBelongsToProject(d, t, projectID) {
			continue
		}
		latest = t
		if p10TaskHasExecutionFiles(t) {
			withFiles = t
		}
	}
	if withFiles != nil {
		return withFiles
	}
	return latest
}

func p10TaskForProject(a *App, projectID string, _ string) *Task {
	if a == nil {
		return nil
	}
	d := a.Demo()
	if d == nil {
		return nil
	}
	if projectID == "" {
		projectID = projectToolsProjectID(a)
	}
	if projectToolsProjectID(a) == projectID {
		if t := p10Task(d); t != nil && p10TaskBelongsToProject(d, t, projectID) {
			return t
		}
	}
	if t := p10ProjectTask(d, projectID); t != nil {
		return t
	}
	if projectID == ContactBotID {
		return d.Task(p10DefaultTaskID)
	}
	return nil
}

func p10Worktree(task *Task) string {
	if task != nil && task.Worktree != "" {
		return task.Worktree
	}
	return p10DefaultTree
}

func p10WorktreeForProject(a *App, projectID string, task *Task) string {
	if task != nil && task.Worktree != "" {
		return task.Worktree
	}
	if projectID == "" || projectID == ContactBotID {
		return p10DefaultTree
	}
	return "wt/" + p10SafePathSegment(projectID)
}

func p10SafePathSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "project"
	}
	return b.String()
}

func p10TaskLink(sess *Session, task *Task) string {
	if sess != nil && sess.TaskLink != "" {
		return sess.TaskLink
	}
	if task != nil {
		return strings.TrimSpace(task.ID + " " + task.Title)
	}
	if sess != nil {
		return sess.TaskID
	}
	return ""
}

// p10SampleFor 返回路径的合成样本；未知路径回落到通用合成差异。
func p10SampleFor(path string) p10Sample {
	if sample, ok := p10Samples[path]; ok {
		return sample
	}
	return p10Sample{
		Diff: []p10DiffLine{
			p10Hunk("@@ -1,3 +1,3 @@ " + path),
			p10Ctx("  // 合成示例文件"),
			p10Del("-  // 旧内容"),
			p10Add("+  // 新内容"),
		},
		More: []string{
			"// 合成示例预览",
			"// 不读取真实磁盘文件",
		},
	}
}

// p10ChangedFilesFor 汇集一个项目全部任务（含各轮模拟执行记录）的改动文件，
// 保持任务顺序与去重；默认项目的 #12 仍返回原有三个定稿文件。
func p10ChangedFilesFor(a *App, projectID string) []p10File {
	if a == nil {
		return nil
	}
	d := a.Demo()
	if d == nil {
		return nil
	}
	if projectID == "" {
		projectID = ContactBotID
	}
	order := make([]string, 0, 8)
	stats := map[string][2]int{}
	add := func(path string, add, del int) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if _, ok := stats[path]; !ok {
			order = append(order, path)
		}
		stats[path] = [2]int{add, del}
	}
	for _, t := range d.Tasks {
		if t == nil || !p10TaskBelongsToProject(d, t, projectID) {
			continue
		}
		for _, cf := range t.Files {
			add(cf.Path, cf.Add, cf.Del)
		}
		if t.Flow != nil {
			for _, rec := range t.Flow.Executions {
				if rec == nil {
					continue
				}
				for _, f := range rec.Files {
					if f != nil {
						add(f.Path, f.Add, f.Del)
					}
				}
			}
		}
	}
	out := make([]p10File, 0, len(order))
	for _, path := range order {
		sample := p10SampleFor(path)
		st := stats[path]
		out = append(out, p10File{
			Path: path, Add: st[0], Del: st[1], Changed: true,
			Diff: sample.Diff, More: sample.More,
		})
	}
	return out
}

// p10ChangedFiles 兼容旧调用：返回当前项目（按当前会话归属）的变更文件。
func p10ChangedFiles(a *App) []p10File {
	return p10ChangedFilesFor(a, projectToolsProjectID(a))
}

// p10WorkspaceOrderForProject 返回「全部文件」的合成工作区顺序：默认项目沿用
// 定稿静态列表；其他项目使用按项目编号生成的独立合成路径，不串内容。
func p10WorkspaceOrderForProject(a *App, projectID string) []string {
	if projectID == "" || projectID == ContactBotID {
		return p10WorkspaceOrder
	}
	base := "project/" + p10SafePathSegment(projectID)
	return []string{
		base + "/README.md",
		base + "/src/main.go",
		base + "/docs/notes.md",
	}
}

// p10AllFilesFor 返回项目「全部文件」：项目合成静态文件 + 变更文件 + 定位加入
// 的合成路径（每个项目分开保存）。
func p10AllFilesFor(a *App, projectID string) []p10File {
	if projectID == "" {
		projectID = ContactBotID
	}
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
	if a != nil {
		if st := projectToolsStoreFor(a).filesFor(projectID); st != nil {
			for _, path := range st.extra {
				if strings.TrimSpace(path) == "" || seen[path] {
					continue
				}
				seen[path] = true
				sample := p10SampleFor(path)
				out = append(out, p10File{Path: path, Diff: sample.Diff, More: sample.More})
			}
		}
	}
	return out
}

// p10AllFiles 兼容旧调用：返回当前项目的全部文件。
func p10AllFiles(a *App) []p10File {
	return p10AllFilesFor(a, projectToolsProjectID(a))
}

// p10ScopeFilesFor 返回项目在指定范围（0 变更、1 全部文件）的文件列表。
func p10ScopeFilesFor(a *App, projectID string, scope int) []p10File {
	if scope == 1 {
		return p10AllFilesFor(a, projectID)
	}
	return p10ChangedFilesFor(a, projectID)
}

// p10ScopeFiles 兼容旧调用。
func p10ScopeFiles(a *App, scope int) []p10File {
	return p10ScopeFilesFor(a, projectToolsProjectID(a), scope)
}

func p10DefaultSelectedFor(a *App, projectID string) string {
	if projectID == "" || projectID == ContactBotID {
		return p10DefaultFile
	}
	if changed := p10ChangedFilesFor(a, projectID); len(changed) > 0 {
		return changed[0].Path
	}
	if order := p10WorkspaceOrderForProject(a, projectID); len(order) > 0 {
		return order[0]
	}
	return ""
}

func p10StateEffectivePath(a *App, projectID string, st *p10State) string {
	if st == nil {
		return ""
	}
	files := p10ScopeFilesFor(a, projectID, st.scope.Peek())
	_, f, ok := p10EffectiveFile(files, st.selected.Peek())
	if !ok {
		return ""
	}
	return f.Path
}

// p10EffectiveFile 在当前范围里定位选中的文件；选中文件不在当前范围时回退到
// 第一个文件。
func p10EffectiveFile(files []p10File, selected string) (int, p10File, bool) {
	for i, f := range files {
		if f.Path == selected {
			return i, f, true
		}
	}
	if len(files) > 0 {
		return 0, files[0], true
	}
	return -1, p10File{}, false
}

func p10SelectFile(st *p10State, path string) {
	if st == nil {
		return
	}
	changed := false
	if st.selected.Peek() != path {
		st.selected.Set(path)
		changed = true
	}
	if cur := st.expanded.Peek(); cur != "" && cur != path {
		st.expanded.Set("")
		changed = true
	}
	if changed {
		st.touchStore()
	}
}

func p10ToggleFold(st *p10State, path string) {
	if st == nil {
		return
	}
	if st.expanded.Peek() == path {
		st.expanded.Set("")
		st.touchStore()
		return
	}
	if st.selected.Peek() != path {
		st.selected.Set(path)
	}
	st.expanded.Set(path)
	st.touchStore()
}

// ---------------------------------------------------------------------------
// 右栏主体（#62 已画 52px 工具页签）

// p10PanelDraw 是 registerPanel(10, …) 注册的右栏内容，画在 #62 的 52px 工具页签
// 之下：工作树条、文件列表、Diff 视图与底部状态条。
func p10PanelDraw(a *App) {
	projectID := projectToolsProjectID(a)
	st := p10StateFor(a)
	c := palette(false)
	key := func() string {
		a.DemoVersion().Get()
		sc := shortcutStoreFor(a).Version().Get()
		scope := st.scope.Get()
		selected := st.selected.Get()
		expanded := st.expanded.Get()
		var b strings.Builder
		fmt.Fprintf(&b, "project=%s|scope=%d|sel=%s|exp=%s|wt=%s|sc=%d|",
			projectID, scope, selected, expanded,
			p10WorktreeForProject(a, projectID, p10TaskForProject(a, projectID, selected)), sc)
		for _, f := range p10ScopeFilesFor(a, projectID, scope) {
			fmt.Fprintf(&b, "%s:%d:%d:%t;", f.Path, f.Add, f.Del, f.Changed)
		}
		return b.String()
	}
	ui.DynamicOn(key, func(string) {
		p10PanelBody(a, st, c)
	})
}

func p10PanelBody(a *App, st *p10State, c Colors) {
	projectID := projectToolsProjectID(a)
	scope := st.scope.Peek()
	selected := st.selected.Peek()
	expanded := st.expanded.Peek()
	task := p10TaskForProject(a, projectID, selected)
	worktree := p10WorktreeForProject(a, projectID, task)
	files := p10ScopeFilesFor(a, projectID, scope)
	changedCount := len(p10ChangedFilesFor(a, projectID))
	_, current, ok := p10EffectiveFile(files, selected)

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		p10WtBar(st, c, worktree, changedCount)
		p10FileList(st, c, files, current.Path)
		if ok {
			p10DiffPane(st, c, current, expanded == current.Path)
		} else {
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(c.Well))
		}
		p10StatusBar(a, c)
	})
}

// p10WtBar 画工作树条（.wt-bar）：左侧分支图标与工作树名，右侧是
// 「变更 N / 全部文件」分段控件（#58 的 kitSegmented）。
func p10WtBar(st *p10State, c Colors, worktree string, changedCount int) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p10WtBarH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(p10WtBarPadH), s.PaddingRight(p10WtBarPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			s.Grow(1), s.MinWidth(0),
		).Children(func() {
			icon("git-branch", 13, c.Ink)
			ui.Text(worktree).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.TextColor(c.Ink), s.Grow(1), s.Shrink(1), s.MinWidth(0),
				s.SingleLine(true), s.Ellipsis("…"),
			)
		})
		p10ScopeSegmented(st, c, changedCount)
	})
}

// p10ScopeSegmented 与 kitSegmented 外观一致，但切换范围时通知项目现场落盘。
func p10ScopeSegmented(st *p10State, c Colors, changedCount int) ui.Element {
	options := []string{fmt.Sprintf("变更 %d", changedCount), "全部文件"}
	p := palette(false)
	return ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(kitRadiusField),
		s.Background(p.Veil(0.04)), s.NoShrink(true),
	).Children(func() {
		for i, label := range options {
			idx := i
			el := ui.Button("").Style(
				s.Height(24), s.Padding(0, 10), s.Radius(5), s.NoShrink(true),
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Background(s.Transparent), s.TextColor(p.Subtle),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer), kitButtonMotion,
				s.Hover(s.Background(s.Transparent), s.TextColor(p.Muted)),
				s.Pressed(s.Background(p.Veil(0.06))),
				s.Checked(s.Background(p.Elevated), s.TextColor(p.Ink)),
			).Checked(func() bool { return st.scope.Get() == idx }).Label(label).OnClick(func() {
				st.setScope(idx)
			})
			el.Children(func() { ui.Text(label) })
		}
	})
}

// p10FileIcon 返回文件的 Kubai Line 图标名：Markdown 用 file-text，其余代码
// 文件用 file-code。
func p10FileIcon(path string) string {
	if strings.HasSuffix(path, ".md") {
		return "file-text"
	}
	return "file-code"
}

// p10FileList 画文件列表（.file-list）：34px 行、路径与等宽 +N -M 统计，选中
// 行使用激活底色与中等字重，点击切换 Diff 视图当前文件。
func p10FileList(st *p10State, c Colors, files []p10File, selected string) {
	list := ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Direction(s.Vertical),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Role(ui.RoleList).Label("工作区文件")
	list.Children(func() {
		for i, f := range files {
			f := f
			last := i == len(files)-1
			active := f.Path == selected
			rowStyles := []s.Attr{
				s.Width(s.Fill), s.Height(p10FileRowH), s.NoShrink(true),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.PaddingLeft(p10PanelPadH), s.PaddingRight(p10PanelPadH),
				s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(c.Line),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
				s.Cursor(s.CursorPointer), p10Wash,
				s.Hover(s.Background(c.Hover())),
				s.Pressed(s.Background(c.Active())),
			}
			if !last {
				rowStyles = append(rowStyles, s.BorderWidth(0, 0, 1, 0))
			}
			if active {
				rowStyles = append(rowStyles,
					s.Background(c.Active()),
					s.Hover(s.Background(c.Active())),
				)
			}
			row := ui.Row().Style(rowStyles...).Role(ui.RoleButton).Focusable().
				Label(f.Path).Checked(active).OnClick(func() { p10SelectFile(st, f.Path) })
			row.Children(func() {
				iconCol := c.Muted
				textCol := c.Muted
				weight := s.Regular
				if active {
					iconCol = c.Ink
					textCol = c.Ink
					weight = s.Medium
				}
				icon(p10FileIcon(f.Path), 14, iconCol)
				ui.Text(f.Path).Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(weight),
					s.TextColor(textCol), s.Grow(1), s.Shrink(1), s.MinWidth(0),
					s.SingleLine(true), s.Ellipsis("…"),
				)
				if f.Changed || f.Add > 0 || f.Del > 0 {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
					).Children(func() {
						ui.Text(fmt.Sprintf("+%d", f.Add)).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p10StatAdd),
							s.FontFeatures("tnum"), s.NoWrap(true),
						)
						ui.Text(fmt.Sprintf("-%d", f.Del)).Style(
							s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(p10StatDel),
							s.FontFeatures("tnum"), s.NoWrap(true),
						)
					})
				}
			})
		}
	})
}

// p10DiffPane 画 Diff 视图（.diff-pane）：头部路径与编码、可滚动的差异主体和
// 展开/收起完整文件的折叠条。
func p10DiffPane(st *p10State, c Colors, file p10File, expanded bool) {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical),
		s.Background(c.Well),
	).Children(func() {
		p10DiffHead(c, file.Path)
		p10DiffBody(c, file, expanded)
		if len(file.More) > 0 {
			p10FoldButton(st, c, file, expanded)
		}
	})
}

func p10DiffHead(c Colors, path string) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p10DiffHeadH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(p10PanelPadH), s.PaddingRight(p10PanelPadH),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text(path).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
			s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		)
		ui.Text(p10UTF8).Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
			s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true),
		)
	})
}

// p10DiffBody 画可纵向/横向滚动的差异区（.diff-body）：上下 8px，12px 等宽、
// 1.65 行高；折叠时只画 Diff 行，展开后追加完整文件续行（上下文行，缩进两格）。
func p10DiffBody(c Colors, file p10File, expanded bool) {
	ui.ScrollView().Label("代码差异").Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Overflow(s.ScrollBoth), s.PaddingTop(8), s.PaddingBottom(8),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Direction(s.Vertical),
		).Children(func() {
			for _, dl := range file.Diff {
				p10DiffRow(c, dl)
			}
			if expanded {
				for _, line := range file.More {
					p10DiffRow(c, p10DiffLine{Kind: "ctx", Text: "  " + line})
				}
			}
		})
	})
}

// p10DiffRow 画一行差异（.dl）：hunk 为 #60A5FA 且上留 4px；ctx 为三级灰；
// del/add 分别有 9% 红/绿底与 #E5A0A0/#9EDBB9 文字色；不折行。
func p10DiffRow(c Colors, dl p10DiffLine) {
	bg := s.Transparent
	fg := c.Subtle
	switch dl.Kind {
	case "hunk":
		fg = p10HunkInk
	case "add":
		bg = p10AddBg
		fg = p10AddInk
		if c.IsLight() {
			fg = kitToneText(true, kitToneOK)
		}
	case "del":
		bg = p10DelBg
		fg = p10DelInk
		if c.IsLight() {
			fg = kitToneText(true, kitToneErr)
		}
	}
	attrs := []s.Attr{
		s.Width(s.Fill), s.Direction(s.Horizontal), s.NoShrink(true),
		s.PaddingLeft(p10PanelPadH), s.PaddingRight(p10PanelPadH),
		s.Background(bg),
	}
	if dl.Kind == "hunk" {
		attrs = append(attrs, s.PaddingTop(4))
	}
	ui.Row().Style(attrs...).Children(func() {
		ui.Text(dl.Text).Selectable().Style(
			s.Font(kitFontMono), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.65),
			s.TextColor(fg), s.NoWrap(true), s.MaxLines(1),
		)
	})
}

// p10FoldButton 画折叠条（.fold-btn）：高 34、顶部细线、12px 中等字重、居中
// 图标与文字；未展开为「展开完整文件（剩余 N 行）」，展开后为「收起完整文件」。
func p10FoldButton(st *p10State, c Colors, file p10File, expanded bool) {
	label := fmt.Sprintf("展开完整文件（剩余 %d 行）", len(file.More))
	iconName := "chevron-down"
	if expanded {
		label = p10FoldExpanded
		iconName = "chevron-up"
	}
	ui.ButtonBase().Label(label).OnClick(func() { p10ToggleFold(st, file.Path) }).Style(
		s.Width(s.Fill), s.Height(p10FoldH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Padding(0), s.Radius(0), s.Background(s.Transparent),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
		s.TextColor(c.Muted), s.Cursor(s.CursorPointer), p10Wash,
		s.Hover(s.Background(c.Hover()), s.TextColor(c.Ink)),
		s.Pressed(s.Background(c.Active()), s.TextColor(c.Ink)),
	).Children(func() {
		icon(iconName, 13, c.Muted)
		ui.Text(label).Style(
			s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.FontWeight(s.Medium),
			s.LineHeight(1.5), s.TextColor(c.Muted), s.NoWrap(true),
		)
	})
}

// p10StatusBar 画右栏底部状态条（.br-status-bar）：高 32、顶部细线、12px 三级
// 文字；右侧 kbd-chip 切至内置浏览器（第 5 页），并绑定 Ctrl/⌘+B。
func p10RepoLabel(a *App) string {
	if a == nil {
		return p10DefaultRepo
	}
	projectID := projectToolsProjectID(a)
	if projectID == "" || projectID == ContactBotID {
		return p10DefaultRepo
	}
	dir := ""
	if prof := a.Demo().ProjectProfile(projectID); prof != nil && strings.TrimSpace(prof.Dir) != "" {
		dir = strings.TrimSpace(prof.Dir)
	} else {
		dir = "project/" + p10SafePathSegment(projectID)
	}
	return dir + " · 独立工作树"
}

func p10StatusBar(a *App, c Colors) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(p10StatusH), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.PaddingLeft(p10PanelPadH), s.PaddingRight(p10PanelPadH),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Line),
	).Children(func() {
		if a != nil && a.HasProjectToolOrigin() {
			back := ui.ButtonBase().Label("返回原操作").OnClick(func() { a.ReturnToOrigin() })
			back.Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
				s.Height(p10StatusH), s.Padding(0), s.Background(s.Transparent),
				s.BorderWidth(0), s.BorderColor(s.Transparent),
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted),
				s.Cursor(s.CursorPointer), p10Wash,
				s.Hover(s.TextColor(c.Ink)),
			)).Children(func() {
				icon("arrow-left", 12, c.Muted)
				ui.Text("返回原操作").Style(
					s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted), s.NoWrap(true),
				)
			})
		} else {
			ui.Text(p10RepoLabel(a)).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Subtle),
				s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
			)
		}
		browserLabel := shortcutChipLabelFunc(a, shortcutActionToggleBrowser, p10BrowserChip)
		browserTip := shortcutToolLabelFunc(a, shortcutActionToggleBrowser, p10BrowserChip)
		chip := ui.ButtonBase().Label(browserLabel).OnClick(func() { p10OpenBrowser(a) })
		if k := shortcutStoreFor(a).bindingNow(shortcutActionToggleBrowser); !k.IsZero() {
			chip = chip.KeyShortcuts(k.Mods, k.Key)
		}
		chip = chip.Tooltip(browserTip)

		chip.Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.NoShrink(true),
			s.Height(p10StatusH), s.Padding(0), s.Background(s.Transparent),
			s.BorderWidth(0), s.BorderColor(s.Transparent),
			s.Cursor(s.CursorPointer), p10Wash,
		).Children(func() {
			icon("globe", 12, c.Muted)
			ui.Text(browserLabel).Style(
				s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.TextColor(c.Muted), s.NoWrap(true),
			)
		})
	})
}

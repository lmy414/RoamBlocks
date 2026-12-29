// 只读消费隔离 Pi 的显式登记与状态文件：不写任何文件，不读这两处之外的路径。
// 依据：Pi Roam 1.11.0（基线 12f0e1a）src/api/v1/web/route.ts 的 atRoute/atPath，到达地址 /at/w/<workspace>；
//      docs/page.md「The address and links」；docs/sessions.md（pi.sessions.session 是叶子工作区）。
//      同一会话的 session 与 workspace 是同一个 id（#17 用 makeWorkspace(SessionWorkspace) 与 sessionOf 实测）。
// 选用理由：官方地址只按工作区 id 命名，页面到达时自行解析并替换为完整地址，被拒即 Not available，全程不需要令牌。
// 适配差异：不复用 navigation-server.ts 的 identity()/approved()/readBook()，本模块只允许读登记与固定子目录。
// 验证：node --test plugins/roamblocks-home/isolated-runs.test.ts。
import { lstatSync, readFileSync, realpathSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import type { IsolatedRun, ProjectScope } from "./contract.ts";

export type { IsolatedRun } from "./contract.ts";
export type IsolatedRunState = IsolatedRun["state"];
export type IsolatedScope = ProjectScope & { owner: string };

const REGISTRY = "isolated-runs.json";
const STATUS_DIR = "isolated-runs";
/** 状态心跳超过这个间隔即显式离线且不可跳。 */
const HEARTBEAT_MS = 30_000;
/** 允许生产者时钟略快于本机，超出即按未来时间拒绝。 */
const SKEW_MS = 2_000;
const MAX_BYTES = 65_536;
const MAX_RUNS = 64;
const MAX_LABEL = 200;
// 只允许字母数字、下划线和连字符：没有点、斜杠、反斜杠、冒号和百分号，天然排除 .. 与任何链接。
const ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const SCHEME = /[a-z][a-z0-9+.-]*:\/\//i;
const hasControl = (text: string) => {
	for (const char of text) {
		const code = char.codePointAt(0) ?? 0;
		if (code < 0x20 || code === 0x7f) return true;
	}
	return false;
};
const STATES: ReadonlySet<string> = new Set<IsolatedRunState>([
	"working",
	"verifying",
	"reviewing",
	"waiting",
	"decision",
	"stalled",
	"failed",
	"idle",
	"offline",
	"unknown",
]);

type Entry = {
	id: string;
	issue: number;
	label: string;
	session: string;
	workspace: string;
	/** session 与 workspace 必须是同一个 id，否则这一行不可访问。 */
	paired: boolean;
	port: number;
};
type Status = { state: IsolatedRunState; lastActivity?: number; observedAt: number };

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === "object" && value !== null && !Array.isArray(value);
const isCount = (value: unknown): value is number =>
	typeof value === "number" && Number.isSafeInteger(value) && value >= 1;
const isPort = (value: unknown): value is number => isCount(value) && value <= 65535;
const isTime = (value: unknown): value is number => isCount(value);
// 文本字段不许带链接和控制字符，避免把登录链接或秘密带进界面。
const isText = (value: unknown, max: number): value is string =>
	typeof value === "string" && value.length > 0 && value.length <= max && !SCHEME.test(value) && !hasControl(value);

/** 只接受普通文件：符号链接、目录联接、目录和超长文件一律拒绝。 */
function readPlain(path: string): string | null {
	try {
		const stat = lstatSync(path);
		if (!stat.isFile() || stat.isSymbolicLink() || stat.size > MAX_BYTES) return null;
		if (realpathSync(path) !== path) return null;
		return readFileSync(path, "utf8");
	} catch {
		return null;
	}
}

function realDirectory(path: string): boolean {
	try {
		const stat = lstatSync(path);
		return stat.isDirectory() && !stat.isSymbolicLink() && realpathSync(path) === path;
	} catch {
		return false;
	}
}

function parse(text: string): unknown {
	try {
		return JSON.parse(text);
	} catch {
		return null;
	}
}

/** 按字段分组统计跨行出现次数。字段之间互不比较，id 与 session 取值相同也不算重复。 */
function counted(rows: readonly Entry[], pick: (row: Entry) => string): Map<string, number> {
	const seen = new Map<string, number>();
	for (const row of rows) {
		const key = pick(row);
		seen.set(key, (seen.get(key) ?? 0) + 1);
	}
	return seen;
}

/** 读登记并按作用域过滤。登记本身不可信时整份作废，返回 null，绝不返回任何行。 */
function load(data: string, scope: IsolatedScope): { home: string; rows: Entry[] } | null {
	if (!isAbsolute(data) || /^[/\\]{2}/.test(data)) return null;
	const home = join(data, "roamblocks");
	if (!realDirectory(home)) return null;
	const text = readPlain(join(home, REGISTRY));
	if (text === null) return null;
	const doc = parse(text);
	if (!isRecord(doc) || doc.version !== 1) return null;
	// 越权一律拒绝：登记必须与当前作用域逐项相等。
	if (
		doc.owner !== scope.owner ||
		doc.root !== scope.root ||
		doc.botId !== scope.botId ||
		doc.projectId !== scope.projectId
	)
		return null;
	if (!isPort(doc.port) || !Array.isArray(doc.runs) || doc.runs.length > MAX_RUNS) return null;
	const port = doc.port;
	const rows: Entry[] = [];
	for (const run of doc.runs) {
		if (!isRecord(run)) continue;
		const { id, issue, label, session, workspace } = run;
		if (typeof id !== "string" || !ID.test(id)) continue;
		if (!isCount(issue) || !isText(label, MAX_LABEL)) continue;
		if (typeof session !== "string" || !UUID.test(session)) continue;
		if (typeof workspace !== "string" || !UUID.test(workspace)) continue;
		// 同一个会话的 session 与 workspace 必须相等；不相等的一行仍可见，但不可访问。
		rows.push({ id, issue, label, session, workspace, paired: session === workspace, port });
	}
	// 跨行重复按字段分组判定：id、session、workspace 各自统计，涉事各行整组丢弃。
	const ids = counted(rows, (row) => row.id);
	const sessions = counted(rows, (row) => row.session);
	const workspaces = counted(rows, (row) => row.workspace);
	return {
		home,
		rows: rows.filter(
			(row) => ids.get(row.id) === 1 && sessions.get(row.session) === 1 && workspaces.get(row.workspace) === 1,
		),
	};
}

/** 读一条状态并与登记逐项核对。任一项不符、状态词非法或时间不可信即整条作废。 */
function statusOf(home: string, entry: Entry, now: number): Status | null {
	// 失配的一行不读状态文件，直接不可访问。
	if (!entry.paired) return null;
	const dir = join(home, STATUS_DIR);
	if (!realDirectory(dir)) return null;
	const text = readPlain(join(dir, `${entry.id}.json`));
	if (text === null) return null;
	const doc = parse(text);
	if (!isRecord(doc) || doc.version !== 1) return null;
	if (
		doc.id !== entry.id ||
		doc.session !== entry.session ||
		doc.workspace !== entry.workspace ||
		doc.port !== entry.port
	)
		return null;
	if (typeof doc.state !== "string" || !STATES.has(doc.state)) return null;
	if (!isTime(doc.observedAt) || doc.observedAt > now + SKEW_MS) return null;
	const status: Status = { state: doc.state as IsolatedRunState, observedAt: doc.observedAt };
	// lastActivity 只取状态文件自己的字段，绝不回落到心跳 observedAt。
	if (doc.lastActivity !== undefined && doc.lastActivity !== null) {
		if (!isTime(doc.lastActivity) || doc.lastActivity > now + SKEW_MS || doc.lastActivity > doc.observedAt)
			return null;
		status.lastActivity = doc.lastActivity;
	}
	return status;
}

/** 无有效状态即 unknown 且不可跳，绝不显示 working。 */
function view(entry: Entry, status: Status | null, now: number): IsolatedRun {
	const run: IsolatedRun = { id: entry.id, issue: entry.issue, label: entry.label, state: "unknown", canOpen: false };
	if (status === null) return run;
	const fresh = now - status.observedAt <= HEARTBEAT_MS;
	run.state = fresh ? status.state : "offline";
	if (status.lastActivity !== undefined) run.lastActivity = status.lastActivity;
	run.canOpen = fresh && status.state !== "offline" && status.state !== "unknown";
	return run;
}

export function readIsolatedRuns(data: string, scope: IsolatedScope): IsolatedRun[] {
	const loaded = load(data, scope);
	if (loaded === null) return [];
	const now = Date.now();
	return loaded.rows.map((entry) => view(entry, statusOf(loaded.home, entry, now), now));
}

/** 点击时重新读盘并重新校验，不使用任何缓存；不可跳即 null。 */
export function openIsolatedRun(data: string, scope: IsolatedScope, id: string): string | null {
	if (typeof id !== "string" || !ID.test(id)) return null;
	const loaded = load(data, scope);
	if (loaded === null) return null;
	const entry = loaded.rows.find((row) => row.id === id);
	if (entry === undefined) return null;
	const now = Date.now();
	const status = statusOf(loaded.home, entry, now);
	if (status === null) return null;
	if (now - status.observedAt > HEARTBEAT_MS || status.state === "offline" || status.state === "unknown") return null;
	// 官方到达地址，只带会话的叶子工作区 id，不带查询串、令牌或登录链接。
	return `http://127.0.0.1:${entry.port}/at/w/${entry.workspace}`;
}

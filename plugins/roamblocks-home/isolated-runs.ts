// 只读消费隔离 Pi 的显式登记与状态文件：不写任何文件，不读这三处之外的路径。
// 依据：Pi Roam 1.11.0（基线 12f0e1a）src/api/v1/web/route.ts 的 atRoute/atPath，到达地址 /at/w/<workspace>；
//      docs/page.md「The address and links」；docs/sessions.md（pi.sessions.session 是叶子工作区）。
//      同一会话的 session 与 workspace 是同一个 id（#17 用 makeWorkspace(SessionWorkspace) 与 sessionOf 实测）。
// 选用理由：官方地址只按工作区 id 命名，页面到达时自行解析并替换为完整地址，被拒即 Not available，全程不需要令牌。
// 适配差异：不复用 navigation-server.ts 的 identity()/approved()/readBook()，本模块只允许读登记与固定子目录。
// 多实例：原清单 isolated-runs.json 保持单实例形状不变（旧观察器与 0.3.13 阅读端继续可读）；第二台及以后的实例
//      各写一份 isolated-instances/<端口>.json，形状相同、端口各自独立。阅读端逐份严格校验后合并，
//      跨清单重复的 id/session/workspace 整组丢弃，合并后超上限整份作废。依据见 docs/任务会话.md#多实例登记。
// 验证：node --test plugins/roamblocks-home/isolated-runs.test.ts。
import { createHash } from "node:crypto";
import { lstatSync, readdirSync, readFileSync, realpathSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import type { IsolatedRun, ProjectScope } from "./contract.ts";

export type { IsolatedRun } from "./contract.ts";
export type IsolatedRunState = IsolatedRun["state"];
export type IsolatedScope = ProjectScope & { owner: string };

const REGISTRY = "isolated-runs.json";
const STATUS_DIR = "isolated-runs";
/** 第二台及以后的隔离实例各用一份清单，按端口命名；第一份沿用原清单，不改形状。 */
const INSTANCES_DIR = "isolated-instances";
/** 实例清单份数上限：与生产端 scripts/isolated-runs.mjs 的 MAX_INSTANCES 一致。 */
const MAX_INSTANCES = 16;
/** 只认「端口.json」：没有点、斜杠或反斜杠，天然排除 .. 与任何链接。 */
const INSTANCE_FILE = /^([1-9]\d{0,4})\.json$/;
/** 撤销凭据目录：撤销先落凭据再改清单，清单被并发写回也按凭据压制，不会恢复已撤销的任务。 */
const REVOKED_DIR = "isolated-revoked";
/** 撤销凭据份数上限：与生产端 scripts/isolated-runs.mjs 的 MAX_REVOKED 一致。 */
const MAX_REVOKED = 256;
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

/**
 * 按字段分组统计跨行出现次数。字段之间互不比较，id 与 session 取值相同也不算重复。
 * 登记键与会话按小写比较：Windows 下大小写变体共用同一个状态文件，必须视为同一行。
 */
function counted(rows: readonly Entry[], pick: (row: Entry) => string): Map<string, number> {
	const seen = new Map<string, number>();
	for (const row of rows) {
		const key = pick(row).toLowerCase();
		seen.set(key, (seen.get(key) ?? 0) + 1);
	}
	return seen;
}

/**
 * 撤销凭据索引。登记键按文件名判定（文件名合法即视为已撤销），会话按内容判定，用于防止换名复活。
 * 只要有一份凭据读不到内容，或份数超过上限，就整份作废：无法确认哪些行已撤销时绝不显示任何行。
 */
function revokedOf(home: string): { ids: Set<string>; sessions: Set<string>; corrupt: boolean } {
	const index = { ids: new Set<string>(), sessions: new Set<string>(), corrupt: false };
	const dir = join(home, REVOKED_DIR);
	if (!realDirectory(dir)) return index;
	let names: string[];
	try {
		names = readdirSync(dir);
	} catch {
		return { ids: index.ids, sessions: index.sessions, corrupt: true };
	}
	const files = [...names].sort().filter((name) => name.endsWith(".json") && ID.test(name.slice(0, -5)));
	if (files.length > MAX_REVOKED) return { ids: index.ids, sessions: index.sessions, corrupt: true };
	for (const name of files) {
		const id = name.slice(0, -5);
		index.ids.add(id.toLowerCase());
		const doc = parse(readPlain(join(dir, name)) ?? "");
		if (
			!isRecord(doc) ||
			doc.version !== 1 ||
			doc.id !== id ||
			typeof doc.session !== "string" ||
			!UUID.test(doc.session) ||
			typeof doc.workspace !== "string" ||
			!UUID.test(doc.workspace) ||
			doc.session !== doc.workspace
		) {
			index.corrupt = true;
			continue;
		}
		index.sessions.add(doc.session.toLowerCase());
	}
	return index;
}

/**
 * 读一份清单并按作用域过滤。清单本身不可信时整份作废，返回 null，绝不返回任何行。
 * port 给出时（实例清单按端口命名）要求清单里的端口与文件名一致，防止一份清单冒充另一台实例。
 */
function rowsOf(text: string | null, scope: IsolatedScope, port?: number): Entry[] | null {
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
	if (port !== undefined && doc.port !== port) return null;
	const rows: Entry[] = [];
	for (const run of doc.runs) {
		if (!isRecord(run)) continue;
		const { id, issue, label, session, workspace } = run;
		if (typeof id !== "string" || !ID.test(id)) continue;
		if (!isCount(issue) || !isText(label, MAX_LABEL)) continue;
		if (typeof session !== "string" || !UUID.test(session)) continue;
		if (typeof workspace !== "string" || !UUID.test(workspace)) continue;
		// 同一个会话的 session 与 workspace 必须相等；不相等的一行仍可见，但不可访问。
		rows.push({ id, issue, label, session, workspace, paired: session === workspace, port: doc.port });
	}
	return rows;
}

/** 列出实例清单：只认「端口.json」的普通文件，目录不存在或不是真实目录即没有实例清单。 */
function instanceFiles(home: string): { port: number; path: string }[] {
	const dir = join(home, INSTANCES_DIR);
	if (!realDirectory(dir)) return [];
	let names: string[];
	try {
		names = readdirSync(dir);
	} catch {
		return [];
	}
	const files: { port: number; path: string }[] = [];
	for (const name of [...names].sort()) {
		const match = INSTANCE_FILE.exec(name);
		if (!match) continue;
		const port = Number(match[1]);
		if (!isPort(port)) continue;
		// 超上限的部分直接不读：与生产端一致，生产端不会写出超过上限的实例清单。
		if (files.length >= MAX_INSTANCES) break;
		files.push({ port, path: join(dir, name) });
	}
	return files;
}

/** 读原清单与全部实例清单并按作用域过滤。任一份不可信只丢它自己的行；合并后超上限整份作废。 */
function load(data: string, scope: IsolatedScope): { home: string; rows: Entry[] } | null {
	if (!isAbsolute(data) || /^[/\\]{2}/.test(data)) return null;
	const home = join(data, "roamblocks");
	if (!realDirectory(home)) return null;
	const rows: Entry[] = [];
	const legacy = rowsOf(readPlain(join(home, REGISTRY)), scope);
	if (legacy !== null) rows.push(...legacy);
	for (const file of instanceFiles(home)) {
		const extra = rowsOf(readPlain(file.path), scope, file.port);
		if (extra !== null) rows.push(...extra);
	}
	// 合并后超过单份清单的上限即整份作废，绝不截断显示。
	if (rows.length > MAX_RUNS) return null;
	// 撤销凭据压制：已撤销的登记键或会话一律不显示，也不可打开；凭据读不到时整份作废。
	const revoked = revokedOf(home);
	if (revoked.corrupt) return null;
	const live = rows.filter(
		(row) => !revoked.ids.has(row.id.toLowerCase()) && !revoked.sessions.has(row.session.toLowerCase()),
	);
	// 跨行重复按字段分组判定：id、session、workspace 各自统计，涉事各行整组丢弃；跨清单同样适用。
	const ids = counted(live, (row) => row.id);
	const sessions = counted(live, (row) => row.session);
	const workspaces = counted(live, (row) => row.workspace);
	return {
		home,
		rows: live.filter(
			(row) =>
				ids.get(row.id.toLowerCase()) === 1 &&
				sessions.get(row.session.toLowerCase()) === 1 &&
				workspaces.get(row.workspace.toLowerCase()) === 1,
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

// Pin the row before rendering it. Heartbeats change continuously, the registered target does not.
function bindingOf({ id, issue, label, port, session, workspace }: Entry) {
	return createHash("sha256")
		.update(JSON.stringify([id, issue, label, port, session, workspace]))
		.digest("hex");
}

/** 无有效状态即 unknown 且不可跳，绝不显示 working。 */
function view(entry: Entry, status: Status | null, now: number): IsolatedRun {
	const run: IsolatedRun = { id: entry.id, issue: entry.issue, label: entry.label, state: "unknown", canOpen: false };
	if (status === null) return run;
	const fresh = now - status.observedAt <= HEARTBEAT_MS;
	run.state = fresh ? status.state : "offline";
	if (status.lastActivity !== undefined) run.lastActivity = status.lastActivity;
	run.canOpen = fresh && status.state !== "offline" && status.state !== "unknown";
	if (run.canOpen) run.binding = bindingOf(entry);
	return run;
}

export function readIsolatedRuns(data: string, scope: IsolatedScope): IsolatedRun[] {
	const loaded = load(data, scope);
	if (loaded === null) return [];
	const now = Date.now();
	return loaded.rows.map((entry) => view(entry, statusOf(loaded.home, entry, now), now));
}

/** 点击时重新读盘并重新校验，不使用任何缓存；不可跳即 null。 */
export function openIsolatedRun(data: string, scope: IsolatedScope, id: string, binding: string): string | null {
	if (typeof id !== "string" || !ID.test(id)) return null;
	const loaded = load(data, scope);
	if (loaded === null) return null;
	const entry = loaded.rows.find((row) => row.id === id);
	if (entry === undefined || bindingOf(entry) !== binding) return null;
	const now = Date.now();
	const status = statusOf(loaded.home, entry, now);
	if (status === null) return null;
	if (now - status.observedAt > HEARTBEAT_MS || status.state === "offline" || status.state === "unknown") return null;
	// 官方到达地址，只带会话的叶子工作区 id，不带查询串、令牌或登录链接。
	return `http://127.0.0.1:${entry.port}/at/w/${entry.workspace}`;
}

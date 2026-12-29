#!/usr/bin/env node
// 隔离 Pi 实例的真实会话状态采集与显式登记工具（#17 状态生产者）。
//
// 只读来源（固定 Pi Roam 1.11.0，基线 12f0e1a）：
// - 运行中隔离实例的官方本机页面 http://127.0.0.1:<port>/（仅用于确认实例在线，不作工作证据）。
// - 隔离实例 Pi 数据目录下 server/store.sqlite，以 node:sqlite 只读打开以下官方运行时可读字段：
//   "pi.sessions.store:pi.sessions.agents"        run/busy/lastMessageAt/answeredAt（dist/plugins/sessions/tables.js Agents）
//   "pi.sessions.store:pi.sessions.conversations" run/lastActivityAt/archived（同上 Conversations）
//   "pi.things.store:pi.things.workspaces"        kind/parent/private/archived（会话工作区身份）
// 写入目标：Home 对应 Pi 数据目录（--data）下固定位置，与 plugins/roamblocks-home/isolated-runs.ts 的读者逐项对齐：
//   roamblocks/isolated-runs.json                 显式登记清单 {version:1,owner,root,botId,projectId,port,runs:[{id,issue,label,session,workspace,role?}]}
//                                                 role 为可选显式角色（develop|verify|review），读者只读既有字段，不受影响
//   roamblocks/isolated-runs/<id>.json            每条状态 {version:1,id,session,workspace,port,state,lastActivity?,observedAt}
// 不写任何登录凭证、聊天内容或目录；不猜标题、Issue 或目录推断身份；失效来源写 offline，身份冲突写 unknown 并停止刷新。
//
// 用法：
//   node scripts/isolated-runs.mjs register   --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> --port <n>
//        --owner <id> --root <路径> --botId <id> --projectId <id> --id <key> --issue <n> --label <文本>
//        --session <uuid> --workspace <uuid> [--role develop|verify|review]
//   node scripts/isolated-runs.mjs unregister --data <Home Pi 数据目录> --id <key> [作用域参数须与登记一致]
//   node scripts/isolated-runs.mjs once       --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--json]
//   node scripts/isolated-runs.mjs watch      --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--interval <毫秒>]
//
// 验证：node --test scripts/isolated-runs.test.mjs

import { randomBytes } from "node:crypto";
import { existsSync, lstatSync, mkdirSync, readFileSync, realpathSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { isAbsolute, join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";

const VERSION = 1;
/** 读者在心跳超过此间隔后显示 offline 且不可跳；生产者据此保证更新间隔严格小于 30 秒。 */
export const HEARTBEAT_MS = 30_000;
const DEFAULT_INTERVAL = 10_000;
const MIN_INTERVAL = 1_000;
/** 每次写入都早于读者 30 秒窗口，留出调度抖动余量。 */
const MAX_INTERVAL = 29_000;
const MAX_BYTES = 65_536;
const MAX_RUNS = 64;
const MAX_LABEL = 200;
const MAX_TEXT = 500;
const SKEW_MS = 2_000;
const HTTP_TIMEOUT_MS = 2_000;
// 与读者相同的标识约束：字母数字、下划线和连字符，没有点、斜杠或百分号。
const ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;
/** 启动者显式登记的工作角色；只在运行时确认为 working 时映射为 verifying / reviewing，绝不从标题推断。 */
export const ROLES = new Set(["develop", "verify", "review"]);
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const SCHEME = /[a-z][a-z0-9+.-]*:\/\//i;
const CONTROL = /[\u0000-\u001f\u007f]/;
export const STATES = new Set([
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
const SESSION_KIND = "pi.sessions.session";
const REGISTRY = "isolated-runs.json";
const STATUS_DIR = "isolated-runs";

const AGENTS = "pi.sessions.store:pi.sessions.agents";
const CONVERSATIONS = "pi.sessions.store:pi.sessions.conversations";
const WORKSPACES = "pi.things.store:pi.things.workspaces";
const REQUESTS = "pi.things.store:pi.things.requests";
const REQUEST_ADDRESSEES = "pi.things.store:pi.things.request-addressees";
/** 运行中的回合自 startedAt 起超过此阈值仍无结束，按运行时字段判为卡住（stalled）；只依据运行时记录的开始时间，不看标题。 */
export const STALL_MS = 20 * 60_000;

const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);
const isCount = (value) => typeof value === "number" && Number.isSafeInteger(value) && value >= 1;
const isPort = (value) => isCount(value) && value <= 65535;

function fail(message) {
	const error = new Error(message);
	error.safe = true;
	throw error;
}

// 只有确定身份冲突才允许停止刷新；其余异常（SQLite busy、瞬时读失败、结构不明）按 unknown 等待下次重试。
function conflict(message) {
	const error = new Error(message);
	error.safe = true;
	error.halt = true;
	throw error;
}

// 规范绝对路径：读者会拒绝 realpath 不一致的文件，因此写入前要求目录本身是规范真实路径。
function canonicalDir(dir, label) {
	if (typeof dir !== "string" || !dir || !isAbsolute(dir) || /^[/\\]{2}/.test(dir))
		fail(`${label}需为绝对路径`);
	const abs = resolve(dir);
	let real;
	try {
		real = realpathSync(abs);
	} catch {
		fail(`${label}不可用`);
	}
	if (real !== abs) fail(`${label}需为规范真实路径`);
	return abs;
}

function realDirectory(path) {
	try {
		const stat = lstatSync(path);
		return stat.isDirectory() && !stat.isSymbolicLink() && realpathSync(path) === path;
	} catch {
		return false;
	}
}

function plainFile(path) {
	try {
		const stat = lstatSync(path);
		if (!stat.isFile() || stat.isSymbolicLink() || stat.size > MAX_BYTES) return null;
		if (realpathSync(path) !== path) return null;
		return readFileSync(path, "utf8");
	} catch {
		return null;
	}
}

function parseJson(text) {
	try {
		return JSON.parse(text);
	} catch {
		return null;
	}
}

function textField(value, label, max = MAX_TEXT) {
	if (
		typeof value !== "string" ||
		value.length === 0 ||
		value.length > max ||
		SCHEME.test(value) ||
		CONTROL.test(value) ||
		!value.isWellFormed()
	)
		fail(`${label}格式不符`);
	return value;
}

function scopeOf(input) {
	if (!isRecord(input)) fail("缺少参数");
	return {
		owner: textField(input.owner, "owner"),
		root: textField(input.root, "root"),
		botId: textField(input.botId, "botId"),
		projectId: textField(input.projectId, "projectId"),
	};
}

function runFields(run) {
	if (!isRecord(run)) fail("登记条目格式不符");
	const id = typeof run.id === "string" && ID.test(run.id) ? run.id : fail("id 格式不符");
	if (!isCount(run.issue) || typeof run.issue !== "number" || !Number.isSafeInteger(run.issue))
		fail("issue 格式不符");
	const label = textField(run.label, "label", MAX_LABEL);
	const session = typeof run.session === "string" && UUID.test(run.session) ? run.session : fail("session 格式不符");
	const workspace =
		typeof run.workspace === "string" && UUID.test(run.workspace) ? run.workspace : fail("workspace 格式不符");
	// Pi Roam 1.11.0 的叶子会话工作区 id 就是会话 id，点击进入也按 workspace 定位。
	if (session !== workspace) fail("session 与 workspace 不是同一会话工作区");
	const row = { id, issue: run.issue, label, session, workspace };
	if (run.role !== undefined) {
		if (typeof run.role !== "string" || !ROLES.has(run.role)) fail("role 格式不符");
		row.role = run.role;
	}
	return row;
}

// Home 数据目录：确保 roamblocks 与其下的状态目录都是真实目录（拒绝符号链接或越界路径）。
function prepareHome(data) {
	const home = canonicalDir(data, "数据目录");
	const dir = join(home, "roamblocks");
	if (existsSync(dir)) {
		if (!realDirectory(dir)) fail("roamblocks 不是普通目录");
	} else {
		mkdirSync(dir, { mode: 0o700 });
	}
	const statusDir = join(dir, STATUS_DIR);
	if (existsSync(statusDir)) {
		if (!realDirectory(statusDir)) fail("isolated-runs 不是普通目录");
	} else {
		mkdirSync(statusDir, { mode: 0o700 });
	}
	return { home, registry: join(dir, REGISTRY), statusDir };
}

// 与 Home 已记录的 owner 交叉核对；存在记录而不一致时拒绝写入，避免替别的授权写入。
function checkOwner(data, owner) {
	const file = join(data, "roamblocks", "owner.json");
	if (!existsSync(file)) return;
	const doc = parseJson(plainFile(file) ?? "");
	if (!isRecord(doc) || typeof doc.owner !== "string" || doc.owner !== owner) fail("与当前 owner 不符");
}

function writeJson(file, value) {
	const tmp = `${file}.tmp-${process.pid}-${randomBytes(6).toString("hex")}`;
	try {
		writeFileSync(tmp, JSON.stringify(value), { flag: "wx", mode: 0o600 });
		renameSync(tmp, file);
	} catch (error) {
		try {
			rmSync(tmp, { force: true });
		} catch {}
		throw error;
	}
}

/** 读取并严格校验登记清单（与读者同规则）；不存在返回 null，损坏即拒绝。 */
function loadRegistry(paths, scope) {
	const text = plainFile(paths.registry);
	if (text === null) {
		if (existsSync(paths.registry)) fail("登记清单不可读");
		return null;
	}
	const doc = parseJson(text);
	if (!isRecord(doc) || doc.version !== VERSION) fail("登记清单格式不符");
	const current = scopeOf(doc);
	if (
		scope !== undefined &&
		(current.owner !== scope.owner ||
			current.root !== scope.root ||
			current.botId !== scope.botId ||
			current.projectId !== scope.projectId)
	)
		fail("登记清单作用域与本次不符");
	if (!isPort(doc.port) || !Array.isArray(doc.runs) || doc.runs.length > MAX_RUNS) fail("登记清单格式不符");
	const runs = [];
	const ids = new Set();
	const sessions = new Set();
	const workspaces = new Set();
	for (const raw of doc.runs) {
		const row = runFields(raw);
		// 同一行内 session 与 workspace 是同一会话工作区；跨行重复会让读者无法确定目标。
		if (ids.has(row.id) || sessions.has(row.session) || workspaces.has(row.workspace))
			fail("登记清单含重复标识");
		ids.add(row.id);
		sessions.add(row.session);
		workspaces.add(row.workspace);
		runs.push(row);
	}
	return { ...current, port: doc.port, runs };
}

// 只读打开隔离 Pi 的官方数据存储；只查询会话运行状态与工作区身份所需的列，不读取消息正文或凭据。
function openStore(source) {
	const store = join(source, "server", "store.sqlite");
	let stat;
	try {
		stat = lstatSync(store);
	} catch {
		fail("隔离实例数据存储不存在");
	}
	if (!stat.isFile() || stat.isSymbolicLink() || realpathSync(store) !== store) fail("隔离实例数据存储不可用");
	let db;
	try {
		db = new DatabaseSync(store, { readOnly: true });
	} catch {
		fail("无法只读打开隔离实例数据存储");
	}
	return {
		close() {
			try {
				db.close();
			} catch {}
		},
		one(sql, params) {
			const rows = db.prepare(sql).all(...params);
			return rows;
		},
	};
}

// 在隔离实例存储里核对会话与工作区的真实身份：叶子会话工作区、私有、未归档，且与登记的 session/workspace 一致。
function readIdentity(db, session) {
	let workspaceRows;
	let agentRows;
	try {
		workspaceRows = db.one(
			`SELECT workspace, kind, parent, private, archived FROM "${WORKSPACES}" WHERE workspace = ?`,
			[session],
		);
		agentRows = db.one(`SELECT agentThing, session FROM "${AGENTS}" WHERE session = ?`, [session]);
	} catch {
		fail("隔离实例数据存储结构不符");
	}
	if (workspaceRows.length !== 1 || agentRows.length !== 1) conflict("隔离实例中找不到唯一会话");
	const row = workspaceRows[0];
	if (row.kind !== SESSION_KIND || row.private !== 1 || row.archived !== 0) conflict("会话工作区身份冲突");
	if (row.workspace !== session || agentRows[0].session !== session) conflict("会话工作区身份冲突");
	return { agentThing: agentRows[0].agentThing, parent: row.parent };
}

function parseRunState(value) {
	if (typeof value !== "string") return null;
	const doc = parseJson(value);
	if (!isRecord(doc) || typeof doc.kind !== "string") return null;
	if (!["busy", "failed", "stopped", "idle"].includes(doc.kind)) return null;
	return doc;
}

// 把运行时字段归并为展示状态。只使用可核实的字段，不读标题、issue 或目录：
// - decision：会话有未关闭且未过期的待人请求，且确认存在未答复的合格真人收件人（request-addressees）；
// - awaiting：有未关闭请求但无法确认在等真人（如工具请求），不确定一律显示等待而不是待决策；
// - working / stalled：运行时上报 conversations busy；无活动时长取 startedAt 与最新可核实进度（progressAt）的较晚者，
//   超过 STALL_MS 才判 stalled，长轮次里只要还有新进度就不算卡住；
// - 仅在确认 working 时按显式登记的 role 映射：verify → verifying，review → reviewing，其余 → working；
// - failed：运行时上报 run.kind = failed；
// - waiting：无前台回合，但运行时记录有排队可执行任务（active）或未来唤醒（wakeAt）；
// - idle：run.kind 为 idle 或 stopped；
// - 无角色字段或角色为 develop 时绝不凭标题推断，无法识别即 unknown。
export function classifyRunState(facts, now) {
	if (!isRecord(facts) || typeof facts.runKind !== "string") return "unknown";
	if (!["busy", "failed", "stopped", "idle"].includes(facts.runKind)) return "unknown";
	if (facts.decision) return "decision";
	if (facts.awaiting) return "waiting";
	if (facts.working) {
		const marks = [facts.startedAt, facts.progressAt].filter(isCount);
		const baseline = marks.length ? Math.max(...marks) : undefined;
		if (baseline !== undefined && now - baseline > STALL_MS) return "stalled";
		if (facts.role === "verify") return "verifying";
		if (facts.role === "review") return "reviewing";
		return "working";
	}
	if (facts.failed) return "failed";
	if (facts.waiting) return "waiting";
	if (facts.runKind === "idle" || facts.runKind === "stopped") return "idle";
	return "unknown";
}

// 读取真实运行状态与最近活动时间。只认运行时写入的 RunState、消息时间与待人请求，绝不以观察时间、观众或进程代替工作证据。
function readState(db, session, agentThing, now, role) {
	let agents;
	let conversations;
	let openRequests;
	try {
		agents = db.one(
			`SELECT run, busy, pending, active, wakeAt, lastMessageAt, answeredAt FROM "${AGENTS}" WHERE session = ? AND agentThing = ?`,
			[session, agentThing],
		);
		conversations = db.one(
			`SELECT run, lastActivityAt, archived FROM "${CONVERSATIONS}" WHERE agentThing = ?`,
			[agentThing],
		);
		openRequests = db.one(
			`SELECT
				(SELECT COUNT(*) FROM "${REQUESTS}" r
					WHERE r.session = ? AND r.closedAt = 0 AND r.removed IS NULL AND (r.expiresAt = 0 OR r.expiresAt > ?)) AS open,
				(SELECT COUNT(*) FROM "${REQUESTS}" r
					JOIN "${REQUEST_ADDRESSEES}" a ON a.request = r.request
					WHERE r.session = ? AND r.closedAt = 0 AND r.removed IS NULL AND (r.expiresAt = 0 OR r.expiresAt > ?)
					AND a.eligible = 1 AND a.closed = 0 AND a.respondedAt IS NULL) AS person`,
			[session, now, session, now],
		);
	} catch {
		fail("隔离实例数据存储结构不符");
	}
	if (agents.length !== 1) fail("会话运行状态缺失");
	const agent = agents[0];
	const main = parseRunState(agent.run);
	if (main === null) fail("运行状态不可识别");
	let working = main.kind === "busy" || (Number.isSafeInteger(agent.busy) && agent.busy > 0);
	let failed = main.kind === "failed";
	let startedAt;
	const noteStart = (run) => {
		const start = isRecord(run.work) ? run.work.startedAt : undefined;
		if (isCount(start)) startedAt = startedAt === undefined ? start : Math.min(startedAt, start);
	};
	if (main.kind === "busy") noteStart(main);
	const activity = [];
	for (const value of [agent.lastMessageAt, agent.answeredAt]) if (isCount(value)) activity.push(value);
	for (const row of conversations) {
		if (row.archived === 1) continue;
		const run = parseRunState(row.run);
		if (run === null) continue;
		if (run.kind === "busy") {
			working = true;
			noteStart(run);
		}
		if (run.kind === "failed") failed = true;
		if (isCount(row.lastActivityAt)) activity.push(row.lastActivityAt);
	}
	// 待决策必须有真实待人依据：请求未关闭且存在未答复的合格收件人；否则（如工具请求）只按等待显示。
	const decision = isCount(openRequests[0]?.person);
	const awaiting = !decision && isCount(openRequests[0]?.open);
	// 没有前台回合，但 Durable 有可执行任务（active）或已排定未来唤醒（wakeAt）：真实等待，不是空闲。
	const scheduled = agent.active === 1 || (isCount(agent.wakeAt) && agent.wakeAt > now);
	const waiting = !working && scheduled;
	const latest = activity.filter((t) => t <= now + SKEW_MS).reduce((max, t) => Math.max(max, t), 0);
	const state = classifyRunState(
		{
			runKind: main.kind,
			working,
			failed,
			startedAt,
			progressAt: latest > 0 ? latest : undefined,
			role,
			decision,
			awaiting,
			waiting,
		},
		now,
	);
	return { state, lastActivity: latest > 0 ? Math.min(latest, now) : undefined };
}

// 仅确认隔离实例本机页面是否在线；不使用登录链接、凭证或外部地址。
async function reachable(port) {
	if (!isPort(port)) return false;
	try {
		const response = await fetch(`http://127.0.0.1:${port}/`, {
			redirect: "error",
			signal: AbortSignal.timeout(HTTP_TIMEOUT_MS),
		});
		if (!response.ok) {
			await response.body?.cancel().catch(() => {});
			return false;
		}
		if (!(response.headers.get("content-type") ?? "").toLowerCase().includes("text/html")) {
			await response.body?.cancel().catch(() => {});
			return false;
		}
		const html = await response.text();
		return html.includes("<title>Pi Roam</title>");
	} catch {
		return false;
	}
}

/** 观测一条登记。返回 { state, lastActivity?, halt?, reason? }；仅确定身份冲突才 halt，瞬时异常只写 unknown 等待重试。 */
export async function observeRun(source, port, entry, now = Date.now(), alive) {
	if (!(alive ?? (await reachable(port)))) return { state: "offline" };
	let db;
	try {
		db = openStore(source);
	} catch {
		return { state: "unknown" };
	}
	try {
		const { agentThing } = readIdentity(db, entry.session);
		return readState(db, entry.session, agentThing, now, entry.role);
	} catch (error) {
		if (error && error.halt === true) return { state: "unknown", halt: true, reason: error.message };
		// SQLite busy、存储暂时不可读或结构不明：只写 unknown，下一轮重试。
		return { state: "unknown" };
	} finally {
		db.close();
	}
}

// 离线时只沿用同一 id/session/workspace 的上一份状态文件里的可验证 lastActivity；身份不符、跨条目或过期数据一律不借。
function previousActivity(statusDir, entry, now) {
	const text = plainFile(join(statusDir, `${entry.id}.json`));
	if (text === null) return undefined;
	const doc = parseJson(text);
	if (!isRecord(doc) || doc.version !== VERSION) return undefined;
	if (doc.id !== entry.id || doc.session !== entry.session || doc.workspace !== entry.workspace) return undefined;
	if (!isCount(doc.lastActivity) || !isCount(doc.observedAt)) return undefined;
	if (doc.lastActivity > doc.observedAt || doc.lastActivity > now) return undefined;
	return doc.lastActivity;
}

function stateFile(entry, port, observed, now, statusDir) {
	const state = STATES.has(observed.state) ? observed.state : "unknown";
	const doc = {
		version: VERSION,
		id: entry.id,
		session: entry.session,
		workspace: entry.workspace,
		port,
		state,
		observedAt: now,
	};
	if (isCount(observed.lastActivity) && observed.lastActivity <= now) doc.lastActivity = observed.lastActivity;
	else if (state === "offline") {
		const carried = previousActivity(statusDir, entry, now);
		if (carried !== undefined) doc.lastActivity = carried;
	}
	return doc;
}

// 写入单条状态文件。目标是目录、链接或不是普通文件时拒绝覆盖，且只让本行失败，绝不写穿到链接目标。
function writeStatus(paths, entry, port, observed, now) {
	const file = join(paths.statusDir, `${entry.id}.json`);
	try {
		const stat = lstatSync(file);
		if (stat.isSymbolicLink() || !stat.isFile()) fail("状态文件不可写");
	} catch (error) {
		if (error && error.safe === true) throw error;
		// 文件尚不存在是正常情况，其余读取错误交给写入阶段统一处理。
	}
	const doc = stateFile(entry, port, observed, now, paths.statusDir);
	try {
		writeJson(file, doc);
	} catch {
		fail("状态文件不可写");
	}
}

function parseInterval(value) {
	if (value === undefined) return DEFAULT_INTERVAL;
	const interval = Number(value);
	if (!Number.isSafeInteger(interval) || interval < MIN_INTERVAL || interval > MAX_INTERVAL)
		fail(`更新间隔需在 ${MIN_INTERVAL} 到 ${MAX_INTERVAL} 毫秒之间`);
	return interval;
}

// 显式本地登记：先核对来源中的真实会话/工作区身份，再写入或更新登记条目与本条初始状态。
export async function registerRun(input) {
	if (!isRecord(input)) fail("缺少参数");
	const scope = scopeOf(input);
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const issue = Number(input.issue);
	if (!Number.isSafeInteger(issue) || issue < 1) fail("issue 格式不符");
	const label = textField(input.label, "label", MAX_LABEL);
	const port = Number(input.port);
	if (!isPort(port)) fail("port 格式不符");
	const entry = runFields({
		id,
		issue,
		label,
		session: input.session,
		workspace: input.workspace,
		role: input.role,
	});
	const data = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	checkOwner(data, scope.owner);
	// 先只读核对来源身份；身份不符绝不登记。
	let db;
	try {
		db = openStore(source);
		readIdentity(db, entry.session);
	} finally {
		db?.close();
	}
	const paths = prepareHome(data);
	const existing = loadRegistry(paths, undefined);
	// 现有非空清单只能在同一作用域、同一端口下追加或更新；不同作用域/端口明确拒绝并保留原记录，避免旧 watcher 串写。
	if (existing !== null && existing.runs.length > 0) {
		const current = scopeOf(existing);
		if (
			current.owner !== scope.owner ||
			current.root !== scope.root ||
			current.botId !== scope.botId ||
			current.projectId !== scope.projectId
		)
			fail("现有登记清单非空，不能更改作用域");
		if (existing.port !== port) fail("现有登记清单非空，不能更换端口");
	}
	for (const row of existing?.runs ?? []) {
		if (row.id === entry.id) {
			if (row.session !== entry.session || row.workspace !== entry.workspace) fail("同 id 的会话身份已变化");
		} else if (row.session === entry.session || row.workspace === entry.workspace) {
			fail("同一会话已登记为其它行");
		}
	}
	const runs = (existing?.runs ?? []).filter((row) => row.id !== entry.id);
	if (runs.length >= MAX_RUNS) fail("登记条目过多");
	runs.push(entry);
	const registry = { version: VERSION, ...scope, port, runs };
	writeJson(paths.registry, registry);
	const now = Date.now();
	const alive = await reachable(port);
	const observed = await observeRun(source, port, entry, now, alive);
	writeStatus(paths, entry, port, observed, now);
	return { entry, state: observed.state };
}

// 显式撤销登记：移除条目并删除对应状态文件；其余条目保留。
export function unregisterRun(input) {
	if (!isRecord(input)) fail("缺少参数");
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const data = canonicalDir(input.data, "数据目录");
	const paths = prepareHome(data);
	const scope =
		input.owner !== undefined || input.root !== undefined || input.botId !== undefined || input.projectId !== undefined
			? scopeOf(input)
			: undefined;
	const existing = loadRegistry(paths, scope);
	if (existing === null) fail("尚无登记清单");
	const runs = existing.runs.filter((row) => row.id !== id);
	if (runs.length === existing.runs.length) fail("登记中没有这一行");
	writeJson(paths.registry, { version: VERSION, ...scopeOf(existing), port: existing.port, runs });
	const file = join(paths.statusDir, `${id}.json`);
	try {
		const stat = lstatSync(file);
		if (stat.isFile() && !stat.isSymbolicLink()) rmSync(file);
	} catch {}
	return { removed: id };
}

function registryOf(input) {
	if (!isRecord(input)) fail("缺少参数");
	const data = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	const paths = prepareHome(data);
	const registry = loadRegistry(paths, undefined);
	return { data, source, paths, registry };
}

// 一次核实模式：重读登记，按当前真实来源刷新每条状态并落盘；不存在或损坏的登记不会凭空创建。
export async function observeOnce(input, { now = () => Date.now() } = {}) {
	const { source, paths, registry } = registryOf(input);
	if (registry === null) return [];
	const results = [];
	// 一轮只探活一次本机端口，避免多会话时串行超时累加。
	const alive = await reachable(registry.port);
	for (const entry of registry.runs) {
		const at = now();
		try {
			const observed = await observeRun(source, registry.port, entry, at, alive);
			writeStatus(paths, entry, registry.port, observed, at);
			results.push({ id: entry.id, issue: entry.issue, state: observed.state, halted: !!observed.halt });
		} catch {
			// 逐行故障隔离：单行状态文件不可写等失败不影响同一清单的其它行继续刷新。
			results.push({ id: entry.id, issue: entry.issue, state: "unknown", halted: false, error: "本行刷新失败" });
		}
	}
	return results;
}

const sleep = (ms, signal) =>
	new Promise((done) => {
		if (signal?.aborted) return done();
		const timer = setTimeout(done, ms);
		signal?.addEventListener(
			"abort",
			() => {
				clearTimeout(timer);
				done();
			},
			{ once: true },
		);
	});

/** 只读常驻观察：按固定间隔重读登记并刷新状态。身份冲突的行写 unknown 后停止刷新，其余行继续。 */
export async function watchRuns(input, { signal, announce = () => {} } = {}) {
	const interval = parseInterval(input?.interval);
	const halted = new Set();
	let pinned;
	for (;;) {
		if (signal?.aborted) return;
		const { source, paths, registry } = registryOf(input);
		if (registry === null) fail("尚无登记清单");
		// 旧 watcher 只能写启动时同一作用域与端口；清单被换作用域/端口后立即停止，绝不串写旧文件。
		const mark = `${registry.owner}\n${registry.root}\n${registry.botId}\n${registry.projectId}\n${registry.port}`;
		if (pinned === undefined) pinned = mark;
		else if (pinned !== mark) fail("登记清单作用域或端口已变化，停止观察");
		const live = new Set(registry.runs.map((row) => row.id));
		for (const id of [...halted]) if (!live.has(id)) halted.delete(id);
		const alive = await reachable(registry.port);
		for (const entry of registry.runs) {
			if (halted.has(entry.id)) continue;
			const at = Date.now();
			try {
				const observed = await observeRun(source, registry.port, entry, at, alive);
				writeStatus(paths, entry, registry.port, observed, at);
				if (observed.halt) {
					halted.add(entry.id);
					announce(`${entry.id} ${observed.state} ${observed.reason ? "身份冲突" : ""}`.trim());
				} else announce(`${entry.id} ${observed.state}`);
			} catch {
				// 逐行隔离：本行写入失败只报告错误，不永久跳过，下一轮重试，其它行照常刷新。
				announce(`${entry.id} error`);
			}
		}
		await sleep(interval, signal);
	}
}

const FLAGS = new Set([
	"data",
	"source",
	"port",
	"owner",
	"root",
	"botId",
	"projectId",
	"id",
	"issue",
	"label",
	"session",
	"workspace",
	"role",
	"interval",
	"json",
]);

function parseArgs(argv) {
	const [command, ...rest] = argv;
	const options = {};
	for (let i = 0; i < rest.length; i++) {
		const token = rest[i];
		if (!token.startsWith("--")) fail("参数格式不符");
		const name = token.slice(2);
		if (!FLAGS.has(name)) fail("未知参数");
		if (name === "json") {
			options.json = true;
			continue;
		}
		if (i + 1 >= rest.length) fail("参数缺少取值");
		if (options[name] !== undefined) fail("参数重复");
		options[name] = rest[++i];
	}
	return { command, options };
}

export async function main(argv) {
	const { command, options } = parseArgs(argv);
	if (command === "register") {
		const result = await registerRun(options);
		console.log(`${result.entry.id} ${result.state}`);
		return 0;
	}
	if (command === "unregister") {
		const result = unregisterRun(options);
		console.log(`removed ${result.removed}`);
		return 0;
	}
	if (command === "once") {
		const results = await observeOnce(options);
		if (options.json) console.log(JSON.stringify(results));
		else for (const row of results) console.log(`${row.id} ${row.state}${row.error ? " error" : ""}`);
		return 0;
	}
	if (command === "watch") {
		const controller = new AbortController();
		const stop = () => controller.abort();
		process.once("SIGINT", stop);
		process.once("SIGTERM", stop);
		try {
			await watchRuns({ ...options }, { signal: controller.signal, announce: (line) => console.log(line) });
		} finally {
			process.off("SIGINT", stop);
			process.off("SIGTERM", stop);
		}
		return 0;
	}
	fail("未知命令");
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
	main(process.argv.slice(2)).then(
		(code) => {
			process.exitCode = code;
		},
		(error) => {
			// 只输出已知的安全原因；文件系统等底层异常可能带本机路径，统一折叠为通用失败。
			const message = error && error.safe === true ? error.message : "操作失败";
			console.error(`isolated-runs: ${message}`);
			process.exitCode = 1;
		},
	);
}

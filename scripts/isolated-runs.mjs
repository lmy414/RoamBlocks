#!/usr/bin/env node
// 隔离 Pi 实例的真实会话状态采集与显式登记工具（#17 状态生产者）。
//
// 只读来源（固定 Pi Roam 1.11.0，基线 12f0e1a）：
// - 官方本地只读 `pi-roam --dir <source> status`（dist/main.js status()，经 <source>/server.sock 与 runtime 自己的本地通道
//   取得 running/port/data directory/started；不启动服务、不写源目录、不读聊天，脚本不直接读任何凭证文件）。
//   每轮调用一次，只在 data directory 与 --source 一致且 port 与登记端口一致时认定 running；官方明确停机（not running）记 offline；
//   端口冲突、来源不符或无法核实记 unknown（不可打开），不再用网页标题作证明。
// - 隔离实例 Pi 数据目录下 server/store.sqlite，以 node:sqlite 只读打开以下官方运行时可读字段：
//   "pi.sessions.store:pi.sessions.agents"        run/busy/lastMessageAt/answeredAt（dist/plugins/sessions/tables.js Agents）
//   "pi.sessions.store:pi.sessions.conversations" run/lastActivityAt/archived（同上 Conversations）
//   "pi.things.store:pi.things.workspaces"        kind/parent/private/archived（会话工作区身份）
//   "pi.things.store:pi.things.requests" / request-addressees（待人请求及收件人）
// 写入目标：Home 对应 Pi 数据目录（--data）下固定位置，与 plugins/roamblocks-home/isolated-runs.ts 的读者逐项对齐：
//   roamblocks/isolated-runs.json                 显式登记清单 {version:1,owner,root,botId,projectId,port,runs:[{id,issue,label,session,workspace,role?}]}
//                                                 role 为可选显式角色（develop|verify|review），读者只读既有字段，不受影响
//   roamblocks/isolated-runs/<id>.json            每条状态 {version:1,id,session,workspace,port,state,lastActivity?,observedAt}
// 不写任何登录凭证、聊天内容或目录；不猜标题、Issue 或目录推断身份；官方停机写 offline（若源仍能核实同一会话，保留其真实过往活动），
// 端口冲突或无法核实写 unknown，身份冲突写 unknown 并停止刷新。
//
// 用法：
//   node scripts/isolated-runs.mjs register   --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> --port <n>
//        --owner <id> --root <路径> --botId <id> --projectId <id> --id <key> --issue <n> --label <文本>
//        --session <uuid> --workspace <uuid> [--role develop|verify|review] [--pi-cli <pi-roam.js 入口>]
//   node scripts/isolated-runs.mjs unregister --data <Home Pi 数据目录> --id <key> [作用域参数须与登记一致]
//   node scripts/isolated-runs.mjs once       --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--pi-cli <入口>] [--json]
//   node scripts/isolated-runs.mjs watch      --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--pi-cli <入口>] [--interval <毫秒>]
// --pi-cli 缺省时按仓库内受信安装的官方入口自动解析；解析不到或无法核实按 unknown，不静默回退网页探活。

import { execFile } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, lstatSync, mkdirSync, readFileSync, realpathSync, renameSync, rmSync, statSync, writeFileSync } from "node:fs";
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
const PI_STATUS_TIMEOUT_MS = 4_000;
const PI_STATUS_MAX_OUTPUT = 32 * 1024;
const REPO_ROOT = resolve(import.meta.dirname, "..");
// 优先用启动器实际使用的官方安装，其次仓库依赖中的官方包；只取已存在的 pi-roam.js 入口。
const PI_CLI_CANDIDATES = [
	".local/roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js",
	"plugins/roamblocks-home/node_modules/@earendil-works/pi-roam/dist/pi-roam.js",
	"plugins/roamblocks-starter/node_modules/@earendil-works/pi-roam/dist/pi-roam.js",
];
const PI_CLI_STATUS_FIELDS = "data directory|port|pid|supervisor|workers|version|started|failed starts|failing";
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

// 解析本机官方 Pi CLI 入口：显式给出时严格校验为已存在的普通文件，否则按受信安装位置自动查找；不打印路径。
function resolvePiCli(explicit) {
	if (explicit !== undefined) {
		if (typeof explicit !== "string" || !explicit || !isAbsolute(explicit) || /^[/\\]{2}/.test(explicit))
			fail("Pi CLI 入口不可用");
		let real;
		try {
			real = realpathSync(resolve(explicit));
			if (!statSync(real).isFile()) fail("Pi CLI 入口不可用");
		} catch {
			fail("Pi CLI 入口不可用");
		}
		return real;
	}
	for (const relative of PI_CLI_CANDIDATES) {
		try {
			const real = realpathSync(join(REPO_ROOT, relative));
			if (statSync(real).isFile()) return real;
		} catch {}
	}
	return null;
}

// 以无 shell、限时、限输出、隐藏控制台的方式只读查询官方 status；不启动服务，不写入源目录，不传任何密钥。
function runPiStatus(cli, source) {
	return new Promise((done) => {
		execFile(
			process.execPath,
			[cli, "--dir", source, "status"],
			{
				windowsHide: true,
				timeout: PI_STATUS_TIMEOUT_MS,
				maxBuffer: PI_STATUS_MAX_OUTPUT,
				encoding: "utf8",
				env: process.env,
			},
			(error, stdout) => {
				done({ error, stdout: typeof stdout === "string" ? stdout : "" });
			},
		);
	});
}

function sameDirectory(a, b) {
	const strip = (value) => {
		const clean = resolve(value).replace(/[\\/]+$/, "");
		return process.platform === "win32" ? clean.toLowerCase() : clean;
	};
	try {
		return strip(a) === strip(b);
	} catch {
		return false;
	}
}

// 解析 `pi-roam --dir <source> status` 的文本输出；只认官方状态词与字段，并逐项核对来源目录与端口。
export function parseInstanceStatus(stdout, source, port) {
	const lines = String(stdout)
		.split(/\r?\n/)
		.map((line) => line.trimEnd())
		.filter((line) => line.trim().length > 0);
	if (lines.length === 0) return { status: "unverified" };
	const first = lines[0].trim();
	const runningLine = first === "running" || /^running\s{2,}/.test(first);
	if (!runningLine) {
		// 官方明确未在运行或启动中：按离线；其余状态（无法应答、证明失败、未知）不能核实。
		if (first === "not running" || first === "stopped" || first === "starting") return { status: "stopped" };
		return { status: "unverified" };
	}
	const fields = {};
	const fieldLine = new RegExp(`^ {2}(${PI_CLI_STATUS_FIELDS}) {2,}(.*)$`);
	for (const line of lines.slice(1)) {
		const match = fieldLine.exec(line);
		if (match) fields[match[1]] = match[2].trim();
	}
	if (Object.keys(fields).length === 0) {
		// 兼容字段与 running 同处一行（字段间以两个以上空格分隔）的输出。
		const rest = lines.join(" ").replace(/^\s*running\s+/, "");
		const inline = new RegExp(`(${PI_CLI_STATUS_FIELDS})\\s{2,}(.*?)(?=\\s{2,}(?:${PI_CLI_STATUS_FIELDS})\\s{2,}|$)`, "g");
		for (const match of rest.matchAll(inline)) fields[match[1]] = match[2].trim();
	}
	const reportedDir = fields["data directory"];
	const reportedPort = fields.port;
	if (!reportedDir || !reportedPort || !/^[1-9]\d{0,4}$/.test(reportedPort)) return { status: "unverified" };
	if (Number(reportedPort) !== port || !sameDirectory(reportedDir, source)) return { status: "unverified" };
	return { status: "running" };
}

async function verifyWithCli(cli, source, port) {
	if (!isPort(port)) return { status: "unverified" };
	const { error, stdout } = await runPiStatus(cli, source);
	if (error && (error.killed || error.signal || typeof error.code === "string")) return { status: "unverified" };
	if (error && error.code !== 1 && stdout.length === 0) return { status: "unverified" };
	return parseInstanceStatus(stdout, source, port);
}

/** 核对 --source 与登记端口是否属于同一隔离实例。只认官方 status；running 需来源目录与端口都吻合。 */
export async function verifyInstance(source, port, { piCli } = {}) {
	const dir = canonicalDir(source, "隔离实例数据目录");
	const cli = resolvePiCli(piCli);
	if (cli === null) return { status: "unverified" };
	try {
		return await verifyWithCli(cli, dir, port);
	} catch {
		return { status: "unverified" };
	}
}

function normalizeProbe(result) {
	if (!isRecord(result)) return { status: "unverified" };
	if (result.status === "running" || result.status === "stopped" || result.status === "unverified") return result;
	return { status: "unverified" };
}

function probeFor(options, piCliFlag) {
	if (typeof options?.probe === "function") return options.probe;
	const cli = resolvePiCli(options?.piCli ?? piCliFlag);
	return cli === null
		? async () => ({ status: "unverified" })
		: async (source, port) => {
				try {
					return await verifyWithCli(cli, source, port);
				} catch {
					return { status: "unverified" };
				}
			};
}

async function runProbe(probe, source, port) {
	try {
		return normalizeProbe(await probe(source, port));
	} catch {
		return { status: "unverified" };
	}
}

// 从运行时存储读取同一会话的可验证最近活动时间（≤ 当前观察时间）；不把观察时间当活动。
function readActivity(db, session, agentThing, now) {
	let agents;
	let conversations;
	try {
		agents = db.one(`SELECT lastMessageAt, answeredAt FROM "${AGENTS}" WHERE session = ? AND agentThing = ?`, [
			session,
			agentThing,
		]);
		conversations = db.one(`SELECT lastActivityAt, archived FROM "${CONVERSATIONS}" WHERE agentThing = ?`, [
			agentThing,
		]);
	} catch {
		fail("隔离实例数据存储结构不符");
	}
	if (agents.length !== 1) fail("会话运行状态缺失");
	const activity = [];
	for (const value of [agents[0].lastMessageAt, agents[0].answeredAt]) if (isCount(value)) activity.push(value);
	for (const row of conversations) {
		if (row.archived === 1) continue;
		if (isCount(row.lastActivityAt)) activity.push(row.lastActivityAt);
	}
	const latest = activity.filter((t) => t <= now + SKEW_MS).reduce((max, t) => Math.max(max, t), 0);
	return latest > 0 ? Math.min(latest, now) : undefined;
}

// 官方明确停机：不显示任何进行中状态；若源存储仍可核实同一会话身份，保留其真实过往活动，不补造。
function readStoppedState(source, entry, now) {
	let db;
	try {
		db = openStore(source);
	} catch {
		return { state: "offline" };
	}
	try {
		const { agentThing } = readIdentity(db, entry.session);
		const lastActivity = readActivity(db, entry.session, agentThing, now);
		return lastActivity === undefined ? { state: "offline" } : { state: "offline", lastActivity };
	} catch (error) {
		if (error && error.halt === true) return { state: "unknown", halt: true, reason: error.message };
		// 源存储暂时不可读：仍按离线，上一份同身份状态文件里的活动由 stateFile 保留。
		return { state: "offline" };
	} finally {
		db.close();
	}
}

/** 观测一条登记。返回 { state, lastActivity?, halt?, reason? }；仅确定身份冲突才 halt，瞬时异常只写 unknown 等待重试。 */
export async function observeRun(source, port, entry, now = Date.now(), instance) {
	const verification = instance === undefined ? await verifyInstance(source, port) : normalizeProbe(instance);
	if (verification.status === "unverified") return { state: "unknown" };
	if (verification.status === "stopped") return readStoppedState(source, entry, now);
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
export async function registerRun(input, { probe, piCli } = {}) {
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
	const instance = await runProbe(probeFor({ probe, piCli }, input.piCli), source, port);
	const observed = await observeRun(source, port, entry, now, instance);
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
export async function observeOnce(input, { now = () => Date.now(), probe, piCli } = {}) {
	const { source, paths, registry } = registryOf(input);
	if (registry === null) return [];
	const results = [];
	// 一轮只核对实例一次，避免多会话时串行超时累加；结果供本轮各行共用。
	const instance = await runProbe(probeFor({ probe, piCli }, input.piCli), source, registry.port);
	for (const entry of registry.runs) {
		const at = now();
		try {
			const observed = await observeRun(source, registry.port, entry, at, instance);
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
export async function watchRuns(input, { signal, announce = () => {}, probe, piCli } = {}) {
	const interval = parseInterval(input?.interval);
	const halted = new Set();
	const roundProbe = probeFor({ probe, piCli }, input?.piCli);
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
		const instance = await runProbe(roundProbe, source, registry.port);
		for (const entry of registry.runs) {
			if (halted.has(entry.id)) continue;
			const at = Date.now();
			try {
				const observed = await observeRun(source, registry.port, entry, at, instance);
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
	"pi-cli",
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
	const piCli = options["pi-cli"];
	if (command === "register") {
		// 显式 CLI 入口先校验，再开始登记。
		if (piCli !== undefined) resolvePiCli(piCli);
		const result = await registerRun(options, { piCli });
		console.log(`${result.entry.id} ${result.state}`);
		return 0;
	}
	if (command === "unregister") {
		const result = unregisterRun(options);
		console.log(`removed ${result.removed}`);
		return 0;
	}
	if (command === "once") {
		if (piCli !== undefined) resolvePiCli(piCli);
		const results = await observeOnce(options, { piCli });
		if (options.json) console.log(JSON.stringify(results));
		else for (const row of results) console.log(`${row.id} ${row.state}${row.error ? " error" : ""}`);
		return 0;
	}
	if (command === "watch") {
		if (piCli !== undefined) resolvePiCli(piCli);
		const controller = new AbortController();
		const stop = () => controller.abort();
		process.once("SIGINT", stop);
		process.once("SIGTERM", stop);
		try {
			await watchRuns({ ...options }, { signal: controller.signal, announce: (line) => console.log(line), piCli });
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

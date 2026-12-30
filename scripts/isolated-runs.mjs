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
//   roamblocks/isolated-instances/<端口>.json     第二台及以后的实例各一份，形状同上、端口各自独立；原清单非空时新端口只写这里，
//                                                 原清单一个字节都不改，正在运行的旧观察器与 0.3.13 阅读端都不受影响
//   roamblocks/isolated-runs/<id>.json            每条状态 {version:1,id,session,workspace,port,state,lastActivity?,observedAt}
// 不写任何登录凭证、聊天内容或目录；不猜标题、Issue 或目录推断身份；官方停机写 offline（若源仍能核实同一会话，保留其真实过往活动），
// 端口冲突或无法核实写 unknown，身份冲突写 unknown 并停止刷新。
//
// 用法：
//   node scripts/isolated-runs.mjs register   --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> --port <n>
//        --owner <id> --root <路径> --botId <id> --projectId <id> --id <key> --issue <n> --label <文本>
//        --session <uuid> --workspace <uuid> [--role develop|verify|review] [--pi-cli <pi-roam.js 入口>]
//   node scripts/isolated-runs.mjs unregister --data <Home Pi 数据目录> --id <key> [作用域参数须与登记一致]
//   node scripts/isolated-runs.mjs accept     --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> --id <key> --receipt <本机合并回执.json> [--pi-cli <入口>]
//   node scripts/isolated-runs.mjs accept     --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> --id <key> --integration-receipt <集成 PR 回执.json>
//        --branch <任务分支> --head <任务头提交> [--pi-cli <入口>]
//   node scripts/isolated-runs.mjs once       --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--port <n>] [--pi-cli <入口>] [--json]
//   node scripts/isolated-runs.mjs watch      --data <Home Pi 数据目录> --source <隔离 Pi 数据目录> [--port <n>] [--pi-cli <入口>] [--interval <毫秒>]
// once/watch 缺省仍只刷新原清单（原行为不变）；给出 --port 时刷新该端口对应的那一份清单。
// --pi-cli 缺省时按仓库内受信安装的官方入口自动解析；解析不到或无法核实按 unknown，不静默回退网页探活。
// accept（#33）：实例在运行、会话身份可核、本机合并回执逐项吻合时，把验收写进 roamblocks/isolated-acceptance/<key>.json；
// 回收见 scripts/isolated-retire.mjs 与 docs/隔离会话回收.md。

import { execFile } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, lstatSync, mkdirSync, readdirSync, readFileSync, realpathSync, renameSync, rmSync, statSync, writeFileSync } from "node:fs";
import { basename, isAbsolute, join, resolve } from "node:path";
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
/** 验收记录目录（#33）：与状态文件分开存放，读者只读状态目录，互不影响。 */
export const ACCEPT_DIR = "isolated-acceptance";
/**
 * 第二台及以后的隔离实例各用一份清单，按端口命名。第一份清单 isolated-runs.json 保持单实例形状不变，
 * 正在运行的旧观察器和 0.3.13 阅读端都继续可读；新端口不再改写它，而是另写一份。
 */
const INSTANCES_DIR = "isolated-instances";
/** 实例清单份数上限：与阅读端 plugins/roamblocks-home/isolated-runs.ts 的 MAX_INSTANCES 一致。 */
const MAX_INSTANCES = 16;
/** 只认「端口.json」：没有点、斜杠或反斜杠，天然排除 .. 与任何链接。 */
const INSTANCE_FILE = /^([1-9]\d{0,4})\.json$/;
/**
 * 撤销凭据目录：每撤销一条登记就落一份 <登记键>.json。撤销先落凭据再改清单，
 * 因此任何把旧清单写回来的进程都无法恢复已撤销的任务；阅读端与心跳都按凭据压制。
 */
const REVOKED_DIR = "isolated-revoked";
/** 撤销凭据份数上限：与阅读端 plugins/roamblocks-home/isolated-runs.ts 的 MAX_REVOKED 一致。 */
const MAX_REVOKED = 256;
/** 清单写锁：登记、撤销与清单删除共用同一把排他锁；心跳不取锁。 */
const LOCK_FILE = "isolated-runs.lock";
/** 持锁进程已退出或锁超过这个时间没动就接管，避免进程中断后永久卡死。 */
const LOCK_STALE_MS = 60_000;

/** 隔离实例运行时存储里本脚本与回收脚本共用的官方表名（只读查询用）。 */
export const AGENTS = "pi.sessions.store:pi.sessions.agents";
export const CONVERSATIONS = "pi.sessions.store:pi.sessions.conversations";
export const SETTINGS = "pi.sessions.store:pi.sessions.settings";
export const WORKSPACES = "pi.things.store:pi.things.workspaces";
export const REQUESTS = "pi.things.store:pi.things.requests";
export const REQUEST_ADDRESSEES = "pi.things.store:pi.things.request-addressees";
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

/** 争锁失败：带稳定错误码 LOCK_CONTENTION，外部可据此区分「可重试的争锁」与其它失败。 */
function contention(message) {
	const error = new Error(message);
	error.safe = true;
	error.code = "LOCK_CONTENTION";
	throw error;
}

// 规范绝对路径：读者会拒绝 realpath 不一致的文件，因此写入前要求目录本身是规范真实路径。
export function canonicalDir(dir, label) {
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

export function plainFile(path) {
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

// Home 数据目录：确保 roamblocks 与其下的状态目录、实例清单目录都是真实目录（拒绝符号链接或越界路径）。
export function prepareHome(data) {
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
	const instancesDir = join(dir, INSTANCES_DIR);
	if (existsSync(instancesDir)) {
		if (!realDirectory(instancesDir)) fail("isolated-instances 不是普通目录");
	} else {
		mkdirSync(instancesDir, { mode: 0o700 });
	}
	return {
		home,
		registry: join(dir, REGISTRY),
		statusDir,
		instancesDir,
		revokedDir: join(dir, REVOKED_DIR),
		lockFile: join(dir, LOCK_FILE),
	};
}

// 与 Home 已记录的 owner 交叉核对；存在记录而不一致时拒绝写入，避免替别的授权写入。
export function checkOwner(data, owner) {
	const file = join(data, "roamblocks", "owner.json");
	if (!existsSync(file)) return;
	const doc = parseJson(plainFile(file) ?? "");
	if (!isRecord(doc) || typeof doc.owner !== "string" || doc.owner !== owner) fail("与当前 owner 不符");
}

export function writeJson(file, value) {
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

/**
 * 读取并严格校验一份登记清单（与读者同规则）；不存在返回 null，损坏即拒绝。
 * scope 给出时要求作用域逐项相等；port 给出时要求清单端口与文件名一致。
 */
function readManifest(file, { scope, port } = {}) {
	const text = plainFile(file);
	if (text === null) {
		if (existsSync(file)) fail("登记清单不可读");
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
	if (port !== undefined && doc.port !== port) fail("登记清单端口与本次不符");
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

/**
 * 兼容旧调用与并行的回收脚本（#33）：原清单的读取与作用域核对，语义与 0.3.13 完全一致。
 * 多实例登记、撤销与观察走 readManifest / listManifests，不再依赖这一份。
 */
export function loadRegistry(paths, scope) {
	return readManifest(paths.registry, { scope });
}

/** 某端口的实例清单路径。 */
function instanceFile(paths, port) {
	return join(paths.instancesDir, `${port}.json`);
}

/** 列出已存在的实例清单文件名（只认「端口.json」，端口非法与超上限的不看）。 */
function instanceNames(paths) {
	if (!realDirectory(paths.instancesDir)) return [];
	let names;
	try {
		names = readdirSync(paths.instancesDir);
	} catch {
		return [];
	}
	const files = [];
	for (const name of [...names].sort()) {
		const match = INSTANCE_FILE.exec(name);
		if (!match) continue;
		if (!isPort(Number(match[1]))) continue;
		if (files.length >= MAX_INSTANCES) break;
		files.push(name);
	}
	return files;
}

/**
 * 读出全部清单：原清单在前，实例清单按文件名排序在后。
 * 任何一份损坏都拒绝（无法确认全局唯一性时绝不写入），并给出可重试的原因。
 */
function listManifests(paths) {
	const all = [{ kind: "legacy", file: paths.registry, doc: readManifest(paths.registry) }];
	for (const name of instanceNames(paths)) {
		const file = join(paths.instancesDir, name);
		all.push({ kind: "instance", file, doc: readManifest(file, { port: Number(name.slice(0, -5)) }) });
	}
	return all;
}

/** 登记键按小写比较：Windows 下 dev33 与 DEV33 共用同一个状态文件，必须视为同一行。 */
const sameId = (a, b) => a.toLowerCase() === b.toLowerCase();
/** 作用域逐项相等。 */
const sameScope = (a, b) => a.owner === b.owner && a.root === b.root && a.botId === b.botId && a.projectId === b.projectId;

/** 撤销凭据目录；不存在即没有凭据。 */
function revokedDir(paths) {
	return paths.revokedDir;
}

/** 进程是否还在：用于判断持锁进程是否已中断。 */
function alive(pid) {
	if (!Number.isSafeInteger(pid) || pid <= 0) return false;
	try {
		process.kill(pid, 0);
		return true;
	} catch (error) {
		return error?.code === "EPERM";
	}
}

function readLock(file) {
	const doc = parseJson(plainFile(file) ?? "");
	if (!isRecord(doc)) return null;
	return { pid: doc.pid, token: doc.token, at: doc.at };
}

/**
 * 清单写锁：登记、撤销与清单删除共用同一把排他锁，锁内重读清单后再写，不会把别人的新登记写丢。
 * 争锁立即失败并提示重试，绝不等待：同步子进程不会等死，冲突的两个调用不必都成功。
 * 持锁进程已退出或锁超过 LOCK_STALE_MS 没动就接管，避免进程中断后永久卡死。
 */
function acquireLock(paths) {
	const file = paths.lockFile;
	const token = randomBytes(16).toString("hex");
	for (let attempt = 0; attempt < 4; attempt++) {
		try {
			writeFileSync(file, JSON.stringify({ pid: process.pid, token, at: Date.now() }), { flag: "wx", mode: 0o600 });
			return token;
		} catch (error) {
			if (error?.code !== "EEXIST") fail("登记锁不可用");
		}
		const held = readLock(file);
		const stale = held === null || !alive(held.pid) || Date.now() - (isCount(held.at) ? held.at : 0) > LOCK_STALE_MS;
		if (!stale) contention("另一进程正在登记或撤销，请稍后重试");
		try {
			rmSync(file, { force: true });
		} catch {}
	}
	fail("登记锁不可用");
}

/** 只释放自己拿到的锁：令牌不符说明锁已被接管，不能删别人的。 */
function releaseLock(paths, token) {
	const held = readLock(paths.lockFile);
	if (held === null || held.token !== token) return;
	try {
		rmSync(paths.lockFile, { force: true });
	} catch {}
}

/**
 * 撤销凭据索引：登记键与已撤销会话各一份，另记内容是否可读。
 * - 登记键按文件名判定（文件名合法即视为已撤销），内容损坏也照样压制；
 * - 会话按凭据内容判定，用于防止「换个登记键把已撤销的会话复活」；
 * - 只要有一份凭据读不到内容，corrupt 即为真：自动登记无法确认是否已撤销，必须拒绝。
 */
function revokedIndex(paths) {
	const dir = revokedDir(paths);
	const index = { ids: new Map(), sessions: new Map(), corrupt: false, count: 0 };
	if (!realDirectory(dir)) return index;
	let names;
	try {
		names = readdirSync(dir);
	} catch {
		return index;
	}
	for (const name of [...names].sort()) {
		if (!name.endsWith(".json")) continue;
		const id = name.slice(0, -5);
		if (!ID.test(id)) continue;
		index.count++;
		const doc = parseJson(plainFile(join(dir, name)) ?? "");
		const ok =
			isRecord(doc) &&
			doc.version === VERSION &&
			doc.id === id &&
			isCount(doc.revokedAt) &&
			typeof doc.session === "string" &&
			UUID.test(doc.session) &&
			typeof doc.workspace === "string" &&
			UUID.test(doc.workspace) &&
			doc.session === doc.workspace;
		if (!ok) {
			index.corrupt = true;
			index.ids.set(id.toLowerCase(), { revokedAt: null, clearable: false, session: null });
			continue;
		}
		index.ids.set(id.toLowerCase(), {
			revokedAt: doc.revokedAt,
			clearable: true,
			session: doc.session,
			port: doc.port,
			scope: { owner: doc.owner, root: doc.root, botId: doc.botId, projectId: doc.projectId },
		});
		index.sessions.set(doc.session.toLowerCase(), { id, revokedAt: doc.revokedAt });
	}
	return index;
}

/** 写一份撤销凭据。凭据先落盘，之后才改清单：任何把旧清单写回来的进程都无法恢复这一行。 */
function writeRevocation(paths, row, port, scope, now) {
	const dir = revokedDir(paths);
	if (existsSync(dir)) {
		if (!realDirectory(dir)) fail("isolated-revoked 不是普通目录");
	} else {
		mkdirSync(dir, { mode: 0o700 });
	}
	if (revokedIndex(paths).count >= MAX_REVOKED) fail("撤销凭据过多，请先清理旧的撤销凭据");
	const doc = {
		version: VERSION,
		id: row.id,
		issue: row.issue,
		port,
		session: row.session,
		workspace: row.workspace,
		owner: scope.owner,
		root: scope.root,
		botId: scope.botId,
		projectId: scope.projectId,
		revokedAt: now,
		receipt: randomBytes(16).toString("hex"),
	};
	writeJson(join(dir, `${row.id}.json`), doc);
	return doc;
}

/** 显式重新登记后清除该键的凭据（含大小写变体）；只有登记成功写入清单后才调用。 */
function clearRevocation(paths, id) {
	const dir = revokedDir(paths);
	if (!realDirectory(dir)) return;
	let names;
	try {
		names = readdirSync(dir);
	} catch {
		return;
	}
	for (const name of names) {
		if (!name.endsWith(".json")) continue;
		if (!sameId(name.slice(0, -5), id)) continue;
		try {
			rmSync(join(dir, name), { force: true });
		} catch {}
	}
}

/**
 * 供外部核对的撤销凭据：只返回内容逐项合法、文件名与内容一致的凭据。
 * 两次轮询之间完成登记又撤销的行在这里留有记录，不会因为清单里没有它就无从判断。
 */
export function revokedRuns(data, scope) {
	const home = canonicalDir(data, "数据目录");
	const dir = join(home, "roamblocks", REVOKED_DIR);
	if (!realDirectory(dir)) return [];
	let names;
	try {
		names = readdirSync(dir);
	} catch {
		return [];
	}
	const rows = [];
	for (const name of [...names].sort()) {
		if (!name.endsWith(".json")) continue;
		const id = name.slice(0, -5);
		if (!ID.test(id)) continue;
		const doc = parseJson(plainFile(join(dir, name)) ?? "");
		if (!isRecord(doc) || doc.version !== VERSION || doc.id !== id) continue;
		if (!isCount(doc.issue) || !isPort(doc.port)) continue;
		if (typeof doc.session !== "string" || !UUID.test(doc.session)) continue;
		if (typeof doc.workspace !== "string" || !UUID.test(doc.workspace)) continue;
		if (!isCount(doc.revokedAt) || typeof doc.receipt !== "string" || doc.receipt.length < 16) continue;
		if (scope !== undefined) {
			const current = { owner: doc.owner, root: doc.root, botId: doc.botId, projectId: doc.projectId };
			if (!isRecord(current) || !["owner", "root", "botId", "projectId"].every((k) => current[k] === scope[k]))
				continue;
		}
		rows.push({
			id: doc.id,
			issue: doc.issue,
			port: doc.port,
			session: doc.session,
			workspace: doc.workspace,
			revokedAt: doc.revokedAt,
			receipt: doc.receipt,
		});
	}
	return rows;
}

// 只读打开隔离 Pi 的官方数据存储；只查询会话运行状态与工作区身份所需的列，不读取消息正文或凭据。
export function openStore(source) {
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

export function parseRunState(value) {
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

/**
 * 正式安装包的官方依赖位置：包根必须是 `rb-releases/<版本>`，同级有 `manifest.json`（发布清单），
 * 依赖联接在上一级 `rb-releases/node_modules`。只认这一级，不向任意上级目录扩大。
 */
function releasedModules(root) {
	const parent = resolve(root, "..");
	if (basename(parent) !== "rb-releases") return null;
	try {
		const manifest = lstatSync(join(root, "manifest.json"));
		if (!manifest.isFile() || manifest.isSymbolicLink()) return null;
	} catch {
		return null;
	}
	return join(parent, "node_modules", "@earendil-works", "pi-roam", "dist", "pi-roam.js");
}

// 解析本机官方 Pi CLI 入口：显式给出时严格校验为已存在的普通文件，否则按受信安装位置自动查找；不打印路径。
// `root` 缺省为本脚本所在仓库或正式包的根目录，仅供测试指向临时布局。
export function resolvePiCli(explicit, root = REPO_ROOT) {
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
			const real = realpathSync(join(root, relative));
			if (statSync(real).isFile()) return real;
		} catch {}
	}
	const released = releasedModules(root);
	if (released !== null) {
		try {
			const real = realpathSync(released);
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
	// 已撤销的登记键或会话不再写状态文件：心跳不得把撤销过的任务写回可打开状态。
	const revoked = revokedIndex(paths);
	if (revoked.corrupt || revoked.ids.has(entry.id.toLowerCase()) || revoked.sessions.has(entry.session.toLowerCase()))
		fail("本行已撤销");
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
//
// 多实例规则（每条都可重试，失败时不写任何文件）：
// - 端口已有对应清单（原清单或实例清单）时，只在该清单内追加或更新，作用域不可改；
// - 端口没有对应清单时：原清单为空或不存在就写原清单（原行为不变）；原清单非空就另写一份
//   isolated-instances/<端口>.json，原清单一个字节都不改，正在运行的旧观察器不受影响；
// - 登记键、会话与工作区在全部清单之间全局唯一：同一登记键重复登记是原地更新，不会出现第二行；
//   登记键已属于另一台实例时拒绝，先撤销再登记。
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
	const startedAt = Date.now();
	// 自动登记是默认模式：永远不清撤销凭据。只有显式 revive 才是人工重新登记。
	const revive = input.revive === true;
	const token = acquireLock(paths);
	try {
		for (let attempt = 0; attempt < 3; attempt++) {
			// 锁内核对撤销凭据：登记键与会话都要查，防止换个登记键把已撤销的会话复活。
			const revoked = revokedIndex(paths);
			if (revoked.corrupt) fail("撤销凭据不可读，无法确认是否已撤销");
			const byId = revoked.ids.get(entry.id.toLowerCase());
			const bySession = revoked.sessions.get(entry.session.toLowerCase());
			if (byId !== undefined || bySession !== undefined) {
				if (!revive) fail("该登记键或会话已撤销，自动登记不会恢复已撤销的任务");
				if (byId === undefined || !byId.clearable) fail("撤销凭据不可读，无法确认是否已撤销");
				if (bySession !== undefined && !sameId(bySession.id, entry.id))
					fail("该会话已由另一登记键撤销，不能换名恢复");
				// 人工恢复只允许原身份：凭据里的会话必须与本次登记的会话一致。
				if (byId.session !== entry.session) fail("撤销凭据与会话身份不符，人工恢复只允许原身份");
				if (byId.revokedAt > startedAt) fail("该登记键在本次登记期间被撤销，请重试");
			}
			const all = listManifests(paths);
			const legacy = all[0].doc;
			const same = all.find((item) => item.doc !== null && item.doc.port === port);
			let target = same;
			if (target === undefined) {
				// 原清单一旦存在（哪怕已撤销到空），主端口归属就不变：其它端口只写自己的实例清单。
				if (legacy !== null) {
					if (all.length - 1 >= MAX_INSTANCES) fail("实例清单过多，先撤销不再使用的实例");
					target = { kind: "instance", file: instanceFile(paths, port), doc: null };
				} else {
					target = all[0];
				}
			}
			// 目标清单非空时作用域不可改：同一份清单只服务一个作用域，旧 watcher 不会串写。
			if (target.doc !== null && target.doc.runs.length > 0) {
				const current = scopeOf(target.doc);
				if (
					current.owner !== scope.owner ||
					current.root !== scope.root ||
					current.botId !== scope.botId ||
					current.projectId !== scope.projectId
				)
					fail("现有登记清单非空，不能更改作用域");
			}
			// 锁内全局唯一：登记键按小写比较（Windows 下大小写变体共用状态文件），会话与工作区逐项比较。
			// runFields 已要求 session 与 workspace 是同一个叶子会话工作区，因此会话唯一即工作区唯一。
			for (const item of all) {
				for (const row of item.doc?.runs ?? []) {
					if (item.file === target.file && sameId(row.id, entry.id)) {
						if (row.session !== entry.session || row.workspace !== entry.workspace) fail("同 id 的会话身份已变化");
						continue;
					}
					if (sameId(row.id, entry.id)) fail("该登记键已登记在另一台实例，先撤销再登记");
					if (row.session === entry.session || row.workspace === entry.workspace) fail("同一会话已登记为其它行");
				}
			}
			const kept = (target.doc?.runs ?? []).filter((row) => !sameId(row.id, entry.id));
			const others = all.reduce(
				(sum, item) => sum + (item.file === target.file ? 0 : (item.doc?.runs.length ?? 0)),
				0,
			);
			if (others + kept.length + 1 > MAX_RUNS) fail("登记条目过多");
			writeJson(target.file, { version: VERSION, ...scope, port, runs: [...kept, entry] });
			// 写后复核：并发的写回若把这一行盖掉，按最新清单重试；仍不成立就失败并提示重试。
			const after = readManifest(target.file, { port });
			if (after === null || !after.runs.some((row) => sameId(row.id, entry.id) && row.session === entry.session)) {
				if (attempt === 2) fail("登记清单被并发修改，请重试");
				continue;
			}
			// 写入后再核对一次凭据：期间新出现的撤销不得清除，也不得当作已恢复。
			const again = revokedIndex(paths);
			if (again.corrupt) fail("撤销凭据不可读，无法确认是否已撤销");
			const nowId = again.ids.get(entry.id.toLowerCase());
			const nowSession = again.sessions.get(entry.session.toLowerCase());
			if (nowId !== undefined || nowSession !== undefined) {
				if (!revive || nowId === undefined || !nowId.clearable || nowId.revokedAt > startedAt)
					fail("该登记键或会话在本次登记期间被撤销，请重试");
				if (nowSession !== undefined && !sameId(nowSession.id, entry.id))
					fail("该会话已由另一登记键撤销，不能换名恢复");
				if (nowId.session !== entry.session) fail("撤销凭据与会话身份不符，人工恢复只允许原身份");
				clearRevocation(paths, entry.id);
			}
			break;
		}
	} finally {
		releaseLock(paths, token);
	}
	const now = Date.now();
	const instance = await runProbe(probeFor({ probe, piCli }, input.piCli), source, port);
	const observed = await observeRun(source, port, entry, now, instance);
	writeStatus(paths, entry, port, observed, now);
	// 返回形状与 0.3.13 保持一致：并行的回收脚本（#33）与既有调用方都按原形状使用。
	return { entry, state: observed.state };
}

// 显式撤销登记：在全部清单中定位该登记键，先落撤销凭据，再取清单写锁、锁内重读清单后才改清单，
// 并删除对应状态文件；其余条目与清单保留。
// 凭据先落盘，因此撤销永远生效；清单写入必须持锁并在锁内重读，绝不把并发的登记写丢。
// 争锁立即失败并提示重试：此时凭据已压制该行，重试即可完成清单清理。
export function unregisterRun(input) {
	if (!isRecord(input)) fail("缺少参数");
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const data = canonicalDir(input.data, "数据目录");
	const paths = prepareHome(data);
	const scope =
		input.owner !== undefined || input.root !== undefined || input.botId !== undefined || input.projectId !== undefined
			? scopeOf(input)
			: undefined;
	const all = listManifests(paths);
	if (all.every((item) => item.doc === null)) fail("尚无登记清单");
	const hits = all.filter((item) => item.doc !== null && item.doc.runs.some((row) => sameId(row.id, id)));
	if (hits.length === 0) fail("登记中没有这一行");
	if (hits.length > 1) fail("该登记键出现在多份清单，先核对再撤销");
	const target = hits[0];
	if (scope !== undefined) {
		const current = scopeOf(target.doc);
		if (
			current.owner !== scope.owner ||
			current.root !== scope.root ||
			current.botId !== scope.botId ||
			current.projectId !== scope.projectId
		)
			fail("登记清单作用域与本次不符");
	}
	const row = target.doc.runs.find((item) => sameId(item.id, id));
	// 凭据先落盘：撤销永远生效，不依赖锁，也不怕清单被并发写回。
	writeRevocation(paths, row, target.doc.port, scopeOf(target.doc), Date.now());
	// 清单写入必须持锁，并在锁内重读：绝不把并发的登记写丢。争锁即失败并提示重试，此时凭据已压制该行。
	const token = acquireLock(paths);
	try {
		const fresh = listManifests(paths);
		const hit = fresh.find((item) => item.doc !== null && item.doc.runs.some((item2) => sameId(item2.id, id)));
		if (hit !== undefined) {
			const runs = hit.doc.runs.filter((item2) => !sameId(item2.id, id));
			writeJson(hit.file, { version: VERSION, ...scopeOf(hit.doc), port: hit.doc.port, runs });
			// 实例清单撤销到空就删掉，避免空清单占满实例配额。
			if (hit.kind === "instance" && runs.length === 0) {
				try {
					rmSync(hit.file, { force: true });
				} catch {}
			}
		}
		const file = join(paths.statusDir, `${id}.json`);
		try {
			const stat = lstatSync(file);
			if (stat.isFile() && !stat.isSymbolicLink()) rmSync(file);
		} catch {}
	} finally {
		releaseLock(paths, token);
	}
	// 返回形状与 0.3.13 保持一致：并行的回收脚本（#33）与既有调用方都按原形状使用。
	return { removed: id };
}

/**
 * 某登记键的撤销凭据与预期是否一致（#33 回收的安全重试用）：
 * - "none"：没有凭据，也没有该会话的凭据；
 * - "match"：凭据与预期的会话、端口、作用域逐项一致（凭据已落、登记未清，可安全重试）；
 * - "mismatch"：凭据存在但与预期不符、该会话已由别的登记键撤销，或凭据读不到内容。
 */
export function revocationState(paths, { id, session, port, scope }) {
	const index = revokedIndex(paths);
	if (index.corrupt) return "mismatch";
	const byId = index.ids.get(id.toLowerCase());
	if (byId === undefined) return index.sessions.has(session.toLowerCase()) ? "mismatch" : "none";
	if (!byId.clearable || byId.session !== session || !isPort(byId.port) || !isPort(port)) return "mismatch";
	return sameScope(byId.scope, scope) ? "match" : "mismatch";
}

/** 隔离实例运行时存储里该会话工作区是否已归档（只读）。 */
function archivedSession(source, session) {
	const db = openStore(source);
	try {
		const rows = db.one(`SELECT archived FROM "${WORKSPACES}" WHERE workspace = ?`, [session]);
		return rows.length === 1 && Number(rows[0].archived) === 1;
	} catch {
		fail("隔离实例数据存储结构不符");
	} finally {
		db.close();
	}
}

/**
 * 仅撤销预期身份（#33 回收专用）：在登记写锁内核对全部清单后，只撤销与预期逐项相符的那一行。
 * 与 unregisterRun 的区别：普通撤销按 id 与作用域定位；本函数还要求清单文件、端口、作用域、
 * 行身份（会话、工作区、Issue）与会话归档状态都与调用方给出的预期一致，任何一项不符都拒绝，
 * 且不写凭据、不改清单、不删状态文件。登记已清时只有凭据与预期一致才视为本路径上次完成，
 * 否则什么都不做。凭据已落而登记未清时沿用原凭据，只补清单清理。
 * 返回 { removed, file, port, retried }；removed 为 null 表示没有可撤销的预期条目。
 */
export function unregisterExpected(input) {
	if (!isRecord(input)) fail("缺少参数");
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const session = typeof input.session === "string" && UUID.test(input.session) ? input.session : fail("session 格式不符");
	const workspace = typeof input.workspace === "string" && UUID.test(input.workspace) ? input.workspace : fail("workspace 格式不符");
	if (session !== workspace) fail("会话与工作区不符");
	if (!isCount(input.issue)) fail("issue 格式不符");
	if (!isPort(input.port)) fail("port 格式不符");
	if (typeof input.file !== "string" || !isAbsolute(input.file) || /^[/\\]{2}/.test(input.file)) fail("清单路径需为绝对路径");
	if (!isRecord(input.scope)) fail("缺少作用域");
	const scope = scopeOf(input.scope);
	const data = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	const paths = prepareHome(data);
	const token = acquireLock(paths);
	try {
		const hits = listManifests(paths).filter(
			(item) => item.doc !== null && item.doc.runs.some((row) => sameId(row.id, id)),
		);
		if (hits.length > 1) fail("该登记键出现在多份清单，先核对再撤销");
		const state = revocationState(paths, { id, session, port: input.port, scope });
		if (state === "mismatch") fail("撤销凭据与预期身份不符");
		if (hits.length === 0) return { removed: null, file: null, port: input.port, retried: state === "match" };
		const target = hits[0];
		if (target.file !== input.file) fail("登记清单位置与预期不符");
		if (target.doc.port !== input.port) fail("登记端口与预期不符");
		const current = scopeOf(target.doc);
		if (!sameScope(current, scope)) fail("登记作用域与预期不符");
		const row = target.doc.runs.find((item) => sameId(item.id, id));
		if (row.session !== session || row.workspace !== workspace || row.issue !== input.issue) fail("登记行身份与预期不符");
		if (!archivedSession(source, session)) fail("会话尚未归档");
		// 凭据优先：没有凭据才新写；已有一致的凭据原样沿用，只补清单清理。
		if (state === "none") writeRevocation(paths, row, target.doc.port, current, Date.now());
		const runs = target.doc.runs.filter((item) => !sameId(item.id, id));
		writeJson(target.file, { version: VERSION, ...current, port: target.doc.port, runs });
		// 实例清单撤销到空就删掉，避免空清单占满实例配额。
		if (target.kind === "instance" && runs.length === 0) {
			try {
				rmSync(target.file, { force: true });
			} catch {}
		}
		const file = join(paths.statusDir, `${row.id}.json`);
		try {
			const stat = lstatSync(file);
			if (stat.isFile() && !stat.isSymbolicLink()) rmSync(file);
		} catch {}
		return { removed: id, file: target.file, port: target.doc.port, retried: state === "match" };
	} finally {
		releaseLock(paths, token);
	}
}

/**
 * 只读路径（不创建目录）：回收脚本按登记目录定位清单与撤销凭据时使用。
 */
export function registryPaths(roamblocks) {
	return {
		registry: join(roamblocks, REGISTRY),
		instancesDir: join(roamblocks, INSTANCES_DIR),
		revokedDir: join(roamblocks, REVOKED_DIR),
	};
}

/**
 * 在全部清单中定位一个登记键（#33 验收与回收用）：恰好一行才返回，没有返回 null，
 * 多份清单都命中即拒绝。返回所在清单的文件、端口、作用域与清单本身，调用方据此限定到同一台实例。
 */
export function locateRun(paths, id) {
	const hits = listManifests(paths).filter(
		(item) => item.doc !== null && item.doc.runs.some((row) => sameId(row.id, id)),
	);
	if (hits.length > 1) fail("该登记键出现在多份清单，先核对再撤销");
	if (hits.length === 0) return null;
	const target = hits[0];
	return {
		file: target.file,
		kind: target.kind,
		port: target.doc.port,
		scope: scopeOf(target.doc),
		doc: target.doc,
		row: target.doc.runs.find((row) => sameId(row.id, id)),
	};
}

/** 某登记键或会话是否已有撤销凭据（#33 回收用）：凭据读不到内容时也按已撤销处理。 */
export function isRevoked(paths, { id, session } = {}) {
	const index = revokedIndex(paths);
	if (index.corrupt) return true;
	return (
		(id !== undefined && index.ids.has(id.toLowerCase())) ||
		(session !== undefined && index.sessions.has(session.toLowerCase()))
	);
}

const OID = /^[0-9a-f]{40}(?:[0-9a-f]{24})?$/;
const BRANCH = /^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$/;
const PR_URL = /^https:\/\/github\.com\/[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+\/pull\/([1-9]\d{0,8})$/;
const ISSUE_URL = /^https:\/\/github\.com\/[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+\/issues\/([1-9]\d{0,8})$/;

/**
 * 读取并严格核对本机已合并 PR 回执（`scripts/sync-task-pr.mjs` 用 `gh pr view` 写入的同一格式）。
 * 只认普通文件；PR 必须已合并、目标是 main、任务提交与合并提交都是完整对象编号、关联 Issue 可核。
 */
export function receiptOf(file) {
	if (typeof file !== "string" || !file || !isAbsolute(file) || /^[/\\]{2}/.test(file)) fail("合并回执需为绝对路径");
	const text = plainFile(resolve(file));
	if (text === null) fail("合并回执不可读");
	const doc = parseJson(text);
	if (!isRecord(doc)) fail("合并回执格式不符");
	const pr = doc.number;
	if (!isCount(pr)) fail("合并回执缺少 PR 编号");
	const url = PR_URL.exec(typeof doc.url === "string" ? doc.url : "");
	if (url === null || Number(url[1]) !== pr) fail("合并回执的 PR 地址不符");
	if (doc.state !== "MERGED") fail("PR 尚未合并");
	if (doc.baseRefName !== "main") fail("PR 目标不是 main");
	const branch = doc.headRefName;
	if (typeof branch !== "string" || !BRANCH.test(branch) || branch.includes("..") || branch.startsWith("refs/"))
		fail("合并回执的任务分支不符");
	const head = doc.headRefOid;
	const merge = isRecord(doc.mergeCommit) ? doc.mergeCommit.oid : undefined;
	if (typeof head !== "string" || !OID.test(head)) fail("合并回执的任务提交不符");
	if (typeof merge !== "string" || !OID.test(merge) || merge === head) fail("合并回执的合并提交不符");
	if (!Array.isArray(doc.closingIssuesReferences)) fail("合并回执缺少关联 Issue");
	const issues = new Set();
	for (const row of doc.closingIssuesReferences) {
		const found = ISSUE_URL.exec(isRecord(row) && typeof row.url === "string" ? row.url : "");
		if (found !== null) issues.add(Number(found[1]));
	}
	return { pr, branch, head, merge, issues, doc };
}

function prepareAcceptance(home) {
	const dir = join(home, "roamblocks", ACCEPT_DIR);
	if (existsSync(dir)) {
		if (!realDirectory(dir)) fail("isolated-acceptance 不是普通目录");
	} else {
		mkdirSync(dir, { mode: 0o700 });
	}
	return dir;
}

/**
 * 显式登记验收（#33）：一行已登记的隔离执行只有在实例运行、会话身份可核、且本机合并回执逐项吻合时，
 * 才写入一条验收记录。合并回执只证明交付；离线、停机、身份冲突或回执不符一律不写。
 * 记录里的 PR、分支、任务提交与合并提交在回收时再与 Git 逐项复核。
 */
export async function acceptRun(input, { probe, piCli } = {}) {
	if (!isRecord(input)) fail("缺少参数");
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const data = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	const paths = prepareHome(data);
	// 多实例：登记行可能在本实例清单里。按登记键在全部清单中定位，端口与作用域取自该清单。
	const located = locateRun(paths, id);
	if (located === null) {
		if (listManifests(paths).every((item) => item.doc === null)) fail("尚无登记清单");
		fail("登记中没有这一行");
	}
	const registry = located.doc;
	const entry = located.row;
	checkOwner(data, registry.owner);
	// 已撤销的登记键或会话不能登记验收：撤销凭据优先于任何清单内容。
	if (isRevoked(paths, { id, session: entry.session })) fail("该登记键或会话已撤销，不能登记验收");
	// 直合：任务回执自带任务分支与头。组合交付：凭据是集成 PR 回执，任务分支与头必须显式给出。
	const integration = input.integrationReceipt !== undefined;
	if (integration === (input.receipt !== undefined)) fail("需且只需给出合并回执或集成 PR 回执之一");
	const receipt = receiptOf(integration ? input.integrationReceipt : input.receipt);
	if (!receipt.issues.has(entry.issue)) fail("合并回执没有关联这一行的 Issue");
	let branch = receipt.branch;
	let head = receipt.head;
	if (integration) {
		branch = input.branch;
		head = input.head;
		if (typeof branch !== "string" || !BRANCH.test(branch) || branch.includes("..") || branch.startsWith("refs/"))
			fail("组合交付需显式给出任务分支");
		if (typeof head !== "string" || !OID.test(head) || head === receipt.merge) fail("组合交付需显式给出任务头提交");
	}
	// 离线、暂停或无法核实的实例不能作为已验收：必须官方 status 认定在运行。
	const instance = await runProbe(probeFor({ probe, piCli }, input.piCli), source, located.port);
	if (instance.status !== "running") fail("隔离实例未在运行，不能登记验收");
	let db;
	try {
		db = openStore(source);
		readIdentity(db, entry.session);
	} finally {
		db?.close();
	}
	const dir = prepareAcceptance(paths.home);
	const file = join(dir, `${id}.json`);
	const record = {
		version: VERSION,
		id,
		issue: entry.issue,
		session: entry.session,
		workspace: entry.workspace,
		pr: receipt.pr,
		branch,
		head,
		merge: receipt.merge,
		owner: registry.owner,
		acceptedAt: Date.now(),
	};
	// 组合交付：保留真实集成 PR 证据（回执对象原样留存），回收时逐次复核后交给回收模块。
	if (integration) {
		record.delivery = "integration";
		record.integration = { headRefName: receipt.branch, headRefOid: receipt.head, receipt: receipt.doc };
	}
	const previous = plainFile(file);
	if (previous !== null) {
		const doc = parseJson(previous);
		if (!isRecord(doc)) fail("已有验收记录不可读");
		const { acceptedAt: before, ...kept } = doc;
		const { acceptedAt: now, ...next } = record;
		if (JSON.stringify(kept) !== JSON.stringify(next)) fail("已有验收记录且内容不同");
		return { ...record, acceptedAt: before };
	}
	writeJson(file, record);
	return record;
}

/**
 * 选定要观察的清单：缺省仍是原清单（原行为不变）；给出 --port 时按端口选原清单或对应实例清单。
 * 返回 file 供常驻观察绑定，端口或清单位置变化即停止，绝不串写另一台实例的状态文件。
 */
function registryOf(input) {
	if (!isRecord(input)) fail("缺少参数");
	const data = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	const paths = prepareHome(data);
	const port = input.port === undefined ? undefined : Number(input.port);
	if (port !== undefined && !isPort(port)) fail("port 格式不符");
	const legacy = readManifest(paths.registry);
	if (port === undefined || (legacy !== null && legacy.port === port))
		return { data, source, paths, registry: legacy, file: paths.registry, port };
	const file = instanceFile(paths, port);
	return { data, source, paths, registry: readManifest(file, { port }), file, port };
}

// 一次核实模式：重读登记，按当前真实来源刷新每条状态并落盘；不存在或损坏的登记不会凭空创建。
export async function observeOnce(input, { now = () => Date.now(), probe, piCli } = {}) {
	const { source, paths, registry, port } = registryOf(input);
	// 缺省沿用原行为：没有原清单就返回空结果，绝不凭空创建。显式给出端口却没有那份清单时明确失败，避免以为已经刷新过。
	if (registry === null) {
		if (port !== undefined) fail("尚无该端口的登记清单");
		return [];
	}
	const results = [];
	// 已撤销的行不再刷新：清单被并发写回也不恢复它们。
	const revoked = revokedIndex(paths);
	const rows = registry.runs.filter(
		(row) => !revoked.ids.has(row.id.toLowerCase()) && !revoked.sessions.has(row.session.toLowerCase()),
	);
	// 一轮只核对实例一次，避免多会话时串行超时累加；结果供本轮各行共用。
	const instance = await runProbe(probeFor({ probe, piCli }, input.piCli), source, registry.port);
	for (const entry of rows) {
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
		const { source, paths, registry, file, port } = registryOf(input);
		if (registry === null) fail(port === undefined ? "尚无登记清单" : "尚无该端口的登记清单");
		// 旧 watcher 只能写启动时同一份清单、同一作用域与端口；清单被换作用域/端口或换了位置后立即停止，绝不串写旧文件。
		const mark = `${file}\n${registry.owner}\n${registry.root}\n${registry.botId}\n${registry.projectId}\n${registry.port}`;
		if (pinned === undefined) pinned = mark;
		else if (pinned !== mark) fail("登记清单作用域或端口已变化，停止观察");
		const revoked = revokedIndex(paths);
		const rows = registry.runs.filter(
			(row) => !revoked.ids.has(row.id.toLowerCase()) && !revoked.sessions.has(row.session.toLowerCase()),
		);
		const live = new Set(rows.map((row) => row.id));
		for (const id of [...halted]) if (!live.has(id)) halted.delete(id);
		const instance = await runProbe(roundProbe, source, registry.port);
		for (const entry of rows) {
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
	"receipt",
	"integration-receipt",
	"branch",
	"head",
	"pi-cli",
	"interval",
	"json",
	"revive",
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
		// revive 是人工重新登记的显式开关：既接受裸 --revive，也接受 --revive true / --revive false。
		if (name === "revive") {
			if (options.revive !== undefined) fail("参数重复");
			const next = rest[i + 1];
			if (next !== undefined && !next.startsWith("--")) {
				if (next !== "true" && next !== "false") fail("revive 取值不符");
				options.revive = next === "true";
				i++;
			} else {
				options.revive = true;
			}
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
	if (command === "accept") {
		if (piCli !== undefined) resolvePiCli(piCli);
		const result = await acceptRun({ ...options, integrationReceipt: options["integration-receipt"] }, { piCli });
		console.log(`accepted ${result.id} pr ${result.pr} head ${result.head.slice(0, 10)}`);
		return 0;
	}
	if (command === "revoked") {
		const scope =
			options.owner !== undefined || options.root !== undefined || options.botId !== undefined || options.projectId !== undefined
				? scopeOf(options)
				: undefined;
		const rows = revokedRuns(options.data, scope);
		if (options.json) console.log(JSON.stringify(rows));
		else for (const row of rows) console.log(`${row.id} ${row.port} ${row.revokedAt}`);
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

#!/usr/bin/env node
// 隔离执行会话与工作树的安全回收（#33）。
//
// 现用版：`scripts/isolated-runs.mjs unregister` 只移除侧栏行和状态文件，会话仍留在隔离 Pi 里，工作树仍在磁盘上。
// 本脚本按组完成「预检 → 宿主真实归档 → 安全工作树回收 → 撤销对应登记」，任何一步证据不足都保留现场。
//
// 依据（固定 Pi Roam 1.11.0，基线 12f0e1a；本仓库 0.3.13 主线 8044229）：
// - 会话身份、运行状态、位置与归档标志：隔离实例 `server/store.sqlite` 的官方运行时表，只读打开
//   （`pi.sessions.store:pi.sessions.agents` / `conversations` / `settings`，`pi.things.store:pi.things.workspaces` /
//   `requests`），与 `scripts/isolated-runs.mjs` 同一来源；不写隔离实例、不读聊天正文。
// - 空闲、无人查看与归档结果：`scripts/isolated-retire-host.mjs` 经官方本地通道调用 `scripts/isolated-archive`
//   配套命令（`SessionPresence`、`SessionControl`、`AgentKind`、`Things.archivedOf`），主端再从只读记录复核。
// - 验收与交付：本机合并回执 + `scripts/isolated-runs.mjs accept` 写下的验收记录；合并提交另与本机 Git 逐项核对
//   （双亲、任务分支、主线跟踪引用），核对方式沿用 `coordinator/delivery.ts` 的 `proof`。
// - 工作树回收：`scripts/worktree-retirement.mjs`（#34）的 `inspectRetirement` 只读预检与 `retireWorktree` 正式回收；
//   `mode: "isolated"` 时两者都要求传入 `beforeRemove`，本脚本在预检与正式回收时都传入同一个真实归档复核。
//
// 边界：不修改 Pi 数据库、不重启离线实例、不删除分支和记录、不派下级、不联网；所有输出不含路径、密钥或会话内容。
// 恢复：工作树目录可以已经不在；已撤销登记的行凭同一会话、同一证据的验收记录与已归档状态识别；撤销登记前逐行重新
// 核对身份，绝不按 id 删除被替换的登记。
import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, lstatSync, readdirSync, realpathSync } from "node:fs";
import { basename, isAbsolute, join, parse, resolve, sep } from "node:path";
import { promisify } from "node:util";
import { pathToFileURL } from "node:url";
import {
	ACCEPT_DIR,
	AGENTS,
	canonicalDir,
	CONVERSATIONS,
	locateRun,
	openStore,
	parseRunState,
	plainFile,
	registryPaths,
	REQUESTS,
	revocationState,
	resolvePiCli,
	SETTINGS,
	unregisterExpected,
	verifyInstance,
	WORKSPACES,
} from "./isolated-runs.mjs";
import { createHost } from "./isolated-retire-host.mjs";

const run = promisify(execFile);
const windows = process.platform === "win32";
const ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;
const OID = /^[0-9a-f]{40}(?:[0-9a-f]{24})?$/;
const BRANCH = /^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$/;
const MAINLINE = "refs/remotes/origin/main";
const SESSION_KIND = "pi.sessions.session";
const SKEW_MS = 2_000;
const PR_URL = /^https:\/\/github\.com\/[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+\/pull\/([1-9]\d{0,8})$/;
const ISSUE_URL = /^https:\/\/github\.com\/[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+\/issues\/([1-9]\d{0,8})$/;
const KEEP_MAX = 64;
/** 面向命令行输出的私有字段：绝对路径与 UNC 路径折叠为占位符，原因本身保留。 */
const PRIVATE = /[A-Za-z]:[\\/][^\s"'，,。；;：:()（）]*|\\\\[^\s"'，,。；;：:()（）]*|(?<![\w:/])\/[^\s"'，,。；;：:()（）]*(?:\/[^\s"'，,。；;：:()（）]*)+/g;

/** 把本地路径折叠成占位符，不吞掉可诊断的原因。 */
export function foldPrivate(text) {
	return String(text).replace(PRIVATE, "<已折叠>");
}

/**
 * 显式资料保护清单（--keep）：只能由本机维护者显式传入的安全 JSON 数组，绝不默认保护任何资料。
 * 逐项限定为工作树内的相对路径与 local / junction 两种类型；内容摘要纳入确认编号，每次复核重新核对。
 */
function parseKeep(file) {
	if (typeof file !== "string" || !file || !isAbsolute(file) || /^[/\\]{2}/.test(file)) fail("保护清单需为绝对路径");
	const text = plainFile(resolve(file));
	if (text === null) fail("保护清单不可读");
	const doc = parseJson(text);
	if (!Array.isArray(doc) || doc.length > KEEP_MAX) fail(`保护清单需为不超过 ${KEEP_MAX} 项的数组`);
	const items = [];
	const seen = new Set();
	for (const item of doc) {
		if (!isRecord(item)) fail("保护清单条目格式不符");
		const path = item.path;
		if (
			typeof path !== "string" ||
			!path ||
			path.length > 200 ||
			path.startsWith("/") ||
			path.includes("\\") ||
			path.split("/").some((part) => !part || part === "." || part === "..")
		)
			fail("保护清单的 path 需为工作树内的相对路径");
		if (item.kind !== "local" && item.kind !== "junction") fail("保护清单的 kind 只接受 local 或 junction");
		if (seen.has(path)) fail("保护清单含重复路径");
		seen.add(path);
		items.push({ path, kind: item.kind });
	}
	return { items, digest: createHash("sha256").update(text).digest("hex") };
}

const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);
const isCount = (value) => typeof value === "number" && Number.isSafeInteger(value) && value >= 1;

function fail(message) {
	const error = new Error(message);
	error.safe = true;
	throw error;
}

function parseJson(text) {
	try {
		return JSON.parse(text);
	} catch {
		return null;
	}
}

/** 只读、隔离环境的 Git 调用：禁用分页器、钩子、用户级配置和懒加载，不改索引。 */
async function git(cwd, ...args) {
	const env = {
		PATH: process.env.PATH,
		SystemRoot: process.env.SystemRoot,
		GIT_CONFIG_NOSYSTEM: "1",
		GIT_CONFIG_GLOBAL: windows ? "NUL" : "/dev/null",
		GIT_TERMINAL_PROMPT: "0",
		GIT_OPTIONAL_LOCKS: "0",
		GIT_NO_LAZY_FETCH: "1",
		GIT_NO_REPLACE_OBJECTS: "1",
	};
	try {
		const { stdout } = await run(
			"git",
			[
				"--no-pager",
				"--no-optional-locks",
				"--no-lazy-fetch",
				"-c",
				`core.hooksPath=${windows ? "NUL" : "/dev/null"}`,
				"-C",
				cwd,
				...args,
			],
			{ cwd: parse(cwd).root, env, shell: false, windowsHide: true, maxBuffer: 4 * 1024 * 1024 },
		);
		return stdout;
	} catch {
		fail("Git 核对失败");
	}
}

/** 目录的规范形式：能解析真实路径就解析（消除别名、目录联接与大小写差异），否则只做规范化。 */
function normPath(value) {
	const abs = resolve(value);
	let real = abs;
	try {
		real = realpathSync(abs);
	} catch {
		real = abs;
	}
	const clean = real.replace(/[\\/]+$/, "");
	return windows ? clean.toLowerCase() : clean;
}

function samePath(a, b) {
	return normPath(a) === normPath(b);
}

/** 两个目录是否相等或互为父子目录（子目录、别名都算「有关」，随后要求完全相等）。 */
function related(a, b) {
	if (a === b) return true;
	return a.startsWith(b + sep) || b.startsWith(a + sep);
}

/** 工作树目录：存在时必须是规范真实目录；已回收时允许不存在。 */
function folderPath(value) {
	if (typeof value !== "string" || !value || !isAbsolute(value) || /^[/\\]{2}/.test(value))
		fail("工作树目录需为绝对路径");
	const abs = resolve(value);
	if (!existsSync(abs)) return { path: abs, present: false };
	let stat;
	let real;
	try {
		stat = lstatSync(abs);
		real = realpathSync(abs);
	} catch {
		fail("工作树目录不可用");
	}
	if (!stat.isDirectory() || stat.isSymbolicLink() || real !== abs) fail("工作树目录需为规范真实目录");
	return { path: abs, present: true };
}

function checkInput(input) {
	if (!isRecord(input)) fail("缺少参数");
	const id = typeof input.id === "string" && ID.test(input.id) ? input.id : fail("id 格式不符");
	const repo = canonicalDir(input.repo, "仓库目录");
	const folder = folderPath(input.folder);
	if (samePath(folder.path, repo)) fail("工作树目录不能是仓库本身");
	const branch = input.branch;
	if (typeof branch !== "string" || !BRANCH.test(branch) || branch.includes("..") || branch.startsWith("refs/"))
		fail("branch 格式不符");
	const head = input.head;
	const merge = input.merge;
	if (typeof head !== "string" || !OID.test(head)) fail("head 需为完整提交编号");
	if (typeof merge !== "string" || !OID.test(merge) || merge === head) fail("merge 需为完整合并提交编号");
	const issue = Number(input.issue);
	const pr = Number(input.pr);
	if (!Number.isSafeInteger(issue) || issue < 1) fail("issue 格式不符");
	if (!Number.isSafeInteger(pr) || pr < 1) fail("pr 格式不符");
	return { id, repo, folder: folder.path, folderPresent: folder.present, branch, head, merge, issue, pr };
}

// 位置列的两种形状：直接的位置（agents、conversations）与「未设置 / 已设置」的选择（settings）。
function foldersOf(value) {
	const doc = typeof value === "string" ? parseJson(value) : value;
	if (!isRecord(doc)) return [];
	if (doc.kind === "unset") return [];
	if (doc.kind === "set") return foldersOf(doc.value);
	return typeof doc.folder === "string" && doc.folder.length > 0 ? [doc.folder] : [];
}

/** 读出隔离实例里每个会话的身份、位置与运行事实（只读，不含聊天正文）。 */
function readSessions(db) {
	const sessions = new Map();
	const byAgent = new Map();
	let agents;
	let conversations;
	let settings;
	let workspaces;
	try {
		agents = db.one(`SELECT agentThing, session, location, run, busy, active, wakeAt FROM "${AGENTS}"`, []);
		conversations = db.one(`SELECT agentThing, conversation, location, run, archived FROM "${CONVERSATIONS}"`, []);
		settings = db.one(`SELECT agentThing, conversation, location FROM "${SETTINGS}"`, []);
		workspaces = db.one(`SELECT workspace, kind, parent, private, archived FROM "${WORKSPACES}"`, []);
	} catch {
		fail("隔离实例数据存储结构不符");
	}
	for (const row of agents) {
		if (typeof row.session !== "string" || typeof row.agentThing !== "string") fail("隔离实例数据存储结构不符");
		if (sessions.has(row.session)) fail("隔离实例中同一会话有多个代理");
		const entry = {
			session: row.session,
			agentThing: row.agentThing,
			folders: new Set(foldersOf(row.location)),
			run: parseRunState(row.run),
			busy: Number(row.busy),
			active: Number(row.active),
			wakeAt: row.wakeAt,
			conversations: [],
			workspace: undefined,
		};
		sessions.set(row.session, entry);
		byAgent.set(row.agentThing, entry);
	}
	for (const row of conversations) {
		const entry = byAgent.get(row.agentThing);
		if (entry === undefined) continue;
		for (const folder of foldersOf(row.location)) entry.folders.add(folder);
		entry.conversations.push({ run: parseRunState(row.run), archived: Number(row.archived) });
	}
	for (const row of settings) {
		const entry = byAgent.get(row.agentThing);
		if (entry === undefined) continue;
		for (const folder of foldersOf(row.location)) entry.folders.add(folder);
	}
	for (const row of workspaces) {
		const entry = sessions.get(row.workspace);
		if (entry !== undefined) entry.workspace = row;
	}
	return sessions;
}

/**
 * 工作树目录上的全部会话：任一位置等于该目录、或是它的子目录或上级目录即入组；入组会话的所有位置必须正好是该目录。
 * 位置按规范真实路径比较，别名、目录联接和大小写差异不算另一个目录。
 */
function groupOf(sessions, folder) {
	const target = normPath(folder);
	const group = [];
	for (const entry of sessions.values()) {
		const folders = [...entry.folders].map(normPath);
		if (!folders.some((value) => related(value, target))) continue;
		if (folders.some((value) => value !== target)) fail("同目录会话还绑定了其他目录");
		group.push(entry);
	}
	return group.sort((a, b) => (a.session < b.session ? -1 : a.session > b.session ? 1 : 0));
}

/** 未归档会话必须真的空闲：没有前台工作、没有失败或停止的回合、没有排队任务、唤醒和未关闭请求。 */
function idleReason(db, entry, now) {
	const row = entry.workspace;
	if (row === undefined) return "会话工作区缺失";
	if (row.kind !== SESSION_KIND || Number(row.private) !== 1) return "会话身份冲突";
	if (entry.run === null) return "运行状态不可识别";
	if (entry.run.kind === "busy") return "会话仍在工作";
	if (entry.run.kind === "failed") return "会话最近一轮失败";
	if (entry.run.kind === "stopped") return "会话已停止";
	if (entry.busy !== 0) return "会话仍有前台工作";
	if (entry.active === 1) return "会话仍有可执行任务";
	if (isCount(entry.wakeAt) && entry.wakeAt > now) return "会话有排定的唤醒";
	for (const conversation of entry.conversations) {
		if (conversation.run?.kind === "busy") return "会话仍有对话在工作";
		if (conversation.run?.kind === "failed") return "会话有对话失败";
	}
	let open;
	try {
		open = db.one(
			`SELECT COUNT(*) AS open FROM "${REQUESTS}" WHERE session = ? AND closedAt = 0 AND removed IS NULL AND (expiresAt = 0 OR expiresAt > ?)`,
			[entry.session, now],
		);
	} catch {
		fail("隔离实例数据存储结构不符");
	}
	if (Number(open[0]?.open) > 0) return "会话有未关闭的请求";
	return null;
}

function acceptanceOk(doc, expected, now) {
	return (
		isRecord(doc) &&
		doc.version === 1 &&
		doc.owner === expected.owner &&
		doc.pr === expected.pr &&
		doc.branch === expected.branch &&
		doc.head === expected.head &&
		doc.merge === expected.merge &&
		isCount(doc.acceptedAt) &&
		doc.acceptedAt <= now + SKEW_MS
	);
}

function acceptanceOf(roamblocks, row, expected, now) {
	const text = plainFile(join(roamblocks, ACCEPT_DIR, `${row.id}.json`));
	if (text === null) fail("缺少验收记录");
	const doc = parseJson(text);
	if (!isRecord(doc) || doc.version !== 1) fail("验收记录格式不符");
	if (doc.id !== row.id || doc.session !== row.session || doc.workspace !== row.workspace || doc.issue !== row.issue)
		fail("验收记录与登记不符");
	if (!acceptanceOk(doc, expected, now)) fail("验收记录与当前 owner 或合并证据不符");
	return doc;
}

/** 已撤销登记的会话：凭同一会话、同一证据的验收记录识别（上次撤销后崩溃的恢复路径）。 */
function acceptanceForSession(roamblocks, session, expected, now) {
	const dir = join(roamblocks, ACCEPT_DIR);
	let names;
	try {
		names = readdirSync(dir);
	} catch {
		return false;
	}
	for (const name of names) {
		if (!name.endsWith(".json")) continue;
		const doc = parseJson(plainFile(join(dir, name)) ?? "");
		if (isRecord(doc) && doc.session === session && acceptanceOk(doc, expected, now)) return true;
	}
	return false;
}

/** 集成 PR 回执（GitHub 标准对象）逐项复核：编号、地址、已合入 main、集成分支与头提交、合并提交、关联当前 Issue。 */
function verifyIntegrationReceipt(doc, expected) {
	if (!isRecord(doc)) fail("集成回执格式不符");
	if (doc.number !== expected.pr) fail("集成回执的 PR 编号不符");
	const url = PR_URL.exec(typeof doc.url === "string" ? doc.url : "");
	if (url === null || Number(url[1]) !== expected.pr) fail("集成回执的 PR 地址不符");
	if (doc.state !== "MERGED") fail("集成 PR 尚未合并");
	if (doc.baseRefName !== "main") fail("集成 PR 目标不是 main");
	if (doc.headRefName !== expected.integration.headRefName) fail("集成回执的集成分支不符");
	if (doc.headRefOid !== expected.integration.headRefOid) fail("集成回执的头提交不符");
	if (!isRecord(doc.mergeCommit) || doc.mergeCommit.oid !== expected.merge) fail("集成回执的合并提交不符");
	const issues = Array.isArray(doc.closingIssuesReferences) ? doc.closingIssuesReferences : [];
	const linked = issues.some((row) => {
		const found = isRecord(row) && typeof row.url === "string" ? ISSUE_URL.exec(row.url) : null;
		return found !== null && Number(found[1]) === expected.issue;
	});
	if (!linked) fail("集成 PR 没有关联当前 Issue");
}

/** 直合：合并提交恰有两个父提交，第二父提交就是任务头；组合 PR 时开发树提交只是祖先，不能代替 PR 头。 */
async function verifyDirect(repo, head, merge) {
	const parents = (await git(repo, "show", "-s", "--format=%P", merge)).trim().split(/\s+/).filter(Boolean);
	if (parents.length !== 2) fail("合并提交不是保留任务提交的普通合并");
	if (parents[1] === head) return;
	let ancestor = false;
	try {
		await git(repo, "merge-base", "--is-ancestor", head, parents[1]);
		ancestor = true;
	} catch {
		ancestor = false;
	}
	fail(ancestor ? "合并提交包含任务提交之后的提交，不能用开发树提交代替 PR 头" : "合并提交不是保留任务提交的普通合并");
}

/**
 * 组合交付：集成回执的头提交就是主线合并的第二父提交；任务头必须是该 PR 相对第一父提交新增历史里
 * 某个任务合并的第二父提交，不能只靠共有祖先。
 */
async function verifyIntegration(repo, head, merge, integration) {
	const parents = (await git(repo, "show", "-s", "--format=%P", merge)).trim().split(/\s+/).filter(Boolean);
	if (parents.length !== 2) fail("集成合并提交必须恰有两个父提交");
	if (parents[1] !== integration.headRefOid) fail("集成回执的头提交不是主线合并的第二父提交");
	const rows = (await git(repo, "rev-list", "--parents", `${parents[0]}..${parents[1]}`)).split("\n").filter(Boolean);
	const introduced = rows.some((row) => {
		const parts = row.split(" ");
		return parts.length === 3 && parts[2] === head;
	});
	if (!introduced) fail("任务头不是该集成 PR 新增历史里任务合并的第二父提交");
}

/** 交付凭据与本机 Git 的逐项复核（不含工作树目录）：预检与每次复核都跑一遍。 */
async function verifyDelivery(plan) {
	const value = async (...args) => (await git(plan.repo, ...args)).trim();
	if ((await value("rev-parse", "--verify", `${plan.head}^{commit}`)) !== plan.head) fail("任务提交不在本机仓库中");
	if ((await value("rev-parse", "--verify", `${plan.merge}^{commit}`)) !== plan.merge) fail("合并提交不在本机仓库中");
	if (plan.integration === null) {
		await verifyDirect(plan.repo, plan.head, plan.merge);
	} else {
		verifyIntegrationReceipt(plan.integration.receipt, {
			pr: plan.pr,
			issue: plan.issue,
			merge: plan.merge,
			integration: plan.integration,
		});
		await verifyIntegration(plan.repo, plan.head, plan.merge, plan.integration);
	}
	if ((await value("rev-parse", "--verify", `refs/heads/${plan.branch}`)) !== plan.head) fail("任务分支不在任务提交上");
	try {
		await git(plan.repo, "merge-base", "--is-ancestor", plan.merge, MAINLINE);
	} catch {
		fail("合并提交不在主线跟踪引用中");
	}
}

/** 工作树目录归属：存在时必须是工作树根目录且属于该仓库；已不在时仓库不能再登记它。 */
async function verifyFolder(repo, folder, folderPresent) {
	if (folderPresent) {
		const top = (await git(folder, "rev-parse", "--show-toplevel")).trim();
		if (!samePath(top, folder)) fail("工作树目录不是工作树根目录");
		const common = (await git(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")).trim();
		if (!samePath(common, join(repo, ".git"))) fail("工作树不属于这个仓库");
		return;
	}
	const listing = (await git(repo, "worktree", "list", "--porcelain", "-z"))
		.split("\0\0")
		.map((row) => row.split("\0"));
	if (listing.some((row) => row[0]?.startsWith("worktree ") && samePath(row[0].slice(9), folder)))
		fail("工作树目录已不存在但仓库仍登记该工作树");
	if (existsSync(join(repo, ".git", "worktrees", basename(folder)))) fail("工作树目录已不存在但仓库仍留有登记目录");
}

async function loadRetirement() {
	try {
		const module = await import("./worktree-retirement.mjs");
		if (typeof module.inspectRetirement !== "function" || typeof module.retireWorktree !== "function") return null;
		return module;
	} catch {
		return null;
	}
}

/** 回收模块的原因只有它自己标为安全时才原样传出；其余异常可能带本机路径，统一折叠。 */
async function callRetirement(fn, options) {
	try {
		return await fn(options);
	} catch (error) {
		if (error?.safe === true) throw error;
		fail("工作树回收模块未通过");
	}
}

function digestOf(plan) {
	const rows = plan.rows.map((row) => ({ id: row.id, session: row.session, archived: row.archived }));
	return createHash("sha256")
		.update(
			JSON.stringify({
				port: plan.port,
				scope: plan.scope,
				source: plan.source,
				repo: plan.repo,
				folder: plan.folder,
				branch: plan.branch,
				head: plan.head,
				merge: plan.merge,
				issue: plan.issue,
				pr: plan.pr,
				group: plan.group,
				rows,
				delivery: plan.integration === null ? "direct" : plan.integration.headRefOid,
				keep: plan.keep === null ? null : plan.keep.digest,
			}),
		)
		.digest("hex")
		.slice(0, 16);
}

/** 作用域逐项相等。 */
function sameScope(a, b) {
	return a.owner === b.owner && a.root === b.root && a.botId === b.botId && a.projectId === b.projectId;
}

/**
 * 重新定位本组每一行：清单文件、端口、作用域与行身份逐项比对，撤销凭据也要仍然不存在；任何变化都保留现场。
 * 多实例下按登记键在全部清单中定位，绝不把另一台实例或被替换的登记当成本组。
 */
function guardRegistry(plan) {
	const roamblocks = canonicalDir(join(plan.data, "roamblocks"), "登记目录");
	const paths = registryPaths(roamblocks);
	const current = new Map();
	for (const row of plan.rows) {
		const located = locateRun(paths, row.id);
		if (located === null) fail("登记已变化");
		if (located.file !== plan.file || located.port !== plan.port || !sameScope(located.scope, plan.scope))
			fail("登记作用域或端口已变化");
		if (located.row.session !== row.session || located.row.workspace !== row.workspace || located.row.issue !== row.issue)
			fail("登记已变化");
		if (revocationState(paths, { id: row.id, session: row.session, port: plan.port, scope: plan.scope }) === "mismatch")
			fail("该登记已撤销");
		current.set(row.session, located.row);
	}
	return { roamblocks, paths, current };
}

/**
 * 归档与回收前后的真实复核：登记作用域与端口、隔离实例来源与运行状态、目录上的全部会话、验收记录、
 * 宿主与存储的归档结果。`requireArchived` 为真时要求组内会话全部已归档（正式回收与撤销登记前）。
 */
async function recheck(plan, requireArchived) {
	const { roamblocks, current } = guardRegistry(plan);
	const source = canonicalDir(plan.source, "隔离实例数据目录");
	const instance = await plan.verifyInstance(source, plan.port, { piCli: plan.piCli });
	if (instance.status !== "running") fail("隔离实例未在运行");
	// 保护清单逐次复核：内容变了就不再是维护者批准的那一份。
	if (plan.keepFile !== undefined) {
		const now = parseKeep(plan.keepFile);
		if (now.digest !== plan.keep.digest) fail("保护清单已变化");
	}
	// 交付凭据逐次复核（含集成回执对象），通过后才交给回收模块。
	await verifyDelivery(plan);
	let db;
	let sessions;
	try {
		db = openStore(source);
		sessions = readSessions(db);
	} finally {
		db?.close();
	}
	const group = groupOf(sessions, plan.folder);
	// 传给 #34 的 isolatedGroup 必须始终是已核准的那一组：目录上的会话集合变了就保留现场。
	const present = group.map((entry) => entry.session);
	if (present.length !== plan.group.length || present.some((session, index) => session !== plan.group[index]))
		fail("工作树目录上的会话已变化");
	const rowOf = new Map(plan.rows.map((row) => [row.session, row]));
	const states = [];
	const seen = new Set();
	for (const entry of group) {
		const archived = entry.workspace !== undefined && Number(entry.workspace.archived) === 1;
		const row = rowOf.get(entry.session);
		seen.add(entry.session);
		if (row === undefined) {
			// 未登记的会话：只能是上次撤销后中断的现场，必须已归档且验收记录与本次证据吻合。
			if (!archived || !acceptanceForSession(roamblocks, entry.session, plan.expected, plan.now))
				fail("同目录存在未登记的会话");
			states.push({ id: "未登记会话", session: entry.session, archived });
			continue;
		}
		const registered = current.get(entry.session);
		if (registered === undefined) fail("登记已变化");
		if (registered.id !== row.id || registered.workspace !== row.workspace || registered.issue !== row.issue)
			fail("登记已变化");
		if (requireArchived && !archived) fail("会话尚未归档");
		states.push({ id: row.id, session: entry.session, archived });
	}
	for (const row of plan.rows) if (!seen.has(row.session)) fail("工作树目录上的会话已变化");
	for (const row of plan.rows) {
		const registered = current.get(row.session);
		if (registered !== undefined) acceptanceOf(roamblocks, registered, plan.expected, plan.now);
	}
	for (const state of states) {
		const answer = await plan.host.ask("inspect", state.session, plan.folder);
		if (answer.kind !== "ok") fail(`${state.id} ${answer.reason}`);
		if (answer.archived !== state.archived) fail(`${state.id} 宿主与存储的归档状态不一致`);
		if (requireArchived && answer.archived !== true) fail(`${state.id} 归档结果未确认`);
	}
	return states;
}

/**
 * 交给 #34 模块的选项：预检与正式回收（含失败后的重试）都用同一个函数生成。
 * - `mode: "isolated"` 必须带 `beforeRemove`：两处都执行同一个真实归档复核。
 * - `isolatedGroup` 严格取自已核准的整组：#34 会枚举每个 Pi 数据源的全部会话，只允许这个来源与同一目录的精确会话。
 */
function retirementOptions(plan, requireArchived) {
	const options = {
		repo: plan.repo,
		folder: plan.folder,
		branch: plan.branch,
		head: plan.head,
		merge: plan.merge,
		issue: plan.issue,
		pr: plan.pr,
		mode: "isolated",
		isolatedGroup: { source: plan.source, sessions: [...plan.group] },
		beforeRemove: () => recheck(plan, requireArchived),
	};
	// 组合交付：集成 PR 回执对象（不是路径）逐次复核后交给回收模块；直合不带这个参数。
	if (plan.integration !== null) options.integrationReceipt = plan.integration.receipt;
	// 显式资料保护清单：只有维护者传入时才带，绝不默认保护任何资料。
	if (plan.keep !== null) options.keep = plan.keep.items;
	return options;
}

/**
 * 只读预检：按登记行所在工作树分组，核对实例、身份、空闲、验收与合并证据、宿主核验与工作树回收预检。
 * 任何一项不成立都抛出带原因的阻塞；不写任何文件。返回的 `digest` 供 `apply` 确认现场未变。
 */
export async function planRetirement(input, deps = {}) {
	const now = (deps.now ?? Date.now)();
	const args = checkInput(input);
	const home = canonicalDir(input.data, "数据目录");
	const source = canonicalDir(input.source, "隔离实例数据目录");
	const roamblocks = canonicalDir(join(home, "roamblocks"), "登记目录");
	// 多实例：登记行可能在实例清单里。按登记键在全部清单中定位，端口、作用域与清单文件都取自该清单。
	const paths = registryPaths(roamblocks);
	const located = locateRun(paths, args.id);
	if (located === null) fail("登记中没有这一行");
	const registry = located.doc;
	// 凭据与本行的身份、端口、作用域一致时视为上次撤销到一半，可安全重试；不一致或读不到内容一律拒绝。
	if (revocationState(paths, { id: args.id, session: located.row.session, port: located.port, scope: located.scope }) === "mismatch")
		fail("该登记已撤销");
	const verify = deps.verifyInstance ?? verifyInstance;
	const instance = await verify(source, located.port, { piCli: input.piCli });
	if (instance.status !== "running") fail("隔离实例未在运行");

	let db;
	let sessions;
	try {
		db = openStore(source);
		sessions = readSessions(db);
	} finally {
		db?.close();
	}
	const group = groupOf(sessions, args.folder);
	if (group.length === 0) fail("工作树目录上没有会话");
	const expected = { owner: registry.owner, pr: args.pr, branch: args.branch, head: args.head, merge: args.merge };
	const bySession = new Map(registry.runs.map((row) => [row.session, row]));
	const rows = [];
	for (const entry of group) {
		const registered = bySession.get(entry.session);
		if (registered === undefined) {
			// 上次撤销登记后中断：只认同一会话、同一证据的验收记录，且会话必须已归档。
			const archived = entry.workspace !== undefined && Number(entry.workspace.archived) === 1;
			if (!archived || !acceptanceForSession(roamblocks, entry.session, expected, now))
				fail("同目录存在未登记的会话");
			continue;
		}
		if (registered.issue !== args.issue) fail("同目录登记行的 Issue 不一致");
		if (revocationState(paths, { id: registered.id, session: registered.session, port: located.port, scope: located.scope }) === "mismatch")
			fail("该登记已撤销");
		rows.push({
			id: registered.id,
			issue: registered.issue,
			session: registered.session,
			workspace: registered.workspace,
			archived: false,
		});
	}
	if (!rows.some((row) => row.id === args.id)) fail("登记行不在这个工作树的会话里");

	// 验收记录：同一目录的每一行都要有；交付方式（直合 / 组合）与集成凭据必须逐行一致。
	const records = rows.map((row) => acceptanceOf(roamblocks, bySession.get(row.session), expected, now));
	const deliveries = new Set(records.map((record) => record.delivery ?? "direct"));
	if (deliveries.size !== 1) fail("同目录验收记录的交付方式不一致");
	const integration = records[0].delivery === "integration" ? records[0].integration : null;
	if (integration !== null) {
		if (!isRecord(integration) || typeof integration.headRefOid !== "string" || !isRecord(integration.receipt))
			fail("验收记录的集成凭据不完整");
		for (const record of records)
			if (JSON.stringify(record.integration) !== JSON.stringify(integration)) fail("同目录验收记录的集成凭据不一致");
	}
	const keep = input.keep === undefined ? null : parseKeep(input.keep);

	let store;
	try {
		store = openStore(source);
		for (const entry of group) {
			const row = rows.find((candidate) => candidate.session === entry.session);
			if (row === undefined) continue;
			const archived = entry.workspace !== undefined && Number(entry.workspace.archived) === 1;
			row.archived = archived;
			if (archived) continue;
			const reason = idleReason(store, entry, now);
			if (reason !== null) fail(`${row.id} ${reason}`);
		}
	} finally {
		store?.close();
	}

	const host = deps.host ?? (await createHost({ source, port: located.port, piCli: input.piCli }));
	for (const row of rows) {
		const answer = await host.ask("inspect", row.session, args.folder);
		if (answer.kind !== "ok") fail(`${row.id} ${answer.reason}`);
		if (answer.archived !== row.archived) fail(`${row.id} 宿主与存储的归档状态不一致`);
	}

	const retirement = { inspectRetirement: deps.inspectRetirement, retireWorktree: deps.retireWorktree };
	if (retirement.inspectRetirement === undefined || retirement.retireWorktree === undefined) {
		const module = await loadRetirement();
		if (module === null) fail("缺少工作树回收模块");
		retirement.inspectRetirement ??= module.inspectRetirement;
		retirement.retireWorktree ??= module.retireWorktree;
	}
	const plan = {
		...args,
		file: located.file,
		port: located.port,
		scope: located.scope,
		expected,
		integration,
		keep,
		keepFile: input.keep,
		source,
		data: home,
		rows,
		group: group.map((entry) => entry.session),
		host,
		retirement,
		verifyInstance: verify,
		piCli: input.piCli,
		now,
	};
	await verifyFolder(plan.repo, plan.folder, plan.folderPresent);
	await verifyDelivery(plan);
	await callRetirement(retirement.inspectRetirement, retirementOptions(plan, false));
	plan.digest = digestOf(plan);
	return plan;
}

/**
 * 正式回收：先按组在宿主归档并从只读记录复核，再回收工作树，最后撤销对应登记。
 * 中途失败保留现场，可原样重试：已归档的会话、已移除的工作树和已撤销的登记在重试时都视为已完成。
 */
export async function retireRun(input, deps = {}) {
	const plan = await planRetirement(input, deps);
	if (typeof input.plan !== "string" || input.plan !== plan.digest) fail("现场已变化或缺少预检确认，请重新预检");
	const archived = [];
	for (const row of plan.rows) {
		if (row.archived) {
			archived.push(row.id);
			continue;
		}
		const answer = await plan.host.ask("archive", row.session, plan.folder);
		if (answer.kind !== "ok" || answer.archived !== true)
			fail(
				`归档未完成：${row.id} ${answer.kind === "blocked" ? answer.reason : "结果未确认"}（已归档 ${archived.length} 条，可重试）`,
			);
		let db;
		let sessions;
		try {
			db = openStore(plan.source);
			sessions = readSessions(db);
		} finally {
			db?.close();
		}
		const entry = sessions.get(row.session);
		if (entry?.workspace === undefined || Number(entry.workspace.archived) !== 1) fail(`归档结果未确认：${row.id}`);
		archived.push(row.id);
	}
	// 归档后复核：作用域、端口、来源、目录会话与宿主结果；工作树已移除时同样执行。
	await recheck(plan, true);
	await callRetirement(plan.retirement.retireWorktree, retirementOptions(plan, true));
	// 撤销登记：先在本端按预检逐行复核（沿用原有原因），再交给模块的「仅撤销预期身份」路径在登记写锁内做权威核对；
	// 未命中预期条目时不撤销任何东西，已撤销的行跳过。
	const roamblocks = canonicalDir(join(plan.data, "roamblocks"), "登记目录");
	const paths = registryPaths(roamblocks);
	for (const row of plan.rows) {
		const located = locateRun(paths, row.id);
		if (located === null) continue;
		if (located.file !== plan.file || located.port !== plan.port || !sameScope(located.scope, plan.scope))
			fail("登记作用域或端口已变化");
		if (located.row.session !== row.session || located.row.workspace !== row.workspace || located.row.issue !== row.issue)
			fail("登记已变化");
		if (revocationState(paths, { id: row.id, session: row.session, port: plan.port, scope: plan.scope }) === "mismatch")
			fail("该登记已撤销");
		const result = unregisterExpected({
			data: plan.data,
			source: plan.source,
			id: row.id,
			session: row.session,
			workspace: row.workspace,
			issue: row.issue,
			port: plan.port,
			file: plan.file,
			scope: plan.scope,
		});
		if (result.removed === null) continue;
	}
	return { digest: plan.digest, ids: plan.rows.map((row) => row.id), archived };
}

const FLAGS = new Set([
	"data",
	"source",
	"id",
	"repo",
	"folder",
	"branch",
	"head",
	"merge",
	"issue",
	"pr",
	"plan",
	"keep",
	"pi-cli",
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
	// 显式 CLI 入口先校验，再开始核对；参数名与模块字段一一对应。
	if (piCli !== undefined) resolvePiCli(piCli);
	const input = { ...options, piCli };
	if (command === "plan") {
		const plan = await planRetirement(input);
		if (options.json) console.log(JSON.stringify({ digest: plan.digest, ids: plan.rows.map((row) => row.id) }));
		else console.log(`plan ${plan.digest}\nrows ${plan.rows.map((row) => row.id).join(",")}`);
		return 0;
	}
	if (command === "apply") {
		const result = await retireRun(input);
		console.log(`retired ${result.ids.join(",")} archived ${result.archived.length}`);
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
			// 只输出已知的安全原因；回收模块的安全原因可能带本机路径，折叠私有字段但不吞掉原因。
			const message = error && error.safe === true ? foldPrivate(error.message) : "操作失败";
			console.error(`isolated-retire: ${message}`);
			process.exitCode = 1;
		},
	);
}

#!/usr/bin/env node
// 历史任务工作树回收（#34）：只读预检（plan）与显式接管回收（apply）。
//
// 背景：部分历史工作树早于任务账本，官方 `TaskTrees` 里没有登记，协调服务不会回收它们；这些目录里还留着被忽略的本机资料
// 和依赖目录联接，直接删除会丢资料，或者跟着联接写进、删掉目标目录。
//
// 固定参考实现（先核对再适配，见 docs/历史工作树回收.md）：
// - plugins/roamblocks-bunny/worktree.ts 的 `TaskTrees.release` / `verify` / `inspectTree` / `checkContents`：
//   Git 工作树身份、锁定与 prunable、进行中的 Git 操作、隐藏索引记录、逐项目录内容核对、普通 `git worktree remove`（无 --force）。
// - coordinator/delivery.ts 的 `Deliveries.proof`：合并提交恰有两个父提交且第二父提交等于任务头提交，合并提交必须在
//   `refs/remotes/origin/main` 之上，回执的仓库、Issue、分支、头提交、合并提交与目标主干都要匹配。
// - scripts/sync-task-pr.mjs：`tasks.sqlite` 只读打开（`readOnly: true`），官方回执字段与仓库地址。
// - scripts/isolated-runs.mjs：隔离 Pi 的 `server/store.sqlite` 只读打开，`pi.sessions.store:pi.sessions.agents` 与
//   `pi.sessions.store:pi.sessions.conversations` 的 `location` 记录会话真实工作目录。
//
// 历史路径（mode 省略或 "history"）必须同时满足：
// 1. 显式接管验收记录（`--takeover`）：绑定真实仓库、工作树路径与目录身份、分支、头提交、合并提交、Issue、PR，
//    写明验收人与验收结论，并逐项列出要保护的本机资料。
// 2. 可核对的合并回执（官方 `merged-pr` 目录或 `--receipt` 导入）：格式同 sync-task-pr.mjs，逐项交叉核对。
//    提交信息里的 `#编号` 不算凭据，PR 未核实也不允许回收。
// 3. 合并必须落在可信 `refs/remotes/origin/main` 第一父系上。直合时第二父提交等于头提交；经集成 PR 进入主线时，
//    必须用集成 PR 回执证明任务合并提交是该 PR 真实头提交的祖先，且该 PR 的合并提交在主线第一父系上、第二父提交等于其头提交。
// 4. 占用核对覆盖官方账本、任务会话记录、正式 Pi 与所有已知隔离 Pi 的真实会话工作目录（含路径别名与子目录）、
//    已登记隔离会话能否核实、Orca 管理与非本项目布局的目录。数据不全一律拒绝。
//
// isolated 模式只作为受信模块接口（CLI 不暴露）：调用方自行核验验收、PR 与隔离组归档，这里不做回执与文本匹配，
// 但归属、合并、占用、内容与联接保护全部保留，且必须提供 beforeRemove。
// 隔离预检时该组可以尚未归档；调用方通过 options.isolatedGroup = { source, sessions } 声明一组已核实的会话，
// 只有来源精确匹配、会话逐个列全且会话目录正好是本目录的绑定才放行，子目录、未列出的绑定、其他实例和
// 映射不到会话编号的对象仍然阻塞。删除前的最终复核会重新完整预检，异组占用照样阻塞。history 模式不接受该参数。
//
// 不做的事：不强制移除、不递归删除私有资料、不跟随目录联接写入或删除目标、不写官方账本、不放宽官方对普通任务工作树的保护、
// 不按文件夹名或提交文本认领工作树、不联网、不删除分支和历史。
//
// 用法（历史路径只有这两个命令，没有 mode 参数）：
//   node scripts/worktree-retirement.mjs plan  --repo <绝对路径> --folder <绝对路径> --branch <分支名> --head <完整哈希>
//        --merge <完整哈希> --issue <编号> --pr <编号> --takeover <验收记录> [--receipt <回执>] [--integration-receipt <回执>] [--json]
//   node scripts/worktree-retirement.mjs apply --repo <绝对路径> --folder <绝对路径> --branch <分支名> --head <完整哈希>
//        --merge <完整哈希> --issue <编号> --pr <编号> --takeover <验收记录> [--receipt <回执>] [--integration-receipt <回执>] [--json]
//
// 模块接口（供 #33 复用）：
//   export async function inspectRetirement(options)  只读预检，成功 resolve 计划，阻塞 reject
//   export async function retireWorktree(options)    正式回收，成功 resolve 结果，阻塞 reject
//   options = { repo, folder, branch, head, merge, issue, pr, mode?, beforeRemove?, keep?, isolatedGroup?, takeover?, receipt?, integrationReceipt? }
//   路径为绝对路径，head/merge 为完整哈希，branch 不带 refs/heads/，issue/pr 为数字。
//   mode 省略时为 "history"，此时必须提供 takeover。mode: "isolated" 必须提供 beforeRemove，可选 keep（[{path, kind}]）
//   与 isolatedGroup（{source, sessions}）。

import { execFile } from "node:child_process";
import { randomBytes } from "node:crypto";
import {
	appendFileSync,
	closeSync,
	existsSync,
	lstatSync,
	mkdirSync,
	openSync,
	readFileSync,
	readSync,
	readdirSync,
	readlinkSync,
	realpathSync,
	renameSync,
	writeFileSync,
} from "node:fs";
import { basename, dirname, isAbsolute, join, parse, relative, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";
import { promisify } from "node:util";

const run = promisify(execFile);
const windows = process.platform === "win32";
const VERSION = 1;
const OID = /^[0-9a-f]{40}(?:[0-9a-f]{24})?$/;
const BRANCH = /^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$/;
const REPOSITORY = "lmy414/RoamBlocks";
const MAX_FILE = 65_536;
const MAX_ENTRIES = 200_000;
const MAX_STORES = 1_024;
const MAX_DIRS = 200_000;
const MAX_KEEP = 64;
const MAX_GROUP = 256;
/** 官方合并证明使用的跟踪引用。本机 `refs/heads/main` 可能停在另一条线上，不作为可信主线。 */
const TRACKING = "refs/remotes/origin/main";
/** 官方 `TaskTrees.release` 逐项核对的进行中 Git 操作。 */
const IN_PROGRESS = [
	"MERGE_HEAD",
	"CHERRY_PICK_HEAD",
	"REVERT_HEAD",
	"rebase-merge",
	"rebase-apply",
	"sequencer",
	"BISECT_LOG",
	"index.lock",
	"HEAD.lock",
];
const STORE = [".local", "pi-roam", "roamblocks"];
const QUARANTINE = "worktree-retirement";
/** 与官方 0.3.14 scripts/isolated-runs.mjs 的登记清单规则一致。 */
const INSTANCES_DIR = "isolated-instances";
const MAX_INSTANCES = 16;
const MAX_RUNS = 64;
const MAX_LABEL = 200;
const MAX_TEXT = 500;
const REGISTRY_ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const SCHEME = /[a-z][a-z0-9+.-]*:\/\//i;
const CONTROL = /[\u0000-\u001f\u007f]/;
const INSTANCE_FILE = /^([1-9]\d{0,4})\.json$/;
const isCount = (value) => typeof value === "number" && Number.isSafeInteger(value) && value >= 1;
const isPort = (value) => isCount(value) && value <= 65535;
const AGENTS = "pi.sessions.store:pi.sessions.agents";
const CONVERSATIONS = "pi.sessions.store:pi.sessions.conversations";
const KINDS = new Set(["local", "junction"]);

const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);
const samePath = (a, b) => relative(a, b) === "";
const escapeRegExp = (value) => value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

function fail(message, blockers) {
	const error = new Error(message);
	error.safe = true;
	if (blockers) error.blockers = blockers;
	return error;
}

function blocked(problems) {
	const list = [...new Set(problems)];
	return fail(`历史工作树回收被阻塞：\n- ${list.join("\n- ")}`, list);
}

// 与官方 worktree.ts 的 git() 相同的隔离环境：隔离宿主 Git 配置、关闭 hooks、不取可选锁（预检不得改动索引）。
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
	const options = [
		"--no-pager",
		"--no-optional-locks",
		"--no-lazy-fetch",
		"-c",
		`core.hooksPath=${windows ? "NUL" : "/dev/null"}`,
		"-c",
		"core.fsmonitor=false",
		"-c",
		"core.untrackedCache=false",
		"-c",
		"core.sparseCheckout=false",
		"-c",
		"submodule.recurse=false",
	];
	try {
		const { stdout } = await run("git", [...options, "-C", cwd, ...args], {
			cwd: parse(cwd).root,
			env,
			shell: false,
			windowsHide: true,
			maxBuffer: 64 * 1024 * 1024,
		});
		return stdout;
	} catch {
		throw fail(`Git ${args[0]} 失败，请检查工作树和仓库状态`);
	}
}

async function gitOk(cwd, ...args) {
	try {
		await git(cwd, ...args);
		return true;
	} catch {
		return false;
	}
}

function absolute(value, label) {
	if (typeof value !== "string" || !value || !isAbsolute(value) || /[\r\n\0]/.test(value) || /^[/\\]{2}/.test(value))
		throw fail(`${label}需为绝对路径`);
	if (windows && !/^[a-z]:[\\/]/i.test(value)) throw fail(`${label}需为绝对路径`);
	return resolve(value);
}

function plainFile(file) {
	try {
		const info = lstatSync(file);
		if (!info.isFile() || info.isSymbolicLink() || info.size > MAX_FILE) return null;
		if (!samePath(realpathSync(file), file)) return null;
		return readFileSync(file, "utf8");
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

function realDirectory(dir) {
	try {
		const info = lstatSync(dir);
		return info.isDirectory() && !info.isSymbolicLink() && samePath(realpathSync(dir), dir);
	} catch {
		return false;
	}
}

/** 用 lstat 判断路径是否存在：悬空链接也算存在，不能当作没有。 */
function present(target) {
	try {
		lstatSync(target);
		return true;
	} catch {
		return false;
	}
}

function identity(dir) {
	try {
		const info = lstatSync(dir, { bigint: true });
		if (!info.isDirectory() || info.isSymbolicLink() || !info.ino) return null;
		return `${info.dev}:${info.ino}`;
	} catch {
		return null;
	}
}

/** 路径别名归一：存在时取真实路径，再按平台规则比较大小写与分隔符。 */
function canonical(target) {
	try {
		return realpathSync(target);
	} catch {
		return resolve(target);
	}
}

/** b 是否落在 a 之内（含相等）。用于会话目录与工作树的双向保护判断。 */
function within(a, b) {
	const rel = relative(canonical(a), canonical(b));
	return rel === "" || (!rel.startsWith("..") && !isAbsolute(rel));
}

function normalizeKeep(value, label) {
	if (!Array.isArray(value) || value.length > MAX_KEEP) throw fail(`${label}需为不超过 ${MAX_KEEP} 项的数组`);
	const seen = new Set();
	return value.map((item) => {
		if (!isRecord(item)) throw fail(`${label}条目格式不符`);
		const path = item.path;
		if (
			typeof path !== "string" ||
			!path ||
			path.length > 200 ||
			path.startsWith("/") ||
			path.includes("\\") ||
			path.split("/").some((part) => !part || part === "." || part === "..")
		)
			throw fail(`${label}的 path 需为工作树内的相对路径`);
		if (!KINDS.has(item.kind)) throw fail(`${label}的 kind 只接受 local 或 junction`);
		if (seen.has(path)) throw fail(`${label}含重复路径`);
		seen.add(path);
		return { path, kind: item.kind };
	});
}

function normalize(options) {
	if (!isRecord(options)) throw fail("缺少参数");
	const mode = options.mode === undefined ? "history" : options.mode;
	if (mode !== "history" && mode !== "isolated") throw fail("mode 只接受 history 或 isolated");
	const branch = options.branch;
	if (
		typeof branch !== "string" ||
		!BRANCH.test(branch) ||
		branch.startsWith("refs/") ||
		branch.includes("..") ||
		branch.includes("//") ||
		branch.endsWith("/") ||
		branch.endsWith(".lock")
	)
		throw fail("branch 需为不带 refs/heads/ 的分支名");
	for (const key of ["head", "merge"]) {
		if (typeof options[key] !== "string" || !OID.test(options[key])) throw fail(`${key} 需为完整提交哈希`);
	}
	for (const key of ["issue", "pr"]) {
		if (!Number.isSafeInteger(options[key]) || options[key] < 1) throw fail(`${key} 需为正整数`);
	}
	if (options.beforeRemove !== undefined && typeof options.beforeRemove !== "function")
		throw fail("beforeRemove 需为函数");
	let isolatedGroup = null;
	let integrationReceipt = null;
	if (mode === "isolated") {
		if (typeof options.beforeRemove !== "function") throw fail("isolated 模式必须提供 beforeRemove 复核");
		for (const key of ["takeover", "receipt"]) {
			if (options[key] !== undefined) throw fail(`isolated 模式不接受 ${key}`);
		}
		// 组合交付的可信凭据是集成 PR 回执对象（由 #33 定位并逐次复核后交过来），不是文件路径。
		if (options.integrationReceipt !== undefined) {
			if (!isRecord(options.integrationReceipt)) throw fail("isolated 模式的 integrationReceipt 需为 GitHub 回执对象");
			integrationReceipt = options.integrationReceipt;
		}
		if (options.isolatedGroup !== undefined) {
			const group = options.isolatedGroup;
			if (!isRecord(group)) throw fail("isolatedGroup 需为对象");
			if (!Array.isArray(group.sessions) || group.sessions.length === 0 || group.sessions.length > MAX_GROUP)
				throw fail(`isolatedGroup.sessions 需为 1 到 ${MAX_GROUP} 项的数组`);
			const sessions = [
				...new Set(
					group.sessions.map((value) => {
						if (typeof value !== "string" || !value || value.length > 200 || /[\u0000-\u001f\u007f]/.test(value))
							throw fail("isolatedGroup.sessions 条目格式不符");
						return value;
					}),
				),
			];
			isolatedGroup = { source: absolute(group.source, "isolatedGroup.source"), sessions };
		}
	} else {
		if (options.isolatedGroup !== undefined) throw fail("history 模式不接受 isolatedGroup");
		if (typeof options.takeover !== "string" || !options.takeover) throw fail("历史路径必须提供 takeover 验收记录");
	}
	return {
		mode,
		repo: absolute(options.repo, "repo"),
		folder: absolute(options.folder, "folder"),
		branch,
		head: options.head,
		merge: options.merge,
		issue: options.issue,
		pr: options.pr,
		beforeRemove: options.beforeRemove,
		isolatedGroup,
		integrationReceipt,
		keep: options.keep === undefined ? null : normalizeKeep(options.keep, "keep"),
		takeover: options.takeover === undefined ? null : absolute(options.takeover, "takeover"),
		receipt: options.receipt === undefined ? null : absolute(options.receipt, "receipt"),
		integrationReceiptPath:
			mode === "history" && options.integrationReceipt !== undefined
				? absolute(options.integrationReceipt, "integrationReceipt")
				: null,
	};
}

function token(input) {
	const name = `${input.branch.replace(/[^A-Za-z0-9._-]/g, "-")}-${input.head.slice(0, 12)}`;
	if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$/.test(name)) throw fail("无法生成本次回收的记录目录名");
	return name;
}

function storeDir(repo) {
	return join(repo, ...STORE);
}

/** 本次回收自己的记录目录：与官方账本分开，只写在这里。 */
function quarantineDir(input) {
	return join(input.repo, ".local", QUARANTINE, token(input));
}

function readJsonFile(file, label, problems) {
	const text = plainFile(file);
	if (text === null) {
		problems.push(`${label}不可读或不是普通文件`);
		return null;
	}
	const doc = parseJson(text);
	if (!isRecord(doc)) {
		problems.push(`${label}格式不符`);
		return null;
	}
	return doc;
}

function readOfficialReceipts(repo, problems) {
	const dir = join(storeDir(repo), "merged-pr");
	let names;
	try {
		names = readdirSync(dir, { withFileTypes: true });
	} catch (error) {
		if (error.code === "ENOENT") return [];
		problems.push("官方合并回执目录不可读");
		return [];
	}
	const receipts = [];
	for (const entry of names) {
		if (!entry.isFile() || !entry.name.endsWith(".json")) continue;
		const doc = readJsonFile(join(dir, entry.name), `官方合并回执 ${entry.name}`, problems);
		if (doc) receipts.push({ source: `merged-pr/${entry.name}`, doc });
	}
	return receipts;
}

function readLedger(repo, problems) {
	const file = join(storeDir(repo), "tasks.sqlite");
	if (!present(file)) return { tasks: [], trees: [], directory: null };
	let db;
	try {
		db = new DatabaseSync(file, { readOnly: true });
		const tables = new Set(
			db
				.prepare("SELECT name FROM sqlite_master WHERE type='table'")
				.all()
				.map((row) => row.name),
		);
		if (!tables.has("book")) {
			problems.push("官方任务账本缺少 book 表");
			return { tasks: [], trees: [], directory: null };
		}
		const row = db.prepare("SELECT data FROM book WHERE id=1").get();
		const data = row ? parseJson(row.data) : null;
		const tasks = isRecord(data) && Array.isArray(data.tasks) ? data.tasks.filter(isRecord) : [];
		// 官方账本把项目工作目录记成 JSON.stringify([realpath, dev, ino])，不是数组。
		const raw = isRecord(data) && isRecord(data.workspace) ? data.workspace.directory : null;
		let directory = null;
		if (typeof raw === "string") {
			const parsed = parseJson(raw);
			if (Array.isArray(parsed) && typeof parsed[0] === "string") directory = parsed[0];
		} else if (Array.isArray(raw) && typeof raw[0] === "string") directory = raw[0];
		const trees = tables.has("bunny_worktrees")
			? db
					.prepare("SELECT repo, folder, branch, status FROM bunny_worktrees")
					.all()
					.map((r) => ({ ...r }))
			: [];
		return { tasks, trees, directory };
	} catch {
		problems.push("官方任务账本不可读");
		return { tasks: [], trees: [], directory: null };
	} finally {
		try {
			db?.close();
		} catch {}
	}
}

function readSessions(repo, problems) {
	const dir = join(storeDir(repo), "task-sessions");
	let names;
	try {
		names = readdirSync(dir, { withFileTypes: true });
	} catch (error) {
		if (error.code === "ENOENT") return [];
		problems.push("官方任务会话目录不可读");
		return [];
	}
	const sessions = [];
	for (const entry of names) {
		if (!entry.isFile()) continue;
		const text = plainFile(join(dir, entry.name));
		if (text === null) {
			problems.push(`官方任务会话记录不可读：${entry.name}`);
			continue;
		}
		const doc = parseJson(text);
		sessions.push({ name: entry.name, text, doc: isRecord(doc) ? doc : null });
	}
	return sessions;
}

function manifestText(value, max = MAX_TEXT) {
	return (
		typeof value === "string" &&
		value.length > 0 &&
		value.length <= max &&
		!SCHEME.test(value) &&
		!CONTROL.test(value) &&
		value.isWellFormed()
	);
}

/** 按官方 0.3.14 的规则严格校验一份登记清单；损坏、端口不符或身份冲突都保留现场。 */
function readManifest(file, label, port, problems) {
	const text = plainFile(file);
	if (text === null) {
		problems.push(`${label}不可读或不是普通文件`);
		return null;
	}
	const doc = parseJson(text);
	if (!isRecord(doc) || doc.version !== 1) {
		problems.push(`${label}格式不符`);
		return null;
	}
	for (const key of ["owner", "root", "botId", "projectId"]) {
		if (!manifestText(doc[key])) {
			problems.push(`${label}作用域格式不符`);
			return null;
		}
	}
	if (!isPort(doc.port)) {
		problems.push(`${label}端口格式不符`);
		return null;
	}
	if (port !== undefined && doc.port !== port) {
		problems.push(`${label}端口与文件名不符`);
		return null;
	}
	if (!Array.isArray(doc.runs) || doc.runs.length > MAX_RUNS) {
		problems.push(`${label}格式不符`);
		return null;
	}
	const ids = new Set();
	const sessions = new Set();
	const runs = [];
	for (const raw of doc.runs) {
		if (!isRecord(raw) || typeof raw.id !== "string" || !REGISTRY_ID.test(raw.id)) {
			problems.push(`${label}的 id 格式不符`);
			return null;
		}
		if (!isCount(raw.issue) || !manifestText(raw.label, MAX_LABEL)) {
			problems.push(`${label}的 issue 或 label 格式不符`);
			return null;
		}
		if (typeof raw.session !== "string" || !UUID.test(raw.session) || raw.workspace !== raw.session) {
			problems.push(`${label}的 session 与 workspace 不是同一会话工作区`);
			return null;
		}
		if (ids.has(raw.id.toLowerCase()) || sessions.has(raw.session.toLowerCase())) {
			problems.push(`${label}含重复标识`);
			return null;
		}
		ids.add(raw.id.toLowerCase());
		sessions.add(raw.session.toLowerCase());
		runs.push({ id: raw.id, session: raw.session });
	}
	return { scope: `${doc.owner}\n${doc.root}\n${doc.botId}\n${doc.projectId}`, port: doc.port, runs };
}

function readRegistry(repo, problems) {
	const dir = storeDir(repo);
	const manifests = [];
	const legacy = join(dir, "isolated-runs.json");
	if (present(legacy)) {
		const doc = readManifest(legacy, "隔离会话登记清单", undefined, problems);
		if (doc) manifests.push({ file: "isolated-runs.json", ...doc });
	}
	const instancesDir = join(dir, INSTANCES_DIR);
	if (present(instancesDir)) {
		if (!realDirectory(instancesDir)) {
			problems.push("实例登记清单目录不是普通目录");
			return [];
		}
		let names;
		try {
			names = readdirSync(instancesDir);
		} catch {
			problems.push("实例登记清单目录不可读");
			return [];
		}
		let count = 0;
		for (const name of [...names].sort()) {
			const match = INSTANCE_FILE.exec(name);
			if (!match || !isPort(Number(match[1]))) continue;
			if (++count > MAX_INSTANCES) {
				problems.push("实例登记清单份数超出上限，无法确认没有遗漏");
				return [];
			}
			const doc = readManifest(join(instancesDir, name), `实例登记清单 ${name}`, Number(match[1]), problems);
			if (doc) manifests.push({ file: name, ...doc });
		}
	}
	if (new Set(manifests.map((item) => item.scope)).size > 1) {
		problems.push("隔离登记清单作用域不一致，保留现场");
		return [];
	}
	const ids = new Set();
	const sessions = new Set();
	const rows = [];
	for (const manifest of manifests) {
		for (const run of manifest.runs) {
			const id = run.id.toLowerCase();
			const session = run.session.toLowerCase();
			if (ids.has(id) || sessions.has(session)) {
				problems.push(`隔离登记跨清单身份冲突（${manifest.file}）：${run.id}`);
				continue;
			}
			ids.add(id);
			sessions.add(session);
			rows.push({ id: run.id, session: run.session, port: manifest.port, file: manifest.file });
		}
	}
	return rows;
}

/** 读文件头判断是不是真实的 SQLite 存储：true 是，false 不是（同名瞬时文件），null 读不出来。 */
function sqliteStore(file) {
	let fd;
	try {
		fd = openSync(file, "r");
	} catch (error) {
		return error && (error.code === "ENOENT" || error.code === "ENOTDIR") ? false : null;
	}
	try {
		const head = Buffer.alloc(16);
		const size = readSync(fd, head, 0, 16, 0);
		return size === 16 && head.toString("latin1") === "SQLite format 3\0";
	} catch {
		return null;
	} finally {
		try {
			closeSync(fd);
		} catch {}
	}
}

/** 逐级 lstat：路径上不能有联接，最后一级必须是真实目录。不跟随、不写入。 */
function realDirectoryChain(path) {
	const base = parse(path).root;
	let current = base;
	for (const part of path.slice(base.length).split(/[\\/]/).filter(Boolean)) {
		current = join(current, part);
		let info;
		try {
			info = lstatSync(current);
		} catch {
			return false;
		}
		if (info.isSymbolicLink() || !info.isDirectory()) return false;
	}
	return true;
}

/**
 * 内部别名是否已被本次枚举覆盖：只用已收集的链接元数据有界解析链，不经联接访问文件系统；
 * 最终落点必须每一级都是本次枚举过的真实目录。
 */
function resolveChain(start, root, walked, links, key, maxHops = 8) {
	let path = start;
	const followed = new Set();
	let hops = 0;
	for (;;) {
		const rel = relative(root, path);
		if (rel === "") return true;
		if (rel.startsWith("..") || isAbsolute(rel)) return false;
		const parts = rel.split(/[\\/]/).filter(Boolean);
		let current = root;
		let redirect = null;
		for (let index = 0; index < parts.length; index++) {
			const next = join(current, parts[index]);
			const id = key(next);
			const target = links.get(id);
			if (target !== undefined) {
				if (target === null || followed.has(id) || ++hops > maxHops) return false;
				followed.add(id);
				// 中途遇到联接时，剩余路径必须接在联接目标之后继续核实，不能丢。
				const base = isAbsolute(target) ? resolve(target) : resolve(current, target);
				redirect = parts.slice(index + 1).reduce((accumulated, part) => join(accumulated, part), base);
				break;
			}
			if (!walked.has(id)) return false;
			current = next;
		}
		if (redirect === null) return true;
		path = redirect;
	}
}

/**
 * 官方 Pi 测试 provider 联接：来源布局是已枚举的真实 shipped 目录下的 faux-model-provider，
 * 目标必须正好是仓库内的固定 provider 路径，且目标路径上没有联接。不做泛化。
 */
function isOfficialTestProvider(link, target, repo, walked, key) {
	if (link.name !== "faux-model-provider" || basename(link.parent) !== "shipped") return false;
	if (!walked.has(key(link.parent))) return false;
	const expected = join(
		repo,
		"plugins",
		"roamblocks-starter",
		"node_modules",
		"@earendil-works",
		"pi-roam",
		"src",
		"api",
		"v1",
		"testing",
		"faux-model-provider",
	);
	if (!samePath(target, expected)) return false;
	return realDirectoryChain(expected);
}

/**
 * 本仓库升级测试遗留的依赖联接。实测形状：链接位于
 * <仓库>/.local/issue-<编号>-checks-<随机>/<宿主目录>/update-<随机>/.local/roam，
 * 宿主目录名是 <仓库名>-task-checkouts 或 <仓库名>-issue-<编号>；
 * 目标是 <仓库同级>/<仓库名>-<合法后缀>/.local/roam。
 * 只有同级历史树本身 lstat ENOENT 才能证明已消失；树在而 .local 或 roam 不在仍然阻断。
 */
function isVanishedUpgradeLink(link, target, repo, walked, links, key) {
	if (link.name !== "roam" || basename(link.parent) !== ".local") return false;
	const updateDir = dirname(link.parent);
	if (!/^update-[A-Za-z0-9_-]+$/.test(basename(updateDir))) return false;
	const host = dirname(updateDir);
	const repoName = basename(repo);
	const hostName = basename(host);
	if (hostName !== `${repoName}-task-checkouts` && !new RegExp(`^${escapeRegExp(repoName)}-issue-\\d+$`).test(hostName))
		return false;
	const checks = dirname(host);
	if (!/^issue-\d+-checks-[A-Za-z0-9_-]+$/.test(basename(checks))) return false;
	const localRoot = join(repo, ".local");
	if (!samePath(dirname(checks), localRoot)) return false;
	// 链接自身的各级父目录必须是本次枚举过的真实目录，路径上不经过联接。
	let current = localRoot;
	for (const part of relative(localRoot, link.parent).split(/[\\/]/).filter(Boolean)) {
		current = join(current, part);
		const id = key(current);
		if (links.has(id) || !walked.has(id)) return false;
	}
	if (!isAbsolute(target) || /^[/\\]{2}/.test(target)) return false;
	if (basename(target) !== "roam" || basename(dirname(target)) !== ".local") return false;
	const tree = dirname(dirname(target));
	const siblingRoot = dirname(repo);
	if (!samePath(dirname(tree), siblingRoot)) return false;
	if (!new RegExp(`^${escapeRegExp(repoName)}-[A-Za-z0-9][A-Za-z0-9._-]*$`).test(basename(tree))) return false;
	// 仓库同级目录本身必须是真实目录，路径上不经过联接。
	let parent;
	try {
		parent = lstatSync(siblingRoot);
	} catch {
		return false;
	}
	if (parent.isSymbolicLink() || !parent.isDirectory()) return false;
	try {
		lstatSync(tree);
	} catch (error) {
		return Boolean(error) && error.code === "ENOENT";
	}
	// 树还在：.local 或 roam 缺失也一律阻断。
	return false;
}

/** 已知旧表的 conversations 只有这四列，没有 location。 */
const OLD_CONVERSATION_COLUMNS = ["agentThing", "run", "lastActivityAt", "archived"];

function tableColumns(db, table) {
	return new Set(
		db
			.prepare(`PRAGMA table_info("${table}")`)
			.all()
			.map((row) => String(row.name)),
	);
}

/**
 * 只读读取一个 Pi 数据存储的会话工作目录。现代表两处都有 location；
 * 已知旧表的 conversations 没有 location，只有在同一个只读快照里确认它确实为空时才接受，
 * 且 agents 的全部占用照常核对，绝不跳过该库。其它形状、损坏或取证失败一律返回原因。
 */
function readStore(source) {
	let db;
	try {
		db = new DatabaseSync(join(source, "server", "store.sqlite"), { readOnly: true });
		db.exec("BEGIN");
		const agentColumns = tableColumns(db, AGENTS);
		if (!["agentThing", "session", "location"].every((name) => agentColumns.has(name)))
			return { reason: "agents 列缺失或形状未知" };
		const agents = db.prepare(`SELECT agentThing, session, location FROM "${AGENTS}"`).all();
		const conversationColumns = tableColumns(db, CONVERSATIONS);
		let conversations;
		if (conversationColumns.has("location")) {
			conversations = db.prepare(`SELECT agentThing, location FROM "${CONVERSATIONS}"`).all();
		} else if (
			conversationColumns.size === OLD_CONVERSATION_COLUMNS.length &&
			OLD_CONVERSATION_COLUMNS.every((name) => conversationColumns.has(name))
		) {
			const total = db.prepare(`SELECT COUNT(*) AS total FROM "${CONVERSATIONS}"`).get();
			if (!total || Number(total.total) !== 0) return { reason: "已知旧表 conversations 非空" };
			conversations = [];
		} else {
			return { reason: "conversations 形状未知" };
		}
		db.exec("COMMIT");
		return { agents, conversations };
	} catch {
		return { reason: "不可读或取证失败" };
	} finally {
		try {
			db?.close();
		} catch {}
	}
}

/** 枚举仓库 `.local` 下所有 Pi 数据目录（含正式与隔离实例），只读读取会话真实工作目录。 */
function scanStores(repo, problems) {
	const root = join(repo, ".local");
	const found = [];
	const walked = new Set();
	const links = new Map();
	const pending = [];
	let dirs = 0;
	let incomplete = false;
	// 枚举途中目录消失是正常的瞬时状态；其他读取错误才算无法核实。
	const benign = (error) => error && (error.code === "ENOENT" || error.code === "ENOTDIR");
	const key = (target) => {
		const full = resolve(target);
		return windows ? full.toLowerCase() : full;
	};
	const walk = (dir) => {
		if (dirs++ > MAX_DIRS || found.length > MAX_STORES) return;
		walked.add(key(dir));
		let entries;
		try {
			entries = readdirSync(dir, { withFileTypes: true });
		} catch (error) {
			if (!benign(error)) incomplete = true;
			return;
		}
		for (const entry of entries) {
			const next = join(dir, entry.name);
			let info;
			try {
				info = lstatSync(next);
			} catch (error) {
				if (!benign(error)) incomplete = true;
				continue;
			}
			// 链接一律不遍历：只记路径与目标字符串，稍后统一判断。
			if (info.isSymbolicLink()) {
				let target = null;
				try {
					target = readlinkSync(next);
				} catch {
					target = null;
				}
				links.set(key(next), target);
				pending.push({ path: next, parent: dir, name: entry.name, target });
				continue;
			}
			if (!info.isDirectory()) continue;
			// 真实目录无论名字如何都要核对是否含数据存储，不按名字豁免。
			let server = null;
			try {
				server = lstatSync(join(next, "server"));
			} catch (error) {
				if (!benign(error)) incomplete = true;
			}
			if (server) {
				if (server.isSymbolicLink()) incomplete = true;
				else if (server.isDirectory()) {
					const store = join(next, "server", "store.sqlite");
					let file = null;
					try {
						file = lstatSync(store);
					} catch (error) {
						if (!benign(error)) incomplete = true;
					}
					if (file) {
						if (file.isSymbolicLink()) incomplete = true;
						else if (file.isFile()) {
							const real = sqliteStore(store);
							if (real === null) incomplete = true;
							else if (real) found.push(next);
						}
					}
				}
			}
			walk(next);
		}
	};
	try {
		const info = lstatSync(root);
		if (info.isSymbolicLink() || !info.isDirectory()) incomplete = true;
		else walk(root);
	} catch (error) {
		if (!benign(error)) incomplete = true;
	}
	if (dirs > MAX_DIRS || found.length > MAX_STORES) {
		problems.push("隔离源枚举超出上限，无法确认没有占用");
		return { rows: [], sessions: new Map() };
	}
	// 链接只在证明成立时略过：依赖目录与 Pi 插件条目有明确语义；内部别名用元数据有界解析链；
	// 官方测试 provider 与升级测试遗留依赖按各自的严格规则判断。其余一律按无法核实拒绝。
	for (const link of pending) {
		if (link.name === "node_modules") continue;
		if (basename(link.parent) === "plugins") continue;
		if (link.target === null) {
			incomplete = true;
			continue;
		}
		const target = isAbsolute(link.target) ? resolve(link.target) : resolve(link.parent, link.target);
		if (resolveChain(target, root, walked, links, key)) continue;
		if (isOfficialTestProvider(link, target, repo, walked, key)) continue;
		if (isVanishedUpgradeLink(link, target, repo, walked, links, key)) continue;
		incomplete = true;
	}
	if (incomplete) {
		problems.push("有 Pi 数据目录来源无法枚举或不可核实，无法确认没有占用");
		return { rows: [], sessions: new Map() };
	}
	const official = join(repo, ".local", "pi-roam");
	if (!found.some((dir) => samePath(dir, official))) {
		problems.push("找不到正式 Pi 数据目录，无法核对其会话工作目录");
		return { rows: [], sessions: new Map() };
	}
	const rows = [];
	const sessions = new Map();
	for (const source of found) {
		const read = readStore(source);
		if (!Array.isArray(read.agents)) {
			problems.push(`Pi 数据目录${read.reason}：${basename(source)}`);
			continue;
		}
		const { agents, conversations } = read;
		// conversation 只记 agentThing，会话编号必须经同一实例的 agents 表映射；映射不到就是未核对象。
		const byAgent = new Map(agents.map((row) => [row.agentThing, row.session]));
		const known = new Set();
		for (const row of agents) if (typeof row.session === "string" && row.session) known.add(row.session);
		sessions.set(canonical(source), known);
		for (const [session, location] of [
			...agents.map((row) => [row.session, row.location]),
			...conversations.map((row) => [byAgent.get(row.agentThing) ?? null, row.location]),
		]) {
			const parsed = typeof location === "string" ? parseJson(location) : null;
			const folder = isRecord(parsed) && typeof parsed.folder === "string" ? parsed.folder : null;
			rows.push({ source, session: typeof session === "string" && session ? session : null, folder });
		}
	}
	return { rows, sessions };
}

/** 占用与会话绑定：官方登记、未结任务、任务会话记录、正式与隔离 Pi 的真实会话工作目录、非本项目布局一律保护。 */
function checkOccupancy(input, records, problems) {
	const { repo, folder } = input;
	for (const tree of records.ledger.trees) {
		if (typeof tree.folder === "string" && samePath(canonical(tree.folder), canonical(folder)) && tree.status !== "released")
			problems.push("该目录是官方登记的普通任务工作树，只能由协调服务回收");
	}
	for (const task of records.ledger.tasks) {
		const delivery = isRecord(task.delivery) ? task.delivery : null;
		const checkout = isRecord(task.checkout) ? task.checkout : null;
		const sameFolder = (value) => typeof value === "string" && samePath(canonical(value), canonical(folder));
		const bound =
			(delivery && delivery.branch === input.branch) ||
			(checkout && checkout.branch === input.branch) ||
			sameFolder(task.checkout) ||
			sameFolder(delivery && delivery.folder) ||
			sameFolder(checkout && checkout.folder);
		if (!bound) continue;
		if (task.state !== "closed") problems.push(`任务 ${task.id} 仍未结案（${task.state}），不能接管`);
		else if (delivery && delivery.released !== true) problems.push(`任务 ${task.id} 的官方回收尚未完成，不能接管`);
	}
	if (records.ledger.directory && within(folder, records.ledger.directory))
		problems.push("目录落在官方账本登记的项目工作目录之内");
	for (const session of records.sessions) {
		const bound =
			(session.doc && typeof session.doc.folder === "string" && samePath(canonical(session.doc.folder), canonical(folder))) ||
			(typeof session.text === "string" && session.text.toLowerCase().includes(folder.toLowerCase()));
		if (bound) problems.push(`目录仍绑定任务会话记录 ${session.name}`);
	}
	// 隔离组：只有受信任的 isolated 调用方可以声明一组已归档会话。来源必须精确匹配、会话必须逐个列全、
	// 且会话目录必须正好是本目录；子目录、未列出的绑定、其他实例和映射不到会话编号的对象一律阻塞。
	const group = input.isolatedGroup;
	const groupSource = group ? canonical(group.source) : null;
	const groupSessions = group ? new Set(group.sessions) : null;
	if (group) {
		const known = records.stores.sessions.get(groupSource);
		if (!known) problems.push("隔离组来源不在已核对的 Pi 数据目录中");
		else {
			for (const session of group.sessions) {
				if (!known.has(session)) problems.push(`隔离组会话 ${session} 在该来源中找不到`);
			}
		}
	}
	// 会话工作目录等于本目录（含路径别名）或落在本目录之内：即使会话离线也保护。
	for (const row of records.stores.rows) {
		if (!row.folder) continue;
		if (!within(folder, row.folder)) continue;
		const exact = samePath(canonical(row.folder), canonical(folder));
		const allowed =
			group !== null &&
			exact &&
			row.session !== null &&
			groupSessions.has(row.session) &&
			samePath(canonical(row.source), groupSource);
		if (!allowed) problems.push(`Pi 会话仍绑定该目录或其子目录（${basename(row.source)}）`);
	}
	const known = new Set(records.stores.rows.map((row) => row.session).filter(Boolean));
	for (const entry of records.registry) {
		if (!entry.session) {
			problems.push("隔离会话登记清单含无效条目");
			continue;
		}
		if (!known.has(entry.session))
			problems.push(`已登记的隔离会话 ${entry.id || entry.session} 无法在任何 Pi 数据目录中核实`);
	}
	// 非本项目布局与 Orca 管理的目录不接管。
	const layout = samePath(dirname(folder), dirname(repo)) || within(join(repo, ".local", "worktrees"), folder);
	if (!layout) problems.push("目录不在本项目历史工作树布局内（仓库同级目录或仓库 .local/worktrees）");
	if (folder.split(/[\\/]/).some((part) => part.toLowerCase() === "orca"))
		problems.push("目录由 Orca 管理，不能由本工具回收");
}

function checkPointer(file, prefix, target, problems, label) {
	const text = plainFile(file);
	if (text === null) {
		problems.push(`${label} 不是可读的普通文件`);
		return;
	}
	const value = text.replace(/\r?\n$/, "");
	const dest = value.slice(prefix.length);
	if (!value.startsWith(prefix) || !isAbsolute(dest) || /[\r\n\0]/.test(dest) || !samePath(dest, target))
		problems.push(`${label} 与仓库登记不符`);
}

/** Git 事实核验：工作树归属、分支、头提交、合并双亲与可信主线第一父系。 */
async function checkGit(input, problems) {
	const { repo, folder, branch, head, merge } = input;
	if (!realDirectory(repo)) {
		problems.push("repo 需为真实的 Git 仓库目录");
		return null;
	}
	if (!realDirectory(join(repo, ".git"))) {
		problems.push("repo 的 .git 需为真实目录");
		return null;
	}
	const top = (await git(repo, "rev-parse", "--show-toplevel")).trimEnd();
	if (!samePath(top, repo)) {
		problems.push("repo 需为 Git 仓库根目录");
		return null;
	}
	if (samePath(folder, repo)) problems.push("拒绝接管主工作区");
	const up = relative(folder, repo);
	if (up !== "" && !up.startsWith("..") && !isAbsolute(up)) problems.push("目录不能是仓库的上级目录");
	const inside = relative(folder, process.cwd());
	if (inside === "" || (!inside.startsWith("..") && !isAbsolute(inside))) problems.push("当前进程正在使用该目录");
	if (!realDirectory(folder)) {
		problems.push("目录不存在、不是真实目录或已被链接替换");
		return null;
	}
	const id = identity(folder);
	if (!id) {
		problems.push("无法核验工作树目录身份");
		return null;
	}
	const admin = join(repo, ".git", "worktrees", basename(folder));
	if (!realDirectory(admin)) {
		problems.push("仓库中没有该目录的 Git 工作树登记");
		return null;
	}
	const listing = (await git(repo, "worktree", "list", "--porcelain", "-z")).split("\0\0").map((row) => row.split("\0"));
	const entry = listing.find((row) => row[0]?.startsWith("worktree ") && samePath(row[0].slice(9), folder));
	if (!entry) {
		problems.push("目录不是本仓库登记的 Git 工作树");
		return null;
	}
	if (entry.some((field) => /^(?:locked|prunable|detached)/.test(field)))
		problems.push("工作树已锁定、可清理或处于分离头，不能接管");
	if (!entry.includes(`branch refs/heads/${branch}`)) problems.push("工作树当前分支与声明不符");
	if (!entry.includes(`HEAD ${head}`)) problems.push("工作树 HEAD 与声明的头提交不符");
	checkPointer(join(folder, ".git"), "gitdir: ", admin, problems, "工作树 .git 指针");
	checkPointer(join(admin, "gitdir"), "", join(folder, ".git"), problems, "工作树登记的 gitdir");
	const common = (await git(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")).trimEnd();
	if (!samePath(common, join(repo, ".git"))) problems.push("工作树所属仓库与 repo 不符");
	if (!plainFile(join(admin, "HEAD")) || !plainFile(join(admin, "commondir"))) problems.push("工作树登记缺少 HEAD 或 commondir");
	if ((await git(folder, "rev-parse", "--verify", "HEAD^{commit}")).trimEnd() !== head) problems.push("工作树 HEAD 已变动");
	if ((await git(folder, "rev-parse", "--abbrev-ref", "HEAD")).trimEnd() !== branch) problems.push("工作树不在声明的分支上");
	if ((await git(repo, "rev-parse", "--verify", `refs/heads/${branch}^{commit}`)).trimEnd() !== head)
		problems.push("本地分支与声明的头提交不符");
	for (const name of IN_PROGRESS) if (present(join(admin, name))) problems.push(`工作树仍有未完成的 Git 操作：${name}`);

	if (!(await gitOk(repo, "rev-parse", "--verify", `${TRACKING}^{commit}`))) {
		problems.push("仓库没有可信的 refs/remotes/origin/main，无法核对主线");
		return { id, admin, tip: null, parents: null, firstParent: new Set() };
	}
	const tip = (await git(repo, "rev-parse", "--verify", `${TRACKING}^{commit}`)).trimEnd();
	const firstParent = new Set((await git(repo, "rev-list", "--first-parent", TRACKING)).split("\n").filter(Boolean));
	const parents = (await git(repo, "show", "-s", "--format=%P", merge)).trim().split(/\s+/).filter(Boolean);
	if (parents.length !== 2) problems.push("合并提交必须恰有两个父提交");
	return { id, admin, tip, parents, firstParent };
}

function receiptUrl(number) {
	return `https://github.com/${REPOSITORY}/pull/${number}`;
}

function issueUrl(number) {
	return `https://github.com/${REPOSITORY}/issues/${number}`;
}

function receiptMatches(doc, input) {
	const issues = Array.isArray(doc.closingIssuesReferences) ? doc.closingIssuesReferences : [];
	return (
		doc.number === input.pr &&
		doc.url === receiptUrl(input.pr) &&
		doc.state === "MERGED" &&
		doc.headRefName === input.branch &&
		doc.headRefOid === input.head &&
		isRecord(doc.mergeCommit) &&
		doc.mergeCommit.oid === input.merge &&
		issues.some((row) => isRecord(row) && row.url === issueUrl(input.issue))
	);
}

/** 合并交付与闭合凭据。历史路径用回执文件；隔离路径可用集成 PR 回执对象支持组合交付。 */
async function checkDelivery(input, facts, receipts, problems) {
	const { repo, merge, head } = input;
	const parents = facts.parents ?? [];
	const direct = facts.firstParent.has(merge);
	const evidence = { issue: null, pr: null, sources: [], delivery: null };
	if (parents.length !== 2) return evidence;

	if (input.mode === "history") {
		if (parents[1] !== head) problems.push("合并提交的第二父提交不是声明的头提交");
		const mine = receipts.filter(({ doc }) => doc.headRefName === input.branch && doc.headRefOid === input.head);
		const task = mine.find(({ doc }) => receiptMatches(doc, input));
		if (!task) {
			problems.push(
				mine.length
					? "已有回执与本次声明的 PR、Issue、分支、头提交或合并提交不符"
					: "缺少可核对的本仓库合并回执，提交信息里的编号不算凭据",
			);
		} else {
			evidence.issue = "receipt";
			evidence.pr = "receipt";
			evidence.sources.push(`合并回执 ${task.source}`);
			if (direct && task.doc.baseRefName !== "main")
				problems.push("合并提交在主线第一父系上，但回执的目标分支不是 main");
			if (!direct && task.doc.baseRefName === "main")
				problems.push("回执声明合入 main，但合并提交不在可信主线第一父系上");
		}
		if (direct) {
			evidence.delivery = "direct";
			return evidence;
		}
		// 集成 PR：必须由回执证明任务合并提交是该 PR 真实头提交的祖先，且该 PR 的合并提交在主线第一父系上、第二父提交等于其头提交。
		for (const { source, doc } of receipts) {
			if (doc.state !== "MERGED" || doc.baseRefName !== "main" || typeof doc.number !== "number") continue;
			if (doc.url !== receiptUrl(doc.number)) continue;
			if (!isRecord(doc.mergeCommit) || typeof doc.mergeCommit.oid !== "string" || !OID.test(doc.mergeCommit.oid)) continue;
			if (typeof doc.headRefOid !== "string" || !OID.test(doc.headRefOid)) continue;
			const oid = doc.mergeCommit.oid;
			if (!facts.firstParent.has(oid)) continue;
			const second = (await git(repo, "show", "-s", "--format=%P", oid)).trim().split(/\s+/).filter(Boolean);
			if (second.length !== 2 || second[1] !== doc.headRefOid) continue;
			if (!(await gitOk(repo, "merge-base", "--is-ancestor", merge, doc.headRefOid))) continue;
			evidence.delivery = "integration";
			evidence.sources.push(`集成 PR 回执 ${source}`);
			return evidence;
		}
		problems.push("合并提交不在可信 origin/main 第一父系上，且没有可核对的集成 PR 回执");
		return evidence;
	}

	// 隔离路径：直合要求第二父提交等于任务头提交；组合交付必须有集成 PR 回执对象。
	if (parents[1] === head) {
		if (!direct) problems.push("合并提交不在可信 origin/main 第一父系上");
		evidence.delivery = "direct";
		return evidence;
	}
	const receipt = input.integrationReceipt;
	if (!receipt) {
		problems.push("合并提交的第二父提交不是声明的头提交；组合交付需要由调用方提供 integrationReceipt 回执对象");
		return evidence;
	}
	const issues = Array.isArray(receipt.closingIssuesReferences) ? receipt.closingIssuesReferences : [];
	const matched =
		receipt.number === input.pr &&
		receipt.url === receiptUrl(input.pr) &&
		receipt.state === "MERGED" &&
		receipt.baseRefName === "main" &&
		isRecord(receipt.mergeCommit) &&
		receipt.mergeCommit.oid === merge &&
		typeof receipt.headRefName === "string" &&
		receipt.headRefName.length > 0 &&
		typeof receipt.headRefOid === "string" &&
		OID.test(receipt.headRefOid) &&
		receipt.headRefOid === parents[1] &&
		issues.some((row) => isRecord(row) && row.url === issueUrl(input.issue));
	if (!matched) {
		problems.push("集成 PR 回执与本次声明的 PR、Issue、合并提交或实际主线合并的第二父提交不符");
		return evidence;
	}
	if (!direct) {
		problems.push("集成 PR 的合并提交不在可信 origin/main 第一父系上");
		return evidence;
	}
	// 任务头必须由该 PR 相对第一父提交新增的历史中实际引入的任务合并带入，不能只靠某个共有祖先。
	const introduced = (await git(repo, "rev-list", "--merges", `${merge}^1..${merge}^2`)).split("\n").filter(Boolean);
	let taskMerge = null;
	for (const commit of introduced) {
		const second = (await git(repo, "show", "-s", "--format=%P", commit)).trim().split(/\s+/).filter(Boolean);
		if (second.length === 2 && second[1] === head) {
			taskMerge = commit;
			break;
		}
	}
	if (!taskMerge) {
		problems.push("在该 PR 相对第一父提交新增的历史中，找不到以任务头提交为第二父提交的任务合并");
		return evidence;
	}
	evidence.delivery = "integration";
	evidence.issue = "receipt";
	evidence.pr = "receipt";
	evidence.sources.push(`集成 PR 回执 #${input.pr}`, `任务合并 ${taskMerge}`);
	return evidence;
}

/** 内容核验：修改、暂存、未跟踪一律拒绝；被忽略的资料必须与显式声明的保护清单逐项一致。 */
async function checkContents(input, keep, problems) {
	const { folder } = input;
	const declared = new Map((keep ?? []).map((item) => [item.path, item.kind]));
	const kept = [];
	const missing = [];
	const status = (
		await git(
			folder,
			"status",
			"--porcelain=v1",
			"-z",
			"--no-renames",
			"--untracked-files=all",
			"--ignored=matching",
			"--ignore-submodules=none",
		)
	)
		.split("\0")
		.filter(Boolean);
	for (const row of status) {
		const code = row.slice(0, 2);
		const path = row.slice(3).replace(/\/+$/, "");
		if (!path || path.split("/").includes("..")) {
			problems.push("工作树状态含无法核对的路径");
			continue;
		}
		if (code !== "!!") {
			problems.push(`工作树含未提交或未跟踪内容：${path}`);
			continue;
		}
		const kind = declared.get(path);
		if (!kind) {
			problems.push(`工作树含未声明的忽略资料：${path}`);
			continue;
		}
		const full = join(folder, path);
		let info;
		try {
			info = lstatSync(full);
		} catch {
			problems.push(`已声明的资料不存在：${path}`);
			continue;
		}
		if (kind === "local" && !realDirectory(full)) problems.push(`声明为本地目录的资料不是真实目录：${path}`);
		else if (kind === "junction" && !info.isSymbolicLink()) problems.push(`声明为目录联接的资料不是链接：${path}`);
		else kept.push({ path, kind, link: kind === "junction" ? readlinkSync(full) : null });
	}
	// 声明了但工作树里已经没有：只允许是上一次已收纳进隔离目录的资料（重试）。
	const moved = new Set(kept.map((item) => item.path));
	for (const [path] of declared) {
		if (moved.has(path)) continue;
		if (problems.some((row) => row.endsWith(`：${path}`))) continue;
		if (!present(join(quarantineDir(input), "kept", path))) missing.push(path);
	}
	for (const path of missing) problems.push(`声明保护但工作树与隔离目录里都没有：${path}`);
	if (problems.length) return kept;
	const files = (await git(folder, "ls-files", "-v", "-z")).split("\0").filter(Boolean);
	if (files.some((file) => !file.startsWith("H "))) problems.push("工作树含隐藏或未合并的索引记录");
	const tracked = new Set(files.map((file) => file.slice(2)));
	const skip = new Set(kept.map((item) => item.path));
	// 嵌套保护项被收纳后，父目录可能变空：只对这类父目录放行，不能放宽无关空目录。
	const emptyAllowed = new Set();
	for (const [path] of declared) {
		if (kept.some((item) => item.path === path)) continue;
		const parts = path.split("/");
		for (let i = 1; i < parts.length; i++) emptyAllowed.add(parts.slice(0, i).join("/"));
	}
	let budget = MAX_ENTRIES;
	const walk = (rel) => {
		const dir = rel ? join(folder, rel) : folder;
		let entries;
		try {
			entries = readdirSync(dir, { withFileTypes: true });
		} catch {
			problems.push(`目录不可读：${rel || "."}`);
			return;
		}
		if (entries.length === 0 && !emptyAllowed.has(rel)) problems.push(`工作树含未登记的空目录：${rel || "."}`);
		for (const entry of entries) {
			if (budget-- <= 0) {
				problems.push("工作树内容超出核对上限");
				return;
			}
			const name = rel ? `${rel}/${entry.name}` : entry.name;
			if (!rel && entry.name === ".git") continue;
			if (skip.has(name)) continue;
			const full = join(folder, name);
			const info = lstatSync(full);
			if (info.isSymbolicLink()) problems.push(`工作树含链接：${name}`);
			else if (info.isDirectory()) {
				if (!realDirectory(full)) problems.push(`目录被替换或含链接：${name}`);
				else walk(name);
			} else if (!info.isFile()) problems.push(`工作树含特殊文件：${name}`);
			else if (!tracked.has(name)) problems.push(`工作树含未登记文件：${name}`);
		}
	};
	walk("");
	return kept;
}

function recordMatches(doc, target) {
	if (!isRecord(doc) || doc.version !== VERSION) return false;
	if (doc.mode !== target.mode) return false;
	if (doc.branch !== target.branch || doc.head !== target.head || doc.merge !== target.merge) return false;
	if (doc.issue !== target.issue || doc.pr !== target.pr) return false;
	if (typeof doc.repo !== "string" || !samePath(canonical(doc.repo), canonical(target.repo))) return false;
	if (typeof doc.folder !== "string" || !samePath(canonical(doc.folder), canonical(target.folder))) return false;
	// 记录里的受保护路径必须是规范化的相对路径，不接受任意路径。
	for (const key of ["declared", "kept"]) {
		const list = doc[key];
		if (list === undefined) continue;
		try {
			normalizeKeep(list, "回收记录的保护清单");
		} catch {
			return false;
		}
	}
	return true;
}

function existingRecord(dir, input, problems) {
	const file = join(dir, "record.json");
	let info;
	try {
		info = lstatSync(file);
	} catch (error) {
		if (error.code === "ENOENT") return null;
		problems.push("已有回收记录状态无法核实");
		return null;
	}
	if (!info.isFile() || info.isSymbolicLink() || info.size > MAX_FILE) {
		problems.push("已有回收记录被链接替换或不是普通文件");
		return null;
	}
	const doc = parseJson(readFileSync(file, "utf8"));
	if (!isRecord(doc)) {
		problems.push("已有回收记录不可读");
		return null;
	}
	if (!recordMatches(doc, input)) {
		problems.push("已有回收记录与本次声明不符，拒绝覆盖");
		return null;
	}
	return doc;
}

/** 显式接管验收记录：逐项绑定仓库、目录与身份、分支、头提交、合并提交、Issue、PR，并写明验收人与保护清单。 */
function checkTakeover(input, id, problems) {
	const doc = readJsonFile(input.takeover, "接管验收记录", problems);
	if (!doc) return null;
	const mismatch = [];
	if (doc.version !== VERSION) mismatch.push("version");
	if (typeof doc.repo !== "string" || !samePath(resolve(doc.repo), input.repo)) mismatch.push("repo");
	if (typeof doc.folder !== "string" || !samePath(resolve(doc.folder), input.folder)) mismatch.push("folder");
	if (doc.identity !== id) mismatch.push("identity");
	if (doc.branch !== input.branch) mismatch.push("branch");
	if (doc.head !== input.head) mismatch.push("head");
	if (doc.merge !== input.merge) mismatch.push("merge");
	if (doc.issue !== input.issue) mismatch.push("issue");
	if (doc.pr !== input.pr) mismatch.push("pr");
	if (doc.accepted !== true) mismatch.push("accepted");
	if (typeof doc.acceptedBy !== "string" || !doc.acceptedBy.trim() || doc.acceptedBy.length > 200)
		mismatch.push("acceptedBy");
	if (mismatch.length) problems.push(`接管验收记录与本次声明不符：${mismatch.join("、")}`);
	let keep = null;
	try {
		keep = normalizeKeep(doc.keep ?? [], "验收记录的保护清单");
	} catch (error) {
		problems.push(error.message);
	}
	return { doc, keep };
}

/** 移除意图已落盘但目录仍在时的恢复门禁：同一目录身份、Git 仍完整登记、原资料都在隔离目录且不在工作树。 */
async function verifyRemovingPresent(input, record, dir, problems) {
	const id = identity(input.folder);
	if (typeof record.identity !== "string" || !id || record.identity !== id)
		problems.push("工作树目录身份与移除意图记录不符");
	const admin = join(input.repo, ".git", "worktrees", basename(input.folder));
	if (!realDirectory(admin)) problems.push("仓库已没有该工作树的登记目录，移除可能只完成了一部分");
	checkPointer(join(input.folder, ".git"), "gitdir: ", admin, problems, "工作树 .git 指针");
	checkPointer(join(admin, "gitdir"), "", join(input.folder, ".git"), problems, "工作树登记的 gitdir");
	const listing = (await git(input.repo, "worktree", "list", "--porcelain", "-z"))
		.split("\0\0")
		.map((row) => row.split("\0"));
	const entry = listing.find((row) => row[0]?.startsWith("worktree ") && samePath(row[0].slice(9), input.folder));
	if (!entry) problems.push("Git 已不再登记该工作树，移除可能只完成了一部分");
	else {
		if (!entry.includes(`branch refs/heads/${input.branch}`)) problems.push("工作树当前分支与声明不符");
		if (!entry.includes(`HEAD ${input.head}`)) problems.push("工作树 HEAD 与声明的头提交不符");
	}
	for (const item of record.declared ?? record.kept ?? []) {
		if (!present(join(dir, "kept", item.path))) problems.push(`已收纳的资料缺失：${item.path}`);
		if (present(join(input.folder, item.path))) problems.push(`已收纳的资料仍在工作树：${item.path}`);
	}
}

/** 移除意图后的恢复核验：目录确实不存在、Git 已无登记、分支与合并绑定仍在、保护资料都在隔离目录。 */
async function verifyRemoved(input, record, dir, problems) {
	if (present(input.folder)) problems.push("工作树目录仍然存在");
	if (present(join(input.repo, ".git", "worktrees", basename(input.folder))))
		problems.push("仓库仍保留该工作树的登记目录");
	const listing = (await git(input.repo, "worktree", "list", "--porcelain", "-z"))
		.split("\0\0")
		.map((row) => row.split("\0"));
	if (listing.some((row) => row[0]?.startsWith("worktree ") && samePath(row[0].slice(9), input.folder)))
		problems.push("仓库仍登记该工作树");
	if ((await git(input.repo, "rev-parse", "--verify", `refs/heads/${input.branch}^{commit}`)).trimEnd() !== input.head)
		problems.push("本地分支与声明的头提交不符");
	const parents = (await git(input.repo, "show", "-s", "--format=%P", input.merge)).trim().split(/\s+/).filter(Boolean);
	if (parents.length !== 2) problems.push("合并提交必须恰有两个父提交");
	if (!(await gitOk(input.repo, "merge-base", "--is-ancestor", input.head, input.merge)))
		problems.push("任务头提交不在合并提交的历史中");
	if (!(await gitOk(input.repo, "merge-base", "--is-ancestor", input.merge, TRACKING)))
		problems.push("合并提交不在可信 origin/main 上");
	for (const item of record.declared ?? record.kept ?? []) {
		if (!present(join(dir, "kept", item.path))) problems.push(`已收纳的资料缺失：${item.path}`);
	}
}

/** 只读预检：成功 resolve 计划，任何阻塞项都 reject。全程不写盘。 */
export async function inspectRetirement(options) {
	const input = normalize(options);
	const problems = [];
	const dir = quarantineDir(input);
	const record = existingRecord(dir, input, problems);
	if (record?.status === "removing" && present(input.folder)) {
		// 意图已落盘但移除未完成：只有身份、Git 登记、隔离记录和原资料都完整时才允许继续全量预检。
		const issues = [];
		await verifyRemovingPresent(input, record, dir, issues);
		if (issues.length) throw blocked(issues);
	} else if (!present(input.folder) && record) {
		// 已完成：直接返回。移除意图：必须核实全量证据后才能恢复，不凭目录缺失认定。
		let recovered = false;
		if (record.status === "removing") {
			const issues = [];
			await verifyRemoved(input, record, dir, issues);
			if (issues.length) throw blocked(issues);
			recovered = true;
		} else if (record.status !== "removed") {
			throw blocked(["工作树目录已不在，但回收记录既不是已完成也不是移除意图，拒绝凭目录缺失认定"]);
		}
		return {
			version: VERSION,
			mode: input.mode,
			state: "retired",
			recovered,
			repo: input.repo,
			folder: input.folder,
			branch: input.branch,
			head: input.head,
			merge: input.merge,
			issue: input.issue,
			pr: input.pr,
			identity: null,
			admin: null,
			mainline: record.mainline ?? null,
			parents: record.parents ?? null,
			evidence: record.evidence ?? null,
			kept: Array.isArray(record.kept) ? record.kept : [],
			declared: Array.isArray(record.declared) ? record.declared : [],
			quarantine: dir,
			record,
		};
	}
	const facts = await checkGit(input, problems);
	// 目录本身不可用时后面的核对无从下手；其余问题继续核对，一次报全。
	if (!facts) throw blocked(problems);
	const ledger = readLedger(input.repo, problems);
	const records = {
		ledger,
		sessions: readSessions(input.repo, problems),
		registry: readRegistry(input.repo, problems),
		stores: scanStores(input.repo, problems),
		receipts: [
			...readOfficialReceipts(input.repo, problems),
			...(input.receipt ? [{ source: basename(input.receipt), doc: readJsonFile(input.receipt, "导入的合并回执", problems) }] : []),
			...(input.integrationReceiptPath
				? [
						{
							source: basename(input.integrationReceiptPath),
							doc: readJsonFile(input.integrationReceiptPath, "导入的集成回执", problems),
						},
					]
				: []),
		].filter((row) => row.doc),
	};
	let evidence = null;
	let kept = [];
	let keep = input.keep;
	let declared = input.keep ?? [];
	try {
		checkOccupancy(input, records, problems);
		if (input.mode === "history") {
			const takeover = checkTakeover(input, facts.id, problems);
			if (takeover?.keep) {
				keep = takeover.keep;
				declared = takeover.keep;
			} else if (!problems.some((p) => p.startsWith("接管验收记录"))) problems.push("接管验收记录缺少保护清单");
		}
		evidence = await checkDelivery(input, facts, records.receipts, problems);
		kept = await checkContents(input, keep, problems);
		if (record && record.status === "quarantined") {
			for (const item of record.kept ?? []) {
				if (!present(join(dir, "kept", item.path))) problems.push(`已收纳的资料缺失：${item.path}`);
				if (kept.some((now) => now.path === item.path)) problems.push(`已收纳的资料仍在工作树：${item.path}`);
			}
		}
	} catch (error) {
		problems.push(error?.safe === true ? error.message : "工作树内容无法核对");
	}
	if (parse(input.folder).root.toLowerCase() !== parse(input.repo).root.toLowerCase())
		problems.push("工作树与隔离目录不在同一卷，无法原子改名保护资料");
	if (problems.length) throw blocked(problems);
	return {
		version: VERSION,
		mode: input.mode,
		state: "ready",
		repo: input.repo,
		folder: input.folder,
		branch: input.branch,
		head: input.head,
		merge: input.merge,
		issue: input.issue,
		pr: input.pr,
		identity: facts.id,
		admin: facts.admin,
		mainline: { ref: TRACKING, tip: facts.tip },
		parents: facts.parents,
		evidence,
		kept,
		declared,
		quarantine: dir,
		record,
	};
}

/** 逐级核验并建立目录：任何一级是链接（含悬空链接）或不是目录都拒绝，绝不写进链接目录。 */
function ensureDir(dir) {
	const root = parse(dir).root;
	let current = root;
	for (const part of dir.slice(root.length).split(/[\\/]/).filter(Boolean)) {
		const next = join(current, part);
		let info = null;
		try {
			info = lstatSync(next);
		} catch (error) {
			if (error.code !== "ENOENT") throw fail("保护目录状态无法核实");
		}
		if (!info) {
			try {
				mkdirSync(next);
			} catch (error) {
				if (error.code !== "EEXIST") throw fail("保护目录无法建立");
			}
			info = lstatSync(next);
		}
		if (!info.isDirectory() || info.isSymbolicLink()) throw fail("保护目录含链接或不是真实目录");
		current = next;
	}
	return current;
}

/** 逐级建立并核对，绝不写进已有的链接目录。 */
function safeMkdir(root, rel) {
	let current = ensureDir(root);
	for (const part of rel.split("/").filter(Boolean)) current = ensureDir(join(current, part));
	return current;
}

/** 写前核验：保护目录各级必须是真实目录；目标必须不存在或是普通文件，悬空链接按已存在处理。 */
function assertWritable(dir, file, label) {
	ensureDir(dir);
	let info = null;
	try {
		info = lstatSync(file);
	} catch (error) {
		if (error.code !== "ENOENT") throw fail(`${label}状态无法核实`);
	}
	if (info && (!info.isFile() || info.isSymbolicLink())) throw fail(`${label}被链接或非普通文件替换，拒绝写入`);
	return info;
}

function writeRecord(dir, plan, status, kept) {
	const body = {
		version: VERSION,
		mode: plan.mode,
		status,
		repo: plan.repo,
		folder: plan.folder,
		identity: plan.identity ?? null,
		branch: plan.branch,
		head: plan.head,
		merge: plan.merge,
		issue: plan.issue,
		pr: plan.pr,
		mainline: plan.mainline,
		parents: plan.parents,
		evidence: plan.evidence,
		declared: plan.declared ?? [],
		kept,
		updatedAt: Date.now(),
		restore: "把 kept/ 下按 path 记录的条目改回原工作树目录即可恢复；目录联接只移动链接本身，不动目标。",
	};
	const file = join(dir, "record.json");
	const info = assertWritable(dir, file, "回收记录");
	if (info) {
		// 已有记录只能是本次同一操作，否则拒绝覆盖。
		const doc = parseJson(readFileSync(file, "utf8"));
		if (!recordMatches(doc, plan)) throw fail("已有回收记录与本次声明不符，拒绝覆盖");
		if (typeof doc.identity === "string" && plan.identity && doc.identity !== plan.identity)
			throw fail("已有回收记录的目录身份与本次不符，拒绝覆盖");
	}
	const tmp = `${file}.tmp-${process.pid}-${randomBytes(6).toString("hex")}`;
	writeFileSync(tmp, `${JSON.stringify(body, null, 2)}\n`, { flag: "wx", mode: 0o600 });
	renameSync(tmp, file);
}

function safeRecord(dir, plan, status, kept) {
	try {
		writeRecord(dir, plan, status, kept);
		journal(dir, status === "planned" ? "planned" : status === "removed" ? "removed" : status, plan);
	} catch {
		// 记录写不进去时不能覆盖现场：只保留原始错误。
	}
}

function journal(dir, phase, plan) {
	const file = join(dir, "journal.jsonl");
	assertWritable(dir, file, "操作日志");
	appendFileSync(
		file,
		`${JSON.stringify({
			at: Date.now(),
			phase,
			mode: plan.mode,
			folder: plan.folder,
			branch: plan.branch,
			head: plan.head,
			merge: plan.merge,
			issue: plan.issue,
			pr: plan.pr,
		})}\n`,
		{ mode: 0o600 },
	);
}

function restore(moved, dir) {
	const failed = [];
	for (const item of [...moved].reverse()) {
		const from = join(dir, "kept", item.path);
		const to = join(item.home, item.path);
		try {
			// 回退目标必须不存在：回调期间新建的同名路径不能被覆盖，资料留在隔离目录。
			if (present(to)) {
				failed.push({ path: item.path, kind: item.kind, link: item.link });
				continue;
			}
			ensureDir(dirname(to));
			renameSync(from, to);
		} catch {
			failed.push({ path: item.path, kind: item.kind, link: item.link });
		}
	}
	return failed;
}

/** 正式回收：先记录再隔离保护已声明的本机资料，最终复核后用普通 `git worktree remove` 移除；失败即恢复资料并保留现场。 */
export async function retireWorktree(options) {
	const plan = await inspectRetirement(options);
	if (plan.state === "retired") {
		// 移除意图已核实为完成：补写完成记录，保留幂等。
		if (plan.recovered) safeRecord(plan.quarantine, plan, "removed", plan.kept ?? []);
		return { ...plan, removed: false };
	}
	const input = normalize(options);
	const dir = plan.quarantine;
	// 上一次已收纳但未移除时沿用原记录，资料不再重复移动。
	const prior = plan.record?.status === "quarantined" || plan.record?.status === "removing";
	const kept = prior ? (plan.record.kept ?? []) : plan.kept;
	const declared = plan.declared ?? [];
	const moved = [];
	try {
		ensureDir(join(input.repo, ".local"));
		ensureDir(join(input.repo, ".local", QUARANTINE));
		ensureDir(dir);
		ensureDir(join(dir, "kept"));
		if (!prior) {
			// 先落盘记录再移动资料：中途崩溃也能按记录恢复。
			writeRecord(dir, plan, "planned", kept);
			journal(dir, "planned", plan);
			for (const item of kept) {
				const from = join(input.folder, item.path);
				const to = join(dir, "kept", item.path);
				safeMkdir(dir, relative(dir, dirname(to)).split("\\").join("/"));
				// 目标必须不存在（悬空链接也算存在）：不向未知已存在的目标移动或覆盖。
				if (present(to)) throw fail(`隔离目录里已有同名目标，拒绝覆盖：${item.path}`);
				renameSync(from, to);
				moved.push({ ...item, home: input.folder });
				const info = lstatSync(to);
				if (item.kind === "junction" && (!info.isSymbolicLink() || readlinkSync(to) !== item.link))
					throw fail(`目录联接收纳后核对不符：${item.path}`);
				if (present(from)) throw fail(`资料未完全离开工作树：${item.path}`);
			}
			writeRecord(dir, plan, "quarantined", kept);
			journal(dir, "quarantined", plan);
		}
	} catch (error) {
		const failed = restore(moved, dir);
		safeRecord(dir, plan, failed.length ? "quarantined" : "planned", failed.length ? failed : kept);
		throw error.safe ? error : fail("收纳本地资料失败，已恢复原位");
	}

	let removed = false;
	try {
		// 最终复核：重新完整预检，Git 身份、内容、占用与隔离目录都必须与预检一致。
		const again = await inspectRetirement(options);
		if (again.identity !== plan.identity) throw fail("工作树目录在回收过程中被替换");
		for (const item of declared) if (!present(join(dir, "kept", item.path))) throw fail(`已收纳的资料缺失：${item.path}`);
		try {
			await input.beforeRemove?.();
		} catch (error) {
			throw fail(`删除前复核未通过：${error?.message ?? "未知原因"}`);
		}
		// 回调是异步动作：返回后紧挨删除再完整复核一次，覆盖回调期间新增的文件、绑定或目录替换。
		const final = await inspectRetirement(options);
		if (final.identity !== plan.identity) throw fail("工作树目录在复核期间被替换");
		for (const item of declared) if (!present(join(dir, "kept", item.path))) throw fail(`已收纳的资料缺失：${item.path}`);
		// 移除意图先落盘：移除成功后、写成完成记录前崩溃时，重试可以据此核实并恢复。
		writeRecord(dir, plan, "removing", kept);
		journal(dir, "removing", plan);
		await git(input.repo, "worktree", "remove", "--", input.folder);
		removed = true;
		if (present(input.folder) || present(plan.admin)) throw fail("工作树未完全移除");
		const listing = (await git(input.repo, "worktree", "list", "--porcelain", "-z"))
			.split("\0\0")
			.map((row) => row.split("\0"));
		if (listing.some((row) => row[0]?.startsWith("worktree ") && samePath(row[0].slice(9), input.folder)))
			throw fail("仓库仍登记该工作树");
		if ((await git(input.repo, "rev-parse", "--verify", `refs/heads/${input.branch}^{commit}`)).trimEnd() !== input.head)
			throw fail("本地分支在回收过程中变动");
	} catch (error) {
		// 移除之前失败：本次移动的资料改回原位。移除之后失败：目录已不在，资料只能留在隔离目录并保持移除意图。
		const failed = prior || removed ? kept : restore(moved, dir);
		safeRecord(dir, plan, removed ? "removing" : failed.length ? "quarantined" : "planned", failed.length ? failed : kept);
		if (removed) throw fail("工作树已移除但移除后复核未通过，本地资料保留在隔离目录，请按记录核对");
		throw error.safe ? error : fail("回收失败，已恢复本地资料");
	}
	writeRecord(dir, plan, "removed", kept);
	journal(dir, "removed", plan);
	return { ...plan, state: "retired", removed: true, kept };
}

const FLAGS = new Set([
	"repo",
	"folder",
	"branch",
	"head",
	"merge",
	"issue",
	"pr",
	"takeover",
	"receipt",
	"integration-receipt",
	"json",
]);

function parseArgs(argv) {
	const [command, ...rest] = argv;
	const options = {};
	for (let i = 0; i < rest.length; i++) {
		const token = rest[i];
		if (!token.startsWith("--")) throw fail("参数格式不符");
		const name = token.slice(2);
		if (!FLAGS.has(name)) throw fail(`未知参数：${name}`);
		if (name === "json") {
			options.json = true;
			continue;
		}
		if (i + 1 >= rest.length) throw fail("参数缺少取值");
		if (options[name] !== undefined) throw fail("参数重复");
		options[name] = rest[++i];
	}
	return { command, options };
}

function toOptions(options) {
	if (!/^[1-9]\d*$/.test(options.issue ?? "") || !/^[1-9]\d*$/.test(options.pr ?? ""))
		throw fail("issue 与 pr 需为正整数");
	return {
		repo: options.repo,
		folder: options.folder,
		branch: options.branch,
		head: options.head,
		merge: options.merge,
		issue: Number(options.issue),
		pr: Number(options.pr),
		takeover: options.takeover,
		receipt: options.receipt,
		integrationReceipt: options["integration-receipt"],
	};
}

function describe(plan) {
	const lines = [
		`状态 ${plan.state}`,
		`模式 ${plan.mode}`,
		`工作树 ${plan.folder}`,
		`分支 ${plan.branch} @ ${plan.head}`,
		`合并 ${plan.merge}（父提交 ${plan.parents?.join(" / ") ?? "未知"}）`,
		`主线 ${plan.mainline?.ref ?? "未知"} @ ${plan.mainline?.tip ?? "未知"}`,
		`交付 ${plan.evidence?.delivery ?? "未知"}`,
		`Issue #${plan.issue} 凭据 ${plan.evidence?.issue ?? "无"}`,
		`PR #${plan.pr} 凭据 ${plan.evidence?.pr ?? "无"}`,
		`隔离目录 ${plan.quarantine}`,
	];
	for (const item of plan.kept ?? []) lines.push(`保护 ${item.kind} ${item.path}`);
	return lines.join("\n");
}

export async function main(argv) {
	const { command, options } = parseArgs(argv);
	if (command !== "plan" && command !== "apply") throw fail("用法：plan | apply");
	const input = toOptions(options);
	if (command === "plan") {
		const plan = await inspectRetirement(input);
		console.log(options.json ? JSON.stringify(plan) : describe(plan));
		return 0;
	}
	const result = await retireWorktree(input);
	console.log(options.json ? JSON.stringify(result) : `${describe(result)}\n已回收 ${result.removed}`);
	return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
	main(process.argv.slice(2)).then(
		(code) => {
			process.exitCode = code;
		},
		(error) => {
			console.error(`worktree-retirement: ${error && error.safe === true ? error.message : "操作失败"}`);
			process.exitCode = 1;
		},
	);
}

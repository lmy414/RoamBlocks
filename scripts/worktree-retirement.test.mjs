// 历史工作树回收测试（#34）：全部在自建临时仓库里跑，不接触任何正式目录、真实会话或官方账本。
// 运行：node --test scripts/worktree-retirement.test.mjs
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
	existsSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	readlinkSync,
	realpathSync,
	renameSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { inspectRetirement, retireWorktree } from "./worktree-retirement.mjs";

const script = join(import.meta.dirname, "worktree-retirement.mjs");
const win = process.platform === "win32";
const AGENTS = "pi.sessions.store:pi.sessions.agents";
const CONVERSATIONS = "pi.sessions.store:pi.sessions.conversations";
const SCOPE = { owner: "owner-1", root: "root-1", botId: "bot-1", projectId: "project-1" };
const S_DEV = "01a2c2af-c7a9-75a6-9c40-a2a46d29babc";
const S_VERIFY = "01a2c2af-c7d2-75a6-9c40-a2e122ab4a2d";
const S_MISSING = "01a2c2b4-1227-773b-9cab-f530ccaa97ef";

/** 与官方 0.3.14 形状一致的登记清单。 */
function manifest(port, runs, scope = SCOPE) {
	return { version: 1, ...scope, port, runs };
}

function runRow(id, session, issue = 34) {
	return { id, issue, label: `#${issue} ${id}`, session, workspace: session };
}

function git(cwd, ...args) {
	return execFileSync("git", args, {
		cwd,
		encoding: "utf8",
		shell: false,
		windowsHide: true,
		env: {
			PATH: process.env.PATH,
			SystemRoot: process.env.SystemRoot,
			GIT_CONFIG_NOSYSTEM: "1",
			GIT_CONFIG_GLOBAL: win ? "NUL" : "/dev/null",
			GIT_TERMINAL_PROMPT: "0",
		},
	}).trimEnd();
}

function link(target, path) {
	symlinkSync(target, path, win ? "junction" : "dir");
}

/** 指向不存在目标的链接：existsSync 会当成没有，lstat 才认得出来。 */
function dangling(target, path) {
	symlinkSync(target, path, win ? "junction" : "dir");
}

function folderIdentity(folder) {
	const info = lstatSync(folder, { bigint: true });
	return `${info.dev}:${info.ino}`;
}

/** 一个 Pi 数据目录的最小只读结构：会话真实工作目录记在 location 里，conversation 只记 agentThing。 */
function makeStore(dir, { agents = [], conversations = [] } = {}) {
	mkdirSync(join(dir, "server"), { recursive: true });
	const file = join(dir, "server", "store.sqlite");
	if (existsSync(file)) rmSync(file, { force: true });
	const db = new DatabaseSync(file);
	db.exec(`CREATE TABLE "${AGENTS}" (agentThing TEXT, session TEXT, location TEXT)`);
	db.exec(`CREATE TABLE "${CONVERSATIONS}" (agentThing TEXT, conversation TEXT, location TEXT, archived INTEGER)`);
	for (const row of agents) {
		db.prepare(`INSERT INTO "${AGENTS}" (agentThing, session, location) VALUES (?, ?, ?)`).run(
			row.agent ?? `agent-${row.session}`,
			row.session,
			JSON.stringify({ machine: "machine", folder: row.folder }),
		);
	}
	for (const row of conversations) {
		db.prepare(`INSERT INTO "${CONVERSATIONS}" (agentThing, conversation, location, archived) VALUES (?, ?, ?, 0)`).run(
			row.agent,
			row.conversation ?? "1",
			JSON.stringify({ machine: "machine", folder: row.folder }),
		);
	}
	db.close();
}

// 已合入可信主线的历史任务工作树：仓库同级目录，合并提交恰有两个父提交且第二父提交等于分支头提交。
function fixture(
	t,
	{
		mergeMessage = "chore(release): 集成 #34 历史工作树回收",
		branch = "feat/issue-34-history",
		commitMessage = "feat: 历史任务改动 #34",
		folder = null,
		autoMerge = true,
	} = {},
) {
	const temp = realpathSync(mkdtempSync(join(tmpdir(), "worktree-retirement-")));
	t.after(() => rmSync(temp, { recursive: true, force: true, maxRetries: 3 }));
	const repo = join(temp, "repo");
	mkdirSync(repo);
	git(repo, "init", "-q", "-b", "main");
	git(repo, "config", "user.name", "Test");
	git(repo, "config", "user.email", "test@example.invalid");
	writeFileSync(join(repo, ".gitignore"), ".local/\nnode_modules\ndist/\n");
	writeFileSync(join(repo, "note.txt"), "base\n");
	git(repo, "add", ".");
	git(repo, "commit", "-qm", "fixture");
	const base = git(repo, "rev-parse", "HEAD");
	const tree = folder ?? join(temp, "repo-history");
	git(repo, "worktree", "add", "-q", "-b", branch, tree, base);
	writeFileSync(join(tree, "note.txt"), "task\n");
	git(tree, "add", "note.txt");
	git(tree, "commit", "-qm", commitMessage);
	const head = git(tree, "rev-parse", "HEAD");
	let merge = head;
	if (autoMerge) {
		git(repo, "merge", "--no-ff", "-m", mergeMessage, branch);
		merge = git(repo, "rev-parse", "HEAD");
		git(repo, "update-ref", "refs/remotes/origin/main", merge);
	}
	makeStore(join(repo, ".local", "pi-roam"));
	const modules = join(temp, "modules");
	mkdirSync(modules);
	writeFileSync(join(modules, "dep.txt"), "dependency\n");
	return { temp, repo, folder: tree, branch, head, merge, base, modules, issue: 34, pr: 34 };
}

function options(f, extra = {}) {
	return { repo: f.repo, folder: f.folder, branch: f.branch, head: f.head, merge: f.merge, issue: f.issue, pr: f.pr, ...extra };
}

function store(f, ...rest) {
	const dir = join(f.repo, ".local", "pi-roam", "roamblocks", ...rest);
	mkdirSync(dir, { recursive: true });
	return dir;
}

function receipt(f, over = {}) {
	return {
		number: f.pr,
		url: `https://github.com/lmy414/RoamBlocks/pull/${f.pr}`,
		state: "MERGED",
		baseRefName: "main",
		headRefName: f.branch,
		headRefOid: f.head,
		mergeCommit: { oid: f.merge },
		closingIssuesReferences: [{ url: `https://github.com/lmy414/RoamBlocks/issues/${f.issue}` }],
		...over,
	};
}

function writeReceipt(f, doc, name = "task.json") {
	writeFileSync(join(store(f, "merged-pr"), name), JSON.stringify(doc));
}

function localMaterials(f) {
	mkdirSync(join(f.folder, ".local", "qa"), { recursive: true });
	writeFileSync(join(f.folder, ".local", "qa", "report.txt"), "本地验证资料\n");
	link(f.modules, join(f.folder, "node_modules"));
}

const KEEP = [
	{ path: ".local", kind: "local" },
	{ path: "node_modules", kind: "junction" },
];

function takeover(f, over = {}) {
	const file = join(f.temp, "takeover.json");
	writeFileSync(
		file,
		JSON.stringify({
			version: 1,
			repo: f.repo,
			folder: f.folder,
			identity: folderIdentity(f.folder),
			branch: f.branch,
			head: f.head,
			merge: f.merge,
			issue: f.issue,
			pr: f.pr,
			accepted: true,
			acceptedBy: "维护者",
			keep: KEEP,
			...over,
		}),
	);
	return file;
}

function ledger(f, { tasks = [], trees = [], workspace = null } = {}) {
	const file = join(store(f), "tasks.sqlite");
	const db = new DatabaseSync(file);
	db.exec("CREATE TABLE book (id INTEGER PRIMARY KEY, data TEXT)");
	db.exec("CREATE TABLE bunny_worktrees (id TEXT PRIMARY KEY, repo TEXT, folder TEXT, branch TEXT, base TEXT, identity TEXT, status TEXT)");
	db.prepare("INSERT INTO book (id, data) VALUES (1, ?)").run(JSON.stringify({ tasks, ...(workspace ? { workspace } : {}) }));
	for (const tree of trees) {
		db.prepare("INSERT INTO bunny_worktrees (id, repo, folder, branch, base, status) VALUES (?, ?, ?, ?, ?, ?)").run(
			tree.id ?? "tree",
			f.repo,
			tree.folder ?? f.folder,
			tree.branch ?? f.branch,
			f.base,
			tree.status ?? "ready",
		);
	}
	db.close();
	return file;
}

test("没有回执或没有验收记录时一律不能删除，提交信息里的编号不算凭据", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	// 提交信息与合并信息都带 #34，但没有任何回执：拒绝。
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /缺少可核对的本仓库合并回执/);
	// 有回执但没有显式验收记录：拒绝。
	writeReceipt(f, receipt(f));
	await assert.rejects(inspectRetirement(options(f)), /必须提供 takeover/);
	// 验收记录与事实不符：拒绝。
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f, { pr: 99 }) })), /接管验收记录与本次声明不符/);
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f, { identity: "1:2" }) })), /identity/);
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f, { accepted: false }) })), /accepted/);
	// 回执与声明不符：拒绝。
	rmSync(join(store(f, "merged-pr"), "task.json"));
	writeReceipt(f, receipt(f, { number: 35, url: "https://github.com/lmy414/RoamBlocks/pull/35" }), "other.json");
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /已有回执与本次声明/);
	// 隔离模式同样不能靠文本通过：没有 beforeRemove 直接拒绝。
	await assert.rejects(retireWorktree(options(f, { mode: "isolated" })), /beforeRemove/);
	assert.equal(existsSync(f.folder), true);
	assert.equal(existsSync(join(f.folder, ".local", "qa", "report.txt")), true);
});

test("预检只读：给出计划，不建目录、不动 Git", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const before = git(f.folder, "status", "--porcelain=v1", "--ignored=matching");
	const plan = await inspectRetirement(options(f, { takeover: takeover(f) }));
	assert.equal(plan.state, "ready");
	assert.equal(plan.mode, "history");
	assert.equal(plan.mainline.ref, "refs/remotes/origin/main");
	assert.deepEqual(plan.parents, [f.base, f.head]);
	assert.equal(plan.evidence.issue, "receipt");
	assert.equal(plan.evidence.pr, "receipt");
	assert.equal(plan.evidence.delivery, "direct");
	assert.deepEqual(
		plan.kept.map((item) => [item.path, item.kind]),
		[
			[".local", "local"],
			["node_modules", "junction"],
		],
	);
	assert.equal(existsSync(join(f.repo, ".local", "worktree-retirement")), false);
	assert.equal(git(f.folder, "status", "--porcelain=v1", "--ignored=matching"), before);
	assert.equal(existsSync(join(f.folder, ".local", "qa", "report.txt")), true);
});

test("正常回收：资料收进隔离目录、分支和历史保留、可重复运行", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const plan = await inspectRetirement(options(f, { takeover: file }));
	const result = await retireWorktree(options(f, { takeover: file }));
	assert.equal(result.removed, true);
	assert.equal(existsSync(f.folder), false);
	assert.equal(existsSync(join(f.repo, ".git", "worktrees", "repo-history")), false);
	assert.equal(git(f.repo, "rev-parse", `refs/heads/${f.branch}`), f.head);
	assert.equal(git(f.repo, "rev-parse", "refs/remotes/origin/main"), f.merge);
	assert.equal(readFileSync(join(plan.quarantine, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
	assert.equal(lstatSync(join(plan.quarantine, "kept", "node_modules")).isSymbolicLink(), true);
	assert.equal(readlinkSync(join(plan.quarantine, "kept", "node_modules")), f.modules);
	assert.equal(readFileSync(join(f.modules, "dep.txt"), "utf8"), "dependency\n");
	const record = JSON.parse(readFileSync(join(plan.quarantine, "record.json"), "utf8"));
	assert.equal(record.status, "removed");
	assert.match(readFileSync(join(plan.quarantine, "journal.jsonl"), "utf8"), /"phase":"removed"/);
	const again = await retireWorktree(options(f, { takeover: file }));
	assert.equal(again.state, "retired");
	assert.equal(again.removed, false);
});

test("未声明的忽略资料、声明与实际不符、脏树和空目录都保留现场", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	mkdirSync(join(f.folder, "dist"));
	writeFileSync(join(f.folder, "dist", "bundle.js"), "unknown\n");
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /未声明的忽略资料/);
	rmSync(join(f.folder, "dist"), { recursive: true });

	// 声明为本地目录，实际是目录联接：拒绝。
	await assert.rejects(
		inspectRetirement(options(f, { takeover: takeover(f, { keep: [{ path: ".local", kind: "local" }, { path: "node_modules", kind: "local" }] }) })),
		/不是真实目录/,
	);

	writeFileSync(join(f.folder, "note.txt"), "dirty\n");
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /未提交或未跟踪内容/);
	git(f.folder, "checkout", "--", "note.txt");

	writeFileSync(join(f.folder, "extra.txt"), "untracked\n");
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /未提交或未跟踪内容/);
	rmSync(join(f.folder, "extra.txt"));

	mkdirSync(join(f.folder, "empty-dir"));
	await assert.rejects(inspectRetirement(options(f, { takeover: takeover(f) })), /未登记的空目录/);
	rmSync(join(f.folder, "empty-dir"), { recursive: true });
	assert.equal(existsSync(f.folder), true);
});

test("路径替换、锁定、主工作区和非本项目布局一律拒绝", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f);

	const moved = join(f.temp, "moved");
	git(f.repo, "worktree", "move", f.folder, moved);
	link(moved, f.folder);
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /不是真实目录|已被链接替换/);
	rmSync(f.folder);
	git(f.repo, "worktree", "move", moved, f.folder);

	git(f.repo, "worktree", "lock", f.folder);
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /锁定/);
	git(f.repo, "worktree", "unlock", f.folder);

	await assert.rejects(inspectRetirement(options(f, { folder: f.repo, takeover: file })), /拒绝接管主工作区/);
	await assert.rejects(inspectRetirement(options(f, { folder: f.temp, takeover: file })), /上级目录|不是真实目录|不是本仓库登记/);

	// Orca 管理的目录与非本项目布局都不接管。
	const orca = join(f.temp, "orca", "workspaces", "tree");
	mkdirSync(join(f.temp, "orca", "workspaces"), { recursive: true });
	git(f.repo, "worktree", "add", "-q", "-b", "feat/orca", orca, f.merge);
	await assert.rejects(
		inspectRetirement({ ...options(f, { folder: orca, branch: "feat/orca", head: f.merge, takeover: file }) }),
		/Orca|布局/,
	);
	assert.equal(existsSync(f.folder), true);
});

test("会话绑定保护：离线会话、路径别名、子目录和隔离源都拒绝", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const official = join(f.repo, ".local", "pi-roam");

	// 正式 Pi 里一个离线会话仍绑定该目录。
	makeStore(official, { agents: [{ session: "s-1", folder: f.folder }] });
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);

	// 路径别名（大小写与分隔符不同）同样保护。
	makeStore(official, { agents: [{ session: "s-1", folder: win ? f.folder.split("\\").join("/").toUpperCase() : `${f.folder}/.` }] });
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);

	// 绑定到子目录也保护。
	makeStore(official, { agents: [{ session: "s-1", folder: join(f.folder, "sub") }] });
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);

	// 隔离实例绑定同样保护；登记了却找不到的隔离会话按数据不全拒绝。
	makeStore(official);
	makeStore(join(f.repo, ".local", "iso", "pi"), { agents: [{ session: "s-2", folder: f.folder }] });
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);
	makeStore(join(f.repo, ".local", "iso", "pi"));
	writeFileSync(
		join(store(f), "isolated-runs.json"),
		JSON.stringify(manifest(19138, [runRow("dev34", S_MISSING)])),
	);
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /无法在任何 Pi 数据目录中核实/);

	// 找不到正式 Pi 数据目录时按数据不全拒绝。
	rmSync(official, { recursive: true });
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /找不到正式 Pi 数据目录/);
	assert.equal(existsSync(f.folder), true);
});

test("集成 PR：必须用回执证明真实 PR 头与任务合并的祖先关系", async (t) => {
	const f = fixture(t);
	// 把已合并的任务挪到发布分支上，再由集成 PR 合入主线。
	const release = "release/0.3.13";
	git(f.repo, "checkout", "-q", "-b", release, f.base);
	git(f.repo, "merge", "--no-ff", "-m", "chore(release): 集成 #34", f.branch);
	const taskMerge = git(f.repo, "rev-parse", "HEAD");
	writeFileSync(join(f.repo, "release.txt"), "release\n");
	git(f.repo, "add", "release.txt");
	git(f.repo, "commit", "-qm", "chore(release): 发布");
	const releaseHead = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "checkout", "-q", "main");
	git(f.repo, "merge", "--no-ff", "-m", "Merge pull request #31 from lmy414/release/0.3.13", release);
	const mainMerge = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "update-ref", "refs/remotes/origin/main", mainMerge);

	const task = { ...f, merge: taskMerge };
	writeReceipt(task, receipt(task, { baseRefName: release }));
	const integration = {
		number: 31,
		url: "https://github.com/lmy414/RoamBlocks/pull/31",
		state: "MERGED",
		baseRefName: "main",
		headRefName: release,
		headRefOid: releaseHead,
		mergeCommit: { oid: mainMerge },
		closingIssuesReferences: [{ url: "https://github.com/lmy414/RoamBlocks/issues/34" }],
	};
	writeReceipt(task, integration, "integration.json");
	const file = takeover(task, { keep: [] });
	const plan = await inspectRetirement(options(task, { takeover: file }));
	assert.equal(plan.evidence.delivery, "integration");

	// 集成回执的头提交不是主线合并提交的第二父提交：拒绝。
	writeReceipt(task, { ...integration, headRefOid: f.base }, "integration.json");
	await assert.rejects(inspectRetirement(options(task, { takeover: file })), /集成 PR 回执/);

	// 只有任务回执、没有集成回执：拒绝。
	rmSync(join(store(task, "merged-pr"), "integration.json"));
	await assert.rejects(inspectRetirement(options(task, { takeover: file })), /集成 PR 回执/);
	assert.equal(existsSync(f.folder), true);
});

test("官方账本只读：登记的普通任务工作树、未结任务和会话绑定都拒绝接管", async (t) => {
	const registered = fixture(t);
	writeReceipt(registered, receipt(registered));
	ledger(registered, { trees: [{ status: "ready" }] });
	await assert.rejects(
		inspectRetirement(options(registered, { takeover: takeover(registered) })),
		/普通任务工作树/,
	);

	const pending = fixture(t);
	writeReceipt(pending, receipt(pending));
	ledger(pending, { tasks: [{ id: "t1", state: "review", delivery: { branch: pending.branch } }] });
	await assert.rejects(inspectRetirement(options(pending, { takeover: takeover(pending) })), /仍未结案/);

	const unreleased = fixture(t);
	writeReceipt(unreleased, receipt(unreleased));
	ledger(unreleased, { tasks: [{ id: "t2", state: "closed", delivery: { branch: unreleased.branch } }] });
	await assert.rejects(inspectRetirement(options(unreleased, { takeover: takeover(unreleased) })), /官方回收尚未完成/);

	const bound = fixture(t);
	writeReceipt(bound, receipt(bound));
	writeFileSync(join(store(bound, "task-sessions"), "s1.json"), JSON.stringify({ folder: bound.folder, task: "t3" }));
	await assert.rejects(inspectRetirement(options(bound, { takeover: takeover(bound) })), /任务会话记录/);
	assert.equal(existsSync(registered.folder) && existsSync(pending.folder) && existsSync(unreleased.folder), true);
});

test("isolated 模式不需要回执与验收记录，但保留全部通用检查", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	await assert.rejects(retireWorktree(options(f, { mode: "isolated" })), /beforeRemove/);
	await assert.rejects(retireWorktree(options(f, { mode: "isolated", beforeRemove: async () => {} })), /未声明的忽略资料/);

	let seen = false;
	await assert.rejects(
		retireWorktree(
			options(f, {
				mode: "isolated",
				keep: KEEP,
				beforeRemove: async () => {
					seen = true;
					assert.equal(existsSync(f.folder), true);
					assert.equal(git(f.repo, "rev-parse", `refs/heads/${f.branch}`), f.head);
					throw new Error("会话仍在占用");
				},
			}),
		),
		/会话仍在占用/,
	);
	assert.equal(seen, true);
	assert.equal(existsSync(f.folder), true);
	assert.equal(readFileSync(join(f.folder, ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
	assert.equal(lstatSync(join(f.folder, "node_modules")).isSymbolicLink(), true);

	const result = await retireWorktree(options(f, { mode: "isolated", keep: KEEP, beforeRemove: async () => {} }));
	assert.equal(result.removed, true);
	assert.equal(readFileSync(join(result.quarantine, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
	assert.equal(readFileSync(join(f.modules, "dep.txt"), "utf8"), "dependency\n");
});

test("隔离组：只放行来源精确匹配且列全的会话组，其余绑定一律阻塞", async (t) => {
	const f = fixture(t);
	const iso = join(f.repo, ".local", "iso", "pi");
	const official = join(f.repo, ".local", "pi-roam");
	const group = { source: iso, sessions: ["s-dev", "s-verify"] };
	const shape = (folder) => ({
		agents: [
			{ agent: "a-dev", session: "s-dev", folder },
			{ agent: "a-verify", session: "s-verify", folder },
		],
		conversations: [
			{ agent: "a-dev", folder },
			{ agent: "a-verify", folder },
		],
	});
	const base = options(f, { mode: "isolated", keep: [], beforeRemove: async () => {} });
	makeStore(iso, shape(f.folder));
	makeStore(official);

	// 历史路径绝不能传隔离组。
	await assert.rejects(
		inspectRetirement(options(f, { takeover: takeover(f, { keep: [] }), isolatedGroup: group })),
		/history 模式不接受 isolatedGroup/,
	);
	// 预检放行：该组可以尚未归档。
	const plan = await inspectRetirement({ ...base, isolatedGroup: group });
	assert.equal(plan.state, "ready");

	// 未列出的会话。
	makeStore(iso, {
		...shape(f.folder),
		agents: [...shape(f.folder).agents, { agent: "a-other", session: "s-other", folder: f.folder }],
	});
	await assert.rejects(inspectRetirement({ ...base, isolatedGroup: group }), /Pi 会话仍绑定/);

	// 列出的会话绑定到子目录。
	makeStore(iso, {
		agents: [
			{ agent: "a-dev", session: "s-dev", folder: join(f.folder, "sub") },
			{ agent: "a-verify", session: "s-verify", folder: f.folder },
		],
	});
	await assert.rejects(inspectRetirement({ ...base, isolatedGroup: group }), /Pi 会话仍绑定/);

	// 其他实例的绑定。
	makeStore(iso, shape(f.folder));
	makeStore(official, { agents: [{ agent: "a-home", session: "s-home", folder: f.folder }] });
	await assert.rejects(inspectRetirement({ ...base, isolatedGroup: group }), /Pi 会话仍绑定/);
	makeStore(official);

	// 来源不在已核对的目录里；会话在该来源找不到。
	await assert.rejects(
		inspectRetirement({ ...base, isolatedGroup: { source: join(f.temp, "nowhere"), sessions: group.sessions } }),
		/隔离组来源不在已核对的 Pi 数据目录中/,
	);
	makeStore(iso, { agents: [{ agent: "a-dev", session: "s-dev", folder: f.folder }] });
	await assert.rejects(inspectRetirement({ ...base, isolatedGroup: group }), /在该来源中找不到/);

	// 映射不到会话编号的 conversation 是未核对象。
	makeStore(iso, { agents: shape(f.folder).agents, conversations: [{ agent: "a-ghost", folder: f.folder }] });
	await assert.rejects(inspectRetirement({ ...base, isolatedGroup: group }), /Pi 会话仍绑定/);

	// 全部核实后可以回收，beforeRemove 在删除前由调用方取归档结果。
	makeStore(iso, shape(f.folder));
	let archived = false;
	const result = await retireWorktree({
		...base,
		isolatedGroup: group,
		beforeRemove: async () => {
			archived = true;
			assert.equal(existsSync(f.folder), true);
		},
	});
	assert.equal(archived, true);
	assert.equal(result.removed, true);
	assert.equal(existsSync(f.folder), false);
});

test("删除前复查：预检通过后出现异组占用仍拒绝", async (t) => {
	const f = fixture(t);
	const iso = join(f.repo, ".local", "iso", "pi");
	const group = { source: iso, sessions: ["s-dev"] };
	makeStore(iso, { agents: [{ agent: "a-dev", session: "s-dev", folder: f.folder }] });
	makeStore(join(f.repo, ".local", "pi-roam"));
	const base = options(f, { mode: "isolated", keep: [], beforeRemove: async () => {} });
	await inspectRetirement({ ...base, isolatedGroup: group });
	// 预检之后另一个实例又绑定该目录。
	makeStore(join(f.repo, ".local", "other", "pi"), { agents: [{ agent: "a-x", session: "s-x", folder: f.folder }] });
	await assert.rejects(retireWorktree({ ...base, isolatedGroup: group }), /Pi 会话仍绑定/);
	assert.equal(existsSync(f.folder), true);
});

test("中断后重试：资料已在隔离目录时不重复移动，直接完成回收", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const plan = await inspectRetirement(options(f, { takeover: file }));
	const dir = plan.quarantine;
	mkdirSync(join(dir, "kept"), { recursive: true });
	renameSync(join(f.folder, ".local"), join(dir, "kept", ".local"));
	renameSync(join(f.folder, "node_modules"), join(dir, "kept", "node_modules"));
	writeFileSync(
		join(dir, "record.json"),
		JSON.stringify({
			version: 1,
			mode: "history",
			status: "quarantined",
			repo: f.repo,
			folder: f.folder,
			branch: f.branch,
			head: f.head,
			merge: f.merge,
			issue: f.issue,
			pr: f.pr,
			declared: KEEP,
			kept: plan.kept,
		}),
	);
	const result = await retireWorktree(options(f, { takeover: file }));
	assert.equal(result.removed, true);
	assert.equal(existsSync(f.folder), false);
	assert.equal(readFileSync(join(dir, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
});

test("已有记录与本次声明不符时拒绝覆盖", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const dir = join(f.repo, ".local", "worktree-retirement", `${f.branch.replace(/[^A-Za-z0-9._-]/g, "-")}-${f.head.slice(0, 12)}`);
	mkdirSync(dir, { recursive: true });
	const record = (over) =>
		JSON.stringify({
			version: 1,
			mode: "history",
			status: "quarantined",
			repo: f.repo,
			folder: f.folder,
			branch: f.branch,
			head: f.head,
			merge: f.merge,
			issue: f.issue,
			pr: f.pr,
			declared: KEEP,
			kept: KEEP,
			...over,
		});
	writeFileSync(join(dir, "record.json"), record({ branch: "other" }));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /已有回收记录与本次声明不符/);
	// 记录必须绑定仓库与模式。
	writeFileSync(join(dir, "record.json"), record({ mode: "isolated" }));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /已有回收记录与本次声明不符/);
	writeFileSync(join(dir, "record.json"), record({ repo: join(f.temp, "elsewhere") }));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /已有回收记录与本次声明不符/);
	// 记录里的受保护路径必须是规范化的相对路径。
	writeFileSync(join(dir, "record.json"), record({ kept: [{ path: "../evil", kind: "local" }] }));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /已有回收记录与本次声明不符/);
	// 记录被悬空链接替换时拒绝。
	rmSync(join(dir, "record.json"));
	dangling(join(f.temp, "missing-record"), join(dir, "record.json"));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /被链接替换|状态无法核实/);
	assert.equal(existsSync(f.folder), true);
});

test("收纳与记录不向未知目标写入：同名目标、悬空链接和被替换的隔离目录都拒绝", async (t) => {
	// 隔离目录里已有同名目标：拒绝覆盖，资料和工作树都保留。
	const a = fixture(t);
	localMaterials(a);
	writeReceipt(a, receipt(a));
	const fileA = takeover(a);
	const planA = await inspectRetirement(options(a, { takeover: fileA }));
	mkdirSync(join(planA.quarantine, "kept", ".local"), { recursive: true });
	await assert.rejects(retireWorktree(options(a, { takeover: fileA })), /已有同名目标/);
	assert.equal(existsSync(a.folder), true);
	assert.equal(readFileSync(join(a.folder, ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");

	// 操作日志是悬空链接：拒绝写入，链接指向的外部文件不能被创建。
	const b = fixture(t);
	localMaterials(b);
	writeReceipt(b, receipt(b));
	const fileB = takeover(b);
	const planB = await inspectRetirement(options(b, { takeover: fileB }));
	mkdirSync(planB.quarantine, { recursive: true });
	const outside = join(b.temp, "outside.log");
	dangling(outside, join(planB.quarantine, "journal.jsonl"));
	await assert.rejects(retireWorktree(options(b, { takeover: fileB })), /操作日志|保护目录|拒绝写入|Pi 数据目录来源无法枚举或不可核实/);
	assert.equal(existsSync(outside), false);
	assert.equal(existsSync(b.folder), true);
	assert.equal(readFileSync(join(b.folder, ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");

	// 隔离目录本身被换成链接：逐级核验后拒绝。
	const c = fixture(t);
	localMaterials(c);
	writeReceipt(c, receipt(c));
	const fileC = takeover(c);
	const planC = await inspectRetirement(options(c, { takeover: fileC }));
	const elsewhere = join(c.temp, "elsewhere");
	mkdirSync(elsewhere);
	mkdirSync(join(c.repo, ".local", "worktree-retirement"), { recursive: true });
	link(elsewhere, planC.quarantine);
	await assert.rejects(retireWorktree(options(c, { takeover: fileC })), /保护目录|链接|Pi 数据目录来源无法枚举或不可核实/);
	assert.deepEqual(readdirSync(elsewhere), []);
	assert.equal(existsSync(c.folder), true);
	assert.equal(readFileSync(join(c.folder, ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
});

test("回调期间的新文件、新同名路径和目录替换都保留现场", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);

	// 回调注入未声明的忽略文件：删除前复核拒绝，资料改回原位。
	await assert.rejects(
		retireWorktree(
			options(f, {
				takeover: file,
				beforeRemove: async () => {
					mkdirSync(join(f.folder, "dist"), { recursive: true });
					writeFileSync(join(f.folder, "dist", "injected.js"), "injected\n");
				},
			}),
		),
		/未声明的忽略资料/,
	);
	assert.equal(existsSync(f.folder), true);
	assert.equal(readFileSync(join(f.folder, ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
	assert.equal(lstatSync(join(f.folder, "node_modules")).isSymbolicLink(), true);
	rmSync(join(f.folder, "dist"), { recursive: true });

	// 回调失败并新建同名路径：回退不覆盖，资料留在隔离目录。
	const plan = await inspectRetirement(options(f, { takeover: file }));
	await assert.rejects(
		retireWorktree(
			options(f, {
				takeover: file,
				beforeRemove: async () => {
					mkdirSync(join(f.folder, ".local", "new"), { recursive: true });
					writeFileSync(join(f.folder, ".local", "new", "marker.txt"), "回调期间新建\n");
					throw new Error("归档未完成");
				},
			}),
		),
		/归档未完成/,
	);
	assert.equal(readFileSync(join(f.folder, ".local", "new", "marker.txt"), "utf8"), "回调期间新建\n");
	assert.equal(readFileSync(join(plan.quarantine, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");
	assert.equal(existsSync(f.folder), true);
});

test("真实布局：依赖联接、Pi plugins 联接和开发树内部联接都不是 Pi 数据目录", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });

	// Pi plugins 目录下的插件联接；目标里故意放一个绑定本目录的存储，证明完全不跟随。
	const pluginSource = join(f.temp, "plugin-source");
	makeStore(pluginSource, { agents: [{ session: "s-plugin", folder: f.folder }] });
	mkdirSync(join(f.repo, ".local", "pi-roam", "plugins"), { recursive: true });
	link(pluginSource, join(f.repo, ".local", "pi-roam", "plugins", "roamblocks-home"));

	// 开发树内部的依赖联接，目标里同样放一个绑定本目录的存储。
	const modules = join(f.temp, "modules-with-store");
	makeStore(modules, { agents: [{ session: "s-modules", folder: f.folder }] });
	const tree = join(f.repo, ".local", "worktrees", "dev");
	mkdirSync(join(tree, "coordinator"), { recursive: true });
	link(modules, join(tree, "coordinator", "node_modules"));
	mkdirSync(join(tree, "plugins", "roamblocks-bunny"), { recursive: true });
	link(modules, join(tree, "plugins", "roamblocks-bunny", "node_modules"));

	const plan = await inspectRetirement(options(f, { takeover: file }));
	assert.equal(plan.state, "ready");
	assert.equal(JSON.stringify(plan).includes("s-plugin"), false);
	assert.equal(JSON.stringify(plan).includes("s-modules"), false);
});

test("未知来源、联接的 server 路径和联接的存储仍然拒绝", async (t) => {
	// 未知来源的链接目录。
	const a = fixture(t);
	writeReceipt(a, receipt(a));
	const fileA = takeover(a, { keep: [] });
	const elsewhere = join(a.temp, "elsewhere");
	mkdirSync(elsewhere);
	link(elsewhere, join(a.repo, ".local", "mystery"));
	await assert.rejects(inspectRetirement(options(a, { takeover: fileA })), /无法枚举或不可核实/);

	// server 路径是联接。
	const b = fixture(t);
	writeReceipt(b, receipt(b));
	const fileB = takeover(b, { keep: [] });
	const behind = join(b.temp, "behind");
	makeStore(behind);
	mkdirSync(join(b.repo, ".local", "inst"), { recursive: true });
	link(join(behind, "server"), join(b.repo, ".local", "inst", "server"));
	await assert.rejects(inspectRetirement(options(b, { takeover: fileB })), /无法枚举或不可核实/);

	// 存储文件本身是链接。
	const c = fixture(t);
	writeReceipt(c, receipt(c));
	const fileC = takeover(c, { keep: [] });
	makeStore(join(c.temp, "holder"));
	const realStore = join(c.temp, "real-store");
	mkdirSync(realStore, { recursive: true });
	renameSync(join(c.temp, "holder", "server", "store.sqlite"), join(realStore, "store.sqlite"));
	mkdirSync(join(c.repo, ".local", "inst", "server"), { recursive: true });
	link(realStore, join(c.repo, ".local", "inst", "server", "store.sqlite"));
	await assert.rejects(inspectRetirement(options(c, { takeover: fileC })), /无法枚举或不可核实/);
});

test("动态目录里的同名非存储内容不阻塞，真实但读不出的存储仍拒绝", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	// 同名普通文件、目录名冒充存储、名为 server 的普通文件都不是数据目录。
	mkdirSync(join(f.repo, ".local", "scratch", "server"), { recursive: true });
	writeFileSync(join(f.repo, ".local", "scratch", "server", "store.sqlite"), "not a database\n");
	mkdirSync(join(f.repo, ".local", "scratch2", "server", "store.sqlite"), { recursive: true });
	mkdirSync(join(f.repo, ".local", "scratch3"), { recursive: true });
	writeFileSync(join(f.repo, ".local", "scratch3", "server"), "not a directory\n");
	const plan = await inspectRetirement(options(f, { takeover: file }));
	assert.equal(plan.state, "ready");

	// 文件头是 SQLite 但打不开：按真实存储不可读拒绝。
	const broken = join(f.repo, ".local", "broken", "server");
	mkdirSync(broken, { recursive: true });
	writeFileSync(join(broken, "store.sqlite"), `SQLite format 3\0${"x".repeat(64)}`);
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 数据目录不可读或取证失败：broken/);
});

test("隔离模式支持组合 PR：集成回执对象证明真实 PR 头与任务合并", async (t) => {
	// 任务分支先合入集成分支，再由集成 PR 合入主线；merge 是集成 PR 的主线合并。
	const f = fixture(t);
	const release = "release/0.3.13";
	git(f.repo, "checkout", "-q", "-b", release, f.base);
	git(f.repo, "merge", "--no-ff", "-m", "chore(release): 集成 #34", f.branch);
	writeFileSync(join(f.repo, "release.txt"), "release\n");
	git(f.repo, "add", "release.txt");
	git(f.repo, "commit", "-qm", "chore(release): 发布");
	const releaseHead = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "checkout", "-q", "main");
	git(f.repo, "merge", "--no-ff", "-m", "Merge pull request #31 from lmy414/release/0.3.13", release);
	const mainMerge = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "update-ref", "refs/remotes/origin/main", mainMerge);

	const receipt = {
		number: 31,
		url: "https://github.com/lmy414/RoamBlocks/pull/31",
		state: "MERGED",
		baseRefName: "main",
		headRefName: release,
		headRefOid: releaseHead,
		mergeCommit: { oid: mainMerge },
		closingIssuesReferences: [{ url: `https://github.com/lmy414/RoamBlocks/issues/${f.issue}` }],
	};
	const base = options(f, { merge: mainMerge, pr: 31, mode: "isolated", keep: [], beforeRemove: async () => {} });

	// 没有集成回执对象：拒绝。
	await assert.rejects(inspectRetirement(base), /组合交付需要/);
	// 回执的头提交不是实际主线合并的第二父提交：拒绝。
	await assert.rejects(
		inspectRetirement({ ...base, integrationReceipt: { ...receipt, headRefOid: f.base } }),
		/集成 PR 回执与本次声明/,
	);
	// 回执没有关联当前 Issue：拒绝。
	await assert.rejects(
		inspectRetirement({ ...base, integrationReceipt: { ...receipt, closingIssuesReferences: [] } }),
		/集成 PR 回执与本次声明/,
	);
	// 回执给的是文件路径而不是对象：拒绝。
	await assert.rejects(inspectRetirement({ ...base, integrationReceipt: join(f.temp, "receipt.json") }), /需为 GitHub 回执对象/);

	const plan = await inspectRetirement({ ...base, integrationReceipt: receipt });
	assert.equal(plan.state, "ready");
	assert.equal(plan.evidence.delivery, "integration");
	assert.equal(plan.evidence.pr, "receipt");

	const result = await retireWorktree({ ...base, integrationReceipt: receipt });
	assert.equal(result.removed, true);
	assert.equal(existsSync(f.folder), false);
});

test("组合 PR 不能只靠共有祖先：任务合并不在该 PR 新增的历史里就拒绝", async (t) => {
	const f = fixture(t, { autoMerge: false });
	// 任务分支先直接合入主线，再由一个无关的集成分支合入主线。
	git(f.repo, "merge", "--no-ff", "-m", "chore: 直接合入 #34", f.branch);
	const release = "release/other";
	git(f.repo, "checkout", "-q", "-b", release, f.base);
	writeFileSync(join(f.repo, "other.txt"), "other\n");
	git(f.repo, "add", "other.txt");
	git(f.repo, "commit", "-qm", "chore(release): 无关发布");
	const releaseHead = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "checkout", "-q", "main");
	git(f.repo, "merge", "--no-ff", "-m", "Merge pull request #32 from lmy414/release/other", release);
	const mainMerge = git(f.repo, "rev-parse", "HEAD");
	git(f.repo, "update-ref", "refs/remotes/origin/main", mainMerge);

	const receipt = {
		number: 32,
		url: "https://github.com/lmy414/RoamBlocks/pull/32",
		state: "MERGED",
		baseRefName: "main",
		headRefName: release,
		headRefOid: releaseHead,
		mergeCommit: { oid: mainMerge },
		closingIssuesReferences: [{ url: `https://github.com/lmy414/RoamBlocks/issues/${f.issue}` }],
	};
	await assert.rejects(
		inspectRetirement(
			options(f, { merge: mainMerge, pr: 32, mode: "isolated", keep: [], beforeRemove: async () => {}, integrationReceipt: receipt }),
		),
		/找不到以任务头提交为第二父提交的任务合并/,
	);
	assert.equal(existsSync(f.folder), true);
});

test("移除意图：移除成功后崩溃可核实恢复，证据不足仍拒绝", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const plan = await inspectRetirement(options(f, { takeover: file }));
	const dir = plan.quarantine;
	mkdirSync(join(dir, "kept"), { recursive: true });
	renameSync(join(f.folder, ".local"), join(dir, "kept", ".local"));
	renameSync(join(f.folder, "node_modules"), join(dir, "kept", "node_modules"));
	const record = (status) =>
		JSON.stringify({
			version: 1,
			mode: "history",
			status,
			repo: f.repo,
			folder: f.folder,
			branch: f.branch,
			head: f.head,
			merge: f.merge,
			issue: f.issue,
			pr: f.pr,
			declared: KEEP,
			kept: plan.kept,
		});

	// 记录是移除意图但目录还在且身份对不上：不能认定完成，也不能盲目重试。
	writeFileSync(join(dir, "record.json"), record("removing"));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /目录身份与移除意图记录不符/);

	// 移除成功后崩溃：重试核实全量证据后恢复，并补写完成记录。
	git(f.repo, "worktree", "remove", "--", f.folder);
	const recovered = await retireWorktree(options(f, { takeover: file }));
	assert.equal(recovered.state, "retired");
	assert.equal(recovered.recovered, true);
	assert.equal(JSON.parse(readFileSync(join(dir, "record.json"), "utf8")).status, "removed");
	assert.equal(readFileSync(join(dir, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");

	// 记录既不是完成也不是移除意图：不能凭目录缺失认定。
	const g = fixture(t);
	localMaterials(g);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g);
	const planG = await inspectRetirement(options(g, { takeover: fileG }));
	mkdirSync(join(planG.quarantine, "kept"), { recursive: true });
	renameSync(join(g.folder, ".local"), join(planG.quarantine, "kept", ".local"));
	renameSync(join(g.folder, "node_modules"), join(planG.quarantine, "kept", "node_modules"));
	writeFileSync(
		join(planG.quarantine, "record.json"),
		JSON.stringify({
			version: 1,
			mode: "history",
			status: "quarantined",
			repo: g.repo,
			folder: g.folder,
			branch: g.branch,
			head: g.head,
			merge: g.merge,
			issue: g.issue,
			pr: g.pr,
			declared: KEEP,
			kept: planG.kept,
		}),
	);
	git(g.repo, "worktree", "remove", "--", g.folder);
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /拒绝凭目录缺失认定/);
});

test("账本工作目录是 JSON 字符串，checkout 与 delivery 路径按规范路径比较", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	// 官方账本把项目工作目录记成 JSON.stringify([realpath, dev, ino])。
	ledger(f, { workspace: { directory: JSON.stringify([f.folder, "1", "2"]), project: { id: "p", name: "RoamBlocks" } } });
	await assert.rejects(
		inspectRetirement(options(f, { takeover: takeover(f, { keep: [] }) })),
		/官方账本登记的项目工作目录/,
	);

	// checkout 与 delivery 里的路径按规范路径比较（大小写与分隔符不同也算同一目录）。
	const aliasOf = (folder) => (win ? folder.split("\\").join("/").toUpperCase() : folder);
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	ledger(g, { tasks: [{ id: "t1", state: "review", checkout: { id: "c1", branch: "other", identity: "1:2", folder: aliasOf(g.folder) } }] });
	await assert.rejects(inspectRetirement(options(g, { takeover: takeover(g, { keep: [] }) })), /仍未结案/);

	const h = fixture(t);
	writeReceipt(h, receipt(h));
	ledger(h, { tasks: [{ id: "t2", state: "closed", delivery: { branch: "other", released: true, folder: aliasOf(h.folder) } }] });
	const plan = await inspectRetirement(options(h, { takeover: takeover(h, { keep: [] }) }));
	assert.equal(plan.state, "ready");
});

test("依赖与插件联接、内部别名只在证明成立时略过，真实目录的未知存储不可漏", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	// 名字是 node_modules 的依赖联接与 plugins 目录下的插件联接：语义明确，略过。
	const modules = join(f.temp, "modules-with-store");
	makeStore(modules, { agents: [{ session: S_DEV, folder: f.folder }] });
	mkdirSync(join(f.repo, ".local", "vendor"), { recursive: true });
	link(modules, join(f.repo, ".local", "vendor", "node_modules"));
	mkdirSync(join(f.repo, ".local", "pi-roam", "plugins"), { recursive: true });
	link(modules, join(f.repo, ".local", "pi-roam", "plugins", "roamblocks-home"));
	// 指向本仓库 .local 内部、且已被本次枚举覆盖的别名：略过。
	const inner = join(f.repo, ".local", "real-instance");
	makeStore(inner);
	mkdirSync(join(f.repo, ".local", "alias"), { recursive: true });
	link(inner, join(f.repo, ".local", "alias", "pi"));
	const plan = await inspectRetirement(options(f, { takeover: file }));
	assert.equal(plan.state, "ready");

	// 目标路径里含 node_modules、但名字与位置都不符合语义且目标在外部的联接：不能略过。
	const sneaky = join(f.temp, "deps", "node_modules");
	makeStore(sneaky, { agents: [{ session: S_VERIFY, folder: f.folder }] });
	link(sneaky, join(f.repo, ".local", "vendor", "shared"));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /无法枚举或不可核实/);

	// 真实目录即使叫 node_modules 或在 plugins 下，含真实存储也不能漏。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	makeStore(join(g.repo, ".local", "node_modules", "pi"), { agents: [{ session: S_DEV, folder: g.folder }] });
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /Pi 会话仍绑定该目录/);
});

test("实例登记清单：未核实的会话、坏清单和身份冲突都保留现场", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	const instances = store(f, "isolated-instances");
	makeStore(join(f.repo, ".local", "iso", "pi"), { agents: [{ session: S_DEV, folder: join(f.temp, "elsewhere") }] });

	// 端口与文件名一致、作用域一致、会话可在数据目录中核实：正常清单。
	writeFileSync(join(instances, "19138.json"), JSON.stringify(manifest(19138, [runRow("dev34", S_DEV)])));
	const plan = await inspectRetirement(options(f, { takeover: file }));
	assert.equal(plan.state, "ready");

	// 副清单里有无法核实的会话：拒绝。
	writeFileSync(join(instances, "19139.json"), JSON.stringify(manifest(19139, [runRow("dev35", S_MISSING)])));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /无法在任何 Pi 数据目录中核实/);

	// 端口与文件名不符：保留现场。
	writeFileSync(join(instances, "19139.json"), JSON.stringify(manifest(19140, [runRow("dev35", S_MISSING)])));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /端口与文件名不符/);

	// 作用域与另一份清单不一致：保留现场。
	writeFileSync(
		join(instances, "19139.json"),
		JSON.stringify(manifest(19139, [runRow("dev35", S_MISSING)], { ...SCOPE, botId: "other" })),
	);
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /作用域不一致/);

	// 内容损坏：保留现场。
	writeFileSync(join(instances, "19139.json"), "{ not json");
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /格式不符/);

	// 身份冲突：同一会话出现在两份清单里。
	rmSync(join(instances, "19139.json"));
	writeFileSync(join(instances, "19140.json"), JSON.stringify(manifest(19140, [runRow("dev36", S_DEV)])));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /身份冲突/);
	assert.equal(existsSync(f.folder), true);
});

test("副清单登记的会话绑定本目录时仍按真实占用保护，撤销或离线都不算安全", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	const instances = store(f, "isolated-instances");
	makeStore(join(f.repo, ".local", "iso", "pi"), { agents: [{ session: S_DEV, folder: f.folder }] });
	writeFileSync(join(instances, "19138.json"), JSON.stringify(manifest(19138, [runRow("dev34", S_DEV)])));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);

	// 登记已撤销（清单里没有这一行）也不改变结论：占用以扫描到的真实会话为准。
	rmSync(join(instances, "19138.json"));
	await assert.rejects(inspectRetirement(options(f, { takeover: file })), /Pi 会话仍绑定该目录/);
	assert.equal(existsSync(f.folder), true);
});

/** 资料已收纳、移除意图已落盘、移除尚未发生的现场。 */
async function removingFixture(t) {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const plan = await inspectRetirement(options(f, { takeover: file }));
	mkdirSync(join(plan.quarantine, "kept"), { recursive: true });
	renameSync(join(f.folder, ".local"), join(plan.quarantine, "kept", ".local"));
	renameSync(join(f.folder, "node_modules"), join(plan.quarantine, "kept", "node_modules"));
	const write = (over = {}) =>
		writeFileSync(
			join(plan.quarantine, "record.json"),
			JSON.stringify({
				version: 1,
				mode: "history",
				status: "removing",
				repo: f.repo,
				folder: f.folder,
				identity: plan.identity,
				branch: f.branch,
				head: f.head,
				merge: f.merge,
				issue: f.issue,
				pr: f.pr,
				declared: KEEP,
				kept: plan.kept,
				...over,
			}),
		);
	return { f, file, plan, write };
}

test("移除意图已落盘但移除未完成：证据完整才允许重试，矛盾场景仍拒绝", async (t) => {
	// 证据完整时重试可以完成回收。
	const ok = await removingFixture(t);
	ok.write();
	const done = await retireWorktree(options(ok.f, { takeover: ok.file }));
	assert.equal(done.removed, true);
	assert.equal(existsSync(ok.f.folder), false);
	assert.equal(readFileSync(join(ok.plan.quarantine, "kept", ".local", "qa", "report.txt"), "utf8"), "本地验证资料\n");

	// 目录身份与记录不符：拒绝。
	const a = await removingFixture(t);
	a.write({ identity: "1:2" });
	await assert.rejects(inspectRetirement(options(a.f, { takeover: a.file })), /目录身份与移除意图记录不符/);

	// 目录仍在但 Git 已不再登记：拒绝。
	const b = await removingFixture(t);
	b.write();
	rmSync(join(b.f.repo, ".git", "worktrees", "repo-history"), { recursive: true, force: true });
	await assert.rejects(inspectRetirement(options(b.f, { takeover: b.file })), /登记目录|已不再登记/);

	// 只删了一部分：登记目录缺 gitdir，拒绝。
	const c = await removingFixture(t);
	c.write();
	rmSync(join(c.f.repo, ".git", "worktrees", "repo-history", "gitdir"), { force: true });
	await assert.rejects(inspectRetirement(options(c.f, { takeover: c.file })), /gitdir/);

	// 隔离目录里的资料缺失：拒绝。
	const d = await removingFixture(t);
	d.write();
	rmSync(join(d.plan.quarantine, "kept", ".local"), { recursive: true, force: true });
	await assert.rejects(inspectRetirement(options(d.f, { takeover: d.file })), /已收纳的资料缺失/);

	// 资料仍在工作树：拒绝。
	const e = await removingFixture(t);
	e.write();
	mkdirSync(join(e.f.folder, ".local"), { recursive: true });
	await assert.rejects(inspectRetirement(options(e.f, { takeover: e.file })), /已收纳的资料仍在工作树/);
});

test("二级依赖别名：只用链接元数据有界解析链，落点必须是已枚举的真实目录", async (t) => {
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	// 落点是已枚举的真实目录，里面有真实存储；链上有一个中间联接。
	const landing = join(f.repo, ".local", "real-roam");
	makeStore(landing);
	mkdirSync(join(f.repo, ".local", "hop"), { recursive: true });
	link(landing, join(f.repo, ".local", "hop", "b"));
	link(join(f.repo, ".local", "hop", "b"), join(f.repo, ".local", "roam"));
	const plan = await inspectRetirement(options(f, { takeover: file }));
	assert.equal(plan.state, "ready");

	// 成环：拒绝。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	mkdirSync(join(g.repo, ".local", "hop"), { recursive: true });
	link(join(g.repo, ".local", "hop", "b"), join(g.repo, ".local", "loop-a"));
	link(join(g.repo, ".local", "loop-a"), join(g.repo, ".local", "hop", "b"));
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /无法枚举或不可核实/);

	// 落点在枚举范围之外：拒绝。
	const h = fixture(t);
	writeReceipt(h, receipt(h));
	const fileH = takeover(h, { keep: [] });
	const outside = join(h.temp, "outside");
	mkdirSync(outside);
	link(outside, join(h.repo, ".local", "escape"));
	await assert.rejects(inspectRetirement(options(h, { takeover: fileH })), /无法枚举或不可核实/);
});

test("官方测试 provider 联接：严格匹配来源、目标与无中间联接才略过", async (t) => {
	const providerPath = (repo) =>
		join(repo, "plugins", "roamblocks-starter", "node_modules", "@earendil-works", "pi-roam", "src", "api", "v1", "testing", "faux-model-provider");

	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	mkdirSync(providerPath(f.repo), { recursive: true });
	const shipped = join(f.repo, ".local", "iso", "pi", "server", "shipped");
	mkdirSync(shipped, { recursive: true });
	link(providerPath(f.repo), join(shipped, "faux-model-provider"));
	assert.equal((await inspectRetirement(options(f, { takeover: file }))).state, "ready");

	// 目标不是固定的 provider 路径：拒绝。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	const other = join(g.repo, "plugins", "roamblocks-starter", "node_modules", "@earendil-works", "pi-roam", "src", "api", "v1", "testing", "other");
	mkdirSync(other, { recursive: true });
	const shippedG = join(g.repo, ".local", "iso", "pi", "server", "shipped");
	mkdirSync(shippedG, { recursive: true });
	link(other, join(shippedG, "faux-model-provider"));
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /无法枚举或不可核实/);

	// 目标路径上有中间联接：拒绝。
	const h = fixture(t);
	writeReceipt(h, receipt(h));
	const fileH = takeover(h, { keep: [] });
	const realModules = join(h.temp, "real-modules");
	mkdirSync(join(realModules, "@earendil-works", "pi-roam", "src", "api", "v1", "testing", "faux-model-provider"), { recursive: true });
	mkdirSync(join(h.repo, "plugins", "roamblocks-starter"), { recursive: true });
	link(realModules, join(h.repo, "plugins", "roamblocks-starter", "node_modules"));
	const shippedH = join(h.repo, ".local", "iso", "pi", "server", "shipped");
	mkdirSync(shippedH, { recursive: true });
	link(providerPath(h.repo), join(shippedH, "faux-model-provider"));
	await assert.rejects(inspectRetirement(options(h, { takeover: fileH })), /无法枚举或不可核实/);

	// 链接不在 shipped 目录下：拒绝。
	const i = fixture(t);
	writeReceipt(i, receipt(i));
	const fileI = takeover(i, { keep: [] });
	mkdirSync(providerPath(i.repo), { recursive: true });
	mkdirSync(join(i.repo, ".local", "iso", "pi", "server", "extra"), { recursive: true });
	link(providerPath(i.repo), join(i.repo, ".local", "iso", "pi", "server", "extra", "faux-model-provider"));
	await assert.rejects(inspectRetirement(options(i, { takeover: fileI })), /无法枚举或不可核实/);
});

test("升级测试遗留依赖联接：只有同级历史树本身不存在才略过", async (t) => {
	// 合成形状：<仓库>/.local/issue-<编号>-checks-<随机>/<宿主>/update-<随机>/.local/roam
	const shadowOf = (f, host, update = "update-cd34", checks = "issue-34-checks-ab12") =>
		join(f.repo, ".local", checks, host, update);
	const linkOf = (f, host, tree, update = "update-cd34", checks = "issue-34-checks-ab12") => {
		const shadow = shadowOf(f, host, update, checks);
		mkdirSync(join(shadow, ".local"), { recursive: true });
		link(join(dirname(f.repo), tree, ".local", "roam"), join(shadow, ".local", "roam"));
	};

	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	const repoName = basename(f.repo);
	// 两种宿主目录名都接受；同级历史树本身不存在 → 略过。
	linkOf(f, `${repoName}-task-checkouts`, `${repoName}-old-tree`);
	mkdirSync(join(shadowOf(f, `${repoName}-issue-34`, "update-ef56"), ".local"), { recursive: true });
	link(
		join(dirname(f.repo), `${repoName}-old-tree-2`, ".local", "roam"),
		join(shadowOf(f, `${repoName}-issue-34`, "update-ef56"), ".local", "roam"),
	);
	assert.equal((await inspectRetirement(options(f, { takeover: file }))).state, "ready");

	// 树在而 .local 或 roam 不在：仍然阻断。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	mkdirSync(join(dirname(g.repo), `${basename(g.repo)}-old-tree`), { recursive: true });
	linkOf(g, `${basename(g.repo)}-task-checkouts`, `${basename(g.repo)}-old-tree`);
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /无法枚举或不可核实/);

	// 树在且目标完整：阻断。
	const h = fixture(t);
	writeReceipt(h, receipt(h));
	const fileH = takeover(h, { keep: [] });
	mkdirSync(join(dirname(h.repo), `${basename(h.repo)}-old-tree`, ".local", "roam"), { recursive: true });
	linkOf(h, `${basename(h.repo)}-task-checkouts`, `${basename(h.repo)}-old-tree`);
	await assert.rejects(inspectRetirement(options(h, { takeover: fileH })), /无法枚举或不可核实/);

	// 宿主目录名不在两种形状之内：阻断。
	const i = fixture(t);
	writeReceipt(i, receipt(i));
	const fileI = takeover(i, { keep: [] });
	linkOf(i, "other-host", `${basename(i.repo)}-old-tree`);
	await assert.rejects(inspectRetirement(options(i, { takeover: fileI })), /无法枚举或不可核实/);

	// 上级目录不是 issue-<编号>-checks-<随机>：阻断。
	const j = fixture(t);
	writeReceipt(j, receipt(j));
	const fileJ = takeover(j, { keep: [] });
	linkOf(j, `${basename(j.repo)}-task-checkouts`, `${basename(j.repo)}-old-tree`, "update-cd34", "other-checks");
	await assert.rejects(inspectRetirement(options(j, { takeover: fileJ })), /无法枚举或不可核实/);

	// 目标树名不以仓库名开头，或不在仓库同级：阻断。
	const k = fixture(t);
	writeReceipt(k, receipt(k));
	const fileK = takeover(k, { keep: [] });
	linkOf(k, `${basename(k.repo)}-task-checkouts`, "unrelated-tree");
	await assert.rejects(inspectRetirement(options(k, { takeover: fileK })), /无法枚举或不可核实/);
});

test("解析链不能丢中途联接后的剩余路径，未核实的尾部一律拒绝", async (t) => {
	// 中途联接后的尾部可核实：略过。
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	const landing = join(f.repo, ".local", "real");
	makeStore(landing);
	mkdirSync(join(landing, "tail"), { recursive: true });
	mkdirSync(join(f.repo, ".local", "mid"), { recursive: true });
	link(landing, join(f.repo, ".local", "mid", "b"));
	link(join(f.repo, ".local", "mid", "b", "tail"), join(f.repo, ".local", "entry"));
	assert.equal((await inspectRetirement(options(f, { takeover: file }))).state, "ready");

	// 同样的链，但尾部不存在：不能因为丢掉尾部而误判为已覆盖。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	const landingG = join(g.repo, ".local", "real");
	makeStore(landingG);
	mkdirSync(join(g.repo, ".local", "mid"), { recursive: true });
	link(landingG, join(g.repo, ".local", "mid", "b"));
	link(join(g.repo, ".local", "mid", "b", "tail"), join(g.repo, ".local", "entry"));
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /无法枚举或不可核实/);
});

/** 已知旧表形状：agents 带 location，conversations 只有四列且可能为空。 */
function makeOldStore(dir, { agents = [], conversations = [], columns = null } = {}) {
	mkdirSync(join(dir, "server"), { recursive: true });
	const file = join(dir, "server", "store.sqlite");
	if (existsSync(file)) rmSync(file, { force: true });
	const db = new DatabaseSync(file);
	db.exec(
		`CREATE TABLE "${AGENTS}" (agentThing TEXT, session TEXT, main TEXT, location TEXT, run TEXT, busy TEXT, pending TEXT, active TEXT, wakeAt TEXT, lastMessageAt TEXT, answeredAt TEXT)`,
	);
	const conversationColumns = columns ?? ["agentThing", "run", "lastActivityAt", "archived"];
	db.exec(`CREATE TABLE "${CONVERSATIONS}" (${conversationColumns.map((name) => `${name} TEXT`).join(", ")})`);
	for (const row of agents) {
		db.prepare(`INSERT INTO "${AGENTS}" (agentThing, session, location) VALUES (?, ?, ?)`).run(
			row.agent ?? `agent-${row.session}`,
			row.session,
			JSON.stringify({ machine: "machine", folder: row.folder }),
		);
	}
	for (const row of conversations) {
		db.prepare(`INSERT INTO "${CONVERSATIONS}" (agentThing) VALUES (?)`).run(row.agent ?? "agent-x");
	}
	db.close();
}

test("历史旧表：conversations 无 location 且为空时兼容，agents 的占用照常保护", async (t) => {
	// 旧表、conversations 为空、agents 不绑定本目录：不因该库阻断。
	const f = fixture(t);
	writeReceipt(f, receipt(f));
	const file = takeover(f, { keep: [] });
	makeOldStore(join(f.repo, ".local", "iso", "pi"), { agents: [{ session: S_DEV, folder: join(f.temp, "elsewhere") }] });
	assert.equal((await inspectRetirement(options(f, { takeover: file }))).state, "ready");

	// 旧表、conversations 为空、agents 绑定本目录：仍然保护，绝不跳过该库。
	const g = fixture(t);
	writeReceipt(g, receipt(g));
	const fileG = takeover(g, { keep: [] });
	makeOldStore(join(g.repo, ".local", "iso", "pi"), { agents: [{ session: S_DEV, folder: g.folder }] });
	await assert.rejects(inspectRetirement(options(g, { takeover: fileG })), /Pi 会话仍绑定该目录/);

	// 旧表 conversations 非空：阻断。
	const h = fixture(t);
	writeReceipt(h, receipt(h));
	const fileH = takeover(h, { keep: [] });
	makeOldStore(join(h.repo, ".local", "iso", "pi"), { conversations: [{ agent: "agent-x" }] });
	await assert.rejects(inspectRetirement(options(h, { takeover: fileH })), /已知旧表 conversations 非空/);

	// 旧表缺列：阻断。
	const i = fixture(t);
	writeReceipt(i, receipt(i));
	const fileI = takeover(i, { keep: [] });
	makeOldStore(join(i.repo, ".local", "iso", "pi"), { columns: ["agentThing", "run", "lastActivityAt"] });
	await assert.rejects(inspectRetirement(options(i, { takeover: fileI })), /conversations 形状未知/);

	// 现代表行为不变：conversations 有 location 时仍按原规则读取。
	const j = fixture(t);
	writeReceipt(j, receipt(j));
	const fileJ = takeover(j, { keep: [] });
	makeStore(join(j.repo, ".local", "iso", "pi"), {
		agents: [{ agent: "a-dev", session: S_DEV, folder: join(j.temp, "elsewhere") }],
		conversations: [{ agent: "a-dev", folder: j.folder }],
	});
	await assert.rejects(inspectRetirement(options(j, { takeover: fileJ })), /Pi 会话仍绑定该目录/);
});

test("CLI 只提供 plan 与 apply，不暴露 isolated 参数", async (t) => {
	const f = fixture(t);
	localMaterials(f);
	writeReceipt(f, receipt(f));
	const file = takeover(f);
	const args = [
		"--repo", f.repo,
		"--folder", f.folder,
		"--branch", f.branch,
		"--head", f.head,
		"--merge", f.merge,
		"--issue", "34",
		"--pr", "34",
		"--takeover", file,
	];
	const plan = spawnSync(process.execPath, [script, "plan", ...args, "--json"], { encoding: "utf8", windowsHide: true });
	assert.equal(plan.status, 0, plan.stderr);
	assert.equal(JSON.parse(plan.stdout).state, "ready");
	assert.equal(existsSync(f.folder), true);

	const denied = spawnSync(process.execPath, [script, "apply", ...args, "--mode", "isolated"], { encoding: "utf8", windowsHide: true });
	assert.equal(denied.status, 1);
	assert.match(denied.stderr, /未知参数/);

	const missing = spawnSync(process.execPath, [script, "apply", ...args.slice(0, -2)], { encoding: "utf8", windowsHide: true });
	assert.equal(missing.status, 1);
	assert.match(missing.stderr, /takeover/);
	assert.equal(existsSync(f.folder), true);

	const applied = spawnSync(process.execPath, [script, "apply", ...args], { encoding: "utf8", windowsHide: true });
	assert.equal(applied.status, 0, applied.stderr);
	assert.equal(existsSync(f.folder), false);
	assert.equal(git(f.repo, "rev-parse", `refs/heads/${f.branch}`), f.head);
});

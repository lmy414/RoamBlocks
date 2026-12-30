// 隔离执行回收测试（#33）：用 Pi Roam 1.11.0 官方 testing 运行时在全新临时目录启动真实本机服务与真实会话工作进程，
// 归档配套 `scripts/isolated-archive` 由真实宿主加载并经官方 `ServerCommands` 调用；另在全新临时 loopback Pi 实例上
// 经官方数据目录通道实测宿主归档入口。Git 证据用临时仓库与临时工作树。不触碰任何正式实例、真实密钥或私人数据。
// 运行：node --test scripts/isolated-retire.test.mjs
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import {
	cpSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { createServer } from "node:net";
import { join, sep } from "node:path";
import { after, before, test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { promisify } from "node:util";
import { pathToFileURL } from "node:url";

const base = "../plugins/roamblocks-home/node_modules/@earendil-works/pi-roam/dist";
const { testServer, TEST_MODEL_PROVIDER, testModelProvider, owner, ids, callAnswer } = await import(
	`${base}/src/api/v1/testing.js`
);
const { BACKGROUND_CONTEXT: context } = await import(`${base}/src/api/v1/index.js`);
const { makeWorkspace, OneThing, ServerCommands, Things } = await import(`${base}/src/api/v1/server.js`);
const { SessionControl, SessionPresence, SessionWorkspace } = await import(`${base}/plugins/sessions/contract.js`);
const { ThisDevice } = await import(`${base}/plugins/environments/contract.js`);
const { registerRun, acceptRun, unregisterRun, unregisterExpected, verifyInstance } = await import("./isolated-runs.mjs");
const { planRetirement, retireRun, foldPrivate } = await import("./isolated-retire.mjs");
const { createHost } = await import("./isolated-retire-host.mjs");
const { readIsolatedRuns } = await import("../plugins/roamblocks-home/isolated-runs.ts");

const exec = promisify(execFile);
const win = process.platform === "win32";
const tempRoot = join(import.meta.dirname, "..", ".local", "tmp");
const scriptPath = join(import.meta.dirname, "isolated-retire.mjs");
const piCli = realpathSync(
	join(import.meta.dirname, "..", "plugins/roamblocks-home/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"),
);
let server;
let user;
let pi;
let machine;
let viewer;
let runRoot;
const tempDirs = [];
const homes = [];

// 临时夹具插件：只在全新临时实例里创建会话，供宿主归档入口实测；不随版本发布。
const FIXTURE = {
	"plugin.json": JSON.stringify(
		{
			name: "dev.roamblocks.test-fixture",
			version: "1.0.0",
			default: "on",
			title: "回收测试夹具",
			description: "临时夹具：在全新临时实例里创建会话，供回收脚本的宿主归档入口实测。",
			requires: ["pi.sessions"],
		},
		null,
		"\t",
	),
	"plugin.ts": [
		'import { plugin } from "@earendil-works/pi-roam/v1";',
		'export const fixturePlugin = plugin("dev.roamblocks.test-fixture");',
		"",
	].join("\n"),
	"server.ts": [
		'import { BACKGROUND_CONTEXT, contribute, defineFacet, type JsonValue, type PersonId, type WorkspaceId } from "@earendil-works/pi-roam/v1";',
		'import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";',
		'import { makeWorkspace, OneThing, ServerCommands, ServerRuntime, Things } from "@earendil-works/pi-roam/v1/server";',
		'import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";',
		'import { fixturePlugin } from "./plugin.ts";',
		"",
		"export default defineFacet((host) => {",
		'\tcontribute(host, fixturePlugin.id("command"), (self) => {',
		"\t\tconst runtime = self.registry(ServerRuntime);",
		"\t\tself.contribute(ServerCommands, {",
		'\t\t\tname: "fixture-session",',
		"\t\t\trun: async (_context, args?: JsonValue): Promise<JsonValue> => {",
		'\t\t\t\tconst input = (args ?? {}) as { op?: string; folder?: string };',
		"\t\t\t\ttry {",
		"\t\t\t\t\treturn await runtime.value.host.root(async (root) => {",
		"\t\t\t\t\t\tconst things = await root.get(Things, {});",
		"\t\t\t\t\t\tconst owner = await things.owner({}, root);",
		"\t\t\t\t\t\tconst pi = await things.pi({}, root);",
		'\t\t\t\t\t\tconst device = (await root.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId;',
		'\t\t\t\t\t\tif (input.op !== "make") return { kind: "ok", owner, pi, machine: device };',
		"\t\t\t\t\t\tconst made = await makeWorkspace(",
		"\t\t\t\t\t\t\tthings,",
		"\t\t\t\t\t\t\tSessionWorkspace,",
		"\t\t\t\t\t\t\t{",
		"\t\t\t\t\t\t\t\tworkspace: pi as WorkspaceId,",
		'\t\t\t\t\t\t\t\tname: "夹具会话",',
		"\t\t\t\t\t\t\t\tinput: { shared: false, location: { kind: \"folder\", location: { machine: device, folder: String(input.folder) } } },",
		'\t\t\t\t\t\t\t\tby: { kind: "person", person: owner as PersonId },',
		"\t\t\t\t\t\t\t},",
		"\t\t\t\t\t\t\troot,",
		"\t\t\t\t\t\t);",
		'\t\t\t\t\t\treturn { kind: "ok", session: made.workspace };',
		"\t\t\t\t\t}, BACKGROUND_CONTEXT);",
		"\t\t\t\t} catch {",
		'\t\t\t\t\treturn { kind: "failed" };',
		"\t\t\t\t}",
		"\t\t\t},",
		"\t\t});",
		"\t});",
		"});",
		"",
	].join("\n"),
};

before(async () => {
	mkdirSync(tempRoot, { recursive: true });
	runRoot = realpathSync(mkdtempSync(join(tempRoot, "retire-")));
	tempDirs.push(runRoot);
	const dataDir = join(runRoot, "pi-source");
	mkdirSync(dataDir);
	// 归档配套装进隔离实例自己的插件目录，由真实宿主构建并加载。
	cpSync(join(import.meta.dirname, "isolated-archive"), join(dataDir, "plugins", "isolated-archive"), {
		recursive: true,
	});
	server = await testServer(
		{ dataDir, idleMs: 20_000, ...(win ? { leaveOut: ["ssh"] } : { plugins: [TEST_MODEL_PROVIDER] }) },
		context,
	);
	if (win) {
		symlinkSync(TEST_MODEL_PROVIDER, join(server.shippedRoot, "faux-model-provider"), "junction");
		server = await server.restart(context);
	}
	user = await owner(server, context);
	pi = await server.host.root(async (r) => (await r.get(Things, {})).pi({}, r), context);
	machine = await server.host.root(async (r) => (await r.get(OneThing, { kind: ThisDevice.name })).thing.value, context);
	viewer = await server.client(user, context);
});

after(async () => {
	try {
		await server?.close(context);
	} finally {
		for (const home of homes) rmSync(home, { recursive: true, force: true });
		for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
	}
});

function scope() {
	return { owner: user.person, root: "C:/test/roamblocks", botId: "bot-main", projectId: pi };
}

function newHome() {
	const home = realpathSync(mkdtempSync(join(runRoot, "home-")));
	mkdirSync(join(home, "roamblocks"), { recursive: true });
	writeFileSync(join(home, "roamblocks", "owner.json"), JSON.stringify({ owner: user.person }));
	homes.push(home);
	return home;
}

async function newSession(script, folder, name = "测试会话") {
	const provider = await testModelProvider(server, { workspace: pi, by: user, script }, context);
	return server.host.root(async (r) => {
		const things = await r.get(Things, {});
		const input = {
			shared: false,
			location: { kind: "folder", location: { machine, folder } },
			model: { provider, model: ids.model("faux-1"), thinking: "off" },
		};
		return (
			await makeWorkspace(
				things,
				SessionWorkspace,
				{ workspace: pi, name, input, by: { kind: "person", person: user.person } },
				r,
			)
		).workspace;
	}, context);
}

async function send(session, text) {
	await server.host.root(async (r) => {
		const control = await r.get(SessionControl, { session });
		await control.send(
			{ author: { kind: "person", person: user.person, name: user.name }, text, requestId: randomUUID() },
			r,
		);
	}, context);
}

/** 真实宿主适配：经官方 `ServerCommands` 注册表执行配套命令（进程内测试服务没有官方 socket）。 */
const host = {
	ask: async (op, session, folder) =>
		server.host.root(async () => {
			const registry = await server.host.registry(ServerCommands, context);
			const command = registry.value.get("isolated-archive");
			assert.ok(command, "归档配套命令未注册");
			return command.run(context, { op, session, folder });
		}, context),
};
const running = async () => ({ status: "running" });
const stopped = async () => ({ status: "stopped" });

/** 有人打开会话：页面持有该会话的 presence，命令必须拒绝。 */
function hold(session, ms = 4_000) {
	return viewer.root(async (r) => {
		const presence = await r.get(SessionPresence, { session });
		await presence.count.watch(r);
		await delay(ms);
	}, context);
}

async function git(cwd, ...args) {
	const { stdout } = await exec(
		"git",
		[
			"-C",
			cwd,
			"-c",
			"user.name=RoamBlocks Test",
			"-c",
			"user.email=test@users.noreply.github.com",
			"-c",
			"commit.gpgsign=false",
			...args,
		],
		{
			cwd,
			windowsHide: true,
			env: { ...process.env, GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: win ? "NUL" : "/dev/null" },
		},
	);
	return stdout.trim();
}

/** 临时仓库 + 临时工作树 + 保留任务提交的普通合并；分支与记录在回收后仍保留。 */
async function fixture(name, issue = 33, pr = 7) {
	const root = realpathSync(mkdtempSync(join(runRoot, `git-${name}-`)));
	tempDirs.push(root);
	const repo = join(root, "repo");
	const folder = join(root, "tree");
	const branch = `fix/issue-${issue}`;
	mkdirSync(repo);
	await git(repo, "init", "-q");
	await git(repo, "checkout", "-q", "-b", "main");
	writeFileSync(join(repo, "base.txt"), "base\n");
	await git(repo, "add", "base.txt");
	await git(repo, "commit", "-q", "-m", "base");
	const base = await git(repo, "rev-parse", "HEAD");
	await git(repo, "worktree", "add", "-q", "-b", branch, folder, base);
	writeFileSync(join(folder, "task.txt"), "task\n");
	await git(folder, "add", "task.txt");
	// 同秒创建的夹具也必须有不同的提交，避免冲突回执与原件相同。
	await git(folder, "commit", "-q", "-m", `task ${name}`);
	const head = await git(folder, "rev-parse", "HEAD");
	const tree = await git(folder, "rev-parse", "HEAD^{tree}");
	const merge = await git(repo, "commit-tree", tree, "-p", base, "-p", head, "-m", "merge");
	await git(repo, "update-ref", "refs/remotes/origin/main", merge);
	const receipt = join(root, "receipt.json");
	writeFileSync(
		receipt,
		JSON.stringify({
			number: pr,
			url: `https://github.com/example/RoamBlocks/pull/${pr}`,
			state: "MERGED",
			baseRefName: "main",
			headRefName: branch,
			headRefOid: head,
			mergeCommit: { oid: merge },
			closingIssuesReferences: [{ url: `https://github.com/example/RoamBlocks/issues/${issue}` }],
		}),
	);
	return { repo, folder, branch, head, merge, base, receipt, issue, pr };
}

function reg(home, id, issue, session) {
	return registerRun(
		{
			data: home,
			source: server.dataDir,
			port: server.port,
			...scope(),
			id,
			issue,
			label: `开发 #${issue}`,
			session,
			workspace: session,
		},
		{ probe: running },
	);
}

function accept(home, id, receipt) {
	return acceptRun({ data: home, source: server.dataDir, id, receipt }, { probe: running });
}

function input(home, tree, id) {
	return {
		data: home,
		source: server.dataDir,
		id,
		repo: tree.repo,
		folder: tree.folder,
		branch: tree.branch,
		head: tree.head,
		merge: tree.merge,
		issue: tree.issue,
		pr: tree.pr,
	};
}

/** #34 模块的替身：isolated 模式在预检与正式回收时都必须拿到 beforeRemove 与 isolatedGroup；目录已不在时视为已回收。 */
function retirement(calls, extra = {}) {
	const check = (options) => {
		assert.equal(options.mode, "isolated");
		assert.equal(typeof options.beforeRemove, "function", "isolated 模式必须提供 beforeRemove 复核");
		// #34 只允许本组来源与同一目录的精确会话。
		assert.ok(options.isolatedGroup, "必须传 isolatedGroup");
		assert.equal(typeof options.isolatedGroup.source, "string");
		assert.ok(Array.isArray(options.isolatedGroup.sessions) && options.isolatedGroup.sessions.length > 0);
	};
	return {
		inspectRetirement: async (options) => {
			check(options);
			calls.push([
				"inspect",
				options.branch,
				options.head,
				options.merge,
				options.issue,
				options.pr,
				options.isolatedGroup.source,
				[...options.isolatedGroup.sessions],
			]);
			return { state: existsSync(options.folder) ? "ready" : "retired" };
		},
		retireWorktree: async (options) => {
			check(options);
			calls.push(["retire", options.mode, options.isolatedGroup.source, [...options.isolatedGroup.sessions]]);
			if (!existsSync(options.folder)) return { state: "retired", removed: false };
			await options.beforeRemove();
			await extra.afterRemove?.(options);
			calls.push(["removed"]);
			return { state: "retired", removed: true };
		},
	};
}

function registry(home) {
	return JSON.parse(readFileSync(join(home, "roamblocks", "isolated-runs.json"), "utf8"));
}

function writeRegistry(home, doc) {
	writeFileSync(join(home, "roamblocks", "isolated-runs.json"), JSON.stringify(doc));
}

function acceptance(home, id) {
	return join(home, "roamblocks", "isolated-acceptance", `${id}.json`);
}

async function archivedInStore(session, dataDir = server.dataDir) {
	const { DatabaseSync } = await import("node:sqlite");
	const db = new DatabaseSync(join(dataDir, "server", "store.sqlite"), { readOnly: true });
	try {
		const [row] = db
			.prepare('SELECT archived FROM "pi.things.store:pi.things.workspaces" WHERE workspace = ?')
			.all(session);
		return row?.archived === 1;
	} finally {
		db.close();
	}
}

test("成功：按组预检、宿主归档、工作树回收、撤销登记；分支与验收记录保留", { timeout: 120_000 }, async () => {
	const tree = await fixture("ok");
	const home = newHome();
	const first = await newSession(["ok"], tree.folder, "会话 A");
	const second = await newSession(["ok"], tree.folder, "会话 B");
	await reg(home, "dev-33-a", 33, first);
	await reg(home, "dev-33-b", 33, second);
	await accept(home, "dev-33-a", tree.receipt);
	await accept(home, "dev-33-b", tree.receipt);
	const calls = [];
	const deps = { host, verifyInstance: running, ...retirement(calls) };
	const plan = await planRetirement(input(home, tree, "dev-33-a"), deps);
	assert.deepEqual(plan.rows.map((row) => [row.id, row.archived]), [
		["dev-33-a", false],
		["dev-33-b", false],
	]);
	assert.match(plan.digest, /^[0-9a-f]{16}$/);
	// 交给 #34 的 isolatedGroup 严格取自已核准的整组：隔离实例来源与同一目录的精确会话。
	const group = [first, second].sort();
	assert.deepEqual(calls[0], ["inspect", tree.branch, tree.head, tree.merge, 33, 7, server.dataDir, group]);
	// 预检只读：没有归档、没有回收、没有撤销。
	assert.equal(await archivedInStore(first), false);
	assert.equal(registry(home).runs.length, 2);

	const result = await retireRun({ ...input(home, tree, "dev-33-a"), plan: plan.digest }, deps);
	assert.deepEqual(result.ids, ["dev-33-a", "dev-33-b"]);
	assert.deepEqual(result.archived, ["dev-33-a", "dev-33-b"]);
	assert.equal(await archivedInStore(first), true);
	assert.equal(await archivedInStore(second), true);
	// 归档与工作树回收先于撤销登记；执行时重新预检一次，删除前复核被调用，两次都带同一组。
	assert.deepEqual(calls.map((row) => row[0]), ["inspect", "inspect", "retire", "removed"]);
	assert.deepEqual(calls[1], ["inspect", tree.branch, tree.head, tree.merge, 33, 7, server.dataDir, group]);
	assert.deepEqual(calls[2], ["retire", "isolated", server.dataDir, group]);
	assert.deepEqual(registry(home).runs, []);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33-a.json")), false);
	// 保留分支和验收记录。
	assert.equal(await git(tree.repo, "rev-parse", `refs/heads/${tree.branch}`), tree.head);
	assert.equal(existsSync(acceptance(home, "dev-33-a")), true);
	assert.equal(existsSync(acceptance(home, "dev-33-b")), true);
});

test("阻塞：会话仍在工作、有人查看、实例离线都不回收，登记与现场保留", { timeout: 120_000 }, async () => {
	const tree = await fixture("blocked");
	const home = newHome();
	const gate = barrier();
	const busy = await newSession(gate.steps, tree.folder, "工作中");
	const idle = await newSession(["ok"], tree.folder, "空闲");
	await reg(home, "dev-33-busy", 33, busy);
	await reg(home, "dev-33-idle", 33, idle);
	await accept(home, "dev-33-busy", tree.receipt);
	await accept(home, "dev-33-idle", tree.receipt);
	const calls = [];
	const deps = { host, verifyInstance: running, ...retirement(calls) };
	await send(busy, "开始工作");
	try {
		await assert.rejects(planRetirement(input(home, tree, "dev-33-idle"), deps), /工作/);
		// 实例离线：不能把离线当作已验收。
		await assert.rejects(
			planRetirement(input(home, tree, "dev-33-idle"), { ...deps, verifyInstance: stopped }),
			/未在运行/,
		);
	} finally {
		gate.release();
	}
	await waitIdle(busy, tree.folder);
	// 有人查看：宿主按 SessionPresence 拒绝。
	const holding = hold(idle);
	await delay(300);
	await assert.rejects(planRetirement(input(home, tree, "dev-33-idle"), deps), /有人正在查看/);
	await holding;
	// 全程没有任何归档、回收或撤销。
	assert.equal(await archivedInStore(busy), false);
	assert.equal(await archivedInStore(idle), false);
	assert.equal(registry(home).runs.length, 2);
	assert.deepEqual(calls, []);
});

test("误绑定：验收记录、同目录未登记会话、登记行不在该目录、合并证据不符都拒绝", { timeout: 120_000 }, async () => {
	const tree = await fixture("misbound");
	const other = await fixture("other", 34, 8);
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	const stranger = await newSession(["ok"], tree.folder, "未登记");
	const elsewhere = await newSession(["ok"], other.folder, "另一目录");
	await reg(home, "dev-33", 33, session);
	await reg(home, "dev-34", 34, elsewhere);
	await accept(home, "dev-33", tree.receipt);
	const calls = [];
	const deps = { host, verifyInstance: running, ...retirement(calls) };

	// 同目录还有未登记的会话：不能只回收登记的那一行。
	await assert.rejects(planRetirement(input(home, tree, "dev-33"), deps), /同目录存在未登记的会话/);
	// 登记行不在这个工作树的会话里：目录与登记行不匹配。
	await assert.rejects(planRetirement(input(home, other, "dev-33"), deps), /登记行不在这个工作树的会话里/);
	// 未登记会话归档后仍不能绕过：先把它归档，再确认仍被拒绝。
	await host.ask("archive", stranger, tree.folder);
	assert.equal(await archivedInStore(stranger), true);
	await assert.rejects(planRetirement(input(home, tree, "dev-33"), deps), /同目录存在未登记的会话/);
	assert.equal(await archivedInStore(session), false);

	// 干净的一组：验收记录与合并证据不符（另一笔任务的头与合并提交）。
	const solo = await fixture("misbound-solo");
	const home2 = newHome();
	const alone = await newSession(["ok"], solo.folder, "单独会话");
	await reg(home2, "dev-33-solo", 33, alone);
	await accept(home2, "dev-33-solo", solo.receipt);
	await assert.rejects(
		planRetirement({ ...input(home2, solo, "dev-33-solo"), head: other.head, merge: other.merge }, deps),
		/验收记录与当前 owner 或合并证据不符/,
	);
	// 合并提交不是保留任务提交的普通合并：验收记录与参数一致，由 Git 证据拒绝。
	const tamperedTree = await fixture("misbound-merge");
	const tampered = join(runRoot, "tampered-receipt.json");
	writeFileSync(
		tampered,
		JSON.stringify({
			...JSON.parse(readFileSync(tamperedTree.receipt, "utf8")),
			mergeCommit: { oid: tamperedTree.base },
		}),
	);
	const home3 = newHome();
	const third = await newSession(["ok"], tamperedTree.folder, "第三条");
	await reg(home3, "dev-33-third", 33, third);
	await accept(home3, "dev-33-third", tampered);
	await assert.rejects(
		planRetirement({ ...input(home3, tamperedTree, "dev-33-third"), merge: tamperedTree.base }, deps),
		/合并提交不是保留任务提交的普通合并/,
	);
	assert.equal(registry(home).runs.length, 2);
	assert.deepEqual(calls, []);
});

test("目录绑定：子目录不算同一目录，别名算同一目录", { timeout: 120_000 }, async () => {
	const tree = await fixture("binding");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder, "正目录");
	const alias = await newSession(["ok"], `${tree.folder}${sep}`, "别名目录");
	await reg(home, "dev-33", 33, session);
	await reg(home, "dev-33-alias", 33, alias);
	await accept(home, "dev-33", tree.receipt);
	await accept(home, "dev-33-alias", tree.receipt);
	const calls = [];
	const deps = { host, verifyInstance: running, ...retirement(calls) };
	// 别名（末尾分隔符）按规范真实路径归入同一组。
	const plan = await planRetirement(input(home, tree, "dev-33"), deps);
	assert.deepEqual(plan.rows.map((row) => row.id).sort(), ["dev-33", "dev-33-alias"]);
	// 同一工作树的子目录里又出现一个会话：它不是同一个目录，必须拒绝。
	const inside = join(tree.folder, "sub");
	mkdirSync(inside);
	const nested = await newSession(["ok"], inside, "子目录");
	await assert.rejects(planRetirement(input(home, tree, "dev-33"), deps), /还绑定了其他目录/);
	await host.ask("archive", nested, inside);
	await assert.rejects(planRetirement(input(home, tree, "dev-33"), deps), /还绑定了其他目录/);
	assert.equal(registry(home).runs.length, 2);
});

test("部分失败：归档到一半被阻塞时保留现场，重试后完成", { timeout: 180_000 }, async () => {
	const tree = await fixture("partial");
	const home = newHome();
	const first = await newSession(["ok"], tree.folder, "先归档");
	const second = await newSession(["ok"], tree.folder, "后阻塞");
	await reg(home, "dev-33-a", 33, first);
	await reg(home, "dev-33-b", 33, second);
	await accept(home, "dev-33-a", tree.receipt);
	await accept(home, "dev-33-b", tree.receipt);
	const calls = [];
	let surprise = false;
	const flaky = {
		ask: async (op, session, folder) => {
			// 归档第二条前有人打开了会话：宿主必须拒绝。
			if (op === "archive" && session === second && surprise) {
				void hold(second);
				await delay(400);
			}
			return host.ask(op, session, folder);
		},
	};
	const deps = { host: flaky, verifyInstance: running, ...retirement(calls) };
	const plan = await planRetirement(input(home, tree, "dev-33-a"), deps);
	surprise = true;
	await assert.rejects(
		retireRun({ ...input(home, tree, "dev-33-a"), plan: plan.digest }, deps),
		/归档未完成.*dev-33-b.*已归档 1 条/,
	);
	// 第一条已归档，第二条与工作树、登记都保留。
	assert.equal(await archivedInStore(first), true);
	assert.equal(await archivedInStore(second), false);
	assert.equal(registry(home).runs.length, 2);
	assert.deepEqual(calls.filter((row) => row[0] !== "inspect"), []);
	// 缺少或过期的确认编号不能执行。
	surprise = false;
	await delay(4_500);
	await assert.rejects(
		retireRun({ ...input(home, tree, "dev-33-a"), plan: "0000000000000000" }, deps),
		/重新预检/,
	);
	// 重试：已归档的会话视为完成，其余照常完成。
	const again = await planRetirement(input(home, tree, "dev-33-a"), deps);
	assert.deepEqual(again.rows.map((row) => [row.id, row.archived]), [
		["dev-33-a", true],
		["dev-33-b", false],
	]);
	const result = await retireRun({ ...input(home, tree, "dev-33-a"), plan: again.digest }, deps);
	assert.deepEqual(result.archived, ["dev-33-a", "dev-33-b"]);
	assert.deepEqual(registry(home).runs, []);
});

test("恢复：工作树已移除、登记撤销到一半后重试仍能完成", { timeout: 180_000 }, async () => {
	const tree = await fixture("recover");
	const home = newHome();
	const first = await newSession(["ok"], tree.folder, "先撤销");
	const second = await newSession(["ok"], tree.folder, "后撤销");
	await reg(home, "dev-33-a", 33, first);
	await reg(home, "dev-33-b", 33, second);
	await accept(home, "dev-33-a", tree.receipt);
	await accept(home, "dev-33-b", tree.receipt);
	const calls = [];
	const plan = await planRetirement(input(home, tree, "dev-33-a"), {
		host,
		verifyInstance: running,
		...retirement(calls),
	});
	// 第一次：归档、回收工作树、撤销第一行后崩溃。
	const crashing = {
		inspectRetirement: async (options) => {
			assert.equal(typeof options.beforeRemove, "function");
			assert.ok(options.isolatedGroup);
			return { state: "ready" };
		},
		retireWorktree: async (options) => {
			assert.ok(options.isolatedGroup);
			await options.beforeRemove();
			await git(tree.repo, "worktree", "remove", "--", tree.folder);
			unregisterRun({ data: home, id: "dev-33-a" });
			const error = new Error("模拟崩溃");
			error.safe = true;
			throw error;
		},
	};
	await assert.rejects(
		retireRun(
			{ ...input(home, tree, "dev-33-a"), plan: plan.digest },
			{ host, verifyInstance: running, ...crashing },
		),
		/模拟崩溃/,
	);
	assert.equal(existsSync(tree.folder), false);
	assert.deepEqual(registry(home).runs.map((row) => row.id), ["dev-33-b"]);
	// 第二次：目录已不在、第一行已撤销；仍须核对归档、验收与作用域，再撤销剩余登记。
	const deps = { host, verifyInstance: running, ...retirement(calls) };
	const again = await planRetirement(input(home, tree, "dev-33-b"), deps);
	assert.deepEqual(again.rows.map((row) => [row.id, row.archived]), [["dev-33-b", true]]);
	// 重试仍传整组：已撤销登记的那一行仍在同一目录的会话里。
	assert.deepEqual(again.group, [first, second].sort());
	const result = await retireRun({ ...input(home, tree, "dev-33-b"), plan: again.digest }, deps);
	assert.deepEqual(result.ids, ["dev-33-b"]);
	assert.deepEqual(calls.filter((row) => row[0] === "retire").at(-1).slice(2), [server.dataDir, [first, second].sort()]);
	assert.deepEqual(registry(home).runs, []);
	assert.equal(await git(tree.repo, "rev-parse", `refs/heads/${tree.branch}`), tree.head);
	assert.equal(existsSync(acceptance(home, "dev-33-a")), true);
});

test("回收模块阻塞时保留登记与现场，可原样重试", { timeout: 120_000 }, async () => {
	const tree = await fixture("blocked-module");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	await accept(home, "dev-33", tree.receipt);
	const refusing = {
		inspectRetirement: async (options) => {
			assert.equal(typeof options.beforeRemove, "function");
			assert.ok(options.isolatedGroup);
			return { state: "ready" };
		},
		retireWorktree: async (options) => {
			assert.ok(options.isolatedGroup);
			await options.beforeRemove();
			const error = new Error("回收模块拒绝");
			error.safe = true;
			throw error;
		},
	};
	const deps = { host, verifyInstance: running, ...refusing };
	const plan = await planRetirement(input(home, tree, "dev-33"), deps);
	await assert.rejects(retireRun({ ...input(home, tree, "dev-33"), plan: plan.digest }, deps), /回收模块拒绝/);
	// 会话已归档，登记与工作树保留。
	assert.equal(await archivedInStore(session), true);
	assert.equal(registry(home).runs.length, 1);
	assert.equal(existsSync(tree.folder), true);
});

test("保护：不按 id 删除被替换的登记；作用域或端口变化后停止", { timeout: 180_000 }, async () => {
	const tree = await fixture("guard");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder, "唯一会话");
	await reg(home, "dev-33", 33, session);
	await accept(home, "dev-33", tree.receipt);
	// 归档并回收之后、撤销登记之前，登记行被换成另一个会话：撤销必须拒绝。
	const replaced = retirement([], {
		afterRemove: async () => {
			const doc = registry(home);
			const other = randomUUID();
			doc.runs[0] = { ...doc.runs[0], session: other, workspace: other };
			writeRegistry(home, doc);
		},
	});
	const plan = await planRetirement(input(home, tree, "dev-33"), {
		host,
		verifyInstance: running,
		...replaced,
	});
	await assert.rejects(
		retireRun({ ...input(home, tree, "dev-33"), plan: plan.digest }, { host, verifyInstance: running, ...replaced }),
		/登记已变化/,
	);
	const kept = registry(home).runs;
	assert.equal(kept.length, 1);
	assert.notEqual(kept[0].session, session);
	// 端口变化：撤销必须拒绝。
	writeRegistry(home, {
		version: 1,
		...scope(),
		port: server.port + 1,
		runs: [{ ...kept[0], session, workspace: session }],
	});
	const portChanged = retirement([], {
		afterRemove: async () => {
			const doc = registry(home);
			writeRegistry(home, { ...doc, port: server.port + 2 });
		},
	});
	const second = await planRetirement(input(home, tree, "dev-33"), {
		host,
		verifyInstance: running,
		...portChanged,
	});
	await assert.rejects(
		retireRun(
			{ ...input(home, tree, "dev-33"), plan: second.digest },
			{ host, verifyInstance: running, ...portChanged },
		),
		/登记作用域或端口已变化/,
	);
	assert.equal(registry(home).runs.length, 1);
});

test("第二实例：登记在实例清单的行按该清单回收，撤销只动这一份并落凭据", { timeout: 180_000 }, async () => {
	const other = await fixture("second-other");
	const tree = await fixture("second");
	const home = newHome();
	// 同一来源顶替第二台实例：两份清单按端口分开，端口与作用域各自取自所在清单。
	const regAt = (id, session, port) =>
		registerRun(
			{ data: home, source: server.dataDir, port, ...scope(), id, issue: 33, label: `开发 #33`, session, workspace: session },
			{ probe: running },
		);
	const first = await newSession(["ok"], other.folder, "原实例会话");
	const second = await newSession(["ok"], tree.folder, "第二实例会话");
	await regAt("dev-33-a", first, server.port);
	await regAt("dev-33-b", second, server.port + 1);
	const instanceFile = join(home, "roamblocks", "isolated-instances", `${server.port + 1}.json`);
	assert.equal(existsSync(instanceFile), true);
	await accept(home, "dev-33-b", tree.receipt);
	const calls = [];
	const deps = { host, verifyInstance: running, ...retirement(calls) };
	const plan = await planRetirement(input(home, tree, "dev-33-b"), deps);
	assert.equal(plan.port, server.port + 1);
	assert.deepEqual(plan.rows.map((row) => row.id), ["dev-33-b"]);

	const result = await retireRun({ ...input(home, tree, "dev-33-b"), plan: plan.digest }, deps);
	assert.deepEqual(result.ids, ["dev-33-b"]);
	// 只动这一份：原清单与它的状态文件原样保留；实例清单撤销到空即删除；撤销凭据落在新目录。
	assert.deepEqual(registry(home).runs.map((row) => row.id), ["dev-33-a"]);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33-a.json")), true);
	assert.equal(existsSync(instanceFile), false);
	const revoked = JSON.parse(readFileSync(join(home, "roamblocks", "isolated-revoked", "dev-33-b.json"), "utf8"));
	assert.equal(revoked.port, server.port + 1);
	assert.equal(revoked.session, second);
	assert.equal(existsSync(acceptance(home, "dev-33-b")), true);

	// 同一登记键出现在两份清单：拒绝，不猜哪一份。
	const row = { id: "dev-33-b", issue: 33, label: "开发 #33", session: second, workspace: second };
	writeRegistry(home, { version: 1, ...scope(), port: server.port, runs: [...registry(home).runs, row] });
	mkdirSync(join(home, "roamblocks", "isolated-instances"), { recursive: true });
	writeFileSync(instanceFile, JSON.stringify({ version: 1, ...scope(), port: server.port + 1, runs: [row] }));
	await assert.rejects(planRetirement(input(home, tree, "dev-33-b"), deps), /多份清单/);
});

test("仅撤销预期身份：锁内核对后精确撤销，非预期条目一律不动", { timeout: 180_000 }, async () => {
	const tree = await fixture("expected");
	const home = newHome();
	const done = await newSession(["ok"], tree.folder, "已归档会话");
	const busy = await newSession(["ok"], tree.folder, "未归档会话");
	const retry = await newSession(["ok"], tree.folder, "重试会话");
	await reg(home, "dev-33-done", 33, done);
	await reg(home, "dev-33-busy", 33, busy);
	await reg(home, "dev-33-retry", 33, retry);
	const file = join(home, "roamblocks", "isolated-runs.json");
	const revokedDir = join(home, "roamblocks", "isolated-revoked");
	const ghost = randomUUID();
	const expected = (id, session, overrides = {}) => ({
		data: home,
		source: server.dataDir,
		id,
		session,
		workspace: session,
		issue: 33,
		port: server.port,
		file,
		scope: scope(),
		...overrides,
	});
	const credential = (id, session, receipt) =>
		JSON.stringify({
			version: 1,
			id,
			issue: 33,
			port: server.port,
			session,
			workspace: session,
			...scope(),
			revokedAt: Date.now(),
			receipt,
		});

	// 反例：未归档、端口不符、清单路径不符、作用域不符、同 id 不同身份，都拒绝且不写任何文件。
	const manifestBefore = readFileSync(file, "utf8");
	const rejected = [
		[expected("dev-33-busy", busy), /会话尚未归档/],
		[expected("dev-33-busy", busy, { port: server.port + 1 }), /登记端口与预期不符/],
		[expected("dev-33-busy", busy, { file: join(home, "roamblocks", "isolated-instances", `${server.port}.json`) }), /登记清单位置与预期不符/],
		[expected("dev-33-busy", busy, { scope: { ...scope(), botId: "other-bot" } }), /登记作用域与预期不符/],
		[expected("dev-33-busy", ghost), /登记行身份与预期不符/],
	];
	for (const [input, reason] of rejected) assert.throws(() => unregisterExpected(input), reason);
	// 未命中：返回 null，不撤销任何东西。
	assert.equal(unregisterExpected(expected("dev-33-none", ghost)).removed, null);
	assert.equal(readFileSync(file, "utf8"), manifestBefore);
	assert.equal(existsSync(revokedDir), false);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33-busy.json")), true);
	// 凭据与预期不符（同键不同会话）：拒绝，清单不动。
	mkdirSync(revokedDir, { recursive: true });
	writeFileSync(join(revokedDir, "dev-33-busy.json"), credential("dev-33-busy", ghost, "0123456789abcdef"));
	assert.throws(() => unregisterExpected(expected("dev-33-busy", busy)), /撤销凭据与预期身份不符/);
	assert.equal(readFileSync(file, "utf8"), manifestBefore);

	// 正例：预期逐项相符且会话已归档 → 落凭据、清单去行、状态文件删除；其余行原样保留。
	assert.equal((await host.ask("archive", done, tree.folder)).archived, true);
	const removed = unregisterExpected(expected("dev-33-done", done));
	assert.deepEqual([removed.removed, removed.retried], ["dev-33-done", false]);
	assert.deepEqual(registry(home).runs.map((row) => row.id), ["dev-33-busy", "dev-33-retry"]);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33-done.json")), false);
	assert.equal(existsSync(join(revokedDir, "dev-33-done.json")), true);
	// 重试：凭据已落、登记未清 → 沿用原凭据，只补清单清理；登记已清后再调用什么都不做。
	assert.equal((await host.ask("archive", retry, tree.folder)).archived, true);
	const retryFile = join(revokedDir, "dev-33-retry.json");
	writeFileSync(retryFile, credential("dev-33-retry", retry, "fedcba9876543210"));
	const kept = readFileSync(retryFile, "utf8");
	const again = unregisterExpected(expected("dev-33-retry", retry));
	assert.deepEqual([again.removed, again.retried], ["dev-33-retry", true]);
	assert.equal(readFileSync(retryFile, "utf8"), kept);
	assert.deepEqual(registry(home).runs.map((row) => row.id), ["dev-33-busy"]);
	assert.equal(unregisterExpected(expected("dev-33-retry", retry)).removed, null);
});

test("撤销凭据：与预期一致时安全重试，与预期不符时预检与验收登记都拒绝", { timeout: 180_000 }, async () => {
	const tree = await fixture("revoked");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder, "已撤销会话");
	await reg(home, "dev-33", 33, session);
	await accept(home, "dev-33", tree.receipt);
	const dir = join(home, "roamblocks", "isolated-revoked");
	mkdirSync(dir, { recursive: true });
	const credentialFile = join(dir, "dev-33.json");
	const credential = (value) =>
		JSON.stringify({
			version: 1,
			id: "dev-33",
			issue: 33,
			port: server.port,
			session,
			workspace: session,
			...scope(),
			revokedAt: Date.now(),
			receipt: "0123456789abcdef",
			...value,
		});
	// 凭据已落、登记未清且与本行一致：预检允许，回收沿用原凭据只补清单清理。
	writeFileSync(credentialFile, credential({}));
	const kept = readFileSync(credentialFile, "utf8");
	const deps = { host, verifyInstance: running, ...retirement([]) };
	const plan = await planRetirement(input(home, tree, "dev-33"), deps);
	const result = await retireRun({ ...input(home, tree, "dev-33"), plan: plan.digest }, deps);
	assert.deepEqual(result.ids, ["dev-33"]);
	assert.deepEqual(registry(home).runs, []);
	assert.equal(readFileSync(credentialFile, "utf8"), kept);
	// 凭据与预期不符（同键不同会话）：预检拒绝，验收登记同样拒绝，现场保留。
	const other = newHome();
	const another = await newSession(["ok"], tree.folder, "另一会话");
	await reg(other, "dev-33", 33, another);
	await accept(other, "dev-33", tree.receipt);
	const ghost = randomUUID();
	mkdirSync(join(other, "roamblocks", "isolated-revoked"), { recursive: true });
	writeFileSync(
		join(other, "roamblocks", "isolated-revoked", "dev-33.json"),
		JSON.stringify({
			version: 1,
			id: "dev-33",
			issue: 33,
			port: server.port,
			session: ghost,
			workspace: ghost,
			...scope(),
			revokedAt: Date.now(),
			receipt: "0123456789abcdef",
		}),
	);
	await assert.rejects(planRetirement(input(other, tree, "dev-33"), deps), /该登记已撤销/);
	await assert.rejects(accept(other, "dev-33", tree.receipt), /已撤销/);
	assert.deepEqual(registry(other).runs.map((row) => row.id), ["dev-33"]);
});

test("验收登记：实例离线、PR 未合并、Issue 不符或会话身份冲突都不写验收记录", { timeout: 60_000 }, async () => {
	const tree = await fixture("accept");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	await assert.rejects(
		acceptRun({ data: home, source: server.dataDir, id: "dev-33", receipt: tree.receipt }, { probe: stopped }),
		/未在运行/,
	);
	const open = join(runRoot, "open-receipt.json");
	const doc = JSON.parse(readFileSync(tree.receipt, "utf8"));
	writeFileSync(open, JSON.stringify({ ...doc, state: "OPEN" }));
	await assert.rejects(accept(home, "dev-33", open), /尚未合并/);
	const wrongIssue = join(runRoot, "wrong-issue.json");
	writeFileSync(
		wrongIssue,
		JSON.stringify({ ...doc, closingIssuesReferences: [{ url: "https://github.com/example/RoamBlocks/issues/99" }] }),
	);
	await assert.rejects(accept(home, "dev-33", wrongIssue), /没有关联这一行的 Issue/);
	await assert.rejects(
		acceptRun({ data: home, source: server.dataDir, id: "dev-33-missing", receipt: tree.receipt }, { probe: running }),
		/没有这一行/,
	);
	assert.equal(existsSync(acceptance(home, "dev-33")), false);
	// 记录内容不同不能覆盖；相同内容重复登记保持原记录。
	const first = await accept(home, "dev-33", tree.receipt);
	const again = await accept(home, "dev-33", tree.receipt);
	assert.equal(again.acceptedAt, first.acceptedAt);
	const other = await fixture("accept-other", 33, 7);
	assert.notEqual(other.head, tree.head);
	await assert.rejects(accept(home, "dev-33", other.receipt), /内容不同/);
	// 已归档的会话身份冲突：不能再登记验收，原记录不变。
	await host.ask("archive", session, tree.folder);
	await assert.rejects(accept(home, "dev-33", tree.receipt), /身份冲突|找不到唯一会话/);
	assert.equal(JSON.parse(readFileSync(acceptance(home, "dev-33"), "utf8")).acceptedAt, first.acceptedAt);
});

test("宿主适配：真实临时实例经官方通道核验并归档真实会话", { timeout: 180_000 }, async () => {
	// 进程内测试服务没有官方 socket：无法核实的实例一律不调用。
	const offline = await createHost({ source: server.dataDir, port: server.port === 1 ? 2 : server.port - 1 });
	assert.equal(offline.running, false);
	assert.deepEqual(await offline.ask("inspect", randomUUID(), runRoot), { kind: "blocked", reason: "隔离实例未在运行" });

	// 全新临时 loopback 实例：装入归档配套与测试夹具，经官方通道实测归档入口。
	const dir = realpathSync(mkdtempSync(join(runRoot, "live-")));
	tempDirs.push(dir);
	const instance = join(dir, "pi");
	mkdirSync(join(instance, "plugins"), { recursive: true });
	cpSync(join(import.meta.dirname, "isolated-archive"), join(instance, "plugins", "isolated-archive"), {
		recursive: true,
	});
	const fixtureDir = join(instance, "plugins", "fixture-session");
	mkdirSync(fixtureDir);
	for (const [name, body] of Object.entries(FIXTURE)) writeFileSync(join(fixtureDir, name), body);
	const folder = join(dir, "tree");
	mkdirSync(folder);
	const port = await freePort();
	const cli = (args) =>
		new Promise((done) => {
			execFile(
				process.execPath,
				args,
				{ encoding: "utf8", windowsHide: true, maxBuffer: 256 * 1024, timeout: 120_000 },
				(error, stdout, stderr) => done({ error, stdout, stderr }),
			);
		});
	const socket = await import(pathToFileURL(join(piCli, "..", "src", "local-socket.js")).href);
	try {
		const started = await cli([piCli, "--dir", instance, "--port", String(port)]);
		assert.equal(started.error, null);
		let live;
		const deadline = Date.now() + 60_000;
		for (;;) {
			live = await createHost({ source: instance, port, piCli });
			if (live.running || Date.now() > deadline) break;
			await delay(300);
		}
		assert.equal(live.running, true);
		const ask = async (name, args) => {
			const reply = await socket.askServer(instance, { kind: "command", name, args }, 30_000);
			assert.equal(reply.kind, "answered");
			return reply.answer?.value;
		};
		// 未知会话与非法参数只回原因，不回路径。
		const unknown = await live.ask("inspect", randomUUID(), folder);
		assert.deepEqual(unknown, { kind: "blocked", reason: "会话不可用" });
		assert.deepEqual(await live.ask("archive", "not-a-uuid", folder), { kind: "blocked", reason: "参数不符" });
		const made = await ask("fixture-session", { op: "make", folder });
		assert.equal(made?.kind, "ok");
		const session = made.session;
		// 真实宿主、真实通道、真实会话：核验、归档、复核归档结果。
		const inspected = await live.ask("inspect", session, folder);
		assert.equal(inspected.kind, "ok");
		assert.equal(inspected.archived, false);
		assert.equal(inspected.viewing, 0);
		assert.equal(inspected.busy, false);
		// 目录不符仍拒绝。
		assert.deepEqual(await live.ask("inspect", session, join(dir, "other")), {
			kind: "blocked",
			reason: "会话位置与工作树不符",
		});
		const archived = await live.ask("archive", session, folder);
		assert.deepEqual(
			{ kind: archived.kind, archived: archived.archived, already: archived.already },
			{ kind: "ok", archived: true, already: false },
		);
		assert.equal(await archivedInStore(session, instance), true);
		const again = await live.ask("inspect", session, folder);
		assert.deepEqual(
			{ kind: again.kind, archived: again.archived, already: again.already },
			{ kind: "ok", archived: true, already: true },
		);
	} finally {
		await cli([piCli, "--dir", instance, "stop"]).catch(() => {});
	}
});

/** 组合交付的临时仓库：任务分支、集成 PR 的任务合并、集成 PR 的主线合并；回执是集成 PR 回执。 */
async function integrationFixture(name, issue = 33, pr = 9) {
	const root = realpathSync(mkdtempSync(join(runRoot, `git-${name}-`)));
	tempDirs.push(root);
	const repo = join(root, "repo");
	const folder = join(root, "tree");
	const branch = `fix/issue-${issue}`;
	const integrationBranch = `integration/${issue}`;
	mkdirSync(repo);
	await git(repo, "init", "-q");
	await git(repo, "checkout", "-q", "-b", "main");
	writeFileSync(join(repo, "base.txt"), "base\n");
	await git(repo, "add", "base.txt");
	await git(repo, "commit", "-q", "-m", "base");
	const base = await git(repo, "rev-parse", "HEAD");
	await git(repo, "worktree", "add", "-q", "-b", branch, folder, base);
	writeFileSync(join(folder, "x.txt"), "x\n");
	await git(folder, "add", "x.txt");
	await git(folder, "commit", "-q", "-m", "x");
	const x = await git(folder, "rev-parse", "HEAD");
	writeFileSync(join(folder, "task.txt"), "task\n");
	await git(folder, "add", "task.txt");
	await git(folder, "commit", "-q", "-m", "task");
	const head = await git(folder, "rev-parse", "HEAD");
	const tree = await git(folder, "rev-parse", "HEAD^{tree}");
	// 集成 PR 里的任务合并：第二父提交就是任务头。
	const taskMerge = await git(repo, "commit-tree", tree, "-p", base, "-p", head, "-m", "task merge");
	// 集成 PR 的主线合并：第二父提交是集成 PR 的头提交。
	const merge = await git(repo, "commit-tree", tree, "-p", base, "-p", taskMerge, "-m", "integration merge");
	await git(repo, "update-ref", "refs/remotes/origin/main", merge);
	const receipt = join(root, "integration-receipt.json");
	const doc = {
		number: pr,
		url: `https://github.com/example/RoamBlocks/pull/${pr}`,
		state: "MERGED",
		baseRefName: "main",
		headRefName: integrationBranch,
		headRefOid: taskMerge,
		mergeCommit: { oid: merge },
		closingIssuesReferences: [{ url: `https://github.com/example/RoamBlocks/issues/${issue}` }],
	};
	writeFileSync(receipt, JSON.stringify(doc));
	return { repo, folder, branch, head, merge, base, x, taskMerge, receipt, doc, issue, pr, integrationBranch };
}

/** 捕获完整选项的回收模块替身：只用于核对本脚本交给 #34 的参数。 */
function capture(seen) {
	return {
		inspectRetirement: async (options) => {
			seen.push(options);
			return { state: "ready" };
		},
		retireWorktree: async (options) => {
			seen.push(options);
			await options.beforeRemove();
			return { state: "retired", removed: true };
		},
	};
}

test("组合交付：集成 PR 回执绑定任务分支与头，回收时逐次复核并把回执对象交给回收模块", { timeout: 120_000 }, async () => {
	const tree = await integrationFixture("combined");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	const acceptIntegration = (extra) =>
		acceptRun(
			{ data: home, source: server.dataDir, id: "dev-33", integrationReceipt: tree.receipt, ...extra },
			{ probe: running },
		);
	// 任务分支与头必须显式给出；两处回执只能给一处。
	await assert.rejects(acceptIntegration({}), /任务分支/);
	await assert.rejects(acceptIntegration({ branch: tree.branch }), /任务头提交/);
	await assert.rejects(
		acceptRun(
			{ data: home, source: server.dataDir, id: "dev-33", receipt: tree.receipt, integrationReceipt: tree.receipt, branch: tree.branch, head: tree.head },
			{ probe: running },
		),
		/只需给出合并回执或集成 PR 回执之一/,
	);
	const record = await acceptIntegration({ branch: tree.branch, head: tree.head });
	assert.equal(record.delivery, "integration");
	assert.equal(record.branch, tree.branch);
	assert.equal(record.head, tree.head);
	assert.equal(record.merge, tree.merge);
	assert.equal(record.integration.headRefName, tree.integrationBranch);
	assert.equal(record.integration.headRefOid, tree.taskMerge);
	assert.equal(record.integration.receipt.number, tree.pr);
	// 旧回执不被覆盖：内容不同的重复登记拒绝。
	await assert.rejects(
		acceptRun(
			{ data: home, source: server.dataDir, id: "dev-33", receipt: tree.receipt },
			{ probe: running },
		),
		/内容不同|只能给出/,
	);
	const seen = [];
	const deps = { host, verifyInstance: running, ...capture(seen) };
	const plan = await planRetirement(input(home, tree, "dev-33"), deps);
	const result = await retireRun({ ...input(home, tree, "dev-33"), plan: plan.digest }, deps);
	assert.deepEqual(result.ids, ["dev-33"]);
	// 回收模块拿到的是回执对象（不是路径）；分支与头仍是任务分支和头，merge 是集成 PR 的主线合并。
	for (const options of seen) {
		assert.equal(typeof options.integrationReceipt, "object");
		assert.equal(options.integrationReceipt.headRefOid, tree.taskMerge);
		assert.equal(options.branch, tree.branch);
		assert.equal(options.head, tree.head);
		assert.equal(options.merge, tree.merge);
		assert.equal(options.keep, undefined);
	}
	// 直合不带这个参数：另一笔直合任务的选项里没有集成回执。
	const direct = await fixture("combined-direct");
	const directHome = newHome();
	const directSession = await newSession(["ok"], direct.folder);
	await reg(directHome, "dev-33", 33, directSession);
	await accept(directHome, "dev-33", direct.receipt);
	const directSeen = [];
	await planRetirement(input(directHome, direct, "dev-33"), {
		host,
		verifyInstance: running,
		...capture(directSeen),
	});
	assert.equal(directSeen.at(-1).integrationReceipt, undefined);
});

test("组合交付反例：任务头不是新增历史里任务合并的第二父、回执头提交不符、PR 未关联 Issue 都拒绝", { timeout: 120_000 }, async () => {
	const tree = await integrationFixture("combined-neg");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	const seen = [];
	const deps = { host, verifyInstance: running, ...capture(seen) };
	// 任务头只是共同祖先：不是任何任务合并的第二父提交。
	await acceptRun(
		{ data: home, source: server.dataDir, id: "dev-33", integrationReceipt: tree.receipt, branch: tree.branch, head: tree.x },
		{ probe: running },
	);
	await assert.rejects(
		planRetirement({ ...input(home, tree, "dev-33"), head: tree.x }, deps),
		/任务头不是该集成 PR 新增历史里任务合并的第二父提交/,
	);
	// 回执头提交不是主线合并的第二父提交。
	const home2 = newHome();
	await reg(home2, "dev-33", 33, session);
	const wrongHead = join(runRoot, "wrong-head-receipt.json");
	writeFileSync(wrongHead, JSON.stringify({ ...tree.doc, headRefOid: tree.x }));
	await acceptRun(
		{ data: home2, source: server.dataDir, id: "dev-33", integrationReceipt: wrongHead, branch: tree.branch, head: tree.head },
		{ probe: running },
	);
	await assert.rejects(planRetirement(input(home2, tree, "dev-33"), deps), /集成回执的头提交不是主线合并的第二父提交/);
	// 集成 PR 没有关联当前 Issue：登记验收时即拒绝。
	const home3 = newHome();
	await reg(home3, "dev-33", 33, session);
	const noIssue = join(runRoot, "no-issue-receipt.json");
	writeFileSync(noIssue, JSON.stringify({ ...tree.doc, closingIssuesReferences: [] }));
	await assert.rejects(
		acceptRun(
			{ data: home3, source: server.dataDir, id: "dev-33", integrationReceipt: noIssue, branch: tree.branch, head: tree.head },
			{ probe: running },
		),
		/没有关联这一行的 Issue/,
	);
	// 直合要求不降低：任务头不是合并提交的第二父提交时仍拒绝。
	const direct = await fixture("combined-neg-direct");
	const home4 = newHome();
	const directSession = await newSession(["ok"], direct.folder);
	await reg(home4, "dev-33", 33, directSession);
	const tampered = join(runRoot, "tampered-direct.json");
	writeFileSync(
		tampered,
		JSON.stringify({ ...JSON.parse(readFileSync(direct.receipt, "utf8")), mergeCommit: { oid: direct.base } }),
	);
	await accept(home4, "dev-33", tampered);
	await assert.rejects(
		planRetirement({ ...input(home4, direct, "dev-33"), merge: direct.base }, deps),
		/合并提交不是保留任务提交的普通合并/,
	);
});

test("显式资料保护清单：只带维护者传入的清单，内容变化即停，非法清单拒绝", { timeout: 120_000 }, async () => {
	const tree = await fixture("keep");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	await accept(home, "dev-33", tree.receipt);
	const list = join(runRoot, "keep.json");
	writeFileSync(list, JSON.stringify([{ path: ".local", kind: "local" }]));
	const seen = [];
	const deps = { host, verifyInstance: running, ...capture(seen) };
	// 不传清单：绝不默认保护任何资料。
	await planRetirement(input(home, tree, "dev-33"), deps);
	assert.equal(seen.at(-1).keep, undefined);
	// 传入清单：原样交给回收模块。
	const plan = await planRetirement({ ...input(home, tree, "dev-33"), keep: list }, deps);
	assert.deepEqual(seen.at(-1).keep, [{ path: ".local", kind: "local" }]);
	// 回收途中清单内容变化：删除前复核即停。
	const changed = { host, verifyInstance: running, ...{
		inspectRetirement: async (options) => ({ state: "ready" }),
		retireWorktree: async (options) => {
			writeFileSync(list, JSON.stringify([{ path: ".local", kind: "junction" }]));
			await options.beforeRemove();
			return { state: "retired", removed: true };
		},
	} };
	await assert.rejects(
		retireRun({ ...input(home, tree, "dev-33"), keep: list, plan: plan.digest }, changed),
		/保护清单已变化/,
	);
	// 非法清单一律拒绝。
	for (const bad of [
		'[{"path":"/abs","kind":"local"}]',
		'[{"path":"a/../b","kind":"local"}]',
		'[{"path":"a","kind":"other"}]',
		'[{"path":"a","kind":"local"},{"path":"a","kind":"local"}]',
		'{"path":"a","kind":"local"}',
	]) {
		writeFileSync(list, bad);
		await assert.rejects(planRetirement({ ...input(home, tree, "dev-33"), keep: list }, deps));
	}
});

test("命令行输出：折叠本地路径但保留可诊断原因", () => {
	assert.equal(foldPrivate("任务分支不在任务提交上"), "任务分支不在任务提交上");
	assert.equal(foldPrivate("工作树含未提交或未跟踪内容：dirty.txt"), "工作树含未提交或未跟踪内容：dirty.txt");
	const folded = foldPrivate("Pi 数据目录不可读或结构不符：E:\\tmp\\pi");
	assert.equal(folded.includes("tmp"), false);
	assert.match(folded, /<已折叠>/);
	assert.match(folded, /Pi 数据目录不可读或结构不符/);
});

test("命令行：--pi-cli 显式入口先校验，失败时不回显路径", { timeout: 60_000 }, async () => {
	const tree = await fixture("cli");
	const home = newHome();
	const session = await newSession(["ok"], tree.folder);
	await reg(home, "dev-33", 33, session);
	await accept(home, "dev-33", tree.receipt);
	const cli = (args) =>
		new Promise((done) => {
			execFile(
				process.execPath,
				[scriptPath, ...args],
				{ encoding: "utf8", windowsHide: true, maxBuffer: 256 * 1024, timeout: 60_000 },
				(error, stdout, stderr) => done({ error, stdout, stderr }),
			);
		});
	const base = [
		"plan",
		"--data",
		home,
		"--source",
		server.dataDir,
		"--id",
		"dev-33",
		"--repo",
		tree.repo,
		"--folder",
		tree.folder,
		"--branch",
		tree.branch,
		"--head",
		tree.head,
		"--merge",
		tree.merge,
		"--issue",
		String(tree.issue),
		"--pr",
		String(tree.pr),
	];
	const bad = await cli([...base, "--pi-cli", join(runRoot, "missing-cli.js")]);
	assert.ok(bad.error);
	assert.match(String(bad.stderr), /Pi CLI 入口不可用/);
	assert.equal(String(bad.stderr).includes(runRoot), false);
	const unknown = await cli([...base, "--bogus", "1"]);
	assert.ok(unknown.error);
	assert.match(String(unknown.stderr), /未知参数/);
	// 缺少确认编号不能执行：只认已知的安全原因，且不回显本机路径。
	const apply = await cli(["apply", ...base.slice(1)]);
	assert.ok(apply.error);
	assert.match(
		String(apply.stderr),
		/重新预检|未在运行|缺少工作树回收模块|历史工作树回收被阻塞|操作失败/,
	);
	assert.equal(String(apply.stderr).includes(runRoot), false);
});

test("官方 CLI 入口：正式安装包只认 rb-releases/<版本> 且同级有清单的那一级", { timeout: 60_000 }, async () => {
	const { resolvePiCli } = await import("./isolated-runs.mjs");
	const root = realpathSync(mkdtempSync(join(runRoot, "released-")));
	tempDirs.push(root);
	const releases = join(root, "rb-releases");
	const version = join(releases, "0.3.14");
	const modules = join(releases, "node_modules", "@earendil-works", "pi-roam", "dist");
	mkdirSync(version, { recursive: true });
	mkdirSync(modules, { recursive: true });
	const entry = join(modules, "pi-roam.js");
	writeFileSync(entry, "// 官方入口占位\n");
	// 没有清单：不是正式包，不向上一级找依赖。
	assert.equal(resolvePiCli(undefined, version), null);
	writeFileSync(join(version, "manifest.json"), JSON.stringify({ version: "0.3.14" }));
	assert.equal(resolvePiCli(undefined, version), entry);
	// 清单在位但目录名不是 rb-releases：同样不认。
	const elsewhere = join(root, "other", "0.3.14");
	mkdirSync(elsewhere, { recursive: true });
	writeFileSync(join(elsewhere, "manifest.json"), JSON.stringify({ version: "0.3.14" }));
	assert.equal(resolvePiCli(undefined, elsewhere), null);
	// 显式入口仍逐项校验。
	assert.equal(resolvePiCli(entry), entry);
});

test("联通回归：真实回收模块与真实临时 Pi，accept → plan → apply 全流程", { timeout: 300_000 }, async () => {
	// 本用例不注入任何替身：宿主走官方数据目录通道，回收走 scripts/worktree-retirement.mjs（#34）。
	assert.ok(
		existsSync(join(import.meta.dirname, "worktree-retirement.mjs")),
		"需要 scripts/worktree-retirement.mjs（#34）；集成后本用例才成立",
	);
	const tree = await fixture("integration");
	// 空白正式 Pi fixture：仓库 .local/pi-roam 只有两张空的会话表，回收模块据此核对占用。
	const official = join(tree.repo, ".local", "pi-roam");
	mkdirSync(join(official, "server"), { recursive: true });
	const { DatabaseSync } = await import("node:sqlite");
	const blank = new DatabaseSync(join(official, "server", "store.sqlite"));
	try {
		blank.exec('CREATE TABLE "pi.sessions.store:pi.sessions.agents" (agentThing TEXT, session TEXT, location TEXT)');
		blank.exec('CREATE TABLE "pi.sessions.store:pi.sessions.conversations" (agentThing TEXT, location TEXT)');
	} finally {
		blank.close();
	}
	// 隔离 Pi 源放在仓库 .local 下：回收模块只在这个来源里认本组会话。
	const source = join(tree.repo, ".local", "isolated-pi");
	mkdirSync(join(source, "plugins"), { recursive: true });
	cpSync(join(import.meta.dirname, "isolated-archive"), join(source, "plugins", "isolated-archive"), {
		recursive: true,
	});
	const fixtureDir = join(source, "plugins", "fixture-session");
	mkdirSync(fixtureDir);
	for (const [name, body] of Object.entries(FIXTURE)) writeFileSync(join(fixtureDir, name), body);
	const port = await freePort();
	const cli = (args) =>
		new Promise((done) => {
			execFile(
				process.execPath,
				args,
				{ encoding: "utf8", windowsHide: true, maxBuffer: 256 * 1024, timeout: 120_000 },
				(error, stdout, stderr) => done({ error, stdout, stderr }),
			);
		});
	const socket = await import(pathToFileURL(join(piCli, "..", "src", "local-socket.js")).href);
	const home = newHome();
	try {
		const started = await cli([piCli, "--dir", source, "--port", String(port)]);
		assert.equal(started.error, null);
		const deadline = Date.now() + 60_000;
		for (;;) {
			if ((await verifyInstance(source, port, { piCli })).status === "running") break;
			if (Date.now() > deadline) throw new Error("临时隔离实例未在运行");
			await delay(300);
		}
		const ask = async (args) => {
			const reply = await socket.askServer(source, { kind: "command", name: "fixture-session", args }, 30_000);
			assert.equal(reply.kind, "answered");
			return reply.answer?.value;
		};
		const first = (await ask({ op: "make", folder: tree.folder })).session;
		const second = (await ask({ op: "make", folder: tree.folder })).session;
		// 登记与验收都走真实探针：官方 status 认定在运行。
		for (const [id, session] of [
			["dev-33-a", first],
			["dev-33-b", second],
		]) {
			await registerRun(
				{
					data: home,
					source,
					port,
					...scope(),
					id,
					issue: tree.issue,
					label: `开发 #${tree.issue}`,
					session,
					workspace: session,
				},
				{ piCli },
			);
			await acceptRun({ data: home, source, id, receipt: tree.receipt }, { piCli });
		}
		const input = {
			data: home,
			source,
			id: "dev-33-a",
			repo: tree.repo,
			folder: tree.folder,
			branch: tree.branch,
			head: tree.head,
			merge: tree.merge,
			issue: tree.issue,
			pr: tree.pr,
			piCli,
		};
		// 预检：真实宿主核验 + 真实回收模块的只读预检（含真实 beforeRemove 复核）。
		const plan = await planRetirement(input);
		assert.deepEqual(plan.rows.map((row) => row.id).sort(), ["dev-33-a", "dev-33-b"]);
		assert.deepEqual(plan.group, [first, second].sort());

		// 第一次执行前先放一个未跟踪文件：预检就会拒绝，此时两行都还没归档，登记与工作树原样保留。
		const dirty = join(tree.folder, "dirty.txt");
		writeFileSync(dirty, "dirty\n");
		await assert.rejects(planRetirement(input), /工作树含未提交或未跟踪内容/);
		await assert.rejects(retireRun({ ...input, plan: plan.digest }), /工作树含未提交或未跟踪内容/);
		assert.equal(await archivedInStore(first, source), false);
		assert.equal(await archivedInStore(second, source), false);
		assert.equal(existsSync(tree.folder), true);
		assert.deepEqual(registry(home).runs.map((row) => row.id).sort(), ["dev-33-a", "dev-33-b"]);

		// 清掉未跟踪文件后重试：真实移除工作树、分支保留、登记撤销、验收记录与回执保留。
		rmSync(dirty);
		const again = await planRetirement(input);
		assert.equal(await archivedInStore(first, source), false);
		const result = await retireRun({ ...input, plan: again.digest });
		assert.deepEqual(result.ids.sort(), ["dev-33-a", "dev-33-b"]);
		assert.equal(await archivedInStore(first, source), true);
		assert.equal(await archivedInStore(second, source), true);
		assert.equal(existsSync(tree.folder), false);
		assert.equal(existsSync(join(tree.repo, ".git", "worktrees", "tree")), false);
		assert.equal(await git(tree.repo, "rev-parse", `refs/heads/${tree.branch}`), tree.head);
		assert.deepEqual(registry(home).runs, []);
		assert.equal(existsSync(acceptance(home, "dev-33-a")), true);
		assert.equal(existsSync(acceptance(home, "dev-33-b")), true);
		assert.equal(existsSync(tree.receipt), true);
		// 回收模块自己的记录：已移除，且没有强制的痕迹（隔离目录里没有遗留资料）。
		const record = join(
			tree.repo,
			".local",
			"worktree-retirement",
			`${tree.branch.replace(/[^A-Za-z0-9._-]/g, "-")}-${tree.head.slice(0, 12)}`,
			"record.json",
		);
		assert.equal(JSON.parse(readFileSync(record, "utf8")).status, "removed");
	} finally {
		await cli([piCli, "--dir", source, "stop"]).catch(() => {});
	}
});

function barrier() {
	const dir = mkdtempSync(join(runRoot, "barrier-"));
	const marker = join(dir, "release");
	const command = `while [ ! -f "${marker.replaceAll("\\", "/")}" ]; do sleep 0.1; done; echo released`;
	return { steps: [callAnswer("bash", { command }), "done"], release: () => writeFileSync(marker, "1") };
}

async function waitIdle(session, folder) {
	const deadline = Date.now() + 30_000;
	for (;;) {
		const answer = await host.ask("inspect", session, folder);
		if (answer.kind === "ok") return;
		if (Date.now() > deadline) throw new Error(`会话未回到空闲：${answer.reason}`);
		await delay(50);
	}
}

async function freePort() {
	return new Promise((done, fail) => {
		const probe = createServer();
		probe.once("error", fail);
		probe.listen(0, "127.0.0.1", () => {
			const { port } = probe.address();
			probe.close(() => done(port));
		});
	});
}

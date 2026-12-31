// 源码依据（固定基点 12f0e1a，Issue #30 回归）：
// 本地位置与理由：新增独立集成回归 github-loop/scheduler.test.mjs，覆盖旧阻塞手工任务
//   不阻碍无关 Issue、主聊忙时后台真实建树/进入会话/回报、重启不重复、确认合并后归档
//   回收和旧任务原样保留；不改生产代码与其他测试。
// 可核验的出处：lmy414/RoamBlocks@12f0e1a 的 coordinator/ledger.ts（automationWait、
//   inactiveLegacy、Ledger.accept、QueueBusy、queueReasons）、github-loop/flow.mjs
//   （step 的 queued/working、decisions）、github-loop/operations.mjs（start/current/
//   verifyMerge/finish）、coordinator/service.ts（wake/collect）、coordinator/delivery.ts
//   （Deliveries.submit/reconcile）、coordinator/sessions.ts（Sessions.run/collect）、
//   plugins/roamblocks-bunny/worktree.ts（TaskTrees.prepare/release）。
// 复用与调整：沿用 operations.test.mjs 的隔离传输钩子、临时 sqlite 和 Git 仓库夹具；
//   只模拟外部传输与执行会话端口，审查/验证与 PR 在 operations 边界模拟，ship 在临时
//   仓库真实生成合并提交以驱动真实 verifyMerge、finish 和归档回收。
// 验证：node --test github-loop/scheduler.test.mjs
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { createRequire, registerHooks } from "node:module";
import { join, relative } from "node:path";
import test from "node:test";
import { pathToFileURL } from "node:url";
import { withMioBadge } from "../coordinator/attribution.ts";
import * as ledgerModule from "../coordinator/ledger.ts";
import { Service } from "../coordinator/service.ts";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { progress, step } from "./flow.mjs";
import { Journal, repoName } from "./journal.mjs";

const { Ledger, taskTreeId } = ledgerModule;
// Pre-fix commit 12f0e1a has no queueReasons export; keep the same strings so the
// identical test reaches the behavioural assertions on both revisions.
const queueReasons = ledgerModule.queueReasons ?? {
	issue: "同一 Issue 已有任务，等待原任务释放",
	path: "同一文件已有任务，等待原任务释放",
	capacity: "两项并行任务尚未释放",
	manual: "手工任务仍占用资源或缺少安全放行依据",
};

export { active, execute, json } from "./local.mjs";

// Only replace the remote transport in operations. Keep the real active
// binding, Ledger, Journal, registered Git worktree and PR checks.
export function network(paths) {
	if (!paths.transport) throw Error("测试缺少隔离传输，禁止访问真实服务");
	return { ...paths.transport, sync: () => paths.transport.sync() };
}
function loadOperations() {
	const require = createRequire(import.meta.url);
	// 所有 github-loop 模块的 ./local.mjs 导入都必须替换，含 publish.mjs 的合并核验。
	const loop = new URL("./", import.meta.url).href;
	const self = import.meta.url;
	const seen = new Set();
	const hook = registerHooks({
		resolve(name, context, next) {
			if (
				name === "./local.mjs" &&
				context.parentURL &&
				context.parentURL !== self &&
				context.parentURL.startsWith(loop)
			) {
				seen.add(context.parentURL);
				return { shortCircuit: true, url: self };
			}
			return next(name, context);
		},
	});
	try {
		const { operations } = require("./operations.mjs");
		const required = [
			new URL("./operations.mjs", import.meta.url).href,
			new URL("./publish.mjs", import.meta.url).href,
		];
		assert(
			required.every((url) => seen.has(url)),
			"Expected the isolated GitHub transport for operations and publish",
		);
		return operations;
	} finally {
		hook.deregister();
	}
}

let operations;
const legacyEditPaths = [
	"docs/legacy.md",
	...Array.from(
		{ length: 6 },
		(_, index) => `docs/fixture-legacy-0${index + 1}.md`,
	),
];
const legacyCreatePaths = ["docs/legacy-note.md", "docs/fixture-legacy-07.md"];
const legacyPaths = [...legacyEditPaths, ...legacyCreatePaths];
const fixtureLegacyFiles = new Map(
	legacyPaths.map((path, index) => [path, `旧版夹具 ${index + 1}\n`]),
);
const legacyWriteSteps = [
	`读取 ${legacyEditPaths[0]} · 第 1 行起`,
	...Array.from(
		{ length: 48 },
		(_, index) => `修改 ${legacyEditPaths[index % legacyEditPaths.length]}`,
	),
	...legacyCreatePaths.map((path) => `新建 ${path}`),
];
async function installation(t) {
	operations ??= loadOperations();
	// 临时目录放入 git 已忽略的 .local/tmp，避免在公开工作树散落未跟踪文件。
	const tempRoot = join(import.meta.dirname, "..", ".local", "tmp");
	mkdirSync(tempRoot, { recursive: true });
	const home = realpathSync(mkdtempSync(join(tempRoot, "rb-scheduler-")));
	const project = join(home, "repo");
	const ledger = new Ledger(join(home, "tasks.sqlite"), "test", project, true);
	mkdirSync(project);
	await git(project, "init", "-q", "-b", "main");
	mkdirSync(join(project, "scripts"));
	mkdirSync(join(project, "docs"));
	copyFileSync(
		new URL("../scripts/guard.mjs", import.meta.url),
		join(project, "scripts/guard.mjs"),
	);
	writeFileSync(join(project, "docs/event.md"), "first\n");
	for (const [path, text] of fixtureLegacyFiles) {
		writeFileSync(join(project, path), text);
	}
	await git(
		project,
		"add",
		"scripts/guard.mjs",
		"docs/event.md",
		...fixtureLegacyFiles.keys(),
	);
	await git(
		project,
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.invalid",
		"commit",
		"-qm",
		"base",
	);
	const base = (await git(project, "rev-parse", "HEAD")).trim();
	await git(project, "update-ref", "refs/remotes/origin/main", base);
	// 防逃逸：所有指向本仓库 GitHub 地址的 fetch 都改写为本机临时 bare remote。
	const mirror = join(home, "remote.git");
	await git(home, "init", "--bare", "-q", mirror);
	await git(
		project,
		"config",
		`url.${pathToFileURL(mirror).href}.insteadOf`,
		`https://github.com/${repoName}.git`,
	);
	assert.equal(
		(
			await git(
				project,
				"ls-remote",
				"--get-url",
				`https://github.com/${repoName}.git`,
			)
		).trim(),
		pathToFileURL(mirror).href,
	);
	await git(project, "push", "-q", mirror, "main:refs/heads/main");
	const target = {
		id: randomUUID(),
		name: "repo",
		bot: { id: randomUUID(), name: "test" },
	};
	const dir = join(home, "github-loop");
	mkdirSync(dir);
	const config = join(dir, "config.json");
	const owner = "test";
	writeFileSync(
		config,
		JSON.stringify({
			owner,
			enabled: true,
			repository: repoName,
			projectId: target.id,
			botId: target.bot.id,
		}),
	);
	writeFileSync(
		join(home, "state.json"),
		JSON.stringify({
			current: relative(home, join(import.meta.dirname, "..")),
		}),
	);
	writeFileSync(join(home, "owner.json"), JSON.stringify({ owner }));
	writeFileSync(
		join(home, "contacts.json"),
		JSON.stringify({
			owner,
			bots: [
				{
					...target.bot,
					face: "test",
					projects: [{ id: target.id, folder: project }],
				},
			],
		}),
	);
	// Bind the channel only after config exists so reopening the same Journal verifies it.
	const journal = new Journal(join(dir, "events.sqlite"));
	t.after(() => {
		ledger.db.close();
		journal.close();
		rmSync(home, { recursive: true, force: true });
	});
	return { home, project, ledger, journal, base, target, config, owner, releases: home, mirror };
}

// Reproduce an unbound manual receipt via the compatibility path, without editing the old task.
function legacyTask(home, owner, steps = []) {
	const old = new Ledger(join(home, "tasks.sqlite"), owner);
	const manual = {
		kind: "assign",
		request: randomUUID(),
		text: "核对 #250 的说明",
		write: true,
	};
	try {
		old.accept(owner, old.root, manual);
		const task = old.claim();
		for (const text of steps) old.record(task, text);
		assert(old.settle(task, { text: "缺少材料", failed: true, submission: "one" }));
		old.flush();
		return manual;
	} finally {
		old.db.close();
	}
}

function seedIssue(journal, number, updated_at, paths = ["docs/event.md"]) {
	const data = { number, state: "open", updated_at };
	const batch = journal.store([
		{ kind: "issue", number, id: `issue:${number}`, data },
	]);
	journal.sent(batch);
	journal.decide(batch, journal.inbox(batch)[0].key, {
		action: "assign",
		note: "更新活动说明",
		paths,
	});
	return data;
}

test("无关历史阻塞不挡新单：主聊忙时建树入会话回报，重启不重复，合并后归档回收且旧单原样", async (t) => {
	const lab = await installation(t);
	const { home, project, ledger, journal, base, owner, mirror } = lab;
	// 旧版 projectAction 真实写入记录：48 次修改、2 次新建、9 个互不相交的合成路径，
	// 与本次目标 docs/event.md 不重叠。
	legacyTask(home, owner, legacyWriteSteps);
	const legacy = structuredClone(ledger.read().tasks[0]);
	assert.equal(legacy.state, "blocked");
	assert.equal(legacy.failed, true);
	assert.equal(legacy.delivery, undefined);
	const modifiedSteps = legacy.steps.filter((s) => s.text.startsWith("修改 "));
	const createdSteps = legacy.steps.filter((s) => s.text.startsWith("新建 "));
	assert.equal(modifiedSteps.length, 48);
	assert.equal(createdSteps.length, 2);
	const touchedPaths = new Set(
		[...modifiedSteps, ...createdSteps].map((s) => s.text.replace(/^(?:修改|新建) /, "")),
	);
	assert.equal(touchedPaths.size, 9);
	assert.equal(touchedPaths.has("docs/event.md"), false);
	assert(legacy.steps.some((s) => s.text === "修改 docs/legacy.md"));
	// 主聊已有未完成对话轮次；root 由主聊会话占用，后台任务必须并行推进。
	const chat = { kind: "chat", request: randomUUID(), text: "先讨论另一件事" };
	ledger.accept(owner, ledger.root, chat);
	const messagesBeforeTask = ledger.read().messages.length;
	const data = seedIssue(journal, 25, "2026-12-01T10:00:00Z");
	let main = base;
	let branchName;
	let taskHead;
	let mergeCommit;
	const transport = {
		git: (args) => git(project, ...args),
		api: async (path) => {
			if (path === "issues/25") return structuredClone(data);
			const match =
				/^actions\/runs\?event=push&head_sha=([a-f0-9]{40})&per_page=100$/.exec(
					path,
				);
			assert(match, "unexpected api " + path);
			return {
				total_count: 1,
				workflow_runs: [
					{
						head_sha: match[1],
						head_branch: "main",
						path: ".github/workflows/ci.yml",
						status: "completed",
						conclusion: "success",
					},
				],
			};
		},
		sync: async () => main,
		gh: async (args) => {
			assert.deepEqual(args.slice(0, 2), ["pr", "view"]);
			return JSON.stringify({
				number: 8,
				url: `https://github.com/${repoName}/pull/8`,
				state: "MERGED",
				headRefName: branchName,
				headRefOid: taskHead,
				baseRefName: "main",
				mergeCommit: { oid: mergeCommit },
				closingIssuesReferences: [
					{ url: `https://github.com/${repoName}/issues/25` },
				],
			});
		},
	};
	const session = randomUUID();
	const calls = [];
	let service = new Service(home, project, owner, {}, async (req) => {
		calls.push(req.op);
		if (req.op === "create") {
			assert(req.automated);
			assert.notEqual(req.folder, project);
			return { session };
		}
		if (req.op === "run") {
			assert.equal(req.session, session);
			assert.notEqual(req.folder, project);
			service.sessions.action(session, req.round, {
				op: "change",
				path: "docs/event.md",
				before: "first",
				after: "second",
			});
			return {
				report: { failed: false, text: "更新成功", submission: randomUUID() },
			};
		}
		assert.fail("unexpected port op " + req.op);
	});
	service.active.add("root");
	let service2;
	const extras = [];
	let portRequests = [];
	try {
		let wake = 0;
		const ops = operations({ ...lab, transport }, ledger, () => {
			wake++;
			service.wake();
		});
		await progress(journal, ops);
		assert.equal(journal.job(25).phase, "working");
		assert.equal(wake, 1);
		// 后台执行期间主聊继续对话，账本仍有待处理的对话轮次。
		ledger.accept(owner, ledger.root, {
			kind: "chat",
			request: randomUUID(),
			text: "继续讨论下一步",
		});
		while (service.running.size) await Promise.all([...service.running]);
		assert.deepEqual(calls, ["create", "run"]);
		const book = ledger.read();
		assert.equal(book.tasks.length, 2);
		assert.deepEqual(book.tasks[0], legacy);
		const task = book.tasks[1];
		assert.equal(task.state, "review");
		assert.equal(task.report, "更新成功");
		assert.equal(task.failed, false);
		assert.deepEqual(task.delivery.issues, [25]);
		assert.deepEqual(task.delivery.automation.paths, ["docs/event.md"]);
		assert.equal(task.delivery.automation.base, base);
		assert.equal(task.delivery.room.session, session);
		assert.equal(task.delivery.room.phase, "resting");
		assert.equal(task.delivery.released, undefined);
		assert.match(task.delivery.head, /^[a-f0-9]{40}$/);
		assert.equal(
			readFileSync(join(project, "docs/event.md"), "utf8"),
			"first\n",
		);
		const tree = new TaskTrees(ledger.db).get(taskTreeId(task.id));
		assert.equal(tree.status, "ready");
		assert.notEqual(tree.folder, project);
		assert.equal(
			readFileSync(join(tree.folder, "docs/event.md"), "utf8"),
			withMioBadge("second\n"),
		);
		assert.equal(ledger.view().busy, true);
		assert.equal(book.turns.length, 2);
		assert.equal(book.messages.length, messagesBeforeTask + 1);
		assert.equal(book.messages.at(-1).text, "继续讨论下一步");
		assert.equal(book.messages.some((m) => m.task === task.id), false);
		assert.equal(
			book.messages.some((m) => m.text.includes("更新成功")),
			false,
		);
		// 模拟重启：旧服务关闭，换新账本连接、Journal 和 Service；任务仍只登记一次。
		await service.close();
		service = null;
		const restartedJournal = new Journal(join(home, "github-loop", "events.sqlite"));
		const monitor = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
		extras.push(restartedJournal, monitor);
		portRequests = [];
		service2 = new Service(home, project, owner, {}, async (req) => {
			portRequests.push(req);
			if (req.op === "archive" || req.op === "check")
				return { archived: true };
			assert.fail("restart must not launch execution: " + req.op);
		});
		service2.active.add("root");
		const recovered = operations(
			{ ...lab, transport },
			monitor,
			() => service2.wake(),
		);
		await progress(restartedJournal, recovered);
		assert.equal(restartedJournal.job(25).phase, "audit");
		const auditJob = restartedJournal.job(25);
		assert.equal(auditJob.task, task.id);
		assert.equal(auditJob.branch, tree.branch);
		assert.equal(auditJob.head, task.delivery.head);
		assert.equal(auditJob.session, session);
		assert.equal(monitor.read().tasks.length, 2);
		assert.deepEqual(monitor.read().tasks[0], legacy);
		assert.equal(new TaskTrees(monitor.db).list().length, 1);
		assert.deepEqual(calls, ["create", "run"]);
		assert.deepEqual(portRequests, []);
		// 审查、验证与 PR 在外部边界用测试替身；ship 在临时 Git 仓库真实生成合并提交。
		const workflow = {
			...recovered,
			audit: async (job) => ({
				head: job.head,
				reviewer: "independent-reviewer",
				decision: "pass",
				note: "独立审查通过",
			}),
			test: async (job) => ({
				head: job.head,
				checks: ["node --test", "guard"],
			}),
			ship: async (job) => {
				assert.equal(job.approved, job.head);
				assert.equal(job.review.head, job.head);
				assert.equal(job.tests.head, job.head);
				assert(!job.merge);
				const treeId = (
					await git(project, "rev-parse", `${job.head}^{tree}`)
				).trim();
				const merge = (
					await git(
						project,
						"-c",
						"user.name=Test",
						"-c",
						"user.email=test@example.invalid",
						"commit-tree",
						treeId,
						"-p",
						job.base,
						"-p",
						job.head,
						"-m",
						"Merge pull request #8",
					)
				).trim();
				await git(project, "update-ref", "refs/heads/main", merge, job.base);
				await git(
					project,
					"update-ref",
					"refs/remotes/origin/main",
					merge,
					job.base,
				);
				await git(project, "push", "-q", "--force", mirror, "main:refs/heads/main");
				main = merge;
				branchName = job.branch;
				taskHead = job.head;
				mergeCommit = merge;
				return { state: "merged", pr: 8, merge };
			},
		};
		await progress(restartedJournal, workflow); // audit -> test
		assert.equal(restartedJournal.job(25).phase, "test");
		await progress(restartedJournal, workflow); // test -> candidate
		assert.equal(restartedJournal.job(25).phase, "candidate");
		const pending = restartedJournal.pending();
		assert.equal(pending.length, 1);
		const [{ key, event }] = restartedJournal.inbox(pending[0]);
		assert.equal(event.kind, "candidate");
		restartedJournal.sent(pending[0]);
		restartedJournal.decide(pending[0], key, {
			action: "approve",
			note: "核对通过",
			head: event.sha,
			round: event.data.round,
		});
		await progress(restartedJournal, workflow); // shipping -> merged
		assert.equal(restartedJournal.job(25).phase, "merged");
		await step(restartedJournal, restartedJournal.job(25), workflow); // merged -> finish，真实 verifyMerge
		assert.equal(restartedJournal.job(25).phase, "finish");
		await progress(restartedJournal, workflow); // finish -> done，真实 saveReceipt 与结单
		assert.equal(restartedJournal.job(25).phase, "done");
		const finished = monitor.read().tasks[1];
		assert.equal(finished.state, "closed");
		assert.equal(finished.delivery.head, taskHead);
		// 结单时只落盘 PR 回执；合并证明在回收核验时写入账本。
		assert.equal(finished.delivery.merged, undefined);
		assert.equal(finished.delivery.released, undefined);
		assert.equal(restartedJournal.job(25).merge, mergeCommit);
		assert.equal(
			(await git(mirror, "rev-parse", "refs/heads/main")).trim(),
			mergeCommit,
		);
		assert(existsSync(join(home, "merged-pr", finished.id + ".json")));
		assert.deepEqual(monitor.read().tasks[0], legacy);
		// 确认合并交付后回收：会话归档、工作树移除、保留分支；历史任务原样保留。
		service2.collect();
		while (service2.running.size) await Promise.all([...service2.running]);
		const finalBook = ledger.read();
		assert.deepEqual(finalBook.tasks[0], legacy);
		const released = finalBook.tasks[1];
		assert.equal(released.state, "closed");
		assert.equal(released.delivery.released, true);
		assert.equal(released.delivery.room.phase, "archived");
		assert.equal(released.delivery.room.session, session);
		assert.equal(released.delivery.merged, mergeCommit);
		assert.equal(released.delivery.pr, 8);
		assert.equal(released.delivery.head, taskHead);
		assert.equal(
			released.steps.some((s) => s.text === "任务会话已归档"),
			true,
		);
		assert.equal(
			released.steps.some((s) => s.text.startsWith("工作树已回收")),
			true,
		);
		const finalTree = new TaskTrees(ledger.db).get(taskTreeId(released.id));
		assert.equal(finalTree.status, "released");
		assert.equal(existsSync(finalTree.folder), false);
		assert.equal(
			(
				await git(
					project,
					"rev-parse",
					"--verify",
					"refs/heads/" + finalTree.branch,
				)
			).trim(),
			taskHead,
		);
		assert.equal(
			(await git(project, "rev-parse", "refs/remotes/origin/main")).trim(),
			mergeCommit,
		);
		const archive = portRequests.filter((r) => r.op === "archive");
		assert.equal(archive.length, 1);
		assert.equal(archive[0].task, released.id);
		assert.equal(archive[0].session, session);
		assert.equal(archive[0].folder, finalTree.folder);
		assert.equal(archive[0].automated, true);
		assert(portRequests.every((r) => r.op === "archive" || r.op === "check"));
		assert.deepEqual(calls, ["create", "run"]);
		assert.equal(finalBook.tasks.length, 2);
		assert.equal(finalBook.turns.length, 2);
		assert.equal(finalBook.messages.length, messagesBeforeTask + 1);
		assert.equal(
			finalBook.messages.filter((m) => m.task === released.id).length,
			0,
		);
		assert.equal(new TaskTrees(ledger.db).list().length, 1);
		// 旧记录、旧文件与主线工作目录保持原样。
		assert.equal(
			readFileSync(join(project, "docs/legacy.md"), "utf8"),
			fixtureLegacyFiles.get("docs/legacy.md"),
		);
		assert.equal(
			readFileSync(join(project, "docs/legacy-note.md"), "utf8"),
			fixtureLegacyFiles.get("docs/legacy-note.md"),
		);
		for (const [path, text] of fixtureLegacyFiles) {
			assert.equal(readFileSync(join(project, path), "utf8"), text);
		}
	} finally {
		if (service) await service.close().catch(() => {});
		if (service2) await service2.close().catch(() => {});
		for (const handle of extras.reverse()) {
			if (handle instanceof Journal) handle.close();
			else if (handle?.db?.close) handle.db.close();
		}
	}
});

test("旧写入与目标重叠、未知路径、活跃写入或缺结算证据仍阻塞，撤权和锁内重检保留", async (t) => {
	const lab = await installation(t);
	const { home, project, ledger, journal, owner, base, config } = lab;
	// 已安全分离但曾有旧版实际写入记录：仅影响 docs/legacy*，与本次目标不重叠。
	legacyTask(home, owner, [
		"读取 docs/legacy.md · 第 1 行起",
		"新建 docs/legacy-note.md",
		"修改 docs/legacy.md",
	]);
	const baseline = structuredClone(ledger.read());
	const legacy = baseline.tasks[0];
	const data = seedIssue(journal, 25, "2026-12-01T10:00:00Z");
	let sync = async () => base;
	const transport = {
		git: (args) => git(project, ...args),
		api: async (path) => {
			assert.equal(path, "issues/25");
			return data;
		},
		sync: () => sync(),
	};
	const wake = t.mock.fn();
	const ops = operations({ ...lab, transport }, ledger, wake);
	const writeBook = (book) =>
		ledger.db
			.prepare("UPDATE book SET data=? WHERE id=1")
			.run(JSON.stringify(book));
	const waiting = async (patch, reason) => {
		const book = structuredClone(baseline);
		if (typeof patch === "function") patch(book);
		else Object.assign(book.tasks[0], patch);
		writeBook(book);
		await progress(journal, ops);
		const job = journal.job(25);
		assert.equal(job.phase, "queued");
		assert.equal(job.reason, reason);
		assert.equal(job.errors, 0);
		assert.equal(journal.status().jobs[0].reason, reason);
		assert.deepEqual(ledger.read(), book);
		assert.equal(new TaskTrees(ledger.db).list().length, 0);
		assert.equal(wake.mock.callCount(), 0);
		return job;
	};
	const withStep = (text) => ({
		steps: [
			...legacy.steps.slice(0, -1),
			{ at: Date.now(), round: 1, text },
			legacy.steps.at(-1),
		],
	});
	// 活跃写入（仍在执行）不能放行。
	await waiting({ state: "running" }, queueReasons.manual);
	// 不认识的旧动作文本仍按不明写入阻塞。
	await waiting(withStep("编辑 docs/other.md"), queueReasons.manual);
	// 越界/无法证明的旧路径继续阻塞。
	await waiting(withStep("修改 ../outside.md"), queueReasons.manual);
	// 同路径反例：旧写入与新任务目标相同，或仅 Windows 大小写/分隔符不同，都必须等待。
	await waiting(withStep("修改 docs/event.md"), queueReasons.path);
	await waiting(withStep("修改 docs/Event.md"), queueReasons.path);
	await waiting(withStep("修改 DOCS\\Event.md"), queueReasons.path);
	// 缺少独占结算证据（seen 没有报告 key）也不能放行。
	await waiting(
		(book) => {
			book.seen = [];
		},
		queueReasons.manual,
	);
	writeBook(baseline);
	let syncCalls = 0;
	// 同步期间撤权：不得落单，也不得唤醒执行者。
	sync = async () => {
		syncCalls++;
		writeFileSync(config, JSON.stringify({ enabled: false }));
		return base;
	};
	await assert.rejects(ops.start(journal.job(25)));
	assert.deepEqual(ledger.read(), baseline);
	assert.equal(wake.mock.callCount(), 0);
	writeFileSync(
		config,
		JSON.stringify({
			owner,
			enabled: true,
			repository: repoName,
			projectId: lab.target.id,
			botId: lab.target.bot.id,
		}),
	);
	// 锁内重检：同步期间另一连接登记了该旧任务的会话，正式准入必须重新拒绝。
	const other = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
	sync = async () => {
		syncCalls++;
		other.db
			.prepare("INSERT INTO task_sessions VALUES(?,?)")
			.run(legacy.id, legacy.worker);
		return base;
	};
	try {
		await progress(journal, ops);
		const job = journal.job(25);
		assert.equal(job.phase, "queued");
		assert.equal(job.reason, queueReasons.manual);
		assert.equal(journal.status().jobs[0].reason, queueReasons.manual);
		assert.deepEqual(ledger.read(), baseline);
		assert.equal(wake.mock.callCount(), 0);
		assert.equal(new TaskTrees(ledger.db).list().length, 0);
	} finally {
		other.db.exec("DELETE FROM task_sessions");
		other.db.close();
	}
	assert.equal(syncCalls, 2);
	assert.deepEqual(ledger.read(), baseline);
});

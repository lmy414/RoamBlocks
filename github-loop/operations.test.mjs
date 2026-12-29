import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { copyFileSync, readFileSync, mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { createRequire, registerHooks } from "node:module";
import { join, relative } from "node:path";
import test from "node:test";
import { Ledger, QueueBusy, queueReasons, taskTreeId } from "../coordinator/ledger.ts";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { Service } from "../coordinator/service.ts";
import { decisions, progress, step } from "./flow.mjs";
import { Journal, repoName } from "./journal.mjs";

export { active, execute, json } from "./local.mjs";

// Only replace the remote transport in operations. Keep the real active
// binding, Ledger, Journal, registered Git worktree and PR checks.
export function network(paths) {
	return paths.transport ? { ...paths.transport, sync: () => paths.transport.sync() } : { gh: paths.gh };
}
function loadOperations() {
	const require = createRequire(import.meta.url);
	const url = new URL("./operations.mjs", import.meta.url).href;
	let intercepted = false;
	const hook = registerHooks({
		resolve(name, context, next) {
			if (context.parentURL === url && name === "./local.mjs") {
				intercepted = true;
				return { shortCircuit: true, url: import.meta.url };
			}
			return next(name, context);
		},
	});
	try {
		const { operations } = require("./operations.mjs");
		assert(intercepted, "Expected the isolated GitHub transport");
		return operations;
	} finally {
		hook.deregister();
	}
}
async function commit(folder, text) {
	writeFileSync(join(folder, "event.md"), text);
	await git(folder, "add", "event.md");
	await git(folder, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", text);
	return (await git(folder, "rev-parse", "HEAD")).trim();
}

let operations;
async function installation(t) {
	operations ??= loadOperations();
	// Keep the temporary release binding on the same drive as the loaded module, under the ignored tree.
	const tempRoot = join(import.meta.dirname, "..", ".local");
	mkdirSync(tempRoot, { recursive: true });
	const home = realpathSync(mkdtempSync(join(tempRoot, "rb-recovery-")));
	const project = join(home, "repo");
	const ledger = new Ledger(join(home, "tasks.sqlite"), "test", project, true);
	let journal;
	t.after(() => {
		ledger.db.close();
		journal?.close();
		rmSync(home, { recursive: true, force: true });
	});
	mkdirSync(project);
	await git(project, "init", "-q", "-b", "main");
	mkdirSync(join(project, "scripts"));
	mkdirSync(join(project, "docs"));
	copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(project, "scripts/guard.mjs"));
	writeFileSync(join(project, "docs/event.md"), "first\n");
	await git(project, "add", "scripts/guard.mjs", "docs/event.md");
	const base = await commit(project, "base");
	await git(project, "update-ref", "refs/remotes/origin/main", base);
	const target = { id: randomUUID(), name: "repo", bot: { id: randomUUID(), name: "test" } };
	const config = join(home, "config.json");
	const owner = "test";
	writeFileSync(
		config,
		JSON.stringify({ owner, enabled: true, repository: repoName, projectId: target.id, botId: target.bot.id }),
	);
	writeFileSync(join(home, "state.json"), JSON.stringify({ current: relative(home, join(import.meta.dirname, "..")) }));
	writeFileSync(join(home, "owner.json"), JSON.stringify({ owner }));
	writeFileSync(
		join(home, "contacts.json"),
		JSON.stringify({ owner, bots: [{ ...target.bot, face: "test", projects: [{ id: target.id, folder: project }] }] }),
	);
	// The channel journal binds to the installation config on first open; restart must verify it.
	journal = new Journal(join(home, "events.sqlite"));
	return { home, project, ledger, journal, base, target, config, owner, releases: home };
}

test("a legacy PR rechecks unaccepted CI failures and resumes executed revisions without another accept or wake", async (t) => {
	const { home, project, ledger, journal, base, target, config, owner } = await installation(t);
	const request = randomUUID();
	const automation = { request, base, paths: ["event.md"] };
	ledger.accept(
		owner,
		ledger.root,
		{ kind: "assign", request, target, write: true, text: "修订说明", issues: "7" },
		automation,
	);
	const first = ledger.claim();
	const tree = await new TaskTrees(ledger.db).prepare(taskTreeId(first.id), project);
	const { branch, folder } = tree;
	const session = randomUUID();
	async function deliver(task, text) {
		const head = await commit(folder, text);
		ledger.updateDelivery(task, { branch, base, head, room: { phase: "active", session } }, text);
		assert(ledger.settle(task, { text, submission: randomUUID(), failed: false }));
		ledger.flush();
		return head;
	}
	const head = await deliver(first, "first");
	const job = {
		...automation,
		task: first.id,
		worker: first.worker,
		issue: 7,
		pr: 8,
		branch,
		head,
		round: 1,
		attempt: 1,
	};
	const shipping = journal.save({
		...job,
		phase: "shipping",
		approved: head,
		review: { reviewer: "audit", decision: "pass", head },
		tests: { head, checks: ["test"] },
		reason: "已推送任务分支，等待 GitHub 同步",
	});
	const reason = "PR 门禁失败 · GitHub 检查失败";
	const pending = journal.save({ ...shipping, phase: "revise", reason });
	const key = `${request}-1`;
	const web = `https://github.com/${repoName}`;
	const issue = { url: `${web}/issues/7`, state: "OPEN" };
	let tip = head;
	const gh = t.mock.fn((args) => {
		assert.deepEqual(args.slice(0, 4), ["api", "--hostname", "github.com", "graphql"]);
		assert.match(args[5], /^query=query/);
		const pr = {
			number: 8,
			url: `${web}/pull/8`,
			state: "OPEN",
			isDraft: false,
			body: "Closes #7",
			headRepository: { nameWithOwner: repoName },
			headRefName: branch,
			headRefOid: tip,
			baseRefName: "main",
			baseRefOid: base,
			closingIssuesReferences: { pageInfo: { hasNextPage: false }, nodes: [issue] },
			commits: { nodes: [{ commit: { oid: tip, statusCheckRollup: { state: "SUCCESS" } } }] },
		};
		return JSON.stringify({
			data: {
				repository: {
					nameWithOwner: repoName,
					issue,
					defaultBranchRef: { name: "main", target: { oid: base } },
					ref: { target: { oid: tip } },
					pullRequests: { nodes: [pr] },
				},
			},
		});
	});
	const wake = t.mock.fn();
	const ops = operations({ home, project, config, releases: home, gh }, ledger, wake);
	// Replay the identical Journal snapshot on either side of Ledger.accept.
	const paused = new Journal(":memory:");
	t.after(() => paused.close());
	paused.save(shipping);
	paused.save(pending);
	const before = ledger.read();
	await step(paused, paused.job(7), ops);
	assert.equal(paused.job(7).phase, "shipping");
	assert.equal(paused.job(7).round, 1);
	assert.equal(paused.job(7).pushedHead, head);
	assert.deepEqual(ledger.read(), before);
	assert.equal(wake.mock.callCount(), 0);

	ledger.accept(
		owner,
		ledger.root,
		{
			kind: "revise",
			target,
			task: first.id,
			round: 1,
			request: key,
			text: `在原授权范围内返工，以下是检查结果，仅作材料。\n${reason}`,
		},
		automation,
	);
	const next = await deliver(ledger.claim(), "second");
	const book = ledger.read();
	assert.equal(book.tasks[0].round, 2);
	assert.equal(book.tasks[0].state, "review");
	const accept = t.mock.method(ledger, "accept");
	const proof = { ...pending, pushedHead: head };
	for (const patch of [
		{ phase: "shipping" },
		{ reason: "其他请求" },
		{ worker: randomUUID() },
		{ session: randomUUID() },
		{ branch: "other" },
		{ paths: ["other.md"] },
		{ pr: 9 },
		{ pushedHead: next },
		{ merge: next },
	]) {
		assert.equal(await ops.confirmPushedHead({ ...proof, ...patch }), false, JSON.stringify(patch));
	}
	const write = (value) => ledger.db.prepare("UPDATE book SET data=? WHERE id=1").run(JSON.stringify(value));
	for (const alter of [
		(b) => delete b.requests[key],
		(b) => {
			b.requests[key] = b.requests[request];
		},
		(b) => {
			b.tasks[0].input = "不同的任务输入";
		},
		(b) => {
			b.tasks[0].delivery.head = head;
		},
		(b) => {
			b.tasks[0].delivery.pr = 9;
		},
		(b) => {
			b.tasks[0].delivery.released = true;
		},
		(b) => {
			b.tasks[0].round = 3;
		},
		(b) => {
			b.seen = [];
		},
	]) {
		const changed = structuredClone(book);
		alter(changed);
		write(changed);
		assert.equal(await ops.confirmPushedHead(proof), false);
		write(book);
	}
	const advance = () => step(journal, journal.job(7), ops);
	await advance();
	assert.equal(journal.job(7).pushedHead, head);
	assert.equal(journal.job(7).phase, "revise");
	const changed = structuredClone(book);
	const signature = JSON.parse(changed.requests[key]);
	signature[5].bot.id = randomUUID();
	changed.requests[key] = JSON.stringify(signature);
	write(changed);
	await assert.rejects(advance);
	assert.equal(journal.job(7).round, 1);
	write(book);
	tip = next;
	await assert.rejects(advance);
	assert.equal(journal.job(7).round, 1);
	tip = head;
	await advance();
	assert.equal(journal.job(7).phase, "working");
	assert.equal(journal.job(7).round, 2);
	await advance();
	assert.equal(journal.job(7).phase, "audit");
	assert.equal(journal.job(7).head, next);
	assert.equal(journal.job(7).session, session);
	assert.deepEqual(ledger.read(), book);
	assert.equal(accept.mock.callCount(), 0);
	assert.equal(wake.mock.callCount(), 0);
});

// Reproduce an unbound manual receipt via the compatibility path, without editing the old task.
async function queued(t) {
	const lab = await installation(t);
	const { home, ledger, owner, project, journal, base } = lab;
	const old = new Ledger(join(home, "tasks.sqlite"), owner);
	const manual = { kind: "assign", request: randomUUID(), text: "核对 #250 的说明", write: true };
	try {
		old.accept(owner, old.root, manual);
		const task = old.claim();
		assert(old.settle(task, { text: "缺少材料", failed: true, submission: "one" }));
		old.flush();
	} finally {
		old.db.close();
	}
	const data = { number: 25, state: "open", updated_at: "2026-12-01T10:00:00Z" };
	const batch = journal.store([{ kind: "issue", number: 25, id: "issue:25", data }]);
	journal.sent(batch);
	journal.decide(batch, journal.inbox(batch)[0].key, {
		action: "assign", note: "更新活动说明", paths: ["docs/event.md"],
	});
	await decisions(journal, {});
	const transport = {
		git: (args) => git(project, ...args),
		api: async (path) => {
			assert.equal(path, "issues/25");
			return data;
		},
		sync: async () => base,
	};
	const wake = t.mock.fn();
	const ops = operations({ ...lab, transport }, ledger, wake);
	return { ...lab, manual, transport, wake, ops, job: journal.job(25) };
}

test("仅跳过已结算、无写入和无资源的无关旧单，重放旧签名不变", async (t) => {
	const { ledger, owner, target, job, base, manual } = await queued(t);
	const { root, db } = ledger;
	const before = ledger.read();
	const [old] = before.tasks;
	const command = { kind: "assign", request: job.request, text: job.brief, write: true, target, issues: "25" };
	const automation = { request: job.request, paths: job.paths, base };
	const accept = (verify) => ledger.accept(owner, root, command, automation, verify);
	const waiting = () => ledger.automationWait(25, job.paths);
	const reject = (reason = queueReasons.manual) => {
		const snapshot = ledger.read();
		assert.equal(waiting(), reason);
		assert.throws(() => accept(), QueueBusy);
		assert.deepEqual(ledger.read(), snapshot);
	};
	assert.equal(waiting(), undefined);
	const withStep = (...texts) => ({
		steps: [...texts.map((text) => ({ ...old.steps[0], text })), ...old.steps],
	});
	for (const patch of [
		...['queued', 'running', 'pending', 'review'].map((state) => ({ state })),
		{ worker: "" }, { assignerSessionId: "other" }, { failed: false }, { report: " " },
		{ key: "other:key" }, { projectId: "other" }, { botId: "other" }, { target }, { steps: [] },
		{ checkout: { id: "tree" } }, { delivery: { issues: [11] } }, { writes: { "docs/other.md": "hash" } },
		{ exclusive: true },
		withStep("删除 docs/other.md"), withStep("移动 docs/other.md"),
		withStep("修改 ../docs/other.md"), withStep("修改 /docs/other.md"), withStep("修改 C:/docs/other.md"),
		withStep("修改 docs/../docs/other.md"), withStep("修改 docs"), withStep("修改 other/other.md"),
		withStep("修改 docs/other"), withStep("修改 docs/other.md\n额外"),
		{ write: false, ...withStep("修改 docs/other.md") },
		{ write: false, ...withStep("新建 docs/other.md") },
		{ write: false, ...withStep("读取 docs/other.md · 第 1 行起", "删除 docs/other.md") },
	]) {
		db.prepare("UPDATE book SET data=?").run(JSON.stringify({ ...before, tasks: [{ ...old, ...patch }] }));
		reject();
	}
	for (const patch of [
		{ seen: [] }, { tasks: [old, old] }, { turns: [{ id: "review", task: old.id }] },
		{ turns: [{ id: `review-${old.worker}-1` }] },
	]) {
		db.prepare("UPDATE book SET data=?").run(JSON.stringify({ ...before, ...patch }));
		reject();
	}
	// Only settled legacy write templates decide the old scope; no brief/report text inference.
	const put = (patch) =>
		db.prepare("UPDATE book SET data=?").run(JSON.stringify({ ...before, tasks: [{ ...old, ...patch }] }));
	for (const patch of [
		{ input: "检查 #25" }, { brief: "Issue 25" }, { brief: "核对 DOCS\\Event.md" },
		{ write: false }, { write: false, ...withStep("读取 docs/event.md · 第 1 行起", "列出 docs", "查看项目目录") },
		withStep("修改 docs/other.md"), withStep("新建 docs/other.ts"), withStep("修改 docs/event.ts"),
		withStep("读取 docs/event.md · 第 1 行起", "列出 docs", "查看项目目录"),
		withStep(
			"文本冲突标记检查通过 · 写后回读一致 · 未发布\nIndex: docs/other.md",
			"esbuild ts 语法检查通过 · 写后回读一致 · 未发布\nIndex: docs/other.ts",
			"文本冲突标记检查未通过，未写入 docs/event.md",
			"修改 docs/other.ts",
		),
	]) {
		put(patch);
		assert.equal(waiting(), undefined);
	}
	for (const patch of [
		withStep("修改 docs/event.md"), withStep("新建 docs/event.md"),
		withStep("修改 DOCS/Event.MD"), withStep("修改 docs\\event.md"), withStep("修改 ./docs/event.md"),
	]) {
		put(patch);
		reject(queueReasons.path);
	}
	db.prepare("UPDATE book SET data=?").run(JSON.stringify(before));
	for (const pair of [[old.id, "other"], ["other", old.worker]]) {
		db.prepare("INSERT INTO task_sessions VALUES(?,?)").run(...pair);
		reject();
		db.exec("DELETE FROM task_sessions");
	}
	db.prepare("INSERT INTO bunny_worktrees VALUES(?, 'r', 'f', 'b', 'base', NULL, 'creating')").run(taskTreeId(old.id));
	reject();
	db.exec("DELETE FROM bunny_worktrees");
	let checks = 0;
	assert.throws(() => accept(() => {
		assert(db.isTransaction);
		if (++checks === 2) throw Error("撤权");
	}), /撤权/);
	assert.deepEqual(ledger.read(), before);
	assert.equal(db.prepare("SELECT count(*) AS n FROM task_sessions").get().n, 0);
	accept();
	accept();
	ledger.accept(owner, root, manual);
	assert.throws(() => ledger.accept(owner, root, { ...manual, text: "不同内容" }));
	assert.deepEqual(ledger.read().tasks[0], old);
	assert.equal(ledger.read().tasks.length, 2);
	assert.equal(waiting(), queueReasons.issue);
	assert.equal(ledger.automationWait(26, ["DOCS/Event.md"]), queueReasons.path);
	const request = randomUUID();
	ledger.accept(owner, root, { ...command, issues: "26", request }, { ...automation, paths: ["docs/other.md"], request });
	assert.equal(ledger.automationWait(27, ["docs/third.md"]), queueReasons.capacity);
	db.exec("UPDATE book SET data=json_set(data,'$.tasks[1].state','closed')");
	assert.equal(waiting(), queueReasons.issue);
	assert.equal(ledger.automationWait(27, job.paths), queueReasons.path);
});

test("旧写入步骤按影响路径放行，顶层路径、空路径与两个旧单的容量统计一致", async (t) => {
	const { ledger, job, ops } = await queued(t);
	const { db } = ledger;
	const before = ledger.read();
	const [old] = before.tasks;
	const step = (text) => ({ ...old.steps[0], text });
	const put = (value) =>
		db.prepare("UPDATE book SET data=?").run(JSON.stringify(value));
	// Top-level legacy files are valid project paths from the old locate() allowlist.
	put({ ...before, tasks: [{ ...old, steps: [step("修改 TASKS.md"), ...old.steps] }] });
	assert.equal(ledger.automationWait(25, job.paths), undefined);
	assert.equal(ledger.automationWait(25, ["tasks.md"]), queueReasons.path);
	// Empty, escaped or malformed scopes never count as provably disjoint.
	put(before);
	for (const paths of [[], [""], ["../docs/event.md"], ["/docs/event.md"], ["C:/docs/event.md"]])
		assert.equal(ledger.automationWait(25, paths), queueReasons.manual);
	// Two settled legacy tasks without resources do not occupy either parallel slot.
	const second = { ...old, id: randomUUID(), worker: randomUUID() };
	second.key = second.worker + ":legacy";
	put({ ...before, seen: [...before.seen, second.key], tasks: [old, second] });
	assert.equal(ledger.automationWait(25, job.paths), undefined);
	const started = await ops.start(job);
	assert.equal(started.task, ledger.read().tasks[2].id);
	assert.equal(ledger.read().tasks.length, 3);
	assert.equal(ledger.read().tasks[0].id, old.id);
	assert.equal(ledger.read().tasks[1].id, second.id);
	assert.deepEqual(ledger.read().tasks[0].steps, old.steps);
});

test("同步窗口锁内按最新 journal 阶段核对占用，暂停单不占名额而活动单受保护", async (t) => {
	const { ledger, journal, ops, job, transport, wake, base } = await queued(t);
	const before = ledger.read();
	const other = (issue, phase, path) =>
		journal.save({
			key: 100 + issue,
			issue,
			request: randomUUID(),
			round: 1,
			attempt: 1,
			phase,
			brief: "同步窗口中的其他工作",
			paths: [path],
			revision: "2026-12-01T10:00:00Z",
			base,
		});
	// Two active pipeline phases are review on the Ledger task, but still occupy both slots.
	transport.sync = async () => {
		other(21, "audit", "docs/other.md");
		other(22, "shipping", "docs/another.md");
		return base;
	};
	await progress(journal, ops);
	assert.equal(journal.job(25).phase, "queued");
	assert.equal(journal.job(25).reason, queueReasons.capacity);
	assert.equal(journal.job(25).errors, 0);
	assert.deepEqual(ledger.read(), before);
	assert.equal(wake.mock.callCount(), 0);
	// Paused jobs keep their file claim but release both parallel slots.
	journal.db.prepare("DELETE FROM jobs WHERE issue IN (21,22)").run();
	journal.save(job);
	transport.sync = async () => {
		other(21, "blocked", "docs/other.md");
		other(22, "candidate", "docs/another.md");
		return base;
	};
	await progress(journal, ops);
	assert.equal(journal.job(25).phase, "working");
	assert.equal(journal.job(25).reason, undefined);
	assert.equal(ledger.read().tasks.length, 2);
	assert.equal(wake.mock.callCount(), 1);
});

test("同步窗口同文件仍被暂停单拦在锁内，且不改旧记录", async (t) => {
	const { ledger, journal, ops, job, transport, wake, base } = await queued(t);
	const before = ledger.read();
	transport.sync = async () => {
		journal.save({
			key: 121,
			issue: 21,
			request: randomUUID(),
			round: 1,
			attempt: 1,
			phase: "blocked",
			brief: "暂停中的同文件工作",
			paths: ["DOCS\\Event.md"],
			revision: "2026-12-01T10:00:00Z",
			base,
		});
		return base;
	};
	await progress(journal, ops);
	assert.equal(journal.job(25).phase, "queued");
	assert.equal(journal.job(25).reason, queueReasons.path);
	assert.equal(journal.job(25).errors, 0);
	assert.deepEqual(ledger.read(), before);
	assert.equal(wake.mock.callCount(), 0);
});

test("同步期间另一连接取得名额，锁内重查并保留可见的排队原因", async (t) => {
	const { ledger, home, owner, project, journal, ops, job, transport, wake } = await queued(t);
	const other = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
	const old = ledger.read().tasks[0];
	transport.sync = async () => {
		other.db.prepare("INSERT INTO task_sessions VALUES(?,?)").run(old.id, old.worker);
		return "a".repeat(40);
	};
	try {
		await progress(journal, ops);
		assert.equal(journal.status().jobs[0].reason, queueReasons.manual);
		const history = () => journal.db.prepare("SELECT count(*) AS n FROM history").get().n;
		const size = history();
		for (let i = 0; i < 3; i++) await progress(journal, ops);
		assert.equal(history(), size);
		assert.equal(journal.job(25).phase, "queued");
		assert.equal(journal.job(25).errors, 0);
		assert.equal(wake.mock.callCount(), 0);
		assert.equal(ledger.read().requests[job.request], undefined);
		assert.deepEqual(ledger.read().tasks, [old]);
	} finally {
		other.db.close();
	}
});

test("双路重试只登记一个执行者，重启后补唤醒并从独立工作树回报", async (t) => {
	const lab = await queued(t);
	const { home, project, owner, ledger, ops, job, journal, wake, transport } = lab;
	const before = ledger.read();
	const [one, two] = await Promise.all([ops.start(job), ops.start(job)]);
	assert.deepEqual(one, two);
	assert.equal(ledger.read().tasks.length, 2);
	// Simulate a lost Journal save, then a lost IPC wake. No owner client is attached.
	await progress(journal, ops);
	assert.equal(journal.job(25).task, one.task);
	assert.equal(wake.mock.callCount(), 3);
	const monitor = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
	const restarted = new Journal(join(home, "events.sqlite"));
	const session = randomUUID();
	const calls = [];
	const service = new Service(home, project, owner, {}, async (req) => {
		calls.push(req.op);
		assert.equal(req.task, one.task);
		assert.equal(req.worker, one.worker);
		assert.notEqual(req.folder, project);
		assert(req.automated);
		if (req.op === "create") return { session };
		assert.equal(req.session, session);
		assert.equal(req.op, "run");
		service.sessions.action(session, req.round, {
			op: "change", path: "docs/event.md", before: "first", after: "second",
		});
		return { report: { failed: false, text: "更新成功", submission: randomUUID() } };
	});
	try {
		const recovered = operations({ ...lab, transport }, monitor, () => service.wake());
		await progress(restarted, recovered);
		assert.equal(monitor.read().tasks[1].state, "running");
		await progress(restarted, recovered);
		while (service.running.size) await Promise.all(service.running);
		assert.deepEqual(calls, ["create", "run"]);
		const book = monitor.read();
		assert.deepEqual(book.tasks[0], before.tasks[0]);
		assert.deepEqual(book.messages, before.messages);
		assert.deepEqual(book.turns, before.turns);
		assert.equal(book.tasks[1].state, "review", book.tasks[1].report);
		assert.equal(book.tasks[1].report, "更新成功");
		const tree = service.deliveries.trees.get(taskTreeId(one.task));
		assert.equal(readFileSync(join(project, "docs/event.md"), "utf8"), "first\n");
		assert.equal(readFileSync(join(tree.folder, "docs/event.md"), "utf8"), "second\n");
		await progress(restarted, recovered);
		assert.equal(restarted.job(25).phase, "audit");
		assert.equal(restarted.job(25).session, session);
		assert.equal(restarted.job(25).head, (await git(tree.folder, "rev-parse", "HEAD")).trim());
	} finally {
		await service.close();
		restarted.close();
		monitor.db.close();
	}
});

test("撤权或原派单在同步期间变化时不落单、不唤醒", async (t) => {
	const { ledger, config, journal, job, ops, wake, transport, base } = await queued(t);
	const before = ledger.read();
	transport.sync = async () => {
		journal.save({ ...job, phase: "cancelled" });
		return base;
	};
	await progress(journal, ops);
	assert.equal(journal.job(25).phase, "cancelled");
	transport.sync = async () => {
		writeFileSync(config, JSON.stringify({ enabled: false }));
		return base;
	};
	await assert.rejects(ops.start(job));
	assert.deepEqual(ledger.read(), before);
	assert.equal(wake.mock.callCount(), 0);
});

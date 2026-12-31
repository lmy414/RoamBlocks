// Mio 集成。固定依据 lmy414/RoamBlocks@50114265e6064c397b70e234f0c82daf662d47eb。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/monitor.mjs#L10-L51
// monitor.verified 原本核对私人监听，现将其作为 review.verifyDelivery 的回读条件。保留原安装和项目授权。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/operations.mjs#L276-L421
// operations.auditJob/current + coordinator/audit.ts 的 review/audit 沿用原任务、无工具单轮 Durable 审查。
// review.reviewPorts 复用同一集成树 coordinator/roles.ts 的 resolveReviewerModel、agent.fromPi、
// usage.UsageStore(quote/settle/cancel/calls) 和 tasks.sqlite。按审查会话去重，异常回答记 hold。沿用
// Pi 1.11.0 的 pi-ai 和 pi-durable 仅调用已有依赖，两个包的 package.json 均为 MIT，未复制上游源码。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/coordinator/audit.test.ts#L29-L110
// 复用 fauxProvider、无工具上下文断言和临时数据库。固定 Pi 提交与类型见 planner.test.mjs。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/operations.test.mjs#L14-L74
// loadOperations 沿用原模块拦截，另封闭发布和安装；installation 同 execution.test.ts，先关服务和库再删目录。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/flow.test.mjs#L67-L88
// 模拟合并回执而不改写阶段。用本树 sessions.executorPolicy 与 usage-cli.main 核对退回原会话后两轮的账目。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/publish.mjs#L24-L116
// publish.confirmDelivery 复用原合并双亲、主线 CI 和安装回执核对。flow.challenge 关联独立审查账目及
// checkCandidate 实际返回记录；关闭前重读原问题和绑定 PR，无证据停留。scripts/release.mjs 只增运行清单。
// #38 修订依据 RoamBlocks@55e2449124e1abc30921e9eb770409bee7927df9（本机源码）。
// github-loop/flow.mjs decisions/step 与 operations.mjs current/start 保留原委托签名，补入授权摘要。
// monitor.mjs tick、local.mjs active、cli.mjs pause 和 coordinator/audit.ts review 保留在途调用直至结算。
// 复用 coordinator/agent.ts fromPi 和本期 UsageStore 事务，按实际候选费率预留，临时竞争不消费返工轮次。
// github-loop/checks.mjs chatImage、journal.mjs decide 和 plugins/roamblocks-home/wake.ts notice
// 沿用私人批次，只核当前 PNG。RUNBOOK.md 给出字段。ship.mjs body 仍按最终提交绑定图片。
// github-loop/publish.mjs ready、scripts/release.mjs stage/activate 分开准备和生效，只读核实升级回执。
// 隔离复测 node --test github-loop/operations.test.mjs。重复计量仍为四笔，预算
// 拒绝时不调模型。临时 Git、真实 Service、Durable 和配置解析；执行端口、模型回复、远端、构建及监听均为模拟。
import assert from "node:assert/strict";
import { createHash, randomUUID } from "node:crypto";
import {
	copyFileSync,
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
import { mioBadge, withMioBadge } from "../coordinator/attribution.ts";
import {
	Ledger,
	QueueBusy,
	queueReasons,
	taskTreeId,
} from "../coordinator/ledger.ts";
import {
	createModels,
	fauxAssistantMessage,
	fauxProvider,
} from "../coordinator/node_modules/@earendil-works/pi-ai/dist/index.js";
import { fromPi } from "../coordinator/agent.ts";
import { Service } from "../coordinator/service.ts";
import { executorPolicy } from "../coordinator/sessions.ts";
import { UsageStore } from "../coordinator/usage.ts";
import { main as usageReport } from "../coordinator/usage-cli.ts";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { executorScope } from "../plugins/roamblocks-home/task-wire.ts";
import { issueIdentity } from "./events.mjs";
import { assignment, challenge, decisions, progress, recheckBlocked, step } from "./flow.mjs";
import { Journal, repoName } from "./journal.mjs";
import { monitorLifetime } from "./local.mjs";
import { reviewPorts } from "./review.mjs";
import { validatePlanner } from "./schedule.mjs";

export { active, json } from "./local.mjs";
export { confirmFeedback } from "./ship.mjs";

function denyProcess() {
	assert.fail("离线回归禁止执行外部命令、发布或激活安装");
}
export { denyProcess as execute, denyProcess as spawn };

// Never forward a transport-supplied path, option, remote or Git verb.
function listWorktrees(project, args) {
	assert.deepEqual(args, ["worktree", "list", "--porcelain"]);
	return git(project, "worktree", "list", "--porcelain");
}
export function deliver(job, transport) {
	assert.equal(job.reviewed, job.head);
	assert.equal(job.tested, job.head);
	assert.equal(job.approved, job.head);
	return transport.simulateMerge(job);
}

// Isolate the remote transport and the build. Keep active(), Ledger, Journal,
// the registered worktree, check receipt handling and PR verification.
export async function checkCandidate({ head, ui }) {
	assert.equal(ui, false);
	return { head, checks: ["隔离测试回执"] };
}
export function network(paths) {
	return paths.transport
		? { ...paths.transport, sync: () => paths.transport.sync() }
		: { gh: paths.gh };
}
function loadOperations() {
	const require = createRequire(import.meta.url);
	const url = new URL("./operations.mjs", import.meta.url).href;
	const publisher = new URL("./publish.mjs", import.meta.url).href;
	const routes = [
		[url, "./local.mjs"],
		[url, "./checks.mjs"],
		[url, "./ship.mjs"],
		[publisher, "./local.mjs"],
	];
	const intercepted = new Set();
	const hook = registerHooks({
		resolve(name, context, next) {
			if (context.parentURL === publisher && /^(node:)?child_process$/.test(name)) denyProcess();
			const route = routes.find(
				([parent, specifier]) =>
					context.parentURL === parent && name === specifier,
			);
			if (route) {
				intercepted.add(route);
				return { shortCircuit: true, url: import.meta.url };
			}
			return next(name, context);
		},
	});
	try {
		const { operations } = require("./operations.mjs");
		assert.equal(
			intercepted.size,
			routes.length,
			"Expected every offline transport and process boundary",
		);
		return operations;
	} finally {
		hook.deregister();
	}
}
async function commit(folder, text) {
	writeFileSync(join(folder, "event.md"), text);
	await git(folder, "add", "event.md");
	await git(
		folder,
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.invalid",
		"commit",
		"-qm",
		text,
	);
	return (await git(folder, "rev-parse", "HEAD")).trim();
}

async function closeService(service) {
	await service.close();
	assert.equal(service.running.size, 0);
	assert.equal(service.ledger.db.isOpen, false);
}

let operations;
async function installation(t) {
	operations ??= loadOperations();
	// Keep the temporary release binding on the same drive as the loaded module, under the ignored tree.
	const tempRoot = join(import.meta.dirname, "..", ".local");
	mkdirSync(tempRoot, { recursive: true });
	// Leave room for the full supplemental review ID in Windows SQLite paths.
	const data = realpathSync(mkdtempSync(join(tempRoot, "rb-")));
	const home = join(data, "roamblocks");
	const dir = join(home, "github-loop");
	mkdirSync(dir, { recursive: true });
	const project = join(home, "repo");
	const ledger = new Ledger(join(home, "tasks.sqlite"), "test", project, true);
	let journal;
	const resources = {};
	t.after(async () => {
		if (resources.service) await closeService(resources.service);
		ledger.db.close();
		journal?.close();
		assert.equal(ledger.db.isOpen, false);
		if (journal) assert.equal(journal.db.isOpen, false);
		rmSync(data, { recursive: true, force: true, maxRetries: 3 });
	});
	mkdirSync(project);
	await git(project, "init", "-q", "-b", "main");
	mkdirSync(join(project, "scripts"));
	mkdirSync(join(project, "docs"));
	copyFileSync(
		new URL("../scripts/guard.mjs", import.meta.url),
		join(project, "scripts/guard.mjs"),
	);
	writeFileSync(join(project, "docs/event.md"), "first\n");
	await git(project, "add", "scripts/guard.mjs", "docs/event.md");
	const base = await commit(project, "base");
	await git(project, "update-ref", "refs/remotes/origin/main", base);
	const target = {
		id: randomUUID(),
		name: "repo",
		bot: { id: randomUUID(), name: "test" },
	};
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
	// The channel journal binds to the installation config on first open; restart must verify it.
	journal = new Journal(join(dir, "events.sqlite"));
	return {
		home,
		dir,
		data,
		project,
		ledger,
		journal,
		base,
		target,
		config,
		owner,
		resources,
		releases: home,
	};
}

test("审查发现 Issue 在 marker 后附唯一 Mio 徽标，重复和旧回执不重发", async () => {
	operations ??= loadOperations();
	const event = { id: "finding-event", sha: "a".repeat(40) };
	const marker =
		"<!-- rb-finding-" +
		createHash("sha256").update(event.id).digest("hex") +
		" -->";
	const note = "新增行 2 缺少回归测试";
	const writes = [];
	let rows = [];
	const ops = operations(
		{
			home: "unused",
			project: "unused",
			dir: "unused",
			data: "unused",
			releases: "unused",
			transport: {
				api: async (path) => {
					assert.equal(path, "issues?state=all&per_page=100&page=1");
					return rows;
				},
				gh: async (args) => {
					writes.push(args);
					return "";
				},
			},
		},
		{ db: { exec() {} } },
		() => {},
	);
	await ops.finding(event, { note });
	assert.equal(writes.length, 1);
	const args = writes[0];
	assert.deepEqual(args.slice(0, 4), [
		"api",
		"--hostname",
		"github.com",
		"repos/" + repoName + "/issues",
	]);
	const body = args.find((a) => a.startsWith("body=")).slice(5);
	assert.equal(body.split(marker).length - 1, 1);
	assert.equal(body.split(mioBadge).length - 1, 1);
	assert.ok(body.endsWith(`${marker}\n\n${mioBadge}`));
	assert.ok(body.includes("## 审查发现\n\n" + note));
	assert.ok(args.includes("title=[审查] 核对提交 " + event.sha.slice(0, 12) + " 引入的问题"));
	for (const existing of [
		{ body: `## 审查发现\n\n${marker}\n\n${mioBadge}` },
		{ body: `## 审查发现\n\n${marker}` },
	]) {
		rows = [existing];
		writes.length = 0;
		await ops.finding(event, { note });
		assert.deepEqual(writes, []);
	}
});

test("a legacy PR rechecks unaccepted CI failures and resumes executed revisions without another accept or wake", async (t) => {
	const { home, project, ledger, journal, base, target, config, owner } =
		await installation(t);
	const request = randomUUID();
	const automation = { request, base, paths: ["event.md"] };
	ledger.accept(
		owner,
		ledger.root,
		{
			kind: "assign",
			request,
			target,
			write: true,
			text: "修订说明",
			issues: "7",
		},
		automation,
	);
	const first = ledger.claim();
	const tree = await new TaskTrees(ledger.db).prepare(
		taskTreeId(first.id),
		project,
	);
	const { branch, folder } = tree;
	const session = randomUUID();
	async function deliver(task, text) {
		const head = await commit(folder, text);
		ledger.updateDelivery(
			task,
			{ branch, base, head, room: { phase: "active", session } },
			text,
		);
		assert(
			ledger.settle(task, { text, submission: randomUUID(), failed: false }),
		);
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
		assert.deepEqual(args.slice(0, 4), [
			"api",
			"--hostname",
			"github.com",
			"graphql",
		]);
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
			closingIssuesReferences: {
				pageInfo: { hasNextPage: false },
				nodes: [issue],
			},
			commits: {
				nodes: [
					{ commit: { oid: tip, statusCheckRollup: { state: "SUCCESS" } } },
				],
			},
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
	const ops = operations(
		{ home, project, config, releases: home, gh },
		ledger,
		wake,
	);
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
		assert.equal(
			await ops.confirmPushedHead({ ...proof, ...patch }),
			false,
			JSON.stringify(patch),
		);
	}
	const write = (value) =>
		ledger.db
			.prepare("UPDATE book SET data=? WHERE id=1")
			.run(JSON.stringify(value));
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
	const manual = {
		kind: "assign",
		request: randomUUID(),
		text: "核对 #250 的说明",
		write: true,
	};
	try {
		old.accept(owner, old.root, manual);
		const task = old.claim();
		assert(
			old.settle(task, { text: "缺少材料", failed: true, submission: "one" }),
		);
		old.flush();
	} finally {
		old.db.close();
	}
	const data = {
		number: 25,
		state: "open",
		updated_at: "2026-12-01T10:00:00Z",
	};
	const batch = journal.store([
		{ kind: "issue", number: 25, id: "issue:25", data },
	]);
	journal.sent(batch);
	journal.decide(batch, journal.inbox(batch)[0].key, {
		action: "assign",
		note: "更新活动说明",
		paths: ["docs/event.md"],
	});
	await decisions(journal, {});
	const transport = {
		git: (args) => listWorktrees(project, args),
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
	const command = {
		kind: "assign",
		request: job.request,
		text: job.brief,
		write: true,
		target,
		issues: "25",
	};
	const automation = { request: job.request, paths: job.paths, base };
	const accept = (verify) =>
		ledger.accept(owner, root, command, automation, verify);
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
		...["queued", "running", "pending", "review"].map((state) => ({ state })),
		{ worker: "" },
		{ assignerSessionId: "other" },
		{ failed: false },
		{ report: " " },
		{ key: "other:key" },
		{ projectId: "other" },
		{ botId: "other" },
		{ target },
		{ steps: [] },
		{ checkout: { id: "tree" } },
		{ delivery: { issues: [11] } },
		{ writes: { "docs/other.md": "hash" } },
		{ exclusive: true },
		withStep("删除 docs/other.md"),
		withStep("移动 docs/other.md"),
		withStep("修改 ../docs/other.md"),
		withStep("修改 /docs/other.md"),
		withStep("修改 C:/docs/other.md"),
		withStep("修改 docs/../docs/other.md"),
		withStep("修改 docs"),
		withStep("修改 other/other.md"),
		withStep("修改 docs/other"),
		withStep("修改 docs/other.md\n额外"),
		{ write: false, ...withStep("修改 docs/other.md") },
		{ write: false, ...withStep("新建 docs/other.md") },
		{
			write: false,
			...withStep("读取 docs/other.md · 第 1 行起", "删除 docs/other.md"),
		},
	]) {
		db.prepare("UPDATE book SET data=?").run(
			JSON.stringify({ ...before, tasks: [{ ...old, ...patch }] }),
		);
		reject();
	}
	for (const patch of [
		{ seen: [] },
		{ tasks: [old, old] },
		{ turns: [{ id: "review", task: old.id }] },
		{ turns: [{ id: `review-${old.worker}-1` }] },
	]) {
		db.prepare("UPDATE book SET data=?").run(
			JSON.stringify({ ...before, ...patch }),
		);
		reject();
	}
	// Only settled legacy write templates decide the old scope; no brief/report text inference.
	const put = (patch) =>
		db
			.prepare("UPDATE book SET data=?")
			.run(JSON.stringify({ ...before, tasks: [{ ...old, ...patch }] }));
	for (const patch of [
		{ input: "检查 #25" },
		{ brief: "Issue 25" },
		{ brief: "核对 DOCS\\Event.md" },
		{ write: false },
		{
			write: false,
			...withStep(
				"读取 docs/event.md · 第 1 行起",
				"列出 docs",
				"查看项目目录",
			),
		},
		withStep("修改 docs/other.md"),
		withStep("新建 docs/other.ts"),
		withStep("修改 docs/event.ts"),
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
		withStep("修改 docs/event.md"),
		withStep("新建 docs/event.md"),
		withStep("修改 DOCS/Event.MD"),
		withStep("修改 docs\\event.md"),
		withStep("修改 ./docs/event.md"),
	]) {
		put(patch);
		reject(queueReasons.path);
	}
	db.prepare("UPDATE book SET data=?").run(JSON.stringify(before));
	for (const pair of [
		[old.id, "other"],
		["other", old.worker],
	]) {
		db.prepare("INSERT INTO task_sessions VALUES(?,?)").run(...pair);
		reject();
		db.exec("DELETE FROM task_sessions");
	}
	db.prepare(
		"INSERT INTO bunny_worktrees VALUES(?, 'r', 'f', 'b', 'base', NULL, 'creating')",
	).run(taskTreeId(old.id));
	reject();
	db.exec("DELETE FROM bunny_worktrees");
	let checks = 0;
	assert.throws(
		() =>
			accept(() => {
				assert(db.isTransaction);
				if (++checks === 2) throw Error("撤权");
			}),
		/撤权/,
	);
	assert.deepEqual(ledger.read(), before);
	assert.equal(
		db.prepare("SELECT count(*) AS n FROM task_sessions").get().n,
		0,
	);
	accept();
	accept();
	ledger.accept(owner, root, manual);
	assert.throws(() =>
		ledger.accept(owner, root, { ...manual, text: "不同内容" }),
	);
	assert.deepEqual(ledger.read().tasks[0], old);
	assert.equal(ledger.read().tasks.length, 2);
	assert.equal(waiting(), queueReasons.issue);
	assert.equal(ledger.automationWait(26, ["DOCS/Event.md"]), queueReasons.path);
	const request = randomUUID();
	ledger.accept(
		owner,
		root,
		{ ...command, issues: "26", request },
		{ ...automation, paths: ["docs/other.md"], request },
	);
	assert.equal(
		ledger.automationWait(27, ["docs/third.md"]),
		queueReasons.capacity,
	);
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
	put({
		...before,
		tasks: [{ ...old, steps: [step("修改 TASKS.md"), ...old.steps] }],
	});
	assert.equal(ledger.automationWait(25, job.paths), undefined);
	assert.equal(ledger.automationWait(25, ["tasks.md"]), queueReasons.path);
	// Empty, escaped or malformed scopes never count as provably disjoint.
	put(before);
	for (const paths of [
		[],
		[""],
		["../docs/event.md"],
		["/docs/event.md"],
		["C:/docs/event.md"],
	])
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
	const { ledger, journal, ops, transport, wake, base } = await queued(t);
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
	const { ledger, home, owner, project, journal, ops, job, transport, wake } =
		await queued(t);
	const other = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
	const old = ledger.read().tasks[0];
	transport.sync = async () => {
		other.db
			.prepare("INSERT INTO task_sessions VALUES(?,?)")
			.run(old.id, old.worker);
		return "a".repeat(40);
	};
	try {
		await progress(journal, ops);
		assert.equal(journal.status().jobs[0].reason, queueReasons.manual);
		const history = () =>
			journal.db.prepare("SELECT count(*) AS n FROM history").get().n;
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
	const { home, project, owner, ledger, ops, job, journal, wake, transport } =
		lab;
	const before = ledger.read();
	const [one, two] = await Promise.all([ops.start(job), ops.start(job)]);
	assert.deepEqual(one, two);
	assert.equal(ledger.read().tasks.length, 2);
	// Simulate a lost Journal save, then a lost IPC wake. No owner client is attached.
	await progress(journal, ops);
	assert.equal(journal.job(25).task, one.task);
	assert.equal(wake.mock.callCount(), 3);
	const monitor = new Ledger(join(home, "tasks.sqlite"), owner, project, true);
	const restarted = new Journal(join(lab.dir, "events.sqlite"));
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
			op: "change",
			path: "docs/event.md",
			before: "first",
			after: "second",
		});
		return {
			report: { failed: false, text: "更新成功", submission: randomUUID() },
		};
	});
	try {
		const recovered = operations({ ...lab, transport }, monitor, () =>
			service.wake(),
		);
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
		assert.equal(
			readFileSync(join(project, "docs/event.md"), "utf8"),
			"first\n",
		);
		assert.equal(
			readFileSync(join(tree.folder, "docs/event.md"), "utf8"),
			withMioBadge("second\n"),
		);
		await progress(restarted, recovered);
		assert.equal(restarted.job(25).phase, "audit");
		assert.equal(restarted.job(25).session, session);
		assert.equal(
			restarted.job(25).head,
			(await git(tree.folder, "rev-parse", "HEAD")).trim(),
		);
	} finally {
		await closeService(service);
		restarted.close();
		monitor.db.close();
	}
});

async function modelLab(t, exercise) {
	const lab = await installation(t);
	const { home, data, config, project, journal, ledger, owner, base } = lab;
	const grant = JSON.parse(readFileSync(config, "utf8"));
	const { projectId, botId } = grant;
	const write = (file, value) => writeFileSync(file, JSON.stringify(value));
	grant.planner = validatePlanner({
		enabled: true,
		rules: [
			{
				kind: "defect",
				label: "date",
				goal: "修复时间",
				acceptance: "日期不变",
				paths: ["docs/event.md"],
			},
		],
	});
	write(config, grant);
	journal.bindInbox(grant);
	const issue = {
		number: 26,
		state: "open",
		updated_at: "2026-12-01T10:00:00Z",
		labels: [{ name: "date" }],
	};
	const event = {
		id: issueIdentity(issue),
		kind: "issue",
		number: 26,
		data: issue,
		channel: "github",
		source: repoName,
	};
	journal.store([event, event], { ready: true, open: { 26: event } });
	const catalog = ["exec", "exec2", "review", "review2", "plan"].map((id) => ({
		id,
		name: id,
		reasoning: true,
		contextWindow: 128000,
		maxTokens: 8192,
		input: ["text"],
		cost: { input: exercise ? 1 : 0, output: exercise ? 2 : 0, cacheRead: 0, cacheWrite: 0 },
	}));
	write(join(data, "models.json"), {
		providers: {
			lab: {
				api: "openai-completions",
				baseUrl: "http://127.0.0.1:1/v1",
				apiKey: "fixture",
				models: catalog,
			},
		},
	});
	const setting = (model, thinking) => ({ provider: "lab", model, thinking });
	const models = {
		roles: {
			executor: setting("exec", "low"),
			planner: setting("plan", "medium"),
			reviewer: setting("review2", "low"),
		},
		projects: { [projectId]: { reviewer: setting("review", "high") } },
	};
	const saveModels = () =>
		write(join(home, "config.json"), { project, models });
	saveModels();
	const session = randomUUID();
	const roomCalls = [];
	const service = new Service(
		home,
		project,
		owner,
		undefined,
		async (req) => {
			roomCalls.push({ op: req.op, folder: req.folder });
			assert(req.automated && req.folder !== project);
			if (req.op === "create") return { session };
			assert.equal(req.session, session);
			if (req.op === "offers")
				return {
					session,
					offers: [
						{
							provider: "lab",
							name: "lab",
							models: catalog.map(({ id, cost, contextWindow }) => ({ model: id, cost, contextWindow, reasoning: true })),
						},
					],
				};
			assert.equal(req.op, "run");
			assert.equal(req.model.model, req.round === 1 ? "exec" : "exec2");
			const checked = JSON.parse(service.sessions.action(session, req.round, { op: "check", path: "" }));
			assert.equal(checked.model.model, req.model.model);
			if (exercise) assert(checked.model.estimate > 0);
			assert.equal(req.restore, req.round === 2);
			if (req.round === 2) assert.match(req.input, /遗漏日期/);
			service.sessions.action(session, req.round, {
				op: "change",
				path: "docs/event.md",
				before: req.round === 1 ? "first" : "second",
				after: req.round === 1 ? "second" : "third",
			});
			const sample = {
				...executorScope(req, session, req.round),
				entry: req.round * 10,
				provider: "lab",
				model: req.model.model,
				thinkingLevel: req.model.thinking,
				usage: {
					totalTokens: 12,
					cost: { total: 0.05, totalFromProvider: true },
				},
			};
			const sendUsage = (value) =>
				service.sessions.action(session, req.round, {
					op: "usage",
					path: "",
					sample: JSON.stringify(value),
				});
			assert.equal(sendUsage(sample), "ok");
			assert.equal(sendUsage(sample), "ok");
			assert.throws(
				() => sendUsage({ ...sample, usage: { totalTokens: 99 } }),
				/调用身份冲突/,
			);
			return {
				report: {
					failed: false,
					submission: randomUUID(),
					text: "已核对日期和时间",
				},
			};
		},
		executorPolicy(home, new UsageStore(ledger.db)),
	);
	lab.resources.service = service;
	service.active.add("root");
	const job = () => journal.job(26);
	const merge = "7".repeat(40);
	const url = "https://github.com/" + repoName;
	let mergedHead;
	let ciReady = false;
	let completed = false;
	const transport = {
		simulateMerge(bound) {
			assert.equal(mergedHead, undefined);
			assert.equal(bound.head, job().head);
			mergedHead = bound.head;
			return { state: "merged", pr: 31, merge };
		},
		git: (args) => {
			if (args[0] === "show") {
				assert.deepEqual(args, ["show", "-s", "--format=%P", merge]);
				return base + " " + mergedHead;
			}
			if (args[0] === "diff") {
				assert.deepEqual(args, ["diff", "--name-only", merge, mergedHead]);
				return "";
			}
			return listWorktrees(project, args);
		},
		api: async (path) => {
			if (
				path ===
				"actions/runs?event=push&head_sha=" + merge + "&per_page=100"
			)
				return {
					workflow_runs: ciReady
						? [
								{
									head_sha: merge,
									head_branch: "main",
									path: ".github/workflows/ci.yml",
									status: "completed",
									conclusion: "success",
								},
							]
						: [],
				};
			assert.equal(path, "issues/26");
			return completed
				? { ...issue, state: "closed", state_reason: "completed" }
				: issue;
		},
		gh: async (args) => {
			assert.deepEqual(args.slice(0, 3), ["pr", "view", "31"]);
			return JSON.stringify({
				number: 31,
				state: "MERGED",
				baseRefName: "main",
				headRefName: job().branch,
				url: url + "/pull/31",
				headRefOid: mergedHead,
				mergeCommit: { oid: merge },
				closingIssuesReferences: [{ url: url + "/issues/26" }],
			});
		},
		sync: async () => (mergedHead ? merge : base),
	};
	const paths = { ...lab, binding: grant, transport };
	let listener = false;
	const batches = [];
	const ports = reviewPorts(paths, ledger, journal, async (batch) => {
		assert(listener, "模拟监听未就绪");
		if (batch) batches.push(batch);
	}, (...args) => ({ ...fromPi(...args), models: collection }));
	const meter = t.mock.method(ports.meter, "record");
	const faux = fauxProvider({
		provider: "lab",
		models: catalog,
		tokensPerSecond: 0,
	});
	const collection = createModels();
	collection.setProvider(faux.provider);
	const answers = [];
	faux.setResponses(
		["revise", "pass"].map((decision, i) => (context) => {
			answers.push(context.messages);
			return fauxAssistantMessage(
				JSON.stringify({
					decision,
					head: job().head,
					note: i ? "日期符合约定" : "遗漏日期",
					evidence: i ? "+third" : "+second",
				}),
			);
		}),
	);
	// Real directory, roles resolver, fromPi, admission, Durable and UsageStore;
	// replace only the final provider registry so no request can leave the fixture.
	const selected = [];
	const loadSource = ports.reviewSource;
	ports.reviewSource = async (call) => {
		const source = await loadSource(call);
		selected.push([source.ref.modelId, source.thinking]);
		return { ...source, models: collection };
	};
	const ops = operations(paths, ledger, () => service.wake(), ports);
	const advance = async (phase) => {
		await progress(journal, ops);
		await Promise.all([...service.running]);
		assert.equal(
			job()?.phase,
			phase,
			JSON.stringify([job()?.phase, job()?.reason, job()?.errors]),
		);
		assert.equal(job().errors ?? 0, 0);
	};
	await advance("working");
	await advance("audit");
	const first = job();
	assert.equal(first.task, ledger.read().tasks[0].id);
	assert.equal(ledger.read().tasks[0].delivery.automation.assignment, assignment(first));
	assert.equal(first.session, session);
	const report = (...args) =>
		JSON.parse(usageReport([join(home, "tasks.sqlite"), ...args]));
	const store = new UsageStore(ledger.db);
	const scope = { projectId, taskId: first.task };
	if (exercise) {
		listener = true;
		return exercise({ lab, paths, job, first, advance, ops, ports, faux, store, scope, batches, collection });
	}
	store.setTaskBudget(first.task, 0.01, "block");
	assert.equal(store.check(scope).reason, "task-budget");
	const denied = await ops.audit(first);
	assert.equal(denied.decision, "hold");
	assert.match(denied.note, /预算/);
	assert.equal(faux.state.callCount, 0);
	assert.equal(meter.mock.callCount(), 0);
	assert.equal(report("calls", first.task).length, 1);
	assert.equal(store.holds()[0].key, first.task);
	assert.deepEqual(
		report("holds").map((h) => [h.scope, h.key, h.reason]),
		[["task", first.task, "task-budget"]],
	);
	store.clearBudget("task", first.task);
	assert.equal(store.check(scope).reason, "held");
	store.release("task", first.task);
	assert.deepEqual(report("holds"), []);
	assert.throws(() => ops.current({ ...first, task: randomUUID() }));
	assert.throws(() =>
		ops.current({ ...first, plan: { ...first.plan, projectId: "wrong" } }),
	);
	await assert.rejects(
		loadSource({
			projectId,
			task: first.task,
			round: 2,
			role: "reviewer",
			head: first.head,
			session: "invalid",
		}),
	);
	await assert.rejects(ops.audit({ ...first, task: randomUUID() }));
	await assert.rejects(ops.audit({ ...first, round: 2 }));
	await assert.rejects(
		ops.audit({ ...first, plan: { ...first.plan, projectId: "wrong" } }),
	);
	await advance("revise");
	assert.equal((await ops.audit(first)).decision, "revise");
	assert.equal(faux.state.callCount, 1);
	models.sessions = { [session]: { executor: setting("exec2", "medium") } };
	saveModels();
	await advance("working");
	await advance("audit");
	const second = job();
	for (const key of ["task", "session", "branch", "base", "request", "worker"])
		assert.equal(second[key], first[key]);
	assert.notEqual(second.head, first.head);
	assert.equal(ledger.read().tasks.length, 1);
	assert.deepEqual(
		roomCalls.map((c) => c.op),
		["create", "offers", "run", "offers", "run"],
	);
	const { folder } = service.deliveries.trees.get(taskTreeId(first.task));
	assert(roomCalls.every((c) => c.folder === folder));
	assert.equal(readFileSync(join(folder, "docs/event.md"), "utf8"), withMioBadge("third\n"));
	assert.equal(readFileSync(join(project, "docs/event.md"), "utf8"), "first\n");
	const secondId = `audit-${second.task}-${second.head}-r2`;
	const chosen = await loadSource({
		role: "reviewer",
		projectId,
		task: second.task,
		session: secondId,
		round: 2,
		head: second.head,
	});
	assert.deepEqual(chosen.ref, { provider: "lab", modelId: "review" });
	models.sessions[secondId] = { reviewer: setting("review2", "medium") };
	saveModels();
	await advance("test");
	assert.equal((await ops.audit(second)).decision, "pass");
	assert.equal(faux.state.callCount, 2);
	assert.equal(answers.length, 2);
	assert.deepEqual(selected.at(-1), ["review2", "medium"]);
	for (const [i, round] of [first, second].entries()) {
		const messages = answers[i];
		assert.deepEqual(
			messages.map((m) => m.role),
			["system", "user"],
		);
		assert.deepEqual(messages[0].toolsAdded ?? [], []);
		const input = JSON.parse(messages[1].content);
		assert.equal(input.task, round.task);
		assert.equal(input.head, round.head);
		assert.equal(input.criteria.round, round.round);
		assert.equal(input.criteria.acceptance, round.plan.acceptance);
		assert.equal(input.criteria.evidence, "已核对日期和时间");
		assert(input.diff.split("\n").includes(i ? "+third" : "+second"));
	}
	// Reopening Durable must not remeter. Replaying an already persisted sample
	// (interruption before the Durable marker) must not charge or change the verdict.
	assert.equal(meter.mock.callCount(), 2);
	const samples = meter.mock.calls.map((c) => c.arguments[0]);
	for (const sample of samples) {
		ports.meter.record(sample);
		assert.throws(() => ports.meter.record({ ...sample, decision: "hold" }));
	}
	const records = report("calls", first.task);
	assert.equal(records.length, 4);
	assert.equal(new Set(records.map((c) => c.callId)).size, 4);
	assert(
		records.every(
			(c) =>
				c.projectId === projectId &&
				c.taskId === first.task &&
				c.botId === botId,
		),
	);
	const executions = records.filter((c) => c.role === "executor");
	assert.deepEqual(
		executions.map((c) => [c.sessionId, c.model, c.thinkingLevel, c.round]),
		[
			[session, "exec", "low", 1],
			[session, "exec2", "medium", 2],
		],
	);
	assert(
		executions.every(
			(c) =>
				c.worker === first.worker &&
				c.phase === "execute" &&
				c.totalTokens === 12 &&
				c.basis === "provider" &&
				c.costTotal === 0.05,
		),
	);
	const reviews = records.filter((c) => c.role === "reviewer");
	assert.deepEqual(
		reviews.map((c) => [
			c.model,
			c.thinkingLevel,
			c.round,
			c.verdict,
			c.verdictHead,
		]),
		[
			["review", "high", 1, "revise", first.head],
			["review2", "medium", 2, "pass", second.head],
		],
	);
	assert.deepEqual(
		reviews.map((c) => c.sessionId),
		[`audit-${first.task}-${first.head}-r1`, secondId],
	);
	assert(
		reviews.every(
			(c) =>
				c.totalTokens > 0 && c.sessionId !== session && c.basis === "unknown",
		),
	);
	const summary = report("task", first.task);
	assert.deepEqual(summary.executeRounds, [1, 2]);
	assert.deepEqual(summary.reworkRounds, [2]);
	assert.equal(summary.firstReview.decision, "revise");
	assert.equal(summary.reReviews.length, 1);
	assert.equal(summary.reReviews[0].decision, "pass");
	assert.equal(summary.totals.calls, 4);
	assert.equal(summary.byRole.executor.tokens.total, 24);
	assert.equal(
		summary.byRole.reviewer.tokens.total,
		reviews[0].totalTokens + reviews[1].totalTokens,
	);
	assert.deepEqual(summary.totals.cost, {
		billed: 0.1,
		estimated: 0,
		unknownCalls: 2,
		complete: false,
	});
	await advance("candidate");
	const key = "checked:" + job().gate;
	const stamp = journal.read(key);
	journal.set(key, "只有说明");
	await assert.rejects(step(journal, job(), ops));
	assert.equal(job().phase, "candidate");
	journal.set(key, stamp);
	await advance("shipping");
	assert.equal(job().approval.role, "reviewer");
	await advance("merged");
	assert.equal(mergedHead, second.head);
	await advance("merged"); // no matching main CI yet
	assert(!job().mergeCheck);
	ciReady = true;
	await advance("finish");
	await advance("finish");
	await assert.rejects(step(journal, job(), ops), /模拟监听未就绪/);
	listener = true;
	await advance("finish");
	assert(!job().deliveryCheck);
	completed = true;
	await advance("finish");
	assert.equal(job().deliveryCheck.role, "listener");
	assert.equal(ledger.read().tasks[0].state, "review");
	// Recheck the original issue even after receiving the listener's receipt.
	completed = false;
	await assert.rejects(step(journal, job(), ops));
	assert.equal(ledger.read().tasks[0].state, "review");
	completed = true;
	await advance("done");
	assert.equal(ledger.read().tasks[0].state, "closed");
	assert.deepEqual(report("calls", first.task), records);
}

test("配置驱动的两轮执行与审查共用 CLI 账本，缺少核准、监听或交付回执时不关闭", (t) => modelLab(t));

test("补证和暂停分别核对独立统筹、预留竞争、看图回执和审查迟到费用", async (t) => {
	await modelLab(t, async ({ lab, paths, job, first, advance, ops, ports, faux, store, scope, batches, collection }) => {
		const { journal, ledger, config, dir } = lab;
		const quoted = (id) => ledger.db.prepare("SELECT state,reserved FROM usage_quotes WHERE quote_id=?").get(id);
		const checks = [];
		const answer = (decision) => fauxAssistantMessage(JSON.stringify({ decision, head: first.head,
			note: decision === "hold" ? "需核对原文" : "核对日期通过", evidence: "+second" }));
		faux.setResponses([
			() => answer("hold"),
			(context) => {
				checks.push(context.messages);
				const { binding } = JSON.parse(context.messages[1].content);
				return fauxAssistantMessage(JSON.stringify({ binding, ready: true }));
			},
			(context) => { checks.push(context.messages); return answer("pass"); },
		]);
		store.setTaskBudget(first.task, 1, "block");
		store.setProjectBudget(scope.projectId, 1, "block");
		const other = store.quote({ ...scope, quoteId: "other", estimate: 0.95, pricing: "priced" });
		assert(other.allowed);
		await advance("audit");
		assert.equal(faux.state.callCount, 0);
		assert.deepEqual(store.holds(), []);
		assert.equal(store.check(scope).task.reserved, 0.95);
		store.cancel("other");
		assert.equal(store.check(scope).task.reserved, 0);
		const probe = { role: "reviewer", projectId: scope.projectId, task: first.task, head: first.head, round: 1,
			id: "occupied", session: "occupied", pricing: "priced", estimate: 0.2 };
		assert(ports.meter.allow(probe));
		assert.throws(() => ports.meter.allow(probe), /同一调用/);
		assert.throws(() => ports.meter.allow({ ...probe, estimate: 0.21 }), /冲突/);
		ports.meter.cancel(probe);
		assert.equal(ports.meter.allow(probe), false);
		assert.equal(quoted(probe.id).state, "cancelled");
		const noPrice = { ...probe, id: "no-rate", session: "no-rate", pricing: "unknown", estimate: null };
		assert.equal(ports.meter.allow(noPrice), false);
		assert.equal(quoted(noPrice.id), undefined);
		assert.equal(store.check(scope).task.reserved, 0);
		await advance("blocked");
		const blocked = job();
		assert.equal(blocked.review.note, "需核对原文");
		assert.equal(quoted(blocked.review.reviewer).state, "settled");
		assert(quoted(blocked.review.reviewer).reserved > 0);
		await advance("blocked");
		assert(recheckBlocked(journal, first.issue));
		await advance("audit");
		const supplemented = job();
		assert.equal(supplemented.task, first.task);
		assert.equal(supplemented.head, first.head);
		assert(!supplemented.review && !supplemented.approved && !supplemented.supplement.evidence);
		const planner = store.calls({ taskId: first.task, role: "planner" });
		assert.equal(planner.length, 1);
		assert.equal(planner[0].phase, "dispatch");
		assert.equal(planner[0].model, "plan");
		assert.equal(planner[0].sessionId, "planner-" + supplemented.supplement.id);
		assert(quoted(planner[0].callId).reserved > 0);
		assert.equal(store.taskSummary(first.task).byPhase.dispatch.calls, 1);
		await advance("test");
		assert.equal(job().review.decision, "pass");
		assert.notEqual(job().review.reviewer, blocked.review.reviewer);
		assert.equal(faux.state.callCount, 3);
		for (const messages of checks) {
			assert.deepEqual(messages.map((m) => m.role), ["system", "user"]);
			assert.deepEqual(messages[0].toolsAdded ?? [], []);
			assert.match(messages[1].content, /first/);
		}
		assert(!JSON.parse(checks[0][1].content).diff);
		assert.match(JSON.parse(checks[1][1].content).diff, /second/);
		await advance("candidate");
		const candidate = job();
		// Simulate the isolated browser image and the listener's observations, never a user window.
		const screenshot = join(dir, "chat-1536.png");
		const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=", "base64");
		writeFileSync(screenshot, png);
		const imageHash = createHash("sha256").update(png).digest("hex");
		const tests = { ...candidate.tests, screenshot, imageHash };
		const testing = { ...candidate, phase: "test" };
		journal.save(testing);
		ports.checked(testing, tests);
		const prepared = { ...candidate, tests };
		journal.save({ ...prepared, gate: challenge(prepared, "approval").id });
		await advance("candidate");
		await advance("candidate");
		assert.equal(batches.length, 1);
		const [batch] = batches;
		const [{ key, event }] = journal.imageInbox(batch, paths.binding);
		assert.equal(event.data.imageHash, imageHash);
		const approve = { action: "approve", head: first.head, round: 1, imageHash, viewed: true, redacted: true, note: "模拟看图回执" };
		for (const patch of [{ viewed: false }, { round: 2 }, { head: "a" }, { imageHash: "x" }, { redacted: false }, { paths: [] }])
			assert.throws(() => journal.recordImage(batch, key, { ...approve, ...patch }, paths.binding));
		assert.throws(() => journal.imageInbox(batch, { ...paths.binding, enabled: false }));
		assert.throws(() => journal.imageInbox(batch, { ...paths.binding, planner: { enabled: true, rules: [] } }));
		assert.throws(() => journal.imageInbox(batch, { ...paths.binding, pauseId: randomUUID() }));
		writeFileSync(screenshot, Buffer.concat([png, png]));
		assert.throws(() => journal.recordImage(batch, key, approve, paths.binding));
		writeFileSync(screenshot, png);
		journal.recordImage(batch, key, { action: "hold", note: "需重新看图" }, paths.binding);
		assert.throws(() => journal.recordImage(batch, key, approve, paths.binding));
		await advance("blocked");
		await advance("blocked");
		assert(recheckBlocked(journal, first.issue));
		await advance("blocked");
		assert.equal(batches.length, 2);
		assert.throws(() => journal.imageInbox(batch, paths.binding));
		journal.recordImage(batches[1], key, approve, paths.binding);
		assert.equal(job().phase, "blocked");
		await advance("candidate");
		await advance("evidence");
		assert.equal(batches.length, 2);
		assert(!job().merge);

		// A real Durable PR review is already in flight when the grant is withdrawn.
		const closed = t.mock.fn();
		const lifetime = monitorLifetime(paths, closed);
		const feedback = { id: "c".repeat(64), pr: 31, round: first.round, material: "核对日期" };
		const callId = "pr-" + feedback.id;
		let stopped = false;
		faux.setResponses([(context) => {
			assert.equal(quoted(callId).state, "held");
			assert.match(context.messages[1].content, /核对日期/);
			const changed = { ...paths.binding, pauseId: randomUUID() };
			writeFileSync(config, JSON.stringify({ ...changed, enabled: false }));
			lifetime.stop();
			writeFileSync(config, JSON.stringify(changed));
			stopped = paths.stopped && !closed.mock.callCount();
			return fauxAssistantMessage(JSON.stringify({ decision: "pass", head: first.head, note: "pass", evidence: "+second" }));
		}]);
		await assert.rejects(lifetime.run(() => ops.audit(job(), feedback)));
		assert(stopped);
		assert.equal(closed.mock.callCount(), 1);
		assert.equal(quoted(callId).state, "settled");
		assert(ports.meter.late(callId));
		assert.equal(job().phase, "evidence");
		const sample = ports.meter.record.mock.calls.at(-1).arguments[0];
		assert.equal(sample.id, callId);
		assert(sample.usage.totalTokens > 0);
		ports.meter.record(sample);
		assert.equal(store.calls({ taskId: first.task }).filter((c) => c.callId === callId).length, 1);
		await lifetime.run(() => assert.fail("暂停后没有新任务"));
		assert.equal(faux.state.callCount, 4);
		const resumed = { ...lab, transport: paths.transport, binding: JSON.parse(readFileSync(config, "utf8")) };
		const restarted = reviewPorts(resumed, ledger, journal, denyProcess, (...args) => ({ ...fromPi(...args), models: collection }));
		const replay = await operations(resumed, ledger, denyProcess, restarted).audit(job(), feedback);
		assert.equal(replay.decision, "hold");
		assert.match(replay.note, /暂停期间/);
		assert.equal(faux.state.callCount, 4);
		assert.equal(store.calls({ taskId: first.task }).filter((c) => c.callId === callId).length, 1);
	});
});

test("Mio 真入口走原生会话，主聊可继续，审查返工复用会话、任务和分支", async (t) => {
	const lab = await installation(t);
	const { base, project, journal, ledger, home, owner, config } = lab;
	const grant = JSON.parse(readFileSync(config, "utf8"));
	grant.planner = {
		enabled: true,
		rules: [
			{
				kind: "defect",
				label: "time",
				goal: "修复时间",
				acceptance: "日期不变",
				paths: ["docs/event.md"],
			},
		],
	};
	writeFileSync(config, JSON.stringify(grant));
	journal.bindInbox(grant);
	const data = {
		number: 25,
		state: "open",
		updated_at: "2026-12-01T10:00:00Z",
		labels: [{ name: "time" }],
	};
	const event = {
		id: issueIdentity(data),
		kind: "issue",
		number: 25,
		data,
		channel: "github",
		source: repoName,
	};
	journal.store([event, event], { ready: true, open: { 25: event } });
	const transport = {
		git: (args) => listWorktrees(project, args),
		api: async (path) => {
			assert.equal(path, "issues/25");
			return data;
		},
		sync: async () => base,
	};
	const calls = [];
	const session = randomUUID();
	const service = new Service(home, project, owner, {}, async (req) => {
		calls.push(req.op);
		assert(req.automated && req.folder !== project);
		if (req.op === "create") return { session };
		assert.equal(req.op, "run");
		assert.equal(req.session, session);
		assert.equal(req.restore, req.round === 2);
		if (req.round === 2) assert.match(req.input, /遗漏日期/);
		assert.throws(() =>
			service.sessions.action(session, req.round, {
				op: "change",
				path: "docs/other.md",
				before: "",
				after: "越权",
			}),
		);
		service.sessions.action(session, req.round, {
			op: "change",
			path: "docs/event.md",
			before: req.round === 1 ? "first" : "second",
			after: req.round === 1 ? "second" : "third",
		});
		return {
			report: {
				failed: false,
				submission: randomUUID(),
				text: "核对了时间和日期",
			},
		};
	});
	service.active.add("root");
	const reviewSource = t.mock.fn(() => ({
		models: { getModel: () => undefined },
		ref: { provider: "missing", modelId: "missing" },
	}));
	const ops = operations(
		{ ...lab, transport },
		ledger,
		() => service.wake(),
		{ reviewSource },
	);
	const audit = ops.audit;
	ops.audit = (j) =>
		j.round === 1
			? {
					reviewer: `audit-${j.task}-${j.head}-r1`,
					role: "reviewer",
					head: j.head,
					binding: j.proof,
					decision: "revise",
					note: "遗漏日期",
				}
			: audit(j);
	const advance = async (phase) => {
		await progress(journal, ops);
		await Promise.all([...service.running]);
		assert.equal(journal.job(25).phase, phase, JSON.stringify(journal.job(25)));
	};
	try {
		await advance("working");
		ledger.accept(owner, ledger.root, {
			kind: "chat",
			request: randomUUID(),
			text: "讨论另一件事",
		});
		await advance("audit");
		const first = journal.job(25);
		assert.equal(first.session, session);
		await advance("revise");
		await advance("working");
		await advance("audit");
		const next = journal.job(25);
		for (const key of [
			"task",
			"worker",
			"session",
			"branch",
			"base",
			"request",
		])
			assert.equal(next[key], first[key]);
		assert.notEqual(next.head, first.head);
		assert.equal(assignment(first), assignment(next));
		assert.equal(ledger.read().tasks[0].delivery.automation.assignment, assignment(first));
		assert.deepEqual(calls, ["create", "run", "run"]);
		assert.equal(ledger.read().tasks.length, 1);
		assert.deepEqual(
			ledger.read().messages.map((m) => m.text),
			["讨论另一件事"],
		);
		await advance("blocked");
		assert.equal(journal.job(25).review.decision, "hold");
		assert.deepEqual(reviewSource.mock.calls[0].arguments[0], {
			role: "reviewer",
			projectId: grant.projectId,
			task: next.task,
			round: 2,
			session: `audit-${next.task}-${next.head}-r2`,
			head: next.head,
		});
	} finally {
		await closeService(service);
	}
});

test("已入账统筹单在撤权、重启、原决定异常时不能领取或恢复，仍沿用原任务", async (t) => {
	const lab = await installation(t);
	const { ledger, home, project, config, journal, base, owner } = lab;
	const grant = JSON.parse(readFileSync(config, "utf8"));
	const rule = { kind: "defect", label: "date", goal: "修复日期", acceptance: "日期一致", paths: ["docs/event.md"] };
	grant.planner = validatePlanner({ enabled: true, rules: [rule] });
	const change = (patch) => writeFileSync(config, JSON.stringify({ ...grant, ...patch }));
	change({});
	journal.bindInbox(grant);
	const data = { number: 38, state: "open", updated_at: "2026-12-01T10:00:00Z", labels: [{ name: rule.label }] };
	const event = { id: issueIdentity(data), kind: "issue", number: 38, data, channel: "github", source: repoName };
	journal.store([event], { ready: true, open: { 38: event } });
	const transport = { git: (args) => listWorktrees(project, args), api: async () => data, sync: async () => base };
	const wake = t.mock.fn();
	const ops = operations({ ...lab, transport }, ledger, wake);
	await progress(journal, ops);
	const job = journal.job(38);
	const task = ledger.read().tasks[0];
	assert.equal(job.phase, "working");
	assert.equal(task.delivery.automation.assignment, assignment(job));
	assert.equal(wake.mock.callCount(), 1);
	change({ enabled: false });
	assert.equal(ledger.claim(), undefined);
	change({ planner: { enabled: true, rules: [] } });
	const denied = t.mock.fn(() => assert.fail("撤权后不能启动会话"));
	const service = new Service(home, project, owner, {}, denied);
	try {
		service.wake();
		await Promise.all([...service.running]);
		assert.equal(denied.mock.callCount(), 0);
		assert.equal(ledger.read().tasks[0].state, "queued");
		assert.throws(() => ops.current(job));
	} finally {
		await closeService(service);
	}
	change({});
	const row = journal.db.prepare("SELECT decision FROM inbox WHERE rowid=?").get(job.key);
	const replace = journal.db.prepare("UPDATE inbox SET decision=? WHERE rowid=?");
	const missing = JSON.parse(row.decision);
	delete missing.assignment;
	replace.run(JSON.stringify(missing), job.key);
	assert.equal(ledger.claim(), undefined);
	replace.run(JSON.stringify({ ...JSON.parse(row.decision), assignment: "0".repeat(64) }), job.key);
	assert.equal(ledger.claim(), undefined);
	replace.run(row.decision, job.key);
	assert.throws(() => ops.current({ ...job, plan: { ...job.plan, rules: [] } }));
	const active = ledger.claim();
	assert.equal(active.id, task.id);
	assert.equal(active.worker, task.worker);
	change({ planner: { enabled: true, rules: [{ ...rule, acceptance: "已变化" }] } });
	assert.throws(() => ledger.written(active, rule.paths[0], "test"));
	assert.throws(() => ledger.verifyProject(active));
	ledger.park(active);
	assert.equal(ledger.claim(), undefined);
	assert.equal(ledger.read().tasks.length, 1);
	assert.equal(ledger.read().tasks[0].writes, undefined);
});

test("已有待升级包也只等待站长操作，不启动安装或提前认定交付", async (t) => {
	const lab = await installation(t);
	const ops = operations({ ...lab, transport: { sync: denyProcess, git: denyProcess, api: denyProcess } }, lab.ledger, denyProcess);
	const job = { version: "1.0.1", previousVersion: "1.0.0", launches: 0, approved: lab.base };
	const state = { current: "1.0.0", next: job.version };
	writeFileSync(join(lab.releases, "state.json"), JSON.stringify(state));
	assert.equal(await ops.activate(job), "waiting");
	assert.equal(await ops.activate({ ...job, launches: 2, install: true }), "waiting");
	assert.deepEqual(JSON.parse(readFileSync(join(lab.releases, "state.json"), "utf8")), state);
});

test("撤权或原派单在同步期间变化时不落单、不唤醒", async (t) => {
	const { ledger, config, journal, job, ops, wake, transport, base } =
		await queued(t);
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

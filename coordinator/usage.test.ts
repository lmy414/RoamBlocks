import { strict as assert } from "node:assert";
import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { Worker } from "node:worker_threads";
import { type AssistantMessage, fauxAssistantMessage } from "@earendil-works/pi-ai";
import { type CallInput, monthKey, monthRange, type UsageSource, UsageStore } from "./usage.ts";
import { main } from "./usage-cli.ts";

const ledgerFile = () => join(mkdtempSync(join(tmpdir(), "rb-usage-")), "tasks.sqlite");
const tokens = { input: 100, output: 50, cacheRead: 10, cacheWrite: 0, totalTokens: 160 };
const catalog = { input: 0.1, output: 0.2, cacheRead: 0.01, cacheWrite: 0, total: 0.31 };
function message(over: Record<string, unknown> = {}): UsageSource {
	const base: Record<string, unknown> = {
		provider: "local",
		model: "test-model",
		api: "openai-completions",
		timestamp: 1_700_000_000_000,
		durationMs: 1200,
		stopReason: "stop",
		thinkingLevel: "high",
		usage: { ...tokens, cost: { ...catalog } },
	};
	return { ...base, ...over } as UsageSource;
}
const billed = () => message({ usage: { ...tokens, cost: { ...catalog, totalFromProvider: true } } });
const head = (char: string) => char.repeat(40);
// 执行者调用的固定归属，测试只改其中一项。
function executor(callId: string, taskId: string, round: number, over: Partial<CallInput> = {}): CallInput {
	return { callId, role: "executor", taskId, round, message: message(), ...over };
}

test("实付、估算与未知分开记录，同一调用身份不重复计账", () => {
	const store = new UsageStore(ledgerFile());
	try {
		const first = store.record(executor("sub-1#0", "task-1", 1, { message: billed() }));
		assert.equal(first.recorded, true);
		assert.equal(first.call.basis, "provider");
		assert.equal(first.call.costTotal, 0.31);

		const second = store.record(executor("sub-1#1", "task-1", 1));
		assert.equal(second.call.basis, "catalog");

		// 有耗时但缺 token。耗时是实测事实，照实保留。
		const noTokens = message({ usage: undefined });
		const third = store.record(executor("sub-1#2", "task-1", 1, { message: noTokens }));
		assert.equal(third.call.basis, "unknown");
		assert.equal(third.call.totalTokens, null);
		assert.equal(third.call.durationMs, 1200);

		const fourth = store.record({
			callId: "sub-1#3",
			role: "executor",
			taskId: "task-1",
			round: 1,
			missing: "no-entry",
		});
		assert.equal(fourth.call.basis, "unknown");
		assert.equal(fourth.call.provider, null);

		// 同一提交内多次有效调用各占一行，重放同一条不再新增。
		assert.equal(store.calls({ taskId: "task-1" }).length, 4);
		const replay = store.record(executor("sub-1#0", "task-1", 1, { message: billed() }));
		assert.equal(replay.recorded, false);
		assert.equal(store.calls({ taskId: "task-1" }).length, 4);

		// 身份相同而事实不同必须报错，不能静默覆盖。
		const conflict = () => store.record(executor("sub-1#0", "task-1", 1));
		assert.throws(conflict);

		const summary = store.taskSummary("task-1");
		assert.equal(summary.totals.calls, 4);
		assert.equal(summary.totals.cost.billed, 0.31);
		assert.equal(summary.totals.cost.estimated, 0.31);
		assert.equal(summary.totals.cost.unknownCalls, 2);
		assert.equal(summary.totals.cost.complete, false);
		assert.equal(summary.totals.tokens.input, 200);
		assert.equal(summary.totals.reported.tokens, 2);
		assert.equal(summary.totals.reported.duration, 3);
		assert.equal(summary.totals.durationMs, 3600);
	} finally {
		store.close();
	}
});

test("耗时照实记录：缺 token 保留耗时，缺耗时不虚构", () => {
	const store = new UsageStore(ledgerFile());
	try {
		// 有耗时但缺 token，耗时保留。
		const noUsage = message({ usage: undefined });
		const noTokens = store.record(executor("d#0", "task-12", 1, { message: noUsage }));
		assert.equal(noTokens.call.durationMs, 1200);
		assert.equal(noTokens.call.totalTokens, null);

		// 有 token 但没有耗时字段。不能补 0，也不能沿用别的调用。
		const timeless = message({ durationMs: undefined });
		const noDuration = store.record(executor("d#1", "task-12", 1, { message: timeless }));
		assert.equal(noDuration.call.durationMs, null);
		assert.equal(noDuration.call.totalTokens, 160);

		// 整条消息都读不到时同样没有耗时。
		const noEntry = store.record({
			callId: "d#2",
			role: "executor",
			taskId: "task-12",
			round: 1,
			missing: "no-entry",
		});
		assert.equal(noEntry.call.durationMs, null);

		const summary = store.taskSummary("task-12");
		assert.equal(summary.totals.calls, 3);
		assert.equal(summary.totals.durationMs, 1200);
		assert.equal(summary.totals.reported.duration, 1);
		assert.equal(summary.totals.reported.tokens, 1);
	} finally {
		store.close();
	}
});

test("按任务汇总执行、初审、返工次数与复审结果", () => {
	const store = new UsageStore(ledgerFile());
	try {
		store.record(executor("a#0", "task-2", 1));
		store.record({
			callId: "a#1",
			role: "reviewer",
			taskId: "task-2",
			round: 1,
			message: message(),
			verdict: { decision: "revise", head: head("a") },
		});
		store.record(executor("b#0", "task-2", 2, { message: billed() }));
		store.record({
			callId: "b#1",
			role: "reviewer",
			taskId: "task-2",
			round: 2,
			message: billed(),
			verdict: { decision: "pass", head: head("b") },
		});

		const summary = store.taskSummary("task-2");
		assert.deepEqual(summary.executeRounds, [1, 2]);
		assert.deepEqual(summary.reworkRounds, [2]);
		assert.equal(summary.reviews.length, 2);
		assert.equal(summary.firstReview?.decision, "revise");
		assert.equal(summary.firstReview?.head, head("a"));
		assert.equal(summary.reReviews.length, 1);
		assert.equal(summary.reReviews[0].decision, "pass");
		assert.equal(summary.reviseCount, 1);
		assert.deepEqual(summary.decisions, { pass: 1, revise: 1, hold: 0, unknown: 0 });
		assert.equal(summary.byRole.executor?.calls, 2);
		assert.equal(summary.byRole.reviewer?.calls, 2);
		assert.equal(summary.byPhase.execute?.calls, 2);
		assert.equal(summary.byPhase.review?.calls, 2);
		assert.equal(summary.models[0].model, "test-model");
		assert.equal(summary.models[0].thinkingLevel, "high");

		// 结论可事后补记，已有不同结论时报错。
		store.record({ callId: "c#0", role: "reviewer", taskId: "task-2", round: 2, message: message() });
		store.attachVerdict("c#0", { decision: "hold", head: head("c") });
		assert.throws(() => store.attachVerdict("c#0", { decision: "pass" }));
		assert.equal(store.taskSummary("task-2").decisions.hold, 1);
	} finally {
		store.close();
	}
});

test("同轮同提交的补证复审按独立会话统计，单次审查的多条调用只算一次", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const at = 1_700_000_000_000;
	const scope = { role: "reviewer" as const, projectId: "p", taskId: "task", round: 1, message: billed() };
	const commit = head("a");
	const first = `audit-task-${commit}-r1`;
	const second = `${first}-evidence`;
	store.record({ ...scope, at, callId: first, sessionId: first, verdict: { decision: "hold", head: commit } });
	store.record({ ...scope, at: at + 1, callId: `${second}#0`, sessionId: second });
	store.record({
		...scope,
		at: at + 2,
		callId: second,
		sessionId: second,
		verdict: { decision: "pass", head: commit },
	});

	const task = store.taskSummary(scope.taskId);
	assert.deepEqual(task.rounds, [1]);
	assert.deepEqual(task.reworkRounds, []);
	assert.equal(task.firstReview?.decision, "hold");
	assert.equal(task.firstReview?.totals.cost.billed, 0.31);
	assert.equal(task.reReviews.length, 1);
	assert.equal(task.reReviews[0].decision, "pass");
	assert.equal(task.reReviews[0].head, commit);
	assert.equal(task.reReviews[0].calls, 2);
	assert.equal(task.reReviews[0].totals.cost.billed, 0.62);
	assert.deepEqual(task.decisions, { hold: 1, pass: 1, revise: 0, unknown: 0 });
	const line = store.projectSummary(scope.projectId, monthKey(at)).tasks[0];
	assert.equal(line.reviews, 2);
	assert.deepEqual(line.decisions, task.decisions);
	assert.deepEqual(line.totals, task.totals);
	assert.equal(line.totals.cost.billed, 0.93);
});

test("重启后记录与预算仍在，重放不重复计账", () => {
	const file = ledgerFile();
	const before = new UsageStore(file);
	before.setTaskBudget("task-3", 1, "block");
	before.record(executor("r#0", "task-3", 1, { message: billed() }));
	before.close();

	const after = new UsageStore(file);
	try {
		assert.equal(after.calls({ taskId: "task-3" }).length, 1);
		const replay = after.record(executor("r#0", "task-3", 1, { message: billed() }));
		assert.equal(replay.recorded, false);
		assert.equal(after.calls({ taskId: "task-3" }).length, 1);
		const state = after.budgetState("task", "task-3");
		assert.equal(state?.limit, 1);
		assert.equal(state?.spent, 0.31);
	} finally {
		after.close();
	}
});

test("两个连接并发写同一调用只留一行", () => {
	const file = ledgerFile();
	const first = new UsageStore(file);
	const second = new UsageStore(file);
	try {
		const input = executor("p#0", "task-4", 1, { message: billed() });
		assert.equal(first.record(input).recorded, true);
		assert.equal(second.record(input).recorded, false);
		assert.equal(second.calls({ taskId: "task-4" }).length, 1);
	} finally {
		first.close();
		second.close();
	}
});

test("任务与项目月度预算：超支按策略处理，暂停跨重启保留", () => {
	const file = ledgerFile();
	const december = monthRange("2026-12");
	const january = monthRange("2027-01");
	assert.ok(december);
	assert.ok(january);
	const at = december.from + 1000;
	const next = january.from + 1000;
	const scope = { projectId: "proj-1", taskId: "task-5", at };
	const store = new UsageStore(file);
	try {
		store.setTaskBudget("task-5", 0.5, "block");
		store.setProjectBudget("proj-1", 1, "notify");

		// 尚未花费时放行。带预估费用时按剩余额度判断，供自动选型使用。
		assert.equal(store.check(scope).allowed, true);
		assert.equal(store.check({ ...scope, estimate: 0.4 }).allowed, true);
		const tooBig = store.check({ ...scope, estimate: 0.9 });
		assert.equal(tooBig.allowed, false);
		assert.equal(tooBig.reason, "task-budget");
		assert.equal(tooBig.needsOwner, true);

		store.record(executor("t#0", "task-5", 1, { projectId: "proj-1", at, message: billed() }));
		store.record(executor("t#1", "task-5", 2, { projectId: "proj-1", at, message: billed() }));
		const blocked = store.check(scope);
		assert.equal(blocked.allowed, false);
		assert.equal(blocked.reason, "task-budget");
		assert.equal(blocked.task?.spent, 0.62);
		assert.equal(blocked.task?.remaining, 0);

		// 项目预算未超支，单看项目放行。
		const projectOnly = store.check({ projectId: "proj-1", at });
		assert.equal(projectOnly.allowed, true);
		assert.equal(projectOnly.overspent, false);
		assert.equal(projectOnly.needsOwner, false);

		const gated = store.gate(scope);
		assert.equal(gated.allowed, false);
		assert.equal(gated.holds.length, 1);
		assert.equal(gated.holds[0].scope, "task");
	} finally {
		store.close();
	}

	const reopened = new UsageStore(file);
	try {
		const held = reopened.check(scope);
		assert.equal(held.allowed, false);
		assert.equal(held.reason, "held");
		assert.equal(held.needsOwner, true);

		// 站长决定后由统筹组放行。放行后仍超支的，按预算重新判定。
		reopened.release("task", "task-5");
		assert.equal(reopened.check(scope).reason, "task-budget");

		// 月度预算按自然月重置。
		assert.equal(reopened.check({ projectId: "proj-1", at: next }).allowed, true);
	} finally {
		reopened.close();
	}
});

test("无法核对费用时，block 策略拒绝新的调用", () => {
	const store = new UsageStore(ledgerFile());
	try {
		store.setProjectBudget("proj-2", 5, "block");
		store.record({
			callId: "u#0",
			role: "executor",
			projectId: "proj-2",
			taskId: "task-6",
			round: 1,
			missing: "no-usage",
		});
		const result = store.check({ projectId: "proj-2", taskId: "task-6" });
		assert.equal(result.allowed, false);
		assert.equal(result.reason, "unknown-cost");
		assert.equal(result.needsOwner, true);
	} finally {
		store.close();
	}
});

test("定价依据四分：供应商确认 0、有据估算 0、已知免费和无定价的占位 0", () => {
	const store = new UsageStore(ledgerFile());
	try {
		const zero = { ...tokens, cost: { ...catalog, total: 0 } };
		const zeroMessage = message({ usage: zero });
		const confirmedCost = { ...catalog, total: 0, totalFromProvider: true };
		const confirmedMessage = message({ usage: { ...tokens, cost: confirmedCost } });
		const confirmed = store.record(executor("z#0", "task-9", 1, { message: confirmedMessage }));
		assert.equal(confirmed.call.basis, "provider");
		assert.equal(confirmed.call.pricing, "provider");
		assert.equal(confirmed.call.costTotal, 0);

		const priced = store.record(executor("z#1", "task-9", 1, { message: zeroMessage, pricing: "priced" }));
		assert.equal(priced.call.basis, "catalog");
		assert.equal(priced.call.pricing, "priced");

		const free = store.record(executor("z#2", "task-9", 1, { message: zeroMessage, pricing: "free" }));
		assert.equal(free.call.basis, "catalog");
		assert.equal(free.call.pricing, "free");

		// pi-ai 不区分占位 0 和免费 0。调用方不声明依据时必须记未知。
		const placeholder = store.record(executor("z#3", "task-9", 1, { message: zeroMessage }));
		assert.equal(placeholder.call.basis, "unknown");
		assert.equal(placeholder.call.pricing, "unknown");

		const declared = store.record(executor("z#4", "task-9", 1, { pricing: "unknown" }));
		assert.equal(declared.call.basis, "unknown");
		assert.equal(declared.call.pricing, "unknown");

		// 非零金额只可能来自价目，未声明也按有据估算。
		const derived = store.record(executor("z#5", "task-9", 1));
		assert.equal(derived.call.basis, "catalog");
		assert.equal(derived.call.pricing, "priced");

		const summary = store.taskSummary("task-9");
		assert.equal(summary.totals.cost.billed, 0);
		assert.equal(summary.totals.cost.estimated, 0.31);
		assert.equal(summary.totals.cost.unknownCalls, 2);
		assert.deepEqual(summary.totals.pricing, { provider: 1, priced: 2, free: 1, unknown: 2 });

		// 同一调用身份改定价依据必须报错，不能把未知悄悄改成免费。
		const conflict = () => store.record(executor("z#3", "task-9", 1, { message: zeroMessage, pricing: "free" }));
		assert.throws(conflict);
	} finally {
		store.close();
	}
});

test("占位 0 不能当免费绕过预算", () => {
	const store = new UsageStore(ledgerFile());
	try {
		store.setTaskBudget("task-10", 10, "block");
		const zero = { ...tokens, cost: { ...catalog, total: 0 } };
		store.record(executor("b#0", "task-10", 1, { message: message({ usage: zero }) }));
		const blocked = store.check({ taskId: "task-10" });
		assert.equal(blocked.allowed, false);
		assert.equal(blocked.reason, "unknown-cost");
		assert.equal(blocked.task?.spent, 0);
		assert.equal(blocked.task?.unknownCalls, 1);

		// 之后声明为已知免费的调用不产生未知，但已有的未知不会被抹掉。
		store.record(executor("b#1", "task-10", 1, { message: message({ usage: zero }), pricing: "free" }));
		const after = store.check({ taskId: "task-10" });
		assert.equal(after.task?.unknownCalls, 1);
		assert.equal(after.reason, "unknown-cost");
	} finally {
		store.close();
	}
});

test("早期建表缺 pricing 列时补列，旧行按未知处理", () => {
	const file = ledgerFile();
	const first = new UsageStore(file);
	first.record(executor("m#0", "task-11", 1, { message: billed() }));
	first.db.exec('ALTER TABLE usage_calls DROP COLUMN "pricing"');
	first.close();

	const second = new UsageStore(file);
	try {
		const old = second.calls({ taskId: "task-11" })[0];
		assert.equal(old.pricing, "unknown");
		assert.equal(old.basis, "provider");
		const fresh = second.record(executor("m#1", "task-11", 1, { message: billed() }));
		assert.equal(fresh.recorded, true);
		assert.equal(fresh.call.pricing, "provider");
	} finally {
		second.close();
	}
});

test("不保存消息正文、提示词与自由文本", () => {
	const store = new UsageStore(ledgerFile());
	try {
		const secret = "站长私人内容 sk-abcdefghijklmnop";
		const tainted = message({ content: [{ type: "text", text: secret }], errorMessage: secret });
		store.record({ callId: "s#0", role: "main", message: tainted });
		const rows = store.db.prepare("SELECT * FROM usage_calls").all() as Record<string, unknown>[];
		assert.equal(rows.length, 1);
		assert.equal(JSON.stringify(rows).includes(secret), false);
		assert.equal(Object.keys(rows[0]).includes("content"), false);

		// 身份字段只接受标识字符，正文进不来。
		assert.throws(() => store.record({ callId: "这是一段正文", role: "main", message: message() }));
		const spaced = message({ model: "带 空格的模型名" });
		assert.throws(() => store.record({ callId: "s#1", role: "main", message: spaced }));
		assert.throws(() => store.record({ callId: "s#2", role: "main" }));
	} finally {
		store.close();
	}
});

test("常规无人值守事件不产生模型开销", () => {
	const store = new UsageStore(ledgerFile());
	try {
		const summary = store.projectSummary("proj-3", "2026-12");
		assert.equal(summary.totals.calls, 0);
		assert.equal(summary.totals.cost.billed, 0);
		assert.equal(summary.totals.cost.estimated, 0);
		assert.equal(summary.tasks.length, 0);
		const row = store.db.prepare("SELECT COUNT(*) AS n FROM usage_calls").get() as Record<string, unknown>;
		assert.equal(row.n, 0);
	} finally {
		store.close();
	}
});

test("本机只读查询入口可运行", () => {
	const file = ledgerFile();
	const store = new UsageStore(file);
	try {
		store.record(executor("q#0", "task-7", 1, { projectId: "proj-4", message: billed() }));
	} finally {
		store.close();
	}
	const parsed = JSON.parse(main([file, "task", "task-7"])) as { taskId: string; totals: { calls: number } };
	assert.equal(parsed.taskId, "task-7");
	assert.equal(parsed.totals.calls, 1);
	assert.match(main([]), /用法/);

	const cli = fileURLToPath(new URL("./usage-cli.ts", import.meta.url));
	const child = spawnSync(process.execPath, [cli, file, "holds"], { encoding: "utf8", windowsHide: true });
	assert.equal(child.status, 0, child.stderr);
	assert.deepEqual(JSON.parse(child.stdout), []);
});

test("真实 pi-ai AssistantMessage 可直接作为用量来源", () => {
	const real: AssistantMessage = fauxAssistantMessage("已完成");
	const source: UsageSource = real;
	const store = new UsageStore(ledgerFile());
	try {
		const result = store.record(executor("real#0", "task-8", 1, { message: source }));
		assert.equal(result.recorded, true);
		assert.equal(result.call.provider, real.provider);
		assert.equal(result.call.model, real.model);
		assert.equal(typeof result.call.totalTokens, "number");
		// faux 的 usage 全零且没有 totalFromProvider，不声明依据就记未知。
		assert.equal(result.call.basis, "unknown");
		assert.equal(result.call.pricing, "unknown");
	} finally {
		store.close();
	}
});

test("原子预留在两个连接间共享，重启、取消和过期不会重复占款", (t) => {
	const file = ledgerFile(),
		a = new UsageStore(file),
		b = new UsageStore(file);
	t.after(() => {
		a.close();
		b.close();
	});
	const at = Date.now(),
		scope = { projectId: "p", taskId: "a", at };
	a.setProjectBudget("p", 1);
	a.setTaskBudget("a", 0.8);
	const request = { ...scope, quoteId: "q", estimate: 0.8, ttlMs: 100 };
	const q = a.quote(request);
	assert.equal(q.state, "held");
	assert.equal(q.reserved, 0.8);
	assert.equal(q.duplicate, false);
	assert.deepEqual(b.quote(request), { ...q, duplicate: true });
	for (const patch of [
		{ estimate: 0.7 },
		{ taskId: "b" },
		{ projectId: "other" },
		{ ttlMs: 1 },
		{ pricing: "unknown" as const },
	])
		assert.throws(() => b.quote({ ...request, ...patch }), /冲突/);
	assert.equal(b.check(scope).task?.reserved, 0.8);
	assert.equal(b.quote({ ...scope, taskId: "b", quoteId: "second", estimate: 0.21 }).reason, "project-budget");
	assert.equal(b.quote({ ...scope, quoteId: "third", estimate: 0.01 }).reason, "task-budget");
	assert.equal(b.holds().length, 0);
	assert.equal(a.db.prepare("SELECT count(*) AS n FROM usage_quotes").get()?.n, 1);
	const c = new UsageStore(file);
	try {
		assert.equal(c.check(scope).task?.remaining, 0);
		assert.equal(c.quote({ ...request, at: at + 100 }).state, "expired");
	} finally {
		c.close();
	}
	assert.equal(b.check({ ...scope, at: at + 100 }).task?.reserved, 0);
	const next = { ...request, at: at + 101, quoteId: "second" };
	assert.equal(b.quote(next).allowed, true);
	b.cancel("second");
	a.cancel("second");
	assert.equal(a.quote(next).state, "cancelled");
	assert.equal(a.check({ ...scope, at: next.at }).task?.reserved, 0);
	assert.throws(() => a.settle("second", executor("c", "a", 1, scope)), /取消/);
	assert.throws(() => a.settle("unknown", executor("c", "a", 1, scope)), /不存在/);
	assert.equal(a.settle("q", executor("c", "a", 1, scope)).recorded, true);
	assert.equal(a.quote({ ...request, at: next.at }).state, "settled");
});

test("并行写入只允许一个候选占用最后余额", async (t) => {
	const file = ledgerFile(),
		store = new UsageStore(file);
	t.after(() => store.close());
	store.setProjectBudget("p", 1);
	const signal = new SharedArrayBuffer(4);
	const source = `import {parentPort,workerData} from 'node:worker_threads';
 import {UsageStore} from '${new URL("./usage.ts", import.meta.url).href}';
 const store=new UsageStore(workerData.file);
 const flag=new Int32Array(workerData.signal);
 parentPort.postMessage('ready');
 if(Atomics.wait(flag,0,0,10000)==='timed-out')throw Error('timeout');
 const q=store.quote({projectId:'p',taskId:workerData.id,quoteId:workerData.id,estimate:1});
 store.close();parentPort.postMessage(q.state);`;
	let ready = 0;
	const run = (id: string) =>
		new Promise<string>((resolve, reject) => {
			const worker = new Worker(new URL(`data:text/javascript,${encodeURIComponent(source)}`), {
				workerData: { id, file, signal },
			});
			t.after(async () => {
				await worker.terminate();
			});
			worker.on("error", reject);
			worker.on("message", (value) => {
				if (value !== "ready") {
					resolve(value);
					return;
				}
				if (++ready === 2) {
					const flag = new Int32Array(signal);
					Atomics.store(flag, 0, 1);
					Atomics.notify(flag, 0);
				}
			});
		});
	assert.deepEqual((await Promise.all([run("a"), run("b")])).sort(), ["denied", "held"]);
	assert.equal(store.check({ projectId: "p" }).project?.reserved, 1);
});

test("无报价和余额用尽不放行，任务与项目分别暂停，旧预留取消后可继续", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const scope = { projectId: "p:2026-11", taskId: "a", at: Date.now() };
	store.setProjectBudget(scope.projectId, 1);
	store.setTaskBudget("a", 2);
	for (const facts of [
		{},
		{ estimate: null },
		{ estimate: 0 },
		{ estimate: 0, pricing: "priced" as const },
		{ estimate: 1, pricing: "unknown" as const },
	]) {
		const denied = store.quote({ ...scope, quoteId: "absent", ...facts });
		assert.equal(denied.reason, "unknown-cost");
		assert.equal(denied.state, "denied");
	}
	assert.equal(store.check(scope).allowed, true);
	for (const facts of [{}, { estimate: null }, { estimate: 0 }, { estimate: 1, pricing: "unknown" as const }]) {
		const gate = store.gate({ ...scope, ...facts });
		assert.equal(gate.allowed, false);
		assert.equal(gate.reason, "unknown-cost");
	}
	assert.equal(store.gate({ ...scope, estimate: 0.1 }).allowed, true);
	assert.equal(store.gate({ ...scope, pricing: "free" }).allowed, true);
	assert.deepEqual(store.holds(), []);
	assert.equal(store.quote({ ...scope, quoteId: "free", pricing: "free" }).allowed, true);
	store.cancel("free");
	assert.equal(store.quote({ ...scope, quoteId: "all", estimate: 1 }).allowed, true);
	assert.equal(store.quote({ ...scope, quoteId: "zero", estimate: 0.00000001 }).allowed, false);
	store.cancel("all");
	assert.equal(store.check(scope).allowed, true);
	store.setTaskBudget("a", 0);
	assert.equal(store.gate(scope).reason, "task-budget");
	assert.deepEqual(
		store.holds().map((h) => h.key),
		["a"],
	);
	store.release("task", "a");
	store.clearBudget("task", "a");
	store.setProjectBudget(scope.projectId, 0);
	assert.equal(store.gate(scope).reason, "project-budget");
	assert.deepEqual(
		store.holds().map((h) => h.key),
		[`${scope.projectId}:${monthKey(scope.at)}`],
	);
	assert.equal(store.check({ taskId: "a" }).allowed, true);
});

test("结算与回执写入同一事务，重入不提交外层，暂停后保留工具和最终用量", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const at = Date.now(),
		scope = { projectId: "p", taskId: "a", at };
	store.setTaskBudget("a", 1);
	store.setProjectBudget("p", 1);
	const q = { ...scope, quoteId: "q", estimate: 0.6 };
	store.db.exec("BEGIN IMMEDIATE");
	store.quote(q);
	assert.equal(store.db.isTransaction, true);
	store.db.exec("ROLLBACK");
	assert.equal(store.quote(q).duplicate, false);
	const call = executor("turn#0", "a", 1, { ...scope, sessionId: "s", message: message({ stopReason: "toolUse" }) });
	for (const patch of [{ taskId: "b" }, { projectId: "p2" }])
		assert.throws(() => store.settle("q", { ...call, ...patch }), /归属/);
	store.db.exec("CREATE TRIGGER stop BEFORE INSERT ON usage_calls BEGIN SELECT RAISE(ABORT,'blocked'); END");
	assert.throws(() => store.settle("q", call), /blocked/);
	store.db.exec("DROP TRIGGER stop");
	assert.equal(store.quote(q).state, "held");
	assert.equal(store.calls().length, 0);
	store.hold("task", "a", "owner");
	assert.equal(store.settle("q", call).recorded, true);
	assert.equal(store.settle("q", call).recorded, false);
	store.cancel("q");
	assert.equal(store.quote(q).state, "settled");
	assert.throws(() => store.settle("q", { ...call, callId: "turn#1" }), /冲突/);
	assert.throws(() => store.settle("q", { ...call, round: 2 }), /冲突/);
	const last = executor("turn#1", "a", 1, { ...scope, sessionId: "s", message: billed() });
	assert.equal(store.record(last).recorded, true);
	assert.equal(store.record(last).recorded, false);
	const state = store.check(scope);
	assert.equal(state.reason, "held");
	assert.equal(state.task?.reserved, 0);
	assert.equal(state.project?.spent, 0.62);
	assert.equal(state.task?.spent, 0.62);
	assert.deepEqual(store.taskSummary("a").totals.cost, {
		estimated: 0.31,
		billed: 0.31,
		unknownCalls: 0,
		complete: true,
	});
	assert.equal(store.quote({ ...q, quoteId: "again" }).reason, "held");
});

test("本机命令设置、查询、清除预算并显式解除暂停，统筹无任务只计入项目", (t) => {
	const file = ledgerFile(),
		store = new UsageStore(file);
	t.after(() => store.close());
	const run = (...args: string[]) => JSON.parse(main([file, ...args]));
	const month = monthKey(Date.now()),
		key = `p:${month}`;
	assert.equal(run("set", "project", "p", "5").limit, 5);
	assert.equal(run("set", "project-month", key, "0.2", "notify").policy, "notify");
	assert.equal(run("set", "task", "a", "0", "record").limit, 0);
	assert.throws(() => run("set", "task", "a", "-1"));
	assert.throws(() => run("set", "task", "a", "1", "skip"));
	const q = store.quote({ projectId: "p", quoteId: "plan", estimate: 0.1 });
	assert.equal(q.allowed, true);
	assert.equal(q.task, null);
	assert.equal(run("project", "p").budget.reserved, 0.1);
	const call: CallInput = { projectId: "p", callId: "plan", role: "planner", at: Date.now(), message: billed() };
	store.settle("plan", call);
	store.settle("plan", call);
	const project = run("project", "p");
	assert.equal(project.byRole.planner.calls, 1);
	assert.equal(project.byPhase.dispatch.calls, 1);
	assert.deepEqual(project.tasks, []);
	assert.equal(run("notices").length, 1);
	assert.equal(run("notices")[0].key, key);
	assert.equal(run("notices")[0].spent, 0.31);
	assert.equal(run("clear", "project-month", key), null);
	assert.equal(run("budget", "p").project.limit, 5);
	run("set", "task", "a", "0");
	assert.equal(store.gate({ taskId: "a" }).allowed, false);
	run("clear", "task", "a");
	assert.equal(run("holds").length, 1);
	assert.deepEqual(run("release", "task", "a"), []);
	assert.throws(() => main([join(tmpdir(), "does-not-exist.sqlite"), "holds"]));
});

test("超过两万行的明细分页不截断任务、项目、审查结论或费用", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const at = Date.now();
	store.db
		.prepare(`WITH RECURSIVE seq(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM seq WHERE i<20000)
 INSERT INTO usage_calls(call_id,digest,started_at,role,phase,project_id,task_id,round,basis,pricing,cost_total)
 SELECT 'bulk'||i,'fixture',?,'executor','execute','p','a',1,'provider','provider',0.0000001 FROM seq`)
		.run(at);
	store.record({
		callId: "last",
		role: "reviewer",
		round: 2,
		at: at + 1,
		projectId: "p",
		taskId: "a",
		message: billed(),
		verdict: { decision: "pass", head: head("a") },
	});
	const task = store.taskSummary("a"),
		project = store.projectSummary("p", monthKey(at));
	assert.equal(task.totals.calls, 20001);
	assert.equal(task.decisions.pass, 1);
	assert.equal(project.totals.calls, 20001);
	assert.equal(project.tasks[0].decisions.pass, 1);
	assert.equal(task.totals.cost.billed, 0.312);
	assert.equal(project.totals.cost.billed, 0.312);
	store.setProjectBudget("p", 0.312);
	assert.equal(store.check({ projectId: "p", at }).allowed, false);
});

test("月末预留按项目月份分开，任务跨月累计，只有受影响的范围暂停", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const first = monthRange("2026-12");
	assert.ok(first);
	const scope = { projectId: "p", taskId: "t" };
	store.setTaskBudget("t", 2);
	store.setProjectBudget("p", 1);
	store.setProjectMonthBudget("p", "2026-12", 0.5);
	const req = { ...scope, at: first.to - 10, quoteId: "q", estimate: 0.5, ttlMs: 50 };
	assert.equal(store.quote(req).allowed, true);
	const jan = store.check({ ...scope, at: first.to });
	assert.equal(jan.project?.remaining, 1);
	assert.equal(jan.task?.remaining, 1.5);
	assert.equal(store.check({ ...scope, at: first.to + 40 }).task?.remaining, 2);
	store.settle("q", { ...scope, role: "reviewer", at: req.at, callId: "r", missing: "no-entry" });
	store.gate({ ...scope, at: first.to, estimate: 0.01 });
	assert.deepEqual(
		store.holds().map((h) => [h.scope, h.key, h.reason]),
		[["task", "t", "unknown-cost"]],
	);
	assert.equal(store.check({ projectId: "p", at: first.to }).allowed, true);
	assert.equal(store.check({ projectId: "p", at: req.at }).reason, "unknown-cost");
});

test("已记账的回执与预留冲突时回滚，跨预留复用同一调用不会释放另一笔额度", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const scope = { projectId: "p", taskId: "a", at: Date.now() };
	store.setProjectBudget("p", 2);
	const request = { ...scope, estimate: 0.2 };
	store.quote({ ...request, quoteId: "q1" });
	store.quote({ ...request, quoteId: "q2" });
	const call = executor("first", "a", 1, scope);
	store.record(call);
	assert.throws(() => store.settle("q1", { ...call, round: 2 }), /冲突/);
	assert.equal(store.check(scope).project?.reserved, 0.4);
	assert.equal(store.settle("q1", call).recorded, false);
	assert.throws(() => store.settle("q2", call));
	assert.equal(store.check(scope).project?.reserved, 0.2);
	assert.equal(store.calls().length, 1);
});

test("旧库查询不迁移，错误路径、无关数据库和错误参数不会创建用量表", () => {
	const file = ledgerFile();
	assert.throws(() => main([file, "holds"]));
	assert.equal(existsSync(file), false);
	const db = new DatabaseSync(file);
	try {
		db.exec("CREATE TABLE other(id INTEGER)");
		assert.throws(() => main([file, "set", "project", "p", "5"]), /无法识别/);
		assert.equal(db.prepare("SELECT 1 FROM sqlite_schema WHERE name LIKE 'usage_%'").get(), undefined);
		db.exec("CREATE TABLE book(id INTEGER PRIMARY KEY,data TEXT NOT NULL)");
		assert.throws(() => main([file, "release", "project", "p"]));
		assert.equal(db.prepare("SELECT 1 FROM sqlite_schema WHERE name LIKE 'usage_%'").get(), undefined);
		main([file, "set", "task", "t", "5"]);
		db.exec("DROP TABLE usage_quotes; DROP TABLE usage_notices");
		assert.deepEqual(JSON.parse(main([file, "notices"])), []);
		const budget = JSON.parse(main([file, "budget", "p", monthKey(Date.now()), "t"]));
		assert.equal(budget.task.limit, 5);
		assert.equal(budget.task.reserved, 0);
		assert.equal(db.prepare("SELECT 1 FROM sqlite_schema WHERE name='usage_quotes'").get(), undefined);
	} finally {
		db.close();
	}
});

test("选型前检查余额，逐次报价，重放工具回执不会结算下一轮预留", (t) => {
	const store = new UsageStore(ledgerFile());
	t.after(() => store.close());
	const scope = { projectId: "p", taskId: "a" };
	store.setTaskBudget("a", 1);
	assert.equal(store.check(scope).allowed, true);
	const first = { ...scope, quoteId: "native:s:1:after:0", estimate: 1, pricing: "priced" as const };
	assert.equal(store.quote({ ...first, estimate: undefined, pricing: "unknown" }).state, "denied");
	assert.equal(store.quote(first).state, "held");
	assert.equal(store.check(scope).allowed, false);
	assert.equal(store.holds().length, 0);
	const tool = executor("native:s#1", "a", 1, {
		...scope,
		sessionId: "s",
		message: message({ timestamp: Date.now(), stopReason: "toolUse" }),
	});
	store.settle(first.quoteId, tool);
	const second = { ...first, quoteId: "native:s:1:after:1", estimate: 0.69 };
	assert.equal(store.check(scope).allowed, true);
	assert.equal(store.quote(second).state, "held");
	assert.equal(store.record(tool).recorded, false);
	assert.equal(store.check(scope).task?.reserved, 0.69);
	store.hold("task", "a", "owner");
	const answer = executor("native:s#2", "a", 1, {
		...scope,
		sessionId: "s",
		message: message({ timestamp: Date.now() }),
	});
	store.settle(second.quoteId, answer);
	assert.equal(store.settle(second.quoteId, answer).recorded, false);
	assert.equal(store.taskSummary("a").totals.calls, 2);
	assert.equal(store.check(scope).task?.remaining, 0.38);
	assert.equal(store.holds()[0].reason, "owner");
});

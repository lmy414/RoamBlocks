// 本地问题「Mio 执行会话、原地返工与项目暂停」。node --test plugins/roamblocks-home/task-wire.test.ts
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/plugins/roamblocks-home/task-rooms.ts#L114-L177
// 复用独占创建回执。旧版 recover 遇到记录和意图同时缺失会新建会话，现在只核对原回执。
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { checkedExecutorModel, executorCharge, executorScope, originalRoom } from "./task-wire.ts";

test("recovery only returns the original single, correctly named, matching receipt", (t) => {
	const dir = realpathSync(mkdtempSync(join(tmpdir(), "mio-receipt-")));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const job = {
		owner: "owner",
		project: randomUUID(),
		bot: randomUUID(),
		task: randomUUID(),
		worker: randomUUID(),
		issue: 1,
		folder: dir,
		automated: true,
		round: 1,
	};
	const retry = { ...job, op: "recover" as const, round: 2 };
	assert.equal(originalRoom(dir, { ...job, op: "create" }), undefined);
	assert.throws(() => originalRoom(dir, retry));
	assert.throws(() => originalRoom(dir, { ...retry, op: "create" }));
	writeFileSync(join(dir, job.worker + ".creating"), job.task);
	assert.throws(() => originalRoom(dir, { ...job, op: "create" }));
	const session = randomUUID();
	const file = join(dir, session + ".json");
	const receipt = { ...job, session };
	writeFileSync(file, JSON.stringify(receipt));
	assert.equal(originalRoom(dir, retry), session);
	for (const key of ["worker", "task", "project", "bot", "owner", "folder", "session"]) {
		writeFileSync(file, JSON.stringify({ ...receipt, [key]: randomUUID() }));
		assert.throws(() => originalRoom(dir, retry));
	}
	writeFileSync(file, JSON.stringify(receipt));
	writeFileSync(join(dir, randomUUID() + ".json"), JSON.stringify(receipt));
	assert.throws(() => originalRoom(dir, retry));
});

test("model selection pins the offered provider identity before budget approval", () => {
	const offered = { provider: "one", name: "local", models: [{ model: "model-a", reasoning: true }] };
	const choice = { provider: "one", model: "model-a", thinking: "high" as const };
	const pinned = checkedExecutorModel(choice, [offered]);
	assert.deepEqual(pinned, { ...choice, provider: "local", providerId: "one" });
	assert(Object.isFrozen(pinned));
	assert.throws(() => checkedExecutorModel(pinned, [{ ...offered, provider: "another" }]));
	assert.throws(() => checkedExecutorModel(pinned, [offered, { ...offered, provider: "two" }]));
	assert.throws(() => checkedExecutorModel(choice, []));
	const noReasoning = { ...offered, models: [{ model: "model-a", reasoning: false }] };
	assert.throws(() => checkedExecutorModel(choice, [noReasoning]));
});

test("missing prices never turn a model call into a free call", () => {
	for (const total of [0, Number.NaN, -1, Infinity]) {
		assert.deepEqual(executorCharge({ total }), { kind: "unknown" });
	}
	assert.deepEqual(executorCharge(), { kind: "unknown" });
	assert.deepEqual(executorCharge({ total: 0, totalFromProvider: false }), { kind: "unknown" });
	assert.deepEqual(executorCharge({ total: 0, totalFromProvider: true }), { kind: "actual", amount: 0 });
	assert.deepEqual(executorCharge({ total: 3 }), { kind: "estimate", amount: 3 });
	assert.deepEqual(executorCharge({ total: 4, totalFromProvider: true }), { kind: "actual", amount: 4 });
});

test("model policy and metering identify the same executor and exclude the checkout path", () => {
	const binding = {
		owner: "owner",
		task: randomUUID(),
		project: randomUUID(),
		bot: randomUUID(),
		worker: randomUUID(),
		session: randomUUID(),
		round: 1,
		folder: "private",
		issue: 1,
		automated: true,
	};
	const scope = executorScope(binding, binding.session, 2);
	assert(Object.isFrozen(scope));
	assert.deepEqual(scope, {
		role: "executor",
		owner: binding.owner,
		projectId: binding.project,
		botId: binding.bot,
		task: binding.task,
		worker: binding.worker,
		session: binding.session,
		round: 2,
	});
	assert.throws(() => executorScope(binding, randomUUID(), 2));
	assert.throws(() => executorScope({ ...binding, round: 2 }, binding.session, 1));
});

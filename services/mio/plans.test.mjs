import assert from "node:assert/strict";
import test from "node:test";
import { fixture, until } from "./fixture.mjs";

test("主聊与专题默认隔离，确认共享后只召回名单内的记忆", async (t) => {
	const jobs = [];
	const runtime = {
		status: () => ({ available: true }),
		models: () => [],
		async run(job, ctx) {
			jobs.push(job);
			ctx.emit({ type: "bound", nativeSessionId: `pi-${job.sessionId}` });
			return { text: "收到" };
		},
		close() {},
	};
	const { call, read } = await fixture(t, { runtime });
	const sessionId = "main";
	const topic = await call("session.topic", { title: "出行" });
	const memory = await call("memory.add", {
		sessionId,
		title: "偏好",
		text: "阅读",
		source: null,
		confirm: false,
	});
	const send = async (sessionId) => {
		const m = await call("message.send", { sessionId, text: "推荐" });
		await until(
			() => read("message.get", { sessionId, id: m.id }),
			(v) => v.state === "completed",
		);
		return jobs.at(-1).memories;
	};
	assert.deepEqual(await send(sessionId), []);
	const active = await call("memory.change", { id: memory.id, revision: 1, state: "active" });
	assert.deepEqual(await send(topic.id), []);
	assert.equal((await send(sessionId))[0].text, "阅读");
	const shared = await call("memory.change", {
		id: memory.id,
		revision: active.revision,
		shares: [topic.id],
	});
	assert.equal((await send(topic.id))[0].id, memory.id);
	assert.equal((await read("memory.history", { id: memory.id })).items.length, 3);
	await call("memory.forget", { id: memory.id, revision: shared.revision });
	assert.deepEqual(await send(topic.id), []);
	await read("memory.history", { id: memory.id }, undefined, "NOT_FOUND");
});
test("当次提前和长期修改独立，离线提醒在重启后只触发一次", async (t) => {
	let now = Date.now();
	const { call, read, restart } = await fixture(t, { clock: () => now });
	const at = now + 120000;
	const base = { text: "周报", at, intervalMs: 604800000, action: "reminder" };
	const p = await call("plan.create", { ...base, sessionId: "main" });
	await call("plan.once", { id: p.id, revision: 1, at: now + 1000 });
	now += 2000;
	const get = () => read("plan.get", { id: p.id });
	const after = await until(get, (x) => x.lastRun);
	assert.equal(after.nextAt, at + base.intervalMs);
	await restart();
	const runs = () => read("plan.runs", { id: p.id });
	assert.equal((await runs()).items.length, 1);
	const changed = await call("plan.edit", {
		...base,
		id: p.id,
		revision: after.revision,
		at: now + 1000,
		intervalMs: null,
	});
	assert.equal(changed.override, null);
	await call("plan.state", { id: p.id, revision: changed.revision, state: "paused" });
	now += 3000;
	await restart();
	assert.equal((await runs()).items.length, 1);
	const resume = await get();
	await call("plan.state", { id: p.id, revision: resume.revision, state: "active" });
	await until(get, (x) => x.state === "done");
	await restart();
	assert.equal((await runs()).items.length, 2);
	assert.equal((await read("message.list", { sessionId: "main" })).items.length, 2);
});
test("计划到点运行并回传到原专题", async (t) => {
	let now = Date.now();
	const runtime = {
		status: () => ({ available: true }),
		models: () => [],
		async run(job, ctx) {
			assert.equal(job.kind, "plan");
			ctx.emit({ type: "bound", nativeSessionId: `pi-${job.sessionId}` });
			return { text: "已完成" };
		},
		close() {},
	};
	const { call, read, restart } = await fixture(t, { clock: () => now, runtime });
	const session = await call("session.topic", { title: "工作" });
	const p = await call("plan.create", {
		sessionId: session.id,
		at: now + 1000,
		action: "agent",
		text: "整理",
		intervalMs: null,
	});
	now += 2000;
	const runs = () => read("plan.runs", { id: p.id });
	const result = await until(runs, (r) => r.items[0]?.state === "completed");
	assert.equal(result.items[0].result, "已完成");
	await restart();
	assert.equal((await read("message.list", { sessionId: session.id })).items.length, 2);
	assert.equal((await read("message.list", { sessionId: "main" })).items.length, 0);
});

test("取消已到点的离线计划，回传和消息停止状态一致", async (t) => {
	let now = Date.now();
	const { call, read, restart } = await fixture(t, { clock: () => now });
	const plan = await call("plan.create", {
		sessionId: "main",
		at: now + 1000,
		intervalMs: null,
		action: "agent",
		text: "离线计划",
	});
	now += 2000;
	const get = () => read("plan.get", { id: plan.id });
	const due = await until(get, (p) => p.lastRun);
	await call("plan.state", { id: due.id, revision: due.revision, state: "cancelled" });
	await restart();
	const run = (await read("plan.runs", { id: plan.id })).items[0];
	assert.equal(run.state, "stopped");
	assert.equal((await read("message.get", { sessionId: "main", id: run.messageId })).state, "stopped");
});

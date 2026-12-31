import assert from "node:assert/strict";
import test from "node:test";

import { fixture, until } from "./fixture.mjs";

function adapter() {
	const calls = [];
	const recovered = [];
	const runtime = {
		status: () => ({ available: true }),
		models: () =>
			["a", "b", "c"].map((model, i) => ({
				provider: "local",
				model,
				thinking: ["off"],
				estimateMicros: 1000 + i,
			})),
		async run(job, ctx) {
			calls.push(job);
			const nativeSessionId = `pi-${job.sessionId}`;
			ctx.emit({
				type: "bound",
				nativeSessionId,
				...(job.kind === "execute" ? { branch: "work", tree: "isolated" } : {}),
			});
			ctx.emit({ type: "delta", text: "处理中" });
			const usage = {
				type: "usage",
				id: "1",
				provider: "local",
				model: job.model?.model ?? "a",
				input: 100,
				output: 10,
				durationMs: 2,
				basis: "provider",
				costMicros: 1000,
			};
			ctx.emit(usage);
			ctx.emit(usage);
			if (job.kind === "review")
				return { text: "已复核", head: job.head, verdict: job.round === 1 ? "revise" : "pass" };
			if (job.kind === "execute")
				return { text: "修复", head: String(job.round).repeat(40), evidence: `检查 ${job.round}` };
			return { text: "答复" };
		},
		async recover(job, ctx) {
			ctx.emit({ type: "bound", nativeSessionId: job.nativeSessionId });
			recovered.push(job);
			return { text: "找回原回复" };
		},
		async stop() {},
		async close() {},
	};
	return { runtime, calls, recovered };
}
const project = {
	name: "仓库",
	botName: "工程",
	permissions: ["execute", "write", "review"],
	loops: { development: true, collection: false, improvement: true },
};
const assign = { originId: "main", title: "修复", text: "处理缺陷", criteria: "测试通过", write: true };
const ref = ({ id, revision }) => ({ id, revision });
test("从主聊交办到返工复审，原执行会话、分支和目录稳定", async (t) => {
	const { runtime, calls } = adapter();
	const { call, read, root } = await fixture(t, { runtime });
	const p = await call("project.create", { ...project, roots: [root] });
	const first = await call("task.assign", assign, p.id, "assign");
	assert.deepEqual(await call("task.assign", assign, p.id, "assign"), first);
	const get = () => read("task.get", { id: first.id }, p.id);
	const next = (state) => until(get, (v) => v.state === state);
	const review = await next("reviewReady");
	await call("task.accept", { ...ref(review), evidence: "未审" }, p.id, "early", "CONFLICT");
	await call("task.review", ref(review), p.id);
	const rework = await next("rework");
	await call("task.rework", { ...ref(rework), text: "补回归" }, p.id);
	const second = await next("reviewReady");
	assert.equal(second.round, 2);
	await call("task.review", ref(second), p.id);
	const accepted = await next("acceptance");
	const closed = await call("task.accept", { ...ref(accepted), evidence: "已复测" }, p.id);
	assert.equal(closed.state, "closed");
	assert.equal(calls.length, 4);
	assert.equal(calls[2].nativeSessionId, calls[0].nativeSessionId);
	assert.equal(calls[2].sessionId, calls[0].sessionId);
	assert.equal(calls[2].head, calls[1].head);
	assert.notEqual(calls[1].sessionId, calls[0].sessionId);
	assert.equal(calls[1].grant.write, false);
	assert.equal(calls[3].evidence, "检查 2");
	assert.notEqual(calls[3].sessionId, calls[1].sessionId);
	assert.equal(calls[3].nativeSessionId, `pi-${calls[3].sessionId}`);
	assert.deepEqual(calls[3].history, []);
	assert.deepEqual(calls[3].memories, []);
	assert.equal(calls[3].tree, "isolated");
	assert.equal(calls[3].branch, "work");
	assert.equal(calls[3].head, "2".repeat(40));
	const main = (await read("session.list", {}, p.id)).items.find((s) => s.role === "main");
	for (const sessionId of ["main", main.id])
		assert.deepEqual((await read("task.board", { sessionId })).items[0], closed);
	assert.equal((await read("usage.list", { taskId: first.id }, p.id)).items.length, 4);
	const totals = await read("usage.summary", { taskId: first.id }, p.id);
	assert.equal(totals.cost.billed, 0.004);
	assert.equal(totals.revisionRequests, 1);
	assert.equal(totals.reviews, 2);
	assert.deepEqual(totals.reworkRounds, [2]);
	assert.equal((await read("task.list", { originId: "main" }, p.id)).items.length, 1);
	const steps = await read("task.steps", { id: first.id }, p.id);
	assert.equal(steps.items.filter((s) => s.verdict === "revise").length, 1);
	const reopened = await call("task.reopen", { ...ref(closed), text: "继续" }, p.id);
	assert.equal(reopened.round, 3);
	assert.equal(reopened.sessionId, closed.sessionId);
});
test("模型覆盖及超额阻塞，释放后按实际费用结算", async (t) => {
	const { runtime, calls } = adapter();
	const { call, read } = await fixture(t, { runtime });
	const p = await call("project.create", project);
	const sessionId = (await read("session.list", {}, p.id)).items[0].id;
	const set = (model, pid, sessionId = null, revision = 0) =>
		call(
			"model.set",
			{ role: "main", sessionId, model: model ? { provider: "local", model } : null, revision },
			pid,
		);
	await set("a");
	await set("b", p.id);
	await set("c", p.id, sessionId);
	const effective = () => read("model.effective", { sessionId }, p.id);
	assert.equal((await effective()).source, "session");
	await set(null, p.id, sessionId, 1);
	assert.equal((await effective()).model.model, "b");
	const config = { taskId: null, policy: "block", limitMicros: 500, threshold: 50, revision: 0 };
	await call("budget.set", config, p.id);
	const m = await call("message.send", { sessionId, text: "聊天" }, p.id);
	const get = () => read("message.get", { sessionId, id: m.id }, p.id);
	await until(get, (v) => v.reason?.includes("预算"));
	assert.equal(calls.length, 0);
	await call("budget.set", { ...config, revision: 1, limitMicros: 2000 }, p.id);
	await call("budget.release", { taskId: null }, p.id);
	await until(get, (v) => v.state === "completed");
	assert.equal(calls[0].model.model, "b");
	const { state } = await read("budget.get", { taskId: null }, p.id);
	assert.equal(state.spent, 0.001);
	assert.equal(state.reserved, 0);
});
test("未知投递结果保留，重启只查原请求，附件和会话身份稳定", async (t) => {
	const { runtime, calls, recovered } = adapter();
	runtime.run = async (job, ctx) => {
		calls.push(job);
		ctx.emit({ type: "bound", nativeSessionId: "private" });
		throw Error("结果未知");
	};
	const { call, read, restart } = await fixture(t, { runtime });
	const sessionId = "main";
	const f = await call("attachment.put", { sessionId, name: "a.txt", mime: "text/plain", data: "YQ==" });
	const m = await call("message.send", { sessionId, text: "查收", attachments: [f.id] });
	const get = () => read("message.get", { id: m.id, sessionId });
	const unknown = await until(get, (v) => v.state === "uncertain");
	await restart();
	await call("message.recover", ref(unknown));
	await until(get, (v) => v.state === "completed");
	assert.equal(calls.length, 1);
	assert.equal(recovered[0].requestId, calls[0].requestId);
	assert.equal(recovered[0].nativeSessionId, "private");
	assert.deepEqual(recovered[0].attachments, []);
	assert.deepEqual(recovered[0].memories, []);
	assert.deepEqual(recovered[0].history, []);
	assert.equal(recovered[0].text, "");
	assert.equal((await read("message.list", { sessionId })).items.length, 2);
});

test("暂停隔离晚到回报，重启保留暂停，恢复用原会话", async (t) => {
	const { runtime, calls } = adapter();
	const run = runtime.run;
	let release;
	runtime.run = async (job, ctx) => {
		if (calls.length) return run(job, ctx);
		calls.push(job);
		ctx.emit({ type: "bound", nativeSessionId: "isolated" });
		await new Promise((resolve) => {
			release = resolve;
		});
		return { text: "迟到回复", evidence: "旧证据" };
	};
	const { call, read, restart } = await fixture(t, { runtime });
	const p = await call("project.create", project);
	const task = await call("task.assign", { ...assign, write: false }, p.id);
	const get = () => read("task.get", { id: task.id }, p.id);
	const current = await until(get, (v) => v.state === "running");
	await call("task.pause", ref(current), p.id);
	release();
	await until(get, (v) => v.paused && v.state === "queued");
	await restart();
	const paused = await get();
	assert.equal(paused.paused, true);
	assert.equal(calls.length, 1);
	assert.equal(paused.report, null);
	await call("task.resume", ref(paused), p.id);
	await until(get, (v) => v.state === "uncertain");
	assert.equal(calls[1].nativeSessionId, "isolated");
	assert.equal((await get()).report, null);
});
test("缺失费用不按零处理，未知报价受预算约束", async (t) => {
	const { runtime } = adapter();
	runtime.run = async (_job, ctx) => {
		ctx.emit({ type: "bound", nativeSessionId: "bound" });
		return { text: "完成" };
	};
	const { call, read } = await fixture(t, { runtime });
	const p = await call("project.create", project);
	const sessionId = (await read("session.list", {}, p.id)).items[0].id;
	const m = await call("message.send", { sessionId, text: "一" }, p.id);
	const get = (id) => read("message.get", { sessionId, id }, p.id);
	await until(
		() => get(m.id),
		(v) => v.state === "completed",
	);
	const charges = (await read("usage.list", {}, p.id)).items;
	assert.equal(charges[0].basis, "unknown");
	assert.equal(charges[0].costTotal, null);
	await call(
		"budget.set",
		{ taskId: null, limitMicros: 10000, threshold: 80, policy: "block", revision: 0 },
		p.id,
	);
	const next = await call("message.send", { sessionId, text: "二" }, p.id);
	await until(
		() => get(next.id),
		(v) => v.reason?.includes("预算"),
	);
	assert.equal((await get(next.id)).state, "queued");
});

test("未绑定的回复、迟到事件和伪造审查提交都不能改变账本", async (t) => {
	const { runtime } = adapter();
	let emit;
	runtime.run = async (job, ctx) => {
		emit = ctx.emit;
		if (job.text === "无绑定") return { text: "未经核实" };
		ctx.emit({
			type: "bound",
			nativeSessionId: `pi-${job.sessionId}`,
			...(job.kind === "execute" ? { branch: "branch", tree: "tree" } : {}),
		});
		if (job.kind === "execute") return { text: "已完成", head: "a".repeat(40), evidence: "测试" };
		if (job.kind === "review") return { text: "审查", head: "b".repeat(40), verdict: "pass" };
		return { text: "成功" };
	};
	const { call, read, root } = await fixture(t, { runtime });
	const sessionId = "main";
	const get = (id) => read("message.get", { id, sessionId });
	const msg = await call("message.send", { sessionId, text: "成功" });
	await until(
		() => get(msg.id),
		(m) => m.state === "completed",
	);
	assert.throws(
		() => emit({ type: "delta", text: "迟到" }),
		(e) => e.code === "CANCELLED",
	);
	const next = await call("message.send", { sessionId, text: "无绑定" });
	await until(
		() => get(next.id),
		(m) => m.state === "uncertain",
	);
	const p = await call("project.create", { ...project, roots: [root] });
	const task = await call("task.assign", assign, p.id);
	const getTask = () => read("task.get", { id: task.id }, p.id);
	const review = await until(getTask, (v) => v.state === "reviewReady");
	await call("task.review", ref(review), p.id);
	const blocked = await until(getTask, (v) => v.state === "uncertain");
	assert.equal(blocked.verdict, null);
});
test("离线编辑仅限未执行的任务，越权和旧版本拒绝修改", async (t) => {
	const { call, read } = await fixture(t);
	const p = await call("project.create", project);
	const m = await call("task.assign", { ...assign, write: false }, p.id);
	const params = { ...ref(m), title: "修订", text: "新要求", criteria: "复验" };
	await call("task.edit", params, p.id);
	await call("task.edit", params, p.id, "again", "CONFLICT");
	assert.equal((await read("task.get", { id: m.id }, p.id)).text, "新要求");
});

test("显式自动模式限次返工，独立复审后仍待站长验收", async (t) => {
	const { runtime, calls } = adapter();
	const { call, read, root } = await fixture(t, { runtime });
	const p = await call("project.create", {
		...project,
		roots: [root],
		reviewMode: "automatic",
		maxReworks: 1,
	});
	const first = await call("task.assign", assign, p.id);
	const get = () => read("task.get", { id: first.id }, p.id);
	const result = await until(get, (t) => t.state === "acceptance");
	assert.equal(result.round, 2);
	assert.equal(calls.length, 4);
	const q = await call("project.update", { revision: 1, changes: { maxReworks: 0 } }, p.id);
	const second = await call("task.assign", assign, q.id);
	const held = await until(
		() => read("task.get", { id: second.id }, q.id),
		(v) => v.state === "rework",
	);
	assert.equal(held.round, 1);
	assert.match(held.reason, /上限/);
});
test("运行时恢复自动接续积压，遗忘后原请求恢复不携带记忆正文", async (t) => {
	const { runtime, calls, recovered } = adapter();
	let online = false;
	runtime.status = () => ({ available: online });
	runtime.run = async (job, ctx) => {
		calls.push(job);
		ctx.emit({ type: "bound", nativeSessionId: "main-native" });
		throw Error("断线");
	};
	const { call, read, restart, dir } = await fixture(t, { runtime });
	const m = await call("memory.add", {
		sessionId: "main",
		title: "约定",
		text: "eraseAfterUse",
		source: null,
		confirm: true,
	});
	const msg = await call("message.send", { sessionId: "main", text: "你好" });
	assert.equal(msg.state, "queued");
	online = true;
	const get = () => read("message.get", { id: msg.id, sessionId: "main" });
	const pending = await until(get, (v) => v.state === "uncertain");
	assert.equal(calls[0].memories[0].text, "eraseAfterUse");
	await call("memory.forget", { id: m.id, revision: 1 });
	await restart();
	const { readFileSync } = await import("node:fs");
	const { join } = await import("node:path");
	assert.doesNotMatch(readFileSync(join(dir, "data", "db")).toString(), /eraseAfterUse/);
	await call("message.recover", ref(pending));
	await until(get, (v) => v.state === "completed");
	assert.equal(recovered.length, 1);
	assert.deepEqual(recovered[0].memories, []);
	assert.deepEqual(recovered[0].history, []);
	assert.equal(calls.length, 1);
});

test("模型目录、白名单、生成片段和原生停止受同一会话约束", async (t) => {
	const { runtime } = adapter();
	let stopped = false;
	runtime.stop = async () => {
		stopped = true;
	};
	runtime.run = async (_job, ctx) => {
		ctx.emit({ type: "bound", nativeSessionId: "main" });
		ctx.emit({ type: "delta", text: "正在生成" });
		await new Promise((resolve) => ctx.signal.addEventListener("abort", resolve, { once: true }));
		return { text: "已结束" };
	};
	const { call, read } = await fixture(t, { runtime });
	assert.equal((await read("model.catalog")).length, 3);
	const policy = await call("model.policy", {
		allowed: [{ provider: "local", model: "a" }],
		auto: false,
		revision: 0,
	});
	assert.deepEqual(await read("model.policyGet"), policy);
	const sessionId = "main";
	await call("model.set", {
		role: "private",
		sessionId,
		model: { provider: "local", model: "a" },
		revision: 0,
	});
	assert.equal((await read("model.list")).items.length, 1);
	const sent = await call("message.send", { sessionId, text: "继续" });
	const get = () => read("message.get", { sessionId, id: sent.id });
	const running = await until(get, (m) => m.state === "running");
	assert.equal((await read("job.progress", { id: sent.jobId })).text, "正在生成");
	await call("message.stop", { sessionId, id: sent.id, revision: running.revision });
	await until(get, (m) => m.state === "stopped");
	assert.ok(stopped);
});

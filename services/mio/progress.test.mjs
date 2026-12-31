import assert from "node:assert/strict";
import test from "node:test";
import { fixture, until } from "./fixture.mjs";

test("原对话与项目主聊共享进度索引，避免跨会话正文和重复回传", async (t) => {
	const calls = [];
	const runtime = {
		status: () => ({ available: true }),
		models: () => [],
		async run(job, context) {
			calls.push(job);
			context.emit({ type: "bound", nativeSessionId: `native-${job.sessionId}` });
			if (job.kind === "execute") return { text: "执行私有报告", evidence: "执行私有证据" };
			if (job.kind === "review")
				return { text: "审查私有报告", verdict: job.round === 1 ? "revise" : "pass" };
			return { text: "已查进度" };
		},
		close() {},
	};
	const { call, read, restart } = await fixture(t, { runtime });
	const p = await call("project.create", {
		name: "项目",
		botName: "工程",
		permissions: ["execute", "review"],
		loops: { development: true, collection: false, improvement: true },
		reviewMode: "automatic",
	});
	const q = await call("project.create", { name: "另一个", botName: "其他工程" });
	const topic = await call("session.topic", { title: "私人专题" });
	const other = await call("session.topic", { title: "其他" });
	const sid = async (pid) => (await read("session.list", {}, pid)).items.find((s) => s.role === "main").id;
	const bot = await sid(p.id);
	const task = await call(
		"task.assign",
		{ originId: topic.id, title: "修复", text: "任务委托", criteria: "通过", write: false },
		p.id,
	);
	const get = () => read("task.get", { id: task.id }, p.id);
	const acceptance = await until(get, (r) => r.state === "acceptance");
	const input = { id: task.id, revision: acceptance.revision, evidence: "验收私有依据" };
	await call("task.accept", input, p.id, "one");
	await call("task.accept", input, p.id, "one");
	const query = (sessionId, pid, error) => read("task.progress", { sessionId, taskId: task.id }, pid, error);
	const progress = await query(topic.id);
	assert.deepEqual(progress, await query(bot, p.id));
	assert.deepEqual(progress, await query("main"));
	assert.equal(progress.state, "closed");
	await query(await sid(q.id), q.id, "FORBIDDEN");
	await query(other.id, undefined, "FORBIDDEN");
	const history = (sessionId, pid) => read("message.list", { sessionId }, pid);
	const primary = await history(topic.id);
	const secondary = await history(bot, p.id);
	const steps = (await read("task.steps", { id: task.id }, p.id)).items;
	assert.deepEqual(
		primary.items.map((m) => m.stepId),
		steps.map((s) => s.id),
	);
	assert.deepEqual(
		secondary.items.map((m) => m.stepId),
		steps.map((s) => s.id),
	);
	assert.doesNotMatch(JSON.stringify([primary, secondary]), /私有报告|私有证据|私有依据/);
	assert.ok(primary.items.some((m) => m.text.includes("审查退回")));
	assert.equal(primary.items.at(-1).stepId, progress.stepId);
	await restart();
	assert.deepEqual(primary, await history(topic.id));
	for (const [sessionId, pid] of [
		[topic.id, undefined],
		[bot, p.id],
		[other.id, undefined],
	]) {
		const m = await call("message.send", { sessionId, text: "进度如何" }, pid);
		await until(
			() => read("message.get", { sessionId, id: m.id }, pid),
			(v) => v.state === "completed",
		);
	}
	const chatted = calls.filter((j) => j.kind === "chat");
	assert.deepEqual(
		chatted.map((j) => j.progress.length),
		[1, 1, 0],
	);
	assert.deepEqual(chatted[0].progress[0], progress);
	assert.equal(chatted[1].grant.write, false);
	assert.equal((await read("task.list", {}, p.id)).items.length, 1);
	assert.equal(
		calls.filter((j) => j.kind === "review").every((j) => !j.progress),
		true,
	);
});
test("离线等待、暂停和恢复不复制任务正文，重发同号只留一条回传", async (t) => {
	const { call, read } = await fixture(t);
	const p = await call("project.create", { name: "项目", botName: "工程", permissions: ["execute"] });
	const task = await call(
		"task.assign",
		{ originId: "main", title: "工作", text: "不可跨会话的正文", criteria: "复验", write: false },
		p.id,
	);
	const pause = { id: task.id, revision: task.revision };
	const paused = await call("task.pause", pause, p.id, "pause");
	await call("task.pause", pause, p.id, "pause");
	const progress = await read("task.progress", { sessionId: "main", taskId: task.id });
	assert.equal(progress.paused, true);
	assert.equal(progress.reason, "站长暂停");
	assert.equal((await read("message.list", { sessionId: "main" })).items.length, 2);
	await call("task.resume", { id: paused.id, revision: paused.revision }, p.id);
	assert.equal((await read("message.list", { sessionId: "main" })).items.length, 3);
});

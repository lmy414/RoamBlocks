import assert from "node:assert/strict";
import { mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { localReceipts } from "./delivery.mjs";
import { fixture, until } from "./fixture.mjs";

function runtime() {
	return {
		status: () => ({ available: true }),
		models: () => [],
		async run(job, ctx) {
			ctx.emit({ type: "bound", nativeSessionId: `native-${job.sessionId}` });
			if (job.kind === "review")
				return {
					text: job.round === 1 ? "缺少草稿切换回归" : "已核对草稿切换回归",
					verdict: job.round === 1 ? "revise" : "pass",
				};
			return { text: "本轮执行结论", evidence: `检查 #${job.round}` };
		},
		close() {},
	};
}
const project = {
	name: "项目",
	botName: "工程",
	permissions: ["watch", "execute", "review", "deliver", "followup"],
	loops: { development: true, collection: true, improvement: true },
	reviewMode: "automatic",
	maxReworks: 1,
	release: "reviewed",
};
const ref = ({ id, revision }) => ({ id, revision });
async function setup(t, settings) {
	const directory = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-evidence-")));
	t.after(() => rmSync(directory, { recursive: true, force: true }));
	const config = { runtime: runtime(), protectedPaths: [directory] };
	const f = await fixture(t, config);
	const p = await f.call("project.create", { ...project, ...settings });
	config.receipts = localReceipts({ directory, projects: [p.id] });
	await f.restart();
	const receipt = (d, patch = {}) => {
		const { id, projectId, taskId, round, mode, proof } = d;
		const data = {
			id,
			projectId,
			taskId,
			round,
			proof,
			mode,
			verifiedBy: mode === "followup" ? "planner" : "listener",
			outcome: "verified",
			evidence: "核对原问题",
			version: "local-test",
			before: "切换后草稿丢失",
			after: "切换后草稿存在",
			regression: "同一检查通过",
			...patch,
		};
		writeFileSync(join(directory, `${id}.delivery.json`), JSON.stringify(data));
	};
	return { ...f, p, receipt };
}
test("不同节点合单，独立审查退回，逐来源验证回访失败与重试", async (t) => {
	const { p, call, read, restart, receipt } = await setup(t);
	const node = (name, channel, reply) =>
		call(
			"node.create",
			{ name, channel, enabled: true, action: "dispatch", criteria: "切换后草稿保留", reply },
			p.id,
		);
	const a = await node("反馈", "feedback", true);
	const b = await node("Issue", "issue", true);
	const c = await node("检查", "inspection", false);
	const input = {
		kind: "defect",
		subject: "lost-draft",
		title: "草稿丢失",
		text: "切换后丢失",
		source: "same",
	};
	const event = (nodeId) => call("watch.ingest", { ...input, nodeId }, p.id);
	const first = await event(a.id);
	await event(a.id);
	await event(b.id);
	await event(c.id);
	const taskId = first.taskId;
	const get = () => read("task.get", { id: taskId }, p.id);
	const result = await until(get, (v) => v.state === "acceptance");
	assert.equal(result.round, 2);
	assert.equal((await read("task.list", {}, p.id)).items.length, 1);
	const sources = async () => (await read("watch.sources", { taskId }, p.id)).items;
	const rows = await sources();
	assert.equal(rows.length, 3);
	assert.equal((await read("watch.sources", { nodeId: b.id, source: "same" }, p.id)).items[0].taskId, taskId);
	assert.equal(rows[2].followup, "unauthorized");
	const deliveries = async () => (await read("delivery.list", { taskId }, p.id)).items;
	const d = (await deliveries())[0];
	assert.equal(d.mode, "deliver");
	assert.equal(d.state, "pending");
	await call("task.accept", { ...ref(result), evidence: "提前验收" }, p.id, "early", "CONFLICT");
	await call("delivery.verify", ref(d), p.id, "missing", "UNAVAILABLE");
	receipt(d, { round: 1 });
	await call("delivery.verify", ref(d), p.id, "wrong", "CONFLICT");
	receipt(d, { verifiedBy: "planner" });
	await call("delivery.verify", ref(d), p.id, "role", "CONFLICT");
	receipt(d, { evidence: "包含令牌" });
	await call("delivery.verify", ref(d), p.id, "secret", "INVALID_ARGUMENT");
	receipt(d, { after: "" });
	await call("delivery.verify", ref(d), p.id, "empty", "INVALID_ARGUMENT");
	receipt(d);
	await restart();
	await call("delivery.verify", ref(d), p.id, "verify");
	await call("delivery.verify", ref(d), p.id, "verify");
	await call("task.accept", { ...ref(await get()), evidence: "已验收" }, p.id);
	const ask = (row) => call("delivery.followup", ref(row), p.id);
	const one = await ask(rows[0]);
	const two = await ask(rows[1]);
	await call("delivery.followup", ref(rows[2]), p.id, "unauthorized", "FORBIDDEN");
	receipt(one);
	receipt(two, { outcome: "failed" });
	for (const request of [one, two]) await call("delivery.verify", ref(request), p.id);
	await restart();
	const after = await sources();
	assert.deepEqual(
		after.map((r) => r.followup),
		["verified", "failed", "unauthorized"],
	);
	const retry = await ask(after[1]);
	receipt(retry);
	await call("delivery.verify", ref(retry), p.id);
	assert.deepEqual(
		(await sources()).map((r) => r.followup),
		["verified", "verified", "unauthorized"],
	);
	assert.equal((await deliveries()).length, 4);
	assert.equal((await get()).state, "closed");
	const role = async (role) => {
		const session = (await read("session.list", {}, p.id)).items.find((s) => s.role === role && !s.taskId);
		return (await read("message.list", { sessionId: session.id }, p.id)).items.map((m) => m.text).join("\n");
	};
	assert.match(await role("planner"), /跟进失败/);
	assert.match(await role("listener"), /交付已核实/);
	assert.match(await role("reviewer"), /复盘依据/);
});
test("手动交付、发布权限和撤权约束，失败不得直接验收", async (t) => {
	const { call, read, p, receipt } = await setup(t, { release: "manual" });
	const task = await call(
		"task.assign",
		{ originId: "main", title: "修复", text: "处理", criteria: "核对", write: false },
		p.id,
	);
	const get = () => read("task.get", { id: task.id }, p.id);
	const acceptance = await until(get, (v) => v.state === "acceptance");
	assert.equal((await read("delivery.list", {}, p.id)).items.length, 0);
	await call("delivery.request", { ...ref(acceptance), mode: "publish" }, p.id, "publish", "FORBIDDEN");
	const d = await call("delivery.request", { ...ref(acceptance), mode: "deliver" }, p.id);
	receipt(d, { outcome: "failed" });
	await call("delivery.verify", ref(d), p.id);
	const blocked = await get();
	assert.equal(blocked.reason, "交付核验失败");
	await call("task.accept", { ...ref(blocked), evidence: "验收" }, p.id, "failed", "CONFLICT");
	const retry = await call("delivery.request", { ...ref(blocked), mode: "deliver" }, p.id);
	receipt(retry);
	await call("project.state", { revision: 1, state: "paused" }, p.id);
	await call("delivery.verify", ref(retry), p.id, "paused", "FORBIDDEN");
	await call("project.state", { revision: 2, state: "active" }, p.id);
	await call("delivery.verify", ref(retry), p.id, "restored", "CONFLICT");
	const next = await call("delivery.request", { ...ref(await get()), mode: "deliver" }, p.id);
	receipt(next);
	await call("delivery.verify", ref(next), p.id);
	const history = (await read("delivery.list", { taskId: task.id }, p.id)).items;
	assert.deepEqual(
		history.map((d) => d.state),
		["failed", "revoked", "verified"],
	);
});

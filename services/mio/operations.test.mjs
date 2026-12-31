import assert from "node:assert/strict";
import test from "node:test";
import { fixture, until } from "./fixture.mjs";

test("监听按来源去重，按问题合单，扩大能力需站长审批", async (t) => {
	const { call, read, restart } = await fixture(t);
	const p = await call("project.create", {
		name: "仓库",
		botName: "工程",
		permissions: ["watch", "execute"],
		loops: { collection: true, development: true, improvement: false },
	});
	const node = await call(
		"node.create",
		{ name: "反馈", channel: "feedback", enabled: true, action: "dispatch", criteria: "复现后验证" },
		p.id,
	);
	const event = {
		nodeId: node.id,
		source: "evt1",
		subject: "draft",
		kind: "defect",
		title: "草稿丢失",
		text: "切换会话",
	};
	const first = await call("watch.ingest", event, p.id);
	await restart();
	assert.equal((await call("watch.ingest", event, p.id)).taskId, first.taskId);
	await call("watch.ingest", { ...event, text: "新内容" }, p.id, "changed", "CONFLICT");
	const related = await call("watch.ingest", { ...event, source: "evt2" }, p.id);
	assert.equal(related.taskId, first.taskId);
	const feature = await call("watch.ingest", { ...event, kind: "feature", source: "evt3" }, p.id);
	assert.equal((await read("task.list", {}, p.id)).items.length, 1);
	const a = (await read("approval.inbox")).items[0];
	assert.equal(a.id, feature.approvalId);
	await call("approval.decide", { id: a.id, revision: 1, decision: "approve" }, p.id);
	assert.equal((await read("task.list", {}, p.id)).items.length, 2);
	assert.equal((await read("watch.list", {}, p.id)).items.length, 2);
	const notifications = await read("notification.inbox", { unread: true });
	assert.equal(
		(await read("notification.list", { unread: true }, p.id)).items.length,
		notifications.items.length,
	);
	const notice = notifications.items[0];
	await call("notification.read", { id: notice.id, revision: notice.revision }, p.id);
	assert.equal(
		(await read("notification.inbox", { unread: true })).items.length,
		notifications.items.length - 1,
	);
	const hits = await read("search", { query: "草稿", kind: "task", limit: 1 });
	assert.equal(hits.items[0].id, first.taskId);
	assert.equal((await read("search", { query: "草稿", kind: "task", after: hits.next })).items.length, 1);
	await call("project.state", { state: "paused", revision: 1 }, p.id);
	await call("watch.ingest", { ...event, source: "evt4" }, p.id, "pause", "FORBIDDEN");
});
test("版本切换核对审批、原目标和回执，失败保留现场，成功可回退", async (t) => {
	let failed = true;
	let state = { current: "v1", previous: null, next: "v2" };
	const release = {
		status: () => state,
		async switch({ id, target, from }) {
			if (failed) return { id, failed: true };
			state = { current: target, previous: from, next: null };
			return { id, current: target };
		},
	};
	const { call, read, restart } = await fixture(t, { release });
	const draft = await call("draft.save", { sessionId: "main", text: "保留", revision: 0, attachments: [] });
	async function decide(kind, target, expected) {
		const a = await call("release.request", { kind, target });
		await call("approval.decide", { id: a.id, revision: 1, decision: "approve" });
		await until(
			() => read("approval.list"),
			(r) => r.items.find((x) => x.id === a.id).state === expected,
		);
	}
	await decide("update", "v2", "failed");
	assert.equal((await read("release.status")).current, "v1");
	failed = false;
	await decide("update", "v2", "approved");
	await restart();
	await decide("rollback", "v1", "approved");
	assert.equal((await read("release.status")).current, "v1");
	assert.deepEqual(await read("draft.get", { sessionId: "main" }), draft);
});
test("缺少版本适配器时不可发起安装", async (t) => {
	const { call } = await fixture(t);
	await call("release.request", { kind: "update", target: "v2" }, undefined, "update", "UNAVAILABLE");
});

test("真实目录事件只进入监听会话，暂停后不再接收", async (t) => {
	const { join } = await import("node:path");
	const { writeFileSync } = await import("node:fs");
	const { call, read, root } = await fixture(t);
	const p = await call("project.create", {
		name: "目录",
		botName: "工程",
		roots: [root],
		permissions: ["watch"],
		loops: { collection: true, development: false, improvement: false },
	});
	const params = { name: "文件", channel: "directory", enabled: true, action: "collect", criteria: "变更" };
	const n = await call("node.create", params, p.id);
	const get = async () => (await read("node.list", {}, p.id)).items[0];
	writeFileSync(join(root, "test.txt"), "正文");
	const changed = await until(get, (x) => x.count > 0);
	const paused = await call(
		"node.update",
		{ ...params, id: n.id, revision: changed.revision, enabled: false },
		p.id,
	);
	writeFileSync(join(root, "test.txt"), "第二次");
	await new Promise((resolve) => setTimeout(resolve, 60));
	assert.equal((await get()).count, paused.count);
	const listener = (await read("session.list", {}, p.id)).items.find((s) => s.role === "listener");
	assert.equal(
		(await read("message.list", { sessionId: listener.id }, p.id)).items[0].text,
		"授权目录发生变化",
	);
	assert.equal((await read("task.list", {}, p.id)).items.length, 0);
});

test("过期审批退回历史，原编号不得批准，允许新申请和新来源", async (t) => {
	let now = Date.now();
	const release = { status: () => ({ current: "a", previous: null, next: "b" }) };
	const { call, read } = await fixture(t, { clock: () => now, release });
	const update = await call("release.request", { kind: "update", target: "b" });
	await call("approval.decide", { id: update.id, revision: 1, decision: "defer" });
	const p = await call("project.create", {
		name: "项目",
		botName: "工程",
		permissions: ["watch", "execute"],
		loops: { development: true, collection: true, improvement: false },
	});
	const n = await call(
		"node.create",
		{ name: "反馈", channel: "feedback", enabled: true, action: "review", criteria: "测试" },
		p.id,
	);
	const event = {
		nodeId: n.id,
		source: "e1",
		kind: "feature",
		subject: "feature",
		title: "新功能",
		text: "建议",
	};
	const old = await call("watch.ingest", event, p.id);
	now += 86400001;
	await call(
		"approval.decide",
		{ id: update.id, revision: 2, decision: "approve" },
		undefined,
		"old",
		"CONFLICT",
	);
	await call(
		"approval.decide",
		{ id: old.approvalId, revision: 1, decision: "approve" },
		p.id,
		"old-task",
		"CONFLICT",
	);
	const next = await call("release.request", { kind: "update", target: "b" });
	assert.notEqual(next.id, update.id);
	const again = await call("watch.ingest", { ...event, source: "e2" }, p.id);
	assert.notEqual(again.approvalId, old.approvalId);
	assert.equal((await read("approval.list", { state: "expired" })).items[0].id, update.id);
	assert.equal((await read("approval.inbox")).items.length, 2);
});

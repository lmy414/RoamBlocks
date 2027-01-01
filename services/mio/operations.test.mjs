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

test("本机反馈按节点显式启停，不授予项目循环或派发权限", async (t) => {
	const { call, read, restart } = await fixture(t, {
		desktop: { legacyRuntimeProjects: [] },
		evidenceOnly: [],
	});
	const project = await call("project.create", { name: "本机项目", botName: "本机助手" });
	const other = await call("project.create", { name: "另一项目", botName: "另一助手" });
	const settings = {
		name: "本机反馈",
		channel: "feedback",
		enabled: false,
		action: "collect",
		criteria: "核对复现条件",
		localCollection: true,
	};
	const id = project.id;
	const node = await call("node.create", settings, id);
	assert.equal(node.localCollection, true);
	assert.equal(node.enabled, false);
	assert.equal((await read("node.list", {}, id)).localCollectionAvailable, true);
	const event = {
		nodeId: node.id,
		source: "manual-one",
		subject: "layout",
		kind: "defect",
		title: "合成反馈",
		text: "检查按钮布局",
	};
	await call("watch.ingest", event, id, "disabled", "FORBIDDEN");
	for (const attempt of [
		{ action: "dispatch" },
		{ action: "review" },
		{ reply: true },
		{ channel: "issue" },
	]) {
		await call("node.create", { ...settings, ...attempt, enabled: true }, id, undefined, "FORBIDDEN");
	}
	const { localCollection: _, ...legacy } = settings;
	await call("node.create", { ...legacy, enabled: true }, id, "legacy-create", "FORBIDDEN");
	const update = { id: node.id, revision: node.revision };
	await call("node.update", { ...legacy, ...update }, id, "legacy-update", "FORBIDDEN");
	await call(
		"node.update",
		{ ...settings, ...update, enabled: true },
		other.id,
		"wrong-project",
		"NOT_FOUND",
	);
	await call("node.update", { ...settings, ...update, enabled: true }, id);
	await restart();
	const item = (await read("node.list", {}, id)).items[0];
	assert.equal(item.enabled, true);
	await call("watch.ingest", event, other.id, "other-project", "NOT_FOUND");
	const signal = await call("watch.ingest", event, id);
	assert.equal(signal.state, "collected");
	assert.equal(signal.taskId, null);
	assert.equal(signal.approvalId, null);
	assert.equal((await call("watch.ingest", event, id)).id, signal.id);
	assert.equal((await read("watch.sources", {}, id)).items[0].followup, "unauthorized");
	assert.deepEqual((await read("task.list", {}, id)).items, []);
	assert.deepEqual((await read("approval.list", {}, id)).items, []);
	assert.deepEqual((await read("delivery.list", {}, id)).items, []);
	assert.deepEqual(await read("project.get", {}, id), project);
	const latest = (await read("node.list", {}, id)).items[0];
	await call("node.update", { ...settings, id: node.id, revision: latest.revision }, id);
	await call("watch.ingest", { ...event, source: "manual-two" }, id, "stopped", "FORBIDDEN");
	assert.equal((await read("watch.list", {}, id)).items.length, 1);
});

test("本机目录收集仅使用显式授权目录，项目状态变化后须重新启用", async (t) => {
	const { join } = await import("node:path");
	const { realpathSync, writeFileSync } = await import("node:fs");
	let picked;
	const { call, read, root } = await fixture(t, {
		trustedRoots: [],
		desktop: { legacyRuntimeProjects: [], pickRoot: () => picked },
		evidenceOnly: [],
	});
	picked = realpathSync.native(root);
	const settings = {
		name: "目录变更",
		channel: "directory",
		action: "collect",
		criteria: "仅记录次数",
		localCollection: true,
		enabled: true,
	};
	const project = await call("project.create", { name: "目录项目", botName: "目录助手" });
	const id = project.id;
	await call("node.create", settings, id, "no-root", "INVALID_ARGUMENT");
	await read("project.pickRoot");
	const bound = await call(
		"project.update",
		{ revision: project.revision, changes: { roots: [picked] } },
		id,
	);
	await call("node.create", settings, id);
	const current = async () => (await read("node.list", {}, id)).items[0];
	writeFileSync(join(root, "first.txt"), "样本");
	await until(current, (n) => n.count > 0);
	const paused = await call("project.state", { revision: bound.revision, state: "paused" }, id);
	await call("project.state", { revision: paused.revision, state: "active" }, id);
	assert.equal((await current()).enabled, false);
	const count = (await current()).count;
	writeFileSync(join(root, "second.txt"), "样本");
	await new Promise((resolve) => setTimeout(resolve, 120));
	assert.equal((await current()).count, count);
	assert.deepEqual((await read("task.list", {}, id)).items, []);
});

test("旧版项目没有本机收集豁免", async (t) => {
	const { call, read } = await fixture(t, { evidenceOnly: [] });
	const p = await call("project.create", { name: "独立项目", botName: "旧助手" });
	assert.equal((await read("node.list", {}, p.id)).localCollectionAvailable, undefined);
	await call(
		"node.create",
		{
			name: "反馈",
			channel: "manual",
			enabled: true,
			action: "collect",
			criteria: "核对",
			localCollection: true,
		},
		p.id,
		"legacy-scope",
		"FORBIDDEN",
	);
});

test("同一项目的本机收集与既有派发规则不合单", async (t) => {
	let store;
	const { call, read } = await fixture(t, {
		desktop: { legacyRuntimeProjects: [] },
		runtimeFactory: (service) => {
			store = service.store;
		},
		evidenceOnly: [],
	});
	const project = await call("project.create", { name: "兼容项目", botName: "兼容助手" });
	// Reproduce a migrated project with an existing, explicitly granted legacy policy.
	const snapshot = store.transaction(() =>
		store.update("project", project, {
			permissions: [...project.permissions, "watch"],
			loops: { ...project.loops, collection: true, development: true },
			grantVersion: project.grantVersion + 1,
		}),
	);
	const params = { channel: "feedback", enabled: true, criteria: "核对复现条件" };
	const legacy = await call(
		"node.create",
		{ ...params, name: "既有派发节点", action: "dispatch" },
		project.id,
	);
	const local = await call(
		"node.create",
		{ ...params, name: "本机收集节点", action: "collect", localCollection: true },
		project.id,
	);
	const ingest = (node, subject) =>
		call(
			"watch.ingest",
			{ nodeId: node.id, subject, source: subject, kind: "defect", title: "合成缺陷", text: "合成反馈" },
			project.id,
		);
	for (const [subject, first, second] of [
		["legacy-first", legacy, local],
		["local-first", local, legacy],
	]) {
		const byNode = new Map();
		for (const n of [first, second]) byNode.set(n.id, await ingest(n, subject));
		const localSignal = byNode.get(local.id);
		const legacySignal = byNode.get(legacy.id);
		assert.notEqual(localSignal.id, legacySignal.id);
		assert.equal(localSignal.state, "collected");
		assert.equal(localSignal.taskId, null);
		assert.equal(localSignal.approvalId, null);
		assert.equal(legacySignal.state, "assigned");
		assert.ok(legacySignal.taskId);
		assert.deepEqual((await ingest(local, subject)).related, [subject]);
		assert.deepEqual((await ingest(legacy, subject)).related, [subject]);
	}
	const sources = (await read("watch.sources", { nodeId: local.id }, project.id)).items;
	assert.equal(sources.length, 2);
	assert.ok(sources.every((source) => source.taskId === null && source.followup === "unauthorized"));
	assert.equal((await read("task.list", {}, project.id)).items.length, 2);
	assert.deepEqual((await read("approval.list", {}, project.id)).items, []);
	assert.deepEqual(await read("project.get", {}, project.id), snapshot);
});

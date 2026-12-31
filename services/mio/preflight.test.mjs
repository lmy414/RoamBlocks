import assert from "node:assert/strict";
import test from "node:test";
import { connectRuntime } from "./connect.mjs";
import { fixture, until } from "./fixture.mjs";

const limits = {
	mimeTypes: ["text/plain", "text/markdown", "text/csv", "application/json"],
	maxItems: 20,
	maxBytesPerItem: 51200,
	maxBytesTotal: 204800,
	maxLinesPerItem: 2000,
	maxNameLength: 128,
};
const sessionId = "main";
function invalid(code, message) {
	throw Object.assign(Error(message), { beforeSubmit: true, code });
}
function runtime(run) {
	return { status: () => ({ available: true }), models: () => [], run, close() {} };
}
test("离线时可读运行时限制，发送前按完整附件校验，保留原草稿", async (t) => {
	const seen = [];
	const validateAttachments = (items) => {
		seen.push(items);
		if (items.some((f) => !limits.mimeTypes.includes(f.mime))) invalid("INVALID_ARGUMENT", "只支持文本附件");
		if (
			items.some(
				(f) =>
					Buffer.from(f.data, "base64").length >
					Math.min(limits.maxBytesPerItem, Math.floor(limits.maxBytesTotal / items.length)),
			)
		)
			invalid("LIMIT", "单件过大");
	};
	const offline = connectRuntime(
		() => ({ status: () => ({ available: false }), close() {} }),
		{},
		{ attachmentLimits: limits, validateAttachments },
	);
	const { call, read } = await fixture(t, { runtime: offline });
	const status = await read("service.status");
	assert.deepEqual(status.attachments.runtime, limits);
	assert.equal(status.attachments.storage.maxFileBytes, 4194304);
	const upload = (name, mime, bytes) =>
		call("attachment.put", { sessionId, name, mime, data: bytes.toString("base64") });
	const bytes = Buffer.from("原文");
	const f = await upload("sample.pdf", "application/pdf", bytes);
	const before = await call("draft.save", { sessionId, text: "草稿", attachments: [f.id], revision: 0 });
	await call(
		"message.send",
		{ sessionId, text: before.text, attachments: before.attachments, draftRevision: before.revision },
		undefined,
		"bad",
		"INVALID_ARGUMENT",
	);
	assert.deepEqual(await read("draft.get", { sessionId }), before);
	assert.deepEqual(seen[0], [{ id: f.id, name: f.name, mime: f.mime, data: bytes.toString("base64") }]);
	assert.equal((await read("attachment.get", { sessionId, id: f.id })).data, bytes.toString("base64"));
	const files = await Promise.all(
		Array.from({ length: 5 }, (_, i) => upload(`a${i}.txt`, "text/plain", Buffer.alloc(40961, 65))),
	);
	await call(
		"message.send",
		{ sessionId, text: "发送", attachments: files.map((x) => x.id) },
		undefined,
		"many",
		"LIMIT",
	);
	assert.equal((await read("message.list", { sessionId })).items.length, 0);
});
test("运行时明确拒绝时只恢复原草稿，旧请求不会自动重发", async (t) => {
	let calls = 0;
	const engine = runtime(async () => {
		calls++;
		invalid("FORBIDDEN", "未授权");
	});
	const { call, read, restart } = await fixture(t, { runtime: engine });
	const draft = await call("draft.save", { sessionId, text: "原草稿", attachments: [], revision: 0 });
	const params = { sessionId, text: draft.text, draftRevision: draft.revision };
	const m = await call("message.send", params, undefined, "same");
	const get = () => read("message.get", { sessionId, id: m.id });
	const failed = await until(get, (v) => v.state === "failed");
	assert.equal(failed.failureCode, "FORBIDDEN");
	assert.equal((await read("draft.get", { sessionId })).text, draft.text);
	await call("message.recover", { id: m.id, revision: failed.revision }, undefined, "recover", "CONFLICT");
	await restart();
	assert.equal((await call("message.send", params, undefined, "same")).id, m.id);
	assert.equal((await get()).state, "failed");
	assert.equal(calls, 1);
});
test("投递前失败不覆盖用户修改或清空的草稿，未知结果只核对原请求", async (t) => {
	const pending = Promise.withResolvers();
	let calls = 0;
	const engine = runtime(async (job) => {
		calls++;
		if (job.text === "未知") throw Object.assign(Error("不确定"), { code: "UNAVAILABLE" });
		await pending.promise;
		invalid("LIMIT", "超限");
	});
	const { call, read, restart } = await fixture(t, { runtime: engine });
	const draft = await call("draft.save", { sessionId, text: "旧草稿", attachments: [], revision: 0 });
	const m = await call("message.send", { sessionId, text: draft.text, draftRevision: draft.revision });
	const changed = await call("draft.save", { sessionId, text: "新草稿", attachments: [], revision: 2 });
	const removed = await call("draft.save", {
		sessionId,
		text: "",
		attachments: [],
		revision: changed.revision,
	});
	pending.resolve();
	await until(
		() => read("message.get", { sessionId, id: m.id }),
		(x) => x.state === "failed",
	);
	assert.deepEqual(await read("draft.get", { sessionId }), removed);
	const next = await call("message.send", { sessionId, text: "未知" });
	const get = () => read("message.get", { sessionId, id: next.id });
	await until(get, (x) => x.state === "uncertain");
	await restart();
	assert.equal((await get()).state, "uncertain");
	assert.equal(calls, 2);
});
test("模型不可用时同步拒绝，离线积压在检测到失效模型后停止", async (t) => {
	let online = true;
	const engine = runtime(() => assert.fail("不可调用"));
	engine.status = () => ({ available: online });
	const { call, read } = await fixture(t, { runtime: engine });
	await call("model.set", {
		role: "private",
		sessionId,
		model: { provider: "local", model: "missing" },
		revision: 0,
	});
	const draft = await call("draft.save", { sessionId, text: "原文", attachments: [], revision: 0 });
	const params = { sessionId, text: draft.text, draftRevision: draft.revision };
	await call("message.send", params, undefined, "rejected", "UNAVAILABLE");
	assert.deepEqual(await read("draft.get", { sessionId }), draft);
	online = false;
	const m = await call("message.send", params);
	online = true;
	const result = await until(
		() => read("message.get", { sessionId, id: m.id }),
		(v) => v.state === "failed",
	);
	assert.equal(result.failureCode, "UNAVAILABLE");
	assert.equal((await read("draft.get", { sessionId })).text, "原文");
});

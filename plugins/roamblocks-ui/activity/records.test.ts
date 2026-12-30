import assert from "node:assert/strict";
import { it } from "node:test";
import type { SessionId } from "@earendil-works/pi-roam/v1";
import type { ConversationView } from "@earendil-works/pi-roam/v1/web";
import { records, type Scope, visibleParts } from "./records.ts";

const scope: Scope = {
	session: "test" as SessionId,
	conversation: "1",
	key: "act:edge",
	last: "b",
	single: false,
	boundaries: new Set(),
};
function fixture() {
	const calls = ["a", "b"].map((id) => ({ type: "toolCall", id, name: "example", arguments: { text: id } }));
	const answer = { role: "assistant", timestamp: 1, content: [{ type: "thinking", thinking: "private" }, ...calls] };
	const results = calls.map(({ id }) => ({
		role: "toolResult",
		toolCallId: id,
		toolName: "example",
		isError: id === "b",
		content: [{ type: "text", text: `out-${id}` }],
		details: { internal: "hidden" },
	}));
	const entries = [
		{ id: 1, kind: "pi.assistant", model: [answer], data: {} },
		...results.map((message, i) => ({ id: i + 2, kind: "pi.tool-result", model: [message], data: {} })),
	];
	return {
		calls,
		results,
		entries,
		view: { conversation: { id: 1 }, entries, docs: {} } as unknown as ConversationView,
	};
}

it("只取当前工具组，过滤思考、模型诊断和私有详情", () => {
	const { entries, results, view } = fixture();
	results[1]!.content.push({ type: "text", text: "model only" });
	entries[2]!.data = { diagnostics: [{ severity: "info", code: "interrupted", message: "notice" }] };
	const items = records(view, scope);
	assert.deepEqual(
		items.map((item) => [item.toolCall, item.status, item.output]),
		[
			["a", "done", "out-a"],
			["b", "interrupted", "out-b"],
		],
	);
	assert.equal(JSON.stringify(items).includes("private"), false);
	assert.deepEqual(
		records(view, { ...scope, key: "act:r:a", boundaries: new Set(["r:a"]) }).map((item) => item.toolCall),
		["b"],
	);
	assert.deepEqual(
		records(view, { ...scope, key: "s:a", single: true, last: "a" }).map((item) => item.toolCall),
		["a"],
	);
});

it("拒绝错位锚点、会话不符、截断历史和重复记录", () => {
	const { view } = fixture();
	assert.equal(records(view, { ...scope, conversation: "2" }).length, 0);
	assert.equal(records(view, { ...scope, last: "absent" }).length, 0);
	assert.equal(records({ ...view, before: 1 as NonNullable<ConversationView["before"]> }, scope).length, 0);
	assert.equal(records({ ...view, entries: [...view.entries, view.entries[1]!] }, scope).length, 0);
});

it("隐藏字段和不可见消息均回退原生", () => {
	const { calls, entries, results, view } = fixture();
	entries[2]!.data = { hidden: true };
	assert.equal(records(view, scope).length, 0);
	entries[2]!.data = {};
	Object.assign(results[1]!.content[0]!, { redacted: true });
	assert.equal(records(view, scope).length, 0);
	Object.assign(results[1]!.content[0]!, { redacted: false });
	Object.assign(calls[1]!.arguments, { nested: { masked: true } });
	assert.equal(records(view, scope).length, 0);
});

it("运行中的输出按本次调用匹配，缺记录或已结束时回退", () => {
	const { entries, view } = fixture();
	entries.pop();
	assert.equal(records(view, scope).length, 0);
	const live = {
		...view,
		docs: { "pi.live": { tools: [{ callId: "b", name: "example", status: "running", output: "partial" }] } },
	};
	assert.deepEqual(
		records(live, scope).map((item) => [item.status, item.output]),
		[
			["done", "out-a"],
			["running", "partial"],
		],
	);
});

it("畸形记录在读取内容前回退，保留原生入口", () => {
	const { view } = fixture();
	const malformed = [
		null,
		{ ...view, entries: [null] },
		{ ...view, conversation: null },
		{ ...view, docs: null },
		{ ...view, entries: [{ ...view.entries[0], model: [null] }] },
	];
	for (const value of malformed) assert.deepEqual(records(value as unknown as ConversationView, scope), []);
	for (const content of [[null], [{ type: "text", text: 1 }], [{ type: "toolCall", id: 1 }]]) {
		const { entries, view } = fixture();
		Object.assign(entries[0]!.model[0]!, { content });
		assert.deepEqual(records(view, scope), []);
	}
});

it("隐藏或损坏的结果及诊断阻止整组渲染", () => {
	for (const content of [[null], [{ type: "text", text: "result", visible: false }], [{ type: "image" }]]) {
		const { results, view } = fixture();
		Object.assign(results[1]!, { content });
		assert.deepEqual(records(view, scope), []);
	}
	for (const diagnostics of [null, [null], [{ severity: "error", message: "private", hidden: true }]]) {
		const { entries, view } = fixture();
		entries[2]!.data = { diagnostics };
		assert.deepEqual(records(view, scope), []);
	}
});

it("运行中的工具缺失、隐藏、重复或状态异常时回退", () => {
	const { entries, view } = fixture();
	entries.pop();
	const slot = { callId: "b", name: "example", status: "running", output: "partial" };
	for (const tools of [
		null,
		[null],
		[slot, slot],
		[{ ...slot, hidden: true }],
		[{ ...slot, output: 1 }],
		[{ ...slot, status: "unknown" }],
	]) {
		const live = { ...view, docs: { "pi.live": { tools } } };
		assert.deepEqual(records(live, scope), []);
	}
});

it("原生卡片隐藏参数或接管结果时不展示原始内容", () => {
	const { view } = fixture();
	const call = records(view, scope)[0]!;
	const hidden = visibleParts(call, { input: () => null, detail: () => null });
	assert.equal(hidden.input, undefined);
	assert.equal(hidden.output, undefined);
	const formatted = visibleParts(call, { input: () => ({ code: "shown" }), detail: () => null });
	assert.equal(formatted.input, "shown");
	assert.equal(formatted.output, undefined);
	assert.equal(visibleParts(call).output, "out-a");
});

it("拒绝跨会话记录和嵌套凭据字段", () => {
	const { entries, view } = fixture();
	Object.assign(entries[1]!, { conversationId: 2 });
	assert.equal(records(view, scope).length, 0);
	for (const field of [
		"accessToken",
		"authorization",
		"apiKey",
		"client_secret",
		"credentials",
		"password",
		"cookie",
	]) {
		const { calls, view } = fixture();
		Object.assign(calls[1]!.arguments, { options: [{ [field]: "private" }] });
		assert.equal(records(view, scope).length, 0);
	}
});

it("受保护的输出和实时凭据使整组回退", () => {
	for (const text of ["Authorization: Bearer sample", "api_key=sample", '{"password":"sample"}']) {
		const { view, results, entries } = fixture();
		results[1]!.content[0]!.text = text;
		assert.equal(records(view, scope).length, 0);
		entries.pop();
		const tools = [{ callId: "b", name: "example", status: "running", output: text }];
		assert.equal(records({ ...view, docs: { "pi.live": { tools } } }, scope).length, 0);
	}
});

it("允许同一组回读等待状态，拒绝相邻行和单步错配", () => {
	const { entries, view } = fixture();
	entries.pop();
	const tools = [{ callId: "b", name: "example", status: "waiting" }];
	const live = { ...view, docs: { "pi.live": { tools } } };
	const call = records(live, scope)[1];
	assert.equal(call?.status, "parked");
	assert.equal(call?.parked, true);
	assert.equal(records(live, { ...scope, key: "act:e:99" }).length, 0);
	assert.equal(records(live, { ...scope, key: "s:a", single: true }).length, 0);
});

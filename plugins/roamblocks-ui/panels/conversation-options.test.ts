import assert from "node:assert/strict";
import { it } from "node:test";
import type { PaneConversations } from "@earendil-works/pi-roam/v1/web/sessions";
import { conversationOptions, type Key, pickConversation } from "./conversation-options.ts";

const main = "1" as Key;
const first = "2" as Key;
const second = "3" as Key;
const ready: PaneConversations = {
	kind: "ready",
	conversations: [
		{ kind: "main", conversation: main },
		{ kind: "subagent", conversation: second, name: "乙" },
		{ kind: "subagent", conversation: first, name: "甲" },
	],
};

it("保留 Pi 顺序，只为主会话替换本地化名称", () => {
	assert.deepEqual(conversationOptions(ready, first, "主会话"), [
		{ value: main, label: "主会话" },
		{ value: second, label: "乙" },
		{ value: first, label: "甲" },
	]);
});

it("加载中、被拒、失败、空列表和只有当前主会话均无选择入口", () => {
	const states: PaneConversations[] = [
		{ kind: "loading" },
		{ kind: "unavailable", why: undefined },
		{ kind: "failed", error: "error" },
		{ kind: "ready", conversations: [] },
		{ kind: "ready", conversations: [{ kind: "main", conversation: main }] },
	];
	for (const state of states) assert.equal(conversationOptions(state, main, "主会话").length, 0);
});

it("归档项留在末尾，只有明确选择另一项才回调", () => {
	const options = conversationOptions({
		kind: "ready",
		conversations: [{ kind: "main", conversation: main }],
	}, first, "Main conversation");
	assert.deepEqual(options, [{ value: main, label: "Main conversation" }, { value: first, label: first }]);
	const calls: Key[] = [];
	for (const next of [first, "missing", main]) pickConversation(options, first, next, (value) => calls.push(value));
	assert.deepEqual(calls, [main]);
});

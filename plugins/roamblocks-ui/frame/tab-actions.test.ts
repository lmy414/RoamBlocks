import assert from "node:assert/strict";
import { it } from "node:test";
import type { PaneId } from "@earendil-works/pi-roam/v1/web/layout";
import { closeActions, closeTargets, groupActions } from "./tab-actions.ts";

const chat = "transcript" as PaneId;
const files = "files" as PaneId;
const steps = "steps" as PaneId;
const terminal = "terminal" as PaneId;
const tabs = [
	{ pane: chat, closable: false },
	{ pane: files, closable: true },
	{ pane: steps, closable: false },
	{ pane: terminal, closable: true },
];

it("关闭范围只包含有权限的标签，按当前组顺序执行", () => {
	assert.deepEqual(closeTargets(tabs, chat, "closeTab"), []);
	assert.deepEqual(closeTargets(tabs, files, "closeTab"), [files]);
	assert.deepEqual(closeTargets(tabs, files, "closeOthers"), [terminal]);
	assert.deepEqual(closeTargets(tabs, files, "closeRight"), [terminal]);
	assert.deepEqual(closeTargets(tabs, steps, "closeAll"), [files, terminal]);
	assert.deepEqual(closeTargets(tabs, terminal, "closeRight"), []);
	assert.deepEqual(closeTargets(tabs.slice(0, 3), terminal, "closeAll"), []);
});

it("单标签只显示关闭，空目标禁用，权限变更立即生效", () => {
	assert.deepEqual(closeActions(tabs.slice(0, 1), chat), [{ action: "closeTab", disabled: true }]);
	assert.deepEqual(closeActions(tabs.slice(0, 2), files), [
		{ action: "closeTab", disabled: false },
		{ action: "closeOthers", disabled: true },
		{ action: "closeRight", disabled: true },
		{ action: "closeAll", disabled: false },
	]);
	const locked = tabs.map((tab) => ({ ...tab, closable: false }));
	assert.equal(
		closeActions(locked, files).every((item) => item.disabled),
		true,
	);
});

it("组菜单按当前标签的权限省略无目标或等价的操作", () => {
	assert.deepEqual(groupActions(tabs, chat), ["closeAll"]);
	assert.deepEqual(groupActions(tabs, terminal), ["closeTab", "closeOthers", "closeAll"]);
	assert.deepEqual(groupActions(tabs.slice(0, 2), files), ["closeTab"]);
	assert.deepEqual(groupActions(tabs.slice(0, 1), chat), []);
	assert.deepEqual(groupActions(tabs.slice(0, 2), terminal), []);
});

import assert from "node:assert/strict";
import { it } from "node:test";
import { historyButtons } from "./history.ts";

it("只提供当前文档内可用的相邻历史操作", () => {
	const entries = [
		{ key: "outside", sameDocument: false },
		{ key: "project", sameDocument: true },
		{ key: "session", sameDocument: true },
		{ key: "settings", sameDocument: true },
	];
	const move = () => {
		throw new Error("读取按钮状态时不能触发导航");
	};
	const navigation = {
		entries: () => entries,
		currentEntry: { index: 1, key: "project" },
		back: move,
		forward: move,
	};
	assert.deepEqual(historyButtons(undefined), { back: false, forward: false });
	assert.deepEqual(historyButtons(navigation), { back: false, forward: true });
	navigation.currentEntry = { index: 2, key: "session" };
	assert.deepEqual(historyButtons(navigation), { back: true, forward: true });
	assert.deepEqual(historyButtons({ ...navigation, back: undefined }), { back: false, forward: true });
	navigation.currentEntry = { index: 3, key: "settings" };
	assert.deepEqual(historyButtons(navigation), { back: true, forward: false });
	navigation.currentEntry = { index: 2, key: "old" };
	assert.deepEqual(historyButtons(navigation), { back: false, forward: false });
});

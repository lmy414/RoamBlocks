import assert from "node:assert/strict";
import { it } from "node:test";
import { buildTurns, currentTurn, scrollPosition, trackSize } from "./turns.ts";

it("只有超过五条消息才按自己的提问分轮，按可用高度生成刻度", () => {
	const messages = [false, true, false, false, true, false, true].map((own, index) => ({
		own,
		top: index * 100,
		bottom: (index + 1) * 100,
	}));
	assert.equal(buildTurns(messages.slice(0, 5)).length, 0);
	assert.deepEqual(buildTurns(messages), [
		{ row: 1, top: 100, width: 22 },
		{ row: 4, top: 400, width: 16 },
		{ row: 6, top: 600, width: 10 },
	]);
	assert.deepEqual(buildTurns(messages.map((message) => ({ ...message, own: false }))), []);
	assert.deepEqual(trackSize(3, 400), { step: 7, height: 22 });
	assert.deepEqual(trackSize(65, 400), { step: 5, height: 328 });
	assert.deepEqual(trackSize(120, 400), { step: 4, height: 328 });
	assert.equal(trackSize(2, 20), null);
});

it("当前轮按顶部、末尾和四分之一视口判定，反向列表使用负滚动位置", () => {
	const turns = [{ top: 40 }, { top: 300 }, { top: 620 }];
	assert.equal(currentTurn(turns, 0, 240, 500), 0);
	assert.equal(currentTurn(turns, 240, 240, 500), 1);
	assert.equal(currentTurn(turns, 498, 240, 500), 2);
	assert.equal(scrollPosition(265, 500, false), 265);
	assert.equal(scrollPosition(265, 500, true), -235);
	assert.equal(scrollPosition(800, 500, true), 0);
	assert.equal(scrollPosition(-20, 500, false), 0);
});

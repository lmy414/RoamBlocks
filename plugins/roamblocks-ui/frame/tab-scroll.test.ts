import assert from "node:assert/strict";
import { it } from "node:test";
import { cutEdges, revealOffset } from "./tab-scroll.ts";

const view = { left: 50, right: 250 };

it("横向裁切标记跟随滚动，两端允许一个像素的取整差", () => {
	assert.equal(cutEdges(view, { left: 49, right: 251 }), null);
	assert.equal(cutEdges(view, { left: 50, right: 450 }), "right");
	assert.equal(cutEdges(view, { left: -50, right: 350 }), "left right");
	assert.equal(cutEdges(view, { left: -150, right: 250 }), "left");
});

it("选择标签只滚动到最近一侧，已可见时保持位置", () => {
	assert.equal(revealOffset(view, { left: 25, right: 100 }), -25);
	assert.equal(revealOffset(view, { left: 125, right: 275 }), 25);
	assert.equal(revealOffset(view, { left: 125, right: 250 }), 0);
	assert.equal(revealOffset(view, { left: 15, right: 300 }), 50);
	assert.equal(revealOffset(view, { left: 10, right: 250 }), 0);
});

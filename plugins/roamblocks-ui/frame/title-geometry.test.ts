import assert from "node:assert/strict";
import { it } from "node:test";
import { titleCenter } from "./title-geometry.ts";

const bounds = (left: number, right: number, height = 50) => ({ left, right, height });

it("按分栏的两边定位，不受不对称的窗口控制区影响", () => {
	const group = bounds(319.2, 1536);
	for (const content of [bounds(396.8, 1284, 26.4), bounds(450, 1260), bounds(510, 1500)]) {
		const ratio = titleCenter(group, content, 200);
		assert.ok(ratio);
		assert.equal(Math.abs(content.left + ratio * (content.right - content.left) - 927.6) < 0.001, true);
	}
});

it("分屏和缩放时使用独立分栏宽度", () => {
	const ratio = titleCenter(bounds(300, 1006), bounds(360, 900), 200);
	assert.ok(ratio);
	assert.equal(360 + ratio * 540, 653);
	assert.equal(titleCenter(bounds(150, 503), bounds(180, 450), 100), ratio);
});

it("零尺寸、异常边界或中心两侧没有足够空间时保留原排版", () => {
	const group = bounds(300, 1000);
	assert.equal(titleCenter(group, bounds(350, 720), 200), null);
	assert.equal(titleCenter(group, bounds(250, 640), 100), null);
	assert.equal(titleCenter(group, bounds(200, 700, 0), 100), null);
	assert.equal(titleCenter(group, bounds(400, 400), 100), null);
	assert.equal(titleCenter(bounds(0, 0), bounds(400, 700), 100), null);
	assert.equal(titleCenter(bounds(NaN, 1000), bounds(400, 700), 100), null);
});

import assert from "node:assert/strict";
import test from "node:test";
import { facetReceipt, pageReceipt, type SwitchState } from "./receipt.ts";

const version = "0.3.17";
const activation = "a0000000-0000-4000-8000-000000000000";
const switching: SwitchState = {
	current: "0.3.16",
	target: version,
	activation,
	installing: true,
};

test("页面只能确认本次切换的目标版本和它拿到的 activation", () => {
	assert.equal(pageReceipt(switching, version, activation), activation);
	assert.equal(pageReceipt(switching, "0.3.16", activation), undefined);
	assert.equal(pageReceipt(switching, version, "another"), undefined);
	assert.equal(pageReceipt({ ...switching, activation: undefined }, version, activation), undefined);
});

test("服务端只在自己是本次切换的目标时确认，切换结束后不再写", () => {
	assert.equal(facetReceipt(switching, version), activation);
	assert.equal(facetReceipt(switching, "0.3.16"), undefined);
	// 安装完成后 state.json 仍在，但没有 target 和 installing：重启不会重写一份回执。
	assert.equal(facetReceipt({ current: version, activation }, version), undefined);
	assert.equal(facetReceipt({ ...switching, installing: false }, version), undefined);
});

test("没有 activation 的切换不产生回执", () => {
	assert.equal(facetReceipt({ ...switching, activation: undefined }, version), undefined);
	assert.equal(facetReceipt({ ...switching, target: undefined }, version), undefined);
});

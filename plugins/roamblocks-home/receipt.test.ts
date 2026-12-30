import assert from "node:assert/strict";
import test from "node:test";
import { facetReceipt, pageReceipt, type SwitchState, switching } from "./receipt.ts";

const version = "0.3.17";
const activation = "a0000000-0000-4000-8000-000000000000";
const inSwitch: SwitchState = {
	current: "0.3.16",
	target: version,
	activation,
	installing: true,
};

test("页面只能确认本次切换的目标版本和它拿到的 activation", () => {
	assert.equal(pageReceipt(inSwitch, version, activation), activation);
	assert.equal(pageReceipt(inSwitch, "0.3.16", activation), undefined);
	assert.equal(pageReceipt(inSwitch, version, "another"), undefined);
	assert.equal(pageReceipt({ ...inSwitch, activation: undefined }, version, activation), undefined);
});

test("只有本次切换的目标版本才有可确认的 activation", () => {
	assert.equal(switching(inSwitch, version), activation);
	assert.equal(switching(inSwitch, "0.3.16"), undefined);
	assert.equal(switching({ ...inSwitch, installing: false }, version), undefined);
	assert.equal(switching({ ...inSwitch, target: undefined }, version), undefined);
	assert.equal(switching({ current: version, activation }, version), undefined);
});

test("服务端只在自己是本次切换的目标时确认，切换结束后不再写", () => {
	assert.equal(facetReceipt(inSwitch, version, version), activation);
	assert.equal(facetReceipt(inSwitch, "0.3.16", "0.3.16"), undefined);
	// 安装完成后 state.json 仍在，但没有 target 和 installing：重启不会重写一份回执。
	assert.equal(facetReceipt({ current: version, activation }, version, version), undefined);
	assert.equal(facetReceipt({ ...inSwitch, installing: false }, version, version), undefined);
});

test("没有 activation 的切换不产生回执", () => {
	assert.equal(facetReceipt({ ...inSwitch, activation: undefined }, version, version), undefined);
	assert.equal(facetReceipt({ ...inSwitch, target: undefined }, version, version), undefined);
});

test("只有同版本的协调子进程握手才算就绪，fork 本身不算", () => {
	// 没握手（fork 之后没有答复）、答复的是别的版本、答复为空，都不写回执。
	assert.equal(facetReceipt(inSwitch, version, undefined), undefined);
	assert.equal(facetReceipt(inSwitch, version, ""), undefined);
	assert.equal(facetReceipt(inSwitch, version, "0.3.16"), undefined);
	assert.equal(facetReceipt(inSwitch, version, "0.3.18"), undefined);
	assert.equal(facetReceipt(inSwitch, version, version), activation);
});

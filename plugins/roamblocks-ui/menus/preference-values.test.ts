import assert from "node:assert/strict";
import { it } from "node:test";
import { canPick, pickValues } from "./preference-values.ts";

it("原生选择行保留数字零和负数，拒绝列表外的值与重复选择", () => {
	const options = [
		{ value: 0, label: "零" },
		{ value: -2, label: "负二" },
	];
	const { current, originals } = pickValues(options, 0);
	assert.equal(current, "0");
	assert.equal(originals.get("0"), 0);
	assert.equal(originals.get("-2"), -2);
	assert.equal(originals.get("2"), undefined);
	assert.equal(canPick(options, 0, 0), false);
	assert.equal(canPick(options, 0, -2), true);
	assert.equal(canPick(options, 0, "0"), false);
	assert.equal(canPick([], null, 0), false);
});

it("未选值和合法空字符串分开，未选标记避开所有选项", () => {
	const options = [
		{ value: "", label: "默认" },
		{ value: "\u0000", label: "另一个选项" },
	];
	const { current, originals } = pickValues(options, null);
	assert.equal(originals.has(current), false);
	assert.equal(originals.get(""), "");
	assert.equal(canPick(options, null, ""), true);
	assert.equal(canPick(options, "", ""), false);
	assert.equal(pickValues(options, "").current, "");
});

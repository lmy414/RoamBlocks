import assert from "node:assert/strict";
import { it } from "node:test";
import { checkPageAssertions } from "./check-page-assertions.mjs";

const check = (text) => checkPageAssertions(["sample.test.tsx"], () => text);

it("页面测试启动前拒绝直接比较 DOM 查询结果与 null", () => {
	assert.throws(
		() =>
			check(
				`const view = <div />;\nassert.equal(document.querySelector<HTMLDivElement>("div"), null);`,
			),
		/sample\.test\.tsx:2 .*DOM/,
	);
	assert.throws(
		() =>
			check(
				`assert.strictEqual(null,\n screen.queryByRole("button", { name: "关闭" }));`,
			),
		/sample\.test\.tsx:1 .*DOM/,
	);
});

it("保留布尔值、数量、文本和普通空值断言", () => {
	check(`// assert.equal(document.querySelector("a"), null);
		assert.equal(Boolean(document.querySelector("a")), false);
		assert.equal(document.querySelectorAll("a").length, 0);
		assert.equal(current.closest("a")?.getAttribute("title"), null);
		assert.equal(store.get("a"), null);`);
});

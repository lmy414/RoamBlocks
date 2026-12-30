import assert from "node:assert/strict";
import { it } from "node:test";
import { matches, nextIndex, pathParts } from "./lookup.ts";

it("用多个关键词匹配已加载行，保留原顺序和同名项", () => {
	const rows = [{ label: "src/a.TS" }, { label: "src/b.ts" }, { label: "src/a.TS" }];
	assert.deepEqual(matches(rows, " A.ts   SRC "), [rows[0], rows[2]]);
	assert.equal(matches(rows, "missing").length, 0);
	assert.equal(matches(rows, "").length, 3);
});

it("键盘导航可首尾循环，空列表无目标", () => {
	assert.equal(nextIndex(0, -1, 4), 3);
	assert.equal(nextIndex(3, 1, 4), 0);
	assert.equal(nextIndex(-1, 1, 0), -1);
});

it("预览保留路径原有分隔符", () => {
	assert.deepEqual(pathParts("a/b.md"), { folder: "a/", name: "b.md" });
	assert.deepEqual(pathParts("C:\\dir\\b.md"), { folder: "C:\\dir\\", name: "b.md" });
	assert.deepEqual(pathParts("readme"), { folder: "", name: "readme" });
});

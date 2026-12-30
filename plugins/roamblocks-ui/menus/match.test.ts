import assert from "node:assert/strict";
import { it } from "node:test";
import { matches, move, searchKey } from "./match.ts";

it("设置按分组和名称跨词匹配，收件箱匹配来源与摘要", () => {
	assert.equal(matches("工作空间 项目", "  项目  工作 "), true);
	assert.equal(matches("文档 Pi 更新", "pi 文档"), true);
	assert.equal(matches("项目 主题", "项目 颜色"), false);
	assert.equal(matches("主题", " "), true);
});

it("空列表和分页变化后按当前结果范围循环定位", () => {
	assert.equal(move(0, 0, 1), -1);
	assert.equal(move(3, 0, -1), 2);
	assert.equal(move(3, 2, 1), 0);
	assert.equal(move(2, 0, 0), 0);
	assert.equal(move(1, 0, -1), 0);
});

it("输入法、组合快捷键和已处理的按键交给原控件", () => {
	const event = {
		key: "Enter",
		isComposing: false,
		keyCode: 13,
		altKey: false,
		ctrlKey: false,
		metaKey: false,
		shiftKey: false,
		defaultPrevented: false,
	};
	assert.equal(searchKey(event), "Enter");
	assert.equal(searchKey({ ...event, isComposing: true }), undefined);
	assert.equal(searchKey({ ...event, keyCode: 229 }), undefined);
	for (const modifier of ["altKey", "metaKey", "ctrlKey", "shiftKey", "defaultPrevented"]) {
		assert.equal(searchKey({ ...event, [modifier]: true }), undefined);
	}
});

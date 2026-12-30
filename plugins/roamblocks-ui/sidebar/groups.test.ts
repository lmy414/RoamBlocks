import assert from "node:assert/strict";
import { it } from "node:test";
import { groupRows, type Status } from "./groups.ts";

const rows = [
	{ name: "一", state: "idle" },
	{ name: "二", state: "working" },
	{ name: "三", state: "unread" },
	{ name: "四", state: "failed" },
	{ name: "五", state: "idle" },
	{ name: "六", state: "working" },
] satisfies { name: string; state: Status }[];

it("当前会话优先，其余按状态分组，同组保持查询顺序", () => {
	const list = groupRows(
		rows,
		"recent",
		(row) => row.state,
		(row) => row.name === "五",
	);
	assert.deepEqual(
		list.map(({ row }) => row.name),
		["五", "三", "四", "二", "六", "一"],
	);
	assert.deepEqual(
		list.map(({ heading }) => heading),
		["当前会话", "待查看", undefined, "工作中", undefined, "最近"],
	);
});

it("筛选不重复加入当前会话，单组省略组标题", () => {
	const working = groupRows(
		rows,
		"working",
		(row) => row.state,
		(row) => row.name === "五",
	);
	assert.deepEqual(
		working.map(({ row }) => row.name),
		["二", "六"],
	);
	assert.equal(
		working.every(({ heading }) => !heading),
		true,
	);
	const unread = groupRows(
		rows,
		"unread",
		(row) => row.state,
		(row) => row.name === "三",
	);
	assert.equal(unread.length, 1);
	assert.equal(unread[0]?.row.name, "三");
	assert.equal(unread[0]?.heading, undefined);
	assert.deepEqual(
		groupRows(
			[],
			"recent",
			() => "idle",
			() => false,
		),
		[],
	);
});

it("最近一组按项目归并，同名项目仍按真实标识分开", () => {
	const list = groupRows(
		["甲一", "乙一", "甲二", "乙二"],
		"recent",
		() => "idle",
		() => false,
		(row) => ({ id: row[0] ?? "", name: "同名项目" }),
	);
	assert.deepEqual(
		list.map(({ row }) => row),
		["甲一", "甲二", "乙一", "乙二"],
	);
	assert.deepEqual(
		list.map(({ project }) => project),
		["同名项目", undefined, "同名项目", undefined],
	);
});

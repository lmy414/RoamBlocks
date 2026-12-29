import assert from "node:assert/strict";
import { test } from "node:test";
import { taskFeed } from "./channel-feed.ts";
import type { Task, View } from "./contract.ts";

function task(id: string, automatic = false): Task {
	return {
		id,
		usesContact: true,
		botId: `bot-${id}`,
		projectId: `project-${id}`,
		worker: "worker",
		state: "review",
		write: true,
		brief: "工作",
		round: 1,
		delivery: { issues: [20], automation: automatic ? { request: "request" } : undefined },
		steps: [
			{ round: 1, at: 1, text: "准备执行" },
			{ round: 1, at: 2, text: "执行回报\n结果" },
			{ round: 1, at: 3, text: "已回报" },
		],
	};
}

test("无消息的自动单只出现在相符的任务筛选里，默认对话不补任何消息", () => {
	const view = { tasks: [task("a", true), task("b", true)], messages: [] };
	assert.deepEqual(taskFeed(view, ""), []);
	assert.deepEqual(
		taskFeed(view, "all").map((row) => row.card?.task.id),
		["a", "b"],
	);
	for (const scope of ["ta", "bbot-a", "pproject-a"]) {
		const rows = taskFeed(view, scope);
		assert.equal(rows.length, 1);
		assert.equal(rows[0].message, undefined);
		assert.equal(rows[0].card?.task.id, "a");
		assert.equal(rows[0].card?.reports.get(1)?.text, "结果");
	}
	assert.deepEqual(view.messages, []);
});

test("手动开发单进度跟随交办，每轮回报仅渲染一次，保留普通会话和原始步骤", () => {
	const manual = task("manual");
	manual.round = 2;
	manual.steps.push({ at: 4, round: 2, text: "执行回报\n第二轮\n详情" });
	const messages: View["messages"] = [
		{ at: 0, author: "owner", task: manual.id, text: "交办" },
		{ at: 1, author: "bunny", text: "普通聊天" },
		{ at: 2, author: "worker", task: manual.id, round: 1, text: "结果" },
		{ at: 3, author: "bunny", task: manual.id, text: "验收建议" },
	];
	const view = { tasks: [manual], messages };
	const original = structuredClone(view);
	for (const scope of ["", "all", "tmanual", "bbot-manual", "pproject-manual"]) {
		const rows = taskFeed(view, scope);
		assert.deepEqual(
			rows.map((r) => r.message?.text),
			scope ? ["交办", "验收建议"] : ["交办", "普通聊天", "验收建议"],
		);
		assert.equal(rows.filter((r) => r.card).length, 1);
		const card = rows[0].card!;
		assert.deepEqual(
			card.task.steps.map((s) => s.text),
			["准备执行", "已回报"],
		);
		assert.deepEqual(
			[...card.reports.values()].map((s) => s.text),
			["结果", "第二轮\n详情"],
		);
	}
	assert.deepEqual(view, original);
});

test("旧账本的自动单不回流到默认聊天，旧回报与新步骤去重", () => {
	const auto = task("old", true);
	const messages: View["messages"] = [
		{ author: "bunny", task: auto.id, at: 1, text: "自动交办" },
		{ author: "worker", task: auto.id, at: 2, round: 1, text: "结果" },
	];
	for (const steps of [[], auto.steps]) {
		const view = { tasks: [{ ...auto, steps }], messages };
		assert.deepEqual(taskFeed(view, ""), []);
		const rows = taskFeed(view, "all");
		assert.equal(rows.length, 1);
		assert.equal(rows[0].card?.reports.size, 1);
		assert.equal(rows[0].card?.reports.get(1)?.text, "结果");
	}
});

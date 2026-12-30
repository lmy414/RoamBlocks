// #38 · 55e24491 dispatch.ts orderFrom / worker.ts privateInput and Pi Roam 1.11.0 v1/checkValue.
// Keep the tool argument-free. Validate the same wire schema that DispatchInput.verify uses.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import test from "node:test";
import { checkValue } from "@earendil-works/pi-roam/v1";
import { dispatchProof, orderFrom } from "./dispatch.ts";

const command = "仅本次提前巡检 weekly 2027-01-08T09:00:00+08:00 到 2027-01-07T09:00:00+08:00";

test("主聊改期仅接收一条明确的本人指令，原交办和重新核对协议不变", () => {
	const order = orderFrom(command);
	assert.deepEqual(order, {
		kind: "once",
		planId: "weekly",
		occurrence: Date.parse("2027-01-08T01:00:00Z"),
		at: Date.parse("2027-01-07T01:00:00Z"),
	});
	const proof = {
		op: "dispatch",
		owner: "owner",
		botId: randomUUID(),
		projectId: "project",
		conversation: "main",
		entry: 1,
		submission: 1,
		request: "sessions:owner:example",
		order,
	};
	for (const message of [command, "交办 #19 核对说明", "重新核对 #19"]) {
		const parsed = orderFrom(message);
		assert.ok(parsed);
		assert.equal(checkValue(dispatchProof, { ...proof, order: parsed }), undefined);
	}
	for (const patch of [
		{ at: null },
		{ occurrence: "周五" },
		{ paths: [] },
		{ schedule: "指定摘要" },
		{ approve: true },
	])
		assert.ok(checkValue(dispatchProof, { ...proof, order: { ...order, ...patch } }));
	for (const message of [
		"建议" + command,
		"> " + command,
		command + "？",
		command + "\n执行",
		command.replace("weekly", "weekly/other"),
		command.replace("01-07", "02-30"),
		command.replace("01-07", "01-09"),
		command.replace("+08:00", "Z"),
		command.replace("仅本次", "每周"),
	])
		assert.equal(orderFrom(message), undefined);
});

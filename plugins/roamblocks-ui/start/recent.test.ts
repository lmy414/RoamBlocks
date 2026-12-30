import assert from "node:assert/strict";
import { it } from "node:test";
import type { ChildRow, EpochMs, KindName, WorkspaceId } from "@earendil-works/pi-roam/v1";
import { recentSessions } from "./recent.ts";

const session = "pi.sessions.session" as KindName;

function child(name: string, touchedAt: number): ChildRow {
	return {
		workspace: name as WorkspaceId,
		kind: session,
		name,
		leaf: true,
		presence: {
			kind: "present",
			touchedAt: touchedAt as EpochMs,
			attention: "none",
			summary: null,
			access: { private: false, count: 1, elevated: 0 },
			marks: {},
		},
	};
}

it("仅列出最近三个可读会话，保留原始顺序和同一时间的次序", () => {
	const rows = [
		child("甲", 1),
		child("乙", 3),
		{ ...child("丙", 5), presence: { kind: "inert" } as const },
		child("丁", 3),
		{ ...child("项目", 6), kind: "pi.coding.project" as KindName },
		child("戊", 4),
	];
	assert.deepEqual(
		recentSessions(rows, session).map((row) => row.name),
		["戊", "乙", "丁"],
	);
	assert.deepEqual(
		rows.map((row) => row.name),
		["甲", "乙", "丙", "丁", "项目", "戊"],
	);
});

it("无可读会话时没有入口，跳过空名和无效时间", () => {
	assert.equal(recentSessions([], session).length, 0);
	assert.equal(recentSessions([child("  ", 1), child("测试", Number.NaN)], session).length, 0);
});

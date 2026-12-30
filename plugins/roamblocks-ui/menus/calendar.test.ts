import assert from "node:assert/strict";
import { it } from "node:test";
import { resultDate } from "./calendar.ts";

it("按本地日历判断跨午夜、跨月和跨年", () => {
	const now = new Date(2026, 2, 1, 0, 1);
	assert.equal(resultDate(new Date(2026, 2, 1, 23, 59).getTime(), now)?.kind, "time");
	assert.equal(resultDate(new Date(2026, 1, 28, 23, 59).getTime(), now)?.kind, "date");
	assert.equal(resultDate(new Date(2025, 11, 31, 23, 59).getTime(), now)?.kind, "year");
	assert.equal(resultDate(new Date(2027, 0, 1).getTime(), now)?.kind, "year");
});

it("无时间、非有限值和超出日期范围的毫秒数省略时间列", () => {
	const now = new Date(2026, 2, 1);
	for (const stamp of [undefined, Number.NaN, Number.POSITIVE_INFINITY, Number.MAX_SAFE_INTEGER]) {
		assert.equal(resultDate(stamp, now), undefined);
	}
});

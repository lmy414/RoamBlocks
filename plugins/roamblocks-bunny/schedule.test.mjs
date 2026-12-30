import assert from "node:assert/strict";
import { test } from "node:test";
import { nextRun } from "./schedule.ts";

function next(expression, after, timezone = "UTC") {
	return new Date(nextRun({ expression, timezone, intervalSeconds: null }, Date.parse(after))).toISOString();
}

test("分钟严格递增，列表、范围、步长及月份和星期名", () => {
	const weekdays = "5,15-55/20 8-10/2 * jan,mar mon-fri";
	assert.equal(next(weekdays, "2027-01-01T08:05:00Z"), "2027-01-01T08:15:00.000Z");
	assert.equal(next(weekdays, "2027-01-01T10:55:01Z"), "2027-01-04T08:05:00.000Z");
	assert.equal(next(weekdays, "2027-01-29T10:55:00Z"), "2027-03-01T08:05:00.000Z");
	assert.equal(next("*/15 * * * *", "2027-01-01T00:14:59.999Z"), "2027-01-01T00:15:00.000Z");
});

test("星期日兼容 0 和 7，日期和星期同时受限时择一匹配", () => {
	for (const sunday of ["0", "7", "sun"]) {
		assert.equal(next(`0 0 1 * ${sunday}`, "2027-01-01T00:00Z"), "2027-01-03T00:00:00.000Z");
		assert.equal(next(`0 0 1 * ${sunday}`, "2027-01-31T00:00Z"), "2027-02-01T00:00:00.000Z");
	}
	assert.equal(next("0 0 29 2 *", "2096-03-01T00:00Z"), "2104-02-29T00:00:00.000Z");
});

test("按时区跨日，支持半小时和 45 分钟偏移", () => {
	assert.equal(next("0 9 * * 1", "2027-01-03T16:00Z", "Asia/Shanghai"), "2027-01-04T01:00:00.000Z");
	assert.equal(next("0 0 * * *", "2027-01-01T00:00Z", "Asia/Kathmandu"), "2027-01-01T18:15:00.000Z");
	assert.equal(next("0 0 * * *", "2027-01-01T00:00Z", "Asia/Kolkata"), "2027-01-01T18:30:00.000Z");
});

test("夏令时跳过缺失时刻，回拨只取第一次", () => {
	const zone = "America/New_York";
	assert.equal(next("30 2 * * *", "2027-03-14T05:00Z", zone), "2027-03-15T06:30:00.000Z");
	assert.equal(next("30 1 * * *", "2027-11-07T04:00Z", zone), "2027-11-07T05:30:00.000Z");
	assert.equal(next("30 1 * * *", "2027-11-07T05:30Z", zone), "2027-11-08T06:30:00.000Z");
	assert.equal(next("30 1 * * *", "2027-11-07T06:01Z", zone), "2027-11-08T06:30:00.000Z");
	assert.equal(next("15 2 * * *", "2027-10-02T14:00Z", "Australia/Lord_Howe"), "2027-10-03T15:15:00.000Z");
});

test("无效日期、字段、步长和时区被拒绝", () => {
	for (const expr of [
		"* * * *",
		"0 0 0 * * *",
		"60 * * * *",
		"1-0 * * * *",
		"*/0 * * * *",
		"*/ * * * *",
		"2, * * * *",
		"0 0 0 * *",
		"0 0 30 2 *",
		"0 0 * 13 *",
		"0 0 * * 8",
	]) {
		assert.throws(() => next(expr, "2027-01-01T00:00Z"));
	}
	assert.throws(() => next("* * * * *", "2027-01-01T00:00Z", "Bad/Zone"));
});

test("错过多轮只取未来时刻，保持短间隔的原始节奏", () => {
	const timing = { expression: null, timezone: "UTC", intervalSeconds: 5 };
	assert.equal(nextRun(timing, 1000), 6000);
	assert.equal(nextRun(timing, 108999, 6000), 111000);
	assert.equal(nextRun(timing, 111000, 6000), 116000);
	assert.throws(() => nextRun({ ...timing, intervalSeconds: 4 }, 0));
	assert.throws(() => nextRun({ ...timing, expression: "* * * * *" }, 0));
});

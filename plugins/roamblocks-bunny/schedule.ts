export type Timing = {
	expression: string | null;
	timezone: string;
	intervalSeconds: number | null;
};

const minute = 60_000;
const day = 1440 * minute;
const months = "jan feb mar apr may jun jul aug sep oct nov dec".split(" ");
const weekdays = "sun mon tue wed thu fri sat".split(" ");

function field(source: string, min: number, max: number, names: string[] = []) {
	const values = new Set<number>();
	function number(token: string) {
		const index = names.indexOf(token.toLowerCase());
		const value = index < 0 ? Number(token) : index + min;
		if ((index < 0 && !/^\d+$/.test(token)) || value < min || value > max) throw new Error("日期字段越界");
		return value;
	}
	for (const item of source.split(",")) {
		const [range, stride, extra] = item.split("/");
		if (!range || extra !== undefined || (stride !== undefined && !/^\d+$/.test(stride))) throw new Error("无效步长");
		const step = Number(stride ?? 1);
		if (!Number.isSafeInteger(step) || step < 1) throw new Error("无效步长");
		const [start, end, tail] = range.split("-");
		if (!start || tail !== undefined) throw new Error("无效范围");
		const first = start === "*" ? min : number(start);
		const last = end !== undefined ? number(end) : start === "*" || stride !== undefined ? max : first;
		if (last < first || (start === "*" && end !== undefined)) throw new Error("无效范围");
		for (let value = first; value <= last; value += step) values.add(value);
	}
	return values;
}

function parse(expression: string) {
	const parts = expression.trim().split(/\s+/);
	const [m, h, d, mo, w] = parts;
	if (parts.length !== 5 || !m || !h || !d || !mo || !w || expression.length > 128) throw new Error("需要五段 cron");
	const minutes = field(m, 0, 59);
	const hours = field(h, 0, 23);
	const dates = field(d, 1, 31);
	const monthsOfYear = field(mo, 1, 12, months);
	const days = field(w, 0, 7, weekdays);
	if (days.delete(7)) days.add(0);
	const times = [];
	for (let hour = 0; hour < 24; hour++) {
		if (!hours.has(hour)) continue;
		for (let i = 0; i < 60; i++) if (minutes.has(i)) times.push((hour * 60 + i) * minute);
	}
	return {
		times,
		matches(date: Date) {
			if (!monthsOfYear.has(date.getUTCMonth() + 1)) return false;
			const byDate = dates.has(date.getUTCDate());
			const byWeekday = days.has(date.getUTCDay());
			return d === "*" || w === "*" ? byDate && byWeekday : byDate || byWeekday;
		},
	};
}

function localClock(timezone: string) {
	const formatter = new Intl.DateTimeFormat("en-GB", {
		timeZone: timezone,
		calendar: "gregory",
		numberingSystem: "latn",
		hourCycle: "h23",
		year: "numeric",
		month: "numeric",
		day: "numeric",
		hour: "numeric",
		minute: "numeric",
		second: "numeric",
	});
	// Use UTC arithmetic on the local calendar fields, then round-trip each candidate.
	return (instant: number) => {
		const parts = Object.fromEntries(
			formatter.formatToParts(instant).map(({ type, value }) => [type, Number(value)]),
		);
		return Date.UTC(parts.year!, parts.month! - 1, parts.day!, parts.hour!, parts.minute!, parts.second!);
	};
}

export function nextRun(timing: Timing, after: number, due = after): number {
	if (timing.intervalSeconds !== null) {
		const seconds = timing.intervalSeconds;
		if (timing.expression !== null || !Number.isInteger(seconds) || seconds < 5 || seconds > 86400)
			throw new Error("短间隔须为 5 至 86400 秒");
		const interval = seconds * 1000;
		return due + (Math.floor((after - due) / interval) + 1) * interval;
	}
	if (!timing.expression) throw new Error("缺少 cron 表达式");
	const { times, matches } = parse(timing.expression);
	const local = localClock(timing.timezone);
	const start = Math.floor(local(after) / day) * day;
	// A Gregorian cycle bounds impossible dates such as February 30.
	for (let date = start; date <= start + 146097 * day; date += day) {
		if (!matches(new Date(date))) continue;
		const offsets = new Set<number>();
		for (const instant of [date - day, date, date + day]) offsets.add(local(instant) - instant);
		for (const time of times) {
			const wall = date + time;
			let first = Infinity;
			for (const offset of offsets) {
				const instant = wall - offset;
				if (instant < first && local(instant) === wall) first = instant;
			}
			// Skip nonexistent times and use only the first occurrence of a repeated minute.
			if (first !== Infinity && first > after) return first;
		}
	}
	throw new Error("没有可执行的日期");
}

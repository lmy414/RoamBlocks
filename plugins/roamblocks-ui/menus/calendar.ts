export function resultDate(timestamp: number | undefined, now: Date) {
	if (timestamp === undefined || !Number.isFinite(timestamp)) return;
	const date = new Date(timestamp);
	if (!Number.isFinite(date.getTime())) return;
	if (date.getFullYear() !== now.getFullYear()) return { date, kind: "year" } as const;
	if (date.getMonth() !== now.getMonth() || date.getDate() !== now.getDate()) {
		return { date, kind: "date" } as const;
	}
	return { date, kind: "time" } as const;
}

export const filters = { recent: "最近", working: "工作中", unread: "未读" } as const;
export type Filter = keyof typeof filters;
export type Status = "failed" | "working" | "unread" | "idle";

const headings = { current: "当前会话", attention: "待查看", working: "工作中", recent: "最近" };
type Group = keyof typeof headings;

// 同组保持 Pi 的最近活动顺序。当前会话只出现一次，切换筛选时也要符合条件。
export function groupRows<T>(
	rows: readonly T[],
	filter: Filter,
	statusOf: (row: T) => Status,
	isCurrent: (row: T) => boolean,
	projectOf?: (row: T) => { id: string; name: string } | undefined,
) {
	const groups: Record<Group, T[]> = { current: [], attention: [], working: [], recent: [] };
	for (const row of rows) {
		const status = statusOf(row);
		if (filter !== "recent" && status !== filter) continue;
		if (isCurrent(row)) groups.current.push(row);
		else if (status === "failed" || status === "unread") groups.attention.push(row);
		else if (status === "working") groups.working.push(row);
		else groups.recent.push(row);
	}
	const names = (Object.keys(groups) as Group[]).filter((key) => groups[key].length);
	return names.flatMap((key) => {
		// 待查看和工作中按时间排。最近一组有多个项目时，按各项目的最新活动分块。
		const batches = new Map<string, { name?: string; rows: T[] }>();
		for (const row of groups[key]) {
			const project = key === "recent" ? projectOf?.(row) : undefined;
			const id = project?.id ?? "";
			const batch = batches.get(id) ?? { name: project?.name, rows: [] };
			batch.rows.push(row);
			batches.set(id, batch);
		}
		let first = true;
		return [...batches.values()].flatMap((batch) =>
			batch.rows.map((row, index) => {
				const heading = names.length > 1 && first ? headings[key] : undefined;
				first = false;
				return { row, heading, project: batches.size > 1 && index === 0 ? batch.name : undefined };
			}),
		);
	});
}

import type { ChildRow, KindName } from "@earendil-works/pi-roam/v1";

// children 包括通往可读地点的中间节点。只有当前地点下可直接打开的会话才有活动时间。
export function recentSessions(rows: readonly ChildRow[], sessionKind: KindName) {
	return rows
		.flatMap(({ kind, name, workspace, presence }) => {
			if (kind !== sessionKind || presence.kind !== "present" || !name.trim()) return [];
			if (!Number.isFinite(presence.touchedAt)) return [];
			return [{ kind, name, workspace, touchedAt: presence.touchedAt }];
		})
		.sort((a, b) => b.touchedAt - a.touchedAt)
		.slice(0, 3);
}

import type { SelectionRow, WorkspaceId } from "@earendil-works/pi-roam/v1";

export type Folder = { project: WorkspaceId; label: string };
export type Profile = {
	id: WorkspaceId;
	sessions: WorkspaceId[];
	engineering?: boolean;
	face?: string;
	name?: string;
	note?: string;
	avatar?: string;
	folders: Folder[];
};
export type Directory = {
	bots: Profile[];
	bunnyAvatar?: string;
	invalid?: boolean;
};
export type Contact = {
	id: WorkspaceId;
	direct: WorkspaceId;
	face?: string;
	name: string;
	note: string;
	avatar?: string;
	folders: Folder[];
};
type Row = Pick<SelectionRow<WorkspaceId>, "row" | "name">;

// Only for detecting a conflict during creation. Never use a display name to select a session.
export function botNameKey(name: string) {
	return name.normalize("NFKC").trim().replace(/\s+/gu, " ").toLowerCase();
}

// Only a person's live Lead marks may provide direct chat targets. Display names and focus never join records.
export function contacts(directory: Directory, marked: readonly Row[], projects: readonly Row[]): Contact[] {
	const live = new Map(marked.map((r) => [r.row, r]));
	const visible = new Set(projects.map((p) => p.row));
	const result: Contact[] = [];
	const used = new Set<WorkspaceId>();
	for (const profile of directory.bots) {
		const rows = [profile.id, ...profile.sessions].flatMap((id) => live.get(id) ?? []);
		if (!rows.length) continue;
		for (const r of rows) used.add(r.row);
		const direct = rows[0];
		// A grant belongs to the Bot. There need not be an open (or even existing) chat in each project.
		const folders = profile.folders.filter((f) => visible.has(f.project));
		result.push({
			id: profile.id,
			direct: direct.row,
			name: profile.name || direct.name || "项目 Bot",
			note: profile.note ?? "",
			avatar: profile.avatar,
			face: profile.face,
			folders,
		});
	}
	for (const r of marked) {
		if (used.has(r.row)) continue;
		used.add(r.row);
		result.push({
			id: r.row,
			direct: r.row,
			name: r.name || "项目 Bot",
			note: "",
			folders: [],
		});
	}
	return result;
}

// FNV-1a, 32 bit. Identity establishes both the drawing and its palette independently of list order.
export function portraitSeed(id: string) {
	let value = 2166136261;
	for (const c of id) value = Math.imul(value ^ c.charCodeAt(0), 16777619);
	return value >>> 0;
}

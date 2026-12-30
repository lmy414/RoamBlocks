const subagent = "pi.subagents.pane";

// SessionTabs.open has no conversation argument. Only menu entries accept an empty route.
export function canReopen(part: string, entries: readonly { part: string }[]) {
	return part !== subagent && entries.some((entry) => entry.part === part);
}

// Pi Roam 1.11: parseAreaGrid prunes tree nodes without a corresponding view.
// Leave the tree, valid tabs and all other slot versions to the host.
export function repairArea(raw: string): string | undefined {
	const record = JSON.parse(raw);
	if (record?.version !== 1) return;
	const views = record.value?.views;
	const pane = `side:${subagent}`;
	const view = views?.[pane];
	if (view?.kind !== "part" || view.part !== subagent || !Array.isArray(view.piece) || view.piece.length) return;
	delete views[pane];
	return JSON.stringify(record);
}

export function repairCurrentArea() {
	try {
		const session = location.pathname.split("/-/")[0]?.split("/").at(-1);
		if (!session || !/^[a-f0-9-]{36}$/i.test(session)) return;
		const suffix = `/-/~side/${subagent}`;
		if (location.pathname.endsWith(suffix)) {
			const main = location.pathname.slice(0, -suffix.length);
			history.replaceState(history.state, "", main + location.search + location.hash);
		}
		for (let i = 0; i < localStorage.length; i++) {
			const key = localStorage.key(i);
			if (!key?.startsWith("pi.page-slot:") || !key.endsWith(`:pi.coding.area:${session}`)) continue;
			const raw = localStorage.getItem(key);
			if (!raw) continue;
			const fixed = repairArea(raw);
			if (fixed && localStorage.getItem(key) === raw) localStorage.setItem(key, fixed);
		}
	} catch {
		// Blocked storage or an unreadable layout must never stop the shell from loading.
	}
}

// A desktop window can start on the project, not on the broken session.
// Limit the sweep to the signed-in person's area slots, never drafts or messages.
export function repairSavedAreas(person: string) {
	const prefix = `pi.page-slot:${person}:pi.coding.area:`;
	try {
		for (let i = 0; i < localStorage.length; i++) {
			const key = localStorage.key(i);
			if (!key?.startsWith(prefix)) continue;
			try {
				const raw = localStorage.getItem(key);
				if (!raw?.includes(`side:${subagent}`)) continue;
				const fixed = repairArea(raw);
				if (fixed && localStorage.getItem(key) === raw) localStorage.setItem(key, fixed);
			} catch {
				// A malformed record must not block recovery of later sessions.
			}
		}
	} catch {
		// Browser storage can be unavailable.
	}
}

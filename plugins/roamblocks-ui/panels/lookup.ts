export function pathParts(path: string) {
	const split = Math.max(path.lastIndexOf("/"), path.lastIndexOf("\\"));
	return { folder: path.slice(0, split + 1), name: path.slice(split + 1) || path };
}

export function matches<T extends { label: string }>(rows: readonly T[], query: string) {
	const words = query.trim().toLowerCase().split(/\s+/u);
	return rows.filter(({ label }) => {
		const text = label.toLowerCase();
		return words.every((word) => text.includes(word));
	});
}

export function nextIndex(current: number, delta: number, total: number) {
	if (!total) return -1;
	return (current + delta + total) % total;
}

export function matches(label: string, query: string) {
	const normalized = label.toLocaleLowerCase();
	return query
		.trim()
		.toLocaleLowerCase()
		.split(/\s+/)
		.every((word) => normalized.includes(word));
}

export function move(count: number, current: number, step: number) {
	return count ? (Math.max(0, current) + step + count) % count : -1;
}

export function searchKey(
	event: Pick<
		KeyboardEvent,
		"key" | "isComposing" | "keyCode" | "altKey" | "ctrlKey" | "metaKey" | "shiftKey" | "defaultPrevented"
	>,
) {
	if (
		event.isComposing ||
		event.keyCode === 229 ||
		event.defaultPrevented ||
		event.altKey ||
		event.ctrlKey ||
		event.metaKey ||
		event.shiftKey
	)
		return;
	return event.key;
}

// 同名分组、双栏和异步刷新都按实际节点保留键盘位置。
const keys = new WeakMap<Element, number>();
let nextKey = 0;
export function keyFor(node: Element) {
	const existing = keys.get(node);
	if (existing !== undefined) return existing;
	const key = nextKey++;
	keys.set(node, key);
	return key;
}

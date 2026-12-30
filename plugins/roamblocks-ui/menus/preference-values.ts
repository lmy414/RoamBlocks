type Value = string | number;
type Option = { readonly value: Value; readonly label: string };

// PickRow 只接受文本。空字符串本身是有效选项，未选择时用一个未占用的标记。
export function pickValues(options: readonly Option[], value: Value | null) {
	const offered = options.map((option) => ({ value: String(option.value), label: option.label }));
	const originals = new Map(options.map((option) => [String(option.value), option.value]));
	let current = value === null ? "\u0000" : String(value);
	if (value === null) {
		while (originals.has(current)) current += "\u0000";
	}
	return { offered, current, originals };
}

export function canPick(options: readonly Option[], current: Value | null, next: Value) {
	return next !== current && options.some((option) => option.value === next);
}

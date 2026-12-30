export type MessagePosition = {
	own: boolean;
	top: number;
	bottom: number;
};

export type Turn = {
	row: number;
	top: number;
	width: number;
};

// 仅用消息的布局尺寸估计轮次长度。开头未加载提问的回复不生成刻度。
export function buildTurns(messages: readonly MessagePosition[]): Turn[] {
	if (messages.length <= 5) return [];
	const turns: Turn[] = [];
	const lengths: number[] = [];
	let shortest = Infinity;
	let longest = 0;
	for (const [row, message] of messages.entries()) {
		if (message.own) {
			turns.push({ row, top: message.top, width: 16 });
			lengths.push(0);
		}
		if (!turns.length) continue;
		const index = turns.length - 1;
		lengths[index] += message.bottom - message.top;
	}
	for (const length of lengths) {
		shortest = Math.min(shortest, length);
		longest = Math.max(longest, length);
	}
	if (shortest !== longest) {
		for (const [index, turn] of turns.entries()) {
			const fraction = (lengths[index] - shortest) / (longest - shortest);
			turn.width = 10 + Math.round(fraction * 48) / 4;
		}
	}
	return turns;
}

export function trackSize(count: number, available: number) {
	const span = Math.min(320, available - 24);
	if (count < 2 || span < 4) return null;
	const step = Math.max(4, Math.min(7, span / (count - 1)));
	return { step, height: 8 + Math.min(span, step * (count - 1)) };
}

export function currentTurn(turns: readonly { top: number }[], top: number, view: number, maximum: number) {
	if (top <= 4) return 0;
	if (maximum - top <= 4) return turns.length - 1;
	const probe = top + view / 4;
	let low = 0;
	let high = turns.length;
	while (low < high) {
		const mid = Math.floor((low + high) / 2);
		if (turns[mid].top <= probe) low = mid + 1;
		else high = mid;
	}
	return Math.max(0, low - 1);
}

export function scrollPosition(top: number, maximum: number, reversed: boolean) {
	return Math.min(maximum, Math.max(0, top)) - (reversed ? maximum : 0);
}

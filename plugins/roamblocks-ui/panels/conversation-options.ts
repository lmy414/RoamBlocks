import type { ConversationPickerProps, PaneConversations } from "@earendil-works/pi-roam/v1/web/sessions";

export type Key = ConversationPickerProps["value"];
export type Option = { value: Key; label: string };

// 顺序和可读范围由 Pi 给出。已离开列表的当前项仍由面板持有。
export function conversationOptions(listed: PaneConversations, value: Key, main: string): Option[] {
	if (listed.kind !== "ready" || listed.conversations[0]?.kind !== "main") return [];
	const options = listed.conversations.map((row) => ({
		value: row.conversation,
		label: row.kind === "main" ? main : row.name,
	}));
	if (!options.some((option) => option.value === value)) options.push({ value, label: value });
	return options.length > 1 ? options : [];
}

export function pickConversation(options: readonly Option[], value: Key, next: string, onPick: ConversationPickerProps["onPick"]) {
	const chosen = options.find((option) => option.value === next);
	if (chosen && chosen.value !== value) onPick(chosen.value);
}

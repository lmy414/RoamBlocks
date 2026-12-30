// Navigation API 只用于同一文档内的跳转，浏览器照常通知 Pi 的路由。
export function historyButtons(
	navigation:
		| {
				readonly currentEntry: Pick<NavigationHistoryEntry, "index" | "key"> | null;
				entries(): readonly Pick<NavigationHistoryEntry, "key" | "sameDocument">[];
				back?: Navigation["back"];
				forward?: Navigation["forward"];
		  }
		| undefined,
) {
	const none = { back: false, forward: false };
	if (!navigation?.currentEntry || typeof navigation.entries !== "function") return none;
	const entries = navigation.entries();
	const index = navigation.currentEntry.index;
	if (index < 0 || entries[index]?.key !== navigation.currentEntry.key) return none;
	return {
		back: entries[index - 1]?.sameDocument === true && typeof navigation.back === "function",
		forward: entries[index + 1]?.sameDocument === true && typeof navigation.forward === "function",
	};
}

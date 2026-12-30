import type { PaneId, PaneTabModel } from "@earendil-works/pi-roam/v1/web/layout";

type CloseTarget = Pick<PaneTabModel, "pane" | "closable">;
export type CloseAction = "closeTab" | "closeOthers" | "closeRight" | "closeAll";

// 每次打开或执行菜单时都按当前组的顺序与关闭权限取目标。
export function closeTargets(tabs: readonly CloseTarget[], pane: PaneId, action: CloseAction): PaneId[] {
	const index = tabs.findIndex((tab) => tab.pane === pane);
	if (index < 0) return [];
	return tabs.flatMap((tab, position) => {
		if (!tab.closable) return [];
		if (action === "closeTab" && position !== index) return [];
		if (action === "closeOthers" && position === index) return [];
		if (action === "closeRight" && position <= index) return [];
		return [tab.pane];
	});
}

// 组菜单只列有实际目标的操作，合并等价的关闭范围。
export function groupActions(tabs: readonly CloseTarget[], shown: PaneId): CloseAction[] {
	const selected = tabs.find((tab) => tab.pane === shown);
	const closable = tabs.filter((tab) => tab.closable);
	if (!selected || !closable.length) return [];
	if (!selected.closable) return ["closeAll"];
	if (closable.length === 1) return ["closeTab"];
	return closeActions(tabs, shown)
		.filter(({ disabled }) => !disabled)
		.map(({ action }) => action);
}

export function closeActions(tabs: readonly CloseTarget[], pane: PaneId) {
	const actions: CloseAction[] = ["closeTab"];
	if (tabs.length > 1) actions.push("closeOthers", "closeRight", "closeAll");
	return actions.map((action) => ({ action, disabled: closeTargets(tabs, pane, action).length === 0 }));
}

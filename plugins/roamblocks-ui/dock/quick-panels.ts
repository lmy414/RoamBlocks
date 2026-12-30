import type { SessionTab } from "@earendil-works/pi-roam/v1/web/coding";

export const leadPart = "dev.roamblocks.lead.lead";
export const stepsPart = "pi.transcript.steps";

type Candidate = { part: string; view?: Pick<SessionTab, "pane"> };

// 只在六个入口同时可用时取舍。档案一旦打开，就保留到标签关闭，切换焦点不会改变顺序。
export function selectQuickPanels<T extends Candidate>(candidates: readonly T[]) {
	if (candidates.length <= 5) return candidates;
	const lead = candidates.find(({ part }) => part === leadPart);
	const overflow = lead?.view ? stepsPart : leadPart;
	return candidates.filter(({ part }) => part !== overflow).slice(0, 5);
}

export function hasMoreUnread(opened: readonly Pick<SessionTab, "pane" | "unseen">[], quick: readonly Candidate[]) {
	return opened.some((view) => view.unseen && !quick.some((panel) => panel.view?.pane === view.pane));
}

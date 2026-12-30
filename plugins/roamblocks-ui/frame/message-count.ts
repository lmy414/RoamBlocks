import type { SessionId } from "@earendil-works/pi-roam/v1";

const hidden = '[hidden], [inert], [aria-hidden="true"], [data-pane-kept], [data-subagents-pane]';
const bodySelector = '[data-pane-body][data-pane="transcript"]';
const scrollerSelector = "[data-transcript-scroller]";
const articleSelector =
	"article:is([data-transcript-user], [data-transcript-answer]):not([data-transcript-call], [data-transcript-activity], [data-transcript-nested])";
const structure =
	"[data-pane-body], [data-transcript-session], [data-transcript], [data-transcript-scroller], [data-selectable]";
const visibility = ["hidden", "inert", "aria-hidden", "data-pane-kept", "data-subagents-pane", "style"];

function visible(node: Element) {
	if (node.closest(hidden)) return false;
	const { display, visibility } = getComputedStyle(node);
	return display !== "none" && visibility !== "hidden" && visibility !== "collapse";
}

function mainRows(area: HTMLElement, session: SessionId) {
	const bodies = area.querySelectorAll<HTMLElement>(`${bodySelector}:not([data-pane-body] *)`);
	if (bodies.length !== 1 || !visible(bodies[0])) return null;
	const body = bodies[0];
	if (
		body.closest("[data-coding-area]") !== area ||
		body.closest("[data-coding-session]")?.getAttribute("data-coding-session") !== session
	)
		return null;
	const scrollers = Array.from(body.querySelectorAll<HTMLElement>(scrollerSelector)).filter(
		(node) =>
			node.closest("[data-pane-body]") === body &&
			!node.parentElement?.closest(scrollerSelector) &&
			!node.closest("[data-subagents-pane], [data-pane-kept]"),
	);
	if (scrollers.length !== 1 || !visible(scrollers[0])) return null;
	const scroller = scrollers[0];
	const owner = scroller.closest("[data-transcript-session]");
	if (owner && owner.getAttribute("data-transcript-session") !== session) return null;
	const section = scroller.closest("[data-transcript]");
	if (section && (!body.contains(section) || !visible(section) || section.parentElement?.closest("[data-transcript]")))
		return null;
	const lists = scroller.querySelectorAll<HTMLElement>(":scope > [data-selectable]");
	return lists.length === 1 && visible(lists[0]) ? lists[0] : null;
}

function isMessage(row: Element) {
	if (!row.matches('[data-row-key]:not([data-row-key=""], [data-row-key="edge"])') || !visible(row)) return false;
	const articles = row.querySelectorAll(`:scope > ${articleSelector}`);
	return articles.length === 1 && articles[0].hasChildNodes() && visible(articles[0]);
}

type Summary = { count: number; sidebar: "expanded" | "collapsed" } | null;

// 只观察当前聊天栏和所属区。行集合增量更新，不读取消息文本、输入值或历史。
export function observeLoaded(target: HTMLElement, session: SessionId, render: (summary: Summary) => void) {
	const area = target.closest<HTMLElement>("[data-coding-area]");
	const app = area?.closest<HTMLElement>('[data-coding-app="desktop"]');
	const band = target.closest<HTMLElement>("[data-pane-tabs]");
	if (!area || !app || !band) return;
	const root = document.documentElement;
	const rows = new Set<Element>();
	let list: HTMLElement | null = null;
	let stopped = false;
	let sidebar: Element | null = null;

	const publish = () => {
		if (
			root.dataset.rbLayout !== "A" ||
			!rows.size ||
			!target.isConnected ||
			band.dataset.paneSolo !== "transcript" ||
			(!target.closest("[data-active]") && target.getAttribute("aria-selected") !== "true") ||
			!visible(target) ||
			(target.clientWidth > 0 && target.clientWidth < 360)
		) {
			render(null);
			return;
		}
		if (!sidebar || sidebar.matches("[hidden], [inert]")) {
			render(null);
			return;
		}
		render({ count: rows.size, sidebar: sidebar.hasAttribute("data-collapsed") ? "collapsed" : "expanded" });
	};
	const sync = () => {
		const next =
			root.dataset.rbLayout === "A" && band.dataset.paneSolo === "transcript" ? mainRows(area, session) : null;
		if (list !== next) {
			list = next;
			rows.clear();
			if (list) for (const row of list.children) if (isMessage(row)) rows.add(row);
		}
		publish();
	};
	const stop = () => {
		stopped = true;
		changes.disconnect();
		controls.disconnect();
		sizes.disconnect();
		rows.clear();
		render(null);
	};
	const safely = (work: () => void) => {
		if (stopped) return;
		try {
			work();
		} catch {
			stop();
		}
	};

	const changes = new MutationObserver((records) =>
		safely(() => {
			if (root.dataset.rbLayout !== "A") return;
			const dirty = new Set<Element>();
			let refresh = false;
			for (const record of records) {
				const node = record.target;
				if (!(node instanceof Element)) continue;
				if (list && node === list && record.type === "childList") {
					for (const child of [...record.removedNodes, ...record.addedNodes]) {
						if (child instanceof Element) dirty.add(child);
					}
				} else if (list?.contains(node) && node !== list) {
					if (node.parentElement === list) dirty.add(node);
					else if (
						node.parentElement?.parentElement === list &&
						node.matches("article") &&
						(record.type === "attributes" || rows.has(node.parentElement) !== node.hasChildNodes())
					) {
						dirty.add(node.parentElement);
					}
				} else if (record.type === "attributes") {
					if (
						node.matches(structure) ||
						node.contains(list) ||
						node === band ||
						node.contains(target) ||
						(!list && node.closest(bodySelector) && !node.closest(scrollerSelector))
					)
						refresh = true;
				} else {
					if (node.closest(scrollerSelector)) continue;
					for (const child of [...record.addedNodes, ...record.removedNodes]) {
						if (child instanceof Element && (child.matches(structure) || child.querySelector(structure)))
							refresh = true;
					}
				}
			}
			for (const row of dirty) {
				if (list && row.parentElement === list && isMessage(row)) rows.add(row);
				else rows.delete(row);
			}
			if (refresh) sync();
			else if (dirty.size) publish();
		}),
	);
	const watchSidebar = () => {
		controls.disconnect();
		controls.observe(root, { attributes: true, attributeFilter: ["data-rb-layout"] });
		controls.observe(app, { childList: true });
		const rails = app.querySelectorAll(":scope > [data-coding-sidebar]");
		sidebar = rails.length === 1 ? rails[0] : null;
		if (sidebar)
			controls.observe(sidebar, { attributes: true, attributeFilter: ["data-collapsed", "hidden", "inert"] });
	};
	const controls = new MutationObserver((records) =>
		safely(() => {
			if (records.some((record) => record.target === app)) watchSidebar();
			if (records.some((record) => record.target === root)) sync();
			else publish();
		}),
	);
	const sizes = new ResizeObserver(() => safely(publish));
	safely(() => {
		changes.observe(area, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				...visibility,
				"data-pane",
				"data-pane-body",
				"data-pane-solo",
				"data-active",
				"aria-selected",
				"data-transcript-session",
				"data-transcript",
				"data-transcript-scroller",
				"data-selectable",
				"data-row-key",
				"data-transcript-user",
				"data-transcript-answer",
			],
		});
		watchSidebar();
		sizes.observe(target);
		sync();
	});
	return stop;
}

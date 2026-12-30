import { titleCenter } from "./title-geometry.ts";

// 纵向堆叠共用整个聊天区。横向分屏只取聊天所属组，忽略折叠或缩放隐藏的相邻栏。
function horizontalBounds(area: HTMLElement, band: HTMLElement) {
	const group = band.closest<HTMLElement>("[data-pane-group]") ?? band;
	for (let parent = band.parentElement; parent && parent !== area; parent = parent.parentElement) {
		if (parent.dataset.direction !== "row") continue;
		for (const child of parent.children) {
			if (!child.matches("[data-share]") || child.contains(band) || child.matches("[hidden], [inert]")) continue;
			const style = getComputedStyle(child);
			if (style.display !== "none" && style.visibility !== "hidden" && child.getBoundingClientRect().width > 0) {
				return group;
			}
		}
	}
	// 独占时计入浮轨留位。读取区域边框盒，不从当前窗口或按钮宽度推算。
	return area;
}

export function positionTitle(target: HTMLElement, identity: HTMLElement) {
	const area = target.closest<HTMLElement>("[data-coding-area]");
	const band = target.closest<HTMLElement>("[data-pane-tabs]");
	if (!area || !band) return;
	const root = document.documentElement;
	const group = band.closest<HTMLElement>("[data-pane-group]");
	const viewport = window.visualViewport;
	const clear = () => {
		if (!identity.hasAttribute("data-rb-frame-center")) return;
		identity.removeAttribute("data-rb-frame-center");
		identity.style.removeProperty("--rb-frame-center");
	};
	const measure = () => {
		if (root.dataset.rbLayout !== "A" || band.dataset.paneSolo !== "transcript" || !identity.isConnected || !target.isConnected) {
			clear();
			return;
		}
		const anchor = horizontalBounds(area, band);
		const bounds = anchor.getBoundingClientRect();
		const content = identity.getBoundingClientRect();
		const count = identity.querySelector<HTMLElement>("[data-rb-frame-count]");
		const labelWidth = count?.scrollWidth ?? 0;
		const center = titleCenter(bounds, content, Math.max(labelWidth, content.width / 4));
		if (center === null) {
			clear();
			return;
		}
		const value = `${(center * 100).toFixed(4)}%`;
		if (identity.style.getPropertyValue("--rb-frame-center") !== value) {
			identity.style.setProperty("--rb-frame-center", value);
		}
		const mode = anchor === area ? "area" : "group";
		if (identity.dataset.rbFrameCenter !== mode) identity.dataset.rbFrameCenter = mode;
	};
	const update = () => {
		try {
			measure();
		} catch {
			clear();
		}
	};
	const sizes = new ResizeObserver(update);
	const watchShare = (node: Element) => {
		if (node.matches("[data-share]")) changes.observe(node, { attributes: true, attributeFilter: ["hidden", "style"] });
	};
	const changes = new MutationObserver((records) => {
		for (const record of records) {
			if (!(record.target instanceof HTMLElement) || record.target.dataset.direction !== "row") continue;
			for (const node of record.addedNodes) if (node instanceof Element) watchShare(node);
		}
		update();
	});
	const stop = () => {
		sizes.disconnect();
		changes.disconnect();
		window.removeEventListener("resize", update);
		viewport?.removeEventListener("resize", update);
		clear();
	};
	try {
		sizes.observe(area, { box: "border-box" });
		if (group) sizes.observe(group);
		sizes.observe(band);
		sizes.observe(target);
		sizes.observe(identity);
		changes.observe(root, { attributes: true, attributeFilter: ["data-rb-layout", "style"] });
		changes.observe(band, { attributes: true, attributeFilter: ["data-pane-solo", "style", "data-shell-top"] });
		changes.observe(identity, {
			attributes: true,
			attributeFilter: ["data-rb-frame-meta", "data-rb-frame-count"],
			childList: true,
			subtree: true,
		});
		for (let parent = band.parentElement; parent && parent !== area; parent = parent.parentElement) {
			if (!parent.matches('[data-direction="row"]')) continue;
			changes.observe(parent, { childList: true, attributes: true, attributeFilter: ["data-direction"] });
			for (const child of parent.children) watchShare(child);
		}
		window.addEventListener("resize", update);
		viewport?.addEventListener("resize", update);
		update();
	} catch {
		stop();
	}
	return stop;
}

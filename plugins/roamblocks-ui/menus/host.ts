import { toneClass } from "../shared/index.ts";

export const app = '[data-coding-app="desktop"], [data-coding-app="phone"]';
const menu =
	":is([data-coding-menu],[data-coding-context-menu],[data-coding-new-menu],[data-coding-add-menu],[data-coding-inbox-menu],[data-command-more-popup],[data-composer-send-menu],[data-pane-menu],[data-things-row-menu],[data-keys-tools-popup],[data-files-file-menu],[data-files-viewer-menu],[data-files-folder-menu],[data-files-listing-menu],[data-terminals-menu],[data-terminals-new-menu],[role=menu]:has([data-pick-option]))[role=menu]";
const popup =
	":is([data-coding-elevated-popup],[data-coding-things-popup],[data-composer-more-popup],[data-sessions-where-popup],[data-things-confirm-popover],[data-figure-detail])";
const framed =
	"[data-sheet-frame]:has([data-things-add-thing],[data-things-move],[data-things-manage],[data-coding-inbox-detail],[data-transcript-context-sheet],[data-coding-session-settings-drawer],[data-things-settings])";
const small = ":is([data-things-confirm],[data-things-row-sheet],[data-pick-sheet],[data-command-menu])";
const dialog = `${framed}[data-sheet-frame=modal],${small}:not(:has([data-things-drawer-handle],[data-command-handle]))`;
const request = "[data-request-pane]:has([data-coding-inbox-detail]),[data-coding-inbox-detail]";
const dropdown = ":is([data-providers-models],[data-providers-levels],[role=listbox]:has([data-pick-option]))";
const page = ":is([data-things-settings],[data-coding-inbox])";
const roots = [menu, popup, framed, small, request, dropdown, page].join(",");
const menuClasses = toneClass("menu-content").split(/\s+/);
const projectRow = toneClass("list-cell").split(/\s+/);
const projectItem = "[data-command-row]:has(> [data-command-hint])";

const dialogParts = [
	// 确认框的标题与正文是同级元素，只有取消和确认共用一个按钮组。
	["[data-things-confirm] > div > h2,[data-things-confirm-popover] > h2", "dialog-title"],
	["[data-things-confirm] > div > p:first-of-type,[data-things-confirm-popover] > p:first-of-type", "dialog-body"],
	["div:has(> [data-things-confirm-cancel]):has(> [data-things-confirm-go])", "dialog-footer"],
	// 原生行菜单的标题可换成重命名输入框。抽屉的拖拽条独立于标题。
	["[data-things-row-sheet] > div:has(> div > :is(h2,[data-things-row-rename]))", "dialog-header"],
	["[data-things-row-sheet] > div > div > h2", "dialog-title"],
	["[data-things-row-sheet] > div:has(> ul,> [data-providers-models],> [data-things-pick-sheet])", "dialog-body"],
	// 命令面板只有查找表单和结果滚动区。状态播报由 Pi 隐藏。
	["[data-command-menu] > form[role=search]", "dialog-header"],
	["[data-command-menu] > form[role=search] + div:has([role=listbox],[data-command-empty])", "dialog-body"],
	// SheetFrame 和 RequestPane 的导航可能代替可见标题。
	[
		"[data-sheet-frame] > div:has(> [data-sheet-close]),[data-request-pane] > div:has(> [data-sheet-close])",
		"dialog-header",
	],
	[
		"[data-sheet-frame] > div:has(> [data-sheet-close]):not(:has([data-coding-inbox-next],[data-coding-inbox-previous])) h2,[data-request-pane] > div:has(> [data-sheet-close]) h3",
		"dialog-title",
	],
	[
		"[data-sheet-frame] > div:has(> [data-transcript-context-sheet],> [data-things-add-thing],> [data-things-move],> [data-things-manage],> [data-coding-session-settings-drawer])",
		"dialog-body",
	],
	["[data-things-head],[data-coding-inbox-detail] > header,[data-figure-detail] > section > header", "dialog-header"],
	[
		"[data-things-name],[data-coding-inbox-detail] > header h2,[data-figure-detail] > section > header > :is(h2,h3)",
		"dialog-title",
	],
	["[data-coding-inbox-detail],[data-figure-detail] > section > dl,[data-things-head] > div > p", "dialog-body"],
	["[data-coding-inbox-detail] div:has(> button[type=button] + button):not(:has(> :not(button)))", "dialog-footer"],
] as const;
const parts = [
	[menu, "menu-content"],
	[
		"[role=menuitem],[role=menuitemradio],[role=menuitemcheckbox],[data-command-row],[data-search-hit]:not(:has([data-rb-command-result]))",
		"menu-item",
	],
	["[role=separator]:not([data-orientation=vertical])", "separator"],
	["[data-key-caps] kbd", "kbd"],
	[popup, "popover-content"],
	[dialog, "dialog-content"],
	...dialogParts,
	[dropdown, "select-content"],
	["[data-providers-model],[data-providers-level],[data-pick-option][role=option]", "select-item"],
	["[data-things-settings] [role=combobox]:not(input)", "select-trigger"],
	[
		"[data-command-menu] form[role=search] input,[data-providers-search],[data-things-settings] input:is([type=text],[type=search]),[data-things-row-rename]",
		"input",
	],
	["[data-coding-inbox] :has(> [role=tabpanel])", "tabs"],
	["[data-coding-inbox] [role=tablist]", "tabs-list"],
	["[data-coding-inbox] [role=tab]", "tabs-trigger"],
	["[data-coding-inbox] [role=tabpanel]", "tabs-panel"],
	["[data-coding-inbox-empty]", "empty-state"],
	["[data-coding-inbox-empty] h3", "empty-state-title"],
	[
		"[data-coding-inbox-row],[data-things-settings] li > :is(button,a,[data-iconless],[data-tone]):not([data-things-row-more])",
		"list-cell",
	],
] as const;

// 只给 Pi 的原节点加配方。按区域增量处理，避免每条流式消息都扫描全页。
export function bindHost(coding: Element, fail: () => void) {
	const attached = new Map<Element, { name: string; added: string[]; hadClass: boolean }>();
	const marker = "data-rb-menu-part";

	function detach(node: Element) {
		const entry = attached.get(node);
		if (!entry) return;
		node.classList.remove(...entry.added);
		if (!entry.hadClass && !node.classList.length) node.removeAttribute("class");
		if (node.getAttribute(marker) === entry.name) node.removeAttribute(marker);
		attached.delete(node);
	}

	function attach(node: Element, name: string) {
		const old = attached.get(node);
		if (old?.name === name) {
			if (old.added.some((token) => !node.classList.contains(token))) node.classList.add(...old.added);
			return;
		}
		if (old) detach(node);
		if (
			node.hasAttribute(marker) ||
			node.closest(
				".shell-side,[data-rb-settings-index],[data-rb-inbox-find],[data-rb-search-tools],[data-rb-preference-row],[data-rb-preference-menu]",
			)
		)
			return;
		const classes = toneClass(name).split(/\s+/).filter(Boolean);
		// 其他插件已经接管的 Tone 菜单及其后代由原插件负责。
		const ownMenu = node.closest("[role=menu]");
		if (ownMenu && !attached.has(ownMenu) && menuClasses.every((token) => ownMenu.classList.contains(token))) return;
		if (node.matches("[data-command-row]") && projectRow.every((token) => node.classList.contains(token))) return;
		if (
			node.matches(projectItem) &&
			document.querySelector("[data-rb-start-enabled]") &&
			document.querySelector("[data-coding-start-composer] [data-coding-where]")
		)
			return;
		const added = classes.filter((token) => !node.classList.contains(token));
		if (classes.length < 2 || node.classList.contains(classes[1])) return;
		attached.set(node, { name, added, hadClass: node.hasAttribute("class") });
		node.setAttribute(marker, name);
		node.classList.add(...added);
	}

	function sync(root: Element) {
		const active = new Map<Element, string>();
		if (
			root.isConnected &&
			root.matches(roots) &&
			(!root.matches(page) || (coding.contains(root) && root.closest("main")) || root.closest(framed))
		) {
			for (const [selector, name] of parts) {
				if (root.matches(selector)) active.set(root, name);
				for (const node of root.querySelectorAll(selector)) {
					if (node.closest(roots) === root) active.set(node, name);
				}
			}
		}
		for (const node of attached.keys()) {
			if (root.contains(node) && !active.has(node) && (!node.closest(roots) || node.closest(roots) === root))
				detach(node);
		}
		for (const [node, name] of active) attach(node, name);
	}
	const observer = new MutationObserver((records) => {
		try {
			const changed = new Set<Element>();
			for (const record of records) {
				const target = record.target;
				if (!(target instanceof Element)) continue;
				if (record.type === "attributes") {
					const entry = attached.get(target);
					if (
						target.matches("[data-command-row]") &&
						projectRow.every((token) => target.classList.contains(token))
					) {
						detach(target);
					} else if (entry?.added.some((token) => !target.classList.contains(token))) attach(target, entry.name);
					continue;
				}
				const parent = target.closest(roots);
				if (parent) changed.add(parent);
				for (const node of record.addedNodes) {
					if (!(node instanceof Element)) continue;
					if (node.matches(roots)) changed.add(node);
					for (const root of node.querySelectorAll(roots)) changed.add(root);
				}
				for (const node of record.removedNodes) {
					if (!(node instanceof Element)) continue;
					for (const part of attached.keys()) if (node.contains(part) && !part.isConnected) detach(part);
				}
			}
			for (const root of changed) sync(root);
			if (changed.size) {
				for (const part of attached.keys()) if (!part.closest(roots)) detach(part);
			}
		} catch {
			stop();
			fail();
		}
	});
	function stop() {
		observer.disconnect();
		for (const node of attached.keys()) detach(node);
	}
	try {
		for (const root of document.querySelectorAll(roots)) sync(root);
		observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["class"] });
	} catch (error) {
		stop();
		throw error;
	}
	return stop;
}

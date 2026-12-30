// The rail owns the links, fold controls, role marks and menus. Decorate the existing
// names only. No parallel workspace queries or reconstruction of the tree.
const names = "[data-coding-row-name], [data-coding-archived-name]";
const letters = new Intl.Segmenter(undefined, { granularity: "grapheme" });

export function initial(name: string) {
	return letters.segment(name.trim()).containing(0)?.segment ?? "·";
}

/** One observer per mounted rail, including renames, pinned and lazily opened rows. */
export function watchNames(browse: HTMLElement) {
	const mark = (name: Element) => {
		const text = name.textContent ?? "";
		const row = name.closest("[data-coding-item-of], [data-coding-pinned-item], [data-coding-archived-row]");
		if (!row) return;
		if (!row.matches('[data-coding-item-of="place"]')) name.setAttribute("data-rb-initial", initial(text));
		if (!name.hasAttribute("title") || name.hasAttribute("data-rb-title")) {
			name.setAttribute("title", text);
			name.setAttribute("data-rb-title", "");
		}
	};
	const add = (root: Element) => {
		if (root.matches(names)) mark(root);
		root.querySelectorAll(names).forEach(mark);
	};
	const observer = new MutationObserver((changes) => {
		for (const change of changes) {
			const target = change.target;
			const name = (target instanceof Element ? target : target.parentElement)?.closest(names);
			if (name) mark(name);
			for (const node of change.addedNodes) if (node instanceof Element) add(node);
		}
	});
	add(browse);
	observer.observe(browse, { childList: true, subtree: true, characterData: true });
	return () => {
		observer.disconnect();
		for (const name of browse.querySelectorAll("[data-rb-initial], [data-rb-title]")) {
			name.removeAttribute("data-rb-initial");
			if (name.hasAttribute("data-rb-title")) {
				name.removeAttribute("data-rb-title");
				name.removeAttribute("title");
			}
		}
	};
}

// 只归还本次添加的类。Pi 替换按钮或候选项时，旧节点也要归还。
export function bindControls(root: HTMLElement, recipes: ReadonlyMap<string, string>, onFailure: () => void) {
	const owned = new Map<HTMLElement, Set<string>>();
	function release(node: HTMLElement, classes: Set<string>) {
		node.classList.remove(...classes);
		owned.delete(node);
	}

	function sync() {
		const active = new Set<HTMLElement>();
		for (const [selector, recipe] of recipes) {
			const nodes = root.matches(selector) ? [root] : root.querySelectorAll<HTMLElement>(selector);
			for (const node of nodes) {
				if (node.closest("[data-composer], [data-suggestions]") !== root) continue;
				active.add(node);
				const added = recipe.split(/\s+/).filter((name) => name && !node.classList.contains(name));
				if (added.length) {
					node.classList.add(...added);
					owned.set(node, new Set([...(owned.get(node) ?? []), ...added]));
				}
			}
		}
		for (const [node, classes] of owned) {
			if (!active.has(node)) release(node, classes);
		}
	}

	const observer = new MutationObserver((changes) => {
		// 略过正文编辑和无关的样式变化。Pi 重写按钮类名时补回丢失的配方。
		const changed = changes.some(({ target, type }) => {
			if (!(target instanceof HTMLElement)) return false;
			if (type === "childList") return !target.closest("[data-message]");
			const classes = owned.get(target);
			return classes && [...classes].some((name) => !target.classList.contains(name));
		});
		if (!changed) return;
		try {
			sync();
		} catch {
			cleanup();
			onFailure();
		}
	});
	function cleanup() {
		observer.disconnect();
		for (const [node, classes] of owned) release(node, classes);
	}
	try {
		sync();
		observer.observe(root, { childList: true, subtree: true, attributes: true, attributeFilter: ["class"] });
	} catch (error) {
		cleanup();
		throw error;
	}
	return cleanup;
}

// Elanor 有结果时关联 listbox，空结果时关联弹层本身。只跟随当前编辑器的真实关联。
export function bindSuggestions(editor: HTMLElement, recipes: ReadonlyMap<string, string>, onFailure: () => void) {
	const doc = editor.ownerDocument;
	let popup: HTMLElement | null = null;
	let release: (() => void) | undefined;
	const observer = new MutationObserver(sync);

	function sync() {
		try {
			const id = editor.getAttribute("aria-controls");
			const target = id && doc.activeElement === editor ? doc.getElementById(id) : null;
			const candidate = target?.closest<HTMLElement>("[data-suggestions]") ?? null;
			// 锚点离开裁剪区时，Elanor 隐藏弹层并暂停键盘选择。
			const visible = candidate && !candidate.closest("[hidden], [data-closed], [data-anchor-hidden]");
			const next = visible ? candidate : null;
			if (popup === next) return;
			release?.();
			popup = next;
			release = popup ? bindControls(popup, recipes, onFailure) : undefined;
		} catch {
			cleanup();
			onFailure();
		}
	}

	function cleanup() {
		observer.disconnect();
		editor.removeEventListener("focus", sync);
		editor.removeEventListener("blur", sync);
		release?.();
		release = undefined;
		popup = null;
	}

	observer.observe(editor, { attributes: true, attributeFilter: ["aria-controls"] });
	editor.addEventListener("focus", sync);
	editor.addEventListener("blur", sync);
	sync();
	return cleanup;
}

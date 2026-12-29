// Elanor 0.3.0 Composer.Prompt writes the submitted text to a hidden textarea.
// React DOM 19.3 updateTextarea mirrors value to defaultValue. Chromium replaces the child
// text node on each such write, invalidating :has() up to the window and forcing layout in
// the shell's tab observer. Keep that same node. Never intercept value or editable events.
function stableText(field: HTMLTextAreaElement) {
	const native = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "defaultValue");
	if (!native?.get || !native.set || Object.hasOwn(field, "defaultValue") || !Object.isExtensible(field)) return;
	const write = native.set;
	function update(this: HTMLTextAreaElement, value: unknown) {
		const text = this.firstChild;
		if (typeof value === "string" && text instanceof Text && text.nextSibling === null) {
			text.data = value;
		} else {
			// Preserve the browser's initialization and type-conversion behavior.
			write.call(this, value);
		}
	}
	if (!Reflect.defineProperty(field, "defaultValue", { configurable: true, get: native.get, set: update })) return;
	return () => {
		if (Object.getOwnPropertyDescriptor(field, "defaultValue")?.set === update)
			Reflect.deleteProperty(field, "defaultValue");
	};
}

// The frozen RoamBlocks v12 desktop toolbar uses a relational selector for a
// single visibility rule. In Chromium changing data-composing then invalidates
// the full transcript, even when the toolbar is in a different pane.
// Match only that rule in our own stylesheet. Leave Pi and unknown versions alone.
const composing = "data-rb-composing";
const legacy =
	/^\[data-composer-field\]:has\(\[data-message\]\[data-composing\]\) (\.chord_[\da-f]+_composer_shortcut button)$/;

function shortcuts() {
	try {
		for (const sheet of document.styleSheets) {
			if (!sheet.href || !/\/roamblocks-ui~composer\.[\da-f.]+\.css$/.test(sheet.href)) continue;
			for (const group of sheet.cssRules) {
				if (!(group instanceof CSSMediaRule) || group.conditionText !== "(pointer: fine)") continue;
				for (const rule of group.cssRules) {
					if (!(rule instanceof CSSStyleRule) || rule.style.cssText !== "visibility: hidden;") continue;
					const original = rule.selectorText;
					const match = legacy.exec(original);
					if (!match) continue;
					const local = `[data-composer-field][${composing}] ${match[1]}`;
					rule.selectorText = local;
					return () => {
						if (rule.selectorText === local) rule.selectorText = original;
					};
				}
			}
		}
	} catch {
		// A read-only stylesheet keeps its original behavior.
	}
}

// The same native composer can be in a session behind Bunny, a project or a task.
// Observe just the focused prompt. Never capture composition, input or key events.
export function bindWriting() {
	let release: (() => void) | undefined;
	let restore: (() => void) | undefined;
	function blur() {
		release?.();
		release = undefined;
	}
	function bind(element: EventTarget | null) {
		blur();
		if (!(element instanceof HTMLElement)) return;
		if (element instanceof HTMLTextAreaElement && element.matches("[data-rb-home] [data-rb-draft]")) {
			release = stableText(element);
			return;
		}
		if (!element.matches("[data-message][contenteditable=true]")) return;
		const group = element.closest("[data-composer] > [data-composer-field]");
		const field = group?.querySelector<HTMLTextAreaElement>(':scope > textarea[aria-hidden="true"][tabindex="-1"]');
		if (!group || !field) return;
		const unbind = stableText(field);
		restore ??= shortcuts();
		if (!restore) {
			release = unbind;
			return;
		}
		const sync = () => group.toggleAttribute(composing, element.hasAttribute("data-composing"));
		const observer = new MutationObserver(sync);
		observer.observe(element, { attributeFilter: ["data-composing"] });
		sync();
		release = () => {
			observer.disconnect();
			group.removeAttribute(composing);
			unbind?.();
		};
	}
	const focus = (e: FocusEvent) => bind(e.target);
	document.addEventListener("focusin", focus);
	document.addEventListener("focusout", blur);
	bind(document.activeElement);
	return () => {
		document.removeEventListener("focusin", focus);
		document.removeEventListener("focusout", blur);
		blur();
		restore?.();
	};
}

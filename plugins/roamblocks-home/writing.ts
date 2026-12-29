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
		if (typeof value === "string" && value && text instanceof Text && text.nextSibling === null) {
			text.data = value;
		} else {
			// Preserve the browser's empty, initialization and type-conversion behavior.
			write.call(this, value);
		}
	}
	if (!Reflect.defineProperty(field, "defaultValue", { configurable: true, get: native.get, set: update })) return;
	return () => {
		if (Object.getOwnPropertyDescriptor(field, "defaultValue")?.set === update)
			Reflect.deleteProperty(field, "defaultValue");
	};
}

// Scope the adapter to this desk's focused composer. A different DOM or a newer editor
// falls back to standard textarea behavior. No global hook or document observer.
export function bindWriting(desk: HTMLDialogElement) {
	let release: (() => void) | undefined;
	function bind(element: EventTarget | null) {
		release?.();
		release = undefined;
		if (!(element instanceof HTMLElement) || !desk.contains(element)) return;
		const field =
			element instanceof HTMLTextAreaElement && element.hasAttribute("data-rb-draft")
				? element
				: element.matches("[data-rb-direct] [data-message][contenteditable]")
					? element
							.closest("[data-composer-field]")
							?.querySelector<HTMLTextAreaElement>(':scope > textarea[aria-hidden="true"][tabindex="-1"]')
					: null;
		if (field) release = stableText(field);
	}
	const focus = (e: FocusEvent) => bind(e.target);
	desk.addEventListener("focusin", focus);
	bind(desk.ownerDocument.activeElement);
	return () => {
		desk.removeEventListener("focusin", focus);
		release?.();
	};
}

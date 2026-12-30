import { Composer } from "@earendil-works/elanor-react";
import { AutoAwesomeIcon, createPortal, KeyboardArrowDownIcon, SmartToyIcon } from "@earendil-works/pi-roam/v1/web";
import { type RefObject, useLayoutEffect, useRef, useState } from "react";
import { toneClass } from "../shared/index.ts";
import styles from "./composer.module.css";
import { ContextGauge, type Reading, readGauge } from "./context-gauge.tsx";

const sourceMark = "data-rb-attach-source";
const unavailable = ':disabled, [data-disabled], [aria-disabled="true"], [inert], [aria-hidden="true"]';

type Attachment = {
	button: HTMLButtonElement;
	input: HTMLInputElement;
	label: string;
	accept: string;
	multiple: boolean;
	capture: "user" | "environment" | boolean;
};

function attachment(panel: HTMLElement, group: HTMLElement): Attachment | undefined {
	const buttons = panel.querySelectorAll<HTMLButtonElement>(
		":scope > [data-composer-field] button[data-composer-attach]",
	);
	if (buttons.length !== 1) return;
	const button = buttons[0];
	const input = button.previousElementSibling;
	const label = button.getAttribute("aria-label");
	if (!label || !button.parentElement?.contains(group) || button.matches(unavailable)) return;
	if (button.parentElement.closest('[hidden], [inert], [aria-hidden="true"]')) return;
	if (button.hidden && !button.hasAttribute(sourceMark)) return;
	if (!(input instanceof HTMLInputElement) || input.type !== "file" || !input.hidden || input.disabled) return;
	const capture = input.getAttribute("capture");
	return {
		button,
		input,
		label,
		accept: input.accept,
		multiple: input.multiple,
		capture: capture === "user" || capture === "environment" ? capture : capture !== null,
	};
}

function sameAttachment(a?: Attachment, b?: Attachment) {
	return (
		a?.button === b?.button &&
		a?.input === b?.input &&
		a?.label === b?.label &&
		a?.accept === b?.accept &&
		a?.multiple === b?.multiple &&
		a?.capture === b?.capture
	);
}

function Paperclip() {
	return (
		<svg
			aria-hidden="true"
			viewBox="0 0 16 16"
			fill="none"
			stroke="currentColor"
			strokeWidth="1.4"
			strokeLinecap="round"
		>
			<path d="M11.5 5.5 5.9 11a1.55 1.55 0 0 1-2.2-2.2l6.7-6.7a2.7 2.7 0 0 1 3.8 3.8l-7.3 7.3a3.8 3.8 0 0 1-5.4-5.4l6-6" />
		</svg>
	);
}

function Attach({ source, group }: { source: Attachment; group: HTMLElement }) {
	const ref = useRef<HTMLButtonElement>(null);
	useLayoutEffect(() => {
		const button = ref.current;
		const origin = source.button;
		const panel = group.closest<HTMLElement>("[data-composer]");
		if (!button) return;
		if (!panel || button.disabled || !sameAttachment(source, attachment(panel, group))) {
			button.hidden = true;
			return;
		}
		button.hidden = false;
		const focused = origin.ownerDocument.activeElement === origin;
		origin.setAttribute(sourceMark, "");
		origin.hidden = true;
		if (focused) button.focus({ preventScroll: true });
		return () => {
			if (!origin.hasAttribute(sourceMark)) return;
			origin.removeAttribute(sourceMark);
			origin.hidden = false;
			if (origin.isConnected && !origin.disabled && button.ownerDocument.activeElement === button) {
				origin.focus({ preventScroll: true });
			}
		};
	}, [source, group]);
	return (
		<Composer.Attach
			ref={ref}
			aria-label={source.label}
			title={source.label}
			data-rb-attach=""
			data-variant="ghost"
			data-size="sm"
			className={toneClass("btn", styles.attach)}
			accept={source.accept}
			multiple={source.multiple}
			capture={source.capture}
		>
			<Paperclip />
		</Composer.Attach>
	);
}

function picker(panel: HTMLElement, selector: string) {
	const buttons = panel.querySelectorAll<HTMLButtonElement>(
		`:scope > [data-composer-footer] button[data-providers-picker="pick"]${selector}`,
	);
	return buttons.length === 1 ? buttons[0] : null;
}

function PickerIcons({ button, thinking = false }: { button: HTMLButtonElement; thinking?: boolean }) {
	const Icon = thinking ? AutoAwesomeIcon : SmartToyIcon;
	return createPortal(
		<>
			<span className={styles.symbol} aria-hidden="true" data-rb-picker-icon="">
				<Icon />
			</span>
			<span className={styles.arrow} aria-hidden="true" data-rb-picker-arrow="">
				<KeyboardArrowDownIcon />
			</span>
		</>,
		button,
	);
}

export function useNativeTools(group: RefObject<HTMLDivElement | null>, active: boolean) {
	const [source, setSource] = useState<Attachment>();
	const [model, setModel] = useState<HTMLButtonElement | null>(null);
	const [thinking, setThinking] = useState<HTMLButtonElement | null>(null);
	const [gauge, setGauge] = useState<Reading | null>(null);
	useLayoutEffect(() => {
		const host = group.current;
		const panel = host?.closest<HTMLElement>("[data-composer]");
		if (!active || !host || !panel) {
			setSource(undefined);
			setModel(null);
			setThinking(null);
			setGauge(null);
			return;
		}
		function update() {
			if (!host || !panel) return;
			const next = attachment(panel, host);
			if (next?.button.hasAttribute(sourceMark) && !next.button.hidden) next.button.hidden = true;
			setSource((old) => (sameAttachment(old, next) ? old : next));
			setModel(picker(panel, "[data-providers-model-trigger]"));
			setThinking(picker(panel, "[data-providers-thinking]"));
			try {
				const reading = readGauge(panel);
				setGauge((old) =>
					old?.button === reading?.button && old?.value === reading?.value && old?.semantic === reading?.semantic
						? old
						: reading,
				);
			} catch {
				setGauge(null);
			}
		}
		const observer = new MutationObserver((changes) => {
			if (changes.some(({ target }) => target instanceof Element && !target.closest("[data-message]"))) update();
		});
		observer.observe(panel, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"disabled",
				"aria-disabled",
				"data-disabled",
				"inert",
				"hidden",
				"aria-hidden",
				"aria-label",
				"data-figure",
				"data-figure-loading",
				"data-figure-value",
				"data-semantic",
				"aria-valuenow",
				"aria-valuemin",
				"aria-valuemax",
				"multiple",
				"accept",
				"capture",
			],
		});
		update();
		return () => observer.disconnect();
	}, [group, active]);
	return (
		<>
			{source && group.current && <Attach source={source} group={group.current} />}
			{model && <PickerIcons button={model} />}
			{thinking && <PickerIcons button={thinking} thinking />}
			{gauge && <ContextGauge {...gauge} />}
		</>
	);
}

import { createPortal } from "@earendil-works/pi-roam/v1/web";
import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { ToneButton } from "../shared/index.ts";
import { RailIcon } from "./icons.tsx";

const search = "[data-command-menu-button]";
const create = "[data-coding-new]";
type Entry = { button: HTMLButtonElement; label: string };
type Actions = { host: HTMLElement; search: Entry | undefined; create: Entry | undefined };

function entry(host: HTMLElement, selector: string): Entry | undefined {
	const matches = host.querySelectorAll(selector);
	const button = matches[0];
	if (matches.length !== 1 || !(button instanceof HTMLButtonElement) || button.disabled) return;
	const label = button.getAttribute("aria-label")?.trim() || button.textContent?.trim();
	if (label) return { button, label };
}

// Pi 的新建入口根据权限决定打开起始页还是添加面板。只接管同一栏中唯一、可操作的按钮。
export function Header({ scope, children }: { scope: HTMLDivElement; children: ReactNode }) {
	const [actions, setActions] = useState<Actions>();
	const [layout, setLayout] = useState(() => document.documentElement.dataset.rbLayout);
	const focus = useRef<number | undefined>(undefined);
	const aside = scope.closest<HTMLElement>("aside[data-coding-sidebar]");
	const bottom = layout === "A" && aside && scope.closest("[data-coding-rail-scroll]") ? aside : null;
	const target = bottom ?? actions?.host;
	useLayoutEffect(() => {
		const root = document.documentElement;
		const observer = new MutationObserver(() => {
			if (root.dataset.rbLayout === layout) return;
			const active = document.activeElement;
			const controls = active?.closest("[data-rb-controls]");
			if (controls && target?.contains(controls) && active instanceof HTMLButtonElement) {
				focus.current = [...controls.querySelectorAll("button")].indexOf(active);
			}
			setLayout(root.dataset.rbLayout);
		});
		observer.observe(root, { attributes: true, attributeFilter: ["data-rb-layout"] });
		return () => observer.disconnect();
	}, [layout, target]);

	useLayoutEffect(() => {
		const index = focus.current;
		focus.current = undefined;
		if (index === undefined || document.activeElement !== document.body) return;
		target?.querySelectorAll<HTMLButtonElement>("[data-rb-controls] button")[index]?.focus({ preventScroll: true });
	}, [target]);
	const [failed, setFailed] = useState(false);
	useLayoutEffect(() => {
		const rail = scope.closest("[data-coding-rail]");
		if (!rail) return;
		let previous: HTMLElement | null | undefined;
		const update = () => {
			try {
				const host = rail.querySelector<HTMLElement>(":scope > [data-coding-rail-actions]");
				if (host !== previous) {
					observer.disconnect();
					observer.observe(rail, { childList: true });
					if (host) {
						observer.observe(host, {
							childList: true,
							subtree: true,
							attributes: true,
							attributeFilter: ["disabled", "aria-label"],
						});
					}
					previous = host;
				}
				setActions(host ? { host, search: entry(host, search), create: entry(host, create) } : undefined);
			} catch {
				observer.disconnect();
				setFailed(true);
			}
		};
		const observer = new MutationObserver(update);
		update();
		return () => observer.disconnect();
	}, [scope]);

	if (!actions || failed) return children;
	function activate(host: HTMLElement, target: Entry, selector: string) {
		try {
			if (!host.isConnected || entry(host, selector)?.button !== target.button) return setFailed(true);
			target.button.click();
		} catch {
			setFailed(true);
		}
	}
	const { host, search: find, create: add } = actions;
	return (
		<>
			{createPortal(
				<>
					<Width host={host} layout={layout} />
					{!bottom && children}
					{find && (
						<ToneButton
							data-rb-search=""
							variant="ghost"
							size="sm"
							aria-label={find.label}
							title={find.label}
							// 搜索以按下之前的焦点为命令作用域。
							onPointerDown={(event) => event.preventDefault()}
							onClick={() => activate(host, find, search)}
						>
							<RailIcon kind="search" layout={layout} />
						</ToneButton>
					)}
					{add && (
						<ToneButton
							data-rb-new=""
							variant="ghost"
							size="sm"
							aria-label={add.label}
							title={add.label}
							onClick={() => activate(host, add, create)}
						>
							<RailIcon kind="new" layout={layout} />
						</ToneButton>
					)}
				</>,
				host,
			)}
			{bottom && createPortal(<div data-rb-sidebar-bottom="">{children}</div>, bottom)}
		</>
	);
}

// 临时预览只改变样式。拖动或按方向键调整分隔线时，Pi 的宽度立即接管。
function Width({ host, layout }: { host: HTMLElement; layout: string | undefined }) {
	const [reference, setReference] = useState(() => layout === "A");
	const aside = host.closest<HTMLElement>("aside[data-coding-sidebar]");
	useLayoutEffect(() => setReference(layout === "A"), [layout]);

	useLayoutEffect(() => {
		if (!reference || !aside) return;
		const width = aside.style.getPropertyValue("--rail-width");
		const observer = new MutationObserver(() => {
			if (width !== aside.style.getPropertyValue("--rail-width")) setReference(false);
		});
		observer.observe(aside, { attributes: true, attributeFilter: ["style"] });
		const splitter = aside.nextElementSibling;
		const resize = (event: Event) => {
			if (event instanceof KeyboardEvent && event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
			if (event instanceof MouseEvent && !event.buttons) return;
			// Pi 先按当前显示宽度测量，再交还宽度控制。
			queueMicrotask(() => setReference(false));
		};
		if (splitter?.hasAttribute("data-coding-splitter")) {
			splitter.addEventListener("pointermove", resize);
			splitter.addEventListener("keydown", resize);
		}
		return () => {
			observer.disconnect();
			splitter?.removeEventListener("pointermove", resize);
			splitter?.removeEventListener("keydown", resize);
		};
	}, [aside, reference]);

	if (!aside) return null;
	const label = reference ? "恢复原侧栏宽度" : "侧栏参考宽度 271 px";
	return (
		<ToneButton
			data-rb-width=""
			aria-pressed={reference}
			title={label}
			aria-label={label}
			variant="ghost"
			size="sm"
			onClick={() => setReference(!reference)}
		>
			<RailIcon kind="width" layout={layout} />
		</ToneButton>
	);
}

import { DockToRightIcon } from "@earendil-works/pi-roam/v1/web";
import { useLayoutEffect, useState } from "react";
import { ToneButton } from "../shared/index.ts";

const dockSelector = "[data-rb-dock]";
const toggleSelector = "button[data-rb-dock-toggle]";
const watched = ".shell-here, .shell-strip-toggle-end, [data-coding-area], [data-rb-dock], [data-rb-dock-toggle]";

export function footerArea(host: HTMLElement) {
	const originals = host.querySelectorAll(":scope > .shell-strip-slot > .shell-strip-toggle-end");
	const footers = document.querySelectorAll(".shell-here");
	if (!originals.length || originals.length !== footers.length) return null;
	const area = footers[0]?.closest("[data-coding-area]");
	return area && [...footers].every((footer) => footer.closest("[data-coding-area]") === area) ? area : null;
}

function findToggle(host: HTMLElement) {
	const area = footerArea(host);
	if (!area) return null;
	const docks = area.querySelectorAll<HTMLElement>(dockSelector);
	if (docks.length !== 1 || docks[0]?.closest("[data-coding-area]") !== area) return null;
	const buttons = docks[0].querySelectorAll<HTMLButtonElement>(toggleSelector);
	return buttons.length === 1 ? buttons[0] : null;
}

function visible(button: HTMLButtonElement) {
	return (
		button.isConnected &&
		!button.disabled &&
		button.getClientRects().length > 0 &&
		getComputedStyle(button).visibility === "visible" &&
		!button.closest("[hidden], [inert]")
	);
}

// Shell 把所有页脚的开关放到一个全局容器。只有归属唯一且工具栏可用时才接管。
export function DockSwitch({ host }: { host: HTMLElement }) {
	const [expanded, setExpanded] = useState<boolean | null>(null);
	useLayoutEffect(() => {
		let current: HTMLButtonElement | null = null;
		const refresh = () => {
			try {
				const state = current && visible(current) ? current.getAttribute("aria-expanded") : null;
				setExpanded(state === "true" ? true : state === "false" ? false : null);
			} catch {
				setExpanded(null);
			}
		};
		const sizes = new ResizeObserver(refresh);
		const update = () => {
			try {
				const next = host.isConnected ? findToggle(host) : null;
				if (current !== next) {
					sizes.disconnect();
					current = next;
					if (current) sizes.observe(current);
				}
				refresh();
			} catch {
				sizes.disconnect();
				current = null;
				setExpanded(null);
			}
		};
		const observer = new MutationObserver((records) => {
			for (const record of records) {
				if (
					record.type === "attributes" &&
					record.target instanceof Element &&
					(record.target.matches(watched) || record.target.contains(current))
				) {
					update();
					return;
				}
				for (const node of [...record.addedNodes, ...record.removedNodes]) {
					if (node instanceof Element && (node.matches(watched) || node.querySelector(watched))) {
						update();
						return;
					}
				}
			}
		});
		observer.observe(document.body, {
			subtree: true,
			childList: true,
			attributes: true,
			attributeFilter: [
				"aria-expanded",
				"disabled",
				"hidden",
				"inert",
				"data-rb-dock",
				"data-rb-dock-toggle",
				"data-coding-area",
			],
		});
		window.addEventListener("resize", refresh);
		update();
		return () => {
			observer.disconnect();
			sizes.disconnect();
			window.removeEventListener("resize", refresh);
		};
	}, [host]);
	if (expanded === null) return null;
	const label = expanded ? "收起右侧栏" : "展开右侧栏";
	return (
		<ToneButton
			variant="ghost"
			size="sm"
			aria-label={label}
			title={label}
			aria-expanded={expanded}
			data-rb-frame-toggle=""
			onClick={() => {
				try {
					const button = findToggle(host);
					if (button && visible(button)) button.click();
					else setExpanded(null);
				} catch {
					setExpanded(null);
				}
			}}
		>
			<DockToRightIcon aria-hidden="true" />
		</ToneButton>
	);
}

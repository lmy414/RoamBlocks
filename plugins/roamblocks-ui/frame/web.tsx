import { defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import {
	AutoAwesomeIcon,
	Components,
	componentOf,
	createPortal,
	Menu,
	pageHold,
	plugin,
	useNarrowViewport,
	usePageSlot,
	usePopup,
	ViewAgendaIcon,
} from "@earendil-works/pi-roam/v1/web";
import { PaneTab, PaneTabBar } from "@earendil-works/pi-roam/v1/web/layout";
import { Component, type ReactNode, useLayoutEffect, useState } from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import { DockSwitch, footerArea } from "./dock.tsx";
import styles from "./frame.module.css";
import { FrameBand } from "./pane-band.tsx";
import { FrameTab, tabMessages } from "./pane-tab.tsx";
import { CurrentTitle } from "./title.tsx";

const welcome = plugin("dev.roamblocks.shell").component<Record<string, never>>("assistant-welcome");
const layouts = ["A", "B", "C"] as const;
type Layout = (typeof layouts)[number];
const names = { A: "标准", B: "紧凑", C: "舒展" };
const layoutSlot = plugin("dev.roamblocks.frame").pageSlot<Layout>("layout", {
	initial: "A",
	stored: { version: 1, parse: (value) => layouts.find((layout) => layout === value) },
});

export default defineFacet((_host, self) => {
	pageHold(self, Frame);
	self.contribute(Translations, tabMessages.translations);
	self.contribute(Components, [
		componentOf(welcome, Welcome, { replaces: true }),
		componentOf(PaneTab, FrameTab, { replaces: true }),
		componentOf(PaneTabBar, FrameBand, { replaces: true }),
	]);
});

class Guard extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? null : this.props.children;
	}
}

function Frame() {
	return (
		<>
			<Guard>
				<LayoutControl />
			</Guard>
			<Guard>
				<CurrentTitle />
			</Guard>
		</>
	);
}

function useMenuHost() {
	const narrow = useNarrowViewport();
	const [host, setHost] = useState<HTMLElement | null>(null);
	const [shared, setShared] = useState(false);
	useLayoutEffect(() => {
		const selector = narrow ? '[data-coding-app="phone"] [data-coding-strip]' : ".shell-strip-end";
		const watched = narrow
			? "[data-coding-strip]"
			: ".shell-strip-end, .shell-here, .shell-strip-toggle-end, [data-coding-area]";
		let current: HTMLElement | null | undefined;
		let sharedArea: boolean | undefined;
		const update = () => {
			const targets = document.querySelectorAll<HTMLElement>(selector);
			const target = targets.length === 1 ? targets[0] : null;
			if (target !== current) {
				current = target;
				setHost(target);
			}
			const next =
				!narrow &&
				target !== null &&
				footerArea(target) !== null &&
				target.querySelectorAll(":scope > .shell-strip-slot > .shell-strip-toggle-end").length > 1;
			if (next !== sharedArea) {
				sharedArea = next;
				setShared(next);
			}
		};
		const observer = new MutationObserver((records) => {
			// 流式消息中的文本和普通节点不会触发全页查询或状态更新。
			for (const record of records) {
				for (const node of [...record.addedNodes, ...record.removedNodes]) {
					if (node instanceof Element && (node.matches(watched) || node.querySelector(watched))) {
						update();
						return;
					}
				}
			}
		});
		observer.observe(document.body, { childList: true, subtree: true });
		update();
		return () => observer.disconnect();
	}, [narrow]);
	return { host, shared };
}

function LayoutControl() {
	const [layout, choose] = usePageSlot(layoutSlot);
	const { host, shared } = useMenuHost();
	const popup = usePopup();
	useLayoutEffect(() => {
		const root = document.documentElement;
		const previous = root.dataset.rbLayout;
		root.dataset.rbLayout = layout;
		return () => {
			if (root.dataset.rbLayout !== layout) return;
			if (previous === undefined) delete root.dataset.rbLayout;
			else root.dataset.rbLayout = previous;
		};
	}, [layout]);

	if (!host) return null;
	const label = `工作台排版 · ${layout} ${names[layout]}`;
	return createPortal(
		<ToneScope className={styles.control} data-shared-area={shared ? "" : undefined}>
			{host.matches(".shell-strip-end") && (
				<Guard>
					<DockSwitch host={host} />
				</Guard>
			)}
			<Menu.Root popup={popup}>
				<Menu.Trigger render={<ToneButton aria-label={label} title={label} variant="ghost" size="sm" />}>
					<ViewAgendaIcon aria-hidden="true" />
				</Menu.Trigger>
				<Menu.Portal>
					<Menu.Positioner align="end" sideOffset={4}>
						<Menu.Popup className={toneClass("menu-content", styles.menu)} aria-label="工作台排版">
							{layouts.map((value) => (
								<Menu.Item
									className={toneClass("menu-item", styles.item)}
									key={value}
									aria-current={value === layout ? "true" : undefined}
									onClick={() => choose(value)}
								>
									{value} · {names[value]}
								</Menu.Item>
							))}
						</Menu.Popup>
					</Menu.Positioner>
				</Menu.Portal>
			</Menu.Root>
		</ToneScope>,
		host,
	);
}

function Welcome() {
	return (
		<Guard>
			<span className={styles.welcome} data-lead-welcome="">
				<AutoAwesomeIcon aria-hidden="true" />
				今天聊点什么？
			</span>
		</Guard>
	);
}

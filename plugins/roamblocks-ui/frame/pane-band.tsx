import { Tabs } from "@earendil-works/elanor-react";
import {
	DescriptionIcon,
	Menu,
	MoreHorizIcon,
	useComponent,
	useMessages,
	usePopup,
} from "@earendil-works/pi-roam/v1/web";
import {
	messages,
	type PaneId,
	PaneTab,
	type PaneTabBarProps,
	PaneTabMenu,
} from "@earendil-works/pi-roam/v1/web/layout";
import { Component, Fragment, useLayoutEffect, useRef } from "react";
import { ToneButton, toneClass } from "../shared/index.ts";
import styles from "./frame.module.css";
import { FrameTab, PlainTab, tabMessages } from "./pane-tab.tsx";
import { closeTargets, groupActions } from "./tab-actions.ts";
import { cutEdges, revealOffset } from "./tab-scroll.ts";

export class FrameBand extends Component<PaneTabBarProps, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return <BandContent {...this.props} fallback={this.state.failed} />;
	}
}

function BandContent({
	band,
	tabs,
	actions,
	end,
	focused,
	insertBefore,
	fallback,
}: PaneTabBarProps & { fallback: boolean }) {
	const { t } = useMessages(messages);
	const RegisteredTab = useComponent(PaneTab);
	const Tab = fallback ? PlainTab : (RegisteredTab ?? FrameTab);
	const NativeMenu = useComponent(PaneTabMenu);
	const active = tabs.find((tab) => tab.active)?.pane;
	const scroll = useRef<HTMLDivElement>(null);
	const previous = useRef<PaneTabBarProps["tabs"]>([]);
	const lastActive = useRef<PaneId | undefined>(undefined);
	const insert = <span className={styles.insert} data-pane-insert="" aria-hidden="true" />;

	useLayoutEffect(() => {
		const viewport = scroll.current;
		const list = viewport?.firstElementChild;
		if (!viewport || !list) return;
		const mark = () => {
			const cut = cutEdges(viewport.getBoundingClientRect(), list.getBoundingClientRect());
			if (cut === viewport.getAttribute("data-cut")) return;
			if (cut) viewport.dataset.cut = cut;
			else delete viewport.dataset.cut;
		};
		if (typeof ResizeObserver === "undefined") return;
		const sizes = new ResizeObserver(() => {
			// 尺寸变化才重新定位。滚动事件只更新渐隐标记，保留手动滚动。
			if (lastActive.current !== undefined) reveal(viewport, lastActive.current);
			mark();
		});
		sizes.observe(viewport);
		sizes.observe(list);
		viewport.addEventListener("scroll", mark, { passive: true });
		mark();
		return () => {
			sizes.disconnect();
			viewport.removeEventListener("scroll", mark);
		};
	}, []);

	useLayoutEffect(() => {
		const before = previous.current;
		previous.current = tabs;
		const added = before.length ? tabs.find((tab) => !before.some((old) => old.pane === tab.pane)) : undefined;
		const renamed = tabs.some((tab, index) => before[index]?.pane === tab.pane && before[index].title !== tab.title);
		// 新开的后台标签也要进入视野。常规切换时将当前标签移入可见区。
		const target = active === lastActive.current && !renamed ? added?.pane : active;
		lastActive.current = active;
		if (target !== undefined) reveal(scroll.current, target);
	}, [active, tabs]);

	const show = (pane: PaneId) => {
		reveal(scroll.current, pane);
		actions.show(pane);
	};

	return (
		<div
			{...band}
			className={styles.band}
			data-rb-frame-band={fallback ? "fallback" : "tone"}
			data-focused={focused ? "" : undefined}
			data-pane-solo={tabs.length === 1 ? tabs[0].pane : undefined}
		>
			<Tabs.Root value={active ?? null} className={fallback ? styles.tabs : toneClass("tabs", styles.tabs)}>
				<div className={styles.scroller} ref={scroll} data-rb-frame-scroll="">
					<Tabs.List
						aria-label={t("tabs")}
						className={fallback ? styles.list : toneClass("tabs-list", styles.list)}
						onFocus={(event) => {
							const pane = event.target.closest<HTMLElement>("[data-pane-tab]")?.dataset.paneTab;
							if (pane) reveal(scroll.current, pane);
						}}
					>
						{tabs.map((tab, index) => (
							<Fragment key={tab.pane}>
								{insertBefore === tab.pane && insert}
								<Tab tab={tab} tabs={tabs} index={index} actions={actions} />
							</Fragment>
						))}
						{insertBefore === null && insert}
					</Tabs.List>
				</div>
			</Tabs.Root>
			{end != null && (
				<span data-pane-group-end="" className={styles.end}>
					{end}
				</span>
			)}
			{active !== undefined &&
				(fallback ? (
					NativeMenu && (
						<NativeMenu
							tabs={tabs.map((tab) => ({ ...tab, icon: undefined }))}
							shown={active}
							onShow={show}
							onClose={actions.close}
						/>
					)
				) : (
					<GroupMenu tabs={tabs} shown={active} onShow={show} onClose={actions.close} />
				))}
		</div>
	);
}

// 只滚动本组，避免选择标签时带动外层分屏或会话的滚动位置。
function reveal(viewport: HTMLDivElement | null, pane: string) {
	if (!viewport) return;
	const tab = Array.from(viewport.querySelectorAll<HTMLElement>("[data-pane-tab]")).find(
		(node) => node.dataset.paneTab === pane,
	);
	if (!tab) return;
	const shift = revealOffset(viewport.getBoundingClientRect(), tab.getBoundingClientRect());
	if (shift) viewport.scrollLeft += shift;
}

function GroupMenu({
	tabs,
	shown,
	onShow,
	onClose,
}: {
	tabs: PaneTabBarProps["tabs"];
	shown: PaneId;
	onShow: (pane: PaneId) => void;
	onClose: PaneTabBarProps["actions"]["close"];
}) {
	const { t } = useMessages(tabMessages);
	const { t: layoutText } = useMessages(messages);
	const popup = usePopup();
	const close = groupActions(tabs, shown);
	if (tabs.length === 1 && !close.length) return null;
	return (
		<Menu.Root popup={popup}>
			<Menu.Trigger
				render={
					<ToneButton
						variant="ghost"
						size="sm"
						className={styles.group}
						aria-label={layoutText("groupMenu")}
						data-pane-group-menu=""
					/>
				}
			>
				<MoreHorizIcon aria-hidden="true" />
			</Menu.Trigger>
			<Menu.Portal>
				<Menu.Positioner align="end" sideOffset={4}>
					<Menu.Popup
						data-pane-menu={shown}
						data-rb-frame-group=""
						className={toneClass("menu-content", styles.menu)}
					>
						{tabs.length > 1 &&
							tabs.map((tab) => {
								const Icon = tab.icon ?? DescriptionIcon;
								return (
									<Menu.Item
										key={tab.pane}
										className={toneClass("menu-item", styles.item)}
										aria-current={tab.pane === shown ? "true" : undefined}
										data-pane-pick={tab.pane}
										onClick={() => onShow(tab.pane)}
										title={tab.title}
										icon={<Icon />}
										endAdornment={
											tab.unseen ? (
												<span aria-hidden="true" className={styles.dot} data-pane-unseen={tab.pane} />
											) : undefined
										}
									>
										<span className={styles.pick}>{tab.title}</span>
										{tab.unseen && <span className={styles.unseenLabel}>, {t("unseen")}</span>}
									</Menu.Item>
								);
							})}
						{tabs.length > 1 && close.length > 0 && <Menu.Separator />}
						{close.map((action) => (
							<Menu.Item
								key={action}
								className={toneClass("menu-item", styles.item)}
								onClick={() => {
									const targets = closeTargets(tabs, shown, action);
									if (targets.length) onClose(targets);
								}}
							>
								{t(action)}
							</Menu.Item>
						))}
					</Menu.Popup>
				</Menu.Positioner>
			</Menu.Portal>
		</Menu.Root>
	);
}

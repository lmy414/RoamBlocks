import { Tooltip } from "@base-ui/react/tooltip";
import { defineFacet } from "@earendil-works/pi-roam/v1";
import {
	AddIcon,
	AppsIcon,
	ChatBubbleIcon,
	type Command,
	createPortal,
	Menu,
	useCommandKeys,
	useKindIcon,
	usePopup,
	useRegistry,
} from "@earendil-works/pi-roam/v1/web";
import { type SessionTab, type SessionTabs, useSessionTabs } from "@earendil-works/pi-roam/v1/web/coding";
import { Commands } from "@earendil-works/pi-roam/v1/web/kit";
import { composerPart, SessionParts } from "@earendil-works/pi-roam/v1/web/transcript";
import {
	Component,
	type ReactElement,
	type ReactNode,
	useEffect,
	useLayoutEffect,
	useRef,
	useState,
	useSyncExternalStore,
} from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import styles from "./dock.module.css";
import { dockPlugin } from "./plugin.ts";
import { hasMoreUnread, leadPart, selectQuickPanels, stepsPart } from "./quick-panels.ts";
import { RailIcon, type RailIconName } from "./rail-icon.tsx";

export default defineFacet((_host, self) => {
	composerPart(self, { slot: "controls", part: dockPlugin.id("rail"), component: Dock });
});

class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? null : this.props.children;
	}
}

function Dock() {
	return (
		<Boundary>
			<Anchor />
		</Boundary>
	);
}

function Anchor() {
	const tabs = useSessionTabs();
	return tabs ? <DockAnchor tabs={tabs} /> : null;
}

type AnchorEntry = {
	main: boolean;
	setOwner: (group: AnchorGroup | null) => void;
};

type Fold = { folded: boolean; last?: SessionTab["pane"] };
type AnchorGroup = {
	entries: Set<AnchorEntry>;
	fold: Fold;
	compact: boolean;
};

const groups = new WeakMap<HTMLElement, AnchorGroup>();

function selectOwner(group: AnchorGroup) {
	const entries = [...group.entries];
	const owner = entries.find((entry) => entry.main) ?? entries[0];
	for (const entry of entries) entry.setOwner(entry === owner ? group : null);
}

const desktop = "(min-width: 960px)";
function watchWidth(change: () => void) {
	const media = matchMedia(desktop);
	media.addEventListener("change", change);
	return () => media.removeEventListener("change", change);
}

// 主对话和子代理共用会话区域。仅用隐藏标记判断编辑器归属，所有控件都在区域内。
export function DockAnchor({ tabs }: { tabs: SessionTabs }) {
	const wide = useSyncExternalStore(watchWidth, () => matchMedia(desktop).matches);
	const marker = useRef<HTMLSpanElement>(null);
	const [owner, setOwner] = useState<AnchorGroup | null>(null);
	const area = tabs.area;

	useEffect(() => {
		const element = area.current;
		if (!element?.closest("[data-coding-app]") || !marker.current) return;
		const group = groups.get(element) ?? { entries: new Set<AnchorEntry>(), fold: { folded: false }, compact: false };
		groups.set(element, group);
		const entry = { main: !marker.current.closest("[data-subagents-pane]"), setOwner };
		group.entries.add(entry);
		selectOwner(group);
		return () => {
			group.entries.delete(entry);
			if (group.entries.size === 0) groups.delete(element);
			else selectOwner(group);
		};
	}, [area]);

	// 窄屏由 Pi 接手。保留本区域的把手偏好，分屏交给原生布局恢复。
	useLayoutEffect(() => {
		if (owner && !wide) owner.fold = { folded: false };
	}, [owner, wide]);

	return (
		<>
			<span hidden ref={marker} />
			{wide && owner && area.current?.closest('[data-coding-app="desktop"]')
				? createPortal(<Rail tabs={tabs} group={owner} />, area.current)
				: null}
		</>
	);
}

const panels: readonly { part: string; icon: RailIconName; command?: string }[] = [
	{ part: "pi.files.pane", icon: "folder", command: "pi.files.browse" },
	{ part: "pi.terminals.pane", icon: "terminal", command: "pi.terminals.open" },
	{ part: "pi.vcs.changes", icon: "branch" },
	{ part: "dev.roamblocks.bunny.desk", icon: "board" },
	{ part: leadPart, icon: "person" },
	{ part: stepsPart, icon: "steps" },
];

// 原生放大时让 Pi 独占布局。只观察外层分屏，避免跟随消息和嵌套面板的变化。
function useZoomed(area: SessionTabs["area"]) {
	const [zoomed, setZoomed] = useState(false);
	useLayoutEffect(() => {
		const layout = area.current?.querySelector(":scope > [data-pane-layout]");
		if (!layout) return;
		const root = layout.firstElementChild;
		if (!root) return;
		const update = () => setZoomed(root.hasAttribute("data-zoomed"));
		const observer = new MutationObserver(update);
		observer.observe(root, { attributes: true, attributeFilter: ["data-zoomed"] });
		update();
		return () => observer.disconnect();
	}, [area]);
	return zoomed;
}

function Hint({ label, children, shortcut }: { label: string; children: ReactElement; shortcut?: Command<unknown> }) {
	return (
		<Tooltip.Root>
			<Tooltip.Trigger render={children} delay={300} />
			<Tooltip.Portal>
				<Tooltip.Positioner side="left" sideOffset={10} className={styles.positioner}>
					<Tooltip.Popup className={toneClass("tooltip-content", styles.hint)}>
						{label}
						{shortcut && <Shortcut command={shortcut} />}
					</Tooltip.Popup>
				</Tooltip.Positioner>
			</Tooltip.Portal>
		</Tooltip.Root>
	);
}

function Shortcut({ command }: { command: Command<unknown> }) {
	const keys = useCommandKeys(command);
	return keys ? <kbd className={toneClass("kbd", styles.keys)}>{keys}</kbd> : null;
}

function Rail({ tabs, group }: { tabs: SessionTabs; group: AnchorGroup }) {
	const parts = useRegistry(SessionParts);
	const commands = useRegistry(Commands);
	const [compact, setCompact] = useState(group.compact);
	const zoomed = useZoomed(tabs.area);
	const popup = usePopup();
	const iconOf = useKindIcon();
	const [fold, setFold] = useState(group.fold);
	const transcript = tabs.views.find((view) => view.kind === "transcript");
	const opened = tabs.views.filter((view) => view.kind !== "transcript");
	const focused = opened.find((view) => view.pane === tabs.shown)?.pane;
	const last = opened.find((view) => view.pane === fold.last);
	const [visible, setVisible] = useState<readonly string[]>([]);
	// 焦点只有一个，每个分屏都能显示自己的活动标签。仅检查本会话的外层分屏。
	useLayoutEffect(() => {
		const layout = tabs.area.current?.querySelector(":scope > [data-pane-layout]");
		const panes = layout ? [...layout.querySelectorAll("[data-pane-body][data-pane]")] : [];
		const active = panes
			.filter((pane) => pane.closest("[data-pane-layout]") === layout)
			.map((pane) => pane.getAttribute("data-pane") ?? "");
		setVisible((previous) =>
			previous.length === active.length && previous.every((id, i) => id === active[i]) ? previous : active,
		);
	}, [tabs]);
	const folded = fold.folded && !zoomed && tabs.shown === transcript?.pane && opened.length > 0;
	const expanded = !folded && opened.length > 0;

	// 原生切换到侧栏后再回聊天时，保持分屏展开。路由可能晚于收起操作更新。
	useLayoutEffect(() => {
		if (zoomed || !opened.length || focused) {
			const next = { folded: false, last: focused };
			group.fold = next;
			setFold(next);
		}
	}, [group, zoomed, opened.length, focused]);

	// 同一事件内的编辑器交接和顶栏代理都应读到最近一次操作。
	function changeFold(next: Fold) {
		group.fold = next;
		setFold(next);
	}

	if (!transcript || !parts || zoomed) return null;
	const entries = tabs.entries.filter(({ part }) => {
		// 新入口由 Pi 的＋菜单提供。步骤和子会话只能用已有 pane 切回。
		if (part === stepsPart || part === "pi.subagents.pane") return false;
		const side = parts.find((entry) => entry.slot === "side" && entry.part === part);
		return side?.slot === "side" && side.opens === "menu";
	});
	const candidates = panels.flatMap(({ part, icon, command }) => {
		const view = opened.find((item) => item.kind === "part" && item.pane === `side:${part}`);
		const entry = entries.find((item) => item.part === part);
		const name = view?.title ?? entry?.title;
		return name ? [{ part, icon, view, name, shortcut: command ? commands?.get(command)?.value : undefined }] : [];
	});
	const quick = selectQuickPanels(candidates);
	const { things, make } = tabs;
	const hasThings = things.kind === "failed" || (things.kind === "ready" && things.rows.length > 0);
	if (!opened.length && !entries.length && !hasThings && !make) return null;

	function changeCompact(next: boolean) {
		group.compact = next;
		setCompact(next);
	}

	function show(view: SessionTab) {
		changeFold({ folded: false, last: view.kind === "transcript" ? group.fold.last : view.pane });
		if (view.pane !== tabs.shown) tabs.show(view.pane);
	}

	function open(part: string) {
		changeFold({ folded: false });
		tabs.open({ kind: "part", part });
	}

	function toggle(selected?: SessionTab) {
		if (!group.fold.folded && opened.length && transcript) {
			changeFold({ folded: true, last: selected?.pane ?? focused ?? last?.pane ?? opened[0]?.pane });
			if (tabs.shown !== transcript.pane) tabs.show(transcript.pane);
			return;
		}
		const target =
			opened.find((view) => view.pane === group.fold.last) ??
			opened.find((view) => visible.includes(view.pane)) ??
			opened[0];
		const first = quick[0]?.part ?? entries[0]?.part;
		if (target) show(target);
		else if (first) open(first);
		else {
			changeCompact(false);
			popup.onOpenChange(true);
		}
	}

	const label = expanded ? "收起工具区" : "展开工具区";
	const handle = compact ? "展开工具栏" : "收起工具栏";
	// 原生＋可指定分屏。仅在独立聊天页且选项齐全时替换它。
	const replacesAdd =
		!compact && !opened.length && entries.length === tabs.entries.length && things.kind !== "loading";
	const hasObjects = things.kind === "ready" && things.rows.length > 0;
	const moreUnread = hasMoreUnread(opened, quick);
	const hasNew = hasObjects || opened.some((view) => view.unseen);
	return (
		<ToneScope
			aria-label="会话工具栏"
			className={styles.rail}
			data-rb-dock=""
			data-compact={compact ? "" : undefined}
			data-replaces-add={replacesAdd ? "" : undefined}
			data-folded={folded ? "" : undefined}
			data-expanded={expanded ? "" : undefined}
			role="group"
		>
			{!compact && (
				<div className={styles.tools}>
					{quick.map(({ part, icon, view, name, shortcut }) => {
						const selected =
							expanded && view !== undefined && (view.shown || (!focused && visible.includes(view.pane)));
						const hint = selected ? `收起 ${name}` : `打开 ${name}`;
						return (
							<Hint label={hint} shortcut={selected ? undefined : shortcut} key={part}>
								<ToneButton
									aria-label={hint}
									aria-pressed={selected}
									className={styles.button}
									onClick={() => {
										if (selected) toggle(view);
										else if (view) show(view);
										else open(part);
									}}
									size="sm"
									variant="ghost"
								>
									<RailIcon name={icon} />
									{view?.unseen && <span aria-hidden="true" className={styles.dot} data-rb-unseen="" />}
								</ToneButton>
							</Hint>
						);
					})}
					<Menu.Root popup={popup}>
						<Hint label="更多视图">
							<Menu.Trigger
								data-rb-dock-more=""
								render={
									<ToneButton aria-label="更多视图" className={styles.button} size="sm" variant="ghost" />
								}
							>
								<RailIcon name="more" />
								{(hasObjects || moreUnread) && (
									<span aria-hidden="true" className={styles.dot} data-rb-unseen="" />
								)}
							</Menu.Trigger>
						</Hint>
						<Menu.Portal>
							<Menu.Positioner side="left" align="start" sideOffset={10} className={styles.positioner}>
								<Menu.Popup
									className={toneClass("menu-content", styles.menu)}
									data-tone-surface="solid"
									aria-label="更多视图"
								>
									{opened.length > 0 && (
										<Menu.Group className={styles.group}>
											<Menu.GroupLabel className={styles.label}>已打开</Menu.GroupLabel>
											{tabs.views.map((view) => {
												const Icon = view.icon ?? (view.kind === "transcript" ? ChatBubbleIcon : AppsIcon);
												return (
													<Menu.Item
														className={toneClass("menu-item", styles.item)}
														key={view.pane}
														icon={<Icon />}
														aria-current={view.shown ? "true" : undefined}
														title={view.title}
														data-pending={view.pending ? "" : undefined}
														endAdornment={
															view.unseen ? (
																<span aria-hidden="true" className={styles.dot} data-rb-unseen="" />
															) : undefined
														}
														onClick={() => show(view)}
													>
														{view.title}
													</Menu.Item>
												);
											})}
										</Menu.Group>
									)}
									{entries.length > 0 && (
										<Menu.Group className={styles.group}>
											<Menu.GroupLabel className={styles.label}>可用面板</Menu.GroupLabel>
											{entries.map(({ part, title, icon: Icon }) => (
												<Menu.Item
													className={toneClass("menu-item", styles.item)}
													key={part}
													icon={<Icon />}
													title={title}
													onClick={() => open(part)}
												>
													{title}
												</Menu.Item>
											))}
										</Menu.Group>
									)}
									{hasThings && (
										<Menu.Group className={styles.group}>
											<Menu.GroupLabel className={styles.label}>会话对象</Menu.GroupLabel>
											{things.kind === "failed" && (
												<Menu.Item className={toneClass("menu-item", styles.item)} disabled>
													无法加载会话对象
												</Menu.Item>
											)}
											{things.kind === "ready" &&
												things.rows.map(({ thing, kind, name }) => {
													const Icon = iconOf(kind);
													return (
														<Menu.Item
															className={toneClass("menu-item", styles.item)}
															key={thing}
															icon={<Icon />}
															title={name}
															onClick={() => {
																changeFold({ folded: false });
																tabs.open({ kind: "thing", thing });
															}}
														>
															{name}
														</Menu.Item>
													);
												})}
										</Menu.Group>
									)}
									{make && (
										<Menu.Group className={styles.group}>
											<Menu.Item
												className={toneClass("menu-item", styles.item)}
												icon={<AddIcon />}
												onClick={make}
											>
												新建…
											</Menu.Item>
										</Menu.Group>
									)}
								</Menu.Popup>
							</Menu.Positioner>
						</Menu.Portal>
					</Menu.Root>
				</div>
			)}
			<Hint label={label}>
				<ToneButton
					aria-label={label}
					aria-expanded={expanded}
					className={styles.button}
					data-rb-dock-toggle=""
					onClick={() => toggle()}
					size="sm"
					variant="ghost"
				>
					<RailIcon name="panel" />
				</ToneButton>
			</Hint>
			{!compact && <span className={toneClass("separator", styles.separator)} aria-hidden="true" />}
			<Hint label={handle}>
				<ToneButton
					aria-label={handle}
					aria-expanded={!compact}
					className={styles.handle}
					onClick={() => changeCompact(!compact)}
					size="sm"
					variant="ghost"
				>
					<RailIcon name={compact ? "expand" : "collapse"} />
					{compact && hasNew && <span aria-hidden="true" className={styles.dot} data-rb-unseen="" />}
				</ToneButton>
			</Hint>
		</ToneScope>
	);
}

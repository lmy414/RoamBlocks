import { type SessionId, sessionOf, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	ArrowBackIcon,
	ChevronLeftIcon,
	ChevronRightIcon,
	createPortal,
	Menu,
	MoreHorizIcon,
	useComponent,
	useLinks,
	useMessages,
	useNarrowViewport,
	usePageView,
	usePopup,
	useWorkspace,
} from "@earendil-works/pi-roam/v1/web";
import { useOpenCommandMenu } from "@earendil-works/pi-roam/v1/web/commands";
import { PlacePage, usePlaceActs } from "@earendil-works/pi-roam/v1/web/sessions";
import { useLayoutEffect, useState } from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import styles from "./frame.module.css";
import { historyButtons } from "./history.ts";
import { observeLoaded } from "./message-count.ts";
import { tabMessages } from "./pane-tab.tsx";
import { positionTitle } from "./title-position.ts";

export function CurrentTitle() {
	const page = usePageView();
	const narrow = useNarrowViewport();
	const row = page.kind === "app" || page.kind === "target" ? page.path.at(-1) : undefined;
	if (narrow || !row?.present || row.kind !== SessionWorkspace.name) return null;
	return <SessionHeading key={row.workspace} session={sessionOf(row.workspace)} />;
}

const infoRead = ["info"] as const;
const tabSelector =
	"[data-coding-session], [data-coding-area], [data-pane-tabs], [data-pane-tab], [data-pane-title], [role=tablist]";

function chatTab(session: SessionId) {
	const areas = document.querySelectorAll('[data-coding-app="desktop"] > main [data-coding-area]');
	if (areas.length !== 1) return null;
	const area = areas[0];
	// 路由切换时，Pi 可能暂时保留上一个会话的框架。先核对实际挂载的会话。
	if (area.closest("[data-coding-session]")?.getAttribute("data-coding-session") !== session) return null;
	// 原生标题是 React 管理的文本叶节点。只在它的外层标签按钮挂载同级内容。
	const tabs = area.querySelectorAll<HTMLElement>('[data-pane-tabs] [data-pane-tab="transcript"] [role="tab"]');
	if (tabs.length !== 1) return null;
	const tab = tabs[0];
	if (tab.closest('[data-rb-frame-tab="fallback"]')) return null;
	if (tab.closest("[data-coding-area]") !== area || !tab.querySelector(":scope > [data-pane-title]")) return null;
	const band = tab.closest<HTMLElement>("[data-pane-tabs]");
	if (!band || band.closest("[hidden], [inert]")) return null;
	// 扣除 Shell 预留的系统按钮和窗口控件，空间不足时交还原生标签和菜单。
	const { paddingLeft, paddingRight } = getComputedStyle(band);
	const available = band.clientWidth - (Number.parseFloat(paddingLeft) || 0) - (Number.parseFloat(paddingRight) || 0);
	if (band.clientWidth > 0 && available < 320) return null;
	return tab;
}

// 原生标签继续处理拖动、右键、焦点和键盘。只给当前区域的聊天标签补充身份。
function SessionHeading({ session }: { session: SessionId }) {
	const [target, setTarget] = useState<HTMLElement | null>(null);
	const sessionHold = useWorkspace(session, infoRead);
	const info = sessionHold.kind === "ready" ? sessionHold.held.data.info : undefined;
	const parent = useWorkspace(info?.parent ?? undefined, infoRead);
	const project = parent.kind === "ready" ? parent.held.data.info : undefined;

	useLayoutEffect(() => {
		let observed: HTMLElement | null = null;
		const sizes = new ResizeObserver(() => update());
		const update = () => {
			try {
				const band = document.querySelector<HTMLElement>(
					'[data-coding-app="desktop"] > main [data-coding-area] [data-pane-tabs]',
				);
				if (band !== observed) {
					sizes.disconnect();
					observed = band;
					if (band) sizes.observe(band);
				}
				setTarget(chatTab(session));
			} catch {
				observer.disconnect();
				sizes.disconnect();
				setTarget(null);
			}
		};
		const observer = new MutationObserver((records) => {
			for (const record of records) {
				if (record.target instanceof Element && record.target.closest("[data-transcript-scroller]")) continue;
				if (
					record.type === "attributes" &&
					record.target instanceof Element &&
					(record.target.matches(tabSelector) || record.target.contains(observed))
				) {
					update();
					return;
				}
				for (const node of [...record.addedNodes, ...record.removedNodes]) {
					if (node instanceof Element && (node.matches(tabSelector) || node.querySelector(tabSelector))) {
						update();
						return;
					}
				}
			}
		});
		observer.observe(document.body, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"data-coding-session",
				"data-coding-app",
				"data-coding-area",
				"data-pane-tab",
				"hidden",
				"inert",
			],
		});
		update();
		return () => {
			observer.disconnect();
			sizes.disconnect();
		};
	}, [session]);

	const band = target?.closest<HTMLElement>("[data-pane-tabs]");
	const name =
		info?.present && info.kind === SessionWorkspace.name && info.workspace === session ? info.name.trim() : "";
	const place = project?.present && project.workspace === info?.parent && project.name.trim() ? project : undefined;
	if (!target || !band || !name) return null;
	return createPortal(<Actions session={session} project={place} target={target} name={name} />, band);
}

// 只读标题留在原生按钮的事件树中，控件挂在标签行。菜单渲染失败时一起撤销。
function useIdentity(target: HTMLElement, session: SessionId, name: string, projectName?: string) {
	const { t } = useMessages(tabMessages);
	useLayoutEffect(() => {
		const list = target.closest('[role="tablist"]');
		const root = list?.closest("[data-pane-tabs]")?.querySelector(":scope > :has([role=tablist])");
		const added: [Element, string][] = [];
		const bind = (node: Element | null | undefined, recipe: string, extra: string) => {
			if (!node) return;
			for (const token of toneClass(recipe, extra).split(/\s+/)) {
				if (token && !node.classList.contains(token)) {
					node.classList.add(token);
					added.push([node, token]);
				}
			}
		};
		const identity = document.createElement("span");
		identity.dataset.rbSessionTitle = "";
		identity.className = toneClass("breadcrumb", styles.identity);
		if (projectName) {
			const project = document.createElement("span");
			project.className = styles.project;
			project.textContent = projectName;
			identity.append(project);
		}
		const label = document.createElement("span");
		label.className = styles.name;
		label.textContent = name;
		identity.append(label);
		const tooltip = projectName ? `${projectName} / ${name}` : name;
		const previous = target.getAttribute("title");
		let stop: (() => void) | undefined;
		let stopPosition: (() => void) | undefined;
		const restore = () => {
			stopPosition?.();
			stop?.();
			identity.remove();
			for (const [node, token] of added) node.classList.remove(token);
			if (previous === null && target.title === tooltip) target.removeAttribute("title");
		};
		try {
			if (!target.closest("[data-rb-frame-band]")) {
				bind(root, "tabs", styles.tabs);
				bind(list, "tabs-list", styles.list);
			}
			if (!target.closest("[data-rb-frame-tab]")) bind(target, "tabs-trigger", styles.tab);
			target.append(identity);
			if (previous === null) target.title = tooltip;
			const count = document.createElement("span");
			count.className = styles.count;
			stop = observeLoaded(target, session, (summary) => {
				if (!summary) {
					delete identity.dataset.rbFrameMeta;
					count.remove();
					return;
				}
				if (identity.dataset.rbFrameMeta !== summary.sidebar) identity.dataset.rbFrameMeta = summary.sidebar;
				const value = String(summary.count);
				if (count.dataset.rbFrameCount !== value) {
					count.dataset.rbFrameCount = value;
					count.textContent = t("loaded", summary.count);
				}
				if (!count.parentElement) identity.append(count);
			});
			stopPosition = positionTitle(target, identity);
		} catch (error) {
			restore();
			throw error;
		}
		return restore;
	}, [target, session, name, projectName, t]);
}

function HistoryButtons() {
	const navigation = window.navigation;
	const [available, setAvailable] = useState(() => historyButtons(navigation));
	useLayoutEffect(() => {
		if (!navigation?.addEventListener) return;
		const refresh = () => {
			try {
				setAvailable(historyButtons(navigation));
			} catch {
				setAvailable({ back: false, forward: false });
			}
		};
		navigation.addEventListener("currententrychange", refresh);
		refresh();
		return () => navigation.removeEventListener("currententrychange", refresh);
	}, [navigation]);
	const move = (direction: "back" | "forward") => {
		try {
			if (!historyButtons(navigation)[direction]) return;
			// 取消遍历时浏览器会拒绝 Promise，当前路由继续由 Pi 管理。
			const result = navigation[direction]();
			result.committed?.catch(() => undefined);
			result.finished?.catch(() => undefined);
		} catch {
			setAvailable({ back: false, forward: false });
		}
	};
	if (!available.back && !available.forward) return null;
	return (
		<>
			<ToneButton
				variant="ghost"
				size="sm"
				disabled={!available.back}
				aria-label="后退"
				title="后退"
				onClick={() => move("back")}
			>
				<ChevronLeftIcon aria-hidden="true" />
			</ToneButton>
			<ToneButton
				variant="ghost"
				size="sm"
				disabled={!available.forward}
				aria-label="前进"
				title="前进"
				onClick={() => move("forward")}
			>
				<ChevronRightIcon aria-hidden="true" />
			</ToneButton>
		</>
	);
}

function Actions({
	target,
	name,
	session,
	project,
}: {
	session: SessionId;
	target: HTMLElement;
	name: string;
	project: { workspace: WorkspaceId; name: string } | undefined;
}) {
	useIdentity(target, session, name, project?.name);
	const links = useLinks();
	const popup = usePopup();
	const open = useOpenCommandMenu();
	const Page = useComponent(PlacePage);
	const acts = usePlaceActs(session);
	const actions = [
		{ action: "rename", label: "重命名会话", allowed: acts?.rename },
		{ action: "archive", label: "归档会话", allowed: acts?.move },
		{ action: "delete", label: "删除会话", allowed: acts?.move },
	] as const;
	const items = open && Page ? actions.filter((item) => item.allowed) : [];

	return (
		<ToneScope className={styles.actions}>
			<div className={styles.navigation}>
				{project && (
					<ToneButton
						variant="ghost"
						size="sm"
						aria-label={`返回 ${project.name}`}
						title={`返回 ${project.name}`}
						onClick={() => links.open({ kind: "workspace", workspace: project.workspace })}
					>
						<ArrowBackIcon aria-hidden="true" />
					</ToneButton>
				)}
				<HistoryButtons />
			</div>
			<Menu.Root popup={popup}>
				<Menu.Trigger
					render={
						<ToneButton
							className={styles.more}
							variant="ghost"
							size="sm"
							aria-label="会话操作"
							title="会话操作"
						/>
					}
				>
					<MoreHorizIcon aria-hidden="true" />
				</Menu.Trigger>
				<Menu.Portal>
					<Menu.Positioner align="end" sideOffset={4}>
						<Menu.Popup className={toneClass("menu-content", styles.menu)} aria-label="会话操作">
							<Menu.Item
								className={toneClass("menu-item", styles.item)}
								onClick={() => links.open({ kind: "workspace", workspace: session }, { kind: "settings" })}
							>
								会话设置
							</Menu.Item>
							{project && (
								<Menu.Item
									className={toneClass("menu-item", styles.item)}
									onClick={() => links.open({ kind: "workspace", workspace: project.workspace })}
								>
									返回 {project.name}
								</Menu.Item>
							)}
							{open && Page && items.length > 0 && (
								<>
									<Menu.Separator />
									{items.map(({ action, label }) => (
										<Menu.Item
											className={toneClass("menu-item", styles.item)}
											key={action}
											onClick={() => open({ title: label, page: <Page action={action} place={session} /> })}
										>
											{label}
										</Menu.Item>
									))}
								</>
							)}
						</Menu.Popup>
					</Menu.Positioner>
				</Menu.Portal>
			</Menu.Root>
		</ToneScope>
	);
}

import { defineFacet, mayMake, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	ChatBubbleIcon,
	createPortal,
	EditIcon,
	FolderIcon,
	KeyboardArrowDownIcon,
	pageHold,
	useLinks,
	useNames,
	useNarrowViewport,
	useWatch,
	useWorkspace,
} from "@earendil-works/pi-roam/v1/web";
import { Component, type ReactNode, useLayoutEffect, useState } from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import { useProjectMenu } from "./project-menu.ts";
import { recentSessions } from "./recent.ts";
import styles from "./start.module.css";

const start = "[data-coding-start-composer]";
const prompt =
	'[data-composer] [data-message]:not(:disabled, [readonly], [data-disabled], [data-readonly], [aria-readonly="true"], [aria-disabled="true"], [contenteditable="false"])';
const picker = 'button[data-coding-where]:not(:disabled, [aria-disabled="true"], [inert])';
const inactive = '[inert], [hidden], [aria-hidden="true"], [aria-disabled="true"], [aria-busy="true"]';
const blockers =
	"[data-notice], [data-keyboard-up], [data-subagents-pane], [data-transcript-loading], [data-transcript-failed], [data-transcript-handed], [data-transcript-missing], [data-transcript-denied], [data-coding-start-login], [data-error-line], [data-lead-welcome], [data-composer-stop], [data-composer-state], [data-transcript] [role=status]";

type Surface = {
	host: HTMLElement;
	area: HTMLElement;
	picker?: HTMLButtonElement;
	place?: WorkspaceId;
	kind: "start" | "project" | "empty";
};

function editor(area: HTMLElement) {
	const field = area.querySelector<HTMLElement>(prompt);
	return field && !field.closest(inactive) ? field : null;
}

export function isEmptyConversation(area: HTMLElement) {
	if (
		area.matches("[data-subagents-pane]") ||
		area.querySelector(blockers) ||
		!editor(area)?.closest("[data-main-foot]")
	)
		return false;
	const list = area.querySelector(":scope > [data-transcript] [data-transcript-scroller] > [data-selectable]");
	const edge = list?.firstElementChild;
	return (
		list?.childElementCount === 1 &&
		edge?.getAttribute("data-row-key") === "edge" &&
		Boolean(edge.querySelector('[data-transcript-edge="start"]'))
	);
}

function surfaces() {
	const result: Surface[] = [];
	for (const area of document.querySelectorAll<HTMLElement>(start)) {
		const screen = area.closest("[data-coding-start], [data-coding-project]");
		const host = area.querySelector<HTMLElement>("[data-coding-start-places]")?.parentElement;
		if (!screen || !host?.querySelector("h2") || !editor(area) || area.querySelector(blockers)) continue;
		const trigger = host.querySelector<HTMLButtonElement>(picker);
		const place = host.querySelector("[data-coding-where]")?.getAttribute("data-coding-where");
		if (place == null) continue;
		result.push({
			host,
			area,
			picker: trigger && !trigger.closest(inactive) ? trigger : undefined,
			place: place as WorkspaceId,
			kind: screen.hasAttribute("data-coding-project") ? "project" : "start",
		});
	}
	for (const section of document.querySelectorAll<HTMLElement>("[data-attach-drop] > * > [data-transcript]")) {
		const area = section.parentElement;
		if (area && isEmptyConversation(area)) result.push({ area, host: area, kind: "empty" });
	}
	return result;
}

const watched = `${start}, [data-composer], [data-transcript], [data-selectable], [data-row-key], [data-transcript-edge], [data-main-foot], [data-message], [data-coding-start-places], [data-coding-where], ${blockers}`;

function relevant(record: MutationRecord) {
	if (record.type === "attributes") {
		return (
			record.target instanceof Element &&
			(record.attributeName?.startsWith("data-") ||
				record.target.matches(watched) ||
				Boolean(record.target.querySelector(watched)))
		);
	}
	// 输入、流式文本及工具输出的普通节点无需重新查找页面。
	for (const node of [...record.addedNodes, ...record.removedNodes]) {
		if (node instanceof Element && (node.matches(watched) || node.querySelector(watched))) return true;
	}
	return false;
}

function useSurfaces() {
	const [current, setCurrent] = useState<Surface[] | null>([]);
	useLayoutEffect(() => {
		const update = () => {
			const next = surfaces();
			setCurrent((previous) =>
				previous &&
				previous.length === next.length &&
				previous.every(
					({ area, host, kind, picker, place }, i) =>
						area === next[i].area &&
						host === next[i].host &&
						kind === next[i].kind &&
						picker === next[i].picker &&
						place === next[i].place,
				)
					? previous
					: next,
			);
		};
		const observer = new MutationObserver((records) => {
			try {
				if (records.some(relevant)) update();
			} catch {
				observer.disconnect();
				setCurrent(null);
			}
		});
		observer.observe(document.body, {
			subtree: true,
			childList: true,
			attributes: true,
			attributeFilter: [
				"data-row-key",
				"data-coding-where",
				"data-disabled",
				"data-readonly",
				"data-transcript-missing",
				"data-transcript-denied",
				"data-transcript-loading",
				"data-transcript-failed",
				"data-transcript-handed",
				"data-error-line",
				"data-coding-start-login",
				"role",
				"readonly",
				"aria-readonly",
				"aria-busy",
				"aria-hidden",
				"hidden",
				"data-transcript-edge",
				"data-keyboard-up",
				"data-subagents-pane",
				"data-notice",
				"data-composer-state",
				"data-composer-stop",
				"data-lead-welcome",
				"disabled",
				"aria-disabled",
				"contenteditable",
				"inert",
			],
		});
		try {
			update();
		} catch (error) {
			observer.disconnect();
			throw error;
		}
		return () => observer.disconnect();
	}, []);
	return current;
}

function Recent({ rows }: { rows: ReturnType<typeof recentSessions> }) {
	const links = useLinks();
	const names = useNames();
	return (
		<nav aria-label="最近会话" className={styles.recent}>
			<span className={toneClass("empty-state-title", styles.label)}>最近会话</span>
			{rows.map(({ workspace, name, kind }) => {
				const target = { kind: "workspace", workspace } as const;
				const title = names.place(kind, name);
				return (
					<a
						key={workspace}
						data-interactive="true"
						className={toneClass("list-cell", styles.row)}
						href={links.href(target)}
						title={title}
						onClick={(event) => {
							if (
								event.defaultPrevented ||
								event.button !== 0 ||
								event.ctrlKey ||
								event.metaKey ||
								event.shiftKey ||
								event.altKey
							)
								return;
							event.preventDefault();
							links.open(target);
						}}
					>
						<ChatBubbleIcon aria-hidden />
						<span>{title}</span>
					</a>
				);
			})}
		</nav>
	);
}

function StartEntry({ view }: { view: Surface }) {
	const held = useWorkspace(view.place, ["info", "children"]);
	const workspace = held.kind === "ready" ? held.held : undefined;
	const makes = useWatch(workspace?.can.present?.makes);
	if (!workspace?.data.info.present || !workspace.can.make || !makes || !mayMake(makes, SessionWorkspace)) return null;
	return <Entry view={view} rows={recentSessions(workspace.data.children.rows, SessionWorkspace.name)} />;
}

function Entry({ view, rows = [] }: { view: Surface; rows?: ReturnType<typeof recentSessions> }) {
	const { area, kind, picker: trigger } = view;
	return (
		<div className={toneClass("empty-state", styles.entry)} data-rb-start={kind}>
			<div className={toneClass("empty-state-actions", styles.actions)}>
				{trigger && (
					<button
						type="button"
						data-size="sm"
						className={toneClass("select-trigger", styles.pick)}
						onClick={() => {
							if (!area.contains(trigger) || !trigger.matches(picker) || trigger.closest(inactive)) return;
							trigger.focus();
							trigger.click();
						}}
					>
						<FolderIcon aria-hidden />
						选项目
						<KeyboardArrowDownIcon aria-hidden className={toneClass("select-chevron")} />
					</button>
				)}
				<ToneButton
					variant="ghost"
					size="sm"
					onClick={() => {
						if (kind === "empty" && !isEmptyConversation(area)) return;
						editor(area)?.focus();
					}}
				>
					<EditIcon aria-hidden />
					写消息
				</ToneButton>
			</div>
			{rows.length > 0 && <Recent rows={rows} />}
		</div>
	);
}

function Start() {
	return useNarrowViewport() ? null : <Desktop />;
}

function Desktop() {
	useProjectMenu();
	const views = useSurfaces();
	if (!views) return null;
	return (
		<>
			<ToneScope hidden className={styles.enabled} data-rb-start-enabled="" />
			{views.map((view) =>
				createPortal(
					view.kind === "empty" ? <Entry view={view} /> : <StartEntry key={view.place} view={view} />,
					view.host,
				),
			)}
		</>
	);
}

class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? null : this.props.children;
	}
}

export function StartHold() {
	return (
		<Boundary>
			<Start />
		</Boundary>
	);
}

export default defineFacet((_host, self) => pageHold(self, StartHold));

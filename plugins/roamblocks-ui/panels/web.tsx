import { defineFacet } from "@earendil-works/pi-roam/v1";
import { ArrowDownwardIcon, ArrowUpwardIcon, Components, componentOf, createPortal, pageHold } from "@earendil-works/pi-roam/v1/web";
import { ConversationPicker } from "@earendil-works/pi-roam/v1/web/sessions";
import { Component, type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { ToneButton, ToneInput, ToneScope, toneClass } from "../shared/index.ts";
import { PanelConversationPicker } from "./conversation-picker.tsx";
import { matches, nextIndex, pathParts } from "./lookup.ts";
import styles from "./panels.module.css";

export default defineFacet((_host, self) => {
	self.contribute(Components, [componentOf(ConversationPicker, PanelConversationPicker, { replaces: true })]);
	pageHold(self, Panels);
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

export function Panels() {
	return (
		<Boundary>
			<Views />
		</Boundary>
	);
}

const parts = new Map<string, PanelKind>([
	["pi.files.pane", "files"],
	["pi.files.file", "preview"],
	["pi.terminals.pane", "terminals"],
	["pi.vcs.changes", "changes"],
	["pi.transcript.steps", "steps"],
	["pi.transcript.summary", "context"],
	["pi.transcript.note", "context"],
	["pi.subagents.pane", "agent"],
	["dev.roamblocks.bunny.desk", "desk"],
	["dev.roamblocks.lead.lead", "lead"],
]);

type PanelKind = "files" | "preview" | "terminals" | "changes" | "steps" | "context" | "agent" | "desk" | "lead";

// 桌面分栏用独立的 pane element 移动已挂载视图，窄屏直接把内容挂到 body。
const viewSelector = [
	'[data-coding-area] [data-pane-body] > [data-coding-view^="side:"]',
	'[data-coding-area] [data-pane-body] > [data-pane-element]:not([data-pane-kept]) > [data-coding-view^="side:"]',
].join(",");
const keys = new WeakMap<HTMLElement, number>();
let nextKey = 0;

function Views() {
	const [views, setViews] = useState<HTMLElement[]>([]);
	useLayoutEffect(() => {
		function refresh() {
			const visible = Array.from(document.querySelectorAll<HTMLElement>(viewSelector)).filter(active);
			for (const view of visible) {
				if (!keys.has(view)) keys.set(view, ++nextKey);
			}
			setViews(visible);
		}

		// 视图可能随分栏移动或进入隐藏保留区。面板内部的输出更新不触发全页查询。
		const observer = new MutationObserver((records) => {
			for (const { type, target, addedNodes, removedNodes } of records) {
				if (type === "attributes") {
					if (
						target instanceof Element &&
						target.closest("[data-coding-view], [data-terminal], [data-transcript]") &&
						!target.matches("[data-coding-view]")
					)
						continue;
					refresh();
					return;
				}
				if (target instanceof Element && target.closest("[data-coding-view], [data-transcript], [data-terminal]"))
					continue;
				for (const node of [...addedNodes, ...removedNodes]) {
					if (
						node instanceof Element &&
						(node.matches("[data-coding-view]") || node.querySelector("[data-coding-view]"))
					) {
						refresh();
						return;
					}
				}
			}
		});
		refresh();
		observer.observe(document.body, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: ["data-pane", "data-pane-kept", "data-coding-view", "data-coding-app", "hidden", "inert"],
		});
		return () => observer.disconnect();
	}, []);

	return views.map((view) => {
		const id = view.dataset.codingView;
		if (!id) return null;
		const kind = parts.get(id.slice("side:".length).split("/")[0]);
		if (!kind) return null;
		return (
			<Boundary key={`${keys.get(view)}-${id}`}>
				<Panel view={view} kind={kind} />
			</Boundary>
		);
	});
}

function Panel({ view, kind }: { view: HTMLElement; kind: PanelKind }) {
	useLayoutEffect(() => {
		const previous = view.dataset.rbPanel;
		view.dataset.rbPanel = kind;
		return () => {
			if (previous === undefined) delete view.dataset.rbPanel;
			else view.dataset.rbPanel = previous;
		};
	}, [view, kind]);

	if (kind === "context" || kind === "agent") return null;
	return <Navigation view={view} kind={kind} />;
}

type Navigable = Exclude<PanelKind, "context" | "agent">;
type ListKind = "files" | "terminals" | "steps" | "changes";

const lists = {
	files: { selector: "[data-files-rows] [data-files-entry]", attr: "data-files-entry", noun: "文件" },
	terminals: { selector: "[data-terminals-list] [data-terminals-item]", attr: "data-terminals-item", noun: "终端" },
	steps: {
		selector: "[data-transcript-steps] > div > [data-transcript-step]",
		attr: "data-transcript-step",
		noun: "步骤",
	},
	changes: { selector: "[data-vcs-diffs] [data-vcs-file]", attr: "data-vcs-file", noun: "文件差异" },
};

const anchors = {
	files: "[data-files-path] [data-files-crumbs]",
	terminals: "[data-terminals-pane]:not([data-narrow]) > div > [data-terminals-list]",
	preview: "[data-files-pane-file] > div > [data-files-foot]",
	changes: "[data-vcs-pane] > header > div > [data-vcs-branch]",
	steps: "[data-transcript-steps] > div > [data-transcript-step]",
	desk: 'section[aria-label="总管工作台"] > nav[aria-label="工作台面板"]',
	lead: "[data-lead] > div > [data-lead-layout]",
};

const unavailable =
	'[hidden], [inert], [aria-hidden="true"], [aria-disabled="true"], :disabled, [data-stale], [data-pane-kept]';

function active(view: HTMLElement) {
	return (
		view.isConnected &&
		view.matches(viewSelector) &&
		!view.closest('[data-coding-app="phone"], [hidden], [inert], [data-pane-kept], .shell-side') &&
		view.closest<HTMLElement>("[data-pane-body]")?.dataset.pane === view.dataset.codingView
	);
}

function findAnchor(view: HTMLElement, kind: Navigable) {
	const target = view.querySelector<HTMLElement>(anchors[kind]);
	if (kind === "steps") return target ? view : null;
	if (!target || target.closest(unavailable)) return null;
	if (kind === "changes" || kind === "desk") return target.parentElement;
	if (kind === "lead") return target.closest<HTMLElement>("[data-lead]");
	return target;
}

function readRows(view: HTMLElement, kind: ListKind) {
	const { selector, attr } = lists[kind];
	const rows = Array.from(view.querySelectorAll<HTMLElement>(selector));
	return rows.flatMap((row, index) => {
		const control =
			kind === "changes" || kind === "steps"
				? row.querySelector<HTMLElement>(":scope > :first-child > button[aria-expanded]")
				: row;
		if (!control || control.closest(unavailable)) return [];
		const value = row.getAttribute(attr);
		if (!value) return [];
		// 终端只读列表名称，步骤只读工具名。文件同名时使用原树序号区分。
		const label =
			kind === "terminals"
				? row.querySelector("span[title]")?.getAttribute("title") || row.textContent?.trim() || ""
				: value;
		if (!label) return [];
		return [{ row, control, value, label, index, current: row.hasAttribute("data-current") }];
	});
}

type Row = ReturnType<typeof readRows>[number];

function reveal(view: HTMLElement, kind: ListKind, target: Row, activate = false) {
	if (!active(view) || !target.row.isConnected) return false;
	const live = readRows(view, kind).find(
		({ row, control, value }) => row === target.row && control === target.control && value === target.value,
	);
	if (!live) return false;
	if (!activate && (kind === "files" || kind === "terminals") && !live.current) return false;
	live.control.focus({ preventScroll: true });
	live.row.scrollIntoView?.({
		block: kind === "changes" || kind === "steps" ? "start" : "nearest",
		inline: "nearest",
	});
	if (activate && kind === "terminals" && !live.current && active(view) && !live.control.closest(unavailable)) {
		live.control.click();
	}
	return true;
}

const formRecipes = {
	select: "select-trigger",
	textarea: "textarea",
	"input:not([type]), input[type=text], input[type=search]": "input",
	"label:has(> input[type=checkbox])": "checkbox",
	"input[type=checkbox]": "checkbox-box",
};

const recipes: Partial<Record<Navigable, Record<string, string>>> = {
	files: {
		"[data-files-rows]": "scroll-area",
		"[data-files-crumbs] > ol": "breadcrumb",
		"[data-files-crumbs] button, [data-files-folder-menu], [data-files-listing-menu]": "btn",
		"[data-files-entry]": "list-cell",
	},
	preview: { "[data-files-foot] > button": "btn" },
	terminals: {
		"[data-terminals-item]": "list-cell",
		"[data-terminals-new], [data-terminals-new-on], [data-terminals-fit], [data-terminals-again], [data-terminals-kill]":
			"btn",
	},
	changes: {
		"[data-vcs-tree-file], [data-vcs-tree-folder]": "list-cell",
		"[data-vcs-refresh], [data-vcs-navigator], [data-vcs-file] > header button": "btn",
		"[data-vcs-layout], [data-vcs-scope]": "segmented-item",
		"[data-vcs-pane] header :has(> [data-vcs-layout]), [data-vcs-pane] > :has(> [data-vcs-scope])": "segmented",
	},
	steps: {
		"[data-transcript-steps]": "scroll-area",
		"[data-transcript-step] > :first-child > button": "accordion-trigger",
	},
	desk: {
		...formRecipes,
		":scope > header > button": "btn",
		":scope > div article": "card",
	},
	lead: {
		"[data-lead-view] > section": "card",
	},
};

const recipeStyles: Record<string, string> = {
	btn: styles.native,
	"list-cell": styles.cell,
	"scroll-area": styles.scroll,
	card: styles.card,
	"select-trigger": styles.field,
	input: styles.field,
	textarea: styles.field,
	checkbox: styles.check,
	"checkbox-box": styles.box,
};

// 只撤销本插件实际添加的类。Pi 重设 className 后，重新绑定当前节点。
function bindRecipes(view: HTMLElement, kind: Navigable, owned: Map<HTMLElement, string[]>) {
	const wanted = new Map<HTMLElement, string[]>();
	const root = kind === "desk" ? view.querySelector('section[aria-label="总管工作台"]') : view;
	for (const [selector, recipe] of Object.entries(recipes[kind] ?? {})) {
		const extra = recipeStyles[recipe] ?? styles.compact;
		const tokens = toneClass(recipe, extra).split(/\s+/u).filter(Boolean);
		for (const node of root?.querySelectorAll<HTMLElement>(selector) ?? []) {
			if (node.closest("[data-rb-tools], [inert], [hidden]")) continue;
			wanted.set(node, tokens);
			const added = owned.get(node) ?? [];
			for (const token of tokens) {
				if (node.classList.contains(token)) continue;
				node.classList.add(token);
				if (!added.includes(token)) added.push(token);
			}
			owned.set(node, added);
		}
	}
	for (const [node, tokens] of owned) {
		const required = wanted.get(node) ?? [];
		const stale = tokens.filter((token) => !required.includes(token));
		if (stale.length) node.classList.remove(...stale);
		if (!required.length) owned.delete(node);
		else if (stale.length)
			owned.set(
				node,
				tokens.filter((token) => required.includes(token)),
			);
	}
}

function release(owned: Map<HTMLElement, string[]>) {
	for (const [node, tokens] of owned) node.classList.remove(...tokens);
	owned.clear();
}

function Navigation({ view, kind }: { view: HTMLElement; kind: Navigable }) {
	const [failed, setFailed] = useState(false);
	const [snapshot, setSnapshot] = useState<{ anchor: HTMLElement; path: string; rows: Row[] } | null>(null);
	useLayoutEffect(() => {
		const owned = new Map<HTMLElement, string[]>();
		function refresh() {
			try {
				const anchor = active(view) ? findAnchor(view, kind) : null;
				if (!anchor) {
					release(owned);
					setSnapshot(null);
					return;
				}
				bindRecipes(view, kind, owned);
				const path = anchor.closest<HTMLElement>("[data-files-pane-file]")?.dataset.filesPaneFile ?? "";
				const rows = kind === "desk" || kind === "lead" || kind === "preview" ? [] : readRows(view, kind);
				setSnapshot({ anchor, path, rows });
			} catch {
				observer.disconnect();
				release(owned);
				setFailed(true);
			}
		}
		const observer = new MutationObserver((records) => {
			if (
				records.some(({ target, attributeName }) => {
					const element = target instanceof Element ? target : target.parentElement;
					if (attributeName === "class") {
						if (!(element instanceof HTMLElement)) return false;
						return owned.get(element)?.some((token) => !element.classList.contains(token));
					}
					return (
						element &&
						!element.closest(
							"[data-rb-tools], [data-terminal], [data-files-shown], [data-transcript-step] > :not(:first-child), [data-vcs-file] > :not(header)",
						)
					);
				})
			)
				refresh();
		});
		refresh();
		observer.observe(view, {
			childList: true,
			subtree: true,
			characterData: kind !== "desk" && kind !== "lead",
			attributes: true,
			attributeFilter: [
				"class",
				"type",
				"data-current",
				"data-files-pane-file",
				"data-files-entry",
				"data-vcs-file",
				"data-transcript-step",
				"data-terminals-item",
				"data-narrow",
				"data-stale",
				"aria-pressed",
				"aria-disabled",
				"aria-hidden",
				"disabled",
				"hidden",
				"inert",
				"title",
			],
		});
		return () => {
			observer.disconnect();
			release(owned);
		};
	}, [view, kind]);

	if (failed) throw new Error("无法接入会话面板");
	if (!snapshot) return null;
	const { anchor, path, rows } = snapshot;
	if (kind === "preview")
		return path ? createPortal(<Preview path={path} anchor={anchor} view={view} key={path} />, anchor) : null;
	if (kind === "desk" || kind === "lead") return <Workbench anchor={anchor} view={view} kind={kind} />;
	if (!rows.length) return null;
	return createPortal(<Toolbar view={view} kind={kind} rows={rows} />, anchor);
}

function Toolbar({ view, kind, rows }: { view: HTMLElement; kind: ListKind; rows: Row[] }) {
	const [query, setQuery] = useState("");
	const [index, setIndex] = useState(0);
	const [open, setOpen] = useState(false);
	const field = useRef<HTMLInputElement>(null);
	const toggle = useRef<HTMLButtonElement>(null);
	const results = useRef<HTMLDivElement>(null);
	const noun = lists[kind].noun;
	const current = rows.find((row) => row.current);
	const jump = kind === "steps" || kind === "changes";
	const filtered = open ? matches(rows, query) : [];
	const selected = Math.min(Math.max(0, index), filtered.length - 1);
	const first = Math.max(0, selected - 5);
	const visible = filtered.slice(first, first + 6);

	useLayoutEffect(() => {
		if (open) field.current?.focus();
	}, [open]);

	useLayoutEffect(() => {
		const box = results.current;
		const choice = box?.querySelector<HTMLElement>("[data-highlighted]");
		if (!box || !choice || field.current !== document.activeElement) return;
		const bottom = choice.offsetTop + choice.offsetHeight;
		if (bottom > box.scrollTop + box.clientHeight) box.scrollTop = bottom - box.clientHeight;
		if (choice.offsetTop < box.scrollTop) box.scrollTop = choice.offsetTop;
	});

	function close() {
		setOpen(false);
		setQuery("");
		setIndex(0);
	}

	function select(row: Row) {
		if (!reveal(view, kind, row, true)) toggle.current?.focus();
		close();
	}

	return (
		<ToneScope
			data-rb-tools=""
			role="toolbar"
			aria-label={`${noun}定位`}
			className={styles.toolbar}
			onBlur={(event) => {
				if (!event.currentTarget.contains(event.relatedTarget)) close();
			}}
			onKeyDown={(event) => {
				if (!open || event.nativeEvent.isComposing) return;
				if (event.key === "Escape") {
					event.preventDefault();
					event.stopPropagation();
					toggle.current?.focus();
					close();
				}
			}}
		>
			{current && (
				<IconButton label={`定位当前${noun}`} onClick={() => reveal(view, kind, current)}>
					<span aria-hidden="true" className={styles.target} />
				</IconButton>
			)}
			{jump && rows.length > 1 && (
				<IconButton label={`跳到首个${noun}`} onClick={() => reveal(view, kind, rows[0])}>
					<ArrowUpwardIcon aria-hidden />
				</IconButton>
			)}
			<ToneButton
				ref={toggle}
				variant="ghost"
				size="sm"
				aria-expanded={open}
				aria-label={`查找${noun}`}
				onClick={() => {
					if (open) close();
					else setOpen(true);
				}}
			>
				查找
			</ToneButton>
			{jump && rows.length > 1 && (
				<IconButton label={`跳到最后一个${noun}`} onClick={() => reveal(view, kind, rows[rows.length - 1])}>
					<ArrowDownwardIcon aria-hidden />
				</IconButton>
			)}
			{open && (
				<div ref={results} className={toneClass("menu-content", styles.results)}>
					<ToneInput
						ref={field}
						type="search"
						aria-label={`筛选已加载的${noun}`}
						autoComplete="off"
						value={query}
						onChange={(event) => {
							setQuery(event.target.value);
							setIndex(0);
						}}
						onKeyDown={(event) => {
							if (event.nativeEvent.isComposing) return;
							if (event.key === "ArrowDown" || event.key === "ArrowUp") {
								event.preventDefault();
								event.stopPropagation();
								setIndex(nextIndex(selected, event.key === "ArrowDown" ? 1 : -1, filtered.length));
							} else if (event.key === "Enter" && filtered[selected]) {
								event.preventDefault();
								event.stopPropagation();
								select(filtered[selected]);
							}
						}}
					/>
					<output className={styles.count}>
						{filtered.length ? `${selected + 1} / ${filtered.length}` : "无匹配项"}
					</output>
					{visible.map((row, offset) => (
						<button
							className={toneClass("menu-item", styles.result)}
							type="button"
							key={row.index}
							data-highlighted={first + offset === selected || undefined}
							onClick={() => select(row)}
						>
							<span>{row.index + 1}</span>
							<span dir="auto">{row.label}</span>
						</button>
					))}
				</div>
			)}
		</ToneScope>
	);
}

function Preview({ path, anchor, view }: { path: string; anchor: HTMLElement; view: HTMLElement }) {
	const [expanded, setExpanded] = useState(false);
	const { folder, name } = pathParts(path);
	const menu = anchor.querySelector<HTMLButtonElement>("[data-files-file-menu-button]");
	return (
		<div
			data-rb-tools=""
			role="toolbar"
			aria-label="文件路径"
			className={toneClass("breadcrumb", styles.path)}
			onBlur={(event) => {
				if (!event.currentTarget.contains(event.relatedTarget)) setExpanded(false);
			}}
			onKeyDown={(event) => {
				if (expanded && event.key === "Escape") {
					event.preventDefault();
					event.stopPropagation();
					event.currentTarget.querySelector("button")?.focus();
					setExpanded(false);
				}
			}}
		>
			{folder && (
				<ToneButton
					size="sm"
					variant="ghost"
					aria-label={expanded ? "收起完整路径" : "展开完整路径"}
					aria-expanded={expanded}
					onClick={() => setExpanded(!expanded)}
				>
					{expanded ? "收起" : "路径"}
				</ToneButton>
			)}
			<span className={styles.name} dir="auto" title={path}>
				{name}
			</span>
			{expanded && (
				<div className={toneClass("popover-content", styles.fullPath)}>
					<bdi>{path}</bdi>
					{menu && !menu.closest(unavailable) && (
						<ToneButton
							size="sm"
							variant="ghost"
							onClick={() => {
								if (!active(view) || !anchor.contains(menu) || menu.closest(unavailable)) return;
								menu.focus({ preventScroll: true });
								menu.click();
								setExpanded(false);
							}}
						>
							文件操作
						</ToneButton>
					)}
				</div>
			)}
		</div>
	);
}

function Workbench({ view, anchor, kind }: { view: HTMLElement; anchor: HTMLElement; kind: "desk" | "lead" }) {
	const group =
		kind === "desk"
			? anchor.querySelector('nav[aria-label="工作台面板"]')
			: anchor.querySelector("[data-lead-layout]")?.parentElement;
	const buttons = Array.from(group?.querySelectorAll<HTMLButtonElement>(":scope > button[aria-pressed]") ?? []);
	const valid =
		buttons.length > 1 &&
		buttons.filter((node) => node.getAttribute("aria-pressed") === "true").length === 1 &&
		buttons.every((node) => node.textContent?.trim() && !node.closest(unavailable)) &&
		new Set(buttons.map((node) => node.textContent)).size === buttons.length;
	const proxy = useRef<HTMLDivElement>(null);

	useLayoutEffect(() => {
		if (!valid || !group) return;
		const originals = Array.from(group.querySelectorAll(":scope > button[aria-pressed]"));
		const source = document.activeElement ? originals.indexOf(document.activeElement) : -1;
		const replacement = proxy.current;
		if (source >= 0) replacement?.querySelectorAll("button").item(source)?.focus({ preventScroll: true });
		return () => {
			const choices: Element[] = Array.from(replacement?.querySelectorAll("button") ?? []);
			const focused = document.activeElement ? choices.indexOf(document.activeElement) : -1;
			const original = originals[focused];
			if (original instanceof HTMLElement && original.isConnected && !original.closest(unavailable))
				original.focus({ preventScroll: true });
		};
	}, [group, valid]);
	return (
		<>
			{group &&
				valid &&
				createPortal(
					<div data-rb-tools="" ref={proxy} className={toneClass("segmented", styles.segments)}>
						{buttons.map((button) => (
							<button
								key={button.textContent}
								type="button"
								className={toneClass("segmented-item", styles.segment)}
								aria-pressed={button.getAttribute("aria-pressed") === "true"}
								onClick={() => {
									if (active(view) && group.contains(button) && !button.closest(unavailable)) button.click();
								}}
							>
								{button.textContent}
							</button>
						))}
					</div>,
					group,
				)}
			{createPortal(
				<ToneScope data-rb-tools="" className={styles.back}>
					<ToneButton
						size="sm"
						variant="ghost"
						onClick={() => {
							if (!active(view)) return;
							const chosen =
								group?.querySelector<HTMLElement>('[data-rb-tools] button[aria-pressed="true"]') ??
								group?.querySelector<HTMLElement>('button[aria-pressed="true"]');
							chosen?.focus({ preventScroll: true });
							anchor.scrollTop = 0;
						}}
					>
						<ArrowUpwardIcon aria-hidden />
						返回顶部
					</ToneButton>
				</ToneScope>,
				anchor,
			)}
		</>
	);
}

function IconButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
	return (
		<ToneButton aria-label={label} title={label} size="sm" variant="ghost" onClick={onClick}>
			{children}
		</ToneButton>
	);
}

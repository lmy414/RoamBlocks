import { defineFacet, type SessionId } from "@earendil-works/pi-roam/v1";
import { AgentConversation } from "@earendil-works/pi-roam/v1/sessions";
import {
	ChevronRightIcon,
	type ConversationView,
	createPortal,
	pageHold,
	useHeld,
	useMessageText,
	useRegistry,
} from "@earendil-works/pi-roam/v1/web";
import {
	type ToolCall,
	type ToolCard,
	ToolCards,
	type TranscriptProps,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { Component, type ReactNode, useId, useLayoutEffect, useRef, useState } from "react";
import { ToneBadge, ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import styles from "./activity.module.css";
import { records, type Scope, visibleParts } from "./records.ts";

class Boundary extends Component<{ children: ReactNode; fallback?: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

const labels = {
	done: "已完成",
	error: "失败",
	cancelled: "已取消",
	interrupted: "已中断",
	pending: "等待中",
	running: "运行中",
	parked: "已暂停",
};

function Detail({ call, card }: { call: ToolCall; card?: ToolCard }) {
	const DetailView = card?.detail;
	const { input, file, output } = visibleParts(call, card);
	return (
		<>
			{file && <div className={styles.path}>{file}</div>}
			{input && (
				<pre className={toneClass("code-block", styles.code)} data-part="参数">
					{input}
				</pre>
			)}
			{DetailView ? (
				<DetailView call={call} />
			) : (
				output && (
					<pre className={toneClass("code-block", styles.code)} data-part="结果">
						{output}
					</pre>
				)
			)}
		</>
	);
}

function Title({ call, card }: { call: ToolCall; card?: ToolCard }) {
	const text = useMessageText();
	const running = call.status === "pending" || call.status === "running" || call.status === "parked";
	const label = (running ? card?.running?.(call) : undefined) ?? card?.describe?.(call);
	return <span className={styles.name}>{label ? text(label.verb) : call.name}</span>;
}

function failed(call: ToolCall) {
	return call.status === "error" || call.status === "interrupted";
}

function Step({ call, card, initialOpen }: { call: ToolCall; card?: ToolCard; initialOpen: boolean }) {
	const [open, setOpen] = useState(initialOpen);
	useLayoutEffect(() => {
		if (initialOpen) setOpen(true);
	}, [initialOpen]);

	return (
		<li className={toneClass("accordion-item", styles.item)}>
			<details
				open={open}
				data-failed={failed(call) || undefined}
				onToggle={(event) => setOpen(event.currentTarget.open)}
			>
				<summary className={toneClass("accordion-trigger", styles.heading)} data-state={open ? "open" : "closed"}>
					<span className={toneClass("list-cell", styles.cell)} data-interactive="true">
						<span className={toneClass("accordion-chevron", styles.chevron)} aria-hidden>
							<ChevronRightIcon />
						</span>
						<Title call={call} card={card} />
						<ToneBadge className={styles.status} data-state={call.status}>
							{labels[call.status]}
						</ToneBadge>
					</span>
				</summary>
				<div className={toneClass("accordion-panel", styles.body)}>
					<Detail call={call} card={card} />
				</div>
			</details>
		</li>
	);
}

function Steps({ calls }: { calls: ToolCall[] }) {
	const cards = useRegistry(ToolCards);
	const list = useRef<HTMLOListElement>(null);
	const failures = calls.filter(failed).length;

	function locateFailure() {
		const items = list.current?.querySelectorAll<HTMLDetailsElement>("details[data-failed]");
		if (!items?.length) return;
		const index = [...items].findIndex((item) => item.hasAttribute("data-located"));
		const next = items[(index + 1) % items.length]!;
		items[index]?.removeAttribute("data-located");
		next.setAttribute("data-located", "");
		next.open = true;
		next.querySelector("summary")?.focus();
	}

	return (
		<>
			{failures > 0 && calls.length > 1 && (
				<ToneButton variant="ghost" size="sm" className={styles.locate} data-rb-locate="" onClick={locateFailure}>
					定位异常（{failures}）
				</ToneButton>
			)}
			<ol ref={list} className={toneClass("accordion", styles.steps)}>
				{calls.map((call) => (
					<Step
						key={call.toolCall}
						call={call}
						card={cards?.get(call.name)?.value.card}
						initialOpen={calls.length === 1 || failed(call)}
					/>
				))}
			</ol>
		</>
	);
}

function NativeFallback({ restore }: { restore: () => void }) {
	useLayoutEffect(() => restore(), [restore]);
	return null;
}

function Read({ scope, restore }: { scope: Scope; restore: () => void }) {
	const hold = useHeld(
		AgentConversation,
		{ session: scope.session, conversation: scope.conversation as NonNullable<TranscriptProps["conversation"]> },
		["view"],
	);
	if (hold.kind === "loading") return <output>读取中…</output>;
	if (hold.kind !== "ready" || !hold.held.can.read || !hold.held.data.view)
		return <NativeFallback restore={restore} />;
	const calls = records(hold.held.data.view as ConversationView, scope);
	return calls.length ? <Steps calls={calls} /> : <NativeFallback restore={restore} />;
}

// 观察器可能先移除挂载节点，React 随后才卸载 portal。两条路径共享一次清理。
const releases = new WeakMap<HTMLElement, () => void>();

// Pi 的 Ticker 仍接收真实指针、滚轮和拖动。它在捕获阶段过滤拖动后的点击。
// 仅在同一行的正文命中时展开，原生按钮的键盘激活与右端点击照常到达 Pi。
function Inline({ mount }: { mount: Mount }) {
	const { button, scope, node } = mount;
	const [open, setOpen] = useState(false);
	const [fallback, setFallback] = useState(false);
	const id = useId();
	const descriptionId = button.id || `${id}-native`;
	const trigger = useRef<HTMLButtonElement>(null);

	useLayoutEffect(() => {
		const summary = trigger.current;
		if (!summary || fallback || !node.isConnected || node.nextElementSibling !== button) return;
		const description = button.getAttribute("aria-description");
		const name = button.getAttribute("aria-label");
		const hint = "打开原生详情";
		const updatedName = name ? `${name}，详情` : null;
		const label = document.createElement("span");
		label.className = styles.nativeDetail;
		label.dataset.rbNativeDetail = "";
		label.textContent = "详情";
		const assignedId = !button.id;
		function click(event: MouseEvent) {
			if (
				event.defaultPrevented ||
				event.detail === 0 ||
				!summary?.isConnected ||
				node.nextElementSibling !== button
			)
				return;
			try {
				if (event.target === label) {
					button.focus({ preventScroll: true });
					return;
				}
				const box = summary.getBoundingClientRect();
				if (event.clientX < box.left || event.clientX >= box.right) {
					button.focus({ preventScroll: true });
					return;
				}
				summary.click();
				event.stopPropagation();
			} catch {
				setFallback(true);
			}
		}
		function cleanup() {
			if (releases.get(node) !== cleanup) return;
			releases.delete(node);
			button.removeEventListener("click", click);
			label.remove();
			if (assignedId && button.id === descriptionId) button.removeAttribute("id");
			if (name && button.getAttribute("aria-label") === updatedName) button.setAttribute("aria-label", name);
			if (button.getAttribute("aria-description") === hint) {
				if (description === null) button.removeAttribute("aria-description");
				else button.setAttribute("aria-description", description);
			}
			if (node.contains(document.activeElement) && button.isConnected) button.focus({ preventScroll: true });
		}
		releases.set(node, cleanup);
		try {
			button.append(label);
			if (assignedId) button.id = descriptionId;
			if (updatedName) button.setAttribute("aria-label", updatedName);
			button.setAttribute("aria-description", hint);
			button.addEventListener("click", click);
		} catch {
			cleanup();
			setFallback(true);
			return;
		}
		return cleanup;
	}, [button, node, fallback, descriptionId]);

	function close() {
		trigger.current?.focus();
		setOpen(false);
	}
	function restore() {
		if (node.contains(document.activeElement)) button.focus();
		setFallback(true);
	}
	if (fallback) return null;
	return (
		<ToneScope
			className={styles.scope}
			onKeyDown={(event) => {
				if (open && event.key === "Escape" && !event.defaultPrevented) {
					event.preventDefault();
					event.stopPropagation();
					close();
				}
			}}
		>
			<ToneButton
				ref={trigger}
				className={styles.summary}
				variant="ghost"
				size="sm"
				data-rb-activity=""
				aria-expanded={open}
				aria-controls={open ? id : undefined}
				aria-label={open ? "收起工具步骤" : "展开工具步骤"}
				aria-describedby={descriptionId}
				onClick={(event) => {
					event.currentTarget.focus({ preventScroll: true });
					setOpen(!open);
				}}
			>
				<ChevronRightIcon aria-hidden />
			</ToneButton>
			{open && (
				<section className={styles.panel} id={id} aria-label="工具步骤">
					<Boundary fallback={<NativeFallback restore={restore} />}>
						<Read scope={scope} restore={restore} />
					</Boundary>
				</section>
			)}
		</ToneScope>
	);
}

const selector = "button[data-transcript-activity],button[data-transcript-step-row]";
const changedRows = `${selector},[data-row-key]`;
type Target = { row: HTMLElement; scope: Scope; parent: HTMLElement };
function target(button: HTMLElement, cache: Map<HTMLElement, Set<string>>): Target | undefined {
	const row = button.closest<HTMLElement>("[data-row-key]");
	const transcript = row?.closest<HTMLElement>("[data-transcript]");
	const frame = transcript?.closest<HTMLElement>("[data-coding-session],[data-transcript-session]")?.dataset;
	const session = (frame?.codingSession ?? frame?.transcriptSession) as SessionId;
	const conversation = transcript?.dataset.transcript;
	const parent = button.parentElement;
	if (!row || !parent || !transcript || !session || !conversation || !/^[1-9]\d{0,19}$/.test(conversation)) return;
	const key = row.dataset.rowKey ?? "";
	const single = button.hasAttribute("data-transcript-step-row");
	const anchor = row.dataset.scrollAnchor ?? "";
	const last = single ? button.dataset.value : anchor.startsWith("run:") ? anchor.slice(4) : button.dataset.value;
	if (button.closest("[data-transcript-shown],[data-transcript-steps],[hidden],[inert],[aria-hidden=true]")) return;
	if (button.matches(":disabled,[aria-disabled=true]") || button.querySelector("button,a,input,select,textarea"))
		return;
	if (button.hasAttribute("aria-labelledby") || (single && !button.dataset.transcriptStepRow)) return;
	if (row.querySelectorAll(selector).length !== 1 || parent.closest("button,a,[role=button]")) return;
	if (!single && !anchor.startsWith("run:") && !button.hasAttribute("data-active")) return;
	if (button.dataset.value?.startsWith("t:") || button.dataset.value?.startsWith("w:")) return;
	if (!last || last === "waiting" || last === "done" || last.startsWith("t:") || last.startsWith("w:")) return;
	if (single ? key !== `s:${last}` && key !== `c:${last}` : !key.startsWith("act:")) return;
	let boundaries = cache.get(transcript);
	if (!boundaries) {
		boundaries = new Set<string>();
		cache.set(transcript, boundaries);
		for (const item of transcript.querySelectorAll<HTMLElement>("[data-row-key]")) {
			if (item.closest("[data-transcript]") === transcript) boundaries.add(item.dataset.rowKey ?? "");
		}
	}
	return { row, parent, scope: { session, conversation, key, last, single, boundaries } };
}

type Mount = Target & { button: HTMLElement; node: HTMLElement; id: number };

function same(previous: Mount, next: Target) {
	const a = previous.scope;
	const b = next.scope;
	return (
		previous.row === next.row &&
		previous.parent === next.parent &&
		a.session === b.session &&
		a.conversation === b.conversation &&
		a.key === b.key &&
		a.single === b.single &&
		(a.last === b.last || previous.button.hasAttribute("data-active"))
	);
}

function Activity() {
	const [mounts, setMounts] = useState<Mount[]>([]);
	useLayoutEffect(() => {
		const current = new Map<HTMLElement, Mount>();
		const desktop = window.matchMedia?.("(min-width: 48rem)");
		const sizes = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(refresh);
		const observed = new Set<Element>();
		let seq = 0;
		function remove({ node }: Mount) {
			releases.get(node)?.();
			node.remove();
		}
		function clear() {
			for (const mount of current.values()) remove(mount);
			current.clear();
		}
		function refresh() {
			try {
				let changed = false;
				const cache = new Map<HTMLElement, Set<string>>();
				const buttons = new Set<HTMLElement>();
				const panes = new Set<Element>();
				if (desktop?.matches !== false) {
					for (const button of document.querySelectorAll<HTMLElement>(selector)) {
						const pane = button.closest<HTMLElement>("[data-transcript-scroller]");
						if (pane) {
							panes.add(pane);
							if (!observed.has(pane)) sizes?.observe(pane);
							if (pane.clientWidth > 0 && pane.clientWidth < 384) continue;
						}
						buttons.add(button);
					}
				}
				for (const pane of observed) if (!panes.has(pane)) sizes?.unobserve(pane);
				observed.clear();
				for (const pane of panes) observed.add(pane);
				for (const [button, mount] of current) {
					const next = buttons.has(button) ? target(button, cache) : undefined;
					if (
						!next ||
						!same(mount, next) ||
						mount.node.parentElement !== next.parent ||
						mount.node.nextElementSibling !== button
					) {
						remove(mount);
						current.delete(button);
						changed = true;
					} else if (
						mount.scope.last !== next.scope.last ||
						mount.scope.boundaries.size !== next.scope.boundaries.size ||
						[...mount.scope.boundaries].some((key) => !next.scope.boundaries.has(key))
					) {
						current.set(button, { ...mount, ...next });
						changed = true;
					}
				}
				for (const button of buttons) {
					if (current.has(button)) continue;
					const next = target(button, cache);
					if (!next) continue;
					const node = document.createElement("div");
					node.className = styles.mount;
					current.set(button, { ...next, button, node, id: ++seq });
					button.before(node);
					changed = true;
				}
				if (changed) setMounts([...current.values()]);
			} catch {
				observer.disconnect();
				sizes?.disconnect();
				desktop?.removeEventListener("change", refresh);
				clear();
				setMounts([]);
			}
		}
		const observer = new MutationObserver((changes) => {
			if (
				changes.some(
					(change) =>
						(change.type === "attributes" &&
							change.target instanceof Element &&
							(change.target.matches(changedRows) || change.target.querySelector(selector))) ||
						[...change.addedNodes, ...change.removedNodes].some(
							(node) =>
								node instanceof Element && (node.matches(changedRows) || node.querySelector(changedRows)),
						),
				)
			)
				refresh();
		});
		observer.observe(document.body, {
			subtree: true,
			childList: true,
			attributes: true,
			attributeFilter: [
				"data-transcript",
				"data-coding-session",
				"data-transcript-session",
				"data-row-key",
				"data-scroll-anchor",
				"data-value",
				"data-active",
				"hidden",
				"disabled",
				"inert",
				"aria-disabled",
				"aria-hidden",
				"data-transcript-activity",
				"data-transcript-step-row",
			],
		});
		desktop?.addEventListener("change", refresh);
		refresh();
		return () => {
			sizes?.disconnect();
			desktop?.removeEventListener("change", refresh);
			observer.disconnect();
			clear();
		};
	}, []);
	return (
		<>
			{mounts.map((mount) =>
				createPortal(
					<Boundary>
						<Inline mount={mount} />
					</Boundary>,
					mount.node,
					String(mount.id),
				),
			)}
		</>
	);
}

export function ActivityHold() {
	return (
		<Boundary>
			<Activity />
		</Boundary>
	);
}

export default defineFacet((_, self) => {
	pageHold(self, () => <ActivityHold />);
});

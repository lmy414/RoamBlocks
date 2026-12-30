import { defineFacet, type SessionId } from "@earendil-works/pi-roam/v1";
import type { ConversationKey } from "@earendil-works/pi-roam/v1/harness";
import { AgentConversation } from "@earendil-works/pi-roam/v1/sessions";
import {
	type ConversationView,
	createPortal,
	type EntryRecord,
	type Held,
	pageHold,
	useAction,
	useHeld,
} from "@earendil-works/pi-roam/v1/web";
import { Component, type ReactNode, useEffect, useState } from "react";
import { brief, records, type Scope } from "./records.ts";
import styles from "./steps.module.css";

class Guard extends Component<{ children: ReactNode; fallback?: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

type Target = Scope & {
	button: HTMLElement;
	row: HTMLElement;
	session: SessionId;
	conversation: ConversationKey;
};
function target(button: HTMLElement): Target | undefined {
	const row = button.closest<HTMLElement>("[data-row-key]");
	const conversation = row?.closest<HTMLElement>("[data-transcript]")?.dataset.transcript as ConversationKey;
	const frame = row?.closest<HTMLElement>("[data-coding-session],[data-transcript-session]")?.dataset;
	const session = (frame?.codingSession ?? frame?.transcriptSession) as SessionId;
	if (!row || !conversation || !session) return;
	const anchor = row.dataset.scrollAnchor ?? "";
	const single = button.hasAttribute("data-transcript-step-row");
	const key = row.dataset.rowKey ?? "";
	const active = button.hasAttribute("data-active");
	const last = single
		? (button.dataset.value ?? key.slice(2))
		: anchor.startsWith("run:")
			? anchor.slice(4)
			: active
				? (button.dataset.value ?? "")
				: "";
	if (!last || (!single && !key.startsWith("act:"))) return;
	const boundaries = new Set<string>();
	const chat = row.closest("[data-transcript]");
	for (const item of chat?.querySelectorAll<HTMLElement>("[data-row-key]") ?? []) {
		if (item.closest("[data-transcript]") === chat) boundaries.add(item.dataset.rowKey ?? "");
	}
	return { row, button, session, conversation, last, key, active, single, boundaries };
}
function Panel({ run }: { run: Target }) {
	const { session, conversation } = run;
	const hold = useHeld(AgentConversation, { session, conversation }, ["view"]);
	if (hold.kind === "loading") return <>读取步骤…</>;
	if (hold.kind !== "ready" || !hold.held.can.read) return <>暂时无法读取步骤</>;
	return <ReadSteps run={run} reader={hold.held.can.read} view={hold.held.data.view as ConversationView} />;
}

// A transcript can still display older pages outside the feed's latest window.
// Load only on demand, bounded to one older page per press, scoped to this hold.
function ReadSteps({
	run,
	reader,
	view,
}: {
	run: Target;
	reader: NonNullable<Held<typeof AgentConversation>["can"]["read"]>;
	view: ConversationView;
}) {
	const { overlap } = useAction(reader);
	const [older, setOlder] = useState<EntryRecord[]>([]);
	const [status, setStatus] = useState("idle");
	const cursor = older[0]?.id ?? view.before;
	async function load() {
		if (!cursor || status === "loading") return;
		setStatus("loading");
		try {
			const response = await overlap((ctx) =>
				reader.entries({ maxEntry: cursor, order: "descending", limit: 100 }, ctx),
			);
			if (!("value" in response)) {
				setStatus("failed");
				return;
			}
			const page = (response.value.items as EntryRecord[])
				.filter((item) => !older.length || item.id < cursor)
				.sort((a, b) => a.id - b.id);
			setOlder([...page, ...older]);
			setStatus(response.value.more && page.length ? "idle" : "end");
		} catch {
			setStatus("failed");
		}
	}
	const history = older.length ? { ...view, entries: [...older, ...view.entries] } : view;
	const steps = records(history, run);
	if (!steps.length && cursor && status !== "end")
		return (
			<button type="button" disabled={status === "loading"} onClick={() => void load()}>
				{status === "loading" ? "读取中…" : status === "failed" ? "重试" : "读取更早步骤"}
			</button>
		);
	if (!steps.length) return <>当前记录中找不到完整步骤</>;
	return (
		<>
			{steps.map((step, index) => (
				<details key={step.id} open={step.status === "失败" || steps.length === 1}>
					<summary>
						<span data-error={step.status === "失败"}>
							{index + 1} · {step.title} · {step.status}
						</span>
						{step.input || step.output ? (
							<span className={styles.preview}>{brief(step.input || step.output)}</span>
						) : null}
					</summary>
					{step.input ? <pre>{step.input}</pre> : null}
					<pre>{step.output || "暂无文本输出"}</pre>
				</details>
			))}
		</>
	);
}

type Open = Target & { mount: HTMLElement; expanded: string | null; controls: string | null };
function release(run: Open) {
	run.mount.remove();
	if (run.controls === null) run.button.removeAttribute("aria-controls");
	else run.button.setAttribute("aria-controls", run.controls);
	if (run.expanded === null) run.button.removeAttribute("aria-expanded");
	else run.button.setAttribute("aria-expanded", run.expanded);
}

// Neither ActivityRow nor its opener is a replaceable component. Intercept only its
// native activation, before React delegates to the side / mobile sheet handler.
function Inline() {
	const [runs, setRuns] = useState<Open[]>([]);
	const [layout, setLayout] = useState("A");
	useEffect(() => {
		const open = new Map<HTMLElement, Open>();
		let seq = 0;
		const sync = () => setRuns([...open.values()]);
		const close = (run: Open) => {
			open.delete(run.button);
			release(run);
			sync();
		};
		const observer = new MutationObserver((changes) => {
			if (
				!open.size ||
				!changes.some(
					(change) =>
						change.type === "attributes" ||
						[...change.addedNodes, ...change.removedNodes].some(
							(node) =>
								node instanceof Element &&
								(node.matches("[data-row-key],[data-transcript],button") ||
									node.querySelector("[data-row-key],[data-transcript],button")),
						),
				)
			)
				return;
			for (const run of open.values()) {
				const next = target(run.button);
				if (
					!run.mount.isConnected ||
					!next ||
					next.session !== run.session ||
					next.conversation !== run.conversation ||
					next.row !== run.row
				) {
					close(run);
					continue;
				}
				if (
					next.last !== run.last ||
					next.active !== run.active ||
					next.key !== run.key ||
					next.boundaries.size !== run.boundaries.size ||
					[...next.boundaries].some((key) => !run.boundaries.has(key))
				) {
					open.set(run.button, { ...run, ...next });
					sync();
				}
			}
		});
		function click(event: MouseEvent) {
			try {
				const button =
					event.target instanceof Element
						? event.target.closest<HTMLElement>(
								"button[data-transcript-activity],button[data-transcript-step-row]",
							)
						: null;
				if (!button || event.defaultPrevented) return;
				const old = open.get(button);
				if (old) {
					close(old);
					event.stopPropagation();
					return;
				}
				const run = target(button);
				if (!run) return;
				const mount = document.createElement("div");
				mount.id = `rb-inline-${++seq}`;
				// Stay in the measured row but outside the ticker's own clipped viewport.
				const card = button.closest("[data-transcript-call],[data-transcript-shown]");
				if (card && run.row.contains(card)) button.parentElement?.after(mount);
				else run.row.append(mount);
				if (!mount.isConnected) return;
				open.set(button, {
					...run,
					mount,
					expanded: button.getAttribute("aria-expanded"),
					controls: button.getAttribute("aria-controls"),
				});
				button.setAttribute("aria-expanded", "true");
				button.setAttribute("aria-controls", mount.id);
				sync();
				event.stopPropagation();
			} catch {
				/* A changed host DOM must not disable chat. */
			}
		}
		document.addEventListener("click", click, true);
		observer.observe(document.body, {
			childList: true,
			subtree: true,
			attributes: true,
			attributeFilter: [
				"data-row-key",
				"data-scroll-anchor",
				"data-transcript",
				"data-coding-session",
				"data-transcript-session",
				"data-active",
				"data-value",
			],
		});
		return () => {
			observer.disconnect();
			document.removeEventListener("click", click, true);
			for (const run of open.values()) release(run);
		};
	}, []);
	return (
		<>
			{runs.map((run) =>
				createPortal(
					<section className={styles.panel} data-layout={layout} aria-label="本次步骤">
						<Guard fallback="步骤无法显示">
							<Panel run={run} />
						</Guard>
						<footer>
							<select aria-label="步骤样式" value={layout} onChange={(e) => setLayout(e.target.value)}>
								<option value="A">A 时间线</option>
								<option value="B">B 卡片</option>
								<option value="C">C 紧凑</option>
							</select>
						</footer>
					</section>,
					run.mount,
					run.mount.id,
				),
			)}
		</>
	);
}
export default defineFacet((_, self) => {
	pageHold(self, () => (
		<Guard>
			<Inline />
		</Guard>
	));
});

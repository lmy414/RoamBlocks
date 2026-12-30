import { imageLinks, Markdown } from "@earendil-works/elanor-markdown/react";
import {
	BACKGROUND_CONTEXT,
	defineFacet,
	Me,
	PI_WORKSPACE,
	sessionOf,
	type WorkspaceId,
} from "@earendil-works/pi-roam/v1";
import { createPortal, pageHold, useHeld, useHost, useSelection, useWorkspace } from "@earendil-works/pi-roam/v1/web";
import { SessionFrame } from "@earendil-works/pi-roam/v1/web/coding";
import {
	Component,
	memo,
	type ReactNode,
	useCallback,
	useEffect,
	useId,
	useLayoutEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { type TaskCard, taskFeed } from "./channel-feed.ts";
import { ChannelPanel } from "./channel-panel.tsx";
import { type Contact, contacts } from "./contacts.ts";
import { Bots, type Change, Home, Projects, type Snapshot, type Task } from "./contract.ts";
import {
	ArrowLeft,
	ArrowUp,
	ClipboardCheck,
	ClipboardList,
	Copy,
	Download,
	FileText,
	LucideProvider,
	Menu,
	RotateCcw,
	TONE_ICON_SIZES,
	TONE_ICON_STROKE,
	ToneAlert,
	ToneButton,
	ToneCard,
	ToneChatMessage,
	ToneCheckbox,
	ToneEmptyState,
	ToneSpinner,
	ToneTextarea,
	Undo2,
	X,
} from "./dist/tone.js";
import tone from "./dist/tone.module.css";
import s from "./home.module.css";
import { IsolatedConversation, type RunDraft, type Selection } from "./isolated-conversation.tsx";
import {
	DETAIL_INTERVAL,
	type LinkedRow,
	type LinkedSource,
	ListenerPage,
	roomOf,
	SIDEBAR_INTERVAL,
	TaskAccess,
	taskRows,
	taskSchedule,
	treeName,
	treeStatus,
	useMonitor,
} from "./navigation.tsx";
import { ProjectLinks, Rail } from "./people.tsx";
import { Portrait } from "./portrait.tsx";
import { Progress, time } from "./progress.tsx";
import { release } from "./release.ts";
import { TreeMenu, TreePicker, useTrees } from "./trees.tsx";
import { bindWriting } from "./writing.ts";

// Pi owns the conversation, subscriptions, composer and attachments. Bunny's polling
// and the menu's Git status should not refresh the whole frame.
const DirectChat = memo(function DirectChat({ id }: { id: WorkspaceId }) {
	return <SessionFrame session={sessionOf(id)} />;
});

export default defineFacet((_host, self) => pageHold(self, Entry));
class Guard extends Component<{ children: ReactNode; fallback?: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? (this.props.fallback ?? null) : this.props.children;
	}
}
const Answer = memo(function Answer({
	text,
	at,
	quote,
	disabled,
}: {
	text: string;
	at: number;
	quote: (text: string) => void;
	disabled: boolean;
}) {
	const [result, notify] = useState("");
	async function copy() {
		try {
			await navigator.clipboard.writeText(text);
			notify("已复制");
		} catch {
			notify("复制失败，请手动选择文字");
		}
	}
	function download() {
		try {
			const url = URL.createObjectURL(new Blob([text], { type: "text/markdown;charset=utf-8" }));
			try {
				const link = document.createElement("a");
				link.href = url;
				link.download = `answer-${at}.md`;
				link.click();
				notify("已请求下载");
			} finally {
				window.setTimeout(() => URL.revokeObjectURL(url), 1000);
			}
		} catch {
			notify("下载失败，请重试");
		}
	}
	return (
		<>
			<Guard fallback={<span className={s.text}>{text}</span>}>
				<div className={s.markdown}>
					<Markdown text={text} components={imageLinks} breaks />
				</div>
			</Guard>
			<div className={s.tools}>
				<ToneButton size="icon-sm" variant="ghost" aria-label="复制回答" title="复制回答" onClick={copy}>
					<Copy />
				</ToneButton>
				<ToneButton
					size="icon-sm"
					variant="ghost"
					aria-label="引用"
					title="引用"
					disabled={disabled}
					onClick={() => quote(text)}
				>
					<Undo2 />
				</ToneButton>
				<ToneButton
					size="icon-sm"
					variant="ghost"
					aria-label="下载 Markdown"
					title="下载 Markdown"
					onClick={download}
				>
					<Download />
				</ToneButton>
				<time>{time(at)}</time>
				<output>{result}</output>
			</div>
		</>
	);
});
export function TaskProgress({
	card,
	quote,
	saving,
	suspended,
	scheduleUnknown,
	...progress
}: {
	card: TaskCard;
	quote: (text: string) => void;
	saving: boolean;
	suspended?: boolean;
	scheduleUnknown?: boolean;
} & Omit<Parameters<typeof Progress>[0], "task" | "suspended" | "scheduleUnknown">) {
	return (
		<>
			<Progress task={card.task} suspended={suspended} scheduleUnknown={scheduleUnknown} {...progress} />
			{[...card.reports.values()]
				.sort((a, b) => a.round - b.round)
				.map((report) => (
					<div key={report.round}>
						<span className={s.byline}>
							{card.task.botName ?? "执行者"} · 第 {report.round} 轮回报
						</span>
						<Answer text={report.text} at={report.at} quote={quote} disabled={saving} />
					</div>
				))}
		</>
	);
}
function Entry() {
	return (
		<Guard>
			<LucideProvider size={TONE_ICON_SIZES.md} strokeWidth={TONE_ICON_STROKE} absoluteStrokeWidth>
				<Ready />
			</LucideProvider>
		</Guard>
	);
}
function Ready() {
	const me = useHeld(Me, {}, ["me"]);
	const pi = useWorkspace(PI_WORKSPACE, ["info"]);
	const [open, show] = useState(true);
	// Distinguish pending holds from a guest, a rejected hold or a failed connection.
	if (me.kind !== "loading" && (me.kind !== "ready" || me.held.data.me.kind !== "person")) return null;
	if (pi.kind !== "loading" && (pi.kind !== "ready" || !pi.held.data.info.present)) return null;
	if (me.kind === "loading" || pi.kind === "loading")
		return open ? createPortal(<Opening leave={() => show(false)} />, document.body) : null;
	const root = pi.held.data.info.workspace;
	return createPortal(<Desk key={root} pi={root} open={open} show={show} />, document.body);
}

// The host paints its own page alongside page holds. Cover it in the same commit,
// without mounting a conversation, reading drafts or acknowledging an update.
function Opening({ leave }: { leave: () => void }) {
	const dialog = useRef<HTMLDialogElement>(null);
	useLayoutEffect(() => {
		const panel = dialog.current;
		if (!panel) return;
		panel.showModal();
		// Enter during startup must not activate the escape route.
		panel.focus({ preventScroll: true });
		return () => panel.close();
	}, []);
	return (
		<dialog
			ref={dialog}
			className={`${tone.scope} ${s.home}`}
			data-tone-font="system"
			data-rb-opening=""
			aria-label="正在打开工作台"
			onCancel={leave}
		>
			<aside className={s.rail} aria-hidden="true">
				<div className={s.lead}>
					<span className={s.placeholder} />
				</div>
				<div className={s.railTop}>
					<div className={s.folderTitle}>
						<h2>项目 Bot</h2>
					</div>
					<div className={s.placeholder} />
				</div>
			</aside>
			<main className={s.main}>
				<header inert>
					<span className={s.menu} />
					<div className={s.identity}>
						<span className={s.portrait} />
						<span className={s.placeholder} />
					</div>
				</header>
				<div className={s.opening}>
					<ToneSpinner label="正在打开工作台…" />
					<ToneButton size="sm" variant="ghost" onClick={leave}>
						原工作台与旧任务
					</ToneButton>
				</div>
				<footer className={s.column} aria-hidden="true">
					<ToneCard density="compact" radius="lg" className={s.composer}>
						<div className={s.draft} />
					</ToneCard>
				</footer>
			</main>
		</dialog>
	);
}
const submitActions = {
	chat: { text: "发送", icon: <ArrowUp /> },
	assign: { text: "确认交办", icon: <ClipboardList /> },
	accept: { text: "确认验收", icon: <ClipboardCheck /> },
	revise: { text: "请原执行者补证", icon: <Undo2 /> },
};

type Draft = {
	issues?: string;
	botId?: string;
	projectId?: string;
	treeId?: string;
	kind: Change["kind"];
	text: string;
	request: string;
	write?: boolean;
	task?: string;
	round?: number;
	previous?: Draft;
};
function blank(): Draft {
	return { kind: "chat", text: "", request: crypto.randomUUID() };
}
function draftAt(key: string) {
	try {
		const saved = JSON.parse(sessionStorage.getItem(key) ?? "null");
		if (saved && typeof saved.text === "string" && saved.request) return saved as Draft;
	} catch {}
	return blank();
}
type ChildView = { project: string; task?: string };
function recentChat(key: string) {
	try {
		const ids = JSON.parse(sessionStorage.getItem(key) ?? "null");
		if (typeof ids?.person === "string" && typeof ids.direct === "string") {
			const child = ids.child;
			const valid =
				child && typeof child.project === "string" && (child.task === undefined || typeof child.task === "string")
					? ({ project: child.project, task: child.task } as ChildView)
					: undefined;
			return { person: ids.person as WorkspaceId, direct: ids.direct as WorkspaceId, child: valid };
		}
	} catch {}
}
export function Conversation({
	pi,
	view,
	leave,
	send,
	install,
	error,
	linked,
	openLinked,
}: {
	pi: WorkspaceId;
	view: Snapshot;
	leave: () => void;
	send: (d: Draft) => Promise<boolean>;
	install: (back: boolean) => void;
	error: string;
	linked?: LinkedSource;
	openLinked?: (row: LinkedRow) => void;
}) {
	const dialog = useRef<HTMLDialogElement>(null),
		input = useRef<HTMLTextAreaElement>(null),
		bottom = useRef<HTMLDivElement>(null);
	const storage = `roamblocks:${view.root}`;
	const [draft, set] = useState(() => draftAt(storage));
	const [drawer, toggle] = useState(false);
	useEffect(() => {
		const wide = window.matchMedia("(width >= 48rem)");
		const close = () => toggle(false);
		wide.addEventListener("change", close);
		return () => wide.removeEventListener("change", close);
	}, []);
	const railId = useId();
	const menu = useRef<HTMLButtonElement>(null);
	useLayoutEffect(() => {
		if (drawer && menu.current?.matches(":focus-visible")) {
			const rail = dialog.current?.querySelector("aside");
			(rail?.querySelector<HTMLInputElement>("input[type=search]") ?? rail?.querySelector("button"))?.focus();
		}
	}, [drawer]);
	const action = submitActions[draft.kind];
	const [saving, save] = useState(false);
	const [warning, warn] = useState(false);
	const [confirm, ask] = useState<boolean>();
	const host = useHost();
	const saved = draft.previous;
	const reviewing = draft.kind === "accept" || draft.kind === "revise";
	const latest = useRef(draft);
	const change = useCallback(
		(next: Draft) => {
			latest.current = next;
			set(next);
			try {
				sessionStorage.setItem(storage, JSON.stringify(next));
				warn(false);
			} catch {
				warn(true);
			}
		},
		[storage],
	);
	function beginAssignment(target?: Contact) {
		change({
			...blank(),
			kind: "assign",
			previous: latest.current,
			botId: target?.id,
			projectId: target?.folders[0].project,
		});
	}
	const filePicker = useRef<HTMLInputElement>(null);
	const [fileError, fileProblem] = useState("");
	async function attach(file: File) {
		const before = latest.current;
		const field = input.current;
		fileProblem("");
		try {
			if (file.size > 64000) throw Error();
			const body = await file.text();
			if (input.current !== field || latest.current !== before || field?.readOnly) return;
			const next = [before.text, `${file.name}\n${body}`].filter(Boolean).join("\n\n");
			if (!body.trim() || body.includes("\0") || body.includes("\uFFFD") || next.length > 16000) throw Error();
			change({ ...before, text: next, request: crypto.randomUUID() });
			field?.focus();
		} catch {
			fileProblem("请选择非空的 UTF-8 文本，连同草稿最多 16000 字。");
		}
	}
	const quote = useCallback(
		(text: string) => {
			const prev = latest.current;
			const next = [prev.text, `${text.replace(/^/gm, "> ")}\n\n`].filter(Boolean).join("\n\n");
			if (next.length > 16000) {
				input.current?.setCustomValidity("引用后超过 16000 字，请缩短草稿或复制选段");
				input.current?.reportValidity();
				input.current?.setCustomValidity("");
				return;
			}
			change({ ...prev, text: next, request: crypto.randomUUID() });
			input.current?.focus();
		},
		[change],
	);
	const chatKey = `${storage}:direct`;
	const [recent] = useState(() => recentChat(chatKey));
	const [person, pick] = useState<WorkspaceId | undefined>(recent?.person);
	// Pin both identities. A newly preferred alias must not retarget a conversation.
	const [direct, talk] = useState<WorkspaceId | undefined>(recent?.direct);
	const [child, setChild] = useState<ChildView | undefined>(recent?.child);
	const [isolated, showRun] = useState<Selection>();
	const [runDrafts] = useState(() => new Map<string, RunDraft>());
	const opening = useRef(0);
	function cancelRun() {
		opening.current++;
		showRun(undefined);
	}
	const listening = !!child && !child.task && !isolated;
	const [views, showViews] = useState(false);
	const chatting = !!direct;
	useLayoutEffect(() => {
		const d = dialog.current;
		if (!d) return;
		// Pi mounts the model menu, suggestions and file pickers beside the app root.
		// A modal dialog would put all of those portals behind its inert backdrop.
		const app = d.ownerDocument.getElementById("root");
		const isolate = chatting && app && !app.contains(d) && !app.inert ? app : undefined;
		if (chatting) d.show();
		else {
			d.showModal();
			input.current?.focus({ preventScroll: true });
		}
		if (isolate) isolate.inert = true;
		return () => {
			if (isolate) isolate.inert = false;
			d.close();
		};
	}, [chatting]);
	useEffect(() => {
		const activation = view.activation;
		if (!activation) return;
		const timer = window.setInterval(() => {
			const panel = dialog.current;
			if (!panel?.open || !panel.querySelector("aside nav")) return;
			if (
				!input.current?.isConnected &&
				!panel.querySelector("[data-rb-direct] [data-coding-session] [data-composer-field] [data-message]")
			)
				return;
			void host
				.root(
					async (ctx) =>
						(await ctx.get(Home, {})).ready({ root: view.root, version: release.version, activation }, ctx),
					BACKGROUND_CONTEXT,
				)
				.then(() => window.clearInterval(timer))
				.catch(() => {});
		}, 600);
		return () => window.clearInterval(timer);
	}, [host, view.activation, view.root]);
	const count = view.messages.length;
	const pinned = useRef(true);
	useLayoutEffect(() => {
		if (count && pinned.current) bottom.current?.scrollIntoView({ block: "end" });
	}, [count]);
	async function submit() {
		if (saving || view.installing || !draft.text.trim() || missing) return;
		save(true);
		try {
			const { previous: _, ...command } = draft;
			if (command.kind === "assign" && command.write) delete command.treeId;
			else if (command.kind === "assign") {
				delete command.issues;
				command.treeId = selected;
				// Keep the destination on uncertain delivery, including a retry after a switch.
				if (!draft.treeId) change({ ...draft, treeId: selected });
			}
			if (await send(command)) {
				if (command.kind === "chat" || command.kind === "assign") filterTasks("");
				change(saved ?? blank());
				pinned.current = true;
			}
		} finally {
			save(false);
			input.current?.focus();
		}
	}
	const marked = useSelection(Bots, { workspace: pi });
	const projects = useSelection(Projects, { workspace: pi });
	useEffect(() => {
		try {
			if (person && direct && !isolated) sessionStorage.setItem(chatKey, JSON.stringify({ person, direct, child }));
			else sessionStorage.removeItem(chatKey);
		} catch {}
	}, [chatKey, person, direct, child, isolated]);
	function chat(bot: Contact) {
		cancelRun();
		setChild(undefined);
		pick(bot.id);
		talk(bot.direct);
		showViews(false);
		toggle(false);
		ask(undefined);
	}
	useLayoutEffect(() => {
		if (!direct) {
			bottom.current?.scrollIntoView({ block: "end" });
			input.current?.focus({ preventScroll: true });
		}
	}, [direct]);
	const list = contacts(
		view.directory,
		marked.kind === "ready" ? marked.rows : [],
		projects.kind === "ready" ? projects.rows : [],
	);
	const targets = list.filter(
		(c) =>
			view.directory.bots.some((p) => p.id === c.id && p.engineering) && c.direct === c.id && c.folders.length === 1,
	);
	const recipient =
		draft.kind === "assign" && !direct
			? targets.find((c) => c.id === draft.botId && c.folders[0].project === draft.projectId)
			: undefined;
	const boundBot = targets.find((t) => t.id === person && (!child || t.folders[0].project === child.project));
	const projectBot = !isolated && !child && direct === boundBot?.direct ? boundBot : undefined;
	const liveMonitor = useMonitor(
		view.root,
		error || view.directory.invalid ? undefined : boundBot,
		true,
		listening ? DETAIL_INTERVAL : SIDEBAR_INTERVAL,
	);
	const monitor = boundBot && !error && !view.directory.invalid ? liveMonitor : { status: "不可用" };
	const [records, showRecords] = useState<string>();
	const channelKey = projectBot && JSON.stringify([view.root, projectBot.id, projectBot.folders[0].project]);
	useEffect(() => {
		if (records && records !== channelKey) showRecords(undefined);
	}, [channelKey, records]);
	const owner = projectBot ?? recipient;
	const trees = useTrees(view.root, owner?.id, owner?.folders[0].project, !!projectBot);
	const selected = draft.treeId ?? trees.view?.active ?? "default";
	const missing =
		draft.kind === "assign" &&
		(!recipient ||
			(draft.write
				? !/^#?[1-9]\d{0,8}(?:[ ,，]+#?[1-9]\d{0,8}){0,19}$/.test(draft.issues?.trim() ?? "")
				: !trees.view ||
					trees.pending ||
					!!trees.error ||
					(selected !== "default" && !trees.view.rows.some((r) => r.id === selected))));
	const [scope, filterTasks] = useState("");
	const filters = new Map<string, string>();
	for (const t of view.tasks) {
		if (t.projectId) filters.set(`p${t.projectId}`, t.projectName ?? "RoamBlocks");
		if (t.botId) filters.set(`b${t.botId}`, t.botName ?? "工程 Bot");
	}
	const active = list.find((c) => c.id === person);
	function select(id?: WorkspaceId) {
		cancelRun();
		setChild(undefined);
		pick(id);
		talk(undefined);
		if (id) return;
		filterTasks("");
		toggle(false);
		bottom.current?.scrollIntoView();
		input.current?.focus();
	}
	const [expanded, expand] = useState<Record<string, boolean>>({});
	const focused = scope.startsWith("t") ? view.tasks.find((t) => scope === `t${t.id}`) : undefined;
	const rows = active && active.id === person ? taskRows(view.tasks, active) : [];
	const openedTask =
		direct && !listening && !error && !view.directory.invalid && boundBot
			? rows.find((t) => roomOf(t) === direct && t.id === child?.task && t.projectId === child?.project)
			: undefined;
	function focusTask(task: Task) {
		cancelRun();
		const session = roomOf(task);
		pick(task.botId as WorkspaceId);
		setChild(session ? { project: task.projectId!, task: task.id } : undefined);
		talk(session as WorkspaceId | undefined);
		showViews(false);
		toggle(false);
		ask(undefined);
		filterTasks(`t${task.id}`);
		expand((prev) => ({ ...prev, [task.id]: true }));
	}
	const feed = useMemo(() => {
		if (direct) return null;
		const rows = taskFeed(view, scope);
		// Suspension only matches the same Bot, project and Issue; otherwise an automatic task is unknown.
		const scheduleScope = boundBot ? { botId: boundBot.id, projectId: boundBot.folders[0].project } : undefined;
		function progress(card: TaskCard) {
			const { task } = card;
			const schedule = taskSchedule(task, scheduleScope, monitor);
			return (
				<TaskProgress
					key={task.id}
					card={card}
					quote={quote}
					saving={saving}
					suspended={schedule === "suspended"}
					scheduleUnknown={schedule === "unknown"}
					open={!!expanded[task.id]}
					setOpen={(value) => expand((prev) => ({ ...prev, [task.id]: value }))}
					disabled={reviewing || saving}
					review={(kind) => {
						if (reviewing || saving) return;
						pick(undefined);
						change({
							previous: latest.current,
							...blank(),
							kind,
							task: task.id,
							round: task.round,
						});
						input.current?.focus();
					}}
				/>
			);
		}
		return (
			<div
				className={s.feed}
				onScroll={(e) => {
					const el = e.currentTarget;
					pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 100;
				}}
			>
				<div className={s.column}>
					{!scope && !rows.length && (
						<ToneEmptyState
							className={s.welcome}
							icon={<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />}
							title="你好，站长"
							headingAs="h2"
							description="想聊些什么，或是有事交给我跟进？"
						/>
					)}
					{rows.map(({ key, message: m, task, card }) => (
						<div key={key} className={s.message} data-author={m?.author}>
							{m && (
								<ToneChatMessage
									role={m.author === "owner" ? "user" : "assistant"}
									timestamp={m.author === "owner" ? time(m.at) : undefined}
									author={
										m.author === "worker" && (
											<span className={s.byline}>
												{task?.botName ?? `执行者 ${task?.worker.slice(0, 6) ?? ""}`} · 第 {m.round} 轮
											</span>
										)
									}
									content={
										m.author === "owner" ? (
											<span className={s.text}>{m.text}</span>
										) : (
											<Answer text={m.text} at={m.at} quote={quote} disabled={saving} />
										)
									}
								/>
							)}
							{card && progress(card)}
						</div>
					))}
					<div ref={bottom} />
				</div>
			</div>
		);
	}, [view, direct, scope, expanded, reviewing, saving, change, quote, monitor, boundBot]);
	return (
		<dialog
			className={`${tone.scope} ${s.home}`}
			data-tone-font="system"
			ref={dialog}
			onCancel={(e) => {
				e.preventDefault();
				toggle(false);
				if (confirm !== undefined) ask(undefined);
				else if (!drawer && !direct) pick(undefined);
				if (drawer) menu.current?.focus();
			}}
			data-placement="inline"
			onKeyDown={(e) => {
				if (chatting && drawer && e.key === "Escape") {
					e.preventDefault();
					toggle(false);
					menu.current?.focus();
				}
			}}
			data-rb-home={view.version}
			data-page-errors={view.errors}
			data-drawer={drawer}
			aria-label="Bunny 总管"
		>
			<Rail
				projects={projects.kind === "ready" ? projects.rows.map((p) => p.row) : undefined}
				view={view}
				leave={() => {
					try {
						sessionStorage.removeItem(chatKey);
					} catch {}
					leave();
				}}
				install={(back) => {
					toggle(false);
					select();
					ask(back);
				}}
				id={railId}
				list={list}
				active={active}
				direct={direct}
				chat={chat}
				listen={(bot) => {
					chat(bot);
					setChild({ project: bot.folders[0].project });
				}}
				listening={listening}
				pickRun={(bot, run) => {
					const ticket = ++opening.current;
					return (binding) => {
						if (ticket !== opening.current) return;
						chat(bot);
						showRun({
							root: view.root,
							botId: bot.id,
							projectId: bot.folders[0].project,
							id: run.id,
							binding,
							label: run.label,
						});
					};
				}}
				selectedRun={isolated?.binding}
				monitor={boundBot ? monitor : undefined}
				linked={linked}
				openLinked={openLinked}
				focusTask={focusTask}
				select={select}
				loading={marked.kind !== "ready"}
			/>
			<main className={s.main}>
				<header>
					<ToneButton
						variant="ghost"
						size="icon"
						className={s.menu}
						aria-label="切换侧栏"
						ref={menu}
						aria-controls={railId}
						aria-expanded={drawer}
						onClick={() => toggle(!drawer)}
					>
						{drawer ? <X /> : <Menu />}
					</ToneButton>
					{direct && (
						<ToneButton
							size="icon"
							variant="ghost"
							aria-label="返回 Bunny"
							title="返回 Bunny"
							onClick={() => select()}
						>
							<ArrowLeft />
						</ToneButton>
					)}
					<div className={s.identity}>
						{direct ? (
							isolated ? (
								<h2>{isolated.label} · 隔离 Pi</h2>
							) : listening ? (
								<h2>项目监听</h2>
							) : openedTask ? (
								<h2>
									{treeName(openedTask)} · {treeStatus(openedTask, monitor)}
								</h2>
							) : (
								active?.direct === direct && (
									<>
										<Portrait id={active.face ?? active.id} src={active.avatar} />
										<h2 title={active.name}>{active.name}</h2>
									</>
								)
							)
						) : (
							<>
								<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />
								<h2>Bunny</h2>
							</>
						)}
					</div>
					{listening || isolated ? (
						<ToneButton variant="ghost" size="sm" disabled={!active} onClick={() => active && chat(active)}>
							返回主聊
						</ToneButton>
					) : direct ? (
						<>
							{child?.task && active && (
								<ToneButton variant="ghost" size="sm" onClick={() => chat(active)}>
									返回主聊
								</ToneButton>
							)}
							{active?.direct === direct &&
								(active.note ||
									active.folders.length > 0 ||
									view.tasks.some((t) => t.usesContact && t.botId === active.id)) && (
									<details
										key={`actions-${direct}`}
										className={s.options}
										onKeyDown={(e) => {
											if (e.key === "Escape") {
												e.currentTarget.open = false;
												e.currentTarget.querySelector("summary")?.focus();
											}
										}}
										onBlur={(e) => {
											if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.open = false;
										}}
									>
										<summary aria-label="会话操作" title="会话操作">
											<ClipboardList />
											<span className={s.viewLabel}>任务</span>
										</summary>
										<div className={s.treePanel}>
											{active.note && <span>{active.note}</span>}
											{projectBot && (
												<ToneButton
													variant="ghost"
													size="sm"
													disabled={saving || draft.kind !== "chat"}
													onClick={() => {
														select();
														beginAssignment(projectBot);
													}}
												>
													交办给此 Bot
												</ToneButton>
											)}
											{view.tasks.some((t) => t.usesContact && t.botId === active.id) && (
												<ToneButton
													variant="ghost"
													size="sm"
													onClick={() => {
														select();
														filterTasks(`b${active.id}`);
													}}
												>
													查看此 Bot 的任务
												</ToneButton>
											)}
											{projectBot && (
												<ToneButton
													variant="ghost"
													size="sm"
													aria-haspopup="dialog"
													onClick={(e) => {
														const menu = e.currentTarget.closest("details");
														if (menu) {
															menu.open = false;
															menu.querySelector("summary")?.focus();
														}
														showRecords(channelKey);
													}}
												>
													运行记录
												</ToneButton>
											)}
											<ProjectLinks
												bot={active}
												leave={() => {
													sessionStorage.removeItem(chatKey);
													leave();
												}}
											/>
										</div>
									</details>
								)}
							<ToneButton
								className={s.views}
								size="sm"
								variant="ghost"
								aria-label="会话视图"
								title="会话视图"
								aria-expanded={views}
								onClick={() => showViews(!views)}
							>
								<FileText />
								<span className={s.viewLabel}>视图</span>
							</ToneButton>
							{projectBot && <TreeMenu key={direct} trees={trees} />}
						</>
					) : (
						<>
							{view.tasks.length > 0 && (
								<select
									className={s.scope}
									aria-label="筛选任务"
									value={scope}
									onChange={(e) => filterTasks(e.target.value)}
								>
									<option value="">全部对话</option>
									{focused && (
										<option value={scope}>
											当前任务 · {focused.delivery?.issues.map((i) => `#${i}`).join(" ") || focused.brief}
										</option>
									)}
									<option value="all">全部任务 · {view.tasks.length}</option>
									{[...filters].map(([key, label]) => (
										<option key={key} value={key}>
											{key.startsWith("p") ? "项目" : "Bot"} · {label}
										</option>
									))}
								</select>
							)}
							{(view.busy || view.installing) && (
								<output>
									<ToneSpinner size="sm" label={view.installing ? "正在核对更新…" : "正在回复…"} />
								</output>
							)}
						</>
					)}
				</header>
				{isolated ? (
					<Guard
						key={JSON.stringify(isolated)}
						fallback={<ToneAlert tone="destructive">隔离会话加载失败，请返回主聊后重试。</ToneAlert>}
					>
						{!error &&
						!view.directory.invalid &&
						view.root === isolated.root &&
						boundBot?.id === isolated.botId &&
						boundBot.folders[0]?.project === isolated.projectId ? (
							<IsolatedConversation selected={isolated} drafts={runDrafts} />
						) : (
							<ToneAlert tone="warning">无法核对隔离会话的项目授权。</ToneAlert>
						)}
					</Guard>
				) : listening ? (
					<Guard
						key={JSON.stringify([person, child?.project])}
						fallback={<ToneAlert tone="warning">监听记录加载失败，请返回主聊后重试。</ToneAlert>}
					>
						<ListenerPage monitor={monitor} rows={rows} focusTask={focusTask} />
					</Guard>
				) : direct ? (
					<section
						key={direct}
						inert={!!projectBot && !!trees.pending}
						className={s.direct}
						aria-label="Bot 直聊"
						data-rb-direct={direct}
						data-views={views}
					>
						{openedTask || (!child && active?.direct === direct) ? (
							<Guard fallback={<ToneAlert tone="destructive">直聊加载失败，请返回 Bunny 后重试。</ToneAlert>}>
								{openedTask ? (
									<TaskAccess root={view.root} task={openedTask}>
										<DirectChat id={direct} />
									</TaskAccess>
								) : (
									<DirectChat id={direct} />
								)}
							</Guard>
						) : marked.kind === "loading" ? (
							<ToneSpinner label="正在打开会话…" />
						) : (
							<ToneAlert tone="destructive">这个会话已不可用，请重新选择联系人。</ToneAlert>
						)}
					</section>
				) : (
					<>
						{feed}
						<footer className={s.column}>
							{(error || view.problem || warning) && (
								<ToneAlert tone="destructive">
									{error ||
										(warning ? "浏览器未能保存草稿，请先保留内容。" : "上次更新未完成，请核对发布记录。")}
								</ToneAlert>
							)}
							{confirm !== undefined && (
								<div className={s.decide}>
									确认{confirm ? `回退到 ${view.previous}` : `升级到 ${view.next}`}？
									<ToneButton variant="ghost" size="sm" onClick={() => ask(undefined)}>
										取消
									</ToneButton>
									<ToneButton
										size="sm"
										disabled={warning || saving}
										onClick={() => {
											install(confirm);
											ask(undefined);
										}}
									>
										确认切换
									</ToneButton>
								</div>
							)}
							<ToneCard className={s.composer} density="compact" radius="lg">
								<form
									data-mode={draft.kind}
									onSubmit={(e) => {
										e.preventDefault();
										void submit();
									}}
								>
									{draft.kind === "assign" && (
										<div className={s.decide}>
											{targets.length ? (
												<select
													className={s.scope}
													aria-label="交办给"
													disabled={saving}
													value={draft.botId ?? ""}
													onChange={(e) => {
														const target = targets.find((t) => t.id === e.target.value);
														change({
															...draft,
															request: crypto.randomUUID(),
															write: false,
															botId: target?.id,
															treeId: undefined,
															projectId: target?.folders[0].project,
														});
													}}
												>
													<option value="">选择 Bot 与项目</option>
													{targets.map((t) => (
														<option key={t.id} value={t.id}>
															{t.name} · {t.folders[0].label}
														</option>
													))}
												</select>
											) : (
												<span>请先在联系人旁新建项目 Bot</span>
											)}
											{recipient && draft.write && (
												<label>
													Issue{" "}
													<input
														className={s.scope}
														aria-label="关联 Issue"
														required
														maxLength={240}
														placeholder="#12, #15"
														value={draft.issues ?? ""}
														disabled={saving}
														onChange={(e) =>
															change({ ...draft, issues: e.target.value, request: crypto.randomUUID() })
														}
													/>
												</label>
											)}
											{recipient && !draft.write && (
												<TreePicker
													trees={trees}
													selected={selected}
													disabled={saving}
													onPick={(treeId) =>
														change({ ...draft, treeId, request: crypto.randomUUID(), write: false })
													}
												/>
											)}
										</div>
									)}
									{reviewing && (
										<div className={s.decide}>
											{draft.kind === "accept" ? "填写验收依据" : "补充要求"} · 第 {draft.round} 轮
											<ToneButton
												variant="ghost"
												size="sm"
												disabled={saving}
												onClick={() => change(saved ?? blank())}
											>
												<X />
												取消
											</ToneButton>
										</div>
									)}
									<ToneTextarea
										surface="ghost"
										className={s.draft}
										data-rb-draft=""
										rows={1}
										maxLength={16000}
										aria-label="给 Bunny 写消息"
										ref={input}
										readOnly={saving}
										placeholder={
											reviewing
												? "写下具体依据或缺少的证据…"
												: draft.kind === "assign"
													? "描述 RoamBlocks 的需求和验收标准…"
													: "给 Bunny 写消息…"
										}
										value={draft.text}
										onChange={(e) =>
											change({
												...draft,
												text: e.target.value,
												request: crypto.randomUUID(),
											})
										}
										onKeyDown={(e) => {
											if (
												e.key === "Enter" &&
												!e.shiftKey &&
												!e.nativeEvent.isComposing &&
												e.keyCode !== 229
											) {
												e.preventDefault();
												void submit();
											}
										}}
									/>
									{fileError && <ToneAlert tone="destructive">{fileError}</ToneAlert>}
									<div className={s.actions}>
										<input
											ref={filePicker}
											type="file"
											hidden
											accept="text/*,.md,.json,.csv"
											onChange={(e) => {
												const file = e.currentTarget.files?.[0];
												e.currentTarget.value = "";
												if (file) void attach(file);
											}}
										/>
										<ToneButton
											size="icon-sm"
											variant="ghost"
											disabled={saving}
											aria-label="插入文本文件"
											title="将文本文件内容插入草稿"
											onClick={() => filePicker.current?.click()}
										>
											<FileText />
										</ToneButton>
										{!reviewing && (
											<ToneButton
												size={draft.kind === "assign" ? "sm" : "icon-sm"}
												title="交办"
												variant={draft.kind === "assign" ? "secondary" : "ghost"}
												disabled={saving}
												aria-pressed={draft.kind === "assign"}
												onClick={() => {
													if (draft.kind === "assign") {
														// Older saved assignments had no separate chat draft.
														change(saved ?? { ...blank(), text: draft.text });
														return;
													}
													beginAssignment(
														targets.find((t) => t.id === active?.id) ??
															(targets.length === 1 ? targets[0] : undefined),
													);
												}}
											>
												<ClipboardList />
												{draft.kind === "assign" ? "交办 · RoamBlocks" : <span className={s.sr}>交办</span>}
											</ToneButton>
										)}
										{draft.kind === "assign" && (
											<ToneCheckbox
												label="允许改源码"
												checked={!!draft.write}
												disabled={saving}
												haptic={false}
												sound={false}
												onCheckedChange={(write) =>
													change({ ...draft, treeId: selected, request: crypto.randomUUID(), write })
												}
											/>
										)}
										<ToneButton
											className={s.submit}
											title={action.text}
											size={draft.kind === "chat" ? "icon-sm" : "sm"}
											type="submit"
											disabled={saving || view.installing || !draft.text.trim() || missing}
										>
											{action.icon}
											<span className={draft.kind === "chat" ? s.sr : undefined}>{action.text}</span>
										</ToneButton>
									</div>
								</form>
							</ToneCard>
						</footer>
					</>
				)}
			</main>
			{records && projectBot && records === channelKey && (
				<Guard
					key={records}
					fallback={
						<div className={s.treePanel}>
							运行记录加载失败
							<ToneButton onClick={() => showRecords(undefined)}>关闭运行记录</ToneButton>
						</div>
					}
				>
					<ChannelPanel
						root={view.root}
						botId={projectBot.id}
						projectId={projectBot.folders[0].project}
						close={() => showRecords(undefined)}
					/>
				</Guard>
			)}
		</dialog>
	);
}
function Desk({ pi, open, show }: { pi: WorkspaceId; open: boolean; show: (value: boolean) => void }) {
	useLayoutEffect(bindWriting, []);
	const host = useHost();
	const [view, set] = useState<Snapshot>();
	const [error, report] = useState("");
	const sequence = useRef(0);
	const sync = useCallback(
		async (root?: string, command?: Change) => {
			const stamp = ++sequence.current;
			try {
				const data = await host.root(async (ctx) => {
					const remote = await ctx.get(Home, {});
					return root && command ? remote.send({ root, command }, ctx) : remote.read({}, ctx);
				}, BACKGROUND_CONTEXT);
				if (data.version !== release.version) throw Error("版本切换中");
				if (stamp === sequence.current) {
					set(data);
					report("");
				}
				return true;
			} catch {
				if (stamp === sequence.current)
					report(command ? "未确认送达，草稿已保留。核对任务后可原样重试。" : "Bunny 暂未连接，正在重试。");
				return false;
			}
		},
		[host],
	);
	const active =
		!!view &&
		(view.busy || view.installing || view.tasks.some((t) => ["queued", "running", "pending"].includes(t.state)));
	useEffect(() => {
		let stopped = false;
		let timer: number;
		async function poll() {
			await sync();
			if (!stopped) timer = window.setTimeout(poll, active ? 900 : 4000);
		}
		void poll();
		return () => {
			stopped = true;
			window.clearTimeout(timer);
		};
	}, [sync, active]);
	if (open && !view && !error) return <Opening leave={() => show(false)} />;
	if (!open || !view)
		return view || error ? (
			<div className={`${tone.scope} ${s.back}`} data-tone-font="system">
				<ToneButton
					onClick={() => {
						show(true);
						void sync();
					}}
				>
					{view ? <ArrowLeft /> : <RotateCcw />}
					{view ? "返回 Bunny" : "重连 Bunny"}
				</ToneButton>
			</div>
		) : null;
	function install(rollback: boolean) {
		if (!view) return;
		const version = rollback ? view.previous : view.next;
		if (version)
			void host
				.root(
					async (ctx) => (await ctx.get(Home, {})).install({ version, rollback, root: view.root }, ctx),
					BACKGROUND_CONTEXT,
				)
				.catch(() => report("未能切换版本，请核对任务状态。"));
	}
	return (
		<Conversation
			key={view.root}
			pi={pi}
			view={view}
			leave={() => show(false)}
			send={(draft) => sync(view.root, draft)}
			install={install}
			error={error}
		/>
	);
}

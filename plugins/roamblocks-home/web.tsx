import { BACKGROUND_CONTEXT, defineFacet, PI_WORKSPACE, sessionOf, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { createPortal, pageHold, useHost, useMe, useSelection, useWorkspace } from "@earendil-works/pi-roam/v1/web";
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
import { type Contact, contacts } from "./contacts.ts";
import { Bots, type Change, Home, Projects, type Snapshot, type Task } from "./contract.ts";
import {
	ArrowLeft,
	ClipboardCheck,
	ClipboardList,
	FileText,
	LucideProvider,
	Menu,
	RotateCcw,
	Send,
	TONE_ICON_SIZES,
	TONE_ICON_STROKE,
	ToneAlert,
	ToneBadge,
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
import { Rail } from "./people.tsx";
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
	const me = useMe();
	const pi = useWorkspace(PI_WORKSPACE, ["info"]);
	const root = pi.kind === "ready" ? pi.held.data.info : undefined;
	return me?.kind === "person" && root?.present
		? createPortal(<Desk key={root.workspace} pi={root.workspace} />, document.body)
		: null;
}
const submitActions = {
	chat: { text: "发送", icon: <Send /> },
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
function recentChat(key: string) {
	try {
		const ids = JSON.parse(sessionStorage.getItem(key) ?? "null");
		if (typeof ids?.person === "string" && typeof ids.direct === "string")
			return ids as { person: WorkspaceId; direct: WorkspaceId };
	} catch {}
}
function Conversation({
	pi,
	view,
	leave,
	send,
	install,
	error,
}: {
	pi: WorkspaceId;
	view: Snapshot;
	leave: () => void;
	send: (d: Draft) => Promise<boolean>;
	install: (back: boolean) => void;
	error: string;
}) {
	const dialog = useRef<HTMLDialogElement>(null),
		input = useRef<HTMLTextAreaElement>(null),
		bottom = useRef<HTMLDivElement>(null);
	const storage = "roamblocks:" + view.root;
	const [draft, set] = useState(() => draftAt(storage));
	const [drawer, toggle] = useState(false);
	const railId = useId();
	const menu = useRef<HTMLButtonElement>(null);
	useLayoutEffect(() => {
		if (drawer && menu.current?.matches(":focus-visible")) {
			dialog.current?.querySelector<HTMLInputElement>("aside input[type=search]")?.focus();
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
	const chatKey = storage + ":direct";
	const [recent] = useState(() => recentChat(chatKey));
	const [person, pick] = useState<WorkspaceId | undefined>(recent?.person);
	// Pin both identities. A newly preferred alias must not retarget a conversation.
	const [direct, talk] = useState<WorkspaceId | undefined>(recent?.direct);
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
		const unbind = bindWriting(d);
		if (isolate) isolate.inert = true;
		return () => {
			unbind();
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
			if (person && direct) sessionStorage.setItem(chatKey, JSON.stringify({ person, direct }));
			else sessionStorage.removeItem(chatKey);
		} catch {}
	}, [chatKey, person, direct]);
	function chat(bot: Contact) {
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
	const projectBot = direct ? targets.find((t) => t.id === person && t.direct === direct) : undefined;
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
		if (t.projectId) filters.set("p" + t.projectId, t.projectName ?? "RoamBlocks");
		if (t.botId) filters.set("b" + t.botId, t.botName ?? "工程 Bot");
	}
	const active = list.find((c) => c.id === person);
	function select(id?: WorkspaceId) {
		pick(id);
		talk(undefined);
		if (id) return;
		filterTasks("");
		toggle(false);
		bottom.current?.scrollIntoView();
		input.current?.focus();
	}
	const [expanded, expand] = useState<Record<string, boolean>>({});
	const feed = useMemo(() => {
		if (direct) return null;
		const taskMap = new Map(view.tasks.map((t) => [t.id, t]));
		const anchor = new Map<string, number>();
		view.messages.forEach((m, i) => {
			if (m.task && m.author !== "bunny") anchor.set(m.task, i);
		});
		function progress(task: Task) {
			return (
				<Progress
					key={task.id}
					task={task}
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
					{!count && (
						<ToneEmptyState
							className={s.welcome}
							icon={<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />}
							title="你好，站长"
							headingAs="h2"
							description="想聊些什么，或是有事交给我跟进？"
						/>
					)}
					{view.messages.map((m, i) => {
						const task = m.task ? taskMap.get(m.task) : undefined;
						if (
							scope &&
							(!task || (scope !== "all" && scope !== "b" + task.botId && scope !== "p" + task.projectId))
						)
							return null;
						const owner = m.author === "owner";
						const bunny = m.author === "bunny";
						const show = task && anchor.get(task.id) === i;
						return (
							<div key={String(m.at) + "-" + String(i)} className={s.message} data-author={m.author}>
								<ToneChatMessage
									role={owner ? "user" : "assistant"}
									locale="zh"
									author={
										!owner && (
											<span className={s.byline}>
												{bunny ? "Bunny" : "执行者 " + (task?.worker.slice(0, 6) ?? "")}
												{m.round ? " · 第 " + m.round + " 轮" : ""}
												<time>{time(m.at)}</time>
											</span>
										)
									}
									avatar={bunny && <Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />}
									content={<span className={s.text}>{m.text}</span>}
								/>
								{show && progress(task)}
							</div>
						);
					})}
					<div ref={bottom} />
				</div>
			</div>
		);
	}, [view, count, direct, scope, expanded, reviewing, saving, change]);
	return (
		<dialog
			className={tone.scope + " " + s.home}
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
					{direct ? (
						<>
							<ToneButton
								size="icon"
								variant="ghost"
								aria-label="返回 Bunny"
								title="返回 Bunny"
								onClick={() => select()}
							>
								<ArrowLeft />
							</ToneButton>
							{active?.direct === direct && (
								<div className={s.identity}>
									<Portrait id={active.face ?? active.id} src={active.avatar} />
									<h2 title={active.name}>{active.name}</h2>
								</div>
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
							<ToneButton variant="ghost" className={s.here} onClick={() => select()} aria-label="返回总管">
								<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />
								<b>Bunny</b>
							</ToneButton>
							<ToneBadge className={s.role}>总管</ToneBadge>
							{view.tasks.length > 0 && (
								<select
									className={s.scope}
									aria-label="筛选任务"
									value={scope}
									onChange={(e) => filterTasks(e.target.value)}
								>
									<option value="">全部对话</option>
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
				{direct ? (
					<section
						key={direct}
						inert={!!projectBot && !!trees.pending}
						className={s.direct}
						aria-label="Bot 直聊"
						data-rb-direct={direct}
						data-views={views}
					>
						{active?.direct === direct ? (
							<Guard fallback={<ToneAlert tone="destructive">直聊加载失败，请返回 Bunny 后重试。</ToneAlert>}>
								<DirectChat id={direct} />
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
									确认{confirm ? "回退到 " + view.previous : "升级到 " + view.next}？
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
							<ToneCard className={s.composer}>
								<form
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
										rows={2}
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
									<div className={s.actions}>
										{!reviewing && (
											<ToneButton
												variant={draft.kind === "assign" ? "secondary" : "ghost"}
												disabled={saving}
												aria-pressed={draft.kind === "assign"}
												onClick={() =>
													change({
														...blank(),
														text: draft.text,
														kind: draft.kind === "chat" ? "assign" : "chat",
														...(draft.kind === "chat"
															? {
																	botId:
																		targets.find((t) => t.id === active?.id)?.id ??
																		(targets.length === 1 ? targets[0].id : undefined),
																	projectId:
																		targets.find((t) => t.id === active?.id)?.folders[0].project ??
																		(targets.length === 1
																			? targets[0].folders[0].project
																			: undefined),
																}
															: {}),
													})
												}
											>
												<ClipboardList />
												{draft.kind === "assign" ? "交办 · RoamBlocks" : "交办"}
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
											type="submit"
											disabled={saving || view.installing || !draft.text.trim() || missing}
										>
											{action.icon}
											{action.text}
										</ToneButton>
									</div>
								</form>
							</ToneCard>
						</footer>
					</>
				)}
			</main>
		</dialog>
	);
}
function Desk({ pi }: { pi: WorkspaceId }) {
	const host = useHost();
	const [view, set] = useState<Snapshot>();
	const [open, show] = useState(true);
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
	if (!open || !view)
		return view || error ? (
			<div className={tone.scope + " " + s.back}>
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
			pi={pi}
			view={view}
			leave={() => show(false)}
			send={(draft) => sync(view.root, draft)}
			install={install}
			error={error}
		/>
	);
}

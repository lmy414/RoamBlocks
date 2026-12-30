import type { WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp } from "@earendil-works/pi-roam/v1/coding";
import { useLinks } from "@earendil-works/pi-roam/v1/web";
import { useId, useRef, useState } from "react";
import type { Contact } from "./contacts.ts";
import { type ListenerView, type Snapshot, type Task, unsafeRollback } from "./contract.ts";
import { CreateBot } from "./create-bot.tsx";
import {
	Download,
	Folder,
	GitBranch,
	History,
	Inbox,
	Layers,
	MessageCircle,
	Plus,
	RotateCcw,
	Search,
	ToneAlert,
	ToneBadge,
	ToneButton,
	ToneCollapsible,
	ToneEmptyState,
	ToneInput,
	ToneListCell,
	X,
} from "./dist/tone.js";
import s from "./home.module.css";
import { MemoryPanel } from "./memory-panel.tsx";
import {
	type LinkedRow,
	type LinkedSource,
	lastActivity,
	linkedFor,
	type PickRun,
	RUN_STATES,
	roomOf,
	runReason,
	SIDEBAR_INTERVAL,
	scheduleNote,
	taskRows,
	treeName,
	treeStatus,
	useIsolatedOpen,
	useIsolatedRuns,
	useMonitor,
} from "./navigation.tsx";
import { Portrait } from "./portrait.tsx";
import { time } from "./progress.tsx";

export function ProjectLinks({ bot, leave }: { bot: Contact; leave: () => void }) {
	const links = useLinks();
	return (
		<>
			{bot.folders.map((f) => (
				<ToneButton
					key={f.project}
					variant="ghost"
					size="sm"
					aria-label={`打开项目 ${f.label}`}
					title={`打开项目 ${f.label}`}
					onClick={() => {
						links.open({ kind: "workspace", workspace: f.project }, { kind: "app", app: CodingApp });
						leave();
					}}
				>
					<Folder /> 打开项目 {f.label}
				</ToneButton>
			))}
		</>
	);
}

function Details({
	bot,
	id,
	rows,
	focusTask,
	current,
	listen,
	selected,
	monitor,
	root,
	linked,
	openLinked,
	pickRun,
	selectedRun,
	runs,
}: {
	bot: Contact;
	id: string;
	rows: Task[];
	focusTask: (task: Task) => void;
	current?: string;
	listen?: (bot: Contact) => void;
	selected: boolean;
	monitor?: ListenerView;
	root: string;
	linked?: LinkedRow[];
	openLinked?: (row: LinkedRow) => void;
	pickRun?: PickRun;
	selectedRun?: string;
	runs?: boolean;
}) {
	const summary = useMonitor(root, listen && !monitor ? bot : undefined, true, SIDEBAR_INTERVAL);
	const state = monitor ?? summary;
	const at = lastActivity(state.log);
	const opener = useIsolatedOpen(root, runs ? bot : undefined, pickRun);
	const isolated = useIsolatedRuns(root, runs ? bot : undefined, SIDEBAR_INTERVAL, opener.tick);
	return (
		<ul id={id} className={s.details} aria-label={`${bot.name} 的会话`}>
			{listen && (
				<li>
					<ToneButton
						variant="ghost"
						size="sm"
						aria-current={selected ? "page" : undefined}
						data-live={state.status === "监听中"}
						title={`项目监听 · ${state.status}${at > 0 ? ` · 最近活动 ${time(at)}` : " · 暂无活动记录"}`}
						aria-label={`项目监听 · ${state.status}${at > 0 ? ` · 最近活动 ${time(at)}` : " · 暂无活动记录"}`}
						onClick={() => listen(bot)}
					>
						<span className={s.navRow}>
							<Inbox />
							<span className={s.navBody}>
								<span className={s.navTop}>
									<span className={s.navName}>项目监听</span>
									<small className={s.navStatus} data-quiet={state.status !== "监听中" ? "true" : undefined}>
										{state.status}
									</small>
								</span>
								<span className={s.navMeta}>
									<span>GitHub</span>
									{at > 0 ? (
										<time dateTime={new Date(at).toISOString()}>{time(at)}</time>
									) : (
										<span>暂无活动记录</span>
									)}
								</span>
								{state.status === "不可用" && <span className={s.navReason}>无法核对监听会话</span>}
								{state.status === "状态未知" && <span className={s.navReason}>状态已过期，正在重新核对</span>}
							</span>
						</span>
					</ToneButton>
				</li>
			)}
			{rows.map((t) => {
				const session = roomOf(t);
				const name = treeName(t);
				const status = treeStatus(t, state);
				const note = scheduleNote(t, state);
				const shown = note === "调度未知" ? `${status} · 调度未知` : status;
				const branch = t.delivery?.branch ?? t.branch;
				const label = `${(session ? "进入任务会话 " : "工作树 ") + name} · ${shown}`;
				const lastStep = t.steps.reduce((max, step) => Math.max(max, step.at || 0), 0);
				const issue = t.delivery?.issues?.[0];
				// The linked issue comes from the task record, never from brief text. Show the brief alone
				// so the repeated "工作树" prefix does not eat the readable title width.
				const brief = (t.brief ?? "").replace(/\s+/gu, " ").trim() || name;
				const source = issue !== undefined ? `本机工作树 #${issue}` : "本机工作树";
				const fullTitle = `${label}${branch ? ` · ${branch}` : ""}`;
				const body = (
					<span className={s.navRow}>
						<GitBranch />
						<span className={s.navBody}>
							<span className={s.navTop}>
								<span className={s.navName}>{brief}</span>
								<small className={s.navStatus} data-quiet={note ? "true" : undefined}>
									{status}
								</small>
							</span>
							<span className={s.navMeta}>
								<span>{source}</span>
								{lastStep > 0 ? (
									<time dateTime={new Date(lastStep).toISOString()}>{time(lastStep)}</time>
								) : (
									<span>暂无活动记录</span>
								)}
							</span>
							{note && <span className={s.navReason}>{note}</span>}
						</span>
					</span>
				);
				return (
					<li key={t.id}>
						{session ? (
							<ToneButton
								size="sm"
								variant="ghost"
								title={fullTitle}
								aria-current={current && current === session ? "page" : undefined}
								aria-label={label}
								onClick={() => focusTask(t)}
							>
								{body}
							</ToneButton>
						) : (
							<p className={s.treeRow} title={fullTitle}>
								{body}
							</p>
						)}
					</li>
				);
			})}
			{runs && isolated.status === "unavailable" && (
				<li>
					<p className={s.runNote}>隔离执行 · {isolated.reason}</p>
				</li>
			)}
			{runs &&
				isolated.rows.map((run) => {
					const status = RUN_STATES[run.state] ?? "状态未知";
					// A failed click is reported once; the next fresh read decides whether the row is clickable again.
					const blocked = runReason(run);
					const activeAt = run.lastActivity;
					const label =
						`隔离会话 ${run.label} · Issue #${run.issue} · ${status} · 来源 隔离 Pi` +
						(activeAt ? ` · 最近活动 ${time(activeAt)}` : " · 暂无活动记录") +
						(blocked ? ` · ${blocked}` : "");
					const fullTitle =
						`隔离会话 · ${run.label} · Issue #${run.issue} · ${status} · 来源 隔离 Pi` +
						(activeAt ? ` · 最近活动 ${time(activeAt)}` : " · 暂无活动记录") +
						(blocked ? ` · ${blocked}` : "");
					const body = (
						<span className={s.navRow}>
							<MessageCircle />
							<span className={s.navBody}>
								<span className={s.navTop}>
									<span className={s.navName}>{run.label}</span>
									<small className={s.navStatus} data-quiet={blocked ? "true" : undefined}>
										{status}
									</small>
								</span>
								<span className={s.navMeta}>
									<span>{`隔离 Pi #${run.issue}`}</span>
									{activeAt ? (
										<time dateTime={new Date(activeAt).toISOString()}>{time(activeAt)}</time>
									) : (
										<span>暂无活动记录</span>
									)}
								</span>
								{blocked && <span className={s.navReason}>{blocked}</span>}
							</span>
						</span>
					);
					return (
						<li key={`run-${run.binding ?? run.id}`}>
							{run.canOpen && !blocked ? (
								<ToneButton
									size="sm"
									variant="ghost"
									title={fullTitle}
									aria-label={label}
									aria-current={selectedRun && selectedRun === run.binding ? "page" : undefined}
									onClick={() => void opener.open(run)}
								>
									{body}
								</ToneButton>
							) : (
								<p className={s.isolatedRow} data-disabled="true" title={fullTitle}>
									{body}
								</p>
							)}
						</li>
					);
				})}
			{opener.outcome && (
				<li>
					<p className={s.runNote}>{opener.outcome.reason}</p>
				</li>
			)}
			{(linked ?? []).map((row) => {
				const label = `${row.name} · ${row.status}${row.at ? ` · 最近活动 ${time(row.at)}` : " · 暂无活动记录"}`;
				const body = (
					<span className={s.navRow}>
						<MessageCircle />
						<span className={s.navBody}>
							<span className={s.navTop}>
								<span className={s.navName}>{row.name}</span>
								<small className={s.navStatus}>{row.status}</small>
							</span>
							<span className={s.navMeta}>
								<span>外部关联</span>
								{row.at ? (
									<time dateTime={new Date(row.at).toISOString()}>{time(row.at)}</time>
								) : (
									<span>暂无活动记录</span>
								)}
							</span>
						</span>
					</span>
				);
				return (
					<li key={row.key}>
						{openLinked && row.session ? (
							<ToneButton
								size="sm"
								variant="ghost"
								title={label}
								aria-label={label}
								onClick={() => openLinked(row)}
							>
								{body}
							</ToneButton>
						) : (
							<p className={s.linkedRow} title={label}>
								{body}
							</p>
						)}
					</li>
				);
			})}
		</ul>
	);
}

function Versions({ view, leave, install }: { view: Snapshot; leave: () => void; install: (back: boolean) => void }) {
	const busy =
		view.busy || view.installing || view.tasks.some((t) => ["queued", "running", "pending"].includes(t.state));
	return (
		<ToneCollapsible
			className={s.versions}
			trigger={
				<span className={s.inline}>
					<Layers />
					RoamBlocks {view.version}
					{view.next && <ToneBadge>有更新</ToneBadge>}
				</span>
			}
		>
			<p>{view.notes}</p>
			{view.next && (
				<>
					<p>{view.upcoming}</p>
					<ToneButton fullWidth size="sm" disabled={busy} onClick={() => install(false)}>
						<Download />
						升级到 {view.next}
					</ToneButton>
				</>
			)}
			{view.previous && (
				<ToneButton
					fullWidth
					variant="secondary"
					size="sm"
					disabled={busy || unsafeRollback(view)}
					onClick={() => install(true)}
				>
					<RotateCcw />
					回退到 {view.previous}
				</ToneButton>
			)}
			{busy && <p>本轮结束后可切换版本</p>}
			{unsafeRollback(view) && <p>旧版无法按工作树补证。请在工作树任务结束后回退。</p>}
			<ToneButton fullWidth variant="ghost" size="sm" onClick={leave}>
				<History />
				原工作台与旧任务
			</ToneButton>
		</ToneCollapsible>
	);
}

export function Rail({
	projects,
	view,
	leave,
	install,
	list,
	active,
	chat,
	direct,
	select,
	focusTask,
	listen,
	listening,
	monitor,
	linked,
	openLinked,
	pickRun,
	selectedRun,
	loading,
	id,
}: {
	view: Snapshot;
	leave: () => void;
	install: (back: boolean) => void;
	projects?: WorkspaceId[];
	list: Contact[];
	active?: Contact;
	chat: (bot: Contact) => void;
	direct?: WorkspaceId;
	select: (id?: WorkspaceId) => void;
	focusTask: (task: Task) => void;
	listen: (bot: Contact) => void;
	listening: boolean;
	monitor?: ListenerView;
	linked?: LinkedSource;
	openLinked?: (row: LinkedRow) => void;
	pickRun?: PickRun;
	selectedRun?: string;
	loading: boolean;
	id: string;
}) {
	const searchToggle = useRef<HTMLButtonElement>(null);
	const [creating, show] = useState(false);
	const [filter, search] = useState<string | null>(null);
	const searching = filter !== null;
	const navId = useId();
	const detailsId = useId();
	const found = list.filter((c) => c.name.toLocaleLowerCase().includes((filter ?? "").trim().toLocaleLowerCase()));
	return (
		<aside id={id} className={s.rail} aria-label="侧栏">
			<ToneButton
				className={s.lead}
				variant="ghost"
				aria-current={!direct ? "page" : undefined}
				aria-label="Bunny"
				onClick={() => {
					search(null);
					select();
				}}
			>
				<span className={s.profile}>
					<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />
					<span>
						Bunny <small>总管</small>
					</span>
				</span>
			</ToneButton>
			<div className={s.railTop}>
				<div className={s.folderTitle}>
					<h2>{creating ? "新建 Bot" : "项目 Bot"}</h2>
					{!creating && (
						<>
							<MemoryPanel view={view} initial={active?.id} />
							<ToneButton
								size="icon-sm"
								variant="ghost"
								title="新建 Bot"
								aria-label="新建 Bot"
								disabled={!projects || loading || view.installing || view.directory.invalid}
								onClick={() => show(true)}
							>
								<Plus />
							</ToneButton>
							<ToneButton
								ref={searchToggle}
								size="icon-sm"
								variant="ghost"
								aria-expanded={searching}
								aria-label={searching ? "关闭搜索" : "搜索项目 Bot"}
								title={searching ? "关闭搜索" : "搜索项目 Bot"}
								onClick={() => search(searching ? null : "")}
							>
								{searching ? <X /> : <Search />}
							</ToneButton>
						</>
					)}
				</div>
				{creating ? (
					<CreateBot
						view={view}
						contacts={list}
						projects={loading ? undefined : projects}
						done={(id) => {
							show(false);
							if (id) {
								search(null);
								select(id);
							}
						}}
					/>
				) : (
					searching && (
						<ToneInput
							autoFocus
							size="sm"
							type="search"
							locale="zh"
							aria-label="查找 Bot"
							aria-controls={navId}
							placeholder="查找 Bot"
							onKeyDown={(event) => {
								if (event.key !== "Escape" || event.nativeEvent.isComposing) return;
								event.preventDefault();
								event.stopPropagation();
								search(null);
								searchToggle.current?.focus();
							}}
							value={filter}
							clearable
							onClear={() => search("")}
							onChange={(e) => search(e.target.value)}
						/>
					)
				)}
			</div>
			<nav id={navId} aria-label="项目 Bot">
				{view.directory.invalid && <ToneAlert tone="destructive">联系人关联需要核对</ToneAlert>}
				{found.map((c) => {
					const rows = taskRows(view.tasks, c);
					const canListen =
						c.direct === c.id &&
						c.folders.length === 1 &&
						view.directory.bots.some((p) => p.id === c.id && p.engineering);
					const canRuns =
						c.direct === c.id && c.folders.length === 1 && view.directory.bots.some((p) => p.id === c.id);
					const selected = listening && active?.id === c.id;
					const groupId = `${detailsId}-${c.id}`;
					const linkedHere = linkedFor(c, linked);
					return (
						<div key={c.id} title={c.note ? `${c.name} · ${c.note}` : c.name}>
							<ToneListCell
								className={s.contact}
								density="compact"
								aria-current={!listening && !selectedRun && direct === c.direct ? "page" : undefined}
								aria-controls={canListen || canRuns || rows.length || linkedHere.length ? groupId : undefined}
								title={c.name}
								leadingIcon={<Portrait id={c.face ?? c.id} src={c.avatar} />}
								iconSurface={false}
								showChevron={false}
								haptic={false}
								onClick={() => chat(c)}
							/>
							{(canListen || canRuns || rows.length > 0 || linkedHere.length > 0) && (
								<Details
									bot={c}
									root={view.root}
									current={direct}
									rows={rows}
									focusTask={focusTask}
									id={groupId}
									listen={canListen ? listen : undefined}
									selected={selected}
									monitor={active?.id === c.id ? monitor : undefined}
									linked={linkedHere}
									openLinked={openLinked}
									pickRun={pickRun}
									selectedRun={active?.id === c.id ? selectedRun : undefined}
									runs={canRuns}
								/>
							)}
						</div>
					);
				})}
				{!loading && !found.length && (
					<ToneEmptyState
						compact
						illustration={filter ? "search" : "empty"}
						title={filter ? "未找到 Bot" : "暂无项目 Bot"}
					/>
				)}
			</nav>
			<Versions view={view} leave={leave} install={install} />
		</aside>
	);
}

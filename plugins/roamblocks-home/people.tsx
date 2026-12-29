import type { WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp } from "@earendil-works/pi-roam/v1/coding";
import { useLinks } from "@earendil-works/pi-roam/v1/web";
import { useId, useLayoutEffect, useRef, useState } from "react";
import type { Contact } from "./contacts.ts";
import { type Snapshot, type Task, unsafeRollback } from "./contract.ts";
import { CreateBot } from "./create-bot.tsx";
import {
	Download,
	Folder,
	GitBranch,
	History,
	Layers,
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
import { Portrait } from "./portrait.tsx";

export function ProjectLinks({ bot, leave }: { bot: Contact; leave: () => void }) {
	const links = useLinks();
	return (
		<>
			{bot.folders.map((f) => (
				<ToneButton
					key={f.project}
					variant="ghost"
					size="sm"
					aria-label={"打开项目 " + f.label}
					title={"打开项目 " + f.label}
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
	running,
	focusTask,
	current,
}: {
	bot: Contact;
	id: string;
	running: Task[];
	focusTask: (task: Task) => void;
	current?: string;
}) {
	const panel = useRef<HTMLElement>(null);
	useLayoutEffect(() => {
		panel.current?.scrollIntoView({ block: "nearest" });
	}, []);
	return (
		<section ref={panel} id={id} className={s.details} aria-label={bot.name + " 的会话"}>
			{running.map((t) => {
				const branch = t.delivery?.branch ?? t.branch ?? t.brief;
				const label = [...(t.delivery?.issues.map((n) => "#" + n) ?? []), branch].join(" ");
				return (
					<ToneButton
						size="sm"
						variant="ghost"
						key={t.id}
						title={label + " · " + t.brief}
						aria-current={current === t.delivery?.room?.session && current ? "page" : undefined}
						aria-label={(t.delivery?.room?.session ? "进入任务会话 " : "查看工作树 ") + label + " " + t.brief}
						onClick={() => focusTask(t)}
					>
						<GitBranch />
						<span>{label}</span>
						{t.state === "pending" && <small>回报暂存</small>}
					</ToneButton>
				);
			})}
		</section>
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
					const running = view.tasks.filter(
						(t) =>
							(t.state === "running" || (t.state === "pending" && !!t.delivery?.room)) &&
							t.usesContact &&
							t.botId === c.id &&
							c.folders.some((f) => f.project === t.projectId) &&
							(t.delivery?.room
								? t.delivery.room.phase === "active" && !!t.delivery.room.session
								: t.delivery?.branch || (t.treeId && t.branch)),
					);

					const groupId = detailsId + "-" + c.id;
					return (
						<div key={c.id} title={c.note ? c.name + " · " + c.note : c.name}>
							<ToneListCell
								className={s.contact}
								density="compact"
								aria-current={direct === c.direct ? "page" : undefined}
								aria-controls={running.length ? groupId : undefined}
								title={c.name}
								leadingIcon={<Portrait id={c.face ?? c.id} src={c.avatar} />}
								iconSurface={false}
								showChevron={false}
								haptic={false}
								onClick={() => chat(c)}
							/>
							{running.length > 0 && (
								<Details bot={c} current={direct} running={running} focusTask={focusTask} id={groupId} />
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

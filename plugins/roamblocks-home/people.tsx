import type { WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp } from "@earendil-works/pi-roam/v1/coding";
import { useLinks } from "@earendil-works/pi-roam/v1/web";
import { useId, useLayoutEffect, useRef, useState } from "react";
import type { Contact } from "./contacts.ts";
import { type Snapshot, unsafeRollback } from "./contract.ts";
import { CreateBot } from "./create-bot.tsx";
import {
	ChevronDown,
	Download,
	Folder,
	FolderOpen,
	History,
	Layers,
	MessageCircle,
	RotateCcw,
	Search,
	TONE_ICON_SIZES,
	ToneAlert,
	ToneBadge,
	ToneButton,
	ToneCollapsible,
	ToneEmptyState,
	ToneInput,
	ToneListCell,
} from "./dist/tone.js";
import s from "./home.module.css";
import { Portrait } from "./portrait.tsx";

function Details({ bot, leave, chat, id }: { bot: Contact; leave: () => void; chat: () => void; id: string }) {
	const panel = useRef<HTMLElement>(null);
	useLayoutEffect(() => {
		panel.current?.scrollIntoView({ block: "nearest" });
	}, []);
	const links = useLinks();
	function open(workspace: WorkspaceId) {
		links.open({ kind: "workspace", workspace }, { kind: "app", app: CodingApp });
		leave();
	}
	return (
		<section ref={panel} id={id} className={s.details} aria-label={bot.name + " 的资料"}>
			<div className={s.folderTitle}>
				项目文件夹
				<ToneButton variant="secondary" size="sm" aria-label={"和" + bot.name + "直聊"} onClick={chat}>
					<MessageCircle />
					直聊
				</ToneButton>
			</div>
			{bot.folders.length ? (
				bot.folders.map((f) => (
					<ToneListCell
						key={f.project}
						title={f.label}
						aria-label={"打开项目 " + f.label}
						leadingIcon={<Folder size={TONE_ICON_SIZES.lg} />}
						iconSurface={false}
						density="compact"
						haptic={false}
						onClick={() => open(f.project)}
					/>
				))
			) : (
				<ToneEmptyState compact icon={<FolderOpen />} title="暂未关联项目" />
			)}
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
	loading: boolean;
	id: string;
}) {
	const [creating, show] = useState(false);
	const [filter, search] = useState("");
	const navId = useId();
	const detailsId = useId();
	const found = list.filter((c) => c.name.toLocaleLowerCase().includes(filter.trim().toLocaleLowerCase()));
	return (
		<aside id={id} className={s.rail} aria-label="侧栏">
			<div className={s.railTop}>
				<div className={s.folderTitle}>
					<h2>{creating ? "新建 Bot" : "联系人"}</h2>
					{!creating && (
						<ToneButton
							size="sm"
							variant="secondary"
							disabled={!projects || loading || view.installing || view.directory.invalid}
							onClick={() => show(true)}
						>
							新建 Bot
						</ToneButton>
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
								search("");
								select(id);
							}
						}}
					/>
				) : (
					<ToneInput
						type="search"
						locale="zh"
						aria-label="查找 Bot"
						aria-controls={navId}
						placeholder="查找 Bot"
						leadingIcon={<Search />}
						value={filter}
						clearable
						onClear={() => search("")}
						onChange={(e) => search(e.target.value)}
					/>
				)}
			</div>
			<ToneListCell
				className={s.contact}
				aria-current={!direct ? "page" : undefined}
				title="Bunny"
				description="私人总管"
				leadingIcon={<Portrait bunny id={view.root} src={view.directory.bunnyAvatar} />}
				iconSurface={false}
				showChevron={false}
				haptic={false}
				onClick={() => {
					search("");
					select();
				}}
			/>
			<nav id={navId} aria-label="项目 Bot">
				{view.directory.invalid && <ToneAlert tone="destructive">联系人关联需要核对</ToneAlert>}
				{found.map((c) => {
					const selected = active?.id === c.id;
					return (
						<div key={c.id} className={selected ? "tone-nav-item-active" : undefined}>
							<ToneListCell
								className={s.contact}
								aria-current={direct === c.direct ? "page" : undefined}
								aria-expanded={selected}
								aria-controls={selected ? detailsId : undefined}
								title={c.name}
								description={c.note}
								leadingIcon={<Portrait id={c.face ?? c.id} src={c.avatar} />}
								iconSurface={false}
								showChevron={false}
								value={selected ? <ChevronDown /> : undefined}
								haptic={false}
								onClick={() => chat(c)}
							/>
							{selected && <Details bot={c} leave={leave} chat={() => chat(c)} id={detailsId} />}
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

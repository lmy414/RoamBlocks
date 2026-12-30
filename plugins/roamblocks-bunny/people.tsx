import { MyMarks, PI_WORKSPACE, type SessionId, Workspace, type WorkspaceId } from "@earendil-works/pi-roam/v1";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { useAction, useHeld, useHeldEach, useLinks } from "@earendil-works/pi-roam/v1/web";
import { Component, type ReactNode, useState } from "react";
import type { Command, Dashboard, Space } from "./contract.ts";
import styles from "./people.module.css";

type Props = {
	session: SessionId;
	data: Dashboard;
	layout: "A" | "B" | "C";
	busy: boolean;
	run: (command: Command) => Promise<void>;
};

// Lead owns the declaration. The rail and this panel both read the person's marks on the live session row.
const botMark = "dev.roamblocks.lead.bot";
type Place = { workspace: WorkspaceId; path: string };
type Candidate = Place & { name: string; bot: boolean };
type Notice = { text: string; error?: boolean };

class Guard extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? (
			<p role="alert">项目 BOT 加载失败。请重新打开面板，或从侧栏进入会话。</p>
		) : (
			this.props.children
		);
	}
}

export function People(props: Props) {
	if (!props.data.enabled) return <p>当前会话未启用总管。</p>;
	return (
		<Guard key={props.session}>
			<Panel {...props} />
		</Guard>
	);
}

function Panel(props: Props) {
	const [query, search] = useState("");
	const [notice, inform] = useState<Notice>();
	const hold = useHeld(MyMarks, {}, []);
	const marks = hold.kind === "ready" ? hold.held.plain : undefined;
	const action = useAction();
	const busy = props.busy || action.pending;

	async function change(command: Command, success: string) {
		if (busy) return false;
		const result = await action.run(async () => {
			inform(undefined);
			try {
				await props.run(command);
				inform({ text: success });
				return true;
			} catch (error) {
				inform({
					error: true,
					text: error instanceof Error && error.message ? error.message : "事项操作失败，请刷新后重试。",
				});
				return false;
			}
		});
		return result.kind === "done" && result.value;
	}

	async function toggle(row: Candidate) {
		if (!marks || busy) return;
		inform(undefined);
		const result = await action.run((ctx) =>
			marks.set(
				{
					workspace: row.workspace,
					row: row.workspace,
					mark: botMark,
					value: !row.bot,
				},
				ctx,
			),
		);
		if (result.kind === "failed") {
			inform({ error: true, text: "BOT 标记失败。请检查 Lead 是否启用及会话权限。" });
		} else if (result.kind === "done") {
			inform({ text: row.bot ? "已取消 BOT，保留事项关联。" : "已设为 BOT。" });
		}
	}

	return (
		<div className={styles.panel} data-layout={props.layout}>
			<label>
				搜索已有会话
				<input
					type="search"
					value={query}
					placeholder="会话、项目或事项"
					onChange={(event) => search(event.currentTarget.value)}
				/>
			</label>
			<Create busy={busy} change={change} />
			<div className={styles.feedback} role={notice?.error ? "alert" : "status"}>
				{busy ? "正在处理…" : notice?.text}
			</div>
			{!marks && <output>{hold.kind === "loading" ? "正在读取个人标记…" : "个人标记不可用，请检查权限。"}</output>}
			<Level places={[{ workspace: PI_WORKSPACE, path: "" }]} rows={[]} incomplete={false}>
				{(rows) => (
					<Directory
						rows={rows.filter((row) => row.workspace !== props.session)}
						data={props.data}
						layout={props.layout}
						query={query.trim().toLowerCase()}
						busy={busy}
						toggle={marks ? toggle : undefined}
						change={change}
					/>
				)}
			</Level>
		</div>
	);
}

type Change = (command: Command, success: string) => Promise<boolean>;

function Create({ busy, change }: { busy: boolean; change: Change }) {
	const [name, setName] = useState("");
	const [retry, setRetry] = useState<string>();
	return (
		<form
			className={styles.line}
			onSubmit={async (event) => {
				event.preventDefault();
				if (busy || !name.trim()) return;
				const requestId = retry ?? crypto.randomUUID();
				setRetry(requestId);
				if (await change({ kind: "space", name: name.trim(), requestId }, "事项已创建，可在会话下选择绑定。")) {
					setName("");
					setRetry(undefined);
				}
			}}
		>
			<input
				aria-label="事项名称"
				placeholder="事项名称"
				value={name}
				maxLength={160}
				disabled={busy}
				onChange={(event) => {
					setName(event.currentTarget.value);
					setRetry(undefined);
				}}
			/>
			<button type="submit" disabled={busy || !name.trim()}>
				创建事项
			</button>
		</form>
	);
}

// Hold one batch per depth, never one object per session. Inert ancestors may lead to visible sessions.
function Level({
	places,
	rows,
	incomplete,
	children,
}: {
	places: Place[];
	rows: Candidate[];
	incomplete: boolean;
	children: (rows: Candidate[]) => ReactNode;
}) {
	const holds = useHeldEach(
		Workspace,
		places.map(({ workspace }) => ({ workspace })),
		["children"],
	);
	const next: Place[] = [];
	const found = [...rows];
	let partial = incomplete;
	for (const [index, hold] of holds.entries()) {
		if (hold.kind === "loading") return <output>正在读取会话…</output>;
		if (hold.kind !== "ready") {
			partial = true;
			continue;
		}
		const path = places[index].path;
		for (const row of hold.held.data.children.rows) {
			const name = row.name || row.workspace;
			if (row.kind === SessionWorkspace.name && row.presence.kind === "present") {
				found.push({ workspace: row.workspace, name, path, bot: row.presence.marks[botMark] === true });
			} else if (!row.leaf) {
				next.push({ workspace: row.workspace, path: path ? `${path} / ${name}` : name });
			}
		}
	}
	if (next.length)
		return (
			<Level places={next} rows={found} incomplete={partial}>
				{children}
			</Level>
		);
	return (
		<>
			{partial && <p role="alert">部分项目无法读取，请检查访问权限。</p>}
			{children(found)}
		</>
	);
}

type DirectoryProps = {
	rows: Candidate[];
	data: Dashboard;
	layout: Props["layout"];
	query: string;
	busy: boolean;
	toggle?: (row: Candidate) => void;
	change: Change;
};
type Entry = Candidate & { space?: Space; tasks: Dashboard["tasks"] };

function Directory({ rows, data, layout, query, busy, toggle, change }: DirectoryProps) {
	const [selected, select] = useState<WorkspaceId>();
	const links = useLinks();
	const spaces = new Map<string, Space>();
	for (const space of data.spaces) {
		for (const session of space.sessions) spaces.set(session, space);
	}
	const tasks = new Map<string, Dashboard["tasks"]>();
	for (const task of data.tasks) {
		if (!task.target) continue;
		const assigned = tasks.get(task.target) ?? [];
		assigned.push(task);
		tasks.set(task.target, assigned);
	}
	const entries: Entry[] = rows
		.map((row) => ({
			...row,
			space: spaces.get(row.workspace),
			tasks: tasks.get(row.workspace) ?? [],
		}))
		.filter((row) =>
			[row.name, row.path, row.workspace, row.space?.name].some((value) => value?.toLowerCase().includes(query)),
		);
	const bots = entries.filter((row) => row.bot);
	const others = entries.filter((row) => !row.bot);
	const active = entries.find((row) => row.workspace === selected) ?? bots[0] ?? others[0];
	if (!active) return <output>{query ? "没有匹配的会话。" : "暂无可访问的会话。"}</output>;

	const details = (row: Entry) => (
		<Details key={row.workspace} row={row} spaces={data.spaces} busy={busy} toggle={toggle} change={change} />
	);
	function group(title: string, groupRows: Entry[]) {
		return (
			<section className={styles.group} aria-label={title}>
				<strong>
					{title} · {groupRows.length}
				</strong>
				{groupRows.map((row) => {
					const open = layout === "A" || active.workspace === row.workspace;
					const label = (
						<>
							{row.name}
							<span className={styles.note}>
								{row.path || "Pi"} · {row.space?.name ?? "未绑定事项"}
							</span>
						</>
					);
					return (
						<div key={row.workspace} className={styles.entry}>
							<div className={styles.line}>
								{layout === "A" ? (
									<div className={styles.identity}>{label}</div>
								) : (
									<button
										type="button"
										className={styles.identity}
										aria-pressed={open}
										disabled={busy}
										onClick={() => select(row.workspace)}
									>
										{label}
									</button>
								)}
								<a
									href={links.href({ kind: "workspace", workspace: row.workspace })}
									aria-label={`打开会话 ${row.name}`}
									onClick={(event) => {
										if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey)
											return;
										event.preventDefault();
										links.open({ kind: "workspace", workspace: row.workspace });
									}}
								>
									打开会话
								</a>
							</div>
							{open && layout !== "C" && details(row)}
						</div>
					);
				})}
			</section>
		);
	}
	return (
		<div className={styles.directory}>
			<div className={styles.list}>
				{group("项目 BOT", bots)}
				{others.length > 0 && group("其他会话", others)}
			</div>
			{layout === "C" && (
				<div className={styles.entry}>
					<strong>{active.name}</strong>
					{details(active)}
				</div>
			)}
		</div>
	);
}

type DetailsProps = Pick<DirectoryProps, "busy" | "toggle" | "change"> & { row: Entry; spaces: Space[] };

function Details({ row, spaces, busy, toggle, change }: DetailsProps) {
	const [choice, choose] = useState("");
	const [confirm, ask] = useState<"mark" | Space>();
	const { space, workspace } = row;
	const selected = spaces.find((item) => item.id === choice);
	const unmark = row.bot && confirm === "mark";
	const unlink = confirm !== "mark" && confirm?.id === space?.id ? space : undefined;
	return (
		<div className={styles.details}>
			<div className={styles.line}>
				<button type="button" disabled={busy || !toggle} onClick={() => (row.bot ? ask("mark") : toggle?.(row))}>
					{row.bot ? "取消 BOT" : "设为 BOT"}
				</button>
				{space ? (
					<button type="button" disabled={busy} onClick={() => ask(space)}>
						解除绑定
					</button>
				) : (
					<>
						<select
							aria-label={`为${row.name}选择事项`}
							value={selected?.id ?? ""}
							disabled={busy || !spaces.length}
							onChange={(event) => choose(event.currentTarget.value)}
						>
							<option value="">{spaces.length ? "选择事项" : "请先创建事项"}</option>
							{spaces.map((item) => (
								<option key={item.id} value={item.id}>
									{item.name}
								</option>
							))}
						</select>
						<button
							type="button"
							disabled={busy || !selected}
							onClick={async () => {
								if (
									selected &&
									(await change(
										{ kind: "link", id: selected.id, session: workspace, remove: false },
										"已绑定事项。",
									))
								)
									choose("");
							}}
						>
							绑定事项
						</button>
					</>
				)}
			</div>
			{(unmark || unlink) && (
				<fieldset className={styles.confirm} aria-label="确认操作">
					<p>
						{unmark
							? `取消「${row.name}」的 BOT 标记？保留事项关联。`
							: `解除「${row.name}」与「${unlink?.name}」的绑定？保留 BOT 标记。`}
					</p>
					<div className={styles.line}>
						<button
							type="button"
							disabled={busy}
							onClick={async () => {
								if (unmark) await toggle?.(row);
								if (unlink)
									await change(
										{ kind: "link", id: unlink.id, session: workspace, remove: true },
										"已解除绑定，保留 BOT 标记。",
									);
								ask(undefined);
							}}
						>
							{unmark ? "确认取消 BOT" : "确认解除绑定"}
						</button>
						<button type="button" disabled={busy} onClick={() => ask(undefined)}>
							返回
						</button>
					</div>
				</fieldset>
			)}
			{row.tasks.length > 0 && (
				<ul className={styles.note}>
					{row.tasks.map((task) => (
						<li key={task.id}>
							{spaces.find((item) => item.id === task.space)?.name ?? task.space} · {task.title}
						</li>
					))}
				</ul>
			)}
		</div>
	);
}

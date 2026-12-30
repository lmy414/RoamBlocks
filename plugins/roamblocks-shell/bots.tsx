// Only marked sessions live here. The native rail owns projects, ordinary sessions and the archive.
import type { SelectionRow, WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp } from "@earendil-works/pi-roam/v1/coding";
import { FolderIcon, useLinks, usePreHold } from "@earendil-works/pi-roam/v1/web";
import type { RailModel, RailRow } from "@earendil-works/pi-roam/v1/web/coding";
import { markOf, type SessionStatus, TimeAgo } from "@earendil-works/pi-roam/v1/web/sessions";
import { type ReactNode, useMemo } from "react";
import styles from "./bots.module.css";
import { initial } from "./contacts.ts";
import { Guard } from "./guard.tsx";
import { useContactsLayout } from "./layout.ts";

type BotsProps = {
	readonly model: RailModel;
	readonly bots: readonly SelectionRow<WorkspaceId>[];
	readonly state: "loading" | "unavailable" | "failed" | "ready";
};

/** The files of a BOT's session, in the session's side area. */
const FILES = ["~side", "pi.files.pane"] as const;

const statusText: Record<Exclude<SessionStatus, "idle">, string> = {
	failed: "失败",
	working: "工作中",
	unread: "未读",
};

export function BotsList(props: BotsProps) {
	return (
		<Guard fallback={null}>
			<BotsListInner {...props} />
		</Guard>
	);
}

function BotsListInner({ model, bots, state }: BotsProps) {
	const [mode] = useContactsLayout();
	let body: ReactNode = null;
	if (state === "unavailable" || state === "failed")
		body = (
			<p className={styles.note} data-rb-bots-state={state}>
				{state === "unavailable" ? "无法读取 BOT 列表。" : "读取 BOT 列表失败。"}
			</p>
		);
	else if (state === "ready" && bots.length === 0)
		body = (
			<p className={styles.note} data-rb-bots-empty="">
				还没有 BOT。在会话的 ⋯ 菜单里选「设为 BOT」。
			</p>
		);
	else if (state === "ready")
		body = bots.map((bot) => <BotRow key={bot.row} bot={bot} model={model} compact={mode === "B"} />);
	return (
		<div className={styles.list} data-rb-bots={mode}>
			<h3 className={styles.title}>BOT</h3>
			{body}
		</div>
	);
}

/** A marked session's rail row: present, naming only its parent, as a Selection's row does. */
function railRowOf(bot: SelectionRow<WorkspaceId>): RailRow {
	return {
		kind: "workspace",
		workspace: bot.row,
		workspaceKind: bot.kind,
		name: bot.name,
		path: [bot.parent, bot.row],
		presence: {
			kind: "present",
			touchedAt: bot.touchedAt,
			attention: bot.attention,
			summary: bot.summary,
			marks: bot.marks,
		},
		access: undefined,
	};
}

function BotRow({
	bot,
	model,
	compact,
}: {
	readonly bot: SelectionRow<WorkspaceId>;
	readonly model: RailModel;
	readonly compact: boolean;
}) {
	const row = useMemo(() => railRowOf(bot), [bot]);
	const selected = model.state.useSelected(row);
	const preHold = usePreHold();
	const links = useLinks();
	const place = model.source.useName(bot.parent);
	const status = markOf(bot);
	return (
		<div className={styles.row} data-rb-bot={bot.row}>
			<a
				aria-current={selected ? "page" : undefined}
				className={styles.link}
				data-rb-bot-link=""
				title={bot.name}
				href={model.linkOf(row)}
				onPointerDown={(event) => {
					// The primary button's or a touch's press: what the row's screen reads first is asked for already.
					if (event.button === 0) model.press(row, preHold);
				}}
			>
				<span className={styles.badge} aria-hidden="true">
					{initial(bot.name)}
				</span>
				<span className={styles.details}>
					<span className={styles.name}>{bot.name}</span>
					{!compact || status !== "idle" ? (
						<span className={styles.meta}>
							{compact ? null : place.kind === "ready" ? place.value : "…"}
							{status === "idle" ? null : compact ? statusText[status] : ` · ${statusText[status]}`}
						</span>
					) : null}
				</span>
				<TimeAgo at={bot.touchedAt} className={styles.time} />
			</a>
			<button
				type="button"
				aria-label={`打开「${bot.name}」的文件`}
				className={styles.files}
				data-rb-bot-files=""
				onClick={() =>
					links.open({ kind: "workspace", workspace: bot.row }, { kind: "app", app: CodingApp, piece: FILES })
				}
				title="打开文件"
			>
				<FolderIcon aria-hidden="true" />
			</button>
		</div>
	);
}

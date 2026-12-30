import type { SelectionRow, WorkspaceId } from "@earendil-works/pi-roam/v1";
import { CodingApp } from "@earendil-works/pi-roam/v1/coding";
import { FolderIcon, useComponent, useLinks, usePreHold } from "@earendil-works/pi-roam/v1/web";
import { type RailModel, type RailRow, RailRowView } from "@earendil-works/pi-roam/v1/web/coding";
import { markOf, TimeAgo } from "@earendil-works/pi-roam/v1/web/sessions";
import { useMemo } from "react";
import { ToneAvatar, ToneBadge, ToneButton, toneClass } from "../shared/index.ts";
import type { Status } from "./groups.ts";
import styles from "./sidebar.module.css";

export type Session = SelectionRow<WorkspaceId>;
export type SessionRow = Extract<RailRow, { kind: "workspace" }>;
const statusText = { working: "工作中", unread: "未读", failed: "失败" };
const letters = new Intl.Segmenter(undefined, { granularity: "grapheme" });

export function rowOf(session: Session): SessionRow {
	return {
		kind: "workspace",
		workspace: session.row,
		workspaceKind: session.kind,
		name: session.name,
		path: [session.parent, session.row],
		presence: {
			kind: "present",
			touchedAt: session.touchedAt,
			attention: session.attention,
			summary: session.summary,
			marks: session.marks,
		},
		access: undefined,
	};
}

export function statusOf(row: SessionRow): Status {
	return row.presence.kind === "present" ? markOf(row.presence) : "idle";
}

function Initial({ row }: { row: RailRow }) {
	return (
		<span className={styles.avatar} aria-hidden="true">
			<ToneAvatar>{letters.segment(row.name.trim()).containing(0)?.segment ?? "·"}</ToneAvatar>
		</span>
	);
}

function StatusMark({ row }: { row: RailRow }) {
	if (row.kind !== "workspace") return null;
	const status = statusOf(row);
	return status === "idle" ? null : (
		<ToneBadge className={styles.status} data-rb-status={status} title={statusText[status]}>
			<span>{statusText[status]}</span>
		</ToneBadge>
	);
}

function Activity({ row }: { row: RailRow }) {
	if (row.kind !== "workspace" || row.presence.kind !== "present") return null;
	return <TimeAgo at={row.presence.touchedAt} className={styles.time} />;
}

// 只给本行提供外观。Pi 的链接保留预读、拖拽提及、双击改名、键盘和权限菜单。
// 置顶和归档依赖 Pi 内部的订阅与焦点交接，不能从会话查询重建。
function withTone(model: RailModel): RailModel {
	return {
		...model,
		look(row) {
			const look = model.look(row);
			return {
				...look,
				lead: look.lead === "none" ? "icon" : look.lead,
				icon: { kind: "row", component: Initial },
				mark: StatusMark,
				line: Activity,
			};
		},
	};
}

export function SessionCell({ row, model, bot = false }: { row: SessionRow; model: RailModel; bot?: boolean }) {
	const Row = useComponent(RailRowView);
	const selected = model.state.useSelected(row);
	const view = useMemo(() => withTone(model), [model]);
	return (
		<div
			className={toneClass("list-cell", styles.cell)}
			data-rb-session={bot ? undefined : ""}
			data-rb-bot={bot ? row.workspace : undefined}
			data-interactive="true"
			data-selected={selected}
		>
			{Row ? <Row row={row} model={view} /> : <SessionLink row={row} model={model} selected={selected} />}
			<Files row={row} bot={bot} />
		</div>
	);
}

function SessionLink({ row, model, selected }: { row: SessionRow; model: RailModel; selected: boolean }) {
	const preHold = usePreHold();
	const place = model.source.useName(row.path[0]);
	const title = place.kind === "ready" ? `${row.name} · ${place.value}` : row.name;
	return (
		<a
			className={styles.link}
			aria-current={selected ? "page" : undefined}
			href={model.linkOf(row)}
			title={title}
			onPointerDown={(event) => {
				if (event.button === 0) model.press(row, preHold);
			}}
		>
			<Initial row={row} />
			<span className={styles.name}>{row.name}</span>
			<StatusMark row={row} />
			{statusOf(row) === "idle" && <Activity row={row} />}
		</a>
	);
}

function Files({ row, bot }: { row: SessionRow; bot: boolean }) {
	const links = useLinks();
	return (
		<ToneButton
			variant="ghost"
			size="sm"
			className={styles.files}
			data-rb-bot-files={bot ? "" : undefined}
			aria-label={`打开「${row.name}」的文件`}
			title="打开文件"
			onClick={() =>
				links.open(
					{ kind: "workspace", workspace: row.workspace },
					{ kind: "app", app: CodingApp, piece: ["~side", "pi.files.pane"] },
				)
			}
		>
			<FolderIcon aria-hidden="true" />
		</ToneButton>
	);
}

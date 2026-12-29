import { BACKGROUND_CONTEXT, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import s from "./channel.module.css";
import type { ChannelLog } from "./channel-log.ts";
import { ChannelRecords } from "./contract.ts";
import {
	RotateCcw,
	ToneAlert,
	ToneBadge,
	ToneButton,
	ToneCard,
	ToneCollapsible,
	ToneSpinner,
	ToneTimeline,
	X,
} from "./dist/tone.js";
import { suspendedIssues } from "./navigation.tsx";

const date = new Intl.DateTimeFormat("zh-CN", {
	month: "2-digit",
	day: "2-digit",
	hour: "2-digit",
	minute: "2-digit",
	second: "2-digit",
	hour12: false,
});
const time = (value: number) => (value ? date.format(value) : "暂无时间");
const views = ["最近事件", "待决策", "PR / CI", "任务报告"] as const;

function Reports({ jobs, held }: Pick<ChannelLog, "jobs"> & { held: Set<number> }) {
	if (!jobs.length) return <p>暂无关联任务</p>;
	return jobs.map((job) => (
		<ToneCard key={job.issue} density="compact">
			<ToneCollapsible
				trigger={
					<span className={s.row}>
						<strong>Issue #{job.issue}</strong>
						{job.pr > 0 && <span>PR #{job.pr}</span>}
						<ToneBadge tone={job.phase === "受阻" ? "destructive" : "neutral"}>{job.phase}</ToneBadge>
						{held.has(job.issue) && <ToneBadge tone="warning">调度暂缓</ToneBadge>}
					</span>
				}
			>
				<ToneTimeline
					aria-label="近期任务阶段"
					items={job.steps.map((step, i) => ({
						id: `${step.at}-${i}`,
						title: step.phase,
						time: time(step.at),
					}))}
				/>
			</ToneCollapsible>
			<div className={s.muted}>
				{[
					job.round && `第 ${job.round} 轮`,
					job.state,
					job.report,
					job.review && `审查${job.review}`,
					job.checks && `${job.checks} 项检查`,
				]
					.filter(Boolean)
					.join(" · ")}
			</div>
		</ToneCard>
	));
}

function ChannelView({ log }: { log: ChannelLog | null | undefined }) {
	const [view, select] = useState<(typeof views)[number]>(views[0]);
	if (log === undefined) return <ToneSpinner label="读取运行记录…" />;
	if (log === null) return <ToneAlert tone="warning">暂时无法读取，请核对 GitHub 渠道是否启用及项目授权。</ToneAlert>;
	const stale = log.heartbeat && Date.now() - log.heartbeat > 60000;
	const status = log.error || log.failures ? "异常" : stale ? "心跳超时" : !log.heartbeat ? "等待启动" : "运行中";
	const rows =
		view === "待决策"
			? log.events.filter((e) => e.pending)
			: view === "PR / CI"
				? log.events.filter((e) => ["PR", "PR 审查", "CI"].includes(e.kind))
				: log.events.slice(0, 30);
	return (
		<>
			<div className={s.row}>
				<strong>GitHub</strong>
				<ToneBadge tone={status === "运行中" ? "success" : "warning"}>{status}</ToneBadge>
				<span>待决策 {log.pending}</span>
			</div>
			<div className={s.muted}>
				上次同步 {time(log.lastPoll)} · 心跳 {time(log.heartbeat)}
			</div>
			{(log.error || log.failures > 0) && (
				<ToneAlert tone="destructive">
					{log.error || "GitHub 同步失败"}
					{log.failures > 0 && ` · 连续同步失败 ${log.failures} 次`}
				</ToneAlert>
			)}
			<div className={s.row}>
				{views.map((v) => (
					<ToneButton
						key={v}
						size="sm"
						aria-pressed={view === v}
						variant={view === v ? "secondary" : "ghost"}
						onClick={() => select(v)}
					>
						{v}
					</ToneButton>
				))}
			</div>
			<div key={view} className={s.list}>
				{view === "任务报告" ? (
					<Reports jobs={log.jobs} held={suspendedIssues(log)} />
				) : rows.length ? (
					<ToneTimeline
						aria-label={view}
						items={rows.map((e) => ({
							id: String(e.seq),
							title: [e.kind, e.number && `#${e.number}`, e.action].filter(Boolean).join(" "),
							time: time(e.at),
							detail: [`记录 ${e.seq}`, e.decision, e.result, e.issue && `关联任务 #${e.issue} · ${e.phase}`]
								.filter(Boolean)
								.join(" · "),
							tone:
								e.result === "处理失败" || e.action === "失败" || e.kind === "异常"
									? "destructive"
									: e.pending
										? "warning"
										: "neutral",
						}))}
					/>
				) : (
					<p>暂无相关记录</p>
				)}
			</div>
		</>
	);
}

export function ChannelPanel({
	root,
	botId,
	projectId,
	close,
}: {
	root: string;
	botId: string;
	projectId: string;
	close: () => void;
}) {
	const host = useHost();
	const dialog = useRef<HTMLDialogElement>(null);
	const [data, show] = useState<ChannelLog | null>();
	useLayoutEffect(() => {
		const panel = dialog.current!;
		panel.showModal();
		return () => panel.close();
	}, []);
	useEffect(() => {
		if (data !== undefined) return;
		const controller = new AbortController();
		const ctx = withAbortSignal(controller.signal, BACKGROUND_CONTEXT);
		void host
			.root(
				async (session) => (await session.get(ChannelRecords, {})).read({ root, botId, projectId }, session),
				ctx,
			)
			.then((log) => {
				if (!controller.signal.aborted) show(log);
			})
			.catch(() => {
				if (!controller.signal.aborted) show(null);
			});
		return () => controller.abort();
	}, [host, root, botId, projectId, data]);
	return (
		<dialog
			ref={dialog}
			className={s.panel}
			aria-label="运行记录"
			onCancel={(e) => {
				e.preventDefault();
				e.stopPropagation();
				close();
			}}
		>
			<div className={s.row}>
				<h2>运行记录</h2>
				<ToneButton size="sm" variant="ghost" disabled={data === undefined} onClick={() => show(undefined)}>
					<RotateCcw />
					刷新
				</ToneButton>
				<ToneButton size="icon-sm" variant="ghost" aria-label="关闭运行记录" onClick={close}>
					<X />
				</ToneButton>
			</div>
			<ChannelView log={data} />
		</dialog>
	);
}

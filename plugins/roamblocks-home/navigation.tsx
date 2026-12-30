import { BACKGROUND_CONTEXT, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { useHost } from "@earendil-works/pi-roam/v1/web";
import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";
import type { Contact } from "./contacts.ts";
import { type IsolatedRun, type ListenerView, ProjectNavigation, type ProjectScope, type Task } from "./contract.ts";
import { ToneAlert, ToneButton, ToneSpinner } from "./dist/tone.js";
import s from "./home.module.css";
import { time } from "./progress.tsx";

type Query = ProjectScope & ({ detail: boolean } | { task: string; session: string; round: number });
type Reply = ListenerView | boolean | null;
type Loaded = { key: string; value: Reply; stale: boolean };

export const DETAIL_INTERVAL = 4000;
export const SIDEBAR_INTERVAL = 15000;

// A response older than two polls plus a grace window is no longer shown as a real status.
const freshness = (delay: number) => delay * 2 + 5000;

// A new selection cannot paint the preceding result, even before effect cleanup. A failed read drops all records.
// Status comes from the server snapshot; client time only decides when an unrefreshed snapshot turns unknown.
function useNavigation(input?: Query, interval = DETAIL_INTERVAL) {
	const host = useHost();
	const key = input ? JSON.stringify(input) : "";
	const [data, set] = useState<Loaded>();
	useEffect(() => {
		if (!key) return;
		const query: Query = JSON.parse(key);
		const controller = new AbortController();
		const delay = "detail" in query && !query.detail ? Math.max(interval, SIDEBAR_INTERVAL) : interval;
		const expire = freshness(delay);
		let timer = 0;
		let expiry = 0;
		async function poll() {
			const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]);
			try {
				const value = await host.root(
					async (ctx) => {
						const api = await ctx.get(ProjectNavigation, {});
						return "detail" in query ? api.listener(query, ctx) : api.task(query, ctx);
					},
					withAbortSignal(signal, BACKGROUND_CONTEXT),
				);
				signal.throwIfAborted();
				if (controller.signal.aborted) return;
				set({ key, value, stale: false });
				window.clearTimeout(expiry);
				expiry = window.setTimeout(() => {
					if (!controller.signal.aborted) set((prev) => (prev?.key === key ? { ...prev, stale: true } : prev));
				}, expire);
			} catch {
				if (!controller.signal.aborted) {
					window.clearTimeout(expiry);
					set({ key, value: null, stale: false });
				}
			}
			if (!controller.signal.aborted) timer = window.setTimeout(poll, delay);
		}
		void poll();
		return () => {
			controller.abort();
			window.clearTimeout(timer);
			window.clearTimeout(expiry);
		};
	}, [key, host, interval]);
	return data && data.key === key ? data : { key, value: undefined, stale: false };
}

export function useMonitor(root: string, bot?: Contact, detail = false, interval?: number) {
	const ready = bot?.folders.length ? bot : undefined;
	const { value, stale } = useNavigation(
		ready ? { root, botId: ready.id, projectId: ready.folders[0].project, detail } : undefined,
		interval ?? (detail ? DETAIL_INTERVAL : SIDEBAR_INTERVAL),
	);
	// Never guess a status from elapsed polling time. Stale or unreachable reads turn unknown or unavailable.
	if (stale) return { status: "状态未知" };
	if (typeof value === "object" && value) return value;
	return { status: value === undefined ? "核对中" : "不可用" };
}

export const RUN_STATES: Record<IsolatedRun["state"], string> = {
	working: "执行中",
	verifying: "验证中",
	reviewing: "审查中",
	waiting: "等待中",
	decision: "待决策",
	stalled: "停滞",
	failed: "失败",
	idle: "空闲",
	offline: "离线",
	unknown: "状态未知",
};

// Offline or unknown rows stay visible with their real reason but cannot be opened.
export function runReason(run: IsolatedRun) {
	if (run.state === "offline") return "心跳过期，无法打开";
	if (run.state === "unknown") return "无有效状态，无法打开";
	if (!run.canOpen) return "不可打开";
	return "";
}

// This opaque identifier pins a click to the exact registered leaf, including its instance.
// No address from a different Pi is navigated to or used as a sign-in.
export function validBinding(value: unknown): value is string {
	return typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
}

// Issue numbers whose scheduler stream is held for a human decision in the same project.
export function suspendedIssues(log?: ListenerView["log"]) {
	const held = new Set<number>();
	if (!log) return held;
	for (const e of log.events) {
		if (!e.pending) continue;
		if (e.decision !== "暂缓" && e.result !== "待人工决策" && e.result !== "待决策") continue;
		const issue = e.issue || e.number;
		if (issue > 0) held.add(issue);
	}
	return held;
}

// A task's scheduler state only counts when the listener snapshot belongs to the same Bot and
// project. Otherwise an automatic task may still be held, so its schedule stays unknown.
export type TaskSchedule = "known" | "suspended" | "unknown";
export function taskSchedule(
	t: Task,
	scope: { botId: string; projectId: string } | undefined,
	monitor?: ListenerView,
): TaskSchedule {
	if (!t.delivery?.automation) return "known";
	const trusted =
		!!scope &&
		scope.botId === t.botId &&
		scope.projectId === t.projectId &&
		monitor?.status === "监听中" &&
		!!monitor.log;
	if (!trusted) return "unknown";
	const issue = t.delivery.issues[0];
	return issue !== undefined && suspendedIssues(monitor.log).has(issue) ? "suspended" : "known";
}

export function scheduleNote(t: Task, monitor?: ListenerView) {
	if (!t.delivery?.automation) return "";
	const trusted = monitor?.status === "监听中" && !!monitor.log;
	if (!trusted) return "调度未知";
	const issue = t.delivery.issues[0];
	return issue !== undefined && suspendedIssues(monitor.log).has(issue) ? "调度暂缓" : "";
}

export type IsolatedView =
	| { status: "loading" | "ready"; rows: IsolatedRun[]; reason?: undefined }
	| { status: "unavailable"; rows: []; reason: string };

// Separate grant from the project loop. Any failed or unrefreshed read drops the previous rows
// instead of keeping old green states, and a different project never shows the old rows.
export function useIsolatedRuns(root: string, bot?: Contact, interval = SIDEBAR_INTERVAL, tick = 0): IsolatedView {
	const host = useHost();
	const ready = bot?.folders.length ? bot : undefined;
	const botId = ready?.id;
	const projectId = ready?.folders[0]?.project;
	const key = botId && projectId ? JSON.stringify([root, botId, projectId, tick]) : "";
	const [data, set] = useState<{ key: string; rows: IsolatedRun[] | null; reason: string }>();
	useEffect(() => {
		if (!key || !botId || !projectId) return;
		const scope = { root, botId, projectId };
		const controller = new AbortController();
		const expire = freshness(interval);
		let timer = 0;
		let expiry = 0;
		async function poll() {
			const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]);
			try {
				const rows = await host.root(
					async (ctx) => (await ctx.get(ProjectNavigation, {})).runs(scope, ctx),
					withAbortSignal(signal, BACKGROUND_CONTEXT),
				);
				signal.throwIfAborted();
				if (controller.signal.aborted) return;
				const list = Array.isArray(rows) ? rows : [];
				set({ key, rows: list, reason: "" });
				window.clearTimeout(expiry);
				expiry = window.setTimeout(() => {
					if (!controller.signal.aborted)
						set((prev) => (prev?.key === key ? { key, rows: null, reason: "刷新超时，已隐藏旧状态" } : prev));
				}, expire);
			} catch {
				if (!controller.signal.aborted) {
					window.clearTimeout(expiry);
					set({ key, rows: null, reason: "无法核对隔离运行，已隐藏旧状态" });
				}
			}
			if (!controller.signal.aborted) timer = window.setTimeout(poll, interval);
		}
		void poll();
		return () => {
			controller.abort();
			window.clearTimeout(timer);
			window.clearTimeout(expiry);
		};
	}, [key, host, interval, root, botId, projectId]);
	const current = data && data.key === key ? data : undefined;
	if (!current || current.rows === undefined) return { status: "loading", rows: [] };
	if (current.rows === null) return { status: "unavailable", rows: [], reason: current.reason };
	return { status: "ready", rows: current.rows };
}

// Opening asks the server to re-read and re-check every click; disabled rows never call it.
export type PickRun = (bot: Contact, run: IsolatedRun) => (binding: string) => void;

export function useIsolatedOpen(root: string, bot?: Contact, prepare?: PickRun) {
	const host = useHost();
	const [outcome, setOutcome] = useState<{ id: string; reason: string }>();
	const [tick, bump] = useState(0);
	async function open(run: IsolatedRun) {
		if (!bot?.folders.length || !run.canOpen) return;
		const finish = prepare?.(bot, run);
		const scope = { root, botId: bot.id, projectId: bot.folders[0].project };
		let reason: string | undefined;
		try {
			const binding = run.binding;
			if (!validBinding(binding)) {
				setOutcome({ id: run.id, reason: "隔离会话标识无效，未打开" });
				bump((value) => value + 1);
				return;
			}
			const value = await host.root(
				async (ctx) => (await ctx.get(ProjectNavigation, {})).openRun({ ...scope, id: run.id, binding }, ctx),
				withAbortSignal(AbortSignal.timeout(10000), BACKGROUND_CONTEXT),
			);
			if (value === true && finish) {
				finish(binding);
				setOutcome(undefined);
				return;
			}
			reason = value === false ? "无法打开：隔离端离线或已失权，登记可能已变更" : "隔离会话标识无效，未打开";
		} catch {
			reason = "无法打开：隔离端离线或已失权";
		}
		setOutcome({ id: run.id, reason });
		bump((value) => value + 1);
	}
	return { open, outcome, tick };
}

export function TaskAccess({ root, task, children }: { root: string; task: Task; children: ReactNode }) {
	const session = roomOf(task);
	const ready = !!(session && task.botId && task.projectId);
	const { value, stale } = useNavigation(
		ready
			? { root, botId: task.botId!, projectId: task.projectId!, session: session!, task: task.id, round: task.round }
			: undefined,
	);
	if (!ready) return <ToneAlert tone="warning">任务会话不可用，请检查项目授权和工作树。</ToneAlert>;
	if (value === undefined) return <ToneSpinner label="正在核对任务会话…" />;
	if (stale) return <ToneAlert tone="warning">任务会话授权已过期，正在重新核对。</ToneAlert>;
	if (value !== true) return <ToneAlert tone="warning">无法核对任务会话，请检查项目授权和工作树。</ToneAlert>;
	return children;
}

// Extension seam for externally registered sessions (multi-instance linked bots). The Pi side
// registers none; an external adapter supplies read-only rows. Opening is offered only when an
// opener that re-checks task/session authorization (same boundary as TaskAccess) is wired.
export type LinkedRow = {
	key: string;
	project: string;
	session?: string;
	name: string;
	status: string;
	at?: number;
};
export type LinkedSource = (bot: Contact) => LinkedRow[];
export const linkedRows: LinkedSource = () => [];
export function linkedFor(bot: Contact, source: LinkedSource = linkedRows) {
	return source(bot).filter((row) => bot.folders.some((f) => f.project === row.project));
}

export function taskRows(tasks: Task[], bot: Contact) {
	if (bot.direct !== bot.id) return [];
	const seen = new Set<string>();
	return tasks.filter((t) => {
		if (!t.usesContact || t.botId !== bot.id || !bot.folders.some((f) => f.project === t.projectId)) return false;
		const d = t.delivery;
		if (d ? d.released || !d.branch : t.state !== "running" || !t.branch || !t.treeId) return false;
		const key = JSON.stringify([t.projectId, d ? t.id : t.treeId]);
		if (seen.has(key)) return false;
		seen.add(key);
		return true;
	});
}

export function roomOf(t: Task) {
	const room = t.delivery?.room;
	if (!t.delivery?.released && (room?.phase === "active" || room?.phase === "resting") && room.session !== t.botId)
		return room.session;
}

export function treeName(t: Task) {
	const issue = t.delivery?.issues[0];
	const brief = (t.brief ?? "").replace(/\s+/gu, " ").trim().slice(0, 18);
	if (issue !== undefined) return brief ? `工作树 #${issue} ${brief}` : `工作树 #${issue}`;
	return brief ? `工作树 ${brief}` : `工作树 ${t.id.slice(0, 6)}`;
}

// Server timestamps only: heartbeat, polls, events, reports and steps. No client polling time.
export function lastActivity(log?: ListenerView["log"]) {
	if (!log) return 0;
	let at = Math.max(log.heartbeat || 0, log.lastPoll || 0);
	for (const e of log.events) at = Math.max(at, e.at || 0);
	for (const job of log.jobs) {
		at = Math.max(at, job.reportedAt || 0);
		for (const step of job.steps) at = Math.max(at, step.at || 0);
	}
	return at;
}

export function treeStatus(t: Task, monitor?: ListenerView) {
	const issue = t.delivery?.issues[0];
	const job =
		issue !== undefined
			? monitor?.log?.jobs.find((j) => j.issue === issue && j.round === t.round && (!j.task || j.task === t.id))
			: undefined;
	if (t.delivery?.room?.phase === "archived") return "待回收";
	if (job?.report === "执行失败") return "异常";
	if (issue !== undefined && monitor?.log?.events.some((e) => e.pending && (e.issue === issue || e.number === issue)))
		return "待决策";
	const stage =
		monitor?.stages?.find((row) => row.task === t.id && row.round === t.round)?.status ??
		(job ? (job.gate ?? job.phase) : undefined);
	if (t.delivery?.automation && stage && stage !== "执行" && stage !== "排队") {
		switch (stage) {
			case "独立审查":
			case "待批准":
				return "待审查";
			case "等 CI":
			case "PR 门禁":
				return stage;
			case "返工":
				return t.state === "running" ? "返工中" : "待返工";
			case "补充证据":
				return "补证中";
			case "受阻":
				return "异常";
			case "已完成":
			case "已合并":
				return "待回收";
			case "已取消":
				return "已取消";
			case "准备发布":
			case "激活":
			case "交付核验":
				return "交付中";
			case "隔离测试":
				return "测试中";
			default:
				return stage;
		}
	}
	switch (t.state) {
		case "running":
			return t.round > 1 ? (t.delivery?.automation ? "返工中" : "补证中") : "开发中";
		case "pending":
			return "回报暂存";
		case "review":
			return t.delivery?.automation ? "待审查" : "待验收";
		case "closed":
			return t.delivery?.merged || t.delivery?.automation ? "待回收" : "已验收";
		case "blocked":
			return "异常";
		case "queued":
			return t.round > 1 ? (t.delivery?.automation ? "待返工" : "待补证") : "排队中";
	}
}

type Line = { key: string; at: number; from: string; body: string; incoming?: boolean; target?: Task };
const clock = new Intl.DateTimeFormat("zh-CN", {
	month: "2-digit",
	day: "2-digit",
	hour: "2-digit",
	minute: "2-digit",
	hour12: false,
});
function activity(log: NonNullable<ListenerView["log"]>, rows: Task[]) {
	const lines: Line[] = [];
	for (const e of log.events) {
		const key = `event${e.seq}`;
		const event = [e.kind, e.number && `#${e.number}`, e.action].filter(Boolean).join(" ");
		lines.push({ key, at: e.at, from: "GitHub", incoming: true, body: event });
		const decision = [e.basis, e.decision && `决策：${e.decision}`, e.result].filter(Boolean).join(" · ");
		if (decision) lines.push({ key: `${key}-decision`, at: e.at, from: "项目监听", body: decision });
	}
	for (const job of log.jobs) {
		const key = `job${job.issue}`;
		const target = rows.find(
			(t) =>
				t.id === job.task &&
				t.delivery?.automation &&
				t.delivery.issues[0] === job.issue &&
				t.round === job.round &&
				roomOf(t),
		);
		const issue = `Issue #${job.issue}`;
		if (job.report)
			lines.push({
				key: `${key}-report`,
				at: job.reportedAt ?? 0,
				incoming: true,
				from: target ? treeName(target) : "执行回报",
				body: `${issue} · 第 ${job.round} 轮 · ${job.report}`,
			});
		for (const [i, step] of job.steps.entries()) {
			if (i === job.steps.length - 1 && step.phase === job.phase) break;
			if (step.phase === job.steps[i + 1]?.phase) continue;
			lines.push({ key: `${key}-${i}`, at: step.at, from: "项目监听", body: `${issue} · ${step.phase}` });
		}
		lines.push({
			key,
			at: job.steps.at(-1)?.at ?? job.reportedAt ?? 0,
			from: "项目监听",
			body: [
				issue,
				job.pr && `PR #${job.pr}`,
				job.review && `独立审查${job.review}`,
				job.checks && `${job.checks} 项检查`,
				job.gate ?? job.phase,
			]
				.filter(Boolean)
				.join(" · "),
			target,
		});
	}
	return lines.sort((a, b) => a.at - b.at);
}

export function ListenerPage({
	monitor,
	rows,
	focusTask,
}: {
	monitor: ListenerView;
	rows: Task[];
	focusTask: (task: Task) => void;
}) {
	const { status, log } = monitor;
	const lines = useMemo(() => (log ? activity(log, rows) : []), [log, rows]);
	const at = lastActivity(log);
	const end = useRef<HTMLDivElement>(null);
	const pinned = useRef(true);
	const last = lines.at(-1)?.key;
	useEffect(() => {
		if (pinned.current && last) end.current?.scrollIntoView({ block: "end" });
	}, [last]);
	const pending = status === "核对中" || status === "不可用" || status === "状态未知";
	return (
		<section
			className={s.feed}
			aria-label="项目监听会话"
			onScroll={({ currentTarget: el }) => {
				pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 64;
			}}
		>
			<div className={s.monitor}>
				<p className={s.monitorTag}>
					<strong data-live={status === "监听中"}>{status}</strong>
					<span>最近活动 {at > 0 ? time(at) : "暂无"}</span>
					<span>GitHub · 只读</span>
				</p>
				{status === "核对中" && <ToneSpinner label="正在核对监听会话…" />}
				{status === "不可用" && <ToneAlert tone="warning">无法核对监听会话，请检查渠道和项目授权。</ToneAlert>}
				{status === "状态未知" && <ToneAlert tone="warning">监听状态暂时无法确认，正在重新核对。</ToneAlert>}
				{!log && !pending && <p className={s.monitorNote}>监听会话尚未启动，暂无活动记录。</p>}
				{log && (log.error || log.failures > 0) && (
					<ToneAlert tone="warning">
						{log.error || "同步异常"}
						{log.failures > 0 && ` · 连续失败 ${log.failures} 次`}
					</ToneAlert>
				)}
				{log && log.pending > 0 && <ToneAlert tone="warning">待决策 {log.pending} 项</ToneAlert>}
				{log && !lines.length && <p className={s.monitorNote}>暂无监听记录</p>}
				{lines.map((line) => (
					<article key={line.key} data-incoming={line.incoming ? "true" : undefined}>
						<div>
							<span>{line.from}</span>
							{line.at > 0 && <time dateTime={new Date(line.at).toISOString()}>{clock.format(line.at)}</time>}
						</div>
						<p>{line.body}</p>
						{line.target && (
							<ToneButton size="sm" variant="ghost" onClick={() => focusTask(line.target!)}>
								{roomOf(line.target) ? `查看${treeName(line.target)} 的会话 →` : `查看${treeName(line.target)}`}
							</ToneButton>
						)}
					</article>
				))}
				<div ref={end} />
			</div>
		</section>
	);
}

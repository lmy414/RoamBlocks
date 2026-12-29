import { useLayoutEffect, useRef } from "react";
import type { Task } from "./contract.ts";
import {
	CircleAlert,
	CircleCheck,
	ClipboardCheck,
	ClipboardList,
	Clock,
	FileText,
	GitBranch,
	Inbox,
	TONE_ICON_SIZES,
	ToneBadge,
	ToneButton,
	ToneCollapsible,
	ToneSpinner,
	ToneTimeline,
	Undo2,
} from "./dist/tone.js";
import s from "./home.module.css";

export function time(at: number) {
	return new Date(at).toLocaleTimeString("zh-CN", {
		hour: "2-digit",
		minute: "2-digit",
	});
}

const statuses = {
	queued: { name: "排队中", tone: "neutral", icon: <Clock /> },
	running: {
		name: "执行中",
		tone: "info",
		icon: <ToneSpinner size="sm" aria-hidden="true" />,
	},
	pending: { name: "回报暂存", tone: "info", icon: <Inbox /> },
	review: { name: "待验收", tone: "warning", icon: <ClipboardCheck /> },
	blocked: { name: "受阻", tone: "destructive", icon: <CircleAlert /> },
	closed: { name: "已验收", tone: "success", icon: <CircleCheck /> },
} as const;

// Ledger events have no per-step success flag. Keep the library's neutral node for unknown events.
function stepIcon(text: string) {
	if (text === "站长交办 · 已排队") return <ClipboardList size={TONE_ICON_SIZES.xs} />;
	if (text.startsWith("读取 ")) return <FileText size={TONE_ICON_SIZES.xs} />;
	if (text === "Pi 已接收本轮") return <Inbox size={TONE_ICON_SIZES.xs} />;
	return undefined;
}

export function Progress({
	task,
	open,
	setOpen,
	review,
	disabled,
	suspended = false,
	scheduleUnknown = false,
}: {
	task: Task;
	open: boolean;
	setOpen: (open: boolean) => void;
	review: (mode: "accept" | "revise") => void;
	disabled: boolean;
	suspended?: boolean;
	scheduleUnknown?: boolean;
}) {
	const card = useRef<HTMLElement>(null);
	useLayoutEffect(() => {
		if (open) card.current?.scrollIntoView({ block: "nearest" });
	}, [open]);
	const status = statuses[task.state];
	const delivery = task.delivery;
	const label =
		delivery && task.state === "closed"
			? delivery.released
				? "已回收"
				: delivery.hold
					? "待处理"
					: delivery.merged
						? "等待回收"
						: "待合并"
			: status.name;
	return (
		<section
			ref={card}
			className={s.task}
			id={`job-${task.id}`}
			data-state={task.state}
			onTransitionEnd={(e) => {
				// Base Collapsible animates the panel after mount. Reveal its last step once it fits.
				if (open && e.propertyName === "grid-template-rows") e.currentTarget.scrollIntoView({ block: "nearest" });
			}}
		>
			<ToneCollapsible
				variant="plain"
				chevronSide="end"
				open={open}
				onOpenChange={setOpen}
				trigger={
					<span className={s.taskHeading}>
						<GitBranch size={TONE_ICON_SIZES.sm} />
						<span>{task.brief}</span>
						<ToneBadge shape="pill" tone={status.tone} size="sm" icon={status.icon}>
							{label}
						</ToneBadge>
						{suspended && (
							<ToneBadge shape="pill" tone="warning" size="sm">
								调度暂缓
							</ToneBadge>
						)}
						{scheduleUnknown && !suspended && (
							<ToneBadge shape="pill" tone="warning" size="sm">
								调度未知
							</ToneBadge>
						)}
					</span>
				}
			>
				<p>
					{task.projectName ?? "RoamBlocks"} · {task.botName ?? `执行者 ${task.worker.slice(0, 6)}`} · 第{" "}
					{task.round} 轮
				</p>
				{task.delivery && (
					<div aria-live="polite">
						<p>
							Issue {task.delivery.issues.map((n) => `#${n}`).join(" · ")}　执行会话{" "}
							{(task.delivery.room?.session ?? task.worker).slice(-8)}
						</p>
						<p>
							{task.delivery.branch ?? "准备独立工作树"} {task.delivery.head?.slice(0, 10)}
						</p>
						<p>
							{task.delivery.hold ??
								(task.delivery.released
									? `PR #${task.delivery.pr} 已合并 · 工作树已回收`
									: task.delivery.merged
										? "已合并 · 等待清理"
										: task.delivery.head
											? task.state === "closed"
												? "验收通过 · 等待 PR 合并"
												: "等待 PR 合并 · 验收后核验"
											: "仅在任务分支修改")}
						</p>
					</div>
				)}
				<p>{task.write ? "本单含补证可改源码" : "本单只读"}</p>
				<ToneTimeline
					aria-label="执行步骤"
					items={task.steps.map((step, i) => ({
						id: `${step.at}-${i}`,
						title: step.text,
						time: time(step.at),
						icon: stepIcon(step.text),
					}))}
				/>
			</ToneCollapsible>
			{!delivery?.automation && (task.state === "review" || task.state === "blocked") && (
				<div className={s.decide}>
					<ToneButton variant="secondary" size="sm" disabled={disabled} onClick={() => review("revise")}>
						<Undo2 />
						退回补证
					</ToneButton>
					{task.state === "review" && (
						<ToneButton size="sm" disabled={disabled} onClick={() => review("accept")}>
							<ClipboardCheck />
							验收
						</ToneButton>
					)}
				</div>
			)}
		</section>
	);
}

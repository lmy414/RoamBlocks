import { formatTime, type MessageData, NO_TIME } from "@earendil-works/pi-roam/v1";
import { useMessages, useMessageText } from "@earendil-works/pi-roam/v1/web";
import type { CommandResultContentProps } from "@earendil-works/pi-roam/v1/web/commands";
import { Component, type ReactNode, useId } from "react";
import { toneClass } from "../shared/index.ts";
import { resultDate } from "./calendar.ts";
import styles from "./commands.module.css";
import { menusPlugin } from "./plugin.ts";

const formats = {
	time: { hour: "2-digit", minute: "2-digit", hourCycle: "h23" },
	date: { month: "short", day: "numeric" },
	year: { year: "numeric", month: "short", day: "numeric" },
} as const;

const clock = (at: number, kind: keyof typeof formats) => formatTime(at, formats[kind]);
export const messages = menusPlugin.messages({
	en: { clock, group: "Commands" },
	"zh-Hans": { clock, group: "命令" },
});

class Boundary extends Component<{ children: ReactNode; fallback: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

function Heading({ title, id }: { title: MessageData; id: string }) {
	const text = useMessageText();
	return (
		<div id={id} className={toneClass("empty-state-title", styles.heading)} data-rb-command-heading="">
			{text(title)}
		</div>
	);
}

function PlainHeading({ title, id }: { title: MessageData; id: string }) {
	const text = useMessageText();
	try {
		return <div id={id}>{text(title)}</div>;
	} catch {
		return <div id={id}>{title.key}</div>;
	}
}

export function ResultGroup({ title, children }: { title: MessageData; children: ReactNode }) {
	const id = useId();
	return (
		// 组属于 Pi 的单个列表。fieldset 会给命令添加表单语义。
		// biome-ignore lint/a11y/useSemanticElements: listbox 的 group 需要显式角色
		<div role="group" aria-labelledby={id} data-command-group="" data-rb-command-group="" className={styles.group}>
			<Boundary fallback={<PlainHeading id={id} title={title} />}>
				<Heading id={id} title={title} />
			</Boundary>
			{children}
		</div>
	);
}

type Stamp = NonNullable<ReturnType<typeof resultDate>>;

function Clock({ stamp }: { stamp: Stamp }) {
	const { t } = useMessages(messages);
	return (
		<time data-rb-command-time={stamp.kind} dateTime={stamp.date.toISOString()} className={styles.time}>
			{t("clock", stamp.date.getTime(), stamp.kind)}
		</time>
	);
}

function ResultCell({ icon, children, stamp }: CommandResultContentProps & { stamp?: Stamp }) {
	return (
		<div className={toneClass("list-cell", styles.result)} data-rb-command-result="">
			{icon != null && icon !== false && icon !== "" && (
				<span aria-hidden="true" className={styles.icon} data-rb-command-icon="">
					<Boundary fallback={null}>{icon}</Boundary>
				</span>
			)}
			<div className={styles.content} data-rb-command-body="">
				{children}
			</div>
			{stamp && <Clock stamp={stamp} />}
		</div>
	);
}

export function ResultContent(props: CommandResultContentProps) {
	const stamp = props.timestamp === NO_TIME ? undefined : resultDate(props.timestamp, new Date());
	return (
		<Boundary
			fallback={
				<div>
					{props.children}
					{stamp && <time dateTime={stamp.date.toISOString()}>{stamp.date.toISOString()}</time>}
				</div>
			}
		>
			<ResultCell {...props} stamp={stamp} />
		</Boundary>
	);
}

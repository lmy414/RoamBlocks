import { Message } from "@earendil-works/elanor-react";
import { defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import {
	Components,
	componentOf,
	DownloadIcon,
	pageHold,
	ReplyIcon,
	ShapesIcon,
	SmartToyIcon,
	useMessages,
} from "@earendil-works/pi-roam/v1/web";
import {
	AnswerFoot,
	type AnswerFootProps,
	SenderLine,
	type SenderLineProps,
	useOpenConversation,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { Component, type ReactNode } from "react";
import { ToneBadge, ToneButton, ToneScope } from "../shared/index.ts";
import { CopyIcon, canCopy, messages, useActions } from "./actions.tsx";
import styles from "./conversation.module.css";
import { canDownload, downloadText, keepFocus } from "./download.ts";
import { ReadingBlocks } from "./reading-blocks.tsx";
import stylesSender from "./sender.module.css";
import { TurnNavigation } from "./turn-navigation.tsx";

class ReadingBoundary extends Component<{ children: ReactNode; fallback?: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

function ReadingStyle() {
	return (
		<>
			<ToneScope className={styles.enabled} data-rb-reading="" hidden />
			<ReadingBlocks />
		</>
	);
}

export function ReadingHold() {
	return (
		<ReadingBoundary>
			<ReadingStyle />
			<ReadingBoundary>
				<TurnNavigation />
			</ReadingBoundary>
		</ReadingBoundary>
	);
}

function AnswerActions({ answer, arrived, copy, quote, time }: AnswerFootProps) {
	const { button, label, t } = useActions();
	const { markdown } = answer;
	return (
		<ToneScope
			className={styles.foot}
			data-transcript-answer-foot=""
			data-rb-answer-foot=""
			data-arrived={arrived ? "" : undefined}
		>
			<div className={styles.actions}>
				{canCopy() ? button("copy", t("copy"), <CopyIcon />, () => navigator.clipboard.writeText(markdown)) : copy}
				{quote && button("quote", t("quote"), <ReplyIcon aria-hidden />, quote)}
				{markdown.trim() &&
					canDownload() &&
					button("download", t("download"), <DownloadIcon aria-hidden />, () =>
						downloadText(markdown, "answer.md", "text/markdown"),
					)}
				<output aria-live="polite">{label}</output>
			</div>
			{time && <time dateTime={time.dateTime}>{time.label}</time>}
		</ToneScope>
	);
}

function ReadingFoot(props: AnswerFootProps) {
	return (
		<ReadingBoundary key={props.answer.key} fallback={<props.BuiltIn {...props} />}>
			<AnswerActions {...props} />
		</ReadingBoundary>
	);
}

function Sender({ sender }: SenderLineProps) {
	const { t } = useMessages(messages);
	const open = useOpenConversation();
	const name =
		sender.kind === "agent"
			? sender.title?.trim() || t("agent")
			: sender.name?.trim() || (sender.kind === "person" ? t("someone") : t(sender.kind));
	const outcome = sender.kind === "subagent" ? sender.outcome : undefined;
	const status = outcome ? t(outcome) : undefined;
	const words = status ? `${name} · ${status}` : name;
	const action =
		sender.kind === "subagent" && open
			? {
					"data-transcript-sender-open": sender.conversation,
					"aria-label": t("openSubagent", words),
					onPointerDown: keepFocus,
					onMouseDown: keepFocus,
					onClick: () => open(sender.conversation),
				}
			: undefined;
	const icon =
		sender.kind === "plugin" ? (
			<ShapesIcon aria-hidden />
		) : sender.kind === "subagent" || sender.kind === "agent" ? (
			<SmartToyIcon aria-label={name === t("agent") ? undefined : t("agent")} />
		) : null;
	const line = (
		<>
			{icon}
			<span className={stylesSender.name}>{name}</span>
			{outcome && (
				<ToneBadge data-rb-sender-outcome={outcome} className={stylesSender.status}>
					{status}
				</ToneBadge>
			)}
		</>
	);
	return (
		<ReadingBoundary
			fallback={
				<Message.Sender data-transcript-sender={sender.kind}>
					{action ? (
						<button type="button" {...action}>
							{words}
						</button>
					) : (
						words
					)}
				</Message.Sender>
			}
		>
			<Message.Sender
				className={stylesSender.sender}
				data-transcript-sender={sender.kind}
				data-rb-sender=""
				title={words}
			>
				{action ? (
					<ToneButton variant="ghost" size="sm" {...action}>
						{line}
					</ToneButton>
				) : (
					line
				)}
			</Message.Sender>
		</ReadingBoundary>
	);
}

export default defineFacet((_, self) => {
	self.contribute(Translations, messages.translations);
	pageHold(self, ReadingHold);
	self.contribute(Components, [
		componentOf(AnswerFoot, ReadingFoot, { replaces: true }),
		componentOf(SenderLine, Sender, { replaces: true }),
	]);
});

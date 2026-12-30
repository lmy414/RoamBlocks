import { CheckIcon, ErrorIcon, useMessages } from "@earendil-works/pi-roam/v1/web";
import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { ToneButton } from "../shared/index.ts";
import { keepFocus } from "./download.ts";
import { conversationPlugin } from "./plugin.ts";

export const messages = conversationPlugin.messages({
	en: {
		copy: "Copy answer",
		quote: "Quote",
		download: "Download Markdown",
		downloadCode: "Download code as text",
		copyTable: "Copy table",
		downloadTable: "Download table as CSV",
		tableTools: "Table actions",
		turns: "Loaded turns",
		turn: (index: number) => `Loaded turn ${index}`,
		previous: "Previous prompt",
		someone: "Someone",
		agent: "Agent",
		plugin: "Plugin",
		subagent: "Subagent",
		answered: "answered",
		failed: "failed",
		stopped: "stopped",
		openSubagent: (name: string) => `Open ${name}`,
		copied: "Copied",
		downloaded: "Download requested",
		copyFailed: "Could not copy. Try again",
		downloadFailed: "Download failed. Try again",
		quoteFailed: "Could not quote. Try again",
	},
	"zh-Hans": {
		copy: "复制回答",
		quote: "引用",
		download: "下载 Markdown",
		downloadCode: "下载代码文本",
		copyTable: "复制表格",
		downloadTable: "下载表格 CSV",
		tableTools: "表格操作",
		turns: "已加载的对话轮次",
		turn: (index: number) => `已加载的第 ${index} 轮`,
		previous: "上一提问",
		someone: "某人",
		agent: "代理",
		plugin: "插件",
		subagent: "子代理",
		answered: "已回答",
		failed: "失败",
		stopped: "已停止",
		openSubagent: (name: string) => `打开 ${name} 的会话`,
		copied: "已复制",
		downloaded: "已请求下载",
		copyFailed: "复制失败，重试",
		downloadFailed: "下载失败，重试",
		quoteFailed: "引用失败，重试",
	},
});

export function canCopy() {
	return globalThis.isSecureContext === true && typeof navigator.clipboard?.writeText === "function";
}

export function CopyIcon() {
	return (
		<svg aria-hidden="true" viewBox="0 0 16 16" fill="none" stroke="currentColor">
			<rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
			<path d="M10 4V3a1 1 0 0 0-1-1H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h1" />
		</svg>
	);
}

type Operation = "copy" | "quote" | "download";

export function useActions() {
	const { t } = useMessages(messages);
	const [feedback, setFeedback] = useState<{ operation: Operation; error: boolean }>();
	const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
	const request = useRef(0);
	useLayoutEffect(
		() => () => {
			request.current++;
			clearTimeout(timer.current);
		},
		[],
	);

	async function run(operation: Operation, action: () => void | Promise<void>) {
		const id = ++request.current;
		clearTimeout(timer.current);
		setFeedback(undefined);
		let error = false;
		try {
			await action();
		} catch {
			error = true;
		}
		if (request.current !== id || (!error && operation === "quote")) return;
		setFeedback({ operation, error });
		if (!error) timer.current = setTimeout(() => setFeedback(undefined), 2000);
	}

	const label = feedback?.error
		? t(`${feedback.operation}Failed`)
		: feedback?.operation === "copy"
			? t("copied")
			: feedback
				? t("downloaded")
				: "";

	function button(operation: Operation, name: string, icon: ReactNode, action: () => void | Promise<void>) {
		const active = feedback?.operation === operation;
		const failed = active && feedback.error;
		const state = failed ? "error" : active ? "copied" : "idle";
		return (
			<ToneButton
				variant="ghost"
				size="sm"
				title={active ? label : name}
				aria-label={failed ? label : name}
				data-copy-state={operation === "copy" ? state : undefined}
				data-transcript-quote={operation === "quote" ? "" : undefined}
				data-rb-download={operation === "download" ? "" : undefined}
				onPointerDown={keepFocus}
				onMouseDown={keepFocus}
				onClick={() => run(operation, action)}
			>
				{failed ? <ErrorIcon aria-hidden /> : active && operation === "copy" ? <CheckIcon aria-hidden /> : icon}
			</ToneButton>
		);
	}

	return { button, label, t };
}

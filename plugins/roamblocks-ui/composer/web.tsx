import { defineFacet, Translations } from "@earendil-works/pi-roam/v1";
import { FolderIcon, useMessages, useNarrowViewport, useRegistry } from "@earendil-works/pi-roam/v1/web";
import { type SessionTabs, useSessionTabs } from "@earendil-works/pi-roam/v1/web/coding";
import {
	type ComposerButtonProps,
	ComposerParts,
	composerPart,
	SessionParts,
} from "@earendil-works/pi-roam/v1/web/transcript";
import { Component, type ReactNode, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { ToneButton, ToneScope, toneClass } from "../shared/index.ts";
import styles from "./composer.module.css";
import { bindControls, bindSuggestions } from "./native.ts";
import { composerPlugin } from "./plugin.ts";
import { useNativeTools } from "./toolbar.tsx";

const messages = composerPlugin.messages({
	en: {
		tools: "Writing shortcuts",
		mention: "Mention someone or something",
		command: "Type / at the start of a message for commands",
		files: "Open files",
	},
	"zh-Hans": {
		tools: "写作快捷操作",
		mention: "提及人物或对象",
		command: "在消息开头输入 / 选择命令",
		files: "打开文件面板",
	},
});

class ToolbarBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? null : this.props.children;
	}
}

function watchPointer(update: () => void) {
	const pointer = matchMedia("(pointer: fine)");
	pointer.addEventListener("change", update);
	return () => pointer.removeEventListener("change", update);
}

function useDesktopToolbar() {
	const narrow = useNarrowViewport();
	const fine = useSyncExternalStore(watchPointer, () => matchMedia("(pointer: fine)").matches);
	return fine && !narrow;
}

const filesPart = "pi.files.pane";

// 打开的单标签面板会从新增菜单移除，切回已有标签时保留原目录和滚动位置。
export function fileAction(tabs: SessionTabs) {
	const current = tabs.views.find(({ kind, pane }) => kind === "part" && pane === `side:${filesPart}`);
	if (current) return () => tabs.show(current.pane);
	if (tabs.entries.some(({ part }) => part === filesPart)) {
		return () => tabs.open({ kind: "part", part: filesPart });
	}
	return undefined;
}

function Shortcuts({ insert, focus, where }: ComposerButtonProps) {
	const { t } = useMessages(messages);
	const parts = useRegistry(ComposerParts);
	const panels = useRegistry(SessionParts);
	const tabs = useSessionTabs();
	const desktop = useDesktopToolbar();
	const group = useRef<HTMLDivElement>(null);
	const [failed, setFailed] = useState(false);
	const active = desktop && Boolean(parts) && !failed;
	const tools = useNativeTools(group, active);
	useLayoutEffect(() => {
		const panel = group.current?.closest<HTMLElement>("[data-composer]");
		if (!panel || !active) return;
		const button = toneClass("btn", styles.native);
		// Pi 用三个 span 渲染上下文读数。只绑定轨道和填充，百分比及告警由原生 Meter 管理。
		const track =
			':scope > [data-composer-footer] [data-figure="context"] > [role="meter"][data-semantic] > span:not([role])';
		const failed = () => setFailed(true);
		const release = bindControls(
			panel,
			new Map([
				[
					":scope > [data-composer-field] :is([data-composer-attach], [data-composer-chat-mode], [data-composer-send], [data-composer-stop])",
					button,
				],
				[
					":scope > [data-composer-footer] :is([data-providers-model-trigger], [data-providers-thinking])",
					toneClass("select-trigger", styles.select),
				],
				[
					":scope > [data-composer-footer] :is([data-sessions-location], [data-sessions-where], [data-figure])",
					button,
				],
				[track, toneClass("meter", styles.track)],
				[`${track} > span`, toneClass("meter-bar", styles.indicator)],
			]),
			failed,
		);
		const editor = panel.querySelector<HTMLElement>(":scope > [data-composer-field] [data-message]");
		if (!editor) return release;
		try {
			const close = bindSuggestions(
				editor,
				new Map([
					["[data-suggestions]", toneClass("menu-content", styles.popup)],
					['[role="option"][data-suggestion]', toneClass("menu-item", styles.option)],
					["[data-suggestion-enter] > kbd", toneClass("kbd", styles.key)],
				]),
				failed,
			);
			return () => {
				close();
				release();
			};
		} catch (error) {
			release();
			throw error;
		}
	}, [active]);
	if (!parts || !active) return null;
	const entries = [...parts.values()];
	const mention = entries.some(
		({ value }) =>
			value.slot === "suggestions" && value.trigger.character === "@" && value.completes.kind === "mentions",
	);
	const command = entries.some(
		({ value }) =>
			value.slot === "suggestions" &&
			value.trigger.character === "/" &&
			value.trigger.position === "start" &&
			value.completes.kind === "text" &&
			(where.session !== undefined || value.part !== "pi.transcript.commands"),
	);
	const hasFiles = panels?.some(
		(entry) => entry.slot === "side" && entry.part === filesPart && entry.opens === "menu" && entry.tabs === "one",
	);
	const files = where.session !== undefined && tabs && hasFiles ? fileAction(tabs) : undefined;

	// 两个锚点在编辑器内没有可见控件。其他扩展保留独立的原生工具行。
	const singleRow = entries.every(
		({ value }) =>
			value.slot !== "footer" &&
			(value.slot !== "controls" ||
				value.part === composerPlugin.id("mention") ||
				value.part === "dev.roamblocks.dock.rail" ||
				value.part === "dev.roamblocks.frame.title"),
	);

	function add(value: string) {
		const field = group.current?.closest("[data-composer-field]");
		const editor = field?.querySelector("[data-message]");
		if (!editor || editor.matches("[data-disabled], [data-readonly], [data-composing]")) return;
		if (value === "/" && !editor.hasAttribute("data-empty")) return;
		insert(value);
		focus();
	}

	return (
		<ToneScope
			ref={group}
			role="group"
			aria-label={t("tools")}
			className={styles.shortcut}
			data-rb-single-row={singleRow ? "" : undefined}
		>
			{tools}
			{mention && (
				<ToneButton
					aria-label={t("mention")}
					title={t("mention")}
					className={styles.mention}
					size="sm"
					variant="ghost"
					onClick={() => add(" @")}
				>
					@
				</ToneButton>
			)}
			{files && (
				<ToneButton
					aria-label={t("files")}
					title={t("files")}
					className={styles.files}
					size="sm"
					variant="ghost"
					onClick={files}
				>
					<FolderIcon />
				</ToneButton>
			)}
			{command && (
				<ToneButton
					aria-label={t("command")}
					title={t("command")}
					className={styles.command}
					size="sm"
					variant="ghost"
					onClick={() => add("/")}
				>
					/
				</ToneButton>
			)}
		</ToneScope>
	);
}

function Shortcut(props: ComposerButtonProps) {
	return (
		<ToolbarBoundary>
			<Shortcuts {...props} />
		</ToolbarBoundary>
	);
}

export default defineFacet((_host, self) => {
	self.contribute(Translations, messages.translations);
	composerPart(self, { slot: "controls", part: composerPlugin.id("mention"), component: Shortcut });
});

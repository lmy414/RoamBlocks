import {
	CheckIcon,
	ExpandMoreIcon,
	Popover,
	useMessages,
	useNarrowViewport,
	usePopup,
} from "@earendil-works/pi-roam/v1/web";
import { type ConversationPickerProps, type PaneConversations, usePaneConversations } from "@earendil-works/pi-roam/v1/web/sessions";
import { Component, type KeyboardEvent, type ReactNode, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { toneClass } from "../shared/index.ts";
import { conversationOptions, type Key, type Option, pickConversation } from "./conversation-options.ts";
import styles from "./conversation-picker.module.css";
import { nextIndex } from "./lookup.ts";
import { panelsPlugin } from "./plugin.ts";

const messages = panelsPlugin.messages({
	en: { conversation: "Conversation", main: "Main conversation" },
	"zh-Hans": { conversation: "会话", main: "主会话" },
});

class Guard extends Component<{ children: ReactNode; fallback: ReactNode }, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return this.state.failed ? this.props.fallback : this.props.children;
	}
}

type Choice = {
	readonly label: string;
	readonly options: readonly Option[];
	readonly value: Key;
	readonly onPick: ConversationPickerProps["onPick"];
};

// 公开的 web API 没有 Dropdown。触控与绘制失败时用原生下拉承接同一组动作。
function NativeChoice({ label, options, value, onPick }: Choice) {
	return (
		<select
			aria-label={label}
			className={styles.native}
			data-pane-conversation={value}
			data-rb-pane-picker="native"
			value={value}
			onChange={(event) => pickConversation(options, value, event.currentTarget.value, onPick)}
		>
			{options.map((option) => (
				<option key={option.value} value={option.value} data-pane-conversation-item={option.value}>
					{option.label}
				</option>
			))}
		</select>
	);
}

function DesktopChoice({ label, options, value, onPick }: Choice) {
	const popup = usePopup();
	const trigger = useRef<HTMLButtonElement>(null);
	const list = useRef<HTMLDivElement>(null);
	const selected = options.find((option) => option.value === value);
	const [focused, setFocused] = useState(value);
	const current = options.find((option) => option.value === focused) ?? selected;

	useLayoutEffect(() => {
		if (!popup.open) return;
		const item = list.current?.querySelector<HTMLElement>('[tabindex="0"]');
		item?.focus({ preventScroll: true });
		item?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
	}, [popup.open, current?.value]);

	function close() {
		popup.onOpenChange(false);
		trigger.current?.focus({ preventScroll: true });
	}

	function choose(next: Key) {
		close();
		pickConversation(options, value, next, onPick);
	}

	function move(event: KeyboardEvent, at: number) {
		if (event.nativeEvent.isComposing) return;
		const key = event.key;
		if (!["ArrowDown", "ArrowUp", "Home", "End", "Enter", " ", "Escape"].includes(key)) return;
		event.preventDefault();
		event.stopPropagation();
		if (key === "Escape") return close();
		if (key === "Enter" || key === " ") return choose(options[at].value);
		const next = key === "Home" ? 0 : key === "End" ? options.length - 1 : nextIndex(at, key === "ArrowDown" ? 1 : -1, options.length);
		setFocused(options[next].value);
	}

	return (
		<Popover.Root popup={popup}>
			<Popover.Trigger
				ref={trigger}
				type="button"
				aria-label={label}
				data-pane-conversation={value}
				data-rb-pane-picker="tone"
				className={toneClass("select-trigger", styles.trigger)}
				onKeyDown={(event) => {
					if (event.nativeEvent.isComposing || !["ArrowDown", "ArrowUp"].includes(event.key)) return;
					event.preventDefault();
					event.stopPropagation();
					setFocused(value);
					popup.onOpenChange(true);
				}}
				onClick={() => setFocused(value)}
			>
				<span title={selected?.label} dir="auto">{selected?.label}</span>
				<ExpandMoreIcon aria-hidden />
			</Popover.Trigger>
			<Popover.Portal>
				<Popover.Positioner align="start" sideOffset={4}>
					<Popover.Popup
						className={toneClass("select-content", styles.popup)}
						data-rb-pane-popup=""
						aria-label={label}
						finalFocus={trigger}
					>
						<div className={toneClass("scroll-area", styles.list)} ref={list} role="listbox" aria-label={label}>
							{options.map((option, index) => (
								<div
									key={option.value}
									className={toneClass("select-item", styles.item)}
									data-pane-conversation-item={option.value}
									role="option"
									aria-selected={option.value === value}
									tabIndex={option.value === current?.value ? 0 : -1}
									onFocus={() => setFocused(option.value)}
									onClick={() => choose(option.value)}
									onKeyDown={(event) => move(event, index)}
								>
									<span dir="auto" title={option.label}>{option.label}</span>
									{option.value === value && <CheckIcon aria-hidden />}
								</div>
							))}
						</div>
					</Popover.Popup>
				</Popover.Positioner>
			</Popover.Portal>
		</Popover.Root>
	);
}

function watchPointer(update: () => void) {
	const query = matchMedia("(pointer: fine)");
	query.addEventListener("change", update);
	return () => query.removeEventListener("change", update);
}

function ResponsiveChoice(props: Choice) {
	const narrow = useNarrowViewport();
	const fine = useSyncExternalStore(watchPointer, () => matchMedia("(pointer: fine)").matches);
	return narrow || !fine ? <NativeChoice {...props} /> : <DesktopChoice {...props} />;
}

export function PickerView({ listed, value, onPick }: ConversationPickerProps & { listed: PaneConversations }) {
	const { t } = useMessages(messages);
	const options = conversationOptions(listed, value, t("main"));
	if (!options.length) return null;
	const props = { value, options, onPick, label: t("conversation") };
	return (
		<Guard fallback={<NativeChoice {...props} />}>
			<ResponsiveChoice {...props} />
		</Guard>
	);
}

function LivePicker(props: ConversationPickerProps) {
	const listed = usePaneConversations(props.session);
	return <PickerView {...props} listed={listed} />;
}

export function PanelConversationPicker(props: ConversationPickerProps) {
	return (
		<Guard key={props.session} fallback={null}>
			<LivePicker {...props} />
		</Guard>
	);
}

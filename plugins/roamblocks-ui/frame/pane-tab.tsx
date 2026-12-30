import { IconButton, Tabs } from "@earendil-works/elanor-react";
import { CloseIcon, ContextMenu, useMessages, usePopup } from "@earendil-works/pi-roam/v1/web";
import type { PaneTabProps } from "@earendil-works/pi-roam/v1/web/layout";
import { Component } from "react";
import { ToneButton, toneClass } from "../shared/index.ts";
import styles from "./frame.module.css";
import { framePlugin } from "./plugin.ts";
import { closeActions, closeTargets } from "./tab-actions.ts";

export const tabMessages = framePlugin.messages({
	en: {
		close: (title: string) => `Close ${title}`,
		closeTab: "Close",
		closeOthers: "Close others",
		closeRight: "Close to the right",
		closeAll: "Close all",
		unseen: "New",
		loaded: (count: number) => `${count} ${count === 1 ? "message" : "messages"} loaded`,
	},
	"zh-Hans": {
		close: (title: string) => `关闭 ${title}`,
		closeTab: "关闭",
		closeOthers: "关闭其他标签",
		closeRight: "关闭右侧标签",
		closeAll: "关闭全部标签",
		unseen: "未读",
		loaded: (count: number) => `已加载 ${count} 条消息`,
	},
});

// PaneTab 没有 BuiltIn。每个标签单独降级，保留同一组原生动作和键盘上下文。
export class FrameTab extends Component<PaneTabProps, { failed: boolean }> {
	state = { failed: false };

	static getDerivedStateFromError() {
		return { failed: true };
	}

	render() {
		return <TabSurface {...this.props} fallback={this.state.failed} />;
	}
}

export function PlainTab(props: PaneTabProps) {
	return <TabSurface {...props} fallback />;
}

function TabSurface({ tab, tabs, actions, fallback }: PaneTabProps & { fallback: boolean }) {
	const { t } = useMessages(tabMessages);
	const popup = usePopup();
	const { pane, title, icon: Icon, closable, pending, active, unseen } = tab;
	const close = () => actions.close([pane]);
	const closeProps = { "data-pane-close": pane, "aria-label": t("close", title), onClick: close };
	return (
		<ContextMenu.Root popup={popup}>
			<ContextMenu.Trigger
				render={
					<span
						{...tab.mark}
						className={styles.cell}
						data-rb-frame-tab={fallback ? "fallback" : "tone"}
						data-active={active ? "" : undefined}
						data-pane-pending={pending ? "" : undefined}
					/>
				}
			>
				<Tabs.Tab
					value={pane}
					className={fallback ? styles.plainTab : toneClass("tabs-trigger", styles.tab)}
					onClick={() => actions.show(pane)}
					onPointerDown={(event) => actions.drag(pane, event)}
					onDoubleClick={() => {
						if (pending) actions.keep(pane);
					}}
					onAuxClick={(event) => {
						if (event.button === 1 && closable) close();
					}}
				>
					{Icon && !fallback && (
						<span className={styles.tabIcon} aria-hidden="true">
							<Icon />
						</span>
					)}
					<span data-pane-title="">{title}</span>
					{unseen && <span className={styles.unseenLabel}>, {t("unseen")}</span>}
				</Tabs.Tab>
				{(closable || unseen) && (
					<span className={styles.trail}>
						{unseen && <span data-pane-unseen={pane} className={styles.dot} aria-hidden="true" />}
						{closable &&
							(fallback ? (
								<IconButton {...closeProps} density="compact" className={styles.close}>
									<CloseIcon aria-hidden="true" />
								</IconButton>
							) : (
								<ToneButton {...closeProps} variant="ghost" size="sm" className={styles.close}>
									<CloseIcon aria-hidden="true" />
								</ToneButton>
							))}
					</span>
				)}
			</ContextMenu.Trigger>
			<ContextMenu.Portal>
				<ContextMenu.Positioner>
					<ContextMenu.Popup
						data-pane-menu={pane}
						className={fallback ? undefined : toneClass("menu-content", styles.menu)}
					>
						{closeActions(tabs, pane).map(({ action, disabled }) => (
							<ContextMenu.Item
								key={action}
								className={fallback ? undefined : toneClass("menu-item", styles.item)}
								disabled={disabled}
								onClick={() => {
									const targets = closeTargets(tabs, pane, action);
									if (targets.length) actions.close(targets);
								}}
							>
								{t(action)}
							</ContextMenu.Item>
						))}
					</ContextMenu.Popup>
				</ContextMenu.Positioner>
			</ContextMenu.Portal>
		</ContextMenu.Root>
	);
}

# Orca 桌面桥 · Bot 与分享

[按功能查](../README.md) · [按接口查](../接口目录.md) · [接入说明](../接入说明.md)

本页列出 43 个 `window.api` 成员。声明摘要省略注释，完整类型以源码为准。可选标记取自成员声明。前端引用只供定位，接入前还要核对宿主是否提供该成员。

## `window.api.ownership.answerTabSpot`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L50) · 函数（可选） · `(seq: number, spot: TabWorkspaceSpot | null) => void`

## `window.api.ownership.consumePendingBotOpen`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L78) · 函数（可选） · `() => Promise<BotOpenRequest | null>`

## `window.api.ownership.dropTarget`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L42) · 函数（可选） · `(screenX: number, screenY: number) => Promise<string | null>`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/tab-group/drag/use-tab-window-drag.ts#L127)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sidebar/SidebarBotsSectionContent.tsx#L126)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/sidebar/worktree-list/drag/pointer-flush.ts#L107)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/sidebar/worktree-list/rows/SectionHeader.tsx#L70)

## `window.api.ownership.floatingRow.onEvent`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L55) · 函数 · `(callback: (event: FloatingRowEvent) => void) => () => void`

## `window.api.ownership.floatingRow.send`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L54) · 函数 · `(message: FloatingRowMessage) => void`

## `window.api.ownership.get`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L41) · 函数 · `() => Promise<WindowOwnershipSnapshot>`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bots/connectors/connector-page-browser-open.ts#L84)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/claim-created-in-window.ts#L21)

## `window.api.ownership.launchAgent`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L80) · 函数 · `(request: OwnershipAgentLaunchRequest) => Promise<OwnershipAgentLaunchResult>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/window-ownership/window-ownership-created-elsewhere-toast.ts#L257)

## `window.api.ownership.listNotesSendTargets`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L83) · 函数（可选） · `( workspace: WindowWorkspaceRef ) => Promise<readonly CrossWindowNotesSendTarget[]>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/editor/review-note-delivery/use-notes-send-targets.ts#L158)

## `window.api.ownership.listOtherWindowTabs`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L59) · 函数（可选） · `( alsoIn?: readonly WindowWorkspaceRef[] ) => Promise<readonly OtherWindowTabOverview[]>`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/tab-bar/recent-switcher/RecentTabSwitcher.tsx#L205)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/worktree-jump/tabs/use-other-window-tabs-overview.ts#L35)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/sidebar/workspace-actions/deletion/other-window-unsaved-files.ts#L32)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/right-sidebar/source-control/commit/save-editors-in-other-windows.ts#L33)

## `window.api.ownership.onBotOpen`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L77) · 函数（可选） · `(callback: (request: BotOpenRequest) => void) => () => void`

## `window.api.ownership.onChanged`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L62) · 函数 · `(callback: (snapshot: WindowOwnershipSnapshot) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/workspace-layout/server/prune-orphaned-desktop-only-tabs.ts#L59)

## `window.api.ownership.onCreatedElsewhere`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L65) · 函数 · `(callback: (notice: OwnershipCreatedElsewhereNotice) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/window-ownership/window-ownership-created-elsewhere-toast.ts#L297)

## `window.api.ownership.onDropHighlightChanged`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L57) · 函数（可选） · `(callback: (state: WindowDropHighlight | null) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/app-shell/chrome/WindowDropHighlightOverlay.tsx#L60)

## `window.api.ownership.onHeldInputSettled`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L100) · 函数（可选） · `(callback: (notice: OwnershipHeldInputSettledNotice) => void) => () => void`

## `window.api.ownership.onLaunchAgent`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L81) · 函数 · `(callback: (request: OwnershipAgentLaunchRequest) => void) => () => void`

## `window.api.ownership.onMoved`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L63) · 函数 · `(callback: (notice: OwnershipMovedNotice) => void) => () => void`

## `window.api.ownership.onMoveFailed`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L64) · 函数 · `(callback: (notice: OwnershipMoveFailedNotice) => void) => () => void`

## `window.api.ownership.onMoveRemoteFolderToNewWindow`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L79) · 函数（可选） · `(callback: (ref: WindowWorkspaceRef) => void) => () => void`

## `window.api.ownership.onNotesSendTargetsRequest`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L86) · 函数（可选） · `( callback: (query: OwnershipNotesSendTargetsQuery) => void ) => () => void`

## `window.api.ownership.onRelease`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L98) · 函数 · `(callback: (request: OwnershipReleaseRequest) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/terminal-pane/input/paste/early-paste-starting-shell.ts#L138)

## `window.api.ownership.onReleaseAborted`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L99) · 函数 · `(callback: (payload: { transferId: string }) => void) => () => void`

## `window.api.ownership.onSendNotesSettled`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L97) · 函数（可选） · `(callback: (notice: OwnershipSendNotesSettledNotice) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/editor/review-note-delivery/review-notes-send-delivery.ts#L13)

## `window.api.ownership.onSendNotesToAgentRequest`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L93) · 函数（可选） · `( callback: (request: OwnershipSendNotesToAgentRequest) => void ) => () => void`

## `window.api.ownership.onTabSpotAsked`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L49) · 函数（可选） · `(callback: (question: TabSpotQuestion | null) => void) => () => void`

## `window.api.ownership.openBot`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L76) · 函数（可选） · `(request: BotOpenRequest) => Promise<{ ok: boolean }>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/route-bot-open.ts#L62)

## `window.api.ownership.replyLaunchAgentResult`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L82) · 函数 · `(ack: OwnershipAgentLaunchAck) => void`

## `window.api.ownership.replyNotesSendTargets`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L89) · 函数（可选） · `(reply: OwnershipNotesSendTargetsReply) => void`

## `window.api.ownership.replyReleased`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L101) · 函数 · `(response: OwnershipReleaseResponse) => void`

## `window.api.ownership.replySendNotesToAgent`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L96) · 函数（可选） · `(reply: OwnershipSendNotesToAgentReply) => void`

## `window.api.ownership.select`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L66) · 函数 · `( workspace: WindowWorkspaceRef, options?: { focus?: boolean tabId?: string portUrl?: string revealFolderPath?: string providesInitialSurface?: boolean } ) => Promise<{ ok: boolean }>`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/tab-bar/recent-switcher/RecentTabSwitcher.tsx#L87)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/sidebar/workspace-actions/context-menu/WorktreeWindowMenuItems.tsx#L78)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/open-orchestration-worker.ts#L63)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/route-bot-open.ts#L139)

## `window.api.ownership.sendNotesToAgent`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L90) · 函数（可选） · `( request: OwnershipSendNotesToAgentInput ) => Promise<OwnershipSendNotesToAgentResult>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/editor/review-note-delivery/ReviewNotesSendMenuContent.tsx#L156)

## `window.api.ownership.tabSpot`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L44) · 函数（可选） · `( screenX: number, screenY: number, tab: WindowDropTab ) => Promise<TabWorkspaceSpot | null>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/tab-group/drag/tab-window-drop.ts#L119)

## `window.api.ownership.updateDropHighlight`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L51) · 函数（可选） · `(request: WindowDropHighlightRequest | null) => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/window-drop.ts#L127)

## `window.api.ownership.windowKey`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L39) · 属性或类型 · `string`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/window-ownership-identity.ts#L7)

## `window.api.ownership.windowKind`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/window-ui/ownership-api.ts#L40) · 属性或类型 · `PreloadWindowKind`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/ownership/window-ownership-identity.ts#L12)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/workspace/sidebar-visibility/visible-worktree-options-from-state.ts#L29)

## `window.api.sharedBotHosts.accept`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L10) · 函数 · `(args: { shareId: string }) => Promise<boolean>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/use-shared-bot-request-answer.ts#L16)

## `window.api.sharedBotHosts.decline`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L12) · 函数 · `(args: { shareId: string }) => Promise<boolean>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/use-shared-bot-request-answer.ts#L16)

## `window.api.sharedBotHosts.dialHeldNow`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L14) · 函数（可选） · `(args: { environmentId: string }) => Promise<void>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/hosts/shared-bot-hosts/shared-bot-host-catalog.ts#L192)

## `window.api.sharedBotHosts.list`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L5) · 函数 · `() => Promise<SharedBotHostsState>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/app-shell/session-restore/startup-runtime-session-hosts.ts#L21)

## `window.api.sharedBotHosts.onChanged`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L6) · 函数 · `(callback: (state: SharedBotHostsState) => void) => () => void`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/hosts/shared-bot-hosts/shared-bot-host-catalog.ts#L100)

## `window.api.sharedBotHosts.removeEnded`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L18) · 函数（可选） · `(args: { environmentId: string }) => Promise<boolean>`

[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sidebar/rows/BotRowContextMenu.tsx#L178)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/host-access/use-native-chat-host-outage-notice.ts#L85)

## `window.api.sharedBotHosts.sendAgain`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L8) · 函数 · `(args: { environmentId: string, clientMessageId: string }) => Promise<boolean>`

## `window.api.sharedBotHosts.setSidebarOrder`

[声明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/preload/api/shared-bot-hosts-api.ts#L16) · 函数（可选） · `(args: { environmentId: string, sidebarOrder: number }) => Promise<boolean>`

[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/hosts/shared-bot-hosts/shared-bot-host-catalog.ts#L369)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

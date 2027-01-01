# Orca RPC · Bot 与分享

[按功能查](../README.md) · [按接口查](../接口目录.md) · [接入说明](../接入说明.md)

本页列出 238 项。参数和返回值为类型摘要。权限与调用方取自上游声明。当前授权、业务判断和具体返回值要查处理器。前端引用只是同名字符串所在位置。

## `bots.access.decide`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L330) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotAccessDecide`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L268)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L140)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/access/bots-access.ts#L28)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1586)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-access-requests.ts#L168)

## `bots.access.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L331) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorAccessRequest[]>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L141)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/access/bots-access.ts#L16)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1587)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-access-requests.ts#L107)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L54)

## `bots.access.redeem`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L332) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotAccessRedeem`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L276)
- 返回　[`BotAccessRedeemOutcome`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L142)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/access/bots-access.ts#L50)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1588)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/app-shell/ipc-events/bot-link-open.ts#L292)

## `bots.activity`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L333) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotActivityRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L30)
- 返回　[`{ activity: BotActivityRead }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L149)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L231)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1589)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/work/use-bot-activity.ts#L23)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/bot-host-read-store.ts#L75)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L42)
- 关联 [F038](../功能/任务与审批.md#f038-查看进度)

## `bots.agentChoices`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L334) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　[`BotAgentChoices`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L137)
- 返回　[`BotAgentChoicesAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L150)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/agent-choices.ts#L165)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1590)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L109)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/use-shared-bot-menu-reads.ts#L17)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/use-bot-offer-agent-check.ts#L39)
- 关联 [F016](../功能/会话与输入.md#f016-新建专题)、[F018](../功能/会话与输入.md#f018-切换-agent)、[F031](../功能/设置与用量.md#f031-选择运行环境)

## `bots.asks`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L335) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotAsks`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L104)
- 返回　[`{ bot: string, asks: BotAskRow[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L151)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/bots-asks.ts#L60)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1591)
- 关联 [F037](../功能/任务与审批.md#f037-我的待办)

## `bots.avatar.read`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L336) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotAvatarRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-avatar-params.ts#L29)
- 返回　[`BotPictureRevision | { png: string | null, avatar?: string | null }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L152)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L189)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1592)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-avatar-rpc.ts#L36)

## `bots.avatar.slackIcon.upload`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L337) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotSlackIconUpload`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-avatar-params.ts#L47)
- 返回　[`{ stored: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L153)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L218)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1593)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/connectors/bot-slack-icon-rpc.ts#L14)

## `bots.avatar.slackIcon.wanted`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L338) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotSlackIconWanted`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-avatar-params.ts#L39)
- 返回　[`{ wanted: boolean, current: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L154)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L210)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1594)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/connectors/bot-slack-icon-rpc.ts#L9)

## `bots.avatar.upload`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L339) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotAvatarUpload`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-avatar-params.ts#L15)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L155)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L173)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1595)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-avatar-rpc.ts#L18)

## `bots.chat.open`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L340) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotChat`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L72)
- 返回　[`{ sessionId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L156)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/bots-kickoff.ts#L56)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1596)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/work/workspace-agent-target.ts#L66)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-home-open.ts#L49)
- 关联 [F002](../功能/主聊与联系人.md#f002-直接找项目-bot)、[F015](../功能/主聊与联系人.md#f015-打开主聊)

## `bots.chat.reset`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L341) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotChatReset`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L75)
- 返回　[`{ sessionId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L157)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L266)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1597)

## `bots.chats`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L343) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotChats`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L107)
- 返回　[`{ bot: string, chats: BotChatRow[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L159)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots-chats.ts#L23)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1599)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chats/bot-mention-chats-read.ts#L1)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L44)
- 关联 [F013](../功能/任务与审批.md#f013-回到原会话)

## `bots.chats.adoptContinuedHome`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L344) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotChatAdoptContinuedHome`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L119)
- 返回　[`{ adopted: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L160)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/chat-tree.ts#L204)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1600)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/agent-session/launch/continuation/launch-agent-session-continuation.ts#L268)

## `bots.chats.close`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L345) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotChatsClose`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L141)
- 返回　[`{ bot: string, chats: BotChatCloseOutcome[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L161)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/chats-close.ts#L29)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1601)
- 关联 [F032](../功能/会话与输入.md#f032-删除会话)

## `bots.chats.open`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L346) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotChatOpen`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L128)
- 返回　[`{ bot: string chatId: string title: string | null focused: boolean opensRoom?: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L162)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots-chats.ts#L84)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1602)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chat-tree/BotChatRowMenu.tsx#L59)
- 关联 [F013](../功能/任务与审批.md#f013-回到原会话)、[F016](../功能/会话与输入.md#f016-新建专题)、[F019](../功能/会话与输入.md#f019-查找聊天)

## `bots.chats.own`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L347) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　[`BotChatsOwn`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L60)
- 返回　[`{ chats: Record<string, BotRowLineChat[]> othersWork?: Record<string, BotOthersWork> }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L169)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/chat-tree.ts#L149)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1603)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-own-work.ts#L1)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-host-per-bot-read.ts#L38)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L45)

## `bots.chats.search`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L348) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotChatSearch`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L47)
- 返回　[`BotChatSearchResult`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L175)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/chat-tree.ts#L169)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1604)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chats/BotChatsPanel.tsx#L163)
- 关联 [F007](../功能/记忆与资料.md#f007-查看历史决定)、[F019](../功能/会话与输入.md#f019-查找聊天)

## `bots.chats.seen`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L349) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotChatsSeen`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L67)
- 返回　[`{ ok: true }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L176)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots-chats.ts#L70)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1605)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chats/bot-session-open.ts#L229)

## `bots.chats.unseen`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L350) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　无参数
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots-chats.ts#L61)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1606)

## `bots.chatTree`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L342) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotChatTreeRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L35)
- 返回　[`BotChatTreeRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L158)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/chat-tree.ts#L123)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1598)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/bot-host-read-store.ts#L76)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chat-tree/use-bot-chat-tree.ts#L68)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L43)
- 关联 [F015](../功能/主聊与联系人.md#f015-打开主聊)

## `bots.composio.add`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L351) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L13)
- 返回　[`{ added: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L177)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L281)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1607)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L217)

## `bots.composio.app`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L352) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioApp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L29)
- 返回　[`ComposioApp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L178)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L224)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1608)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L184)

## `bots.composio.apps`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L353) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioApps`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L22)
- 返回　[`ComposioAppPage`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L179)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L216)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1609)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L231)

## `bots.composio.cancelConnect`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L354) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioApp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L29)
- 返回　[`{ cancelled: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L180)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L261)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1610)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L188)

## `bots.composio.checkLimit`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L355) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　无参数
- 返回　[`{ limited: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L181)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L206)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1611)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L223)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/ComposioToolRow.tsx#L79)

## `bots.composio.connect`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L356) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioConnect`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L32)
- 返回　[`{ url: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L182)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L241)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1612)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L160)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/ComposioCatalog.tsx#L141)

## `bots.composio.connections`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L357) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`ComposioBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L13)
- 返回　[`ComposioConnections`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L183)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L231)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1613)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L57)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L46)

## `bots.composio.declineKey`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L358) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioKeyDeclined`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L59)
- 返回　[`{ declined: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L184)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L330)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1614)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L147)

## `bots.composio.disconnect`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L359) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioDisconnect`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L37)
- 返回　[`{ disconnected: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L185)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L271)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1615)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L201)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/ComposioCatalog.tsx#L193)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/BotComposioAppRow.tsx#L144)

## `bots.composio.events`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L360) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioEventsCard`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L71)
- 返回　[`{ message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L186)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/composio-events.ts#L27)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1616)

## `bots.composio.eventsByHand`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L361) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioEventsByHand`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L92)
- 返回　[`{ hookId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L187)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/composio-events.ts#L95)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1617)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L272)

## `bots.composio.eventsStatus`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L362) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`ComposioEventsStatus`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L81)
- 返回　[`ComposioEventsStatus`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L188)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/composio-events.ts#L58)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1618)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L246)

## `bots.composio.key`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L363) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　无参数
- 返回　[`ComposioKey`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L189)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L177)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1619)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-key-client.ts#L46)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L55)

## `bots.composio.remove`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L364) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L13)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L291)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1620)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/ComposioKeyControl.tsx#L56)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-remove-key-confirm.ts#L20)

## `bots.composio.removeKey`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L365) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ComposioRemoveKey`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L67)
- 返回　[`{ key: ComposioKeyState }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L190)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L187)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1621)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L210)

## `bots.composio.setKey`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L366) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ComposioSetKey`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L15)
- 返回　[`{ key: ComposioKeyState }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L191)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L159)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1622)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L138)

## `bots.composio.setup`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L368) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioSetupCard`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L51)
- 返回　[`{ card: string | null, message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L193)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L314)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1624)

## `bots.composio.setUpEvents`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L367) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioEventsSetUp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L84)
- 返回　[`{ done: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L192)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/composio-events.ts#L69)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1623)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L259)

## `bots.composio.startSetup`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L369) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`ComposioStartSetup`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L43)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L301)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1625)

## `bots.composio.status`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L370) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`ComposioBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-composio-params.ts#L13)
- 返回　[`ComposioStatus`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L194)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/composio/bots-composio.ts#L149)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1626)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/composio/composio-client.ts#L50)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L47)

## `bots.connect.cancel`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L371) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ConnectorConnectCancel`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L244)
- 返回　[`{ cancelled: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L109)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connect.ts#L161)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1627)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/connectors/connector-connect-parts.tsx#L51)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L465)

## `bots.connect.redeem`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L372) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ConnectorConnectRedeemParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L252)
- 返回　[`BotSlackResult<ConnectorLinkedAccount>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L110)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connect.ts#L178)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1628)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L468)

## `bots.connect.start`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L373) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ConnectorConnectStart`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L219)
- 返回　[`BotSlackResult<ConnectorTripStart>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L111)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connect.ts#L100)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1629)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L81)

## `bots.connect.wait`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L374) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`ConnectorConnectWait`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L243)
- 返回　[`ConnectorTripWait`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L112)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connect.ts#L152)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1630)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L459)

## `bots.connection.set`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L375) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotConnectionSet`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L130)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L195)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connection.ts#L56)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1631)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L394)

## `bots.connector.offer`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L376) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotConnectorOffer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L65)
- 返回　[`{ offered: boolean, message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L196)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/connector-offer.ts#L139)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1632)
- 关联 [F010](../功能/主聊与联系人.md#f010-扩展能力)

## `bots.connectors`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L377) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotConnectors`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L78)
- 返回　[`BotConnectorsView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L197)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-connectors.ts#L252)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1633)

## `bots.create`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L378) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotCreate`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L64)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L198)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-create.ts#L20)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1634)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L330)
- 关联 [F008](../功能/Bot管理.md#f008-对话创建-bot)、[F014](../功能/Bot管理.md#f014-新建-bot)、[F023](../功能/Bot管理.md#f023-导入已有-bot)

## `bots.createOffer`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L379) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotCreateOfferRequest`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L123)
- 返回　[`{ offered: boolean, message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L199)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/create-offer.ts#L208)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1635)
- 关联 [F008](../功能/Bot管理.md#f008-对话创建-bot)

## `bots.delete`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L380) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotDelete`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L284)
- 返回　[`BotDeleted`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L200)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L245)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1636)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L455)

## `bots.deletePlan`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L381) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotDeletePlanRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L295)
- 返回　[`BotDeletePlan`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L201)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L255)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1637)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L465)

## `bots.discord.disconnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L382) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　[`BotDiscordGuild`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L152)
- 返回　[`BotSlackResult<ConnectorDiscordDisconnectResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L113)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L84)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1638)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L217)

## `bots.discord.guilds`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L383) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorDiscordGuildsResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L114)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L39)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1639)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L212)

## `bots.discord.install`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L384) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorDiscordInstallResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L115)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L30)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1640)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L211)

## `bots.discord.join`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L385) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　[`BotDiscordGuild`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L152)
- 返回　[`BotSlackResult<ConnectorDiscordJoinGuildResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L116)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L48)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1641)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L213)

## `bots.discord.people`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L386) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotDiscordPeople`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L154)
- 返回　[`BotSlackResult<ConnectorDiscordPeopleResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L117)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L57)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1642)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L214)

## `bots.discord.setDefaultBot`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L387) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　[`BotDiscordDefaultBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L157)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L118)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L70)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1643)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L216)

## `bots.discord.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L388) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorDiscordState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L202)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L17)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1644)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L203)

## `bots.discord.unlink`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L389) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　[`BotDiscordUnlink`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L153)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L119)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-discord.ts#L93)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1645)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L218)

## `bots.github.cancelConnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L390) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGitHubConnecting`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L125)
- 返回　[`null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L120)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L157)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1646)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L193)

## `bots.github.connectAccount`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L391) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGitHubAccountBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L124)
- 返回　[`BotGitHubConnectStart`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L121)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L117)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1647)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L189)

## `bots.github.connectState`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L392) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGitHubConnecting`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L125)
- 返回　[`BotGitHubConnectState`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L122)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L135)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1648)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L190)

## `bots.github.disconnectAccount`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L393) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGitHubDisconnectAccount`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L121)
- 返回　[`null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L123)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L168)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1649)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L195)

## `bots.github.setDefaultBot`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L394) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotGitHubDefaultBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L108)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L124)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L182)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1650)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L181)

## `bots.github.signIn`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L395) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotGitHubSignInParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L113)
- 返回　[`BotGitHubSignIn`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L125)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L91)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1651)

## `bots.github.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L396) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorGitHubState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L126)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L27)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1652)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L176)

## `bots.github.unlink`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L397) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotGitHubUnlink`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L126)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L127)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L82)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1653)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L179)

## `bots.github.useAccount`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L398) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGitHubConnecting`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L125)
- 返回　[`{ connected: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L128)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L144)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1654)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L191)

## `bots.github.users`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L399) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotGitHubUsers`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L105)
- 返回　[`BotSlackResult<ConnectorGitHubUsersResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L129)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-github.ts#L73)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1655)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L177)

## `bots.googleSetup.answer`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L400) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`GoogleSetupAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/google-setup-params.ts#L77)
- 返回　[`BotGoogleSetupAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L203)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/google-setup/google-setup.ts#L271)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1656)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/setup-cards/google-setup-run-store.ts#L196)

## `bots.googleSetup.importHostKey`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L401) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`GoogleSetupImportHostKey`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/google-setup-params.ts#L92)
- 返回　[`BotGoogleSetupAnswer & ({ found: true } | { found: false, candidates: GoogleSetupKeyCandidate[] })`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L204)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/google-setup/saved-key.ts#L14)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1657)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/setup-cards/google-setup-run-store.ts#L230)

## `bots.googleSetup.read`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L402) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`GoogleSetupRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/google-setup-params.ts#L21)
- 返回　[`BotGoogleSetupAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L206)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/google-setup/google-setup.ts#L228)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1658)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/setup-cards/google-setup-run-store.ts#L100)

## `bots.googleSetup.start`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L403) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`GoogleSetupStart`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/google-setup-params.ts#L67)
- 返回　[`{ run: GoogleSetupRun }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L207)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/google-setup/google-setup.ts#L297)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1659)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/setup-cards/google-setup-run-store.ts#L248)

## `bots.googleSetup.write`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L404) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`GoogleSetupWrite`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/google-setup-params.ts#L23)
- 返回　[`| BotGoogleSetupAnswer | { routed: 'offer' | 'on' | 'server', message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L208)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/google-setup/google-setup.ts#L236)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1660)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/setup-cards/google-setup-run-store.ts#L210)

## `bots.groups.create`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L405) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupCreate`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L30)
- 返回　[`{ group: BotGroup }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L211)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L71)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1661)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupMembersDialog.tsx#L262)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L83)

## `bots.groups.delete`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L406) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupDelete`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L39)
- 返回　[`{ deleted: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L212)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L204)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1662)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-catalog.ts#L317)

## `bots.groups.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L407) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　无参数
- 返回　[`{ groups: BotGroup[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L213)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L58)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1663)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-list.ts#L41)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L48)

## `bots.groups.newThread`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L408) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupNewThread`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L37)
- 返回　[`{ group: BotGroup, threadId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L214)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L176)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1664)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupNewThreadMenuItems.tsx#L33)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L17)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-catalog.ts#L99)

## `bots.groups.read`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L409) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L31)
- 返回　[`BotGroupTranscript`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L215)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L118)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1665)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/use-bot-group-transcript.ts#L86)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L18)

## `bots.groups.renameThread`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L410) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupRenameThread`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L38)
- 返回　[`{ group: BotGroup }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L216)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L191)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1666)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L19)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-room-rename.ts#L23)

## `bots.groups.reorder`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L411) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupReorder`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L34)
- 返回　[`{ ok: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L217)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L102)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1667)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-list.ts#L103)

## `bots.groups.send`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L412) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupSend`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L35)
- 返回　[`{ message: BotGroupMessage }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L218)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L146)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1668)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chats/start-chat-with-message.ts#L81)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L56)

## `bots.groups.stop`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L413) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupStop`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L36)
- 返回　[`{ results: AgentSessionMutationResult<AgentSessionCancelResult>[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L219)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L162)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1669)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupChat.tsx#L226)

## `bots.groups.turnRows`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L414) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupTurnRows`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L32)
- 返回　[`{ items: AgentJournalRenderItem[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L220)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L131)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1670)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/use-bot-group-turn-rows.ts#L123)

## `bots.groups.update`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L415) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotGroupUpdate`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/groups/bot-group.ts#L33)
- 返回　[`{ group: BotGroup }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L221)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/groups/bot-groups.ts#L89)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1671)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sidebar/rows/BotGroupRow.tsx#L142)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupReplyPicker.tsx#L58)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupMembersDialog.tsx#L230)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-group-rpc.ts#L20)

## `bots.imessage.setup`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L416) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotIMessageSetup`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L299)
- 返回　[`BotSlackResult<IMessageSetupAnswer>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L130)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-imessage.ts#L6)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1672)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/imessage/BotIMessageCard.tsx#L145)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/imessage/use-imessage-setup.ts#L23)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bots/connectors/bot-imessage-state.ts#L9)

## `bots.import.done`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L417) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotImportDoneCard`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-import-params.ts#L17)
- 返回　[`{ message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L222)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-import.ts#L90)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1673)
- 关联 [F023](../功能/Bot管理.md#f023-导入已有-bot)

## `bots.import.plan`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L418) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotImportPlanCard`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-import-params.ts#L10)
- 返回　[`{ message: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L223)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-import.ts#L71)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1674)
- 关联 [F023](../功能/Bot管理.md#f023-导入已有-bot)

## `bots.import.sources`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L419) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotImportSources`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-import-params.ts#L8)
- 返回　[`{ sources: BotImportSource[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L224)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-import.ts#L55)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1675)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/create/bot-import-sources.ts#L14)
- 关联 [F023](../功能/Bot管理.md#f023-导入已有-bot)

## `bots.items.add`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L420) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsAdd`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L36)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L225)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L63)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1676)
- 关联 [F001](../功能/主聊与联系人.md#f001-委托项目工作)

## `bots.items.cancel`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L421) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsCancel`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L95)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L226)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L247)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1677)

## `bots.items.chatOpenTarget`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L422) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemChatOpenTarget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L310)
- 返回　[`BotItemChatOpenTargetResult`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L227)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/chat-open-target.ts#L99)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1678)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/opening/bot-item-chat-open.ts#L36)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/opening/bot-item-beside-chat-open.ts#L180)
- 关联 [F013](../功能/任务与审批.md#f013-回到原会话)

## `bots.items.comment`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L423) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsComment`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L74)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L228)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L167)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1679)

## `bots.items.done`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L424) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsDone`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L85)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L229)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L238)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1680)

## `bots.items.link`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L425) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsLink`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L104)
- 返回　[`BotItemWriteAnswer | null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L230)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L256)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1681)

## `bots.items.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L426) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L127)
- 返回　[`{ botId: string botName: string items: BotItem[] counts: Partial<Record<BotItemStatus, number>> nextCursor?: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L231)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/bots-items.ts#L65)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1682)
- 关联 [F001](../功能/主聊与联系人.md#f001-委托项目工作)、[F002](../功能/主聊与联系人.md#f002-直接找项目-bot)、[F003](../功能/主聊与联系人.md#f003-普通讨论)

## `bots.items.owner.comment`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L427) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerComment`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L205)
- 返回　[`{ eventId: string | null }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L238)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-comment.ts#L22)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1683)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/use-bot-items.ts#L430)

## `bots.items.owner.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L428) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L163)
- 返回　[`BotItemsListRead`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L239)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L57)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1684)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/use-bot-items.ts#L76)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/bot-host-read-store.ts#L77)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/review-bot-folder.ts#L41)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/use-bot-needs-you-items.ts#L2)
- 关联 [F037](../功能/任务与审批.md#f037-我的待办)、[F043](../功能/任务与审批.md#f043-管理任务队列)、[F110](../功能/任务与审批.md#f110-连续查看事项)

## `bots.items.owner.mark`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L429) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerMark`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L292)
- 返回　[`{ marks: Record<string, BotItemActivityMark> clearedThrough?: string pruneUnverified?: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L240)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L250)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1685)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-items-seen.ts#L99)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-item-mark-host-sync.ts#L39)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-item-mark-host-calls.ts#L1)

## `bots.items.owner.opened`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L430) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerOpened`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L271)
- 返回　[`{ seenEventId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L245)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L228)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1686)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/use-bot-items-seen-mark.ts#L60)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-items-seen.ts#L146)
- 关联 [F110](../功能/任务与审批.md#f110-连续查看事项)

## `bots.items.owner.reassign`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L431) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotItemsOwnerReassign`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L259)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L246)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/bots-items.ts#L291)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1687)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/BotItemAssigneeMenu.tsx#L148)

## `bots.items.owner.show`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L432) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerShow`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L190)
- 返回　[`BotItemOwnerShown`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L247)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L69)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1688)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/use-bot-items.ts#L388)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/BotGroupItemsPanel.tsx#L203)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/opening/bot-item-open.ts#L94)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/groups/bot-group-items-scope.ts#L197)
- 关联 [F002](../功能/主聊与联系人.md#f002-直接找项目-bot)、[F004](../功能/任务与审批.md#f004-跟进直交任务)、[F013](../功能/任务与审批.md#f013-回到原会话)、[F043](../功能/任务与审批.md#f043-管理任务队列)、[F110](../功能/任务与审批.md#f110-连续查看事项)

## `bots.items.owner.snooze`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L433) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerSnooze`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L248)
- 返回　[`{ items: { uid: string, eventId: string | null }[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L248)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L196)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1689)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/bot-item-bulk-writes.ts#L46)
- 关联 [F044](../功能/计划与提醒.md#f044-等待与提醒)

## `bots.items.owner.status`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L434) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotItemsOwnerStatus`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L235)
- 返回　[`{ items: { uid: string, eventId: string | null, woke: boolean }[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L249)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/owner-methods.ts#L143)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1690)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/items/list/bot-item-bulk-writes.ts#L32)

## `bots.items.reassign`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L435) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsReassign`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L116)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L250)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/bots-items.ts#L246)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1691)

## `bots.items.set`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L436) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsSet`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L51)
- 返回　[`BotItemWriteAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L251)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/write-methods.ts#L72)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1692)

## `bots.items.show`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L437) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotItemsShow`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-items-params.ts#L146)
- 返回　[`BotItemShown & { nextCursor?: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L252)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/items/bots-items.ts#L112)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1693)
- 关联 [F004](../功能/任务与审批.md#f004-跟进直交任务)

## `bots.kickoff.retry`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L438) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotChat`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L72)
- 返回　[`{ retried: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L253)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/chats/bots-kickoff.ts#L88)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1694)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/create/BotFirstScreen.tsx#L52)

## `bots.lark.cancelQr`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L439) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkQrSession`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L166)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L131)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L120)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1695)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L13)

## `bots.lark.checkApproval`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L440) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkAppId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L184)
- 返回　[`BotSlackResult<ConnectorLarkCheckApprovalResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L132)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L260)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1696)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L33)

## `bots.lark.completePairing`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L441) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkAppId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L184)
- 返回　[`BotSlackResult<{ paired: boolean ownerOpenId?: string app?: ConnectorLarkAppStatus }>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L133)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L226)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1697)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L32)

## `bots.lark.connectManual`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L442) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkConnectManual`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L167)
- 返回　[`BotSlackResult<ConnectorLarkManualConnectResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L138)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L134)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1698)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L25)

## `bots.lark.disconnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L443) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkDisconnect`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L186)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L139)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L338)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1699)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L37)

## `bots.lark.exportDiagnostics`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L444) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkAppId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L184)
- 返回　[`BotSlackResult<ConnectorLarkDiagnosticsResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L140)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L365)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1700)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L39)

## `bots.lark.hearsApps`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L445) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkAppId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L184)
- 返回　[`BotSlackResult<ConnectorLarkHearsAppsResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L141)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L326)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1701)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L35)

## `bots.lark.people`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L446) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotLarkPeople`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L185)
- 返回　[`BotSlackResult<ConnectorLarkPeopleResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L142)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L314)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1702)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L34)

## `bots.lark.pollQr`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L447) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkQrSession`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L166)
- 返回　[`BotSlackResult<ConnectorLarkQrPollResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L143)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L99)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1703)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L12)

## `bots.lark.startQr`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L448) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLarkStartQr`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L165)
- 返回　[`BotSlackResult<ConnectorLarkQrStartResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L144)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L75)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1704)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L11)

## `bots.lark.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L449) `{ phone: 'refused', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorLarkState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L145)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-lark.ts#L59)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1705)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-lark-calls.ts#L9)

## `bots.linear.members`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L450) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotLinearMembers`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L100)
- 返回　[`BotSlackResult<ConnectorLinearMembersResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L146)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-linear.ts#L102)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1706)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L168)

## `bots.linear.setDefaultBot`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L451) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotLinearDefaultBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L101)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L147)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-linear.ts#L114)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1707)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L170)

## `bots.linear.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L452) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorLinearState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L148)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-linear.ts#L60)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1708)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L165)

## `bots.linear.unlink`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L453) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotLinearWorkspace`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L99)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L149)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-linear.ts#L86)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1709)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L166)

## `bots.links.list`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L454) `{ phone: 'refused', teammate: 'refused' }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorLinksResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L150)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-links.ts#L25)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1710)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L383)

## `bots.links.unlink`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L455) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotLinkedAccount`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L260)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L151)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-links.ts#L37)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1711)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L384)

## `bots.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L456) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotsListAnswer`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L254)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-list.ts#L14)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1712)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/google/give-bot-google-account.ts#L57)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-host-refresh.ts#L105)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L56)
- 关联 [F002](../功能/主聊与联系人.md#f002-直接找项目-bot)、[F008](../功能/Bot管理.md#f008-对话创建-bot)、[F014](../功能/Bot管理.md#f014-新建-bot)、[F015](../功能/主聊与联系人.md#f015-打开主聊)、[F022](../功能/主聊与联系人.md#f022-整理联系人)

## `bots.lookAround.lookNow`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L457) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotLookNow`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L42)
- 返回　[`{ started: true }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L255)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L143)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1713)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/automations/bot-up-next-actions.ts#L51)

## `bots.lookAround.set`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L458) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotLookAroundSet`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L50)
- 返回　[`{ change: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L256)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L188)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1714)

## `bots.memory.edit`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L459) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotMemoryEdit`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L91)
- 返回　[`{ alreadyInMemory?: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L257)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/bots-memory.ts#L80)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1715)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L412)
- 关联 [F011](../功能/记忆与资料.md#f011-自动整理记忆)、[F021](../功能/记忆与资料.md#f021-人格与记忆)

## `bots.memory.forget`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L460) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotMemoryForget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L84)
- 返回　[`{ forgot: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L258)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/bots-memory.ts#L61)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1716)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L403)
- 关联 [F011](../功能/记忆与资料.md#f011-自动整理记忆)

## `bots.memory.history`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L461) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotChat`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L72)
- 返回　[`{ rows: BotMemoryHistoryView[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L259)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/bots-memory.ts#L131)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1717)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L417)
- 关联 [F007](../功能/记忆与资料.md#f007-查看历史决定)、[F011](../功能/记忆与资料.md#f011-自动整理记忆)、[F021](../功能/记忆与资料.md#f021-人格与记忆)

## `bots.memory.undo`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L462) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotMemoryUndo`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L99)
- 返回　[`{ undone: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L260)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/bots-memory.ts#L150)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1718)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L429)
- 关联 [F011](../功能/记忆与资料.md#f011-自动整理记忆)

## `bots.offer.abandon`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L463) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotRemoteOfferReservation`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L38)
- 返回　[`BotRemoteOfferReceipt`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L261)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L150)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1719)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L181)

## `bots.offer.answer`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L464) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotOfferAnswerParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/requests/bot-offer-answers.ts#L21)
- 返回　[`{ sent: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L262)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/offer-answer.ts#L52)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1720)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/NativeChatOfferActions.tsx#L63)

## `bots.offer.create`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L465) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotRemoteOfferSubmit`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L52)
- 返回　[`BotRemoteOfferReceipt`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L263)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L98)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1721)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L166)

## `bots.offer.lookup`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L466) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotRemoteOfferReservation`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L38)
- 返回　[`BotRemoteOfferReceipt | null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L264)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L136)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1722)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L180)

## `bots.offer.reservation`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L467) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotOfferKey`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L9)
- 返回　[`BotOfferSourceState | null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L265)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L67)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1723)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L129)

## `bots.offer.reserve`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L468) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotRemoteOfferReserve`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L23)
- 返回　[`BotOfferSourceState`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L266)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L45)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1724)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L158)

## `bots.offer.settle`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L469) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotRemoteOfferReceipt`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bot-remote-offer-params.ts#L50)
- 返回　[`BotOfferSourceState | null`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L267)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/remote-offers.ts#L80)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1725)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/requests/bot-offer-acceptance.ts#L170)

## `bots.plugin.claimState`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L470) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginAccountRef`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L27)
- 返回　[`BotSlackResult<ConnectorPluginClaim | null>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L162)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L215)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1726)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L372)

## `bots.plugin.connect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L471) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginConnect`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L36)
- 返回　[`BotSlackResult< ConnectorPluginClaim | ConnectorPluginRefusal | ConnectorPluginSignIn >`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L163)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L145)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1727)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L362)

## `bots.plugin.disconnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L472) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginAccountRef`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L27)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L170)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L239)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1728)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L375)

## `bots.plugin.people`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L473) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotPluginPeople`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L54)
- 返回　[`BotSlackResult<ConnectorTelegramPeopleResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L171)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L260)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1729)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L377)

## `bots.plugin.retry`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L474) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginAccountRef`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L27)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L172)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L227)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1730)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L373)

## `bots.plugin.signIn`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L475) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginSignIn`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L50)
- 返回　[`BotSlackResult< ConnectorPluginClaim | ConnectorPluginRefusal | ConnectorPluginSignIn >`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L166)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L190)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1731)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L368)

## `bots.plugin.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L476) `{ phone: 'refused', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorPluginState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L173)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L121)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1732)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L354)

## `bots.plugin.stopSignIn`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L477) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotPluginSignInRef`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L48)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L169)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-plugin.ts#L204)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1733)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L370)

## `bots.request.outcome`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L478) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotRequestOutcomeParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L85)
- 返回　[`BotRequestCardReading`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L268)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/requests/request-outcome.ts#L10)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1734)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/use-paired-server-asks.ts#L196)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/NativeChatBotRequestCard.tsx#L75)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/NativeChatClientAskRequestCard.tsx#L55)
- 关联 [F009](../功能/计划与提醒.md#f009-主动唤醒)

## `bots.resultPlaces`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L479) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotResultPlacesAsk`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L142)
- 返回　[`BotResultPlaces`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L152)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-result-places.ts#L10)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1735)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/automations/authoring/use-bot-result-places.ts#L18)

## `bots.roster`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L480) `{ phone: 'execution-host', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　[`BotRoster`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L153)
- 返回　[`{ bots: BotRosterEntry[] unreachable?: { name: string }[] clients?: BotRosterClient[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L269)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L79)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1736)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/create/use-bot-purposes.ts#L18)
- 关联 [F008](../功能/Bot管理.md#f008-对话创建-bot)、[F014](../功能/Bot管理.md#f014-新建-bot)、[F022](../功能/主聊与联系人.md#f022-整理联系人)

## `bots.sendRunAgain`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L481) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotRunSendAgainParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L206)
- 返回　[`{ sessionId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L274)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/run-send-again.ts#L98)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1737)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/automation-run/NativeChatAutomationRunBody.tsx#L103)

## `bots.session.start`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L482) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotSessionStart`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L164)
- 返回　[`{ sessionId: string, tabGroupId?: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L275)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L275)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1738)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/chats/bot-session-open.ts#L52)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/work/workspace-agent-target.ts#L78)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L436)、[前端引用 4](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/hosts/shared-bot-hosts/shared-bot-new-chat-swap.ts#L23)
- 关联 [F016](../功能/会话与输入.md#f016-新建专题)

## `bots.share.prepare`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L483) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSharePrepare`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L15)
- 返回　[`{ candidate: BotShareCandidateSummary, last?: BotSharePicks }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L276)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/bots-share.ts#L40)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1739)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L55)

## `bots.share.publish`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L484) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSharePublish`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L50)
- 返回　[`SkillCloudOperation<BotSharePublished>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L277)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/bots-share.ts#L62)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1740)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L77)

## `bots.share.review`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L485) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotShareReviewParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L93)
- 返回　[`{ review: BotShareReview | null }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L278)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-receive.ts#L9)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1741)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L146)

## `bots.share.status`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L486) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotShareStatusParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L73)
- 返回　[`SkillCloudOperation<BotOwnedShare[]>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L279)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/bots-share.ts#L99)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1742)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L120)

## `bots.share.stop`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L487) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotShareStop`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L64)
- 返回　[`SkillCloudOperation<boolean>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L280)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/bots-share.ts#L88)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1743)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L105)

## `bots.share.view`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L488) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSharePartView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-share-params.ts#L82)
- 返回　[`{ files: BotSharePartFile[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L281)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/bots-share.ts#L76)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1744)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/bot-share-rpc.ts#L63)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/BotShareDialog.tsx#L204)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/sharing/BotShareReviewDialog.tsx#L90)

## `bots.skillProjects.scan`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L489) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSkillProjectsScan`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L259)
- 返回　[`{ projects: BotSkillProjectView[], own?: BotOwnSkillsView }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L282)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L155)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1745)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/settings/bots/use-bot-skill-projects.ts#L24)

## `bots.slack.adoptApp`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L490) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackSetUp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L78)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L153)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L314)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1746)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L141)

## `bots.slack.forgetGrant`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L491) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotSlackTeam`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L65)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L154)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L174)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1747)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/slack-grant-calls.ts#L16)

## `bots.slack.handOff`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L492) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackSetUp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L78)
- 返回　[`BotSlackResult<ConnectorBotSlackHandOffResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L155)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L275)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1748)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L138)

## `bots.slack.members`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L493) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackMembers`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L83)
- 返回　[`BotSlackResult<ConnectorBotSlackMembersResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L156)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L408)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1749)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L154)

## `bots.slack.remove`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L494) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L67)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L157)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L338)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1750)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L146)

## `bots.slack.saveGrant`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L495) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotSlackGrant`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L56)
- 返回　[`BotSlackResult<{ teamId: string }>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L158)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L162)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1751)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/slack-grant-calls.ts#L16)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L122)

## `bots.slack.setPostAs`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L496) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackPostAs`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L87)
- 返回　[`BotSlackResult<ConnectorBotSlackPostAsResponse | undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L159)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L395)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1752)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L159)

## `bots.slack.setUpApp`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L497) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackSetUp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L78)
- 返回　[`BotSlackResult<ConnectorBotSlackViaOrcaResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L160)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L251)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1753)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L125)

## `bots.slack.setUpAppForAccount`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L498) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotSlackSetUpForAccount`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L80)
- 返回　[`BotSlackResult<ConnectorBotSlackViaOrcaResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L283)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L261)、[名称常量](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L79)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1754)

## `bots.slack.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L499) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotSlackBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L67)
- 返回　[`BotSlackResult<ConnectorBotSlackStateResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L161)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-slack.ts#L223)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1755)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L124)

## `bots.suggest`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L500) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotSuggest`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L29)
- 返回　[`{ suggestion: { id: string, title: string } }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L284)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L87)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1756)

## `bots.suggestions.dismiss`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L501) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSuggestionAct`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L34)
- 返回　[`{ dismissed: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L285)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L125)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1757)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/automations/bot-up-next-actions.ts#L39)

## `bots.suggestions.start`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L502) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotSuggestionAct`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L34)
- 返回　[`{ ask: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L286)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L106)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1758)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/automations/bot-up-next-actions.ts#L26)

## `bots.takeOver`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L503) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotTakeOverParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-params.ts#L213)
- 返回　[`{ sessionId: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L287)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/take-over.ts#L27)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1759)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L445)

## `bots.teams.cancel`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L508) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotTeamsBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L149)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L183)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L293)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1764)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L436)

## `bots.teams.disconnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L509) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTeamsCompany`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L150)
- 返回　[`BotSlackResult<ConnectorBotTeamsRemoveResponse | undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L187)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L304)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1765)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L292)

## `bots.teams.file`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L510) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTeamsCompany`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L150)
- 返回　[`BotSlackResult<ConnectorBotTeamsFileResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L191)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L350)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1766)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L301)

## `bots.teams.linkMe`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L511) `{ phone: 'refused', teammate: 'accountWide' }`

- 输入　[`BotTeamsLinkMe`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L240)
- 返回　[`BotSlackResult<ConnectorTripStart>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L189)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L382)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1767)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L309)

## `bots.teams.name`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L512) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTeamsCompany`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L150)
- 返回　[`BotSlackResult<ConnectorBotTeamsNameResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L188)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L359)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1768)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L299)

## `bots.teams.offered`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L513) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<TeamsOffered | undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L181)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L160)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1769)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L257)

## `bots.teams.people`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L514) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTeamsPeople`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L151)
- 返回　[`BotSlackResult<ConnectorBotTeamsPeopleResponse>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L190)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L368)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1770)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L286)

## `bots.teams.redeem`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L515) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotTeamsRedeem`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L235)
- 返回　[`BotSlackResult<ConnectorLinkedAccount>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L182)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L262)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1771)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L438)

## `bots.teams.setUp`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L516) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotTeamsSetUp`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L232)
- 返回　[`BotSlackResult<Partial<ConnectorBotTeamsSetupResponse> & ConnectorTripStart>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L186)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L199)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1772)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L324)

## `bots.teams.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L517) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotTeamsBot`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L149)
- 返回　[`BotSlackResult<{ companies: ConnectorBotTeamsCompany[] }>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L185)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L176)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1773)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L269)

## `bots.teams.wait`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L518) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotTeamsWait`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L238)
- 返回　[`ConnectorTripWait`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L184)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-teams.ts#L253)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1774)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L432)

## `bots.teamShares.add`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L504) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotTeamSharesAdd`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-team-shares-params.ts#L13)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L288)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/team-shares.ts#L107)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1760)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/team-share/bot-team-share-rpc.ts#L10)

## `bots.teamShares.everyone`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L505) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotTeamSharesEveryone`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-team-shares-params.ts#L31)
- 返回　[`{ everyone: BotTeamEveryoneView | null }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L289)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/team-shares.ts#L194)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1761)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/team-share/bot-team-share-rpc.ts#L15)

## `bots.teamShares.remove`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L506) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotTeamSharesRemove`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-team-shares-params.ts#L23)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L290)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/team-shares.ts#L173)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1762)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/team-share/bot-team-share-rpc.ts#L10)

## `bots.teamShares.resend`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L507) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotTeamSharesResend`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-team-shares-params.ts#L42)
- 返回　[`{ bot: Bot, emailed: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L291)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/team-shares.ts#L135)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1763)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/team-share/bot-team-share-rpc.ts#L10)

## `bots.telegram.cancelPairing`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L519) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramPairingId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L289)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L174)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L168)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1775)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L232)

## `bots.telegram.checkPrivacy`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L520) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L290)
- 返回　[`BotSlackResult<ConnectorTelegramCheckPrivacyResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L175)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L243)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1776)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L239)

## `bots.telegram.claimState`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L521) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L290)
- 返回　[`BotSlackResult<ConnectorTelegramClaimResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L176)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L234)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1777)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L237)

## `bots.telegram.clearWebhookAndConnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L522) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramPairingId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L289)
- 返回　[`BotSlackResult<ConnectorTelegramFinishConnectResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L177)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L185)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1778)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L234)

## `bots.telegram.connectToken`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L523) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramConnectToken`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L282)
- 返回　[`BotSlackResult<ConnectorTelegramClaimResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L178)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L208)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1779)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L236)

## `bots.telegram.disconnect`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L524) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramDisconnect`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L295)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L179)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L279)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1780)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L247)

## `bots.telegram.exportDiagnostics`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L525) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L290)
- 返回　[`BotSlackResult<ConnectorTelegramDiagnosticsResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L180)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L298)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1781)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L249)

## `bots.telegram.people`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L526) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotTelegramPeople`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L292)
- 返回　[`BotSlackResult<ConnectorTelegramPeopleResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L192)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L263)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1782)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L242)

## `bots.telegram.pollPairing`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L527) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramPairingId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L289)
- 返回　[`BotSlackResult<ConnectorTelegramPairingPollResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L193)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L143)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1783)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L230)

## `bots.telegram.retry`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L528) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramId`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L290)
- 返回　[`BotSlackResult<undefined>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L194)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L252)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1784)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L240)

## `bots.telegram.startPairing`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L529) `{ phone: 'refused', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotTelegramStartPairing`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-connector-setup-params.ts#L274)
- 返回　[`BotSlackResult<ConnectorTelegramPairingStartResult>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L195)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L109)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1785)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L229)

## `bots.telegram.state`

请求 · `accounts-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L530) `{ phone: 'refused', teammate: { class: 'filtered', hostWindow: 'none', member: true } }`

- 输入　无参数
- 返回　[`BotSlackResult<ConnectorTelegramState>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/connectors/connector-rpc-results.ts#L196)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/connectors/bots-telegram.ts#L95)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1786)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-connector-host-calls.ts#L224)

## `bots.templates.suggest`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L531) `{ phone: 'refused', teammate: 'refused' }`

- 输入　无参数
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/roster/bots-templates.ts#L7)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1787)

## `bots.tidyUp.get`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L532) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotTidyUpAct`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L94)
- 返回　[`{ tidyUp: BotTidyUpView }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L292)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/tidy-up.ts#L58)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1788)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/soul-memory/use-bot-tidy-up.ts#L56)
- 关联 [F021](../功能/记忆与资料.md#f021-人格与记忆)

## `bots.tidyUp.now`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L533) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotTidyUpAct`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L94)
- 返回　[`{ started: true }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L293)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/tidy-up.ts#L66)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1789)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/soul-memory/use-bot-tidy-up.ts#L85)
- 关联 [F011](../功能/记忆与资料.md#f011-自动整理记忆)

## `bots.tidyUp.undo`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L534) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotTidyUpUndo`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L99)
- 返回　[`{ undone: boolean, tidyUp: BotTidyUpView }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L294)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/soul-memory/tidy-up.ts#L81)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1790)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/soul-memory/use-bot-tidy-up.ts#L97)
- 关联 [F011](../功能/记忆与资料.md#f011-自动整理记忆)、[F021](../功能/记忆与资料.md#f021-人格与记忆)

## `bots.tools.add`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L535) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolAdd`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L28)
- 返回　[`{ tool: BotOwnTool }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L295)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L213)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1791)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L81)

## `bots.tools.cancelProblems`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L536) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotToolsList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L12)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L202)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1792)

## `bots.tools.connect`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L537) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolTarget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L47)
- 返回　[`| { authorizationUrl: string | null } | { attemptId: string, authorizationOrigin: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L296)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L300)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1793)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L143)
- 关联 [F074](../功能/外部连接.md#f074-按需授权工具)

## `bots.tools.context`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L538) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolsList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L12)
- 返回　[`BotToolContext`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L301)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L248)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1794)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L91)
- 关联 [F074](../功能/外部连接.md#f074-按需授权工具)

## `bots.tools.details`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L539) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotToolTarget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L47)
- 返回　[`BotToolDetails`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L302)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L258)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1795)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L94)
- 关联 [F010](../功能/主聊与联系人.md#f010-扩展能力)、[F074](../功能/外部连接.md#f074-按需授权工具)

## `bots.tools.finishSignIn`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L540) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolFinishSignIn`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L55)
- 返回　[`{ finished: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L303)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L313)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1796)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L220)

## `bots.tools.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L541) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotToolsList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L12)
- 返回　[`BotTools`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L304)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L162)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1797)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-reads.ts#L44)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L315)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L51)
- 关联 [F010](../功能/主聊与联系人.md#f010-扩展能力)、[F074](../功能/外部连接.md#f074-按需授权工具)

## `bots.tools.problems`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L542) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: true } }`

- 输入　[`BotToolProblems`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L14)
- 返回　[`{ problems: Record<string, BotToolProblem> }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L305)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L179)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1798)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-reads.ts#L258)

## `bots.tools.remove`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L543) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolTarget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L47)
- 返回　[`{ removed: string }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L306)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L286)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1799)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L111)
- 关联 [F074](../功能/外部连接.md#f074-按需授权工具)

## `bots.tools.setHostMcpServers`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L544) `{ phone: 'execution-host', teammate: 'accountWide' }`

- 输入　[`BotToolsSetHostMcpServers`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L50)
- 返回　[`{ hostMcpServers: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L307)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/host-mcp.ts#L15)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1800)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/settings/bots/BotHostMcpServersRow.tsx#L112)

## `bots.tools.signIn.cancel`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L545) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolSignInFlow`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L76)
- 返回　[`BotToolSignInAttemptView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L308)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/owned-sign-in.ts#L109)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1801)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-host-sign-in.ts#L198)

## `bots.tools.signIn.finish`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L546) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolSignInFinish`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L84)
- 返回　[`BotToolSignInAttemptView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L309)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/owned-sign-in.ts#L98)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1802)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-host-sign-in.ts#L114)

## `bots.tools.signIn.start`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L547) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolSignInStart`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L66)
- 返回　[`BotToolSignInAttemptView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L310)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/owned-sign-in.ts#L54)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1803)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-host-sign-in.ts#L90)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/mcp-servers/remote-oauth-loopback.ts#L146)

## `bots.tools.signIn.wait`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L548) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolSignInWait`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L77)
- 返回　[`BotToolSignInAttemptView`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L311)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/owned-sign-in.ts#L84)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1804)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tool-host-sign-in.ts#L271)

## `bots.tools.signInStatus`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L549) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolTarget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L47)
- 返回　[`{ status: string, progress?: BotToolSignInProgress }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L312)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L329)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1805)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L229)

## `bots.tools.update`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L550) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotToolUpdate`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-tools-params.ts#L38)
- 返回　[`{ tool: BotOwnTool }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L313)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/tools/bots-tools.ts#L270)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1806)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/tools/bot-tools-client.ts#L101)

## `bots.update`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L553) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none' } }`

- 输入　[`BotUpdate`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-lifecycle-params.ts#L184)
- 返回　[`{ bot: Bot }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L316)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots.ts#L146)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1809)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L364)
- 关联 [F018](../功能/会话与输入.md#f018-切换-agent)、[F020](../功能/Bot管理.md#f020-暂停-bot)、[F035](../功能/Bot管理.md#f035-项目关联与授权)

## `bots.upNext.seen`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L551) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　[`BotUpNextSeen`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-look-around-params.ts#L45)
- 返回　[`{ seen: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L314)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L173)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1807)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-up-next-unseen.ts#L39)

## `bots.upNext.unseen`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L552) `{ phone: 'execution-host', teammate: 'refused' }`

- 输入　无参数
- 返回　[`{ unseen: Record<string, number> }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L315)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/look-around.ts#L158)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1808)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-up-next-unseen.ts#L11)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-host-per-bot-read.ts#L38)、[前端引用 3](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/runtime/rpc/calls/runtime-rpc-background-read.ts#L52)

## `bots.wishes.ask`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L554) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotWishesAsk`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L44)
- 返回　[`BotWishAsked`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L148)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L95)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1810)

## `bots.wishes.decide`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L555) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotWishesDecide`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L13)
- 返回　[`Record<string, never>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L146)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L74)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1811)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/wishes/BotWishPage.tsx#L72)

## `bots.wishes.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L556) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotWishesList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L7)
- 返回　[`BotWish[]`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L143)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L50)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1812)、[前端引用 1](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/wishes/use-bot-wishes.ts#L22)、[前端引用 2](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/hosts/bot-host-read-store.ts#L78)

## `bots.wishes.say`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L557) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotWishesSay`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L23)
- 返回　[`Record<string, never>`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L147)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L84)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1813)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/wishes/BotWishPage.tsx#L75)

## `bots.wishes.show`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L558) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotWishesShow`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L9)
- 返回　[`BotWishPage`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L144)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L67)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1814)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/wishes/use-bot-wishes.ts#L54)

## `bots.wishes.soulHistory`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L559) `{ phone: 'execution-host', teammate: { class: 'scoped', hostWindow: 'none', member: false } }`

- 输入　[`BotWishesList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-wishes-params.ts#L7)
- 返回　[`{ rows: BotMemoryHistoryView[] }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L145)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/wishes/bots-wishes.ts#L57)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1815)、[前端引用](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/lib/bot-catalog.ts#L425)

## `bots.work.forget`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L560) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotWorkForget`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-work-params.ts#L14)
- 返回　[`{ forgotten: boolean }`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L317)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/bots-work.ts#L45)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1816)

## `bots.work.list`

请求 · `workspace` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L561) `{ phone: 'refused', teammate: 'refused' }`

- 输入　[`BotWorkList`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-work-params.ts#L6)
- 返回　[`BotWorkListResult`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/bots-rpc-results.ts#L318)
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/work/bots-work.ts#L33)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1817)
- 关联 [F004](../功能/任务与审批.md#f004-跟进直交任务)、[F038](../功能/任务与审批.md#f038-查看进度)

## `botShare.provisionPhone`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L328) `{ phone: 'refused', teammate: { class: 'own', hostWindow: 'none', member: true } }`

- 输入　[`BotShareProvisionPhoneParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L31)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L62)、[名称常量](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L19)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1584)

## `botShare.revokePhone`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L329) `{ phone: 'refused', teammate: { class: 'own', hostWindow: 'none', member: true } }`

- 输入　[`BotShareRevokePhoneParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L39)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L77)、[名称常量](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L21)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L1585)

## `sharedBots.phone.accept`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L1410) `{ phone: 'paired-desktop', teammate: 'refused' }` · 源码补录

- 输入　[`SharedBotsPhoneAnswerParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L91)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L105)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L2646)
- 关联 [F113](../功能/设备与节点.md#f113-配对手机)

## `sharedBots.phone.decline`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L1411) `{ phone: 'paired-desktop', teammate: 'refused' }` · 源码补录

- 输入　[`SharedBotsPhoneAnswerParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L91)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L105)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L2647)
- 关联 [F113](../功能/设备与节点.md#f113-配对手机)

## `sharedBots.phone.list`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L1412) `{ phone: 'paired-desktop', teammate: 'refused' }`

- 输入　无参数
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L92)、[名称常量](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L44)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L2648)

## `sharedBots.phone.provision`

请求 · `pairing-admin` · [调用方](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/callers/declared-rpc-callers.generated.ts#L1413) `{ phone: 'paired-desktop', teammate: 'refused' }`

- 输入　[`SharedBotsPhoneProvisionParams`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L101)
- 返回　查处理器返回值，统一结果表未列
- 依据　[处理器](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/main/runtime/rpc/methods/bots/sharing/share-phone.ts#L117)、[名称常量](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/bots/sharing/bot-share-phone.ts#L46)、[参数目录](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/shared/rpc-contract/rpc-params-catalog.generated.ts#L2649)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

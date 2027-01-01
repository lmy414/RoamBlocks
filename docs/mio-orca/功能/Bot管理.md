# Bot 管理的操作与接口

[按功能查](../README.md) · [按接口查](../接口目录.md) · [接入说明](../接入说明.md)

下列情境均为演示。动作、执行者和结果用于讨论，取舍待确认。原标注“已有”只指 Orca。Mio 当前能力以[产品需求](../../产品需求.md#已核对的能力)和实际回执为准。

[F008 对话创建 Bot](#f008-对话创建-bot)、[F014 新建 Bot](#f014-新建-bot)、[F020 暂停 Bot](#f020-暂停-bot)、[F023 导入已有 Bot](#f023-导入已有-bot)、[F035 项目关联与授权](#f035-项目关联与授权)

## F008 对话创建 Bot

**补工具**　已有项目创建接口。缺聊天提案、明确授权及结果回显。仅咨询不创建，允许先建无目录联系人。

**入口**　Mio › 对话　·　**发起方或触发条件**　站长　·　**演示分工**　Mio

| 演示步骤 | 页面或业务结果 |
| --- | --- |
| 起点 | 给手册项目建一个 Bot，负责维护安装说明。 |
| 识别目标 | 确认项目已有授权，未找到同名联系人。 |
| 查看创建结果 | 手册 Bot 已出现在侧栏。从同一主聊能查到它的职责。 |
| 异常或其他分支 | 只问“能不能创建”时仅回答能力，不执行。 |

- Mio 相关方法　[`project.template`](../Mio/项目与任务.md#projecttemplate)、[`project.create`](../Mio/项目与任务.md#projectcreate)、[`project.list`](../Mio/项目与任务.md#projectlist)、[`session.list`](../Mio/会话与计划.md#sessionlist)
- Orca 演示关联的 RPC　[`bots.create`](../RPC/Bot与分享.md#botscreate)、[`bots.roster`](../RPC/Bot与分享.md#botsroster)
- 补充参考的 RPC　[`bots.createOffer`](../RPC/Bot与分享.md#botscreateoffer)、[`bots.list`](../RPC/Bot与分享.md#botslist)
- 桌面桥参考　[`window.api.runtime.call`](../Bridge/终端与运行时.md#windowapiruntimecall)
- 前端示例与说明　[`NativeChatBotCreateOfferCard`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/native-chat/NativeChatBotCreateOfferCard.tsx#L381)、[上游说明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/bots/index.mdx#L1)、[T5 一个 Bot 一个联系人](../接入说明.md#t5-一个-bot-一个联系人)
- 演示分组与原标注　Mio 主聊 · 目标。旧稿参照[第 01 页](../旧页参照.md#p01)、[第 12 页](../旧页参照.md#p12)。

## F014 新建 Bot

**复用服务**　工作台原地弹窗，取消无写入。创建项目同时生成 Bot 和四个长期角色，不再加一个独立 bot.create。

**入口**　侧栏 › Bot › ＋　·　**发起方或触发条件**　站长　·　**演示分工**　Bot 工作区与会话服务

| 演示步骤 | 页面或业务结果 |
| --- | --- |
| 起点 | 主聊草稿还在，准备添加一位手册负责人。 |
| 原地打开 | 名称 手册 Bot · 职责 维护使用说明 |
| 保存并留在这里 | 侧栏增加一个联系人，主聊草稿未丢失。 |
| 异常或其他分支 | 取消后不创建。原地弹窗是 Mio 目标。 |

- Mio 相关方法　[`project.template`](../Mio/项目与任务.md#projecttemplate)、[`project.pickRoot`](../Mio/项目与任务.md#projectpickroot)、[`project.create`](../Mio/项目与任务.md#projectcreate)、[`project.list`](../Mio/项目与任务.md#projectlist)
- Orca 演示关联的 RPC　[`bots.create`](../RPC/Bot与分享.md#botscreate)、[`bots.roster`](../RPC/Bot与分享.md#botsroster)
- 补充参考的 RPC　[`bots.list`](../RPC/Bot与分享.md#botslist)
- 桌面桥参考　[`window.api.runtime.call`](../Bridge/终端与运行时.md#windowapiruntimecall)
- 前端示例与说明　[`NewBotDialog`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/create/NewBotDialog.tsx#L72)、[上游说明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/bots/index.mdx#L1)、[T5 一个 Bot 一个联系人](../接入说明.md#t5-一个-bot-一个联系人)
- 演示分组与原标注　Bot 与会话 · 适配。旧稿参照[第 12 页](../旧页参照.md#p12)。

## F020 暂停 Bot

**补适配**　现有暂停操作针对项目。演示假设已派出的执行者继续运行。实际应分别查询项目能否接新工作、任务是否暂停和运行时回执。

**入口**　商城 Bot › 更多　·　**发起方或触发条件**　站长　·　**演示分工**　Bot 工作区与会话服务

| 演示步骤 | 页面或业务结果 |
| --- | --- |
| 起点 | Bot 正在接收新工作，已有一个执行者。 |
| 暂停 Bot | 运行中的聊天暂停，新工作暂停。已派出的执行者会继续运行。 |
| 查看执行者 | 显示执行者当前状态和独立的停止入口。 |
| 异常或其他分支 | 暂停 Bot 不能算作已停止全部执行者。 |

- Mio 相关方法　[`project.state`](../Mio/项目与任务.md#projectstate)、[`task.list`](../Mio/项目与任务.md#tasklist)、[`task.pause`](../Mio/项目与任务.md#taskpause)、[`task.progress`](../Mio/项目与任务.md#taskprogress)
- Orca 演示关联的 RPC　[`bots.update`](../RPC/Bot与分享.md#botsupdate)、[`orchestration.workerList`](../RPC/会话与编排.md#orchestrationworkerlist)
- 补充参考的 RPC　[`orchestration.workerShow`](../RPC/会话与编排.md#orchestrationworkershow)
- 前端示例与说明　[`BotPausedBanner`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/home-chat/BotPausedBanner.tsx#L12)、[上游说明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/bots/index.mdx#L1)、[补充依据](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/bots/index.mdx#L66)、[T2 同一任务跨入口跟进](../接入说明.md#t2-同一任务跨入口跟进)
- 演示分组与原标注　Bot 与会话 · 已有。旧稿参照[第 12 页](../旧页参照.md#p12)、[第 11 页](../旧页参照.md#p11)。

## F023 导入已有 Bot

**补服务**　现有创建可写基础资料。补来源解析、预览、同名检查和显式确认，不复制登录信息。导入完成卡不等于执行导入。

**入口**　新建 Bot › 导入　·　**发起方或触发条件**　站长　·　**演示分工**　Bot 工作区与会话服务

| 演示步骤 | 页面或业务结果 |
| --- | --- |
| 起点 | 选择本机已有的示例助手。 |
| 预览可导入项 | 显示身份与可用资料，本地凭据不在本次样例中。 |
| 确认导入 | 打开新联系人的主聊，核对资料来源。 |
| 异常或其他分支 | 遇到同名 Bot 先提示，不覆盖原记录。 |

- Mio 相关方法　[`project.create`](../Mio/项目与任务.md#projectcreate)、[`project.list`](../Mio/项目与任务.md#projectlist)
- Orca 演示关联的 RPC　[`bots.import.sources`](../RPC/Bot与分享.md#botsimportsources)、[`bots.import.plan`](../RPC/Bot与分享.md#botsimportplan)
- 补充参考的 RPC　[`bots.import.done`](../RPC/Bot与分享.md#botsimportdone)、[`bots.create`](../RPC/Bot与分享.md#botscreate)
- 前端示例与说明　[`ImportBotDialog`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/bots/create/ImportBotDialog.tsx#L54)、[上游说明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/bots/import.mdx#L1)、[T5 一个 Bot 一个联系人](../接入说明.md#t5-一个-bot-一个联系人)
- 演示分组与原标注　Bot 与会话 · 已有。旧稿参照[第 12 页](../旧页参照.md#p12)。

## F035 项目关联与授权

**补适配**　项目支持 roots 数组。动态桌面写任务仍核验唯一授权根。需按仓库选择目录及任务级绑定，不扩大权限。

**入口**　商城 Bot › 管理范围　·　**发起方或触发条件**　站长　·　**演示分工**　Bot 工作区与会话服务

| 演示步骤 | 页面或业务结果 |
| --- | --- |
| 起点 | 商城需要应用、手册和一份本地资料目录。 |
| 检查已有范围 | 应用和手册已授权，资料目录仍缺读取权限。 |
| 只关联前两项 | 一个 Bot 可管理多个仓库。本次任务只使用应用工作树。 |
| 异常或其他分支 | 未授权目录不参与任务，不能因为同属项目就获得写权限。 |

- Mio 相关方法　[`project.get`](../Mio/项目与任务.md#projectget)、[`project.update`](../Mio/项目与任务.md#projectupdate)、[`workspace.roots`](../Mio/工作现场.md#workspaceroots)、[`task.assign`](../Mio/项目与任务.md#taskassign)
- Orca 演示关联的 RPC　[`projectGroup.list`](../RPC/项目与工作区.md#projectgrouplist)、[`project.update`](../RPC/项目与工作区.md#projectupdate)、[`bots.update`](../RPC/Bot与分享.md#botsupdate)
- 补充参考的 RPC　[`project.list`](../RPC/项目与工作区.md#projectlist)、[`worktree.list`](../RPC/项目与工作区.md#worktreelist)
- 桌面桥参考　[`window.api.projects.update`](../Bridge/项目与工作区.md#windowapiprojectsupdate)、[`window.api.projectGroups.list`](../Bridge/项目与工作区.md#windowapiprojectgroupslist)
- 前端示例与说明　[`BotGeneralSettings`](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/src/renderer/src/components/settings/bots/BotGeneralSettings.tsx#L54)、[上游说明](https://github.com/lmy414/RoamBlocks/blob/1e5b5da26c480f8c8cef00e39672bc01bcf043f2/vendor/orca/docs/site/content/docs/model/multi-repo-projects.mdx#L1)、[T10 多目录、多仓库与工作树](../接入说明.md#t10-多目录多仓库与工作树)
- 演示分组与原标注　Bot 与会话 · 目标。旧稿参照[第 12 页](../旧页参照.md#p12)、[第 10 页](../旧页参照.md#p10)。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

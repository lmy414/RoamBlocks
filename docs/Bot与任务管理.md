# Bot 与任务管理

新建 Bot 时，如果私人会话和联系人记录已创建，但写入联系人标记失败，站长可以在原表单重试。接下来用这个 Bot 交办任务时，Bunny 需要区分聊天内容和执行者回报。

`36218a1` 的对应实现是 [register.ts](../plugins/roamblocks-home/register.ts) 的 `registrationFor`、`register`，以及 [agent.ts](../coordinator/agent.ts) 的 `assignmentStatus`。日常操作见[项目自主运行](项目自主运行.md#交办和查询)。

## 创建重试和同名保护

[创建表单](../plugins/roamblocks-home/create-bot.tsx)挂载时生成 `request`。原表单重试沿用同一编号，重新打开表单会生成新编号。`registrationFor` 核对请求编号、名称、职责、头像和项目数量。`register` 还要确认原私人会话未归档、所属项目唯一且目录仍获授权，才能返回原会话编号。页面随后用 `MyMarks.set` 补写标记。

同名判断由 [contacts.ts](../plugins/roamblocks-home/contacts.ts) 的 `botNameKey` 完成。它先做全半角归一，再去掉首尾空白、折叠连续空白并转小写。`bunny` 是保留名称。用新请求编号创建同名联系人也会被拒绝。联系人名称和页面焦点不参与绑定，直聊目标只来自站长本人的现行标记。

`register` 先用 Pi 的 `makeWorkspace` 创建私人会话，再比对旧文件并原子替换 `contacts.json`。两步不在同一事务中。若会话已建而文件未写成时中断，本机制找不回这次登记，需要先回原工作台核对会话。

## 回报来源

`assignmentStatus` 只给总管调用，执行者无权使用。它从账本取任务和消息，`reports` 只收 `m.task === t.id` 且 `m.author === "worker"` 的已送达回报，暂存回报和聊天记录不会出现。步骤文本只留首行，完整差异保留在任务时间线。筛选条件 `task`、`botId`、`projectId` 和 `state` 取交集，未指定单号时每笔任务只附最近四步，省略 `reports`。

## 适配与验证

旧工作区 `63891f7` 的 `plugins/roamblocks-bunny/people.tsx` 和 `state.ts` 分别提供 `People` 和 `Workspaces.spaceCreate`。沿用请求编号识别重试的做法，当前实现额外核对 Pi 会话和项目授权，防止误认同名联系人。[register.test.ts](../plugins/roamblocks-home/register.test.ts) 覆盖重试分支，[core.test.ts](../coordinator/core.test.ts) 覆盖查询和暂存回报隔离，另有 [test-home-contacts.mjs](../scripts/test-home-contacts.mjs)。以上入口需要在隔离环境运行，正式旧单补证和断电场景尚未实测。

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

# Bot 与任务管理

本文记录旧 Home 联系人登记和 Bunny 的回报查询。Windows 通过独立服务的 `project.create` 登记项目 Bot，不写旧 Home 的联系人文件。

`36218a1` 的对应实现是 [register.ts](../plugins/roamblocks-home/register.ts) 的 `registrationFor`、`register`，以及 [agent.ts](../coordinator/agent.ts) 的 `assignmentStatus`。Pi 工程循环见[项目自主运行](项目自主运行.md#交办和查询)。

## 创建重试和同名保护

[创建表单](../plugins/roamblocks-home/create-bot.tsx)挂载时生成 `request`。原表单重试沿用同一编号，重新打开表单会生成新编号。`registrationFor` 核对请求编号、名称、职责、头像和项目数量。`register` 还要确认原私人会话未归档、所属项目唯一且目录仍获授权，才能返回原会话编号。页面随后用 `MyMarks.set` 补写标记。

同名判断由 [contacts.ts](../plugins/roamblocks-home/contacts.ts) 的 `botNameKey` 完成。它先做全半角归一，再去掉首尾空白、折叠连续空白并转小写。`bunny` 是保留名称。用新请求编号创建同名联系人也会被拒绝。联系人名称和页面焦点不参与绑定，直聊目标只来自站长本人的现行标记。

`register` 先用 Pi 的 `makeWorkspace` 创建私人会话，再比对旧文件并原子替换 `contacts.json`。两步不在同一事务中。若会话已建而文件未写成时中断，本机制找不回这次登记，需要先回原工作台核对会话。

## 回报来源

`assignmentStatus` 只给总管调用，执行者无权使用。它从账本取任务和消息，`reports` 只收 `m.task === t.id` 且 `m.author === "worker"` 的已送达回报，暂存回报和聊天记录不会出现。步骤文本只留首行，完整差异保留在任务时间线。筛选条件 `task`、`botId`、`projectId` 和 `state` 取交集，未指定单号时每笔任务只附最近四步，省略 `reports`。

## 适配与验证

旧工作区 `63891f7` 的 `plugins/roamblocks-bunny/people.tsx` 和 `state.ts` 分别提供 `People` 和 `Workspaces.spaceCreate`。沿用请求编号识别重试的做法，当前实现额外核对 Pi 会话和项目授权，防止误认同名联系人。[register.test.ts](../plugins/roamblocks-home/register.test.ts) 覆盖重试分支，[core.test.ts](../coordinator/core.test.ts) 覆盖查询和暂存回报隔离，另有 [test-home-contacts.mjs](../scripts/test-home-contacts.mjs)。以上入口需要在隔离环境运行，正式旧单补证和断电场景尚未实测。

---

## 本地 main 分叉版本（合并前原文保留）

早期 RB-002 的[原始记录](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/Bot与任务管理.md#本地-main-分叉版本合并前原文保留)保存旧表单、早期候选与隔离复测。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

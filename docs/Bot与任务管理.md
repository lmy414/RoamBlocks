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

---

## 本地 main 分叉版本（合并前原文保留）

# 新建 Bot 与管理任务

## 本地问题单 RB-002

站长需要先建 Bot，再决定交办什么。0.3.0 的每单都有独立执行会话。RB-001 已在工作树中加入了项目与默认负责人，但仍要交办第一单才会登记。已有委托的负责人和执行会话不能因新增 Bot 而改变。

本单已集成到 0.3.1。正式版本及隔离实测见[体验记录](体验记录.md)。新建入口为 `Rail` → `CreateBot` → `Home.create` → `register`，创建 Pi 私人会话并设置站长的 Lead 标记。交办时由 `Home.send` 核对项目与 Bot，协调服务按单保存 `target`。见[当前分工](../TASKS.md)。下面记录在这条路径上补充的创建重试、原单补证和 Bunny 进度查询。只用一套联系人和一套任务账本。

## 实现依据和边界

基线为 RoamBlocks 0.3.0 [第 56 次应用](体验记录.md#本机热更新)及工作树中的 [RB-001](RoamBlocks自迭代.md#源码依据与检查范围)。已核对下列本仓库实现。引用版本为 Bunny 0.2.0 的固定提交 `63891f7247314ee7e4d8c32302ca15f6bcad1ba2`。沿用仓库 MIT 许可，不引入新依赖或第三方源码。

| 位置 | 参考实现与本单适配 | 复核场景 |
| --- | --- | --- |
| [people.tsx](../plugins/roamblocks-home/people.tsx) 的 `Rail`、[create-bot.tsx](../plugins/roamblocks-home/create-bot.tsx) 的 `CreateBot`、[contacts.ts](../plugins/roamblocks-home/contacts.ts) 的名称检查与 [contract.ts](../plugins/roamblocks-home/contract.ts) 的 `Home.create` | [People 的 Create 和 toggle](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/people.tsx#L70-L164) 保留重试编号并单独写个人标记。沿用此做法，提交前也检查侧栏中只带 Lead 标记的联系人。 | 同名旧会话不能被覆盖。创建成功而写标记失败时，可在原表单重试。 |
| [register.ts](../plugins/roamblocks-home/register.ts) 的 `register` 与创建请求检查、[directory.ts](../plugins/roamblocks-home/directory.ts) 的 `readBook` | [Workspaces.spaceCreate](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.ts#L52-L142) 在事务内按请求与内容复用记录。[link](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.ts#L190-L212) 用标识确认归属。沿用本机联系人文件和写入前比对，创建编号只保存在站长私有文件。Pi 建会话和文件替换仍分两步。 | 首次登记、原样重试、同号改名、重名、目录失效及跨站长访问。 |
| [ledger.ts](../coordinator/ledger.ts) 的 `activity` 和 `Ledger.accept`、[contract.ts](../plugins/roamblocks-home/contract.ts) 的 `Task` 与 [server.ts](../plugins/roamblocks-home/server.ts) 的 `Home.send` | [Queue.create](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/queue.ts#L295-L346) 将目标记入请求。[assignment_send](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/tools.ts#L275-L304) 只在原单有目标时重新核对关联。[站长准入](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/server.ts#L9-L56) 沿用 [0.3.0 桥接](本机发布.md#总管和安装器的依据)。以单内 `target` 区分 Pi 联系人和早先 RB-001 本地编号，补证不能换绑。 | 有无本地负责人两种旧单均能原人补证。新单失去关联、身份不符或过期时不能续派。 |
| [agent.ts](../coordinator/agent.ts) 的 `openActor` 和 `assignment_status` | [assignment_list、assignment_summary](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/tools.ts#L275-L285) 区分列表和单笔事件。[Board](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/board.tsx#L60-L89) 组合筛选。本站仍只向 Bunny 注册原只读工具。仅从账本的任务和已送达回报中查询。 | 对照未筛选、按 Bot 和状态筛选、单笔查询及没有命中。聊天与暂存回报不可见。 |
| [register.test.ts](../plugins/roamblocks-home/register.test.ts) 的重试、冲突与旧联系人场景 | 沿用 [People 的失败重试](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/people.test.tsx#L155-L181) 和[事项请求测试](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.test.mjs#L12-L66)。直接传入虚构联系人档案，验证创建前的分支。 | 不使用真实工作区或个人标记。 |
| [core.test.ts](../coordinator/core.test.ts) 的新增回归场景 | [事项重放、无效输入及重开](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.test.mjs#L12-L66) 和[队列轮次与事件](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/queue.test.mjs#L87-L132)。复用现有临时目录、SQLite 和本机模拟模型，保留 RB-001 测试。 | 使用虚构站长和委托，重开同一临时库。不得拿正式账户或两笔原单做试验。 |

创建时 `botNameKey` 统一全半角、大小写和连续空白，仅用于发现重名。`registrationFor` 对照请求编号、名称、职责、头像和单一项目记录，`register` 再核对实际项目。查询时 `openActor` 把 `TaskFilter` 交给 `assignmentStatus`。先取单内保存的名称，只有项目和 Bot 编号均吻合时，才使用 RB-001 的本地项目名称与负责人作为缺省值。这使同一项目第二位 Bot 的任务也能查到正确的名字。

## 最短试用路径

1. 在隔离副本的「联系人」旁点「新建 Bot」。选头像，名称填「排期助手」，职责填「核对时间和依据」，勾选已批准的 RoamBlocks 文件夹，点「创建 Bot」。预期出现一位联系人，没有新任务。点「直聊」进入私人会话。
2. 返回 Bunny，点「交办」，核对 Bot 和项目。保持只读，填「核对 TASKS.md 第一项，列出待验证内容和出处」并点「确认交办」。在顶部按 Bot 或项目筛选，点消息下的状态行查看步骤。
3. 等回报后退回补证，核对原执行者、下一轮编号和上轮回报。问 Bunny「这单前两轮分别回报了什么」。核对建议后，由站长决定是否填写依据验收。普通发送、切换筛选和查进度均不建单。

### 重试和查找

- 每次打开表单生成一个 `request`。站长私有的 `contacts.json` 以 `createRequest` 保存成功登记的编号。若个人标记未写成，保留原表单和资料再试。服务端仍会核对主会话是否私有、未归档并属于原项目。重新打开表单会生成新编号，已有同名资料时先核对原会话。若 Pi 已建会话但联系人文件尚未写成时发生中断，不能凭本机制找回该次登记。先从原工作台核对会话，避免重复创建。
- 新单的 `usesContact` 取自账本中的 `target`。老单可能已有 RB-001 的 `botId`，补证仍回原执行者。新单的目标丢失时拒绝补证。同名不会改变旧单归属。
- `assignment_status` 支持按 `botId`、`projectId`、`state` 和完整任务编号 `task` 取交集。列表保留最近四步。指定单号时读取各轮步骤首行和已送达的执行者回报。完整多行差异仍在任务时间线中。候选版只在 Bunny 的只读查询中增加状态条件，首页顶部沿用 Bot 和项目筛选。

## 复核方法与当前记录

本单在工作树核对源码、编辑和回读，新增三项创建测试与两项协调层测试。工程会话报告的隔离结果见[任务记录](../TASKS.md#2026-12-29-工程试点)。本单没有独立运行命令或操作正式账户。尚未实测 Pi 建会话后写联系人文件前断电、写个人标记后回执丢失、正式旧单补证及站长日常体验。

以下为[隔离复核](本机发布.md#隔离验证)的命令，使用本机 Node 26 和已安装的开发依赖。

```sh
node --test coordinator/core.test.ts plugins/roamblocks-home/register.test.ts scripts/test-home-contacts.mjs
node coordinator/node_modules/typescript/bin/tsc -p coordinator
node plugins/roamblocks-home/node_modules/typescript/bin/tsc -p plugins/roamblocks-home
```

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

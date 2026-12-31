# RoamBlocks 自迭代

一笔从 0.3.0 保留的只读任务在升级后收到补证要求。账本必须找到原执行者，核实委托身份，再把任务推进到下一轮。

`36218a1` 的对应实现是 [ledger.ts](../coordinator/ledger.ts) 的 `engineerName`、`Ticket`、`ensureProject`、`checkProject`、`match`、`activity`、`Ledger.accept`、`settle` 和 `flush`。任务从交办到回收的流程见[任务会话](任务会话.md#从交办到回报)。

## 0.3.0 兼容

`Ticket` 保留执行者 `worker`、轮次 `round` 和 `assignerSessionId`。对于缺少 `projectId` 和 `botId` 的旧单，`checkProject` 跳过这两个标识的比对。带有其中任一字段时，两个标识都须匹配。账本一旦绑定目录，连旧单也要核对目录身份。`ensureProject` 在账本未绑定且调用方不提供目录时直接返回，所以只操作账本的调用仍能处理 0.3.0 数据。

`activity` 的 `usesContact` 只在任务带 `target` 时为真，RB-001 发出的 `botId` 不代表 Pi 联系人。0.3.2 把每个工作树键解码为 `[project, bot, id, label]`，`taskTreeId` 因此返回 `[null, null, id]`，让自动工作树在回退后保持不可见。

## 身份与轮次

项目 Bot 拥有交办，每单仍分配独立的 `worker`。`match` 同时比对任务、工作树、项目、Bot、轮次、执行者和 `sameAssignment`，任一项不符就报“委托身份或轮次不匹配”。

`Ledger.accept` 对同一请求编号核对原始参数。参数相同则返回，变化则拒绝。退回补证只适用于待验收或受阻的原任务。原交办会话、轮次和项目身份通过核对后，轮次加一，清除当前回报并重新排队。旧轮次的迟到结果无法写入新一轮。

`settle` 只接收执行中、身份匹配且未重复的回报。普通只读任务先进入 `pending`，`flush` 等总管空闲后送达。受阻的任务不触发核对，成功回报进入 `review` 等待验收。带 `delivery` 的开发任务直接走 `recordDelivery`，升级前暂存的开发回报也能在总管忙时处理。

## 适配与验证

旧工作区 `63891f7` 的 `plugins/roamblocks-bunny/queue.ts` 用 `Queue.create` 建立委托。当前实现把项目、Bot、轮次和待送回报放进同一 SQLite 账本，重启后仍可核实原任务。用 [core.test.ts](../coordinator/core.test.ts) 的 `Owner and round gates` 和 `An existing 0.3.0 assignment keeps its original worker and scope` 用例复核，命令是 `node --test coordinator/core.test.ts`。正式账本上的旧单补证尚未实测。

---

## 本地 main 分叉版本（合并前原文保留）

# RoamBlocks 自迭代项目

项目沿用当前 RoamBlocks 仓库。由[RoamBlocks 工程 Bot](RoamBlocks工程Bot.md)负责实现，Bunny 负责跟进，站长决定范围与验收。工作台当前基线见 [0.3.0 体验记录](体验记录.md)。第一期仍待站长试用。这里记录本单的工作范围，不变更阶段状态。

## 0.3.1 的入口

在联系人旁登记私人会话和项目，步骤见[工程 Bot](RoamBlocks工程Bot.md)。Bunny 在确认交办时核对已登记的联系人和项目。每单独立执行，复用负责人身份。下文保留 RB-001 的开发过程和 0.3.0 限制。当前操作及检查见[本机发布](本机发布.md)。

## 首轮问题单 RB-001 · 同一项目的两次交办由谁负责

**现象**　连续两次在 Bunny 选择「交办 · RoamBlocks」。0.3.0 的 `Ledger.accept` 给每一单创建不同的 `worker`。任务能找回自己的会话，缺少跨单保留的项目和负责人记录。把两单指向同一份会话数据库会把前一单的上下文带进后一单。

**目标**　首次明确交办时，在本站原账本的一次事务中先登记工程 Bot，再登记 RoamBlocks 项目并把本单关联到它。后续任务复用同一身份。执行会话、工具和回报按任务隔离。此处的编号只在独立协调服务内使用，不可当成 Pi 的联系人或项目工作区 ID。

- 触发沿用站长在 Bunny 的「确认交办」。启动、浏览、普通聊天和状态查询均不建单。同一请求原样重放不产生第二单。按现有队列逐单执行，补证回原会话。
- 目录取自本机既有配置的 `project`。禁止从消息、联系人标题或当前焦点取目录。写入仅沿用本单的明确选择。不得继承上一单的授权。
- 交付须对照源码、附测试与实际结果，回报不足时退回补证。保留独立审查、站长验收和本机升级这几个步骤。受阻、待验收或未获后续交办时停下。无定时唤醒、自动派单、自动合并或发布。

这是一份仓库内的问题单。本轮未向外部平台建 Issue 或提交 PR。进展见[候选记录](体验记录.md)。

### 如何确认登记生效

候选协调服务从 `config.project` 取得本机工作树。新任务受理后，展开任务时间线，应有一行显示项目和工程 Bot 的名称及各自编号前六位。步骤标题里的执行者编号仍然逐单变化。完整归属以 `Ledger.view().project` 和任务的 `projectId`、`botId` 为准。`worker` 标识本单的 Pi Durable 执行会话，也参与回报归属核对。补证时三个编号都应保留。旧任务不补填 Bot 身份。

仅在本机账本里保存目录核对信息。若登记后的工作树被移动或替换，停下核对原目录。不要通过删除账本重新登记。运行中恢复失败会给出受阻原因。新交办在受理前遭拒时，现用首页只显示通用的送达异常并保留草稿。

### 首轮回报异常 · 受阻后仍有下一份回报

按 0.3.0 的 `Service.wake` 和 `Ledger.flush` 走读，Bunny 忙时两单分别结算为受阻和成功。空闲后只取最早一份。受阻回报不产生核对轮，若此时没有活跃任务，后面的成功回报会留在暂存区，直到下一次唤醒。此为静态推演，未在正式实例复现。

本轮同时覆盖这个场景。聊天期间不插入回报。空闲时按结算顺序交付连续的受阻回报，遇到成功回报只启动一轮核对。重开后不得重复投递。核对建议不代替站长验收。

## RB-001 早期候选的试用路径

1. 在本机 Pi 的原工作台核实专用私人会话，按[工程 Bot 档案](RoamBlocks工程Bot.md#身份核对)标记。先核对已有项目是否指向当前仓库，匹配就复用。缺少时通过 Pi 的项目入口选取已有仓库目录，保留原仓库和历史。
2. 首页展开文件夹须有站长本人对应的主会话、Pi 项目标识和已批准的本机目录，见[本机身份与授权](../plugins/roamblocks-home/README.md#本机身份与授权)。0.3.0 首页只读这份关联。旧总管的「创建事项」只会写入旧账本。联系人和独立协调服务尚无经过核实的身份映射，不能按同名自动绑定。
3. 在隔离候选中先普通发送「这个项目的进度如何」，再用「交办」只读提交「核对 TASKS.md 第一项，列出尚未验证的内容和出处」。确认普通聊天不建单，交办只出现一次，展开执行步骤可见负责人。
4. 重开隔离服务，再只读交办「核对本机发布文档中的回退基线，附出处」。两单应有相同的项目和负责人编号、不同的执行会话。对第一单退回补证，核对仍由第一单原会话执行。不得自行点击验收。

## 源码依据与检查范围

基线为 RoamBlocks 0.3.0 第 56 次应用，构建摘要见[体验记录](体验记录.md#本机热更新)。以下固定提交来自本仓库，已对照工作树中的具体实现。沿用仓库 MIT 许可，无新增依赖或第三方源码。

| 改动位置 | 固定版本实现与适配 | 验证目标 |
| --- | --- | --- |
| [ledger.ts](../coordinator/ledger.ts) 的 `engineerName`、`Project`、`Ticket`、`Book`、`ensureProject`、`Ledger.accept`、`match`、`activity` 和 `view` | [Bunny 0.2.0 的 Workspaces.spaceCreate](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.ts#L105-L143) 在事务中核对请求、复用已建记录。[link](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.ts#L190-L209) 拒绝把一个会话绑到别处。[Queue.create](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/queue.ts#L295-L346) 分开保存事项、目标和执行身份。本站复用现有账本事务及请求校验，只登记一个项目及其工程 Bot，保留每单独立的 `worker`。 | 旧单保留原归属，首单与身份同时写入或回滚，重放不重复，错误身份不能回报。 |
| [service.ts](../coordinator/service.ts) 的 `Service` 构造、`command`、`run`，[ledger.ts](../coordinator/ledger.ts) 的 `ProjectUnavailable`、`directoryIdentity`、`checkProject`、`Ledger.executing` 和 [project.ts](../coordinator/project.ts) 的 `projectAction` | [TaskTrees.prepare](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L268-L309) 重开时核对原目录。[identity 和 verify](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L152-L178) 核对目录的设备和文件编号。沿用[现有本机项目配置](../scripts/release.mjs#L180-L219)，不创建 Git 工作树，不向页面传递本机路径。 | 目录更换后拒绝跨目录沿用，授权仍逐单核对。 |
| `coordinator/agent.ts` 的 `openActor` | [messageFor](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/transport.ts#L29-L46) 仅为当前任务组合角色、目标和标准。复用 [0.3.0 的独立工具表](本机发布.md#总管和安装器的依据)和按执行者分库的 Pi Durable 会话。新增固定项目角色说明，保留总管的只读查询。 | 两单不串上下文，补证沿用原会话，私人会话内容不进入任务。 |
| `coordinator/ledger.ts` 的 `Ledger.flush`、`coordinator/core.test.ts` 的连续回报用例 | [Bunny 0.2.0 的 collect 和 record](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/transport.ts#L259-L325) 按来源和轮次登记一批回报，跳过已消费的回复。[Queue.report](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/queue.ts#L401-L420) 按事件去重。本站沿用 0.3.0 存好的结算记录，按顺序推进到第一个需要核对的回报，继续由 [Service.wake](../coordinator/service.ts#L37-L61) 串行处理。 | 暂存受阻、成功、受阻三份回报。重启后在原聊天结束前不插入，之后三份各出现一次，只给成功项发起核对。 |
| `coordinator/core.test.ts` | 沿用 [0.3.0 的隔离用例](../coordinator/core.test.ts#L14-L97)、[事项重开和冲突测试](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/state.test.mjs#L121-L161) 和[目录替换测试](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.test.mjs#L106-L129)。只用临时目录、虚构输入和本机模拟模型。 | 核对身份、重放、授权隔离、拒绝错投及旧单兼容。 |

在获准的隔离环境按[本机发布的验证方法](本机发布.md#隔离验证)检查。以下为待运行命令。

```sh
node --test coordinator/core.test.ts scripts/test-home-contacts.mjs
node coordinator/node_modules/typescript/bin/tsc -p coordinator
```

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

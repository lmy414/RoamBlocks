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

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

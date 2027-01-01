# 事后分析：任务看板渲染测试首帧越界

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-019 |
| 级别 | P3 流程问题 |
| 影响 | 两次 Windows 持续集成任务中断，无数据丢失 |
| 发生时间 | 第三阶段 Windows 持续集成检查 |
| 修复 | [#280](https://github.com/lmy414/RoamBlocks/issues/280) |

## 发生了什么

`TestLiveTasksRenderAndCapture` 在 `live_tasks_test.go:510` 创建右栏看板的 Tester 时出现 `index out of range [22] with length 22`。这是继项目会话和终端渲染之后，又一处测试夹具没有统一回调调度。

| 阶段 | 事件 |
| --- | --- |
| PR #279 | [首次检查失败](https://github.com/lmy414/RoamBlocks/actions/runs/53086726900/job/164388795503)，故障在右栏看板首帧。 |
| PR #247 | [再次检查失败](https://github.com/lmy414/RoamBlocks/actions/runs/53087581660/job/164391644484)，用例、行号和报错相同。 |
| #280 首笔 | 为看板渲染夹具安装队列，补右栏更新和详情关窗断言。 |
| #280 第二笔 | 用同一队列修正交办输入隔离夹具，补看板刷新、切页和关窗断言。 |

## 根因

[旧夹具](https://github.com/lmy414/RoamBlocks/blob/ca4dd8e797e4afad5b335de5b2052bda5ea8bb32/apps/desktop/live_tasks_test.go#L492-L521)在 `Refresh` 和 `OpenTask` 前没有设置界面调度器。[`Call`](https://github.com/lmy414/RoamBlocks/blob/ca4dd8e797e4afad5b335de5b2052bda5ea8bb32/apps/desktop/live_client.go#L446-L459) 在后台发起请求。缺少调度器时，[`dispatchUI`](https://github.com/lmy414/RoamBlocks/blob/ca4dd8e797e4afad5b335de5b2052bda5ea8bb32/apps/desktop/live_client.go#L322-L346) 会直接在后台执行回执。[`liveTaskStore`](https://github.com/lmy414/RoamBlocks/blob/ca4dd8e797e4afad5b335de5b2052bda5ea8bb32/apps/desktop/live_tasks.go#L494-L550) 更新数据后才调用 `bump` 更新信号。因此，读到任务和步骤后，后台仍可能更新信号。[MyGo 的界面上下文栈](https://github.com/lmy414/RoamBlocks/blob/c330d22c8f28c07a7a723cdf8092e1760a0f2563/vendor/mygo/ui/engine.go#L1517-L1547)由信号与渲染共用，后台更新可能撞上 Tester 首帧。故障栈无法确认恰好重叠的是哪条回执。

[正式窗口](https://github.com/lmy414/RoamBlocks/blob/ca4dd8e797e4afad5b335de5b2052bda5ea8bb32/apps/desktop/main.go#L178-L188)先设置 `ui.Current().Post`，再发起刷新。#280 在测试中复用同仓队列，由绘制的 goroutine 消费。测试仍使用 2 秒限时，未就绪就报错。结束时先关闭客户端，再关闭最后一个 Tester，最后取出旧回调。关闭的客户端不会执行这些回调。

## 站长受到的影响

无。失败只发生在自动测试，没有操作正式窗口、真实任务或存档。

## 经验教训

数据就绪不代表信号更新结束。挂载实时界面的测试要在发出请求前配置调度器。等待就绪时，应由绘制的 goroutine 消费回执，并在关闭时验证迟到回执不会写入状态。

## 预防措施

已落地：

- [x] `TestLiveTasksRenderAndCapture` 覆盖右栏刷新、全局看板和宽窄详情。原断言与截图保留。
- [x] 详情关闭前留下一个更新，分别断言队列尚未消费，以及关窗后取出也不改写详情状态。
- [x] `TestLiveTaskInputIsolationAndPreservation` 原先也在未安装调度器时刷新，随后直接挂载交办页 Tester。未确认它触发过越界。第二笔修复使它沿用同一队列，在回执消费后核对刷新结果和草稿，并在关窗后核对项目选择未被旧回调改写。

## 相关文件

- [任务看板测试](../apps/desktop/live_tasks_test.go)
- [模块验证与回退](../apps/desktop/docs/实时任务与看板接入.md#看板渲染测试调度280)
- [PM-018 终端渲染测试](https://github.com/lmy414/RoamBlocks/blob/03fcce0d3ba61d0ca86dd0b4fef1d0c16a70453c/postmortem/018-terminal-render-scheduling.md)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

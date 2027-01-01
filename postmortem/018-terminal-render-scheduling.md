# 事后分析：终端渲染测试首帧越界

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-018 |
| 级别 | P3 流程问题 |
| 影响 | 桌面组合测试中断，没有数据丢失 |
| 发生时间 | 2027-01-01，第三阶段组合测试期间 |
| 修复 | [#275](https://github.com/lmy414/RoamBlocks/issues/275) |

## 发生了什么

组合测试在 `TestLiveTerminalUIRenderAndCapture224` 挂载 Tester 时失败。第一帧的 `ui.pop` 报 `slice bounds out of range [1:0]`。原用例定向重跑 15 次通过，未复现故障。这次与 #237 主聊、#240 项目会话的缺口同类：测试在后台回执仍可能写入信号时渲染或关闭窗口。

## 时间线

| 阶段 | 事件 |
| --- | --- |
| 组合提交 `69678ee` | 集成测试在终端首帧中断。 |
| 初步排查 | 原用例定向重跑 15 次未复现。临时改用队列后，组合测试通过。 |
| #275 | 在主线 `457f3c6` 复查同一夹具，为两处终端渲染用例统一调度与清理。 |

## 根因

[旧夹具](https://github.com/lmy414/RoamBlocks/blob/457f3c608e5a2d71a68416ca1ba457ba3c0c4fd8/apps/desktop/live_terminal_test.go#L494-L530)没有为 `liveClient` 安装调度器。`dispatchUI` 因此在后台直接执行流和请求回调。`applyStreamEvent` 持锁更新 `lastSeq`，解锁后才调用 `touch`。等到序号满足条件只能证明数据已更新，不能证明信号更新已结束。此时挂载 Tester，后台更新就可能与首帧共用 MyGo 的上下文栈。故障栈定位到首帧，无法确认是哪条回调恰好重叠。

同文件的 `TestLiveTerminalViewportFollowsPaneDrag` 已使用测试队列，但先关 Tester，再关闭客户端。这次同步调整顺序，先关闭客户端和终端状态，再释放 Tester。关窗后即使取出旧回调，客户端也会丢弃它们。

## 站长受到的影响

无。故障只在隔离测试中观察到，未接触站长的窗口、会话或存档。

## 经验教训

数据互斥锁不能代替界面线程调度。异步渲染夹具要在启动工作前安装调度器，并由渲染测试的同一 goroutine 消费。定向重跑没碰到崩溃，也不能证明回调顺序正确。

## 预防措施

已落地：

- [x] `newLiveTerminalRenderFixture` 在挂载前后使用同一队列，统一关窗顺序。无窗口用例不受影响。
- [x] `TestLiveTerminalUIRenderAndCapture224` 用合成流的派发回执核对消费时点。它检查挂载前后事件都不会提前应用，并确认关窗时已入队的 `exit` 不会改写状态。移除调度器的对照测试在首帧前确定失败。

待办：无。本单未扩大到其他渲染夹具。

## 相关文件

- [终端渲染测试](../apps/desktop/live_terminal_test.go)
- [终端模块的验证与回退](../apps/desktop/docs/受限终端接入.md#终端渲染测试调度)
- [#237 主聊调度修复](https://github.com/lmy414/RoamBlocks/commit/fec1fdc56d1c70a83dec78130f84429df072f251)
- [#240 项目会话调度修复](https://github.com/lmy414/RoamBlocks/commit/2c9e1c1f6a8b6356112374207f7c1206ce094dbf)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

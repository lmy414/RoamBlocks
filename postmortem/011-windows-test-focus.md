# PM-011 Windows 后台测试抢占焦点

| 项目 | 记录 |
| --- | --- |
| 级别 | P2，打断当前输入 |
| 时间 | 2026-12-30 04:00（UTC+8） |
| 影响 | 站长在其他窗口操作时，Windows Terminal 打开新标签并切到前台。 |
| 基线 | 本机 0.3.13 对应的 [8044229](https://github.com/lmy414/RoamBlocks/tree/80442298b292b057031ac8a0b09c4ecff7eb919c) |
| 修复 | `fix/windows-test-focus`，在隔离工作树验证 |

## 经过

站长反馈每次启动测试都弹出终端。首次修复给直接启动的子进程加了隐藏参数。监听测试运行时前台没有切到终端，其他工作树同时运行时仍能看到窗口。测试结束后的 75 秒内，系统又记录了 7 次切到终端。单看前台窗口无法把这些事件归到某个测试。

隔离浏览器第一次运行时，候选副本缺少 `isolated-runs.mjs`。补齐后，桌面侧栏断言仍用 0.3.11 的 196 px。沿用[打包修正](https://github.com/lmy414/RoamBlocks/blob/7db2f758af8eeabfec09639eff2fb95f0f54e580/scripts/test-home-update.py#L68-L76)和[尺寸修正](https://github.com/lmy414/RoamBlocks/blob/da7fdf5f42c51372b3ac08be7a03c8effce50660/scripts/test-home-update.py#L169-L178)，与[安装清单](../scripts/release.mjs#L328)和[现有侧栏](../plugins/roamblocks-home/home.module.css#L162-L169)核对。默认字号下 `16rem` 对应 256 px。完整场景随后通过。

## 原因与修复

| 入口 | 旧版行为和依据 | 改动 |
| --- | --- | --- |
| [Windows 测试入口](../scripts/test-windows.pyw) | 后台直接启动 `node.exe` 或 `python.exe` 时，子进程中的隐藏参数无法控制第一层窗口。[CPython 3.13.15](https://github.com/python/cpython/blob/v3.13.15/Lib/subprocess.py#L1554-L1561) 在 `Popen._execute_child` 中把 `creationflags` 传给 `CreateProcess`。 | 直接用 `pythonw.exe` 运行 `main`。以 `CREATE_NO_WINDOW` 启动测试，独立日志记录输出和退出码。 |
| [组合测试](../github-loop/checks.mjs#L124-L152) | `checkCandidate` 原先只隐藏外层 Node。Node 26.15.1 的[测试运行器](https://github.com/nodejs/node/blob/v26.15.1/lib/internal/test_runner/runner.js#L585-L595)按文件调用 `spawn`，缺少 `windowsHide`。 | `runNodeTests` 在 Windows 上逐文件启动隐藏进程。每个进程只执行一个文件，传入 `--test-isolation=none`，保留进程隔离、并发 3 和整组 300 秒时限。其他平台仍用 Node 的测试运行器。手工入口[同样调用这个函数](../scripts/test-node.mjs)。 |
| [浏览器回归](../scripts/test-home-update.py)和[项目循环](../scripts/test-project-loop.py#L167-L176) | `run`、`exercise` 中的 `git`、监听入口和 `ProjectLoop.check` 中的 `invoke` 沿用 Python 默认创建参数。浏览器的无头选项只管浏览器窗口。 | 给 Node 和 Git 指定 `CREATE_NO_WINDOW`。监听入口只跑一个测试文件，关闭 Node 的二次派生。保留原有输入、超时、输出和失败检查。 |
| [监听进程](../plugins/roamblocks-home/loop.ts#L8-L28)和[首页服务](../plugins/roamblocks-home/server.ts) | `supervise`、`Bridge.start` 和 `installedTool` 的 `fork` 仅设置了标准流与进程间通信。[Node 26.15.1](https://github.com/nodejs/node/blob/v26.15.1/lib/child_process.js#L145-L179)将选项交给 `spawn`。本机 [Pi Roam 1.11.0](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/runner/worker-process.ts#L148-L157) 的 `WorkerProcess` 已使用 `windowsHide`。 | 复用 `ForkOptions` 与 `SpawnOptions` 的类型组合。三个入口共用 `workerOptions`，保存原有通信、授权和退出处理。 |
| 门禁、发布与单测 | [交付服务的 `guard`](https://github.com/lmy414/RoamBlocks/blob/80442298b292b057031ac8a0b09c4ecff7eb919c/coordinator/delivery.ts#L18-L39)已有 `windowsHide`，但其下的 Git 调用和部分测试缺少参数。 | [门禁](../scripts/guard.mjs#L53-L55)与[发布](../scripts/release.mjs#L30-L36)的 `git`、[交付](../coordinator/delivery.test.ts)、[循环](../coordinator/loop.test.ts)、[记忆](../coordinator/memory.test.ts)、[工作树](../plugins/roamblocks-bunny/worktree.test.mjs)、[监听](../plugins/roamblocks-home/wake.test.ts)和[候选检查](../github-loop/checks.test.mjs)的 Node 与 Git 子进程都传入 `windowsHide`。 |

这些改动使用本机运行时选项和原有接口。参考源码只用于核对行为，无新增依赖或上游文件。

## 验证与预防

- [x] 使用 Windows、Node 26.15.1、Python 3.13.15 和 Pi Roam 1.11.0。`pythonw.exe -I scripts/test-windows.pyw node plugins/roamblocks-home/register.test.ts` 通过 3 项。换为故意失败的临时用例后，日志保留断言和 `exit=1`。两次运行共采样 383 次，前台窗口未切换。
- [x] 设置 `RB_TEST_BOT=listener` 后执行 `pythonw.exe -I scripts/test-windows.pyw browser`。退出码为 0，4,538 次前台采样未发生切换。默认浏览器场景验证损坏包拒绝、升级、草稿恢复和回退。`loop` 场景验证监听、交办和回报。两次完整场景均收到完成标记。
- [x] `node scripts/test-node.mjs` 分两组运行 8 个文件，36 项通过。第一组 25 项执行期间有终端切到前台。第二组 11 项的 2,542 次采样中，前台保持稳定。[候选检查测试](../github-loop/checks.test.mjs)核对每个测试文件的隐藏参数，并用临时脚本验证 Windows 入口、日志与失败退出码。
- [x] [工程规范](../docs/工程规范.md#门禁)列出 Windows 后台入口。复测前确认实际命令和工作树版本。旧脚本和外层命令行工具仍可能创建窗口。
- [ ] 正式工作台的后台任务和其他工作树仍需各自采用该入口。需在实际使用时核对启动进程和前台窗口，确认站长的输入是否保持连续。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

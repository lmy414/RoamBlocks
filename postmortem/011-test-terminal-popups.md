# 事后分析：测试期间反复弹出终端打断使用

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-011 |
| 级别 | P3 流程问题 |
| 影响 | 站长正常使用被打断，没有数据丢失 |
| 发生时间 | 2026-12-30，本轮集成测试期间 |
| 修复 | `e94a2be`（子进程静默）、`8cfa0a3`（规范与决策记录）、本轮 `scripts/test-quiet.test.mjs` 回归 |

## 发生了什么

本轮集成会话在独立工作树里跑隔离发布测试和本地门禁。站长反馈期间反复有终端窗口弹出，打断正常使用。

可确认的事实有两条：为长命令另开过显式的进度终端；长命令断连后反复调用过命令。

没能确认的是弹窗来自哪个进程。没有逐进程记录，候选包括 Python `subprocess` 启动的 node 与 git、夹具 Pi 服务的工作进程和无头浏览器，不能把原因写成其中某一个。

站长随后要求全程后台。本篇只记录可核对的执行方式和站长反馈，不推断站长当时的其他使用状况。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 本轮第 2、3 轮 | 隔离发布测试各跑一次，期间多次调用长命令并重试 |
| 站长反馈后 | 核对测试入口的子进程参数，定位到两处没有静默标志 |
| 打包集成 | 改在 Windows 独立非活动桌面、无控制台的方式重跑默认隔离发布测试，通过 |
| 收尾 | 加入固定入口的静默回归并纳入 CI |

## 根因

### 问题一

**位置**：`scripts/test-home-update.py` 的 `run()`、`git()` 和监听回归分支

问题代码：

```python
p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=100)
```

修复后的代码：

```python
p = subprocess.run([NODE, *args], cwd=ROOT, capture_output=True, timeout=100, creationflags=NO_WINDOW)
```

`NO_WINDOW` 取 `subprocess.CREATE_NO_WINDOW`，非 Windows 上为 0。

### 问题二

**位置**：`scripts/worktree-retirement.test.mjs` 的 `git()` 与 `spawnSync` 调用

`execFileSync("git", …)` 和 `spawnSync(process.execPath, …)` 原本都没有 `windowsHide: true`。该文件属于另一执行者的新测试，集成会话不改；#34 原执行者已在开发分支把 git 入口和 4 处 node 调用改为 `windowsHide: true`，集成树尚未合入。

## 站长受到的影响

使用被打断。没有内容丢失，也没有改动正式环境。

## 经验教训

静默要靠入口保证：显式的隐藏标志，加上无控制台的启动器。不能靠「通常不会弹窗」。

## 预防措施

已落地：

- [x] `scripts/test-home-update.py` 三处 `subprocess.run` 加 `CREATE_NO_WINDOW`；浏览器保持 `headless=True`。
- [x] [工程规范](../docs/工程规范.md#测试)写明后台静默要求，[决策记录](../docs/决策记录.md)记一条。
- [x] 打包集成在 Windows 独立非活动桌面运行：长测试由 `CREATE_NO_WINDOW | DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP` 的启动器启动，标准输入接空设备，输出只写私有文件。启动器本身无控制台，子进程再带隐藏标志，不会各自新建窗口。
- [x] 子进程继承检查：运行时模块和 `scripts/isolated-retire.test.mjs` 的调用都带 `windowsHide: true`；`scripts/worktree-retirement.test.mjs` 缺失，见问题二。
- [x] `scripts/test-quiet.test.mjs` 只核对固定入口的子进程选项，纳入 CI 的 `node --test`。当前集成树 2 项通过，1 项因问题二为红。

待办：

- [ ] #34 的修正合入后，`scripts/worktree-retirement.test.mjs` 一项转绿，再跑全量。
- [ ] 再出现弹窗时，先记录进程列表和父子关系再终止，补上这次的归因缺口。

## 相关文件

- `scripts/test-home-update.py`
- `scripts/worktree-retirement.test.mjs`
- `scripts/test-quiet.test.mjs`
- `.github/workflows/ci.yml`
- `docs/工程规范.md`
- `docs/决策记录.md`

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

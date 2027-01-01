# GitHub 事件循环

本文说明装在本机 Pi 宿主上的 GitHub 工程循环。它不是 Windows Mio 主聊的交办入口，也不会授予主聊工具或联网权限。只有站长授权启用后，监听器才每 60 秒检查一次 `lmy414/RoamBlocks`。首次同步建立基线。后续变化由程序处理，需要监听会话判断的批次单独投递。监听忙时排队，投递失败保留在本机重试。空轮询不调用模型，不开放服务端口。

## 查看和暂停

在 Pi 的实际安装仓库使用本机 Node 26。以下 PowerShell 命令从安装状态读取版本，不使用其他工作树里的源码。

```powershell
$node = '.\.local\node26\node.exe'
$version = (Get-Content -Raw .\.local\rb-releases\state.json | ConvertFrom-Json).current
$loop = ".\.local\rb-releases\$version\github-loop\cli.mjs"
& $node $loop status
```

核对 enabled、heartbeat、lastPoll、failures、pending 和 jobs。时间为 Unix 毫秒。用 `pause` 暂停后续动作，已提交的操作可能继续完成。用 `resume` 恢复。用 `job <Issue号>` 或 `history <Issue号>` 仅在本机查看证据。重启 Pi 后从 SQLite 的游标续跑。首次启用仅由站长授权的操作者调用 `enable <工程会话标识> <项目标识>`，需要既有私人联系人和项目目录相符。主线合入后仍须核对正在运行的版本。

## 首次升级和回退

以下是早期无独立监听版本的迁移条件。只在回查或恢复旧安装时适用。

从 0.3.11 或更早版本升级时，先用当前安装版 CLI 执行 `pause`，核对 `enabled` 已变为 `false`，再从已验证的主线准备正式包。旧安装器负责首次切换。如果页面未确认新版，旧安装器会恢复原插件，此时监听仍须暂停。只有核实新版安装清单、目录联接、本次激活回执和原授权后，才可用新版 CLI 恢复原本已启用的监听。原本由站长暂停的监听继续暂停。

旧版非空账本尚无项目绑定时，需要由安装操作者核对升级前的站长、工程 Bot、项目和仓库。仅在四项都有原始授权依据时，在事件库同目录放置本机 `legacy-owner.json`，包含 `owner`、`botId`、`projectId`、`repository`。授权来源不明时保留原库并暂停。不要用当前配置覆盖历史身份。新版本核验后将归属写入数据库。空库按首次授权自动登记。新版 CLI 在恢复监听前先让全部未决定的旧批次失效。核验或迁移失败时继续暂停。

首次绑定也会先创建暂停的配置，核对归属和旧库后才启用。配置丢失但事件库仍在时，按上文核对原授权并准备证明。已有配置不会被 `enable` 覆盖。确认是原绑定且首次迁移因缺少证明而停止时，补齐证明后用 `resume` 重试。历史事件中明确标有其他来源、仓库或来源字段不完整时，暂停并保留记录。不要删除账本来重新绑定。

回退到没有独立监听的版本前，先用当前安装版 `pause` 暂停循环。旧版本会向主聊投递事件，保持暂停。重新启用支持私人监听的版本并核对授权后，再用 `resume` 恢复。

## 数据和权限

- 事件仅使用固定仓库的 REST 和 GraphQL。包括分支头、Issue、PR、评论、审查和 Actions。提交范围按分页比较，限流时退避。每轮最多 32 次采集请求。新分支和没有共同历史的强推仅取新头。两轮间出现又消失的分支、评论等可能无法观测。
- 本机 `roamblocks/github-loop/events.sqlite` 同时保存游标、待投递批次、决定、任务阶段和历史。原始材料不进入自动通知。只给绑定的监听会话投递批次号。批次号保密，重试沿用同一请求。先确认本机 owner、联系人、项目、共享和发送权限，后续推进再次核对。拥有本机同一系统账户文件权限的程序可读取本机账本，不能用它隔离恶意本地程序。
- [监听会话手册](../github-loop/RUNBOOK.md)按模式区分权限。启用统筹时监听只处理需独立看图的批次，普通事件由程序处理。未启用统筹时才可按旧批次规则写决定。执行者只接收审查后的简报、文件范围和验收条件。任务在 `tasks.sqlite` 与原有委托并存。返回结果按任务、会话、分支、轮次和提交核实。两单并行，同一文件排队，已命名的 Issue 工作树交给原执行者。协调服务的执行会话没有 Shell、合并或安装工具。
- 普通任务限定首页展示文件、文档和协调服务单测。独立只读会话核对完整文本差异和实际增删行。超过 64 KiB 或结论无法校验时暂停。只有经过审查的代码才进入固定测试流程。浏览器测试须提供对应场景的完成回执。基于 0.3.10、0.3.11 的在途候选只有在脚本与已核对的 Git 对象完全一致时才可使用旧版的整组回执。缺少可核验的回执时暂停并保留轮次。隔离使用临时目录和受控环境，本机依赖仍共享。界面截图只用模拟数据，监听会话须看图确认。附图后重新审查和测试。
- 交付程序只允许普通推送、PR 和指定头提交的普通合并。CI 必须对应当前提交与真实工作流。主线推进、审查不完整或发布版本不连续时保留证据。GitHub 合并接口仅能原子锁定 PR 头，事后再核对双亲，发现基线竞态时禁止安装。
- Pi 插件包从干净主线工作树准备。工程循环只核对来源、准备包并等待站长切换。切换后按本次激活回执核验。原生包用后台握手，旧页面包仍需窗口回执。仅含 Markdown 或 `.test.ts` 的变更跳过安装。交付完成才进入原有工作树回收流程，保留分支、会话和账本。

## 排队与等待原因

自动派单前，协调服务在同一个事务里核对任务账本。命中占用时不建单，把原因写到排队任务的 `reason`，任务保持可重试。空轮询不追加历史。

| 原因 | 含义 |
| --- | --- |
| 同一 Issue 已有任务，等待原任务释放 | 目标 Issue 仍被占用 |
| 同一文件已有任务，等待原任务释放 | 路径规范化后相等，或落在同一目录边界 |
| 两项并行任务尚未释放 | 仍在排队、运行或待回报的自动任务已满两项 |
| 手工任务仍占用资源或缺少安全放行依据 | 手工任务无法证明已结算，或无法证明写过的路径 |

已结算的手工任务只保留它能证明写过的路径。判断依据是字段集合、归属会话、`key` 与 `seen`、末步状态、轮次、无在途会话行和无工作树行。写类步骤按旧版动作模板识别。`write` 为假且步骤全是已知只读动作的已结算手工任务也不占额。`write` 为假却带有写动作或步骤异常时，保持原占用。出现未识别的步骤或无法规范化的路径时，同样保持原占用。

历史任务不由调度器关闭。收窄占用只决定新任务能否开工，不改历史任务的状态、归属、报告和步骤。关闭历史任务是站长或原执行者的决定。

## 实现依据及复测

基于 [RoamBlocks #6 的任务交付](https://github.com/lmy414/RoamBlocks/blob/658a464/coordinator/delivery.ts) 和 [Pi Roam 1.11.0 的会话接口](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/contract.ts)。沿用任务账本。0.3.12 起，工程主会话只作为授权身份和交办入口。后台投递只使用独立的监听会话。未修改宿主。

在具备项目依赖的工作树复测门禁与升级。Windows 用 `pythonw.exe -I scripts/test-windows.pyw node github-loop/checks.test.mjs`，整组 Node 回归也可直接运行 `node --test coordinator/*.test.ts plugins/roamblocks-home/*.test.ts github-loop/*.test.mjs`。隔离升级用 `python scripts/test-native.py`，它自带内部隐藏桌面，隔离浏览器流程已实测通过。旧版 `python scripts/test-home-update.py` 只用于带页面的候选，将 `RB_TEST_BOT` 设为 `pilot` 可复测上一版。测试不依赖真实 GitHub 写入，整个自动任务未验证。首次真实任务结束后核对 PR、CI、版本、回执和工作树状态。

#30 的排队判据在 `coordinator/ledger.ts` 的 `queueReasons`、`scopePath`、`legacyPath`、`legacyScope`、`inactiveLegacy`、`sameScope` 和 `automationWait`。`github-loop/flow.mjs` 的 `queueWait` 在预检和 Ledger 锁内共用，`github-loop/operations.mjs` 的 `start` 把锁内复核接入 `Ledger.accept`。原修复基线为 `12f0e1a`。

`scopePath` 把路径统一成小写正斜杠相对路径，拒绝绝对路径、`.`、`..` 和空段。`legacyPath` 再要求每一段只含字母、数字、`_`、`@`、`.`、空格和连字符，不落在 `node_modules`、`dist`、`build`、`out`、`coverage`、`secrets`、`credentials` 和 Windows 保留设备名，并且顶层属于 `plugins`、`docs`、`scripts`、`postmortem`、`coordinator` 或仓库根的四个说明文件。`legacyScope` 只认旧版动作模板的写类、检查未通过、检查通过和固定文案。

并行额度按最新 journal 阶段核对：排队预检与 Ledger 锁内使用同一判据，只把仍在推进的自动任务计为活动，不计 `blocked`、`candidate`。已结算或暂停的自动任务保留 Issue 和文件独占，不再占额度。锁内先复核监听授权和联系人，再复核 journal 占用。撤权时拒绝。

回归用例在 `github-loop/scheduler.test.mjs`、`flow.test.mjs`、`operations.test.mjs`、`dispatch.test.mjs` 和 `channels.test.mjs`。在具备项目依赖的工作树运行 `node --test coordinator/*.test.ts plugins/roamblocks-home/*.test.ts github-loop/*.test.mjs`。已在隔离工作树和临时库运行上述回归，覆盖旧阻塞按路径放行、同文件、两项并行、缺少依据、同步窗口锁内复核和撤权。以上为当时的隔离回归，未验证正式任务上的放行行为。

候选门禁按候选自己的发布形态选检查入口，依据是 `github-loop/checks.mjs` 的 `candidateRelease`（#46）。候选 `plugins/roamblocks-home/plugin.json` 的版本为 0.3.17 及以上时运行 `scripts/test-native.py`，只认最后一行 `native checks completed`，0.3.16 及以下保留 `scripts/test-home-update.py` 和 `completedBrowser` 回执。缺回执和原生候选的旧版界面截图请求都报 `RB_BROWSER_RECEIPT` 并阻止发布，原生候选不生成旧版界面截图。隔离目录只联五个带页面原件：有 `roamblocks/native.json` 记录时取记录的 `from`，无记录且未切换时用联接当前指向。仓库路径、带 `web.tsx` 和已知 5 个目录、14 个插件 ID 的核对由门禁的 JS 父进程 `nativeRoots` 负责，`scripts/test-native.py` 不单独执行同样的插件 ID 检查，只核对切换记录与联接、原件。不带入正式 Pi 数据或私人配置。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

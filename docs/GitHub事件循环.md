# GitHub 事件循环

本机 Pi 运行时，监听器每 60 秒检查一次 `lmy414/RoamBlocks`。首次同步只建立基线。后续变化交给项目 Bot 的私人监听会话。监听忙时在该会话排队，投递失败时保留在本机重试。主对话照常使用。见[项目自主运行](项目自主运行.md)。空轮询不调用模型。无需开放端口。

## 查看和暂停

在安装仓库使用本机 Node 26。以下 PowerShell 命令从安装状态读取版本，不使用其他工作树里的源码。

```powershell
$node = '.\.local\node26\node.exe'
$version = (Get-Content -Raw .\.local\rb-releases\state.json | ConvertFrom-Json).current
$loop = ".\.local\rb-releases\$version\github-loop\cli.mjs"
& $node $loop status
```

核对 enabled、heartbeat、lastPoll、failures、pending 和 jobs。时间为 Unix 毫秒。用 `pause` 暂停后续动作，已提交的操作可能继续完成。用 `resume` 恢复。用 `job <Issue号>` 或 `history <Issue号>` 仅在本机查看证据。重启 Pi 后从 SQLite 的游标续跑。首次启用仅由站长授权的操作者调用 `enable <工程会话标识> <项目标识>`，需要既有私人联系人和项目目录相符。主线合入后仍须核对正在运行的版本。

## 首次升级和回退

从 0.3.11 或更早版本升级时，先用当前安装版 CLI 执行 `pause`，核对 `enabled` 已变为 `false`，再从已验证的主线准备正式包。旧安装器负责首次切换。如果页面未确认新版，旧安装器会恢复原插件，此时监听仍须暂停。只有核实新版安装清单、目录联接、页面回执和原授权后，才可用新版 CLI 恢复原本已启用的监听。原本由站长暂停的监听继续暂停。

旧版非空账本尚无项目绑定时，需要由安装操作者核对升级前的站长、工程 Bot、项目和仓库。仅在四项都有原始授权依据时，在事件库同目录放置本机 `legacy-owner.json`，包含 `owner`、`botId`、`projectId`、`repository`。授权来源不明时保留原库并暂停。不要用当前配置覆盖历史身份。新版本核验后将归属写入数据库。空库按首次授权自动登记。

回退到没有独立监听的版本前，先用当前安装版 `pause` 暂停循环。旧版本会向主聊投递事件，保持暂停。重新启用支持私人监听的版本并核对授权后，再用 `resume` 恢复。

## 数据和权限

- 事件仅使用固定仓库的 REST 和 GraphQL。包括分支头、Issue、PR、评论、审查和 Actions。提交范围按分页比较，限流时退避。每轮最多 32 次采集请求。新分支和没有共同历史的强推仅取新头。两轮间出现又消失的分支、评论等可能无法观测。
- 本机 `roamblocks/github-loop/events.sqlite` 同时保存游标、待投递批次、决定、任务阶段和历史。原始材料不进入自动通知。只给绑定的监听会话投递批次号。批次号保密，重试沿用同一请求。先确认本机 owner、联系人、项目、共享和发送权限，后续推进再次核对。拥有本机同一系统账户文件权限的程序可读取本机账本，不能用它隔离恶意本地程序。
- [审查操作](../github-loop/RUNBOOK.md)由监听会话执行。执行者只接收审查后的简报、文件范围和验收条件。任务在 `tasks.sqlite` 与原有委托并存。返回结果按任务、会话、分支、轮次和提交核实。两单并行，同一文件排队，已命名的 Issue 工作树交给原执行者。协调服务的执行会话没有 Shell、合并或安装工具。
- 普通任务限定首页展示文件、文档和协调服务单测。独立只读会话核对完整文本差异和实际增删行。超过 64 KiB 或结论无法校验时暂停。只有经过审查的代码才进入固定测试流程。隔离使用临时目录和受控环境，本机依赖仍共享。界面截图只用模拟数据，监听会话须看图确认。附图后重新审查和测试。
- 交付程序只允许普通推送、PR 和指定头提交的普通合并。CI 必须对应当前提交与真实工作流。主线推进、审查不完整或发布版本不连续时保留证据。GitHub 合并接口仅能原子锁定 PR 头，事后再核对双亲，发现基线竞态时禁止安装。
- 普通发布从干净主线工作树准备包，复核主线 CI、安装锁、忙闲和页面回执。页面未确认时沿用安装器回退。文档和测试无需安装。任务只在交付完成后交给原有工作树回收器，保留分支、会话和账本。

## 实现依据及复测

基于 [RoamBlocks #6 的任务交付](https://github.com/lmy414/RoamBlocks/blob/658a464/coordinator/delivery.ts) 和 [Pi Roam 1.11.0 的会话接口](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/contract.ts)。沿用任务账本。0.3.12 起，工程主会话只作为授权身份和交办入口。后台投递只使用独立的监听会话。未修改宿主。

在具备项目依赖的工作树运行 `node --test coordinator/*.test.ts plugins/roamblocks-home/*.test.ts github-loop/*.test.mjs`。隔离升级用 `python scripts/test-home-update.py`，将 `RB_TEST_BOT` 设为 `pilot` 可复测上一版。测试不依赖真实 GitHub 写入。首次真实任务结束后核对 PR、CI、版本、回执和工作树状态。

# 项目 Bot 直聊与工作树

本文为旧 Home 页面和手动工作树的实现记录。现行 Pi 原生宿主不带该页面，Windows 也不使用这些控件。

## 在 Bunny 内继续对话

该页曾在 Bunny 内嵌入项目 Bot 的原 Pi 会话。切换联系人、刷新或返回 Bunny 时按原会话标识恢复，普通私聊不建单。

## 给一项改动单独开工作树

旧版直聊曾提供默认工作树和手动换树。额外工作树的释放会检查在用任务和目录改动，并保留分支。当前任务工作树的约束见[工作树治理](工程规范.md#工作树治理)。

## 本机升级

旧版直聊、手动工作树与当时的升级操作见[历史快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/Bot直聊与工作树.md)。现行发布来源见[工程资产清单](工程资产清单.md#版本与安装来源)。

## 实现依据

工程试点基线在本机提交 `f393c024fdebd0c17971f286d7b9ccae24a5d8e6`。下表中的 Pi 链接固定到 1.11.0。RoamBlocks 沿用本仓库 MIT 许可。Pi 由宿主提供。Orca 1.4.324 安装包内的 `LICENSE` 为 MIT，版权归 Lovecast Inc.（2026）。本次只对照行为，未复制 Orca 代码或引入新依赖。

| 本地位置 | 对照及调整 | 验证方法 |
| --- | --- | --- |
| [Rail、Details](../plugins/roamblocks-home/people.tsx)、[Conversation、Guard、recentChat](../plugins/roamblocks-home/web.tsx)、[首页样式](../plugins/roamblocks-home/home.module.css) | [Pi 的 PlacedSessionFrame](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/coding/session-frame.tsx#L88-L111) 按会话重建视图，并在内部保存路由。直接使用 [SessionFrame](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/coding/contract.web.ts#L226-L234)。按可见标记核对会话。独立错误边界保留返回按钮。 | 观察地址和内嵌会话编号，切人、刷新、检查双方的草稿与原回复。 |
| [Home.tree](../plugins/roamblocks-home/contract.ts)、[Bridge、tree](../plugins/roamblocks-home/server.ts)、[useTrees、TreeMenu、TreePicker](../plugins/roamblocks-home/trees.tsx) | 参考 [Pi sessionLocations](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/terminals/locations.ts#L21-L51) 和 [followFolder](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/follow-folder.ts#L83-L104)。按调用人查询主会话，再通过 Configure 权限调用 moveLocation。异步切换前复核会话、目录和忙碌状态。页面只提交编号和名称。 | 在原会话中切换两棵树，再从交办菜单核对 Pi 实际选择的目录。 |
| [BotTrees.manage、bind、directory](../coordinator/bot-trees.ts)、[host](../coordinator/host.ts) | Orca 1.4.324 的 `app.asar/out/main/chunks/packed-backend-B6Fyrzvm.js` 第 2224 行 `wDr` 从基点创建独立分支，第 2202、2223 行 `HC` 和 `zTr` 核查受保护目录和替换路径。第 3236 行归档保留分支。本站直接复用 [TaskTrees.prepare、inspect、release](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L268-L359)。用项目、Bot 和创建编号限定归属，串行处理登记与派单。基点采用本机项目当前提交。没有远程拉取、自动执行脚本或强制删除入口。 | [临时仓库测试](../coordinator/bot-trees.test.ts) 覆盖重试、越权、重开、分支保留及拒绝移除使用中的目录。 |
| [Ledger.accept、executing](../coordinator/ledger.ts)、[Service.run](../coordinator/service.ts) | 沿用 [TaskTrees 的身份与分支检查](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L152-L199)。新单登记目录身份和分支，重开时重新核对。每次执行项目操作前核对目录和分支。沿用原协调服务的顺序队列。 | 更换目录、切到分离头指针或传入另一棵树都不能修改文件。重启后退回补证，核对执行者、原目录和轮次。 |
| [发布器](../scripts/release.mjs)、[版本说明](../plugins/roamblocks-home/release.ts)、插件清单与包版本、[浏览器回归](../scripts/test-home-update.py) | 复用试点基线的 prepare、verify、switchTo 和页面确认。增加工作树模块白名单、固定摘要的试点编号兼容和旧版补证保护。 | 用试点固定副本升级、回退、再升级。另测包损坏和缺少页面确认。 |

## 隔离复测

旧浏览器验证依赖带页面的候选。两类 Pi 候选的自动门禁入口见 [PM-013](../postmortem/013-native-candidate.md)。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

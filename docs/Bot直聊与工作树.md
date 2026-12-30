# 项目 Bot 直聊与工作树

## 在 Bunny 内继续对话

在“联系人”里点项目 Bot，或点资料里的“直聊”。右侧会显示同一个 Pi 会话。侧栏留在原处。刷新当前标签后，工作台按联系人和会话的编号恢复。若原入口失效，页面提示重新选择。点“返回 Bunny”可以继续写总管草稿。私聊不会自动交办。

原版点“直聊”时，工作台会打开 Pi 编程应用并关闭 Bunny。这个动作现在只用于打开项目文件夹。侧栏底部仍可进入原工作台。

## 给一项改动单独开工作树

1. 打开工程 Bot。它空闲且仍使用 Pi 临时目录时，工作台会创建或复用“默认工作树”。如果你已自选目录，工作台会保留它。点右上角“选择工作树”可手动切换。
2. 点右上角的工作树名称。输入“界面修复”，点“新建并切换”。同一 Bot 可以保留多棵树，切换后沿用原聊天记录。工作树从项目本地 `HEAD` 创建。主目录没提交的文件留在原地。
3. 打开工作树菜单或点刷新，可查分支、起点、当前提交和新增提交数。改动数包含未跟踪和忽略的文件。展开后最多列出前 40 条。切换工作树不会切换其他 Bot。
4. 回到 Bunny 点“交办”。核对 Bot、项目和工作树，按需勾选“允许改源码”。切换交办对象或工作树后需重新授权。每单仍有独立执行会话。补证沿用本单目录、执行者和权限。旧单继续使用原目录。
5. 要移除额外的工作树，先切到另一棵树，再点“释放”和“确认释放”。默认工作树、在用目录、关联未结束任务的目录和含改动的目录都不能释放。释放保留分支。工作台不会自动合并分支。

只有通过本机工程项目核验的私人 Bot 才能管理工作树。联系人标记和文件夹展示权限各自独立。单独添加标记不会获得项目写权限。Git 工作树用于分开文件和分支，共享仓库历史。Pi 直聊仍使用原会话的工具权限。

## 本机升级

本机第 57 次应用的安装号为 `0.4.0`，对应工程试点源码 `0.3.1`。更新包为 `0.3.2`。安装器仅对已核对摘要的这份试点包采用更正后的编号。无需先退到 `0.3.0`。旧包原样保留。

展开侧栏底部版本号，点“升级到 0.3.2”，再点“确认切换”。原工作台左下角的“返回 Bunny”可以打开侧栏。已安装旧版不认识工作树记录。工作树任务尚未结束时，回退到旧版会让补证写入原项目目录，安装器会拒绝这次回退。

## 实现依据

工程试点基线在本机提交 `f393c024fdebd0c17971f286d7b9ccae24a5d8e6`。下表中的 Pi 链接固定到 1.11.0。RoamBlocks 沿用本仓库 MIT 许可。Pi 由宿主提供。Orca 1.4.324 安装包内的 `LICENSE` 为 MIT，版权归 Lovecast Inc.（2026）。本次只对照行为，未复制 Orca 代码或引入新依赖。

| 本地位置 | 对照及调整 | 验证方法 |
| --- | --- | --- |
| [Rail、Details](../plugins/roamblocks-home/people.tsx)、[Conversation、Guard、recentChat](../plugins/roamblocks-home/web.tsx)、[首页样式](../plugins/roamblocks-home/home.module.css) | [Pi 的 PlacedSessionFrame](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/coding/session-frame.tsx#L88-L111) 按会话重建视图，并在内部保存路由。直接使用 [SessionFrame](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/coding/contract.web.ts#L226-L234)。按可见标记核对会话。独立错误边界保留返回按钮。 | 观察地址和内嵌会话编号，切人、刷新、检查双方的草稿与原回复。 |
| [Home.tree](../plugins/roamblocks-home/contract.ts)、[Bridge、tree](../plugins/roamblocks-home/server.ts)、[useTrees、TreeMenu、TreePicker](../plugins/roamblocks-home/trees.tsx) | 参考 [Pi sessionLocations](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/terminals/locations.ts#L21-L51) 和 [followFolder](https://github.com/earendil-works/pi/blob/968e93846beaa5c881d32ed95dd8b7be072e323f/apps/roam/plugins/sessions/follow-folder.ts#L83-L104)。按调用人查询主会话，再通过 Configure 权限调用 moveLocation。异步切换前复核会话、目录和忙碌状态。页面只提交编号和名称。 | 在原会话中切换两棵树，再从交办菜单核对 Pi 实际选择的目录。 |
| [BotTrees.manage、bind、directory](../coordinator/bot-trees.ts)、[host](../coordinator/host.ts) | Orca 1.4.324 的 `app.asar/out/main/chunks/packed-backend-B6Fyrzvm.js` 第 2224 行 `wDr` 从基点创建独立分支，第 2202、2223 行 `HC` 和 `zTr` 核查受保护目录和替换路径。第 3236 行归档保留分支。本站直接复用 [TaskTrees.prepare、inspect、release](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L268-L369)。用项目、Bot 和创建编号限定归属，串行处理登记与派单。基点采用本机项目当前提交。没有远程拉取、自动执行脚本或强制删除入口。 | [临时仓库测试](../coordinator/bot-trees.test.ts) 覆盖重试、越权、重开、分支保留及拒绝移除使用中的目录。 |
| [Ledger.accept、executing](../coordinator/ledger.ts)、[Service.run](../coordinator/service.ts) | 沿用 [TaskTrees 的身份与分支检查](https://github.com/lmy414/RoamBlocks/blob/63891f7247314ee7e4d8c32302ca15f6bcad1ba2/plugins/roamblocks-bunny/worktree.ts#L152-L199)。新单登记目录身份和分支，重开时重新核对。每次执行项目操作前核对目录和分支。沿用原协调服务的顺序队列。 | 更换目录、切到分离头指针或传入另一棵树都不能修改文件。重启后退回补证，核对执行者、原目录和轮次。 |
| [发布器](../scripts/release.mjs)、[版本说明](../plugins/roamblocks-home/release.ts)、插件清单与包版本、[浏览器回归](../scripts/test-home-update.py) | 复用试点基线的 prepare、verify、switchTo 和页面确认。增加工作树模块白名单、固定摘要的试点编号兼容和旧版补证保护。 | 用试点固定副本升级、回退、再升级。另测包损坏和缺少页面确认。 |

## 隔离复测

在仓库根目录用 PowerShell 运行。浏览器测试使用本机 Chrome、独立 Pi 数据目录和本机测试模型。`pilot` 需要保留第 57 次应用的原始副本。

```powershell
$env:Path = "$PWD\.local\node26;$env:Path"
node --test coordinator/*.test.ts plugins/roamblocks-home/register.test.ts scripts/test-home-contacts.mjs plugins/roamblocks-bunny/worktree.test.mjs
node coordinator/node_modules/typescript/bin/tsc -p coordinator
node plugins/roamblocks-home/node_modules/typescript/bin/tsc -p plugins/roamblocks-home
$env:RB_TEST_BOT = "1"
python -X utf8 scripts/test-home-update.py
$env:RB_TEST_BOT = "pilot"
python -X utf8 scripts/test-home-update.py
Remove-Item Env:RB_TEST_BOT
python -X utf8 scripts/test-home-update.py
```

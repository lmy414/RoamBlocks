# 原生 Pi 界面

站长要求恢复干净的原生 Pi Roam 界面（[Issue #43](https://github.com/lmy414/RoamBlocks/issues/43)）：正式窗口不再向 Pi 宿主注册 RoamBlocks 自己的界面，后台能力全部保留。版本和安装来源见[版本与安装来源](工程资产清单.md#版本与安装来源)。

## 切换后是什么样

| 项 | 切换前（0.3.16） | 切换后（0.3.17 原生版） |
| --- | --- | --- |
| 首页 | Home 的 `web.tsx` 接管首页和直聊 | Pi Roam 自己的首页和会话 |
| 壳与侧栏 | `roamblocks-shell` 替换顶栏、侧栏底和输入栏底；旧工作台 v12 的九个插件接管导航和面板 | 回到 Pi 自带控件 |
| 面板 | Lead 的总管面板、Home 的联系人、任务、记忆和运行记录面板、Bunny 的「总管工作台」会话侧栏 | 页面都在，界面不再出现 |
| 插件 | 14 个 RoamBlocks 插件全部 `loaded` | 带后台面的 `home`、`bunny`、`lead`、`navigation`、`starter` 仍 `loaded`，一个都没有停用；只剩页面面的 9 个撤下 `web.tsx` 后不再注册，Pi 也就不再列出它们 |
| 界面 | 页面面（`web.tsx`）接管首页、壳、侧栏和面板 | 注册的插件目录里没有任何 `web.tsx` |
| 数据 | 会话、草稿、任务账本、授权、模型和数据 | 不变。切换不删除、不改写这些文件 |
| 发布副本 | 0.3.16 留在 `.local/rb-releases/0.3.16/` | 保留，可回退 |

## 怎么撤下界面，又不动后台

界面是插件的**页面面**：Pi 按文件名找 facet，插件目录里有 `web.tsx` 就注册页面，有 `server.ts`、`worker.ts` 就注册服务端和 worker。两类面在同一个插件里：

| 插件 | 页面面 | 后台面（切换后照旧加载） |
| --- | --- | --- |
| `dev.roamblocks.bunny` | 总管工作台会话侧栏、事项、约定、人员、笔记本面板 | `server.ts`（会话管理服务）、`worker.ts`（主聊里的 `rb__bunny__*` 工具、周期提醒、记忆） |
| `dev.roamblocks.lead` | 总管面板 | `server.ts`（BOT 标记 `Bot` 与联系人列表 `Bots` 的 Selection） |
| `dev.roamblocks.navigation`（旧工作台侧栏） | 第二栏导航 | `server.ts`（`Recent` Selection） |
| `dev.roamblocks.starter` | 计数器页面 | `server.ts`（计数器 thing kind） |
| `dev.roamblocks.shell` 等 9 个 | 壳、顶栏、输入、阅读区、面板、菜单、起始页 | 无 |

Pi 自己的开关（`pi-roam plugin off`）只能整个插件停用，会把上表的后台面一起带走：Bunny 主聊工具、Lead 的身份标记、侧栏的 Selection、Starter 的 kind 全没了。所以 `scripts/native.mjs off` **不写任何插件开关**，而是撤下页面面：

1. 只看 `<Pi 数据目录>/plugins` 下 **RoamBlocks 自己的目录**（`roamblocks-bunny`、`roamblocks-lead`、`roamblocks-shell`、`roamblocks-starter`、`roamblocks-steps`、`roamblocks-ui`），并且要求目录里的插件 ID **全在** RoamBlocks 自己的清单里。别人的插件目录不读、不复制、不指向；RoamBlocks 目录里只要混进一个不是自己的插件 ID，整个命令拒绝执行，一个联接都不动。
2. 其中有 `web.tsx` 的，在 `<Pi 数据目录>/roamblocks/native/` 里复制一份**去掉 `web.tsx`** 的副本；副本与原目录逐文件相同，只是没有页面面，也不带 `node_modules` 链接。
3. 把这个插件目录的联接改指向副本，把记录写进 `roamblocks/native.json`（原件路径、副本路径、被撤下的插件名、切换前每个插件的状态）。
4. 调 `pi-roam apply` 热载，核对带后台面的插件状态仍是 `loaded`、每个注册目录里都没有 `web.tsx`、apply 没有失败主机。

原件一字未改：联接指向的原始目录（主树的 `plugins/`、旧工作台 v12 副本、独立 Bunny 副本）都还在原处，副本是从它们复制出来的。回退（`on`）只做三件事：把联接换回原件、删掉副本和记录、热载核对。

没有开关要恢复，所以**回退不会顺手打开先前就停用的插件**：切换前后都没有写过 `switch`，先前停用的还是停用。

### 失败与中断

两个方向都是事务，任一条都可能半途停下：

- 新联接先建在 `<Pi 数据目录>/roamblocks/.link-<目录名>`（不在 `plugins` 里，Pi 不会看见两个），建好才撤旧联接、再改名放进去。新联接建不起来时旧联接根本不撤；改名放不进去时先把旧联接放回去再报错。
- 记录先落盘，联接后换；`on` 逐条换回原件，**确认已回到原件的目录才从记录里删掉**，全部确认后才删记录、再删副本。
- 热载、插件状态、还有「每个插件都还是 `loaded`」这几项核对都在事务里：任一原 `loaded` 的后台插件失效或插件开关被改动，整次切换回退，联接回到原位，记录和副本一起撤掉。
- 中断后重跑同一条命令即可：`off` 跳过已换好的目录，`on` 跳过已恢复的目录；进程正好死在「撤下旧联接」和「放进新联接」之间的，下一次 `off`/`on` 会先把留在外面的 `.link-<目录名>` 放回 `plugins` 再继续。
- 已被别人改动的目录（联接指向既不是原件也不是副本）会让 `on` 停手并**保留记录**，改回来重跑就能做完。
- 副本目录只在**确实为空**时才删除，不删没有把握归属的目录。

## 切换与回退入口

三条命令都在仓库根目录运行，默认作用于 `.local/pi-roam`（正式安装的数据目录）；加 `--data <Pi 数据目录>` 指向隔离实例。Pi 要在运行中。

```sh
# 1. 在已同步主线的独立工作树里准备并激活不含页面面的原生发布（0.3.17）
node scripts/release.mjs stage --stage-for <安装仓库>
node scripts/release.mjs activate 0.3.17
# 2. 撤下 RoamBlocks 界面：每个插件目录换成不含 web.tsx 的副本
node scripts/native.mjs off
# 核对：native 为 true，带后台面的 5 个插件仍是 loaded，每个插件 page 为 false
node scripts/native.mjs status
```

`--stage-for` 要传**实际安装的仓库根**（`.local/rb-releases/state.json` 所在的那个目录），不是正在跑的独立工作树：发布包写进安装仓库的 `.local/rb-releases`，`release.mjs` 还会核对工作树的 git common dir 就是该仓库的 `.git`。见[任务工作树](任务工作树.md)和 `postmortem/007-release-source.md`。

回退到 0.3.16 和原界面：

```sh
node scripts/native.mjs on            # 先把联接换回原件、删掉副本
node scripts/release.mjs rollback 0.3.16
```

`native.mjs off` 在当前发布仍含页面面时直接拒绝（发布清单里有 `plugins/roamblocks-home/web.tsx`），不把带页面的安装说成原生；插件目录不是联接、目录里混入别人的插件、副本里有意外链接、apply 失败、apply 有失败主机、后台插件失效或开关被改动时都报错并把联接换回去。先 `off` 还是先 `activate` 都可以，`off` 只要求当前发布已经是原生版；先激活再 `off` 时，中间那一段时间旧界面插件仍在。

`release.mjs` 的准备、激活、回退和状态照旧核对主线、插件状态和目录联接：`installedRoots()` 认得 `roamblocks/native.json`，把「登记的安装目录」仍算作原件；联接指在记录的副本上、或 `on` 已经把它放回原件而记录还没清，两种中间态都能正常核对，指到别处就报错。所以切换期间 `release.mjs status`、下一次 `stage` 和回退都能正常核对。

## 激活回执

原来 30 秒的激活回执由页面写：`web.tsx` 挂载后调用 `Home.ready`，由 [server.ts](../plugins/roamblocks-home/server.ts) 的 `acknowledge` 落盘，超时就自动回退。原生版没有页面，谁也不再发这条回执。

回执的规则集中在 [receipt.ts](../plugins/roamblocks-home/receipt.ts)，两个写入口都只认 `state.json` 里本次切换记录的 `target` 和 `activation`：

- 页面：旧版仍按原样，`Home.ready` 报告它拿到的 activation。
- 本发布的服务端：宿主构建并启动这个副本后，它的服务端面 `fork` 本发布自己的协调程序 `coordinator/host.ts`，再发一次**握手**；协调程序用自己构建的版本答复（[host.ts](../coordinator/host.ts) 的 `host`，取自本发布的 `coordinator/package.json`），服务端只在答复版本与本发布一致时写回执。

也就是说，`fork` 成功不算就绪：子进程没起来、卡住、或答复的是别的版本，都不写回执，30 秒后 `release.mjs` 自动回退。有页面时页面写，没页面时握手写，两者都写同一个文件、都只认本次切换。切换成功后才有的 `state.json` 不会在下次重启时重写一份回执。

## 保留与失去

保留（有后台面的插件全部照旧 `loaded`）：协调子进程与任务账本、任务工作树、任务执行会话、独立审查、GitHub 监听、模型与用量、长期记忆、Bot 档案与授权、`rb_dispatch` 和 `rb_tasks` 主聊工具、Bunny 主聊里的事项与约定工具、Lead 的 BOT 标记与联系人、侧栏的 `Recent` Selection、Starter 的计数器 kind、Pi 原生会话与草稿、发布副本和回退。

失去的只有画在 Pi 里的界面：Home 的首页、直聊、联系人/任务/记忆/运行面板，Shell 的顶栏与侧栏底，旧工作台 v12 的导航、顶栏、输入框、阅读区、面板、菜单和起始页，Lead 的总管面板，Bunny 的「总管工作台」会话侧栏，Starter 的计数器页面。源码和它们的页面测试都还在仓库里，`scripts/native.mjs on` 之后重新注册。

一个细节：只剩页面面的插件（`shell`、v12 的 `activity`、`composer`、`conversation`、`dock`、`frame`、`menus`、`panels`、`start`）撤下 `web.tsx` 之后不再注册任何东西，Pi 的 `plugin list --json` 也就不再列出它们——它们本来就没有后台面，没有丢任何能力。所以 `off`/`on` 的核对只对**有 `server.ts` 或 `worker.ts` 的插件**和协调服务要求状态不变：少一个、变 `failed`、或被改动了开关，都算失败并回退。

## 验证

```sh
# 单位回归：只改目录联接、不写插件开关、不改原件、热载失败会换回去
node --test scripts/native.test.mjs
node --test plugins/roamblocks-home/receipt.test.ts
# 隔离实机：激活原生版、撤下页面面、逐项核对、恢复并回退
pythonw.exe -I scripts/test-windows.pyw --step 900000 "…/node.exe" "…/python.exe" -I -X utf8 scripts/test-native.py
```

`scripts/native.test.mjs` 的 22 项用本机替身 Pi 覆盖：归属（别人的插件目录完全不碰、RoamBlocks 目录混入别人的插件就整体拒绝）、事务（新联接建不起来时不丢原联接、热载失败/失败主机、后台插件失效、开关被改动都要回退，记录只在确认回到原件后才清）、断点（`on` 接着上一次中断的恢复继续、联接被撤下后中断由下一次运行放回、被改动的目录保留记录等改回来）。

`scripts/test-native.py` 在 `.local/native-*` 建隔离实例，插件联接和正式环境相同（旧工作台 v12、Lead、Shell、Starter、Bunny）；进私有桌面、无窗运行，脚本见[工程规范](工程规范.md)。本机 2026-12-30 实测：

- 隔离实例从旧工作台 v12 起步，准备并激活 0.3.17 原生版，78 个文件，没有 `.tsx`。
- 没有打开页面时激活成功，`ready.json` 的 activation 与 `state.json` 一致：回执来自本次发布的协调子进程握手。
- 切换前先停用一个插件（`dev.roamblocks.start`），用来核对回退只恢复原样。
- `native.mjs off` 后 5 个插件目录都换成不含 `web.tsx` 的副本：逐文件比对，副本恰好是原件去掉 `web.tsx`；原件仍带着自己的 `web.tsx`。`plugin list --json` 里剩下的 RoamBlocks 插件**正好等于带后台面的那几个**（`home`、`bunny`、`lead`、`navigation`、`starter`），全部 `loaded`、开关都没被动过；Bunny 的 `server.ts`+`worker.ts`、Lead/侧栏/Starter 的 `server.ts` 都在，apply 没有失败主机。
- 重新打开页面：没有 `html[data-rb-layout]`、`dialog[data-rb-home]`、壳和面板节点，页面文字里没有「RoamBlocks」和「总管工作台」，`#root [data-frame]` 存在，页面错误为零。脱敏截图见 [原生首页](images/issue-43-native.png)。
- `native.mjs on` 后联接逐条回到原件，副本和记录都不在了，14 个插件全回到清单，先前停用的 `start` 仍是 `off`；`release.mjs rollback v12` 成功，页面重新显示旧工作台。

### 未验证

- 正式环境的实机切换由站长执行，本轮没有动正式安装。
- 切回 0.3.16 这类仍带页面的发布时，回执由打开的窗口写。窗口没开时 `release.mjs` 会在 30 秒后自动退回原生版。这一条要站长取舍：接受只有窗口打开时才能回退，还是给旧版也加握手回执。
- 真实模型下的会话：Bunny 主聊工具、Lead 标记在页面上的呈现没有在真实会话里点过，本轮核对的是插件状态仍是 `loaded`、后台 facet 文件仍在副本里、apply 没有失败主机。

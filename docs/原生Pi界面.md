# 原生 Pi 界面

站长要求恢复干净的原生 Pi Roam 界面（[Issue #43](https://github.com/lmy414/RoamBlocks/issues/43)）：正式窗口不再向 Pi 宿主注册 RoamBlocks 自己的界面，后台插件仍可加载。本文只说明 Pi 宿主，不适用于 Windows 独立 Mio 应用或 React 预览。版本和安装来源见[版本与安装来源](工程资产清单.md#版本与安装来源)。

## 切换后是什么样

下表对照 #43 当时的隔离切换结果。加载状态不等于后台业务通过验收。

| 项 | 切换前的旧插件窗口 | 切换后的 Pi 原生窗口 |
| --- | --- | --- |
| 首页 | Home 的 `web.tsx` 接管首页和直聊 | Pi Roam 自己的首页和会话 |
| 壳与侧栏 | `roamblocks-shell` 替换顶栏、侧栏底和输入栏底。旧工作台 v12 的九个插件接管导航和面板 | 回到 Pi 自带控件 |
| 面板 | Lead 的总管面板、Home 的联系人、任务、记忆和运行记录面板、Bunny 的「总管工作台」会话侧栏 | 页面都在，界面不再出现 |
| 插件 | 14 个 RoamBlocks 插件全部 `loaded` | 带后台面的 `home`、`bunny`、`lead`、`navigation`、`starter` 仍 `loaded`，一个都没有停用。只剩页面面的 9 个撤下 `web.tsx` 后不再注册，Pi 也就不再列出它们 |
| 界面 | 页面面（`web.tsx`）接管首页、壳、侧栏和面板 | 注册的插件目录里没有任何 `web.tsx` |
| 数据 | 会话、草稿、任务账本、授权、模型和数据 | 不变。切换不删除、不改写这些文件 |
| 发布副本 | 含旧页面的发布副本 | 单独保留供回退 |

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

1. 只看 `<Pi 数据目录>/plugins` 下 **RoamBlocks 自己的目录**（`roamblocks-bunny`、`roamblocks-lead`、`roamblocks-shell`、`roamblocks-starter`、`roamblocks-steps`、`roamblocks-ui`），并且要求目录里的插件 ID **全在** RoamBlocks 自己的清单里。别人的插件目录不读、不复制、不指向。RoamBlocks 目录里只要混进一个不是自己的插件 ID，整个命令拒绝执行，一个联接都不动。
2. 其中有 `web.tsx` 的，在 `<Pi 数据目录>/roamblocks/native/` 里复制一份**去掉 `web.tsx`** 的副本。除了 `web.tsx` 和 `node_modules` 链接，其余文件与原目录相同。
3. 把这个插件目录的联接改指向副本，把记录写进 `roamblocks/native.json`（原件路径、副本路径、被撤下的插件名、切换前每个插件的状态）。
4. 调 `pi-roam apply` 热载，核对带后台面的插件状态仍是 `loaded`、每个注册目录里都没有 `web.tsx`、apply 没有失败主机。

原件一字未改：联接指向的原始目录（主树的 `plugins/`、旧工作台 v12 副本、独立 Bunny 副本）都还在原处，副本是从它们复制出来的。`on` 只处理原联接、副本与记录，再热载核对。要恢复 Home 旧页面，先按[回退入口](#回到带-home-页面的旧版)核对实际上一版。

没有开关要恢复，所以**回退不会顺手打开先前就停用的插件**：切换前后都没有写过 `switch`，先前停用的还是停用。

### 失败与中断

两个方向都是事务，任一条都可能半途停下：

- 新联接先建在 `<Pi 数据目录>/roamblocks/.link-<目录名>`（不在 `plugins` 里，Pi 不会看见两个），建好才撤旧联接、再改名放进去。新联接建不起来时旧联接根本不撤。改名放不进去时先把旧联接放回去再报错。
- 记录先落盘，联接后换。`on` 逐条换回原件，**确认已回到原件的目录才从记录里删掉**，全部确认后才删记录、再删副本。
- 热载、插件状态、还有「每个插件都还是 `loaded`」这几项核对都在事务里：任一原 `loaded` 的后台插件失效或插件开关被改动，整次切换回退，联接回到原位，记录和副本一起撤掉。
- 中断后重跑同一条命令即可：`off` 跳过已换好的目录，`on` 跳过已恢复的目录。进程正好死在「撤下旧联接」和「放进新联接」之间的，下一次 `off`/`on` 会先把留在外面的 `.link-<目录名>` 放回 `plugins` 再继续。
- 已被别人改动的目录（联接指向既不是原件也不是副本）会让 `on` 停手并**保留记录**，改回来重跑就能做完。
- 副本目录只在**确实为空**时才删除，不删没有把握归属的目录。

## 切换与回退入口

先分清发布包和页面联接。两者都影响 Pi 宿主，不操作 Windows 安装。只在站长授权后切正式环境，先在隔离实例验证。

1. 从已同步主线的独立工作树用 `node scripts/release.mjs stage --stage-for <安装仓库>` 准备获准的原生插件包。`--stage-for` 指向实际安装仓库根。脚本会核对共享 Git 目录，见 [PM-007](../postmortem/007-release-source.md)。
2. 如果现用包仍带页面，先由获准的操作者按[发布规则](工程规范.md#发布)激活准备好的原生包。`native.mjs off` 会拒绝在 Home 发布清单仍列 `web.tsx` 时撤下其他插件页面。
3. 在安装仓库用 `node scripts/native.mjs off` 撤下页面，再用 `node scripts/native.mjs status` 核对页面和后台状态。默认使用 `.local/pi-roam`，隔离实例用 `--data <Pi 数据目录>`。Pi 要在运行中。

### 回到带 Home 页面的旧版

先在安装仓库用 `node scripts/release.mjs status` 读取 `previous`。回退命令只接受这个目标。改联接前，核对该副本的 `manifest.json` 和实际文件。只有两处都确认包含 `plugins/roamblocks-home/web.tsx`，才按下述步骤回退。

上次核对的上一版仍是无 Home 页面的原生副本，见[版本与安装来源](工程资产清单.md#版本与安装来源)。上一版仍为原生副本、没有上一版或无法确认页面时，停止操作。不要运行 `native.mjs on`，不要手改状态或目录联接，也不要拿历史包替代实际上一版。

确认目标且获得授权后，按[发布规则](工程规范.md#发布)用 `node scripts/native.mjs on` 恢复联接，再用 `node scripts/release.mjs rollback <上一版>` 回退。旧版需要打开窗口写入激活回执。

`release.mjs` 的准备、激活、回退和状态照旧核对主线、插件状态和目录联接：`installedRoots()` 认得 `roamblocks/native.json`，把「登记的安装目录」仍算作原件。联接指在记录的副本上、或 `on` 已经把它放回原件而记录还没清，两种中间态都能正常核对，指到别处就报错。所以切换期间 `release.mjs status`、下一次 `stage` 和回退都能正常核对。

## 激活回执

原来 30 秒的激活回执由页面写：`web.tsx` 挂载后调用 `Home.ready`，由 [server.ts](../plugins/roamblocks-home/server.ts) 的 `acknowledge` 落盘，超时就自动回退。原生版没有页面，改由服务端写激活回执。

回执的规则集中在 [receipt.ts](../plugins/roamblocks-home/receipt.ts)，两个写入口都只认 `state.json` 里本次切换记录的 `target` 和 `activation`：

- 页面：旧版仍按原样，`Home.ready` 报告它拿到的 activation。
- 本发布的服务端：宿主构建并启动这个副本后，它的服务端面 `fork` 本发布自己的协调程序 `coordinator/host.ts`，再发一次**握手**。协调程序用自己构建的版本答复（[host.ts](../coordinator/host.ts) 的 `host`，取自本发布的 `coordinator/package.json`），服务端只在答复版本与本发布一致时写回执。

`fork` 成功不算就绪。子进程没起来、卡住或答复的是别的版本时，服务端不写回执，30 秒后 `release.mjs` 自动回退。有页面时页面写，没页面时握手写，两者都写同一个文件、都只认本次切换。切换成功后才有的 `state.json` 不会在下次重启时重写一份回执。

## 保留与失去

撤下页面不移除下列后台能力。是否可用仍以当前授权、安装状态和实际业务验收为准。

协调子进程与任务账本、任务工作树、任务执行会话、独立审查、GitHub 监听、模型与用量、长期记忆、Bot 档案与授权、`rb_dispatch` 和 `rb_tasks` 主聊工具、Bunny 主聊里的事项与约定工具、Lead 的 BOT 标记与联系人、侧栏的 `Recent` Selection、Starter 的计数器 kind、Pi 原生会话与草稿、发布副本和回退。

不再在 Pi 中注册的界面包括 Home 的首页、直聊、联系人/任务/记忆/运行面板，Shell 的顶栏与侧栏底，旧工作台 v12 的导航、顶栏、输入框、阅读区、面板、菜单和起始页，Lead 的总管面板，Bunny 的「总管工作台」会话侧栏，Starter 的计数器页面。源码和相关页面测试仍在仓库里。`native.mjs on` 只恢复其他插件的原联接。Home 的旧页面只在实际上一版带页面且按[回退入口](#回到带-home-页面的旧版)操作时才能恢复。

只有页面的插件（`shell`、v12 的 `activity`、`composer`、`conversation`、`dock`、`frame`、`menus`、`panels`、`start`）撤下 `web.tsx` 之后不再注册任何东西，Pi 的 `plugin list --json` 也就不再列出它们。原生窗口不再提供对应的页面入口。所以 `off`/`on` 的核对只对**有 `server.ts` 或 `worker.ts` 的插件**和协调服务要求状态不变：少一个、变 `failed`、或被改动了开关，都算失败并回退。

## 验证

```sh
# 单位回归：只改目录联接、不写插件开关、不改原件、热载失败会换回去
node --test scripts/native.test.mjs
node --test plugins/roamblocks-home/receipt.test.ts
# 隔离实机：激活原生版、撤下页面面、逐项核对、恢复并回退
pythonw.exe -I scripts/test-windows.pyw --step 900000 "…/node.exe" "…/python.exe" -I -X utf8 scripts/test-native.py
```

`scripts/native.test.mjs` 的 22 项用本机替身 Pi 覆盖：归属（别人的插件目录完全不碰、RoamBlocks 目录混入别人的插件就整体拒绝）、事务（新联接建不起来时不丢原联接、热载失败/失败主机、后台插件失效、开关被改动都要回退，记录只在确认回到原件后才清）、断点（`on` 接着上一次中断的恢复继续、联接被撤下后中断由下一次运行放回、被改动的目录保留记录等改回来）。

`scripts/test-native.py` 在 `.local/native-*` 建隔离实例。下列是 2026-12-30 的隔离实测，当时把旧工作台、Lead、Shell、Starter 和 Bunny 联接到隔离实例。验证未使用正式 Pi 数据。

- 隔离实例从旧工作台 v12 起步，准备并激活 0.3.17 原生版，78 个文件，没有 `.tsx`。
- 没有打开页面时激活成功，`ready.json` 的 activation 与 `state.json` 一致：回执来自本次发布的协调子进程握手。
- 切换前先停用一个插件（`dev.roamblocks.start`），用来核对回退只恢复原样。
- `native.mjs off` 后 5 个插件目录都换成不含 `web.tsx` 的副本：逐文件比对，副本恰好是原件去掉 `web.tsx`。原件仍带着自己的 `web.tsx`。`plugin list --json` 里剩下的 RoamBlocks 插件**正好等于带后台面的那几个**（`home`、`bunny`、`lead`、`navigation`、`starter`），全部 `loaded`、开关都没被动过。Bunny 的 `server.ts`+`worker.ts`、Lead/侧栏/Starter 的 `server.ts` 都在，apply 没有失败主机。
- 重新打开页面：没有 `html[data-rb-layout]`、`dialog[data-rb-home]`、壳和面板节点，页面文字里没有「RoamBlocks」和「总管工作台」，`#root [data-frame]` 存在，页面错误为零。脱敏截图见 [原生首页](images/issue-43-native.png)。
- `native.mjs on` 后联接逐条回到原件，副本和记录都不在了，14 个插件全回到清单，先前停用的 `start` 仍是 `off`。`release.mjs rollback v12` 成功，页面重新显示旧工作台。

### 未验证

- 上节只记录隔离测试。正式 Pi 版本和联接核对见[工程资产清单](工程资产清单.md#版本与安装来源)。未用这套脚本复跑正式窗口。
- 切回 0.3.16 这类仍带页面的发布时，回执由打开的窗口写。窗口没开时 `release.mjs` 会在 30 秒后自动退回原生版。这一条要站长取舍：接受只有窗口打开时才能回退，还是给旧版也加握手回执。
- 真实模型下的会话：Bunny 主聊工具、Lead 标记在页面上的呈现没有在真实会话里点过，本轮核对的是插件状态仍是 `loaded`、后台 facet 文件仍在副本里、apply 没有失败主机。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

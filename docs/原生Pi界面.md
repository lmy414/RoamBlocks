# 原生 Pi 界面

站长要求恢复干净的原生 Pi Roam 界面（[Issue #43](https://github.com/lmy414/RoamBlocks/issues/43)）：正式窗口不再向 Pi 宿主注册 RoamBlocks 自己的界面，后台能力全部保留。版本和安装来源见[版本与安装来源](工程资产清单.md#版本与安装来源)。

## 切换后是什么样

| 项 | 切换前（0.3.16） | 切换后（0.3.17 原生版） |
| --- | --- | --- |
| 首页 | Home 的 `web.tsx` 接管首页和直聊 | Pi Roam 自己的首页和会话 |
| 壳与侧栏 | `roamblocks-shell` 替换顶栏、侧栏底和输入栏底；旧工作台 v12 的九个插件接管导航和面板 | 全部停用，回到 Pi 自带控件 |
| 面板 | Lead 的总管面板、Home 的联系人、任务、记忆和运行记录面板、Bunny 的「总管工作台」会话侧栏 | 全部停用 |
| `dev.roamblocks.home` | 页面、服务端和 worker 一起加载 | 只加载服务端和 worker：协调服务、任务执行、监听和工具都在，副本不含 `web.tsx`、`*.tsx`、样式和 `dist/` |
| 数据 | 会话、草稿、任务账本、授权、模型和数据 | 不变。切换不删除、不改写这些文件 |
| 发布副本 | 0.3.16 留在 `.local/rb-releases/0.3.16/` | 保留，可回退 |

停用的插件清单在 `scripts/native.mjs` 的 `uiPlugins`：旧工作台 v12 的 `activity`、`composer`、`conversation`、`dock`、`frame`、`menus`、`navigation`、`panels`、`start`，加上 `shell`、`lead`、`starter`、`steps` 和安装副本 `bunny`。

## 切换与回退入口

两条命令都在仓库根目录运行，默认作用于 `.local/pi-roam`；加 `--data <Pi 数据目录>` 指向隔离实例。Pi 要在运行中。

```sh
# 1. 准备并激活不含页面面的原生发布（0.3.17），走现有发布流程
node scripts/release.mjs stage --stage-for .
node scripts/release.mjs activate 0.3.17
# 2. 停用 RoamBlocks 界面插件，只保留协调服务
node scripts/native.mjs off
# 核对：native 为 true，home 为 loaded，界面插件为 off
node scripts/native.mjs status
```

回退到 0.3.16 和原界面：

```sh
node scripts/native.mjs on            # 先恢复界面插件
node scripts/release.mjs rollback 0.3.16
```

两条命令都只调用 Pi 自己的开关和已有的发布程序，不改 Pi 的文件、插件目录或发布副本。`native.mjs off` 在当前发布仍含页面面时直接拒绝，不把带页面的安装说成原生。`release.mjs` 之后的准备和切换照旧核对主线、插件状态和目录联接。

先停界面还是先切换版本都可以，`native.mjs off` 只要求当前发布已经是原生版。先激活再停用时，中间那段时间旧界面插件仍在，但 Home 的页面面已经不在。

## 激活回执

原来 30 秒的激活回执由页面写：`web.tsx` 挂载后调用 `Home.ready`，由 [server.ts](../plugins/roamblocks-home/server.ts) 的 `acknowledge` 落盘，超时就自动回退。原生版没有页面，谁也不再发这条回执。

回执的规则集中在 [receipt.ts](../plugins/roamblocks-home/receipt.ts)，两个写入口都只认 `state.json` 里本次切换记录的 `target` 和 `activation`：

- 页面：旧版仍按原样，`Home.ready` 报告它拿到的 activation。
- 本发布的服务端：没有页面时由它自己报告。它只在宿主构建并启动了这个副本之后才运行，`start()` 也只为同版本的协调程序 `fork`。因此这条回执证明的是「本次发布的服务端已被宿主加载并启动」，不代表页面渲染。

条件不满足就不写：不是本次目标版本、`installing` 已结束或没有 activation 时都是静默返回。切换成功后才有的 `state.json` 不会在下次重启时重写一份回执。`scripts/release.mjs` 等待、超时和自动回退的逻辑没有改，只把超时文案改成「新版未确认加载，自动回退」。

## 保留与失去

保留：协调子进程、任务账本、任务工作树、任务执行会话、独立审查、GitHub 监听、模型与用量、长期记忆、Bot 档案与授权、`rb_dispatch` 和 `rb_tasks` 主聊工具、Pi 原生会话与草稿、发布副本和回退。

随插件一起停用：Bunny 的「总管工作台」侧栏和它在主对话里的事项、约定、周期提醒工具；Lead 的总管面板；Home 的联系人、任务、记忆和运行记录面板；旧工作台 v12 的导航、面板和输入器。这些能力都还在 `scripts/native.mjs on` 加 `rollback` 之后可用，源码和测试也都在仓库里。

## 验证

```sh
# 单位回归：切换只调插件开关、先核对原生版、报告真实状态
node --test scripts/native.test.mjs
node --test plugins/roamblocks-home/receipt.test.ts
# 隔离实机：切到原生版、停用界面插件、读回页面、恢复并回退
pythonw.exe -I scripts/test-windows.pyw --step 900000 "…/node.exe" "…/python.exe" -I -X utf8 scripts/test-native.py
```

`scripts/test-native.py` 在 `.local/native-*` 建隔离实例，插件联接和正式环境相同（旧工作台 v12、Lead、Shell、Bunny）。本机 2026-12-30 实测：

- 隔离实例从旧工作台 v12 起步，准备并激活 0.3.17 原生版，78 个文件，没有 `.tsx`。
- 没有打开页面时激活成功，`ready.json` 的 activation 与 `state.json` 一致：回执由本次发布的服务端写出。
- `native.mjs off` 后 12 个界面插件为 `off`，`dev.roamblocks.home` 为 `loaded`；实例的 229 个数据文件全部保留。
- 重新打开页面：没有 `html[data-rb-layout]`、`dialog[data-rb-home]`、壳和面板节点，页面文字里没有「RoamBlocks」和「总管工作台」，`#root [data-frame]` 存在，页面错误为零。脱敏截图见 [原生首页](images/issue-43-native.png)。
- `native.mjs on` 后界面插件回到 `loaded`，`release.mjs rollback v12` 成功，页面重新显示旧工作台。

### 未验证

- 正式环境的实机切换由站长执行，本轮没有动正式安装。
- 切回 0.3.16 这类仍带页面的发布时，回执由打开的窗口写。窗口没开时 `release.mjs` 会在 30 秒后自动退回原生版。这一条要站长取舍：接受只有窗口打开时才能回退，还是给旧版也加服务端回执。
- 真实模型下的会话，以及只停用部分界面插件的中间态。

## 相关规则

旧界面插件的依赖见[工程资产清单](工程资产清单.md#插件与正式安装)。Home 的 `bot` 标记仍声明在 Lead 的命名空间。隔离实例停用 Lead 后 `dev.roamblocks.home` 仍为 `loaded`，页面没有报错；正式环境的历史联系人和新建联系人仍待站长试用核对。

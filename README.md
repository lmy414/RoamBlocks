# Mio

Mio 是站长基于 Pi Roam 搭建的个人工作台。站长在这里处理个人事务，和长期助理 Mio 对话，协调项目工程 Bot 的工作。仓库地址、目录和程序标识沿用 `RoamBlocks`。详见 [Mio 工作台与项目全景](docs/Mio.md)。

现行正式窗口是 Pi Roam 原生界面，Home 发布副本不含页面入口。版本、安装来源、加载项和回退见[版本与安装来源](docs/工程资产清单.md#版本与安装来源)。产品目标、现有能力和权限见[产品需求](docs/产品需求.md)。

## 现在能做什么

原生窗口里没有 RoamBlocks 的首页、壳、侧栏和面板，后台能力照旧保留：

- 每个开发任务使用独立会话、分支和工作树。
- 项目 Bot 的主对话与后台监听会话分开，后台事件不打断主对话。
- 任务执行、独立审查、长期记忆和 GitHub 监听。
- 升级、回退和激活回执。

下列入口只在带旧页面的版本可用。登录后默认进入 Bunny 首页，侧栏列出 Bot 联系人。点联系人进入该 Bot 的原私人会话，点「交办」委托工作，收到回报后退回补证或验收。侧栏底部展开版本号，可升级、回退到上一版，也可回到原工作台和旧任务。

原生界面的切换和回退见[原生 Pi 界面](docs/原生Pi界面.md)。旧页面的操作步骤见[首页插件说明](plugins/roamblocks-home/README.md)，各功能说明在 `docs/`。项目自主维护的三个循环见[项目自主维护的三个循环](docs/项目自主维护的三个循环.md)。

## Windows 原生前端（本地模拟）

`apps/desktop` 已合入 18 页 Windows Go + MyGo Native UI 原生前端，只使用本地合成数据，不接入真实会话，不安装或热更新正式环境。编译、启动和自测见 [apps/desktop/README.md](apps/desktop/README.md)，逐页入口、PR、应用模块说明、原生截图和验证状态见[Mio Windows 18 页原生前端验收清单](docs/Mio桌面端18页原生前端验收清单.md)。

最短试用路径：在 `apps/desktop` 按说明设置 `GOWORK=off`、`CGO_ENABLED=0` 和 `GOFLAGS=-mod=readonly` 后运行 `go run . -page 1`。进入后按 `Ctrl+K` 打开命令面板，输入 `01` 至 `18` 跳页（输入 `08` 留在命令面板本身），按 `Ctrl+\` 收起或展开侧栏，把窗口缩到 390 宽核对底部导航和抽屉。18 页均未站长验收，真实接入另行决定。

## 本机环境

以下步骤适用于已配置的本机环境。新克隆不含 `.local/`、原有插件联接和兼容副本。单独运行启动脚本无法复现正式工作台。

| 路径 | 用途 |
| --- | --- |
| `.local\node26\node.exe` | Node.js 26.15.1 |
| `.local\roam\node_modules\@earendil-works\pi-roam` | Pi Roam 1.11.0 |
| `.local\pi-roam` | 本机配置、会话数据和日志 |

本机配置只监听 `127.0.0.1:8788`。启动前确认数据目录仅当前用户可访问。插件通过目录联接挂到 `.local\pi-roam\plugins`。运行脚本时使用 `.local\node26\node.exe`，不要用系统 Node。

## 启动

双击 `scripts\start-pi-roam.cmd`，或在仓库根目录的 Windows 命令提示符中运行同一脚本。脚本优先使用本机的 Node.js 26，指定 `.local\pi-roam` 作为数据目录。服务已运行时，脚本只打印地址。

在本机浏览器打开 `http://127.0.0.1:8788/`。需要登录时，使用终端当次打印的 owner 一次性链接。**不要分享链接，也不要把它写进聊天、文档、日志和截图。**

## 本机更新与回退

正式包从已同步主线的干净独立工作树运行 `node scripts/release.mjs stage --stage-for <安装仓库>`。准备和激活前都要复查主线、CI 及任务状态。版本和来源必须与激活回执和目录联接一致。带旧页面的版本可在侧栏底部展开版本号手动升级或回退。原生版的切换和回退命令见[原生 Pi 界面](docs/原生Pi界面.md)。工程循环只准备安装包，激活由站长升级触发，见[升级与授权](docs/产品需求.md#升级与授权)。发布口径见[工程规范](docs/工程规范.md)和 `postmortem/007-release-source.md`。

## 门禁

新克隆要装一次提交前和推送前的门禁。

```sh
node scripts/guard.mjs install-hooks
```

提交前自动跑 `node scripts/guard.mjs staged`，推送前跑 `all`，推送后 CI 跑类型、格式、测试和全量扫描。门禁失败先修，不要绕过。

## 仓库

| 路径 | 作用 |
| --- | --- |
| `AGENTS.md` | Agent 每轮遵守的共识和流程 |
| `TASKS.md` | 当前任务、待验收项和历史任务 |
| `docs/产品需求.md` | 产品目标、已实现能力、待验收项和现行权限 |
| `docs/Mio.md` | Mio 的职责、权限、四个长期角色和验收场景 |
| `docs/工程规范.md` | 门禁、提交、测试、复盘和本机工程循环 |
| [工程资产清单](docs/工程资产清单.md)、[分叉核对](docs/分叉核对.md) | 安装来源、版本差异、数据归属和迁移建议 |
| `docs/决策记录.md`、`docs/体验记录.md` | 决定和试用记录 |
| `docs/项目自主运行.md`、[项目自主维护的三个循环](docs/项目自主维护的三个循环.md)、`docs/GitHub事件循环.md`、`github-loop/RUNBOOK.md` | 项目 Bot 自主运行和工程循环 |
| `docs/任务会话.md`、`docs/任务工作树.md`、`docs/会话与工作树.md`、`docs/长期记忆.md` | 任务会话、工作树和记忆 |
| `postmortem/` | 事后分析，改代码前先搜 |
| `plugins/` | 首页与联系人 `roamblocks-home`、总管入口 `roamblocks-lead`、窗口外壳 `roamblocks-shell`、工作树模块 `roamblocks-bunny`、会话内步骤 `roamblocks-steps`、旧工作台源码 `roamblocks-ui`、骨架 `roamblocks-starter` |
| `coordinator/` | Bunny 协调服务 |
| `github-loop/` | 本仓库 GitHub 事件循环 |
| `apps/desktop/` | Windows 18 页原生前端 Go 模块，只用本地模拟数据。编译、启动和最短试用见[原生客户端说明](apps/desktop/README.md)，逐页状态见[验收清单](docs/Mio桌面端18页原生前端验收清单.md) |
| `vendor/mygo/` | Mio 独立客户端采用的 Go 原生界面框架。来源、构建与补丁见 [MyGo 同仓维护](docs/工程资产清单.md#mygo-同仓维护) |
| `ui/tone/` | Tone UI 官方组件的构建入口、独立预览入口 `browser/` 和源样式 `styles/` |
| `scripts/` | 启动、门禁、本机发布、隔离测试、工作树迁移与回收 |
| `.github/` | CI、PR 模板和 issue 模板 |

## 接手

1. 读 `AGENTS.md`、[产品需求](docs/产品需求.md)、[Mio 工作台与项目全景](docs/Mio.md)、[版本与安装来源](docs/工程资产清单.md#版本与安装来源)和[新版工作台工程基线](docs/工程规范.md#新版工作台工程基线)。
2. 读 `TASKS.md` 的当前任务，只做其中一条。
3. 仅协作者可以新建 Issue 和 PR。改动走独立分支、PR、审查和门禁，见[参与说明](CONTRIBUTING.md)。

## 约束

- 仓库公开源码和文档。工作台现行只在本机运行，不部署、不上线。目标是自有服务器部署 Pi Roam 后安装本仓库插件包，见[产品需求](docs/产品需求.md#界面与多端使用)。实现和远程接入方式未定。
- 只允许已授权的[本仓库工程循环](docs/GitHub事件循环.md)按规则访问 GitHub。禁止远程访问工作台或向其他服务发送数据。
- 密钥、owner 登录链接、个人数据、日志、`.local/` 和 `node_modules/` 不提交。
- 本仓库自有代码采用 [MIT 许可证](LICENSE)。许可证只覆盖本仓库自己的代码。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

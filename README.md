# Mio

Mio 是站长基于 Pi Roam 搭建的个人工作台。站长在这里处理个人事务，和长期助理 Mio 对话，协调项目工程 Bot 的工作。仓库地址、目录和程序标识沿用 `RoamBlocks`；已安装界面仍显示旧名称，改名尚未实现。详见 [Mio 工作台与项目全景](docs/Mio.md)。

主线 Home 版本为 `0.3.16`（`plugins/roamblocks-home/release.ts` 与 `package.json`）。此前的 `0.3.15` 对应合并提交 `aef4fa6`（PR #39），`0.3.13` 对应 `80442298`（在 `0.3.12` 合并提交 `36218a1` 之上只合并 PR #28 和 PR #30）。此前本机安装核验回报确认 Home 0.3.13 曾激活并收到页面回执；当前正式窗口的版本和状态本轮未核对。Lead、Shell、Starter 仍从原工作区加载。替换源码前先看[安装来源](docs/工程资产清单.md#插件与正式安装)。产品目标、现有能力和权限见[产品需求](docs/产品需求.md)。

## 现在能做什么

- 登录后默认进入 Bunny 首页，侧栏列出 Bot 联系人。
- 点联系人进入该 Bot 的原私人会话。
- 点「交办」委托工作，收到回报后退回补证或验收。
- 每个开发任务使用独立会话、分支和工作树。
- 项目 Bot 的主对话与后台监听会话分开，后台事件不打断主对话。
- 侧栏底部展开版本号，可升级、回退到上一版，也可回到原工作台和旧任务。

操作步骤见[首页插件说明](plugins/roamblocks-home/README.md)，各功能说明在 `docs/`。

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

正式包从已同步主线的干净独立工作树运行 `node scripts/release.mjs stage --stage-for <安装仓库>`。准备和激活前都要复查主线、CI 及任务状态。版本和来源必须与实际页面回执和目录联接一致。站长在侧栏底部展开版本号后可手动升级或回退。已获授权的工程循环另有[自动激活路径](docs/产品需求.md#升级与授权)。发布口径见[工程规范](docs/工程规范.md)和 `postmortem/007-release-source.md`。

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
| `docs/项目自主运行.md`、`docs/GitHub事件循环.md`、`github-loop/RUNBOOK.md` | 项目 Bot 自主运行和工程循环 |
| `docs/任务会话.md`、`docs/任务工作树.md`、`docs/会话与工作树.md`、`docs/长期记忆.md` | 任务会话、工作树和记忆 |
| `postmortem/` | 事后分析，改代码前先搜 |
| `plugins/` | 首页与联系人 `roamblocks-home`、总管入口 `roamblocks-lead`、窗口外壳 `roamblocks-shell`、工作树模块 `roamblocks-bunny`、骨架 `roamblocks-starter` |
| `coordinator/` | Bunny 协调服务 |
| `github-loop/` | 本仓库 GitHub 事件循环 |
| `ui/tone/` | Tone UI 官方组件的构建入口 |
| `scripts/` | 启动、门禁、本机发布和隔离测试 |
| `.github/` | CI、PR 模板和 issue 模板 |

## 接手

1. 读 `AGENTS.md`、[产品需求](docs/产品需求.md)、[Mio 工作台与项目全景](docs/Mio.md)和[新版工作台工程基线](docs/工程规范.md#新版工作台工程基线)。
2. 读 `TASKS.md` 的当前任务，只做其中一条。
3. 改动走 Issue、独立分支、PR、审查和门禁，见[参与说明](CONTRIBUTING.md)。

## 约束

- 仓库公开源码和文档，工作台只在本机运行，不部署、不上线。
- 只允许已授权的[本仓库工程循环](docs/GitHub事件循环.md)按规则访问 GitHub。禁止远程访问工作台或向其他服务发送数据。
- 密钥、owner 登录链接、个人数据、日志、`.local/` 和 `node_modules/` 不提交。
- 本仓库自有代码采用 [MIT 许可证](LICENSE)。许可证只覆盖本仓库自己的代码。

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

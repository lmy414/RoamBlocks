# Mio

Mio 是站长基于 Pi Roam 搭建的个人工作台，也是站长的长期私人助手。站长可以和 Mio 聊天、安排生活和工作，也可以直接联系项目工程 Bot。工作台的目标是让站长在聊天中明确委托后，由 Mio 调用工具交给对应的项目负责人。仓库地址、目录和程序标识沿用 `RoamBlocks`。

## 现在能做什么

Windows 正式桌面应用已完成首装，正在第三阶段试用，尚未通过站长产品验收。应用使用 Go + MyGo 原生界面，连接本机 Mio 服务。该服务保存业务记录，经桥接使用隔离的 Pi 运行时。目前普通主聊没有派发工具。收到模型回复或用手动入口建单都不能证明聊天委托已跑通。试用反馈见[体验记录](docs/体验记录.md)，当前范围见[任务记录](TASKS.md)。

Pi Roam 原生宿主是另一窗口。RoamBlocks 的旧首页、壳、侧栏和面板已从宿主撤下，保留后台插件。带旧页面的版本和独立的 React 预览可用于回查和对照，均不是 Windows 应用的正式入口。宿主的切换和回退见[原生 Pi 界面](docs/原生Pi界面.md)。

## 本机环境

服务仅在本机运行。新克隆不带本机配置、业务数据和已安装组件。实际版本、来源和加载项统一见[版本与安装来源](docs/工程资产清单.md#版本与安装来源)。

## 启动

已安装时，从 Windows 的固定入口打开 Mio。开发运行和 Demo 有独立入口，见[第三阶段试用指南](apps/desktop/docs/第三阶段试用指南.md)。`scripts/start-pi-roam.cmd` 用于已配置的 Pi 宿主，不用于启动 Windows 应用。不要分享 owner 登录链接。

## 本机更新与回退

Windows 从本机稳定源读取签名整包，站长确认后切换或回退，见[Windows 安装与版本切换](apps/desktop/docs/Windows安装与版本切换.md)。Pi 插件采用单独的[发布流程](docs/工程规范.md#发布)，本机工程循环可以准备包，不能代替站长升级。两条流程见[升级与授权](docs/产品需求.md#升级与授权)。

## Windows 原生前端（本地模拟）

第一阶段的 18 页和第二阶段的交互 Demo 只使用本地模拟数据，保留各自的待验收记录。`-page` 和 `-capture` 用于隔离回归。编译和入口见[桌面端开发说明](apps/desktop/README.md)。

## 门禁

新克隆按[工程规范](docs/工程规范.md#门禁)安装 Git hooks。提交前和推送前检查隐私及禁入文件。纯文档按[纯文档改动](docs/工程规范.md#纯文档改动)核对内容和差异，保留 PR 审查、Issue 关联和扫描门禁。

## 仓库

| 入口 | 用途 |
| --- | --- |
| [产品需求](docs/产品需求.md)、[Mio](docs/Mio.md) | 产品目标、权限、职责与验收场景 |
| [决策记录](docs/决策记录.md)、[体验记录](docs/体验记录.md) | 已确认的决定和实际试用证据 |
| [三个循环](docs/项目自主维护的三个循环.md)、[GitHub 事件循环](docs/GitHub事件循环.md) | 项目自主维护目标和本仓库工程循环的实际边界 |
| [`apps/desktop/`](apps/desktop/README.md)、[`vendor/mygo/`](docs/工程资产清单.md#mygo-同仓维护) | Windows 原生客户端与同仓维护的界面框架 |
| [`services/mio/`](services/mio/README.md)、[`plugins/roamblocks-bridge/`](plugins/roamblocks-bridge/) | 本机业务服务与 Pi 运行时桥接 |
| [`plugins/`](plugins/)、[`coordinator/`](coordinator/)、[`github-loop/`](github-loop/) | Pi 宿主扩展、Bunny 协调服务和本仓库工程循环 |
| [`ui/tone/`](ui/tone/) | 旧宿主界面组件和独立 React 预览 |
| [`scripts/`](scripts/)、[`postmortem/`](postmortem/) | 工程工具、发布脚本和故障复盘 |

## 接手

1. 读 [AGENTS.md](AGENTS.md)、[产品需求](docs/产品需求.md)、[Mio](docs/Mio.md)和[工程规范](docs/工程规范.md)。
2. 读 [TASKS.md](TASKS.md)，只做当前授权的任务。改代码前查相关复盘。
3. 改动先开本仓库 Issue，再走独立分支、PR、审查和门禁。见[参与说明](CONTRIBUTING.md)。

## 约束

- 工作台只在本机运行，不对外部署。只有站长已授权的[本仓库工程循环](docs/GitHub事件循环.md)可按规则访问 GitHub。
- 不提交密钥、owner 登录链接、个人数据、会话内容、日志、`.local/` 或 `node_modules/`。
- 仓库自有代码采用 [MIT 许可证](LICENSE)。第三方代码遵守各自许可证。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

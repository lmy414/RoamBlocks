# RoamBlocks

用 Pi Roam 亲手做给自己用的可视化 UI 拼装编辑器。第一版只服务站长本人：主入口是空白结构化画布，把真实组件拖进来、嵌套、重排、直接改文字尺寸间距外观，手动操作零模型调用；编辑器本身是第一个项目，Agent 能往里加工具和命令。

本仓库现在只做交接准备：**入口、环境、共识、任务表**。编辑器业务代码还没开始写，留给站长在 Pi Roam 里按小步迭代亲手推进。

## 两个「工作区」，别混

| 位置 | 是什么 | 谁在用 |
| --- | --- | --- |
| `E:\M_Workbench\RoamBlocks` | Orca 工作区，也是本项目源码根目录（本 Git 仓库） | 协调者、派单 Agent、命令行 |
| `http://127.0.0.1:8788/` | Pi Roam 本地开发入口，站长在里面开发这个应用 | 站长本人（浏览器） |

源码只有一份，就是本目录；Pi Roam 只是启动一个本地服务并把同一个目录当项目文件夹打开。**不要在别处再建一份产品源码。**

## 启动

双击或命令行运行：

```
scripts\start-pi-roam.cmd
```

脚本做的事：把隔离的 Node 26.15.1 放到 PATH 前面 → 用隔离安装的 Pi Roam 1.11.0 启动本工作区的 Pi（`--dir .local\pi-roam`）→ 打印地址。已经启动时只打印地址，不重复起进程。

输出形如：

```
Pi Roam on E:\M_Workbench\RoamBlocks\.local\pi-roam, port 8788. Open http://127.0.0.1:8788/_pi-roam/sign-in/owner/#<一次性口令>
```

- 打开 `http://127.0.0.1:8788/` 即是应用页；首次需要点每次启动打印出来的 **owner 一次性登录链接**（`/_pi-roam/sign-in/owner/#…`）。该链接一次有效，一人一份，**不要贴到聊天、文档、日志或截图里**。
- 命令行重启 / 看状态 / 停下：

```
scripts\start-pi-roam.cmd                              :: 起或打印地址
set PATH=E:\M_Workbench\RoamBlocks\.local\node26;%PATH%
node .local\roam\node_modules\@earendil-works\pi-roam\dist\pi-roam.js --dir .local\pi-roam status
node .local\roam\node_modules\@earendil-works\pi-roam\dist\pi-roam.js --dir .local\pi-roam restart
node .local\roam\node_modules\@earendil-works\pi-roam\dist\pi-roam.js --dir .local\pi-roam stop
```

只监听回环 `127.0.0.1:8788`（`pi.json` 里固定端口 8788），不对外暴露、不开远程共享、不发布。

## 环境（已就位，别再装第二份）

- 隔离 Node：`.local\node26\` = v26.15.1（Pi Roam 要求 ≥ 26.15.1）。系统 PATH 上的 Node 24.19.0 **没动过**，全局 npm 也没装任何东西。
- 隔离 Pi Roam：`.local\roam\node_modules\@earendil-works\pi-roam` = 1.11.0（官方 npm 包）。
- Pi 的数据/状态/缓存：`.local\pi-roam\`（`--dir` 模式，日志在 `.local\pi-roam\logs\server.log`）。
- 该数据目录在工作区里而不是用户目录，Pi Roam 每次启动都会警告「可能在 profile 之外」，已用 `icacls` 只授权当前用户；密钥文件只在本机。
- 插件骨架：`plugins\roamblocks-starter\`（插件名 `dev.roamblocks.starter`，官方脚手架原样生成后仅改中文描述）。它通过一个目录联接（junction）挂进 `.local\pi-roam\plugins\`，改文件后 `apply` 即可热更新。

为什么用联接而不是官方 `pi-roam plugin install <文件夹>`：Windows 上未开发者模式时创建符号链接报 `EPERM`，`install`/`plugin check` 会在暂存阶段失败。联接是当前能用、且不需要改系统设置的等价做法（已实测加载成功）。

## 在 Pi Roam 里接手

第一次进 Pi Roam 后：

1. 用 owner 链接登录 → Home。
2. 打开 Coding 应用，**New project**，文件夹填 `E:\M_Workbench\RoamBlocks`，机器选 This device。这个 project 就是「编辑器项目」本身。
3. 在这个 project 里开一个 session，起步指令（一句话，直接粘）：

> 在本项目读 README.md、AGENTS.md、TASKS.md 和 docs/产品需求.md，按 TASKS.md 第 1 项开始：先把 ToneButton 和 ToneLocaleSwitcher 做成可独立预览的运行页面，别动其他任务。

4. 之后每一轮都只做 TASKS.md 里的一条，做完记 `docs/体验记录.md`，站长在浏览器里点一遍再看下一条。

**未验证项**：登录与 New project 这两步没有在浏览器里实走过（本轮只做到服务起来、页面 200、插件加载、测试通过），第一次由站长点。若 New project 里选不到文件夹，直接用 `Ctrl+K` 的 New project 或把路径贴进文件夹输入框。

## 仓库内容

| 路径 | 作用 |
| --- | --- |
| `README.md` | 这里：入口、环境、接手步骤、起步指令 |
| `AGENTS.md` | Agent 每轮必须遵守的共识和步进流程 |
| `docs/产品需求.md` | 已对齐的需求与显式未决项 |
| `docs/工程规范.md` | 改动怎么进仓库：门禁、提交、测试、事后分析 |
| `docs/决策记录.md` | 定了或推翻了一个做法，记一条 |
| `docs/体验记录.md` | 站长实际点出来的好用/不好用，逐条累积 |
| `postmortem/` | 出事之后的事后分析，改代码前先搜 |
| `TASKS.md` | 短任务、先后顺序、验收、当前进展 |
| `CONTRIBUTING.md`、`SECURITY.md` | 参与规则、安全漏洞怎么报 |
| `plugins/roamblocks-starter/` | 官方插件骨架，用来验证「插件能加东西」这条路 |
| `plugins/roamblocks-shell/` | 窗口外壳改造：标题栏并入页面，账号和状态放进竖向侧栏 |
| `scripts/` | 启动入口 `start-pi-roam.cmd`，门禁 `guard.mjs` 和 `git-hooks/` |
| `.github/` | CI、PR 模板、issue 模板 |
| `.local/` | 运行时：隔离 Node、隔离 Pi Roam、Pi 数据。**不进库** |

## 现在能做什么、还差什么

已验证（本轮实测）：

- 隔离 Node 26.15.1 + Pi Roam 1.11.0 能起服务，`--dir` 数据目录生效，端口 8788 只在回环，页面返回 200。
- 官方脚手架 `plugin new` 生成骨架成功；插件被 Pi 加载为 `on`（`plugin list` 显示 `dev.roamblocks.starter on 0.1.0`）。
- 骨架的 `tsc`、`npm test`（2 项）、`npm run test:page`（2 项）全过。
- 改插件源文件后 `pi-roam apply` 能热更新（`server reloaded` / `web reloaded`）。

已知限制：

- Windows：Pi Roam 官方标为「in progress」——停服务是硬杀、SSH 主机不可用、内置密钥库的钥匙未加密只靠用户目录权限。
- 数据目录在工作区内，每次启动都有 profile 之外的警告（已收权限，接受）。
- 浏览器里的 owner 登录、Coding 里 New project、以及编辑器本身的任何界面：都还没验证。
- Tone UI 不是 npm 上的 `tone-ui`（那是 2022 年的另一个 MUI 库）。真正的 Tone UI 是 Base UI + Tailwind v4 的官方 registry（`https://tonenote.chendahuang.com/r/tone/registry.json`，当前 235 项）。它**不在** Pi Roam 允许的宿主包清单里（`@base-ui/react/menu` 等子路径会被构建拒绝），所以第一套真实组件要在项目内独立预览里跑，能否直接嵌进 Pi Roam 页面要单独试验，别想当然。

## 约束（本仓库适用）

- 仓库公开（`lmy414/RoamBlocks`）：源码和文档进库。应用不部署、不上线。
- 仅本机运行；不改全局 Node/Pi/Orca 配置，不动其他项目；不联网付费、不起额外 AI 请求之外的自动化。
- 密钥、owner 链接、个人数据不进库。
- 许可证：MIT，见 `LICENSE`。只覆盖本仓库自己的代码。
- 新克隆要装一次提交门禁：`node scripts/guard.mjs install-hooks`。

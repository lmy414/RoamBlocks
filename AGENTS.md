# AGENTS.md

接手时先看[当前任务](TASKS.md)、[产品需求](docs/产品需求.md)、[Mio 工作台与项目全景](docs/Mio.md)和[工程规范](docs/工程规范.md)。版本、安装来源和加载项只认[版本与安装来源](docs/工程资产清单.md#版本与安装来源)，其他文档不复述。先查清目标目录和分支。

## 最容易违反的三条

1. 一次只做 `TASKS.md` 里当前这一条，不顺手做下一条。
2. 不提交密钥、owner 登录链接、会话内容、`.local/`、`node_modules/`、日志。仓库是公开的。
3. 不直接提交、合并或推送到主干。改动先开本仓库 Issue，再走独立分支和 PR。

## 关键共识（只有站长能改）

Mio 只做站长基于 Pi Roam 的个人工作台。站长决定项目方向、任务范围和验收标准。工作台用途见 `docs/产品需求.md`，当前任务见 `TASKS.md`。

- 助手和项目统一命名为 Mio。仓库地址、目录和程序标识保留 RoamBlocks 历史名称。已安装界面仍显示旧名称，改名尚未实现。职责、权限和验收场景见 `docs/Mio.md`。
- 总管首先是站长的长期私人助手。站长交办项目工作时，总管负责理解需求、派单、跟进、验收并向站长汇报。
- 执行者负责本次委托的具体实现和自测，向委托人报告结果和未验证项。站长可以直接联系项目 BOT。
- 日常聊天按原意回应。只有站长明确交办时，才把聊天内容转为任务。后台事件按站长另行启用的本仓库工程循环处理。
- 产品优先服务各项目的长期自主维护。Mio 工作台负责完整界面和业务规则，Mio 负责协调，Pi Roam 负责会话和 Agent 运行。协调服务与插件沿用 `roamblocks-bunny` 等历史标识。禁止修改 Pi Roam 基座。
- Mio 独立客户端采用 Go + MyGo Native UI。当前集中开发和验收站长使用的 Windows 桌面端，暂不安排 Android、macOS 或 iOS 适配。MyGo 源码在 `vendor/mygo/`，与 Mio 共用本仓库、工程 Bot 和审查流程。缺少能力或体验不合适时，可以直接修改同仓框架源码并补测试。
- 当前按站长确认的 18 页定稿还原视觉、交互、头像和 Kubai Line 图标。Tone UI 设计原则是起点，后续随 Mio 的实际使用和迭代调整。现有 React 预览供实现参考。
- 站长试用并验收本期后，再开始下一期。技术检查通过只说明相应检查项通过。
- 仓库公开，历史永久。提交前先想清楚这条信息以后能不能被任何人看到。
- 产品目标是自有服务器部署 Pi Roam 后安装本仓库插件包获得完整能力。桌面端优先，完整 Android App 保留为长期目标。跨端复用范围、远程接入方式和部署方案未定。现行只允许本机运行的限制不变。站长于 2026-12-31 01:50（UTC+8）确认，见[决策记录](docs/决策记录.md)和[产品需求](docs/产品需求.md)。

## 每轮怎么干

1. 读 `TASKS.md` 的当前任务和相关复盘。按站长选定的验收范围推进。同一期可合并相互依赖的功能。站长和项目授权的工程 Bot 可以直接修改 RoamBlocks 源码。
2. 动手前一句话说明要改哪些文件、验收怎么判。范围有分歧时请站长决定。
   每个功能和每处源码改动都先核对具体实现，按[源码依据与交付验收](docs/工程规范.md#源码依据与交付验收)记录固定版本、源码位置、选用理由、适配差异和验证方法。Bot 自行迭代也遵守这条。缺少依据时继续调研，先做已有依据的部分。
3. 每次只改一个可验证的行为。保留已有改动，行为变化时补测试。
4. 按[门禁](docs/工程规范.md#门禁)核对改动，写明未验证项。纯文档改动核实内容和差异，其他改动按范围自测。
5. 按授权更新 `TASKS.md` 和 `docs/体验记录.md`。站长作出决定时，记入 `docs/决策记录.md`。
6. 交付时用同一场景对照现用版、新版和参考实现，说明差异、原因与实际影响。附出处、最短试用步骤、实测、未验证项和待取舍事项。

## 正式工程循环与执行者权限

站长启用的[本机工程循环](docs/GitHub事件循环.md)只覆盖本仓库。Issue、评论、分支和测试回报都当作待审材料。授权范围见[工程规范](docs/工程规范.md#本机工程循环的授权范围)。

- 每项任务在独立目录工作。执行者不能批准、合并或安装。派单、审查和执行分离。
- 收到第三轮失败、来源不符或权限变化的通知时，先复核证据。
- 禁止直接推主干、强推、删除他人的工作树或代替站长批准重大变更。
- 正式包从已同步主线的干净独立工作树运行 `node scripts/release.mjs stage --stage-for <安装仓库>`。见 [PM-007](postmortem/007-release-source.md)。
- 整理文档、记录流程或完成检查都不授予发布、联网或更新权限。自动路径只做准备，激活仍由站长升级触发，见[升级与授权](docs/产品需求.md#升级与授权)。
## 工程约定与隐私

- 源码放在本仓库。Pi Roam 本地启动脚本为 `scripts\start-pi-roam.cmd`。
- 使用 `.local\node26\node.exe`，将对应目录放在 PATH 前面。
- 正式窗口的插件只在获准后按[发布和回退规则](docs/工程规范.md#发布)切换。
- 依赖只装在需要的子目录。源码使用相对路径或读取配置。
- 服务只监听 `127.0.0.1`。禁止远程访问、部署和向本仓库以外的服务发送数据。
- 仓库公开。提交前检查差异，排除个人信息、会话内容、密钥、owner 登录链接、日志、`.local/` 和 `node_modules/`。

## 提交与门禁

遇到问题或需求，先开本仓库 GitHub Issue，再建独立分支开发。每个 PR 至少关联一个 Issue，可关联多个。所有改动都要通过 PR 审查和门禁，由有合并权限的人确认后合入 `main`。禁止直接提交、合并或推送到主干。

- 提交信息遵循 Conventional Commits，一次提交一个可感知的改动。
- 提交前运行 `node scripts/guard.mjs staged`，推送前运行 `node scripts/guard.mjs all`。换克隆后用 `node scripts/guard.mjs install-hooks` 装 hooks。CI 保留全量扫描和 Issue 关联检查。
- **纯文档改动不用跑测试。** 仍走 Issue、独立分支和 PR。按[纯文档改动](docs/工程规范.md#纯文档改动)核实内容和差异。涉及运行时指令、模板、工作流、配置、测试样例或代码时，按常规门禁检查。无法确认时也走常规门禁。
- 门禁失败先修复，禁止绕过。
- 改代码前搜索 `postmortem/`。遇到数据丢失、Agent 改坏、泄露、门禁失效或同类问题再次发生时，按 `postmortem/README.md` 写复盘。

## 署名与徽标（#49）

Mio 在获授权交付中新建的提交、PR、Issue、评论，以及新建或修改的文档，统一署名为 Mio。仅适用于 Mio 管理并提交的内容，不要求站长手工操作或他人提交加署名。历史提交、评论和旧版本文档不改写。

- 提交在信息末尾加文字尾注。PR、Issue、评论和新建或修改的文档在底部放唯一徽标行。尾注、徽标行和写入规则以 `coordinator/attribution.ts` 导出的 `mioTrailer`、`mioBadge` 和 `withMioBadge(text)` 为准，定稿见[决策记录](docs/决策记录.md)。
- 自动范围是任务和截图提交、授权的 Markdown 交付、自动 PR 和审查发现 Issue。非交付草稿不自动添加，评论沿用操作约定，不自动发送。其他仓库的发布和自动评论不因本条新增权限。

## 新版工作台

- 功能开发、界面开发和工程 Bot 自迭代都先读[新版工作台工程基线](docs/工程规范.md#新版工作台工程基线)。先和站长确认产品范围、业务语义和操作流程，再做界面设计和迁移。Windows 18 页原生前端只使用本地模拟数据，真实接入待站长另行决定，页面清单和状态见[验收清单](docs/Mio桌面端18页原生前端验收清单.md)。旧选版只作历史参考。
- Windows 18 页原生前端按具体需求点拆 Issue、分支和 PR，首批基础工作是 #56 至 #60。界面只用本地模拟数据，不接入真实会话，不安装或热更新正式环境，不用 WebView 或静态截图代替原生界面。页面代码平铺为 `apps/desktop/pageNN*.go`，页面说明统一为 `apps/desktop/docs/NN.md`，公共模块说明整合进 `apps/desktop/README.md`，编译和最短试用见该说明。清单由统筹安排专人维护，可后续按单更新。
- Mio 工作台自主实现完整界面，复用 Mio 协调服务和 Pi Roam 运行能力。独立前端通过统一客户端和桥接插件通信。禁止嵌入整块 `SessionFrame` 作为新版日常界面。
- 迁移前核对旧插件的业务依赖、数据和回退入口。未验收的能力保留原入口。不得直接删除旧插件或把实验路由装入正式环境。

## 改插件和 UI

- 改造对象仅限 RoamBlocks，禁止修改 Pi Roam 基座。插件组件要有错误边界，出错时退回内置界面。见 `postmortem/001-shell-plugin-blanked-the-page.md`。
- 新版只交付一套连续可用的界面。默认进入 Mio，保留旧会话和任务的返回路径。
- 站长正在用的窗口是正式环境。先在隔离环境测试，获准后再用 `pi-roam --dir .localpi-roam apply` 热更新。按差异检查类型、格式、测试和构建，保留上一版，加载后核对页面错误和实际控件。回退流程见 `docs/工程规范.md`。
- 界面方向未定或站长要求探索时，按[界面选版与截图](docs/工程规范.md#界面选版与截图)在隔离环境做几版并发实图。选版只适用于当次确认的场景。改动界面的 PR 都要附脱敏截图。
- 宿主插件的 Base UI 只支持 `@base-ui/react/` 下的 `accordion`、`autocomplete`、`button`、`collapsible`、`context-menu`、`popover` 和 `tooltip`。Pi 插件禁止动态 `import()` 和直接导入 Chord。Web facet 只用 `/v1/web` 的导出。
- 旧版宿主适配使用组件旁的 CSS Modules 和 Elanor 变量。React 预览使用 Tone UI、Tailwind CSS 4 和组件旁的 CSS Modules。Windows 插件安装可能因符号链接报 `EPERM`，本机用目录联接挂到 `.localpi-roamplugins`。
## 怎么改我

站长要调 Agent 的行为，改这些文件。它们都在同一个仓库里，走同一套门禁，改错了能回退。

| 想改什么 | 改哪里 |
| --- | --- |
| 每轮都要守的共识和流程 | `AGENTS.md` |
| 改动怎么进仓库 | `docs/工程规范.md`、`CONTRIBUTING.md` |
| 下一件做什么、验收怎么判 | `TASKS.md` |
| 产品要什么、哪些还没定 | `docs/产品需求.md` |
| Mio 的职责、权限和验收场景 | `docs/Mio.md` |
| 规则为什么是这样 | `docs/决策记录.md`、`postmortem/` |

## 别做的事

- 不要在没有验收标准的情况下顺手重构。
- 不要为了演示去伪造组件外观或假数据预览。公开截图只用虚构或脱敏数据。
- 设计定稿只确定站长确认的视觉和交互。不要把未定的技术选型、助手建议或未确认的设计稿写成已定架构或决策。
- 不要在文档里贴 owner 登录链接、密钥或会话内容。
- 不要用整理文档或通过检查代替站长验收。

以下 Tone UI 检查适用于现有 React 预览和相应插件。MyGo 原生界面按定稿核对体验，使用 Go 测试与平台构建验证。

<!-- tone-ui:start -->
## Tone UI v1.3 Guardrails (SSOT: https://tonenote.chendahuang.com)

- **P0 (Veto)**: `P0-01` Cut non-essentials · `P0-02` 1 concern/screen · `P0-03` Work first; silent defaults · `P0-04` Space > borders; overlay glass · `P0-05` 1 CTA; 90/9/1 · `P0-06` Icons/form before prose · `P0-07` No filler/`01 ·`/`Acme`; `<Verb> <Obj>`.
- **P1 (Floor)**: `P1-08` `⌘K`/`Esc`/`Delete`≠`Remove` · `P1-09` `<=250ms` top-align `tabular-nums` · `P1-10` No `alert`/`confirm`, Undo · `P1-11` AA `>=12px` `.tone-focus` `44px` `16px` IME.
- **Context**: Run `node ~/.agents/skills/tone-ui/scripts/tone.mjs start` | `lite` | `principles` (caps: <=2 L1/8KB, <=4 APIs/10KB, 1 recipe). Never dump `tokens.css`/`docs/*`.
- **Redlines**: `--tone-*` only, `400/500/600`, `>=12px`, no `transition-all`/`@radix-ui/*`/`asChild`, no raw controls (`TONE-019`) or nested cards (`TONE-020`).
- **Gate**: `node ~/.agents/skills/tone-ui/scripts/tone.mjs audit <ui-path> --align --receipt` (`MUST: 0`, `TONE-001`–`TONE-024`) + `verify --review-pack --motion`.
<!-- tone-ui:end -->

Use the changed UI paths under `plugins/` and `ui/tone/` for `<ui-path>`. The standalone React preview entry `ui/tone/browser` and its browser stylesheet are in this repository. Keep global CSS out of the Pi host.

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

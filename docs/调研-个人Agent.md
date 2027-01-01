# 调研：个人 Agent 的三种做法

本文保留早期的三种个人助手路线对照，只记录当时的观察。现行技术分工见[工程规范](工程规范.md#新版工作台工程基线)。

## 一句话

- **兔子**：把「协调」做成一个长驻代理。
- **Orca Bot**：把「个人代理」做成挂在渠道上的机器人，跑你自己的 Claude Code、Codex。
- **Alma**：把「个人代理」做成整个应用，渠道、记忆、看板、指挥都在里面。

## 对照

| | 兔子 | Orca Bot | Alma |
| --- | --- | --- | --- |
| 开源 | MIT | MIT | MIT |
| 消息从哪来 | 飞书、Telegram、微信、QQ | 聊天、Slack、Linear、GitHub、定时 | Telegram、Discord、飞书、微信、邮件 |
| 谁在跑 | 自己的 harness | 你自己的 Claude Code、Codex 等 | 自己的代理，或 herdr 里的编码代理 |
| 它是什么 | 一份提示词加内置工具 | 一个文件夹里的代理会话 | 一个应用 |
| 记住 | 账本、事项简报、记忆 | `SOUL.md`（它是谁）加 `memory/` 目录（学到的东西） | 本地记忆，定期整理 |
| 派活 | 任务会话，独立目录 | worker：另一个代理会话，在 git worktree 里 | lead 指挥 thread |
| 要人决定时 | 问用户 | 发一个请求，在 Orca 里等你 | 聊天里问 |
| 定时 | cron | automations，PR 事件 | cron |
| 看板 | 桌面版有，源码里没有 | 没看到 | board：四列，卡片跟着 chat 走 |
| 主动行为 | 没有 | look around：定时自己巡视 | 没有 |

## 各自怎么做的

### 兔子

一份约 111 KB 的提示词，加一套内置工具和一张 SQLite。协调者是一个长驻主会话，每个任务是独立会话。细节见 `docs/方案-兔子.md`。

### Orca Bot

- 每个 bot 住在一台电脑的一个文件夹里。文件夹里有 `SOUL.md`（它是谁、干什么）和 `memory/`（它学到的东西，按主题分文件）。
- 每个会话开始前，Orca 给代理一段开场说明：怎么干活、它是谁、它记得什么。
- 渠道把事件变成「唤醒」：聊天、Slack、Linear、GitHub、定时、PR 事件、Composio 触发器。代理被唤醒后要在原地回复。
- 需要人决定时，它发一个「请求」，在 Orca 里等你。请求有状态：待处理、已答已送达、已答未送达、已取消。
- 改代码的活交给 worker：另起一个代理会话，在自己的 git worktree 里。
- 定时用 automations。另有 look around：定时自己巡视，有事就提出来。
- 云端有一个 connector-wake 服务，把 Slack、Linear、GitHub 的事件推到你的电脑。

### Alma

- 渠道：Telegram（长轮询）、Discord、飞书（走官方 lark-cli 的事件流）、微信、邮件。
- Lead：一个只指挥不干活的会话。拆目标、起 thread、追问、等结果、汇报。它不碰文件，Bash 只能跑 `alma`。每个 thread 的记录留在原地，它只拿引用。
- Legion：常驻的代理名册，小队绑定项目。
- Board：四列（待办、进行中、待验收、完成）。每张卡起一个 chat，卡跟着 chat 的状态自己走。人写卡、拖卡、验收。
- 记忆：本地，带定期整理（去重、过期、近似重复）。
- 定时：`alma cron`。
- 机器人房间：多个 bot 在一个房间里，各自有隐藏的思考线程。

## 对 Pi Roam 的结论

调研时核对过的 Pi Roam 能力包括：会话、子代理、插件（提示词节、代理工具、页面）、文档、画布、终端、端口转发。

三家都有、Pi Roam 缺或没确认的四件事：

1. 渠道（从 IM 进来）。
2. 定时唤醒。
3. 长期记忆。
4. 看板。

早期建议让 Pi Roam 承担页面外壳，另接渠道、看板和记忆。后续确定由独立客户端实现完整界面，Pi 保留运行和会话职责。

## 没查到的

- G3 code：本机没找到，名字不确定。
- T3 Code：只看到它的数据目录（有 ACP 接口和一个 server 数据库），没找到个人助手或 bot 的入口。
- 兔子桌面版的收件箱和发件箱那部分代码。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# RoamBlocks Bunny

`dev.roamblocks.bunny` 是旧版 Pi 插件。下文的工具表、运行约定和隔离回归用于维护这一实现。Windows 随包复用此目录的 `worktree.ts`，不加载 Bunny 总管、记忆工具或定时工具。Windows 的模型工具范围见[独立 Mio 服务](../../services/mio/README.md#原生会话与模型)。Pi 宿主的页面状态见[原生 Pi 界面](../../docs/原生Pi界面.md)。

## 在隔离环境验证

在仓库根目录运行下面的命令。使用 Node.js 26.15.1 和 `plugins/roamblocks-starter/` 已安装的开发依赖。新克隆需先在该子目录运行 `npm ci --ignore-scripts`。

```sh
node scripts/check-bunny.mjs --plugin-check --browser
```

脚本复制插件到临时目录，执行单测、页面测试、类型和格式检查，再用本地测试模型验证 Pi 会话。测试模型按脚本回答，工具调用、子代理、会话通信和重启都由 Pi 执行。测试不连接正式实例。Windows 下，脚本仅在测试子进程内为临时目录创建目录联接。

`--browser` 会额外启动无头 Chrome。可用 `CHROMIUM_BIN` 指定浏览器，用 `PI_ROAM_SHOTS` 指定忽略目录下的截图文件夹。省略 `--browser` 时只跳过浏览器步骤。

## 从总管会话使用

旧插件仅在获准的私人主聊启用。更换入口或停用不删除原会话记录。临时执行者看不到 Bunny 工具。完整试用样例见[历史快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/plugins/roamblocks-bunny/README.md#从总管会话使用)。

## 打开总管工作台

旧页面由 Pi 的 Coding 会话挂载，提供看板、审批、Bot 标记和记忆。原生宿主撤下了页面入口。审批只作用于本轮委托，不改变 Pi 的工具权限。

## 开发接口

0.2.0 注册了 41 个工具，供当前主对话在 Pi Code Mode 中调用。下表省略统一前缀 `rb__bunny__`。例如，`await tools.rb__bunny__assignment_list({})` 列出本总管的任务。

| 操作 | 工具 | 约束 |
| --- | --- | --- |
| 启用和停用 | `enable`、`disable` | `enable` 的可选参数 `model` 设置临时执行者的默认模型。首次省略时沿用 Pi 设置，之后省略会保留已选模型。 |
| 事项 | `space_create`、`space_list`、`space_get`、`space_update`、`space_link`、`space_brief` | `revision` 可防止覆盖其他修改。简报包含事项背景、当前事项和全局的有效约定。 |
| 近期约定 | `ledger_add`、`ledger_list`、`ledger_close` | 支持约束、纠正、待答问题和背景缺口。替代只作用于同类、同范围的有效条目。 |
| 派单和查询 | `assignment_create`、`assignment_list`、`assignment_summary` | 建单需要 `space`、`title`、`content`、`userWords` 和非空的 `doneWhen`。原话留在总管的任务记录里。 |
| 核验和续派 | `assignment_review`、`assignment_send` | 核验带上任务 ID、当前轮次、是否通过和依据。续派沿用原执行者，进入新一轮。 |
| 取消和停止 | `assignment_cancel`、`assignment_stop` | 取消只改本地记录。停止需另获授权，只作用于身份匹配的临时子代理。 |
| 送达核实和排队 | `assignment_reconcile`、`sync` | 核实只登记送达结果。`sync` 推进已获授权的排队任务。 |
| 一次性提醒 | `reminder_create`、`reminder_list`、`reminder_cancel` | 需要站长明确安排。`at` 为未来的 Unix 毫秒时间戳，`text` 是提醒内容。入队前可取消。 |
| 工作树 | `worktree_list`、`worktree_inspect`、`worktree_release` | 建单时指定 `worktree: true`。查看和释放时传任务 `id`。 |
| 记忆读写 | `memory_add`、`memory_list`、`memory_search`、`memory_update`、`memory_forget`、`memory_history` | 修改和遗忘时传当前 `revision`。查看事项记忆的历史要指定 `space`。 |
| 记忆整理 | `memory_summary`、`memory_suggestions`、`memory_merge` | 摘要按置顶和近期顺序摘录。归并时核对每条原记忆的编号、版本和范围。 |
| 周期计划 | `cron_create`、`cron_list`、`cron_update`、`cron_pause`、`cron_resume`、`cron_delete` | 需要站长明确安排。取消后保留终止状态和触发历史。 |

创建事项、添加约定、建单、续派和创建提醒时，调用方可指定 `requestId`。重试同一次操作时沿用原值。相同标识和不同内容会触发冲突。省略时用当前 Pi 工具任务的 ID，重新发起一次新的工具调用会得到新的 ID。

### 执行与回报

同一总管内的事项按入队顺序共用 20 个执行名额。建单、续派和验收等操作会尝试推进队列。等待批准或答复、执行失败、停止和待验收的任务都释放名额。收到回报后，主对话可用 `sync` 继续派发。队列没有独立的常驻发送进程。

临时执行者有 `worker`、`verifier`、`explore` 和 `mavis` 四种角色。指定 `reviewOf` 可以为已回报的任务另派核验单。核验单绑定原任务的当前轮次。临时核验和查证只申请读取工具。Pi 仍保留 Code Mode 和部分子代理通信工具。已有项目 BOT 沿用原会话权限。

项目 BOT 收到委托后，按来信中的示例用 Pi 原生 `agent-to-agent` 回信。普通最终答复只留在项目会话。每次来信能否回信取决于 Pi 的收件箱权限和回信额度。回报的首行格式如下。

```text
RB-BUNNY/1 <任务 ID> <轮次> reported
核验结果、证据和未验证项
```

可以把 `reported` 换成 `waiting_approval`、`waiting_answer`、`failed` 或 `stopped`。插件从 Pi 的输入记录核对来源。人手动输入同一行文字不会改变任务状态。临时子代理首轮也可直接给出普通最终答复。续派后只接受带本轮编号的报告，避免旧轮结果串入新轮。

### 重启和恢复

`worker.ts` 在当前会话的私有目录中维护 `roamblocks-bunny.sqlite`。`state.ts` 管事项和近期约定，`queue.ts` 管队列、轮次、事件和读取位置，`transport.ts` 适配 Pi 原生通信。主对话收到新输入时，插件在模型请求前收取回报，附上待办摘要和全局约定。完整事项简报按需读取。

重启时，`running` 任务继续等待原执行者。派发已经开始但回执缺失的任务转为 `uncertain`，占用名额，避免重复执行。已知执行者发来匹配本轮的协议回报时，插件补记送达。其余情况按以下步骤处理。

1. 用 `assignment_summary` 核对轮次、执行者和最近一次派发事件。
2. 查原生派发记录。仍然无法判断时，保留待核实状态。
3. 确认后用 `assignment_reconcile` 提交 `id`、`round`、`delivered` 和 `note`。临时单核实送达时还会校验原生子代理身份。确认未送达的任务标记为失败。首次派发失败且没有执行者身份时，需要明确重新建单。

### 独立 Git 工作树

临时子代理建单时可选 `worktree: true`。Pi 当前主对话的本机目录必须是含实体 `.git` 目录的仓库根。插件从已提交的 `HEAD` 创建同级目录 `bunny-<UUID>` 和分支 `bunny/<UUID>`。原仓库里未提交的改动、未跟踪文件和本机依赖不会随之复制。已有项目 BOT 一直使用原会话的目录。

续派前核对原生子代理身份、设备和目录。若子代理已归档，需先核对原生记录并恢复原执行者，再续派。任务结束后，先用 `worktree_inspect` 检查提交和未保存改动。只有明确获准、执行者已结束工作且目录通过清洁检查时，才可以释放。释放保留分支，合并另行处理。工作树隔离 Git 改动，执行者的文件访问权限仍由 Pi 管理。

### 长期记忆

记忆存在本地会话数据库，与近期约定和 Lead 的四份档案分开。站长可以直接在页面录入，或明确要求总管记录。记忆工具、候选提取和自动回忆限站长本人独享的私人主对话。页面管理接口另行核实登录站长和会话读取权限。

- **候选提取默认关闭。** 在「个人记忆」中点「开启提取」并确认。插件通过本地规则识别开启后本人新发的中英文偏好或习惯短句，不回填历史，不为提取额外调用模型。每份授权最多暂存 20 条候选，满 7 天的条目在下次读写候选时清理。可以编辑并选择范围后确认入库，也可忽略。关闭提取清空待确认内容。
- **自动回忆单独授权。** 明确启用 `enable({recall:true})` 后，插件按当前输入的前 1,000 个 UTF-16 码元匹配，在本次模型请求中附加个人置顶或相关记忆，合计最多 4,000 个 UTF-16 码元。候选不会作为记忆附加。设为 `false` 关闭回忆。停用总管会撤销两项授权并清除候选，保留已确认的记忆。
- **区分个人和事项。** 页面分范围显示。工具默认只查个人记忆，指定 `space` 时列表和搜索还会包含该事项。自动回忆只用个人记忆。整理建议最多列出 10 对同范围条目，按标题、正文或标签匹配，归并前由站长核对。
- **纠正和遗忘。** 编辑产生新版本。版本冲突时先核对最新内容。归并会移除原条目及其版本，忘记会删除该条目的所有版本。操作不会删除 Pi 原始聊天、已发出的模型请求或外部备份。敏感内容检测只能识别部分格式，请勿录入密钥。

### 一次性跟进提醒

`reminders.ts` 用 Pi 的持久任务记录提醒。每个主对话最多有 16 条待触发提醒，每条正文上限为 2,000 个字符。Pi 关闭期间不会发送消息，重启后由 Pi 恢复等待中的任务。

到期时，插件以“总管提醒”的身份把消息排到原主对话中。这会唤醒模型，可能产生调用费用。`queued` 只表示消息已入队。原对话已不再是主对话、总管已停用或模型不可用时，提醒记为 `blocked`。重新启用不会补发已拦下的提醒。

### 周期跟进

站长可以在总管会话中要求「每周一北京时间 9 点提醒我核对本周交付，共 4 次」。对应的参数是 `expression: "0 9 * * 1"`、`timezone: "Asia/Shanghai"`、`maxRuns: 4` 和提醒正文 `text`。五段 cron 依次表示分、时、日、月、星期。省略时区时使用本机时区。

也可用 `intervalSeconds` 设置 5 至 86,400 秒的间隔。间隔不足 60 秒时必须指定 `maxRuns`，且最多 10 次。每个主对话最多同时运行 16 个计划，每个计划保留最近 64 条触发记录。提醒会进入原会话，可能产生模型调用费用。提醒正文不能扩大原授权。

Pi 停机错过多个时点时，重启后最多补一次。上一轮仍在排队或处理时，本次记为 `busy`。成功入队记为 `queued`。到期时总管停用、会话转共享或无法确认权限等情况会阻止投递。用 `cron_list` 核对状态、下次时间和触发记录。暂停或取消只影响后续触发。

## 移植范围

参考版本为 MiniMax Code `83d6ef8`，许可见 [第三方声明](THIRD_PARTY_NOTICES.md)。本插件使用 Pi 原生会话、权限、模型和持久任务。长期记忆采用本地短句提取和人工确认，未接入上游后台模型自动整理、全量历史采集或外部消息渠道。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

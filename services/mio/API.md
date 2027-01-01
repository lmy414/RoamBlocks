# Mio API v1

[机器契约](api.v1.json)给出每个方法的入参、结果、响应包装与错误。[接线说明](README.md)包含启动配置、示例和重连流程。

以下状态按隔离测试记录。联测表示已从真实 HTTP 或 WebSocket 入口调用。[实测记录](api-evidence.json)按接口列出成功调用的测试名称。未测表示没有成功调用记录。逐方法测试使用受控运行时和独立临时目录。原生 Pi 另见[联测记录](acceptance/README.md)。

## 入口

| 方法 | 用途 | 状态 |
| --- | --- | --- |
| GET /v1/contract | 读取当前加载的接口 | 联测 |
| POST /v1/rpc | 统一读写入口 | 联测 |
| WS /v1/events | 补读和推送业务事件 | 联测 |
| WS /v1/stream | 订阅单个工作现场资源 | 联测 |

## RPC 和工作现场订阅

| 方法 | 用途 | 范围 | 操作 | 权限 | 验证 |
| --- | --- | --- | --- | --- | --- |
| `approval.decide` | 站长批准、拒绝或稍后处理原提案 | 私人或项目 | 写 | 站长 | 联测 |
| `approval.inbox` | 汇总待处理审批 | 全局 | 读 | 站长 | 联测 |
| `approval.list` | 查询授权与更新审批队列 | 私人或项目 | 读 | 站长 | 联测 |
| `attachment.get` | 按会话读取附件内容 | 私人或项目 | 读 | 站长 | 联测 |
| `attachment.put` | 上传当前会话的附件 | 私人或项目 | 写 | 站长 | 联测 |
| `budget.get` | 读取项目预算和当前月消费 | 项目 | 读 | 站长 | 联测 |
| `budget.release` | 解除预算暂停并重新核验额度 | 项目 | 写 | 站长 | 联测 |
| `budget.set` | 配置月度或单项预算和提醒阈值 | 项目 | 写 | 站长 | 联测 |
| `delivery.followup` | 仅为有回访授权的来源准备本机回执请求 | 项目 | 写 | 站长 | 联测 |
| `delivery.list` | 查询同一任务的交付、核验及各来源回访回执 | 项目 | 读 | 站长 | 联测 |
| `delivery.request` | 为已通过审查的任务准备交付或发布核验 | 项目 | 写 | 站长 | 联测 |
| `delivery.verify` | 核实本机回执与任务、审查轮次和来源绑定 | 项目 | 写 | 站长 | 联测 |
| `draft.get` | 读取当前会话的草稿 | 私人或项目 | 读 | 站长 | 联测 |
| `draft.save` | 按版本保存草稿，首次版本为 0 | 私人或项目 | 写 | 站长 | 联测 |
| `events.read` | 按全局递增序号补读事件 | 全局 | 读 | 站长 | 联测 |
| `job.progress` | 读取当前请求的最新生成片段 | 私人或项目 | 读 | 站长 | 联测 |
| `memory.add` | 从消息提出候选或直接录入站长确认的记忆 | 私人或项目 | 写 | 站长 | 联测 |
| `memory.change` | 确认、拒绝、修正、归档或授权共享 | 私人或项目 | 写 | 站长 | 联测 |
| `memory.forget` | 删除记忆及其版本，保留无正文的操作记录 | 私人或项目 | 写 | 站长 | 联测 |
| `memory.history` | 按记忆版本追溯修改 | 私人或项目 | 读 | 站长 | 联测 |
| `memory.list` | 列出记忆、候选和授权对象 | 私人或项目 | 读 | 站长 | 联测 |
| `memory.merge` | 合并同一会话的两条已确认记忆 | 私人或项目 | 写 | 站长 | 联测 |
| `message.get` | 读取单条消息 | 私人或项目 | 读 | 站长 | 联测 |
| `message.hide` | 从历史中隐藏或恢复消息 | 私人或项目 | 写 | 站长 | 联测 |
| `message.list` | 读取原会话消息和发送状态 | 私人或项目 | 读 | 站长 | 联测 |
| `message.recover` | 核对原请求结果，不重新发送 | 私人或项目 | 写 | 站长 | 联测 |
| `message.send` | 提交对话，离线时持久排队 | 私人或项目 | 写 | 站长 | 联测 |
| `message.stop` | 取消排队或要求原生运行时停止 | 私人或项目 | 写 | 站长 | 联测 |
| `model.catalog` | 列出运行时可用模型 | 全局 | 读 | 站长 | 联测 |
| `model.effective` | 查询单会话模型及继承来源 | 私人或项目 | 读 | 站长 | 联测 |
| `model.list` | 读取全局或项目覆盖项 | 私人或项目 | 读 | 站长 | 联测 |
| `model.policy` | 设置允许清单及执行者自动选型 | 私人或项目 | 写 | 站长 | 联测 |
| `model.policyGet` | 读取当前范围的选型规则 | 私人或项目 | 读 | 站长 | 联测 |
| `model.set` | 设置或撤销角色、项目或会话模型 | 私人或项目 | 写 | 站长 | 联测 |
| `node.create` | 设置监听渠道和缺陷派发规则 | 项目 | 写 | 站长 | 联测 |
| `node.list` | 查询项目监听节点及最近活动 | 项目 | 读 | 站长 | 联测 |
| `node.update` | 编辑或暂停指定监听节点 | 项目 | 写 | 站长 | 联测 |
| `notification.inbox` | 汇总所有项目和私人通知 | 全局 | 读 | 站长 | 联测 |
| `notification.list` | 列出未读消息、审批、预算及任务回报 | 私人或项目 | 读 | 站长 | 联测 |
| `notification.read` | 标记通知为已读 | 私人或项目 | 写 | 站长 | 联测 |
| `plan.create` | 站长确认一次性提醒或固定间隔计划 | 私人或项目 | 写 | 站长 | 联测 |
| `plan.edit` | 修改长期安排并重新确定起点 | 私人或项目 | 写 | 站长 | 联测 |
| `plan.get` | 核对当前计划 | 私人或项目 | 读 | 站长 | 联测 |
| `plan.list` | 读取长期安排、下次执行及上次结果索引 | 私人或项目 | 读 | 站长 | 联测 |
| `plan.once` | 仅调整下一次执行时间 | 私人或项目 | 写 | 站长 | 联测 |
| `plan.runs` | 追溯每次执行和回传消息 | 私人或项目 | 读 | 站长 | 联测 |
| `plan.state` | 暂停、恢复或取消安排 | 私人或项目 | 写 | 站长 | 联测 |
| `project.create` | 建立项目、Bot 和四个长期会话 | 全局 | 写 | 站长 | 联测 |
| `project.get` | 读取项目及权限 | 项目 | 读 | 站长 | 联测 |
| `project.list` | 列出项目和 Bot | 全局 | 读 | 站长 | 联测 |
| `project.pickRoot` | 从本机桌面原生对话框选择项目目录 | 全局 | 读 | 站长 | 联测 |
| `project.state` | 暂停、归档或恢复项目 | 项目 | 写 | 站长 | 联测 |
| `project.template` | 读取默认项目模板 | 全局 | 读 | 站长 | 联测 |
| `project.update` | 编辑项目资料、目录授权及三个循环 | 项目 | 写 | 站长 | 联测 |
| `release.reconcile` | 按当前版本和原回执核对中断的切换 | 全局 | 写 | 站长 | 联测 |
| `release.request` | 对当前版本和目标版本发起审批 | 全局 | 写 | 站长 | 联测 |
| `release.status` | 核对可用版本、当前版本和回退目标 | 全局 | 读 | 站长 | 联测 |
| `search` | 查询项目、会话、任务、消息、记忆、计划和设置 | 私人或项目 | 读 | 站长 | 联测 |
| `search.files` | 按文件名查找已授权项目目录内的文件，最多检查 64 个目录和 4096 项 | 项目 | 读 | workspace.files.read | 联测 |
| `service.status` | 查询运行时和工作现场连接状态 | 全局 | 读 | 站长 | 联测 |
| `session.edit` | 重命名或归档私人专题 | 全局 | 写 | 站长 | 联测 |
| `session.get` | 读取会话身份及原生绑定 | 私人或项目 | 读 | 站长 | 联测 |
| `session.list` | 列出私人会话或项目内的长期角色和执行会话 | 私人或项目 | 读 | 站长 | 联测 |
| `session.topic` | 新建私人专题 | 全局 | 写 | 站长 | 联测 |
| `task.accept` | 站长核对独立审查和交付证据后结案 | 项目 | 写 | 站长 | 联测 |
| `task.assign` | 明确交办，建立唯一任务和执行会话 | 项目 | 写 | 站长 | 联测 |
| `task.board` | 全局看板和主聊、工程 Bot 的任务进度 | 全局 | 读 | 站长 | 联测 |
| `task.edit` | 编辑尚未执行的委托和验收条件 | 项目 | 写 | 站长 | 联测 |
| `task.get` | 按项目读取任务和当前轮次 | 项目 | 读 | 站长 | 联测 |
| `task.list` | 从主聊或看板查询同一账本 | 项目 | 读 | 站长 | 联测 |
| `task.pause` | 暂停任务，保留原执行身份 | 项目 | 写 | 站长 | 联测 |
| `task.progress` | 从原对话或工程 Bot 读取任务进度及证据索引 | 私人或项目 | 读 | 站长 | 联测 |
| `task.reopen` | 重新打开已验收的委托，沿用原会话 | 项目 | 写 | 站长 | 联测 |
| `task.resume` | 确认授权后恢复排队或核对原请求 | 项目 | 写 | 站长 | 联测 |
| `task.review` | 交给独立审查角色复核本轮依据 | 项目 | 写 | 站长 | 联测 |
| `task.rework` | 退回原执行会话，保留工作树和分支 | 项目 | 写 | 站长 | 联测 |
| `task.steps` | 按轮次读取执行和审查依据 | 项目 | 读 | 站长 | 联测 |
| `usage.list` | 分页读取实际用量、估算及未知费用 | 私人或项目 | 读 | 站长 | 联测 |
| `usage.summary` | 汇总项目月度或单项任务用量、审查轮次及返工次数 | 项目 | 读 | 站长 | 联测 |
| `watch.ingest` | 接收项目反馈，按来源去重、按问题合单 | 项目 | 写 | 站长 | 联测 |
| `watch.list` | 查看监听证据、来源和关联委托 | 项目 | 读 | 站长 | 联测 |
| `watch.sources` | 按节点、来源或任务查询独立反馈及回访状态 | 项目 | 读 | 站长 | 联测 |
| `workspace.browser.close` | 关闭标签 | 项目 | 写 | workspace.browser | 联测 |
| `workspace.browser.frames` | 订阅 JPEG 帧 | 项目 | 订阅 | workspace.browser | 联测 |
| `workspace.browser.input` | 提交鼠标、键盘或输入法事件 | 项目 | 写 | workspace.browser | 联测 |
| `workspace.browser.list` | 列出标签 | 项目 | 读 | workspace.browser | 联测 |
| `workspace.browser.navigate` | 导航或刷新 | 项目 | 写 | workspace.browser | 联测 |
| `workspace.browser.open` | 打开隔离标签 | 项目 | 写 | workspace.browser | 联测 |
| `workspace.browser.resize` | 调整视口 | 项目 | 写 | workspace.browser | 联测 |
| `workspace.files.diff` | 比较本机文件和候选文本 | 项目 | 读 | workspace.files.read | 联测 |
| `workspace.files.download` | 按偏移取二进制块 | 项目 | 读 | workspace.files.read | 联测 |
| `workspace.files.list` | 列目录及版本 | 项目 | 读 | workspace.files.read | 联测 |
| `workspace.files.mkdir` | 创建目录 | 项目 | 写 | workspace.files.write | 联测 |
| `workspace.files.read` | 读取文本及版本 | 项目 | 读 | workspace.files.read | 联测 |
| `workspace.files.remove` | 按版本删除 | 项目 | 写 | workspace.files.write | 联测 |
| `workspace.files.rename` | 按版本重命名 | 项目 | 写 | workspace.files.write | 联测 |
| `workspace.files.upload` | 分块续传并提交 | 项目 | 写 | workspace.files.write | 联测 |
| `workspace.files.write` | 按版本写入文本 | 项目 | 写 | workspace.files.write | 联测 |
| `workspace.roots` | 列出项目授权根 | 项目 | 读 | workspace.files.read | 联测 |
| `workspace.terminal.input` | 写入终端 | 项目 | 写 | workspace.terminal | 联测 |
| `workspace.terminal.list` | 列出终端状态 | 项目 | 读 | workspace.terminal | 联测 |
| `workspace.terminal.open` | 创建受限终端 | 项目 | 写 | workspace.terminal | 联测 |
| `workspace.terminal.output` | 订阅终端输出及回放 | 项目 | 订阅 | workspace.terminal | 联测 |
| `workspace.terminal.resize` | 调整行列 | 项目 | 写 | workspace.terminal | 联测 |
| `workspace.terminal.stop` | 终止终端 | 项目 | 写 | workspace.terminal | 联测 |

## 桌面任务文件授权

桌面逐文件写入交办提交 `paths` 和 `expectedGrantVersion`。`paths` 是本次选中的 1–32 个现有受控文本文件，使用 `/` 分隔的相对路径。授权版本取自选择文件时的项目记录。版本不符时拒绝建单，重新选择后才可提交。只读交办不传这两个字段。

逐文件写入任务绑定原物理目录。恢复、返工、复审和重开都要核对原绑定。目录被换绑、替换或原绑定无法核实，须重新交办并选择文件。旧任务与进度仍可查。既有固定运行时不改变授权规则。

## 聊天记录分页

`message.list` 默认从最早记录开始，按加入顺序返回。传入 `newest: true` 则从最新开始倒序返回。下一页沿用相同方向，将 `next` 作为 `after`。`next` 为 `null` 时停止。

只在倒序首屏传入 `anchorId`，可从当前会话中一条可见消息开始向前读。该页包含目标消息。目标不可见时返回 `NOT_FOUND`。

## 附件与投递状态

先查 `service.status` 的 `attachments`。普通存储限制见 `storage`，原生提及限制见 `runtime`。没有相应声明时返回 `null`。单件上限取 `maxBytesPerItem` 和 `maxBytesTotal` 除以附件数后向下取整的较小值。

发送前拒绝保留原草稿。已排队的消息若确认未提交，返回 `failed` 和 `failureCode`。投递结果未知时返回 `uncertain`，用 `message.recover` 查询原请求。

## 业务事件

每条事件含 `seq`、`projectId`、`type`、`at` 和 `data`。时间为 Unix 毫秒。以下记录类事件的 `data` 包含 `id` 和 `revision`。收到后按标识重读最新记录。

| 记录 | 新建 | 更新 |
| --- | --- | --- |
| project | `project.created` | `project.changed` |
| session | `session.created` | `session.changed` |
| attachment | `attachment.created` | `attachment.changed` |
| draft | `draft.created` | `draft.changed` |
| message | `message.created` | `message.changed` |
| task | `task.created` | `task.changed` |
| step | `step.created` | `step.changed` |
| memory | `memory.created` | `memory.changed` |
| memoryHistory | `memoryHistory.created` | `memoryHistory.changed` |
| model | `model.created` | `model.changed` |
| modelPolicy | `modelPolicy.created` | `modelPolicy.changed` |
| budget | `budget.created` | `budget.changed` |
| notification | `notification.created` | `notification.changed` |
| plan | `plan.created` | `plan.changed` |
| planRun | `planRun.created` | `planRun.changed` |
| approval | `approval.created` | `approval.changed` |
| signal | `signal.created` | `signal.changed` |
| source | `source.created` | `source.changed` |
| delivery | `delivery.created` | `delivery.changed` |
| node | `node.created` | `node.changed` |

其他事件的载荷字段如下。

| 事件 | data |
| --- | --- |
| `memory.forgotten` | 已删除的记忆编号 `id` |
| `job.progress` | 请求编号 `id`，调用 `job.progress` 读当前片段 |
| `usage.changed` | 请求编号 `id`，刷新用量 |
| `workspace.changed` | 资源编号 `id`、类型 `kind`、动作 `action` |

## 工作现场流

终端订阅首帧包含 `id` 和 `after`。服务返回 `output`、`gap` 或 `exit`。每帧含 `id` 和 `seq`，输出附 `data`，退出附 `code`。收到缺口后重置终端视图。

浏览器订阅首帧包含标签 `id`。服务返回 `frame` 或 `closed`。画面含 `id`、`seq`、`url`、`width`、`height`、`format` 和 `data`。每帧均为完整 JPEG。断开后重新订阅原标签。

## 错误

| 错误码 | HTTP | 处理方式 |
| --- | --- | --- |
| `INVALID_ARGUMENT` | 400 | 检查字段及类型 |
| `UNAUTHENTICATED` | 401 | 重新核对本机身份 |
| `FORBIDDEN` | 403 | 核对项目、目标和能力 |
| `NOT_FOUND` | 404 | 重新查找资源 |
| `CONFLICT` | 409 | 重读状态和版本，核实原操作 |
| `LIMIT` | 413 | 缩小请求或分块 |
| `CANCELLED` | 409 | 停止请求并检查授权 |
| `UNAVAILABLE` | 503 | 检查服务配置或等待恢复 |
| `INTERNAL` | 500 | 先核对原请求结果再决定是否重试 |

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

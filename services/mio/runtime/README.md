# Mio 原生运行时

## 源码依据

本模块的基线是 `4d56965`，接口按 #172 的 `9a9f872` 中 `services/mio/runtime.ts`。Mio 保存业务账本，适配器只保存原生绑定及请求身份。Pi Roam 1.11.0 按 `968e9384` 的源码和本机发行包核对。

| 场景 | 参考实现 | 适配与验证 |
| --- | --- | --- |
| 人和后台提交 | [原生会话](../../../plugins/roamblocks-home/isolated-chat.ts) 第 220 至 240 行在人的连接上用 `submit`、`abort`。 [监听](../../../plugins/roamblocks-home/wake.ts) 第 321 行起用 `SessionControl.send`。Pi 的 `plugins/sessions/agent-conversation.ts` 第 126 至 166 行按人加请求前缀，`session-control.ts` 第 60 至 77 行按插件加前缀 | 独立服务使用站长登录连接。桥接插件提交后台输入，按原请求号恢复，不能换号重试 |
| 会话权限 | [监听](../../../plugins/roamblocks-home/wake.ts) 第 215 至 255 行核对私有会话、主对话、所有者和 Agent。Pi 的 `plugins/sessions/session.ts` 第 19 至 51 行在创建时判断模型和机器 | 桥接插件只创建私有子会话，核对所有者、Agent 和位置。独立审查每轮新建 |
| 模型 | [监听](../../../plugins/roamblocks-home/listener.ts) 第 183 至 199 行取 `SessionModels.list` 和 `definition`。Pi 的 `plugins/sessions/choice-checks.ts` 第 29 至 56 行按会话核验可用性 | 只提供本机模型，调用前再次核对原生模型和实际地址 |
| 工具和用量 | [任务执行](../../../plugins/roamblocks-home/task-executor.ts) 第 162 至 293 行在会话工作进程内核对原输入，限制工具和模型地址。第 332 至 390 行按原生回执范围读助手消息 | `worker.ts` 约束工具调用，按输入和回答条目取用量。测试执行、取消、复审和重复恢复 |
| 附件 | Pi 的 `plugins/files/contract.ts` 第 301 至 306 行提供 `Files.attach`。同目录 `upload.ts` 第 1 至 12 行说明一次性地址和落盘顺序 | 只向该 Pi 的本机上传路由发字节，使用文件提及。验证真实模型接收内容 |
| Git | [工作树](../../../plugins/roamblocks-bunny/worktree.ts) 第 45 至 85 行隔离 Git 环境，第 207 至 239 行核实目录与分支，第 371 至 429 行登记并验证。 [项目工具](../../../coordinator/project.ts) 第 11 至 52 行逐段检查文件 | 直接复用 `TaskTrees` 和 `git`，在独立授权范围内读取和修改文本。测试分支及提交不符、越界路径和返工 |
| 隔离验证 | [进程测试](../../../plugins/roamblocks-home/worker.test.ts) 第 140 至 236 行启动受控本机模型和临时 Pi。Pi 的 `src/api/v1/testing/test-server.ts` 第 366 至 417、661 至 679 行说明插件目录和签名客户端 | 临时目录内启动完整测试服务器，隔离模型和目录。禁止自动接入正式环境 |

Pi Roam 作为外部运行时直接调用。桥接插件使用官方 API。测试从本机发行包加载，具体版本和启动方式见下文。

# TASKS

## 当前状态

- [x] [#296](https://github.com/lmy414/RoamBlocks/issues/296) 已整理 [Mio 与 Orca 功能和接口对照](docs/mio-orca/README.md)。按功能名或 F001 至 F120 查操作、接口、源码和待确认项，也可[从接口反查功能](docs/mio-orca/接口目录.md)。后续讨论沿用原编号，接入方案待确认。

- [x] [#294](https://github.com/lmy414/RoamBlocks/issues/294) 完成 Orca 固定源码的同仓导入。站长授权按[来源豁免规则](docs/工程规范.md#orca-上游隐私门禁豁免)走常规 PR 和 CI。未运行上游、部署或切版。见[源码来源与复核](docs/工程资产清单.md#orca-同仓维护)和[站长决定](docs/决策记录.md#2027-01-01--orca-同仓维护)。

- [x] #288 文档清理已由 [#289](https://github.com/lmy414/RoamBlocks/pull/289)合入。分开 Windows 实装、离线 Demo、Pi 宿主与 React 预览。首轮 15 项[试用反馈](docs/体验记录.md#站长反馈)未标为已修复。
- [x] #290 已记录[聊天委托意图偏差的复盘](postmortem/020-assistant-intent.md)，补充[意图与验收检查](docs/工程规范.md#源码依据与交付验收)。只改文档，未修复产品行为。

- [x] #292 已记录站长确认的[Mio 命名与项目 Bot 管理范围](docs/决策记录.md#2027-01-01--mio-命名与项目-bot-管理范围)。仅更新文档，未开发、未切版。

## 首页交互原型

- [x] [#302](https://github.com/lmy414/RoamBlocks/issues/302) 已把[圆角与间距](docs/Mio圆角与间距.md)写入原型规范。用[检查命令](docs/Mio圆角与间距.md#执行检查)对照首页原版和独立样例。见[测量记录](docs/体验记录.md#首页圆角检查302)。

- [x] [#300](https://github.com/lmy414/RoamBlocks/issues/300) 站长在侧栏确认[首页第一层骨架](docs/决策记录.md#2027-01-02--首页第一层骨架)。[预览 Skill](.agents/skills/mio-home-preview/SKILL.md) 和 [React 入口](ui/tone/lab/Home.tsx) 随仓库维护。三栏先留白，等站长指定下一处。见[试用记录](docs/体验记录.md#首页骨架试用300)。

## Windows 第三阶段正式桌面产品（#236，试用中）

站长授权接入本机 `services/mio`，随后扩展到正式 Windows 应用。此前已合入接线、首装和应用内切版，详见[第三阶段验收清单](docs/Mio桌面端第三阶段验收清单.md)和[第三阶段试用指南](apps/desktop/docs/第三阶段试用指南.md)。隔离联测和窗口预检按各自的测试条件解读。旧试用队列不迁入正式业务记录。

- [ ] 站长在 Windows 正式应用中逐项验收[八条验收流程](docs/Mio桌面端第三阶段验收清单.md#八条验收流程)。其中，按[日常使用版交付标准](docs/产品需求.md#日常使用版的交付标准)重点核对聊天委托。用真实对话确认 Mio 调用工具派发、项目负责人收到委托、进度可查及原会话可以接续。手动入口、服务接口或受控用例不能证明聊天委托已跑通。

## 历史任务

以下条目保留原范围和结论。逐项 PR、执行记录和未验收项见[清理前的固定任务快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/TASKS.md)。历史开发指令不适用于当前任务。

| 范围 | 留存结论与入口 |
| --- | --- |
| 第一阶段 Windows 18 页（#56 至 #82、#121） | Windows 原生页面和公共模块已合入。只用本地模拟数据，站长未验收。逐页记录见[第一阶段验收清单](docs/Mio桌面端18页原生前端验收清单.md)。 |
| 第二阶段 Windows 交互 Demo（#126 至 #151，另含 #164、#175、#199、#204） | 30 项范围及技术实测见[第二阶段验收清单](docs/Mio桌面端第二阶段验收清单.md)。只读写独立演示数据，不访问真实项目和会话。站长未验收，也未替代第一阶段验收。 |
| Mio 独立服务（#172 至 #174） | 先于第三阶段授权。独立账本、Pi 原生适配及项目工具的验证范围见[服务端验收记录](services/mio/acceptance/README.md)。正式接线归第三阶段，独立运行、切换运行时和多端接续仍按[服务端目标](docs/Mio.md#服务端验收场景)分别验收。 |
| 产品需求与工程资产盘点（#53、#54） | Windows 优先，MyGo 同仓维护，取消自设文件大小上限。资产处置和后续验收见[工程资产清单](docs/工程资产清单.md)、[原决定](docs/决策记录.md)。 |
| 署名与徽标（#49） | 署名适用范围和历史保留规则已记录，站长验收项保留。见[决策记录](docs/决策记录.md)。 |
| 三个循环与独立模型配置（#38、#45、#162） | 保留四个长期角色和共用账本的决定。旧宿主技术记录与现在的 Windows 试用分开。真实派发、独立审查、返工、交付和回访的整体验收未完成，见[验收场景](docs/Mio.md#验收时看什么)。 |
| Pi 宿主撤下旧页面（#43、#46） | 保留后台插件，原生候选按无页面形态核对并做过隔离回退。实际窗口、历史联系人和草稿仍待验收。见[原生 Pi 界面](docs/原生Pi界面.md)及[PM-013](postmortem/013-native-candidate.md)。 |
| 旧宿主工作台和工程循环 | 项目监听、隔离执行、回收、中文输入、长期记忆等分项的测试与待验收记录仍见[历史任务快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/TASKS.md#L105-L220)。正式场景不能用隔离结果代替。 |
| 早期总管、窗口外壳与编辑器 | L1、U1 和 T1 至 T4 见[原计划与验收记录](https://github.com/lmy414/RoamBlocks/blob/36218a10d84726e90f35be73dbc0945f00451c04/TASKS.md#L64-L169)。画布及编辑器方向已撤销，历史排期不再有效。 |

### 2026-12-29 工程试点

Issue #2 项目 Bot 开发任务的隔离结果见[当时的任务记录](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/TASKS.md#L210-L214)和[任务工作树](docs/任务工作树.md)。真实任务的 PR 回执与回收未据此验收。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

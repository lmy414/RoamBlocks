# 参与 Mio

本仓库是站长给自己用的 Mio 工作台。仓库地址、目录和程序标识沿用 `RoamBlocks`。公开的是源码和文档。Windows 客户端、本机 Mio 服务和 Pi 宿主分别验证。正式试用和开发回归不共用数据。

本仓库仅允许协作者新建 Issue 和 PR。下面的提交流程供协作者使用。

## 动手前

遇到问题或需求，先开本仓库 GitHub Issue，再建独立分支开发。每个 PR 至少关联一个 Issue，可关联多个。所有改动都要通过 PR 审查和门禁，由有合并权限的人确认后合入 `main`。禁止直接提交、合并或推送到主干。在 PR 正文中给每个 Issue 单独写一行 `Closes #编号`。

- `AGENTS.md`：共识和每轮流程，Agent 每轮都会读。
- `docs/产品需求.md`：产品目标和现行权限。进展及待验收项见 [TASKS.md](TASKS.md)。
- `docs/Mio.md`：Mio 的职责、权限、四个长期角色和验收场景。
- `docs/工程规范.md`：改动怎么进仓库，含[新版工作台工程基线](docs/工程规范.md#新版工作台工程基线)。

## 提 Issue

- 问题用「问题报告」模板，写清复现步骤和实际看到的。
- 想法用「想法或需求」模板。先看 `docs/产品需求.md` 的「建议与待定事项」，很多事是有意留空的。
- 工程任务用「工程任务」模板，写清目标、范围和验收条件。
- 安全问题走 `SECURITY.md`，不要发公开 Issue。

## 提 PR

1. 一次 PR 只放一个改动。行为变化时补测试。
2. [纯文档改动](docs/工程规范.md#纯文档改动)不用跑测试。核实内容和差异，在 PR 中写明核对依据和结果。涉及运行时指令、模板、工作流、配置、测试样例或代码时，按[常规门禁](docs/工程规范.md#门禁)检查。无法确认时也走常规门禁。
3. 填 PR 模板，写清验收怎么判、没测到什么。实现依据和风险写在「实现依据与风险」一节。
4. 涉及界面的改动在正文附脱敏截图。
5. 提交信息用 Conventional Commits，写用户看到的变化。

## 本地准备

```sh
node scripts/guard.mjs install-hooks   # 装提交前和推送前的门禁
```

提交前自动跑 `node scripts/guard.mjs staged`，推送前跑 `node scripts/guard.mjs all`。CI 保留全量扫描，PR 必须通过本仓库 Issue 关联检查。常规改动还要通过类型、格式、测试和构建检查。门禁失败先修，不要用 `--no-verify` 绕过。

先看[工程规范的常规检查](docs/工程规范.md#常规检查)，按改动选择客户端、服务或插件的检查。Windows 正式安装不是开发入口。

## 权限边界

- 服务只在本机运行，只监听 `127.0.0.1`。禁止远程访问工作台、对外部署或向未经授权的服务发送数据。
- [本机工程循环](docs/GitHub事件循环.md)的 GitHub 授权只覆盖本仓库。执行者不能批准、合并或安装。
- 仓库公开，历史永久。密钥、owner 登录链接、个人数据、日志、`.local/` 和 `node_modules/` 不提交。

## 许可证

MIT，见 `LICENSE`。提交 PR 即表示你同意你的贡献按 MIT 授权。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

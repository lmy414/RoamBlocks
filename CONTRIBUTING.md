# 参与 Mio

本仓库是站长给自己用的 Mio 工作台。仓库地址、目录和程序标识沿用 `RoamBlocks`。公开的是源码和文档，应用只在本机跑，没有线上服务。

本仓库仅允许协作者新建 Issue 和 PR。下面的提交流程供协作者使用。

## 动手前

遇到问题或需求，先开本仓库 GitHub Issue，再建独立分支开发。每个 PR 至少关联一个 Issue，可关联多个。所有代码经 PR 审查和门禁通过后合入 `main`。禁止直接提交、合并或推送到主干。在 PR 正文中给每个 Issue 单独写一行 `Closes #编号`。

- `AGENTS.md`：共识和每轮流程，Agent 每轮都会读。
- `docs/产品需求.md`：产品目标、已实现能力、待验收项和现行权限。
- `docs/Mio.md`：Mio 的职责、权限、四个长期角色和验收场景。
- `docs/工程规范.md`：改动怎么进仓库，含[新版工作台工程基线](docs/工程规范.md#新版工作台工程基线)。

## 提 issue

- 问题用「问题报告」模板，写清复现步骤和实际看到的。
- 想法用「想法或需求」模板。先看 `docs/产品需求.md` 的「建议与待定事项」，很多事是有意留空的。
- 工程任务用「工程任务」模板，写清目标、范围和验收条件。
- 安全问题走 `SECURITY.md`，不要发公开 issue。

## 提 PR

1. 一次 PR 只放一个改动。行为变化时补测试。
2. 按改动范围完成[本地检查](docs/工程规范.md#门禁)，保留提交、推送和 CI 门禁。
3. 填 PR 模板，写清验收怎么判、没测到什么。实现依据和风险写在「实现依据与风险」一节。
4. 涉及界面的改动在正文附脱敏截图。
5. 提交信息用 Conventional Commits，写用户看到的变化。

## 本地准备

```sh
node scripts/guard.mjs install-hooks   # 装提交前和推送前的门禁
```

提交前自动跑 `node scripts/guard.mjs staged`，推送前跑 `all`，推送后 CI 跑类型、格式、测试和全量扫描。门禁失败先修，不要用 `--no-verify` 绕过。

## 权限边界

- 服务只在本机运行，只监听 `127.0.0.1`。禁止远程访问工作台、对外部署或向未经授权的服务发送数据。
- [本机工程循环](docs/GitHub事件循环.md)的 GitHub 授权只覆盖本仓库。执行者不能批准、合并或安装。
- 仓库公开，历史永久。密钥、owner 登录链接、个人数据、日志、`.local/` 和 `node_modules/` 不提交。

## 许可证

MIT，见 `LICENSE`。提交 PR 即表示你同意你的贡献按 MIT 授权。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# 参与 RoamBlocks

本仓库是站长给自己用的项目。公开的是源码和文档，应用只在本机跑，没有线上服务。

## 动手前

遇到问题或需求，先开本仓库 GitHub Issue，再建独立分支开发。每个 PR 至少关联一个 Issue，可关联多个。所有代码经 PR 审查和门禁通过后合入 `main`。禁止直接提交、合并或推送到主干。在 PR 正文中给每个 Issue 单独写一行 `Closes #编号`。

- `AGENTS.md`：共识和每轮流程，Agent 每轮都会读。
- `docs/产品需求.md`：要做什么、哪些还没定。
- `docs/工程规范.md`：改动怎么进仓库。

## 提 issue

- 问题用「问题报告」模板，写清复现步骤和实际看到的。
- 想法用「想法或需求」模板。先看 `docs/产品需求.md` 的「明确未决」，很多事是有意留空的。
- 安全问题走 `SECURITY.md`，不要发公开 issue。

## 提 PR

1. 一次 PR 只放一个改动，带上测试。
2. 本地跑过 `docs/工程规范.md` 里「门禁」列的命令。
3. 填 PR 模板，写清验收怎么判、没测到什么。
4. 提交信息用 Conventional Commits，写用户看到的变化。

## 本地准备

```sh
node scripts/guard.mjs install-hooks   # 装提交前和推送前的门禁
```

## 许可证

MIT，见 `LICENSE`。提交 PR 即表示你同意你的贡献按 MIT 授权。

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

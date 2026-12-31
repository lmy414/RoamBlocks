# 事后分析：自动候选门禁与原生发布不兼容

| 项 | 内容 |
| --- | --- |
| 编号 | PM-013 |
| 级别 | P3 流程问题 |
| 影响 | 自动候选门禁固定跑旧版界面测试脚本，0.3.17 起的原生候选会退出并被阻止发布。未在真实任务上验证触发，没有数据丢失 |
| 发生时间 | 2026-12-31 |
| 修复 | Issue #46，源码依据基线 `2b6b750` |

## 发生了什么

PR #44 于 2026-12-31 合入，0.3.17 的发布副本不再带页面：`scripts/release.mjs` 的 `groups` 只列服务端、worker 和工具文件，清单里没有 `.tsx`、样式和 `dist/`。自动门禁没有跟着分流，`github-loop/checks.mjs` 仍固定运行 `scripts/test-home-update.py`，该脚本在清单没有 `.tsx` 时退出并提示改用 `scripts/test-native.py`，门禁记为失败。`scripts/test-native.py` 原本只看安装目录的联接落点，`native.mjs off` 后联接指向无页面副本，原件断言过不去。

## 根因和修复

- **门禁入口写死**：`github-loop/checks.mjs` 的 `checkCandidate` 现在按候选 `plugins/roamblocks-home/plugin.json` 的版本分流。0.3.17 及以上运行 `scripts/test-native.py`，只认最后一行 `native checks completed`，0.3.16 及以下保留 `scripts/test-home-update.py` 和 `completedBrowser` 回执。原生候选要求旧版界面截图时直接拒绝，不生成截图。缺回执和截图拒绝都报 `RB_BROWSER_RECEIPT` 并阻止发布。
- **原件来源看切换记录**：`github-loop/checks.mjs` 的 `nativeRoots` 和 `scripts/test-native.py` 的 `originals()` 有记录时取 `roamblocks/native.json` 的原件，无记录且未切换时用联接当前的带页面原件。仓库路径、带 `web.tsx` 和已知 5 个目录、14 个插件 ID 的核对是门禁里 JS 父进程 `nativeRoots` 的职责，`scripts/test-native.py` 的 `originals()` 不单独执行同样的插件 ID 检查，只核对切换记录与联接、原件。隔离目录只联这 5 个原件，不带正式 Pi 数据。已安装环境的回退仍是 `native.mjs on` 加 `release.mjs rollback`。

## 影响和教训

没有数据丢失，没有改动正式安装。发布形态变了要一并改消费它的入口：发布脚本、隔离测试和自动门禁。回执只认本次检查入口自己的完成标记，同 [PM-009](009-browser-entry.md)。隔离脚本要读切换记录，不能只看联接指向。

## 验证

`python scripts/test-native.py` 的隔离浏览器流程已实测通过，用真实五个带页面原件，先无页面激活，再撤下其他插件页面，核对后台保留，再恢复和回退，以及最终回执。整个自动任务未验证。

回归方法：Windows 用 `pythonw.exe -I scripts/test-windows.pyw node github-loop/checks.test.mjs`，整组回归运行 `node --test coordinator/*.test.ts plugins/roamblocks-home/*.test.ts github-loop/*.test.mjs`。

## 补记：Windows 实测

基线 `c85a6e8` 实际运行 `checkCandidate` 时，Windows 补证场景的 SQLite 临时路径 262 字符：本机 SQLite WAL 251 字符成功、252 字符失败，相同测试在原长度失败、缩到 251 通过，缩短实验目录仍保留私有父目录和随机隔离。Windows Node 组合原 300 秒总限时实测用尽，改按 `scripts/test-windows.pyw` 的 900 秒总预算，每文件最多 300 秒，候选父进程另留 30 秒等启动器收尾。以上为分项实测，不代表整个自动任务通过。

## 相关文件

`github-loop/checks.mjs`、`scripts/test-native.py`、`scripts/test-home-update.py`、`scripts/release.mjs`、`docs/GitHub事件循环.md`、`postmortem/009-browser-entry.md`

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

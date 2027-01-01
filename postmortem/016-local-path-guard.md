# PM-016 本机临时目录与工程私有依赖绝对路径漏检

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-016 |
| 级别 | P3 流程与隐私门禁缺口 |
| 影响 | 未合入或待审查的改动摘要与构建/测试定位输出中，曾出现开发机 Windows 临时目录子路径与工程绝对路径下的 `.local/.../node_modules` 路径；门禁未能提前拦截，存在泄露本机目录结构、用户编号与运行布局的风险。 |
| 发生时间 | 2027-01-01 |
| 修复 | 本单提交 `fix(guard): 补齐临时目录与工程依赖绝对路径检查` |

## 发生了什么

- 在 #224 的测试程序定位信息中，测试可执行文件位于 Windows 盘符下的临时目录子路径（形如 `<盘符>:/Temp/<用户名>/<子目录>/...`），由于未落入 `Users` 或 `home` 目录，原有门禁未予拦截。
- 在 #230 的工作目录摘要中，输出了本机工程绝对路径下的私有依赖目录（形如 `<盘符>:/<工程目录>/.local/.../node_modules`），虽然门禁拦截了仓库内以 `.local/` 或 `node_modules/` 命名的已跟踪文件路径，但未拦截文档或代码文本内容里出现的本机绝对路径字符串。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 2027-01-01 | #224 测试程序定位与 #230 工作目录摘要暴露门禁盲区 |
| 2027-01-01 | 本单在 `scripts/guard.mjs` 补齐两类绝对路径内容规则，在 `scripts/guard.test.mjs` 增加正负例回归，并记录本复盘 |

## 根因

### 问题一：内容规则仅覆盖 `Users` 与 `home` 用户目录

**位置**：`scripts/guard.mjs`

原有 `CONTENT_RULES` 中的 `本机用户目录路径` 只匹配 `<盘符>:/Users/<用户名>` 与 `/Users/<用户名>`、`/home/<用户名>`。当开发机将临时目录配置在独立盘符的 `Temp/<用户名>/<子目录>/` 下时，正斜杠、反斜杠、双反斜杠转义及 Git Bash 盘符前缀表示均会绕过检查。

修复后在 `CONTENT_RULES` 增加 `本机临时目录路径` 规则，识别 Windows 盘符（正斜杠、单反斜杠、双反斜杠转义）与 Git Bash 盘符前缀（`/<盘符>/`）下的 `Temp/<用户名>/<子目录>`，同时豁免 `<...>`、`${...}`、`%...%`、`...`、`…` 等脱敏占位、相对路径、`%TEMP%`/`$TMPDIR` 环境变量以及 Linux `/tmp/`。

### 问题二：`FORBIDDEN_PATHS` 不检查正文中的工程绝对路径

**位置**：`scripts/guard.mjs`

原有 `FORBIDDEN_PATHS` 只检查 Git 暂存区或工作区内的文件路径是否包含 `.local/` 或 `node_modules/`，未对文件内容中的本机工程绝对路径做扫描。

修复后在 `CONTENT_RULES` 增加 `本机工程私有依赖绝对路径` 规则，覆盖任意工程绝对路径（Windows 盘符正反斜杠、转义反斜杠及 Git Bash 盘符前缀）下的 `.local/.../node_modules`，同时保留相对路径（如 `.local/roam/node_modules`）、环境变量路径与脱敏占位示例，避免误拦合法文档与测试夹具。

## 站长受到的影响

无正式数据丢失；需要在额外隐私检查中人工兜底拦截并补做本单门禁加固。

## 经验教训

- 仅靠 `Users`/`home` 前缀无法覆盖独立盘符 `Temp` 目录下的用户或编号子目录。
- 仅靠路径黑名单（`FORBIDDEN_PATHS`）只能拦住文件入库，无法拦住命令输出、摘要或文档正文带出的本机绝对路径；路径格式在 Windows 下同时存在正斜杠、单反斜杠、JSON/字符串转义反斜杠与 Git Bash `/<盘符>/` 四种形式，规则与回归测试必须全部覆盖。
- 门禁自身测试的负例与正例构造不得把触发字面量直接写进仓库文件，应动态拼接正例字符串并使用脱敏占位编写文档。

## 预防措施

已落地：

- [x] `scripts/guard.mjs`：新增 `本机临时目录路径` 与 `本机工程私有依赖绝对路径` 两条内容规则，覆盖正斜杠、单反斜杠、双反斜杠转义与 Git Bash 盘符表示，保留相对路径、环境变量与脱敏占位。
- [x] `scripts/guard.test.mjs`：补充 `staged` 与 `all` 模式下的正负例回归测试，验证合法测试数据不被误拦。

待办：

- [ ] 后续如新增其他本机工具链绝对路径输出，同步补充至 `scripts/guard.mjs` 的 `CONTENT_RULES` 与 `scripts/guard.test.mjs`。

## 相关文件

- `scripts/guard.mjs`
- `scripts/guard.test.mjs`

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

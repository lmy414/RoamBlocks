# 事后分析

复盘记录故障影响、根因和防复发措施。动手前先查同类记录。

## 什么时候写

- 站长的内容丢了，或者保存、撤销、重做出错。
- Agent 的改动改坏了东西。
- 密钥或 owner 登录链接泄露。
- 门禁或 CI 没拦住本该拦住的问题。
- 同一类问题第二次出现。

## 怎么写

1. 复制[复盘模板](000-template.md)，文件名用 `NNN-短标题.md`，编号在现有最大编号上加 1。
2. 按模板填。根因要写到具体的文件和代码，不写「疏忽了」这种话。
3. 预防措施分「已落地」和「待办」。已落地的写清落在哪个测试、哪条规则里。

## 产品意图偏差

- [PM-020 聊天委托](020-assistant-intent.md)记录对话委托如何变成手动填表，以及验收如何核对实际执行者。

## 历史编号

- [PM-009 浏览器入口](009-browser-entry.md)记录隔离测试入口丢失。独立预览侧栏的[原稿](009-tone-preview-sidebar.md)也曾用 009，整合版见 [PM-010 预览侧栏](010-tone-preview-sidebar.md)。
- 011 有两份历史记录。[PM-011 终端弹窗](011-test-terminal-popups.md)记录集成测试期间的终端弹窗。[PM-011 Windows 焦点](011-windows-test-focus.md)记录后台测试和子进程抢占焦点。保留原件，引用时带短名和链接，不只写编号。

## 写完之后

- 预防措施里能自动化的，落到 `scripts/guard.mjs`、测试或 CI。
- 能写成规则的，加进 `AGENTS.md` 或 `docs/工程规范.md`。
- 改动大到要定一个新做法，在 `docs/决策记录.md` 记一条。

改代码前先搜这个目录。修同一个区域时，先读相关的事后分析。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

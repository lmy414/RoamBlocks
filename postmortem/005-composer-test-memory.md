# PM-005 输入框测试在卸载断言处耗尽堆内存

> 历史记录取自本地提交 `3e518a0`。文中的路径和验证结果对应当时的工作树。当前测试入口见[工程规范](../docs/工程规范.md#门禁)。

## 概述

| 项目 | 记录 |
| --- | --- |
| 编号 | PM-005 |
| 级别 | P2，单个测试进程退出 |
| 发生时间 | 2026-12-28 约 22:08，按本地测试副本的时间估算 |
| 影响 | 输入框页面测试未跑完。未发现正式窗口中断或数据丢失 |
| 修复 | 等页面关闭后断言布尔值，在工作台测试入口增加检查 |

## 发生了什么

执行者给输入框增加提及和工具行测试。在模拟页面中请求移除组件后，测试立即检查入口标记是否消失。执行者报告 Node 进程发生 `JavaScript heap out of memory`，退出码为 134。上一次类似事故见 [PM-004](004-board-test-memory.md)。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 约 22:08 | 执行者报告测试设有 512 MiB 老生代堆上限。进程运行约 23 秒后退出 |
| 约 22:09 | 将断言改为比较布尔值，在同一位置得到 `true !== false`。移到 `await page.close(ctx)` 后，两项测试通过 |
| 22:10 至 22:11 | 总管复查未发现相关残留测试进程。正式组合的两项输入测试和插件检查通过 |
| 22:22 至 22:25 | 新增预检及正反用例，随后串行复测。五个正式插件的 7 项页面测试通过，含旧预览的整包共 10 项通过 |

## 根因

`plugins/roamblocks-ui/composer/composer.test.tsx` 曾在 `page.render(null)` 后立即执行下列断言。

```ts
assert.equal(document.querySelector("[data-rb-single-row]"), null);
```

此时查询仍可能返回元素。相等断言失败后，Node 会尝试格式化元素及关联对象。更换为布尔断言后得到的失败值证实了检查时机过早。原进程未采集堆快照，无法确认各类对象的内存占比。

现在先在 `finally` 中等待 `page.close(ctx)` 完成，再检查标记是否移除。

```ts
assert.equal(Boolean(document.querySelector("[data-rb-single-row]")), false);
```

## 站长受到的影响

本次失败发生在本地模拟测试进程中。后续核对时系统约有 32 GiB 可用内存，Pi 正式会话仍可访问。没有采样故障发生时的系统峰值。

## 预防措施

### 已落地

- [x] `scripts/check-tone-ui.mjs` 在页面测试启动前调用 `scripts/check-page-assertions.mjs`，用 Starter 已有的 TypeScript 解析测试文件，拒绝把常用 DOM 查询直接与 `null` 作相等断言。
- [x] `scripts/check-page-assertions.test.mjs` 覆盖带类型参数的查询、跨行及交换参数位置的断言，同时验证布尔值、数量、属性值和普通空值断言仍可用。
- [x] `docs/工程规范.md` 记录卸载断言的等待时机、预检范围和串行运行要求。

### 待办

- [ ] 预检只识别直接查询的常见写法。经变量传递的节点、断言别名和其他封装仍需代码审查。后续接入其他插件测试时，先复核其断言写法和误报情况。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

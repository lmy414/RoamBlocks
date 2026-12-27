# 事后分析：Shell 插件渲染出错，页面整页白屏

## 概述

| 项 | 内容 |
| --- | --- |
| 编号 | PM-001 |
| 级别 | P1 功能不可用 |
| 影响 | 站长正在用的 Pi 窗口整页白屏，从 22:17 到我回报为止 |
| 发生时间 | 2026-12-27 22:17 |
| 修复 | 去掉 `isElement`，加错误边界 `Guard`，标记函数加 `try` |

## 发生了什么

我在给站长正在用的窗口换外壳插件。标题栏版（账号还在顶行）apply 后正常。改成竖向侧栏版再 apply 时，侧栏里的账号组件渲染抛错。插件组件外面没有错误边界，React 把整棵页面树卸载，页面白屏。

之后 `apply` 的热更新不再触发重载：页面宿主随树一起卸载了。我用截图工具发的 F5、Ctrl+R 和窗口消息都没有生效。截图工具的按键和点击在 Windows 上要真实的鼠标键盘，会把窗口提到前台，按它的规则不能不问就用。站长当时在别的窗口里，不知道 Pi 白屏。

## 时间线

| 时间 | 事件 |
| --- | --- |
| 22:17 | 第二次 apply，账号组件抛 `TypeError: isElement is not a function`，页面白屏 |
| 22:20 | 改成读 `props.href`，加 `Guard`，apply。页面没有重载，仍白屏 |
| 22:21 | 试 F5、Ctrl+R、刷新命令四种窗口消息，都无效 |
| 22:29 | 去掉插件的 `package.json`（Plugins 页显示 needs install），插件回到 `on` |

## 根因

### 问题一：插件组件没有错误边界

**位置**：`plugins/roamblocks-shell/web.tsx`

问题代码：侧栏直接返回 `<nav>`，一处抛错就带走整页。

```tsx
return <nav aria-label="Pi" className="shell-side">…</nav>;
```

修复：包在 `Guard` 里，出错时退回内置标题栏。标记顶行标签的函数也加了 `try`。

### 问题二：没测就 apply

**位置**：我的操作。

没有页面测试，`tsc` 和 biome 也不检查宿主给的运行时导出。改完直接 apply 到正在用的窗口。

### 问题三：宿主给的 React 里没有 `isElement`

**位置**：`plugins/roamblocks-shell/web.tsx`

```tsx
import { isElement } from "react";
const href = isElement<{ href?: string }>(account) ? account.props.href : undefined;
```

修复：自己读 `node.props.href`。

## 站长受到的影响

Pi 窗口白屏，直到我回报。窗口里没发出的输入框内容是否还在，没有确认。

## 经验教训

- 插件的渲染错误能把整页带走。自己的组件要有错误边界。
- 站长正在用的窗口就是生产环境。`apply` 之前要测。
- 后台改不了别人窗口的焦点和按键。恢复白屏要靠站长。

## 预防措施

已落地：

- [x] `Guard` 错误边界，侧栏出错时退回内置标题栏
- [x] 标记顶行标签的函数不往外抛错
- [x] `AGENTS.md` 加了「改插件和 UI」一节

待办：

- [ ] 页面测试：让 Shell 插件在页面测试里渲染一遍再 apply。这次没搭通：页面测试的宿主不会自动画 chrome 的 frame，直接渲染组件也不出图
- [ ] 插件加上 `package.json` 后 Plugins 页显示 needs install，原因没查
- [ ] 查清 Pi 窗口白屏后，除了请站长按键，有没有后台能触发的重载

## 相关文件

- `plugins/roamblocks-shell/web.tsx`
- `plugins/roamblocks-shell/shell.css`

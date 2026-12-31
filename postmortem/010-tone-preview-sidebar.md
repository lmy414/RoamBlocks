# PM-010 独立预览的桌面侧栏消失

> 这份复盘在独立预览目录中原编号为 009。整合时保留主线的 [PM-009](009-browser-entry.md)，将本篇编为 010。预览源码和测试仍在原工作区。

## 概述

2026 年 12 月 29 日，独立预览接入 Tone UI 的应用外壳后，桌面侧栏消失。站长无法从侧栏切换联系人。影响限于本机预览，级别为 P2。正式窗口未加载这次改动。

## 时间线

以下时间均为北京时间。

| 时间 | 事件 |
| --- | --- |
| 21:01 | 桌面检查截图只显示对话区。检查没有验证联系人是否可见。 |
| 21:47 至 21:49 | 在 922 像素宽的预览里复现。侧栏节点存在，实际宽度为 0。移除插件样式作用域后，宽度恢复为 240 像素。 |
| 21:56 | 浏览器通过桌面、窄屏和切换草稿检查。 |

## 根因与修复

ToneAppShell（`ui/tone/browser/app-shell.tsx` 第 302 至 332 行） 用 `hidden md:flex` 控制侧栏。桌面媒体查询已命中。浏览器构建（`ui/tone/browser.mjs` 第 24 至 31 行） 把工具类放在 `utilities` 层。旧的 `ToneRoot` 还加载了 Pi 插件的样式（`plugins/roamblocks-home/dist/tone.module.css` 第 430 至 432 行），并给外层元素加上 `tone.scope`。插件的 `.hidden` 没有放入层，优先级高于 `md:flex`。此时桌面菜单也按设计隐藏，两个入口都不可用。

独立浏览器入口（`ui/tone/browser/index.tsx` 第 26 至 39 行） 现在只用 `browser.css`，保留动效和图标提供器。React 组件自行绘制控件，省去 `.tone-app` 给原生按钮添加的边框。Pi 继续使用自己的样式文件。

## 导航适配

预览采用 Tone UI 1.3.0（`9fe8c8befb601248`）。应用外壳（`ui/tone/browser/app-shell.tsx` 第 445 至 469 行） 在桌面和抽屉中复用 `sidebarHeader` 和 `sidebar`。预览的 `desk.tsx` 把总管放入前者，把 `ProjectNav` 放入后者。`desk.module.css` 负责头像居中和工作树缩进。头像（`ui/tone/browser/avatar.tsx` 第 197 至 232 行） 沿用项目本地画稿。

官方导航（`ui/tone/browser/sidebar-nav.tsx` 第 91 至 115 行） 将带子项的父按钮用于展开。预览的 `projectItems` 给项目和运行中的工作树分别设置目标，点项目名直接进入直聊。借助官方断点（`ui/tone/browser/tone-runtime.tsx` 第 226 至 278 行），窗口变宽时关闭抽屉。组件许可见第三方声明（`plugins/roamblocks-home/dist/THIRD_PARTY_LICENSES` 第 1 至 21 行）。

## 预防措施

### 已落地

- 本机预览的 `sidebar.py` 用 Playwright 检查可见宽度、头像位置和项目按钮。宽度从 768 像素减至 767 像素时，验证侧栏切换为菜单。再打开抽屉并放宽窗口，验证桌面入口恢复。
- 分别在总管、项目和工作树输入不同草稿。往返切换后逐项核对内容。搜索无结果时仍能进入总管。测试只使用示例数据。

### 待办

- 预览获准进入产品后，把可见性和切换用例移到正式页面测试中。当前本机检查未覆盖 Pi 宿主。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

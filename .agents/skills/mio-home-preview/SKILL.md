---
name: mio-home-preview
description: 在 Alma 侧栏打开 Mio 首页 React 原型，按站长反馈逐项调整布局或组件并实时预览。适用于首页骨架、悬浮标题卡、左右栏和交互试用。正式 Windows 客户端、Pi 插件和发布另走各自流程。
---

# 试用 Mio 首页

先看[本轮任务](../../../TASKS.md)和[已确认的首页骨架](../../../docs/决策记录.md#2027-01-02--首页第一层骨架)。站长点名哪个区域，就改那一处。页面只显示原型。不要在外面再加工具栏、说明或选版入口。

## 打开页面

在目标工作树根目录运行。按仓库约定使用 Node.js 26 和 Bun。Windows 上让后台进程无窗运行，避免打断正在试用的人。

```sh
bun install --cwd ui/tone/lab --frozen-lockfile --ignore-scripts
bun run --cwd ui/tone/lab dev
```

首次运行或锁文件变化时才需安装依赖。已为同一工作树启动预览时，复用原进程和标签页。默认地址为 `http://127.0.0.1:41868/`。端口被其他进程占用时，用 `bun run --cwd ui/tone/lab dev --port 41869` 指定空闲端口。不要停止他人的服务。

在 Alma 中用 `alma iab goto http://127.0.0.1:41868/` 打开命令打印的地址。改过端口就用实际地址。用 `alma iab read-dom` 确认标题卡有左右开关。预览运行期间保留服务。需要停止时，只结束这次启动的开发进程。

## 迭代一个组件

在 [Home.tsx](../../../ui/tone/lab/Home.tsx) 里组合 React 组件。[Workspace](../../../ui/tone/lab/Workspace.tsx) 的 `canvas` 放底层页面，`left`、子元素和 `right` 分别放左、中、右栏。空着的区域不用填示例。调尺寸看 [layout.ts](../../../ui/tone/lab/layout.ts) 和 [Workspace.module.css](../../../ui/tone/lab/Workspace.module.css)。用现有 Tone 样式与 Kubai Line 图标。

保存后检查原页是否更新。普通组件和样式改动支持热更新。改变 Hook 顺序可能重建组件，改启动配置需要重启。不要为了检查而重置站长正在试用的页面。用独立浏览器验证，给站长留在同一页面上继续试。等这处确认后再加下一处。

## 圆角与间距

按 [Mio 圆角与间距](../../../docs/Mio圆角与间距.md)检查指定区域。未指定页面或组件时，先确认范围。已有半径变量时调整对应区域的变量。先检查同级和 4 像素网格，再由外向内按间距递减，保留普通圆角回退。交付时逐项列出 `元素: 旧值 -> 新值`。

## 验证

从工作树根目录运行以下命令。浏览器检查需要 Python Playwright 和 Chromium。最后两条命令还需要已启动的预览。端口变更时在测试命令后加 `--port 41869`。

```sh
bun run --cwd ui/tone/lab check
bun run --cwd ui/tone/lab build
python -I -B ui/tone/lab/test_corners.py
python -I -B ui/tone/lab/check_corners.py --scope home
python -I -B ui/tone/lab/test_preview.py
```

核对桌面和窄屏下三个区域的实际尺寸。收放两侧、拖动分隔处、双击复原，再用方向键调宽。标题卡保持原位。浏览器检查应输出 `Mio preview checks passed`。三栏留白的断言对应首版骨架，站长确认新增内容时随场景更新。预览不读写正式会话，不接模型，不触发安装或发布。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

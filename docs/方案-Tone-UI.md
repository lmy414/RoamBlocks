# 工作台布局、插件与回退

本文记录旧 Pi 布局和九个界面插件。Windows 用 Go + MyGo 实现原生控件，React 预览是独立的界面对照。仓库里的 `design/mio-ui/DESIGN.md` 是 v10 历史稿。Windows 对照 v12 定稿，仓库没有 `inset-shell.mjs`，无法从这里复现该设计脚本。

## 在当前会话试用

旧版演示的布局切换和菜单见[固定快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/方案-Tone-UI.md#在当前会话试用)。这一节保留作旧插件回归入口，不适用于 Windows 或 Pi 原生界面。

## 九个独立开关

| 目录 | Pi 插件名 | 接入方式与停用效果 |
| --- | --- | --- |
| [sidebar](../plugins/roamblocks-ui/sidebar/) | `dev.roamblocks.navigation` | 注册最近会话查询和导航区，接入 Shell 的 BOT 列表。停用后恢复原列表和项目树 |
| [frame](../plugins/roamblocks-ui/frame/) | `dev.roamblocks.frame` | 通过 `PaneTabBar` 和 `PaneTab` 绘制桌面标签栏及组菜单，管理会话标题、菜单、收展开关、排版和总管欢迎语。停用后恢复原生标签和 Shell 开关 |
| [start](../plugins/roamblocks-ui/start/) | `dev.roamblocks.start` | 管理首页、项目页和空对话。撤销时移除快捷入口，保留原生编辑器 |
| [conversation](../plugins/roamblocks-ui/conversation/) | `dev.roamblocks.conversation` | 通过 `SenderLine` 和 `AnswerFoot` 绘制发送者与回答操作，提供按轮定位、代码和表格导出。停用后恢复原入口与列宽 |
| [activity](../plugins/roamblocks-ui/activity/) | `dev.roamblocks.activity` | 在摘要旁按需展开步骤。卸载后移除展开区，原生摘要仍可用 |
| [composer](../plugins/roamblocks-ui/composer/) | `dev.roamblocks.composer` | 提供写作快捷操作和回形针按钮。停用后恢复原附件入口和输入行布局 |
| [dock](../plugins/roamblocks-ui/dock/) | `dev.roamblocks.dock` | 按会话区域挂载工具栏和更多视图。卸载后撤销留白和折叠样式，已有视图由 Pi 管理 |
| [panels](../plugins/roamblocks-ui/panels/) | `dev.roamblocks.panels` | 按面板提供查找、定位、路径和视图切换。停用后移除新增入口和面板样式 |
| [menus](../plugins/roamblocks-ui/menus/) | `dev.roamblocks.menus` | 绘制命令分组、消息结果和偏好选择行，提供搜索返回、设置目录和收件箱查找。停用后恢复原组件，移除标记和附加入口 |

[Lead](../plugins/roamblocks-lead/bots.ts) 用个人标记 `dev.roamblocks.lead.bot` 识别 BOT。联系人按 `bot.row` 区分，沿用 `RailModel` 提供的链接与选中状态。取消标记不会删除原会话。Bunny 继续用会话标识关联事项。

### 插件和 Pi 各自负责什么

- **阅读**　插件使用 Pi 提供的回答原文、引用回调和时间。缺少安全剪贴板能力时保留 Pi 的复制按钮，未获引用回调时省略该入口。插件用 `Message.Sender` 标明发送者，仅在 Pi 提供 `useOpenConversation()` 回调时显示子会话按钮。Transcript 负责消息正文、流式输出、选区、跟随滚动、代码高亮和代码原有的复制操作。
- **写作与附件**　插件提供提及、文件、命令和工具排版。候选菜单根据获焦编辑器的 `aria-controls` 关联。只有同一编辑器内存在唯一可用的附件入口时，插件才用 Elanor 的 `Composer.Attach` 绘制回形针。原入口在新按钮生效后隐藏，停用时恢复。文件类型、多选和附件处理沿用 Pi 的配置。
- **模型与发送**　插件为模型和思考按钮增加图标和展开箭头。模型名、选择菜单、模式、消耗、发送和停止由 Pi 提供。Shell 管理页脚。分栏不足 36 rem、有额外操作或位置报错时允许分行。低于 29.25 rem 时，可切换的模型按钮只显示图标。根字号为 16 px 时，两个阈值分别为 576 和 468 px。
- **标签与搜索**　`frame` 绘制桌面标签栏、组菜单、关闭按钮、未读点和右键菜单。改名或分栏缩窄时滚动到当前标签。Pi 管理拖放、添加视图、分屏和手机菜单。绘制失败时切回 Elanor 标签和 Pi 组菜单。`menus` 使用 `CommandGroup` 和 `CommandResultContent` 排列组标题、图标、消息内容和时间。标题和选项仍是分组的直接子元素。Pi 保留原始结果、高亮、根菜单、选项和键盘操作。
- **面板和弹层**　插件提供查找、跳转、筛选和菜单返回。Pi 继续管理标签拖动、文件编辑、终端、差异评论、确认和权限。桌面偏好行通过 `PreferenceChoice` 接入，仅在选择不同值时调用 Pi 的 `onPick`，保留数字或字符串类型。窄屏、触屏和渲染失败时回到 `PickRow`。其余弹层、收件箱和设置控件保留原事件和焦点处理。Bunny 与 Lead 继续处理表单和审批，样式适配不读取表单值。

工具栏从 `SessionTabs` 和 `SessionParts` 读取当前会话的入口。已有步骤和子会话按完整标签标识切换。主聊天和子代理编辑器共享一个会话区域时，优先由主聊天挂载工具栏。

## 共享控件与状态

`plugins/roamblocks-ui/package.json` 使用 Pi Roam 1.11 的多插件目录结构 `chord.plugins`。除九个工作台模块，源码包还登记了默认关闭的 `preview`。它使用四个虚构 BOT，预览里的 C 双行仅供旧实验使用。

- [Tone UI 官方提交](https://github.com/realchendahuang/tonenote/tree/95cdb924accd12f6c476fc4a340bee9fd6238240)中的 `@tone-ui/css` 为 1.3.0。[清单](../vendor/tone-ui/manifest.json)记录了 24 个上游文件的摘要，包括 11 份组件样式、10 份主题样式、CSS 入口、包声明和 [MIT 许可](../vendor/tone-ui/LICENSE)。
- `shared/index.ts` 导出 `ToneScope`、`ToneButton`、`ToneInput`、`ToneAvatar` 和 `ToneBadge`。局部样式映射 Elanor 主题变量。Pi 提供 React，未开放上游头像需要的 `@base-ui/react/avatar`，因此这里用本地 React 控件适配官方 CSS。
- `scripts/prepare-tone-ui.mjs` 校验源文件后，生成 `shared/recipes.module.css` 和 `shared/recipe-names.ts`。45 个样式名称覆盖列表、分段选择、折叠区、表格、代码块、菜单、对话框、进度条等，包含同一组件的多个子区域。`toneClass` 合并局部作用域、组件类和当前模块的样式。生成时保留许可和圆角回退，略去 Biome 暂不支持的 `corner-shape`。不加载全局重置、字体或整套主题。
- 新建控件直接使用共享组件或 `toneClass`。需要保留 Pi 原控件的区域只添加对应的样式类，停用时只撤销本次添加的内容。源码中有引用可用于查漏，运行状态仍需逐项检查。
- Pi 会把共享模块分别打入各插件。`frame` 通过带版本的 `pageSlot` 保存排版，在 `html[data-rb-layout]` 上公布当前选择。其他插件只读取这个属性。卸载 `frame` 时，独立模块使用默认间距。
- 热更新可能重新挂载其他面板，尚未持久化的搜索词、焦点和折叠状态可能重置。不要把草稿或会话内容复制进布局偏好。正式更新前先核对当前会话、面板和已保存状态。

## 复测

在仓库根目录使用 Node.js 26.15.1 和 Starter 已有依赖。以下命令不启动浏览器或第二个 Pi 服务。页面测试使用模拟数据，按组串行执行。

```sh
node scripts/sync-tone-ui.mjs verify
node scripts/prepare-tone-ui.mjs --check
node --max-old-space-size=512 --test --test-isolation=none --test-concurrency=1 --test-timeout=15000 scripts/check-page-assertions.test.mjs
node scripts/check-tone-ui.mjs --only sidebar,conversation,composer,dock,frame,activity,start,panels,menus
node scripts/check-tone-ui.mjs --only all
```

指定 `--only sidebar` 可单测导航。省略参数只检查旧预览。旧的 `--browser` 会启动浏览器和测试服务，不用于当前窗口试用流程。修改上游抽取规则后，用 `node scripts/prepare-tone-ui.mjs` 重新生成。来源和许可见[离线同步说明](../vendor/tone-ui/README.md)。

## 发布与回退

Pi 原生宿主的页面撤下、后台保留和恢复见[原生 Pi 界面](原生Pi界面.md)。旧插件的切换命令仅留在[历史快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/docs/方案-Tone-UI.md#发布与回退)。页面白屏时，宿主不一定能自行重载，见 [PM-001](../postmortem/001-shell-plugin-blanked-the-page.md)。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# 工作台布局、插件与回退

工作台对照 [Alma 桌面版](https://github.com/yetone/alma/tree/3bf6b2f674418c2fb5240bb81598e7f439d32ed7) 的聊天与项目截图，以及 `desktop-native/internal/app/` 的排版和交互。最左侧全局窄栏由 Shell 保持原样。九个插件提供导航、阅读、写作和辅助面板等操作。Pi Roam 管理会话、编辑器、面板和权限。

## 在当前会话试用

1. 第二栏默认打开「会话」。A 标准把会话、项目和两个筛选按钮放在列表下方，B 和 C 放在顶部。先选项目，再点「最近」选择「工作中」或「未读」。筛选作用于已加载的会话，有下一页时点「加载更多」。切到「项目」可找置顶和归档，返回会话后保留筛选。右键会话或按 `Shift+F10` 打开菜单，可以把原会话标为 BOT。点总管头像返回已绑定的会话，右键管理档案。
2. 聊天标签显示所属工作区和会话名。A 标准中，聊天单独占一组且标题空间足够时，顶栏显示主聊天已加载的消息数。只统计当前列表中已绘制的发言和回答，滚动时数量可能变化。箭头返回上级，省略号打开「会话操作」。重命名、归档和删除按权限出现。双击可固定临时标签，中键可关闭允许关闭的标签。右键可选择关闭当前、其他、右侧或全部标签，常驻标签保留。项目名尚未加载时先显示会话名。窄屏或归属不明时沿用原生标题。
3. 新会话或项目页可用「选项目」打开位置选择器，或打开当前位置最近的三个可读直属会话之一。点「写消息」聚焦输入框。用 `@` 提及人物或对象，点附件按钮添加文件。文件夹打开或切回当前会话的文件面板。空草稿有命令补全时可以点 `/`。用方向键选择候选项，按 `Esc` 退出并保留草稿。
4. 点工具摘要或箭头，在当前行查看可读的参数、状态和结果。也可按 `Enter` 或空格切换，按 `Esc` 收起并回到摘要。点「定位异常」逐个查看失败或中断的调用。右端「详情」打开 Pi 步骤面板，用于查看较早的记录、图片结果和无法可靠定位的调用。
5. 子代理回报显示实际结果。名称可点击时，按名称打开对应会话。回答完成后可复制原文、按权限引用或下载 `answer.md`。代码块可下载 `code.txt`。表格按当前单元格的可见文字复制为 Markdown，省略链接地址与强调标记。下载 `table.csv` 时对可能作为公式执行的字段加单引号。包含图片或嵌套表格时不提供表格导出。
6. 右侧浮栏最多放五个常用入口。文件、终端、更改、总管工作台优先。点当前面板收起分栏，再展开时保留原标签。点「收起工具栏」只留下把手。「更多视图」列出已开标签、可用面板和会话对象，有权限时可新建。步骤及子会话沿用已打开的标签。
7. 在文件、终端、更改、步骤面板点「查找」，用空格分隔几个关键词，按方向键换项、`Enter` 定位、`Esc` 返回。只查找已加载的行。预览可展开完整路径、打开文件菜单。总管工作台和档案可通过分段按钮切换已有视图。
8. 命令搜索的子页可按 `Alt+↑` 返回。消息结果按本地日期显示时间，当天显示时分，跨年显示完整日期。在模型筛选框按同一快捷键可定位当前模型。设置可以跨组查找已显示的选项。收件箱按标题、来源和摘要查找，第一次按 `Enter` 聚焦请求，第二次才打开详情。审批仍由站长决定。
9. 桌面个人偏好可在主题、语言、启动应用和对话详情的选择行中按方向键切换，按 `Enter` 确认或 `Esc` 退出。写入失败时，行下方显示最近一次选择被拒绝的原因。
10. 顶栏右端的「工作台排版」切换整版间距。Bunny 看板的分组、紧凑和分栏选择独立保存。

| 排版 | 适合的阅读方式 | 变化 |
| --- | --- | --- |
| A 标准 | 对照桌面截图，日常聊天和查资料 | 第二栏默认 271 px，正文 13/21 px，代码 12.5/19 px |
| B 紧凑 | 同时浏览较多会话或工具记录 | 减少列表行高、段落留白和工具间距 |
| C 舒展 | 连续阅读长回复 | 缩窄正文与输入列，增加行距，放大标签和工具按钮 |

聊天分栏至少有 640 × 176 px、直接消息超过五条并包含至少两轮本人提问时，溢出且右侧留白足够的列表会显示轮次刻度。按方向键选择，按 `Enter` 或空格定位，也可点「上一提问」。只标轮号，不提取正文。Pi 会回收较早的消息行，刻度范围随已加载的提问变化。

A 的参考宽度只改变显示。点第二栏顶部的「恢复原侧栏宽度」，或直接拖动分隔线、用方向键调宽，即可交回 Pi 控制。B 和 C 默认沿用 Pi 保存的宽度。

宽度低于 960 px、分屏放大或未挂载聊天输入框时，工具栏退出，使用原生标签和「＋」菜单。高度不足 520 px 时工具栏可滚动。同区工具栏可见且归属明确时，顶栏右侧开关也能收展分栏并保留标签。其他情况下，Shell 原有开关仍可能关闭辅助视图。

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

正式加载使用本机固定副本。每个版本都保留 `shared/`、九个已验证模块（含 `sidebar/server.ts`）、`tsconfig.json` 和 `package.json`。保留 Pi 的对等依赖及开发版本声明。`chord.plugins` 和类型检查目录只列实际复制的模块和必要的共享代码。测试、未完成源码和旧预览不进入正式目录。对待加载副本核对文件清单和摘要，复跑类型与插件检查。文件摘要、前一版标识和目录联接记录放在 `.local/`，不进 Git。

**单个模块出现问题时**，在 Pi 的插件页关闭对应开关。窗口无法操作时，可从仓库根目录使用本机 CLI。下面以输入框为例，两个命令分别用于停用和修复后重新启用。执行时只选择当前需要的一条切换命令。

```sh
export PATH="$PWD/.local/node26:$PATH"
PI=.local/roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js
node "$PI" --dir .local/pi-roam plugin off dev.roamblocks.composer --only
```

确认修复并复测通过后再启用。

```sh
node "$PI" --dir .local/pi-roam plugin on dev.roamblocks.composer --only
```

**需要恢复旧版文件时**，当前 `v12` 可回退到 `v11`。保留当前版本，确认 `.local/pi-roam/plugins/roamblocks-ui` 是预期的目录联接，校验目标副本文件摘要。只切换这条联接，不删除目标目录。若回到首版加载前，仅移走新增的联接。核对没有无关待发布改动后，再执行 `node "$PI" --dir .local/pi-roam apply`。

每次切换后核查插件状态、页面新增错误、当前会话、输入框和两侧开关。若页面已白屏，后台热更新可能无法让页面自行恢复。先恢复可用版本并告知站长，避免自动刷新、重启或覆盖草稿。历史原因见 [PM-001](../postmortem/001-shell-plugin-blanked-the-page.md)。本轮实测边界见[体验记录](体验记录.md)。

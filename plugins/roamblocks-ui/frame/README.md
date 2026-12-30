# 工作台顶栏

桌面会话左侧箭头返回上级工作区。浏览器提供同一文档内的历史记录时，左右箭头可后退或前进。会话菜单可打开设置，重命名、归档和删除按 Pi 权限显示。按 Enter 打开菜单，方向键选项，Esc 关闭。

单个聊天标签显示项目和会话标题。有组菜单时，鼠标移入顶栏或键盘聚焦可显示菜单。分栏保留各自的标签、菜单和添加视图入口。标题沿用 Pi 标签的拖动、右键和中键操作。

A 的单聊天标签按主会话已绘制的消息行计数。第二栏展开时显示“已加载 N 条消息”，收起时在标题下方显示数量。计数只看当前聊天滚动区的直属用户和回答行，跳过隐藏、保留、嵌套、工具及空行。没有记录、归属不明或标签不足 360px 时显示原有标题。B、C 使用常规标题。

A 按聊天分栏的完整宽度居中。独占时读 `data-coding-area` 的边框盒，包含浮轨留位。横向分屏时读聊天组的边界。标题的 `data-rb-frame-center` 标记为 `area` 或 `group`。尺寸为零或中央空间不足时保留原排版。

标题的 `data-rb-frame-meta` 表示第二栏状态，取值为 `expanded` 或 `collapsed`。计数节点的 `data-rb-frame-count` 是已绘制的行数。标签缩窄或改名时，滚动区会把当前标签移入视野。手动滚动只更新边缘渐隐。

桌面标签使用 Pi 的 `PaneTab` 接口。双击固定临时标签，中键关闭可关闭的标签。右键菜单提供关闭当前、其他、右侧或全部标签。常驻标签受保护，空操作禁用。未读点有中英文字提示。

桌面栏通过 `PaneTabBar` 接入，保留 Pi 的分栏拖放、插入位置和添加视图入口。组菜单按当前顺序列出标签，选中后只滚动本组。手机沿用 Pi 的菜单。

桌面栏标记为 `data-rb-frame-band="tone"`，滚动区为 `data-rb-frame-scroll`，组菜单为 `data-rb-frame-group`。栏出错时标记为 `data-rb-frame-band="fallback"`，使用 Elanor 标签列表和 Pi 的组菜单。自定义标签标记为 `data-rb-frame-tab="tone"`。单个标签渲染失败时，使用 Elanor 标签和关闭按钮，标记为 `data-rb-frame-tab="fallback"`。

右侧布局菜单可切换 A 标准、B 紧凑和 C 舒展。选择保存在当前设备。工具区开关只在同区有唯一可见的工具栏按钮时代理收展，其余情况使用 Shell 开关。

A 按默认字号设定 50px 顶行、26px 按钮和 15px 图标。工具面板标签高 23px，最大宽度 150px，顶行也使用该尺寸。单标签标题为 11/15，菜单为 12.5/17.5。系统标题栏更高时按系统高度排布。

手机视图、会话不匹配或标签行可用宽度小于 320px 时使用原生标题。卸载会移除插件标题、配方类和布局标记，恢复原生入口。

## 验证

在仓库根目录运行 `node --test plugins/roamblocks-ui/frame/history.test.ts plugins/roamblocks-ui/frame/tab-actions.test.ts plugins/roamblocks-ui/frame/tab-scroll.test.ts plugins/roamblocks-ui/frame/title-geometry.test.ts` 检查导航、关闭范围、滚动边界和居中位置。用 `node scripts/check-tone-ui.mjs --only frame` 串行检查类型、格式和页面行为。

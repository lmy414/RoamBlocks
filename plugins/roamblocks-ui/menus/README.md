# 工作台菜单与设置

`dev.roamblocks.menus` 在 Pi Roam 1.11 的 Coding 页面启用。布局由 `html[data-rb-layout]` 控制。A 的菜单行高以 30 px 为基准，B 紧凑，C 舒展。窄屏和触屏扩大点击区，沿用 Pi 的抽屉。

## 操作

- 工作空间设置有多个分组时，输入分组名或已加载的设置名称。↑ 和 ↓ 切换，Enter 聚焦原标题或控件，Esc 清空查找。折叠组只索引已显示的行。
- 命令面板按 Alt+↑ 或点返回按钮回到上一级。清空按钮只清除输入文字。方向键、Enter、Tab 和 Esc 由 Pi 处理。
- 在模型筛选框点勾号或按 Alt+↑，滚动到已加载的当前模型。清空筛选后可重新定位。选择模型和思考级别沿用 Pi 的列表。
- 收件箱按当前标签页的标题、来源和摘要查找。↑ 和 ↓ 切换匹配项，Enter 聚焦原请求按钮，再按 Enter 打开详情。

## 接入与验证

`web.tsx` 管理错误边界和页面生命周期。`host.ts` 按 Pi 的标记和角色绑定 Tone 配方，`data-rb-menu-part` 标识配方名。菜单、弹窗、设置和收件箱保留原节点。卸载时移除插件添加的类、标记和临时焦点属性。

确认框使用 `dialog-content`，定位浮层使用 `popover-content`。标题、说明和按钮组按实际结构绑定 `dialog-title`、`dialog-body` 和 `dialog-footer`。命令栏、设置页头、请求摘要和消费明细用 `dialog-header`。抽屉沿用 Pi 的位置和开合动画。

确认和拒绝按钮由 Pi 管理。插件只调整按钮组的展示。费用、缓存和上下文浮层沿用原生读数、颜色和比例。启动页已绑定 `list-cell` 的项目行由 start 插件负责。

命令子页通过 `/v1/web/commands` 的 `CommandGroup` 和 `CommandResultContent` 接入 `commands.tsx`。分组的首个直接子元素是标题，`id` 与 `aria-labelledby` 对应。选项直接跟在标题后面，启动页可继续识别项目组。分组只有标题时保留 Pi 的状态文字。

搜索结果沿用 Pi 的标题、路径、摘要和高亮。当天显示时分，同年显示月日，跨年显示年月日。时间按本地日历和界面语言格式化。缺失、`NO_TIME` 和无效时间省略时间列。窄屏将时间移到下一行。

`data-rb-command-group`、`data-rb-command-heading`、`data-rb-command-result`、`data-rb-command-body`、`data-rb-command-icon` 和 `data-rb-command-time` 标记替换组件。异常时保留组名或原内容和有效时间。停用后由 Pi 的组件注册表恢复内置实现。根菜单、命令按钮、选项和键盘操作仍由 Pi 负责。

偏好选择通过 `/v1/web/preferences` 的 `PreferenceChoice` 接入 `preference.tsx`。Pi 的主题、语言、启动应用和对话详情调用这个 token。桌面用整行按钮和可键盘操作的菜单，保留原始 `data`、标题、说明、占位和选中标记。无选项时只显示当前内容。触屏、窄屏和渲染失败时使用 Pi 的 `PickRow`。

只有明确选择不同选项时才用 `useAction().overlap` 调用 `onPick(value, ctx)`。选项值沿用原始类型，空字符串可选。显示值以 Pi 提供的 `value` 为准，最近一次拒绝通过 `ErrorLine` 显示。标记为 `data-rb-preference-row`、`data-rb-preference-choice`、`data-rb-preference-value`、`data-rb-preference-menu`、`data-rb-preference-option` 和 `data-rb-preference-error`。

A 的设置选择行、控件和选项分别参考 Alma 的 `settings_grid.go` 与 `settings_kit.go`，最小行高 48 px，控件 24 px，选项 26 px。B/C 使用共享密度变量。

A 的尺寸参考 Alma 的 `mg_tokens.go`、`palette.go`、`settings.go` 和 `view.go`。两张桌面参考图均为 1470 × 919，未展开菜单和设置。

从仓库根目录运行 `node --test plugins/roamblocks-ui/menus/*.test.ts` 可复测匹配、键盘、本地日期和偏好值转换。`menus.test.tsx` 由总管串行运行，覆盖原生命令子页中的消息结果、键盘选择、右键菜单、设置、收件箱、模型定位与卸载。确认框、浮层、请求详情和上下文抽屉使用模拟结构，检查配方、焦点与禁用状态。偏好测试使用虚构值，检查键盘、取消、重复选择、重叠拒绝、卸载和触屏回退。实际弹窗定位、系统输入法和触屏交互需在隔离环境核对。

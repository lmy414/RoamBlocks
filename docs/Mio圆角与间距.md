# Mio 圆角与间距

**从外往里算，内圆角取 `max(4px, R − p)`。** `R` 是直接外层的圆角，`p` 是内外两条对应边的间距。每深入一层，把刚算出的内圆角作为新的 `R`。以下尺寸都用 CSS 像素。

## 怎么判

只检查站长指定的页面或组件。没有点名对象时先确认范围。[首页骨架](决策记录.md#2027-01-02--首页第一层骨架)是第一个检查场景。此处规定设计方法，后续页面按各自的组件关系登记，不能把首页的尺寸套给所有页面。

| 检查项 | 通过条件 |
| --- | --- |
| 同级 | 同一视口下，同一视觉层级的普通盒子四个角大小相同。同组的不同盒子也用同一半径。布局容器不增加层级。 |
| 等距 | 取相邻两条边或多条边的实际内缩距离。距离应相等。若横向为 6、纵向为 4，先调整间距，不能取平均值代入。 |
| 嵌套 | 对应边等距后，逐层计算 `max(4, R − p)`。触及下限时以 4 为准，此时可能无法保持同心。普通半径不超过盒子短边的一半，避免浏览器自动缩小。 |
| 网格 | 检查每边内边距、行距和列距（`row-gap`、`column-gap`）、登记的实际间距和普通半径。都应是 4 的整数倍。间距可以为 0。栏宽、字号、边线和图标轮廓不参与计算。 |
| 圆形和胶囊 | 排除在同级和嵌套半径计算之外。圆形的宽高相等。两者的端部都要全圆，曲线为 `round`。内边距和间距仍要检查。长胶囊用大半径变量，避免 `50%` 将其变成椭圆。 |
| 变量 | 项目已有半径变量时调变量，组件引用变量。只在指定区域设置覆盖值。检查器在隔离页中临时改变变量，四个角都要响应，随后恢复。 |
| 曲线与回退 | 普通盒子始终有 `border-radius`。支持时使用 `superellipse(1.25)`。撤去增强规则后，原半径仍生效，曲线回到普通圆角。 |

例如，卡片半径 16，按钮从卡片两边各缩进 8，按钮半径取 8。若按钮也用 16，转角处的留白会比直边宽。三层场景中，弹窗半径 32，内缩 16 的面板和同层按钮都取 16，面板内再缩进 8 的标签取 8。

间距对照的是两个边框盒的外缘。没有边线时，通常就是内边距。有边线或居中对齐时，以实际测量为准。左侧标题开关比对左、上、下三边，右侧开关比对右、上、下三边。按钮与标题卡远端的空白不参与计算。

## 在预览里实现

先用现有 Tone 变量计算半径。把 `--tone-parent-radius` 和 `--tone-parent-pad` 放在这一层的容器上，换层时重新声明计算式。CSS 变量会继承父级已算好的值。只改子级的内边距，继承来的半径不会自动重算。见 [Workspace.module.css](../ui/tone/lab/Workspace.module.css) 和 [layout.ts](../ui/tone/lab/layout.ts)。

保留普通半径，再按浏览器能力启用曲线。在指定的预览范围内写选择器，避免影响其他界面。

```css
@supports (corner-shape: superellipse(1.25)) {
  .preview :where(*) { corner-shape: superellipse(1.25); }
  .preview [data-radius="pill"], .preview [data-shape="circle"] { corner-shape: round; }
}
```

示例中的 `.preview` 代表指定区域。组件库里优先级更高的规则可能覆盖 `:where(*)`。以浏览器计算结果为准。支持情况由 `CSS.supports` 判断，无需猜测浏览器版本。该参数规定了 CSS 曲线形状，检查不推断数学上的等距曲线或原生平台的像素效果。

## 执行检查

按[预览 Skill](../.agents/skills/mio-home-preview/SKILL.md)启动目标工作树的预览。从同一工作树根目录运行，使用 Python Playwright 和 Chromium。

```sh
python -I -B ui/tone/lab/test_corners.py
python -I -B ui/tone/lab/check_corners.py --scope home
```

第一条验证规则的正反例。第二条检查运行中的页面，默认端口为 41868。服务使用其他端口时追加 `--port` 和实际端口。加 `--json` 可读取每组的半径、元素、规则、实际值和期望值。退出码 0 表示全部通过，1 表示发现偏差，2 表示参数或测量环境有误。任何一组失败都不能算整页通过。

`home` 在 390、943、1440 像素宽度下分别检查深浅色。每组从三栏展开的初始状态开始。检查器只访问本机预览，在隔离页里验证变量和撤去增强后的回退。此检查不能代替其他浏览器的真机试用。

新增场景时，在 [SCOPES](../ui/tone/lab/check_corners.py) 里先登记外层再登记内层。每个 `selector` 只匹配一个可见元素。普通盒子登记半径变量 `token`，子盒子还要写明 `parent` 和要比对的 `edges`。省略边名时检查四边。仅承载间距的容器标 `spacing`，胶囊和圆形分别标 `pill`、`circle`。用 `gaps` 登记按横向或纵向测量的元素对。仅检查已登记的目标。目标缺失、重复、隐藏或无法测量时均不放行。

交付时逐项写 `元素: 旧值 -> 新值`。对不同宽度分别报告，注明实测值和未采用的建议值。只改曲线时说明半径未变。检查逻辑见 [corner_rules.js](../ui/tone/lab/corner_rules.js)，边界用例见 [test_corners.py](../ui/tone/lab/test_corners.py)。

## 实现依据

公式、最小值、网格和曲线参数来自站长在 [#302](https://github.com/lmy414/RoamBlocks/issues/302) 对应的设计要求。[原有 Tone 变量](https://github.com/lmy414/RoamBlocks/blob/ec3ab2805494dc2d51e95b267ca336ae8f33679c/ui/tone/styles/tone.css#L477-L490)用 2 像素下限和 1.75 曲线。Mio 在预览范围内调整这些变量，保留[共用源码和许可](../ui/tone/LICENSE)。[现有几何回归](https://github.com/lmy414/RoamBlocks/blob/ec3ab2805494dc2d51e95b267ca336ae8f33679c/scripts/test-home-update.py#L163-L168)读取最终样式和元素位置。这里沿用测量方法，只加载[独立预览](https://github.com/lmy414/RoamBlocks/blob/ec3ab2805494dc2d51e95b267ca336ae8f33679c/ui/tone/lab/test_preview.py#L1-L27)，增加四角、变量和回退验证。回退时可单独撤回预览的样式和间距调整，保留检查工具。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)

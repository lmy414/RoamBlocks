# 工作台共享控件

从 `shared/index.ts` 导入 `ToneScope`、`ToneButton`、`ToneInput`、`ToneAvatar` 和 `ToneBadge`。按钮保留原生事件与禁用属性，默认使用 `type="button"`。

给现有节点加配方时，使用 `toneClass("menu-item", styles.item)`。返回值含 Elanor 变量作用域、官方配方和调用方的类。菜单挂到页面根部时，也能直接使用。名称省略 `tone-` 前缀，按钮用 `btn`。未知名称只保留作用域和调用方的类。

给 Pi 节点加类时，先记录本次新增的类，卸载时逐一移除。菜单、对话框和选项卡的状态、键盘操作与焦点由调用方处理。复选框用 `checkbox` 包裹控件，`checkbox-box` 用于可视方框。进度条的值和读屏属性来自实际进度。

## 尺寸与主题

`html[data-rb-layout]` 控制工作台密度。默认字号下，A 的正文、控件和辅助文字分别为 13/21、12.5/17.5 和 11/15 CSS 像素。B 缩小间距，C 增大间距和字号。颜色随 Elanor 主题切换。触屏保留官方的粗指针触控尺寸。

## 离线检查

在仓库根目录运行以下命令。修改抽取范围后，先运行 `node scripts/prepare-tone-ui.mjs` 重新生成样式。

```sh
export PATH="$PWD/.local/node26:$PATH"
node scripts/prepare-tone-ui.mjs --check
node --test --test-timeout=10000 plugins/roamblocks-ui/shared/recipes.test.ts
```

生成脚本按 SHA-256 校验 Tone UI 1.3.0 的固定源和 MIT 许可。脚本从官方基础规则生成 `recipe-names.ts`，供真实 CSS 模块和 Pi 测试代理共用。检查覆盖配方的基础规则、交互状态、类名合并和变量定义。页面布局和实际操作由整版验收。

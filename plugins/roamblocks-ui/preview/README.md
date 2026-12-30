# Tone UI 预览

仅在隔离环境中启用 `dev.roamblocks.tone-preview`。在 Coding 会话的“+”菜单中打开“Tone UI 预览”。

列表使用 4 个虚构的 BOT。输入名字或状态筛选，按 Tab 移动焦点，按空格或 Enter 选中一行。清空搜索后可继续查看原来的选中项。

- A 标准在一行显示头像、名字和状态。
- B 紧凑隐藏头像，缩小行距。
- C 双行将状态放在名字下方，长名字可换行。

预览从同包的 `shared/index.ts` 导入组件。在包根目录使用已有的开发依赖运行 `npm run check` 和 `npm run test:page`。为页面测试设置 60 秒外层超时。

# Mio 工作台 UI 设计稿

新版 Mio 工作台的静态设计稿，供实现时对照布局、尺寸、状态和动效。

## 怎么看

双击 `index.html`，从目录进入各页。每页是独立的 HTML 文件，不需要联网，也不需要安装依赖。

## 目录

| 路径 | 内容 |
| --- | --- |
| `index.html` | 18 页目录 |
| `DESIGN.md` | 颜色、字号、间距、动效和 Mio 头像规则 |
| `screens/<编号-名称>/` | 各页 HTML |
| `assets/mio-avatar.jpg` | 界面用头像，96px |
| `assets/mio-emblem-v8-1024.png` | Mio 头像定稿（OpenAI 生成，保留原始像素，移除来源元数据并无损压缩） |
| `source/build-stitch-v10*.mjs` | 生成页面的脚本，依次运行 `node source/build-stitch-v10.mjs` 和 `node source/build-stitch-v10-extra.mjs`，输出到 `source/out/` |
| `source/kubai-line-icons.json` | Kubai Line 图标路径 |

## 图标许可

`source/kubai-line-icons.json` 和静态页面使用 Kubai Line 图标。以下两份声明原样取自 `kubai087/kubai-icons` 仓库 `master` 分支的提交 `71ff7170364d150e7024962a090f235513341748`。

- [Kubai Icons 的 MIT 许可](licenses/LICENSE-ICONS)
- [Lucide 和 Feather 的版权声明与许可](licenses/THIRD-PARTY-NOTICES.txt)

## 页面清单

| 编号 | 页面 |
| --- | --- |
| 01、04 | Mio 主聊天（浅色、深色） |
| 02 | 项目 Bot 直聊 |
| 03 | 审批阻塞态 |
| 05、09 | 服务器终端、独立安全终端 |
| 06、13 | 定时任务与记忆、记忆中心 |
| 07、15、16 | 设置：预算、模型供应商、节点与渠道 |
| 08 | 系统浮层（⌘K、通知） |
| 10 | 工作区文件与 Diff |
| 11 | 任务详情与多轮记录 |
| 12 | Bot 右键菜单与设置 |
| 14 | 版本更新、回退与审批队列 |
| 17 | 离线、报错与空状态 |
| 18 | 移动端 390px |

## 实现时注意

- 这是设计稿，不是可直接复用的代码。数据都是虚构的，也没有交互逻辑。
- 组件优先使用官方 Tone UI 组件实现。设计稿里的 `--bg-*`、`--ink-*`、`--dot-*` 要映射成 `--tone-*` 变量，并通过 `tone audit` 检查。
- 页面上统一显示 Mio。`01`、`03`、`04` 的文件名带 `Bunny` 是历史遗留；第 17 页的 `scripts/check-bunny.mjs` 是仓库里的真实路径。
- 产品范围和业务规则以 `docs/产品需求.md`、`docs/Mio.md` 为准。设计稿和文档冲突时，先请站长决定。
- 还有两项待站长确认：先做本地 Web 还是桌面壳；`监听 / 统筹 / 审查` 三个持久会话在侧栏里怎么排。

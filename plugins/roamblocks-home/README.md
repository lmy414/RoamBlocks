# RoamBlocks Home

Home 是 Pi 宿主插件。原生宿主保留服务端、worker、监听、任务和工具，不加载 Home 首页、直聊外壳或样式。保留范围和恢复流程见[原生 Pi 界面](../../docs/原生Pi界面.md)。加载来源见[工程资产清单](../../docs/工程资产清单.md#版本与安装来源)。

Windows 桌面走[独立 Mio 服务](../../services/mio/README.md)和桥接插件。这里的联系人标记、旧交办入口和版本菜单不指导 Windows 开发。旧页面的版本沿革和操作见[固定快照](https://github.com/lmy414/RoamBlocks/blob/bbaede8368aefaab3af7c11c996634aa4ff5113d/plugins/roamblocks-home/README.md)。

## 维护入口

- [项目自主运行](../../docs/项目自主运行.md)记录 Pi 主聊、监听和执行会话的边界。
- [隔离 Pi 会话登记](../../docs/任务会话.md#隔离-pi-会话登记)记录显式登记和撤销。只有带旧 Home 页面时才显示侧栏行。
- [隔离会话回收](../../docs/隔离会话回收.md)和[历史工作树回收](../../docs/历史工作树回收.md)记录只读预检、授权条件和异常恢复。仅有合并证明不能代替验收。

Pi 候选包会复制本说明。本文引用仓库文档，阅读时使用源码检出。

## 本机身份与授权

Lead 把站长的 Bot 标记保存在 Pi 会话上。Home 只读取当前站长可见的已标记会话。没有额外关联时，每个独立标记保留自己的入口，项目区显示「暂未关联项目」。不会按会话标题推断身份。未标记的普通会话继续由 Pi 管理。

站长的多会话归属和目录授权保存在 Pi 数据目录下的 `roamblocks/contacts.json`。这份私有配置不进入构建。新建联系人时由服务端核对项目并写入，页面不能直接编辑配置。重试条件见[Bot 与任务管理](../../docs/Bot与任务管理.md)。以下是字段含义，示例标识不对应真实账户。

| 字段 | 用途 |
| --- | --- |
| `owner` | 与本机登录站长一致的 Pi 身份。归属不符时忽略整份关联。 |
| `bots[].id` | 首次指定的主会话工作区 ID，用作稳定身份和首选直聊入口。 |
| `bots[].sessions` | 同一 Bot 的其他会话工作区 ID。主会话不可用时按此顺序找仍被标记且可见的会话。不同 Bot 不得共用会话。 |
| `bots[].name`、`bots[].note` | 可选的名称和一行简介。没有名称时沿用入口名称。 |
| `bots[].projects[]` | 每项提供项目工作区 `id` 和已批准的本机绝对目录 `folder`。一个 Bot 可同时管理多个项目。目录授权独立于当前打开的会话。 |
| `bunnyAvatar`、`bots[].avatar` | 可选的本地 PNG、JPEG 或 WebP 数据地址，最长 131072 个字符。拒绝远程地址。缺图或解码失败时使用本地绘制的默认头像。 |

服务器核对项目类型、归档状态、机器和 Pi 实际启动目录。目录须真实存在并符合许可路径。页面从中只展示当前可见的项目，接收文件夹名和项目 ID。更改显示关联不会授予执行者读写权限。Bunny 的任务仍由[独立协调服务](../../coordinator)管理。

[交付与源码依据](../../docs/任务工作树.md) · [体验记录](../../docs/体验记录.md)

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

# 隔离会话归档

在隔离 Pi 实例里按官方会话接口核验空闲、无人查看并归档已验收的会话。只提供一条本机命令 `isolated-archive`，由
`scripts/isolated-retire.mjs` 经数据目录的官方通道调用；不写 Pi 数据库、不改会话内容、不读聊天正文。详见
`docs/隔离会话回收.md`。

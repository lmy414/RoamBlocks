# 安全

不要在公开 Issue 里报安全漏洞。在 GitHub 仓库的 Security 标签页选择 Report a vulnerability。

Windows 工作台的 Mio 服务只监听本机回环地址。Pi 宿主和桌面托管的 Pi 实例也只在本机使用。公开 Issue、PR、日志和截图不得带入下列内容。

- Pi Roam 的 owner 登录链接。它是一次性口令，泄露后拿到的人能进你的 Pi。
- 任何 API 密钥、令牌和私钥，包括本机服务令牌及发行签名私钥。
- `.local/` 里的内容，包括 Pi 的数据和日志。安装档、业务库、会话正文和未经脱敏的报错也不得公开。

## 发现泄露怎么办

| 泄露了什么 | 怎么处理 |
| --- | --- |
| owner 登录链接 | 重启 Pi Roam。旧链接随进程失效，新启动会打印新链接 |
| GitHub、npm 等平台令牌 | 到对应平台撤销，再发新的 |
| 密钥已经进了公开仓库 | 撤销密钥是第一件事。仓库历史里的副本不会因为新提交而消失 |

不确定是否属于漏洞时，也请先走私密渠道。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

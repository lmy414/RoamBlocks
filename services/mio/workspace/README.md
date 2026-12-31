# Mio 工作现场

## 源码依据

本模块按 #174 独立开发。基线为 `fed3f0b`。主服务负责身份、授权、去重和持久事件。工作现场只处理站长明确授权的项目资源。以下位置按固定版本核对。

| 场景 | 参考实现 | 本模块的选择与验证 |
| --- | --- | --- |
| 工具切换 | [workspace_pane.go](../../../apps/desktop/workspace_pane.go) 的 `workspaceSampleTool` 和 `workspaceActiveToolNow`。第 05、09、10 页从会话选择工具，数据在内存中 | `index.mjs` 按项目找资源。切换视图只改变订阅。测试跨项目、重连和撤权 |
| 权限与传输 | Pi Roam 1.11.0 的 `plugins/files/transfer.ts` 第 58 行起，`startTransfer` 校验地址、监听授权、更改时中止。基线 [project.ts](../../../coordinator/project.ts) 第 11 至 53 行，`locate` 逐段检查路径、联接和硬链接 | `access.mjs` 校验请求方、能力、根和相对路径。文件操作同步完成，长连接监听撤权。测试目录替换和跨根访问 |
| 差异 | 基线 [project.ts](../../../coordinator/project.ts) 第 100 行使用 `createPatch`。diff 8.0.4 的 `libesm/patch/create.js` 和 `libesm/diff/base.js` 在超时或超过编辑预算时返回空结果 | `files.mjs` 直接调用该包。只比较项目文件与候选文本，超限返回 LIMIT。包内附 BSD-3-Clause 许可 |
| 文件和进程 | Node 26.15.1 的 `lib/fs.js` 第 777、961、1358、2143、3374 行，`openSync`、`readSync`、`renameSync`、`lstatSync` 和 `realpathSync`。同版 `lib/internal/child_process.js` 第 385、1040 行处理进程和附加管道 | `files.mjs` 打开后复核文件身份。上传先分块暂存再替换。子进程使用独立管道和精简环境。测试读写、断线和回收 |
| 画面 | Orca 1.4.329 的 `resources/app.asar` 内 `out/main/chunks/main-lazy-browser-DykmW1Mo.js`。按 UTF-16 字符偏移，1292180 附近处理帧确认及背压，1301910 启动推流，1304493 停止并释放，1312753 按会话路由。546734 附近发鼠标事件，55904 识别输入法。命令 `orca browser --help` 中的 screenshot 是单次截图 | `browser.mjs` 直接通过 Chromium DevTools Protocol 的进程管道取实时 JPEG 帧。按标签隔离，最多保留一幅待发画面。验证连续帧变化、交互和重连 |
| 终端 | Orca 随附 node-pty 1.1.0 的 `lib/windowsTerminal.js` 第 42 行起和 `lib/windowsPtyAgent.js` 第 59 行起。后者用 ConPTY 创建进程，另开输出管道。前者等首个输出再执行延迟输入 | `native/` 使用 Windows ConPTY，固定启动受限命令程序。协议和回放由 `terminal.mjs` 管理。验证双向输入、尺寸、退出和撤权 |

Orca、Pi Roam 和 node-pty 只供核对机制。实现独立编写。

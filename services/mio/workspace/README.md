# Mio 工作现场

工作现场是客户端接口。Windows 右侧面板按项目权限访问文件、浏览器和终端。Mio 主聊模型不调用这些接口。模块隔离实测见文末，正式桌面试用另行验收。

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
## 接入

入口为 `index.mjs`。导出 `contract` 和同步工厂 `createWorkspace(options)`。机器可读的参数、结果、权限和事件均可在 [contract.mjs](contract.mjs) 中查到。用 `JSON.stringify(contract)` 导出 JSON。实际操作示例见 [文件测试](files.test.mjs)、[浏览器测试](browser.test.mjs) 和 [终端测试](terminal.test.mjs)。

```js
import {createWorkspace} from './workspace/index.mjs'
const service = createWorkspace({
  roots: projectId => grantedDirectories(projectId),
  emit: (projectId, type, data) => recordChange(projectId, type, data),
  browser: {executable: chromiumPath, origins: {demo: ['http://127.0.0.1:5173']}},
  terminal: {executable: terminalPath, projects: ['demo']},
})
```

`roots` 同步返回可信本机目录的规范绝对路径。主服务负责拒绝不同项目间的重叠目录，确保目录独占。项目与终端、网页来源分别授权。省略 `browser` 或 `terminal` 即禁用对应工具。可执行文件须由站长从项目目录外指定。

主服务在 `POST /v1/rpc` 解析 `method`、`projectId` 和 `params`，校验身份和能力。写操作须提供 `Idempotency-Key`。重试复用同一编号，结果未知时先读取状态。主服务只保存去重摘要和必要状态。不要记录正文、输入、帧、URL 或文件路径。

调用 `service.call(method, params, context)`。上下文由主服务构造，含 `actorId: 'owner'`、`projectId`、`roots`、`permissions`、`signal` 和 `requestId`。工具拒绝代理身份，参数中禁止传入项目或授权。每次文件操作取两份授权根的交集。每个修改操作成功后，除逐次输入和未提交的上传块外，调用 `emit(projectId, 'workspace.changed', {kind,action,id})`。文件用根编号，其他工具用资源编号。事件只提示刷新，不代表当前状态。

`/v1/stream` 每条连接只订阅一个资源。先校验相同的身份和能力，再调用 `await service.subscribe(method, params, context, send)`。异步 `send(event)` 完成后才能发送下一条。断开时调用返回的清理函数。撤权时先中止信号，再调用 `await service.revoke(projectId)`。退出时调用 `await service.close()`。重启后重新打开终端和标签。已完成的文件操作保留，未提交的上传块丢弃。

| 错误码 | 客户端处理 |
| --- | --- |
| FORBIDDEN | 核对身份、权限和路径 |
| INVALID_ARGUMENT | 核对字段、编码、坐标或偏移 |
| NOT_FOUND | 重新列出资源 |
| CONFLICT | 重新读版本或状态，再由用户决定 |
| UNAVAILABLE | 核对配置、程序和页面是否可用 |
| CANCELLED | 停止当前请求，重新核对权限 |
| LIMIT | 缩小文件、块或资源数量 |
| INTERNAL | 先查当前状态，避免重复写入 |

## 文件

`workspace.roots`、`workspace.files.list`、`read`、`download` 和 `diff` 需要 `workspace.files.read`。同一前缀下的 `write`、`upload`、`mkdir`、`rename` 和 `remove` 需要 `workspace.files.write`。

先用 `workspace.roots` 取 `rootId`，再用 `workspace.files.list` 传入 `{rootId,path:""}`。路径用正斜线分段。隐藏项、保留名、联接、符号链接和多重硬链接拒绝访问。根编号同时绑定项目和目录身份。站长应选用独占的可信目录。Node 的路径检查和提交分步执行，恶意进程在检查间隙替换目录时存在竞争风险。

`read` 返回 UTF-8 文本、字节数和 SHA-256 版本。用 `diff` 传候选文本获取统一差异。新建时传 `expected:null`，覆盖时传读到的 `version`。删除和重命名必须传 `expected`。文件版本来自 `read` 或 `download`，目录版本来自父目录的 `list`，按目录身份和时间戳计算。目录版本不覆盖后代文件内容。删除只允许空目录，重命名禁止覆盖。文件用同目录临时文件落盘后提交。

单个文本和单个二进制块最多 1 MiB。二进制文件最多 8 MiB。下载第一块传 `offset:0`，后续传上次版本和已读字节数。上传第一块传 `{rootId,path,expected,offset:0,data,final:false}`，其中 `data` 用标准 Base64。后续块附上返回的 `uploadId`、`offset`。最后一块设 `final:true`，重新核对版本并提交。最多 8 个并行上传，空闲 120 秒后释放。

## 浏览器

`workspace.browser` 授权 `workspace.browser.open`、`list`、`navigate`、`input`、`resize`、`close` 和 `frames`。每个标签单独启动无头 Chromium 和临时资料目录。调试只用进程管道。限制浏览器默认网络请求，页面请求经 CDP Fetch 转发。只允许项目专属的 `http://127.0.0.1:端口` 来源，禁止跨项目共享端口。每个重定向和子资源重新检查。支持 GET、HEAD 和 POST，单响应最多 4 MiB。剔除认证、Cookie 和引用来源头，关闭下载。当前支持普通 HTTP 页面。WebSocket、SSE、外部站点和登录流程未接入。仅授权可信开发服务。网络限制无法替代操作系统隔离。

传 `{url,width,height}` 打开标签。用返回的 `id` 订阅 `workspace.browser.frames`。每帧包含 `seq`、URL、视口尺寸和 Base64 JPEG。按序号丢弃过期帧。帧是完整画面，慢客户端只保留一个待发帧。断开停止推流，重连重新启动。每个标签只允许一条订阅。无订阅 120 秒后清理。最多 8 个标签。

输入通过 `workspace.browser.input` 传 `{id,input}`。鼠标移动、按下、松开和滚轮分别用 `move`、`down`、`up`、`wheel`，坐标以视口左上角为原点。键盘用 `keyDown` 和 `keyUp`。输入法预编辑用 `composition`，选区按 UTF-16 计数。提交用 `commit`，取消用空预编辑。按顺序等待各次操作完成。导航用 `goto`、`back`、`forward`、`reload`。关闭后释放浏览器和临时资料目录。

## 终端

`workspace.terminal` 授权 `workspace.terminal.open`、`list`、`input`、`resize`、`stop` 和 `output`。打开时传 `{rootId,cols,rows}`，输入时传 `{id,text}`，回车用 `\r`。终端使用 Windows ConPTY 创建真实控制台。默认命令集为 `pwd`、`ls`、`cd`、`cat`、`echo`、`size`、`clear`、`help` 和 `exit`。文件访问以 Go 的 `os.Root` 限定在项目内。终端只接收系统根目录环境变量。输入会被控制台回显，禁止在终端输入凭据。

用 `{id,after:0}` 订阅 `workspace.terminal.output`。重连时传上次消费的序号。按 UTF-8 和 ANSI 控制序列渲染 `output`。若收到 `gap`，先重置视图，再读取后续输出。每个终端保留最近 256 KiB 或 512 条。自然退出发 `exit`，主动停止直接清理。最多 8 个终端，每个终端一条订阅，断开后保留 120 秒。

## 隔离验证

在本模块目录运行。使用 Node 26.15.1、Go 1.27.3 和 Windows ConPTY。依赖 `diff` 由独立锁文件固定。已有离线依赖时把 `NODE_PATH` 指向对应模块目录。Windows PowerShell 示例中，`$chromium` 为可信的本机 Chromium 程序绝对路径。

```powershell
$build = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
$env:GOWORK = 'off'
$env:GOPROXY = 'off'
$env:CGO_ENABLED = '0'
$env:MIO_TERMINAL = Join-Path $build.FullName 'mio-terminal.exe'
$env:MIO_BROWSER = $chromium
go -C native build -trimpath -o $env:MIO_TERMINAL .
go -C native vet ./...
node --test
```

测试只使用独立临时目录和本机随机端口。缺少浏览器或终端环境变量时跳过对应实测。核对 8 组通过、0 跳过。Chromium 159.0.8154.6 来自本机 Playwright 1.65.3。其 `lib/coreBundle.js` 第 39224、39763 行启动和确认画面，第 37535 至 37629 行处理输入，第 37846、45162 行启用请求拦截和进程管道。Windows API 依据 Go 1.27.3 的 `src/cmd/vendor/golang.org/x/sys/windows/syscall_windows.go` 第 1866 至 1874 行和 `types_windows.go` 第 267 行。Go 的 `src/os/root.go` 第 34 至 71 行说明根约束。只使用系统接口和标准库。

实测页面自行更新计数，连续 JPEG 内容变化。网页确认收到点击、键盘、中文组合与提交、滚动和改尺寸。断开后重订阅获得新帧。另一个项目的端口未收到请求。ConPTY 读取临时目录内中文文件，控制台报告从 80×24 改到 65×33。已核对输出回放、退出、撤权和主动停止。本次模块测试未连接真实桌面。后续 Windows 接线和受控预检的范围见[第三阶段验收清单](../../../docs/Mio桌面端第三阶段验收清单.md)。

回退时先撤销项目工具权限，等待 `close()` 完成，再移除主服务注册及配置。只清理本次构建目录。已写入的文件由站长按版本记录单独处理。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

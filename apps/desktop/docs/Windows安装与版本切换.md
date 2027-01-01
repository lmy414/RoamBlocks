# Windows 安装与版本切换

Windows amd64 安装包供当前用户使用，不需要管理员权限。安装器用系统对话框显示版本和安装位置。点击“是”后，才验证整个包并安装。安装完成后，可从桌面或开始菜单打开 Mio，也可从 Windows 的“已安装的应用”卸载。

![Windows 隔离环境的 Mio 安装确认](../../../docs/images/desktop/issue-257.png)

## 安装位置和数据

| 位置 | 用途 |
| --- | --- |
| `%LOCALAPPDATA%/Programs/Mio/Mio.exe` | 固定入口，启动当前版本的 Node launcher。快捷方式不会随更新改变。 |
| `%LOCALAPPDATA%/Programs/Mio/versions/` | 已验证的版本和准备完成的候选版本。 |
| `%LOCALAPPDATA%/Mio/service-pi-v1/` | 正式托管的 Pi 服务数据。首次启动、升级和回退使用同一目录。 |
| `%LOCALAPPDATA%/Mio/service-data/` | 旧试用版服务档案。安装器和正式引导器不读取、不迁移，也不删除。 |
| `%LOCALAPPDATA%/Mio/client/` | 客户端数据。不随应用版本切换，卸载也不会删除。 |
| `.local/mio-windows-releases/latest/` | 首次安装记录的本机稳定源，只读取 `latest.json` 和 `update.zip`。 |

仅在获准首装时使用[已签发的安装包](../../../docs/工程资产清单.md#版本与安装来源)。安装器向上找 `.local`，从相邻的 `roam/node_modules/@earendil-works/pi-roam` 和 `pi-roam/models.json` 取得路径。安装记录不保存任何模型配置内容。之后由引导器把这两个路径通过 `MIO_PI_ROOT` 和 `MIO_PI_MODELS` 传给当前版本。

稳定入口固定传递 `MIO_DATA_DIR`，与普通托管入口一致。旧试用版的排队消息留在原档，不会交给正式 Pi 模型。首次安装也不会预建或打开业务档案。

卸载需要先正常关闭 Mio。卸载器只撤销匹配本次安装的快捷方式和当前用户卸载项，并按文件清单删除安装文件。如果目录里有额外文件或文件内容已被修改，卸载会保留这些文件。卸载不改 Pi 原件、业务数据或发布目录。

快捷方式需要同时匹配 Mio 标记和固定入口的文件身份，路径拼写不同不会影响判断。目标不存在、目标指向其他文件、带启动参数或属于广告链接时，卸载保留快捷方式。校验与删除使用同一个快捷方式句柄，不重新按路径查找。

## 构建契约

在 `apps/desktop/` 运行下面的命令。`<公钥Base64>` 代表标准 Base64 编码的 Ed25519 公钥。控制台 `mio-builder.exe` 和 GUI 桩必须使用同一公钥，支持 `-trimpath`。正式构建由发布流程执行。不要把签名私钥交给 `go build`，也不要把它放入发布目录。

```text
go build -trimpath -buildvcs=false -ldflags "-X main.releasePublicKey=MIO_RELEASE_ED25519_V1:<公钥Base64>" -o mio-builder.exe ./cmd/mio-setup
go build -trimpath -buildvcs=false -ldflags "-H=windowsgui -X main.releasePublicKey=MIO_RELEASE_ED25519_V1:<公钥Base64>" -o mio-stub.exe ./cmd/mio-setup
mio-builder.exe sign --zip update.zip --key-file <私钥文件> --version <三段版本> --commit <完整提交> --notes-file <说明文件> --out latest.json
mio-builder.exe verify --manifest latest.json --zip update.zip
mio-builder.exe build --stub mio-stub.exe --manifest latest.json --zip update.zip --out <安装包路径>
```

私钥文件支持 Ed25519 PKCS#8 PEM，或标准 Base64 编码的 32 字节种子或 64 字节私钥。版本号不加 `v`，不带预发布或构建后缀。提交使用 40 位小写十六进制。说明为 UTF-8 文本。签名覆盖版本、提交、ZIP 的 SHA-256、说明、目标和字节数。目标固定为 `windows-amd64`。安装、构建和更新共用清单与 ZIP 验证。

ZIP 根必须有 `node/node.exe` 和 `scripts/mio-desktop-launcher.mjs`。桌面程序与服务按 launcher 的相对路径提供。ZIP 上限 1 GiB，解压后上限 2 GiB，单文件上限 256 MiB。包内路径只允许可打印的 ASCII 字符，另行拒绝保留名、穿越、链接和大小写冲突。构建器只读取桩的 PE 字段和公钥标识，不执行传入的桩。整包 Ed25519 验证不等同于 Windows Authenticode 或 SmartScreen 信誉。

## 更新和回退

`desktopupdate.Open()` 只在稳定入口启动的桌面进程中可用。检查和准备可在后台运行，但只有用户确认后才调用 `RequestSwitch` 或 `RequestRollback`。`Status()` 返回当前版、上一版和退回的版本。`Progress()` 返回准备阶段与复制字节数。启动页、演示和截图入口不用这套状态。

`Prepare` 将签名包复制到安装目录内的临时位置，验证后才解压。`RequestSwitch` 再检查版本内容，然后记录切换请求，仍不替换当前版。桌面继续走正常退出流程。稳定入口等自管 Node launcher 正常退出后才启动候选版。Node 必须在服务清理成功后返回 0。退出失败或超过 90 秒，保留原版。

新版实际就绪后由桌面调用 `ConfirmStart()`。如果 90 秒内未就绪，或进程在确认前退出，引导器将当前版本指回旧版。它不会终止仍在运行的候选进程。候选正常退出后才重新打开旧版，避免两个版本同时写业务数据。手动回退只接受受管、重新校验通过的上一版，也需要确认和正常关闭。回退不会降低自动更新的版本门槛。

此处回退指应用与服务程序，不逆转共享业务数据。后续版本若改变数据格式，发布前须验证旧版可以读取新版写入的数据。

## 实现依据与验证

| 固定出处 | Mio 的实现 |
| --- | --- |
| [MyGo updater.go](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/updater.go) 的 `Check`、`Install`、`JudgeStart`、`ConfirmStart` | 沿用检查、准备与启动确认分开的做法。`manager.go`、`launch.go` 使用固定本机源和并列版本目录，等待自管 launcher 退出，不就地覆盖，也不使用增量包。 |
| [MyGo internal/update/update.go](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/internal/update/update.go) 的 `File.Statement`、`VerifyFile` 和 `ExtractArchive` | `release.go` 把不可改写的展示信息也加入签名。`archive.go` 针对 Windows ZIP 检查路径，再用 Go `os.Root` 写入隔离目录。不导入 MyGo 内部包。 |
| [MyGo nsis.go](https://github.com/egoist/mygo/blob/e7379af5f85f9be6fd989d05a1e23e03bfb7d1af/cmd/mygo/nsis.go) 的用户级安装模板、卸载入口，以及本仓 [Mio 图标生成器](../gen_icon.go) 的 `buildMioIconSyso` | `cmd/mio-setup` 使用系统对话框、当前用户的 Windows Shell Link 和卸载项。不引入 NSIS。资源对象使用现有 Mio 图标和 `asInvoker` 清单，见 `gen_resources.py`。 |
| Windows SDK `10.0.26100.0` 的 `ShObjIdl_core.h`、`ShlObj_core.h` 和 `winbase.h` | `shortcut_windows.go` 按 `SLGP_RAWPATH` 读取目标，检查链接标志，再按 `FILE_ID_INFO` 核对打开的本地文件。`entries_windows.go` 按已校验句柄删除快捷方式。不调用 `Resolve`，不会启动目标或触发按需安装。 |
| [#248 的普通托管启动器](https://github.com/lmy414/RoamBlocks/blob/7407ae5dc872bdcd9af0ae8c6b0238e2c9f454d2/scripts/mio-desktop-launcher.mjs) 的 `resolvePaths` | `launch.go` 显式传递同一个 `service-pi-v1` 路径。安装、升级及回退不接管旧试用档案。 |
| Alma 0.4.3219 `latest` 本机缓存的 `update.zip` 和 `release-notes.json` | 只读核对了整包与独立说明文件的发布形态。Mio 固定本机源，并把说明纳入签名清单。未复用 Alma 源码或安装程序。 |

旧桌面原型用模拟更新流程。用同样的“发现更新、准备、确认、关闭并再打开”场景核对 #257 时，版本来自本机签名包的实际切换事务，业务档案不在版本目录。应用内入口由 #259 接入，发布产物由 #258 构建。

在仓库根目录执行以下命令。测试在临时目录生成密钥、合成发布源和业务记录。不使用正式应用或 Pi 数据。

```sh
go -C apps/desktop test -count=1 ./...
go -C apps/desktop vet ./...
go -C apps/desktop build ./...
MIO_TEST_LARGE_WINDOWS_PACKAGE=1 go -C apps/desktop test -count=1 -run TestLargeWindowsPackage ./internal/desktopupdate
```

Windows 已实测签名与篡改拦截、并发准备、正常切换、未就绪与超时回退、上一版手动回退、卸载保留业务数据、临时目录 Shell Link，以及超过 160 MiB 的 ZIP 和约 450 MiB 的解压内容。合成安装确认图在隔离系统桌面截取，选择“否”后正常退出。合成排队消息在安装、启动、升级和回退后保持原样。模拟启动验证升级和回退仍使用同一份新档。临时快捷方式回归覆盖大小写、分隔符、扩展路径、8.3 名称、硬链接、环境变量、错误目标、参数和广告标志。未写真实注册表、桌面、开始菜单或用户设置。以上为 #257 的预检范围。正式签发与首装状态见[工程资产清单](../../../docs/工程资产清单.md#版本与安装来源)。站长产品验收另计。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

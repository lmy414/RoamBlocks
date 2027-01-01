# Windows 稳定版构建与本机更新源（#258）

## 开始前

这是经授权后构建和提升发布源的维护手册，不是日常启动指南。现行正式包的状态和来源见[工程资产清单](../../../docs/工程资产清单.md#版本与安装来源)。

使用 Windows AMD64、Python 3.13、Go 1.27.3 和本机锁定的 Node 26.15.1。将锁定的 Node 所在目录放在 `PATH` 首位，保留同发行版的 `LICENSE`。Go 模块缓存须已具备 `go.mod` 和 `go.sum` 锁定的版本。脚本不下载运行依赖。

在 GitHub 核对本次放行的完整 SHA、对应 PR 的审查和 CI。确认新版启动器、`cmd/mio-setup` 和本脚本都已合入。更新本仓库的 `origin/main`，从该 SHA 新建干净的 detached worktree。脚本核对工作树、`origin/main` 和本仓库 HTTPS 远端 `refs/heads/main`。它不能代替人工核对审查或 CI，也不会替你变更 Git 引用。

从已核对的本机依赖目录提供 `ws`、`diff` 和兼容的 Chromium Headless Shell。核对锁文件版本、来源和许可证。脚本核对 npm 包版本与许可，记录实际复制文件的 SHA-256，不把已解包文件当作原始 npm 下载包验证。Chromium 从 `MIO_BROWSER` 取得，须保留随发行版提供的许可和资源。

在独立的本机安全存储中准备 Ed25519 私钥文件，限制账户访问。文件可使用 PKCS#8 PEM 或标准 Base64 的 32 字节种子。只将文件路径传给 `--key-file`，不得复制私钥到工作树、依赖、发行目录或测试。`--public-key` 使用对应的标准 Base64 公钥。版本说明使用人工复核的 UTF-8 文本，排除本机路径、凭据、业务数据和私密信息。

## 构建与复核

在独立工作树执行。示例以 Git Bash 为入口，变量均在本机设置。`OUT` 是尚不存在的版本目录，其父目录须存在且与工作树、私钥目录分开。临时构建和结果使用同一磁盘，建议预留 2 GiB 空间并使用本机短路径。

```bash
export GOMODCACHE="$(go env GOMODCACHE)"
# 可选：复用已经存在的本机编译缓存。否则在临时构建目录新建缓存。
# export GOCACHE="$(go env GOCACHE)"
python -B scripts/mio-windows-release.py build \
  --commit "$REVIEWED_SHA" --version "$NEW_VERSION" --out "$OUT" \
  --notes-file "$NOTES_FILE" --key-file "$KEY_FILE" --public-key "$PUBLIC_KEY" \
  --npm-modules "$PINNED_NPM_MODULES" --browser "$MIO_BROWSER"
```

缓存变量必须指向已存在、无重定向的本机绝对目录。构建子进程固定 `GOENV=off`、`GOPROXY=off`、`GOVCS=*:off` 和 `GOFLAGS=-mod=readonly`。除两个缓存路径外，不接受外部 Go 设置。模块缺失或校验失败时停止。

`NEW_VERSION` 使用批准的三段版本号。日常修复按工程规范递增末位，同时追加 `--previous "$CHANNEL/latest"`。每次使用新的 `OUT`。脚本会验签上一版，再检查版本号。

| 产物 | 复核内容 |
| --- | --- |
| `installer/Mio-Setup-<版本>-windows-amd64.exe` | 自解压 GUI 安装程序。构建时由安装器 CLI 回读内嵌清单和 ZIP。 |
| `latest/latest.json`、`latest/update.zip` | 固定文件名的本机更新源。`update.zip` 同时是完整离线包。其根包含 `node/node.exe`、`scripts/mio-desktop-launcher.mjs`、`mio-desktop.exe` 和服务、桥接、工具与许可。 |
| `SHA256SUMS.txt`、`build.json` | 核对最终产物摘要、来源提交、上一版、工具链、依赖和实际复制资产。ZIP 内的 `release.json` 和 `PAYLOAD-SHA256.txt` 可复核文件来源和摘要。 |
| `tools/mio-setup-cli.exe` | 带同一公钥的控制台签名工具。只供本机复核，不在安装或更新载荷中。 |

在产物根运行 `sha256sum -c SHA256SUMS.txt` 和 `tools/mio-setup-cli.exe verify --manifest latest/latest.json --zip latest/update.zip`。清单必须包含 `version`、`commit`、`sha256`、`notes`、`target`、`size` 和 `signature`。签名属于 Mio 的离线更新协议，不是 Windows Authenticode。需要安装时，将复核后的安装程序放到目标仓库的 `.local` 下，再由站长打开。安装器会根据程序路径向上定位该仓库已有的 Pi。

## 提升本机更新源

构建不改变正在使用的版本。在摘要、签名和隐私复核后，由获发布授权的维护者执行提升。`CHANNEL` 是已存在的 `.local/mio-windows-releases`，传渠道根而非 `latest` 子目录。首次提升用刚审查的 CLI。以后继续用同公钥、已复核的 CLI，并从独立留存的已复核摘要记录填入 `VERIFIER_SHA256`，不要只相信待提升候选自带的摘要。

```bash
python -B scripts/mio-windows-release.py promote \
  --channel "$CHANNEL" --source "$OUT/latest" --confirm-version "$NEW_VERSION" \
  --verifier "$REVIEWED_VERIFIER" --verifier-sha256 "$VERIFIER_SHA256"
```

确认参数须与候选签名清单的版本完全一致。脚本验签候选，将两个文件复制到渠道同盘私有目录，落盘并再次验签和核对摘要。旧 `latest` 整目录移至 `history/<旧版本>`，再将新目录重命名为 `latest`。每次重命名是原子的，不会暴露只复制了一半的更新源。两次重命名之间读方可能短暂看不到 `latest`，此时应稍后重查。历史目录存在同版本或检测到并发时拒绝覆盖。

切换失败时脚本尝试把旧目录改回 `latest`。如果进程中断或系统重启后 `latest` 缺失，先确认没有提升进程，再用已复核 CLI 校验 `history/<旧版本>` 中的清单和 ZIP。确认版本后把整个已验目录改名为 `latest`，只删除本次中断留下的锁和暂存目录。不要把旧文件混入新的 `latest`。恢复更新源不改变已安装客户端，也不会触发降级。

## 实现依据与验证

- [旧插件发布来源检查](../../../scripts/release.mjs)的主线约束和 [PM-007](../../../postmortem/007-release-source.md)指出，仅核对包摘要不能证明提交来自主线。`clean_main` 增加远端实时核对。`export_source` 直接读固定提交的 Git blob，避免带入修改、忽略文件或工作区转换。旧插件发布脚本继续独立使用。
- [构建脚本](../../../scripts/mio-windows-release.py)的 `SOURCES` 以主线 `99348fb` 的 `services/mio/configured.mjs`、`contract.mjs` 和 `workspace/cdp.mjs` 为服务入口，包含目录选择、任务路径及浏览器依赖。包内启动器分发托管脚本和全量受信桥接文件。安装器继续从同仓库的本地设置定位现有 Pi 包及模型文件，构建不读取也不打包它们。`MIO_TERMINAL` 不作输入，原生工具总是重编。
- `build_go` 复用应用现有 [Mio 图标资源](应用图标.md)，禁用开发路径和自动 VCS 嵌入。安装器 GUI 桩和控制台 CLI 注入同一公钥标识 `MIO_RELEASE_ED25519_V1:<Base64>`。脚本只调用安装器自带的 `sign`、`build` 和 `verify`。源码提交明记在签名清单中。
- `copy_runtime` 保留 Node、Chromium、`ws` 和 `diff` 的发行许可。`build_go` 随包收集 Mio、MyGo、着色器、Kubai Line 图标、Go 工具链及实际链接 Go 模块的许可和声明。浏览器只收运行白名单中的文件，不收 `debug.log` 或已有浏览器数据。
- Windows 上运行 `python -B scripts/mio-windows-release.test.py`。覆盖 Git 来源拒绝、Go 离线缓存和环境隔离、打包 ZIP 和内容、版本递增、摘要错误，以及提升失败时旧源保留。另用 `99348fb` 导出的服务和重编工具实测包内启动器 `--help`、契约 `--check`、仅 `127.0.0.1` 的托管 API、Headless Shell CDP 和 ZIP CRC。原生桌面与工具模块的 `go test -count=1 ./...`、`go vet ./...` 和 `go build` 通过。

补测使用已合入的 `d57a1f5`。用 `go env GOMODCACHE` 取得模块缓存后，离线模块校验、桌面和原生工具编译均通过。新启动器运行到本机工作现场 API。Pi 不可用和桌面子进程用合成夹具模拟。

上述为 #258 的构建和隔离测试记录，当时未签发或提升正式包。后续正式包状态见[工程资产清单](../../../docs/工程资产清单.md#版本与安装来源)。回退代码时只回退本单提交，保留已验证版本的更新源、安装状态和业务数据。

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

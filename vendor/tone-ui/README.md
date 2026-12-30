# Tone UI 源样式

本目录保留 ToneNote 的 `@tone-ui/css` 1.3.0 源文件，采用 MIT 许可。版权声明和许可全文见 [LICENSE](LICENSE)。

上游仓库为 [realchendahuang/tonenote](https://github.com/realchendahuang/tonenote)，固定提交为 `95cdb924accd12f6c476fc4a340bee9fd6238240`。

[manifest.json](manifest.json) 列出 24 个源文件的原始路径和 SHA-256。组件入口为 `packages/css/src/index.css`。11 份组件样式位于 `packages/css/src/components/`，10 份 Tone 主题样式位于 `registry/systems/brands/tone/styles/`。

插件按需复制组件样式到自己的 CSS Module。主题分片包含全局规则，接入时须限定作用范围。`00-layers.css` 声明了本机字体，目录中没有字体文件。

## 离线校验与同步

在仓库根目录运行以下命令。校验只需 Node.js。

```sh
node scripts/sync-tone-ui.mjs verify
```

同步时任选一种本地来源。路径相对于仓库根目录，目录名可用英文字母、数字、点、下划线和连字符。Git 模式读取固定提交的对象，支持无工作区的仓库。工作区模式读取文件原始字节，换行符也须一致。

```sh
node scripts/sync-tone-ui.mjs update --git .local/tonenote-objects
node scripts/sync-tone-ui.mjs update --checkout .local/tonenote-checkout
```

首次导入要求 `vendor/tone-ui/` 不存在。再次运行会核对本地来源和已有副本。文件缺失、内容有改动或目录有额外文件时，脚本会报错并保留现有内容。同步只处理固定版本，升级时须先复核新提交和清单摘要。

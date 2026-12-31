# Starter

Starter 是 RoamBlocks 的 Pi Roam 插件示例。[页面](web.tsx)显示计数器并提供加一操作。CI 还会把本目录的测试和构建依赖联接到协调服务和 Home。工作台的产品方向见[产品需求](../../docs/产品需求.md)。

## 本地检查

使用仓库指定的 Node.js 26，在本目录运行下列命令。`npm run format` 会写入文件，需要格式化时单独运行。

```sh
npm install --ignore-scripts
npm run check
npm test
npm run test:page
```

<a href="https://github.com/lmy414/RoamBlocks"><img src="https://raw.githubusercontent.com/lmy414/RoamBlocks/main/docs/images/powered-by-mio.png" alt="Powered by Mio" width="160" height="44"></a>

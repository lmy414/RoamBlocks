export const release = {
	version: "0.3.17",
	notes: "恢复原生 Pi Roam 界面。本发布只装服务端、worker、监听、任务和工具，副本不含页面与样式；旧界面插件用 scripts/native.mjs off 换成不含页面的副本，不停用插件。激活回执改由本次发布的服务端与同版本协调子进程握手后写入。",
} as const;

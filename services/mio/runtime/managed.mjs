import { readFileSync } from "node:fs";
import { join } from "node:path";
import { start } from "../server.mjs";
import { connectRuntime } from "../connect.mjs";
import { createRuntime } from "./index.mjs";

if (!process.send) throw Error("需要本机桥接进程");
const [directory, configFile] = process.argv.slice(2);
const config = JSON.parse(readFileSync(configFile, "utf8"));
if (
	!config.runtime ||
	!directory ||
	Object.keys(config).some((key) => !["runtime", "port", "trustedRoots", "workspace"].includes(key))
) {
	throw Error("托管服务配置无效");
}
const { runtime } = config;
let closing = false;
let service;
async function close() {
	if (closing) return;
	closing = true;
	await service?.close();
	if (process.connected) process.disconnect();
}
process.on("message", (message) => {
	if (message === "close") void close();
});
process.once("disconnect", () => void close());
service = await start({
	file: join(directory, "mio.sqlite"),
	token: process.env.MIO_TOKEN,
	port: config.port,
	trustedRoots: config.trustedRoots,
	workspace: config.workspace ? await import("../workspace/index.mjs") : undefined,
	protectedPaths: [
		configFile,
		process.execPath,
		runtime.dir,
		runtime.directory,
		runtime.piRoot,
		runtime.dataDir,
		runtime.bridgeGrant,
	].filter(Boolean),
	runtimeFactory: () => connectRuntime(createRuntime, runtime),
});
if (closing) await service.close();
else process.send({ port: service.port });

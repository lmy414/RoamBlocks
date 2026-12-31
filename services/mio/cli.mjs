import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { createRelease } from "./release.mjs";
import { start } from "./server.mjs";

async function main() {
	const dir = process.argv[2];
	if (!dir) throw Error("需要独立数据目录");
	const config = process.argv[3] ? JSON.parse(readFileSync(process.argv[3], "utf8")) : {};
	const { trustedRoots, browser, terminal, port } = config;
	const release = config.release ? createRelease(config.release) : undefined;
	const workspace = config.workspace ? await import("./workspace/index.mjs") : undefined;
	let runtime;
	if (config.runtime) {
		const api = await import("./runtime/index.mjs");
		try {
			runtime = await api.createRuntime(config.runtime);
		} catch {
			console.error("运行时暂不可用，已启用离线服务");
		}
	}
	const protectedPaths = [
		process.argv[3],
		config.release?.directory,
		process.execPath,
		config.runtime?.directory,
		config.runtime?.executable,
	].filter(Boolean);
	const server = await start({
		runtime,
		release,
		protectedPaths,
		file: join(resolve(dir), "mio.sqlite"),
		token: process.env.MIO_TOKEN,
		port,
		trustedRoots,
		workspace,
		browser,
		terminal,
	});
	console.log(`Mio 127.0.0.1:${server.port}`);
	for (const name of ["SIGINT", "SIGTERM"]) process.once(name, () => server.close());
}
main().catch(() => {
	console.error("Mio 启动失败，请检查数据目录、配置、凭据和端口");
	process.exitCode = 1;
});

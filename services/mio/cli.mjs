import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { start } from "./server.mjs";

async function main() {
	const dir = process.argv[2];
	if (!dir) throw Error("需要独立数据目录");
	const config = process.argv[3] ? JSON.parse(readFileSync(process.argv[3], "utf8")) : {};
	const { trustedRoots, browser, terminal, port } = config;
	const workspace = config.workspace ? await import("./workspace/index.mjs") : undefined;
	const runtime = config.runtime
		? await (await import("./runtime/index.mjs")).createRuntime(config.runtime)
		: undefined;
	const server = await start({
		runtime,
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

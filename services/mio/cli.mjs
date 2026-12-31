import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { connectRuntime } from "./connect.mjs";
import { localReceipts } from "./delivery.mjs";
import { createRelease } from "./release.mjs";
import { arr, bool, int, obj, str, validate } from "./schema.mjs";
import { start } from "./server.mjs";

async function main() {
	const dir = process.argv[2];
	if (!dir) throw Error("需要独立数据目录");
	const config = process.argv[3] ? JSON.parse(readFileSync(process.argv[3], "utf8")) : {};
	validate(
		obj(
			{
				trustedRoots: arr(str(2048)),
				workspace: bool,
				port: int(0, 65535),
				release: { type: "object" },
				delivery: { type: "object" },
				browser: { type: "object" },
				terminal: { type: "object" },
				runtime: { type: "object" },
			},
			[],
		),
		config,
	);
	const { trustedRoots, browser, terminal, port } = config;
	const release = config.release ? createRelease(config.release) : undefined;
	const receipts = config.delivery ? localReceipts(config.delivery) : undefined;
	const workspace = config.workspace ? await import("./workspace/index.mjs") : undefined;
	let runtimeFactory;
	if (config.runtime) {
		const api = await import("./runtime/index.mjs");
		runtimeFactory = () => connectRuntime(api.createRuntime, config.runtime);
	}
	const protectedPaths = [
		process.argv[3],
		config.release?.directory,
		config.delivery?.directory,
		process.execPath,
		config.runtime?.dir,
		config.runtime?.piRoot,
		config.runtime?.dataDir,
		config.runtime?.bridgeGrant,
		config.runtime?.directory,
		config.runtime?.executable,
	].filter(Boolean);
	const server = await start({
		runtimeFactory,
		release,
		receipts,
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

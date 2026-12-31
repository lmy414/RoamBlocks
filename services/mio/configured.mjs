import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { connectRuntime } from "./connect.mjs";
import { localReceipts } from "./delivery.mjs";
import { createRelease } from "./release.mjs";
import { arr, bool, int, obj, str, validate } from "./schema.mjs";
import { start } from "./server.mjs";

export async function startConfigured(dir, configFile) {
	if (!dir) throw Error("需要独立数据目录");
	const config = configFile ? JSON.parse(readFileSync(configFile, "utf8")) : {};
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
		runtimeFactory = () =>
			connectRuntime(api.createRuntime, config.runtime, {
				validateAttachments: api.validateAttachments,
				attachmentLimits: api.attachmentLimits,
			});
	}
	const protectedPaths = [
		configFile,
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
	return start({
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
}

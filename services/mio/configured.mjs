import { lstatSync, readFileSync, realpathSync } from "node:fs";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { connectRuntime } from "./connect.mjs";
import { localReceipts } from "./delivery.mjs";
import { folderDialog } from "./folder-dialog.mjs";
import { rootsFor } from "./projects.mjs";
import { createRelease } from "./release.mjs";
import { arr, bool, check, int, obj, str, validate } from "./schema.mjs";
import { start } from "./server.mjs";
import { requireTaskFileRoot } from "./tasks.mjs";

function localOrigin(address) {
	try {
		const { protocol, port } = new URL(address);
		if (port && ["http:", "https:"].includes(protocol)) return `http://127.0.0.1:${port}`;
	} catch {}
}

export async function startConfigured(dir, configFile, options = {}) {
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
	const desktopManaged = options.desktopManaged === true;
	if (options.runtime !== undefined) {
		check(desktopManaged, "启动器运行时配置仅用于桌面托管", "FORBIDDEN");
		validate({ type: "object" }, options.runtime);
		config.runtime = { ...config.runtime, ...options.runtime };
	}
	const { trustedRoots, port, runtime } = config;
	const release = config.release ? createRelease(config.release) : undefined;
	const receipts = config.delivery ? localReceipts(config.delivery) : undefined;
	const workspace = (config.workspace ?? desktopManaged) ? await import("./workspace/index.mjs") : undefined;
	let terminal = config.terminal,
		browser = config.browser,
		desktop;
	if (desktopManaged) {
		const executable = options.terminalExecutable ?? terminal?.executable;
		if (executable) {
			check(isAbsolute(executable) && lstatSync(executable).isFile(), "桌面工具程序无效", "FORBIDDEN");
			check(executable === realpathSync.native(executable), "桌面工具程序必须使用真实路径", "FORBIDDEN");
			terminal = { ...terminal, executable, desktopEnabled: terminal?.projects === undefined };
		}
		const chromium = options.browserExecutable ?? browser?.executable;
		if (chromium) {
			check(isAbsolute(chromium) && lstatSync(chromium).isFile(), "桌面浏览器程序无效", "FORBIDDEN");
			browser = { ...browser, executable: realpathSync.native(chromium) };
		}
		desktop = {
			pickRoot: executable && process.platform === "win32" ? folderDialog(executable) : undefined,
			legacyRuntimeProjects: Object.keys(runtime?.projects ?? {}),
			blockedBrowserOrigins: new Set([localOrigin(runtime?.origin)].filter(Boolean)),
		};
	}
	let runtimeFactory;
	if (runtime) {
		const api = await import("./runtime/index.mjs");
		runtimeFactory = (service) =>
			connectRuntime(
				api.createRuntime,
				{
					...runtime,
					desktopScope: desktopManaged
						? (id, taskId) => {
								if (taskId) requireTaskFileRoot(service, service.store.get("task", taskId, id));
								return rootsFor(service, id);
							}
						: undefined,
				},
				{
					validateAttachments: api.validateAttachments,
					attachmentLimits: api.attachmentLimits,
				},
			);
	}
	const protectedPaths = [
		desktopManaged && terminal?.executable && dirname(terminal.executable),
		desktopManaged && browser?.executable && dirname(browser.executable),
		configFile,
		config.release?.directory,
		config.delivery?.directory,
		process.execPath,
		runtime?.dir,
		runtime?.piRoot,
		runtime?.dataDir,
		runtime?.bridgeGrant,
		runtime?.directory,
		runtime?.executable,
		...(options.protectedPaths ?? []),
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
		desktop,
	});
}

#!/usr/bin/env node
import { randomBytes } from "node:crypto";
import {
	existsSync,
	mkdirSync,
	readFileSync,
	renameSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import http from "node:http";
import { homedir } from "node:os";
import path from "node:path";
import process from "node:process";
import { spawn } from "node:child_process";
import { fileURLToPath, pathToFileURL } from "node:url";

const LOCK_FILE = "launcher.lock.json";
const TOKEN_RE = /^[\w-]{32,128}$/;

export function resolveRootDir(metaUrl = import.meta.url) {
	const dir = path.dirname(fileURLToPath(metaUrl));
	return path.basename(dir) === "scripts" ? path.resolve(dir, "..") : dir;
}

export function isNestedOrEqual(a, b) {
	const ra = path.resolve(a).toLowerCase();
	const rb = path.resolve(b).toLowerCase();
	if (ra === rb) return true;
	const sep = path.sep;
	return ra.startsWith(rb + sep) || rb.startsWith(ra + sep);
}

export function parseArgs(argv) {
	const opts = {
		desktopArgs: [],
	};
	for (let i = 0; i < argv.length; i++) {
		const arg = argv[i];
		if (arg === "--") {
			opts.desktopArgs.push(...argv.slice(i + 1));
			break;
		}
		switch (arg) {
			case "--token":
			case "-token":
				throw new Error("出于安全原因，禁止通过命令行传递 MIO_TOKEN，请使用环境变量");
			case "--data-dir":
				opts.dataDir = argv[++i];
				break;
			case "--client-dir":
				opts.clientDir = argv[++i];
				break;
			case "--config":
				opts.configFile = argv[++i];
				break;
			case "--desktop":
				opts.desktopExe = argv[++i];
				break;
			case "--service-entry":
				opts.serviceEntry = argv[++i];
				break;
			case "--port":
				opts.port = Number(argv[++i]);
				break;
			case "--help":
			case "-h":
				opts.help = true;
				break;
			default:
				opts.desktopArgs.push(arg);
				break;
		}
	}
	return opts;
}

export function resolvePaths(opts = {}, env = process.env, rootDir = resolveRootDir()) {
	const localAppData = env.LOCALAPPDATA || path.join(homedir(), "AppData", "Local");
	const dataDir = path.resolve(opts.dataDir || env.MIO_DATA_DIR || path.join(localAppData, "Mio", "service-data"));
	const clientDir = path.resolve(opts.clientDir || env.MIO_CLIENT_DIR || path.join(localAppData, "Mio", "client"));
	const configRaw = opts.configFile ?? env.MIO_CONFIG;
	const configFile = configRaw ? path.resolve(configRaw) : undefined;
	const serviceEntry = path.resolve(
		opts.serviceEntry || env.MIO_SERVICE_ENTRY || path.join(rootDir, "services", "mio", "configured.mjs"),
	);

	let desktopExe = opts.desktopExe || env.MIO_DESKTOP_EXE;
	if (!desktopExe) {
		const candidates = [
			path.join(rootDir, "mio-desktop.exe"),
			path.join(rootDir, "bin", "mio-desktop.exe"),
			path.join(rootDir, "apps", "desktop", "mio-desktop.exe"),
		];
		desktopExe = candidates.find((p) => existsSync(p)) || candidates[0];
	}
	desktopExe = path.resolve(desktopExe);

	return { rootDir, dataDir, clientDir, configFile, serviceEntry, desktopExe };
}

function isProcessAlive(pid) {
	if (!Number.isInteger(pid) || pid <= 0) return false;
	try {
		process.kill(pid, 0);
		return true;
	} catch (err) {
		return err?.code === "EPERM";
	}
}

export function acquireLock(dataDir, pid = process.pid) {
	mkdirSync(dataDir, { recursive: true });
	const lockPath = path.join(dataDir, LOCK_FILE);
	const payload = JSON.stringify({ pid, port: 0, startedAt: new Date().toISOString() });
	for (let attempt = 0; attempt < 2; attempt++) {
		try {
			// Write via exclusive create with full payload in one write call.
			writeFileSync(lockPath, payload, { flag: "wx", encoding: "utf8" });
			return lockPath;
		} catch (err) {
			if (err?.code !== "EEXIST") throw err;
			let existing;
			try {
				existing = JSON.parse(readFileSync(lockPath, "utf8"));
			} catch {
				// Empty or partial/corrupt lock: do NOT delete blindly (could belong to a concurrent starter).
				throw new Error(
					`服务实例锁文件存在且无法解析 (${lockPath})，为避免破坏已有服务，请确认无运行实例后手动清理`,
				);
			}
			if (!existing || !Number.isInteger(existing.pid) || existing.pid <= 0) {
				throw new Error(
					`服务实例锁文件格式无效 (${lockPath})，为避免破坏已有服务，请确认无运行实例后手动清理`,
				);
			}
			if (isProcessAlive(existing.pid)) {
				throw new Error(
					`已有运行中的 Mio 服务实例 (PID ${existing.pid})，请先关闭或使用独立 --data-dir`,
				);
			}
			// Stale lock from dead PID: remove and retry once.
			rmSync(lockPath, { force: true });
		}
	}
	throw new Error("无法获取服务实例锁");
}

export function updateLockPort(lockPath, port, pid = process.pid) {
	if (!lockPath) return;
	const tmpPath = `${lockPath}.tmp.${pid}`;
	const payload = JSON.stringify({ pid, port, startedAt: new Date().toISOString() });
	writeFileSync(tmpPath, payload, { encoding: "utf8" });
	renameSync(tmpPath, lockPath);
}

export function releaseLock(lockPath, pid = process.pid) {
	if (!lockPath || !existsSync(lockPath)) return;
	try {
		const data = JSON.parse(readFileSync(lockPath, "utf8"));
		if (data?.pid !== pid) return;
	} catch {
		// Ignore parse error on cleanup.
	}
	rmSync(lockPath, { force: true });
}

function loopbackRequest(port, token, method, reqPath, bodyObj) {
	return new Promise((resolve, reject) => {
		const body = bodyObj ? JSON.stringify(bodyObj) : null;
		const headers = {
			Host: `127.0.0.1:${port}`,
			Authorization: `Bearer ${token}`,
		};
		if (body) {
			headers["Content-Type"] = "application/json";
			headers["Content-Length"] = Buffer.byteLength(body);
		}
		const req = http.request(
			{
				host: "127.0.0.1",
				port,
				method,
				path: reqPath,
				headers,
				agent: false,
				timeout: 5000,
			},
			(res) => {
				if (res.statusCode >= 300 && res.statusCode < 400) {
					res.resume();
					reject(new Error(`拒绝重定向响应 (${res.statusCode})`));
					return;
				}
				const chunks = [];
				res.on("data", (c) => chunks.push(c));
				res.on("end", () => {
					try {
						const json = JSON.parse(Buffer.concat(chunks).toString("utf8"));
						if (res.statusCode >= 400 || json.error) {
							reject(new Error(json.error?.message || `HTTP ${res.statusCode}`));
							return;
						}
						resolve(json.result);
					} catch (e) {
						reject(e);
					}
				});
			},
		);
		req.on("timeout", () => req.destroy(new Error("本机服务探测超时")));
		req.on("error", reject);
		if (body) req.write(body);
		req.end();
	});
}

export async function probeService(port, token) {
	const contract = await loopbackRequest(port, token, "GET", "/v1/contract");
	if (!contract || typeof contract !== "object" || Array.isArray(contract)) {
		throw new Error("本机服务契约响应无效");
	}
	const status = await loopbackRequest(port, token, "POST", "/v1/rpc", {
		method: "service.status",
		params: {},
	});
	if (
		!status ||
		typeof status !== "object" ||
		typeof status.available !== "boolean" ||
		typeof status.workspace !== "boolean"
	) {
		throw new Error("本机服务状态响应无效");
	}
	return {
		dataReady: true,
		contractLoaded: true,
		modelReady: status.available,
		modelReason: typeof status.reason === "string" ? status.reason : "",
		workspaceReady: status.workspace,
		cursor: status.cursor ?? 0,
	};
}

export function buildClientEnv(baseEnv, { port, token, clientDir }) {
	const env = { ...baseEnv };
	// Strip service-only secrets and config paths from the GUI process.
	delete env.MIO_PI_TOKEN;
	delete env.MIO_BRIDGE_KEY;
	delete env.MIO_DATA_DIR;
	delete env.MIO_CONFIG;
	delete env.MIO_SERVICE_ENTRY;
	env.MIO_PORT = String(port);
	env.MIO_TOKEN = token;
	env.MIO_CLIENT_DIR = clientDir;
	return env;
}

function validateConfigFile(configFile) {
	if (!configFile) return;
	if (!existsSync(configFile)) {
		throw new Error(`找不到服务配置文件: ${configFile}`);
	}
	try {
		JSON.parse(readFileSync(configFile, "utf8"));
	} catch {
		throw new Error("服务配置文件 JSON 无效");
	}
}

export async function runLauncher(argv = process.argv.slice(2), io = {}) {
	const log = io.log || ((msg) => console.log(msg));
	const errorLog = io.error || ((msg) => console.error(msg));
	const spawnFn = io.spawn || spawn;
	const env = io.env || process.env;

	const opts = parseArgs(argv);
	if (opts.help) {
		log(
			"用法: start-mio-desktop.cmd [--data-dir <目录>] [--client-dir <目录>] [--config <文件>] [--desktop <exe>] [--port <端口>] [-- <桌面参数>]",
		);
		return 0;
	}

	const paths = resolvePaths(opts, env, io.rootDir || resolveRootDir());
	if (isNestedOrEqual(paths.dataDir, paths.clientDir)) {
		throw new Error("服务数据目录与客户端目录不能重叠");
	}
	if (!existsSync(paths.desktopExe)) {
		throw new Error(`找不到桌面客户端程序: ${paths.desktopExe}`);
	}
	mkdirSync(paths.clientDir, { recursive: true });

	const attachPort = opts.port ?? (env.MIO_PORT ? Number(env.MIO_PORT) : undefined);
	let port;
	let token;
	let service;
	let lockPath;
	let managed = false;

	if (attachPort !== undefined) {
		if (!Number.isInteger(attachPort) || attachPort < 1 || attachPort > 65535) {
			throw new Error(`无效的 MIO_PORT: ${attachPort}`);
		}
		token = env.MIO_TOKEN;
		if (!token || !TOKEN_RE.test(token)) {
			throw new Error("连接已有本机服务时必须在环境中提供有效的 MIO_TOKEN（32-128 位字母数字或 _-）");
		}
		port = attachPort;
		const status = await probeService(port, token);
		log(
			`已连接本机 Mio 数据服务 (127.0.0.1:${port})；模型就绪: ${status.modelReady ? "是" : "否"}${status.modelReason ? ` (${status.modelReason})` : ""}；工作现场: ${status.workspaceReady ? "已启用" : "未启用"}`,
		);
	} else {
		managed = true;
		validateConfigFile(paths.configFile);
		if (!existsSync(paths.serviceEntry)) {
			throw new Error(`找不到服务入口: ${paths.serviceEntry}`);
		}
		lockPath = acquireLock(paths.dataDir);
		try {
			token = env.MIO_TOKEN;
			if (!token) {
				token = randomBytes(32).toString("hex");
			} else if (!TOKEN_RE.test(token)) {
				throw new Error("环境变量 MIO_TOKEN 格式无效（需 32-128 位字母数字或 _-）");
			}
			const prevToken = process.env.MIO_TOKEN;
			process.env.MIO_TOKEN = token;
			try {
				const mod = await import(pathToFileURL(paths.serviceEntry).href);
				service = await mod.startConfigured(paths.dataDir, paths.configFile);
			} finally {
				if (prevToken === undefined) delete process.env.MIO_TOKEN;
				else process.env.MIO_TOKEN = prevToken;
			}
			port = service.port;
			updateLockPort(lockPath, port);
			const status = await probeService(port, token);
			log(
				`Mio 数据服务已就绪 (127.0.0.1:${port})；模型就绪: ${status.modelReady ? "是" : "否"}${status.modelReason ? ` (${status.modelReason})` : ""}；工作现场: ${status.workspaceReady ? "已启用" : "未启用"}`,
			);
		} catch (err) {
			if (service) {
				await Promise.race([
					service.close().catch(() => {}),
					new Promise((r) => setTimeout(r, 5000)),
				]);
			}
			releaseLock(lockPath);
			throw err;
		}
	}

	let child;
	let closing = false;
	const cleanup = async () => {
		if (closing) return;
		closing = true;
		if (child && child.exitCode === null) {
			try {
				child.kill();
			} catch {
				// Ignore kill failure if already exited.
			}
		}
		if (managed && service) {
			await Promise.race([
				service.close().catch(() => {}),
				new Promise((r) => setTimeout(r, 5000)),
			]);
		}
		if (managed) releaseLock(lockPath);
	};

	const onSignal = () => {
		void cleanup().finally(() => process.exit(130));
	};
	if (!io.skipSignals) {
		for (const sig of ["SIGINT", "SIGTERM", "SIGHUP"]) {
			process.once(sig, onSignal);
		}
	}

	try {
		const clientEnv = buildClientEnv(env, { port, token, clientDir: paths.clientDir });
		child = spawnFn(paths.desktopExe, opts.desktopArgs, {
			env: clientEnv,
			stdio: "inherit",
			windowsHide: false,
		});
		const code = await new Promise((resolve, reject) => {
			child.once("error", reject);
			child.once("exit", (exitCode, signal) => {
				if (signal) resolve(1);
				else resolve(exitCode ?? 1);
			});
		});
		await cleanup();
		return code;
	} catch (err) {
		errorLog(`启动桌面客户端失败: ${err.message}`);
		await cleanup();
		throw err;
	} finally {
		if (!io.skipSignals) {
			for (const sig of ["SIGINT", "SIGTERM", "SIGHUP"]) {
				process.off(sig, onSignal);
			}
		}
	}
}

const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
	runLauncher().then(
		(code) => process.exit(code),
		(err) => {
			console.error(`Mio 启动失败: ${err.message}`);
			process.exit(1);
		},
	);
}

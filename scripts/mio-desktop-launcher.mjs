#!/usr/bin/env node
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import { homedir } from "node:os";
import path from "node:path";
import process from "node:process";
import { spawn } from "node:child_process";
import { fileURLToPath, pathToFileURL } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
import { protectPiSources, startDesktopPi } from "./mio-desktop-pi.mjs";
import { canonicalPath } from "./mio-pi-models.mjs";

const LOCK_FILE = "launcher.lock.json";
const TOKEN_RE = /^[\w-]{32,128}$/;
const SERVICE_CLOSE_TIMEOUT_MS = 12_000;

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
	const dataDir = path.resolve(
		opts.dataDir ||
			env.MIO_DATA_DIR ||
			path.join(localAppData, "Mio", opts.desktopManaged ? "service-pi-v1" : "service-data"),
	);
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
	const payload = JSON.stringify({
		pid,
		port: 0,
		startedAt: new Date().toISOString(),
	});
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
				throw new Error(`服务实例锁文件存在且无法解析 (${lockPath})，为避免破坏已有服务，请确认无运行实例后手动清理`);
			}
			if (!existing || !Number.isInteger(existing.pid) || existing.pid <= 0) {
				throw new Error(`服务实例锁文件格式无效 (${lockPath})，为避免破坏已有服务，请确认无运行实例后手动清理`);
			}
			if (isProcessAlive(existing.pid)) {
				throw new Error(`已有运行中的 Mio 服务实例 (PID ${existing.pid})，请先关闭或使用独立 --data-dir`);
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
	const payload = JSON.stringify({
		pid,
		port,
		startedAt: new Date().toISOString(),
	});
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
	for (const key of Object.keys(env)) {
		if (
			/^(MIO_PI_|MIO_BRIDGE_|MIO_MANAGED_)|^MIO_(NATIVE_MODELS|DATA_DIR|CONFIG|SERVICE_ENTRY|TOKEN|PORT|CLIENT_DIR)$/i.test(
				key,
			)
		)
			delete env[key];
	}
	if (port !== undefined) env.MIO_PORT = String(port);
	if (token !== undefined) env.MIO_TOKEN = token;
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

// A clean desktop exit only permits an update if the owned service also acknowledges shutdown.
async function closeOwnedService(service, timeoutMs, errorLog) {
	const timer = new AbortController();
	try {
		const closed = await Promise.race([
			Promise.resolve()
				.then(() => service.close())
				.then(() => true),
			delay(timeoutMs, false, { signal: timer.signal }),
		]);
		if (closed) return true;
		errorLog("Mio 数据服务关闭超时，不能安全切换版本");
	} catch {
		errorLog("Mio 数据服务关闭失败，不能安全切换版本");
	} finally {
		timer.abort();
	}
	return false;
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

	const attachPort = opts.port ?? (env.MIO_PORT ? Number(env.MIO_PORT) : undefined);
	const sample = opts.desktopArgs.some((arg) => /^-{1,2}(page|capture|h|help)(=|$)/.test(arg));
	const desktopManaged =
		!sample &&
		attachPort === undefined &&
		!opts.configFile &&
		!env.MIO_CONFIG &&
		!opts.serviceEntry &&
		!env.MIO_SERVICE_ENTRY;
	const paths = resolvePaths({ ...opts, desktopManaged }, env, io.rootDir || resolveRootDir());
	if (!sample && isNestedOrEqual(paths.dataDir, paths.clientDir)) {
		throw new Error("服务数据目录与客户端目录不能重叠");
	}
	if (desktopManaged) {
		// Refuse junctions before creating either private directory or the launcher lock.
		for (const folder of [paths.clientDir, paths.dataDir]) {
			let parent = folder;
			while (!existsSync(parent) && path.dirname(parent) !== parent) parent = path.dirname(parent);
			canonicalPath(parent, "dir");
		}
	}
	const sourceProtection = desktopManaged ? protectPiSources(paths, env).filter((entry) => existsSync(entry)) : [];
	if (!existsSync(paths.desktopExe)) throw new Error("找不到桌面客户端程序");
	mkdirSync(paths.clientDir, { recursive: true });
	let port, token, lockPath, service, pi, child;
	let exitCode = 1;
	let clean = true;
	const controller = new AbortController();
	const onSignal = () => {
		controller.abort();
		if (child?.exitCode === null && child.signalCode == null) child.kill();
	};
	if (!io.skipSignals) for (const sig of ["SIGINT", "SIGTERM", "SIGHUP"]) process.once(sig, onSignal);
	const announce = (status, action) => {
		const reason =
			desktopManaged && !status.modelReady
				? " (本机 Pi 模型不可用)"
				: !status.modelReady && status.modelReason === "运行时未连接"
					? " (运行时未连接)"
					: "";
		log(
			`${action}；模型就绪: ${status.modelReady ? "是" : "否"}${reason}；工作现场: ${status.workspaceReady ? "已启用" : "未启用"}`,
		);
	};
	try {
		if (sample) {
			// -page and -capture must never start or attach to a real service.
		} else if (attachPort !== undefined) {
			if (!Number.isInteger(attachPort) || attachPort < 1 || attachPort > 65535) throw new Error("无效的 MIO_PORT");
			token = env.MIO_TOKEN;
			if (!token || !TOKEN_RE.test(token)) {
				throw new Error("连接已有本机服务时必须在环境中提供有效的 MIO_TOKEN（32-128 位字母数字或 _-）");
			}
			port = attachPort;
			announce(await probeService(port, token), "已连接本机 Mio 数据服务");
		} else {
			validateConfigFile(paths.configFile);
			if (!existsSync(paths.serviceEntry)) throw new Error("找不到服务入口");
			lockPath = acquireLock(paths.dataDir);
			token = env.MIO_TOKEN || randomBytes(32).toString("hex");
			if (!TOKEN_RE.test(token)) throw new Error("环境变量 MIO_TOKEN 格式无效（需 32-128 位字母数字或 _-）");
			if (desktopManaged) {
				try {
					pi = await (io.startPi || startDesktopPi)(paths, env, controller.signal);
				} catch (error) {
					if (!controller.signal.aborted) {
						const detail =
							error.message === "无法核对 Mio 专用 Pi 目录的私有 ACL"
								? "无法核对专用目录的私有 ACL"
								: "请核对 Pi 发行包和本机模型文件";
						log(`本机 Pi 模型未就绪（${detail}），仍可打开 Mio 查看数据`);
					}
				}
			}
			controller.signal.throwIfAborted();
			const terminal = path.join(paths.rootDir, "tools", "mio-terminal.exe");
			const browser = path.join(paths.rootDir, "tools", "browser", "chrome-headless-shell.exe");
			const options = desktopManaged
				? {
						desktopManaged,
						runtime: pi?.runtime,
						protectedPaths: [...sourceProtection, ...(pi?.protectedPaths ?? [])],
						...(existsSync(terminal) ? { terminalExecutable: canonicalPath(terminal, "file") } : {}),
						...(existsSync(browser) ? { browserExecutable: canonicalPath(browser, "file") } : {}),
					}
				: undefined;
			const prevToken = process.env.MIO_TOKEN;
			process.env.MIO_TOKEN = token;
			try {
				const mod = await import(pathToFileURL(paths.serviceEntry).href);
				service = await mod.startConfigured(paths.dataDir, paths.configFile, options);
			} finally {
				if (prevToken === undefined) delete process.env.MIO_TOKEN;
				else process.env.MIO_TOKEN = prevToken;
			}
			port = service.port;
			updateLockPort(lockPath, port);
			let status = await probeService(port, token);
			if (pi && !status.modelReady) {
				const until = Date.now() + 6000;
				while (!status.modelReady && Date.now() < until && !controller.signal.aborted) {
					await delay(150);
					status = await probeService(port, token);
				}
			}
			announce(status, "Mio 数据服务已就绪");
		}
		controller.signal.throwIfAborted();
		const clientEnv = buildClientEnv(env, {
			port,
			token,
			clientDir: paths.clientDir,
		});
		child = spawnFn(paths.desktopExe, opts.desktopArgs, {
			env: clientEnv,
			stdio: "inherit",
			windowsHide: false,
		});
		exitCode = await new Promise((resolve, reject) => {
			child.once("error", reject);
			child.once("exit", (exitCode, signal) => resolve(signal ? 1 : (exitCode ?? 1)));
		});
	} catch (err) {
		if (!controller.signal.aborted) {
			errorLog("Mio 启动未完成");
			throw err;
		}
	} finally {
		try {
			if (service)
				clean = await closeOwnedService(service, io.serviceCloseTimeoutMs ?? SERVICE_CLOSE_TIMEOUT_MS, errorLog);
		} finally {
			try {
				await pi?.close();
			} catch {
				clean = false;
				errorLog("Mio 专用 Pi 关闭失败，不能安全切换版本");
			} finally {
				try {
					releaseLock(lockPath);
				} finally {
					if (!io.skipSignals) for (const sig of ["SIGINT", "SIGTERM", "SIGHUP"]) process.off(sig, onSignal);
				}
			}
		}
	}
	if (controller.signal.aborted) return 130;
	return !clean && exitCode === 0 ? 1 : exitCode;
}

const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
	runLauncher().then(
		(code) => process.exit(code),
		() => {
			console.error("Mio 启动失败，请核对本机参数和服务配置");
			process.exit(1);
		},
	);
}

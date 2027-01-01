import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import {
	acquireLock,
	buildClientEnv,
	isNestedOrEqual,
	parseArgs,
	releaseLock,
	resolvePaths,
	runLauncher,
} from "./mio-desktop-launcher.mjs";

function makeTempDir(prefix) {
	return mkdtempSync(path.join(tmpdir(), prefix));
}

function createMockServiceModule(dir, { available = false, reason = "运行时未连接", workspace = false, failConfig = false } = {}) {
	const stateFile = path.join(dir, "mock-service-state.json");
	const entry = path.join(dir, "mock-configured.mjs");
	const code = `
import http from "node:http";
import { writeFileSync } from "node:fs";
export async function startConfigured(dataDir, configFile) {
	if (${JSON.stringify(failConfig)}) {
		throw Object.assign(new Error("invalid config"), { code: "INVALID_ARGUMENT" });
	}
	if (configFile) {
		JSON.parse(await import("node:fs").then(m => m.readFileSync(configFile, "utf8")));
	}
	const token = process.env.MIO_TOKEN;
	if (!token) throw new Error("missing MIO_TOKEN");
	let closed = false;
	const server = http.createServer((req, res) => {
		if (req.headers.origin) {
			res.statusCode = 403;
			return res.end(JSON.stringify({ error: { code: "FORBIDDEN", message: "no origin" } }));
		}
		if (req.headers.authorization !== "Bearer " + token) {
			res.statusCode = 401;
			return res.end(JSON.stringify({ error: { code: "UNAUTHENTICATED", message: "bad token" } }));
		}
		res.setHeader("Content-Type", "application/json");
		if (req.method === "GET" && req.url === "/v1/contract") {
			return res.end(JSON.stringify({ result: { version: 1 } }));
		}
		if (req.method === "POST" && req.url === "/v1/rpc") {
			return res.end(JSON.stringify({ result: { available: ${available}, reason: ${JSON.stringify(reason)}, workspace: ${workspace}, cursor: 1 } }));
		}
		res.statusCode = 404;
		res.end(JSON.stringify({ error: { code: "NOT_FOUND" } }));
	});
	await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
	const port = server.address().port;
	writeFileSync(${JSON.stringify(stateFile)}, JSON.stringify({ started: true, closed: false, port }));
	return {
		port,
		async close() {
			if (closed) return;
			closed = true;
			await new Promise((resolve) => server.close(resolve));
			writeFileSync(${JSON.stringify(stateFile)}, JSON.stringify({ started: true, closed: true, port }));
		},
	};
}
`;
	writeFileSync(entry, code, "utf8");
	return { entry, stateFile };
}

test("拒绝命令行传递 token 与重叠目录", () => {
	assert.throws(() => parseArgs(["--token", "secret"]), /禁止通过命令行传递 MIO_TOKEN/);
	assert.equal(isNestedOrEqual("C:\\Mio\\data", "C:\\Mio\\data\\client"), true);
	assert.equal(isNestedOrEqual("C:\\Mio\\data", "C:\\Mio\\client"), false);
});

test("自管启动隔离目录、剥离敏感变量、不落盘 token 并在退出后安全关停", async (t) => {
	const dir = makeTempDir("mio-launch-managed-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));

	const dataDir = path.join(dir, "data");
	const clientDir = path.join(dir, "client");
	const desktopExe = path.join(dir, "mio-desktop.exe");
	writeFileSync(desktopExe, "stub");

	const { entry, stateFile } = createMockServiceModule(dir, { available: true, reason: "", workspace: true });
	const logs = [];
	let capturedEnv;
	let lockDuringRun;

	const code = await runLauncher(
		["--data-dir", dataDir, "--client-dir", clientDir, "--desktop", desktopExe, "--service-entry", entry],
		{
			skipSignals: true,
			env: { ...process.env, MIO_PI_TOKEN: "placeholder-pi-token", MIO_BRIDGE_KEY: "placeholder-bridge-key" },
			log: (m) => logs.push(m),
			error: (m) => logs.push(m),
			spawn: (_cmd, _args, opts) => {
				capturedEnv = opts.env;
				lockDuringRun = readFileSync(path.join(dataDir, "launcher.lock.json"), "utf8");
				return {
					exitCode: null,
					once(ev, fn) {
						if (ev === "exit") setTimeout(() => fn(0, null), 10);
					},
					kill() {},
				};
			},
		},
	);

	assert.equal(code, 0);
	assert.ok(capturedEnv.MIO_PORT);
	assert.match(capturedEnv.MIO_TOKEN, /^[\w-]{64}$/);
	assert.equal(capturedEnv.MIO_CLIENT_DIR, path.resolve(clientDir));
	assert.equal(capturedEnv.MIO_PI_TOKEN, undefined);
	assert.equal(capturedEnv.MIO_BRIDGE_KEY, undefined);
	assert.equal(lockDuringRun.includes(capturedEnv.MIO_TOKEN), false);
	assert.equal(logs.join("\n").includes(capturedEnv.MIO_TOKEN), false);
	assert.match(logs.join("\n"), /模型就绪: 是/);
	assert.equal(existsSync(path.join(dataDir, "launcher.lock.json")), false);
	assert.equal(JSON.parse(readFileSync(stateFile, "utf8")).closed, true);
});

test("再次启动与异常退出：活动实例拒绝重复启动，陈旧锁自动清理，客户端崩溃仍关闭服务", async (t) => {
	const dir = makeTempDir("mio-launch-reentry-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));

	const dataDir = path.join(dir, "data");
	const clientDir = path.join(dir, "client");
	const desktopExe = path.join(dir, "mio-desktop.exe");
	writeFileSync(desktopExe, "stub");
	const { entry, stateFile } = createMockServiceModule(dir);

	// 1. Active lock prevents second start without touching existing lock.
	const activeLock = acquireLock(dataDir, process.pid);
	await assert.rejects(
		runLauncher(["--data-dir", dataDir, "--client-dir", clientDir, "--desktop", desktopExe, "--service-entry", entry], {
			skipSignals: true,
			log: () => {},
			error: () => {},
		}),
		/已有运行中的 Mio 服务实例/,
	);
	assert.equal(existsSync(activeLock), true);
	releaseLock(activeLock, process.pid);

	// 1b. Corrupt/empty lock fails safely without deleting lockfile.
	mkdirSync(dataDir, { recursive: true });
	writeFileSync(activeLock, "");
	await assert.rejects(
		runLauncher(["--data-dir", dataDir, "--client-dir", clientDir, "--desktop", desktopExe, "--service-entry", entry], {
			skipSignals: true,
			log: () => {},
			error: () => {},
		}),
		/无法解析/,
	);
	assert.equal(existsSync(activeLock), true);
	rmSync(activeLock, { force: true });

	// 2. Stale lock (dead PID) is cleaned up, and non-zero desktop exit still closes service.
	mkdirSync(dataDir, { recursive: true });
	writeFileSync(path.join(dataDir, "launcher.lock.json"), JSON.stringify({ pid: 999999, port: 12345 }));
	const code = await runLauncher(
		["--data-dir", dataDir, "--client-dir", clientDir, "--desktop", desktopExe, "--service-entry", entry],
		{
			skipSignals: true,
			log: () => {},
			error: () => {},
			spawn: () => ({
				exitCode: null,
				once(ev, fn) {
					if (ev === "exit") setTimeout(() => fn(2, null), 10);
				},
				kill() {},
			}),
		},
	);
	assert.equal(code, 2);
	assert.equal(existsSync(path.join(dataDir, "launcher.lock.json")), false);
	assert.equal(JSON.parse(readFileSync(stateFile, "utf8")).closed, true);
});

test("配置失败不启动桌面且不留下锁或孤立服务", async (t) => {
	const dir = makeTempDir("mio-launch-badcfg-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));

	const dataDir = path.join(dir, "data");
	const clientDir = path.join(dir, "client");
	const desktopExe = path.join(dir, "mio-desktop.exe");
	writeFileSync(desktopExe, "stub");
	const badConfig = path.join(dir, "bad.json");
	writeFileSync(badConfig, "{not json");
	const { entry } = createMockServiceModule(dir, { failConfig: true });

	let spawned = false;
	await assert.rejects(
		runLauncher(
			["--data-dir", dataDir, "--client-dir", clientDir, "--config", badConfig, "--desktop", desktopExe, "--service-entry", entry],
			{
				skipSignals: true,
				log: () => {},
				error: () => {},
				spawn: () => {
					spawned = true;
					return {};
				},
			},
		),
		/JSON 无效/,
	);
	assert.equal(spawned, false);
	assert.equal(existsSync(path.join(dataDir, "launcher.lock.json")), false);
});

test("连接已启用本机服务：区分数据就绪与模型未就绪，退出不关闭外部服务", async (t) => {
	const dir = makeTempDir("mio-launch-attach-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));

	const token = randomBytes(32).toString("hex");
	let closed = false;
	const srv = http.createServer((req, res) => {
		if (req.headers.authorization !== `Bearer ${token}`) {
			res.statusCode = 401;
			return res.end(JSON.stringify({ error: { code: "UNAUTHENTICATED" } }));
		}
		res.setHeader("Content-Type", "application/json");
		if (req.url === "/v1/contract") return res.end(JSON.stringify({ result: { version: 1 } }));
		return res.end(JSON.stringify({ result: { available: false, reason: "运行时未连接", workspace: false } }));
	});
	srv.on("close", () => {
		closed = true;
	});
	await new Promise((resolve) => srv.listen(0, "127.0.0.1", resolve));
	t.after(() => srv.close());

	const desktopExe = path.join(dir, "mio-desktop.exe");
	writeFileSync(desktopExe, "stub");
	const clientDir = path.join(dir, "client");
	const logs = [];

	const code = await runLauncher(["--client-dir", clientDir, "--desktop", desktopExe], {
		skipSignals: true,
		env: { ...process.env, MIO_PORT: String(srv.address().port), MIO_TOKEN: token },
		log: (m) => logs.push(m),
		error: (m) => logs.push(m),
		spawn: (_cmd, _args, opts) => {
			assert.equal(opts.env.MIO_PORT, String(srv.address().port));
			assert.equal(opts.env.MIO_TOKEN, token);
			return {
				exitCode: null,
				once(ev, fn) {
					if (ev === "exit") setTimeout(() => fn(0, null), 10);
				},
				kill() {},
			};
		},
	});
	assert.equal(code, 0);
	assert.equal(closed, false);
	assert.match(logs.join("\n"), /模型就绪: 否 \(运行时未连接\)/);

	// Reject short/invalid token in attach mode.
	await assert.rejects(
		runLauncher(["--client-dir", clientDir, "--desktop", desktopExe], {
			skipSignals: true,
			env: { ...process.env, MIO_PORT: String(srv.address().port), MIO_TOKEN: "short" },
			log: () => {},
			error: () => {},
		}),
		/有效的 MIO_TOKEN/,
	);
});

test("可分发独立包路径解析", (t) => {
	const pkg = makeTempDir("mio-pkg-");
	t.after(() => rmSync(pkg, { recursive: true, force: true }));
	mkdirSync(path.join(pkg, "services", "mio"), { recursive: true });
	writeFileSync(path.join(pkg, "mio-desktop.exe"), "stub");
	writeFileSync(path.join(pkg, "services", "mio", "configured.mjs"), "");

	const paths = resolvePaths({}, { LOCALAPPDATA: path.join(pkg, "appdata") }, pkg);
	assert.equal(paths.desktopExe, path.join(pkg, "mio-desktop.exe"));
	assert.equal(paths.serviceEntry, path.join(pkg, "services", "mio", "configured.mjs"));
	assert.equal(paths.dataDir, path.join(pkg, "appdata", "Mio", "service-data"));
	assert.equal(paths.clientDir, path.join(pkg, "appdata", "Mio", "client"));

	const env = buildClientEnv({ MIO_PI_TOKEN: "secret" }, { port: 9000, token: "tok", clientDir: paths.clientDir });
	assert.equal(env.MIO_PI_TOKEN, undefined);
	assert.equal(env.MIO_PORT, "9000");
});

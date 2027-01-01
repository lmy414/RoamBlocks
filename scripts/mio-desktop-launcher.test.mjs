import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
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

function createMockServiceModule(
	dir,
	{ available = false, reason = "运行时未连接", workspace = false, failConfig = false } = {},
) {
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

	const { entry, stateFile } = createMockServiceModule(dir, {
		available: true,
		reason: "",
		workspace: true,
	});
	const logs = [];
	let capturedEnv;
	let lockDuringRun;

	const code = await runLauncher(
		["--data-dir", dataDir, "--client-dir", clientDir, "--desktop", desktopExe, "--service-entry", entry],
		{
			skipSignals: true,
			env: {
				...process.env,
				MIO_PI_TOKEN: "placeholder-pi-token",
				MIO_BRIDGE_KEY: "placeholder-bridge-key",
			},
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
			[
				"--data-dir",
				dataDir,
				"--client-dir",
				clientDir,
				"--config",
				badConfig,
				"--desktop",
				desktopExe,
				"--service-entry",
				entry,
			],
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
		return res.end(
			JSON.stringify({
				result: { available: false, reason: "运行时未连接", workspace: false },
			}),
		);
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
		env: {
			...process.env,
			MIO_PORT: String(srv.address().port),
			MIO_TOKEN: token,
		},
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
			env: {
				...process.env,
				MIO_PORT: String(srv.address().port),
				MIO_TOKEN: "short",
			},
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

test("正常启动交接 Pi 独立数据、浏览器和终端，样例不启动本机服务", async (t) => {
	const rootDir = makeTempDir("mio-launch-desktop-");
	t.after(() => rmSync(rootDir, { recursive: true, force: true }));
	const env = {
		LOCALAPPDATA: rootDir,
		MIO_PI_ROOT: "private-pi-root",
		MIO_PI_MODELS: "private-pi-models",
		MIO_PI_DEFAULT_MODEL: "fixture-model",
		MIO_DESKTOP_INSTALL_ROOT: "fixture-install",
		MIO_DESKTOP_START_ID: "fixture-start",
	};
	const serviceDir = path.join(rootDir, "services", "mio");
	const old = path.join(rootDir, "Mio", "service-data");
	const terminal = path.join(rootDir, "tools", "mio-terminal.exe");
	const browser = path.join(rootDir, "tools", "browser", "chrome-headless-shell.exe");
	mkdirSync(serviceDir, { recursive: true });
	mkdirSync(old, { recursive: true });
	mkdirSync(path.dirname(browser), { recursive: true });
	for (const fixture of [path.join(old, "unchanged"), terminal, browser, path.join(rootDir, "mio-desktop.exe")])
		writeFileSync(fixture, "fixture");
	const { entry } = createMockServiceModule(serviceDir, { available: true });
	writeFileSync(
		path.join(serviceDir, "configured.mjs"),
		readFileSync(entry, "utf8").replace(
			"startConfigured(dataDir, configFile) {",
			`startConfigured(dataDir, configFile, options) {
		writeFileSync(${JSON.stringify(path.join(serviceDir, "options.json"))}, JSON.stringify({ dataDir, options }));`,
		),
	);
	let piStarted = 0,
		closed = 0;
	const io = {
		rootDir,
		env,
		skipSignals: true,
		log() {},
		error() {},
		async startPi() {
			piStarted++;
			return {
				runtime: { managedModels: true },
				protectedPaths: [browser],
				async close() {
					closed++;
				},
			};
		},
		spawn(_cmd, _args, opts) {
			assert.equal(opts.env.MIO_DESKTOP_INSTALL_ROOT, env.MIO_DESKTOP_INSTALL_ROOT);
			assert.equal(opts.env.MIO_DESKTOP_START_ID, env.MIO_DESKTOP_START_ID);
			for (const key of Object.keys(env).filter((key) => key.startsWith("MIO_PI_")))
				assert.equal(opts.env[key], undefined);
			return {
				exitCode: null,
				once(event, callback) {
					if (event === "exit") queueMicrotask(() => callback(0));
				},
			};
		},
	};
	assert.equal(await runLauncher([], io), 0);
	const actual = JSON.parse(readFileSync(path.join(serviceDir, "options.json"), "utf8"));
	assert.equal(actual.dataDir, path.join(rootDir, "Mio", "service-pi-v1"));
	assert.deepEqual(actual.options, {
		desktopManaged: true,
		runtime: { managedModels: true },
		protectedPaths: [browser],
		terminalExecutable: terminal,
		browserExecutable: browser,
	});
	assert.equal(readFileSync(path.join(old, "unchanged"), "utf8"), "fixture");
	assert.equal(
		await runLauncher(["--", "-page=12", "-capture", "fixture.png"], {
			...io,
			env: { ...env, MIO_PORT: "not an attached port", MIO_TOKEN: "fixture" },
			spawn: (cmd, args, opts) => {
				assert.deepEqual(args, ["-page=12", "-capture", "fixture.png"]);
				assert.equal(opts.env.MIO_PORT, undefined);
				assert.equal(opts.env.MIO_TOKEN, undefined);
				return io.spawn(cmd, args, opts);
			},
		}),
		0,
	);
	assert.equal(piStarted, 1);
	assert.equal(closed, 1);
});

test("安装启动退出码取决于桌面和托管进程是否安全退出", async (t) => {
	for (const { name, serviceTail, desktopCode, piFails, expected, message } of [
		{ name: "正常关停保留成功", desktopCode: 0, expected: 0 },
		{
			name: "服务拒绝关闭使成功退出变为失败",
			serviceTail: 'throw Error("合成异常细节");',
			desktopCode: 0,
			expected: 1,
			message: /数据服务关闭失败/,
		},
		{
			name: "服务关闭超时使成功退出变为失败",
			serviceTail: "await new Promise(() => {});",
			desktopCode: 0,
			expected: 1,
			message: /数据服务关闭超时/,
		},
		{ name: "Pi 拒绝关闭同样禁止切版", desktopCode: 0, piFails: true, expected: 1, message: /专用 Pi 关闭失败/ },
		{
			name: "清理失败不掩盖桌面的非零码",
			serviceTail: 'throw Error("合成异常细节");',
			desktopCode: 2,
			expected: 2,
			message: /数据服务关闭失败/,
		},
	]) {
		await t.test(name, async (t) => {
			const rootDir = makeTempDir("mio-launch-exit-");
			t.after(() => rmSync(rootDir, { recursive: true, force: true }));
			const serviceDir = path.join(rootDir, "services", "mio");
			mkdirSync(serviceDir, { recursive: true });
			writeFileSync(path.join(rootDir, "mio-desktop.exe"), "stub");
			const { entry, stateFile } = createMockServiceModule(serviceDir, { available: true });
			writeFileSync(
				path.join(serviceDir, "configured.mjs"),
				readFileSync(entry, "utf8").replace(
					"JSON.stringify({ started: true, closed: true, port }));",
					`JSON.stringify({ started: true, closed: true, port }));
			${serviceTail ?? ""}`,
				),
			);
			const lock = path.join(rootDir, "Mio", "service-pi-v1", "launcher.lock.json");
			const errors = [];
			let piClosed = 0;
			let serviceClosedBeforePi = false;
			let lockHeldDuringPiClose = false;
			let killed = false;
			const code = await runLauncher([], {
				rootDir,
				env: { LOCALAPPDATA: rootDir, MIO_DESKTOP_INSTALL_ROOT: rootDir, MIO_DESKTOP_START_ID: "fixture-start" },
				skipSignals: true,
				serviceCloseTimeoutMs: message?.test("数据服务关闭超时") ? 150 : undefined,
				log() {},
				error: (line) => errors.push(line),
				async startPi() {
					return {
						async close() {
							piClosed++;
							lockHeldDuringPiClose = existsSync(lock);
							serviceClosedBeforePi = JSON.parse(readFileSync(stateFile, "utf8")).closed;
							if (piFails) throw new Error("合成异常细节");
						},
					};
				},
				spawn() {
					return {
						once(event, callback) {
							if (event === "exit") queueMicrotask(() => callback(desktopCode));
						},
						kill() {
							killed = true;
						},
					};
				},
			});
			assert.equal(code, expected);
			assert.equal(piClosed, 1);
			assert.equal(serviceClosedBeforePi, true);
			assert.equal(lockHeldDuringPiClose, true);
			assert.equal(existsSync(lock), false);
			assert.equal(killed, false);
			if (message) {
				assert.equal(errors.length, 1);
				assert.match(errors[0], message);
				assert.doesNotMatch(errors[0], /合成异常细节/);
			} else assert.deepEqual(errors, []);
		});
	}
});

test("安装器可从 Node 进程退出码识别服务关闭失败", { timeout: 15_000 }, async (t) => {
	const dir = makeTempDir("mio-launch-exit-code-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const { entry } = createMockServiceModule(dir);
	const service = readFileSync(entry, "utf8").replace(
		"JSON.stringify({ started: true, closed: true, port }));",
		'JSON.stringify({ started: true, closed: true, port }));\nthrow Error("合成异常细节");',
	);
	writeFileSync(entry, service);
	const launcher = path.join(import.meta.dirname, "mio-desktop-launcher.mjs");
	const dataDir = path.join(dir, "data");
	const child = spawn(
		process.execPath,
		[
			launcher,
			"--desktop",
			process.execPath,
			"--service-entry",
			entry,
			"--data-dir",
			dataDir,
			"--client-dir",
			path.join(dir, "client"),
			"--",
			"-e",
			"process.exit(0)",
		],
		{
			env: { SystemRoot: process.env.SystemRoot, MIO_DESKTOP_INSTALL_ROOT: dir, MIO_DESKTOP_START_ID: "fixture-start" },
			windowsHide: true,
			stdio: ["ignore", "ignore", "pipe"],
			signal: t.signal,
		},
	);
	let stderr = "";
	child.stderr.setEncoding("utf8").on("data", (line) => (stderr += line));
	assert.deepEqual(await once(child, "close"), [1, null]);
	assert.match(stderr, /数据服务关闭失败，不能安全切换版本/);
	assert.doesNotMatch(stderr, /合成异常细节/);
	assert.equal(existsSync(path.join(dataDir, "launcher.lock.json")), false);
});

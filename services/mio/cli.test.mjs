import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { start } from "./server.mjs";

const cli = fileURLToPath(new URL("./cli.mjs", import.meta.url));
test("独立进程按配置启动并恢复项目，未配置运行时仍可读写", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "mio-cli-"));
	const data = join(dir, "data");
	const root = join(dir, "root");
	mkdirSync(data);
	mkdirSync(root);
	const config = join(dir, "config.json");
	const token = randomBytes(32).toString("hex");
	writeFileSync(config, JSON.stringify({ trustedRoots: [root], workspace: true }));
	let child;
	t.after(() => {
		if (child?.exitCode === null) child.kill();
		rmSync(dir, { recursive: true, force: true });
	});
	const launch = async () => {
		child = spawn(process.execPath, [cli, data, config], {
			env: { ...process.env, MIO_TOKEN: token },
			windowsHide: true,
		});
		const [chunk] = await once(child.stdout, "data", { signal: AbortSignal.timeout(15000) });
		const port = chunk.toString().match(/127\.0\.0\.1:(\d+)/)[1];
		return async (method, params, projectId, key) => {
			const headers = { authorization: `Bearer ${token}`, "content-type": "application/json" };
			if (key) headers["idempotency-key"] = key;
			const response = await fetch(`http://127.0.0.1:${port}/v1/rpc`, {
				method: "POST",
				headers,
				body: JSON.stringify({ method, params, projectId }),
			});
			assert.equal(response.status, 200);
			return (await response.json()).result;
		};
	};
	const call = await launch();
	const p = await call(
		"project.create",
		{ name: "项目", botName: "工程", roots: [root], permissions: ["workspace.files.read"] },
		undefined,
		"create",
	);
	assert.equal((await call("service.status", {})).available, false);
	const exit = once(child, "exit");
	child.kill();
	await exit;
	const resumed = await launch();
	assert.equal((await resumed("project.get", {}, p.id)).botId, p.botId);
	assert.equal((await resumed("workspace.roots", {}, p.id)).length, 1);
	const closed = once(child, "exit");
	child.kill();
	await closed;
});
test("拒绝重叠目录并释放启动失败的运行时适配器", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "mio-root-"));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const data = join(dir, "data");
	mkdirSync(data);
	const file = join(data, "test.db");
	const token = randomBytes(32).toString("hex");
	let closed = 0;
	const runtime = {
		close() {
			closed++;
		},
	};
	await assert.rejects(start({ file, token, trustedRoots: [dir], runtime }), { code: "FORBIDDEN" });
	assert.equal(closed, 1);
	const other = join(dir, "root");
	mkdirSync(other);
	const config = join(other, "config.json");
	writeFileSync(config, "{}");
	await assert.rejects(start({ file, token, trustedRoots: [other], protectedPaths: [config], runtime }), {
		code: "FORBIDDEN",
	});
	assert.equal(closed, 2);
});

test("运行时工厂延迟就绪，关闭时释放晚到实例", async () => {
	const { connectRuntime } = await import("./connect.mjs");
	let closed = 0;
	const pending = Promise.withResolvers();
	const runtime = connectRuntime(() => pending.promise, {});
	assert.equal(runtime.status().available, false);
	const done = runtime.close();
	pending.resolve({
		close() {
			closed++;
		},
	});
	await done;
	assert.equal(closed, 1);
});

test("启动拒绝时不创建原生绑定，合法配置在监听后初始化", async (t) => {
	const { existsSync } = await import("node:fs");
	const { createServer } = await import("node:http");
	const { connectRuntime } = await import("./connect.mjs");
	const dir = mkdtempSync(join(tmpdir(), "mio-start-"));
	const data = join(dir, "data");
	const root = join(dir, "root");
	const child = join(root, "nested");
	const bindings = join(child, "bindings.sqlite");
	mkdirSync(data);
	mkdirSync(child, { recursive: true });
	const occupied = createServer();
	occupied.listen(0, "127.0.0.1");
	await once(occupied, "listening");
	t.after(() => {
		occupied.close();
		rmSync(dir, { recursive: true, force: true });
	});
	let attempts = 0;
	const runtimeFactory = () =>
		connectRuntime(() => {
			attempts++;
			writeFileSync(bindings, "isolated");
			return { status: () => ({ available: true }), close() {} };
		}, {});
	const opts = { file: join(data, "mio.sqlite"), token: randomBytes(32).toString("hex"), runtimeFactory };
	for (const paths of [
		{ trustedRoots: [root], protectedPaths: [child] },
		{ trustedRoots: [child], protectedPaths: [root] },
		{ trustedRoots: [root], protectedPaths: [root] },
		{ token: "" },
		{ port: occupied.address().port },
	]) {
		await assert.rejects(start({ ...opts, ...paths }));
		assert.equal(attempts, 0);
		assert.equal(existsSync(bindings), false);
	}
	const server = await start({ ...opts, protectedPaths: [child] });
	try {
		assert.equal(attempts, 1);
		assert.ok(existsSync(bindings));
	} finally {
		await server.close();
	}
});

test("完整启动工厂复用工作现场和回执配置，拒绝重叠与未声明字段", async (t) => {
	const { startConfigured } = await import("./configured.mjs");
	const { existsSync, realpathSync } = await import("node:fs");
	const { createHash } = await import("node:crypto");
	const dir = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-configured-")));
	const previous = process.env.MIO_TOKEN;
	const token = randomBytes(32).toString("hex");
	process.env.MIO_TOKEN = token;
	const config = join(dir, "config.json");
	const data = join(dir, "data");
	const root = join(dir, "root");
	const release = join(dir, "release");
	const delivery = join(dir, "delivery");
	for (const path of [data, root, release, delivery]) mkdirSync(path);
	let service;
	t.after(async () => {
		await service?.close();
		if (previous === undefined) delete process.env.MIO_TOKEN;
		else process.env.MIO_TOKEN = previous;
		rmSync(dir, { recursive: true, force: true });
	});
	const write = (options) => writeFileSync(config, JSON.stringify(options));
	const manifest = JSON.stringify({ version: "v1" });
	writeFileSync(join(release, "v1.manifest.json"), manifest);
	writeFileSync(join(release, "state.json"), JSON.stringify({ current: "v1", previous: null, next: null }));
	const options = {
		workspace: true,
		trustedRoots: [root],
		release: { directory: release, manifests: { v1: createHash("sha256").update(manifest).digest("hex") } },
		delivery: { directory: delivery, projects: [] },
	};
	write({ ...options, trustedRoots: [delivery] });
	await assert.rejects(startConfigured(data, config), { code: "FORBIDDEN" });
	write({ ...options, customModule: "ignored" });
	await assert.rejects(startConfigured(data, config), { code: "INVALID_ARGUMENT" });
	assert.equal(existsSync(join(data, "mio.sqlite")), false);
	write(options);
	service = await startConfigured(data, config);
	const rpc = async (method) => {
		const res = await fetch(`http://127.0.0.1:${service.port}/v1/rpc`, {
			method: "POST",
			headers: { authorization: `Bearer ${token}`, "content-type": "application/json" },
			body: JSON.stringify({ method, params: {} }),
		});
		assert.equal(res.status, 200);
		return (await res.json()).result;
	};
	assert.equal((await rpc("service.status")).workspace, true);
	assert.equal((await rpc("release.status")).current, "v1");
});

test("桌面托管默认开启工作现场，运行时和额外保护目录只取启动器输入", async (t) => {
	const { startConfigured } = await import("./configured.mjs");
	const base = mkdtempSync(join(tmpdir(), "mio-configured-desktop-"));
	const data = join(base, "service");
	const root = join(base, "project");
	const config = join(base, "setup.json");
	mkdirSync(data);
	mkdirSync(root);
	const previous = process.env.MIO_TOKEN;
	const token = randomBytes(32).toString("hex");
	process.env.MIO_TOKEN = token;
	let service;
	t.after(async () => {
		await service?.close();
		if (previous === undefined) delete process.env.MIO_TOKEN;
		else process.env.MIO_TOKEN = previous;
		rmSync(base, { recursive: true, force: true });
	});
	await assert.rejects(startConfigured(data, undefined, { runtime: {} }), { code: "FORBIDDEN" });
	writeFileSync(config, JSON.stringify({ trustedRoots: [root] }));
	const options = { desktopManaged: true, runtime: { dir: join(base, "not-created-yet") } };
	await assert.rejects(
		startConfigured(data, config, { ...options, protectedPaths: [join(root, "still-absent")] }),
		{
			code: "FORBIDDEN",
		},
	);
	service = await startConfigured(data, config, options);
	const rpc = async (method) => {
		const response = await fetch(`http://127.0.0.1:${service.port}/v1/rpc`, {
			method: "POST",
			headers: { authorization: `Bearer ${token}`, "content-type": "application/json" },
			body: JSON.stringify({ method, params: {} }),
		});
		return response.json();
	};
	assert.equal((await rpc("service.status")).result.workspace, true);
	assert.equal((await rpc("service.status")).result.available, false);
	assert.equal((await rpc("project.pickRoot")).error.code, "UNAVAILABLE");
});

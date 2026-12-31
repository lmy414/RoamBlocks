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

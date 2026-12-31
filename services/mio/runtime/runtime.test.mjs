import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync, realpathSync, symlinkSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { createServer } from "node:net";
import { once } from "node:events";
import { randomUUID } from "node:crypto";
import { setTimeout as wait } from "node:timers/promises";
import { launch } from "../../../plugins/roamblocks-bridge/launch.ts";
import { createRuntime, validateAttachments, attachmentLimits } from "./index.mjs";
import { loadPi } from "./pi.mjs";
import { projectFile } from "../../../plugins/roamblocks-bridge/files.ts";

test("未配置原生运行时仍可查询和关闭", async () => {
	await assert.rejects(loadPi(), /Pi 包根/);
	const runtime = await createRuntime();
	assert.equal(runtime.status().available, false);
	assert.deepEqual(runtime.models(), []);
	assert.equal(runtime.validateAttachments, validateAttachments);
	await assert.rejects(runtime.run({}, {}), { code: "UNAVAILABLE", beforeSubmit: true });
	await assert.rejects(
		runtime.recover({}, {}),
		(error) => error.code === "UNAVAILABLE" && !error.beforeSubmit,
	);
	await runtime.close();
	await runtime.close();
});

test("附件在上传前校验编码和原生提及预算", () => {
	const file = { name: "测试.txt", mime: "text/plain", data: "YWJj" };
	validateAttachments([file]);
	assert.ok(attachmentLimits.mimeTypes.includes(file.mime));
	assert.equal(JSON.parse(JSON.stringify(attachmentLimits)).maxItems, 20);
	for (const bad of [
		{ name: "../ab" },
		{ mime: "application/pdf" },
		{ data: "%%" },
		{ data: "AA==" },
		{ data: "/w==" },
	])
		assert.throws(() => validateAttachments([{ ...file, ...bad }]), {
			code: "INVALID_ARGUMENT",
			beforeSubmit: true,
		});
	assert.throws(
		() =>
			validateAttachments([
				{ ...file, data: Buffer.alloc(attachmentLimits.maxBytesPerItem + 1).toString("base64") },
			]),
		{
			code: "LIMIT",
		},
	);
	assert.throws(() => validateAttachments(Array(attachmentLimits.maxItems + 1).fill(file)), {
		code: "LIMIT",
		beforeSubmit: true,
	});
});

test("项目工具仅暴露授权路径，读写权限独立", (t) => {
	const base = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-project-file-")));
	t.after(() => rmSync(base, { recursive: true, force: true }));
	const folder = join(base, "folder");
	mkdirSync(folder);
	writeFileSync(join(folder, "safe.md"), "before");
	writeFileSync(join(folder, "other.md"), "private");
	symlinkSync(folder, join(base, "link"), process.platform === "win32" ? "junction" : "dir");
	const changed = new Set();
	const act = (op, path, write = false, paths = ["folder/safe.md"]) =>
		projectFile(base, paths, write, { op, path, before: "before", after: "after" }, changed);
	assert.equal(act("list", ""), "folder/");
	assert.equal(act("list", "folder"), "safe.md");
	assert.equal(act("read", "folder/safe.md"), "before");
	assert.throws(() => act("read", "folder/other.md"));
	assert.throws(() => act("replace", "folder/safe.md"));
	assert.throws(() => act("read", "link/safe.md", false, ["link/safe.md"]));
	assert.throws(() => act("list", "", false, []));
	act("replace", "folder/safe.md", true);
	assert.deepEqual([...changed], ["folder/safe.md"]);
});

test("托管进程只在显式配置下启动，关闭后释放监听", { timeout: 30000 }, async (t) => {
	const base = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-managed-")));
	const directory = join(base, "data");
	const config = join(base, "config.json");
	mkdirSync(directory);
	const server = createServer();
	server.listen(0, "127.0.0.1");
	await once(server, "listening");
	const { port } = server.address();
	server.close();
	await once(server, "close");
	writeFileSync(config, JSON.stringify({ port, runtime: {} }));
	const prior = { MIO_BRIDGE_START: process.env.MIO_BRIDGE_START, MIO_TOKEN: process.env.MIO_TOKEN };
	process.env.MIO_BRIDGE_START = JSON.stringify({
		entry: join(import.meta.dirname, "managed.mjs"),
		directory,
		config,
	});
	const token = randomUUID() + randomUUID();
	process.env.MIO_TOKEN = token;
	let stop;
	t.after(async () => {
		await stop?.();
		for (const [key, value] of Object.entries(prior)) {
			if (value === undefined) delete process.env[key];
			else process.env[key] = value;
		}
		rmSync(base, { recursive: true, force: true, maxRetries: 5 });
	});
	writeFileSync(config, JSON.stringify({ port: 0 }));
	await assert.rejects(launch(), /固定端口/);
	writeFileSync(config, JSON.stringify({ port, runtime: {}, unknown: true }));
	await assert.rejects(launch(), /未就绪/);
	writeFileSync(config, JSON.stringify({ port, runtime: {} }));
	stop = await launch();
	const get = () =>
		fetch("http://127.0.0.1:" + port + "/v1/rpc", {
			method: "POST",
			headers: { "content-type": "application/json", authorization: "Bearer " + token },
			body: JSON.stringify({ method: "service.status", params: {} }),
			signal: AbortSignal.timeout(2000),
		});
	let response;
	for (let i = 0; i < 100 && !response; i++) {
		response = await get().catch(() => undefined);
		if (!response) await wait(100);
	}
	assert.equal((await response.json()).result.available, false);
	await stop();
	await assert.rejects(get());
});

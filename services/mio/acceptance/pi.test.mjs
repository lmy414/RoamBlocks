import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomBytes, randomUUID } from "node:crypto";
import { once } from "node:events";
import {
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { join, resolve } from "node:path";
import test from "node:test";
import { setTimeout as wait } from "node:timers/promises";
import { fileURLToPath, pathToFileURL } from "node:url";
import { git } from "../../../plugins/roamblocks-bunny/worktree.ts";

const WebSocket = createRequire(import.meta.url)("ws");
const root = resolve(import.meta.dirname, "../../..");
const hasPi = !!process.env.MIO_TEST_PI && existsSync(new URL("../runtime/index.mjs", import.meta.url));
async function localModel(t) {
	const calls = [];
	const server = createServer(async (req, res) => {
		let body = "";
		for await (const chunk of req) body += chunk;
		const input = JSON.parse(body);
		const prompt = JSON.stringify(input.messages.findLast((m) => m.role === "user")?.content);
		const review = prompt.includes("独立审查。");
		const second = review ? calls.some((c) => c.review) : prompt.includes("请补回归");
		const tool = input.messages.at(-1).role === "tool";
		const write = prompt.includes("修复样例") && !review && !tool;
		calls.push({ review, second, write, progress: prompt.includes("任务") });
		res.writeHead(200, { "content-type": "text/event-stream" });
		function send(delta, reason = null) {
			const value = {
				id: `local-${calls.length}`,
				object: "chat.completion.chunk",
				created: 1,
				model: input.model,
				choices: [{ index: 0, delta, finish_reason: reason }],
				usage: { prompt_tokens: 8, completion_tokens: 4, total_tokens: 12 },
			};
			res.write(`data: ${JSON.stringify(value)}\n\n`);
		}
		if (write) {
			const args = {
				path: "sample.md",
				before: second ? "after" : "before",
				after: second ? "fixed" : "after",
			};
			send({
				role: "assistant",
				tool_calls: [
					{
						index: 0,
						id: `call_${calls.length}`,
						type: "function",
						function: { name: "mio_replace", arguments: JSON.stringify(args) },
					},
				],
			});
			send({}, "tool_calls");
		} else {
			send({
				role: "assistant",
				content: review ? (second ? "pass\n已验证" : "revise\n请补回归") : "本机回复",
			});
			send({}, "stop");
		}
		res.end("data: [DONE]\n\n");
	});
	server.listen(0, "127.0.0.1");
	await once(server, "listening");
	t.after(() => {
		server.closeAllConnections();
		server.close();
	});
	return { calls, baseUrl: `http://127.0.0.1:${server.address().port}/v1` };
}
test("原生 Pi 经独立服务接续、隔离执行、独立审查和返工", { skip: !hasPi, timeout: 150000 }, async (t) => {
	const piRoot = realpathSync.native(process.env.MIO_TEST_PI);
	const { loadPi } = await import("../runtime/pi.mjs");
	const { api } = await loadPi(piRoot);
	const testing = await import(pathToFileURL(join(piRoot, "dist/src/api/v1/testing.js")));
	const base = realpathSync.native(mkdtempSync(join(homedir(), "mio-acceptance-pi-")));
	const dataDir = join(base, "pi");
	const dir = join(base, "runtime");
	const folder = join(base, "project");
	const data = join(base, "mio");
	for (const path of [dataDir, dir, folder, data]) mkdirSync(path);
	const key = randomUUID() + randomUUID();
	const token = randomBytes(32).toString("hex");
	const old = process.env.MIO_BRIDGE_KEY;
	process.env.MIO_BRIDGE_KEY = key;
	let pi, child;
	const stop = async () => {
		if (child?.exitCode === null) {
			const done = once(child, "exit");
			child.kill();
			await done;
		}
	};
	t.after(async () => {
		await stop();
		if (pi) await pi.close(api.BACKGROUND_CONTEXT);
		if (old === undefined) delete process.env.MIO_BRIDGE_KEY;
		else process.env.MIO_BRIDGE_KEY = old;
		rmSync(base, { recursive: true, force: true, maxRetries: 5 });
	});
	const { baseUrl, calls } = await localModel(t);
	const model = {
		id: "local",
		name: "local",
		api: "openai-completions",
		baseUrl,
		reasoning: false,
		input: ["text"],
		cost: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0 },
		contextWindow: 32000,
		maxTokens: 4000,
	};
	writeFileSync(
		join(dataDir, "models.json"),
		JSON.stringify({
			providers: {
				Local: { name: "Local", baseUrl, api: model.api, apiKey: "dummy-local", models: [model] },
			},
		}),
	);
	mkdirSync(join(dataDir, "plugins"));
	symlinkSync(
		join(root, "plugins/roamblocks-bridge"),
		join(dataDir, "plugins", "roamblocks-bridge"),
		process.platform === "win32" ? "junction" : "dir",
	);
	const context = api.withAbortSignal(t.signal, api.BACKGROUND_CONTEXT);
	pi = await testing.testServer({ dataDir, leaveOut: ["ssh"], idleMs: 30000 }, context);
	const owner = await testing.owner(pi, context);
	const config = { trustedRoots: [folder] };
	const configPath = join(base, "config.json");
	let address;
	async function start() {
		writeFileSync(configPath, JSON.stringify(config));
		child = spawn(
			process.execPath,
			[fileURLToPath(new URL("../cli.mjs", import.meta.url)), data, configPath],
			{ env: { ...process.env, MIO_TOKEN: token, MIO_PI_TOKEN: pi.token(owner) }, windowsHide: true },
		);
		const [line] = await once(child.stdout, "data", { signal: AbortSignal.timeout(20000) });
		address = `http://${line.toString().match(/127\.0\.0\.1:\d+/)[0]}/v1/rpc`;
	}
	async function call(method, params = {}, projectId, write = false) {
		const headers = { authorization: `Bearer ${token}`, "content-type": "application/json" };
		if (write) headers["idempotency-key"] = randomUUID();
		const response = await fetch(address, {
			method: "POST",
			headers,
			body: JSON.stringify({ method, params, projectId }),
		});
		const { result, error } = await response.json();
		assert.equal(error, undefined, method);
		return result;
	}
	async function until(read, accept) {
		const deadline = Date.now() + 45000;
		while (Date.now() < deadline) {
			const value = await read();
			if (["rework", "uncertain", "hold"].includes(value.state))
				assert.fail(`原生请求待核实 ${value.reason}`);
			if (accept(value)) return value;
			await wait(80);
		}
		assert.fail(`原生服务等待超时，调用次数 ${calls.length}`);
	}
	await git(folder, "init", "-qb", "main");
	writeFileSync(join(folder, "sample.md"), "before\n");
	writeFileSync(join(folder, "other.md"), "protected\n");
	await git(folder, "add", ".");
	await git(folder, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base");
	await start();
	const p = await call(
		"project.create",
		{
			name: "隔离",
			botName: "工程",
			roots: [folder],
			permissions: ["execute", "review", "write"],
			loops: { development: true, collection: false, improvement: true },
			reviewMode: "automatic",
			maxReworks: 1,
		},
		undefined,
		true,
	);
	await stop();
	config.runtime = {
		piRoot,
		origin: `http://127.0.0.1:${pi.port}`,
		owner: owner.person,
		dir,
		dataDir,
		projects: { [p.id]: { root: folder, paths: ["sample.md"], write: true } },
	};
	await start();
	await until(
		() => call("service.status"),
		(v) => v.available,
	);
	const send = async (text) => {
		const m = await call("message.send", { sessionId: "main", text }, undefined, true);
		return until(
			() => call("message.get", { sessionId: "main", id: m.id }),
			(v) => v.state === "completed",
		);
	};
	await send("你好");
	const cursor = (await call("service.status")).cursor;
	const socket = new WebSocket(address.replace("http:", "ws:").replace("/v1/rpc", "/v1/events"), {
		headers: { authorization: `Bearer ${token}` },
	});
	t.after(() => socket.terminate());
	await once(socket, "open");
	const events = [];
	socket.on("message", (raw) => events.push(JSON.parse(raw)));
	socket.send(JSON.stringify({ after: cursor }));
	const task = await call(
		"task.assign",
		{ originId: "main", title: "修复", text: "修复样例", criteria: "复测通过", write: true },
		p.id,
		true,
	);
	const result = await until(
		() => call("task.get", { id: task.id }, p.id),
		(v) => v.state === "acceptance",
	);
	assert.equal(result.round, 2);
	assert.equal(result.verdict, "pass");
	assert.equal(readFileSync(join(result.tree, "sample.md"), "utf8").trim(), "fixed");
	assert.equal(readFileSync(join(result.tree, "other.md"), "utf8").trim(), "protected");
	assert.equal(readFileSync(join(folder, "sample.md"), "utf8").trim(), "before");
	assert.equal((await git(result.tree, "rev-parse", "HEAD")).trim(), result.head);
	const history = (await call("task.steps", { id: task.id }, p.id)).items;
	const reviews = history.filter((s) => s.verdict && s.sessionId !== task.sessionId);
	assert.equal(new Set(reviews.map((s) => s.sessionId)).size, 2);
	const executor = await call("session.get", { sessionId: task.sessionId }, p.id);
	assert.ok(executor.nativeSessionId);
	const reviewIds = await Promise.all(
		reviews.map((s) => call("session.get", { sessionId: s.sessionId }, p.id)),
	);
	assert.equal(new Set([executor, ...reviewIds].map((s) => s.nativeSessionId)).size, 3);
	assert.equal(history.filter((s) => s.verdict === "revise").length, 1);
	assert.equal(calls.filter((c) => c.write).length, 2);
	assert.equal(calls.filter((c) => c.review).length, 2);
	await send("任务进度如何");
	const progress = await call("task.progress", { sessionId: "main", taskId: task.id });
	assert.equal(progress.state, "acceptance");
	await until(
		() => events.some((frame) => frame.event?.type === "task.changed" && frame.event.data.id === task.id),
		Boolean,
	);
	assert.equal(events[0].ready, true);
	socket.close();
	await stop();
	await start();
	await until(
		() => call("service.status"),
		(v) => v.available,
	);
	assert.equal((await call("task.get", { id: task.id }, p.id)).head, result.head);
});

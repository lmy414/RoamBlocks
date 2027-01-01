import { test } from "node:test";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { setTimeout as wait } from "node:timers/promises";
import { createServer } from "node:http";
import { once } from "node:events";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, realpathSync, symlinkSync } from "node:fs";
import { join, resolve } from "node:path";
import { homedir } from "node:os";
import { randomUUID } from "node:crypto";
import { pathToFileURL } from "node:url";
import assert from "node:assert/strict";
import { loadPi } from "./pi.mjs";
import { createRuntime } from "./index.mjs";
import { git } from "../../../plugins/roamblocks-bunny/worktree.ts";
import { readFileSync } from "node:fs";

const piRoot = process.env.MIO_TEST_PI && realpathSync.native(process.env.MIO_TEST_PI);
const root = resolve(import.meta.dirname, "../../..");
async function setup(t) {
	const base = realpathSync.native(mkdtempSync(join(homedir(), "mio-runtime-")));
	const dataDir = join(base, "pi");
	const dir = join(base, "runtime");
	const folder = join(base, "project");
	for (const path of [dataDir, dir, folder]) mkdirSync(path);
	const calls = [];
	const api = await loadPi(piRoot);
	const testing = await import(pathToFileURL(join(piRoot, "dist/src/api/v1/testing.js")).href);
	const server = createServer(async (req, res) => {
		let raw = "";
		for await (const buf of req) raw += buf;
		const payload = JSON.parse(raw);
		calls.push(payload);
		const chunk = (delta, reason = null) =>
			res.write(
				"data: " +
					JSON.stringify({
						id: "local-" + calls.length,
						object: "chat.completion.chunk",
						created: 1,
						model: payload.model,
						choices: [{ index: 0, delta, finish_reason: reason }],
						usage: { prompt_tokens: 8, completion_tokens: 4, total_tokens: 12 },
					}) +
					"\n\n",
			);
		res.writeHead(200, { "content-type": "text/event-stream" });
		const msg = payload.messages.findLast((m) => m.role === "user");
		const input = JSON.stringify(msg?.content);
		if (input.includes("取消样例")) {
			chunk({ role: "assistant", content: "等待取消" });
			return;
		}
		if (input.includes("执行样例") && payload.messages.at(-1).role !== "tool") {
			const before = input.includes("第二轮") ? "after" : "before";
			const after = before === "before" ? "after" : "fixed";
			chunk({
				role: "assistant",
				tool_calls: [
					{
						index: 0,
						id: "call_" + calls.length,
						type: "function",
						function: {
							name: "mio_replace",
							arguments: JSON.stringify({ path: "sample.md", before, after }),
						},
					},
				],
			});
			chunk({}, "tool_calls");
			res.end("data: [DONE]\n\n");
			return;
		}
		if (input.includes("审查样例")) {
			chunk({ role: "assistant", content: "revise\n请补充一处修订" });
			chunk({}, "stop");
			res.end("data: [DONE]\n\n");
			return;
		}
		chunk({ role: "assistant", content: "本机" });
		chunk({ content: "回复" });
		chunk({}, "stop");
		res.end("data: [DONE]\n\n");
	});
	server.listen(0, "127.0.0.1");
	await once(server, "listening");
	const baseUrl = "http://127.0.0.1:" + server.address().port + "/v1";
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
	const key = randomUUID() + randomUUID();
	const prior = process.env.MIO_BRIDGE_KEY;
	const models = process.env.MIO_NATIVE_MODELS;
	delete process.env.MIO_NATIVE_MODELS;
	process.env.MIO_BRIDGE_KEY = key;
	let pi, live;
	t.after(async () => {
		await live?.close();
		if (prior === undefined) delete process.env.MIO_BRIDGE_KEY;
		else process.env.MIO_BRIDGE_KEY = prior;
		if (models !== undefined) process.env.MIO_NATIVE_MODELS = models;
		if (pi) await pi.close(api.api.BACKGROUND_CONTEXT);
		server.closeAllConnections();
		server.close();
		rmSync(base, { recursive: true, force: true, maxRetries: 5 });
	});
	const context = api.api.withAbortSignal(t.signal, api.api.BACKGROUND_CONTEXT);
	mkdirSync(join(dataDir, "plugins"));
	symlinkSync(
		join(root, "plugins/roamblocks-bridge"),
		join(dataDir, "plugins", "roamblocks-bridge"),
		process.platform === "win32" ? "junction" : "dir",
	);
	pi = await testing.testServer({ dataDir, leaveOut: ["ssh"], idleMs: 30000 }, context);
	const owner = await testing.owner(pi, context);
	const options = {
		piRoot,
		origin: "http://127.0.0.1:" + pi.port,
		owner: owner.person,
		token: pi.token(owner),
		key,
		dir,
		projects: { a: { root: folder, paths: ["sample.md"], write: true } },
	};
	live = await createRuntime(options);
	return {
		options,
		folder,
		calls,
		pi,
		testing,
		context,
		live,
		base,
		async replace(overrides) {
			await live.close();
			live = await createRuntime({ ...options, ...overrides });
			return live;
		},
		async restart() {
			await live.close();
			pi = await pi.restart(context);
			options.origin = "http://127.0.0.1:" + pi.port;
			options.token = pi.token(await testing.owner(pi, context));
			live = await createRuntime(options);
			return live;
		},
	};
}

function job(overrides = {}) {
	const id = randomUUID();
	return {
		id,
		requestId: id,
		sessionId: randomUUID(),
		nativeSessionId: null,
		kind: "chat",
		role: "private",
		round: 0,
		taskId: null,
		projectId: null,
		botId: null,
		text: "你好",
		attachments: [],
		history: [],
		memories: [],
		model: null,
		grant: { roots: [], permissions: [], write: false },
		...overrides,
	};
}
function context(t, job, events = []) {
	return {
		signal: t.signal,
		emit(event) {
			events.push(event);
			if (event.type === "bound") job.nativeSessionId = event.nativeSessionId;
		},
	};
}
test("实测 Pi 连接、私有会话、模型和原生回执", { skip: !piRoot, timeout: 120000 }, async (t) => {
	const { options, calls, live, restart } = await setup(t);
	assert.ok(live.status().available);
	assert.equal(live.models()[0].model, "local");
	assert.deepEqual(live.models()[0].thinking, ["off"]);
	const denied = job({ model: { ...live.models()[0], thinking: "max" } });
	await assert.rejects(live.run(denied, context(t, denied)), { code: "UNAVAILABLE", beforeSubmit: true });
	assert.equal(calls.length, 0);
	const task = job();
	const events = [];
	let original;
	await assert.rejects(
		live.run(task, {
			signal: t.signal,
			emit(event) {
				original = event.nativeSessionId;
				throw Error("绑定中断");
			},
		}),
		{ beforeSubmit: true },
	);
	assert.equal(calls.length, 0);
	await assert.rejects(live.run({ ...task, role: "main" }, context(t, task)), { beforeSubmit: true });
	const reply = await live.run(task, context(t, task, events));
	assert.equal(task.nativeSessionId, original);
	assert.equal(reply.text, "本机回复");
	assert.equal(calls.length, 1);
	assert.equal(events[0].type, "bound");
	assert.equal(
		events
			.filter((event) => event.type === "delta")
			.map((event) => event.text)
			.join(""),
		reply.text,
	);
	assert.equal(events.find((event) => event.type === "usage")?.input, 8);
	const resumed = await restart();
	assert.ok(resumed.status().available);
	const result = await resumed.recover({ ...task, text: "" }, context(t, task));
	assert.equal(result.text, reply.text);
	assert.equal(calls.length, 1);
	await assert.rejects(resumed.run(task, context(t, task)), { code: "CONFLICT" });
});

test(
	"实际工作树、授权文件、原生工具、独立审查与同会话返工",
	{ skip: !piRoot, timeout: 120000 },
	async (t) => {
		const { live, folder, calls } = await setup(t);
		await git(folder, "init", "-qb", "main");
		writeFileSync(join(folder, "sample.md"), "before\n");
		writeFileSync(join(folder, "other.md"), "protected\n");
		await git(folder, "add", ".");
		await git(
			folder,
			"-c",
			"user.name=Test",
			"-c",
			"user.email=test@example.invalid",
			"commit",
			"-qm",
			"base",
		);
		const grant = { roots: [folder], permissions: ["execute", "write"], write: true };
		const task = job({
			role: "executor",
			kind: "execute",
			projectId: "a",
			botId: "bot",
			taskId: "task",
			round: 1,
			grant,
			text: "执行样例",
		});
		const events = [];
		const result = await live.run(task, context(t, task, events));
		const { tree, branch } = events[0];
		assert.ok(result.head && result.evidence.includes(result.head));
		assert.equal(readFileSync(join(tree, "sample.md"), "utf8").trim(), "after");
		assert.equal(readFileSync(join(folder, "sample.md"), "utf8").trim(), "before");
		assert.equal((await git(tree, "rev-parse", "HEAD")).trim(), result.head);
		assert.ok(calls[0].tools.some((tool) => tool.function.name === "mio_replace"));
		assert.equal(events.filter((e) => e.type === "usage").length, 2);
		const review = job({
			role: "reviewer",
			kind: "review",
			projectId: "a",
			botId: "bot",
			taskId: "task",
			round: 1,
			reviewerSessionId: "reviewer",
			grant: { roots: [folder], permissions: ["review"], write: false },
			tree,
			branch,
			head: result.head,
			text: "审查样例",
			previous: result.text,
			evidence: result.evidence,
		});
		const verdict = await live.run(review, context(t, review));
		const recover = {
			...task,
			tree,
			branch,
			text: "",
			grant: { roots: [folder], permissions: [], write: false },
		};
		assert.equal((await live.recover(recover, context(t, task))).head, result.head);
		await assert.rejects(live.recover({ ...recover, branch: "foreign" }, context(t, task)), {
			code: "CONFLICT",
		});
		assert.equal(verdict.verdict, "revise");
		assert.equal(verdict.head, result.head);
		assert.notEqual(review.nativeSessionId, task.nativeSessionId);
		assert.ok(calls.at(-1).tools.every((tool) => tool.function.name !== "mio_replace"));
		const next = job({
			...task,
			round: 2,
			tree,
			branch,
			head: result.head,
			text: "执行样例第二轮",
			previous: verdict.text,
		});
		next.id = next.requestId = randomUUID();
		const revised = await live.run(next, context(t, next));
		assert.equal(next.nativeSessionId, task.nativeSessionId);
		assert.notEqual(revised.head, result.head);
		assert.equal(readFileSync(join(tree, "sample.md"), "utf8").trim(), "fixed");
		assert.equal(readFileSync(join(tree, "other.md"), "utf8").trim(), "protected");
		writeFileSync(join(tree, "other.md"), "dirty");
		const dirty = job({ ...next, round: 3, head: revised.head });
		dirty.id = dirty.requestId = randomUUID();
		await assert.rejects(live.run(dirty, context(t, dirty)), { code: "CONFLICT" });
	},
);

async function waitUntil(fn, ms = 30000) {
	const end = Date.now() + ms;
	while (Date.now() < end) {
		const result = await fn();
		if (result) return result;
		await wait(150);
	}
	assert.fail("隔离运行超时");
}

test("附件、真实取消、授权拒绝与重复停止", { skip: !piRoot, timeout: 120000 }, async (t) => {
	const { live, calls } = await setup(t);
	const file = {
		id: "file",
		name: "sample.txt",
		mime: "text/plain",
		data: Buffer.from("附件核验数据").toString("base64"),
	};
	const chat = job({ attachments: [file] });
	await assert.rejects(
		live.run(job({ attachments: [{ ...file, mime: "application/pdf" }] }), context(t, chat)),
		{ code: "INVALID_ARGUMENT" },
	);
	const failed = t.mock.method(globalThis, "fetch", async () => new Response(null, { status: 503 }));
	await assert.rejects(live.run(chat, context(t, chat)), { code: "UNAVAILABLE", beforeSubmit: true });
	failed.mock.restore();
	assert.equal(calls.length, 0);
	const original = chat.nativeSessionId;
	await live.run(chat, context(t, chat));
	assert.equal(chat.nativeSessionId, original);
	assert.ok(JSON.stringify(calls[0].messages).includes("附件核验数据"));
	assert.ok(!calls[0].tools?.length);
	const follow = job({ ...chat, attachments: [], progress: [{ taskId: "progress-only", state: "queued" }] });
	follow.id = follow.requestId = randomUUID();
	await live.run(follow, context(t, follow));
	assert.ok(JSON.stringify(calls[1].messages).includes("progress-only"));
	assert.ok(!calls[1].tools?.length);
	const invalid = job({ nativeSessionId: chat.nativeSessionId });
	await assert.rejects(live.run(invalid, context(t, invalid)), { code: "FORBIDDEN" });
	const task = job({ text: "取消样例" });
	const cancel = new AbortController();
	const promise = live.run(task, { ...context(t, task), signal: cancel.signal });
	const check = assert.rejects(promise, { code: "CANCELLED" });
	await waitUntil(() => calls.length === 3);
	cancel.abort();
	await check;
	assert.equal(await live.recover({ ...task, text: "" }, context(t, task)), null);
	assert.equal(calls.length, 3);
});

test("CLI 离线启动、积压接续与只提交一次", { skip: !piRoot, timeout: 120000 }, async (t) => {
	const { options, base, calls, live } = await setup(t);
	await live.close();
	const data = join(base, "service");
	mkdirSync(data);
	const key = randomBytes(32).toString("hex");
	const config = join(base, "config.json");
	const { token, key: bridgeKey, dir, ...rest } = options;
	writeFileSync(config, JSON.stringify({ runtime: { ...rest, directory: dir } }));
	process.env.MIO_BRIDGE_KEY = randomUUID() + randomUUID();
	const child = spawn(process.execPath, [join(root, "services/mio/cli.mjs"), data, config], {
		windowsHide: true,
		env: {
			SystemRoot: process.env.SystemRoot,
			PATH: process.env.PATH,
			NODE_PATH: process.env.NODE_PATH,
			MIO_TOKEN: key,
			MIO_PI_TOKEN: token,
			MIO_BRIDGE_KEY: bridgeKey,
		},
	});
	const stopped = once(child, "exit", { signal: AbortSignal.timeout(90000) });
	t.after(async () => {
		if (child.exitCode === null) child.kill();
		await stopped;
	});
	child.stderr.resume();
	const [output] = await once(child.stdout, "data", { signal: AbortSignal.timeout(20000) });
	const port = output.toString().match(/127\.0\.0\.1:(\d+)/)[1];
	const call = async (method, params = {}) => {
		const headers = { authorization: "Bearer " + key, "content-type": "application/json" };
		if (method === "message.send") headers["idempotency-key"] = randomUUID();
		const response = await fetch("http://127.0.0.1:" + port + "/v1/rpc", {
			method: "POST",
			headers,
			signal: AbortSignal.timeout(5000),
			body: JSON.stringify({ method, params }),
		});
		const body = await response.json();
		assert.equal(body.error, undefined, method);
		return body.result;
	};
	assert.equal((await call("service.status")).available, false);
	const message = await call("message.send", { sessionId: "main", text: "离线消息" });
	assert.equal(message.state, "queued");
	process.env.MIO_BRIDGE_KEY = bridgeKey;
	await waitUntil(async () => (await call("service.status")).available);
	const get = () => call("message.get", { id: message.id, sessionId: "main" });
	await waitUntil(async () => (await get()).state === "completed");
	assert.equal(calls.length, 1);
	child.kill();
	await stopped;
});

test("桌面动态项目无需配置项目编号，原生聊天和逐单写入仍隔离", { skip: !piRoot, timeout: 120000 }, async (t) => {
	const { replace, folder, calls } = await setup(t);
	let roots = [];
	const runtime = await replace({
		projects: {},
		desktopScope(id) {
			assert.equal(id, "from-mio");
			return roots;
		},
	});
	assert.ok(runtime.status().available);
	const chat = job({ projectId: "from-mio", botId: "desktop-bot", role: "main" });
	assert.equal((await runtime.run(chat, context(t, chat))).text, "本机回复");
	await git(folder, "init", "-qb", "prototype");
	writeFileSync(join(folder, "sample.md"), "before\n");
	await git(folder, "add", "sample.md");
	await git(folder, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base");
	roots = [folder];
	chat.id = chat.requestId = randomUUID();
	assert.equal((await runtime.run(chat, context(t, chat))).text, "本机回复");
	const execute = job({ ...chat, id: randomUUID(), requestId: randomUUID(), sessionId: randomUUID(), nativeSessionId: null,
		role: "executor", kind: "execute", taskId: "task", round: 1, text: "执行样例",
		grant: { roots, permissions: ["execute", "write"], write: true },
	});
	await assert.rejects(runtime.run(execute, context(t, execute)), { code: "FORBIDDEN", beforeSubmit: true });
	execute.grant.paths = ["sample.md"];
	const events = [];
	const reply = await runtime.run(execute, context(t, execute, events));
	const { branch, tree } = events[0];
	assert.ok(reply.head);
	assert.equal(readFileSync(join(folder, "sample.md"), "utf8"), "before\n");
	assert.equal(readFileSync(join(tree, "sample.md"), "utf8"), "after\n");
	const review = job({ ...execute, id: randomUUID(), requestId: randomUUID(), sessionId: randomUUID(), nativeSessionId: null,
		kind: "review", role: "reviewer", reviewerSessionId: "reviewer", branch, tree, head: reply.head, text: "审查样例",
		grant: { roots, permissions: ["review"], write: false, paths: ["sample.md"] },
	});
	const verdict = await runtime.run(review, context(t, review));
	assert.equal(verdict.verdict, "revise");
	assert.notEqual(review.nativeSessionId, execute.nativeSessionId);
	assert.ok(calls.at(-1).tools.every((tool) => tool.function.name !== "mio_replace"));
});

import { test } from "node:test";
import { createServer } from "node:http";
import { once } from "node:events";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, realpathSync, symlinkSync } from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";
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
	const base = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-runtime-")));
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
	process.env.MIO_BRIDGE_KEY = key;
	let pi, live;
	t.after(async () => {
		await live?.close();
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
	return { options, folder, calls, pi, testing, context, live };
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
	const { options, calls, live } = await setup(t);
	assert.ok(live.status().available);
	assert.equal(live.models()[0].model, "local");
	const task = job();
	const events = [];
	const reply = await live.run(task, context(t, task, events));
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
	const result = await live.recover({ ...task, text: "" }, context(t, task));
	assert.equal(result.text, reply.text);
	assert.equal(calls.length, 1);
	await assert.rejects(live.run(task, context(t, task)), { code: "CONFLICT" });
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

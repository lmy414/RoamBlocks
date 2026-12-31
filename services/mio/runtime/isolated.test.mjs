import { test } from "node:test";
import { createServer } from "node:http";
import { once } from "node:events";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, realpathSync, symlinkSync } from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { randomUUID } from "node:crypto";
import { pathToFileURL } from "node:url";
import assert from "node:assert/strict";
import { connect, loadPi } from "./pi.mjs";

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
	let pi;
	t.after(async () => {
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
		projects: { a: { root: folder, paths: ["sample.md"] } },
	};
	return { options, folder, calls, pi, testing, context };
}

test("实测 Pi 连接、私有会话、模型和原生回执", { skip: !piRoot, timeout: 120000 }, async (t) => {
	const { options, folder, calls } = await setup(t);
	const live = await connect(options);
	t.after(() => live.close());
	const { provider, model } = live.probe.offers.find((item) => item.model === "local");
	const choice = { provider, model, thinking: "off" };
	const identity = await live.invoke("create", { folder, model: choice }, t.signal);
	const id = identity.session;
	const requestId = randomUUID();
	const request = "sessions:" + options.owner + ":" + requestId;
	const body = { ...identity, folder, model: choice, request, paths: [], write: false };
	await live.invoke("arm", body, t.signal);
	await live.submit(id, requestId, "你好", [], t.signal);
	let receipt;
	for (let i = 0; i < 100; i++) {
		receipt = await live.invoke("read", body, t.signal);
		if (receipt?.status === "done" || receipt?.status === "unanswered") break;
		await new Promise((done) => setTimeout(done, 80));
	}
	assert.equal(receipt?.text, "本机回复");
	assert.equal(calls.length, 1);
	await live.invoke("release", body, t.signal);
});

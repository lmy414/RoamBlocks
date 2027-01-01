import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import {
	cpSync,
	existsSync,
	linkSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { setTimeout as delay } from "node:timers/promises";
import test from "node:test";
import { createRuntime, defaultLocalModel } from "../services/mio/runtime/index.mjs";
import { canonicalPath, localPath, piModelsFile, readBoundField } from "./mio-pi-models.mjs";

const exampleKey = "dummy-local-fixture";
const shape = (baseUrl, models = ["a-first", "z-preferred"]) => ({
	providers: {
		Local: {
			api: "openai-completions",
			baseUrl,
			apiKey: exampleKey,
			authHeader: true,
			headers: { "x-mio-test": "fixture#header" },
			models: models.map((id) => ({
				id,
				name: id,
				reasoning: false,
				input: ["text"],
				cost: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0 },
				contextWindow: 32000,
				maxTokens: 4000,
			})),
		},
	},
});

function setupDir(t) {
	const root = realpathSync.native(mkdtempSync(path.join(tmpdir(), "mio-pi-fixture-")));
	const source = path.join(root, "model-input", "models.json");
	mkdirSync(path.dirname(source));
	const dataDir = path.join(root, "ledger");
	mkdirSync(dataDir);
	t.after(() => rmSync(root, { recursive: true, force: true, maxRetries: 10 }));
	return { root, source, dataDir };
}

test("固定只读字段助手不复制内容、拒绝非本机或命令来源，凭据跟随同一端点", (t) => {
	const { root, source } = setupDir(t);
	const origin = "http://127.0.0.1:47001/v1";
	const fixture = shape(origin);
	const save = (config) =>
		writeFileSync(source, '\uFEFF{ // synthetic models\n"providers":' + JSON.stringify(config.providers) + ",\n}");
	save(fixture);
	const before = readFileSync(source, "utf8");
	const projected = piModelsFile(source);
	const txt = JSON.stringify(projected);
	assert.equal(txt.includes(exampleKey) || txt.includes("fixture#header"), false);
	const [binding, slot] = / ([a-f0-9]{64}) (-1)/.exec(projected.providers.Local.apiKey).slice(1);
	assert.equal(readBoundField(source, binding, slot), exampleKey);
	assert.equal(readBoundField(source, binding, "0"), "fixture#header");
	assert.equal(readBoundField(source, binding, "1"), undefined);
	assert.equal(readFileSync(source, "utf8"), before);
	const rotated = "rotated-fixture";
	fixture.providers.Local.apiKey = rotated;
	save(fixture);
	assert.equal(readBoundField(source, binding, slot), rotated);
	fixture.providers.Local.baseUrl = "http://127.0.0.1:47002/v1";
	save(fixture);
	assert.equal(readBoundField(source, binding, slot), undefined);
	fixture.providers.Local.baseUrl = "https://example.invalid/v1";
	save(fixture);
	assert.deepEqual(piModelsFile(source), { providers: {} });
	fixture.providers.Local.baseUrl = origin;
	const rejectedCommand = "!not-a-managed-command";
	fixture.providers.Local.apiKey = rejectedCommand;
	save(fixture);
	assert.deepEqual(piModelsFile(source), { providers: {} });
	const link = path.join(root, "other.json");
	linkSync(source, link);
	assert.throws(() => canonicalPath(source, "file"), /拒绝联接/);
	assert.throws(() => localPath("//wrong-host/share/models.json"), /本机规范/);
	assert.throws(() => localPath("models.json"), /本机规范/);
});

test("多模型默认选择稳定、尊重显式模型名且拒绝不明选项", () => {
	const offers = [
		{ provider: "p", model: "b", thinking: ["off"] },
		{ provider: "p", model: "a", thinking: ["off"] },
	];
	assert.equal(defaultLocalModel(offers, undefined, ["a", "b"]).model, "a");
	assert.equal(defaultLocalModel(offers, undefined, ["b", "a"]).model, "b");
	assert.equal(defaultLocalModel(offers, "b").model, "b");
	assert.equal(defaultLocalModel(offers, "missing"), null);
	assert.equal(defaultLocalModel([], "missing"), null);
});

function job(text, sessionId = randomUUID(), nativeSessionId = null) {
	const id = randomUUID();
	return {
		id,
		requestId: id,
		sessionId,
		nativeSessionId,
		kind: "chat",
		role: "private",
		round: 0,
		taskId: null,
		projectId: null,
		botId: null,
		text,
		attachments: [],
		history: [],
		memories: [],
		model: null,
		grant: { roots: [], permissions: [], write: false },
	};
}

async function until(check, signal) {
	for (let i = 0; i < 80; i++) {
		if (check()) return;
		await delay(150, undefined, { signal });
	}
	assert.fail("未在期限内观察到 Pi 模型目录变化");
}

test("官方 CLI 原生发送、跨重启续聊、刷新与退出", { skip: !process.env.MIO_TEST_PI, timeout: 150000 }, async (t) => {
	const { dataDir, source, root } = setupDir(t);
	const sourceRoot = path.resolve(import.meta.dirname, "..");
	const installs = ["first package", "second package"].map((name, i) => {
		const packageRoot = path.join(root, name);
		const bridge = path.join(packageRoot, "plugins", "roamblocks-bridge");
		cpSync(path.join(sourceRoot, "plugins", "roamblocks-bridge"), bridge, {
			recursive: true,
		});
		const plugin = path.join(bridge, "plugin.json");
		if (i) writeFileSync(plugin, readFileSync(plugin, "utf8") + "\n");
		for (const file of [
			"scripts/mio-desktop-pi.mjs",
			"scripts/mio-pi-models.mjs",
			"scripts/mio-managed-pi-process.mjs",
			"services/mio/runtime/pi.mjs",
		]) {
			mkdirSync(path.dirname(path.join(packageRoot, file)), {
				recursive: true,
			});
			cpSync(path.join(sourceRoot, file), path.join(packageRoot, file));
		}
		return packageRoot;
	});
	const calls = [];
	let forwarded = 0;
	const fake = createServer(async (req, res) => {
		let text = "";
		for await (const buf of req) text += buf;
		const payload = JSON.parse(text);
		if (req.url === "/redirect-target") {
			forwarded++;
			return res.writeHead(404).end();
		}
		calls.push({ payload, headers: req.headers });
		if (JSON.stringify(payload.messages).includes("合成重定向"))
			return res.writeHead(307, { location: "/redirect-target" }).end();
		if (req.url === "/v1/messages?beta=true" || req.url === "/v1/messages") {
			res.writeHead(200, { "content-type": "text/event-stream" });
			for (const event of [
				{
					type: "message_start",
					message: {
						id: "fixture",
						type: "message",
						role: "assistant",
						content: [],
						model: payload.model,
						stop_reason: null,
						usage: { input_tokens: 8, output_tokens: 0 },
					},
				},
				{
					type: "content_block_start",
					index: 0,
					content_block: { type: "text", text: "" },
				},
				{
					type: "content_block_delta",
					index: 0,
					delta: { type: "text_delta", text: "合成原生回复" },
				},
				{ type: "content_block_stop", index: 0 },
				{
					type: "message_delta",
					delta: { stop_reason: "end_turn" },
					usage: { output_tokens: 4 },
				},
				{ type: "message_stop" },
			])
				res.write(`event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`);
			return res.end();
		}
		assert.equal(req.url, "/v1/chat/completions");
		res.writeHead(200, { "content-type": "text/event-stream" });
		for (const [delta, reason] of [
			[{ role: "assistant", content: "合成原生回复" }, null],
			[{}, "stop"],
		]) {
			res.write(
				`data: ${JSON.stringify({
					id: "fixture",
					object: "chat.completion.chunk",
					created: 1,
					model: payload.model,
					choices: [{ index: 0, delta, finish_reason: reason }],
					usage: { prompt_tokens: 8, completion_tokens: 4, total_tokens: 12 },
				})}\n\n`,
			);
		}
		res.end("data: [DONE]\n\n");
	});
	fake.listen(0, "127.0.0.1");
	await once(fake, "listening");
	const modelOrigin = `http://127.0.0.1:${fake.address().port}/v1`;
	const env = {
		...process.env,
		MIO_PI_ROOT: process.env.MIO_TEST_PI,
		MIO_PI_MODELS: source,
		MIO_PI_DEFAULT_MODEL: "z-preferred",
	};
	const initial = shape(modelOrigin, ["z-preferred", "a-first"]);
	initial.providers.Local.models.push({
		...initial.providers.Local.models[0],
		id: "a-anthropic",
		api: "anthropic-messages",
		baseUrl: new URL(modelOrigin).origin,
	});
	writeFileSync(source, JSON.stringify(initial));
	let pi, native;
	async function start(rootDir) {
		const packaged = await import(pathToFileURL(path.join(rootDir, "scripts", "mio-desktop-pi.mjs")).href);
		pi = await packaged.startDesktopPi({ rootDir, dataDir }, env, t.signal);
		native = await createRuntime(pi.runtime);
		await until(() => native.status().available, t.signal);
	}
	async function stop() {
		await native?.close();
		await pi?.close();
	}
	async function send(entry) {
		return native.run(entry, {
			signal: t.signal,
			emit(event) {
				if (event.type === "bound") entry.nativeSessionId = event.nativeSessionId;
			},
		});
	}
	try {
		await start(installs[0]);
		assert.equal(native.models().length, 3);
		const first = job("合成首轮");
		const result = await send(first);
		assert.equal(result.text, "合成原生回复");
		assert.equal(calls[0].payload.model, "z-preferred");
		assert.equal(calls[0].headers.authorization, "Bearer " + exampleKey);
		assert.equal(calls[0].headers["x-mio-test"], "fixture#header");
		assert.equal(calls[0].payload.tools?.length ?? 0, 0);
		assert.equal(readFileSync(path.join(pi.runtime.dataDir, "models.json"), "utf8").includes(exampleKey), false);
		const before = pi.runtime.origin;
		await stop();
		await assert.rejects(fetch(before, { signal: AbortSignal.timeout(2000) }));
		delete env.MIO_PI_DEFAULT_MODEL;
		await start(installs[1]);
		const { fixture } = await import("../services/mio/fixture.mjs");
		const service = await fixture(t, { runtime: native, evidenceOnly: [] });
		assert.equal((await service.read("service.status")).available, true);
		const second = job("合成次轮", first.sessionId, first.nativeSessionId);
		await send(second);
		assert.equal(second.nativeSessionId, first.nativeSessionId);
		assert.equal(calls.length, 2);
		assert.equal(calls[1].payload.model, "z-preferred");
		assert.ok(JSON.stringify(calls[1].payload.messages).includes("合成首轮"));
		const anthropic = job("合成 Anthropic 轮次");
		const { provider, model } = native.models().find(({ model }) => model === "a-anthropic");
		anthropic.model = { provider, model, thinking: "off" };
		assert.equal((await send(anthropic)).text, "合成原生回复");
		assert.equal(calls[2].payload.model, "a-anthropic");
		assert.equal(calls[2].headers["x-mio-test"], "fixture#header");
		await assert.rejects(send(job("合成重定向")), { code: "UNAVAILABLE" });
		assert.equal(forwarded, 0);
		writeFileSync(source, JSON.stringify(shape(modelOrigin, ["z-preferred", "extra-fixture"])));
		await until(() => (native.status(), native.models().some(({ model }) => model === "extra-fixture")), t.signal);
		rmSync(source);
		await until(() => !native.status().available, t.signal);
		assert.equal(native.models().length, 0);
		let status = await service.read("service.status");
		assert.equal(status.available, false);
		assert.equal(status.reason, "Pi 无可用默认模型");
		const message = await service.call("message.send", { sessionId: "main", text: "合成排队消息" });
		assert.equal(message.state, "queued");
		await pi.close();
		await until(() => native.status().reason === "Pi 未连接", t.signal);
		status = await service.read("service.status");
		assert.equal(status.available, false);
		assert.equal(status.reason, "Pi 未连接");
		assert.equal((await service.read("message.get", { sessionId: "main", id: message.id })).state, "queued");
		await service.close();
	} finally {
		await stop();
		fake.closeAllConnections();
		await new Promise((resolve) => fake.close(resolve));
	}
	assert.equal(existsSync(path.join(dataDir, "pi-bindings", "bindings.sqlite")), true);
});

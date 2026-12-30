// #38 · Pi Roam 1.11.0 (968e9384) agent-conversation.ts submit → Durable generation.js request.
// Reuse the temporary private workspaces from wake.test.ts and the real Home facet from dispatch.test.ts.
import assert from "node:assert/strict";
import { createHash, randomUUID } from "node:crypto";
import {
	existsSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	realpathSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import {
	AssistantEntry,
	BACKGROUND_CONTEXT,
	sessionOf,
	until,
	type WorkspaceId,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import { makeWorkspace, OneThing, Things } from "@earendil-works/pi-roam/v1/server";
import { AgentConversation, SessionControl, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids, owner, ROOT_CONVERSATION, testServer } from "@earendil-works/pi-roam/v1/testing";
import { grantFor, listenerFor, localModel } from "./listener.ts";
import { homePlugin } from "./plugin.ts";
import { release } from "./release.ts";
import { type ChatSample, chatBinding } from "./task-contract.ts";
import { recordChatUsage } from "./worker.ts";

test("工程会话按提交范围读取工具轮和异常回执，跳过其他对话、非助手条目和正文", async () => {
	type Api = Parameters<typeof recordChatUsage>[0];
	type Row = Awaited<ReturnType<Api["entries"]>>["items"][number];
	const id = (n: number) => n as Row["id"];
	const conversationId = 1 as Row["conversationId"];
	const row = (n: number): Row => ({
		id: id(n),
		conversationId,
		kind: AssistantEntry.kind,
		model: [
			{
				role: "assistant",
				api: "openai-completions",
				provider: "local",
				model: "original",
				timestamp: 1000 + n,
				stopReason: n === 2 ? "toolUse" : "error",
				get content(): never {
					throw Error("body accessed");
				},
				get errorMessage(): never {
					throw Error("error accessed");
				},
				usage: {
					input: 1,
					output: 2,
					cacheRead: 3,
					cacheWrite: 0,
					totalTokens: 6,
					cost: { input: 1, output: 2, cacheRead: 0, cacheWrite: 0, total: 3, totalFromProvider: true },
				},
			},
		],
	});
	const api: Api = {
		conversationId,
		entries: async (query, _limit, cursor) => {
			assert.deepEqual(query, { minEntryId: 2, maxEntryId: 5, order: "ascending" });
			if (!cursor)
				return { items: [row(1), row(2), { ...row(3), conversationId: 2 as Row["conversationId"] }], next: {} };
			return { items: [{ ...row(4), kind: "pi.tool-result" }, row(5), row(6)] };
		},
	};
	const sent: ChatSample[] = [];
	await recordChatUsage(api, id(2), id(5), BACKGROUND_CONTEXT, async (sample) => {
		sent.push(sample);
	});
	assert.deepEqual(
		sent.map((s) => [s.entry, s.stopReason, s.usage?.cost?.totalFromProvider]),
		[
			[2, "toolUse", true],
			[5, "error", true],
		],
	);
	assert.doesNotMatch(JSON.stringify(sent), /content|errorMessage/);
});

test("Pi 原生纯聊天在下一次请求前切换模型，主聊和监听按真实条目计量且不影响其他会话", { timeout: 90000 }, async (t) => {
	const ctx = withAbortSignal(t.signal, BACKGROUND_CONTEXT);
	const project = realpathSync(mkdtempSync(join(tmpdir(), "rb-meter-")));
	const dataDir = join(project, ".local", "pi-roam");
	const home = join(dataDir, "roamblocks");
	const installed = join(project, ".local", "rb-releases", release.version);
	const win = process.platform === "win32";
	mkdirSync(join(home, "github-loop"), { recursive: true });
	mkdirSync(installed, { recursive: true });
	const files: Record<string, string> = {};
	mkdirSync(join(installed, "github-loop"));
	for (const name of [
		"monitor.mjs",
		"channels.mjs",
		"dispatch.mjs",
		"events.mjs",
		"cli.mjs",
		"RUNBOOK.md",
		"journal.mjs",
		"local.mjs",
		"flow.mjs",
		"operations.mjs",
		"review.mjs",
		"schedule.mjs",
		"checks.mjs",
		"ship.mjs",
		"publish.mjs",
	]) {
		const file = "github-loop/" + name;
		const content =
			name === "monitor.mjs"
				? 'process.once("disconnect",()=>process.exit())'
				: readFileSync(resolve(import.meta.dirname, "../..", file));
		writeFileSync(join(installed, file), content);
		files[file] = createHash("sha256").update(content).digest("hex");
	}
	const manifest = JSON.stringify({ version: release.version, files });
	writeFileSync(join(installed, "manifest.json"), manifest);
	writeFileSync(
		join(installed, "..", "state.json"),
		JSON.stringify({
			current: release.version,
			builds: { [release.version]: createHash("sha256").update(manifest).digest("hex") },
		}),
	);
	const calls: string[] = [];
	async function endpoint(id: string) {
		const http = createServer((req, res) => {
			req.resume();
			calls.push(id);
			const chunk = (delta: object, finish_reason: string | null) =>
				"data: " +
				JSON.stringify({
					id: "local-" + calls.length,
					object: "chat.completion.chunk",
					created: 1,
					model: id,
					choices: [{ index: 0, delta, finish_reason }],
					usage: { prompt_tokens: 4, completion_tokens: 3, total_tokens: 7 },
				}) +
				"\n\n";
			res.writeHead(200, { "Content-Type": "text/event-stream" });
			res.write(chunk({ role: "assistant", content: "local reply" }, null));
			res.write(chunk({}, "stop"));
			res.end("data: [DONE]\n\n");
		});
		await new Promise<void>((done) => http.listen(0, "127.0.0.1", done));
		t.after(() => {
			http.closeAllConnections();
			http.close();
		});
		const address = http.address();
		assert.ok(address && typeof address !== "string");
		return {
			id,
			name: id,
			api: "openai-completions",
			baseUrl: "http://127.0.0.1:" + address.port + "/v1",
			reasoning: false,
			input: ["text"],
			cost: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0 },
			contextWindow: 32000,
			maxTokens: 4000,
		};
	}
	const old = await endpoint("original"),
		next = await endpoint("selected");
	writeFileSync(
		join(dataDir, "models.json"),
		JSON.stringify({
			providers: {
				Magpie: { name: "Local", baseUrl: old.baseUrl, api: old.api, apiKey: "dummy-local", models: [old, next] },
			},
		}),
	);
	const write = (file: string, value: object) => writeFileSync(join(home, file), JSON.stringify(value));
	const legacy = { project, provider: "Magpie", model: old.id };
	write("config.json", legacy);
	let s = await testServer({ dataDir, idleMs: 30000, leaveOut: ["ssh"] }, ctx);
	t.after(async () => {
		await s.close(BACKGROUND_CONTEXT);
		await rm(project, { recursive: true, force: true, maxRetries: 5 });
	});
	const user = await owner(s, ctx);
	const by = { kind: "person", person: user.person } as const;
	write("owner.json", { owner: user.person });
	symlinkSync(import.meta.dirname, join(s.userRoot, "roamblocks-home"), win ? "junction" : "dir");
	s = await s.restart(ctx);
	const projectId = await s.host.root(async (r) => {
		const things = await r.get(Things, {});
		return (
			await makeWorkspace(
				things,
				Project,
				{ workspace: await things.pi({}, r), name: "Local", input: { folder: ids.folder(project) }, by },
				r,
			)
		).workspace;
	}, ctx);
	const make = () =>
		s.host.root(async (r) => {
			const things = await r.get(Things, {});
			const model = await localModel(r, { ...legacy, folder: project, projectId, botId: "new", owner: user.person });
			return (
				await makeWorkspace(
					things,
					SessionWorkspace,
					{ workspace: projectId, name: "Private", input: { shared: false, location: null, model }, by },
					r,
				)
			).workspace;
		}, ctx);
	const botId = await make();
	const other = await make();
	const target = { owner: user.person, projectId, botId };
	write("contacts.json", {
		owner: user.person,
		bots: [{ id: botId, name: "Local", face: "0", projects: [{ id: projectId, folder: project }] }],
	});
	const client = await s.client(user, ctx);
	const send = (id: WorkspaceId, requestId: string) =>
		client.root(async (r) => {
			const feed = withTicks(
				await r.get(AgentConversation, { session: sessionOf(id), conversation: ROOT_CONVERSATION }),
				"send",
			)!;
			await feed.submit({ parts: ["private test input"], whenBusy: "followUp", requestId }, r);
		}, ctx);
	const file = join(home, "tasks.sqlite");
	const rows = () => {
		if (!existsSync(file)) return [];
		const db = new DatabaseSync(file, { readOnly: true, timeout: 1000 });
		try {
			// Ledger opens the file before UsageStore commits its schema.
			if (!db.prepare("SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_calls'").get()) return [];
			return db.prepare("select * from usage_calls order by rowid").all();
		} finally {
			db.close();
		}
	};
	async function waitFor(n: number) {
		const deadline = Date.now() + 12000;
		while (rows().length < n) {
			if (Date.now() > deadline)
				assert.fail(
					"expected " +
						n +
						" receipts, observed " +
						rows().length +
						", models " +
						calls.join(",") +
						", diagnostics " +
						s.errors.length,
				);
			await delay(40, undefined, { signal: t.signal });
		}
	}
	const request = randomUUID();
	await send(botId, request);
	const pending = join(home, "pending-usage");
	while (!existsSync(pending) || !readdirSync(pending).some((n) => n.endsWith(".json")))
		await delay(20, undefined, { signal: t.signal });
	const saved = readdirSync(pending).find((n) => n.endsWith(".json"))!;
	const packet = readFileSync(join(pending, saved), "utf8");
	assert.doesNotMatch(packet, /private test|local reply/);
	symlinkSync(
		resolve(import.meta.dirname, "../../coordinator"),
		join(installed, "coordinator"),
		win ? "junction" : "dir",
	);

	await waitFor(1);
	while (existsSync(join(pending, saved))) await delay(20, undefined, { signal: t.signal });
	writeFileSync(join(pending, saved), packet);
	assert.equal(readFileSync(join(home, "config.json"), "utf8"), JSON.stringify(legacy));
	assert.deepEqual(calls, [old.id]);
	const select = (model: string) =>
		write("config.json", { ...legacy, models: { roles: { main: { provider: "Magpie", model, thinking: "off" } } } });
	select(next.id);
	await send(botId, request);
	await send(botId, randomUUID());
	await waitFor(2);
	assert.deepEqual(calls, [old.id, next.id]);
	await send(other, randomUUID());
	await s.host.root(async (r) => {
		const feed = withTicks(
			await r.get(AgentConversation, { session: sessionOf(other), conversation: ROOT_CONVERSATION }),
			"read",
		)!;
		await until(
			feed.view,
			(v) => !!v && (v as { entries: { kind: string }[] }).entries.some((e) => e.kind === AssistantEntry.kind),
			r,
		);
	}, ctx);
	assert.deepEqual(calls, [old.id, next.id, old.id]);
	const grant = { ...target, enabled: true, repository: "lmy414/RoamBlocks" };
	write("github-loop/config.json", grant);
	const listener = await s.host.root(async (r) => {
		const device = (await r.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId;
		return listenerFor(r, dataDir, grantFor(dataDir, target), device, true);
	}, ctx);
	assert.equal(chatBinding(home, listener.session)?.role, "listener");
	const listen = () =>
		s.host.root(async (r) => {
			const inbox = await r.get(SessionControl, { session: sessionOf(listener.session) });
			await inbox.send(
				{
					author: { kind: "plugin", plugin: homePlugin.name, name: "Local" },
					text: "private test batch",
					requestId: randomUUID(),
					whenBusy: "followUp",
				},
				r,
			);
		}, ctx);
	await listen();
	await waitFor(3);
	assert.equal(existsSync(join(pending, saved)), false);
	assert.deepEqual(
		rows().map((x) => [x.project_id, x.bot_id, x.role, x.phase, x.model, x.session_id, x.total_tokens]),
		[
			[projectId, botId, "main", "chat", old.id, botId, 7],
			[projectId, botId, "main", "chat", next.id, botId, 7],
			[projectId, botId, "listener", "watch", old.id, listener.session, 7],
		],
	);
	assert.ok(rows().every((x) => String(x.call_id).startsWith(`pi:${projectId}:${x.role}:${x.session_id}#`)));
	assert.doesNotMatch(JSON.stringify(rows()), /private test|local reply/);
	const aborted = async (id: WorkspaceId, count: number) => {
		await s.host.root(async (r) => {
			const feed = withTicks(
				await r.get(AgentConversation, { session: sessionOf(id), conversation: ROOT_CONVERSATION }),
				"read",
			)!;
			await until(
				feed.view,
				(v) => {
					const view = v as
						| { entries: { kind: string }[]; docs: { "pi.live"?: { runFailure?: { reason: string } } } }
						| undefined;
					return (
						!!view &&
						view.entries.filter((e) => e.kind === "pi.harness.input").length === count &&
						view.docs["pi.live"]?.runFailure?.reason === "aborted"
					);
				},
				r,
			);
		}, ctx);
	};
	write("github-loop/config.json", { ...grant, enabled: false });
	await listen();
	await aborted(listener.session, 2);
	assert.deepEqual(calls, [old.id, next.id, old.id, old.id]);
	writeFileSync(join(home, "github-loop", "listener.created"), "tampered");
	assert.equal(chatBinding(home, listener.session), undefined);
	write("config.json", { ...legacy, models: { allowed: ["Magpie/original"] } });
	await send(botId, randomUUID());
	await waitFor(4);
	assert.equal(rows()[3]?.model, old.id);
	select("missing");
	await send(botId, randomUUID());
	await aborted(botId, 4);
	assert.deepEqual(calls, [old.id, next.id, old.id, old.id, old.id]);
	assert.equal(rows().length, 4);
});

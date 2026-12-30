// 本地问题「Mio 执行会话、原地返工与项目暂停」。node --test plugins/roamblocks-home/task-executor.test.ts
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/plugins/roamblocks-home/task-executor.ts#L180-L219
// Pi Roam / Pi Durable 1.11.0（968e938），sessions/contract.ts AgentKind.setModel、harness/settings.ts changeOf、
// entries.d.ts AssistantEntry、types.d.ts EntryQuery，pi-ai 1.11.0 types.d.ts AssistantMessage / Usage。
// 沿用原提交的最终回答，另读同一提交中间的 AssistantEntry，不读取其他轮的消息。没有复制第三方代码。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/plugins/roamblocks-home/server.ts#L66-L110
// worker.ts 的 taskExecutor 经 task-wire.ts:usageCall、task-contract.ts:TaskFiles 和 server.ts:Bridge.act 传递用量。
// 复用独占会话和轮次校验。暂停后只允许记录已发生的费用，协调服务核实身份并写入任务账本。
// task-rooms.ts:checkedRoomModel 使用 Pi Roam 1.11.0 SessionModels.definition 核对当前执行模型，独立于监听角色。
// #38 · Pi Roam 1.11.0 (968e938), dist/src/api/v1/worker/chord-scope.js:10-21, WorkerRuntime.host.
// Tool hooks inherit the worker host. TaskControl.run must attach it to the RPC context for settlement.
// Use the public worker helpers with a local TaskFiles stand-in. A rejected charge must reject the run.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { AssistantEntry, BACKGROUND_CONTEXT, type Context, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { INPUT_ENTRY } from "@earendil-works/pi-roam/v1/harness";
import { WorkerRuntime } from "@earendil-works/pi-roam/v1/worker";
import { SessionHarness, SessionSettings } from "@earendil-works/pi-roam/v1/worker/harness";
import { TaskControl, TaskFiles } from "./task-contract.ts";
import { type ExecutorUsage, recordExecutorUsage, sendExecutorUsage, taskExecutor } from "./task-executor.ts";
import { checkedRoomModel } from "./task-rooms.ts";
import { usageCall } from "./task-wire.ts";

type Run = (
	input: { worker: string; round: number; text: string; budgetAttempt?: number },
	ctx: Context,
) => Promise<{
	text: string;
	failed: boolean;
	submission: string;
	aborted?: boolean;
}>;

test("TaskControl.run returns the final answer only after the worker confirms usage", async (t) => {
	const folder = realpathSync(mkdtempSync(join(tmpdir(), "rb-settle-")));
	t.after(() => rmSync(folder, { recursive: true, force: true }));
	const session = randomUUID();
	const worker = randomUUID();
	const binding = {
		session,
		worker,
		folder,
		owner: "owner",
		task: randomUUID(),
		project: randomUUID(),
		bot: randomUUID(),
		round: 1,
		issue: 1,
		automated: true,
	};
	const home = join(folder, "roamblocks");
	mkdirSync(join(home, "task-sessions"), { recursive: true });
	mkdirSync(join(home, "github-loop"));
	const marker = join(home, "task-sessions", `${session}.json`);
	writeFileSync(marker, JSON.stringify(binding));
	writeFileSync(
		join(home, "github-loop/config.json"),
		JSON.stringify({
			owner: binding.owner,
			projectId: binding.project,
			botId: binding.bot,
			repository: "lmy414/RoamBlocks",
			enabled: true,
		}),
	);
	const ctx = withAbortSignal(t.signal, BACKGROUND_CONTEXT);
	const answer = {
		id: 2,
		conversationId: 1,
		kind: AssistantEntry.kind,
		model: [{ role: "assistant", content: [{ type: "text", text: "done" }], stopReason: "stop" }],
	};
	const main = {
		id: 1,
		agent: () => ({ tools: ["rb_list", "rb_read", "rb_change"].map((name) => ({ name })) }),
		entries: () => ({ items: [answer] }),
		commit: (read: (tx: unknown) => unknown) => read({ entry: () => answer }),
	};
	const watch = (value: unknown) => ({ watch: () => ({ value, stop() {} }) });
	let submitted = 0;
	let requestId = "";
	let reason: string | undefined;
	const harness = {
		ready() {},
		location: () => ({ folder }),
		active: watch(false),
		submit: (_key: string, input: { requestId: string }) => {
			requestId = input.requestId;
			return ++submitted;
		},
		durable: {
			root: () => main,
			submission: () => ({
				wait: () => ({
					conversationId: 1,
					requestId,
					type: "input",
					status: reason ? "unanswered" : "done",
					reason,
					entry: reason ? undefined : 1,
					answer: 2,
				}),
			}),
		},
	};
	let ack = "ok";
	const received: ExecutorUsage[] = [];
	const host = {
		root: (call: (c: unknown) => unknown, context: Context) => {
			assert.equal(context.abortSignal, t.signal);
			return call({
				get: (contract: unknown, params: unknown) => {
					assert.equal(contract, TaskFiles);
					assert.deepEqual(params, { session });
					return {
						act: (req: ReturnType<typeof usageCall>) => {
							assert.equal(req.op, "usage");
							received.push(JSON.parse(req.sample));
							return ack;
						},
					};
				},
			});
		},
	};
	const runtime = { session, dir: join(folder, "workers", session), host };
	const self = {
		registry: (key: unknown) => {
			if (key === WorkerRuntime) return { value: runtime };
			if (key === SessionHarness) return watch(harness);
			assert.equal(key, SessionSettings);
			return { value: { known: true, main: "1" } };
		},
		follow() {},
		derive() {},
	};
	let run!: Run;
	const facet = {
		serve: (type: unknown, create: (...args: unknown[]) => { run: Run }) => {
			if (type === TaskControl) run = create({ session }, undefined, {}, self).run;
		},
	};
	taskExecutor(facet as unknown as Parameters<typeof taskExecutor>[0], sendExecutorUsage);
	const input = { worker, round: 1, text: "request" };
	assert.deepEqual(await run(input, ctx), { text: "done", failed: false, submission: "1" });
	assert.deepEqual(
		received.map((s) => [s.session, s.round, s.entry, s.stopReason]),
		[[session, 1, 2, "stop"]],
	);
	assert.equal(requestId, `roamblocks:${worker}:1`);
	reason = "aborted";
	assert.equal((await run(input, ctx)).aborted, true);
	reason = "model_error";
	assert.equal((await run({ ...input, budgetAttempt: 1 }, ctx)).aborted, false);
	assert.equal(requestId, `roamblocks:${worker}:budget:1:1`);
	reason = undefined;
	ack = "unconfirmed";
	await assert.rejects(run(input, ctx), /无法确认用量/);
	assert.equal(received.length, 2);
	writeFileSync(marker, JSON.stringify({ ...binding, assignment: "a".repeat(64) }));
	await assert.rejects(run(input, ctx), /授权已变化/);
	assert.equal(submitted, 4);
});

test("executor usage spans tool answers, stops at the next dispatch and excludes private output", async () => {
	type Main = Parameters<typeof recordExecutorUsage>[0];
	type Row = Awaited<ReturnType<Main["entries"]>>["items"][number];
	const id = (n: number) => n as Row["id"];
	const conversationId = 1 as Row["conversationId"];
	const row = (n: number): Row => ({
		id: id(n),
		conversationId,
		kind: AssistantEntry.kind,
		model: [
			{
				role: "assistant",
				api: "openai-responses",
				provider: "local",
				model: "test-model",
				thinkingLevel: "high",
				content: [{ type: "text", text: "private" }],
				timestamp: 1000,
				durationMs: 50,
				stopReason: n === 2 ? "toolUse" : "stop",
				usage: {
					input: 1,
					output: 2,
					cacheRead: 0,
					cacheWrite: 0,
					totalTokens: 3,
					cost: { input: 1, output: 2, cacheRead: 0, cacheWrite: 0, total: 3, totalFromProvider: n === 4 },
				},
			},
		],
	});
	const scope = {
		role: "executor" as const,
		owner: "owner",
		projectId: randomUUID(),
		botId: randomUUID(),
		task: randomUUID(),
		worker: randomUUID(),
		round: 2,
		session: randomUUID(),
	};
	const main: Main = {
		id: conversationId,
		entries: async (query, _limit, cursor) => {
			assert.deepEqual(query, { minEntryId: 1, maxEntryId: 6, order: "ascending" });
			if (!cursor) return { items: [row(2), { ...row(3), conversationId: 2 as Row["conversationId"] }], next: {} };
			const next = { id: id(5), conversationId, kind: INPUT_ENTRY, data: { author: { kind: "plugin" } } };
			return { items: [row(4), next, row(6)] };
		},
	};
	const meter = new Map<string, ExecutorUsage>();
	for (let replay = 0; replay < 2; replay++)
		await recordExecutorUsage(
			main,
			scope,
			"11",
			id(1),
			id(6),
			(sample) => {
				const call = usageCall(sample);
				assert.equal(call.round, scope.round);
				assert.equal(call.op, "usage");
				assert(!call.sample.includes("private"));
				meter.set(sample.session + "/" + sample.entry, JSON.parse(call.sample));
			},
			BACKGROUND_CONTEXT,
		);
	assert.deepEqual(
		[...meter.values()].map((s) => [s.entry, s.submission, s.round, s.stopReason, s.usage.cost.totalFromProvider]),
		[
			[2, "11", 2, "toolUse", false],
			[4, "11", 2, "stop", true],
		],
	);
	assert.deepEqual(
		[...meter.values()].map((s) => s.charge),
		[
			{ kind: "estimate", amount: 3 },
			{ kind: "actual", amount: 3 },
		],
	);
	assert(!JSON.stringify([...meter.values()]).includes("private"));
});

test("executor rechecks its own Pi definition, provider id and effort without reading listener settings", async () => {
	const item = { model: "executor-a", reasoning: true };
	const rows = [{ name: "local", provider: "session-provider", models: [item] }];
	const choice = { provider: "local", providerId: "session-provider", model: item.model, thinking: "high" as const };
	const def = { id: item.model, api: "openai-responses", baseUrl: "http://127.0.0.1:4010/v1", reasoning: true };
	const result = await checkedRoomModel(choice, rows, async (ref) => {
		assert.deepEqual(ref, { provider: choice.providerId, model: choice.model });
		return def;
	});
	assert.deepEqual(result, { provider: choice.providerId, model: item.model, thinking: "high" });
	const changed = [{ ...rows[0], provider: "listener-provider" }];
	await assert.rejects(checkedRoomModel(choice, changed, async () => def));
	const invalid = [{ id: "listener" }, { baseUrl: "https://invalid.example" }, { thinkingLevelMap: { high: null } }];
	for (const patch of invalid) {
		await assert.rejects(checkedRoomModel(choice, rows, async () => ({ ...def, ...patch })));
	}
});

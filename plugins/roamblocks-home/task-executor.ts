import { existsSync, readFileSync } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import {
	AssistantEntry,
	allow,
	type Context,
	constant,
	contribute,
	deny,
	type FacetHost,
	int,
	obj,
	opt,
	type PiRoamPrincipal,
	type SessionId,
	str,
	until,
} from "@earendil-works/pi-roam/v1";
import { conversationId, inputAuthor } from "@earendil-works/pi-roam/v1/harness";
import {
	chord,
	defineExtension,
	GenerationTask,
	hook,
	ToolTask,
	WorkerRuntime,
	withChordHost,
} from "@earendil-works/pi-roam/v1/worker";
import {
	defineTool,
	HarnessPlugins,
	type OpenHarness,
	SessionHarness,
	SessionSettings,
} from "@earendil-works/pi-roam/v1/worker/harness";
import { homePlugin } from "./plugin.ts";
import { TaskControl, TaskFiles } from "./task-contract.ts";
import {
	type Assignment,
	type ExecutorModel,
	type ExecutorScope,
	executionGrant,
	executorCharge,
	executorScope,
	type ProjectCall,
	usageCall,
} from "./task-wire.ts";

function marker(dir: string, session: string) {
	if (basename(dir) !== session || basename(dirname(dir)) !== "workers") throw Error("工作目录异常");
	return join(dirname(dirname(dir)), "roamblocks", "task-sessions", session + ".json");
}

function requireActive(file: string, binding: Assignment) {
	const { owner, project, bot, automated } = binding;
	const grant = executionGrant(dirname(dirname(file)), owner, project, bot, binding);
	if (grant === "paused" || grant === "invalid" || (automated && grant !== "enabled"))
		throw Error("项目已暂停或授权已变化");
}

type Conversation = Awaited<ReturnType<OpenHarness["durable"]["root"]>>;
type Page = Awaited<ReturnType<Conversation["entries"]>>;
type Entry = Page["items"][number];
type Assistant = Extract<NonNullable<Entry["model"]>[number], { role: "assistant" }>;
type UsageFields = Pick<
	Assistant,
	| "api"
	| "provider"
	| "model"
	| "responseModel"
	| "thinkingLevel"
	| "providerThinkingLevel"
	| "timestamp"
	| "durationMs"
	| "usage"
	| "stopReason"
>;
export type ExecutorUsage = ExecutorScope &
	UsageFields & {
		submission: string;
		entry: number;
		charge: ReturnType<typeof executorCharge>;
	};
export type UsageSink = (sample: ExecutorUsage, ctx: Context) => void | Promise<void>;

// The worker cannot import the coordinator or choose a database path. Send only audited usage fields
// through the same worker-only RPC that already binds the actual session and round to a live reservation.
export const sendExecutorUsage: UsageSink = async (sample, ctx) => {
	await chord(async (c) => {
		const session = sample.session as SessionId;
		const files = await c.get(TaskFiles, { session });
		if ((await files.act(usageCall(sample), c)) !== "ok") throw Error("无法确认用量");
	}, ctx);
};

// Pi Durable 1.11.0 entries.d.ts:AssistantEntry and types.d.ts:EntryQuery (inclusive immutable IDs).
// Read this submission's tool rounds as well as the final answer. The meter upserts by session + entry on replay.
// Never forward the transcript, tool arguments, private directory or provider error details.
export async function recordExecutorUsage(
	main: Pick<Conversation, "id" | "entries">,
	scope: ExecutorScope,
	submission: string,
	first: Entry["id"],
	last: Entry["id"],
	sink: UsageSink,
	ctx: Context,
) {
	let cursor: Page["next"];
	do {
		const page = await main.entries({ minEntryId: first, maxEntryId: last, order: "ascending" }, 64, cursor, ctx);
		for (const row of page.items) {
			if (row.conversationId !== main.id) continue;
			// An unanswered submission has no answer bound. Stop before any subsequent dispatch.
			if (row.id !== first && inputAuthor(row)?.kind === "plugin") return;
			if (!AssistantEntry.is(row)) continue;
			const message = row.model?.[0];
			if (message?.role !== "assistant") continue;
			const { provider, model, responseModel, thinkingLevel, providerThinkingLevel } = message;
			const { timestamp, durationMs, usage, stopReason } = message;
			await sink(
				{
					...scope,
					submission,
					entry: row.id,
					api: message.api,
					provider,
					model,
					responseModel,
					thinkingLevel,
					providerThinkingLevel,
					timestamp,
					durationMs,
					usage,
					charge: executorCharge(usage?.cost),
					stopReason,
				},
				ctx,
			);
		}
		cursor = page.next;
	} while (cursor !== undefined);
}

const guide =
	"你是独立开发执行者。仅在本单工作树内用 rb_list、rb_read、rb_change。先核对 AGENTS.md、TASKS.md 和相关复盘。不得代验收、发版、联网或转交。简报写实际改动、依据与未测项，阻塞时以【阻塞】开头。";
const names = ["rb_read", "rb_list", "rb_change"];
// Provider filtering is for discovery. The ToolTask hook enforces the restriction, including nested calls.
function scoped(payload: unknown) {
	if (!payload || typeof payload !== "object" || !("tools" in payload) || !Array.isArray(payload.tools))
		throw Error("模型工具格式不支持");
	const tools = payload.tools.filter((t) => names.includes(t.function?.name ?? t.name));
	if (tools.length !== names.length) throw Error("项目工具未就绪");
	return { ...payload, tools };
}
export function taskExecutor(host: FacetHost<PiRoamPrincipal>, recordUsage?: UsageSink) {
	contribute(host, homePlugin.id("task-gate"), (self) => {
		const runtime = self.registry(WorkerRuntime).value;
		const session = runtime.session;
		const file = marker(runtime.dir, session);
		if (!existsSync(file)) return;
		const binding = JSON.parse(readFileSync(file, "utf8")) as Assignment;
		const settings = self.registry(SessionSettings);
		const harness = self.registry(SessionHarness);
		let approved: ExecutorModel | undefined;
		let accounted: Entry["id"] | undefined;
		async function act(call: ProjectCall, conversation: number, ctx: Context) {
			const s = settings.value;
			if (
				!s?.known ||
				s.ended ||
				s.main !== String(conversation) ||
				binding.session !== session ||
				harness.value?.closing
			)
				throw Error("任务会话已结束");
			const loc = await harness.value?.location(s.main, ctx);
			if (!loc || resolve(loc.folder) !== binding.folder) throw Error("任务目录不匹配");
			const h = harness.value;
			if (!h) throw Error("会话未就绪");
			const main = await h.durable.root(ctx);
			if (main.id !== conversation) throw Error("只允许主对话");
			const { submissions } = await h.durable.inspect(ctx);
			const placed = submissions.filter((s) => s.conversationId === conversation && s.status === "placed");
			let round = 0;
			let input: { id: string; entry: Entry["id"] } | undefined;
			for (const s of placed) {
				if (s.type !== "input" || s.status !== "placed") throw Error("本轮输入不明");
				const author = inputAuthor(await main.commit((tx) => tx.entry(s.entry), ctx));
				if (
					author?.kind === "person" &&
					author.person === binding.owner &&
					s.requestId?.startsWith("sessions:" + binding.owner + ":")
				)
					continue;
				if (
					round ||
					author?.kind !== "plugin" ||
					author.plugin !== homePlugin.name ||
					!s.requestId?.startsWith("roamblocks:" + binding.worker + ":")
				)
					throw Error("输入来源不符");
				round = Number(s.requestId.split(":").at(-1));
				input = { id: String(s.id), entry: s.entry };
			}
			if (!input || !Number.isSafeInteger(round) || round < 1) throw Error("派发已结束");
			// A tool round is already billable before the next generation. Replay the full range on settlement.
			if (recordUsage) {
				const last = await main.commit((tx) => tx.latestEntryId(main.id), ctx);
				if (last !== undefined && (accounted === undefined || last > accounted)) {
					const first = accounted && accounted > input.entry ? accounted : input.entry;
					const scope = executorScope(binding, session, round);
					await recordExecutorUsage(main, scope, input.id, first, last, recordUsage, ctx);
					accounted = last;
				}
			}
			return chord(async (c) => (await c.get(TaskFiles, { session })).act({ ...call, round }, c), ctx);
		}
		const tools = (["list", "read", "change"] as const).map((op) =>
			defineTool({
				name: "rb_" + op,
				direct: true,
				callers: ["model"],
				scope: "main",
				description:
					op === "change"
						? "替换本单授权文件的唯一 before 为 after。新文件用空 before。"
						: op === "read"
							? "读取本单工作树的文本源码，offset 从第 1 行开始。"
							: "列出本单工作树目录。根目录用空字符串。",
				parameters: obj({ path: str(), offset: opt(int({ min: 1 })), before: opt(str()), after: opt(str()) }),
				execute: async (args, api, ctx) => {
					const text = await act({ ...args, op }, api.conversationId, ctx);
					return { output: [{ type: "text" as const, text }] };
				},
			}),
		);
		self.contribute(HarnessPlugins, [
			defineExtension({
				name: homePlugin.id("executor"),
				tools,
				hooks: [
					hook(ToolTask, {
						beforeTool: (call) =>
							call.parent || !names.includes(call.name) ? { block: "开发任务仅允许本单项目工具" } : undefined,
					}),
					hook(GenerationTask, {
						// Pi Durable 1.11.0 scheduler.js:407,2593 捕获钩子异常。用本次钩子的上下文取消生成，避免等待自身。
						beforeRequest: async ({ messages }, api, ctx) => {
							const open = harness.value;
							try {
								const checked = await act({ op: "check", path: "" }, api.conversationId, ctx);
								const { memory, model } = JSON.parse(checked);
								approved = model;
								return {
									messages: [
										...messages,
										{
											role: "user" as const,
											content: [guide, memory].filter(Boolean).join("\n"),
											timestamp: Date.now(),
										},
									],
								};
							} catch (error) {
								await open?.durable.abortTask(api.taskId, ctx);
								throw error;
							}
						},
						beforeProviderRequest: async ({ model, payload }, api, ctx) => {
							try {
								// Pi rebuilds this body on provider retries, even without a new tool call.
								requireActive(file, binding);
								const s = settings.value;
								if (!s?.known || s.ended) throw Error("执行会话已结束");
								const choice = s.conversations.get(s.main)?.model ?? s.model;
								if (
									!choice ||
									model.provider !== choice.provider ||
									model.id !== choice.model ||
									(approved &&
										(approved.providerId !== model.provider ||
											approved.model !== model.id ||
											approved.thinking !== choice.thinking))
								)
									throw Error("执行模型尚未就绪");
								if (!/^http:\/\/127\.0\.0\.1:\d+\/v1\/?$/.test(model.baseUrl))
									throw Error("任务只允许本机模型");
								return { payload: scoped(payload) };
							} catch (error) {
								await harness.value?.durable.abortTask(api.taskId, ctx);
								throw error;
							}
						},
					}),
				],
			}),
		]);
	});
	host.serve(
		TaskControl,
		({ session }, _principal, _admitted, self) => {
			const runtime = self.registry(WorkerRuntime).value;
			const harness = self.registry(SessionHarness);
			const settings = self.registry(SessionSettings);
			async function open(worker: string, ctx: Context) {
				const file = marker(runtime.dir, session);
				const bound = JSON.parse(readFileSync(file, "utf8")) as Assignment;
				requireActive(file, bound);
				const h = await until(harness, (v) => v !== undefined, ctx);
				if (!h || h.closing || bound.session !== runtime.session || bound.worker !== worker)
					throw Error("任务身份变化");
				await h.ready(ctx);
				const s = settings.value;
				if (!s?.known || s.ended || h.closing) throw Error("任务不可用");
				const loc = await h.location(s.main, ctx);
				const main = await h.durable.root(ctx);
				if (!loc || resolve(loc.folder) !== bound.folder || main.id !== conversationId(s.main))
					throw Error("任务工作树已变化");
				const agent = await main.agent(ctx);
				if (!names.every((n) => agent.tools.some((t) => t.name === n))) throw Error("任务工具未安装");
				return { h, main, key: s.main, bound, file };
			}
			// Every live task counts, including an approval or input wait between cleanup sweeps.
			const graph = self.follow(harness, (open: OpenHarness, observer, ctx) =>
				open.durable.observeTaskGraph(observer, ctx),
			);
			return {
				busy: self.derive([graph], ([view]) => !view || Object.keys(view.tasks).length > 0),
				run: async ({ worker, round, text, budgetAttempt }, ctx) => {
					const { h, main, key, bound, file } = await open(worker, ctx);
					// Keep the round last for act(). Durable replays an aborted request if its id is reused.
					const retry = budgetAttempt ? `budget:${budgetAttempt}:` : "";
					const requestId = `roamblocks:${worker}:${retry}${round}`;
					requireActive(file, bound);
					const id = await h.submit(
						key,
						{ text, author: { kind: "plugin", plugin: homePlugin.name, name: "开发委托" }, requestId },
						ctx,
					);
					const submission = await h.durable.submission(id, ctx);
					const settled = await submission?.wait(ctx);
					const boundInput =
						!!settled &&
						settled.conversationId === main.id &&
						settled.requestId === requestId &&
						settled.type === "input";
					if (recordUsage && boundInput && settled.entry !== undefined) {
						const last = settled.answer ?? (await main.commit((tx) => tx.latestEntryId(main.id), ctx));
						if (last !== undefined)
							await recordExecutorUsage(
								main,
								executorScope(bound, session, round),
								String(id),
								settled.entry,
								last,
								recordUsage,
								// Unlike tool hooks, this RPC has no harness host. Keep the call’s cancellation.
								withChordHost(runtime.host, ctx),
							);
					}
					if (!boundInput || settled.status !== "done")
						return {
							text: "执行中断，保留本单会话和工作树。",
							failed: true,
							submission: String(id),
							// Pi Durable 1.11.0 generation.js:337-341 distinguishes abort from a model error.
							aborted: boundInput && settled.status === "unanswered" && settled.reason === "aborted",
						};
					const message = await main.commit(
						async (tx) => (await tx.entry(AssistantEntry, settled.answer))?.model?.[0],
						ctx,
					);
					const report =
						message?.role === "assistant"
							? message.content
									.filter((c) => c.type === "text")
									.map((c) => c.text)
									.join("\n")
									.trim()
							: "";
					await until(h.active, (v) => !v, ctx);
					return {
						text: report || "没有可核对的回报。",
						failed: !report || report.startsWith("【阻塞】"),
						submission: String(id),
					};
				},
				idle: async ({ worker }, ctx) => {
					// The idle check also supports undoing a restore when the checkout has moved or tools are missing.
					const binding = JSON.parse(readFileSync(marker(runtime.dir, session), "utf8")) as Assignment;
					if (binding.session !== session || binding.worker !== worker) throw Error("任务身份变化");
					const h = await until(harness, (v) => v !== undefined, ctx);
					if (!h || h.closing) return false;
					await h.ready(ctx);
					const state = await h.durable.inspect(ctx);
					return !h.closing && !h.active.value && !state.submissions.length && !state.tasks.length;
				},
			};
		},
		{
			admit: ({ session }, principal, self) =>
				constant(
					principal.kind === "server" && self.registry(WorkerRuntime).value.session === session
						? allow({})
						: deny("仅限本机协调服务"),
				),
		},
	);
}

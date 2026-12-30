// RoamBlocks 63891f7 memory-tools.ts: require a live, exclusive, owner-authored Pi submission.
import { randomUUID } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import {
	AssistantEntry,
	allow,
	type Context,
	constant,
	contribute,
	defineFacet,
	deny,
	forbidden,
	NO_THING,
	obj,
	type SessionId,
	ShareList,
	type ThingId,
	ThingsList,
	until,
	withAbortSignal,
} from "@earendil-works/pi-roam/v1";
import { inputAuthor, inputMentions, type ModelChoice, saidParts } from "@earendil-works/pi-roam/v1/harness";
import { AgentKind, ROOT_MAIN, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	chord,
	defineExtension,
	type EntryId,
	GenerationTask,
	type HookApi,
	hook,
	type ToolExecutionApi,
	ToolTask,
	WorkerRuntime,
} from "@earendil-works/pi-roam/v1/worker";
import type { OpenHarness } from "@earendil-works/pi-roam/v1/worker/harness";
import { defineTool, HarnessPlugins, SessionHarness, SessionSettings } from "@earendil-works/pi-roam/v1/worker/harness";
import {
	DispatchInput,
	type DispatchProof,
	engineeringContact,
	instructions,
	orderFrom,
	ProjectDispatch,
} from "./dispatch.ts";
import { remember } from "./memory.ts";
import { homePlugin } from "./plugin.ts";
import { configuredModel, isLocalModelEndpoint } from "./roles.ts";
import { ChatMeter, type ChatSample, chatBinding } from "./task-contract.ts";
import { sendExecutorUsage, taskExecutor } from "./task-executor.ts";

type Request = Pick<HookApi, "conversationId"> &
	Partial<Pick<HookApi, "entry">> &
	Partial<Pick<ToolExecutionApi, "commit">>;

// A private workspace can still have Admins from above and grants on the agent itself.
export async function soleOwner(session: SessionId, person: string, context: Context): Promise<boolean> {
	return chord(async (ctx) => {
		const agents = await ctx.get(ThingsList, { workspace: session, kind: AgentKind.name, from: "" });
		const listed = await agents.list.watch(ctx);
		const rows = listed.value.rows;
		if (rows.length !== 1 || !rows[0]) return false;
		async function exclusive(thing: ThingId) {
			const access = await ctx.get(ShareList, { workspace: session, thing });
			const roles = await access.list.watch(ctx);
			const parties = roles.value.rows;
			return (
				parties.some(({ party, owner }) => owner && party.kind === "person" && party.person === person) &&
				parties.every(({ party }) =>
					party.kind === "person" ? party.person === person : party.kind === "agent" && party.session === session,
				)
			);
		}
		return (await exclusive(NO_THING)) && (await exclusive(rows[0].thing));
	}, context);
}

export async function privateInput(
	session: SessionId,
	harness: OpenHarness | undefined,
	api: Request,
	context: Context,
	capture = false,
) {
	const here = harness?.objects?.here;
	function local() {
		const info = here?.info.value;
		return (
			!harness?.closing &&
			here?.state.value.kind === "live" &&
			info?.present &&
			info.private &&
			info.kind === SessionWorkspace.name &&
			info.workspace === session
		);
	}
	if (!harness || !local()) return;
	const { submissions } = await harness.durable.inspect(context);
	const active = submissions.filter((item) => item.conversationId === api.conversationId && item.status === "placed");
	const input = active[0];
	if (active.length !== 1 || input?.type !== "input" || input.entry === undefined) return;
	const entryId = input.entry;
	const entry = api.entry ? await api.entry(entryId, context) : await api.commit?.((tx) => tx.entry(entryId), context);
	if (entry?.conversationId !== api.conversationId || entry.kind !== "pi.harness.input") return;
	const author = inputAuthor(entry);
	if (author?.kind !== "person" || !(await soleOwner(session, author.person, context))) return;
	if (!local() || context.abortSignal?.aborted) return;
	const message = entry.model?.[0];
	if (message?.role !== "user" || !Array.isArray(message.content)) return;
	const data = entry.data;
	const hasChat = data && typeof data === "object" && !Array.isArray(data) && "chat" in data;
	const words = message.content[hasChat ? 2 : 1];
	if (words?.type !== "text") return;
	const query = words.text.slice(0, 1000).toWellFormed();
	if (!capture) return { person: author.person, query };
	const parts = saidParts(message.content, entry);
	const direct =
		entry.id === entryId &&
		entry.model?.length === 1 &&
		!hasChat &&
		!inputMentions(entry).length &&
		message.content.length === 2 &&
		message.content[0]?.type === "text" &&
		parts.length === 1 &&
		parts[0] === words;
	if (!direct) return { person: author.person, query };
	const latest = await harness.durable.inspect(context);
	const placed = latest.submissions.filter(
		(item) => item.conversationId === api.conversationId && item.status === "placed",
	);
	if (
		!local() ||
		context.abortSignal?.aborted ||
		placed.length !== 1 ||
		placed[0]?.id !== input.id ||
		placed[0]?.entry !== entryId ||
		placed[0]?.requestId !== input.requestId
	)
		return;
	const source = {
		entryId,
		submissionId: input.id,
		request: input.requestId,
		timestamp: message.timestamp,
		text: words.text,
	};
	return { person: author.person, query, source };
}
// Pi 1.11.0 (968e9384) GenerationHooks.onRunEnd includes failed runs. Only committed
// AssistantEntry IDs from this root conversation are billable. A replay has the same ID.
export async function recordChatUsage(
	api: Pick<HookApi, "conversationId" | "entries">,
	first: EntryId,
	last: EntryId,
	ctx: Context,
	record: (sample: ChatSample) => Promise<void>,
) {
	let cursor: Awaited<ReturnType<HookApi["entries"]>>["next"];
	do {
		const page = await api.entries({ minEntryId: first, maxEntryId: last, order: "ascending" }, 64, cursor, ctx);
		for (const row of page.items) {
			if (row.conversationId !== api.conversationId || row.id < first || row.id > last || !AssistantEntry.is(row))
				continue;
			const m = row.model?.[0];
			if (m?.role !== "assistant") continue;
			const u = m.usage,
				c = u?.cost;
			const usage = u && {
				input: u.input,
				output: u.output,
				cacheRead: u.cacheRead,
				cacheWrite: u.cacheWrite,
				cacheWrite1h: u.cacheWrite1h,
				reasoning: u.reasoning,
				imageOutput: u.imageOutput,
				totalTokens: u.totalTokens,
				cost: c && {
					input: c.input,
					output: c.output,
					cacheRead: c.cacheRead,
					cacheWrite: c.cacheWrite,
					total: c.total,
					totalFromProvider: c.totalFromProvider,
				},
			};
			await record({
				entry: row.id,
				api: m.api,
				provider: m.provider,
				model: m.model,
				responseModel: m.responseModel,
				thinkingLevel: m.thinkingLevel,
				providerThinkingLevel: m.providerThinkingLevel,
				timestamp: m.timestamp,
				durationMs: m.durationMs,
				stopReason: m.stopReason,
				usage,
			});
		}
		cursor = page.next;
	} while (cursor !== undefined);
}

// pi-durable generation.js: prepare freezes model and effort. scheduler.js reports a
// throwing hook and keeps going unless the generation was actually cancelled. Mark only
// this task, using its own cancellable context so abortTask cannot join itself forever.
async function stopRequest(open: OpenHarness, api: HookApi, ctx: Context): Promise<never> {
	await open.durable.abortTask(api.taskId, ctx);
	throw Error("工程会话请求已停止，请核对模型配置");
}

export default defineFacet((host) => {
	taskExecutor(host, sendExecutorUsage);
	contribute(host, homePlugin.id("chat-meter"), (self) => {
		const runtime = self.registry(WorkerRuntime).value;
		const { session, dir } = runtime;
		if (basename(dir) !== session || basename(dirname(dir)) !== "workers") return;
		const home = join(dirname(dirname(dir)), "roamblocks");
		const settings = self.registry(SessionSettings);
		const harness = self.registry(SessionHarness);
		const bound = (conversation: number) => {
			const s = settings.value;
			if (
				runtime.ending ||
				!s?.known ||
				s.ended ||
				s.main !== ROOT_MAIN ||
				String(conversation) !== ROOT_MAIN ||
				harness.value?.closing
			)
				return;
			const binding = chatBinding(home, session);
			const info = harness.value?.objects?.here.info.value;
			if (
				!binding ||
				!info?.present ||
				!info.private ||
				info.kind !== SessionWorkspace.name ||
				info.workspace !== session ||
				info.parent !== binding.projectId
			)
				return;
			return binding;
		};
		const record = async (
			api: Pick<HookApi, "conversationId" | "entries">,
			first: EntryId,
			last: EntryId,
			ctx: Context,
		) => {
			if (!bound(api.conversationId)) return;
			await runtime.host.root(async (root) => {
				const meter = await root.get(ChatMeter, { session });
				await recordChatUsage(api, first, last, root, async (sample) => {
					if (!(await meter.record(sample, root))) throw Error("无法确认工程会话用量");
				});
			}, ctx);
		};
		let retry: { task: HookApi["taskId"]; desired: ModelChoice } | undefined;
		let knownListener = chatBinding(home, session)?.role === "listener";
		self.contribute(HarnessPlugins, [
			defineExtension({
				name: homePlugin.id("chat-usage"),
				hooks: [
					hook(GenerationTask, {
						beforeRequest: async (_request, api, ctx) => {
							const binding = bound(api.conversationId);
							const open = harness.value;
							if (!open || String(api.conversationId) !== ROOT_MAIN) return;
							if (!binding) {
								if (knownListener) return stopRequest(open, api, ctx);
								return;
							}
							if (binding.role === "listener") knownListener = true;
							try {
								if (binding.role === "main") {
									const config = JSON.parse(readFileSync(join(home, "config.json"), "utf8"));
									const selection = configuredModel(config, {
										role: "main",
										projectId: binding.projectId,
										sessionId: session,
									});
									if (
										(!selection.setting || selection.source === "legacy") &&
										config.models?.allowed === undefined &&
										!existsSync(join(home, `main-model-${session}.json`))
									)
										return;
								}
								const desired = await runtime.host.root(
									async (root) => (await root.get(ChatMeter, { session })).prepare({}, root),
									ctx,
								);
								// Pi only loads definitions for models in use. Wait for SessionSettings and
								// the provider part to follow the newly verified agent row before checking it.
								const deadline = AbortSignal.timeout(10000);
								const wait = withAbortSignal(
									ctx.abortSignal ? AbortSignal.any([ctx.abortSignal, deadline]) : deadline,
									ctx,
								);
								await until(
									settings,
									(v) => {
										if (!v?.known || v.ended) return false;
										const applied = v.conversations.get(ROOT_MAIN)?.model ?? v.model;
										return (
											applied?.provider === desired.provider &&
											applied.model === desired.model &&
											applied.thinking === desired.thinking
										);
									},
									wait,
								);
								await open.ready(wait);
								const task = await open.durable.getTask(api.taskId, ctx);
								if (
									task?.state.status !== "running" ||
									task.abortRequested ||
									bound(api.conversationId)?.projectId !== binding.projectId
								)
									throw Error();
								const checkpoint = task.state.checkpoint as {
									phase?: string;
									model?: { provider: string; modelId: string };
									thinkingLevel?: string;
								};
								if (checkpoint.phase !== "request") throw Error();
								const def = api.models.getModel(desired.provider, desired.model);
								if (
									!def ||
									!isLocalModelEndpoint(def.baseUrl) ||
									!["openai-completions", "openai-responses"].includes(def.api)
								)
									throw Error();
								if (
									checkpoint.model?.provider === desired.provider &&
									checkpoint.model.modelId === desired.model &&
									checkpoint.thinkingLevel === desired.thinking
								)
									return;
								if (binding.role !== "main") throw Error();
								ctx.abortSignal?.throwIfAborted();
								retry = { task: api.taskId, desired };
							} catch {
								// Do not send the former model a request when configuration or local offers cannot be verified.
								retry = undefined;
							}
							return stopRequest(open, api, ctx);
						},
						afterTools: async (assistant, _results, api, ctx) => {
							await record(api, assistant, assistant, ctx);
						},
						onRunEnd: async (end, api, ctx) => {
							const restart = retry?.task === end.taskId ? retry.desired : undefined;
							if (restart) retry = undefined;
							if (end.first !== undefined && end.last !== undefined) await record(api, end.first, end.last, ctx);
							if (
								!restart ||
								end.kind !== "unanswered" ||
								end.reason !== "aborted" ||
								bound(api.conversationId)?.role !== "main"
							)
								return;
							const open = harness.value;
							if (!open || open.closing) return;
							const main = await open.durable.conversation(api.conversationId, ctx);
							if (!main) return;
							// Pi's continue consumes the already-placed input. No copy of its content is made.
							const agent = await main.agent(ctx);
							if (
								agent.model?.provider !== restart.provider ||
								agent.model.modelId !== restart.model ||
								agent.thinkingLevel !== restart.thinking
							)
								throw Error("主聊模型未就绪");
							await main.submit({ type: "continue", requestId: "rb-main-model:" + end.taskId }, ctx);
						},
					}),
				],
			}),
		]);
	});
	const calls = new Map<string, () => Promise<DispatchProof>>();
	host.serve(
		DispatchInput,
		() => ({
			verify: async ({ nonce }) => {
				const check = calls.get(nonce);
				if (!check) throw forbidden("本次工具调用已结束");
				return check();
			},
		}),
		{
			admit: ({ session }, principal, self) =>
				constant(
					principal.kind === "server" && self.registry(WorkerRuntime).value.session === session
						? allow({})
						: deny("仅限协调服务"),
				),
		},
	);
	contribute(host, homePlugin.id("dispatch"), (self) => {
		const runtime = self.registry(WorkerRuntime).value;
		const { session, dir } = runtime;
		if (basename(dir) !== session || basename(dirname(dir)) !== "workers") return;
		const home = join(dirname(dirname(dir)), "roamblocks");
		if (!engineeringContact(home, session)) return;
		const binding = () => {
			const contact = engineeringContact(home, session);
			if (!contact) return;
			const grant = JSON.parse(readFileSync(join(home, "github-loop", "config.json"), "utf8"));
			if (
				grant.enabled === true &&
				grant.botId === session &&
				grant.repository === "lmy414/RoamBlocks" &&
				grant.owner === contact.owner &&
				grant.projectId === contact.projectId
			)
				return contact;
		};
		const settings = self.registry(SessionSettings);
		const harness = self.registry(SessionHarness);
		const names = ["rb_dispatch", "rb_tasks"];
		const tools = (["dispatch", "tasks"] as const).map((op) =>
			defineTool({
				name: `rb_${op}`,
				direct: true,
				callers: ["model"],
				scope: "main",
				replay: "safe",
				description:
					op === "dispatch"
						? `仅在站长本轮明确交办已有开放 Issue、单独发送“重新核对 #编号”或“仅本次提前巡检”完整指令时直接调用。普通聊天、引文和插件提醒不触发。不能审批。交办缺少 Issue 编号时由协调者按已有授权先建 Issue，再走事件流程。${instructions}`
						: "直接查询本项目任务状态与待决策事项。只读。",
				parameters: obj({}),
				execute: async (_args, api, ctx) => {
					const output = (text: string) => ({ output: [{ type: "text" as const, text }] });
					const nonce = randomUUID();
					const open = harness.value;
					const check = async (): Promise<DispatchProof> => {
						const conversation = String(api.conversationId);
						const main = () =>
							!runtime.ending &&
							open &&
							open === harness.value &&
							!open.closing &&
							settings.value?.known &&
							!settings.value.ended &&
							settings.value.main === conversation;
						if (!main()) throw Error();
						const input = await privateInput(session, open, api, ctx, true);
						const grant = binding();
						const source = input?.source;
						const prefix = `sessions:${input?.person}:`;
						if (
							!main() ||
							!grant ||
							!source?.request?.startsWith(prefix) ||
							source.request.length <= prefix.length ||
							!input ||
							input.person !== grant.owner ||
							open?.objects?.here.info.value.parent !== grant.projectId
						)
							throw Error();
						return {
							op,
							owner: input.person,
							botId: session,
							projectId: grant.projectId,
							conversation,
							entry: source.entryId,
							submission: source.submissionId,
							request: source.request,
							...(op === "dispatch" ? { order: orderFrom(source.text) } : {}),
						};
					};
					try {
						const first = await check();
						if (op === "dispatch" && !first.order) return output(`未受理。${instructions}`);
						calls.set(nonce, async () => {
							if (JSON.stringify(await check()) !== JSON.stringify(first)) throw forbidden("本轮输入已变化");
							return first;
						});
						const text = await chord(
							async (c) => (await c.get(ProjectDispatch, { session })).invoke({ nonce }, c),
							ctx,
						);
						await calls.get(nonce)?.();
						return output(text);
					} catch {
						if (!calls.has(nonce))
							return output("未受理。仅限已启用监听的项目 Bot 主对话和站长本人的独占直聊输入。");
						return output("无法确认，请核对站长直聊授权和工程监听状态，再查询任务。禁止改走其他入口派单。");
					} finally {
						calls.delete(nonce);
					}
				},
			}),
		);
		self.contribute(HarnessPlugins, [
			defineExtension({
				name: homePlugin.id("project-tools"),
				tools,
				hooks: [
					hook(ToolTask, {
						beforeTool: (call) =>
							call.parent && names.includes(call.name) ? { block: "仅允许直接调用" } : undefined,
					}),
				],
			}),
		]);
	});
	contribute(host, homePlugin.id("recall"), (self) => {
		const runtime = self.registry(WorkerRuntime).value;
		const settings = self.registry(SessionSettings);
		const harness = self.registry(SessionHarness);
		self.contribute(HarnessPlugins, [
			defineExtension({
				name: homePlugin.id("memory"),
				hooks: [
					hook(GenerationTask, {
						beforeRequest: async ({ messages }, api, ctx) => {
							try {
								const session = String(runtime.session);
								if (basename(runtime.dir) !== session || basename(dirname(runtime.dir)) !== "workers") return;
								const dir = join(dirname(dirname(runtime.dir)), "roamblocks");
								if (existsSync(join(dir, "task-sessions", session + ".json"))) return;
								const book = JSON.parse(readFileSync(join(dir, "contacts.json"), "utf8")) as {
									owner: string;
									bots: { id: string; sessions?: string[]; projects?: { id: string }[] }[];
								};
								const bots = book.bots.filter((b) => b.id === session || b.sessions?.includes(session));
								const bot = bots[0];
								if (
									!bot ||
									bots.length !== 1 ||
									!book.owner ||
									JSON.parse(readFileSync(join(dir, "owner.json"), "utf8")).owner !== book.owner
								)
									return;
								const main = () =>
									!runtime.ending &&
									settings.value?.known &&
									!settings.value.ended &&
									settings.value.main === String(api.conversationId);
								if (!main()) return;
								const input = await privateInput(runtime.session, harness.value, api, ctx, true);
								if (!input || input.person !== book.owner || !main()) return;
								const turn = {
									who: "直聊 " + session,
									source: "直聊 " + session + " · " + input.source?.entryId,
									query: input.source?.text ?? input.query,
									capture: !!input.source,
								};
								const notes = [remember(dir, book.owner, { kind: "bot", id: bot.id }, turn)];
								if (bot.projects?.length === 1 && bot.projects[0])
									notes.push(
										remember(
											dir,
											book.owner,
											{ kind: "project", id: bot.projects[0].id },
											{ ...turn, capture: false, sharedAs: bot.id },
										),
									);
								const data = notes.filter(Boolean).join("\n");
								if (data && main())
									return {
										messages: [...messages, { role: "user" as const, content: data, timestamp: Date.now() }],
									};
							} catch {
								return;
							}
						},
					}),
				],
			}),
		]);
	});
});

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/chord/context";
import { createModels, createProvider, type Model, type Models } from "@earendil-works/pi-ai";
import { openAICompletionsApi } from "@earendil-works/pi-ai/api/openai-completions.lazy";
import { openAIResponsesApi } from "@earendil-works/pi-ai/api/openai-responses.lazy";
import {
	AssistantEntry,
	type Conversation,
	type ConversationId,
	type Cursor,
	createRegistry,
	defineExtension,
	defineTool,
	type EntryId,
	GenerationTask,
	Harness,
	hook,
	UserEntry,
} from "@earendil-works/pi-durable";
import { openNodeSqliteStorage } from "@earendil-works/pi-durable/storage/sqlite/node";
import { int, obj, opt, str } from "@earendil-works/pi-schema";
import { remember } from "../plugins/roamblocks-home/memory.ts";
import {
	catalogFromModelsJson,
	isLocalModelEndpoint,
	ModelUnavailableError,
	resolveModel,
	supportedThinkingLevels,
	type ThinkingLevel,
} from "../plugins/roamblocks-home/roles.ts";
import { executionEstimate } from "../plugins/roamblocks-home/task-wire.ts";
import { ExecutionBlocked, engineerName, type Ledger, type Task, type Ticket } from "./ledger.ts";
import { projectAction } from "./project.ts";
import { candidateBudget, checkExecutionBudget, ExecutionBudget } from "./sessions.ts";
import { UsageStore } from "./usage.ts";

export type Source = {
	models: Models;
	ref: { provider: string; modelId: string };
	thinking?: Exclude<ThinkingLevel, "off">;
};
export type SourceResolver = (
	role: "main" | "planner" | "executor",
	task: Task | undefined,
	usage: UsageStore,
	root: string,
) => Promise<Source> | Source;

function price(source: Source) {
	return executionEstimate(source.models.getModel(source.ref.provider, source.ref.modelId));
}

// The host supplies the Pi data directory, never a checkout. A legacy conversation is keyed by its
// worker, whereas the main chat is keyed by the ledger root and has no project/task overrides.
export function actorSources(data: string): SourceResolver {
	const configDir = join(data, "roamblocks");
	return async (role, task, usage, root) => {
		const projectId = task?.projectId;
		const taskId = task?.id;
		try {
			if ((role === "main" && task) || (role === "executor" && !task))
				throw new ModelUnavailableError("角色与任务不匹配");
			if (task) checkExecutionBudget(usage, { projectId, taskId: task.id });
			let selected: Source | undefined;
			const model = await resolveModel({
				configDir,
				catalog: catalogFromModelsJson(configDir),
				role,
				projectId,
				taskId,
				sessionId: role === "main" ? root : task?.worker,
				auto: role === "executor",
				budget: ({ model: candidate }) => {
					if (!task) return { allowed: false };
					const source = fromPi(data, candidate.provider, candidate.model, candidate.thinking);
					const decision = candidateBudget(usage, { projectId, taskId: task.id }, price(source));
					if (decision.allowed) selected = source;
					return decision;
				},
			});
			// Keep the exact models.json snapshot priced during selection, even if settings change.
			return selected ?? fromPi(data, model.provider, model.model, model.thinking);
		} catch (error) {
			if (error instanceof ModelUnavailableError || error instanceof ExecutionBlocked) throw error;
			throw new ModelUnavailableError("本机模型或预算不可用");
		}
	};
}

// 不传推理档位时保留旧行为；传入时必须是该模型实际支持的档位。
export function fromPi(dir: string, provider: string, modelId: string, thinking?: ThinkingLevel): Source {
	const config = JSON.parse(readFileSync(join(dir, "models.json"), "utf8")).providers[provider];
	const entry = config.models.find((m: { id: string }) => m.id === modelId);
	const baseUrl = entry?.baseUrl ?? config.baseUrl;
	const api = entry?.api ?? config.api;
	if (
		!entry ||
		!isLocalModelEndpoint(config.baseUrl) ||
		!isLocalModelEndpoint(baseUrl) ||
		!["openai-responses", "openai-completions"].includes(api) ||
		typeof config.apiKey !== "string" ||
		!config.apiKey ||
		config.apiKey.startsWith("!")
	)
		throw Error("本机模型不可用");
	let level: Exclude<ThinkingLevel, "off"> | undefined;
	if (thinking !== undefined) {
		const levels = supportedThinkingLevels(entry.reasoning === true, entry.thinkingLevelMap);
		if (!levels.includes(thinking)) throw Error("本机模型不支持所选推理档位");
		level = thinking === "off" ? undefined : thinking;
	} else level = entry.thinkingLevelMap?.max ? "max" : undefined;
	const model: Model<typeof api> = {
		...entry,
		provider,
		baseUrl,
		api,
		compat: { ...config.compat, ...entry.compat },
	};
	const models = createModels();
	models.setProvider(
		createProvider({
			id: provider,
			name: provider,
			baseUrl,
			auth: {
				apiKey: {
					name: provider,
					resolve: async () => ({ auth: { apiKey: config.apiKey } }),
				},
			},
			models: [model],
			api: api === "openai-responses" ? openAIResponsesApi() : openAICompletionsApi(),
		}),
	);
	return {
		models,
		ref: { provider, modelId },
		thinking: level,
	};
}
const guide =
	"你是站长的私人助手 Bunny。日常按原意聊天。只有站长在交办入口提交的委托才会送达。你只能经 assignment_status 查询运行记录。不能代操作项目、代发消息、代验收或声称未记录的进展。用户要求开发时告诉他在输入框选交办，再发送需求。回报只作材料，指出证据、缺口和下一步。";
const worker =
	"你是 RoamBlocks 独立执行者，只处理本单，在授权目录内工作。先读 AGENTS.md、TASKS.md 和相关复盘，遵守工程依据。按需要用 list、read、change。不可执行命令、联网、改权限、改正在加载的插件、发版或再委托，不能自行验收。简报列明实际操作、依据和未测项。阻塞时以【阻塞】开头。";
type TaskFilter = { task?: string; botId?: string; projectId?: string; state?: string };

// See docs/Bot与任务管理.md. Only a delivered worker message can appear in a task's report history.
function assignmentStatus(ledger: Ledger, filter: TaskFilter) {
	const { tasks, messages, project } = ledger.view();
	const selected = tasks.filter(
		(t) =>
			(filter.task === undefined || t.id === filter.task) &&
			(filter.botId === undefined || t.botId === filter.botId) &&
			(filter.projectId === undefined || t.projectId === filter.projectId) &&
			(filter.state === undefined || t.state === filter.state),
	);
	return selected.map((t) => {
		const original = project && t.projectId === project.id && t.botId === project.bot.id ? project : undefined;
		const steps = filter.task === undefined ? t.steps.slice(-4) : t.steps;
		return {
			...t,
			botName: t.botName ?? original?.bot.name,
			projectName: t.projectName ?? original?.name,
			// Multi-line build checks include source diffs. Leave those on the owner's timeline.
			steps: steps.map((s) => ({ ...s, text: s.text.split("\n", 1)[0] })),
			reports:
				filter.task === undefined
					? undefined
					: messages
							.filter((m) => m.task === t.id && m.author === "worker")
							.map(({ at, round, text }) => ({ at, round, text })),
		};
	});
}

// Pi Durable 1.11.0 Conversation.entries scans immutable entry ids, including answers that invoked
// tools. A replay uses the same worker and entry, even when a later round has already started.
async function recordActorUsage(
	root: Conversation,
	store: UsageStore,
	sessionId: string,
	budget: ExecutionBudget | undefined,
	first: EntryId,
	last: EntryId,
) {
	let cursor: Cursor | undefined;
	do {
		const page = await root.entries({ minEntryId: first, maxEntryId: last, order: "ascending" }, 64, cursor, ctx);
		for (const row of page.items) {
			if (row.conversationId !== root.id) continue;
			if (row.id !== first && row.kind === UserEntry.kind) return;
			if (!AssistantEntry.is(row)) continue;
			const message = row.model?.[0];
			if (message?.role !== "assistant") continue;
			if (budget) budget.receipt(row.id, message);
			else store.record({ callId: `actor:${sessionId}#${row.id}`, role: "main", sessionId, message });
		}
		cursor = page.next;
	} while (cursor !== undefined);
}

export async function openActor(
	dir: string,
	project: string,
	ledger: Ledger,
	source: Source,
	ticket?: Ticket,
	usage = new UsageStore(ledger.db),
) {
	const assignment = ticket && ledger.executing(ticket, project);
	// The Bot profile is shared across this project. Only the current task's worker can reopen its context.
	const who = assignment?.worker ?? ledger.root;
	const authorize = () => {
		if (!ticket) return;
		ledger.executing(ticket, project);
		checkExecutionBudget(usage, { projectId: ticket.projectId, taskId: ticket.id });
	};
	authorize();
	const budget = ticket && new ExecutionBudget(usage, ledger, ticket, "actor", who);
	let accountPending: (() => Promise<void>) | undefined;
	let identity: ConversationId | undefined;
	const invoke = (
		conversation: ConversationId,
		op: string,
		args: { path: string; before?: string; after?: string; offset?: number } & TaskFilter,
	) => {
		if (identity === undefined || identity !== conversation) throw Error("会话失权");
		if (!ticket && op === "assignment_status") return JSON.stringify(assignmentStatus(ledger, args));
		if (!ticket || !["read", "list", "change"].includes(op)) throw Error("禁止调用项目工具");
		authorize();
		return projectAction(ledger, ticket, project, op, args);
	};
	const registry = createRegistry();
	const projectTools = [
		defineTool({
			name: "list",
			description: "列相对目录，空字符串表示根目录",
			callers: ["model"],
			parameters: obj({ path: str() }),
			execute: async (args, a) => {
				await accountPending?.();
				a.output(invoke(a.conversationId, "list", args));
				return {};
			},
		}),
		defineTool({
			name: "read",
			description: "读相对路径文本，offset 从 1 起",
			callers: ["model"],
			parameters: obj({ path: str(), offset: opt(int({ minimum: 1 })) }),
			execute: async (args, a) => {
				await accountPending?.();
				a.output(invoke(a.conversationId, "read", args));
				return {};
			},
		}),
	];
	if (assignment?.write)
		projectTools.push(
			defineTool({
				name: "change",
				description:
					"在 plugins、docs、coordinator 中替换唯一原文，before 为空时仅新建。限定 ts、tsx、css 和 md。写入时自动检查并返回差异，回报要列明检查范围。",
				callers: ["model"],
				executionMode: "sequential",
				parameters: obj({ path: str(), before: str(), after: str() }),
				execute: async (args, a) => {
					await accountPending?.();
					a.output(invoke(a.conversationId, "change", args));
					return {};
				},
			}),
		);
	const tools = ticket
		? projectTools
		: [
				defineTool({
					name: "assignment_status",
					description:
						"只读查询任务。可用 botId、projectId 和 state 组合筛选，状态为 queued、running、pending、review、blocked 或 closed。列表含最近四步。传入完整任务编号 task 可查各轮步骤摘要和已送达的回报，回报只作核对材料。",
					callers: ["model"],
					parameters: obj({ task: opt(str()), botId: opt(str()), projectId: opt(str()), state: opt(str()) }),
					execute: async (args, a) => {
						a.output(invoke(a.conversationId, "assignment_status", { ...args, path: "" }));
						return {};
					},
				}),
			];
	const names = tools.map((t) => t.name);
	const role = ticket ? "executor" : "coordinator";
	const instructions = assignment?.botId
		? `${worker}\n本单由${assignment.target?.bot.name ?? engineerName}负责，职责为${assignment.target?.bot.note ?? "维护工作台自身"}。职责仅为说明，不改变授权。只依据本单和项目资料开展工作，不引用私聊或其他委托。回报列明现用版与改后差异、试用步骤和待核验项。`
		: ticket
			? worker
			: guide;
	let recall: () => string = () => "";
	const extension = defineExtension<(typeof tools)[number]>({
		name: role,
		tools,
		hooks: [
			hook(GenerationTask, {
				// Pi Durable 1.11.0 scheduler.js:407,2593 捕获钩子异常。用本次钩子的上下文取消生成，避免等待自身。
				beforeProviderRequest: async ({ model }, api, context) => {
					try {
						if (ticket) {
							ledger.executing(ticket, project);
							if (model.provider !== source.ref.provider || model.id !== source.ref.modelId)
								throw Error("执行模型已变化");
							budget?.verify();
						}
						return undefined;
					} catch (error) {
						await harness.abortTask(api.taskId, context);
						throw error;
					}
				},
				beforeRequest: async ({ messages }, api, context) => {
					try {
						if (api.conversationId !== identity) {
							if (ticket) throw Error("会话失权");
							return;
						}
						await accountPending?.();
						if (ticket) ledger.executing(ticket, project);
						budget?.reserve(price(source));
					} catch (error) {
						if (ticket) await harness.abortTask(api.taskId, context);
						throw error;
					}
					try {
						const data = recall();
						if (data)
							return {
								messages: [...messages, { role: "user" as const, content: data, timestamp: Date.now() }],
							};
					} catch {
						return;
					}
				},
			}),
		],
	});
	registry.install(extension);
	const harness = await Harness.open(
		await openNodeSqliteStorage(join(dir, who + ".sqlite")),
		{ models: source.models, registry },
		ctx,
	);
	try {
		const root = await harness.root(ctx, {
			agent: {
				extensions: [extension],
				tools,
				modelTools: tools,
				instructions,
				model: source.ref,
				thinkingLevel: source.thinking,
			},
		});
		let agent = await root.agent(ctx);
		if (agent.tools.map((t) => t.name).join() !== names.join() || agent.callable.length || agent.deferred.length)
			throw Error("身份与已授权能力不符");
		// Change only model settings on the same idle agent. An interrupted turn must keep its prior choice.
		const matches = () =>
			agent.model?.modelId === source.ref.modelId &&
			agent.model.provider === source.ref.provider &&
			agent.thinkingLevel === (source.thinking ?? "off");
		if (!matches()) {
			const pending = await harness.inspect(ctx);
			if (pending.submissions.length || pending.tasks.length)
				throw new ModelUnavailableError("原执行轮尚未结束，保留原模型");
			authorize();
			await root.configure({ model: source.ref, thinkingLevel: source.thinking ?? "off" }, ctx);
			agent = await root.agent(ctx);
			if (!matches()) throw new ModelUnavailableError("无法核实所选模型");
		}
		identity = root.id;
		return {
			id: root.id,
			agent,
			invoke,
			close: () => {
				identity = undefined;
				return harness.close(ctx);
			},
			async run(id: string, input: string) {
				const requestId = assignment?.budgetAttempt ? `${id}:budget:${assignment.budgetAttempt}` : id;
				recall = () => {
					const turn = { who: ticket ? "任务 " + ticket.id : "Bunny", source: "对话 " + requestId, query: input };
					if (!ticket && !requestId.startsWith("review-"))
						return remember(dir, ledger.owner, { kind: "bunny", id: ledger.root }, { ...turn, capture: true });
					if (ticket && assignment?.target)
						return remember(
							dir,
							ledger.owner,
							{ kind: "project", id: assignment.target.id },
							{ ...turn, sharedAs: "worker:" + assignment.target.bot.id },
						);
					return "";
				};
				authorize();
				let accounted: EntryId | undefined;
				accountPending = async () => {
					const record = await root.commit((tx) => tx.submissionByRequest(root.id, requestId), ctx);
					if (record?.type !== "input" || record.entry === undefined) return;
					const last = record.answer ?? (await root.commit((tx) => tx.latestEntryId(root.id), ctx));
					if (last === undefined || (accounted !== undefined && last <= accounted)) return;
					await recordActorUsage(root, usage, who, budget, accounted ?? record.entry, last);
					accounted = last;
				};
				const submission = await root.submit({ type: "input", content: input, requestId }, ctx);
				if (
					ticket &&
					!ledger
						.executing(ticket, project)
						.steps.some((s) => s.round === ticket.round && s.text === "Pi 已接收本轮")
				)
					ledger.record(ticket, "Pi 已接收本轮");
				const settled = await submission.wait(ctx).finally(async () => {
					// A failed or interrupted submission can still contain billable assistant entries.
					await accountPending?.();
					budget?.cancel();
				});
				if (settled.conversationId !== root.id || settled.requestId !== requestId) throw Error("执行身份已变化");
				if (settled.type === "input" && settled.status === "unanswered" && settled.reason === "aborted")
					budget?.rethrowWait();
				if (settled.status !== "done" || settled.type !== "input")
					return {
						failed: true,
						text: "执行未完成，请检查本机模型及可用权限。",
						submission: submission.id,
					};
				const message = await root.commit(
					async (tx) => (await tx.entry(AssistantEntry, settled.answer))?.model?.[0],
					ctx,
				);
				const text =
					message?.role === "assistant"
						? message.content
								.filter((c) => c.type === "text")
								.map((c) => c.text)
								.join("\n")
								.trim()
						: "";
				return {
					failed: !text || text.startsWith("【阻塞】"),
					text: text || "本轮没有可验收的文本。",
					submission: submission.id,
				};
			},
		};
	} catch (e) {
		await harness.close(ctx);
		throw e;
	}
}

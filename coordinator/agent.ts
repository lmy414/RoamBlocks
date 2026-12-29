import { readFileSync } from "node:fs";
import { join } from "node:path";
import { BACKGROUND_CONTEXT as ctx } from "@earendil-works/chord/context";
import { createModels, createProvider, type Model, type Models } from "@earendil-works/pi-ai";
import { openAICompletionsApi } from "@earendil-works/pi-ai/api/openai-completions.lazy";
import { openAIResponsesApi } from "@earendil-works/pi-ai/api/openai-responses.lazy";
import {
	AssistantEntry,
	type ConversationId,
	createRegistry,
	defineExtension,
	defineTool,
	GenerationTask,
	Harness,
	hook,
} from "@earendil-works/pi-durable";
import { openNodeSqliteStorage } from "@earendil-works/pi-durable/storage/sqlite/node";
import { int, obj, opt, str } from "@earendil-works/pi-schema";
import { remember } from "../plugins/roamblocks-home/memory.ts";
import { engineerName, type Ledger, type Ticket } from "./ledger.ts";
import { projectAction } from "./project.ts";

export type Source = {
	models: Models;
	ref: { provider: string; modelId: string };
	thinking?: "max";
};
export function fromPi(dir: string, provider: string, modelId: string): Source {
	const config = JSON.parse(readFileSync(join(dir, "models.json"), "utf8")).providers[provider];
	const entry = config.models.find((m: { id: string }) => m.id === modelId);
	const baseUrl = config.baseUrl;
	const api = entry?.api ?? config.api;
	if (
		!entry ||
		!/^http:\/\/127\.0\.0\.1:\d+\/v1\/?$/.test(baseUrl) ||
		!["openai-responses", "openai-completions"].includes(api) ||
		typeof config.apiKey !== "string" ||
		!config.apiKey ||
		config.apiKey.startsWith("!")
	)
		throw Error("本机模型不可用");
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
		thinking: entry.thinkingLevelMap?.max ? "max" : undefined,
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

export async function openActor(dir: string, project: string, ledger: Ledger, source: Source, ticket?: Ticket) {
	const assignment = ticket && ledger.executing(ticket, project);
	// The Bot profile is shared across this project. Only the current task's worker can reopen its context.
	const who = assignment?.worker ?? ledger.root;
	let identity: ConversationId | undefined;
	const invoke = (
		conversation: ConversationId,
		op: string,
		args: { path: string; before?: string; after?: string; offset?: number } & TaskFilter,
	) => {
		if (identity === undefined || identity !== conversation) throw Error("会话失权");
		if (!ticket && op === "assignment_status") return JSON.stringify(assignmentStatus(ledger, args));
		if (!ticket || !["read", "list", "change"].includes(op)) throw Error("禁止调用项目工具");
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
				beforeRequest: ({ messages }, api) => {
					if (api.conversationId !== identity) return;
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
		const agent = await root.agent(ctx);
		if (
			agent.tools.map((t) => t.name).join() !== names.join() ||
			agent.callable.length ||
			agent.deferred.length ||
			agent.model?.modelId !== source.ref.modelId ||
			agent.model?.provider !== source.ref.provider
		)
			throw Error("身份与已授权能力不符");
		identity = root.id;
		return {
			id: root.id,
			agent,
			invoke,
			close: () => {
				identity = undefined;
				return harness.close(ctx);
			},
			async run(requestId: string, input: string) {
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
				const submission = await root.submit({ type: "input", content: input, requestId }, ctx);
				if (
					ticket &&
					!ledger
						.executing(ticket, project)
						.steps.some((s) => s.round === ticket.round && s.text === "Pi 已接收本轮")
				)
					ledger.record(ticket, "Pi 已接收本轮");
				const settled = await submission.wait(ctx);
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

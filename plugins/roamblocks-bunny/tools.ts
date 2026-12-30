import {
	arr,
	bool,
	type Context,
	checkValue,
	int,
	type JsonValue,
	obj,
	oneOf,
	opt,
	type Schema,
	type Static,
	str,
	unknown,
} from "@earendil-works/pi-roam/v1";
import { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import type { ToolExecutionApi } from "@earendil-works/pi-roam/v1/worker";
import { answered, defineTool } from "@earendil-works/pi-roam/v1/worker/harness";
import { memoryTools } from "./memory-tools.ts";
import type { Assignment } from "./queue.ts";
import { DeliveryUnknown, dispatch, resolveAgent, stop } from "./transport.ts";
import type { Coordinator, Store } from "./worker.ts";
import { TaskTrees } from "./worktree.ts";

const id = str({ min: 1 });
const round = int({ min: 1 });
const requestId = opt(id);
const space = opt(id);
const taskKey = { id, round };
const decision = { ...taskKey, note: id };

class ToolError extends Error {}

function validateModel(model: ModelChoice, api: ToolExecutionApi) {
	if (checkValue(ModelChoice, model) || !model.provider.trim() || !model.model.trim()) {
		throw new ToolError("请指定有效的模型、提供方和思考等级。");
	}
	const available = api.models.getModel(model.provider, model.model);
	if (
		!available ||
		available.thinkingLevelMap?.[model.thinking] === null ||
		(available.reasoning === false && model.thinking !== "off")
	) {
		throw new ToolError("当前会话不支持指定的模型或思考等级，请核对模型设置。");
	}
}

function requireNote(note: string) {
	if (!note.trim() || note.includes("\0") || !note.isWellFormed()) throw new ToolError("请填写有效的具体依据。");
}

export type Tool = <S extends Schema<object>>(
	name: string,
	description: string,
	parameters: S,
	run: (args: Static<S>, store: Store, api: ToolExecutionApi, context: Context) => unknown,
) => ReturnType<typeof defineTool>;

export function bunnyTools(coordinator: Coordinator) {
	function available(api: ToolExecutionApi) {
		return coordinator.main(api.conversationId) && coordinator.enabled();
	}

	async function local(api: ToolExecutionApi, context: Context, repo?: string) {
		const at = await coordinator.location(api.conversationId, context);
		if (!at || (repo !== undefined && at.folder !== repo)) throw new ToolError("请核对当前主对话的本机仓库位置。");
		return at;
	}

	async function verifyWorker(
		task: Assignment,
		folder: string,
		api: ToolExecutionApi,
		context: Context,
		idle = false,
	) {
		const { machine } = await local(api, context, task.repo);
		const result = await api.executeTool("pi__subagents__tools__list", { archived: true }, context);
		const output = result.structuredOutput as {
			agents?: {
				name: string;
				conversation: string;
				state: string;
				location?: { machine: string; folder: string };
			}[];
		};
		const matches = output?.agents?.filter((agent) => agent.name === task.workerName);
		const worker = matches?.[0];
		if (
			result.isError ||
			matches?.length !== 1 ||
			!worker ||
			worker.conversation !== task.conversation ||
			worker.location?.machine !== machine ||
			worker.location.folder !== folder ||
			(idle && !["idle", "stopped", "failed"].includes(worker.state))
		) {
			throw new ToolError("无法确认执行者身份、位置或结束状态。");
		}
	}

	async function pump({ queue, spaces, db }: Store, api: ToolExecutionApi, context: Context) {
		let sent = 0;
		let failed = 0;
		let uncertain = 0;
		while (available(api) && !context.abortSignal?.aborted) {
			const task = queue.claim();
			if (!task) break;
			let result: Awaited<ReturnType<typeof dispatch>>;
			try {
				const current = spaces.spaceGet(task.space);
				if (task.target && !current.sessions.includes(task.target)) throw new ToolError("目标会话已解绑。");
				let folder: string | undefined;
				if (task.worktree) {
					if (!task.repo || task.target) throw new ToolError("工作树任务缺少有效的本机仓库。");
					await local(api, context, task.repo);
					const tree = await new TaskTrees(db).prepare(task.id, task.repo);
					folder = tree.folder;
					if (task.conversation) await verifyWorker(task, folder, api, context);
					await local(api, context, task.repo);
					const current = queue.get(task.id);
					if (current.status !== "dispatching" || current.round !== task.round)
						throw new ToolError("任务状态已变动。");
				}
				result = await dispatch(task, api, context, coordinator.session, folder);
			} catch (error) {
				if (queue.get(task.id).status !== "dispatching") break;
				if (error instanceof DeliveryUnknown) {
					queue.uncertain(task.id, task.round, "派发结果不明，请核实原生记录后登记送达结论。");
					uncertain++;
				} else {
					queue.dispatchFailed(
						task.id,
						task.round,
						error instanceof ToolError ? error.message : "派发失败，请核对任务状态后再决定是否续派。",
					);
					failed++;
				}
				continue;
			}
			try {
				queue.sent(task.id, task.round, result.conversation);
				sent++;
			} catch {
				queue.uncertain(task.id, task.round, "派发回执未能入账，请核实原生记录。");
				uncertain++;
			}
		}
		return { sent, failed, uncertain, queued: queue.pendingSummary().queued };
	}

	function tool<S extends Schema<object>>(
		name: string,
		description: string,
		parameters: S,
		run: (args: Static<S>, store: Store, api: ToolExecutionApi, context: Context) => unknown,
	) {
		return defineTool({
			name: `rb__bunny__${name}`,
			description,
			parameters,
			scope: "main",
			structuredOutputSchema: unknown(),
			async execute(args, api, context) {
				try {
					if (!coordinator.main(api.conversationId)) throw new ToolError("仅限当前主对话。");
					if (name !== "enable" && !coordinator.enabled()) throw new ToolError("请先在当前主对话启用总管。");
					if (checkValue(parameters, args)) throw new ToolError("请检查工具参数。");
					if (
						(name.startsWith("memory_") || name === "worktree_release") &&
						!(await coordinator.input(api, context))
					)
						throw new ToolError("此操作仅限站长本人独享的私有会话及当前直接输入。");
					context.abortSignal?.throwIfAborted();
					if (!coordinator.main(api.conversationId) || (name !== "enable" && !available(api)))
						throw new ToolError("总管已切换或关闭。");
					const result = await coordinator.use((store) => run(args, store, api, context));
					return answered(result as JsonValue);
				} catch (error) {
					const text =
						error instanceof ToolError
							? error.message
							: "总管操作未完成。请检查参数和任务状态，涉及派发时先核实送达情况。";
					return { isError: true, output: [{ type: "text", text }] };
				}
			},
		});
	}

	return [
		...memoryTools(tool),
		tool(
			"enable",
			"按站长授权启用总管。model 设置临时执行者默认模型，省略时保留设置，首次缺省继承 Pi。仅按站长明确授权设 recall 为 true 开启个人全局自动回忆，false 关闭。",
			obj({ model: opt(ModelChoice), recall: opt(bool()) }),
			async ({ model, recall }, { db }, api, context) => {
				if (model) validateModel(model, api);
				if (recall === true) {
					const input = await coordinator.input(api, context);
					if (!input || !coordinator.main(api.conversationId))
						throw new ToolError("自动回忆仅限站长独享的私人会话。");
					db.prepare("INSERT OR REPLACE INTO bunny_recall VALUES (1, ?, ?)").run(api.conversationId, input.person);
				} else if (recall === false) db.exec("DELETE FROM bunny_recall");
				return coordinator.setEnabled(db, true, model);
			},
		),
		tool("disable", "关闭总管功能，暂停回报收集和后续派发。", obj({}), (_, { db }) =>
			coordinator.setEnabled(db, false),
		),
		tool("space_create", "新建事项。", obj({ name: id, context: opt(str()), requestId }), (args, { spaces }, api) =>
			spaces.spaceCreate({ ...args, requestId: args.requestId ?? String(api.taskId) }),
		),
		tool("space_list", "列出事项。", obj({}), (_, { spaces }) => spaces.spaceList()),
		tool("space_get", "查看事项、已绑定会话和版本。", obj({ id }), ({ id }, { spaces }) => spaces.spaceGet(id)),
		tool("space_brief", "查看指定事项的简报和近期约定。", obj({ id }), ({ id }, { spaces }) => spaces.brief(id)),
		tool(
			"space_update",
			"修改事项名称或背景。可指定预期版本。",
			obj({ id, name: opt(id), context: opt(str()), revision: opt(int()) }),
			(args, { spaces }) => spaces.spaceUpdate(args),
		),
		tool(
			"space_link",
			"按授权绑定既有 BOT 会话。remove 为 true 时解绑。",
			obj({ id, session: id, remove: opt(bool()) }),
			(args, { spaces }) => spaces.link(args),
		),
		tool(
			"ledger_add",
			"记录约定、纠正、待答问题或背景缺口。expiresAt 为毫秒时间戳。",
			obj({
				space,
				kind: oneOf("constraint", "correction", "open_question", "context_gap"),
				text: id,
				expiresAt: opt(int()),
				supersedes: opt(id),
				requestId,
			}),
			(args, { spaces }, api) => spaces.ledgerAdd({ ...args, requestId: args.requestId ?? String(api.taskId) }),
		),
		tool("ledger_list", "列出有效约定。指定事项时同时返回全局约定。", obj({ space }), ({ space }, { spaces }) =>
			spaces.ledgerList(space),
		),
		tool("ledger_close", "关闭一项约定并记下原因。", obj({ id, note: id }), (args, { spaces }) =>
			spaces.ledgerClose(args),
		),
		tool(
			"assignment_create",
			"按明确授权建单并按队列派发。既有 BOT 使用已绑定的 target 和原设置。仅获准的临时子代理可用 worktree: true 创建当前本机仓库的独立工作树。临时子代理优先用本单 model，其次用总管默认模型，缺省继承 Pi。",
			obj({
				space: id,
				title: id,
				content: id,
				userWords: id,
				doneWhen: arr(id, { min: 1 }),
				role: opt(oneOf("worker", "verifier", "explore", "mavis")),
				target: opt(id),
				model: opt(ModelChoice),
				reviewOf: opt(id),
				worktree: opt(bool()),
				requestId,
			}),
			async (args, store, api, context) => {
				const current = store.spaces.spaceGet(args.space);
				if (args.target && !current.sessions.includes(args.target))
					throw new ToolError("目标会话未绑定到当前事项。");
				if (args.target && args.model) throw new ToolError("既有 BOT 使用原会话设置，请省略 model。");
				const model = args.target ? undefined : (args.model ?? coordinator.defaultModel(store.db));
				if (model) validateModel(model, api);
				if (args.worktree && args.target) throw new ToolError("仅临时子代理可使用任务工作树。");
				const repo = args.worktree ? (await local(api, context)).folder : undefined;
				const task = store.queue.create({
					...args,
					...(model ? { model } : {}),
					...(repo ? { repo } : {}),
					requestId: args.requestId ?? String(api.taskId),
				});
				await pump(store, api, context);
				return store.queue.get(task.id);
			},
		),
		tool("assignment_list", "列出任务，可按事项筛选。", obj({ space }), ({ space }, { queue }) => queue.list(space)),
		tool("assignment_summary", "查看任务和事件记录。", obj({ id }), ({ id }, { queue }) => ({
			task: queue.get(id),
			events: queue.events(id),
		})),
		tool(
			"assignment_review",
			"核实交付后验收或退回，退回后需明确续派。",
			obj({ ...decision, accept: bool() }),
			async (args, store, api, context) => {
				const task = store.queue.review(args);
				await pump(store, api, context);
				return task;
			},
		),
		tool(
			"assignment_send",
			"按授权向同一执行者续派下一轮。",
			obj({ ...taskKey, content: id, requestId }),
			async (args, store, api, context) => {
				const current = store.queue.get(args.id);
				if (current.target && !store.spaces.spaceGet(current.space).sessions.includes(current.target))
					throw new ToolError("目标会话未绑定到当前事项。");
				const task = store.queue.resume({ ...args, requestId: args.requestId ?? String(api.taskId) });
				await pump(store, api, context);
				return store.queue.get(task.id);
			},
		),
		tool(
			"assignment_cancel",
			"仅取消本地任务记录。",
			obj(decision),
			async ({ id, round, note }, store, api, context) => {
				const task = store.queue.cancel(id, round, note);
				await pump(store, api, context);
				return task;
			},
		),
		tool(
			"assignment_reconcile",
			"根据核实依据登记待核查任务的送达结果。仅处理指定轮次，不触发派发。",
			obj({ ...decision, delivered: bool() }),
			async ({ id, round, delivered, note }, { queue, db }, api, context) => {
				requireNote(note);
				const task = queue.get(id);
				if (task.status !== "uncertain" || task.round !== round) throw new ToolError("仅可核实当前待核查轮次。");
				if (!delivered) return queue.dispatchFailed(id, round, note);
				try {
					const conversation = task.target ? undefined : await resolveAgent(task, api, context);
					if (task.worktree) {
						const tree = await new TaskTrees(db).inspect(id);
						await verifyWorker({ ...task, conversation }, tree.folder, api, context);
					}
					if (!available(api)) throw new ToolError("总管已切换或关闭。");
					return queue.sent(id, round, conversation, note);
				} catch {
					throw new ToolError("送达核实未完成，请核对任务身份和原生记录。");
				}
			},
		),
		tool(
			"assignment_stop",
			"获准后停止当前轮次的临时子代理。",
			obj(decision),
			async ({ id, round, note }, store, api, context) => {
				requireNote(note);
				const task = store.queue.get(id);
				if (
					task.target ||
					!task.conversation ||
					task.round !== round ||
					!["running", "waiting_approval", "waiting_answer"].includes(task.status)
				)
					throw new ToolError("仅可停止当前轮次的活动临时子代理。");
				await stop(task, api, context);
				const stopped = store.queue.stop(id, round, note);
				await pump(store, api, context);
				return stopped;
			},
		),
		tool("worktree_list", "列出本总管登记的任务工作树。", obj({}), (_, { db }) => new TaskTrees(db).list()),
		tool(
			"worktree_inspect",
			"核对指定任务工作树的变更和提交。",
			obj({ id }),
			async ({ id }, { queue, db }, api, context) => {
				const task = queue.get(id);
				if (!task.worktree || !task.repo) throw new ToolError("任务未绑定工作树。");
				await local(api, context, task.repo);
				return new TaskTrees(db).inspect(id);
			},
		),
		tool(
			"worktree_release",
			"仅按站长明确授权释放已结束任务的干净工作树，保留分支。",
			obj({ id }),
			async ({ id }, { queue, db }, api, context) => {
				const task = queue.get(id);
				const trees = new TaskTrees(db);
				const tree = trees.get(id);
				if (
					!task.worktree ||
					!task.repo ||
					!tree ||
					!["completed", "cancelled", "stopped", "denied"].includes(task.status)
				)
					throw new ToolError("仅可释放已结束任务的工作树。");
				if (tree.status === "released") return tree;
				await local(api, context, task.repo);
				if (!task.conversation) throw new ToolError("未核实执行者身份，不能释放工作树。");
				await verifyWorker(task, tree.folder, api, context, true);
				const open = coordinator.harness.value;
				if (!open || open.closing) throw new ToolError("无法核对执行者状态。");
				const live = await open.durable.inspect(context);
				if (
					live.tasks.some(({ record }) => String(record.conversationId) === task.conversation) ||
					live.submissions.some(({ conversationId }) => String(conversationId) === task.conversation)
				)
					throw new ToolError("执行者仍有未结束的工作。");
				await local(api, context, task.repo);
				if (queue.get(id).status !== task.status) throw new ToolError("任务状态已变动。");
				return trees.release(id);
			},
		),
		tool(
			"sync",
			"按授权继续派发队列中的任务，返回发送、失败、待核实和排队数量。",
			obj({}),
			(_, store, api, context) => pump(store, api, context),
		),
	];
}

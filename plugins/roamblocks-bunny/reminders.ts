import { randomUUID } from "node:crypto";
import { int, type JsonValue, obj, opt, type Schema, type Static, str, unknown } from "@earendil-works/pi-roam/v1";
import { inputDraft } from "@earendil-works/pi-roam/v1/harness";
import {
	defineDoc,
	defineSignal,
	defineTask,
	type TaskId,
	type ToolExecutionApi,
	type Tx,
} from "@earendil-works/pi-roam/v1/worker";
import { answered, defineTool } from "@earendil-works/pi-roam/v1/worker/harness";
import { bunnyPlugin } from "./plugin.ts";
import type { Coordinator } from "./worker.ts";

const cancel = defineSignal({ name: bunnyPlugin.id("cancel-reminder"), version: 1, schema: obj({}) });
const key = "cancel";
type Reminder = {
	id: string;
	at: number;
	text: string;
	status: "scheduled" | "cancelled" | "queued" | "blocked" | "failed";
	requestId: string;
	task: number;
};
const remindersDoc = defineDoc<{ rows: Reminder[] }>({
	kind: bunnyPlugin.id("reminders"),
	version: 1,
	scope: "conversation",
	history: "latest",
	fork: "initial",
	initial: () => ({ rows: [] }),
	checkpointWhen: () => true,
});

function view({ id, at, text, status }: Reminder) {
	return { id, at, text, status };
}

function finish(rows: Reminder[], id: string, status: "cancelled" | "failed") {
	const row = rows.find((r) => r.id === id);
	if (row?.status === "scheduled") row.status = status;
}

export function reminders(coordinator: Coordinator) {
	const allowed = (id: number) => coordinator.main(id) && coordinator.enabled();
	const task = defineTask<{ id: string; at: number }, { phase: "wait" | "deliver" }, null>({
		name: bunnyPlugin.id("reminder"),
		version: 1,
		initial: () => ({ phase: "wait" }),
		phases: {
			wait: ({ input }, runtime, context) =>
				runtime.commit(
					() => ({
						status: "sleeping",
						until: input.at,
						signals: [cancel.key(key)],
						checkpoint: { phase: "deliver" },
					}),
					context,
				),
			deliver: async ({ input }, runtime, context) => {
				const main = runtime.conversationId;
				try {
					await coordinator.ready(context);
					const conversation = await runtime.conversation(main, context);
					const { model } = await runtime.agent(context);
					const available = model && runtime.models.getModel(model.provider, model.modelId);
					await runtime.commit(async (tx) => {
						const { rows } = await tx.doc(remindersDoc, main);
						const row = rows.find((r) => r.id === input.id);
						if (row?.status === "scheduled") {
							if (!conversation || !available || !allowed(main)) row.status = "blocked";
							else {
								await conversation.admit(tx, {
									...inputDraft(
										{ kind: "plugin", plugin: bunnyPlugin.name, name: "总管提醒" },
										`一次性跟进提醒（仅供核对，不构成授权）\n${row.text}`,
										[],
									),
									whenBusy: "followUp",
									requestId: `bunny:reminder:${row.id}`,
								});
								row.status = "queued";
							}
						}
						return { status: "terminal", outcome: { status: "completed", result: null } };
					}, context);
				} catch (error) {
					// Shutdown leaves the task for Durable to resume. An admission failure rolls back the whole commit.
					if (runtime.signal.aborted) throw error;
					await runtime.commit(async (tx) => {
						const { rows } = await tx.doc(remindersDoc, main);
						finish(rows, input.id, "failed");
						return { status: "terminal", outcome: { status: "completed", result: null } };
					}, context);
				}
			},
		},
		abort: ({ input }, runtime, context) =>
			runtime.commit(async (tx) => {
				const { rows } = await tx.doc(remindersDoc, runtime.conversationId);
				finish(rows, input.id, "cancelled");
				return { status: "terminal", outcome: { status: "aborted" } };
			}, context),
	});

	function tool<S extends Schema<object>>(
		name: string,
		description: string,
		parameters: S,
		run: (args: Static<S>, rows: Reminder[], tx: Tx, api: ToolExecutionApi) => JsonValue | Promise<JsonValue>,
	) {
		return defineTool({
			name: `rb__bunny__reminder_${name}`,
			description,
			parameters,
			scope: "main",
			structuredOutputSchema: unknown(),
			async execute(args, api, context) {
				try {
					const value = await api.commit(async (tx) => {
						const { rows } = await tx.doc(remindersDoc, api.conversationId);
						if (!allowed(api.conversationId)) throw new Error("总管未启用");
						return run(args, rows, tx, api);
					}, context);
					return answered(value);
				} catch {
					return {
						isError: true,
						output: [
							{ type: "text", text: "提醒操作未完成。请检查主对话、启用状态和参数，重试前先核对提醒列表。" },
						],
					};
				}
			},
		});
	}
	const id = str({ min: 1, max: 128 });
	return {
		tasks: [task],
		tools: [
			tool(
				"create",
				"仅按站长明确授权创建一次性跟进提醒。at 为未来 Unix 毫秒。到期可能唤醒模型，仅在 Pi 可用且总管已启用时回到本主对话。重试请复用 requestId。",
				obj({ at: int({ min: 1 }), text: str({ min: 1, max: 2000 }), requestId: opt(id) }),
				async (args, rows, tx, api) => {
					const requestId = args.requestId ?? `task:${api.taskId}`;
					const old = rows.find((r) => r.requestId === requestId);
					if (old) {
						if (old.at !== args.at || old.text !== args.text) throw new Error("提醒请求冲突");
						return view(old);
					}
					if (
						!args.text.trim() ||
						!Number.isSafeInteger(args.at) ||
						args.at <= api.now() ||
						args.at > 8640000000000000
					)
						throw new Error("提醒参数无效");
					if (rows.filter((r) => r.status === "scheduled").length >= 16) throw new Error("待提醒数量已达上限");
					const id = randomUUID();
					const taskId = await tx.createTask(
						task,
						{ id, at: args.at },
						{ ownership: { kind: "conversation" }, conversationId: api.conversationId, background: true },
					);
					const row: Reminder = { id, at: args.at, text: args.text, requestId, task: taskId, status: "scheduled" };
					rows.push(row);
					return view(row);
				},
			),
			tool(
				"list",
				"查看本主对话的提醒。queued 表示已入队，blocked 表示到期时不可用，failed 表示处理失败。",
				obj({}),
				(_, rows) => rows.map(view),
			),
			tool("cancel", "取消尚未入队的提醒，重复调用返回当前状态。", obj({ id }), async ({ id }, rows, tx) => {
				const row = rows.find((r) => r.id === id);
				if (!row) throw new Error("提醒不存在");
				if (row.status === "scheduled") {
					await tx.signal(row.task as TaskId, cancel, key, {});
					row.status = "cancelled";
				}
				return view(row);
			}),
		],
	};
}

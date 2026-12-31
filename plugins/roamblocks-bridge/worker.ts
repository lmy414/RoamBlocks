import { existsSync } from "node:fs";
import { dirname, join } from "node:path";
import {
	allow,
	constant,
	contribute,
	defineFacet,
	deny,
	forbidden,
	obj,
	opt,
	str,
	until,
	type Context,
} from "@earendil-works/pi-roam/v1";
import {
	chord,
	defineExtension,
	GenerationTask,
	hook,
	ToolTask,
	WorkerRuntime,
} from "@earendil-works/pi-roam/v1/worker";
import {
	defineTool,
	HarnessPlugins,
	SessionHarness,
	SessionSettings,
} from "@earendil-works/pi-roam/v1/worker/harness";
import { Receipt, Task } from "./contract.ts";
import { bridgePlugin } from "./plugin.ts";

export default defineFacet((host) => {
	host.serve(
		Receipt,
		({ session }, _principal, _admitted, self) => {
			const harness = self.registry(SessionHarness);
			return {
				get: async ({ request }, ctx) => {
					const h = await until(harness, Boolean, ctx);
					if (!h || h.closing) throw forbidden("会话不可用");
					await h.ready(ctx);
					const main = await h.durable.root(ctx);
					const agent = await main.agent(ctx);
					if (
						!["mio_read", "mio_list", "mio_replace"].every((name) =>
							agent.tools.some((tool) => tool.name === name),
						)
					)
						throw forbidden("Mio 限权工具未就绪");
					const found = await main.commit((tx) => tx.submissionByRequest(main.id, request), ctx);
					if (
						!found ||
						found.requestId !== request ||
						found.type !== "input" ||
						found.conversationId !== main.id
					)
						return null;
					if (found.status !== "done") return { status: found.status };
					const rows = [];
					let cursor;
					do {
						const page = await main.entries(
							{ minEntryId: found.entry, maxEntryId: found.answer, order: "ascending" },
							64,
							cursor,
							ctx,
						);
						for (const entry of page.items) {
							if (entry.conversationId !== main.id || entry.model?.[0]?.role !== "assistant") continue;
							const message = entry.model[0];
							rows.push({
								id: entry.id,
								provider: message.provider,
								model: message.model,
								usage: message.usage,
								durationMs: message.durationMs ?? 0,
								thinking: message.thinkingLevel ?? "off",
							});
						}
						cursor = page.next;
					} while (cursor !== undefined);
					const output = await main.commit((tx) => tx.entry(found.answer), ctx);
					const final = output?.model?.[0];
					if (final?.role !== "assistant" || final.stopReason !== "stop") throw forbidden("回复不可核实");
					return {
						status: "done",
						rows,
						text: final.content
							.filter((part) => part.type === "text")
							.map((part) => part.text)
							.join("\n"),
					};
				},
			};
		},
		{
			admit: ({ session }, principal, self) =>
				constant(
					principal.kind === "server" && self.registry(WorkerRuntime).value.session === session
						? allow({})
						: deny("仅限服务端"),
				),
		},
	);

	contribute(host, bridgePlugin.id("tools"), (self) => {
		const runtime = self.registry(WorkerRuntime).value;
		const session = runtime.session;
		if (!existsSync(join(dirname(dirname(runtime.dir)), "mio-bridge", session))) return;
		const harness = self.registry(SessionHarness);
		const settings = self.registry(SessionSettings);
		async function act(
			op: "check" | "list" | "read" | "replace",
			args: { path: string; before?: string; after?: string },
			conversation: number,
			ctx: Context,
		) {
			const h = harness.value;
			if (!h || h.closing || !settings.value?.known || settings.value.ended) throw forbidden("未授权");
			const main = await h.durable.root(ctx);
			const { submissions } = await h.durable.inspect(ctx);
			const placed = submissions.filter(
				(item) => item.status === "placed" && item.conversationId === main.id && item.type === "input",
			);
			const request = placed[0]?.requestId;
			if (main.id !== conversation || placed.length !== 1 || !request) throw forbidden("原请求已变化");
			return chord(async (c) => (await c.get(Task, { session })).act({ request, op, ...args }, c), ctx);
		}
		const tools = (["list", "read", "replace"] as const).map((op) =>
			defineTool({
				name: "mio_" + op,
				direct: true,
				callers: ["model"],
				scope: "main",
				description:
					op === "replace"
						? "授权文件唯一原文 before 改为 after"
						: op === "read"
							? "读取项目相对路径文本"
							: "列出相对目录，根用空字符串",
				parameters: obj({
					path: str({ max: 1024 }),
					before: opt(str({ max: 64000 })),
					after: opt(str({ max: 64000 })),
				}),
				execute: async (args, api, ctx) => {
					const text = await act(op, args, api.conversationId, ctx);
					if (typeof text !== "string") throw forbidden("项目工具未就绪");
					return { output: [{ type: "text" as const, text }] };
				},
			}),
		);
		self.contribute(HarnessPlugins, [
			defineExtension({
				name: bridgePlugin.id("gate"),
				tools,
				hooks: [
					hook(ToolTask, {
						beforeTool: (call) =>
							call.parent || !tools.some((tool) => tool.name === call.name)
								? { block: "只允许 Mio 项目工具" }
								: undefined,
					}),
					hook(GenerationTask, {
						beforeProviderRequest: async ({ model, payload }, api, ctx) => {
							try {
								const grant = (await act("check", { path: "" }, api.conversationId, ctx)) as {
									model: { provider: string; model: string };
									baseUrl: string;
									api: string;
									read: boolean;
									write: boolean;
								};
								if (
									model.provider !== grant.model.provider ||
									model.id !== grant.model.model ||
									model.baseUrl !== grant.baseUrl ||
									model.api !== grant.api ||
									!payload ||
									typeof payload !== "object" ||
									!("tools" in payload) ||
									!Array.isArray(payload.tools)
								)
									throw forbidden("模型未授权");
								const allowed = grant.write
									? ["mio_list", "mio_read", "mio_replace"]
									: grant.read
										? ["mio_list", "mio_read"]
										: [];
								return {
									payload: {
										...payload,
										tools: payload.tools.filter((tool) => allowed.includes(tool.function?.name ?? tool.name)),
									},
								};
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
});

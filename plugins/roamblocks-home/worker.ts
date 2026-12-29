// RoamBlocks 63891f7 memory-tools.ts: require a live, exclusive, owner-authored Pi submission.
import { randomUUID } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import {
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
} from "@earendil-works/pi-roam/v1";
import { inputAuthor, inputMentions, saidParts } from "@earendil-works/pi-roam/v1/harness";
import { AgentKind, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	chord,
	defineExtension,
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
import { taskExecutor } from "./task-executor.ts";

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
export default defineFacet((host) => {
	taskExecutor(host);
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
						? `仅在站长本轮明确交办已有开放 Issue 或单独发送“重新核对 #编号”时直接调用。普通聊天、引文和插件提醒不触发。不能审批。没有编号时由协调者按已有授权先建 Issue，再走事件流程。${instructions}`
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

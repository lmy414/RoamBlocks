// RoamBlocks 63891f7 memory-tools.ts: require a live, exclusive, owner-authored Pi submission.
import { existsSync, readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import {
	type Context,
	contribute,
	defineFacet,
	NO_THING,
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
	WorkerRuntime,
} from "@earendil-works/pi-roam/v1/worker";
import type { OpenHarness } from "@earendil-works/pi-roam/v1/worker/harness";
import { HarnessPlugins, SessionHarness, SessionSettings } from "@earendil-works/pi-roam/v1/worker/harness";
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
	if (!direct || !api.entry) return { person: author.person, query };
	const latest = await harness.durable.inspect(context);
	const placed = latest.submissions.filter(
		(item) => item.conversationId === api.conversationId && item.status === "placed",
	);
	if (
		!local() ||
		context.abortSignal?.aborted ||
		placed.length !== 1 ||
		placed[0]?.id !== input.id ||
		placed[0]?.entry !== entryId
	)
		return;
	const source = { entryId, submissionId: input.id, timestamp: message.timestamp, text: words.text };
	return { person: author.person, query, source };
}
export default defineFacet((host) => {
	taskExecutor(host);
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

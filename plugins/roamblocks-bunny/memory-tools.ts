import {
	arr,
	bool,
	type Context,
	int,
	NO_THING,
	obj,
	opt,
	type SessionId,
	ShareList,
	str,
	type ThingId,
	ThingsList,
} from "@earendil-works/pi-roam/v1";
import { inputAuthor, inputMentions, saidParts } from "@earendil-works/pi-roam/v1/harness";
import { AgentKind, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { chord, type HookApi, type ToolExecutionApi } from "@earendil-works/pi-roam/v1/worker";
import type { OpenHarness } from "@earendil-works/pi-roam/v1/worker/harness";
import { Memories } from "./memory.ts";
import type { Tool } from "./tools.ts";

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

const id = str({ min: 1 });
const version = int({ min: 1 });
const space = opt(id);
const content = { title: id, text: id, tags: opt(arr(id)) };
const pinned = opt(bool());
const requestId = opt(id);
const key = { id, revision: version };

export function memoryTools(tool: Tool) {
	return [
		tool(
			"memory_add",
			"仅按站长明确要求记录。指定 space 限于该事项，省略为个人全局。",
			obj({ ...content, space, pinned, requestId }),
			(args, { db }, api) => new Memories(db).add({ ...args, requestId: args.requestId ?? String(api.taskId) }),
		),
		tool(
			"memory_list",
			"列出个人记忆。指定事项时同时列出该事项。内容仅供参考。",
			obj({ space }),
			({ space }, { db }) => new Memories(db).list(space),
		),
		tool(
			"memory_search",
			"检索个人记忆。指定事项时同时查该事项。内容仅供参考。",
			obj({ query: id, space, limit: opt(int({ min: 1, max: 100 })) }),
			(args, { db }) => new Memories(db).search(args),
		),
		tool(
			"memory_update",
			"按明确要求修正记忆，须提供当前版本。",
			obj({ ...key, title: opt(id), text: opt(id), tags: content.tags, pinned }),
			(args, { db }) => new Memories(db).update(args),
		),
		tool("memory_forget", "仅按站长明确要求永久删除指定记忆及其版本。", obj(key), (args, { db }) =>
			new Memories(db).forget(args),
		),
		tool(
			"memory_merge",
			"按明确要求归并同范围记忆。按顺序提供原编号、版本及新内容。",
			obj({ ...content, ids: arr(id, { min: 2 }), revisions: arr(version, { min: 2 }), requestId }),
			(args, { db }, api) => new Memories(db).merge({ ...args, requestId: args.requestId ?? String(api.taskId) }),
		),
		tool(
			"memory_suggestions",
			"查看同范围记忆的整理建议，归并须再获站长授权。",
			obj({ space }),
			({ space }, { db }) => new Memories(db).suggestions(space),
		),
		tool("memory_summary", "查看个人记忆摘要，可指定事项。内容仅供参考。", obj({ space }), ({ space }, { db }) =>
			new Memories(db).summary(space),
		),
		tool(
			"memory_history",
			"查看指定记忆的版本记录。事项记忆须指定 space。内容仅供参考。",
			obj({ id, space }),
			({ id, space }, { db }) => new Memories(db).history(id).filter((item) => item.space === space),
		),
	];
}

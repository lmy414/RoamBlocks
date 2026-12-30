import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import {
	BACKGROUND_CONTEXT as background,
	idOf,
	type SessionId,
	sessionOf,
	ThingsList,
	until,
	uuidv7,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import type { ConversationKey } from "@earendil-works/pi-roam/v1/harness";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { AgentConversation, AgentKind, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { callAnswer, ids, owner, type TestServer, testModelProvider, within } from "@earendil-works/pi-roam/v1/testing";
import type { ConversationView } from "@earendil-works/pi-roam/v1/web";
export const plugin = fileURLToPath(new URL("./", import.meta.url));
export const call = (code: string) => callAnswer("codemode", { code });

export async function session(server: TestServer, name: string, script: string[], shared = false) {
	const ctx = withAbortSignal(AbortSignal.timeout(36000), background);
	const by = await owner(server, ctx);
	const home = await server.host.root(async (c) => (await c.get(Things, {})).pi({}, c), ctx);
	const provider = await testModelProvider(server, { workspace: home, by, script }, ctx);
	const { workspace } = await server.host.root(
		async (c) =>
			makeWorkspace(
				await c.get(Things, {}),
				SessionWorkspace,
				{
					workspace: home,
					name,
					input: { shared, model: { provider, model: ids.model("faux-1"), thinking: "off" }, location: null },
					by: { kind: "person", person: by.person },
				},
				c,
			),
		ctx,
	);
	return connect(server, sessionOf(workspace));
}

export async function connect(server: TestServer, id: SessionId) {
	const ctx = withAbortSignal(AbortSignal.timeout(65000), background);
	const by = await owner(server, ctx);
	const workspace = id;
	const client = await server.client(by, ctx);
	const withFeed = async <T>(use: (feed: Awaited<ReturnType<typeof getFeed>>) => Promise<T>, key?: ConversationKey) =>
		client.root(async (c) => use(await getFeed(c, key)), ctx);
	async function getFeed(c: Parameters<Parameters<typeof client.root>[0]>[0], key?: ConversationKey) {
		if (key) return c.get(AgentConversation, { session: id, conversation: key });
		const things = await c.get(ThingsList, { workspace, kind: AgentKind.name, from: "" });
		const [row] = (await until(things.list, (list) => list.rows.length > 0, within("agent", c))).rows;
		const agent = await c.get(AgentKind.contract, { workspace, thing: idOf(AgentKind, row!)! });
		const main = await until(agent.main, (key) => key !== null, within("main", c));
		return c.get(AgentConversation, { session: id, conversation: main! });
	}

	const send = async (text: string) =>
		withFeed((feed) =>
			withTicks(feed, "send")!.submit({ parts: [text], whenBusy: "steer", requestId: uuidv7() }, ctx),
		);
	const wait = async <T>(marker: string, key?: ConversationKey): Promise<T> =>
		withFeed(async (feed) => {
			const read = withTicks(feed, "read")!;
			const view = await until(
				read.view,
				(v) =>
					(v as ConversationView | null)?.entries.some(
						(entry) =>
							entry.kind === "pi.assistant" &&
							entry.model?.some(
								(m) => m.role === "assistant" && m.content.some((p) => p.type === "text" && p.text === marker),
							),
					) ?? false,
				within(marker, ctx),
			);
			const messages = (view as ConversationView).entries.flatMap((entry) => entry.model ?? []);
			const answer = messages.findIndex(
				(m) => m.role === "assistant" && m.content.some((p) => p.type === "text" && p.text === marker),
			);
			const result = messages.slice(0, answer).findLast((m) => m.role === "toolResult");
			assert.ok(result?.role === "toolResult");
			const output = result.content.at(-1);
			assert.ok(output?.type === "text");
			assert.equal(result.isError, false, output.text);
			return JSON.parse(output.text) as T;
		}, key);
	return { id, send, wait };
}

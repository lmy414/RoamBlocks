// Home 8044229 channel-server.ts:96-149 / scripts/isolated-runs.mjs:269-315:
// preserve per-action owner, project and heartbeat checks, then verify the private leaf.
// Pi Roam 1.11.0 plugins/sessions/{tables.ts:67-175,contract.ts:657-693,
// agent-conversation.ts:126-148,195-200}, plugins/harness/contract.ts:310-355.
// Use the original person's conversation with Pi's read/send/stop ticks. No SessionControl,
// generic forwarding, agent permissions, other sessions, raw tool arguments or outputs.
import { createHash } from "node:crypto";
import { lstatSync, realpathSync } from "node:fs";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import {
	BACKGROUND_CONTEXT,
	forbidden,
	sessionOf,
	until,
	type WorkspaceId,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { type ConversationKey, INPUT_ENTRY, inputAuthor, saidParts } from "@earendil-works/pi-roam/v1/harness";
import { AgentConversation, type ChatData, ChatEntry, ROOT_MAIN } from "@earendil-works/pi-roam/v1/sessions";
import type { RunChat, RunMessage } from "./contract.ts";
import { isolatedClient } from "./isolated-client.ts";

type Target = { data: string; repo: string; address: string };
type Operation =
	| { kind: "read"; revision?: string }
	| { kind: "send"; revision: string; requestId: string; text: string }
	| { kind: "stop"; revision: string };

function directory(path: string) {
	if (!isAbsolute(path) || /^[/\\]{2}/.test(path) || realpathSync(path) !== resolve(path)) throw Error();
	const stat = lstatSync(path, { bigint: true });
	if (stat.isSymbolicLink() || !stat.isDirectory()) throw Error();
	return String(stat.dev) + "-" + String(stat.ino);
}

export function checkedTarget({ data, repo, address }: Target, source: string) {
	const file = join(source, "server", "store.sqlite");
	if (source === data || realpathSync(file) !== file || !lstatSync(file).isFile()) throw Error();
	const session = sessionOf(new URL(address).pathname.slice("/at/w/".length) as WorkspaceId);
	const db = new DatabaseSync(file, { readOnly: true });
	try {
		// sessions/store.ts:399-421,708-714. A new root has no conversation row until its first worker report.
		const rows = db
			.prepare(`SELECT w.parent,w.madeAt,a.agentThing,a.main,a.location,c.location AS active
			FROM "pi.things.store:pi.things.workspaces" w
			JOIN "pi.things.store:pi.things.workspaces" p ON p.workspace=w.parent
			JOIN "pi.sessions.store:pi.sessions.agents" a ON a.session=w.workspace
			LEFT JOIN "pi.sessions.store:pi.sessions.conversations" c ON c.agentThing=a.agentThing AND c.conversation=a.main
			WHERE w.workspace=? AND w.kind='pi.sessions.session' AND p.kind='pi.coding.project'
			AND w.private=1 AND w.archived=0 AND p.archived=0 AND a.machine=json_extract(a.location,'$.machine')
			AND ((c.archived=0 AND c.subagent=0)
			  OR (c.conversation IS NULL AND a.main=? AND a.incarnation='' AND a.seq=0))`)
			.all(session, ROOT_MAIN);
		if (rows.length !== 1) throw Error();
		const row = rows[0];
		const location = JSON.parse(String(row.location));
		const active = row.active === null ? location : JSON.parse(String(row.active));
		const folder = location.folder;
		if (
			!location.machine ||
			active?.machine !== location.machine ||
			active?.folder !== folder ||
			typeof folder !== "string" ||
			(folder !== repo && dirname(folder) !== join(repo, ".local", "worktrees")) ||
			typeof row.main !== "string" ||
			!/^[1-9]\d{0,19}$/.test(row.main)
		)
			throw Error();
		const revision = createHash("sha256")
			.update(
				JSON.stringify([
					address,
					source,
					directory(source),
					row.parent,
					row.madeAt,
					row.agentThing,
					row.main,
					location.machine,
					folder,
					directory(folder),
				]),
			)
			.digest("hex");
		return { session, conversation: row.main as ConversationKey, revision };
	} finally {
		db.close();
	}
}

type Part = { type: string; text?: string; name?: string; id?: string };
type Message = { role?: string; content?: Part[] | string; timestamp?: number; toolCallId?: string; isError?: boolean };
type Entry = { kind: string; data?: unknown; model?: Message[] };
type Slot = {
	callId: string;
	name: string;
	status: "pending" | "running" | "waiting" | "sleeping" | "done";
	summary?: { isError?: boolean };
};
type View = {
	entries?: Entry[];
	docs?: {
		"pi.live"?: { run?: unknown; generation?: { message?: Message }; tools?: Slot[]; nestedTools?: Slot[] };
		"pi.inbox"?: { items?: { mode: string; entry?: Entry; content?: Part[] }[] };
	};
};

export function messagesOf(view: View) {
	const messages: RunMessage[] = [];
	const live = view.docs?.["pi.live"];
	const calls = new Map<string, RunMessage>();
	const finished = new Set<string>();
	// Pi 1.11.0 transcript/live-store.ts:99-123 and cards.ts:77-92,248-268.
	// A committed result wins over a live slot. Project only the name and state.
	function tool(id: string, name: string, state: string, at?: number) {
		if (finished.has(id)) return;
		const text = `${name.slice(0, 100) || "工具调用"} · ${state}`;
		const previous = calls.get(id);
		if (previous) previous.text = text;
		else {
			const item: RunMessage = { role: "tool", text, at };
			calls.set(id, item);
			messages.push(item);
		}
	}
	function append(message: Message, entry?: Entry) {
		const { content, role } = message;
		const at = Number.isSafeInteger(message.timestamp) ? message.timestamp : undefined;
		if (role === "toolResult") {
			const call = calls.get(message.toolCallId ?? "");
			if (call && message.toolCallId) {
				tool(message.toolCallId, call.text.split(" · ")[0], message.isError ? "失败" : "已完成");
				finished.add(message.toolCallId);
			}
			return;
		}
		if (role !== "user" && role !== "assistant") return;
		const parts = typeof content === "string" ? [{ type: "text", text: content }] : (content ?? []);
		const shown = role === "user" && entry ? saidParts(parts, entry) : parts;
		const text = shown
			.filter((part) => part.type === "text")
			.map((part) => part.text)
			.join(role === "user" ? "\n\n" : "");
		if (text.trim()) messages.push({ role, text, at });
		if (role !== "assistant") return;
		for (const part of shown) {
			if (part.type !== "toolCall" || !part.id || calls.has(part.id)) continue;
			tool(part.id, part.name ?? "", live?.run ? "待执行" : "已中断", at);
		}
	}
	for (const entry of view.entries ?? []) {
		// transcript/content.ts:40-58 and rows/entry-row.tsx:47. Unknown entries, pi.user
		// hook continuations and pi.things.reply can contain private model instructions.
		const msg = entry.model?.[0];
		if (entry.kind === ChatEntry.kind) {
			const chat = entry.data as ChatData;
			if (chat?.author?.kind === "person" && typeof chat.said === "string" && chat.said.trim())
				messages.push({ role: "user", text: chat.said, at: chat.sentAt });
		} else if (
			entry.kind === INPUT_ENTRY &&
			msg?.role === "user" &&
			Array.isArray(msg.content) &&
			entry.data &&
			inputAuthor(entry)?.kind === "person"
		)
			append(msg, entry);
		else if (
			(entry.kind === "pi.assistant" && msg?.role === "assistant") ||
			(entry.kind === "pi.tool-result" && msg?.role === "toolResult")
		)
			append(msg);
	}
	if (live?.generation?.message?.role === "assistant") append(live.generation.message);
	const states = { pending: "待执行", running: "执行中", waiting: "等待中", sleeping: "等待中", done: "已完成" };
	for (const slot of [...(live?.tools ?? []), ...(live?.nestedTools ?? [])]) {
		tool(slot.callId, slot.name, slot.summary?.isError ? "失败" : states[slot.status]);
	}
	for (const { entry, mode, content } of view.docs?.["pi.inbox"]?.items ?? []) {
		if (
			(mode === "followUp" || mode === "steer") &&
			entry?.kind === INPUT_ENTRY &&
			entry.data &&
			inputAuthor(entry)?.kind === "person" &&
			Array.isArray(content)
		) {
			const before = messages.length;
			append({ role: "user", content }, entry);
			if (messages.length > before) messages[before].text = `排队中 · ${messages[before].text}`;
		}
	}
	return { messages, busy: live?.run !== undefined };
}

export async function accessConversation(
	resolveTarget: () => Target,
	op: Operation,
	signal?: AbortSignal,
): Promise<RunChat> {
	try {
		const target = resolveTarget();
		const port = Number(new URL(target.address).port);
		const check = (source: string) => {
			signal?.throwIfAborted();
			const fresh = resolveTarget();
			if (fresh.data !== target.data || fresh.address !== target.address || fresh.repo !== target.repo)
				throw Error();
			const found = checkedTarget(fresh, source);
			if (op.revision !== undefined && op.revision !== found.revision) throw Error();
			return found;
		};
		const peer = await isolatedClient(target.data, port, check);
		const found = check(peer.instance.source);
		const verify = () => {
			if (peer.closed || peer.expires <= Date.now() || check(peer.instance.source).revision !== found.revision)
				throw Error();
		};
		const deadline = AbortSignal.timeout(12000);
		return await peer.client.root(
			async (ctx) => {
				const ref = await ctx.get(AgentConversation, { session: found.session, conversation: found.conversation });
				const read = withTicks(ref, "read");
				const send = withTicks(ref, "send");
				const stop = withTicks(ref, "stop");
				if (!read) throw Error();
				if (op.kind === "send") {
					if (!send || !op.text.trim()) throw Error();
					verify();
					await send.submit(
						{ requestId: "rb-isolated-" + op.requestId, parts: [op.text], whenBusy: "followUp" },
						ctx,
					);
				} else if (op.kind === "stop") {
					if (!stop) throw Error();
					verify();
					await stop.abort(ctx);
				}
				const view = (await until(read.view, (v) => v != null, ctx)) as View;
				verify();
				return { ...messagesOf(view), revision: found.revision, canSend: !!send, canStop: !!stop };
			},
			withAbortSignal(signal ? AbortSignal.any([signal, deadline]) : deadline, BACKGROUND_CONTEXT),
		);
	} catch {
		throw forbidden("隔离会话不可用，请核对实例、工作树和授权");
	}
}

// This process has no listening socket. Only the owner-gated Pi server facet can send commands.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import type { ProjectCall, RoomPort, RoomResult } from "../plugins/roamblocks-home/task-wire.ts";
import { actorSources } from "./agent.ts";
import type { TreeQuery } from "./bot-trees.ts";
import type { Command } from "./ledger.ts";
import { Service } from "./service.ts";
import type { CallInput } from "./usage.ts";

let sequence = 0;
/** The version this coordinator program belongs to: the release's own, as `release.mjs verify` pinned it. */
const host = JSON.parse(readFileSync(join(import.meta.dirname, "package.json"), "utf8")).version as string;
const replies = new Map<number, (result?: RoomResult) => void>();
const port: RoomPort = (room) =>
	new Promise((resolve, reject) => {
		const id = ++sequence;
		// A user may legitimately leave a running session waiting for input. The process disconnect ends that wait.
		const timer = room.op === "run" ? undefined : setTimeout(() => finish(), 60000);
		function finish(value?: RoomResult) {
			clearTimeout(timer);
			replies.delete(id);
			if (value) resolve(value);
			else reject(Error("无法确认任务会话"));
		}
		replies.set(id, finish);
		process.send?.({ id, room }, (error: Error | null) => {
			if (error) finish();
		});
	});
process.on(
	"message",
	({
		id,
		result,
		tool,
		chat,
		owner,
		session,
		round,
		seq,
		handshake,
	}: {
		id?: number;
		result?: RoomResult;
		tool?: ProjectCall;
		chat?: CallInput;
		owner?: string;
		session: string;
		round: number;
		seq: number;
		handshake?: boolean;
	}) => {
		if (id) replies.get(id)?.(result);
		// A release with no page facet confirms its activation here: this process was forked from the release's own
		// coordinator program and answers with the version that program carries (see receipt.ts).
		if (handshake) {
			process.send?.({ seq, handshake: host });
			return;
		}
		if (chat) {
			try {
				if (
					!service ||
					service.ledger.owner !== owner ||
					!(chat.role === "main" || chat.role === "listener") ||
					!chat.sessionId ||
					!chat.projectId ||
					!chat.botId ||
					chat.taskId
				)
					throw Error();
				service.usage.record(chat);
				process.send?.({ seq, output: "ok" });
			} catch {
				process.send?.({ seq, error: true });
			}
			return;
		}
		if (tool) {
			try {
				if (!service?.sessions) throw Error();
				process.send?.({ seq, output: service.sessions.action(session, round, tool) });
			} catch {
				process.send?.({ seq, error: true });
			}
		}
	},
);

const data = resolve(process.argv[2]);
const dir = join(data, "roamblocks");
mkdirSync(dir, { recursive: true });
const identity = join(dir, "owner.json");
const config = JSON.parse(readFileSync(join(dir, "config.json"), "utf8"));
const sourceFor = actorSources(data);
let service: Service | undefined;
function ensure(owner: string) {
	if (!owner || typeof owner !== "string") throw Error("身份不可用");
	if (!service) {
		if (!existsSync(identity)) writeFileSync(identity, JSON.stringify({ owner }), { flag: "wx" });
		// Native executors use Service's shared ledger policy. Only legacy actors and the main chat use sourceFor.
		service = new Service(dir, config.project, owner, undefined, port, undefined, sourceFor);
		service.wake();
		service.collect();
	}
	if (service.ledger.owner !== owner) throw Error("身份不匹配");
	return service;
}
if (existsSync(identity)) ensure(JSON.parse(readFileSync(identity, "utf8")).owner);
process.on("disconnect", () => process.exit(0));
// Serialize tree operations with assignment admission. A release cannot interleave with binding a task.
let pending = Promise.resolve();
process.on(
	"message",
	({
		seq,
		id,
		tool,
		chat,
		owner,
		root,
		command,
		tree,
		resume,
	}: {
		seq: number;
		id?: number;
		tool?: ProjectCall;
		chat?: CallInput;
		owner: string;
		root: string;
		command?: Command;
		tree?: TreeQuery;
		resume?: boolean;
	}) => {
		if (id || tool || chat) return;
		pending = pending.then(async () => {
			try {
				if (resume) {
					service?.wake();
					return;
				}
				const runtime = ensure(owner);
				if (command?.kind === "assign" && !command.target) throw Error("需要指定已登记的 Bot 和项目");
				if ((command || tree) && runtime.ledger.root !== root) throw Error("总管已切换");
				if (tree) {
					process.send?.({ seq, view: await runtime.trees.manage(tree) });
					return;
				}
				if (command)
					runtime.command(
						owner,
						root,
						command.kind === "assign" && command.write ? command : await runtime.trees.bind(command),
					);
				process.send?.({ seq, view: runtime.ledger.view() });
			} catch {
				process.send?.({ seq, error: true });
			}
		});
	},
);

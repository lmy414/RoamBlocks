// This process has no listening socket. Only the owner-gated Pi server facet can send commands.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import type { ProjectCall, RoomPort, RoomResult } from "../plugins/roamblocks-home/task-wire.ts";
import { fromPi } from "./agent.ts";
import type { TreeQuery } from "./bot-trees.ts";
import type { Command } from "./ledger.ts";
import { Service } from "./service.ts";

let sequence = 0;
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
		session,
		round,
		seq,
	}: {
		id?: number;
		result?: RoomResult;
		tool?: ProjectCall;
		session: string;
		round: number;
		seq: number;
	}) => {
		if (id) replies.get(id)?.(result);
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
let service: Service | undefined;
function ensure(owner: string) {
	if (!owner || typeof owner !== "string") throw Error("身份不可用");
	if (!service) {
		const source = fromPi(data, config.provider, config.model);
		if (!existsSync(identity)) writeFileSync(identity, JSON.stringify({ owner }), { flag: "wx" });
		service = new Service(dir, config.project, owner, source, port);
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
		owner,
		root,
		command,
		tree,
		resume,
	}: {
		seq: number;
		id?: number;
		tool?: ProjectCall;
		owner: string;
		root: string;
		command?: Command;
		tree?: TreeQuery;
		resume?: boolean;
	}) => {
		if (id || tool) return;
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

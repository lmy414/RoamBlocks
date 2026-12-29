// This process has no listening socket. Only the owner-gated Pi server facet can send commands.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fromPi } from "./agent.ts";
import type { TreeQuery } from "./bot-trees.ts";
import type { Command } from "./ledger.ts";
import { Service } from "./service.ts";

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
		service = new Service(dir, config.project, owner, source);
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
		owner,
		root,
		command,
		tree,
		resume,
	}: {
		seq: number;
		owner: string;
		root: string;
		command?: Command;
		tree?: TreeQuery;
		resume?: boolean;
	}) => {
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

import { createHash } from "node:crypto";
import { existsSync, readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import {
	bool,
	int,
	method,
	num,
	obj,
	oneOf,
	opt,
	Server,
	Session,
	SessionId,
	type Static,
	str,
} from "@earendil-works/pi-roam/v1";
import { ModelChoice } from "@earendil-works/pi-roam/v1/harness";
import { engineeringContact } from "./dispatch.ts";
import { homePlugin as home } from "./plugin.ts";

// 55e24491 listener.ts:listenerFor. A contact alias or listener name is never proof of identity.
// Recheck the immutable creation receipt even after pause, when the last bill can still arrive.
export function chatBinding(dir: string, session: string) {
	if (!session || existsSync(join(dir, "task-sessions", session + ".json"))) return;
	const direct = engineeringContact(dir, session);
	if (direct) return { ...direct, botId: session, role: "main" as const };
	try {
		const loop = join(dir, "github-loop");
		const file = join(loop, "listener.json");
		const receipt = join(loop, "listener.created");
		if (!existsSync(file) || realpathSync(file) !== file || realpathSync(receipt) !== receipt) return;
		const raw = readFileSync(file, "utf8");
		if (createHash("sha256").update(raw).digest("hex") !== readFileSync(receipt, "utf8")) return;
		const row = JSON.parse(raw);
		if (
			row.session !== session ||
			row.botId === session ||
			!row.agentThing ||
			!row.providerId ||
			typeof row.botId !== "string" ||
			join(row.folder, ".local", "pi-roam") !== dirname(dir)
		)
			return;
		const contact = engineeringContact(dir, row.botId);
		if (!contact || contact.owner !== row.owner || contact.projectId !== row.projectId) return;
		const book = JSON.parse(readFileSync(join(dir, "contacts.json"), "utf8")) as {
			bots: { id: string; sessions?: string[] }[];
		};
		if (book.bots.some((b) => b.id === session || b.sessions?.includes(session))) return;
		const grant = JSON.parse(readFileSync(join(loop, "config.json"), "utf8"));
		if (
			grant.repository !== "lmy414/RoamBlocks" ||
			grant.owner !== row.owner ||
			grant.botId !== row.botId ||
			grant.projectId !== row.projectId
		)
			return;
		return { ...contact, botId: String(row.botId), role: "listener" as const };
	} catch {
		return;
	}
}
// Pi AI 1.11.0 Usage. Keep this a closed schema, never pass an AssistantMessage or an opaque body.
const label = str({ max: 200 });
const count = opt(int({ min: 0 }));
const amount = opt(num({ min: 0 }));
const sample = obj({
	entry: int({ min: 1 }),
	timestamp: int({ min: 0 }),
	durationMs: opt(num({ min: 0 })),
	api: label,
	provider: label,
	model: label,
	responseModel: opt(label),
	thinkingLevel: opt(label),
	providerThinkingLevel: opt(label),
	stopReason: label,
	usage: opt(
		obj({
			input: count,
			output: count,
			cacheRead: count,
			cacheWrite: count,
			cacheWrite1h: count,
			reasoning: count,
			imageOutput: count,
			totalTokens: count,
			cost: opt(
				obj({
					input: amount,
					output: amount,
					cacheRead: amount,
					cacheWrite: amount,
					total: amount,
					totalFromProvider: opt(bool()),
				}),
			),
		}),
	),
});
export type ChatSample = Static<typeof sample>;
export const ChatMeter = home.remote("chat-meter", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		prepare: method(obj({}), ModelChoice),
		record: method(sample, bool()),
	},
});

// Only the session's own worker calls the server. The task, project and round come from the host.
export const TaskFiles = home.remote("task-files", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: {
		act: method(
			obj({
				round: int({ min: 1 }),
				op: oneOf("check", "list", "read", "change", "usage"),
				sample: opt(str({ max: 8192 })),
				path: str({ max: 1000 }),
				offset: opt(int({ min: 1 })),
				before: opt(str()),
				after: opt(str()),
			}),
			str(),
		),
	},
});
export const TaskControl = home.remote("task-control", {
	version: 1,
	params: { session: SessionId },
	hostAddress: ({ session }) => Session({ session }),
	state: { busy: bool() },
	admission: obj({}),
	methods: {
		run: method(
			obj({ text: str(), worker: str(), round: int({ min: 1 }), budgetAttempt: opt(int({ min: 1 })) }),
			obj({ text: str(), failed: bool(), submission: str(), aborted: opt(bool()) }),
		),
		idle: method(obj({ worker: str() }), bool()),
	},
});

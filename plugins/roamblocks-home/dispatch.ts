import { existsSync, readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import {
	arr,
	int,
	lit,
	method,
	obj,
	oneOf,
	opt,
	Server,
	Session,
	SessionId,
	type Static,
	str,
	union,
} from "@earendil-works/pi-roam/v1";
import { homePlugin } from "./plugin.ts";

// A worker may be open before the loop is enabled. Discovery is scoped to the primary
// engineering contact. Execution also requires the current loop binding and live Pi checks.
export function engineeringContact(home: string, session: string) {
	try {
		if (existsSync(join(home, "task-sessions", `${session}.json`))) return;
		const read = (file: string) => JSON.parse(readFileSync(join(home, file), "utf8"));
		const { owner } = read("owner.json");
		const { project } = read("config.json");
		const book = read("contacts.json") as {
			owner: string;
			bots: {
				id: string;
				name?: string;
				face?: string;
				sessions?: string[];
				projects?: { id: string; folder: string }[];
			}[];
		};
		if (
			!owner ||
			book.owner !== owner ||
			typeof project !== "string" ||
			dirname(home) !== join(project, ".local", "pi-roam") ||
			realpathSync(project) !== project
		)
			return;
		const contacts = book.bots.filter((bot) => bot.id === session || bot.sessions?.includes(session));
		const bot = contacts[0];
		const link = bot?.projects?.[0];
		if (
			contacts.length !== 1 ||
			bot?.id !== session ||
			!bot.name?.trim() ||
			!bot.face ||
			bot.projects?.length !== 1 ||
			!link?.id ||
			link.folder !== project
		)
			return;
		return { owner: book.owner, projectId: link.id };
	} catch {
		return;
	}
}

export const instructions =
	"站长可单独发送“重新核对 #123”提醒重审暂缓的任务，不增加授权。也可发送“仅本次提前巡检 weekly 2027-01-08T09:00:00+08:00 到 2027-01-07T09:00:00+08:00”，写明计划编号、原定和提前的北京时间，后续不变。也可发送“交办 #123 修复页面，保留草稿”，由监听会话核对验收和文件范围。也可指定普通文件，按四行发送。\n交办 #123\n目标：修正任务说明\n验收：说明与实际操作一致\n文件：docs/任务工作树.md";

// #38 · 55e24491 worker.ts privateInput → DispatchInput.verify. Only a full, literal owner turn may move a slot.
function beijingTime(value: string) {
	const at = Date.parse(value);
	if (!Number.isSafeInteger(at)) return;
	if (new Date(at + 8 * 3600000).toISOString().slice(0, 19) + "+08:00" === value) return at;
}

// Parse only the current person's entire message. No field, including the brief, comes from tool arguments.
export function orderFrom(text: string) {
	if (!text.isWellFormed() || text.length > 6000) return;
	const move = /^仅本次提前巡检 ([\w-]{1,64}) (\S{25}) 到 (\S{25})$/.exec(text);
	if (move) {
		const occurrence = beijingTime(move[2]!);
		const at = beijingTime(move[3]!);
		if (occurrence && at && at < occurrence) return { kind: "once" as const, planId: move[1]!, occurrence, at };
		return;
	}
	const recheck = /^重新核对 #([1-9]\d{0,8})$/.exec(text);
	if (recheck) return { issue: Number(recheck[1]), recheck: true as const };
	const lines = text.trim().split(/\r?\n/);
	if (lines.some((line) => /[\p{C}\p{Zl}\p{Zp}]/u.test(line))) return;
	if (lines.length === 1) {
		const simple = /^交办 +#([1-9]\d{0,8}) +([^ ].*)$/.exec(lines[0]!);
		const goal = simple?.[2];
		if (!goal || goal.length > 2000 || /[#＃?？<>`“”‘’「」『』"']/u.test(goal) || !/[\p{L}\p{N}]/u.test(goal)) return;
		return { issue: Number(simple[1]), goal };
	}
	if (lines.length !== 4) return;
	const number = /^交办 *#([1-9]\d{0,8})$/.exec(lines[0]!.trim())?.[1];
	const goal = /^目标[：:](.+)$/.exec(lines[1]!.trim())?.[1]?.trim();
	const acceptance = /^验收[：:](.+)$/.exec(lines[2]!.trim())?.[1]?.trim();
	const files = /^文件[：:](.+)$/.exec(lines[3]!.trim())?.[1];
	if (!number || !goal || !acceptance || !files || goal.length + acceptance.length > 3800) return;
	const paths = files.split(/[,，、]/).map((file) => file.trim());
	if (paths.length > 12 || paths.some((file) => !file || file.length > 240)) return;
	return { issue: Number(number), goal, acceptance, paths };
}

export const dispatchProof = obj({
	op: oneOf("dispatch", "tasks"),
	owner: str(),
	botId: SessionId,
	projectId: str(),
	conversation: str(),
	entry: int(),
	submission: int(),
	request: str(),
	order: opt(
		union([
			obj({ issue: int(), recheck: lit(true) }),
			obj({ kind: lit("once"), planId: str(), occurrence: int(), at: int() }),
			obj({ issue: int(), goal: str(), acceptance: opt(str()), paths: opt(arr(str())) }),
		]),
	),
});
export type DispatchProof = Static<typeof dispatchProof>;
const challenge = obj({ nonce: str({ min: 36, max: 36 }) });

// Only the worker holding an executing tool can answer a server challenge. Neither RPC is a web method.
export const ProjectDispatch = homePlugin.remote("project-dispatch", {
	version: 1,
	params: { session: SessionId },
	hostAddress: () => Server(),
	admission: obj({}),
	methods: { invoke: method(challenge, str()) },
});
export const DispatchInput = homePlugin.remote("dispatch-input", {
	version: 1,
	params: { session: SessionId },
	hostAddress: ({ session }) => Session({ session }),
	admission: obj({}),
	methods: { verify: method(challenge, dispatchProof) },
});

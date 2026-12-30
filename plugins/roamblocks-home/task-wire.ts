import { createHash } from "node:crypto";
import { existsSync, lstatSync, readdirSync, readFileSync, realpathSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { isDeepStrictEqual } from "node:util";

// Private child-process messages. Never accept a folder or an identity from the browser or model.
export type Assignment = {
	owner: string;
	task: string;
	worker: string;
	round: number;
	project: string;
	bot: string;
	folder: string;
	issue: number;
	session?: string;
	automated: boolean;
	assignment?: string;
};

export function sameRoom(a: Assignment, b: Assignment) {
	return (
		Number.isSafeInteger(a.round) &&
		a.round > 0 &&
		a.round <= b.round &&
		a.task === b.task &&
		a.worker === b.worker &&
		a.project === b.project &&
		a.bot === b.bot &&
		a.owner === b.owner &&
		a.folder === b.folder &&
		a.issue === b.issue &&
		a.automated === b.automated &&
		a.assignment === b.assignment
	);
}

// 50114265 listener.ts:listenerFor uses a durable reservation and refuses to adopt by name.
// Returning "not found" is safe ONLY for a fresh first round. Recovery must never call makeWorkspace.
export function originalRoom(bindings: string, job: Assignment & { op: "create" | "recover" }) {
	if (!/^[a-f0-9-]{36}$/.test(job.worker) || job.session || realpathSync(bindings) !== bindings)
		throw Error("任务身份缺失");
	const matches = readdirSync(bindings)
		.filter((name) => name.endsWith(".json"))
		.map((name) => {
			const path = join(bindings, name);
			if (realpathSync(path) !== path) throw Error("会话绑定路径已变化");
			return { name, row: JSON.parse(readFileSync(path, "utf8")) as Assignment };
		})
		.filter(({ row }) => row.task === job.task || row.worker === job.worker);
	const intent = join(bindings, job.worker + ".creating");
	const match = matches[0];
	const session = match?.row.session;
	if (
		matches.length === 1 &&
		session &&
		/^[a-f0-9-]{36}$/.test(session) &&
		session !== job.bot &&
		session !== job.project &&
		match.name === session + ".json" &&
		sameRoom(match.row, job) &&
		(!existsSync(intent) || readFileSync(intent, "utf8") === job.task)
	)
		return session;
	if (matches.length || job.op !== "create" || job.round !== 1 || existsSync(intent))
		throw Error("创建结果不明，保留现场");
}

export const pausedReason = "【阻塞】项目已暂停或授权已变化，保留本单进度。";

type GrantCheck = Pick<Assignment, "task" | "worker" | "issue" | "session" | "automated" | "assignment"> & {
	request?: string;
	paths?: string[];
	base?: string;
	brief?: string;
	repositoryFolder?: string;
	executingRound?: number;
};

const stamp = (value: unknown) => createHash("sha256").update(JSON.stringify(value)).digest("hex");

// #38. 55e24491 github-loop/local.mjs:target checks both the owner and the project's unique Bot.
// Worker folders are separate checkouts. Only the ledger can compare the registered repository folder.
function currentBot(home: string, owner: unknown, project: unknown, bot: unknown, folder?: string) {
	const json = (name: string) => {
		const path = join(home, name);
		const info = lstatSync(path);
		if (!info.isFile() || info.nlink !== 1 || realpathSync(path) !== path) throw Error("项目绑定无效");
		return JSON.parse(readFileSync(path, "utf8"));
	};
	const contacts = json("contacts.json");
	if (json("owner.json").owner !== owner || contacts.owner !== owner || !Array.isArray(contacts.bots)) return false;
	const matches = contacts.bots.filter((row: { id: string }) => row.id === bot);
	const entry = matches[0];
	const target = entry?.projects?.[0];
	return (
		matches.length === 1 &&
		entry.name &&
		entry.face &&
		entry.projects.length === 1 &&
		target.id === project &&
		target.folder &&
		(!folder || target.folder === folder)
	);
}

// 55e24491 github-loop/journal.mjs (channel binding, immutable inbox decision), extended by
// flow.mjs:assignment/requireCurrent. Never open Journal itself here: its constructor can migrate a database.
// Only the assignment is immutable. Ledger.accept can precede Journal.save on dispatch and on every revision.
function currentAssignment(home: string, grant: Record<string, unknown>, check: GrantCheck) {
	const file = join(home, "github-loop", "events.sqlite");
	const info = lstatSync(file, { throwIfNoEntry: false });
	const legacy = grant.planner === undefined && check.assignment === undefined;
	if (!info) return legacy;
	if (!info.isFile() || info.nlink !== 1 || realpathSync(file) !== file) return false;
	const db = new DatabaseSync(file, { readOnly: true, timeout: 1000 });
	try {
		db.exec("BEGIN");
		const meta = db.prepare("SELECT v FROM meta WHERE k=?");
		const read = (key: string) => JSON.parse(String(meta.get(key)?.v));
		const { owner, projectId, botId, repository } = grant;
		const bound = (key: string) => isDeepStrictEqual(read(key), { owner, projectId, botId, repository });
		if (!bound("channelBinding")) return false;
		if (legacy) return !meta.get("mioPlannerV1") && (!meta.get("privateListenerV1") || bound("privateListenerV1"));
		const planner = grant.planner as { enabled?: boolean; rules?: unknown[]; weekly?: unknown[] } | undefined;
		if (
			planner?.enabled !== true ||
			!Array.isArray(planner.rules) ||
			typeof check.assignment !== "string" ||
			!/^[a-f0-9]{64}$/.test(check.assignment) ||
			!bound("privateListenerV1") ||
			!bound("mioPlannerV1") ||
			!currentBot(home, owner, projectId, botId, check.repositoryFolder)
		)
			return false;
		const job = JSON.parse(String(db.prepare("SELECT value FROM jobs WHERE issue=?").get(check.issue)?.value));
		const { key, request, issue, revision, plan, brief, paths, phase, round } = job;
		// flow.mjs:step writes the task first. Do not require a future working receipt, or accept
		// an unrelated phase as a fresh dispatch. Closed tasks still need read-only cleanup checks.
		if (check.executingRound !== undefined) {
			const first = phase === "queued" && round === 1 && check.executingRound === 1;
			const working = phase === "working" && round === check.executingRound;
			const revisionPending = phase === "revise" && round + 1 === check.executingRound && !!job.session;
			if (!first && !working && !revisionPending) return false;
		}
		if (
			phase === "cancelled" ||
			!Number.isSafeInteger(round) ||
			round < 1 ||
			(phase !== "queued" && (!job.task || !job.worker || !job.base))
		)
			return false;
		if (
			issue !== check.issue ||
			plan?.projectId !== projectId ||
			plan?.botId !== botId ||
			!Array.isArray(paths) ||
			!paths.length ||
			!Number.isSafeInteger(key) ||
			key < 1 ||
			stamp([key, request, issue, revision, plan, brief, paths]) !== check.assignment ||
			(job.task !== undefined && job.task !== check.task) ||
			(job.worker !== undefined && job.worker !== check.worker) ||
			(job.session != null && job.session !== check.session) ||
			(check.request !== undefined &&
				(request !== check.request ||
					!isDeepStrictEqual(paths, check.paths) ||
					(job.base !== undefined && job.base !== check.base) ||
					!check.brief?.endsWith("\n" + brief)))
		)
			return false;
		const row = db.prepare("SELECT id,item,decision FROM inbox WHERE rowid=? AND sent=1 AND handled=1").get(key);
		const event = JSON.parse(String(row?.item));
		const original = JSON.parse(String(row?.decision));
		if (
			event.kind !== "issue" ||
			event.number !== issue ||
			event.id !== row?.id ||
			event.data?.state !== "open" ||
			event.data.updated_at !== revision ||
			original.action !== "assign" ||
			original.assignment !== check.assignment ||
			original.note !== brief ||
			!isDeepStrictEqual(original.paths, paths) ||
			((event.channel !== undefined || event.source !== undefined) &&
				(event.channel !== "github" || event.source !== repository))
		)
			return false;
		if (plan.origin === "main") {
			if (!event.id.startsWith("owner-order:") || event.action !== "owner-review" || plan.schedule !== undefined)
				return false;
			const saved = read(event.id);
			if (
				saved.key !== key ||
				saved.review !== event.id ||
				saved.revision !== revision ||
				saved.sourceId !== plan.sourceId ||
				saved.issue !== issue ||
				saved.order?.issue !== issue ||
				saved.order.goal !== plan.goal
			)
				return false;
			if (plan.rules === undefined)
				return saved.order.acceptance === plan.acceptance && isDeepStrictEqual(saved.order.paths, paths);
			if (saved.order.paths !== undefined) return false;
		} else if (plan.origin !== "listener") return false;
		else if (plan.schedule !== undefined) {
			const scheduled = planner.weekly?.find((item) => stamp(item) === plan.schedule) as { id: string } | undefined;
			if (
				!scheduled ||
				!Number.isSafeInteger(plan.occurrence) ||
				event.id !== "inspection:" + stamp([scheduled.id, plan.occurrence, plan.sourceId])
			)
				return false;
		} else if (event.channel !== "github" || event.id !== plan.sourceId) return false;
		if (!Array.isArray(plan.rules) || !plan.rules.length) return false;
		const rules = new Map(planner.rules.map((item) => [stamp(item), item]));
		const authorized = new Set<string>();
		for (const id of plan.rules) {
			const rule = rules.get(id) as { kind: string; paths: string[] } | undefined;
			if (rule?.kind !== "defect" || !Array.isArray(rule.paths)) return false;
			for (const path of rule.paths) authorized.add(path);
		}
		return isDeepStrictEqual([...authorized], paths);
	} finally {
		db.close();
	}
}

// Same authority as github-loop/{cli.mjs:pause,local.mjs:active} at 50114265.
// Re-read on both sides of IPC. An unrelated grant cannot pause a different project's manual work.
export function executionGrant(home: string, owner: string, projectId: string, botId: string, check?: GrantCheck) {
	const file = join(home, "github-loop", "config.json");
	try {
		const info = lstatSync(file, { throwIfNoEntry: false });
		if (!info) return "unbound";
		if (!info.isFile() || info.nlink !== 1 || realpathSync(file) !== file) return "invalid";
		const raw = readFileSync(file, "utf8");
		const grant = JSON.parse(raw);
		if (typeof grant.projectId !== "string" || !grant.projectId) return "invalid";
		if (grant.projectId !== projectId) return "unbound";
		if (grant.owner !== owner || grant.botId !== botId || grant.repository !== "lmy414/RoamBlocks") return "invalid";
		if (grant.enabled === true) {
			if (check?.automated && (!currentAssignment(home, grant, check) || readFileSync(file, "utf8") !== raw))
				return "invalid";
			return "enabled";
		}
		if (grant.enabled === false) return "paused";
	} catch {
		// Do not include configuration contents or private paths in diagnostics.
	}
	return "invalid";
}

// Pi AI 1.11.0 Usage.cost.totalFromProvider is the only proof of a billed amount in an AssistantEntry.
// Zero from an unpriced catalog entry is indistinguishable from missing pricing.
export function executorCharge(cost?: { total: number; totalFromProvider?: boolean }) {
	if (cost && Number.isFinite(cost.total) && cost.total >= 0) {
		if (cost.totalFromProvider === true) return { kind: "actual", amount: cost.total } as const;
		if (cost.total > 0) return { kind: "estimate", amount: cost.total } as const;
	}
	return { kind: "unknown" } as const;
}

export type ExecutorScope = Readonly<{
	role: "executor";
	owner: string;
	projectId: string;
	botId: string;
	task: string;
	worker: string;
	round: number;
	session: string;
}>;

export function executorScope(binding: Assignment, session: string, round: number): ExecutorScope {
	if (!session || binding.session !== session || !Number.isSafeInteger(round) || round < binding.round || round < 1)
		throw Error("执行会话或轮次不匹配");
	return Object.freeze({
		role: "executor",
		owner: binding.owner,
		projectId: binding.project,
		botId: binding.bot,
		task: binding.task,
		worker: binding.worker,
		round,
		session,
	});
}

export type ExecutorModel = Readonly<{
	provider: string;
	providerId?: string;
	model: string;
	estimate?: number;
	thinking?: "off" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";
}>;

// SessionModels.list summaries only. Definitions and credentials never cross the coordinator wire.
export type ExecutorOffer = {
	provider: string;
	name: string;
	providerName?: string;
	models: {
		model: string;
		reasoning: boolean;
		contextWindow?: number;
		cost?: { input: number; output: number; cacheRead: number; cacheWrite: number };
	}[];
};
// Pi 968e9384 providers/contract.ts:136-148 exposes rates per million tokens and the context window.
// There is no transcript in this RPC. Price one combined window at its highest advertised rate,
// rounded up to one millionth. Only a receipt can establish actual spend or a free call.
export function executionEstimate(item?: Pick<ExecutorOffer["models"][number], "cost" | "contextWindow">) {
	const cost = item?.cost;
	const tokens = item?.contextWindow;
	if (!cost || !tokens || !Number.isSafeInteger(tokens) || tokens < 1) return;
	const rates = [cost.input, cost.output, cost.cacheRead, cost.cacheWrite];
	if (!rates.every((rate) => Number.isFinite(rate) && rate >= 0)) return;
	const amount = Math.ceil(tokens * Math.max(...rates));
	return Number.isSafeInteger(amount) && amount > 0 ? amount / 1_000_000 : undefined;
}

// Normalize only the selected offer. A renamed or ambiguous provider must never redirect an approved round.
export function checkedExecutorModel(choice: ExecutorModel, offers: ExecutorOffer[]): ExecutorModel {
	const { provider, providerId, model, thinking } = choice;
	if (!provider?.trim() || !model?.trim()) throw Error("执行模型配置无效");
	const matches = offers.filter((row) => row.name === provider || row.provider === provider);
	const selected = matches[0];
	const options = selected?.models.filter((m) => m.model === model);
	const item = options?.[0];
	if (
		matches.length !== 1 ||
		options?.length !== 1 ||
		!item ||
		(providerId !== undefined && providerId !== selected.provider) ||
		(!item.reasoning && thinking !== undefined && thinking !== "off")
	)
		throw Error("执行模型选项已变化");
	const estimate = executionEstimate(item);
	if (choice.estimate !== undefined && choice.estimate !== estimate) throw Error("执行模型报价已变化");
	return Object.freeze({
		...(estimate === undefined ? {} : { estimate }),
		provider: selected.name,
		providerId: selected.provider,
		model,
		thinking: thinking ?? (item.reasoning ? "max" : "off"),
	});
}

export type ExecutorPolicy = {
	selectModel?: (
		scope: ExecutorScope,
		readOffers: () => Promise<ExecutorOffer[]>,
	) => ExecutorModel | undefined | Promise<ExecutorModel | undefined>;
	authorize?: (scope: ExecutorScope, model: ExecutorModel) => boolean | Promise<boolean>;
};

export type RoomRequest = Assignment & {
	budgetAttempt?: number;
	model?: ExecutorModel;
	deferModel?: boolean;
	op: "create" | "recover" | "offers" | "run" | "archive" | "check";
	input?: string;
	restore?: boolean;
};
export type RoomResult = {
	session?: string;
	offers?: ExecutorOffer[];
	currentModel?: ExecutorModel;
	archived?: boolean;
	retryAt?: number;
	report?: { text: string; failed: boolean; submission: string; aborted?: boolean };
};
export type ProjectCall = {
	op: "list" | "read" | "change" | "check" | "usage";
	path: string;
	sample?: string;
	before?: string;
	after?: string;
	offset?: number;
};
export function usageCall(sample: ExecutorScope & { entry: number }) {
	return { op: "usage" as const, round: sample.round, path: "", sample: JSON.stringify(sample) };
}

export type RoomPort = (request: RoomRequest) => Promise<RoomResult>;

// 用量与预算账本。以独立模块扩展任务账本：自建 usage_* 表，不改 ledger.ts，不改任何调用方文件。
//
// 源码依据（固定版本，本机已核对）：
// - @earendil-works/pi-ai 1.11.0，dist/types.d.ts：AssistantMessage.usage 为 Usage。
//   Usage.cost.total 是"最佳可得总额"；totalFromProvider 为 true 表示供应商实付，
//   为 false 或缺失表示目录估算。reasoning、imageOutput、cacheWrite1h 可缺失。
//   AssistantMessage.thinkingLevel 是 Pi 请求的推理档位，providerThinkingLevel 是供应商实际档位；
//   timestamp 是请求开始时刻，durationMs 是请求开始到结束的毫秒数，旧消息与延迟取回的结果可能缺失。
// - @earendil-works/pi-durable 1.11.0，dist/entries.d.ts：AssistantEntry 的 model 为 [AssistantMessage]。
//
// 只读取结构化字段。不保存消息正文、提示词、差异、审查意见、密钥、邮箱和任何自由文本。
// 金额沿用 pi-ai usage.cost 原值，不换算、不推断币种。
import { createHash } from "node:crypto";
import { DatabaseSync } from "node:sqlite";

export const ROLES = ["main", "listener", "planner", "executor", "reviewer"] as const;
export type Role = (typeof ROLES)[number];
export const PHASES = ["chat", "watch", "dispatch", "execute", "review"] as const;
export type Phase = (typeof PHASES)[number];
export const POLICIES = ["block", "notify", "record"] as const;
export type Policy = (typeof POLICIES)[number];
export const VERDICTS = ["pass", "revise", "hold"] as const;
export type Verdict = (typeof VERDICTS)[number];
export const THINKING_LEVELS = ["off", "minimal", "low", "medium", "high", "xhigh", "max"] as const;
export type CostBasis = "provider" | "catalog" | "unknown";
export const PRICINGS = ["priced", "free", "unknown"] as const;
/** 调用方声明的定价依据。 */
export type Pricing = (typeof PRICINGS)[number];
/** 落库后的定价依据。供应商实付单独记为 provider。 */
export type PricingBasis = Pricing | "provider";
export type Missing = "no-entry" | "no-usage";
export type BudgetScope = "task" | "project" | "project-month";
export type HoldScope = "task" | "project-month";
export type HoldReason = "task-budget" | "project-budget" | "unknown-cost" | "owner";
export type AdmitReason = "ok" | "held" | "task-budget" | "project-budget" | "unknown-cost";

const MISSINGS = ["no-entry", "no-usage"] as const;
const HOLD_SCOPES = ["task", "project-month"] as const;
const HOLD_REASONS = ["task-budget", "project-budget", "unknown-cost", "owner"] as const;
const ROLE_PHASE: Record<Role, Phase> = {
	main: "chat",
	listener: "watch",
	planner: "dispatch",
	executor: "execute",
	reviewer: "review",
};
// 标识只接受这类字符：既够用，又能挡住把自由文本写进账本。
const IDENT = /^[\w.:@/+#-]{1,200}$/;
const MAX_ROUND = 1_000_000;
const MAX_SCAN = 20_000;
const DEFAULT_LIMIT = 1_000;

// pi-ai AssistantMessage 的结构子集。传入整个 AssistantMessage 即可，本模块只读下列字段，不读 content。
export type UsageSource = {
	provider?: unknown;
	model?: unknown;
	api?: unknown;
	responseModel?: unknown;
	responseId?: unknown;
	thinkingLevel?: unknown;
	providerThinkingLevel?: unknown;
	usage?: unknown;
	timestamp?: unknown;
	durationMs?: unknown;
	stopReason?: unknown;
};

export type CallInput = {
	/** 稳定调用身份。同一提交内的第几条模型消息用 `<提交编号>#<序号>`。 */
	callId: string;
	role: Role;
	phase?: Phase;
	taskId?: string;
	worker?: string;
	round?: number;
	projectId?: string;
	botId?: string;
	sessionId?: string;
	/** 该次调用的 AssistantMessage。读不到条目时省略，并给出 missing。 */
	message?: UsageSource | null;
	missing?: Missing;
	/**
	 * 是否有可核实的定价依据。pi-ai 不区分"已知免费"和"没有定价信息"，
	 * 两者都是目录 0。不声明时，目录 0 记未知。
	 */
	pricing?: Pricing;
	verdict?: { decision: Verdict; head?: string };
	at?: number;
};

export type Call = {
	callId: string;
	at: number;
	role: Role;
	phase: Phase;
	taskId: string | null;
	worker: string | null;
	round: number | null;
	projectId: string | null;
	botId: string | null;
	sessionId: string | null;
	provider: string | null;
	model: string | null;
	api: string | null;
	responseModel: string | null;
	responseId: string | null;
	thinkingLevel: string | null;
	providerThinkingLevel: string | null;
	stopReason: string | null;
	input: number | null;
	output: number | null;
	cacheRead: number | null;
	cacheWrite: number | null;
	cacheWrite1h: number | null;
	reasoning: number | null;
	imageOutput: number | null;
	totalTokens: number | null;
	costInput: number | null;
	costOutput: number | null;
	costCacheRead: number | null;
	costCacheWrite: number | null;
	costTotal: number | null;
	basis: CostBasis;
	pricing: PricingBasis;
	durationMs: number | null;
	verdict: Verdict | null;
	verdictHead: string | null;
};

export type CallFilter = {
	taskId?: string;
	projectId?: string;
	role?: Role;
	phase?: Phase;
	from?: number;
	to?: number;
	limit?: number;
};

export type Totals = {
	calls: number;
	tokens: {
		input: number;
		output: number;
		cacheRead: number;
		cacheWrite: number;
		cacheWrite1h: number;
		reasoning: number;
		imageOutput: number;
		total: number;
	};
	/** 有多少条调用报告了对应字段。缺字段不等于零。 */
	reported: { tokens: number; reasoning: number; imageOutput: number; duration: number };
	cost: { billed: number; estimated: number; unknownCalls: number; complete: boolean };
	/** 各定价依据的调用条数。 */
	pricing: { provider: number; priced: number; free: number; unknown: number };
	durationMs: number;
};

export type ReviewRecord = {
	round: number | null;
	head: string | null;
	decision: Verdict | null;
	at: number;
	calls: number;
	totals: Totals;
};

export type ModelUse = { provider: string | null; model: string | null; thinkingLevel: string | null; calls: number };

export type TaskSummary = {
	taskId: string;
	totals: Totals;
	byRole: Partial<Record<Role, Totals>>;
	byPhase: Partial<Record<Phase, Totals>>;
	rounds: number[];
	executeRounds: number[];
	/** 第 2 轮及以后的执行轮，即实际发生的返工。 */
	reworkRounds: number[];
	reviews: ReviewRecord[];
	firstReview: ReviewRecord | null;
	/** 第 2 次及以后的审查，即复审。 */
	reReviews: ReviewRecord[];
	decisions: { pass: number; revise: number; hold: number; unknown: number };
	reviseCount: number;
	models: ModelUse[];
};

export type ProjectTaskLine = {
	taskId: string;
	totals: Totals;
	executeRounds: number[];
	reworkRounds: number[];
	reviews: number;
	decisions: { pass: number; revise: number; hold: number; unknown: number };
};

export type ProjectSummary = {
	projectId: string;
	month: string;
	totals: Totals;
	byRole: Partial<Record<Role, Totals>>;
	byPhase: Partial<Record<Phase, Totals>>;
	tasks: ProjectTaskLine[];
	budget: BudgetState | null;
	holds: Hold[];
};

export type BudgetState = {
	scope: BudgetScope;
	key: string;
	month: string | null;
	limit: number;
	policy: Policy;
	spent: number;
	reserved: number;
	remaining: number;
	projected: number;
	unknownCalls: number;
	overspent: boolean;
};

export type Hold = { scope: HoldScope; key: string; reason: HoldReason; at: number };

export type AdmitInput = {
	projectId?: string;
	taskId?: string;
	at?: number;
	estimate?: number | null;
	pricing?: Pricing;
};

export type QuoteInput = {
	quoteId: string;
	projectId?: string;
	taskId?: string;
	at?: number;
	estimate?: number | null;
	pricing?: Pricing;
	ttlMs?: number;
};
export type QuoteState = "held" | "settled" | "cancelled" | "expired" | "denied";
export type Quote = AdmitResult & {
	quoteId: string;
	reserved: number;
	expiresAt: number;
	state: QuoteState;
	duplicate: boolean;
};
export type BudgetNotice = Hold & { policy: Policy; spent: number; projected: number; limit: number };

export type AdmitResult = {
	allowed: boolean;
	overspent: boolean;
	needsOwner: boolean;
	reason: AdmitReason;
	estimate: number | null;
	task: BudgetState | null;
	project: BudgetState | null;
	holds: Hold[];
};

// 表结构与列名同源，避免插入列与建表列不一致。
const CALL_COLUMNS: [string, string][] = [
	["call_id", "TEXT PRIMARY KEY"],
	["digest", "TEXT NOT NULL"],
	["started_at", "INTEGER NOT NULL"],
	["role", "TEXT NOT NULL"],
	["phase", "TEXT NOT NULL"],
	["task_id", "TEXT"],
	["worker", "TEXT"],
	["round", "INTEGER"],
	["project_id", "TEXT"],
	["bot_id", "TEXT"],
	["session_id", "TEXT"],
	["provider", "TEXT"],
	["model", "TEXT"],
	["api", "TEXT"],
	["response_model", "TEXT"],
	["response_id", "TEXT"],
	["thinking_level", "TEXT"],
	["provider_thinking_level", "TEXT"],
	["stop_reason", "TEXT"],
	["input", "INTEGER"],
	["output", "INTEGER"],
	["cache_read", "INTEGER"],
	["cache_write", "INTEGER"],
	["cache_write_1h", "INTEGER"],
	["reasoning", "INTEGER"],
	["image_output", "INTEGER"],
	["total_tokens", "INTEGER"],
	["cost_input", "REAL"],
	["cost_output", "REAL"],
	["cost_cache_read", "REAL"],
	["cost_cache_write", "REAL"],
	["cost_total", "REAL"],
	["basis", "TEXT NOT NULL"],
	["pricing", "TEXT NOT NULL DEFAULT 'unknown'"],
	["duration_ms", "INTEGER"],
	["verdict", "TEXT"],
	["verdict_head", "TEXT"],
];
const COLUMNS = CALL_COLUMNS.map(([name]) => name);
// 标识符一律加引号，避免列名与关键字或保留字冲突。
const quoted = (names: readonly string[]) => names.map((name) => `"${name}"`).join(",");
const SCHEMA = [
	`CREATE TABLE IF NOT EXISTS usage_calls(${CALL_COLUMNS.map(([name, type]) => `"${name}" ${type}`).join(",")})`,
	'CREATE INDEX IF NOT EXISTS usage_calls_task ON usage_calls("task_id", "started_at")',
	'CREATE INDEX IF NOT EXISTS usage_calls_project ON usage_calls("project_id", "started_at")',
	'CREATE TABLE IF NOT EXISTS usage_budgets("scope" TEXT NOT NULL, "key" TEXT NOT NULL, "limit_amount" REAL NOT NULL, "policy" TEXT NOT NULL, "updated_at" INTEGER NOT NULL, PRIMARY KEY("scope", "key"))',
	'CREATE TABLE IF NOT EXISTS usage_holds("scope" TEXT NOT NULL, "key" TEXT NOT NULL, "reason" TEXT NOT NULL, "at" INTEGER NOT NULL, PRIMARY KEY("scope", "key"))',
	`CREATE TABLE IF NOT EXISTS usage_quotes(
 quote_id TEXT PRIMARY KEY, project_id TEXT, task_id TEXT, created_at INTEGER NOT NULL,
 expires_at INTEGER NOT NULL, reserved REAL NOT NULL, request TEXT NOT NULL, admission TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('held','cancelled','settled')), call_id TEXT UNIQUE)`,
	"CREATE INDEX IF NOT EXISTS usage_quotes_task ON usage_quotes(task_id,state,expires_at)",
	"CREATE INDEX IF NOT EXISTS usage_quotes_project ON usage_quotes(project_id,state,expires_at)",
	`CREATE TABLE IF NOT EXISTS usage_notices(
 scope TEXT NOT NULL, key TEXT NOT NULL, reason TEXT NOT NULL, at INTEGER NOT NULL,
 policy TEXT NOT NULL, spent REAL NOT NULL, projected REAL NOT NULL, limit_amount REAL NOT NULL,
 PRIMARY KEY(scope,key,reason))`,
].join("; ");

function num(value: unknown): number | null {
	if (typeof value === "number") return Number.isFinite(value) ? value : null;
	if (typeof value === "bigint") {
		const n = Number(value);
		return Number.isFinite(n) ? n : null;
	}
	return null;
}
function text(value: unknown): string | null {
	return typeof value === "string" && value.length > 0 ? value : null;
}
function count(value: unknown): number | null {
	const n = num(value);
	return n !== null && n >= 0 ? n : null;
}
function amount(value: unknown): number | null {
	const n = num(value);
	return n !== null && n >= 0 ? n : null;
}
function label(value: unknown): string | null {
	if (typeof value !== "string" || !value.length || value.length > 200) return null;
	return /[\p{Cc}\p{Cf}\p{Z}]/u.test(value) ? null : value;
}
function quotedAmount({ estimate, pricing }: AdmitInput) {
	if (estimate != null && amount(estimate) === null) throw Error("预估费用不合规");
	if (pricing !== undefined) oneOf("定价依据", pricing, PRICINGS);
	if (pricing === "free") {
		if (estimate) throw Error("免费报价不能有费用");
		return 0;
	}
	return pricing !== "unknown" && estimate != null && estimate > 0 ? estimate : null;
}
function money(n: number) {
	if (!Number.isFinite(n)) throw Error("金额超出范围");
	return Number(n.toPrecision(15));
}
function round6(n: number): number {
	return Math.round(n * 1e6) / 1e6;
}
function requireIdent(name: string, value: unknown): string {
	if (typeof value !== "string" || !IDENT.test(value)) throw Error(`${name} 不合规`);
	return value;
}
function optionalIdent(name: string, value: unknown): string | null {
	if (value === undefined || value === null) return null;
	return requireIdent(name, value);
}
function oneOf<T extends string>(name: string, value: unknown, allowed: readonly T[]): T {
	if (typeof value !== "string" || !allowed.includes(value as T)) throw Error(`${name} 不合规`);
	return value as T;
}
// 缺失即留空：旧消息没有推理档位，Pi 升级后也可能出现新档位，都不该让整条用量丢失。
function level(value: unknown): string | null {
	if (value === undefined || value === null) return null;
	return typeof value === "string" && /^[a-z0-9_-]{1,32}$/i.test(value) ? value : null;
}
function asObject(value: unknown): Record<string, unknown> | null {
	return value !== null && typeof value === "object" && !Array.isArray(value)
		? (value as Record<string, unknown>)
		: null;
}

/** 项目月度键形如 `<项目编号>:<YYYY-MM>`。项目编号本身可能含冒号，所以从末尾取月份。 */
export function splitProjectMonth(key: string): { projectId: string; month: string } | null {
	const parts = /^(.+):(\d{4}-\d{2})$/.exec(key);
	return parts ? { projectId: parts[1], month: parts[2] } : null;
}

function scopeKey(scope: BudgetScope, key: string) {
	if (scope !== "project-month") return requireIdent("预算键", key);
	const parts = splitProjectMonth(key);
	if (!parts || !monthRange(parts.month)) throw Error("月份不合规");
	requireIdent("项目编号", parts.projectId);
	return key;
}

/** 本机时区的自然月键，例如 2026-12。 */
export function monthKey(at: number): string {
	const d = new Date(at);
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}
export function monthRange(month: string): { from: number; to: number } | null {
	const m = /^(\d{4})-(\d{2})$/.exec(month);
	if (!m) return null;
	const year = Number(m[1]);
	const index = Number(m[2]) - 1;
	if (year < 1000 || index < 0 || index > 11) return null;
	return { from: new Date(year, index, 1).getTime(), to: new Date(year, index + 1, 1).getTime() };
}

function normalize(input: CallInput): Call {
	const callId = requireIdent("调用身份", input.callId);
	const at = num(input.at) ?? num(input.message?.timestamp) ?? Date.now();
	if (!Number.isSafeInteger(at) || at < 0 || !monthRange(monthKey(at))) throw Error("时间不合规");
	const role = oneOf("角色", input.role, ROLES);
	const phase = input.phase === undefined ? ROLE_PHASE[role] : oneOf("阶段", input.phase, PHASES);
	if (input.message === undefined || input.message === null) {
		if (input.missing === undefined) throw Error("缺少用量来源");
		oneOf("缺失原因", input.missing, MISSINGS);
	} else if (input.missing !== undefined) oneOf("缺失原因", input.missing, MISSINGS);
	const message = asObject(input.message);
	const usage = message ? asObject(message.usage) : null;
	const cost = usage ? asObject(usage.cost) : null;
	const costTotal = cost ? amount(cost.total) : null;
	const declared = input.pricing === undefined ? null : oneOf("定价依据", input.pricing, PRICINGS);
	// 实付、估算、未知三分。只有供应商明确报告计费才是实付。
	// pi-ai 1.11.0 的 calculateCost 对目录估算一律置 totalFromProvider=false，费率全 0 的占位目录项和真免费在
	// usage 上完全一样。所以目录 0 必须由调用方声明依据，不声明就记未知。
	let basis: CostBasis = "unknown";
	let pricing: PricingBasis = "unknown";
	if (costTotal !== null) {
		if (cost?.totalFromProvider === true) {
			basis = "provider";
			pricing = "provider";
		} else if (declared === "unknown") {
			basis = "unknown";
			pricing = "unknown";
		} else if (declared === "priced" || declared === "free") {
			basis = "catalog";
			pricing = declared;
		} else if (costTotal > 0) {
			basis = "catalog";
			pricing = "priced";
		}
	}
	const round = input.round === undefined || input.round === null ? null : input.round;
	if (round !== null && (!Number.isSafeInteger(round) || round < 1 || round > MAX_ROUND)) throw Error("轮次不合规");
	const verdict = input.verdict ? oneOf("审查结论", input.verdict.decision, VERDICTS) : null;
	return {
		callId,
		at,
		role,
		phase,
		taskId: optionalIdent("任务编号", input.taskId),
		worker: optionalIdent("执行者标识", input.worker),
		round,
		projectId: optionalIdent("项目编号", input.projectId),
		botId: optionalIdent("Bot 编号", input.botId),
		sessionId: optionalIdent("会话编号", input.sessionId),
		provider: message ? optionalIdent("供应商", message.provider) : null,
		model: message ? optionalIdent("模型", message.model) : null,
		api: message ? label(message.api) : null,
		responseModel: message ? label(message.responseModel) : null,
		responseId: message ? label(message.responseId) : null,
		thinkingLevel: message ? level(message.thinkingLevel) : null,
		providerThinkingLevel: message ? label(message.providerThinkingLevel) : null,
		stopReason: message ? label(message.stopReason) : null,
		input: usage ? count(usage.input) : null,
		output: usage ? count(usage.output) : null,
		cacheRead: usage ? count(usage.cacheRead) : null,
		cacheWrite: usage ? count(usage.cacheWrite) : null,
		cacheWrite1h: usage ? count(usage.cacheWrite1h) : null,
		reasoning: usage ? count(usage.reasoning) : null,
		imageOutput: usage ? count(usage.imageOutput) : null,
		totalTokens: usage ? count(usage.totalTokens) : null,
		costInput: cost ? amount(cost.input) : null,
		costOutput: cost ? amount(cost.output) : null,
		costCacheRead: cost ? amount(cost.cacheRead) : null,
		costCacheWrite: cost ? amount(cost.cacheWrite) : null,
		costTotal,
		basis,
		pricing,
		durationMs: message ? count(message.durationMs) : null,
		verdict,
		verdictHead: input.verdict ? optionalIdent("审查提交", input.verdict.head) : null,
	};
}

// 去重只比对调用事实。at 可能由调用方合成，verdict 可事后补记，两者不进摘要。
function facts(call: Call): unknown[] {
	return [
		call.callId,
		call.role,
		call.phase,
		call.taskId,
		call.worker,
		call.round,
		call.projectId,
		call.botId,
		call.sessionId,
		call.provider,
		call.model,
		call.api,
		call.responseModel,
		call.responseId,
		call.thinkingLevel,
		call.providerThinkingLevel,
		call.stopReason,
		call.input,
		call.output,
		call.cacheRead,
		call.cacheWrite,
		call.cacheWrite1h,
		call.reasoning,
		call.imageOutput,
		call.totalTokens,
		call.costInput,
		call.costOutput,
		call.costCacheRead,
		call.costCacheWrite,
		call.costTotal,
		call.basis,
		call.pricing,
		call.durationMs,
	];
}

function toRow(call: Call, digest: string): Record<string, string | number | null> {
	return {
		call_id: call.callId,
		digest,
		started_at: call.at,
		role: call.role,
		phase: call.phase,
		task_id: call.taskId,
		worker: call.worker,
		round: call.round,
		project_id: call.projectId,
		bot_id: call.botId,
		session_id: call.sessionId,
		provider: call.provider,
		model: call.model,
		api: call.api,
		response_model: call.responseModel,
		response_id: call.responseId,
		thinking_level: call.thinkingLevel,
		provider_thinking_level: call.providerThinkingLevel,
		stop_reason: call.stopReason,
		input: call.input,
		output: call.output,
		cache_read: call.cacheRead,
		cache_write: call.cacheWrite,
		cache_write_1h: call.cacheWrite1h,
		reasoning: call.reasoning,
		image_output: call.imageOutput,
		total_tokens: call.totalTokens,
		cost_input: call.costInput,
		cost_output: call.costOutput,
		cost_cache_read: call.costCacheRead,
		cost_cache_write: call.costCacheWrite,
		cost_total: call.costTotal,
		basis: call.basis,
		pricing: call.pricing,
		duration_ms: call.durationMs,
		verdict: call.verdict,
		verdict_head: call.verdictHead,
	};
}

function toCall(row: Record<string, unknown>): Call {
	return {
		callId: text(row.call_id) ?? "",
		at: num(row.started_at) ?? 0,
		role: (text(row.role) ?? "main") as Role,
		phase: (text(row.phase) ?? "chat") as Phase,
		taskId: text(row.task_id),
		worker: text(row.worker),
		round: num(row.round),
		projectId: text(row.project_id),
		botId: text(row.bot_id),
		sessionId: text(row.session_id),
		provider: text(row.provider),
		model: text(row.model),
		api: text(row.api),
		responseModel: text(row.response_model),
		responseId: text(row.response_id),
		thinkingLevel: text(row.thinking_level),
		providerThinkingLevel: text(row.provider_thinking_level),
		stopReason: text(row.stop_reason),
		input: num(row.input),
		output: num(row.output),
		cacheRead: num(row.cache_read),
		cacheWrite: num(row.cache_write),
		cacheWrite1h: num(row.cache_write_1h),
		reasoning: num(row.reasoning),
		imageOutput: num(row.image_output),
		totalTokens: num(row.total_tokens),
		costInput: num(row.cost_input),
		costOutput: num(row.cost_output),
		costCacheRead: num(row.cost_cache_read),
		costCacheWrite: num(row.cost_cache_write),
		costTotal: num(row.cost_total),
		basis: (text(row.basis) ?? "unknown") as CostBasis,
		pricing: (text(row.pricing) ?? "unknown") as PricingBasis,
		durationMs: num(row.duration_ms),
		verdict: text(row.verdict) as Verdict | null,
		verdictHead: text(row.verdict_head),
	};
}

export function emptyTotals(): Totals {
	return {
		calls: 0,
		tokens: {
			input: 0,
			output: 0,
			cacheRead: 0,
			cacheWrite: 0,
			cacheWrite1h: 0,
			reasoning: 0,
			imageOutput: 0,
			total: 0,
		},
		reported: { tokens: 0, reasoning: 0, imageOutput: 0, duration: 0 },
		cost: { billed: 0, estimated: 0, unknownCalls: 0, complete: true },
		pricing: { provider: 0, priced: 0, free: 0, unknown: 0 },
		durationMs: 0,
	};
}

function addToken(totals: Totals, key: keyof Totals["tokens"], value: number | null) {
	if (value !== null) totals.tokens[key] = round6(totals.tokens[key] + value);
}

export function addCall(totals: Totals, call: Call) {
	totals.calls++;
	addToken(totals, "input", call.input);
	addToken(totals, "output", call.output);
	addToken(totals, "cacheRead", call.cacheRead);
	addToken(totals, "cacheWrite", call.cacheWrite);
	addToken(totals, "cacheWrite1h", call.cacheWrite1h);
	addToken(totals, "reasoning", call.reasoning);
	addToken(totals, "imageOutput", call.imageOutput);
	addToken(totals, "total", call.totalTokens);
	if (call.totalTokens !== null) totals.reported.tokens++;
	if (call.reasoning !== null) totals.reported.reasoning++;
	if (call.imageOutput !== null) totals.reported.imageOutput++;
	if (call.durationMs !== null) {
		totals.reported.duration++;
		totals.durationMs += call.durationMs;
	}
	totals.pricing[call.pricing]++;
	// 未知费用不并入实付，也不并入估算。
	if (call.basis === "provider" && call.costTotal !== null)
		totals.cost.billed = money(totals.cost.billed + call.costTotal);
	else if (call.basis === "catalog" && call.costTotal !== null)
		totals.cost.estimated = money(totals.cost.estimated + call.costTotal);
	else totals.cost.unknownCalls++;
	totals.cost.complete = totals.cost.unknownCalls === 0;
}

function bucket<T extends string>(map: Partial<Record<T, Totals>>, key: T, call: Call) {
	const totals = map[key] ?? emptyTotals();
	map[key] = totals;
	addCall(totals, call);
}

function decisionsOf(reviews: ReviewRecord[]) {
	const decisions = { pass: 0, revise: 0, hold: 0, unknown: 0 };
	for (const review of reviews) {
		if (review.decision === null) decisions.unknown++;
		else decisions[review.decision]++;
	}
	return decisions;
}

function reviewGroups(calls: Call[]): ReviewRecord[] {
	const groups = new Map<string, ReviewRecord>();
	for (const call of calls) {
		if (call.role !== "reviewer" && call.phase !== "review") continue;
		// audit.ts 的 reviewerId 为补证复审分配新会话。旧账缺少会话编号时仍按轮次和提交汇总。
		const key = JSON.stringify([call.round, call.sessionId, call.sessionId === null ? call.verdictHead : null]);
		let current = groups.get(key);
		if (!current) {
			current = {
				round: call.round,
				head: call.verdictHead,
				decision: call.verdict,
				at: call.at,
				calls: 0,
				totals: emptyTotals(),
			};
			groups.set(key, current);
		}
		current.calls++;
		addCall(current.totals, call);
		current.at = Math.min(current.at, call.at);
		if (current.decision === null && call.verdict !== null) current.decision = call.verdict;
		if (current.head === null && call.verdictHead !== null) current.head = call.verdictHead;
	}
	return [...groups.values()].sort((a, b) => a.at - b.at);
}

function modelUses(calls: Call[]): ModelUse[] {
	const uses = new Map<string, ModelUse>();
	for (const call of calls) {
		const key = `${call.provider ?? "-"}|${call.model ?? "-"}|${call.thinkingLevel ?? "-"}`;
		const use = uses.get(key) ?? {
			provider: call.provider,
			model: call.model,
			thinkingLevel: call.thinkingLevel,
			calls: 0,
		};
		use.calls++;
		uses.set(key, use);
	}
	return [...uses.values()].sort((a, b) => b.calls - a.calls);
}

function distinctRounds(calls: Call[]): number[] {
	return [...new Set(calls.map((c) => c.round).filter((r): r is number => r !== null))].sort((a, b) => a - b);
}

export class UsageStore {
	readonly db: DatabaseSync;
	private readonly own: boolean;

	/**
	 * 传 DatabaseSync 表示共用账本连接；传路径表示自己开连接（Pi 宿主侧只能这样）。
	 * create 为 false 时不建表，供只读查询入口使用。
	 */
	constructor(source: DatabaseSync | string, options: { create?: boolean } = {}) {
		if (typeof source === "string") {
			this.db = new DatabaseSync(source, { readOnly: options.create === false });
			this.own = true;
		} else {
			this.db = source;
			this.own = false;
		}
		this.db.exec("PRAGMA busy_timeout=4000");
		if (options.create !== false) {
			this.transaction(() => {
				this.db.exec(SCHEMA);
				// 早期建表的库没有 pricing 列，补列后旧行按未知处理。
				const info = this.db.prepare("SELECT name FROM pragma_table_info('usage_calls')").all();
				const columns = info as Record<string, unknown>[];
				if (!columns.some((column) => text(column.name) === "pricing"))
					this.db.exec("ALTER TABLE usage_calls ADD COLUMN \"pricing\" TEXT NOT NULL DEFAULT 'unknown'");
			});
		}
	}

	close() {
		if (this.own) this.db.close();
	}

	// 继承 Ledger.change 的写锁。宿主已开事务时只回滚本次操作，不提交宿主事务。
	private transaction<T>(work: () => T): T {
		const nested = this.db.isTransaction;
		this.db.exec(nested ? "SAVEPOINT usage_write" : "BEGIN IMMEDIATE");
		try {
			const result = work();
			this.db.exec(nested ? "RELEASE usage_write" : "COMMIT");
			return result;
		} catch (error) {
			if (this.db.isTransaction) this.db.exec(nested ? "ROLLBACK TO usage_write; RELEASE usage_write" : "ROLLBACK");
			throw error;
		}
	}

	quote(input: QuoteInput): Quote {
		const quoteId = requireIdent("预留编号", input.quoteId);
		const projectId = optionalIdent("项目编号", input.projectId);
		const taskId = optionalIdent("任务编号", input.taskId);
		const pricing = input.pricing === undefined ? undefined : oneOf("定价依据", input.pricing, PRICINGS);
		const estimate = input.estimate ?? null;
		const quoted = quotedAmount({ pricing, estimate });
		const ttl = input.ttlMs ?? 600_000;
		if (!Number.isSafeInteger(ttl) || ttl <= 0) throw Error("预留时长不合规");
		const request = JSON.stringify([projectId, taskId, estimate, pricing, ttl]);
		return this.transaction(() => {
			const at = input.at ?? Date.now();
			if (!Number.isSafeInteger(at) || at < 0 || !Number.isSafeInteger(at + ttl) || !monthRange(monthKey(at)))
				throw Error("预留时间不合规");
			const row = this.db.prepare("SELECT * FROM usage_quotes WHERE quote_id=?").get(quoteId);
			if (row) {
				if (row.request !== request) throw Error("预留身份冲突");
				const expiresAt = Number(row.expires_at);
				const state =
					row.state === "held" && expiresAt <= at
						? "expired"
						: oneOf("预留状态", row.state, ["held", "settled", "cancelled"] as const);
				const original: AdmitResult = JSON.parse(String(row.admission));
				return {
					...original,
					allowed: state === "held",
					quoteId,
					expiresAt,
					state,
					duplicate: true,
					reserved: state === "held" ? Number(row.reserved) : 0,
				};
			}
			const reserved = quoted ?? 0;
			const result = this.admit(
				{
					projectId: projectId ?? undefined,
					taskId: taskId ?? undefined,
					at,
					estimate: quoted,
				},
				quoted === null,
			);
			this.applyPolicy(result, at, "quote");
			if (!result.allowed)
				return {
					...result,
					holds: this.holdsFor(input.projectId, input.taskId, monthKey(at)),
					quoteId,
					reserved: 0,
					expiresAt: at,
					state: "denied",
					duplicate: false,
				};
			const expiresAt = at + ttl;
			this.db
				.prepare(`INSERT INTO usage_quotes(quote_id,project_id,task_id,created_at,expires_at,reserved,request,admission,state)
 VALUES(?,?,?,?,?,?,?,?,'held')`)
				.run(quoteId, projectId, taskId, at, expiresAt, reserved, request, JSON.stringify(result));
			return { ...result, quoteId, reserved, expiresAt, state: "held", duplicate: false };
		});
	}

	cancel(quoteId: string): void {
		this.db
			.prepare("UPDATE usage_quotes SET state='cancelled' WHERE quote_id=? AND state='held'")
			.run(requireIdent("预留编号", quoteId));
	}

	// 暂停或超时不能抹掉已发出的调用。仅核对原归属和回执，不再次授权。
	settle(quoteId: string, input: CallInput): { recorded: boolean; call: Call } {
		const id = requireIdent("预留编号", quoteId);
		return this.transaction(() => {
			const row = this.db.prepare("SELECT * FROM usage_quotes WHERE quote_id=?").get(id);
			if (!row || row.state === "cancelled") throw Error("预留不存在或已取消");
			const call = normalize({ ...input, at: input.at ?? num(input.message?.timestamp) ?? Number(row.created_at) });
			if (
				row.task_id !== call.taskId ||
				row.project_id !== call.projectId ||
				(row.call_id !== null && row.call_id !== call.callId)
			)
				throw Error("结算归属冲突");
			if (row.state === "held")
				this.db.prepare("UPDATE usage_quotes SET state='settled',call_id=? WHERE quote_id=?").run(call.callId, id);
			return this.insert(call);
		});
	}

	record(input: CallInput): { recorded: boolean; call: Call } {
		const call = normalize(input);
		return this.transaction(() => this.insert(call));
	}

	private insert(call: Call) {
		const digest = createHash("sha256")
			.update(JSON.stringify(facts(call)))
			.digest("hex");
		const existing = this.db.prepare("SELECT * FROM usage_calls WHERE call_id=?").get(call.callId);
		if (existing) {
			if (existing.digest !== digest) throw Error("调用身份冲突");
			if (
				call.verdict !== null &&
				existing.verdict !== null &&
				(existing.verdict !== call.verdict || existing.verdict_head !== call.verdictHead)
			)
				throw Error("审查结论冲突");
			return { recorded: false, call: toCall(existing) };
		}
		const row = toRow(call, digest);
		for (const column of COLUMNS) if (!(column in row)) throw Error("列缺失");
		this.db
			.prepare(`INSERT INTO usage_calls(${quoted(COLUMNS)}) VALUES(${COLUMNS.map(() => "?").join(",")})`)
			.run(...COLUMNS.map((column) => row[column] ?? null));
		if (call.taskId || call.projectId) {
			const admission = this.check({
				at: call.at,
				taskId: call.taskId ?? undefined,
				projectId: call.projectId ?? undefined,
			});
			this.applyPolicy(admission, call.at, "record");
		}
		return { recorded: true, call };
	}

	/** 审查结论可事后补记。已有不同结论时报错，不覆盖。 */
	attachVerdict(callId: string, verdict: { decision: Verdict; head?: string }) {
		const id = requireIdent("调用身份", callId);
		const decision = oneOf("审查结论", verdict.decision, VERDICTS);
		const head = optionalIdent("审查提交", verdict.head);
		this.transaction(() => {
			const found = this.db.prepare('SELECT "verdict", "verdict_head" FROM usage_calls WHERE "call_id"=?').get(id);
			if (!found) throw Error("调用不存在");
			const existing = text((found as Record<string, unknown> | undefined)?.verdict);
			if (
				(existing && existing !== decision) ||
				(found.verdict_head !== null && head !== null && found.verdict_head !== head)
			)
				throw Error("审查结论冲突");
			this.db
				.prepare('UPDATE usage_calls SET "verdict"=?, "verdict_head"=coalesce(?,"verdict_head") WHERE "call_id"=?')
				.run(decision, head, id);
		});
	}

	calls(filter: CallFilter = {}): Call[] {
		return this.readCalls(filter, true);
	}

	private readCalls(filter: CallFilter, paged = false): Call[] {
		const where: string[] = [];
		const params: (string | number)[] = [];
		if (filter.taskId !== undefined) {
			where.push('"task_id"=?');
			params.push(requireIdent("任务编号", filter.taskId));
		}
		if (filter.projectId !== undefined) {
			where.push('"project_id"=?');
			params.push(requireIdent("项目编号", filter.projectId));
		}
		if (filter.role !== undefined) {
			where.push('"role"=?');
			params.push(oneOf("角色", filter.role, ROLES));
		}
		if (filter.phase !== undefined) {
			where.push('"phase"=?');
			params.push(oneOf("阶段", filter.phase, PHASES));
		}
		if (filter.from !== undefined) {
			where.push('"started_at">=?');
			params.push(filter.from);
		}
		if (filter.to !== undefined) {
			where.push('"started_at"<?');
			params.push(filter.to);
		}
		const limit = Math.min(Math.max(1, Math.trunc(filter.limit ?? DEFAULT_LIMIT)), MAX_SCAN);
		const clause = where.length ? ` WHERE ${where.join(" AND ")}` : "";
		const sql = `SELECT * FROM usage_calls${clause} ORDER BY "started_at" ASC, "call_id" ASC ${paged ? "LIMIT ?" : ""}`;
		if (paged) params.push(limit);
		const rows = this.db.prepare(sql).all(...params) as Record<string, unknown>[];
		return rows.map(toCall);
	}

	taskSummary(taskId: string): TaskSummary {
		const id = requireIdent("任务编号", taskId);
		const calls = this.readCalls({ taskId: id });
		const totals = emptyTotals();
		const byRole: Partial<Record<Role, Totals>> = {};
		const byPhase: Partial<Record<Phase, Totals>> = {};
		for (const call of calls) {
			addCall(totals, call);
			bucket(byRole, call.role, call);
			bucket(byPhase, call.phase, call);
		}
		const executeRounds = distinctRounds(calls.filter((c) => c.role === "executor" || c.phase === "execute"));
		const reviews = reviewGroups(calls);
		const decisions = decisionsOf(reviews);
		return {
			taskId: id,
			totals,
			byRole,
			byPhase,
			rounds: distinctRounds(calls),
			executeRounds,
			reworkRounds: executeRounds.filter((round) => round >= 2),
			reviews,
			firstReview: reviews[0] ?? null,
			reReviews: reviews.slice(1),
			decisions,
			reviseCount: decisions.revise,
			models: modelUses(calls),
		};
	}

	projectSummary(projectId: string, month = monthKey(Date.now())): ProjectSummary {
		const id = requireIdent("项目编号", projectId);
		const range = monthRange(month);
		if (!range) throw Error("月份不合规");
		const calls = this.readCalls({ projectId: id, from: range.from, to: range.to });
		const totals = emptyTotals();
		const byRole: Partial<Record<Role, Totals>> = {};
		const byPhase: Partial<Record<Phase, Totals>> = {};
		const byTask = new Map<string, Call[]>();
		for (const call of calls) {
			addCall(totals, call);
			bucket(byRole, call.role, call);
			bucket(byPhase, call.phase, call);
			if (call.taskId !== null) {
				const list = byTask.get(call.taskId) ?? [];
				list.push(call);
				byTask.set(call.taskId, list);
			}
		}
		const tasks: ProjectTaskLine[] = [...byTask.entries()]
			.map(([taskId, list]) => {
				const executeRounds = distinctRounds(list.filter((c) => c.role === "executor" || c.phase === "execute"));
				const reviews = reviewGroups(list);
				const taskTotals = emptyTotals();
				for (const call of list) addCall(taskTotals, call);
				return {
					taskId,
					totals: taskTotals,
					executeRounds,
					reworkRounds: executeRounds.filter((round) => round >= 2),
					reviews: reviews.length,
					decisions: decisionsOf(reviews),
				};
			})
			.sort((a, b) => b.totals.calls - a.totals.calls);
		const now = Date.now();
		const recurring = this.budgetState("project", id, range.from, undefined, now);
		const monthly = this.budgetState("project-month", `${id}:${month}`, range.from, undefined, now);
		return {
			projectId: id,
			month,
			totals,
			byRole,
			byPhase,
			tasks,
			budget: monthly ?? recurring,
			holds: this.holdsFor(id, undefined, month),
		};
	}

	private budget(scope: BudgetScope, key: string): { limit: number; policy: Policy } | null {
		const row = this.db
			.prepare('SELECT "limit_amount", "policy" FROM usage_budgets WHERE "scope"=? AND "key"=?')
			.get(scope, key) as Record<string, unknown> | undefined;
		if (!row) return null;
		const limit = amount(row.limit_amount);
		if (limit === null) throw Error("预算不合规");
		return { limit, policy: oneOf("超支策略", row.policy, POLICIES) };
	}

	private setBudget(scope: BudgetScope, key: string, limit: number, policy: Policy) {
		if (!Number.isFinite(limit) || limit < 0) throw Error("预算不合规");
		this.db
			.prepare(
				'INSERT INTO usage_budgets("scope", "key", "limit_amount", "policy", "updated_at") VALUES(?,?,?,?,?) ON CONFLICT("scope", "key") DO UPDATE SET "limit_amount"=excluded."limit_amount", "policy"=excluded."policy", "updated_at"=excluded."updated_at"',
			)
			.run(scope, key, limit, policy, Date.now());
	}

	/** 单项任务预算，覆盖该任务的所有轮次。未设置即不限制，兼容存量项目。 */
	setTaskBudget(taskId: string, limit: number, policy: Policy = "block") {
		this.setBudget("task", requireIdent("任务编号", taskId), limit, oneOf("超支策略", policy, POLICIES));
	}

	/** 项目月度预算，按本机时区的自然月循环生效。 */
	setProjectBudget(projectId: string, limit: number, policy: Policy = "block") {
		this.setBudget("project", requireIdent("项目编号", projectId), limit, oneOf("超支策略", policy, POLICIES));
	}

	/** 指定月份的预算，优先于循环预算。 */
	setProjectMonthBudget(projectId: string, month: string, limit: number, policy: Policy = "block") {
		if (!monthRange(month)) throw Error("月份不合规");
		this.setBudget(
			"project-month",
			`${requireIdent("项目编号", projectId)}:${month}`,
			limit,
			oneOf("超支策略", policy, POLICIES),
		);
	}

	clearBudget(scope: BudgetScope, key: string) {
		this.db.prepare('DELETE FROM usage_budgets WHERE "scope"=? AND "key"=?').run(scope, scopeKey(scope, key));
	}

	private spend(where: string, params: (string | number)[]) {
		const row = this.db
			.prepare(
				`SELECT COUNT(*) AS calls, SUM(CASE WHEN "basis"='unknown' THEN 1 ELSE 0 END) AS unknown_calls, SUM(CASE WHEN "basis"<>'unknown' THEN "cost_total" ELSE 0 END) AS spent FROM usage_calls WHERE ${where}`,
			)
			.get(...params) as Record<string, unknown> | undefined;
		return { spent: money(Number(row?.spent ?? 0)), unknownCalls: num(row?.unknown_calls) ?? 0 };
	}

	budgetState(scope: BudgetScope, key: string, at = Date.now(), estimate?: number, asOf = at): BudgetState | null {
		const id = scopeKey(scope, key);
		const configured = this.budget(scope, id);
		if (!configured) return null;
		let projectId = id;
		let month: string | null = null;
		if (scope === "project-month") {
			const parts = splitProjectMonth(id);
			if (!parts) throw Error("月份不合规");
			projectId = parts.projectId;
			month = parts.month;
		} else if (scope === "project") month = monthKey(at);
		const window = month ? monthRange(month) : null;
		if (scope !== "task" && !window) throw Error("月份不合规");
		const usage = window
			? this.spend('"project_id"=? AND "started_at">=? AND "started_at"<?', [projectId, window.from, window.to])
			: this.spend('"task_id"=?', [id]);
		const reserved = this.hasTable("usage_quotes")
			? Number(
					this.db
						.prepare(
							`SELECT coalesce(sum(reserved),0) AS amount FROM usage_quotes WHERE state='held' AND expires_at>? AND ${window ? "project_id=? AND created_at>=? AND created_at<?" : "task_id=?"}`,
						)
						.get(asOf, ...(window ? [projectId, window.from, window.to] : [id]))?.amount ?? 0,
				)
			: 0;
		const projected = money(usage.spent + reserved + (estimate ?? 0));
		return {
			scope,
			key: id,
			month,
			limit: configured.limit,
			policy: configured.policy,
			spent: usage.spent,
			reserved,
			remaining: money(Math.max(0, configured.limit - money(usage.spent + reserved))),
			projected,
			unknownCalls: usage.unknownCalls,
			overspent: projected > configured.limit,
		};
	}

	holds(): Hold[] {
		const rows = this.db
			.prepare('SELECT "scope", "key", "reason", "at" FROM usage_holds ORDER BY "at" ASC')
			.all() as Record<string, unknown>[];
		return rows.map((row) => ({
			scope: (text(row.scope) ?? "task") as HoldScope,
			key: text(row.key) ?? "",
			reason: (text(row.reason) ?? "owner") as HoldReason,
			at: num(row.at) ?? 0,
		}));
	}

	private holdsFor(projectId?: string, taskId?: string, month = monthKey(Date.now())): Hold[] {
		const keys = new Set<string>();
		if (taskId) keys.add(`task|${taskId}`);
		if (projectId) keys.add(`project-month|${projectId}:${month}`);
		return this.holds().filter((hold) => keys.has(`${hold.scope}|${hold.key}`));
	}

	hold(scope: HoldScope, key: string, reason: HoldReason) {
		this.db
			.prepare(
				'INSERT INTO usage_holds("scope", "key", "reason", "at") VALUES(?,?,?,?) ON CONFLICT("scope", "key") DO UPDATE SET "reason"=excluded."reason", "at"=excluded."at"',
			)
			.run(
				oneOf("暂停范围", scope, HOLD_SCOPES),
				scopeKey(scope, key),
				oneOf("暂停原因", reason, HOLD_REASONS),
				Date.now(),
			);
	}

	/** 只在站长决定后由统筹组调用。本模块不自行恢复。 */
	release(scope: HoldScope, key: string) {
		this.db
			.prepare('DELETE FROM usage_holds WHERE "scope"=? AND "key"=?')
			.run(oneOf("暂停范围", scope, HOLD_SCOPES), scopeKey(scope, key));
	}

	private problem(state: BudgetState, unpriced: boolean): Exclude<HoldReason, "owner"> | null {
		if (state.overspent || state.remaining === 0) return state.scope === "task" ? "task-budget" : "project-budget";
		if (state.unknownCalls > 0 || unpriced) return "unknown-cost";
		return null;
	}

	check(input: AdmitInput = {}): AdmitResult {
		return this.admit(input, false);
	}

	private admit(input: AdmitInput, unpriced: boolean): AdmitResult {
		const at = input.at ?? Date.now();
		if (!Number.isSafeInteger(at) || !monthRange(monthKey(at))) throw Error("时间不合规");
		const estimate = input.estimate == null ? null : amount(input.estimate);
		if (input.estimate != null && estimate === null) throw Error("预估费用不合规");
		const month = monthKey(at);
		const projectId = optionalIdent("项目编号", input.projectId) ?? undefined;
		const taskId = optionalIdent("任务编号", input.taskId) ?? undefined;
		const holds = this.holdsFor(projectId, taskId, month);
		const task = taskId ? this.budgetState("task", taskId, at, estimate ?? undefined) : null;
		const project = projectId
			? (this.budgetState("project-month", `${projectId}:${month}`, at, estimate ?? undefined) ??
				this.budgetState("project", projectId, at, estimate ?? undefined))
			: null;
		const states = [task, project].filter((s): s is BudgetState => s !== null);
		// 两项都受限时优先报告实际耗尽的范围。
		if (unpriced) states.sort((a, b) => Number(b.remaining === 0) - Number(a.remaining === 0));
		const overspent = states.some((s) => s.overspent);
		const base = { estimate, task, project, holds, overspent };
		if (holds.length) return { ...base, allowed: false, needsOwner: true, reason: "held" };
		let needsOwner = false;
		for (const s of states) {
			const reason = this.problem(s, unpriced);
			if (!reason) continue;
			if (s.policy === "block") return { ...base, allowed: false, needsOwner: true, reason };
			if (s.policy === "notify") needsOwner = true;
		}
		return { ...base, allowed: true, needsOwner, reason: "ok" };
	}

	// 预留造成的暂时不足不写永久暂停。实际消费和未知调用分别按各自范围处理。
	private applyPolicy(result: AdmitResult, at: number, source: "gate" | "quote" | "record") {
		for (const state of [result.task, result.project]) {
			if (!state || state.policy === "record") continue;
			const reason = this.problem(state, source !== "record" && result.estimate === null);
			if (!reason) continue;
			const scope = state.scope === "task" ? "task" : "project-month";
			const key = state.scope === "project" ? `${state.key}:${state.month}` : state.key;
			if (
				state.policy === "block" &&
				source !== "record" &&
				(state.spent >= state.limit ||
					state.unknownCalls > 0 ||
					(source === "gate" && state.reserved === 0 && state.overspent)) &&
				!result.holds.some((h) => h.scope === scope && h.key === key)
			)
				this.hold(scope, key, reason);
			this.db
				.prepare(`INSERT INTO usage_notices(scope,key,reason,at,policy,spent,projected,limit_amount) VALUES(?,?,?,?,?,?,?,?)
 ON CONFLICT(scope,key,reason) DO UPDATE SET at=excluded.at,policy=excluded.policy,spent=excluded.spent,projected=excluded.projected,limit_amount=excluded.limit_amount WHERE excluded.at>=usage_notices.at`)
				.run(scope, key, reason, at, state.policy, state.spent, state.projected, state.limit);
		}
	}

	private hasTable(name: string) {
		return !!this.db.prepare("SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?").get(name);
	}
	notices(): BudgetNotice[] {
		if (!this.hasTable("usage_notices")) return [];
		return this.db
			.prepare(
				"SELECT scope,key,reason,at,policy,spent,projected,limit_amount AS 'limit' FROM usage_notices ORDER BY at DESC,scope,key",
			)
			.all()
			.map((row) => ({ ...row }) as BudgetNotice);
	}

	gate(input: AdmitInput = {}): AdmitResult {
		return this.transaction(() => {
			const at = input.at ?? Date.now();
			// gate 用于调用准入，缺少报价时不能把只读余额检查当成授权。
			const estimate = quotedAmount(input);
			const result = this.admit({ ...input, at, estimate }, estimate === null);
			this.applyPolicy(result, at, "gate");
			return { ...result, holds: this.holdsFor(input.projectId, input.taskId, monthKey(at)) };
		});
	}
}

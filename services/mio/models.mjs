import { monthKey, UsageStore } from "../../coordinator/usage.ts";
import {
	MODEL_THINKING_LEVELS,
	selectSetting,
	validateModelSelection,
} from "../../plugins/roamblocks-home/roles.ts";
import { getSession } from "./chat.mjs";
import { fields } from "./projects.mjs";
import {
	arr,
	bool,
	check,
	enumeration,
	id,
	int,
	list,
	nullable,
	obj,
	page,
	project,
	projectChange,
	register,
	scoped,
	scopedChange,
	str,
	validate,
} from "./schema.mjs";

const role = enumeration("private", "main", "executor", "planner", "reviewer", "listener");
const model = obj({ provider: str(120), model: str(160), thinking: enumeration(...MODEL_THINKING_LEVELS) }, [
	"provider",
	"model",
]);
const offer = obj(
	{ provider: str(120), model: str(160), thinking: arr(model.properties.thinking), estimateMicros: int() },
	["provider", "model", "thinking"],
);
const allowed = obj({ provider: str(120), model: str(160) });
const choice = obj({ ...fields, role, sessionId: nullable(id), model: nullable(model) });
const rule = obj({ ...fields, allowed: nullable(arr(allowed)), auto: bool });
const budget = obj({
	...fields,
	taskId: nullable(id),
	limitMicros: int(1),
	policy: enumeration("notify", "record", "block"),
	threshold: int(1, 100),
});
const amount = { type: "number", minimum: 0 };
const usage = obj({
	callId: str(200),
	at: int(),
	sessionId: nullable(str(200)),
	round: nullable(int(1)),
	role: str(32),
	provider: nullable(str(200)),
	model: nullable(str(200)),
	thinkingLevel: nullable(str(200)),
	input: nullable(int()),
	output: nullable(int()),
	durationMs: nullable(int()),
	basis: enumeration("provider", "catalog", "unknown"),
	costTotal: nullable(amount),
	taskId: nullable(id),
	projectId: nullable(id),
});
const status = obj({
	limit: amount,
	spent: amount,
	reserved: amount,
	remaining: amount,
	unknownCalls: int(),
	overspent: bool,
	policy: budget.properties.policy,
	scope: str(32),
	key: str(200),
	month: nullable(str(12)),
	projected: amount,
});
function catalog(service) {
	check(service.status().available, "运行时离线", "UNAVAILABLE");
	try {
		const offers = service.runtime.models();
		validate(arr(offer, 500), offers);
		return offers;
	} catch {
		check(false, "模型目录不可用", "UNAVAILABLE");
	}
}
function modelRole(s) {
	return ["topic", "private"].includes(s.role) ? "private" : s.role;
}
function policy(store, pid) {
	const rules = store.all("modelPolicy", undefined, (r) => r.projectId === null || r.projectId === pid);
	const global = rules.find((r) => r.projectId === null);
	const local = rules.find((r) => r.projectId === pid);
	const allowed = global?.allowed;
	const filter = local?.allowed;
	return {
		allowed:
			allowed && filter
				? allowed.filter((x) => filter.some((y) => x.provider === y.provider && x.model === y.model))
				: (filter ?? allowed ?? undefined),
		auto: local?.auto ?? global?.auto ?? false,
	};
}
function resolveModel(store, s) {
	const role = modelRole(s);
	const choices = store.all("model", undefined, (c) => c.role === role && c.model);
	const find = (pid, sessionId) =>
		choices.find((c) => c.sessionId === sessionId && c.projectId === pid)?.model;
	const setting = selectSetting(
		{
			roles: { [role]: find(null, null) },
			projects: { [s.projectId]: { [role]: find(s.projectId, null) } },
			sessions: { [s.id]: { [role]: find(s.projectId, s.id) } },
		},
		undefined,
		{ role, projectId: s.projectId ?? undefined, sessionId: s.id },
	);
	return { model: setting.setting ?? null, source: setting.source ?? null };
}
export function selectModel(service, s) {
	const { model, source } = resolveModel(service.store, s);
	const rules = policy(service.store, s.projectId);
	const offers = catalog(service);
	const available = offers.filter(
		(o) => !rules.allowed || rules.allowed.some((x) => x.provider === o.provider && x.model === o.model),
	);
	if (!model) {
		if (s.role === "executor" && rules.auto) {
			const first = available
				.filter((o) => o.estimateMicros > 0)
				.sort((a, b) => a.estimateMicros - b.estimateMicros)[0];
			check(first, "自动选型缺少可用报价", "UNAVAILABLE");
			return { model: { provider: first.provider, model: first.model }, estimate: first.estimateMicros };
		}
		check(!rules.allowed, "需明确选择允许的模型", "UNAVAILABLE");
		return { model: null, estimate: undefined };
	}
	const selected = available.find((o) => o.provider === model.provider && o.model === model.model);
	check(
		selected && (!model.thinking || selected.thinking.includes(model.thinking)),
		"模型不可用或不在允许清单",
		"UNAVAILABLE",
	);
	if (s.role !== "private" && s.role !== "topic") {
		try {
			validateModelSelection(
				{},
				model,
				[{ ...selected, thinkingLevels: selected.thinking, reasoning: true }],
				{ role: s.role, source },
			);
		} catch {
			check(false, "模型选择无效", "UNAVAILABLE");
		}
	}
	return { model, estimate: selected.estimateMicros };
}
function upsert(store, kind, pid, match, data, version) {
	const previous = store.all(kind, pid, match)[0];
	if (previous) return store.update(kind, previous, data, version);
	check(version === 0, "配置版本不符", "CONFLICT");
	return store.add(kind, pid, data);
}
register("model.catalog", "列出运行时可用模型", obj({}), arr(offer, 500), (ctx) => catalog(ctx.service));
register(
	"model.list",
	"读取全局或项目覆盖项",
	page(),
	list(choice),
	(ctx) => ctx.store.page("model", ctx.projectId, ctx.params),
	scoped,
);
register(
	"model.effective",
	"查询单会话模型及继承来源",
	obj({ sessionId: id }),
	obj({ model: nullable(model), source: nullable(enumeration("session", "project", "global")) }),
	(ctx) => resolveModel(ctx.store, getSession(ctx)),
	scoped,
);
register(
	"model.set",
	"设置或撤销角色、项目或会话模型",
	obj({ role, sessionId: nullable(id), revision: int(), model: nullable(model) }),
	choice,
	(ctx) => {
		const { store, params: p, projectId: pid } = ctx;
		if (p.sessionId) check(modelRole(getSession(ctx)) === p.role, "角色与会话不符");
		if (pid) check(p.role !== "private", "项目不能配置私人助手");
		const result = upsert(
			store,
			"model",
			pid,
			(c) => c.sessionId === p.sessionId && c.role === p.role,
			{ role: p.role, sessionId: p.sessionId, model: p.model },
			p.revision,
		);
		ctx.afterCommit(() => ctx.service.wake());
		return result;
	},
	scopedChange,
);
register(
	"model.policy",
	"设置允许清单及执行者自动选型",
	obj({ allowed: rule.properties.allowed, auto: bool, revision: int() }),
	rule,
	(ctx) => {
		const { store, params: p, projectId: pid } = ctx;
		const result = upsert(
			store,
			"modelPolicy",
			pid,
			() => true,
			{ allowed: p.allowed, auto: p.auto },
			p.revision,
		);
		ctx.afterCommit(() => ctx.service.wake());
		return result;
	},
	scopedChange,
);
register(
	"model.policyGet",
	"读取当前范围的选型规则",
	obj({}),
	nullable(rule),
	(ctx) => ctx.store.all("modelPolicy", ctx.projectId)[0] ?? null,
	scoped,
);
register(
	"budget.set",
	"配置月度或单项预算和提醒阈值",
	obj({
		taskId: nullable(id),
		revision: int(),
		limitMicros: int(1),
		threshold: int(1, 100),
		policy: budget.properties.policy,
	}),
	budget,
	(ctx) => {
		const { service, store, projectId: pid, params: p } = ctx;
		const data = { ...p };
		delete data.revision;
		if (p.taskId) store.get("task", p.taskId, pid);
		const result = upsert(store, "budget", pid, (b) => b.taskId === p.taskId, data, p.revision);
		if (p.taskId) service.usage.setTaskBudget(p.taskId, p.limitMicros / 1e6, p.policy);
		else service.usage.setProjectBudget(pid, p.limitMicros / 1e6, p.policy);
		ctx.afterCommit(() => service.wake());
		return result;
	},
	projectChange,
);
register(
	"budget.release",
	"解除预算暂停并重新核验额度",
	obj({ taskId: nullable(id) }),
	obj({ released: bool }),
	(ctx) => {
		const { store, service, projectId: pid, params: p } = ctx;
		if (p.taskId) store.get("task", p.taskId, pid);
		service.usage.release(p.taskId ? "task" : "project-month", p.taskId ?? `${pid}:${monthKey(store.now())}`);
		ctx.afterCommit(() => service.wake());
		return { released: true };
	},
	projectChange,
);
register(
	"budget.get",
	"读取项目预算和当前月消费",
	obj({ taskId: nullable(id) }),
	obj({ config: nullable(budget), state: nullable(status) }),
	(ctx) => {
		const { store, service, projectId: pid, params: p } = ctx;
		if (p.taskId) store.get("task", p.taskId, pid);
		return {
			config: store.all("budget", pid, (b) => b.taskId === p.taskId)[0] ?? null,
			state: service.usage.budgetState(p.taskId ? "task" : "project", p.taskId ?? pid, store.now()),
		};
	},
	project,
);
register(
	"usage.list",
	"分页读取实际用量、估算及未知费用",
	page({ taskId: id, sessionId: id }),
	list(usage),
	(ctx) => {
		const { store, params: p, projectId: pid } = ctx;
		if (p.taskId) store.get("task", p.taskId, pid);
		if (p.sessionId) getSession(ctx);
		const rows = store.db
			.prepare(
				"SELECT rowid AS seq,call_id AS callId,started_at AS at,session_id AS sessionId,round,role,provider,model,thinking_level AS thinkingLevel,input,output,duration_ms AS durationMs,basis,cost_total AS costTotal,task_id AS taskId,project_id AS projectId FROM usage_calls WHERE rowid>? AND project_id IS ? AND (? IS NULL OR task_id=?) AND (? IS NULL OR session_id=?) ORDER BY rowid LIMIT ?",
			)
			.all(
				p.after ?? 0,
				pid,
				p.taskId ?? null,
				p.taskId ?? null,
				p.sessionId ?? null,
				p.sessionId ?? null,
				(p.limit ?? 50) + 1,
			);
		const more = rows.length > (p.limit ?? 50);
		if (more) rows.pop();
		const items = rows.map((r) => {
			const c = r;
			return Object.fromEntries(
				Object.keys(usage.properties).map((k) => [
					k,
					k === "costTotal" && c.basis === "unknown" ? null : c[k],
				]),
			);
		});
		return { items, next: more ? rows.at(-1).seq : null };
	},
	scoped,
);
export function recordUsage(service, job, event) {
	const { usage, store } = service;
	const role = ["private", "topic"].includes(job.role) ? "main" : job.role;
	const callId = `${job.id}#${event.id}`;
	const call = {
		callId,
		role,
		sessionId: job.sessionId,
		projectId: job.projectId ?? undefined,
		taskId: job.taskId ?? undefined,
		botId: job.botId ?? undefined,
		round: job.round || undefined,
		at: job.startedAt,
		message: {
			provider: event.provider,
			model: event.model,
			thinkingLevel: event.thinking,
			durationMs: event.durationMs,
			usage: {
				input: event.input,
				output: event.output,
				cost:
					event.basis === "unknown"
						? undefined
						: { total: event.costMicros / 1e6, totalFromProvider: event.basis === "provider" },
			},
		},
		pricing: event.basis === "catalog" ? "priced" : "unknown",
	};
	const first = !store.db.prepare("SELECT 1 FROM usage_calls WHERE call_id LIKE ?").get(`${job.id}#%`);
	const result = first ? usage.settle(job.id, call) : usage.record(call);
	if (!result.recorded) return;
	store.emit(job.projectId, "usage.changed", { id: job.id });
	for (const b of store.all("budget", job.projectId, (b) => !b.taskId || b.taskId === job.taskId)) {
		const state = usage.budgetState(b.taskId ? "task" : "project", b.taskId ?? b.projectId, store.now());
		if (state.unknownCalls || state.spent >= (state.limit * b.threshold) / 100) {
			const ref = `${b.id}-${state.month ?? "task"}`;
			if (!store.has("notification", ref))
				store.add(
					"notification",
					b.projectId,
					{
						kind: "budget",
						target: b.id,
						text: state.unknownCalls ? "费用未知，请核对" : "已达到预算提醒阈值",
						read: false,
					},
					ref,
				);
		}
	}
}
export function initUsage(store) {
	return new UsageStore(store.db);
}

const cost = obj({ billed: amount, estimated: amount, unknownCalls: int(), complete: bool });
register(
	"usage.summary",
	"汇总项目月度或单项任务用量、审查轮次及返工次数",
	obj({ taskId: id, month: { type: "string", pattern: "^[0-9]{4}-(0[1-9]|1[0-2])$" } }, []),
	obj({
		cost,
		calls: int(),
		input: int(),
		output: int(),
		durationMs: int(),
		reviews: int(),
		reworkRounds: { type: "array", items: int(1) },
		revisionRequests: int(),
	}),
	(ctx) => {
		const { service, params: p, store, projectId } = ctx;
		check(!p.month || !p.taskId, "请选择项目月份或任务");
		if (p.taskId) store.get("task", p.taskId, projectId);
		const result = p.taskId
			? service.usage.taskSummary(p.taskId)
			: service.usage.projectSummary(projectId, p.month ?? monthKey(store.now()));
		const { totals } = result;
		const tasks = p.taskId
			? [{ reviews: result.reviews.length, reworkRounds: result.reworkRounds, decisions: result.decisions }]
			: result.tasks;
		return {
			cost: totals.cost,
			calls: totals.calls,
			input: totals.tokens.input,
			output: totals.tokens.output,
			durationMs: totals.durationMs,
			reviews: tasks.reduce((sum, t) => sum + t.reviews, 0),
			reworkRounds: tasks.flatMap((t) => t.reworkRounds),
			revisionRequests: tasks.reduce((sum, t) => sum + t.decisions.revise, 0),
		};
	},
	project,
);

import { randomUUID } from "node:crypto";
import { append, canSend, getSession } from "./chat.mjs";
import { fields } from "./projects.mjs";
import {
	check,
	enumeration,
	id,
	int,
	list,
	nullable,
	obj,
	page,
	register,
	revision,
	scoped,
	scopedChange,
	str,
} from "./schema.mjs";
import { notify } from "./tasks.mjs";

const time = int(1, 8640000000000000);
const rule = {
	text: str(),
	at: time,
	intervalMs: nullable(int(60000, 31536000000)),
	action: enumeration("reminder", "agent"),
};
const plan = obj({
	...fields,
	...rule,
	sessionId: id,
	state: enumeration("active", "paused", "cancelled", "done"),
	nextAt: nullable(time),
	override: nullable(time),
	lastRun: nullable(id),
});
const run = obj({
	...fields,
	planId: id,
	sessionId: id,
	scheduledAt: time,
	messageId: id,
	action: rule.action,
	state: enumeration("queued", "completed", "stopped", "uncertain", "failed"),
	result: nullable(str(64000)),
});
function future(store, at) {
	check(at > store.now(), "执行时间须在将来");
}
register(
	"plan.create",
	"站长确认一次性提醒或固定间隔计划",
	obj({ ...rule, sessionId: id }),
	plan,
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		canSend(ctx, getSession(ctx));
		future(store, p.at);
		check(p.text.trim(), "缺少安排内容");
		return store.add("plan", projectId, {
			...p,
			state: "active",
			nextAt: p.at,
			override: null,
			lastRun: null,
		});
	},
	scopedChange,
);
register(
	"plan.list",
	"读取长期安排、下次执行及上次结果索引",
	page({ sessionId: id }),
	list(plan),
	(ctx) => {
		if (ctx.params.sessionId) getSession(ctx);
		return ctx.store.page(
			"plan",
			ctx.projectId,
			ctx.params,
			(p) => !ctx.params.sessionId || ctx.params.sessionId === p.sessionId,
		);
	},
	scoped,
);
register(
	"plan.get",
	"核对当前计划",
	obj({ id }),
	plan,
	(ctx) => ctx.store.get("plan", ctx.params.id, ctx.projectId),
	scoped,
);
register(
	"plan.runs",
	"追溯每次执行和回传消息",
	page({ id }),
	list(run),
	(ctx) => {
		ctx.store.get("plan", ctx.params.id, ctx.projectId);
		return ctx.store.page("planRun", ctx.projectId, ctx.params, (r) => r.planId === ctx.params.id);
	},
	scoped,
);
function editable(ctx) {
	const p = ctx.store.get("plan", ctx.params.id, ctx.projectId);
	check(
		p.revision === ctx.params.revision && ["active", "paused"].includes(p.state),
		"计划已变化或已结束",
		"CONFLICT",
	);
	return p;
}
register(
	"plan.edit",
	"修改长期安排并重新确定起点",
	obj({ ...revision, ...rule }),
	plan,
	(ctx) => {
		const p = editable(ctx);
		const { at, text, intervalMs, action } = ctx.params;
		future(ctx.store, at);
		check(text.trim(), "缺少安排内容");
		return ctx.store.update("plan", p, { at, text, intervalMs, action, nextAt: at, override: null });
	},
	scopedChange,
);
register(
	"plan.once",
	"仅调整下一次执行时间",
	obj({ ...revision, at: time }),
	plan,
	(ctx) => {
		const p = editable(ctx);
		const at = ctx.params.at;
		future(ctx.store, at);
		check(!p.intervalMs || at < p.nextAt + p.intervalMs, "调期会跨越下次安排");
		return ctx.store.update("plan", p, { override: at });
	},
	scopedChange,
);
register(
	"plan.state",
	"暂停、恢复或取消安排",
	obj({ ...revision, state: enumeration("active", "paused", "cancelled") }),
	plan,
	(ctx) => {
		const state = ctx.params.state;
		const p = state === "cancelled" ? ctx.store.get("plan", ctx.params.id, ctx.projectId) : editable(ctx);
		check(p.revision === ctx.params.revision, "计划已变更", "CONFLICT");
		check(state !== p.state, "计划状态未变化", "CONFLICT");
		const changes = { state };
		if (state === "cancelled") {
			Object.assign(changes, { override: null, nextAt: null });
			for (const r of ctx.store.all(
				"planRun",
				p.projectId,
				(r) => r.planId === p.id && r.state === "queued",
			)) {
				const m = ctx.store.get("message", r.messageId, p.projectId);
				if (m.state === "queued") {
					ctx.store.update("message", m, { state: "stopped", reason: null });
					resultForPlan(ctx.store, m, "stopped");
				} else if (m.state === "running") {
					ctx.store.update("message", m, { state: "uncertain", reason: "等待原生停止确认" });
					resultForPlan(ctx.store, m, "uncertain");
					ctx.afterCommit(() => ctx.service.stop(m.jobId));
				}
			}
		}
		return ctx.store.update("plan", p, changes);
	},
	scopedChange,
);
export function tick(service) {
	const { store } = service;
	const now = store.now();
	const plans = store.all("plan", undefined, (p) => p.state === "active" && (p.override ?? p.nextAt) <= now);
	for (const p of plans) {
		const session = store.get("session", p.sessionId, p.projectId);
		if (session.archived || (p.projectId && store.get("project", p.projectId, null).state !== "active"))
			continue;
		store.transaction(() => {
			const scheduledAt = p.override ?? p.nextAt;
			const nextAt = p.intervalMs
				? p.nextAt + Math.max(1, Math.floor((now - p.nextAt) / p.intervalMs) + 1) * p.intervalMs
				: null;
			const agent = p.action === "agent";
			const jobId = agent ? randomUUID() : null;
			const state = agent ? "queued" : "completed";
			const message = append(store, session, "system", p.text, {
				jobId,
				state,
				reason: agent && !service.status().available ? "运行时离线，等待连接" : null,
			});
			const r = store.add("planRun", p.projectId, {
				planId: p.id,
				sessionId: p.sessionId,
				scheduledAt,
				action: p.action,
				messageId: message.id,
				state,
				result: agent ? null : message.text,
			});
			store.update("plan", p, { nextAt, override: null, state: nextAt ? "active" : "done", lastRun: r.id });
			notify(store, p.projectId, "plan", r.id, agent ? "计划已排队" : "提醒已送达");
		});
	}
	if (plans.length) service.wake();
}
export function planRun(store, m) {
	return store.all("planRun", m.projectId, (r) => r.messageId === m.id)[0];
}
export function resultForPlan(store, m, state, result = null) {
	const r = planRun(store, m);
	if (r) store.update("planRun", r, { state, result });
}

import { randomUUID } from "node:crypto";
import { clean } from "../../coordinator/ledger.ts";
import { append } from "./chat.mjs";
import { prepareReviewed, requireDelivery } from "./delivery.mjs";
import { fields, rootsFor } from "./projects.mjs";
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
	revision,
	str,
} from "./schema.mjs";
import { fingerprint } from "./store.mjs";
import { taskPaths } from "./task-paths.mjs";

const state = enumeration(
	"queued",
	"running",
	"reviewReady",
	"reviewQueued",
	"reviewing",
	"rework",
	"hold",
	"acceptance",
	"closed",
	"uncertain",
);
const verdict = enumeration("pass", "revise", "hold");
const brief = { title: str(160), text: str(), criteria: str(), write: bool };
export const head = { ...str(64), pattern: "^(?:[0-9a-f]{40}|[0-9a-f]{64})$" };
const pathsSchema = { ...arr(str(1024), 32), minItems: 1 };
const taskFields = {
	...fields,
	...brief,
	botId: id,
	sessionId: id,
	originId: id,
	originMessageId: nullable(id),
	round: int(1),
	state,
	paused: bool,
	reason: nullable(str(512)),
	jobId: id,
	branch: nullable(str(300)),
	tree: nullable(str(2048)),
	head: nullable(head),
	reviewSessionId: nullable(id),
	report: nullable(str(64000)),
	evidence: nullable(str()),
	review: nullable(str(64000)),
	verdict: nullable(verdict),
	acceptance: nullable(str()),
	source: nullable(id),
	grantVersion: int(1),
};
const task = obj({ ...taskFields, paths: pathsSchema }, Object.keys(taskFields));
const step = obj({
	head: nullable(head),
	...fields,
	taskId: id,
	sessionId: id,
	round: int(1),
	state,
	text: str(64000),
	evidence: nullable(str()),
	verdict: nullable(verdict),
	jobId: id,
});
const progressSchema = obj({
	taskId: id,
	projectId: id,
	round: int(1),
	state,
	paused: bool,
	reason: nullable(str(512)),
	verdict: nullable(verdict),
	stepId: id,
	updatedAt: int(),
});
const stages = {
	queued: "排队",
	running: "执行中",
	reviewReady: "已回报，待审查",
	reviewQueued: "待独立审查",
	reviewing: "独立审查中",
	rework: "审查退回",
	hold: "审查暂缓",
	acceptance: "待站长验收",
	closed: "已验收",
	uncertain: "待核实",
};
function visible(session, t) {
	return (
		session.role === "private" ||
		session.id === t.originId ||
		(session.role === "main" && session.projectId === t.projectId)
	);
}
function projection(store, t) {
	const step = store.all("step", t.projectId, (s) => s.taskId === t.id).at(-1);
	check(step, "缺少任务依据", "CONFLICT");
	const project = store.get("project", t.projectId, null);
	const paused = t.paused || project.state !== "active";
	const reason = project.state !== "active" ? "项目暂停或归档" : t.reason;
	return {
		taskId: t.id,
		projectId: t.projectId,
		round: t.round,
		state: t.state,
		paused,
		reason,
		verdict: t.verdict,
		stepId: step.id,
		updatedAt: t.updatedAt,
	};
}
export function progressFor(store, session) {
	return store
		.all("task", undefined, (t) => visible(session, t))
		.sort((a, b) => b.updatedAt - a.updatedAt)
		.slice(0, 20)
		.map((t) => projection(store, t));
}
register(
	"task.progress",
	"从原对话或工程 Bot 读取任务进度及证据索引",
	obj({ sessionId: id, taskId: id }),
	progressSchema,
	(ctx) => {
		const { store, params: p } = ctx;
		const session = store.get("session", p.sessionId, ctx.projectId);
		const task = store.get("task", p.taskId);
		check(visible(session, task), "会话无权查询该任务", "FORBIDDEN");
		return projection(store, task);
	},
	{ scope: "optional" },
);
function reportProgress(store, t, step) {
	const origin = store.get("session", t.originId);
	const main = store.all("session", t.projectId, (s) => s.role === "main")[0];
	const text = [
		`任务 ${t.id}`,
		`第 ${t.round} 轮`,
		t.paused ? "暂停" : stages[t.state],
		t.reason,
		`依据 ${step.id}`,
	]
		.filter(Boolean)
		.join(" · ");
	const targets = origin.id === main.id ? [origin] : [origin, main];
	for (const session of targets) append(store, session, "system", text, { taskId: t.id, stepId: step.id });
}
export function move(store, t, patch, text, sessionId = t.sessionId) {
	const next = store.update("task", t, patch);
	const record = store.add("step", t.projectId, {
		taskId: t.id,
		sessionId,
		round: next.round,
		state: next.state,
		text: clean(text),
		evidence: next.evidence,
		head: next.head,
		verdict: next.verdict,
		jobId: next.jobId,
	});
	reportProgress(store, next, record);
	return next;
}
export function notify(store, projectId, kind, target, text) {
	return store.add("notification", projectId, { kind, target, text, read: false });
}
const taskGrantChanged = "原写入授权无法确认，请新建交办并重新选择文件。";
function taskFileRoot(service, projectId) {
	try {
		const roots = rootsFor(service, projectId);
		if (roots.length === 1) {
			const granted = service.desktop?.valid(projectId, roots[0]);
			if (granted) return { path: granted.path, key: fingerprint([granted.path, granted.identity]) };
		}
	} catch {}
	return check(false, taskGrantChanged, "FORBIDDEN");
}

export function requireTaskFileRoot(service, task) {
	if (!task.write || (!task.paths && !service.dynamicRuntime(task.projectId))) return;
	const binding = service.store.taskFileGrant(task.id);
	check(binding && service.dynamicRuntime(task.projectId), taskGrantChanged, "FORBIDDEN");
	const root = taskFileRoot(service, task.projectId);
	check(binding.root === root.key, taskGrantChanged, "FORBIDDEN");
	return root.path;
}

export function assign(ctx, p, source = null) {
	const { store, projectId } = ctx;
	const projectInfo = store.get("project", projectId, null);
	const dynamic = ctx.service.dynamicRuntime(projectId);
	if (p.expectedGrantVersion !== undefined) {
		check(p.write && dynamic, "授权版本仅用于逐文件写入交办");
		check(
			projectInfo.grantVersion === p.expectedGrantVersion,
			"目录授权已变更，请重新选择文件。",
			"CONFLICT",
		);
	}
	check(projectInfo.state === "active", "项目已暂停", "FORBIDDEN");
	check(
		projectInfo.permissions.includes("execute") && (!p.write || projectInfo.permissions.includes("write")),
		"缺少执行授权",
		"FORBIDDEN",
	);
	check(!p.write || projectInfo.roots.length, "写入任务需要授权目录", "FORBIDDEN");
	let binding;
	if (p.paths !== undefined || (p.write && dynamic)) {
		check(dynamic && source === null, "此项目使用既有运行时文件策略", "FORBIDDEN");
		const root = taskFileRoot(ctx.service, projectId);
		taskPaths(root.path, p.paths);
		if (p.write) binding = root.key;
	}
	const origin = store.get("session", p.originId);
	check(
		(origin.projectId === null || origin.projectId === projectId) &&
			["private", "topic", "main"].includes(origin.role) &&
			!origin.archived,
		"交办来源无权操作",
		"FORBIDDEN",
	);
	const originMessageId = p.originMessageId ?? null;
	if (originMessageId) {
		const m = store.get("message", originMessageId, origin.projectId);
		check(m.sessionId === origin.id && m.role === "owner" && !m.hidden, "消息来源无效", "FORBIDDEN");
		check(
			!store.all("task", undefined, (t) => t.originMessageId === m.id).length,
			"该消息已有交办",
			"CONFLICT",
		);
	}
	check(p.title.trim() && p.text.trim() && p.criteria.trim(), "缺少委托或验收条件");
	const taskId = randomUUID();
	const session = store.add("session", projectId, {
		title: p.title,
		role: "executor",
		taskId,
		nativeSessionId: null,
		archived: false,
	});
	const result = store.add(
		"task",
		projectId,
		{
			title: p.title,
			text: clean(p.text),
			criteria: clean(p.criteria),
			write: p.write,
			...(!binding && p.paths ? { paths: [...p.paths] } : {}),
			originId: p.originId,
			originMessageId,
			botId: projectInfo.botId,
			sessionId: session.id,
			round: 1,
			state: "queued",
			paused: false,
			reason: ctx.service.status().available ? null : "运行时离线，等待连接",
			jobId: randomUUID(),
			branch: null,
			tree: null,
			reviewSessionId: null,
			report: null,
			evidence: null,
			head: null,
			review: null,
			verdict: null,
			acceptance: null,
			source,
			grantVersion: projectInfo.grantVersion,
		},
		taskId,
	);
	if (binding) {
		store.bindTaskFiles(taskId, p.paths, binding);
		result.paths = [...p.paths];
	}
	const record = store.add("step", projectId, {
		taskId,
		sessionId: session.id,
		round: 1,
		state: "queued",
		text: result.text,
		evidence: null,
		head: null,
		verdict: null,
		jobId: result.jobId,
	});
	reportProgress(store, result, record);
	ctx.afterCommit(() => ctx.service.wake());
	return result;
}
register(
	"task.assign",
	"明确交办，建立唯一任务和执行会话",
	obj({ ...brief, originId: id, originMessageId: id, paths: pathsSchema, expectedGrantVersion: int(1) }, [
		"title",
		"text",
		"criteria",
		"write",
		"originId",
	]),
	task,
	(ctx) => assign(ctx, ctx.params),
	projectChange,
);
register(
	"task.get",
	"按项目读取任务和当前轮次",
	obj({ id }),
	task,
	(ctx) => ctx.store.get("task", ctx.params.id, ctx.projectId),
	project,
);
register(
	"task.list",
	"从主聊或看板查询同一账本",
	page({ originId: id, state }),
	list(task),
	(ctx) =>
		ctx.store.page(
			"task",
			ctx.projectId,
			ctx.params,
			(t) =>
				(!ctx.params.originId || t.originId === ctx.params.originId) &&
				(!ctx.params.state || ctx.params.state === t.state),
		),
	project,
);
register(
	"task.steps",
	"按轮次读取执行和审查依据",
	page({ id }),
	list(step),
	(ctx) => {
		ctx.store.get("task", ctx.params.id, ctx.projectId);
		return ctx.store.page("step", ctx.projectId, ctx.params, (t) => t.taskId === ctx.params.id);
	},
	project,
);
function storeReview(store, t) {
	return store.add("session", t.projectId, {
		title: `独立审查 · ${t.title.slice(0, 90)} · ${t.round}`,
		role: "reviewer",
		taskId: t.id,
		nativeSessionId: null,
		archived: false,
	}).id;
}
register(
	"task.board",
	"全局看板和主聊、工程 Bot 的任务进度",
	page({ sessionId: id, state }),
	list(task),
	(ctx) => {
		const { params: p, store } = ctx;
		const session = p.sessionId ? store.get("session", p.sessionId) : null;
		return store.page(
			"task",
			undefined,
			p,
			(t) =>
				(!p.state || p.state === t.state) &&
				(!session ||
					session.role === "private" ||
					t.originId === session.id ||
					(session.projectId === t.projectId && session.role === "main") ||
					session.taskId === t.id),
		);
	},
);
register(
	"task.edit",
	"编辑尚未执行的委托和验收条件",
	obj({ ...revision, title: brief.title, text: brief.text, criteria: brief.criteria }),
	task,
	(ctx) => {
		const t = current(ctx, ["queued"]);
		check(
			t.round === 1 && !ctx.store.db.prepare("SELECT 1 FROM dispatches WHERE id=?").get(t.jobId),
			"已有执行记录",
			"CONFLICT",
		);
		const { text, title, criteria } = ctx.params;
		check(text.trim() && title.trim() && criteria.trim(), "请填写任务和验收条件");
		const s = ctx.store.get("session", t.sessionId, t.projectId);
		ctx.store.update("session", s, { title });
		return move(ctx.store, t, { text: clean(text), title, criteria: clean(criteria) }, "已编辑委托");
	},
	projectChange,
);
register(
	"task.reopen",
	"重新打开已验收的委托，沿用原会话",
	obj({ ...revision, text: str() }),
	task,
	(ctx) => {
		const t = current(ctx, ["closed"]);
		requireTaskFileRoot(ctx.service, t);
		check(ctx.params.text.trim(), "缺少重开理由");
		const next = move(
			ctx.store,
			t,
			{
				state: "queued",
				round: t.round + 1,
				jobId: randomUUID(),
				grantVersion: ctx.project.grantVersion,
				reason: null,
				report: null,
				evidence: null,
				head: t.head,
				review: clean(ctx.params.text),
				reviewSessionId: null,
				verdict: null,
				acceptance: null,
			},
			`重开：${ctx.params.text}`,
		);
		ctx.afterCommit(() => ctx.service.wake());
		return next;
	},
	projectChange,
);
function current(ctx, states) {
	const t = ctx.store.get("task", ctx.params.id, ctx.projectId);
	check(t.revision === ctx.params.revision && states.includes(t.state), "任务状态或版本不符", "CONFLICT");
	check(ctx.project.state === "active" && !t.paused, "任务或项目已暂停", "FORBIDDEN");
	return t;
}
register(
	"task.pause",
	"暂停任务，保留原执行身份",
	obj(revision),
	task,
	(ctx) => {
		const t = current(ctx, ["queued", "running", "reviewQueued", "reviewing"]);
		const running = ["running", "reviewing"].includes(t.state);
		const result = move(
			ctx.store,
			t,
			{ paused: true, state: running ? "uncertain" : t.state, reason: "站长暂停" },
			"已暂停",
		);
		if (running) ctx.afterCommit(() => ctx.service.stop(t.jobId));
		return result;
	},
	projectChange,
);
register(
	"task.resume",
	"确认授权后恢复排队或核对原请求",
	obj(revision),
	task,
	(ctx) => {
		const t = ctx.store.get("task", ctx.params.id, ctx.projectId);
		check(
			ctx.project.state === "active" &&
				t.revision === ctx.params.revision &&
				(t.paused || t.grantVersion !== ctx.project.grantVersion || t.reason),
			"任务不可恢复",
			"CONFLICT",
		);
		check(["queued", "reviewQueued", "uncertain"].includes(t.state), "当前阶段不可恢复", "CONFLICT");
		check(
			ctx.project.permissions.includes("execute") && (!t.write || ctx.project.permissions.includes("write")),
			"缺少执行授权",
			"FORBIDDEN",
		);
		requireTaskFileRoot(ctx.service, t);
		const result = move(
			ctx.store,
			t,
			{ paused: false, reason: null, grantVersion: ctx.project.grantVersion },
			"站长恢复",
		);
		ctx.afterCommit(() => ctx.service.wake());
		return result;
	},
	projectChange,
);
register(
	"task.review",
	"交给独立审查角色复核本轮依据",
	obj(revision),
	task,
	(ctx) => {
		const t = current(ctx, ["reviewReady", "hold"]);
		check(
			ctx.project.permissions.includes("review") &&
				(ctx.project.loops.improvement || manualDesktopTask(ctx.service, t)),
			"独立审查未授权",
			"FORBIDDEN",
		);
		const result = queueReview(ctx.service, t, ctx.project);
		ctx.afterCommit(() => ctx.service.wake());
		return result;
	},
	projectChange,
);
register(
	"task.rework",
	"退回原执行会话，保留工作树和分支",
	obj({ ...revision, text: str() }),
	task,
	(ctx) => {
		const t = current(ctx, ["rework", "acceptance", "hold"]);
		check(ctx.params.text.trim(), "请填写返工理由");
		const result = queueRework(ctx.service, t, ctx.project, ctx.params.text);
		ctx.afterCommit(() => ctx.service.wake());
		return result;
	},
	projectChange,
);
register(
	"task.accept",
	"站长核对独立审查和交付证据后结案",
	obj({ ...revision, evidence: str() }),
	task,
	(ctx) => {
		const t = current(ctx, ["acceptance"]);
		check(t.verdict === "pass" && t.evidence && ctx.params.evidence.trim(), "缺少验收依据", "CONFLICT");
		requireDelivery(ctx.store, ctx.project, t);
		const result = move(
			ctx.store,
			t,
			{ state: "closed", acceptance: clean(ctx.params.evidence) },
			ctx.params.evidence,
		);

		return result;
	},
	projectChange,
);
function queueReview(service, t, project) {
	requireTaskFileRoot(service, t);
	return move(
		service.store,
		t,
		{
			state: "reviewQueued",
			reviewSessionId: storeReview(service.store, t),
			jobId: randomUUID(),
			reason: null,
			grantVersion: project.grantVersion,
		},
		"提交独立审查",
	);
}
function queueRework(service, t, project, text) {
	requireTaskFileRoot(service, t);
	return move(
		service.store,
		t,
		{
			round: t.round + 1,
			state: "queued",
			jobId: randomUUID(),
			reason: null,
			report: null,
			evidence: null,
			head: t.head,
			reviewSessionId: null,
			review: clean(text),
			verdict: null,
			acceptance: null,
			grantVersion: project.grantVersion,
		},
		text,
	);
}
export function manualDesktopTask(service, task) {
	return task.source === null && service.desktop?.owns(task.projectId);
}
export function finishTask(service, t, job, reply) {
	const { store } = service;
	requireTaskFileRoot(service, t);
	const session = store.get("session", job.sessionId, job.projectId);
	const text = clean(reply.text);
	let patch;
	if (job.kind === "execute") {
		check(reply.evidence?.trim() && session.nativeSessionId, "缺少执行证据或原生绑定");
		check(!t.write || (t.branch && t.tree), "缺少工作树绑定");
		check(!t.write || reply.head, "缺少待审提交");
		patch = {
			state: "reviewReady",
			report: text,
			evidence: clean(reply.evidence),
			head: reply.head ?? null,
			reason: null,
		};
	} else {
		check(session.nativeSessionId && reply.verdict, "缺少独立审查结论");
		check(!t.head || reply.head === t.head, "审查提交与执行回报不一致");
		const reviewer = store.get("session", job.reviewerSessionId, t.projectId);
		append(store, reviewer, "assistant", text, { jobId: job.id, taskId: t.id });
		store.update("session", session, { archived: true });
		patch = {
			state: { pass: "acceptance", revise: "rework", hold: "hold" }[reply.verdict],
			review: text,
			verdict: reply.verdict,
			reason: null,
		};
	}
	const project = store.get("project", t.projectId, null);
	check(
		project.state === "active" && project.grantVersion === t.grantVersion && !t.paused,
		"项目授权变化",
		"FORBIDDEN",
	);
	const automatic =
		project.reviewMode === "automatic" &&
		project.loops.development &&
		project.loops.improvement &&
		project.permissions.includes("review");
	const result = move(store, t, patch, text, session.id);
	prepareReviewed(store, project, result);
	if (automatic && result.state === "reviewReady") queueReview(service, result, project);
	if (automatic && result.state === "rework") {
		if (t.round <= project.maxReworks) queueRework(service, result, project, text);
		else move(store, result, { reason: "达到自动返工上限，请站长决定" }, "已达到自动返工上限");
	}
	append(store, session, "assistant", text, { jobId: job.id, taskId: t.id });
	notify(store, t.projectId, "task", t.id, `${t.title} · ${result.state}`);
}

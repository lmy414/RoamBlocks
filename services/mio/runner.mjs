import { randomUUID } from "node:crypto";
import { clean } from "../../coordinator/ledger.ts";
import { files, validateForSend } from "./attachments.mjs";
import { append } from "./chat.mjs";
import { memories } from "./memory.mjs";
import { initUsage, recordUsage, selectModel } from "./models.mjs";
import { planRun, resultForPlan, tick } from "./plans.mjs";
import { rootsFor } from "./projects.mjs";
import {
	bool,
	check,
	enumeration,
	Fault,
	id,
	int,
	obj,
	register,
	revision,
	scopedChange,
	str,
	validate,
} from "./schema.mjs";
import { encode } from "./store.mjs";
import {
	finishTask,
	head,
	manualDesktopTask,
	move,
	notify,
	progressFor,
	requireTaskFileRoot,
} from "./tasks.mjs";

const binding = obj(
	{ type: enumeration("bound"), nativeSessionId: str(200), branch: str(300), tree: str(2048) },
	["type", "nativeSessionId"],
);
const usage = obj(
	{
		type: enumeration("usage"),
		id,
		provider: str(120),
		model: str(160),
		thinking: str(32),
		input: int(),
		output: int(),
		durationMs: int(),
		costMicros: int(),
		basis: enumeration("provider", "catalog", "unknown"),
	},
	["type", "id", "provider", "model", "input", "output", "durationMs", "basis"],
);
const fragment = obj({ type: enumeration("delta", "progress"), text: str(16000) });
const replySchema = obj(
	{ text: str(64000), evidence: str(), head, verdict: enumeration("pass", "revise", "hold") },
	["text"],
);
const activeStates = ["running", "reviewing"];
const workStates = ["queued", "reviewQueued", "uncertain"];
function roleSession(store, t, kind) {
	if (kind === "execute") return store.get("session", t.sessionId, t.projectId);
	return store.get("session", t.reviewSessionId, t.projectId);
}
function build(service, kind, item, session, project, model) {
	const { store } = service;
	const task = kind === "execute" || kind === "review";
	const history = store
		.all(
			"message",
			item.projectId,
			(m) => m.sessionId === session.id && m.id !== item.id && !m.hidden && m.state === "completed",
		)
		.slice(-40)
		.map((m) => ({ role: m.role, text: m.text }));
	const text = task ? `${item.text}\n验收条件：${item.criteria}` : item.text;
	const grant = {
		roots: project && task ? rootsFor(service, project.id) : [],
		permissions: project
			? project.permissions.filter((k) =>
					kind === "review"
						? k === "review"
						: kind === "execute" && (k === "execute" || (k === "write" && item.write)),
				)
			: [],
		write: kind === "execute" && item.write,
		...(task && item.paths ? { paths: item.paths } : {}),
	};
	const job = {
		kind,
		id: item.jobId,
		requestId: item.jobId,
		sessionId: session.id,
		nativeSessionId: session.nativeSessionId,
		projectId: item.projectId,
		botId: project?.botId ?? null,
		taskId: task ? item.id : null,
		role: session.role === "topic" ? "private" : session.role,
		round: task ? item.round : 0,
		text,
		grant,
		model,
		history: kind === "review" ? [] : history,
		memories: kind === "review" ? [] : memories(store, session),
		attachments: [],
		startedAt: store.now(),
	};
	if (kind === "chat") job.progress = progressFor(store, session);
	if (task) {
		job.previous = kind === "review" ? item.report : (item.review ?? undefined);
		job.evidence = item.evidence ?? undefined;
		job.tree = item.tree ?? undefined;
		job.branch = item.branch ?? undefined;
		job.head = item.head ?? undefined;
		if (kind === "review")
			job.reviewerSessionId = store.all(
				"session",
				item.projectId,
				(s) => s.role === "reviewer" && !s.taskId,
			)[0].id;
	}
	return job;
}
function dispatchIdentity(job, grantVersion) {
	const {
		id,
		kind,
		projectId,
		botId,
		sessionId,
		nativeSessionId,
		taskId,
		round,
		requestId,
		role,
		model,
		startedAt,
		branch,
		tree,
		head,
		reviewerSessionId,
	} = job;
	return {
		id,
		kind,
		projectId,
		botId,
		sessionId,
		nativeSessionId,
		taskId,
		round,
		requestId,
		role,
		model,
		startedAt,
		branch,
		tree,
		head,
		reviewerSessionId,
		grantVersion,
	};
}
function bind(store, job, event) {
	const session = store.get("session", job.sessionId, job.projectId);
	check(
		!session.nativeSessionId || session.nativeSessionId === event.nativeSessionId,
		"原会话绑定变化",
		"CONFLICT",
	);
	check(
		!store.all(
			"session",
			undefined,
			(s) => s.id !== session.id && s.nativeSessionId === event.nativeSessionId,
		).length,
		"原生身份已占用",
		"CONFLICT",
	);
	if (job.kind === "execute") {
		const t = store.get("task", job.taskId, job.projectId);
		check(!t.branch || t.branch === event.branch, "原分支变化", "CONFLICT");
		check(!t.tree || t.tree === event.tree, "原工作树变化", "CONFLICT");
		check(!t.write || (event.branch && event.tree), "缺少工作树绑定");
		if (!t.branch && event.branch)
			store.update("task", t, { branch: event.branch, tree: event.tree ?? null });
	}
	if (!session.nativeSessionId) store.update("session", session, { nativeSessionId: event.nativeSessionId });
	job.nativeSessionId = event.nativeSessionId;
}
function apply(service, run, event) {
	const { store } = service;
	const { job, controller } = run;
	check(
		!controller.signal.aborted && service.runner.running.get(job.id) === run,
		"原请求已撤销",
		"CANCELLED",
	);
	check(event.type === "bound" || run.bound, "原请求尚未绑定", "FORBIDDEN");
	store.transaction(() => {
		if (event.type === "usage") {
			validate(usage, event);
			check((event.basis === "unknown") === (event.costMicros === undefined), "费用依据不符");
			if (job.model)
				check(
					event.model === job.model.model && event.provider === job.model.provider,
					"实际模型与授权不符",
					"FORBIDDEN",
				);
			recordUsage(service, job, event);
		} else if (event.type === "bound") {
			validate(binding, event);
			bind(store, job, event);
			run.bound = true;
		} else {
			validate(fragment, event);
			const prev = store.db.prepare("SELECT text FROM fragments WHERE id=?").get(job.id)?.text ?? "";
			const text = event.type === "delta" ? prev + event.text : event.text;
			check(text.length <= 64000, "消息片段过长", "LIMIT");
			store.db.prepare("INSERT OR REPLACE INTO fragments VALUES(?,?)").run(job.id, clean(text));
			store.emit(job.projectId, "job.progress", { id: job.id });
		}
	});
	service.publish();
}
register(
	"job.progress",
	"读取当前请求的最新生成片段",
	obj({ id }),
	obj({ text: str(64000, 0) }),
	(ctx) => {
		const { store, projectId, params } = ctx;
		const row = store.db.prepare("SELECT data FROM dispatches WHERE id=?").get(params.id);
		check(row && JSON.parse(row.data).projectId === projectId, "请求不存在", "NOT_FOUND");
		return { text: store.db.prepare("SELECT text FROM fragments WHERE id=?").get(params.id)?.text ?? "" };
	},
	{ scope: "optional" },
);
register(
	"message.recover",
	"核对原请求结果，不重新发送",
	obj(revision),
	obj({ requested: bool }),
	(ctx) => {
		const m = ctx.store.get("message", ctx.params.id, ctx.projectId);
		check(m.state === "uncertain" && m.revision === ctx.params.revision, "消息不可恢复", "CONFLICT");
		ctx.store.update("message", m, { reason: null });
		ctx.afterCommit(() => ctx.service.wake());
		return { requested: true };
	},
	scopedChange,
);
const rejectionMessages = {
	INVALID_ARGUMENT: "运行时拒绝消息参数，请检查附件或内容",
	LIMIT: "超出运行时限制，请调整附件或请求",
	FORBIDDEN: "缺少原生授权，请核对项目和会话",
	UNAVAILABLE: "运行时或模型不可用，请检查配置",
	CONFLICT: "原生绑定或请求冲突，请核对会话",
	NOT_FOUND: "找不到原生会话或项目",
	CANCELLED: "投递前已取消",
	INTERNAL: "投递前校验失败",
};
function rejected(service, type, item, error) {
	const { store } = service;
	const code = Object.hasOwn(rejectionMessages, error.code) ? error.code : "INTERNAL";
	const reason = error instanceof Fault ? error.message : rejectionMessages[code];
	service.usage.cancel(item.jobId);
	if (type === "task") {
		const review = item.state === "reviewing" || item.state === "reviewQueued";
		updateState(store, type, item, {
			state: review ? "reviewQueued" : "queued",
			paused: true,
			reason,
			jobId: randomUUID(),
		});
		return;
	}
	store.update("message", item, { state: "failed", failureCode: code, reason });
	resultForPlan(store, item, "failed", reason);
	if (item.draftRevision && store.has("draft", item.sessionId)) {
		const draft = store.get("draft", item.sessionId, item.projectId);
		if (draft.revision === item.draftRevision && !draft.text && !draft.attachments.length)
			store.update("draft", draft, { text: item.text, attachments: item.attachments });
	}
	notify(store, item.projectId, "message", item.id, "投递前失败，请检查原消息");
}
function updateState(store, type, item, patch) {
	if (type === "task") {
		const stage = patch.reason ?? (patch.state === "reviewing" ? "独立审查已启动" : "执行已启动");
		return move(
			store,
			item,
			patch,
			stage,
			patch.state === "reviewing" ? item.reviewSessionId : item.sessionId,
		);
	}
	return store.update(type, item, patch);
}
export class Runner {
	constructor(service) {
		this.service = service;
		this.store = service.store;
		service.usage = initUsage(this.store);
		this.running = new Map();
		this.stopping = new Set();
		this.closed = false;
		this.timer = setInterval(() => {
			try {
				tick(service);
				this.wake();
			} catch {
				service.timingFailure = true;
			}
		}, 500);
		this.timer.unref();
		this.store.transaction(() => {
			this.store.db.exec(
				"PRAGMA secure_delete=ON; CREATE TABLE IF NOT EXISTS dispatches(id TEXT PRIMARY KEY,data TEXT NOT NULL); CREATE TABLE IF NOT EXISTS fragments(id TEXT PRIMARY KEY,text TEXT NOT NULL)",
			);
			for (const row of this.store.db
				.prepare("SELECT id,data FROM dispatches WHERE json_type(data,'$.history') IS NOT NULL")
				.all()) {
				const job = JSON.parse(row.data);
				this.store.db
					.prepare("UPDATE dispatches SET data=? WHERE id=?")
					.run(encode(dispatchIdentity(job, job.grantVersion)), row.id);
			}
			for (const kind of ["message", "task"]) {
				for (const item of this.store.all(kind, undefined, (x) => activeStates.includes(x.state))) {
					updateState(this.store, kind, item, { state: "uncertain", reason: "服务中断，待核对原请求" });
					if (kind === "message") resultForPlan(this.store, item, "uncertain");
				}
			}
		});
	}
	checkSend(session, attachments) {
		const { service, store } = this;
		if (attachments.length)
			validateForSend(
				service.runtime,
				files(store, { sessionId: session.id, projectId: session.projectId, attachments }),
			);
		if (service.status().available) selectModel(service, session);
	}
	wake() {
		if (this.closed || this.scheduled) return;
		this.scheduled = true;
		queueMicrotask(() => {
			this.scheduled = false;
			if (this.closed || this.service.switching || !this.service.status().available) return;
			for (const kind of ["message", "task"]) {
				const queued = this.store.all(
					kind,
					undefined,
					(x) => workStates.includes(x.state) && !x.paused && x.jobId,
				);
				for (const item of queued) {
					if (this.running.has(item.jobId)) continue;
					try {
						this.launch(kind, item);
					} catch (e) {
						if (e?.beforeSubmit === true) {
							this.store.transaction(() => rejected(this.service, kind, item, e));
							continue;
						}
						const reason = e instanceof Fault ? e.message : "无法核实运行条件";
						if (item.reason !== reason)
							this.store.transaction(() => updateState(this.store, kind, item, { reason }));
					}
				}
			}
			this.service.publish();
		});
	}
	launch(type, item) {
		const { service, store } = this;
		const project = item.projectId ? store.get("project", item.projectId, null) : null;
		if (project?.state && project.state !== "active") return;
		if (type === "message") {
			const r = planRun(store, item);
			if (r && store.get("plan", r.planId, item.projectId).state === "paused") return;
		}
		const recover = item.state === "uncertain";
		if (recover && item.reason) return;
		if (this.stopping.has(item.jobId)) return;
		const saved = recover
			? JSON.parse(store.db.prepare("SELECT data FROM dispatches WHERE id=?").get(item.jobId).data)
			: null;
		const kind =
			saved?.kind ??
			(type === "message"
				? planRun(store, item)
					? "plan"
					: "chat"
				: item.state === "reviewQueued"
					? "review"
					: "execute");
		const session =
			type === "message"
				? store.get("session", item.sessionId, item.projectId)
				: roleSession(store, item, kind);
		if (session.archived || [...this.running.values()].some((r) => r.job.sessionId === session.id)) return;
		let taskFileRoot;
		if (type === "task") {
			taskFileRoot = requireTaskFileRoot(service, item);
			check(item.grantVersion === project.grantVersion, "项目授权变化，需确认恢复", "FORBIDDEN");
			check(
				project.permissions.includes("execute") && (!item.write || project.permissions.includes("write")),
				"缺少执行授权",
				"FORBIDDEN",
			);
			check(
				kind === "review"
					? (project.loops.improvement || manualDesktopTask(service, item)) &&
							project.permissions.includes("review")
					: project.loops.development || manualDesktopTask(service, item),
				"对应循环未启用",
				"FORBIDDEN",
			);
		}
		const modelSession =
			kind === "review"
				? store.all("session", item.projectId, (s) => s.role === "reviewer" && !s.taskId)[0]
				: session;
		let model, estimate;
		if (recover) model = saved.model;
		else {
			try {
				({ model, estimate } = selectModel(service, modelSession));
			} catch (error) {
				if (error instanceof Fault) error.beforeSubmit = true;
				throw error;
			}
		}
		const job = saved ?? build(service, kind, item, session, project, model);
		if (saved) {
			// A path-bound task can read the original outcome after the owner
			// resumes on the same physical root. This recovery never resubmits it.
			check(
				taskFileRoot || saved.grantVersion === (project?.grantVersion ?? 0),
				"原请求授权已变化",
				"FORBIDDEN",
			);
			job.nativeSessionId = session.nativeSessionId;
			job.history = [];
			job.memories = [];
			job.text = "";
			job.grant = {
				roots: project && job.taskId ? rootsFor(service, project.id) : [],
				permissions: [],
				write: false,
				...(job.taskId && item.paths ? { paths: item.paths } : {}),
			};
		}
		job.attachments = recover ? [] : files(store, item);
		if (!recover && type === "message") {
			try {
				validateForSend(service.runtime, job.attachments);
			} catch (error) {
				error.beforeSubmit = true;
				throw error;
			}
		}
		const next = store.transaction(() => {
			if (!recover) {
				const quote = service.usage.quote({
					quoteId: job.id,
					projectId: job.projectId ?? undefined,
					taskId: job.taskId ?? undefined,
					at: job.startedAt,
					estimate: estimate ? estimate / 1e6 : null,
					ttlMs: 86400000,
				});
				if (!quote.allowed) {
					const reason = `预算阻塞：${quote.reason}`;
					if (item.reason !== reason) updateState(store, type, item, { reason });
					return null;
				}
				store.db
					.prepare("INSERT INTO dispatches VALUES(?,?)")
					.run(job.id, encode(dispatchIdentity(job, project?.grantVersion ?? 0)));
			}
			return updateState(store, type, item, {
				state: kind === "review" ? "reviewing" : "running",
				reason: null,
			});
		});
		if (!next) return;
		const controller = new AbortController();
		const run = { job, controller, type, item: next, bound: false };
		this.running.set(job.id, run);
		service.track(this.perform(run, recover));
	}
	async perform(run, recover) {
		const { job, controller, item, type } = run;
		const { service, store } = this;
		const ctx = {
			signal: controller.signal,
			emit: (event) => {
				try {
					apply(service, run, event);
				} catch (e) {
					run.invalid = true;
					throw e;
				}
			},
		};
		try {
			const reply = await service.runtime[recover ? "recover" : "run"](job, ctx);
			if (controller.signal.aborted) return;
			check(reply && !run.invalid, "原请求结果尚不可核实");
			validate(replySchema, reply);
			store.transaction(() => {
				const current = store.get(type, item.id, item.projectId);
				check(current.jobId === job.id && activeStates.includes(current.state), "原请求状态变化", "CONFLICT");
				const session = store.get("session", job.sessionId, job.projectId);
				check(run.bound && session.nativeSessionId === job.nativeSessionId, "缺少原生会话绑定");
				if (type === "task") {
					finishTask(service, current, job, reply);
					if (job.kind === "review") {
						const rows = store.db
							.prepare("SELECT call_id FROM usage_calls WHERE call_id LIKE ? ORDER BY rowid DESC LIMIT 1")
							.all(`${job.id}#%`);
						if (rows.length)
							service.usage.attachVerdict(rows[0].call_id, { decision: reply.verdict, head: job.head });
					}
				} else {
					store.update("message", current, { state: "completed", reason: null });
					resultForPlan(store, current, "completed", clean(reply.text));
					append(store, session, "assistant", reply.text, { jobId: job.id });
					notify(store, item.projectId, "message", session.id, "收到回复");
				}
				store.db.prepare("DELETE FROM fragments WHERE id=?").run(job.id);
				if (!store.db.prepare("SELECT 1 FROM usage_calls WHERE call_id LIKE ?").get(`${job.id}#%`))
					recordUsage(service, job, {
						id: "missing",
						basis: "unknown",
						provider: job.model?.provider,
						model: job.model?.model,
					});
				service.usage.cancel(job.id);
			});
		} catch (error) {
			if (!controller.signal.aborted)
				store.transaction(() => {
					const current = store.get(type, item.id, item.projectId);
					if (activeStates.includes(current.state) && current.jobId === job.id) {
						if (!recover && error?.beforeSubmit === true && !run.invalid) {
							rejected(service, type, current, error);
							return;
						}
						updateState(store, type, current, { state: "uncertain", reason: "运行结果待核实，请查询原请求" });
						if (type === "message") resultForPlan(store, current, "uncertain");
					}
				});
		} finally {
			this.running.delete(job.id);
			service.publish();
			this.wake();
		}
	}
	stop(id) {
		const run = this.running.get(id);
		if (!run) return;
		const { job, controller, type, item } = run;
		if (controller.signal.aborted) return;
		controller.abort();
		const stop = async () => {
			try {
				await this.service.runtime.stop(job, { signal: AbortSignal.timeout(10000), emit: () => {} });
				this.store.transaction(() => {
					const current = this.store.get(type, item.id, item.projectId);
					if (current.state !== "uncertain" || current.jobId !== id) return;
					this.service.usage.cancel(id);
					if (type === "message") {
						updateState(this.store, type, current, { state: "stopped", reason: null });
						resultForPlan(this.store, current, "stopped");
					} else
						updateState(this.store, type, current, {
							state: job.kind === "review" ? "reviewQueued" : "queued",
							jobId: randomUUID(),
							paused: true,
							reason: "已停止，需确认恢复",
						});
				});
				this.service.publish();
			} catch {}
		};
		this.stopping.add(id);
		this.service.track(
			stop().finally(() => {
				this.stopping.delete(id);
				this.wake();
			}),
		);
	}
	revoke(pid) {
		for (const run of this.running.values()) {
			if (run.job.projectId !== pid) continue;
			const { type, item, job } = run;
			this.store.transaction(() => {
				const current = this.store.get(type, item.id, pid);
				if (activeStates.includes(current.state))
					updateState(this.store, type, current, { state: "uncertain", reason: "项目授权已变化" });
				if (type === "message") resultForPlan(this.store, current, "uncertain");
			});
			this.stop(job.id);
		}
	}
	dispose() {
		this.closed = true;
		clearInterval(this.timer);
		for (const run of this.running.values()) run.controller.abort();
	}
}

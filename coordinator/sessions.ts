import { remember } from "../plugins/roamblocks-home/memory.ts";
import { ModelUnavailableError, resolveExecutorFromOffers } from "../plugins/roamblocks-home/roles.ts";
import {
	type Assignment,
	checkedExecutorModel,
	type ExecutorModel,
	type ExecutorPolicy,
	type ExecutorScope,
	executorScope,
	type ProjectCall,
	type RoomPort,
} from "../plugins/roamblocks-home/task-wire.ts";
import type { Deliveries } from "./delivery.ts";
import {
	BudgetWait,
	bindingReason,
	ExecutionBlocked,
	type Ledger,
	type Task,
	type Ticket,
	taskTreeId,
} from "./ledger.ts";
import { projectAction } from "./project.ts";
import { type AdmitResult, type CallInput, type Quote, type UsageSource, UsageStore } from "./usage.ts";

// Same tasks.sqlite as usage-cli.ts and the reviewer. A candidate check has no side effects.
// Only the per-generation check reserves funds. Explicit session and project choices stay locked in roles.ts.
export function executorPolicy(configDir: string, usage: UsageStore): ExecutorPolicy {
	return {
		async selectModel(scope, readOffers) {
			const { projectId, task: taskId, session: sessionId } = scope;
			const offers = await readOffers();
			let waiting: number | undefined;
			return resolveExecutorFromOffers({
				configDir,
				offers,
				projectId,
				sessionId,
				taskId,
				auto: true,
				budget: ({ model }) => {
					const estimate = checkedExecutorModel(model, offers).estimate;
					const result = candidateBudget(usage, { projectId, taskId }, estimate);
					// Keep trying cheaper offers. Only wait if no authorized model can run now.
					if (estimate !== undefined && "holds" in result && isBudgetBusy(result))
						waiting = Math.min(waiting ?? estimate, estimate);
					return result;
				},
			}).catch((error) => {
				if (waiting !== undefined && error instanceof ModelUnavailableError) throw new BudgetWait(waiting);
				throw error;
			});
		},
		authorize: ({ projectId, task }, model) => {
			const result = candidateBudget(usage, { projectId, taskId: task }, model.estimate);
			if ("holds" in result && isBudgetBusy(result)) throw new BudgetWait(result.estimate);
			return result.allowed;
		},
	};
}

type Reservation = {
	task: Task;
	folder: string;
	scope: ExecutorScope;
	model?: ExecutorModel;
	authorized: boolean;
	budget: ExecutionBudget;
};

const budgetReason = "【阻塞】本单模型或预算未获准，保留原会话和工作树。";
const repeatedReason = "【阻塞】本次生成已有调用记录，保留原回执，不重复请求。";

type BudgetScope = { projectId?: string; taskId: string };

// Only the final choice may create a reservation. Do not pause the project when rejecting
// a high-priced candidate or an unpriced candidate in front of an affordable one.
export function candidateBudget(usage: UsageStore, scope: BudgetScope, estimate?: number) {
	const decision = usage.check({ ...scope, estimate });
	if (estimate === undefined && [decision.task, decision.project].some((b) => b?.policy === "block"))
		return { allowed: false, reason: "缺少模型报价" };
	return decision;
}

// Opening a room and accessing a project tool need a read-only preflight.
// Persist a hold for actual exhaustion or missing receipts, never for temporary reservations.
export function checkExecutionBudget(usage: UsageStore, scope: BudgetScope) {
	const result = usage.check(scope);
	if (result.allowed) return;
	if (
		!result.holds.length &&
		[result.task, result.project].some((b) => b?.policy === "block" && (b.unknownCalls > 0 || b.spent >= b.limit))
	)
		usage.gate(scope);
	throw denied(result);
}

// #38 · Like github-loop/review.mjs:meter.allow, all blocking scopes must fit without
// reservations. Match UsageStore.money precision when the estimate exactly fills the balance.
export function isBudgetBusy(result: AdmitResult) {
	if (result.holds.length || (result.reason !== "task-budget" && result.reason !== "project-budget")) return false;
	let reserved = false;
	for (const state of [result.task, result.project]) {
		if (state?.policy !== "block") continue;
		const cost = Number((state.spent + (result.estimate ?? 0)).toPrecision(15));
		if (state.unknownCalls || state.spent >= state.limit || cost > state.limit) return false;
		if (state.reserved > 0 && (state.overspent || state.remaining === 0)) reserved = true;
	}
	return reserved;
}

function denied(result: AdmitResult) {
	return isBudgetBusy(result) ? new BudgetWait(result.estimate) : new ExecutionBlocked(budgetReason);
}

// Pi Durable 968e9384 harness/generation.js:144-159, 690-705. Each tool turn or retry
// appends an immutable AssistantEntry before the next beforeRequest. Its id is a stable
// predecessor across restart, unlike a process-local counter, timestamp or selected model.
export class ExecutionBudget {
	private store: UsageStore;
	private scope: BudgetScope;
	private prefix: string;
	private session: string;
	private round: number;
	private last: number;
	private finished: boolean;
	private held?: Quote;
	private waiting?: BudgetWait;
	private ledger: Ledger;
	private ticket: Ticket;
	constructor(store: UsageStore, ledger: Ledger, ticket: Ticket, kind: "native" | "actor", session: string) {
		this.store = store;
		this.ledger = ledger;
		this.ticket = ticket;
		this.scope = { projectId: ticket.projectId, taskId: ticket.id };
		this.session = session;
		this.prefix = kind + ":" + session;
		this.round = ticket.round;
		// Read only the recovery cursor. UsageStore alone writes quotes and usage facts.
		const last = store.db
			.prepare(
				"SELECT CAST(substr(call_id, instr(call_id, '#')+1) AS INTEGER) AS entry, stop_reason FROM usage_calls " +
					"WHERE task_id=? AND role='executor' AND session_id=? AND round=? ORDER BY entry DESC LIMIT 1",
			)
			.get(ticket.id, session, ticket.round);
		this.last = Number(last?.entry ?? 0);
		this.finished = !!last && !this.more(last.stop_reason);
	}
	private more(reason: unknown) {
		return reason === "toolUse" || reason === "error" || reason === "aborted";
	}
	private id() {
		return this.prefix + ":" + this.round + ":after:" + this.last;
	}
	// c306e9a4 host.ts:70-76 intentionally hides tool errors. Keep the cause on this generation
	// and pair it only with a verified abort, never with a report string or an IPC failure.
	rethrowWait() {
		if (!this.waiting) return;
		this.waiting.aborted = true;
		throw this.waiting;
	}
	reserve(estimate?: number) {
		this.waiting = undefined;
		if (this.finished || this.held) throw new ExecutionBlocked(repeatedReason);
		const quote = this.store.quote({
			...this.scope,
			quoteId: this.id(),
			estimate,
			pricing: estimate === undefined ? "unknown" : "priced",
		});
		if (quote.duplicate) throw new ExecutionBlocked(repeatedReason);
		if (!quote.allowed || quote.state !== "held") {
			if (quote.estimate === null) throw new ExecutionBlocked(budgetReason);
			const error = denied(quote);
			if (error instanceof BudgetWait) this.waiting = error;
			throw error;
		}
		this.held = quote;
		if (quote.needsOwner) this.notice();
	}
	// A fully reserved budget can have zero remaining. Rechecking admission here would
	// reject our own call. Recheck pause and expiry without reserving a second time.
	verify() {
		const state = this.store.check(this.scope);
		if (
			!this.held ||
			this.held.expiresAt <= Date.now() ||
			state.holds.length ||
			[state.task, state.project].some((b) => b?.policy === "block" && (b.unknownCalls > 0 || b.overspent))
		)
			throw new ExecutionBlocked(budgetReason);
	}
	private notice() {
		const task = this.ledger.read().tasks.find((t) => t.id === this.ticket.id);
		const text = "执行费用需站长核对，请查看任务和项目预算。";
		if (
			task &&
			!this.ledger.paused(task) &&
			!task.steps.some((step) => step.round === this.round && step.text === text)
		)
			this.ledger.record(this.ticket, text);
	}
	receipt(entry: number, message: UsageSource) {
		const { worker, botId } = this.ticket;
		const input: CallInput = {
			...this.scope,
			role: "executor",
			worker,
			botId,
			round: this.round,
			message,
			sessionId: this.session,
			callId: this.prefix + "#" + entry,
		};
		// Replays include the previous tool entry. Never settle the NEXT hold with an old receipt.
		if (entry <= this.last) {
			this.store.record(input);
			return;
		}
		const id = this.id();
		// A worker can finish while the host restarts. Settle even an expired hold. Pre-upgrade
		// receipts and charges which arrive after cancellation must still reach the ledger.
		const pending = this.held ?? this.store.db.prepare("SELECT state FROM usage_quotes WHERE quote_id=?").get(id);
		if (pending?.state === "held" || pending?.state === "settled") this.store.settle(id, input);
		else this.store.record(input);
		this.held = undefined;
		this.last = entry;
		this.finished = !this.more(message.stopReason);
		const posted = this.store.check(this.scope);
		if (posted.needsOwner && posted.allowed) this.notice();
	}
	cancel() {
		// A duplicate never owns the original call's hold.
		if (this.held) this.store.cancel(this.held.quoteId);
		this.held = undefined;
	}
}

function binding(owner: string, task: Task, folder: string): Assignment {
	const { id, round, worker, botId, projectId, delivery } = task;
	if (!botId || !projectId || !delivery?.issues[0] || !delivery.room) throw Error("缺少开发任务");
	return {
		owner,
		task: id,
		worker,
		round,
		project: projectId,
		bot: botId,
		folder,
		session: delivery.room.session,
		issue: delivery.issues[0],
		automated: !!delivery.automation,
		assignment: delivery.automation?.assignment,
	};
}

// See docs/任务会话.md. The coordinator alone decides the assignment, directory, round and write set.
export class Sessions {
	private dir: string;
	private ledger: Ledger;
	private deliveries: Deliveries;
	private port: RoomPort;
	private policy: ExecutorPolicy;
	private live = new Map<string, Reservation>();
	private usage: UsageStore;
	constructor(
		ledger: Ledger,
		deliveries: Deliveries,
		port: RoomPort,
		dir: string,
		policy: ExecutorPolicy = {},
		usage = new UsageStore(ledger.db),
	) {
		this.usage = usage;
		this.policy = policy;
		this.dir = dir;
		this.ledger = ledger;
		this.deliveries = deliveries;
		this.port = port;
	}
	async run(task: Task, folder: string, input: string) {
		// Re-read after checkout preparation. Neither cached IPC replies nor the planner may choose a new worker.
		const current = this.ledger.executing(task, folder);
		const room = current.delivery?.room;
		if (!room || input !== current.input || room.session !== task.delivery?.room?.session)
			throw new ExecutionBlocked(bindingReason);
		const link = binding(this.ledger.owner, current, folder);
		if (!link.session) {
			const fresh = task.round === 1 && room.phase === "new";
			if (!fresh && room.phase !== "creating") throw new ExecutionBlocked(bindingReason);
			if (fresh) this.ledger.updateDelivery(task, { room: { phase: "creating" } }, "准备私人任务会话");
			const made = await this.port({
				...link,
				op: fresh ? "create" : "recover",
				deferModel: !!this.policy.selectModel,
			});
			if (!made.session) throw new ExecutionBlocked(bindingReason);
			link.session = made.session;
		} else if (!["resting", "active", "archived"].includes(room.phase)) throw new ExecutionBlocked(bindingReason);
		const session = link.session;
		const checked = this.ledger.executing(task, folder).delivery?.room;
		if (!checked || checked.session !== room.session || this.live.has(session))
			throw new ExecutionBlocked(bindingReason);
		this.ledger.updateDelivery(task, { room: { phase: "active", session } }, "已绑定独立任务会话");
		const scope = executorScope(link, session, task.round);
		const budget = new ExecutionBudget(this.usage, this.ledger, task, "native", session);
		const reservation: Reservation = { task, folder, scope, budget, authorized: false };
		this.live.set(session, reservation);
		try {
			this.allow(scope);
			const verify = () => {
				const active = this.ledger.executing(task, folder).delivery?.room;
				if (active?.session !== session || active.phase !== "active") throw new ExecutionBlocked(bindingReason);
			};
			// 50114265 task-rooms.ts uses Pi's default for creation. Resolve overrides only for the real session.
			const restore = room.phase === "archived" || task.round > 1;
			let model: ExecutorModel | undefined;
			if (this.policy.selectModel || this.policy.authorize) {
				verify();
				const listed = await this.port({ ...link, op: "offers", restore });
				verify();
				const offers = listed.offers;
				if (listed.session !== session || !offers) throw new ExecutionBlocked(bindingReason);
				const readOffers = async () => {
					verify();
					return structuredClone(offers);
				};
				try {
					const choice = this.policy.selectModel
						? await this.policy.selectModel(scope, readOffers)
						: listed.currentModel;
					if (!choice) throw Error("缺少执行模型");
					model = checkedExecutorModel(choice, offers);
				} catch (error) {
					verify();
					if (error instanceof BudgetWait || error instanceof ModelUnavailableError) throw error;
					throw new ExecutionBlocked("【阻塞】无法核准执行模型和供应商，保留原会话。");
				}
				verify();
				if (this.policy.authorize && (await this.policy.authorize(scope, model)) !== true)
					throw new ExecutionBlocked(budgetReason);
				verify();
			}
			reservation.model = model;
			reservation.authorized = true;
			const result = await this.port({
				...link,
				op: "run",
				budgetAttempt: task.budgetAttempt,
				input,
				model,
				restore,
			});
			if (!result.report?.submission || (result.session !== undefined && result.session !== session))
				throw new ExecutionBlocked(bindingReason);
			// A paused reply is kept as evidence by Ledger.settle, without submitting or advancing the task.
			if (!this.ledger.paused(task)) verify();
			if (result.report.failed && result.report.aborted) budget.rethrowWait();
			return result.report;
		} finally {
			this.live.delete(session);
			budget.cancel();
		}
	}
	private allow({ projectId, task }: ExecutorScope) {
		checkExecutionBudget(this.usage, { projectId, taskId: task });
	}
	// A receipt has no authority to choose its assignment or access files. Accept even a late charge while
	// the exact reservation still owns this round. Only the stored AssistantEntry fields reach UsageStore.
	private record({ scope, budget }: Reservation, raw?: string) {
		if (!raw || raw.length > 8192) throw new ExecutionBlocked(bindingReason);
		const sample = JSON.parse(raw);
		const current = this.ledger.read().tasks.find((row) => row.id === scope.task);
		if (
			current?.state !== "running" ||
			current.worker !== scope.worker ||
			current.projectId !== scope.projectId ||
			current.botId !== scope.botId ||
			current.round !== scope.round ||
			current.delivery?.room?.session !== scope.session ||
			current.delivery.room.phase !== "active" ||
			!sample ||
			!Number.isSafeInteger(sample.entry) ||
			sample.entry < 1 ||
			Object.entries(scope).some(([key, value]) => sample[key] !== value)
		)
			throw new ExecutionBlocked(bindingReason);
		this.ledger.verifyExecutor(current);
		budget.receipt(sample.entry, sample);
		return "ok";
	}
	action(session: string, round: number, call: ProjectCall) {
		const active = this.live.get(session);
		if (!active?.authorized || active.task.round !== round) throw Error("执行授权过期");
		const { task, folder, scope } = active;
		if (call.op === "usage") return this.record(active, call.sample);
		const current = this.ledger.executing(task, folder);
		if (current.delivery?.room?.session !== session || current.delivery.room.phase !== "active")
			throw Error("会话不匹配");
		if (call.op === "check") {
			const memory = remember(
				this.dir,
				this.ledger.owner,
				{ kind: "project", id: task.projectId! },
				{
					who: "任务 " + task.id,
					query: task.input,
					sharedAs: "worker:" + task.botId,
					source: "任务 " + task.worker + "-" + round,
				},
			);
			active.budget.reserve(active.model?.estimate);
			active.budget.verify();
			this.ledger.executing(task, folder);
			return JSON.stringify({ memory, model: active.model });
		}
		this.allow(scope);
		if (!["read", "list", "change"].includes(call.op)) throw Error("操作无效");
		return projectAction(this.ledger, task, folder, call.op, call);
	}
	async collect(task: Task, now = Date.now()) {
		if (!this.deliveries.canCheck(task)) return;
		const current = this.ledger.verifyProject(task);
		const room = current.delivery?.room;
		if (!room?.session || this.live.has(room.session) || !this.deliveries.canCheck(current)) return;
		if (room.phase !== "archived" && (room.phase !== "resting" || (room.after ?? 0) > now)) return;
		const tree = this.deliveries.trees.get(taskTreeId(current.id));
		if (!tree || tree.branch !== current.delivery?.branch) return;
		const request = binding(this.ledger.owner, current, tree.folder);
		await this.deliveries.reconcile(current, {
			archive: async (verified) => {
				const result = await this.port({ ...request, op: "archive" });
				this.ledger.retire(verified, result.archived === true, now, result.retryAt);
			},
			check: async () => {
				if ((await this.port({ ...request, op: "check" })).archived !== true) throw Error("会话仍在使用");
			},
		});
	}
}

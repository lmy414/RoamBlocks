import { join } from "node:path";
import { maintain, remember, type Scope } from "../plugins/roamblocks-home/memory.ts";
import { ModelUnavailableError } from "../plugins/roamblocks-home/roles.ts";
import type { ExecutorPolicy, RoomPort } from "../plugins/roamblocks-home/task-wire.ts";
import { openActor, type Source, type SourceResolver } from "./agent.ts";
import { BotTrees } from "./bot-trees.ts";
import { Deliveries } from "./delivery.ts";
import {
	BudgetWait,
	bindingReason,
	type Command,
	ExecutionBlocked,
	Ledger,
	ProjectUnavailable,
	pausedReason,
	type Task,
} from "./ledger.ts";
import { Serial } from "./routing.ts";
import { executorPolicy, isBudgetBusy, Sessions } from "./sessions.ts";
import { UsageStore } from "./usage.ts";

export type { SourceResolver };

export class Service {
	ledger: Ledger;
	trees: BotTrees;
	deliveries: Deliveries;
	private sweep: ReturnType<typeof setInterval>;
	private timer: ReturnType<typeof setInterval>;
	dir: string;
	project: string;
	source?: Source;
	private sourceFor?: SourceResolver;
	readonly usage: UsageStore;
	serial = new Serial();
	active = new Set<string>();
	stopping = false;
	running = new Set<Promise<void>>();
	readonly sessions?: Sessions;
	constructor(
		dir: string,
		project: string,
		owner: string,
		source: Source | undefined,
		port?: RoomPort,
		policy?: ExecutorPolicy,
		sourceFor?: SourceResolver,
	) {
		this.dir = dir;
		this.project = project;
		this.source = source;
		this.sourceFor = sourceFor;
		this.ledger = new Ledger(join(dir, "tasks.sqlite"), owner, project, true);
		this.usage = new UsageStore(this.ledger.db);
		this.trees = new BotTrees(this.ledger, project);
		this.deliveries = new Deliveries(this.ledger, project, dir);
		if (port) {
			// The host resolves both paths at dispatch. Fixed-source callers can still supply an isolated RoomPort.
			const nativePolicy = policy ?? (sourceFor ? executorPolicy(dir, this.usage) : undefined);
			this.sessions = new Sessions(this.ledger, this.deliveries, port, dir, nativePolicy, this.usage);
		}
		this.timer = setInterval(() => this.collect(), 30000);
		this.sweep = setInterval(() => {
			try {
				const scopes = new Map<string, Scope>();
				scopes.set("root", { kind: "bunny", id: this.ledger.root });
				for (const t of this.ledger.read().tasks)
					if (t.target) {
						scopes.set("p" + t.target.id, { kind: "project", id: t.target.id });
						scopes.set("b" + t.target.bot.id, { kind: "bot", id: t.target.bot.id });
					}
				maintain(this.dir, owner, [...scopes.values()]);
			} catch {
				/* retry on next pass */
			}
		}, 3600000);
		this.sweep.unref();
		this.timer.unref();
	}
	command(owner: string, root: string, c: Command) {
		if (this.stopping) throw Error("正在切换");
		if (c.kind === "assign" && !this.project) throw new ProjectUnavailable();
		this.ledger.accept(owner, root, c);
		if (c.kind === "accept") {
			const job = this.ledger.read().tasks.find((t) => t.id === c.task && t.state === "closed");
			if (job?.target)
				try {
					remember(
						this.dir,
						owner,
						{ kind: "bot", id: job.target.bot.id },
						{
							query: c.text,
							lesson: true,
							capture: true,
							who: "验收",
							source: "验收 " + job.id + " · " + job.round,
						},
					);
				} catch {
					/* memory unavailable must not replay an acceptance */
				}
		}
		this.wake();
	}
	private launch(key: string, work: () => Promise<void>) {
		if (this.active.has(key)) return;
		this.active.add(key);
		const p = work().finally(() => {
			this.running.delete(p);
			this.active.delete(key);
			if (!this.stopping) this.wake();
		});
		this.running.add(p);
	}
	collect() {
		if (this.stopping) return;
		const { tasks } = this.ledger.read();
		// A quote can expire or settle in another process without a local worker completing.
		if (tasks.some((t) => t.state === "queued" && t.budgetWait)) this.wake();
		const pending = tasks.filter((t) => !this.active.has(t.worker) && this.deliveries.canCheck(t));
		if (pending.length)
			this.launch("cleanup", async () => {
				for (const task of pending) {
					if (!task.delivery?.room) {
						await this.deliveries.reconcile(task);
						continue;
					}
					if (this.active.has(task.worker)) continue;
					await this.launchRoomCleanup(task);
				}
			});
	}
	private async launchRoomCleanup(task: Task) {
		this.active.add(task.worker);
		try {
			await this.sessions?.collect(task);
		} catch {
			/* Never release an unverified session. Retry on the next sweep. */
		} finally {
			this.active.delete(task.worker);
		}
	}
	wake() {
		if (this.stopping) return;
		const book = this.ledger.read();
		const start = (task: Task) =>
			this.launch(task.worker, async () => {
				const result = await this.run(task.worker + "-" + task.round, task.input, task);
				if (result.wait) this.ledger.park(task, result.wait);
				else this.ledger.settle(task, result);
			});
		// 50114265 host.ts:ensure and github-loop/operations.mjs:resume wake the same service.
		// Park only orphaned work. A live worker must still settle its late report under the original identity.
		for (const task of book.tasks) {
			if (task.state !== "running" || this.active.has(task.worker)) continue;
			if (this.ledger.paused(task)) this.ledger.park(task);
			else start(task);
		}
		for (let i = 0; i < 2 && book.tasks.some((t) => t.state === "queued"); i++) {
			// 55e24491 Service.launch wakes immediately on completion. Check under the claim lock
			// before opening the room again. Hard denials go through normal admission once.
			const task = this.ledger.claim(
				(t, estimate) => !isBudgetBusy(this.usage.check({ projectId: t.projectId, taskId: t.id, estimate })),
			);
			if (!task) break;
			start(task);
		}
		if (book.tasks.some((t) => t.state === "pending" && (t.delivery || !book.turns.length))) this.ledger.flush();
		if (!this.active.has("root")) {
			const turn = this.ledger.read().turns[0];
			if (turn)
				this.launch("root", () =>
					this.serial.serialize(async () => {
						const result = await this.run(turn.id, turn.input);
						this.ledger.answer(turn.id, result.text);
					}),
				);
		}
	}
	private async run(id: string, input: string, ticket?: Task) {
		try {
			if (ticket) {
				this.ledger.verifyExecutor(ticket);
				if (this.ledger.paused(ticket)) throw new ExecutionBlocked(pausedReason);
			}
			const folder = ticket?.checkout
				? await this.trees.directory(ticket)
				: ticket
					? await this.deliveries.prepare(ticket)
					: this.project;
			if (ticket?.delivery?.room && !this.sessions) throw new ExecutionBlocked(bindingReason);
			const native = ticket?.delivery?.room && this.sessions;
			let a: Awaited<ReturnType<typeof openActor>> | undefined;
			if (!native) {
				const source = this.sourceFor
					? await this.sourceFor(ticket ? "executor" : "main", ticket, this.usage, this.ledger.root)
					: this.source;
				if (!source) throw new ModelUnavailableError("尚未配置可用的本机模型");
				a = await openActor(this.dir, folder, this.ledger, source, ticket, this.usage);
			}
			try {
				if (ticket && this.ledger.paused(ticket)) throw new ExecutionBlocked(pausedReason);
				const result = native && ticket ? await native.run(ticket, folder, input) : await a!.run(id, input);
				if (ticket?.delivery && !result.failed) {
					try {
						if (this.ledger.paused(ticket))
							return {
								submission: id + ":" + result.submission,
								failed: true,
								text: pausedReason + "\n" + result.text,
							};
						await this.deliveries.submit(ticket, folder);
					} catch {
						return {
							failed: true,
							submission: id,
							text: `未生成可核验的提交，请检查本单差异、工作树占用和提交门禁。已保留原会话与目录。\n${result.text}`,
						};
					}
				}
				return { text: result.text, failed: result.failed, submission: id + ":" + String(result.submission) };
			} finally {
				await a?.close();
			}
		} catch (error) {
			if (ticket && error instanceof BudgetWait) return { wait: error, text: error.message };
			return {
				text:
					error instanceof ProjectUnavailable ||
					error instanceof ExecutionBlocked ||
					error instanceof ModelUnavailableError
						? error.message
						: ticket?.delivery?.room
							? "【阻塞】原生执行中断，请核对原会话、工作树、授权和模型。已保留现场。"
							: "运行中断。请核实本机模型与执行记录后再继续。",
				failed: true,
				submission: id,
			};
		}
	}
	async close() {
		this.stopping = true;
		clearInterval(this.timer);
		clearInterval(this.sweep);
		await Promise.allSettled(this.running);
		this.ledger.db.close();
	}
}

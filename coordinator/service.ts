import { join } from "node:path";
import { maintain, remember, type Scope } from "../plugins/roamblocks-home/memory.ts";
import type { RoomPort } from "../plugins/roamblocks-home/task-wire.ts";
import { openActor, type Source } from "./agent.ts";
import { BotTrees } from "./bot-trees.ts";
import { Deliveries } from "./delivery.ts";
import { type Command, Ledger, ProjectUnavailable, type Task } from "./ledger.ts";
import { Serial } from "./routing.ts";
import { Sessions } from "./sessions.ts";

export class Service {
	ledger: Ledger;
	trees: BotTrees;
	deliveries: Deliveries;
	private sweep: ReturnType<typeof setInterval>;
	private timer: ReturnType<typeof setInterval>;
	dir: string;
	project: string;
	source: Source;
	serial = new Serial();
	active = new Set<string>();
	stopping = false;
	running = new Set<Promise<void>>();
	readonly sessions?: Sessions;
	constructor(dir: string, project: string, owner: string, source: Source, port?: RoomPort) {
		this.dir = dir;
		this.project = project;
		this.source = source;
		this.ledger = new Ledger(join(dir, "tasks.sqlite"), owner, project, true);
		this.trees = new BotTrees(this.ledger, project);
		this.deliveries = new Deliveries(this.ledger, project, dir);
		if (port) this.sessions = new Sessions(this.ledger, this.deliveries, port, dir);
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
		const pending = this.ledger
			.read()
			.tasks.filter(
				(t) => !this.active.has(t.worker) && (t.delivery?.room?.phase === "resting" || this.deliveries.canCheck(t)),
			);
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
				this.ledger.settle(task, result);
			});
		for (const task of book.tasks) if (task.state === "running") start(task);
		for (let i = 0; i < 2 && book.tasks.some((t) => t.state === "queued"); i++) {
			const task = this.ledger.claim();
			if (!task) break;
			start(task);
		}
		if (!this.active.has("root")) {
			if (!book.turns.length && book.tasks.some((t) => t.state === "pending")) this.ledger.flush();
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
			const folder = ticket?.checkout
				? await this.trees.directory(ticket)
				: ticket
					? await this.deliveries.prepare(ticket)
					: this.project;
			if (ticket?.delivery?.room && !this.sessions) throw Error("没有原生会话服务");
			const native = ticket?.delivery?.room && this.sessions;
			const a = native ? undefined : await openActor(this.dir, folder, this.ledger, this.source, ticket);
			try {
				const result = native && ticket ? await native.run(ticket, folder, input) : await a!.run(id, input);
				if (ticket?.delivery && !result.failed) {
					try {
						await this.deliveries.submit(ticket, folder);
					} catch {
						return {
							failed: true,
							submission: id,
							text: "未生成可核验的提交，请检查本单差异、工作树占用和提交门禁。已保留原会话与目录。",
						};
					}
				}
				return { ...result, submission: id + ":" + String(result.submission) };
			} finally {
				await a?.close();
			}
		} catch (error) {
			return {
				text: error instanceof ProjectUnavailable ? error.message : "运行中断。请核实本机模型与执行记录后再继续。",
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

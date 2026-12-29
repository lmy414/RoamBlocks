import { remember } from "../plugins/roamblocks-home/memory.ts";
import type { Assignment, ProjectCall, RoomPort } from "../plugins/roamblocks-home/task-wire.ts";
import type { Deliveries } from "./delivery.ts";
import type { Ledger, Task } from "./ledger.ts";
import { taskTreeId } from "./ledger.ts";
import { projectAction } from "./project.ts";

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
	};
}

// See docs/任务会话.md. The coordinator alone decides the assignment, directory, round and write set.
export class Sessions {
	private dir: string;
	private ledger: Ledger;
	private deliveries: Deliveries;
	private port: RoomPort;
	private live = new Map<string, { task: Task; folder: string }>();
	constructor(ledger: Ledger, deliveries: Deliveries, port: RoomPort, dir: string) {
		this.dir = dir;
		this.ledger = ledger;
		this.deliveries = deliveries;
		this.port = port;
	}
	async run(task: Task, folder: string, input: string) {
		const link = binding(this.ledger.owner, task, folder);
		const room = task.delivery!.room!;
		this.ledger.executing(task, folder);
		if (!link.session) {
			const fresh = room.phase === "new";
			if (fresh) this.ledger.updateDelivery(task, { room: { phase: "creating" } }, "准备私人任务会话");
			const made = await this.port({ ...link, op: fresh ? "create" : "recover" });
			if (!made.session || made.session === task.botId) throw Error("无法确认会话");
			link.session = made.session;
		}
		const session = link.session;
		this.ledger.executing(task, folder);
		if (this.live.has(session)) throw Error("任务会话被占用");
		this.ledger.updateDelivery(task, { room: { phase: "active", session } }, "已绑定独立任务会话");
		this.live.set(session, { task, folder });
		try {
			const result = await this.port({
				...link,
				op: "run",
				input,
				restore: room.phase === "archived" || task.round > 1,
			});
			this.ledger.executing(task, folder);
			if (!result.report) throw Error("没有任务回执");
			return result.report;
		} finally {
			this.live.delete(session);
		}
	}
	action(session: string, round: number, call: ProjectCall) {
		const active = this.live.get(session);
		if (!active || active.task.round !== round) throw Error("执行授权过期");
		const { task, folder } = active;
		const current = this.ledger.executing(task, folder);
		if (current.delivery?.room?.session !== session || current.delivery.room.phase !== "active")
			throw Error("会话不匹配");
		if (call.op === "check")
			return remember(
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
		if (!["read", "list", "change"].includes(call.op)) throw Error("操作无效");
		return projectAction(this.ledger, task, folder, call.op, call);
	}
	async collect(task: Task, now = Date.now()) {
		const room = task.delivery?.room;
		if (
			!room?.session ||
			task.state === "queued" ||
			task.state === "running" ||
			task.state === "pending" ||
			task.delivery?.released
		)
			return;
		const due = room.phase === "resting" && room.after !== undefined && now >= room.after;
		if (!due && !(room.phase === "archived" && this.deliveries.canCheck(task))) return;
		this.ledger.verifyProject(task);
		const tree = this.deliveries.trees.get(taskTreeId(task.id));
		if (!tree || tree.branch !== task.delivery?.branch) return;
		const request = binding(this.ledger.owner, task, tree.folder);
		if (due) {
			const result = await this.port({ ...request, op: "archive" });
			this.ledger.retire(task, !!result.archived, now, result.retryAt);
			if (!result.archived) return;
		}
		const current = this.ledger.read().tasks.find((t) => t.id === task.id);
		if (
			!current ||
			current.round !== task.round ||
			current.delivery?.room?.phase !== "archived" ||
			!this.deliveries.canCheck(current)
		)
			return;
		const ensureArchived = async () => {
			if (!(await this.port({ ...request, op: "check" })).archived) throw Error("会话仍在使用");
			this.ledger.verifyProject(current);
		};
		await ensureArchived();
		await this.deliveries.reconcile(current, ensureArchived);
	}
}

import { isAbsolute, relative } from "node:path";
import { type TaskTree, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { type Command, type Ledger, ProjectUnavailable, type Ticket } from "./ledger.ts";

type Scope = { projectId: string; botId: string };
export type TreeQuery = Scope & {
	op: "list" | "ensure" | "create" | "use" | "release";
	id?: string;
	label?: string;
	current?: string;
	occupied: string[];
};

function inside(folder: string, path: string) {
	const rel = relative(folder, path);
	return !isAbsolute(rel) && !/^\.\.(?:[\\/]|$)/.test(rel);
}

// Dedicated coordinator DB. Only the Git layer sees checkout paths, never the browser.
export class BotTrees {
	private trees: TaskTrees;
	private ledger: Ledger;
	private repo: string;
	constructor(ledger: Ledger, repo: string) {
		this.ledger = ledger;
		this.trees = new TaskTrees(ledger.db, repo);
		this.repo = repo;
	}
	private entries(scope: Scope) {
		return this.trees.list().flatMap((tree) => {
			if (!tree.id.startsWith("[")) return [];
			const [project, bot, id, label] = JSON.parse(tree.id) as string[];
			if (project !== scope.projectId || bot !== scope.botId || tree.status === "released") return [];
			if (tree.repo !== this.repo) throw new ProjectUnavailable();
			return [{ tree, id, label }];
		});
	}
	private async prepare(scope: Scope, id: string, label?: string) {
		const entries = this.entries(scope);
		const existing = entries.find((entry) => entry.id === id);
		if (existing) {
			if (label && label !== existing.label) throw Error("工作树名称不符");
			return this.trees.prepare(existing.tree.id, this.repo);
		}
		const name = id === "default" ? "默认工作树" : label?.trim();
		if (
			!name ||
			name.length > 32 ||
			!name.isWellFormed() ||
			/[\p{Cc}\p{Zl}\p{Zp}]/u.test(name) ||
			(id !== "default" && (!/^[a-f0-9-]{36}$/.test(id) || name === "默认工作树")) ||
			entries.some((e) => e.label === name)
		)
			throw Error("工作树名称无效或重复");
		return this.trees.prepare(JSON.stringify([scope.projectId, scope.botId, id, name]), this.repo);
	}
	private used(branch: string) {
		return this.ledger.read().tasks.some((t) => t.checkout?.branch === branch && t.state !== "closed");
	}
	async manage(q: TreeQuery) {
		const find = () => this.entries(q).find((e) => e.id === q.id);
		let current = q.current;
		let move: string | undefined;
		if (q.op === "release") {
			const entry = find();
			if (
				!entry ||
				entry.id === "default" ||
				this.used(entry.tree.branch) ||
				[current, ...q.occupied].some((p) => p && inside(entry.tree.folder, p))
			) {
				return { problem: "请先切换到其他工作树，并结束关联任务。", rows: [] };
			}
			try {
				await this.trees.release(entry.tree.id);
			} catch {
				return { problem: "工作树未释放，请检查未提交、未跟踪或忽略的文件及 Git 状态。", rows: [] };
			}
		} else if (q.op !== "list") {
			const id = q.op === "ensure" ? "default" : q.id;
			if (!id || (q.op === "use" && id !== "default" && !find())) throw Error("工作树未登记");
			const tree = await this.prepare(q, id, q.op === "create" ? q.label : undefined);
			if (!current || relative(current, tree.folder)) move = tree.folder;
			current = tree.folder;
		}
		const entries = this.entries(q);
		const active = entries.find((e) => current && !relative(current, e.tree.folder));
		const rows = entries.map(({ id, label, tree }) => ({
			id,
			label,
			branch: tree.branch,
			base: tree.base,
			inUse: this.used(tree.branch) || q.occupied.some((p) => inside(tree.folder, p)),
		}));
		if (!active) return { rows };
		const state = await this.trees.inspect(active.tree.id);
		const changes = state.changes ?? [];
		return {
			rows,
			move,
			active: active.id,
			status: {
				head: state.head,
				ahead: state.ahead,
				count: changes.length,
				changes: changes.slice(0, 40).map((line) => line.slice(0, 250)),
			},
		};
	}
	async bind(command: Command) {
		if (!command.target || command.kind !== "assign") return command;
		const { id: projectId, bot } = command.target;
		const id = command.treeId;
		if (!id) throw new ProjectUnavailable();
		const scope = { projectId, botId: bot.id };
		if (id !== "default" && !this.entries(scope).some((entry) => entry.id === id)) throw new ProjectUnavailable();
		const tree = await this.prepare(scope, id);
		return { ...command, checkout: checkout(tree, id) };
	}
	async directory(task: Ticket) {
		if (!task.checkout) return this.repo;
		const { projectId, botId, checkout: expected } = task;
		if (!projectId || !botId) throw new ProjectUnavailable();
		const entry = this.entries({ projectId, botId }).find((e) => e.id === expected.id);
		if (!entry || entry.tree.branch !== expected.branch || entry.tree.status !== "ready")
			throw new ProjectUnavailable();
		try {
			const tree = await this.trees.prepare(entry.tree.id, this.repo);
			if (tree.identity !== expected.identity) throw new ProjectUnavailable();
			return tree.folder;
		} catch {
			throw new ProjectUnavailable();
		}
	}
}

function checkout(tree: TaskTree, id: string) {
	if (!tree.identity) throw new ProjectUnavailable();
	return { id, branch: tree.branch, identity: tree.identity };
}

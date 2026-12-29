// Ownership and release checks: see docs/任务工作树.md (Orca, T3 Code and Alma).
import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
import { lstat, readFile } from "node:fs/promises";
import { join, parse } from "node:path";
import { promisify } from "node:util";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { type Ledger, type Task, taskTreeId } from "./ledger.ts";
import { stamp } from "./stamp.ts";

const run = promisify(execFile);
const oid = /^[a-f0-9]{40}(?:[a-f0-9]{24})?$/;
const actor = ["-c", "user.name=RoamBlocks Bot", "-c", "user.email=roamblocks-bot@users.noreply.github.com"];
const windows = process.platform === "win32";
async function guard(folder: string) {
	// Only execute the reviewed release copy's exact guard, never arbitrary checkout code.
	const file = join(folder, "scripts", "guard.mjs");
	if (
		!(await lstat(file)).isFile() ||
		!(await readFile(file)).equals(await readFile(new URL("../scripts/guard.mjs", import.meta.url)))
	)
		throw Error("guard");
	await run(process.execPath, [file, "staged"], {
		cwd: parse(folder).root,
		timeout: 30000,
		windowsHide: true,
		env: {
			PATH: process.env.PATH,
			SystemRoot: process.env.SystemRoot,
			GIT_CONFIG_NOSYSTEM: "1",
			GIT_CONFIG_GLOBAL: windows ? "NUL" : "/dev/null",
			GIT_NO_LAZY_FETCH: "1",
			GIT_TERMINAL_PROMPT: "0",
		},
	});
}

export class Deliveries {
	readonly trees: TaskTrees;
	readonly ledger: Ledger;
	readonly repo: string;
	readonly receipts: string;
	constructor(ledger: Ledger, repo: string, dir: string) {
		this.ledger = ledger;
		this.trees = new TaskTrees(ledger.db);
		this.repo = repo;
		this.receipts = join(dir, "merged-pr");
	}
	async prepare(task: Task) {
		if (!task.delivery) return this.repo;
		this.ledger.verifyProject(task);
		const tree = await this.trees.prepare(taskTreeId(task.id), this.repo, "refs/heads/main");
		this.ledger.verifyProject(task);
		if (task.delivery.automation && tree.base !== task.delivery.automation.base) throw Error("base changed");
		if (task.delivery.branch && task.delivery.branch !== tree.branch) throw Error("branch");
		if (!task.delivery.branch)
			this.ledger.updateDelivery(
				task,
				{ branch: tree.branch, base: tree.base },
				"独立工作树 · " + tree.branch + " · main " + tree.base.slice(0, 10),
			);
		this.ledger.executing(task, tree.folder);
		return tree.folder;
	}
	async submit(task: Task, folder: string) {
		const job = this.ledger.executing(task, folder).delivery?.automation;
		if (job && !task.delivery?.pendingTree) {
			const state = await this.trees.inspect(taskTreeId(task.id));
			if (state.changes?.some((row) => row.slice(3).startsWith("plugins/roamblocks-home/")))
				await stamp(this.ledger, task, folder, job.base);
		}
		const current = this.ledger.executing(task, folder);
		const d = current.delivery;
		if (!d) return;
		const state = await this.trees.inspect(taskTreeId(task.id));
		const prior = d.head ?? state.base;
		let expected = state.head;
		const paths = (state.changes ?? []).map((row) => row.slice(3));
		const message = "feat(task): 交付 " + d.issues.map((i) => "#" + i).join(" ") + " 第 " + task.round + " 轮改动";
		const trailer = "Powered-by: Alma <https://alma.now>";
		if (state.head !== prior) {
			// Restart after commit but before updating the task book.
			if (
				state.dirty ||
				!d.pendingTree ||
				(await git(folder, "show", "-s", "--format=%P %T %s", "HEAD")).trim() !==
					prior + " " + d.pendingTree + " " + message
			)
				throw Error("unexpected head");
		} else if (paths.length) {
			for (const path of paths) {
				const hash = current.writes?.[path];
				if (
					!hash ||
					!(await lstat(join(folder, path))).isFile() ||
					createHash("sha256")
						.update(await readFile(join(folder, path)))
						.digest("hex") !== hash
				)
					throw Error("foreign change");
			}
			await git(folder, "add", "--", ...paths);
			await git(folder, "diff", "--cached", "--check");
			const tree = (await git(folder, "write-tree")).trim();
			// Compare immutable staged blobs with the worker receipts. A concurrent edit during git add must not slip in.
			const staged = (
				await git(folder, "diff-tree", "-r", "--no-renames", "--no-commit-id", "--name-only", "-z", prior, tree)
			)
				.split("\0")
				.filter(Boolean);
			if (staged.length !== paths.length || staged.some((p) => !paths.includes(p)))
				throw Error("unexpected staged paths");
			for (const path of staged) {
				const entry = await git(folder, "ls-tree", "-z", tree, "--", path);
				const priorMode = (await git(folder, "ls-tree", "-z", prior, "--", path)).slice(0, 6) || "100644";
				if (
					entry.slice(0, 6) !== priorMode ||
					!/^100(?:644|755) blob /.test(entry) ||
					createHash("sha256")
						.update(await git(folder, "cat-file", "blob", tree + ":" + path))
						.digest("hex") !== current.writes?.[path]
				)
					throw Error("staged content changed");
			}
			await guard(folder);
			const ready = await this.trees.inspect(taskTreeId(task.id));
			if (ready.head !== prior || ready.branch !== d.branch || (await git(folder, "write-tree")).trim() !== tree)
				throw Error("checkout changed");
			this.ledger.updateDelivery(task, { pendingTree: tree }, "暂存差异与提交门禁通过");
			// Advance only our reserved ref, even if somebody switches HEAD during this operation.
			const commit = (
				await git(folder, ...actor, "commit-tree", tree, "-p", prior, "-m", message, "-m", trailer)
			).trim();
			if (!oid.test(commit)) throw Error("commit");
			expected = commit;
			await git(folder, "update-ref", "--no-deref", "refs/heads/" + state.branch, commit, prior);
		}
		const result = await this.trees.inspect(taskTreeId(task.id));
		if (
			!result.head ||
			result.head !== expected ||
			result.dirty ||
			result.head === state.base ||
			result.branch !== d.branch
		)
			throw Error("no clean commit");
		this.ledger.updateDelivery(
			task,
			{ head: result.head, pendingTree: undefined },
			"任务分支已提交 · " + result.head.slice(0, 10) + " · 等待 PR",
		);
	}
	receipt(task: Task) {
		return join(this.receipts, task.id + ".json");
	}
	canCheck(task: Task) {
		return (
			task.state === "closed" && task.delivery?.head && !task.delivery.released && existsSync(this.receipt(task))
		);
	}
	async reconcile(task: Task, beforeRemove?: () => Promise<void>) {
		if (!this.canCheck(task) || (task.delivery?.room && (task.delivery.room.phase !== "archived" || !beforeRemove)))
			return;
		const d = task.delivery!;
		try {
			this.ledger.verifyProject(task);
			const file = this.receipt(task);
			const stat = await lstat(file);
			if (!stat.isFile() || stat.size > 65536) throw Error("receipt");
			const pr = JSON.parse(await readFile(file, "utf8"));
			const tree = this.trees.get(taskTreeId(task.id));
			if (
				!tree ||
				tree.repo !== this.repo ||
				tree.branch !== d.branch ||
				!d.head ||
				!oid.test(d.head) ||
				!Number.isSafeInteger(pr.number) ||
				pr.number <= 0 ||
				pr.url !== "https://github.com/lmy414/RoamBlocks/pull/" + pr.number ||
				pr.state !== "MERGED" ||
				pr.baseRefName !== "main" ||
				pr.headRefName !== tree.branch ||
				pr.headRefOid !== d.head ||
				!d.issues.every((i) =>
					pr.closingIssuesReferences.some(
						(v: { url: string }) => v.url === "https://github.com/lmy414/RoamBlocks/issues/" + i,
					),
				) ||
				!oid.test(pr.mergeCommit?.oid) ||
				(d.merged && (d.merged !== pr.mergeCommit.oid || d.pr !== pr.number))
			)
				throw Error("proof");
			const merged = String(pr.mergeCommit.oid);
			await git(this.repo, "merge-base", "--is-ancestor", merged, "refs/remotes/origin/main");
			await git(this.repo, "merge-base", "--is-ancestor", d.head, merged);
			if (!d.merged)
				this.ledger.updateDelivery(
					task,
					{ pr: pr.number, merged, hold: undefined },
					"已核验合并 · PR #" + pr.number,
				);
			await this.trees.release(taskTreeId(task.id), d.head, beforeRemove);
			this.ledger.updateDelivery(task, { released: true, hold: undefined }, "工作树已回收 · 保留分支和执行记录");
		} catch {
			const status = this.ledger.read().tasks.find((t) => t.id === task.id)?.delivery;
			const hold = status?.merged ? "清理受阻，已保留现场" : "合并凭据未通过，保留工作树";
			if (hold !== status?.hold) this.ledger.updateDelivery(task, { hold }, hold);
		}
	}
}

import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { type TestContext, test } from "node:test";
import { BotTrees, type TreeQuery } from "./bot-trees.ts";
import { Ledger } from "./ledger.ts";
import { projectAction } from "./project.ts";

function fixture(t: TestContext) {
	const dir = mkdtempSync(join(tmpdir(), "rb-bot-trees-"));
	const repo = join(dir, "项目");
	const file = join(dir, "tasks.sqlite");
	mkdirSync(join(repo, "docs"), { recursive: true });
	const path = "docs/test.md";
	writeFileSync(join(repo, path), "start");
	const git = (cwd: string, ...args: string[]) =>
		execFileSync("git", args, {
			cwd,
			encoding: "utf8",
			windowsHide: true,
			env: {
				PATH: process.env.PATH,
				SystemRoot: process.env.SystemRoot,
				GIT_CONFIG_NOSYSTEM: "1",
				GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
			},
		}).trimEnd();
	git(repo, "init", "-q", "-b", "main");
	git(repo, "add", ".");
	git(repo, "-c", "user.email=test@example.invalid", "-c", "user.name=Test", "commit", "-qm", "base");
	writeFileSync(join(repo, path), "uncommitted");
	let ledger = new Ledger(file, "owner", repo);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
	});
	const q: TreeQuery = { op: "ensure", botId: randomUUID(), projectId: randomUUID(), occupied: [] };
	const reopen = () => {
		ledger.db.close();
		ledger = new Ledger(file, "owner", repo);
		return { ledger, trees: new BotTrees(ledger, repo) };
	};
	return { ...reopen(), repo, path, q, git, reopen };
}

test("two Bot sessions share no checkout, reopening preserves identity and uncommitted changes", async (t) => {
	const { q, path, repo, trees, reopen } = fixture(t);
	const a = await trees.manage(q);
	const b = await trees.manage({ ...q, botId: randomUUID() });
	assert.ok(a.move && b.move && a.move !== b.move);
	assert.equal(a.active, "default");
	assert.equal(dirname(a.move), join(repo, ".local", "worktrees"));
	assert.notEqual(a.rows[0].branch, b.rows[0].branch);
	writeFileSync(join(a.move, path), "edited");
	assert.equal(readFileSync(join(repo, path), "utf8"), "uncommitted");
	assert.equal(readFileSync(join(b.move, path), "utf8"), "start");
	const again = await reopen().trees.manage({ ...q, op: "list", current: a.move });
	assert.equal(again.active, "default");
	assert.equal(again.rows.length, 1);
	assert.equal(again.status?.count, 1);
	assert.match(again.status?.changes[0] ?? "", /test.md/);
	assert.equal(again.move, undefined);
});

test("release protects active, occupied and dirty trees, keeps branch, and refuses foreign IDs", async (t) => {
	const { q, repo, trees, git } = fixture(t);
	const own = await trees.manage(q);
	const make = { ...q, op: "create" as const, id: randomUUID(), label: "导航" };
	const tree = await trees.manage(make);
	assert.ok(tree.move && own.move);
	assert.equal(dirname(tree.move), join(repo, ".local", "worktrees"));
	assert.equal((await trees.manage(make)).move, tree.move);
	await assert.rejects(trees.manage({ ...make, id: randomUUID() }));
	await assert.rejects(trees.manage({ ...make, botId: randomUUID(), op: "use" }));
	await assert.rejects(trees.manage({ ...make, projectId: randomUUID(), op: "use" }));
	const release = { ...make, op: "release" as const, current: own.move };
	assert.ok((await trees.manage({ ...release, current: tree.move })).problem);
	assert.ok((await trees.manage({ ...release, occupied: [join(tree.move, "docs")] })).problem);
	const dirty = join(tree.move, "new.md");
	writeFileSync(dirty, "keep");
	assert.ok((await trees.manage(release)).problem);
	assert.ok(existsSync(dirty));
	rmSync(dirty);
	assert.equal((await trees.manage(release)).rows.length, 1);
	assert.ok(!existsSync(tree.move));
	assert.ok(git(repo, "branch", "--list", tree.rows[1].branch));
});

test("a task and its revision stay on the original checkout after switch and restart", async (t) => {
	const { q, ledger, trees, repo, path, reopen, git } = fixture(t);
	const id = randomUUID();
	const chosen = await trees.manage({ ...q, op: "create", label: "验证", id });
	const other = await trees.manage(q);
	assert.ok(chosen.move && other.move);
	const target = { id: q.projectId, name: "项目", bot: { id: q.botId, name: "甲" } };
	const request = { kind: "assign" as const, text: "update", request: randomUUID(), write: true, target, treeId: id };
	await assert.rejects(trees.bind({ ...request, target: { ...target, bot: { id: randomUUID(), name: "乙" } } }));
	const order = await trees.bind(request);
	ledger.accept("owner", ledger.root, order);
	ledger.accept("owner", ledger.root, order);
	assert.equal(ledger.view().tasks.length, 1);
	const job = ledger.claim();
	assert.ok(job);
	const root = await trees.directory(job);
	assert.equal(root, chosen.move);
	const change = { path, before: "start", after: "done" };
	for (const wrong of [repo, other.move]) assert.throws(() => projectAction(ledger, job, wrong, "change", change));
	git(root, "switch", "--detach", "-q");
	assert.throws(() => projectAction(ledger, job, root, "change", change));
	git(root, "switch", "-q", job.checkout!.branch);
	projectAction(ledger, job, root, "change", change);
	ledger.settle(job, { text: "review", failed: false, submission: "r1" });
	ledger.flush();
	writeFileSync(join(root, path), "start");
	const next = reopen();
	assert.ok((await next.trees.manage({ ...q, op: "release", id, current: other.move })).problem);
	next.ledger.accept("owner", next.ledger.root, {
		kind: "revise",
		task: job.id,
		round: 1,
		target,
		text: "again",
		request: randomUUID(),
	});
	const revised = next.ledger.claim();
	assert.ok(revised);
	assert.equal(await next.trees.directory(revised), root);
	assert.equal(revised.worker, job.worker);
	assert.equal(readFileSync(join(repo, path), "utf8"), "uncommitted");
	renameSync(root, root + "-moved");
	mkdirSync(root);
	assert.throws(() => next.ledger.executing(revised, root));
	await assert.rejects(next.trees.directory(revised));
});

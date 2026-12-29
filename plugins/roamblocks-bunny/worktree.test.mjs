import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	renameSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { TaskTrees } from "./worktree.ts";

function git(cwd, ...args) {
	return execFileSync("git", args, {
		cwd,
		encoding: "utf8",
		shell: false,
		env: {
			PATH: process.env.PATH,
			SystemRoot: process.env.SystemRoot,
			GIT_CONFIG_NOSYSTEM: "1",
			GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
			GIT_TERMINAL_PROMPT: "0",
		},
	}).trimEnd();
}

function fixture(t) {
	const temp = mkdtempSync(join(import.meta.dirname, "task tree "));
	const repo = join(temp, "仓库 & test");
	const file = join(temp, "tasks.sqlite");
	let db;
	t.after(() => {
		db?.close();
		rmSync(temp, { recursive: true, maxRetries: 3 });
	});
	mkdirSync(repo);
	git(repo, "init", "-q", "-b", "main");
	git(repo, "config", "user.name", "Test");
	git(repo, "config", "user.email", "test@example.invalid");
	writeFileSync(join(repo, "note.txt"), "base\n");
	writeFileSync(join(repo, ".gitignore"), "*.cache\n");
	git(repo, "add", ".");
	git(repo, "commit", "-qm", "fixture");
	function reopen() {
		db?.close();
		db = new DatabaseSync(file);
		return new TaskTrees(db);
	}
	return { temp, repo, reopen, trees: reopen(), sql: (query, ...args) => db.prepare(query).run(...args) };
}

function read(folder) {
	return readFileSync(join(folder, "note.txt"), "utf8");
}

test("并行任务各自基于 HEAD，重启复用，保留主仓库暂存、未暂存和未跟踪文件", async (t) => {
	const { trees, repo, reopen } = fixture(t);
	const base = git(repo, "rev-parse", "HEAD");
	writeFileSync(join(repo, "note.txt"), "staged\n");
	git(repo, "add", "note.txt");
	writeFileSync(join(repo, "note.txt"), "unstaged\n");
	writeFileSync(join(repo, "local.txt"), "local");
	const before = git(repo, "status", "--porcelain");
	const index = readFileSync(join(repo, ".git", "index"));
	const id = "../../other & --force";
	const [a, b, again] = await Promise.all([
		trees.prepare(id, repo),
		trees.prepare("b", repo),
		trees.prepare(id, repo),
	]);
	assert.deepEqual(a, again);
	assert.deepEqual(trees.get(id), a);
	assert.equal(a.base, base);
	assert.equal(b.base, base);
	assert.notEqual(a.branch, b.branch);
	assert.notEqual(a.folder, b.folder);
	assert.equal(read(a.folder), "base\n");
	writeFileSync(join(a.folder, "note.txt"), "task a\n");
	assert.equal(read(b.folder), "base\n");
	const resumed = reopen();
	assert.deepEqual(await resumed.prepare(id, repo), a);
	assert.equal(resumed.list().length, 2);
	assert.deepEqual((await resumed.inspect(id)).changes, [" M note.txt"]);
	await assert.rejects(resumed.release(id));
	git(a.folder, "add", "note.txt");
	await assert.rejects(resumed.release(id));
	git(a.folder, "commit", "-qm", "task a");
	const state = await resumed.inspect(id);
	assert.equal(state.ahead, 1);
	assert.equal(state.dirty, false);
	assert.equal((await resumed.release(id)).status, "released");
	assert.equal(git(repo, "rev-parse", a.branch), state.head);
	assert.equal(existsSync(a.folder), false);
	assert.equal(read(b.folder), "base\n");
	assert.equal((await resumed.release(id)).status, "released");
	await resumed.release("b");
	assert.equal(git(repo, "rev-parse", "HEAD"), base);
	assert.deepEqual(readFileSync(join(repo, ".git", "index")), index);
	assert.equal(git(repo, "status", "--porcelain"), before);
	assert.equal(read(repo), "unstaged\n");
	assert.equal(readFileSync(join(repo, "local.txt"), "utf8"), "local");
	await assert.rejects(resumed.prepare(id, repo));
});

test("清理拒绝忽略文件、未跟踪文件、空目录和隐藏索引修改", async (t) => {
	const { trees, repo } = fixture(t);
	const { folder } = await trees.prepare("a", repo);
	for (const name of ["not tracked.txt", "data.cache"]) {
		const file = join(folder, name);
		writeFileSync(file, "kept");
		assert.equal((await trees.inspect("a")).dirty, true);
		await assert.rejects(trees.release("a"));
		assert.equal(readFileSync(file, "utf8"), "kept");
		rmSync(file);
	}
	mkdirSync(join(folder, "empty"));
	await assert.rejects(trees.release("a"));
	rmSync(join(folder, "empty"), { recursive: true });
	git(folder, "update-index", "--assume-unchanged", "note.txt");
	writeFileSync(join(folder, "note.txt"), "hidden");
	await assert.rejects(trees.release("a"));
	assert.equal(read(folder), "hidden");
});

test("拒绝未登记任务、外部仓库、篡改路径和工作树替换", async (t) => {
	const { trees, temp, repo, sql } = fixture(t);
	const other = join(temp, "other");
	git(repo, "worktree", "add", "-q", "-b", "other", other);
	const { folder } = await trees.prepare("a", repo);
	await assert.rejects(trees.release("other"));
	await assert.rejects(trees.prepare("a", other));
	await assert.rejects(trees.prepare("b", join(repo, ".git")));
	sql("UPDATE bunny_worktrees SET folder = ? WHERE id = 'a'", other);
	await assert.rejects(trees.release("a"));
	sql("UPDATE bunny_worktrees SET folder = ? WHERE id = 'a'", folder);
	const moved = join(temp, "moved");
	renameSync(folder, moved);
	mkdirSync(folder);
	writeFileSync(join(folder, ".git"), readFileSync(join(moved, ".git")));
	writeFileSync(join(folder, "note.txt"), read(moved));
	writeFileSync(join(folder, ".gitignore"), "*.cache\n");
	await assert.rejects(trees.prepare("a", repo));
	await assert.rejects(trees.release("a"));
	rmSync(folder, { recursive: true });
	symlinkSync(other, folder, "junction");
	await assert.rejects(trees.inspect("a"));
	await assert.rejects(trees.release("a"));
	assert.equal(read(other), "base\n");
	assert.equal(read(moved), "base\n");
});

test("禁用仓库 hooks，拒绝外部过滤器及分支切换", async (t) => {
	const { trees, repo } = fixture(t);
	const hooks = join(repo, ".git", "hooks");
	for (const hook of ["post-checkout", "reference-transaction"]) {
		writeFileSync(join(hooks, hook), "#!/bin/sh\nexit 1\n", { mode: 0o755 });
	}
	git(repo, "config", "filter.test.smudge", "exit 1");
	await assert.rejects(trees.prepare("a", repo));
	assert.equal(trees.get("a"), undefined);
	git(repo, "config", "--remove-section", "filter.test");
	await trees.prepare("a", repo);
	await trees.release("a");
	const b = await trees.prepare("b", repo);
	git(b.folder, "-c", "core.hooksPath=disabled", "switch", "-q", "--detach");
	await assert.rejects(trees.inspect("b"));
	await assert.rejects(trees.release("b"));
	git(b.folder, "-c", "core.hooksPath=disabled", "switch", "-q", b.branch);
	rmSync(join(b.folder, ".git"));
	writeFileSync(join(b.folder, ".git"), "gitdir: unexpected\n");
	await assert.rejects(trees.release("b"));
	assert.equal(read(b.folder), "base\n");
});

test("创建或释放后登记中断，重启核验并恢复", async (t) => {
	const { trees, repo, reopen, sql } = fixture(t);
	const a = await trees.prepare("a", repo);
	sql("UPDATE bunny_worktrees SET status = 'creating'");
	assert.deepEqual(await reopen().prepare("a", repo), a);
	await reopen().release("a");
	sql("UPDATE bunny_worktrees SET status = 'releasing'");
	assert.equal((await reopen().release("a")).status, "released");
	assert.equal(git(repo, "rev-parse", a.branch), a.base);
});

test("仅分支已创建时重启续建，拒绝被占用的路径和无 HEAD 仓库", async (t) => {
	const { trees, temp, repo, reopen, sql } = fixture(t);
	const empty = join(temp, "empty");
	mkdirSync(empty);
	git(empty, "init", "-q");
	await assert.rejects(trees.prepare("missing", empty));
	assert.equal(trees.get("missing"), undefined);
	const a = await trees.prepare("a", repo);
	await trees.release("a");
	sql("UPDATE bunny_worktrees SET status = 'creating', identity = NULL");
	mkdirSync(a.folder);
	await assert.rejects(reopen().prepare("a", repo));
	assert.equal(existsSync(a.folder), true);
	rmSync(a.folder, { recursive: true });
	const resumed = await reopen().prepare("a", repo);
	assert.equal(resumed.branch, a.branch);
	assert.equal(resumed.base, a.base);
	assert.equal(read(resumed.folder), "base\n");
});

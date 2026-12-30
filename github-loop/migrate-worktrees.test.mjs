import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
	existsSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	readlinkSync,
	realpathSync,
	renameSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { basename, dirname, join } from "node:path";
import test from "node:test";

const script = join(import.meta.dirname, "../scripts/migrate-worktrees.mjs");
const confirmations = ["--owned", "--idle", "--unbound"];
const env = {
	PATH: process.env.PATH,
	SystemRoot: process.env.SystemRoot,
	GIT_CONFIG_NOSYSTEM: "1",
	GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
	GIT_TERMINAL_PROMPT: "0",
};

function git(cwd, ...args) {
	return execFileSync("git", args, { cwd, encoding: "utf8", env, windowsHide: true }).trimEnd();
}

function run(repo, name, ...args) {
	const result = spawnSync(process.execPath, [script, name, ...args], {
		cwd: repo, env, encoding: "utf8", windowsHide: true,
	});
	assert.equal(result.error, undefined);
	const report = JSON.parse(result.stdout || result.stderr);
	assert.equal(result.status, report.status === "blocked" ? 1 : 0);
	return report;
}

function expect(result, status, reason = undefined) {
	assert.equal(result.status, status, JSON.stringify(result));
	if (reason) assert.match(result.reason, reason);
	return result;
}

function fixture(t) {
	const local = join(import.meta.dirname, "..", ".local");
	mkdirSync(local, { recursive: true });
	assert(lstatSync(local).isDirectory());
	const root = mkdtempSync(join(realpathSync.native(local), "migration-"));
	t.after(() => rmSync(root, { recursive: true, maxRetries: 3 }));
	const repo = join(root, "示例 & repo");
	const name = "示例 & old";
	const from = join(root, name);
	const pool = join(repo, ".local", "worktrees");
	const to = join(pool, name);
	mkdirSync(repo);
	git(repo, "init", "-q", "-b", "main");
	git(repo, "config", "user.name", "Fixture");
	git(repo, "config", "user.email", "fixture@example.invalid");
	writeFileSync(join(repo, "note.txt"), "base\n");
	writeFileSync(join(repo, ".gitignore"), ".local/\n*.cache\nnode_modules/\n");
	git(repo, "add", ".");
	git(repo, "commit", "-qm", "fixture");
	git(repo, "worktree", "add", "-q", "-b", "topic/demo", from);
	const admin = git(from, "rev-parse", "--absolute-git-dir");
	const cli = (...args) => run(repo, name, ...args);
	const preview = (...args) => expect(cli(...args), "preview").proof;
	const apply = (proof, ...args) => cli("--apply", proof, ...confirmations, ...args);
	return { root, repo, name, from, to, pool, admin, cli, preview, apply };
}

test("默认只读，逐项确认，迁移和回退可重复，原分支继续使用", (t) => {
	const { repo, from, to, cli, preview, apply } = fixture(t);
	const index = join(repo, ".git", "index");
	const before = readFileSync(index);
	const plan = expect(cli(), "preview");
	assert.equal(plan.branch, "topic/demo");
	assert.equal(plan.head, git(from, "rev-parse", "HEAD"));
	assert.equal(plan.from, from);
	assert.equal(plan.to, to);
	assert.equal(preview(), plan.proof);
	for (const omit of confirmations) {
		expect(cli("--apply", plan.proof, ...confirmations.filter((s) => s !== omit)), "blocked", /归属/);
	}
	expect(apply("wrong"), "blocked", /摘要/);
	expect(cli("--rollback"), "blocked", /记录/);
	assert(!existsSync(join(repo, ".local")));
	expect(apply(plan.proof), "moved");
	expect(apply(plan.proof), "already");
	assert(!existsSync(from));
	assert.equal(git(to, "branch", "--show-current"), "topic/demo");
	assert.equal(git(to, "status", "--porcelain"), "");
	writeFileSync(join(to, "note.txt"), "continued\n");
	expect(cli("--rollback"), "blocked", /改动/);
	git(to, "commit", "-qam", "continued");
	const reverse = preview("--rollback");
	expect(apply(plan.proof, "--rollback"), "blocked", /摘要/);
	expect(apply(reverse, "--rollback"), "moved");
	expect(apply(reverse, "--rollback"), "already");
	assert.equal(readFileSync(join(from, "note.txt"), "utf8"), "continued\n");
	assert.equal(git(from, "status", "--porcelain"), "");
	assert.deepEqual(readFileSync(index), before);
});

test("忽略的固定依赖联接单独确认，两次搬迁都保留目标和联接", (t) => {
	const { root, from, to, cli, apply, preview } = fixture(t);
	const target = join(root, "node_modules");
	const link = join("plugins", "demo", "node_modules");
	mkdirSync(target);
	writeFileSync(join(target, "sentinel"), "private");
	mkdirSync(dirname(join(from, link)), { recursive: true });
	symlinkSync(target, join(from, link), "junction");
	const plan = expect(cli(), "preview");
	assert.equal(plan.links[0].target, target);
	expect(apply(plan.proof), "blocked", /依赖/);
	expect(apply(plan.proof, "--dependencies"), "moved");
	assert.equal(readlinkSync(join(to, link)), target);
	expect(apply(preview("--rollback"), "--rollback", "--dependencies"), "moved");
	assert.equal(readlinkSync(join(from, link)), target);
	assert.equal(readFileSync(join(target, "sentinel"), "utf8"), "private");
});

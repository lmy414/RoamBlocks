// #176 · b8fed24 .github/workflows/ci.yml and github-loop/checks.mjs.
// Exercise real Git trees, including modes that Windows cannot check out.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { ciDocsOnly } from "../scripts/ci-docs.mjs";
import { docsOnly } from "./checks.mjs";

function repo(t) {
	const cwd = mkdtempSync(join(tmpdir(), "docs-ci-"));
	t.after(() => rmSync(cwd, { recursive: true, force: true }));
	const run = (args, input) => execFileSync("git", args, {
		cwd, input, stdio: "pipe", encoding: "utf8", windowsHide: true,
		env: {
			PATH: process.env.PATH, SystemRoot: process.env.SystemRoot,
			GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
			GIT_AUTHOR_NAME: "Test", GIT_COMMITTER_NAME: "Test",
			GIT_AUTHOR_EMAIL: "test@example.invalid", GIT_COMMITTER_EMAIL: "test@example.invalid",
		},
	});
	const git = (...args) => run(args);
	git("init", "-q", "--template=", "-b", "main");
	git("config", "diff.renames", "true");
	git("config", "diff.ignoreSubmodules", "all");
	function commit(parents, changes) {
		git("read-tree", parents[0] ?? "--empty");
		for (const [path, content, mode = "100644"] of changes) {
			if (content === null) git("update-index", "--force-remove", "--", path);
			else {
				const oid = mode === "160000" ? content : run(["hash-object", "-w", "--stdin"], content).trim();
				git("update-index", "--add", "--cacheinfo", mode, oid, path);
			}
		}
		const tree = git("write-tree").trim();
		const sha = git("commit-tree", tree, ...parents.flatMap((p) => ["-p", p]), "-m", "fixture").trim();
		git("update-ref", "HEAD", sha);
		return sha;
	}
	const base = commit([], [["README.md", "old"], ["docs/old.md", "old"], ["scripts/run.mjs", "code"]]);
	return { git, commit, base };
}

const push = (before, after) => ({ ref: "refs/heads/main", before, after });
const pull = (base, head) => ({ pull_request: { base: { sha: base }, head: { sha: head } } });

test("#176: push compares the whole range, including prose moves, deletions and illustrations", async (t) => {
	const { git, base, commit } = repo(t);
	const first = commit([base], [
		["AGENTS.md", "a"], ["CONTRIBUTING.md", "b"], ["TASKS.md", "c"], ["README.md", "new"],
		["docs/决策记录.md", "old"], ["docs/old.md", null], ["postmortem/001.md", "note"],
		["apps/desktop/docs/01.md", "guide"], ["apps/desktop/README.md", "guide"],
		["docs/images/desktop/issue-1.png", "image"],
	]);
	assert.equal(await ciDocsOnly(git, "push", push(base, first), first), true);
	const mixed = commit([first], [["scripts/run.mjs", null], ["docs/moved.md", "code"]]);
	const last = commit([mixed], [["TASKS.md", "latest"]]);
	assert.equal(await ciDocsOnly(git, "push", push(base, last), last), false);
	assert.equal(await ciDocsOnly(git, "push", push(mixed, last), last), true);
	assert.equal(await ciDocsOnly(git, "push", push(base, mixed), last), false);
	assert.equal(await ciDocsOnly(git, "push", push("0".repeat(40), last), last), false);
	assert.equal(await ciDocsOnly(git, "push", push("f".repeat(40), last), last), false);
});

test("#176: PR uses the common ancestor and the actual two-parent merge tree", async (t) => {
	const { git, base, commit } = repo(t);
	const main = commit([base], [["scripts/run.mjs", "new code"]]);
	const head = commit([base], [["docs/guide.md", "new"]]);
	const merge = commit([main, head], [["docs/guide.md", "new"]]);
	assert.equal(await ciDocsOnly(git, "pull_request", pull(main, head), merge), true);
	assert.equal(await ciDocsOnly(git, "pull_request", pull(base, head), merge), false);
	const changed = commit([main, head], [["docs/guide.md", "new"], ["scripts/run.mjs", null]]);
	assert.equal(await ciDocsOnly(git, "pull_request", pull(main, head), changed), false);
	const mixed = commit([head], [["scripts/run.mjs", "new code"]]);
	const sameCode = commit([main, mixed], [["docs/guide.md", "new"]]);
	assert.equal(await ciDocsOnly(git, "pull_request", pull(main, mixed), sameCode), false);
});

test("#176: workflow, runtime and fixture paths and special file modes require full checks", async () => {
	const base = "a".repeat(40), head = "b".repeat(40), zero = "0".repeat(40);
	for (const [path, mode = "100644"] of [
		[".github/workflows/ci.yml"], [".github/pull_request_template.md"],
		["github-loop/RUNBOOK.md"], ["design/mio-ui/DESIGN.md"],
		["plugins/roamblocks-home/README.md"], ["docs/fixtures/sample.md"],
		["docs/images/a.svg"], ["apps/desktop/assets/avatar.jpg"],
		["docs/exec.md", "100755"], ["docs/link.md", "120000"], ["docs/module.md", "160000"],
	]) {
		for (const raw of [
			`:000000 ${mode} ${zero} ${head} A\0${path}\0`,
			`:${mode} 000000 ${base} ${zero} D\0${path}\0`,
		]) {
			assert.equal(await docsOnly((op) => op === "merge-base" ? base : raw, base, head), false, path);
		}
	}
	const chmod = `:100644 100755 ${base} ${base} M\0README.md\0`;
	assert.equal(await docsOnly((op) => op === "merge-base" ? base : chmod, base, head), false);
});

test("#176: truncated or malformed diffs and ambiguous ancestry cannot exempt tests", async () => {
	const base = "a".repeat(40), head = "b".repeat(40);
	const entry = `:100644 100644 ${base} ${head} M\0docs/guide.md\0`;
	for (const raw of ["", entry.slice(0, -1), entry + "bad", entry.replace(" M\0", " R100\0"),
		entry.replace("guide.md", "line\nbreak.md"), entry.replace(head, "abc")]) {
		assert.equal(await docsOnly((op) => op === "merge-base" ? base : raw, base, head), false);
	}
	assert.equal(await docsOnly(() => { throw Error(); }, base, head), false);
	assert.equal(await docsOnly(() => `${base}\n${head}`, base, head), false);
});

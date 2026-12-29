import assert from "node:assert/strict";
import childProcess, { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import test from "node:test";
import { checkCandidate, completedBrowser } from "./checks.mjs";

// A real, disposable Git worktree with tiny stand-ins for the compilers,
// Node suite and browser. None of the installed Pi or browser code runs here.
const guard = `
import assert from 'node:assert/strict';
import { existsSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
const git = (...args) => execFileSync('git', args, {encoding:'utf8'});
assert.equal(process.argv[2], 'all');
assert(git('ls-files').includes('dist/tracked'));
assert.equal(git('remote'), '');
for (const key of ['GH_TOKEN','GITHUB_TOKEN','GIT_AUTHOR_NAME','GIT_ALTERNATE_OBJECT_DIRECTORIES','RB_TEST_BOT','GH_CONFIG_DIR','NODE_OPTIONS']) assert(!process.env[key]);
for (const path of ['dist/private','.local/pi-roam/private','.local/private','.git/objects/info/alternates']) assert(!existsSync(path));
for (const name of ['ui','lead','shell','bunny']) assert(existsSync('.local/pi-roam/plugins/roamblocks-' + name));
writeFileSync('steps', 'guard\\n');
`;
const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=";
const browser = `
from pathlib import Path
import base64, os, sys
assert sys.flags.isolated and sys.flags.utf8_mode
assert not os.getenv('GH_TOKEN') and not os.getenv('GITHUB_TOKEN')
assert len(set(os.environ[key] for key in ['HOME','APPDATA','LOCALAPPDATA','TEMP'])) == 4
assert Path('steps').read_text().splitlines() == ['guard', '-p coordinator', 'check --error-on-warnings .', '-p plugins/roamblocks-home', 'check --error-on-warnings .']
assert len(list(Path('.').glob('ran-*'))) == 7
mode = os.environ.get('RB_TEST_BOT', 'default')
assert mode in ('default', 'chat')
if mode == 'chat':
    assert Path('.local/update-default').is_dir()
out = Path('.local/update-' + mode)
out.mkdir()
(out / 'chat-1536.png').write_bytes(base64.b64decode('${png}') if mode == 'chat' else b'stale')
print('browser checks completed:', mode)
`;

function fixture(t, { gate = guard, script = browser, note = "ok\n" } = {}) {
	const base = mkdtempSync(join(tmpdir(), "check-fixture-"));
	t.after(() => rmSync(base, { recursive: true, force: true, maxRetries: 2 }));
	const repo = join(base, "repo"),
		folder = join(base, "tree");
	const put = (path, text) => {
		mkdirSync(dirname(path), { recursive: true });
		writeFileSync(path, text);
	};
	const git = (...args) =>
		execFileSync("git", args, {
			cwd: repo,
			encoding: "utf8",
			windowsHide: true,
			env: {
				PATH: process.env.PATH,
				SystemRoot: process.env.SystemRoot,
				GIT_CONFIG_NOSYSTEM: "1",
				GIT_CONFIG_GLOBAL: process.platform === "win32" ? "NUL" : "/dev/null",
			},
		}).trim();
	const commit = () =>
		git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "fixture", "--allow-empty");
	put(join(repo, ".gitignore"), "dist/\n.local/\nnode_modules/\n");
	put(join(repo, "dist/tracked"), "ok\n");
	put(join(repo, "scripts/guard.mjs"), gate);
	put(join(repo, "scripts/test-home-update.py"), script);
	const tests = [
		"coordinator/example.test.ts",
		"plugins/roamblocks-bunny/worktree.test.mjs",
		"plugins/roamblocks-home/register.test.ts",
		"scripts/test-home-contacts.mjs",
		"scripts/isolated-runs.test.mjs",
		"plugins/roamblocks-home/wake.test.ts",
		"github-loop/example.test.mjs",
	];
	for (const [i, name] of tests.entries())
		put(join(repo, name), `import { writeFileSync } from 'node:fs'; writeFileSync('ran-${i}', 'ok');\n`);
	git("init", "-q", "--template=", "-b", "main");
	git("add", "-f", ".");
	commit();
	put(join(repo, "note"), note);
	git("add", "note");
	commit();
	const head = git("rev-parse", "HEAD");
	git("worktree", "add", "-q", "--detach", folder, head);
	put(join(folder, "dist/private"), "must stay in original");
	for (const item of [
		".local/private",
		".local/pi-roam/private",
		".local/node26/node.exe",
		".local/roam/node_modules/runtime",
	])
		put(join(repo, item), "keep");
	for (const name of ["ui", "lead", "shell", "bunny"])
		put(join(repo, `.local/pi-roam/plugins/roamblocks-${name}/plugin`), "keep");
	for (const tool of ["typescript/bin/tsc", "@biomejs/biome/bin/biome"]) {
		put(
			join(repo, "plugins/roamblocks-starter/node_modules", tool),
			`
const fs = require('node:fs');
const path = require('node:path');
fs.appendFileSync(path.join(process.env.HOME, '..', 'src', 'steps'), process.argv.slice(2).join(' ') + '\\n');
`,
		);
	}
	return { repo, folder, head, git };
}

test("only the reviewed tree and named dependencies enter the lab, only the new chat image leaves it", async (t) => {
	const f = fixture(t);
	const spawn = childProcess.spawn;
	let lab;
	t.mock.method(childProcess, "spawn", (file, args, options) => {
		if (args[0] === "scripts/guard.mjs") lab = dirname(options.cwd);
		return spawn(file, args, options);
	});
	for (const key of ["GH_TOKEN", "GITHUB_TOKEN", "GIT_AUTHOR_NAME", "RB_TEST_BOT", "GH_CONFIG_DIR"]) {
		const previous = process.env[key];
		process.env[key] = "example";
		t.after(() => {
			if (previous === undefined) delete process.env[key];
			else process.env[key] = previous;
		});
	}
	const result = await checkCandidate({ ...f, ui: true, command: "invalid" });
	t.after(() => rmSync(result.screenshot, { force: true }));
	assert.equal(result.head, f.head);
	assert.equal(result.checks.at(-1), "复核提交与工作树");
	assert.equal(readFileSync(result.screenshot).toString("base64"), png);
	assert(lab && !existsSync(lab));
	assert.equal(readFileSync(join(f.folder, "dist/private"), "utf8"), "must stay in original");
	assert.equal(readFileSync(join(f.repo, ".local/pi-roam/plugins/roamblocks-ui/plugin"), "utf8"), "keep");
	assert.equal(f.git("-C", f.folder, "status", "--porcelain"), "");
});

test("the default check returns no image and a stale screenshot cannot stand in for a UI run", async (t) => {
	const f = fixture(t, { script: browser.replace("out.mkdir()", "if mode == 'chat': sys.exit(0)\nout.mkdir()") });
	const result = await checkCandidate(f);
	assert.equal(result.screenshot, undefined);
	assert(result.checks.includes("隔离 Pi 构建与浏览器回退"));
	await assert.rejects(checkCandidate({ ...f, ui: true }), /模拟直聊与界面截图失败/);
});

test("an empty browser run with a zero exit code cannot pass the release gate", async (t) => {
	const f = fixture(t, { script: "def exercise(): pass\n" });
	await assert.rejects(checkCandidate(f), { code: "RB_BROWSER_RECEIPT", message: /隔离 Pi 构建与浏览器回退失败/ });
});

test("only the pinned legacy browser scripts can use the complete old scenario receipts", () => {
	const receipts = {
		default: [
			"rejected damaged candidate",
			"Tone controls, mobile drawer, composition and consent passed",
			"rollback and draft recovery passed",
			"isolated upgrade click 0.3.12 errors 0",
			"unacknowledged switch reverted",
		],
		chat: [
			"rejected damaged candidate",
			"chat layout, title bar, views, IME, model picker, attachment and drafts passed",
			"toolbar selector restored on unload",
		],
	};
	for (const [mode, lines] of Object.entries(receipts)) {
		const output = lines.join("\r\n");
		assert.equal(completedBrowser("unknown", mode, output), false);
		for (const blob of ["e282ed6ff8fd4ecec074897a24295d8b9cb809c1", "fdea94dc4a55922fb14d0ca5296939a7d57e629e"]) {
			assert(completedBrowser(blob, mode, output));
			assert.equal(completedBrowser(blob, mode === "chat" ? "default" : "chat", output), false);
			for (let i = 0; i < lines.length; i++)
				assert.equal(completedBrowser(blob, mode, lines.toSpliced(i, 1).join("\n")), false);
		}
	}
});

test("refuses a different commit, dirty source or committed whitespace before scripts can run", async (t) => {
	const f = fixture(t, { note: "bad   \n" });
	await assert.rejects(checkCandidate({ ...f, head: f.git("rev-parse", "HEAD^") }), /核对提交与工作树/);
	await assert.rejects(checkCandidate(f), /git diff --check/);
	writeFileSync(join(f.folder, "untracked"), "keep");
	await assert.rejects(checkCandidate(f), /核对提交与工作树/);
});

test("a failed child reports only its step", async (t) => {
	const f = fixture(t, { gate: "console.error('private output'); process.exit(1);\n" });
	await assert.rejects(checkCandidate(f), { message: "node scripts/guard.mjs all失败，已阻止发布" });
});

test("a timed out script blocks publishing and stops the wait", { timeout: 15_000 }, async (t) => {
	const f = fixture(t, { gate: "setTimeout(() => process.exit(2), 6000);\n" });
	const schedule = globalThis.setTimeout;
	const spawn = childProcess.spawn;
	let runningGuard = false;
	t.mock.method(childProcess, "spawn", (file, args, options) => {
		runningGuard = args[0] === "scripts/guard.mjs";
		return spawn(file, args, options);
	});
	t.mock.method(globalThis, "setTimeout", (fn, delay, ...args) =>
		schedule(fn, runningGuard && delay === 120_000 ? 200 : delay, ...args),
	);
	await assert.rejects(checkCandidate(f), /guard.mjs all超时，已阻止发布/);
});

test("checks the original HEAD again even when it moves to a commit with the same files", async (t) => {
	const f = fixture(t, { note: "ok\n" });
	const replacement = f.git(
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.invalid",
		"commit-tree",
		"HEAD^{tree}",
		"-p",
		"HEAD",
		"-m",
		"other",
	);
	const spawn = childProcess.spawn;
	t.mock.method(childProcess, "spawn", (file, args, options) => {
		if (args.includes("scripts/test-home-update.py"))
			f.git("-C", f.folder, "update-ref", "HEAD", replacement, f.head);
		return spawn(file, args, options);
	});
	await assert.rejects(checkCandidate(f), /复核提交与工作树/);
});

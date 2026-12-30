// Only for independently reviewed commits. This isolates test data and credentials,
// but the reviewed code and shared dependency directories still run as the local user.
import assert from "node:assert/strict";
import childProcess from "node:child_process";
import { randomUUID } from "node:crypto";
import { statSync } from "node:fs";
import { glob, lstat, mkdir, mkdtemp, readdir, readFile, realpath, rm, symlink, writeFile } from "node:fs/promises";
import { basename, delimiter, dirname, isAbsolute, join, relative } from "node:path";

import { worktreeRoot } from "../plugins/roamblocks-bunny/worktree.ts";

const windows = process.platform === "win32";
const devNull = windows ? "NUL" : "/dev/null";
const starter = "plugins/roamblocks-starter/node_modules";
const packages = ["coordinator", "plugins/roamblocks-home"];
const timedOut = Symbol("timeout");
const missingReceipt = Symbol("missing browser receipt");

// Resolve tools in the trusted parent, never by searching the checkout's cwd.
function executable(name) {
	for (const dir of process.env.PATH.split(delimiter)) {
		if (!isAbsolute(dir)) continue;
		const file = join(dir, windows ? `${name}.exe` : name);
		if (statSync(file, { throwIfNoEntry: false })?.isFile()) return file;
	}
	throw Error();
}

async function environment(lab, git, python) {
	// Chrome requires its temporary Playwright profile to be distinct from the default profile.
	const home = join(lab, "home"),
		temp = join(home, "tmp");
	const roaming = join(home, "AppData", "Roaming"),
		local = join(home, "AppData", "Local");
	for (const dir of [temp, roaming, local]) await mkdir(dir, { recursive: true });
	const path = [dirname(process.execPath), dirname(git), dirname(python)];
	const system = {};
	if (windows) {
		const root = process.env.SystemRoot;
		// Pi's test worker runs its fixed queue barrier via Git Bash. Do not fall back to the Windows WSL launcher.
		for (const up of ["..", "../.."]) {
			const tools = join(dirname(git), up, "usr", "bin");
			if (
				statSync(join(tools, "bash.exe"), { throwIfNoEntry: false })?.isFile()
			) {
				path.push(tools);
				break;
			}
		}
		path.push(join(root, "System32"), root);
		system.SystemRoot = system.WINDIR = root;
		system.ComSpec = join(root, "System32", "cmd.exe");
	} else path.push("/usr/bin", "/bin");
	return {
		...system,
		PATH: path.join(delimiter),
		HOME: home,
		USERPROFILE: home,
		APPDATA: roaming,
		LOCALAPPDATA: local,
		TMP: temp,
		TEMP: temp,
		TMPDIR: temp,
		GIT_CONFIG_GLOBAL: devNull,
		GIT_CONFIG_NOSYSTEM: "1",
		GIT_TERMINAL_PROMPT: "0",
		GIT_NO_REPLACE_OBJECTS: "1",
		GIT_NO_LAZY_FETCH: "1",
	};
}

// Use the installed launcher, never the candidate checkout's copy. The caller supplies
// the original cwd, limited environment, stdio and timeout for the reviewed command.
export function testCommand(file, args, timeout) {
	if (!windows) return [file, args];
	return [executable("pythonw"), [
		"-I", "-S", join(import.meta.dirname, "..", "scripts", "test-windows.pyw"),
		"--step", String(timeout), process.execPath, file, ...args,
	]];
}

// Descendants (Pi, the browser, test runners) can keep pipes open after the
// direct child exits. Bound the wait independently of both exit and close.
function run(file, args, cwd, env, timeout = 120_000, capture = false) {
	return new Promise((resolve, reject) => {
		const [program, parameters] = testCommand(file, args, timeout);
		const child = childProcess.spawn(program, parameters, {
			cwd,
			env,
			windowsHide: true,
			detached: !windows,
			stdio: ["ignore", capture ? "pipe" : "ignore", "ignore"],
		});
		const output = [];
		let size = 0;
		const timer = setTimeout(() => {
			reject(timedOut);
			child.stdout?.destroy();
			child.unref();
			if (!child.pid || child.exitCode !== null || child.signalCode !== null) return;
			try {
				if (windows) {
					childProcess.spawnSync(
						join(env.SystemRoot, "System32", "taskkill.exe"),
						["/T", "/F", "/PID", String(child.pid)],
						{
							cwd,
							env,
							windowsHide: true,
							timeout: 3000,
							stdio: "ignore",
						},
					);
				} else process.kill(-child.pid, "SIGKILL");
			} catch {}
			try {
				child.kill("SIGKILL");
			} catch {}
		}, timeout);
		child.stdout?.on("data", (chunk) => {
			size += chunk.length;
			if (size <= 8 * 1024 * 1024) output.push(chunk);
		});
		child.once("error", () => {
			clearTimeout(timer);
			reject(Error());
		});
		child.once("close", (code) => {
			clearTimeout(timer);
			if (windows && code === 124) reject(timedOut);
			else if (code !== 0 || size > 8 * 1024 * 1024) reject(Error());
			else resolve(Buffer.concat(output).toString("utf8").trimEnd());
		});
	});
}

const nodeTests = [
	"coordinator/*.test.ts",
	"plugins/roamblocks-bunny/worktree.test.mjs",
	"plugins/roamblocks-home/*.test.ts",
	"scripts/test-home-contacts.mjs",
	"scripts/isolated-runs.test.mjs",
	"scripts/native.test.mjs",
	"github-loop/*.test.mjs",
];

export async function runNodeTests(root, launch, tests = nodeTests) {
	const timeout = 300_000;
	const concurrency = 3;
	if (!windows) return launch(["--test", `--test-concurrency=${concurrency}`, ...tests], timeout);

	// Node 26's process isolation spawns each file without windowsHide. Launch one hidden
	// process per file and keep the suite's concurrency limit and shared deadline.
	const files = await Array.fromAsync(glob(tests, { cwd: root }));
	assert(files.length > 0, "No test files matched");
	const deadline = Date.now() + timeout;
	for (let i = 0; i < files.length; i += concurrency) {
		const remaining = deadline - Date.now();
		if (remaining <= 0) throw timedOut;
		const results = await Promise.allSettled(
			files.slice(i, i + concurrency).map((file) => launch(["--test", "--test-isolation=none", file], remaining)),
		);
		for (const result of results) if (result.status === "rejected") throw result.reason;
	}
}

async function dependencies(repo, root) {
	async function link(source, target = source) {
		const from = await realpath(join(repo, source));
		assert.equal(basename(from), basename(source));
		assert((await lstat(from)).isDirectory());
		const to = join(root, target);
		await mkdir(dirname(to), { recursive: true });
		await symlink(from, to, "junction");
	}
	for (const path of [starter, ".local/node26", ".local/roam/node_modules"]) await link(path);
	for (const pkg of packages) await link(starter, `${pkg}/node_modules`);
	for (const plugin of ["ui", "lead", "shell", "bunny"]) await link(`.local/pi-roam/plugins/roamblocks-${plugin}`);
}

async function chatImage(local, before) {
	const fresh = (await readdir(local)).filter((name) => /^update-[\w-]+$/.test(name) && !before.includes(name));
	assert.equal(fresh.length, 1);
	const file = join(local, fresh[0], "chat-1536.png");
	assert.equal(relative(file, await realpath(file)), "");
	const info = await lstat(file);
	assert(info.isFile() && info.nlink === 1 && info.size <= 1024 * 1024);
	const bytes = await readFile(file);
	assert.equal(bytes.subarray(0, 16).toString("hex"), "89504e470d0a1a0a0000000d49484452");
	assert.equal(bytes.subarray(-12).toString("hex"), "0000000049454e44ae426082");
	return bytes;
}

// Only the two reviewed pre-migration script blobs can use their original receipts.
// Both print the last line after the rollback assertions, and still have to exit successfully.
export function completedBrowser(blob, mode, output) {
	const lines = output.split(/\r?\n/);
	if (lines.at(-1) === `browser checks completed: ${mode}`) return true;
	if (
		blob !== "e282ed6ff8fd4ecec074897a24295d8b9cb809c1" && // 0.3.11
		blob !== "fdea94dc4a55922fb14d0ca5296939a7d57e629e" // 0.3.10
	)
		return false;
	if (!lines.includes("rejected damaged candidate")) return false;
	if (mode === "chat")
		return (
			lines.includes("chat layout, title bar, views, IME, model picker, attachment and drafts passed") &&
			lines.at(-1) === "toolbar selector restored on unload"
		);
	return (
		mode === "default" &&
		lines.includes("Tone controls, mobile drawer, composition and consent passed") &&
		lines.includes("rollback and draft recovery passed") &&
		lines.some((line) => /^isolated upgrade click \d+\.\d+\.\d+ errors 0$/.test(line)) &&
		lines.at(-1) === "unacknowledged switch reverted"
	);
}

// The caller owns the single synthetic PNG on success. No other output leaves the lab.
export async function checkCandidate({ repo, folder, head, ui = false }) {
	let step = "核对提交与工作树";
	const checks = [];
	let lab, original, image;
	try {
		assert(typeof head === "string" && /^[a-f0-9]{40}(?:[a-f0-9]{24})?$/.test(head));
		assert.equal(typeof ui, "boolean");
		assert.equal(folder, await realpath(folder));
		lab = await mkdtemp(join(await worktreeRoot(repo), "rb-check-"));
		original = await lstat(lab, { bigint: true });
		const root = join(lab, "src");
		await mkdir(root);
		step = "本机 Git 与 Python";
		const git = executable("git");
		const python = executable(windows ? "python" : "python3");
		const env = await environment(lab, git, python);
		step = "核对提交与工作树";
		const source = (...args) =>
			run(
				git,
				[
					"-C",
					folder,
					"--no-optional-locks",
					"-c",
					`core.hooksPath=${devNull}`,
					"-c",
					"core.fsmonitor=false",
					"-c",
					"core.untrackedCache=false",
					...args,
				],
				lab,
				env,
				30_000,
				true,
			);
		async function verify() {
			assert.equal(
				await source("status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none"),
				"",
			);
			const tracked = await source("ls-files", "-v", "-z");
			assert(tracked.length > 0 && tracked.split("\0").every((row) => !row || row.startsWith("H ")));
			const [top, common, sha] = (
				await source("rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir", "HEAD")
			).split(/\r?\n/);
			assert.equal(relative(folder, top), "");
			assert.equal(relative(join(repo, ".git"), common), "");
			assert.equal(sha, head);
		}
		await verify();
		step = "git diff --check";
		const [, parent] = (await source("rev-list", "--parents", "-1", head)).split(" ");
		await source(
			"diff",
			"--check",
			"--no-ext-diff",
			"--no-textconv",
			parent ?? (await source("hash-object", "-t", "tree", "--stdin")),
			head,
			"--",
		);
		checks.push(step);

		// Only these setup commands can read the source object store. No copied Git
		// config, remotes, extra worktree files or permanent alternates. The private
		// index keeps guard's `git ls-files` complete even for ignored tracked files.
		step = "检出已审查的提交";
		const format = head.length === 40 ? "sha1" : "sha256";
		await run(git, ["init", "-q", "--template=", `--object-format=${format}`], root, env);
		const objects = { ...env, GIT_ALTERNATE_OBJECT_DIRECTORIES: join(repo, ".git", "objects") };
		await run(git, ["read-tree", head], root, objects);
		const files = await run(git, ["ls-files", "--stage", "-z"], root, objects, 30_000, true);
		for (const row of files.split("\0").filter(Boolean)) {
			assert(/^100(?:644|755) [a-f0-9]+ 0\t/.test(row));
			assert(!/(?:\t|\/)(?:\.local|node_modules)(?:\/|$)/i.test(row));
		}
		await run(git, ["checkout-index", "--all"], root, objects);
		step = "本机测试依赖";
		await dependencies(repo, root);
		const node = async (name, args, cwd = root, timeout) => {
			step = name;
			await run(process.execPath, args, cwd, env, timeout);
			checks.push(name);
		};
		await node("node scripts/guard.mjs all", ["scripts/guard.mjs", "all"]);
		for (const pkg of packages) {
			await node(`${pkg} TypeScript`, [join(root, starter, "typescript/bin/tsc"), "-p", pkg]);
			await node(
				`${pkg} Biome`,
				[join(root, starter, "@biomejs/biome/bin/biome"), "check", "--error-on-warnings", "."],
				join(root, pkg),
			);
		}
		step = "Node 组合测试";
		await runNodeTests(root, (args, timeout) => run(process.execPath, args, root, env, timeout));
		checks.push(step);
		step = "隔离 Pi 构建与浏览器回退";
		const script = ["-I", "-X", "utf8", "scripts/test-home-update.py"];
		const entry = files.split("\0").find((row) => row.endsWith("\tscripts/test-home-update.py"));
		const blob = entry?.split(" ")[1];
		// A truncated script can still exit successfully after defining only its helpers.
		const browser = async (mode) => {
			const vars = mode === "default" ? env : { ...env, RB_TEST_BOT: mode };
			const output = await run(python, script, root, vars, 360_000, true);
			if (!completedBrowser(blob, mode, output)) throw missingReceipt;
		};
		await browser("default");
		checks.push(step);
		if (ui) {
			step = "模拟直聊与界面截图";
			const local = join(root, ".local");
			const before = await readdir(local);
			await browser("chat");
			image = await chatImage(local, before);
			checks.push(step);
		}
		step = "复核提交与工作树";
		await verify();
		checks.push(step);
	} catch (error) {
		const failure = Error(`${step}${error === timedOut ? "超时" : "失败"}，已阻止发布`);
		if (error === missingReceipt) failure.code = "RB_BROWSER_RECEIPT";
		throw failure;
	} finally {
		if (lab) {
			try {
				const current = await lstat(lab, { bigint: true });
				assert(current.isDirectory() && current.ino && current.ino === original.ino && current.dev === original.dev);
				assert.equal(await realpath(lab), lab);
				await rm(lab, { recursive: true, maxRetries: 3 });
			} catch {
				throw Error("清理隔离测试目录失败，已阻止发布");
			}
		}
	}
	let screenshot;
	if (image) {
		screenshot = join(await worktreeRoot(repo), `rb-chat-${randomUUID()}.png`);
		await writeFile(screenshot, image, { flag: "wx", mode: 0o600 }).catch(() => {
			throw Error("保存模拟界面截图失败，已阻止发布");
		});
	}
	return { head, checks, screenshot };
}

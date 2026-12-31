// Only for independently reviewed commits. This isolates test data and credentials,
// but the reviewed code and shared dependency directories still run as the local user.
import assert from "node:assert/strict";
import childProcess from "node:child_process";
import { randomUUID } from "node:crypto";
import { statSync } from "node:fs";
import { glob, lstat, mkdir, mkdtemp, readdir, readFile, realpath, rm, symlink, writeFile } from "node:fs/promises";
import { basename, delimiter, dirname, isAbsolute, join, relative, resolve, sep } from "node:path";

import { worktreeRoot } from "../plugins/roamblocks-bunny/worktree.ts";

const windows = process.platform === "win32";
const devNull = windows ? "NUL" : "/dev/null";
const starter = "plugins/roamblocks-starter/node_modules";
const packages = ["coordinator", "plugins/roamblocks-home"];
const timedOut = Symbol("timeout");
const missingReceipt = Symbol("missing browser receipt");
const nativeUiRefused = Symbol("native ui screenshot refused");
// Issue #43（commit 73459f8）起 0.3.17 的发布清单不再包含 plugins/roamblocks-home/web.tsx。
// 按受审候选自己的 plugin.json 版本选入口，不信任工作区、安装目录或调用方。
// scripts/test-native.py 与 scripts/native.mjs 的 FOLDERS/IDS：只读取这 5 个 RoamBlocks 旧插件原件。
const nativeFolders = [
	"roamblocks-ui",
	"roamblocks-lead",
	"roamblocks-shell",
	"roamblocks-starter",
	"roamblocks-bunny",
];
const nativeIds = [
	"dev.roamblocks.activity",
	"dev.roamblocks.bunny",
	"dev.roamblocks.composer",
	"dev.roamblocks.conversation",
	"dev.roamblocks.dock",
	"dev.roamblocks.frame",
	"dev.roamblocks.lead",
	"dev.roamblocks.menus",
	"dev.roamblocks.navigation",
	"dev.roamblocks.panels",
	"dev.roamblocks.shell",
	"dev.roamblocks.start",
	"dev.roamblocks.starter",
	"dev.roamblocks.steps",
];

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
function run(file, args, cwd, env, timeout = 120_000, capture = false, wait = timeout) {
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
		}, wait);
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
	// Windows 组沿用 test-windows.pyw 的 900_000 外层预算；单文件仍限 300_000。其他平台不变。
	const timeout = windows ? 900_000 : 300_000;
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
		const limit = Math.min(remaining, 300_000);
		const results = await Promise.allSettled(
			files.slice(i, i + concurrency).map((file) => launch(["--test", "--test-isolation=none", file], limit)),
		);
		for (const result of results) if (result.status === "rejected") throw result.reason;
	}
}

async function dependencies(repo, root, nativePlugins) {
	async function link(source, target) {
		const from = await realpath(source);
		assert.equal(basename(from), basename(source));
		assert((await lstat(from)).isDirectory());
		const to = join(root, target);
		await mkdir(dirname(to), { recursive: true });
		await symlink(from, to, "junction");
	}
	for (const path of [starter, ".local/node26", ".local/roam/node_modules"])
		await link(join(repo, path), path);
	for (const pkg of packages) await link(join(repo, starter), pkg + "/node_modules");
	if (nativePlugins) {
		for (const name of nativeFolders)
			await link(nativePlugins[name], ".local/pi-roam/plugins/" + name);
	} else {
		for (const plugin of ["ui", "lead", "shell", "bunny"])
			await link(
				join(repo, ".local/pi-roam/plugins/roamblocks-" + plugin),
				".local/pi-roam/plugins/roamblocks-" + plugin,
			);
	}
}

const samePath = (a, b) => (windows ? a.toLowerCase() === b.toLowerCase() : a === b);

// The candidate's own plugin.json decides which script validates it: 0.3.17 (Issue #43) ships no web.tsx.
export async function candidateRelease(root) {
	const manifest = JSON.parse(
		await readFile(join(root, "plugins/roamblocks-home/plugin.json"), "utf8"),
	);
	assert.equal(manifest?.name, "dev.roamblocks.home");
	const version = manifest?.version;
	assert(typeof version === "string" && /^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$/.test(version));
	const [major, minor, patch] = version.split(".").map(Number);
	assert([major, minor, patch].every(Number.isSafeInteger));
	return { version, native: major > 0 || minor > 3 || (minor === 3 && patch >= 17) };
}

async function pluginNames(root) {
	const names = [];
	let pages = 0;
	const one = async (dir) => {
		const manifest = join(dir, "plugin.json");
		const info = await lstat(manifest).catch(() => null);
		if (info) {
			assert(info.isFile());
			const name = JSON.parse(await readFile(manifest, "utf8"))?.name;
			assert(typeof name === "string");
			names.push(name);
		}
		const page = await lstat(join(dir, "web.tsx")).catch(() => null);
		if (page) {
			assert(page.isFile());
			pages++;
		}
	};
	await one(root);
	for (const child of (await readdir(root)).sort()) {
		if (child === "node_modules") continue;
		if ((await lstat(join(root, child))).isDirectory()) await one(join(root, child));
	}
	return { names, pages };
}

// native.mjs off points each installed plugin link at a page-less copy and records the original in
// <data>/roamblocks/native.json (Issue #43). Like scripts/release.mjs installedRoots, read that record in this
// trusted parent, accept only known folder names and links that really point at the recorded copy or original,
// and check the original's identity and location. Only the five originals are linked into the lab; no formal
// Pi data or private config enters it.
export async function nativeRoots(repo) {
	const ledger = join(repo, ".local", "pi-roam", "roamblocks", "native.json");
	const info = await lstat(ledger).catch((error) => {
		if (error.code === "ENOENT") return null;
		throw error;
	});
	let folders = {};
	if (info) {
		assert(info.isFile());
		const saved = JSON.parse(await readFile(ledger, "utf8"));
		assert(saved && typeof saved === "object" && !Array.isArray(saved));
		assert(saved.folders && typeof saved.folders === "object" && !Array.isArray(saved.folders));
		folders = saved.folders;
	}
	const repoRoot = await realpath(repo);
	const inside = (path) => {
		const rel = relative(repoRoot, path);
		return Boolean(rel) && !rel.startsWith("..") && !isAbsolute(rel);
	};
	const roots = {};
	for (const name of nativeFolders) {
		const link = join(repo, ".local", "pi-roam", "plugins", name);
		const installed = await lstat(link).catch(() => null);
		assert(installed && (installed.isSymbolicLink() || installed.isDirectory()));
		const now = await realpath(link);
		const has = Object.hasOwn(folders, name);
		const entry = has ? folders[name] : undefined;
		let from;
		if (has) {
			assert(entry && typeof entry === "object" && !Array.isArray(entry));
			assert(Array.isArray(entry.plugins) && entry.plugins.length > 0);
			assert(entry.plugins.every((id) => typeof id === "string" && nativeIds.includes(id)));
			assert(typeof entry.from === "string" && isAbsolute(entry.from));
			assert(typeof entry.copy === "string" && isAbsolute(entry.copy));
			const expected = join(repo, ".local", "pi-roam", "roamblocks", "native", name);
			assert(samePath(resolve(entry.copy), resolve(expected)));
			assert(installed.isSymbolicLink());
			from = await realpath(entry.from);
			const copyInfo = await lstat(entry.copy).catch(() => null);
			let copy = null;
			if (copyInfo) {
				assert(copyInfo.isDirectory());
				copy = await realpath(entry.copy);
				assert(samePath(copy, await realpath(expected)));
				assert(inside(copy));
			}
			assert(samePath(now, from) || (copy && samePath(now, copy)));
		} else from = now;
		assert.equal(basename(from), name);
		assert((await lstat(from)).isDirectory());
		assert(inside(from));
		const { names, pages } = await pluginNames(from);
		assert(names.length > 0 && names.every((id) => nativeIds.includes(id)));
		assert(pages > 0);
		if (entry) assert(entry.plugins.every((id) => names.includes(id)));
		roots[name] = from;
	}
	return roots;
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

// Native releases have no page (Issue #43): only the native script's exact last line counts, separate from the
// browser receipts (PM-009). No legacy fallback receipt can stand in for it.
export function completedNative(output) {
	return String(output).trimEnd().split(/\r?\n/).at(-1) === "native checks completed";
}

// #176 · RoamBlocks b8fed24: scripts/release.mjs groups and the native/update
// fixtures consume RUNBOOK and plugin files. apps/desktop/art.go embeds assets,
// not its docs. Limit the exemption to prose and documentation illustrations.
function documentPath(path) {
	if (/^(?:AGENTS|CONTRIBUTING|README|SECURITY|TASKS)\.md$/.test(path) || path === "apps/desktop/README.md")
		return true;
	if (!/^(?:docs|postmortem|apps\/desktop\/docs)\//.test(path)) return false;
	for (const part of path.split("/")) {
		if (!/^[\p{L}\p{N}_-][\p{L}\p{N}_. -]*$/u.test(part) || /[. ]$/.test(part)) return false;
		if (/^(?:fixtures?|testdata|__tests__|node_modules|runbook|prompts?|skills?)(?:[._-]|$)/i.test(part)) return false;
	}
	return path.endsWith(".md") || /^docs\/images\/.+\.(?:png|jpe?g|gif|webp)$/.test(path);
}

// Git diff --raw -z gives both modes for every change. Disable rename detection
// so moving a program into docs still exposes the program's deletion.
export async function docsOnly(git, base, head) {
	const commit = /^[a-f0-9]{40}(?:[a-f0-9]{24})?$/;
	if (typeof base !== "string" || typeof head !== "string" || !commit.test(base) || !commit.test(head) ||
		base.length !== head.length || base === head || /^0+$/.test(base) || /^0+$/.test(head)) return false;
	try {
		if ((await git("merge-base", "--all", base, head)).trim() !== base) return false;
		const raw = await git("diff", "--raw", "-z", "--no-abbrev", "--no-renames", "--no-relative",
			"--ignore-submodules=none", "--no-ext-diff", "--no-textconv", base, head, "--");
		const rows = raw.split("\0");
		if (rows.pop() !== "" || !rows.length || rows.length % 2) return false;
		for (let i = 0; i < rows.length; i += 2) {
			const match = /^:(\d{6}) (\d{6}) ([a-f0-9]+) ([a-f0-9]+) ([AMD])$/.exec(rows[i]);
			if (!match || !documentPath(rows[i + 1])) return false;
			const [, before, after, oldId, newId, status] = match;
			if (oldId.length !== base.length || newId.length !== base.length || oldId === newId) return false;
			if (before !== (status === "A" ? "000000" : "100644") || /^0+$/.test(oldId) !== (status === "A")) return false;
			if (after !== (status === "D" ? "000000" : "100644") || /^0+$/.test(newId) !== (status === "D")) return false;
		}
		return true;
	} catch {
		return false;
	}
}

// The caller owns the single synthetic PNG on success. No other output leaves the lab.
export async function checkCandidate({ repo, folder, base: taskBase, head, ui = false }) {
	let step = "核对提交与工作树";
	const checks = [];
	let lab, original, image;
	try {
		assert(typeof head === "string" && /^[a-f0-9]{40}(?:[a-f0-9]{24})?$/.test(head));
		assert.equal(typeof ui, "boolean");
		assert.equal(folder, await realpath(folder));
		const base = await worktreeRoot(repo);
		// Windows: 6 random chars directly under the private worktrees parent; deeper paths use s.
		lab = windows ? await mkdtemp(base + sep) : await mkdtemp(join(base, "rb-check-"));
		original = await lstat(lab, { bigint: true });
		const root = join(lab, windows ? "s" : "src");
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
		const node = async (name, args, cwd = root, timeout) => {
			step = name;
			await run(process.execPath, args, cwd, env, timeout);
			checks.push(name);
		};
		if (!ui && await docsOnly(source, taskBase, head)) {
			checks.push("纯文档改动，免构建和测试");
			await node("node scripts/guard.mjs all", ["scripts/guard.mjs", "all"]);
			step = "复核提交与工作树";
			await verify();
			checks.push(step);
			return { head, checks, docsOnly: true };
		}
		step = "核对候选版本";
		const release = await candidateRelease(root);
		let nativePlugins = null;
		if (release.native) {
			step = "核对原生测试入口";
			assert(files.split("\0").some((row) => row.endsWith("\tscripts/test-native.py")));
			assert((await lstat(join(root, "scripts/test-native.py"))).isFile());
			if (ui) throw nativeUiRefused;
			step = "隔离原生测试依赖";
			nativePlugins = await nativeRoots(repo);
		}
		step = "本机测试依赖";
		await dependencies(repo, root, nativePlugins);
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
		await runNodeTests(root, (args, timeout) =>
			// Leave room for test-windows.pyw to finish its job/desktop cleanup before the parent kills it.
			run(process.execPath, args, root, env, timeout, false, windows ? timeout + 30_000 : timeout),
		);
		checks.push(step);
		if (release.native) {
			step = "隔离原生 Pi 切换与回退";
			// Native releases have no page: use test-native.py and require its own last-line receipt.
			const output = await run(python, ["-I", "-X", "utf8", "scripts/test-native.py"], root, env, 900_000, true);
			if (!completedNative(output)) throw missingReceipt;
			checks.push(step);
		} else {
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
		}
		step = "复核提交与工作树";
		await verify();
		checks.push(step);
	} catch (error) {
		if (error === nativeUiRefused) {
			const failure = Error("原生发布不提供旧版界面截图，已阻止发布");
			failure.code = "RB_BROWSER_RECEIPT";
			throw failure;
		}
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

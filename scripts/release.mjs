// Local-only publisher. See docs/任务工作树.md for checkout and rollback constraints.
import { strict as assert } from "node:assert";
import { execFileSync, spawnSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	lstatSync,
	mkdirSync,
	readdirSync,
	readFileSync,
	realpathSync,
	renameSync,
	symlinkSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { setTimeout as sleep } from "node:timers/promises";
import { release } from "../plugins/roamblocks-home/release.ts";

const src = resolve(import.meta.dirname, "..");
const args = process.argv.slice(2);
// A clean linked checkout of the merged PR can prepare an update without checking out main.
const at = args.indexOf("--stage-for");
const installation = at < 0 ? src : realpathSync(args[at + 1]);
const where = args.indexOf("--data");
let source;
if (at >= 0) {
	assert(args[0] === "stage" && where < 0 && args.length === 3 && at === 1);
	const git = (...params) => execFileSync("git", ["-C", src, ...params], { encoding: "utf8", windowsHide: true }).trim();
	assert.equal(realpathSync(resolve(src, git("rev-parse", "--git-common-dir"))), join(installation, ".git"));
	source = git("rev-parse", "HEAD");
	assert.equal(source, git("rev-parse", "refs/remotes/origin/main"));
	assert.equal(git("status", "--porcelain", "--untracked-files=normal"), "");
	assert(existsSync(join(installation, ".local", "rb-releases", "state.json")));
}
const data =
	where < 0
		? join(installation, ".local", "pi-roam")
		: resolve(args[where + 1]);
const [action, wanted] = args;
const base = join(dirname(data), "rb-releases");
const file = join(base, "state.json"),
	config = join(data, "roamblocks", "config.json");
const legacy = "v12";
const official = resolve(installation, ".local", "pi-roam");
const installedCopy = basename(dirname(src)) === "rb-releases";
if (installedCopy) assert.equal(base, dirname(src), "安装器只能切换所属环境");
else if (data !== official)
	assert(
		dirname(dirname(data)) === join(src, ".local") &&
			basename(data) === "pi-roam" &&
			existsSync(join(dirname(data), "fixture")),
		"缺少隔离环境",
	);

const home = "roamblocks-home";
const plugin = join(data, "plugins", home);
const read = (p) => JSON.parse(readFileSync(p, "utf8"));
const put = (p, v) => {
	const tmp = p + "." + randomUUID() + ".tmp";
	writeFileSync(tmp, JSON.stringify(v, null, 2) + "\n", { flag: "wx" });
	renameSync(tmp, p);
};
const sha = (p) => createHash("sha256").update(readFileSync(p)).digest("hex");
function tree(root, skipModules = false) {
	const files = {};
	function walk(dir) {
		for (const name of readdirSync(dir).sort()) {
			if (skipModules && name === "node_modules") continue;
			const p = join(dir, name),
				info = lstatSync(p);
			assert(!info.isSymbolicLink(), "副本中有意外链接");
			if (info.isDirectory()) walk(p);
			else {
				assert(info.isFile());
				files[p.slice(root.length + 1).replaceAll("\\", "/")] = sha(p);
			}
		}
	}
	walk(root);
	return files;
}
const hash = (x) =>
	createHash("sha256").update(JSON.stringify(x)).digest("hex");
const semver = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const nativeLedger = join(data, "roamblocks", "native.json");
const samePath = (a, b) => (process.platform === "win32" ? a.toLowerCase() === b.toLowerCase() : a === b);
// `scripts/native.mjs off` points a plugin folder at a copy with no page facet (Issue #43). The installed tree is
// the original behind that copy: this is what a release records, checks and rolls back to. A record whose folder
// `on` already put back on its original tree is only waiting to be cleared, and reads as that tree.
function installedRoots() {
	if (!existsSync(nativeLedger)) return {};
	const roots = {};
	for (const [name, entry] of Object.entries(read(nativeLedger).folders ?? {})) {
		const now = realpathSync(join(data, "plugins", name));
		const from = realpathSync(entry.from);
		if (existsSync(entry.copy) && samePath(now, realpathSync(entry.copy))) roots[name] = from;
		else assert(samePath(now, from), "界面副本与记录不一致，请先运行 node scripts/native.mjs on");
	}
	return roots;
}
function snapshot() {
	const installed = {};
	const copies = installedRoots();
	for (const name of readdirSync(join(data, "plugins")).sort()) {
		if (name === home) continue;
		const p = join(data, "plugins", name);
		const root = copies[name] ?? realpathSync(p);
		assert(existsSync(root), "安装目录已不在：" + name);
		installed[name] = { root, digest: hash(tree(root, true)) };
	}
	const ui = installed["roamblocks-ui"],
		bunny = installed["roamblocks-bunny"];
	assert.equal(basename(dirname(ui.root)), legacy);
	assert.equal(read(join(bunny.root, "plugin.json")).version, "0.2.0");
	const files = tree(ui.root);
	assert.equal(Object.keys(files).length, 92);
	assert.deepEqual(files, read(join(ui.root, "..", "files.json")));
	return installed;
}
function check(ok, reason) {
	if (!ok) throw Error(reason);
}
function run(args, cwd = src, timeout = 65000) {
	const result = spawnSync(process.execPath, args, {
		encoding: "utf8",
		timeout,
		cwd,
		windowsHide: true,
		maxBuffer: 4 * 1024 * 1024,
	});
	check(
		result.status === 0,
		"本机检查或应用失败 " + basename(args[0]) + " " + result.status,
	);
	return result.stdout;
}
function pi(...a) {
	return run([read(config).pi, "--dir", data, ...a]);
}
function versions() {
	return JSON.parse(pi("plugin", "list", "--json")).plugins;
}
function stable() {
	const rows = versions();
	assert(
		!rows.some(
			(p) => p.origin === "yours" && !["loaded", "off"].includes(p.state),
		),
		"存在其他待处理插件",
	);
	// The install copy stays in place for rollback; `scripts/native.mjs off` turns it off on purpose (Issue #43).
	const bunny = rows.find((p) => p.name === "dev.roamblocks.bunny");
	assert(
		["loaded", "off"].includes(bunny?.state),
		"独立 Bunny 未就绪",
	);
}
function pathOf(v) {
	assert(semver.test(v));
	return join(base, v);
}
function verify(v) {
	if (v === legacy) return;
	const target = pathOf(v),
		manifest = read(join(target, "manifest.json"));
	const state = read(file);
	assert.equal(sha(join(target, "manifest.json")), state.builds[v]);
	const files = tree(target);
	delete files["manifest.json"];
	assert.equal(v, manifest.version);
	assert.equal(hash(files), manifest.sha256, "构建摘要不匹配");
	assert.deepEqual(files, manifest.files);
	for (const dir of [
		join(target, "plugins", home),
		join(target, "coordinator"),
	])
		assert.equal(read(join(dir, "package.json")).version, v);
	assert.equal(read(join(target, "plugins", home, "plugin.json")).version, v);
	assert.equal(realpathSync(join(base, "node_modules")), read(config).modules);
}
function checkLink(v) {
	const stat = lstatSync(plugin, { throwIfNoEntry: false });
	if (v === legacy) assert(!stat);
	else {
		assert(stat?.isSymbolicLink());
		assert.equal(
			realpathSync(plugin),
			realpathSync(join(pathOf(v), "plugins", home)),
		);
	}
	verify(v);
}
function point(from, to) {
	checkLink(from);
	verify(to);
	if (from !== legacy) unlinkSync(plugin);
	try {
		if (to !== legacy)
			symlinkSync(join(pathOf(to), "plugins", home), plugin, "junction");
		checkLink(to);
	} catch (e) {
		if (!lstatSync(plugin, { throwIfNoEntry: false }) && from !== legacy)
			symlinkSync(join(pathOf(from), "plugins", home), plugin, "junction");
		throw e;
	}
}
// An explicit rollback or a failed first activation can restore a listener that posts to the main chat.
function requirePausedLegacyLoop(manifest) {
	if (manifest?.files["plugins/roamblocks-home/listener.ts"]) return;
	const loop = join(data, "roamblocks", "github-loop", "config.json");
	if (!lstatSync(loop, { throwIfNoEntry: false })) return;
	let enabled;
	try {
		enabled = read(loop).enabled;
	} catch {
		// A JSON parser error can include part of the private binding.
		throw Error("无法核实 GitHub 监听状态，请检查本机监听配置后再重试。");
	}
	check(
		enabled === false,
		"旧版本没有独立监听会话，请先用当前安装版执行 node github-loop/cli.mjs pause，保持暂停直到切换完成后再核对。",
	);
}
function prepare() {
	assert(
		data !== official || source,
		"正式安装只能从已同步主线的独立工作树使用 --stage-for",
	);
	const { version, notes } = release;
	const out = pathOf(version);
	mkdirSync(base, { recursive: true });
	mkdirSync(dirname(config), { recursive: true });
	const modules = realpathSync(
		join(installation, ".local", "roam", "node_modules"),
	);
	const project =
		data === official ? installation : join(dirname(data), "fixture");
	if (!existsSync(config)) {
		const provider = read(join(data, "models.json")).providers.Magpie;
		const model =
			data === official ? "auto/gpt-6.3-astra" : provider.models[0].id;
		assert(
			provider.models.some((entry) => entry.id === model) &&
				/^http:\/\/127\.0\.0\.1:\d+\/v1\/?$/.test(provider.baseUrl),
			"未配置本机授权模型",
		);
		put(config, {
			modules,
			project,
			provider: "Magpie",
			model,
			pi: join(modules, "@earendil-works", "pi-roam", "dist", "pi-roam.js"),
		});
	}
	if (!existsSync(join(base, "node_modules")))
		symlinkSync(modules, join(base, "node_modules"), "junction");
	stable();
	const state = existsSync(file)
		? read(file)
		: { current: legacy, installed: snapshot(), builds: {}, history: [] };
	assert.equal(read(config).project, project);
	assert.deepEqual(snapshot(), state.installed);
	checkLink(state.current);
	// The installed version controls activation and may predate the rollback guard.
	requirePausedLegacyLoop(
		state.current === legacy
			? undefined
			: read(join(pathOf(state.current), "manifest.json")),
	);
	if (at >= 0) assert(!state.next, "已有待安装版本，保留原包");
	assert(!state.installing && !state.builds[version], "版本已固定或正在更新");
	if (state.current !== legacy) {
		// The published engineering pilot kept its original number. Its source is 0.3.1.
		const pilot =
			state.current === "0.4.0" &&
			version === "0.3.2" &&
			read(join(pathOf(state.current), "manifest.json")).sha256 ===
				"84a190903e6d613f1f0810e18bb19adb7faac61ccbd5f14a9eb8dd90bad6e8fb";
		const prior = pilot ? "0.3.1" : state.current;
		const current = prior.split(".").map(Number),
			next = version.split(".").map(Number);
		const changed = next.findIndex((v, i) => v !== current[i]);
		assert(
			changed >= 0 &&
				next[changed] === current[changed] + 1 &&
				next.slice(changed + 1).every((v) => v === 0),
			"版本应小步递增",
		);
	}
	const temporary = join(base, "candidate-" + randomUUID());
	mkdirSync(temporary);
	// The installed package carries no page facet (no `web.tsx`, no `*.tsx`, no styles, no `dist/`):
	// the formal Pi runs its own interface (Issue #43). Sources and page tests stay in the repository.
	const groups = {
		["plugins/" + home]: [
			"plugin.ts",
			"plugin.json",
			"contract.ts",
			"release.ts",
			"receipt.ts",
			"server.ts",
			"worker.ts",
			"task-executor.ts",
			"task-wire.ts",
			"task-contract.ts",
			"task-rooms.ts",
			"memory.ts",
			"register.ts",
			"contacts.ts",
			"directory.ts",
			"wake.ts",
			"roles.ts",
			"listener.ts",
			"dispatch.ts",
			"channel-log.ts",
			"channel-server.ts",
			"navigation-server.ts",
			"isolated-runs.ts",
			"isolated-chat.ts",
			"isolated-client.ts",
			"loop.ts",
			"package.json",
			"tsconfig.json",
			"README.md",
		],
		"plugins/roamblocks-bunny": ["worktree.ts"],
		coordinator: [
			"bot-trees.ts",
			"package.json",
			"tsconfig.json",
			"MiniMax.LICENSE",
			"agent.ts",
			"attribution.ts",
			"audit.ts",
			"stamp.ts",
			"host.ts",
			"delivery.ts",
			"ledger.ts",
			"project.ts",
			"routing.ts",
			"roles.ts",
			"usage.ts",
			"usage-cli.ts",
			"service.ts",
			"sessions.ts",
		],
		scripts: [
			"release.mjs",
			"native.mjs",
			"home-junction.cjs",
			"guard.mjs",
			"sync-task-pr.mjs",
			"isolated-runs.mjs",
			"isolated-retire.mjs",
			"isolated-retire-host.mjs",
			"worktree-retirement.mjs",
			"test-windows.pyw",
		],
		"scripts/isolated-archive": ["plugin.ts", "plugin.json", "server.ts", "README.md"],
		docs: ["隔离会话回收.md", "历史工作树回收.md"],
		"github-loop": [
			"events.mjs",
			"channels.mjs",
			"dispatch.mjs",
			"journal.mjs",
			"local.mjs",
			"cli.mjs",
			"monitor.mjs",
			"flow.mjs",
			"operations.mjs",
			"review.mjs",
			"schedule.mjs",
			"checks.mjs",
			"ship.mjs",
			"publish.mjs",
			"RUNBOOK.md",
		],
	};
	for (const [folder, files] of Object.entries(groups)) {
		mkdirSync(join(temporary, folder), { recursive: true });
		for (const f of files) {
			const a = join(src, folder, f),
				b = join(temporary, folder, f);
			assert(lstatSync(a).isFile());
			copyFileSync(a, b);
			assert.equal(sha(a), sha(b));
		}
	}
	const ui = join(temporary, "plugins", home);
	for (const p of [join(ui, "package.json"), join(ui, "plugin.json")])
		assert.equal(read(p).version, version);
	const pkg = join(temporary, "coordinator", "package.json");
	put(pkg, { ...read(pkg), version });
	const tsc = join(
		installation,
		"plugins",
		"roamblocks-starter",
		"node_modules",
		"typescript",
		"bin",
		"tsc",
	);
	for (const folder of [ui, join(temporary, "coordinator")])
		run([tsc, "-p", folder, "--noEmit"]);
	run(
		[
			"--require",
			join(temporary, "scripts", "home-junction.cjs"),
			read(config).pi,
			"plugin",
			"check",
			".",
		],
		ui,
	);
	const files = tree(temporary);
	const manifest = {
		source,
		version,
		notes,
		previous: state.current,
		sha256: hash(files),
		files,
		modules: {
			home: version,
			coordinator: version,
			archive: "v12",
			legacyBunny: "0.2.0",
			pi: "1.11.0",
			release: version,
		},
	};
	put(join(temporary, "manifest.json"), manifest);
	renameSync(temporary, out);
	state.next = version;
	state.upcoming = notes;
	state.builds[version] = sha(join(out, "manifest.json"));
	put(file, state);
	verify(version);
	console.log("ready", version, manifest.sha256);
}
function apply(target) {
	const record = join(data, "server", "last-apply.json");
	const seq = existsSync(record) ? read(record).seq : 0;
	pi("apply");
	const loaded = read(record);
	assert(
		loaded.seq > seq &&
			!loaded.stopped &&
			loaded.restartNeeded.length === 0 &&
			loaded.steps.every((s) => s.hosts.every((h) => !h.failed?.length)),
		"未完整热载",
	);
	const status = versions().find((x) => x.name === "dev.roamblocks.home");
	if (target !== legacy) assert.equal(status?.state, "loaded");
	else assert(!status || status.state !== "loaded");
	checkLink(target);
	return loaded.seq;
}
async function switchTo() {
	const state = read(file);
	const from = state.current;
	const target = action === "rollback" ? state.previous : state.next;
	assert(
		!state.installing && wanted === target && target && target !== from,
		"版本目标失效",
	);
	stable();
	assert.deepEqual(snapshot(), state.installed);
	verify(target);
	checkLink(from);
	const next =
		target === legacy ? undefined : read(join(pathOf(target), "manifest.json"));
	if (action === "activate") assert.equal(next?.previous, from);
	if (action === "rollback") requirePausedLegacyLoop(next);
	// A legacy coordinator would target the main directory on revision.
	const ledger = join(data, "roamblocks", "tasks.sqlite");
	if (existsSync(ledger)) {
		const db = new DatabaseSync(ledger, { readOnly: true });
		try {
			const record = db.prepare("SELECT data FROM book WHERE id=1").get();
			const book = JSON.parse(record.data);
			assert(
				!book.turns.length &&
					!book.tasks.some((t) =>
						["queued", "running", "pending"].includes(t.state),
					),
				"有任务或会话正在执行",
			);
			assert(
				!book.tasks.some(
					(t) =>
						t.delivery?.room &&
						!t.delivery.released &&
						!next?.files["coordinator/sessions.ts"],
				),
				"开发会话尚未回收，旧版不能安全接管",
			);
			assert(
				!book.tasks.some(
					(t) =>
						t.delivery &&
						!t.delivery.released &&
						!next?.files["coordinator/delivery.ts"],
				),
				"任务工作树尚未回收，无法切回旧版",
			);
			assert(
				!book.tasks.some(
					(task) =>
						task.checkout &&
						task.state !== "closed" &&
						!next?.files["coordinator/bot-trees.ts"],
				),
				"工作树任务尚未结束，旧版无法安全补证",
			);
		} finally {
			db.close();
		}
	}
	const activation = randomUUID(),
		startedAt = Date.now();
	put(file, { ...state, installing: true, target, activation, startedAt });
	let moved = false;
	try {
		point(from, target);
		moved = true;
		const seq = apply(target);
		// A build with a page confirms itself from the page (web.tsx mounts it and calls Home.ready); a native
		// build has no page and its own server facet confirms that the host built and started it (receipt.ts).
		// Both write the same file and only for the activation this switch recorded, so neither can invent one.
		if (
			(args.includes("--live") || data === official || installedCopy) &&
			target !== legacy
		) {
			const ready = join(base, "ready.json"),
				deadline = Date.now() + 30000;
			let ok = false;
			while (!ok && Date.now() < deadline) {
				await sleep(250);
				try {
					const page = read(ready);
					ok = page.activation === activation && page.version === target;
				} catch {}
			}
			assert(ok, "新版未确认加载，自动回退");
		}
		state.startedAt = startedAt;
		state.activation = activation;
		state.history.push({ from, to: target, seq, at: new Date().toISOString() });
		state.previous = from;
		state.current = target;
		state.next = action === "rollback" ? from : undefined;
		state.upcoming = state.next
			? read(join(pathOf(state.next), "manifest.json")).notes
			: undefined;
		put(file, { ...state, installing: false, problem: false });
		console.log("active", target, "apply", seq);
	} catch (e) {
		if (moved) {
			point(target, from);
			const seq = apply(from);
			state.history.push({
				from: target,
				to: from,
				seq,
				at: new Date().toISOString(),
				automatic: true,
			});
		}
		put(file, { ...state, problem: true, installing: false });
		throw e;
	}
}
try {
	if (action === "stage") {
		assert(!installedCopy);
		mkdirSync(base, { recursive: true });
		const lock = join(base, "switch.lock");
		writeFileSync(lock, String(process.pid), { flag: "wx" });
		try {
			prepare();
		} finally {
			unlinkSync(lock);
		}
	} else if (action === "status") {
		const state = read(file);
		checkLink(state.current);
		assert.deepEqual(snapshot(), state.installed);
		console.log(
			JSON.stringify({
				current: state.current,
				previous: state.previous,
				next: state.next,
				installing: state.installing,
				problem: state.problem,
				last: state.history.at(-1),
			}),
		);
	} else if (["rollback", "activate"].includes(action)) {
		const lock = join(base, "switch.lock");
		writeFileSync(lock, String(process.pid), { flag: "wx" });
		try {
			await switchTo();
		} finally {
			unlinkSync(lock);
		}
	} else throw Error("使用 stage、status、activate <版本> 或 rollback <版本>");
} catch (e) {
	console.error(
		"发布未完成",
		e.code ?? "check",
		e.stack
			?.split("\n")
			.find((l) => l.includes("release.mjs:"))
			?.trim(),
		e.code ? (e.operator ?? "") : e.message,
	);
	process.exitCode = 1;
}

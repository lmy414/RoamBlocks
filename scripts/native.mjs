// Switch an installation between RoamBlocks' own interface and native Pi Roam (Issue #43).
//
//   node scripts/native.mjs off|on|status [--data <Pi data folder>]
//
// RoamBlocks' interface is the page facets (`web.tsx`) of the plugins Pi loads from `<data>/plugins`. Pi's own
// switch (`pi-roam plugin off`) turns a whole plugin off, taking its server and worker facets with it: Bunny's
// main-chat tools, Lead's marks and contact lists, the workbench navigation's selection and Starter's counter kind
// all live there. So `off` keeps every plugin loaded and removes only the page facets. For each plugin folder that
// still registers one, a copy without the `web.tsx` files is made in this installation's own data folder and the
// folder link Pi loads is pointed at that copy; everything else in the copy is the installed tree, file for file.
//
// No plugin switch and no installed file is written: the originals stay where they were, and `on` puts the links
// back exactly as they were, including plugins that were off before. `status` changes nothing. Both directions call
// Pi's own `apply` and refuse to report success while the coordination service is not loaded, or while `off` has
// left a page facet registered.
import { spawnSync } from "node:child_process";
import {
	copyFileSync,
	existsSync,
	lstatSync,
	mkdirSync,
	readdirSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { basename, dirname, join, resolve } from "node:path";

const src = resolve(import.meta.dirname, "..");
const args = process.argv.slice(2);
const at = args.indexOf("--data");
// A copy inside rb-releases belongs to the installation one folder up; a checkout keeps its own .local.
const releaseBase = dirname(src);
const data =
	at >= 0
		? resolve(args[at + 1])
		: basename(releaseBase) === "rb-releases"
			? resolve(releaseBase, "..", "pi-roam")
			: join(src, ".local", "pi-roam");
const [action] = args;
const base = join(dirname(data), "rb-releases");
const config = join(data, "roamblocks", "config.json");
const plugins = join(data, "plugins");
const copies = join(data, "roamblocks", "native");
const ledgerFile = join(data, "roamblocks", "native.json");
const home = "roamblocks-home";
const homePlugin = "dev.roamblocks.home";
const legacy = "v12";
// The page facet's file name: Pi finds every facet by file name and bundles what it finds.
const PAGE = "web.tsx";
// The facets that keep a plugin's后台: a plugin with one of them is never turned off, only made web-less.
const FACETS = ["server.ts", "worker.ts"];

const read = (path) => JSON.parse(readFileSync(path, "utf8"));
const put = (path, value) => writeFileSync(path, JSON.stringify(value, null, 2) + "\n");
const same = (a, b) => (process.platform === "win32" ? a.toLowerCase() === b.toLowerCase() : a === b);
function pi(...a) {
	const result = spawnSync(process.execPath, [read(config).pi, "--dir", data, ...a], {
		encoding: "utf8",
		timeout: 300000,
		windowsHide: true,
		maxBuffer: 4 * 1024 * 1024,
	});
	// Never print Pi's output: an ordinary start contains the owner's private sign-in link.
	if (result.status !== 0) throw Error("Pi 未完成该操作，退出码 " + result.status);
	return result.stdout;
}
const rows = () => JSON.parse(pi("plugin", "list", "--json")).plugins;

// A release ships its own interface only through its page facet. Nothing else in the package draws in Pi.
function shipsPage(version) {
	const manifest = join(base, version, "manifest.json");
	if (version === legacy || !existsSync(manifest)) return true;
	return Boolean(read(manifest)?.files?.[`plugins/${home}/${PAGE}`]);
}
function installed() {
	const state = read(join(base, "state.json"));
	return { version: state.current, page: shipsPage(state.current) };
}
function ledger() {
	return existsSync(ledgerFile) ? read(ledgerFile) : { folders: {} };
}

/** Every plugin one folder under `<data>/plugins` holds: the folder itself, or the plugins of one repository. */
function inside(root) {
	const found = [];
	const one = (dir) => {
		const manifest = join(dir, "plugin.json");
		if (!existsSync(manifest)) return;
		found.push({
			name: read(manifest).name,
			dir,
			page: existsSync(join(dir, PAGE)),
			facets: FACETS.filter((name) => existsSync(join(dir, name))),
		});
	};
	one(root);
	for (const name of readdirSync(root).sort()) {
		if (name === "node_modules") continue;
		const path = join(root, name);
		if (lstatSync(path).isDirectory()) one(path);
	}
	return found;
}
function folders() {
	return readdirSync(plugins)
		.filter((name) => name !== home)
		.sort()
		.map((name) => {
			const path = join(plugins, name);
			const root = realpathSync(path);
			return { name, path, link: lstatSync(path).isSymbolicLink(), root, plugins: inside(root) };
		});
}

/** Copy an installed plugin folder, leaving out its page facets and any dependency link. */
function copy(from, to) {
	mkdirSync(to, { recursive: true });
	for (const name of readdirSync(from).sort()) {
		if (name === "node_modules" || name === PAGE) continue;
		const a = join(from, name);
		const b = join(to, name);
		const info = lstatSync(a);
		if (info.isSymbolicLink()) throw Error("安装副本中有意外链接，未改动：" + name);
		if (info.isDirectory()) copy(a, b);
		else if (info.isFile()) copyFileSync(a, b);
	}
}
function point(path, target) {
	unlinkSync(path);
	symlinkSync(target, path, "junction");
}
/** Put back the links a ledger entry recorded, newest last, and leave nothing of ours behind. */
function restore(entries) {
	for (const [name, entry] of entries) {
		const path = join(plugins, name);
		const stat = lstatSync(path, { throwIfNoEntry: false });
		if (!stat) throw Error("插件目录已不在，无法恢复：" + name);
		const now = realpathSync(path);
		if (same(now, entry.copy)) point(path, entry.from);
		else if (!same(now, entry.from)) throw Error("插件目录已被改动，未恢复：" + name);
	}
}
function apply() {
	pi("apply");
	const done = read(join(data, "server", "last-apply.json"));
	if (
		done.stopped ||
		done.restartNeeded?.length ||
		done.steps?.some((step) => step.hosts.some((host) => host.failed?.length))
	)
		throw Error("未完整热载，请核对插件状态后重试");
}

function report(changed, requireNative = false) {
	const listed = rows();
	const done = ledger();
	const byName = new Map(listed.map((row) => [row.name, row]));
	const report = { changed, plugins: {}, folders: {}, home: undefined, release: undefined, page: undefined };
	for (const folder of folders()) {
		const entry = done.folders[folder.name];
		report.folders[folder.name] = { copy: Boolean(entry), from: entry?.from, link: folder.root };
		for (const plugin of folder.plugins) {
			const row = byName.get(plugin.name);
			report.plugins[plugin.name] = {
				state: row?.state ?? "absent",
				on: row ? row.switch?.on !== false : undefined,
				page: plugin.page,
				facets: plugin.facets,
			};
		}
	}
	const home = byName.get(homePlugin);
	const current = installed();
	report.home = { state: home?.state, on: home?.switch?.on !== false };
	report.release = current.version;
	report.page = current.page;
	report.native = !current.page && Object.values(report.plugins).every((p) => !p.page);
	if (!report.home.on || report.home.state !== "loaded") throw Error("协调服务未加载，请先核对安装状态");
	// `off` alone has to leave no page facet registered: a plugin that is on must not carry one.
	if (
		requireNative &&
		(!report.native || Object.values(report.plugins).some((plugin) => plugin.page && plugin.on !== false))
	)
		throw Error("仍有界面插件在注册，界面未撤下");
	console.log(JSON.stringify(report, null, 2));
	return report;
}

try {
	if (action === "status") report({ off: [], on: [] });
	else if (action === "off" || action === "on") {
		const native = action === "off";
		if (native) {
			const current = installed();
			if (current.page)
				throw Error(
					current.version === legacy
						? "当前仍是旧工作台 v12，请先按 docs/原生Pi界面.md 安装原生版"
						: "当前安装的版本仍含页面，请先按 docs/原生Pi界面.md 激活原生版",
				);
		}
		const before = ledger();
		const keep = Object.entries(before.folders);
		if (!native) {
			restore(keep);
			if (keep.length) apply();
			// Nothing of the switch stays behind: the copies hold no owner data, only what was copied out of the
			// installed trees, and the links now point at those trees again.
			if (keep.length) rmSync(copies, { recursive: true, force: true });
			if (existsSync(ledgerFile)) unlinkSync(ledgerFile);
			report({ off: [], on: keep.map(([name]) => name) });
		} else {
			const todo = folders().filter(
				(folder) => !before.folders[folder.name] && folder.plugins.some((plugin) => plugin.page),
			);
			for (const folder of todo)
				if (!folder.link) throw Error("插件目录不是联接，原件不能改动，请先核对：" + folder.name);
			const added = [];
			try {
				for (const folder of todo) {
					const target = join(copies, folder.name);
					rmSync(target, { recursive: true, force: true });
					copy(folder.root, target);
					before.folders[folder.name] = {
						from: folder.root,
						copy: target,
						plugins: folder.plugins.filter((plugin) => plugin.page).map((plugin) => plugin.name),
					};
					// Recorded before the link moves, so an interrupted run is still restored by `on`.
					put(ledgerFile, before);
					point(folder.path, target);
					added.push([folder.name, before.folders[folder.name]]);
				}
				if (added.length) apply();
			} catch (e) {
				// Put back what this run moved; nothing of the installation is left pointing at a copy.
				const moved = added.filter(([name]) => same(realpathSync(join(plugins, name)), before.folders[name].copy));
				if (moved.length) {
					for (const [name] of moved) delete before.folders[name];
					if (Object.keys(before.folders).length) put(ledgerFile, before);
					else if (existsSync(ledgerFile)) unlinkSync(ledgerFile);
					restore(moved);
					// A failed apply is why the switch is being undone; its second failure only hides the first.
					try {
						apply();
					} catch {}
				}
				throw e;
			}
			report({ off: added.map(([name]) => name), on: [] }, true);
		}
	} else throw Error("使用 off、on 或 status");
} catch (e) {
	console.error("界面切换未完成", e.message);
	process.exitCode = 1;
}

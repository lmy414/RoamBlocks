// Switch an installation between RoamBlocks' own interface and native Pi Roam (Issue #43).
//
//   node scripts/native.mjs off|on|status [--data <Pi data folder>]
//
// RoamBlocks' interface is the page facets (`web.tsx`) of the plugins Pi loads from `<data>/plugins`. Pi's own
// switch (`pi-roam plugin off`) turns a whole plugin off, taking its server and worker facets with it: Bunny's
// main-chat tools, Lead's marks and contact lists, the workbench navigation's selection and Starter's counter kind
// all live there. So `off` keeps every plugin loaded and removes only the page facets. For each RoamBlocks plugin
// folder that still registers one, a copy without the `web.tsx` files is made in this installation's own data
// folder and the folder link Pi loads is pointed at that copy; everything else in the copy is the installed tree,
// file for file.
//
// Only RoamBlocks' own folders and their plugin ids are ever looked at, and both have to match: another vendor's
// folder under `<data>/plugins` is not read, copied or pointed anywhere, and a RoamBlocks folder carrying a plugin
// we do not ship is refused rather than copied.
//
// No plugin switch and no installed file is written: the originals stay where they were, and `on` puts the links
// back exactly as they were, including plugins that were off before. Both directions are transactions: the new
// link is made before the old one goes, the record of a folder lives on disk before its link moves, a folder is
// only forgotten once it is confirmed back on its original tree, and a run that dies anywhere is finished by
// running the same command again. `status` changes nothing. Both directions call Pi's own `apply`.
import { spawnSync } from "node:child_process";
import {
	copyFileSync,
	existsSync,
	lstatSync,
	mkdirSync,
	readdirSync,
	readFileSync,
	realpathSync,
	renameSync,
	rmdirSync,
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
const own = join(data, "roamblocks");
const config = join(own, "config.json");
const plugins = join(data, "plugins");
const copies = join(own, "native");
const ledgerFile = join(own, "native.json");
const home = "roamblocks-home";
const homePlugin = "dev.roamblocks.home";
const legacy = "v12";
// The page facet's file name: Pi finds every facet by file name and bundles what it finds.
const PAGE = "web.tsx";
// The facets that keep a plugin's后台: a plugin with one of them is never turned off, only made web-less.
const FACETS = ["server.ts", "worker.ts"];
// RoamBlocks' own plugin folders under `<data>/plugins` and the plugin ids they hold (Issue #43). Everything else
// there belongs to someone else. A folder that is not on this list is never read, copied or pointed anywhere.
const FOLDERS = [
	"roamblocks-bunny",
	"roamblocks-lead",
	"roamblocks-shell",
	"roamblocks-starter",
	"roamblocks-steps",
	"roamblocks-ui",
];
const IDS = [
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

const read = (path) => JSON.parse(readFileSync(path, "utf8"));
const put = (path, value) =>
	writeFileSync(path, JSON.stringify(value, null, 2) + "\n");
const same = (a, b) =>
	process.platform === "win32" ? a.toLowerCase() === b.toLowerCase() : a === b;
function pi(...a) {
	const result = spawnSync(
		process.execPath,
		[read(config).pi, "--dir", data, ...a],
		{
			encoding: "utf8",
			timeout: 300000,
			windowsHide: true,
			maxBuffer: 4 * 1024 * 1024,
		},
	);
	// Never print Pi's output: an ordinary start contains the owner's private sign-in link.
	if (result.status !== 0)
		throw Error("Pi 未完成该操作，退出码 " + result.status);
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
	const saved = existsSync(ledgerFile) ? read(ledgerFile) : {};
	return { folders: saved.folders ?? {}, switches: saved.switches ?? {} };
}
/**
 * The plugins that keep a后台: every RoamBlocks plugin carrying a server or worker facet, plus the coordinator.
 * A plugin that only had a page facet registers nothing once that facet is gone, and Pi stops listing it — that
 * costs no后台. These are the states the switch answers for and must not change.
 */
function kept() {
	const listed = new Map(rows().map((row) => [row.name, row.state]));
	const out = {};
	for (const folder of folders()) {
		for (const plugin of folder.plugins) {
			if (plugin.facets.length) out[plugin.name] = listed.get(plugin.name) ?? "absent";
		}
	}
	out[homePlugin] = listed.get(homePlugin) ?? "absent";
	return out;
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
/** The RoamBlocks plugin folders this installation links to, with the plugins each one really holds. */
function folders() {
	const found = [];
	for (const name of readdirSync(plugins).sort()) {
		if (!FOLDERS.includes(name)) continue;
		const path = join(plugins, name);
		const stat = lstatSync(path, { throwIfNoEntry: false });
		if (!stat) continue;
		let root = null;
		try {
			root = realpathSync(path);
		} catch {}
		const list = root ? inside(root) : [];
		found.push({
			name,
			path,
			link: stat.isSymbolicLink(),
			root,
			plugins: list,
			// A folder mixing in a plugin we do not ship is refused as a whole: a copy would carry it too.
			alien: list
				.filter((plugin) => !IDS.includes(plugin.name))
				.map((plugin) => plugin.name),
			page: list.some((plugin) => plugin.page),
		});
	}
	return found;
}

/** Copy an installed plugin folder, leaving out its page facets and any dependency link. */
function copy(from, to) {
	mkdirSync(to, { recursive: true });
	for (const name of readdirSync(from).sort()) {
		if (name === "node_modules" || name === PAGE) continue;
		const a = join(from, name);
		const b = join(to, name);
		const info = lstatSync(a);
		if (info.isSymbolicLink())
			throw Error("安装副本中有意外链接，未改动：" + name);
		if (info.isDirectory()) copy(a, b);
		else if (info.isFile()) copyFileSync(a, b);
	}
}
/** Where a plugin folder's replacement link is made: outside `<data>/plugins`, so Pi never sees two of them. */
const linkTemp = (name) => join(own, ".link-" + name);

/**
 * Point a plugin folder at another tree. The new link is made before the old one goes, so a link that cannot be
 * made never costs the old one; if moving it into place fails the original link is put back before reporting.
 */
function point(path, to, from) {
	const name = basename(path);
	const temp = linkTemp(name);
	mkdirSync(own, { recursive: true });
	// A leftover from a run that died mid-swap is ours by name; anything else on that name is not touched.
	const left = lstatSync(temp, { throwIfNoEntry: false });
	if (left) {
		if (!left.isSymbolicLink())
			throw Error("临时联接位置被占用，未改动：" + name);
		unlinkSync(temp);
	}
	try {
		symlinkSync(to, temp, "junction");
	} catch (e) {
		throw Error(
			"无法建立新联接，目录未改动：" +
				name +
				"（" +
				(e.code ?? e.message) +
				"）",
		);
	}
	try {
		unlinkSync(path);
	} catch (e) {
		rmSync(temp, { force: true });
		throw Error(
			"无法撤下原联接，目录未改动：" +
				name +
				"（" +
				(e.code ?? e.message) +
				"）",
		);
	}
	try {
		renameSync(temp, path);
	} catch (e) {
		rmSync(temp, { force: true });
		try {
			symlinkSync(from, path, "junction");
		} catch {
			throw Error(
				"联接替换失败，且未能恢复原联接，请把 " + name + " 指回 " + from,
			);
		}
		throw Error(
			"联接替换失败，已恢复原联接：" +
				name +
				"（" +
				(e.code ?? e.message) +
				"）",
		);
	}
}
/** Finish a swap that died between removing the old link and moving the new one into place. */
function settle(name, path) {
	if (lstatSync(path, { throwIfNoEntry: false })) return;
	const temp = linkTemp(name);
	if (lstatSync(temp, { throwIfNoEntry: false })?.isSymbolicLink())
		renameSync(temp, path);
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

/** Nothing moved: no plugin lost its后台 and no switch was written. */
function hold(expected) {
	const now = kept();
	const lost = [];
	const moved = [];
	for (const [name, state] of Object.entries(expected)) {
		const at = now[name] ?? "absent";
		if (at === state) continue;
		(state === "loaded" ? lost : moved).push(name + " " + state + " → " + at);
	}
	if (lost.length) throw Error("后台插件失效：" + lost.join("、"));
	if (moved.length) throw Error("插件开关被改动：" + moved.join("、"));
}

function collect(changed) {
	const listed = rows();
	const done = ledger();
	const byName = new Map(listed.map((row) => [row.name, row]));
	const report = {
		changed,
		plugins: {},
		folders: {},
		home: undefined,
		release: undefined,
		page: undefined,
		native: undefined,
	};
	for (const folder of folders()) {
		const entry = done.folders[folder.name];
		report.folders[folder.name] = {
			copy: Boolean(entry),
			from: entry?.from,
			link: folder.root,
		};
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
	report.native =
		!current.page &&
		Object.values(report.plugins).every((plugin) => !plugin.page);
	return report;
}

/** The checks a finished switch has to pass before it is reported: they run inside its transaction. */
function check(report, expected, requireNative) {
	if (!report.home.on || report.home.state !== "loaded")
		throw Error("协调服务未加载，请先核对安装状态");
	// `off` alone has to leave no page facet registered: a plugin that is on must not carry one.
	if (
		requireNative &&
		(!report.native ||
			Object.values(report.plugins).some(
				(plugin) => plugin.page && plugin.on !== false,
			))
	)
		throw Error("仍有界面插件在注册，界面未撤下");
	if (expected && Object.keys(expected).length) hold(expected);
}

/** Remove our copies folder, and only once nothing else lives in it. */
function dropCopies() {
	if (!existsSync(copies) || readdirSync(copies).length) return;
	rmdirSync(copies);
}

function off() {
	const current = installed();
	if (current.page)
		throw Error(
			current.version === legacy
				? "当前仍是旧工作台 v12，请先按 docs/原生Pi界面.md 安装原生版"
				: "当前安装的版本仍含页面，请先按 docs/原生Pi界面.md 激活原生版",
		);
	// A run that died mid-swap left a replacement link outside the plugins folder: finish that first.
	for (const name of FOLDERS) settle(name, join(plugins, name));
	const done = ledger();
	const todo = folders().filter(
		(folder) => !done.folders[folder.name] && folder.page,
	);
	for (const folder of todo) {
		if (!folder.root) throw Error("插件目录联接已失效，未改动：" + folder.name);
		if (folder.alien.length)
			throw Error(
				"插件目录混入了不属于 RoamBlocks 的插件，未改动：" +
					folder.name +
					"（" +
					folder.alien.join("、") +
					"）",
			);
		if (!folder.link)
			throw Error("插件目录不是联接，原件不能改动，请先核对：" + folder.name);
	}
	if (!todo.length) {
		const report = collect({ off: [], on: [] });
		check(report, done.switches, true);
		return report;
	}
	const expected = kept();
	// Copies first: no link moves until every copy is complete and is the installed tree minus its page facets.
	const built = [];
	try {
		for (const folder of todo) {
			const target = join(copies, folder.name);
			const building = target + ".building";
			rmSync(building, { recursive: true, force: true });
			copy(folder.root, building);
			rmSync(target, { recursive: true, force: true });
			renameSync(building, target);
			built.push(folder.name);
		}
	} catch (e) {
		for (const name of built)
			rmSync(join(copies, name), { recursive: true, force: true });
		for (const folder of todo)
			rmSync(join(copies, folder.name + ".building"), {
				recursive: true,
				force: true,
			});
		dropCopies();
		throw e;
	}
	const record = { folders: { ...done.folders }, switches: done.switches };
	if (!Object.keys(record.switches).length) record.switches = expected;
	const moved = [];
	try {
		for (const folder of todo) {
			const target = join(copies, folder.name);
			record.folders[folder.name] = {
				from: folder.root,
				copy: target,
				plugins: folder.plugins
					.filter((plugin) => plugin.page)
					.map((plugin) => plugin.name),
			};
			// Recorded before the link moves, so a run that dies here is still restored by `on`.
			put(ledgerFile, record);
			point(folder.path, target, folder.root);
			moved.push(folder.name);
		}
		apply();
		const report = collect({ off: todo.map((folder) => folder.name), on: [] });
		// The report is part of the switch: a page facet still registered, a lost后台 plugin or a switch that
		// moved undoes everything this run did.
		check(report, expected, true);
		return report;
	} catch (e) {
		const stuck = [];
		for (const folder of todo) {
			const name = folder.name;
			const entry = record.folders[name];
			if (!entry) continue;
			const path = join(plugins, name);
			let back = false;
			try {
				const now = lstatSync(path, { throwIfNoEntry: false });
				if (
					now &&
					existsSync(entry.copy) &&
					same(realpathSync(path), realpathSync(entry.copy))
				)
					point(path, entry.from, entry.copy);
				back =
					Boolean(lstatSync(path, { throwIfNoEntry: false })) &&
					same(realpathSync(path), entry.from);
			} catch {}
			// A folder is forgotten only once it is confirmed back on its original tree.
			if (back) delete record.folders[name];
			else stuck.push(name);
		}
		if (Object.keys(record.folders).length) put(ledgerFile, record);
		else if (existsSync(ledgerFile)) unlinkSync(ledgerFile);
		for (const folder of todo)
			if (!record.folders[folder.name])
				rmSync(join(copies, folder.name), { recursive: true, force: true });
		dropCopies();
		// A failed apply is why the switch is being undone; its second failure only hides the first.
		try {
			apply();
		} catch {}
		if (stuck.length)
			throw Error(
				"界面切换未完成，这些目录未还原：" +
					stuck.join("、") +
					"（记录已保留，重跑 on 继续恢复）",
			);
		throw e;
	}
}

function on() {
	const done = ledger();
	const entries = Object.entries(done.folders);
	if (!entries.length) {
		const report = collect({ off: [], on: [] });
		check(report, done.switches, false);
		return report;
	}
	// Preflight: nothing is touched unless every recorded folder is still a link of ours — on a copy, or already
	// back on its original tree by an earlier run that stopped there.
	const problems = [];
	for (const [name, entry] of entries) {
		const path = join(plugins, name);
		settle(name, path);
		const stat = lstatSync(path, { throwIfNoEntry: false });
		if (!stat) problems.push(name + "：目录已不在");
		else if (!stat.isSymbolicLink()) problems.push(name + "：已不是联接");
		else if (
			!same(realpathSync(path), entry.from) &&
			!(existsSync(entry.copy) && same(realpathSync(path), entry.copy))
		)
			problems.push(name + "：已被改动");
	}
	if (problems.length)
		throw Error("未恢复，记录已保留：" + problems.join("；"));
	for (const [name, entry] of entries) {
		const path = join(plugins, name);
		if (existsSync(entry.copy) && same(realpathSync(path), entry.copy))
			point(path, entry.from, entry.copy);
	}
	// The links are back on their original trees even if this throws: running `on` again only reloads and clears.
	apply();
	const report = collect({ off: [], on: entries.map(([name]) => name) });
	check(report, done.switches, false);
	// Links, hot reload and the report are all confirmed: the record goes, and only then the copies it names.
	if (existsSync(ledgerFile)) unlinkSync(ledgerFile);
	for (const [name] of entries)
		rmSync(join(copies, name), { recursive: true, force: true });
	dropCopies();
	return report;
}

try {
	if (action === "status") {
		const report = collect({ off: [], on: [] });
		// A read-only report says what Pi loads now; a switch that moved in the meantime is not its business.
		check(report, undefined, false);
		console.log(JSON.stringify(report, null, 2));
	} else if (action === "off" || action === "on") {
		console.log(JSON.stringify(action === "off" ? off() : on(), null, 2));
	} else throw Error("使用 off、on 或 status");
} catch (e) {
	console.error("界面切换未完成", e.message);
	process.exitCode = 1;
}

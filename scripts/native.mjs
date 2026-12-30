// Switch an installation between RoamBlocks' own interface and native Pi Roam (Issue #43).
//
//   node scripts/native.mjs off|on|status [--data <Pi data folder>]
//
// `off` turns off every plugin that registers RoamBlocks UI in the Pi host, through Pi's own switch. `on` turns
// them back on, which is what a rollback or a trial run needs. `status` changes nothing.
//
// This program edits no Pi file, plugin folder or release copy: it calls `pi-roam plugin off|on`, then reads
// `plugin list --json` back and reports what the Pi says. It refuses to call an installation native while the
// installed release still ships a page facet, because the Pi would still register RoamBlocks' own interface.
// `dev.roamblocks.home` stays on: its server, worker, listener and tools are the backend that remains, and the
// native release ships no page facet for it (see plugins/roamblocks-home/receipt.ts).
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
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
const legacy = "v12";

// Every plugin that registers UI in the Pi host: the nine legacy workbench plugins, the window shell, the Lead
// page, the counter sample, the transcript steps and the installed Bunny's session panel.
export const uiPlugins = [
	"dev.roamblocks.activity",
	"dev.roamblocks.composer",
	"dev.roamblocks.conversation",
	"dev.roamblocks.dock",
	"dev.roamblocks.frame",
	"dev.roamblocks.menus",
	"dev.roamblocks.navigation",
	"dev.roamblocks.panels",
	"dev.roamblocks.start",
	"dev.roamblocks.shell",
	"dev.roamblocks.lead",
	"dev.roamblocks.starter",
	"dev.roamblocks.steps",
	"dev.roamblocks.bunny",
];
export const homePlugin = "dev.roamblocks.home";
const home = "plugins/roamblocks-home";

const read = (path) => JSON.parse(readFileSync(path, "utf8"));
function pi(...a) {
	const result = spawnSync(process.execPath, [read(config).pi, "--dir", data, ...a], {
		encoding: "utf8",
		timeout: 120000,
		windowsHide: true,
		maxBuffer: 4 * 1024 * 1024,
	});
	// Never print Pi's output: an ordinary start contains the owner's private sign-in link.
	if (result.status !== 0) throw Error("Pi 未完成该操作，退出码 " + result.status);
	return result.stdout;
}
const rows = () => JSON.parse(pi("plugin", "list", "--json")).plugins;

// A release ships its own interface only through its page facet. Nothing else in the package draws in Pi.
export function shipsPage(manifest) {
	return Boolean(manifest?.files?.[`${home}/web.tsx`]);
}

/** The RoamBlocks UI plugins that are not yet where `native` wants them: off when native, on otherwise. */
export function pending(listed, native) {
	return listed
		.filter((row) => uiPlugins.includes(row.name))
		.filter((row) => (row.switch?.on !== false) === native)
		.map((row) => row.name)
		.sort();
}

function installed() {
	const state = read(join(base, "state.json"));
	if (state.current === legacy) return { version: legacy, shipsPage: true };
	return { version: state.current, shipsPage: shipsPage(read(join(base, state.current, "manifest.json"))) };
}

function report(native, changed) {
	const listed = rows();
	const ui = Object.fromEntries(
		uiPlugins
			.map((name) => listed.find((row) => row.name === name))
			.filter(Boolean)
			.sort((a, b) => a.name.localeCompare(b.name))
			.map((row) => [row.name, row.switch?.on === false ? "off" : (row.state ?? "on")]),
	);
	const current = installed();
	const loaded = listed.find((row) => row.name === homePlugin);
	const verdict = {
		switched: changed,
		ui,
		home: { state: loaded?.state, on: loaded?.switch?.on !== false },
		release: current.version,
		page: current.shipsPage,
		native: !current.shipsPage && uiPlugins.every((name) => !(name in ui) || ui[name] === "off"),
	};
	if (!verdict.home.on || verdict.home.state !== "loaded") throw Error("协调服务未加载，请先核对安装状态");
	if (native !== undefined && pending(listed, native).length)
		throw Error("界面插件未全部切换，请核对上方插件状态");
	console.log(JSON.stringify(verdict, null, 2));
}

try {
	if (action === "status") report(undefined, []);
	else if (action === "off" || action === "on") {
		const native = action === "off";
		if (native) {
			const current = installed();
			if (current.shipsPage)
				throw Error(
					current.version === legacy
						? "当前仍是旧工作台 v12，请先按 docs/原生Pi界面.md 安装原生版"
						: "当前安装的版本仍含页面，请先按 docs/原生Pi界面.md 激活原生版",
				);
		}
		const changed = pending(rows(), native);
		if (changed.length) pi("plugin", native ? "off" : "on", ...changed, "--only");
		report(native, changed);
	} else throw Error("使用 off、on 或 status");
} catch (e) {
	console.error("界面切换未完成", e.message);
	process.exitCode = 1;
}

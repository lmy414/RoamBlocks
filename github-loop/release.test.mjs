import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";

function installer(t) {
	const root = mkdtempSync(join(tmpdir(), "rb-release-"));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	for (const part of ["scripts", "plugins/roamblocks-home"])
		mkdirSync(join(root, part), { recursive: true });
	for (const name of [
		"scripts/release.mjs",
		"plugins/roamblocks-home/release.ts",
	])
		copyFileSync(new URL("../" + name, import.meta.url), join(root, name));
	return root;
}

test("the ordinary stage command cannot create a production candidate from a local branch", (t) => {
	const root = installer(t);
	const base = join(root, ".local", "rb-releases");
	const r = spawnSync(process.execPath, ["scripts/release.mjs", "stage"], {
		cwd: root,
		encoding: "utf8",
		windowsHide: true,
	});
	assert.equal(r.status, 1);
	assert.match(r.stderr, /ERR_ASSERTION/);
	assert.equal(existsSync(join(base, "state.json")), false);
	assert.equal(existsSync(join(base, "switch.lock")), false);
});

function installation(t, current) {
	const root = installer(t);
	const qa = join(root, ".local", "qa");
	mkdirSync(join(qa, "fixture"), { recursive: true });
	const base = join(qa, "rb-releases");
	const data = join(qa, "pi-roam");
	const plugins = join(data, "plugins");
	const home = join(data, "roamblocks");
	const config = join(home, "github-loop", "config.json");
	const state = join(base, "state.json");
	const digest = (text) => createHash("sha256").update(text).digest("hex");
	function write(file, value) {
		mkdirSync(dirname(file), { recursive: true });
		const text = typeof value === "string" ? value : JSON.stringify(value);
		writeFileSync(file, text);
		return digest(text);
	}
	function files(folder, entries) {
		return Object.fromEntries(
			Object.keys(entries)
				.sort()
				.map((name) => [name, write(join(folder, name), entries[name])]),
		);
	}
	// Simulate Pi's inventory and apply receipt inside the fixture. Run the actual installer.
	const pi = join(root, "fixture.mjs");
	const record = join(data, "server", "last-apply.json");
	mkdirSync(dirname(record), { recursive: true });
	write(
		pi,
		`import { writeFileSync } from "node:fs";
		import { join } from "node:path";
		if (process.argv[4] === "apply") {
			writeFileSync(join(process.argv[3], "server", "last-apply.json"), JSON.stringify({seq:1, restartNeeded:[], steps:[]}));
		} else if (process.argv.slice(-3).join(" ") === "plugin list --json") {
			console.log(JSON.stringify({plugins:[{name:"dev.roamblocks.bunny",state:"loaded"},{name:"dev.roamblocks.home",state:"loaded"}]}));
		} else process.exit(1);`,
	);
	const modules = join(root, ".local", "roam", "node_modules");
	mkdirSync(modules, { recursive: true });
	mkdirSync(base, { recursive: true });
	symlinkSync(modules, join(base, "node_modules"), "junction");
	write(join(home, "config.json"), {
		pi,
		modules: realpathSync(modules),
		project: join(qa, "fixture"),
	});
	mkdirSync(plugins, { recursive: true });
	const installed = {};
	for (const name of ["roamblocks-bunny", "roamblocks-ui"]) {
		const folder = join(root, "v12", name);
		const entries =
			name === "roamblocks-ui"
				? Object.fromEntries(
						Array.from({ length: 92 }, (_, i) => [`asset-${i}`, ""]),
					)
				: { "plugin.json": { version: "0.2.0" } };
		const hashes = files(folder, entries);
		if (name === "roamblocks-ui")
			write(join(folder, "..", "files.json"), hashes);
		installed[name] = {
			root: realpathSync(folder),
			digest: digest(JSON.stringify(hashes)),
		};
		symlinkSync(folder, join(plugins, name), "junction");
	}
	const builds = {};
	for (const version of ["0.3.10", "0.3.11", "0.3.12", "0.3.13"]) {
		const folder = join(base, version);
		const hashes = files(folder, {
			"coordinator/package.json": { version },
			"plugins/roamblocks-home/package.json": { version },
			"plugins/roamblocks-home/plugin.json": { version },
			...(["0.3.10", "0.3.11"].includes(version)
				? {}
				: { "plugins/roamblocks-home/listener.ts": "export {};" }),
		});
		builds[version] = write(join(folder, "manifest.json"), {
			version,
			files: hashes,
			sha256: digest(JSON.stringify(hashes)),
		});
		if (version === current) break;
	}
	const plugin = join(plugins, "roamblocks-home");
	const original = realpathSync(join(base, current, "plugins/roamblocks-home"));
	function run(binding, failure, previous) {
		symlinkSync(original, plugin, "junction");
		const initial = write(state, {
			current,
			previous,
			installed,
			builds,
			history: [],
		});
		if (binding === undefined) rmSync(config, { force: true });
		const grant = binding === undefined ? undefined : write(config, binding);
		const args = previous ? ["rollback", previous] : ["stage"];
		const result = spawnSync(
			process.execPath,
			["scripts/release.mjs", ...args, "--data", data],
			{
				cwd: root,
				encoding: "utf8",
				windowsHide: true,
			},
		);
		assert.equal(existsSync(join(base, "switch.lock")), false);
		if (grant) assert.equal(digest(readFileSync(config)), grant);
		else assert(!existsSync(config));
		if (failure) {
			assert.equal(result.status, 1);
			assert.match(result.stderr, failure);
			assert.doesNotMatch(result.stderr, /private binding/);
			assert.equal(digest(readFileSync(state)), initial);
			assert.equal(realpathSync(plugin), original);
			assert(!existsSync(record));
		} else {
			assert.equal(result.status, 0, result.stderr);
			assert.equal(JSON.parse(readFileSync(state)).current, previous);
			assert.equal(
				realpathSync(plugin),
				realpathSync(join(base, previous, "plugins/roamblocks-home")),
			);
			unlinkSync(record);
		}
		unlinkSync(plugin);
	}
	return {
		home,
		rollback: (previous, binding, failure) => run(binding, failure, previous),
		stage(next, binding, rejection) {
			write(
				join(root, "plugins/roamblocks-home/release.ts"),
				`export const release = {version: "${next}"};`,
			);
			// This fixture deliberately lacks plugin.ts. Only allowed preparations reach the source copy.
			run(binding, rejection ?? /ENOENT/);
			const candidates = readdirSync(base).filter((name) =>
				name.startsWith("candidate-"),
			);
			assert.equal(candidates.length, rejection ? 0 : 1);
			for (const name of candidates)
				rmSync(join(base, name), { recursive: true });
		},
	};
}

const active = { enabled: true, botId: "fixture" };
const paused = { ...active, enabled: false };

test("stage requires pause before the old installer can activate or automatically restore the main-chat listener", (t) => {
	const { stage } = installation(t, "0.3.11");
	stage("0.3.12", active, /cli\.mjs pause/);
	stage("0.3.13", paused, /ERR_ASSERTION/); // Cannot skip a patch even when paused.
	stage("0.3.12", paused);
	stage("0.3.12");
});

test("stage leaves an independent listener enabled across upgrades", (t) => {
	const { stage } = installation(t, "0.3.12");
	stage("0.3.13", active);
});

test("rollback to a release without a listener requires pause and preserves the original installation", (t) => {
	const { rollback, home } = installation(t, "0.3.13");
	rollback("0.3.10");
	rollback("0.3.10", active, /cli\.mjs pause/);
	rollback("v12", active, /cli\.mjs pause/);
	rollback("0.3.10", paused);
	rollback("0.3.11", active, /cli\.mjs pause/);
	rollback("0.3.11", paused);
	rollback("0.3.12", active);
	rollback("0.3.10", "invalid private binding", /无法核实 GitHub 监听状态/);
	// Pausing still cannot bypass the independent busy-session gate.
	const db = new DatabaseSync(join(home, "tasks.sqlite"));
	db.exec("CREATE TABLE book(id INTEGER PRIMARY KEY, data TEXT)");
	db.prepare("INSERT INTO book VALUES(1,?)").run(
		JSON.stringify({ turns: [{}], tasks: [] }),
	);
	db.close();
	rollback("0.3.10", paused, /ERR_ASSERTION/);
});

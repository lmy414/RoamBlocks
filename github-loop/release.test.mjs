import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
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

test("rollback to a release without a listener requires pause and preserves the original installation", (t) => {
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
	const modules = join(base, "node_modules");
	mkdirSync(modules, { recursive: true });
	write(join(home, "config.json"), { pi, modules: realpathSync(modules) });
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
	const current = "0.3.12";
	for (const version of ["0.3.10", "0.3.11", current]) {
		const folder = join(base, version);
		const hashes = files(folder, {
			"coordinator/package.json": { version },
			"plugins/roamblocks-home/package.json": { version },
			"plugins/roamblocks-home/plugin.json": { version },
			...(version === "0.3.10"
				? {}
				: { "plugins/roamblocks-home/listener.ts": "export {};" }),
		});
		builds[version] = write(join(folder, "manifest.json"), {
			version,
			files: hashes,
			sha256: digest(JSON.stringify(hashes)),
		});
	}
	const plugin = join(plugins, "roamblocks-home");
	const original = realpathSync(join(base, current, "plugins/roamblocks-home"));
	function rollback(previous, binding, failure) {
		symlinkSync(original, plugin, "junction");
		const initial = write(state, {
			current,
			previous,
			installed,
			builds,
			history: [],
		});
		const grant = binding === undefined ? undefined : write(config, binding);
		const result = spawnSync(
			process.execPath,
			["scripts/release.mjs", "rollback", previous, "--data", data],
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
	const active = { enabled: true, botId: "fixture" };
	const paused = { ...active, enabled: false };
	rollback("0.3.10");
	rollback("0.3.10", active, /cli\.mjs pause/);
	rollback("v12", active, /cli\.mjs pause/);
	rollback("0.3.10", paused);
	rollback("0.3.11", active);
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

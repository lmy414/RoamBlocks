// 界面切换回归（Issue #43）：用本机替身 Pi 核对 native.mjs 只调用插件开关、先核对原生版、只报告真实状态。
// 运行：node --test scripts/native.test.mjs
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const script = join(import.meta.dirname, "native.mjs");

// A stand-in for `pi-roam --dir <data> plugin ...`: it records every call and answers `plugin list --json` from a
// private JSON file, so the test reads back exactly what the switch asked the Pi to do.
const stand_in = `
import { readFileSync, writeFileSync, appendFileSync } from "node:fs";
import { join } from "node:path";
const args = process.argv.slice(2);
const dir = args[args.indexOf("--dir") + 1];
const rest = args.filter((a, i) => a !== "--dir" && args[i - 1] !== "--dir");
const file = join(dir, "rows.json");
const rows = JSON.parse(readFileSync(file, "utf8"));
appendFileSync(join(dir, "calls.txt"), rest.join(" ") + "\\n");
if (rest[0] === "plugin" && rest[1] === "list") {
	process.stdout.write(JSON.stringify({ v: 1, plugins: rows }));
} else if (rest[0] === "plugin" && (rest[1] === "off" || rest[1] === "on")) {
	const names = rest.slice(2).filter((a) => !a.startsWith("--"));
	const on = rest[1] === "on";
	if (process.env.RB_NATIVE_FAIL) process.exit(1);
	for (const row of rows) if (names.includes(row.name)) row.switch = { kind: "free", on, from: "owner" };
	writeFileSync(file, JSON.stringify(rows, null, 2));
} else process.exit(2);
`;

const ui = [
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
	"dev.roamblocks.bunny",
];

function row(name, on = true, state = "loaded") {
	return { name, origin: "yours", switch: { kind: "free", on, from: "default" }, state, requires: [], needs: [] };
}

/** An installation with a stand-in Pi, a current release and the plugin switches its page facet needs. */
function installation(t, { page = false, on = true, versions = ui, home = "loaded", current = "0.3.17" } = {}) {
	const root = mkdtempSync(join(tmpdir(), "rb-native-"));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	const data = join(root, ".local", "pi-roam");
	mkdirSync(join(data, "roamblocks"), { recursive: true });
	writeFileSync(join(data, "stand-in.mjs"), stand_in);
	writeFileSync(join(data, "roamblocks", "config.json"), JSON.stringify({ pi: join(data, "stand-in.mjs") }));
	writeFileSync(
		join(data, "rows.json"),
		JSON.stringify([row("dev.roamblocks.home", true, home), ...versions.map((name) => row(name, on))], null, 2),
	);
	const base = join(root, ".local", "rb-releases");
	if (current !== "v12") {
		const manifest = { version: current, files: { "plugins/roamblocks-home/server.ts": "x" } };
		if (page) manifest.files["plugins/roamblocks-home/web.tsx"] = "x";
		mkdirSync(join(base, current), { recursive: true });
		writeFileSync(join(base, current, "manifest.json"), JSON.stringify(manifest, null, 2));
	} else mkdirSync(base, { recursive: true });
	writeFileSync(join(base, "state.json"), JSON.stringify({ current, previous: "0.3.16", history: [] }, null, 2));
	const calls = () => {
		try {
			return readFileSync(join(data, "calls.txt"), "utf8").trim().split("\n").filter(Boolean);
		} catch {
			return [];
		}
	};
	const run = (...args) => {
		const result = spawnSync(process.execPath, [script, ...args, "--data", data], {
			encoding: "utf8",
			windowsHide: true,
			timeout: 60000,
		});
		return { status: result.status, out: result.stdout, err: result.stderr, calls: calls() };
	};
	const states = () =>
		Object.fromEntries(JSON.parse(readFileSync(join(data, "rows.json"), "utf8")).map((r) => [r.name, r.switch.on]));
	return { root, data, run, calls, states };
}

test("一个仍带页面的发布不算原生版，切换不做任何改动", (t) => {
	const { run } = installation(t, { page: true });
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /仍含页面/);
	assert.deepEqual(result.calls, []);
});

test("旧工作台 v12 没有发布清单，切换同样拒绝", (t) => {
	const { run } = installation(t, { current: "v12" });
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /旧工作台 v12/);
	assert.deepEqual(result.calls, []);
});

test("off 只停用界面插件，保留 home，并报告真实的插件状态", (t) => {
	const { run, states } = installation(t);
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	const report = JSON.parse(result.out);
	assert.equal(report.release, "0.3.17");
	assert.equal(report.page, false);
	assert.equal(report.native, true);
	assert.deepEqual(report.switched, [...ui].sort());
	assert.deepEqual(report.home, { state: "loaded", on: true });
	for (const name of ui) assert.equal(states()[name], false, name);
	assert.equal(states()["dev.roamblocks.home"], true);
});

test("off 只调用一次插件开关，名称和 --only 都写在命令里", (t) => {
	const { run } = installation(t);
	const result = run("off");
	assert.deepEqual(result.calls, ["plugin list --json", "plugin off " + [...ui].sort().join(" ") + " --only", "plugin list --json"]);
});

test("未安装的界面插件不写进命令", (t) => {
	const { run } = installation(t, { versions: ["dev.roamblocks.shell", "dev.roamblocks.lead"] });
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	assert.equal(result.calls[1], "plugin off dev.roamblocks.lead dev.roamblocks.shell --only");
	assert.deepEqual(JSON.parse(result.out).ui, { "dev.roamblocks.lead": "off", "dev.roamblocks.shell": "off" });
});

test("on 恢复全部界面插件，是回退需要的反向操作", (t) => {
	const { run, states } = installation(t, { on: false });
	const result = run("on");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(JSON.parse(result.out).switched, [...ui].sort());
	for (const name of ui) assert.equal(states()[name], true, name);
	assert.deepEqual(result.calls[1], "plugin on " + [...ui].sort().join(" ") + " --only");
});

test("已经是原生状态时 off 不重复切换", (t) => {
	const { run } = installation(t, { on: false });
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(result.calls, ["plugin list --json", "plugin list --json"]);
	assert.deepEqual(JSON.parse(result.out).switched, []);
	assert.equal(JSON.parse(result.out).native, true);
});

test("status 不切换也不改插件状态", (t) => {
	const { run, states } = installation(t);
	const result = run("status");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(result.calls, ["plugin list --json"]);
	assert.deepEqual(JSON.parse(result.out).switched, []);
	assert.equal(JSON.parse(result.out).native, false);
	for (const name of ui) assert.equal(states()[name], true, name);
});

test("协调服务未加载时不报告成功", (t) => {
	const { run } = installation(t, { home: "off" });
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /协调服务未加载/);
});

test("Pi 拒绝切换时报错退出，不把失败写成已切换", (t) => {
	const { run, states } = installation(t);
	const real = process.env.RB_NATIVE_FAIL;
	process.env.RB_NATIVE_FAIL = "1";
	t.after(() => {
		if (real === undefined) delete process.env.RB_NATIVE_FAIL;
		else process.env.RB_NATIVE_FAIL = real;
	});
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /退出码 1/);
	assert.equal(states()["dev.roamblocks.shell"], true);
});

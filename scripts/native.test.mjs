// 界面切换回归（Issue #43）：用本机替身 Pi 核对 native.mjs 只改插件目录联接，不写插件开关，也不改原件。
// 运行：node --test scripts/native.test.mjs
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
	existsSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readdirSync,
	readFileSync,
	realpathSync,
	rmSync,
	statSync,
	symlinkSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const script = join(import.meta.dirname, "native.mjs");

// A stand-in for `pi-roam --dir <data> …`: it records every call, answers `plugin list --json` from a private JSON
// file and writes the apply receipt a real Pi writes, so the test reads back exactly what the switch asked for.
const stand_in = `
import { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const args = process.argv.slice(2);
const dir = args[args.indexOf("--dir") + 1];
const rest = args.filter((a, i) => a !== "--dir" && args[i - 1] !== "--dir");
appendFileSync(join(dir, "calls.txt"), rest.join(" ") + "\\n");
if (rest[0] === "plugin" && rest[1] === "list") {
	// rows-after.json describes the plugins once an apply has reloaded them: what a broken facet looks like.
	const after = join(dir, "rows-after.json");
	const rows = existsSync(after) && existsSync(join(dir, "server", "last-apply.json")) ? after : join(dir, "rows.json");
	process.stdout.write(JSON.stringify({ v: 1, plugins: JSON.parse(readFileSync(rows, "utf8")) }));
} else if (rest[0] === "apply") {
	if (process.env.RB_NATIVE_APPLY_FAIL) process.exit(1);
	mkdirSync(join(dir, "server"), { recursive: true });
	const failed = process.env.RB_NATIVE_APPLY_FAILED ? ["dev.roamblocks.bunny"] : [];
	writeFileSync(join(dir, "server", "last-apply.json"), JSON.stringify({
		seq: 1, stopped: null, restartNeeded: [],
		steps: [{ name: "server", hosts: [{ kind: "reloaded", host: "server", failed }] }],
	}));
} else if (rest[0] === "plugin" && (rest[1] === "off" || rest[1] === "on")) {
	// Writing a switch here would mean turning a whole plugin off — the switch must never do that.
	process.exit(3);
} else process.exit(2);
`;

const row = (name, state = "loaded") => ({
	name,
	origin: "yours",
	switch: { kind: "free", on: state !== "off", from: "default" },
	state,
});

/**
 * One installed plugin folder. `facets` are the files the folder holds: `web.tsx` is the page facet, `server.ts`
 * and `worker.ts` the后台 ones.
 */
function plugin(root, dir, name, facets) {
	const home = join(root, dir);
	mkdirSync(home, { recursive: true });
	writeFileSync(
		join(home, "plugin.json"),
		JSON.stringify({ name, version: "0.1.0", title: name, description: name }),
	);
	writeFileSync(join(home, "README.md"), "# " + name + "\n");
	for (const facet of facets)
		writeFileSync(join(home, facet), `// ${facet} of ${name}\n`);
	return { name, dir, home, facets };
}

/** An installation with a stand-in Pi, a release, and the plugin folders the formal installation links to. */
function installation(
	t,
	{
		page = false,
		current = "0.3.17",
		home = "loaded",
		off = [],
		alien = false,
		third = false,
	} = {},
) {
	const root = mkdtempSync(join(tmpdir(), "rb-native-"));
	t.after(() => rmSync(root, { recursive: true, force: true }));
	const data = join(root, ".local", "pi-roam");
	mkdirSync(join(data, "roamblocks"), { recursive: true });
	mkdirSync(join(data, "plugins"), { recursive: true });
	writeFileSync(join(data, "stand-in.mjs"), stand_in);
	writeFileSync(
		join(data, "roamblocks", "config.json"),
		JSON.stringify({ pi: join(data, "stand-in.mjs") }),
	);

	// The installed originals live outside the Pi's folder: the main tree's plugins and two release copies.
	const sources = join(root, "sources");
	const mixed = plugin(sources, "roamblocks-bunny", "dev.roamblocks.bunny", [
		"web.tsx",
		"server.ts",
		"worker.ts",
		"tools.ts",
		"board.tsx",
	]);
	const lead = plugin(sources, "roamblocks-lead", "dev.roamblocks.lead", [
		"web.tsx",
		"server.ts",
		"bots.ts",
	]);
	const shell = plugin(sources, "roamblocks-shell", "dev.roamblocks.shell", [
		"web.tsx",
		"rail.tsx",
	]);
	const repository = join(sources, "roamblocks-ui");
	plugin(repository, "sidebar", "dev.roamblocks.navigation", [
		"web.tsx",
		"server.ts",
		"groups.ts",
	]);
	plugin(repository, "frame", "dev.roamblocks.frame", ["web.tsx", "title.tsx"]);
	writeFileSync(
		join(repository, "package.json"),
		JSON.stringify({ chord: { plugins: ["sidebar", "frame"] } }),
	);
	// A dependency link is what a copy leaves out, so it is never walked.
	mkdirSync(join(sources, "node_modules", "left-pad"), { recursive: true });
	symlinkSync(
		join(sources, "node_modules"),
		join(shell.home, "node_modules"),
		"junction",
	);

	const folders = [
		"roamblocks-bunny",
		"roamblocks-lead",
		"roamblocks-shell",
		"roamblocks-ui",
	];
	for (const name of folders)
		symlinkSync(join(sources, name), join(data, "plugins", name), "junction");
	// Someone else's plugin: a page of its own, in a folder RoamBlocks does not own.
	if (third)
		plugin(sources, "acme-panel", "com.acme.panel", ["web.tsx", "server.ts"]);
	if (third)
		symlinkSync(
			join(sources, "acme-panel"),
			join(data, "plugins", "acme-panel"),
			"junction",
		);
	// A RoamBlocks folder that also carries a plugin we do not ship: copying it would carry that one too.
	if (alien)
		plugin(join(sources, "roamblocks-shell"), "vendor", "com.acme.vendor", [
			"web.tsx",
		]);
	writeFileSync(
		join(data, "rows.json"),
		JSON.stringify(
			[
				row("dev.roamblocks.home", home),
				row(
					"dev.roamblocks.bunny",
					off.includes("dev.roamblocks.bunny") ? "off" : "loaded",
				),
				row("dev.roamblocks.lead"),
				row("dev.roamblocks.shell"),
				row("dev.roamblocks.navigation"),
				row("dev.roamblocks.frame"),
			],
			null,
			2,
		),
	);

	const base = join(root, ".local", "rb-releases");
	if (current !== "v12") {
		const manifest = {
			version: current,
			files: { "plugins/roamblocks-home/server.ts": "x" },
		};
		if (page) manifest.files["plugins/roamblocks-home/web.tsx"] = "x";
		mkdirSync(join(base, current), { recursive: true });
		writeFileSync(
			join(base, current, "manifest.json"),
			JSON.stringify(manifest, null, 2),
		);
	} else mkdirSync(base, { recursive: true });
	writeFileSync(
		join(base, "state.json"),
		JSON.stringify({ current, previous: "0.3.16", history: [] }, null, 2),
	);

	const calls = () => {
		try {
			return readFileSync(join(data, "calls.txt"), "utf8")
				.trim()
				.split("\n")
				.filter(Boolean);
		} catch {
			return [];
		}
	};
	const run = (...args) => {
		rmSync(join(data, "calls.txt"), { force: true });
		const result = spawnSync(
			process.execPath,
			[script, ...args, "--data", data],
			{
				encoding: "utf8",
				windowsHide: true,
				timeout: 60000,
			},
		);
		return {
			status: result.status,
			out: result.stdout,
			err: result.stderr,
			calls: calls(),
		};
	};
	/** What Pi loads for a folder right now, and what the installed original is. */
	const links = () =>
		Object.fromEntries(
			folders.map((name) => [
				name,
				{
					now: realpathSync(join(data, "plugins", name)),
					original: realpathSync(join(sources, name)),
					link: lstatSync(join(data, "plugins", name)).isSymbolicLink(),
				},
			]),
		);
	/** What Pi reports for the plugins once the next apply has reloaded them. */
	const after = (list) =>
		writeFileSync(join(data, "rows-after.json"), JSON.stringify(list, null, 2));
	return {
		root,
		data,
		run,
		calls,
		links,
		sources,
		mixed,
		lead,
		shell,
		repository,
		after,
	};
}

/** Every file of a folder, as name → content digest: the originals must stay exactly as they were. */
function digest(root) {
	const files = {};
	const walk = (dir, prefix) => {
		for (const name of readdirSync(dir).sort()) {
			const path = join(dir, name);
			const stat = lstatSync(path);
			if (stat.isSymbolicLink()) continue;
			if (stat.isDirectory()) walk(path, prefix + name + "/");
			else
				files[prefix + name] = createHash("sha256")
					.update(readFileSync(path))
					.digest("hex");
		}
	};
	walk(root, "");
	return files;
}

test("一个仍带页面的发布不算原生版，切换不做任何改动", (t) => {
	const { run, links, data } = installation(t, {
		page: true,
		current: "0.3.16",
	});
	const before = links();
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /仍含页面/);
	assert.deepEqual(result.calls, []);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
});

test("旧工作台 v12 没有发布清单，切换同样拒绝", (t) => {
	const { run, data } = installation(t, { current: "v12" });
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /旧工作台 v12/);
	assert.deepEqual(result.calls, []);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
});

test("off 只撤下页面面：每个文件夹都指向不含 web.tsx 的副本，原件一字未改", (t) => {
	const { run, links, sources, data } = installation(t);
	const originals = Object.fromEntries(
		[
			"roamblocks-bunny",
			"roamblocks-lead",
			"roamblocks-shell",
			"roamblocks-ui",
		].map((name) => [name, digest(join(sources, name))]),
	);
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	const report = JSON.parse(result.out);
	assert.equal(report.release, "0.3.17");
	assert.equal(report.page, false);
	assert.equal(report.native, true);
	assert.deepEqual(report.changed.off, [
		"roamblocks-bunny",
		"roamblocks-lead",
		"roamblocks-shell",
		"roamblocks-ui",
	]);
	// Every folder still has a plugin, none of them registers a page, and the后台面 are all still there.
	assert.equal(report.plugins["dev.roamblocks.bunny"].page, false);
	assert.deepEqual(report.plugins["dev.roamblocks.bunny"].facets, [
		"server.ts",
		"worker.ts",
	]);
	assert.deepEqual(report.plugins["dev.roamblocks.lead"].facets, ["server.ts"]);
	assert.deepEqual(report.plugins["dev.roamblocks.navigation"].facets, [
		"server.ts",
	]);
	for (const name of Object.keys(report.plugins))
		assert.equal(report.plugins[name].state, "loaded", name);
	const now = links();
	for (const [name, link] of Object.entries(now)) {
		assert.equal(link.link, true, name);
		assert.notEqual(link.now, link.original, name);
		assert.equal(link.now, join(data, "roamblocks", "native", name), name);
		// The copy holds the installed files, minus the page facet and the dependency link.
		const copy = digest(link.now);
		const original = originals[name];
		assert.deepEqual(
			Object.keys(copy).sort(),
			Object.keys(original)
				.filter((f) => !f.endsWith("web.tsx"))
				.sort(),
		);
		for (const file of Object.keys(copy))
			assert.equal(copy[file], original[file], file);
		assert.deepEqual(
			digest(join(sources, name)),
			original,
			"原件被改动：" + name,
		);
	}
});

test("off 不写任何插件开关，服务端和 worker 面照旧加载", (t) => {
	const { run, data } = installation(t, { off: ["dev.roamblocks.bunny"] });
	const rows = readFileSync(join(data, "rows.json"), "utf8");
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	// 只有热载和读清单，没有任何 plugin off/on：混合插件不是靠停用整个插件撤下的。
	assert(
		!result.calls.some((call) => /^plugin (off|on)/.test(call)),
		JSON.stringify(result.calls),
	);
	assert(result.calls.includes("apply"), JSON.stringify(result.calls));
	assert.equal(readFileSync(join(data, "rows.json"), "utf8"), rows);
	const report = JSON.parse(result.out);
	assert.equal(report.plugins["dev.roamblocks.bunny"].state, "off");
	assert.equal(report.plugins["dev.roamblocks.bunny"].on, false);
	assert.equal(report.plugins["dev.roamblocks.bunny"].page, false);
	assert.equal(report.plugins["dev.roamblocks.lead"].state, "loaded");
});

test("已经是原生状态时 off 不重复复制，也不重复热载", (t) => {
	const { run, links } = installation(t);
	assert.equal(run("off").status, 0);
	const before = links();
	const again = run("off");
	assert.equal(again.status, 0, again.err);
	assert.deepEqual(JSON.parse(again.out).changed.off, []);
	assert(!again.calls.includes("apply"), JSON.stringify(again.calls));
	assert.deepEqual(links(), before);
});

test("on 把链接换回原件、删掉副本和记录，且不写任何插件开关", (t) => {
	const { run, links, data } = installation(t, {
		off: ["dev.roamblocks.bunny"],
	});
	assert.equal(run("off").status, 0);
	const rows = readFileSync(join(data, "rows.json"), "utf8");
	const result = run("on");
	assert.equal(result.status, 0, result.err);
	const report = JSON.parse(result.out);
	assert.deepEqual(report.changed.on, [
		"roamblocks-bunny",
		"roamblocks-lead",
		"roamblocks-shell",
		"roamblocks-ui",
	]);
	assert(
		!result.calls.some((call) => /^plugin (off|on)/.test(call)),
		JSON.stringify(result.calls),
	);
	assert(result.calls.includes("apply"), JSON.stringify(result.calls));
	for (const [name, link] of Object.entries(links()))
		assert.equal(link.now, link.original, name);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
	assert.equal(readFileSync(join(data, "rows.json"), "utf8"), rows);
	// 先前就停用的插件回到停用：回退只把链接恢复，从不动开关。
	assert.equal(report.plugins["dev.roamblocks.bunny"].state, "off");
	assert.equal(report.plugins["dev.roamblocks.lead"].state, "loaded");
	assert.equal(report.native, false);
});

test("没有副本时 on 什么也不做：不复制、不热载、不改链接", (t) => {
	const { run, links } = installation(t);
	const before = links();
	const result = run("on");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(JSON.parse(result.out).changed.on, []);
	assert.deepEqual(result.calls, ["plugin list --json"]);
	assert.deepEqual(links(), before);
});

test("status 只读：不复制、不热载、不改链接", (t) => {
	const { run, links } = installation(t);
	const before = links();
	const result = run("status");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(result.calls, ["plugin list --json"]);
	const report = JSON.parse(result.out);
	assert.equal(report.native, false);
	assert.equal(report.page, false);
	assert.equal(report.plugins["dev.roamblocks.bunny"].page, true);
	assert.deepEqual(links(), before);
});

test("安装目录不是联接时不接管，原件不动", (t) => {
	const { run, data, sources } = installation(t);
	// 一个直接放在插件目录里的实体文件夹：它本身就是原件，切换不能改它。
	const before = digest(join(data, "plugins", "roamblocks-shell"));
	rmSync(join(data, "plugins", "roamblocks-shell"), {
		recursive: true,
		force: true,
	});
	mkdirSync(join(data, "plugins", "roamblocks-shell"));
	for (const name of readdirSync(join(sources, "roamblocks-shell"))) {
		if (name === "node_modules") continue;
		writeFileSync(
			join(data, "plugins", "roamblocks-shell", name),
			readFileSync(join(sources, "roamblocks-shell", name)),
		);
	}
	const own = digest(join(data, "plugins", "roamblocks-shell"));
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /不是联接/);
	assert.deepEqual(result.calls, []);
	assert.deepEqual(digest(join(data, "plugins", "roamblocks-shell")), own);
	assert.ok(Object.keys(own).length > 0 && Object.keys(before).length > 0);
});

test("热载失败时把链接换回去，不留下指向副本的安装", (t) => {
	const { run, links, data } = installation(t);
	const before = links();
	const real = process.env.RB_NATIVE_APPLY_FAIL;
	process.env.RB_NATIVE_APPLY_FAIL = "1";
	t.after(() => {
		if (real === undefined) delete process.env.RB_NATIVE_APPLY_FAIL;
		else process.env.RB_NATIVE_APPLY_FAIL = real;
	});
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /退出码 1/);
	for (const [name, link] of Object.entries(links()))
		assert.equal(link.now, link.original, name);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
});

test("热载有失败主机时不算切换成功", (t) => {
	const { run, links } = installation(t);
	const real = process.env.RB_NATIVE_APPLY_FAILED;
	process.env.RB_NATIVE_APPLY_FAILED = "1";
	t.after(() => {
		if (real === undefined) delete process.env.RB_NATIVE_APPLY_FAILED;
		else process.env.RB_NATIVE_APPLY_FAILED = real;
	});
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /未完整热载/);
	for (const [name, link] of Object.entries(links()))
		assert.equal(link.now, link.original, name);
});

test("协调服务未加载时不报告成功", (t) => {
	const { run } = installation(t, { home: "off" });
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /协调服务未加载/);
});

test("off 之后副本仍带页面面时拒绝报告成功", (t) => {
	const { run, data } = installation(t);
	assert.equal(run("off").status, 0);
	// 有人把页面面放回副本：切换必须如实报错，而不是说已经是原生界面。
	writeFileSync(
		join(data, "roamblocks", "native", "roamblocks-lead", "web.tsx"),
		"export default undefined;\n",
	);
	const result = run("status");
	assert.equal(result.status, 0, result.err);
	assert.equal(JSON.parse(result.out).native, false);
	assert.equal(
		JSON.parse(result.out).plugins["dev.roamblocks.lead"].page,
		true,
	);
});

test("off 遇到副本里的意外链接就停手", (t) => {
	const { run, sources } = installation(t);
	symlinkSync(
		join(sources, "node_modules"),
		join(sources, "roamblocks-lead", "linked"),
		"junction",
	);
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /意外链接/);
	assert.equal(
		statSync(join(sources, "roamblocks-lead", "server.ts")).isFile(),
		true,
	);
});

// --- 归属：只碰 RoamBlocks 自己的目录，且只碰插件 ID 全都在自己清单里的目录（Issue #43 复核）---

test("第三方插件目录完全不碰，哪怕它也带页面面", (t) => {
	const { run, data, sources } = installation(t, { third: true });
	const third = join(data, "plugins", "acme-panel");
	const before = {
		link: realpathSync(third),
		files: digest(realpathSync(third)),
	};
	assert.ok(Object.keys(before.files).length > 0);
	const result = run("off");
	assert.equal(result.status, 0, result.err);
	const report = JSON.parse(result.out);
	assert.equal(report.folders["acme-panel"], undefined);
	assert.equal(report.plugins["com.acme.panel"], undefined);
	// 它的联接、它的文件都没变，也没有为它建副本或写记录。
	assert.equal(realpathSync(third), before.link);
	assert.deepEqual(digest(realpathSync(third)), before.files);
	assert(!existsSync(join(data, "roamblocks", "native", "acme-panel")));
	const ledger = JSON.parse(
		readFileSync(join(data, "roamblocks", "native.json"), "utf8"),
	);
	assert.deepEqual(Object.keys(ledger.folders).sort(), [
		"roamblocks-bunny",
		"roamblocks-lead",
		"roamblocks-shell",
		"roamblocks-ui",
	]);
	assert.deepEqual(digest(join(sources, "acme-panel")), before.files);
});

test("RoamBlocks 目录里混入别的插件时整体拒绝，一个联接都不动", (t) => {
	const { run, data, links } = installation(t, { alien: true });
	const before = links();
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /混入了不属于 RoamBlocks 的插件/);
	assert.deepEqual(result.calls, []);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
});

// --- 事务：联接、台账与副本的失败恢复（Issue #43 复核）---

test("新联接建不起来时不丢原联接，前面的目录也退回原位", (t) => {
	const { run, data, links } = installation(t);
	const before = links();
	// 第二个目录的临时联接位置被占：它前面的目录已经换过，也必须退回去，原联接一个都不能丢。
	writeFileSync(
		join(data, "roamblocks", ".link-roamblocks-lead"),
		"occupied\n",
	);
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /临时联接位置被占用/);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
});

test("热载后有后台插件失效就整体回退，联接与副本都退回", (t) => {
	const { run, data, links, after } = installation(t);
	const before = links();
	after([
		row("dev.roamblocks.home"),
		row("dev.roamblocks.bunny"),
		row("dev.roamblocks.lead", "failed"),
		row("dev.roamblocks.shell"),
		row("dev.roamblocks.navigation"),
		row("dev.roamblocks.frame"),
	]);
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /后台插件失效：dev\.roamblocks\.lead/);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
});

test("热载后有插件被打开同样回退：切换不写开关", (t) => {
	const { run, data, links, after } = installation(t, {
		off: ["dev.roamblocks.bunny"],
	});
	const before = links();
	after([
		row("dev.roamblocks.home"),
		row("dev.roamblocks.bunny", "loaded"),
		row("dev.roamblocks.lead"),
		row("dev.roamblocks.shell"),
		row("dev.roamblocks.navigation"),
		row("dev.roamblocks.frame"),
	]);
	const result = run("off");
	assert.equal(result.status, 1);
	assert.match(result.err, /插件开关被改动：dev\.roamblocks\.bunny/);
	assert.deepEqual(links(), before);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
});

test("on 接着上一次中断的恢复继续，恢复完才清账", (t) => {
	const { run, data, links } = installation(t);
	assert.equal(run("off").status, 0);
	const ledger = JSON.parse(
		readFileSync(join(data, "roamblocks", "native.json"), "utf8"),
	);
	// 上一次 on 恢复到一半就断了：一个目录已经回到原件，其余还在副本上，记录与副本都还在。
	const name = "roamblocks-lead";
	const path = join(data, "plugins", name);
	unlinkSync(path);
	symlinkSync(ledger.folders[name].from, path, "junction");
	const result = run("on");
	assert.equal(result.status, 0, result.err);
	assert.deepEqual(JSON.parse(result.out).changed.on.sort(), [
		"roamblocks-bunny",
		"roamblocks-lead",
		"roamblocks-shell",
		"roamblocks-ui",
	]);
	for (const [folder, link] of Object.entries(links()))
		assert.equal(link.now, link.original, folder);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
});

test("上一个进程在撤下旧联接后中断，on 把留在外面的替换联接放回去再完成", (t) => {
	const { run, data, links } = installation(t);
	assert.equal(run("off").status, 0);
	const ledger = JSON.parse(
		readFileSync(join(data, "roamblocks", "native.json"), "utf8"),
	);
	const name = "roamblocks-bunny";
	const path = join(data, "plugins", name);
	// 插件目录不见了，替换联接还留在外面，等着被放回去。
	unlinkSync(path);
	symlinkSync(
		ledger.folders[name].copy,
		join(data, "roamblocks", ".link-" + name),
		"junction",
	);
	const result = run("on");
	assert.equal(result.status, 0, result.err);
	for (const [folder, link] of Object.entries(links()))
		assert.equal(link.now, link.original, folder);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
});

test("有目录被别人改动时 on 停手并留着记录，改回来还能继续", (t) => {
	const { run, data, links } = installation(t);
	assert.equal(run("off").status, 0);
	const ledger = JSON.parse(
		readFileSync(join(data, "roamblocks", "native.json"), "utf8"),
	);
	const name = "roamblocks-shell";
	const path = join(data, "plugins", name);
	const before = links();
	const other = join(data, "elsewhere");
	mkdirSync(other, { recursive: true });
	unlinkSync(path);
	symlinkSync(other, path, "junction");
	const refused = run("on");
	assert.equal(refused.status, 1);
	assert.match(refused.err, /已被改动/);
	// 记录与副本都还在：谁也没被清掉，改回来重跑就能接着做完。
	assert(existsSync(join(data, "roamblocks", "native.json")));
	assert(existsSync(join(data, "roamblocks", "native", name)));
	assert.deepEqual(links()["roamblocks-bunny"], before["roamblocks-bunny"]);
	assert.equal(realpathSync(join(data, "plugins", name)), realpathSync(other));
	unlinkSync(path);
	symlinkSync(ledger.folders[name].copy, path, "junction");
	const again = run("on");
	assert.equal(again.status, 0, again.err);
	for (const [folder, link] of Object.entries(links()))
		assert.equal(link.now, link.original, folder);
	assert(!existsSync(join(data, "roamblocks", "native.json")));
	assert(!existsSync(join(data, "roamblocks", "native")));
});

import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { openIsolatedRun as openBound, readIsolatedRuns } from "./isolated-runs.ts";

const scope = { owner: "owner-1", root: "root-1", botId: "bot-1", projectId: "project-1" };
const PORT = 19138;
const uuid = (n: number) => `${String(n).padStart(8, "0")}-1111-4222-8333-${String(n).padStart(12, "0")}`;
// 真实情况：同一个会话的 session 与 workspace 是同一个 id。
const entry = (n: number, over: Record<string, unknown> = {}) => ({
	id: `run-${n}`,
	issue: 28,
	label: `#28 侧栏监听 ${n}`,
	session: uuid(n),
	workspace: uuid(n),
	...over,
});
const registry = (runs: unknown[], over: Record<string, unknown> = {}) => ({
	version: 1,
	owner: scope.owner,
	root: scope.root,
	botId: scope.botId,
	projectId: scope.projectId,
	port: PORT,
	runs,
	...over,
});
const status = (n: number, over: Record<string, unknown> = {}) => ({
	version: 1,
	id: `run-${n}`,
	session: uuid(n),
	workspace: uuid(n),
	port: PORT,
	state: "working",
	observedAt: Date.now(),
	...over,
});

function openIsolatedRun(data: string, target: typeof scope, id: string) {
	const row = readIsolatedRuns(data, target).find((item) => item.id === id);
	return openBound(data, target, id, row?.binding ?? "");
}

function fixture(t: TestContext) {
	const data = realpathSync(mkdtempSync(join(tmpdir(), "isolated-runs-")));
	const home = join(data, "roamblocks");
	const dir = join(home, "isolated-runs");
	mkdirSync(dir, { recursive: true });
	t.after(() => rmSync(data, { recursive: true, force: true, maxRetries: 4 }));
	return {
		data,
		home,
		dir,
		registry: (doc: unknown) => writeFileSync(join(home, "isolated-runs.json"), JSON.stringify(doc)),
		/** 撤销凭据：<登记键>.json，凭据先落盘，清单被并发写回也按它压制。 */
		revoked: (id: string, doc: unknown) => {
			mkdirSync(join(home, "isolated-revoked"), { recursive: true });
			writeFileSync(
				join(home, "isolated-revoked", `${id}.json`),
				typeof doc === "string" ? doc : JSON.stringify(doc),
			);
		},
		/** 第二台及以后的实例清单：按端口命名，形状与原清单相同。 */
		instance: (port: number, doc: unknown) => {
			mkdirSync(join(home, "isolated-instances"), { recursive: true });
			writeFileSync(join(home, "isolated-instances", `${port}.json`), JSON.stringify(doc));
		},
		status: (n: number, over: Record<string, unknown> = {}) =>
			writeFileSync(join(dir, `run-${n}.json`), JSON.stringify(status(n, over))),
		raw: (n: number, text: string) => writeFileSync(join(dir, `run-${n}.json`), text),
	};
}

test("没有登记就没有任何行，绝不显示 working", (t) => {
	const f = fixture(t);
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	f.registry(registry([]));
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	// 登记不是合法 JSON、版本不是 1、端口非法、行数超上限，整份作废。
	f.registry("not json");
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	f.registry(registry([entry(1)], { version: 2 }));
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	f.registry(registry([entry(1)], { port: 0 }));
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	f.registry(registry([entry(1)], { port: 70000 }));
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	f.registry(registry(Array.from({ length: 65 }, (_, i) => entry(i + 1))));
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	// 数据目录不是绝对路径或不是真实目录，同样没有行。
	assert.deepEqual(readIsolatedRuns("relative/data", scope), []);
	assert.deepEqual(readIsolatedRuns(join(f.data, "missing"), scope), []);
});

test("真实同 ID 的新鲜状态按登记返回，lastActivity 只取状态自己的字段", (t) => {
	const f = fixture(t);
	const activity = Date.now() - 5_000;
	f.registry(registry([entry(1)]));
	f.status(1, { lastActivity: activity });
	const [run] = readIsolatedRuns(f.data, scope);
	assert.equal(run.id, "run-1");
	assert.equal(run.issue, 28);
	assert.equal(run.label, "#28 侧栏监听 1");
	assert.equal(run.state, "working");
	assert.equal(run.canOpen, true);
	assert.equal(run.lastActivity, activity);
	// 状态文件不带 lastActivity 时不得回落到心跳。
	f.status(1);
	assert.equal(readIsolatedRuns(f.data, scope)[0].lastActivity, undefined);
	// 显式 null 视为没有该字段。
	f.status(1, { lastActivity: null });
	assert.equal(readIsolatedRuns(f.data, scope)[0].lastActivity, undefined);
});

test("心跳超过 30 秒显离线且不可跳，最近活动时间保留", (t) => {
	const f = fixture(t);
	const activity = Date.now() - 40_000;
	f.registry(registry([entry(1)]));
	f.status(1, { observedAt: Date.now() - 31_000, lastActivity: activity });
	const [run] = readIsolatedRuns(f.data, scope);
	assert.equal(run.state, "offline");
	assert.equal(run.canOpen, false);
	assert.equal(run.lastActivity, activity);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
});

test("缺状态、状态与登记不匹配、状态词非法只影响该行", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2), entry(3), entry(4), entry(5), entry(6)]));
	// 1 没有状态文件；2 的 session 与登记不符；3 的状态词非法；4 的端口与登记不符；5 的 workspace 与登记不符；6 正常。
	f.status(2, { session: uuid(99) });
	f.status(3, { state: "busy" });
	f.status(4, { port: PORT + 1 });
	f.status(5, { workspace: uuid(99) });
	f.status(6);
	const runs = readIsolatedRuns(f.data, scope);
	assert.equal(runs.length, 6);
	for (const run of runs.slice(0, 5)) {
		assert.equal(run.state, "unknown");
		assert.equal(run.canOpen, false);
		assert.equal(run.lastActivity, undefined);
	}
	assert.equal(runs[5].state, "working");
	assert.equal(runs[5].canOpen, true);
});

test("未来心跳和晚于心跳的 lastActivity 整条作废", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2), entry(3)]));
	f.status(1, { observedAt: Date.now() + 60_000 });
	f.status(2, { observedAt: Date.now() - 1_000, lastActivity: Date.now() + 60_000 });
	f.status(3, { observedAt: Date.now(), lastActivity: Date.now() - 500 });
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => [run.state, run.canOpen]),
		[
			["unknown", false],
			["unknown", false],
			["working", true],
		],
	);
});

test("越权作用域整份作废", (t) => {
	const f = fixture(t);
	for (const over of [{ owner: "other" }, { root: "other" }, { botId: "other" }, { projectId: "other" }]) {
		f.registry(registry([entry(1)], over));
		f.status(1);
		assert.deepEqual(readIsolatedRuns(f.data, scope), []);
		assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	}
});

test("脏 id、链接文本和非法 issue 只丢该行", (t) => {
	const f = fixture(t);
	f.registry(
		registry([
			entry(1, { id: "../evil" }),
			entry(2, { label: "http://127.0.0.1/login" }),
			entry(3, { issue: 0 }),
			entry(4, { id: "run 4" }),
			entry(5, { session: "not-a-uuid" }),
			entry(6),
		]),
	);
	f.status(6);
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-6"],
	);
});

test("恶意不同 ID 的一行仍可见但不可访问，即使状态文件有效", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2, { workspace: uuid(99) })]));
	f.status(1);
	// 恶意行的状态文件与登记完全一致，也不得因此变成可访问。
	writeFileSync(join(f.dir, "run-2.json"), JSON.stringify(status(2, { workspace: uuid(99) })));
	const runs = readIsolatedRuns(f.data, scope);
	assert.equal(runs.length, 2);
	assert.deepEqual([runs[0].state, runs[0].canOpen], ["working", true]);
	assert.deepEqual([runs[1].state, runs[1].canOpen], ["unknown", false]);
	assert.equal(runs[1].lastActivity, undefined);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), null);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), `http://127.0.0.1:${PORT}/at/w/${uuid(1)}`);
});

test("跨行重复按字段分组判定，涉事各行整组丢弃", (t) => {
	const f = fixture(t);
	f.registry(
		registry([
			entry(1),
			entry(1),
			entry(2),
			entry(3, { session: uuid(2), workspace: uuid(2) }),
			// 下面两行的 id 与 session 取值相同，但分属不同字段，不算重复。
			entry(4, { id: uuid(5) }),
			entry(5),
		]),
	);
	for (const n of [1, 2, 3, 4, 5]) f.status(n);
	const runs = readIsolatedRuns(f.data, scope);
	assert.deepEqual(
		runs.map((run) => run.id),
		[uuid(5), "run-5"],
	);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), null);
	assert.equal(openIsolatedRun(f.data, scope, "run-3"), null);
});

test("同一 Issue 的多个会话都可见", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2), entry(3, { issue: 29, label: "#29 子任务" })]));
	f.status(1);
	f.status(2, { state: "verifying" });
	f.status(3, { state: "waiting" });
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => [run.issue, run.state, run.canOpen]),
		[
			[28, "working", true],
			[28, "verifying", true],
			[29, "waiting", true],
		],
	);
});

test("符号链接、目录联接和非普通文件一律拒绝", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2)]));
	f.status(1);
	f.status(2);
	// 状态目录换成指向真实目录的联接：里面的状态文件本来有效，必须仍然拒绝。
	const real = join(f.home, "real-status");
	mkdirSync(real, { recursive: true });
	writeFileSync(join(real, "run-1.json"), JSON.stringify(status(1)));
	writeFileSync(join(real, "run-2.json"), JSON.stringify(status(2)));
	rmSync(f.dir, { recursive: true, force: true });
	symlinkSync(real, f.dir, "junction");
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => [run.state, run.canOpen]),
		[
			["unknown", false],
			["unknown", false],
		],
	);
	// 状态文件位置是目录：不是普通文件。
	rmSync(f.dir, { recursive: true, force: true });
	mkdirSync(join(f.dir, "run-1.json"), { recursive: true });
	assert.equal(readIsolatedRuns(f.data, scope)[0].state, "unknown");
	// 登记文件位置是目录联接：整份作废。
	const realRegistry = join(f.home, "real-registry");
	mkdirSync(realRegistry, { recursive: true });
	rmSync(join(f.home, "isolated-runs.json"), { force: true });
	symlinkSync(realRegistry, join(f.home, "isolated-runs.json"), "junction");
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	// 登记文件是文件符号链接：本机允许建时才断言。
	const plain = join(f.home, "plain-registry.json");
	writeFileSync(plain, JSON.stringify(registry([entry(1)])));
	rmSync(join(f.home, "isolated-runs.json"), { recursive: true, force: true });
	try {
		symlinkSync(plain, join(f.home, "isolated-runs.json"), "file");
	} catch {
		t.skip("本机不允许建立文件符号链接");
		return;
	}
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
});

test("同编号三行分别固定到实例和原会话，登记 id 在点击前被复用时拒绝旧行", (t) => {
	const f = fixture(t);
	const rows = [entry(1, { issue: 33 }), entry(2, { issue: 34 }), entry(3, { issue: 33 })];
	f.registry(registry(rows));
	for (const n of [1, 2, 3]) f.status(n);
	const seen = readIsolatedRuns(f.data, scope);
	assert.equal(new Set(seen.map((row) => row.binding)).size, 3);
	for (const [i, row] of seen.entries()) {
		assert.ok(row.binding);
		assert.equal(openBound(f.data, scope, row.id, row.binding), `http://127.0.0.1:${PORT}/at/w/${uuid(i + 1)}`);
	}
	const first = seen[0];
	const current = () => openBound(f.data, scope, first.id, first.binding!);
	f.status(1, { state: "reviewing" });
	assert.ok(current());
	f.registry(registry([entry(1, { issue: 33, session: uuid(4), workspace: uuid(4) })]));
	f.status(1, { session: uuid(4), workspace: uuid(4) });
	assert.equal(current(), null);
	f.registry(registry(rows, { port: PORT + 1 }));
	f.status(1, { port: PORT + 1 });
	assert.equal(current(), null);
	assert.notEqual(readIsolatedRuns(f.data, scope)[0].binding, first.binding);
	f.registry(registry([entry(1, { issue: 33, label: "新标题" })]));
	f.status(1);
	assert.equal(current(), null);
});

test("openIsolatedRun 精确跳到对应会话的官方到达地址，不带查询串和令牌", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2)]));
	f.status(1);
	f.status(2);
	const url = openIsolatedRun(f.data, scope, "run-1");
	assert.equal(url, `http://127.0.0.1:${PORT}/at/w/${uuid(1)}`);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), `http://127.0.0.1:${PORT}/at/w/${uuid(2)}`);
	assert.ok(url !== null && !url.includes("?"));
	assert.ok(url !== null && !/token|key|secret|login/i.test(url));
});

test("openIsolatedRun 每次重新读盘，过期或不可跳即 null", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.status(1, { observedAt: Date.now() - 31_000 });
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	// 同一进程内改写状态文件后必须读到新值，证明没有缓存。
	f.status(1);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), `http://127.0.0.1:${PORT}/at/w/${uuid(1)}`);
	f.status(1, { state: "offline" });
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	f.status(1, { state: "unknown" });
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	f.raw(1, "{");
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
});

test("openIsolatedRun 拒绝脏 id 和未登记 id", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.status(1);
	for (const id of ["../evil", "run/1", "run 1", "", "run-2", "RUN-1"]) {
		assert.equal(openIsolatedRun(f.data, scope, id), null);
	}
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), `http://127.0.0.1:${PORT}/at/w/${uuid(1)}`);
});

test("第二台实例的清单按端口合并显示，打开地址用各自端口", (t) => {
	const f = fixture(t);
	const other = PORT + 1;
	f.registry(registry([entry(1)]));
	f.instance(other, registry([entry(2)], { port: other }));
	f.status(1);
	f.status(2, { port: other });
	const [first, second] = readIsolatedRuns(f.data, scope);
	assert.ok(first.binding && second.binding);
	assert.equal(openBound(f.data, scope, second.id, first.binding), null);
	assert.equal(openBound(f.data, scope, second.id, second.binding), `http://127.0.0.1:${other}/at/w/${uuid(2)}`);
	f.status(2, { port: other, state: "offline" });
	assert.equal(openBound(f.data, scope, second.id, second.binding), null);
	assert.equal(readIsolatedRuns(f.data, scope)[1].binding, undefined);
	f.status(2, { port: other });
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => [run.id, run.state, run.canOpen]),
		[
			["run-1", "working", true],
			["run-2", "working", true],
		],
	);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), `http://127.0.0.1:${PORT}/at/w/${uuid(1)}`);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), `http://127.0.0.1:${other}/at/w/${uuid(2)}`);
	// 状态文件的端口与该行所在清单的端口不符即整条作废，只影响该行。
	f.status(2, { port: PORT });
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => [run.id, run.state, run.canOpen]),
		[
			["run-1", "working", true],
			["run-2", "unknown", false],
		],
	);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), null);
});

test("实例清单文件名与端口不符、越权、损坏只丢它自己的行", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.status(1);
	// 文件名与清单里的端口不一致：这一份整份作废，不能冒充另一台实例。
	f.instance(PORT + 1, registry([entry(2)], { port: PORT + 2 }));
	// 越权作用域：这一份作废。
	f.instance(PORT + 3, registry([entry(3)], { port: PORT + 3, owner: "other" }));
	// 不是合法 JSON：这一份作废。
	f.instance(PORT + 4, "not json");
	// 不是「端口.json」的文件名一律不看。
	mkdirSync(join(f.home, "isolated-instances"), { recursive: true });
	writeFileSync(
		join(f.home, "isolated-instances", "run-6.json"),
		JSON.stringify(registry([entry(6)], { port: PORT + 6 })),
	);
	// 正常的一份照常显示。
	f.instance(PORT + 5, registry([entry(5)], { port: PORT + 5 }));
	f.status(5, { port: PORT + 5 });
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-1", "run-5"],
	);
});

test("跨清单重复的登记键整组丢弃，合并超上限整份作废", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.instance(PORT + 1, registry([entry(1)], { port: PORT + 1 }));
	f.status(1);
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	// 合并后超过单份清单的上限：整份作废，绝不截断显示。
	const g = fixture(t);
	g.registry(registry(Array.from({ length: 40 }, (_, i) => entry(i + 1))));
	g.instance(
		PORT + 1,
		registry(
			Array.from({ length: 25 }, (_, i) => entry(i + 41)),
			{ port: PORT + 1 },
		),
	);
	assert.deepEqual(readIsolatedRuns(g.data, scope), []);
});

test("实例清单目录是联接或不存在时没有实例行，原清单照常显示", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.status(1);
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-1"],
	);
	const real = join(f.home, "real-instances");
	mkdirSync(real, { recursive: true });
	writeFileSync(join(real, `${PORT + 1}.json`), JSON.stringify(registry([entry(2)], { port: PORT + 1 })));
	symlinkSync(real, join(f.home, "isolated-instances"), "junction");
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-1"],
	);
});

test("撤销凭据压制：清单被并发写回也不显示、不可打开，换名复活同样压制", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1), entry(2)]));
	f.status(1);
	f.status(2);
	const receipt = (n: number, over: Record<string, unknown> = {}) => ({
		version: 1,
		id: `run-${n}`,
		issue: 28,
		port: PORT,
		session: uuid(n),
		workspace: uuid(n),
		owner: scope.owner,
		root: scope.root,
		botId: scope.botId,
		projectId: scope.projectId,
		revokedAt: Date.now(),
		receipt: "0123456789abcdef0123456789abcdef",
		...over,
	});
	const [first, second] = readIsolatedRuns(f.data, scope);
	assert.ok(first.binding && second.binding);
	// 登记键被撤销：这一行不显示、不可打开。
	f.revoked("run-1", receipt(1));
	assert.equal(openBound(f.data, scope, first.id, first.binding), null);
	assert.ok(openBound(f.data, scope, second.id, second.binding));
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-2"],
	);
	assert.equal(openIsolatedRun(f.data, scope, "run-1"), null);
	// 换个登记键复活同一个会话：同样压制。
	f.registry(registry([entry(1), entry(2), entry(3, { id: "run-9", session: uuid(1), workspace: uuid(1) })]));
	assert.deepEqual(
		readIsolatedRuns(f.data, scope).map((run) => run.id),
		["run-2"],
	);
	// 凭据内容读不到：无法确认哪些行已撤销，整份作废。
	f.revoked("run-2", "{");
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
	assert.equal(openIsolatedRun(f.data, scope, "run-2"), null);
});

test("撤销凭据份数超过上限整份作废", (t) => {
	const f = fixture(t);
	f.registry(registry([entry(1)]));
	f.status(1);
	for (let i = 0; i < 257; i++) {
		f.revoked(`run-x${i}`, {
			version: 1,
			id: `run-x${i}`,
			issue: 28,
			port: PORT,
			session: uuid(1000 + i),
			workspace: uuid(1000 + i),
			revokedAt: Date.now(),
			receipt: "0123456789abcdef0123456789abcdef",
		});
	}
	assert.deepEqual(readIsolatedRuns(f.data, scope), []);
});

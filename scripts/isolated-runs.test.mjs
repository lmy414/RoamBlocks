// 状态生产者测试：用 Pi Roam 1.11.0 官方 testing 运行时在全新临时目录启动真实本机服务（127.0.0.1）与真实会话工作进程，
// 模型用官方 faux 模型提供者脚本；不触碰任何正式实例、真实密钥或私人数据。验证真实会话从 working 到 idle、最近活动时间、
// 离线与身份冲突回落，以及登记/撤销/常驻观察与 CLI。运行：node --test scripts/isolated-runs.test.mjs
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, statSync, symlinkSync, writeFileSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { createServer } from "node:net";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { after, before, test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";

const base = "../plugins/roamblocks-home/node_modules/@earendil-works/pi-roam/dist";
const { testServer, TEST_MODEL_PROVIDER, testModelProvider, owner, ids, callAnswer } = await import(`${base}/src/api/v1/testing.js`);
const { BACKGROUND_CONTEXT: context } = await import(`${base}/src/api/v1/index.js`);
const { makeWorkspace, Things } = await import(`${base}/src/api/v1/server.js`);
const { SessionControl, SessionWorkspace } = await import(`${base}/plugins/sessions/contract.js`);
const {
	registerRun,
	unregisterRun,
	revokedRuns,
	observeOnce,
	observeRun,
	watchRuns,
	verifyInstance,
	parseInstanceStatus,
	classifyRunState,
	STALL_MS,
} = await import("./isolated-runs.mjs");
// 真实消费端：Home 的只读读者，验证生产 → 消费整链。
const { readIsolatedRuns, openIsolatedRun } = await import("../plugins/roamblocks-home/isolated-runs.ts");

const scriptPath = join(import.meta.dirname, "isolated-runs.mjs");
const win = process.platform === "win32";
const tempRoot = join(import.meta.dirname, "..", ".local", "tmp");
let server;
let user;
let pi;
const homes = [];
const tempDirs = [];
let runRoot;

before(async () => {
	mkdirSync(tempRoot, { recursive: true });
	// 所有临时数据都放在本次运行的同一个目录里，退出时连同 Pi 生成的伴生密钥目录一并清理。
	runRoot = realpathSync(mkdtempSync(join(tempRoot, "run-")));
	tempDirs.push(runRoot);
	const dataDir = join(runRoot, "pi-source");
	mkdirSync(dataDir);
	// 与仓库现有真实会话测试一致：Windows 先跳过需符号链接的插件，再用目录联接补上官方 faux 提供者后重启。
	server = await testServer(
		{ dataDir, idleMs: 20_000, ...(win ? { leaveOut: ["ssh"] } : { plugins: [TEST_MODEL_PROVIDER] }) },
		context,
	);
	if (win) {
		const { symlinkSync } = await import("node:fs");
		symlinkSync(TEST_MODEL_PROVIDER, join(server.shippedRoot, "faux-model-provider"), "junction");
		server = await server.restart(context);
	}
	user = await owner(server, context);
	pi = await server.host.root(async (r) => (await r.get(Things, {})).pi({}, r), context);
	await waitReady();
});

/** 就绪等待的总预算：实测冷启动到首次有效应答约 13 秒（见 PM-012），预算取其两倍多，仍然有界。 */
const READY_BUDGET_MS = 30_000;
/** 只在快速失败（连接被拒、非 2xx、读体失败）之后隔这么久再试；不中止仍在进行的请求。 */
const READY_GAP_MS = 100;

/**
 * 等服务真正在本机端口给出有效应答后再开始，避免重启后的瞬时未就绪被误判为离线。
 * - 不给单次请求设短超时：冷启动中的请求一旦被中止就要重来。只用一把总闸控制总预算。
 * - 仍要求 loopback 上真实收到 2xx 且响应体读完；非 2xx、连接被拒和读体失败都算未就绪。
 * - 失败时抛出可诊断的错误：尝试次数、耗时和最近几类结果，不含地址或正文。
 */
async function waitReady(port = server.port, budgetMs = READY_BUDGET_MS) {
	const startedAt = Date.now();
	const deadline = startedAt + budgetMs;
	const outcomes = [];
	for (;;) {
		const remaining = deadline - Date.now();
		if (remaining <= 0) break;
		try {
			const response = await fetch(`http://127.0.0.1:${port}/`, { signal: AbortSignal.timeout(remaining) });
			await response.text();
			if (response.ok) return { attempts: outcomes.length + 1, elapsedMs: Date.now() - startedAt };
			outcomes.push(`status ${response.status}`);
		} catch (error) {
			outcomes.push(error?.name === "TimeoutError" ? "总预算用尽" : `失败 ${error?.cause?.code ?? error?.name ?? "未知"}`);
		}
		const left = deadline - Date.now();
		if (left <= 0) break;
		await delay(Math.min(READY_GAP_MS, left));
	}
	throw new Error(
		`测试服务未在 127.0.0.1 就绪：${outcomes.length} 次尝试，${Date.now() - startedAt} 毫秒；${outcomes.slice(-3).join("、") || "无结果"}`,
	);
}

after(async () => {
	try {
		await server?.close(context);
	} finally {
		for (const home of homes) rmSync(home, { recursive: true, force: true });
		for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
	}
});

// 就绪探测自身的回归：只用本机 loopback 的最小 HTTP 服务，不依赖真实 Pi。
function probeServer(handler) {
	return new Promise((resolve) => {
		const http = createHttpServer(handler);
		http.listen(0, "127.0.0.1", () => {
			resolve({ port: http.address().port, close: () => new Promise((done) => http.close(done)) });
		});
	});
}

test("就绪探测：单次慢应答不被中止，第一次真实应答即返回", async () => {
	let hits = 0;
	const slow = await probeServer((request, response) => {
		hits++;
		setTimeout(() => {
			response.writeHead(200, { "content-type": "text/plain" });
			response.end("ready");
		}, 1_300);
	});
	try {
		const result = await waitReady(slow.port);
		assert.equal(hits, 1);
		assert.equal(result.attempts, 1);
	} finally {
		await slow.close();
	}
});

test("就绪探测：立即应答时一次即返回", async () => {
	const fast = await probeServer((request, response) => {
		response.writeHead(200, { "content-type": "text/plain" });
		response.end("ok");
	});
	try {
		assert.equal((await waitReady(fast.port)).attempts, 1);
	} finally {
		await fast.close();
	}
});

test("就绪探测：非 2xx、连接被拒和不应答都在总预算内失败并给出可诊断原因", async () => {
	const busy = await probeServer((request, response) => {
		response.writeHead(503, { "content-type": "text/plain" });
		response.end("no");
	});
	try {
		await assert.rejects(waitReady(busy.port, 300), /未在 127\.0\.0\.1 就绪：\d+ 次尝试.*status 503/);
	} finally {
		await busy.close();
	}
	await assert.rejects(waitReady(await freePort(), 300), /未在 127\.0\.0\.1 就绪：\d+ 次尝试.*ECONNREFUSED/);
	const silent = await probeServer(() => {});
	const startedAt = Date.now();
	try {
		await assert.rejects(waitReady(silent.port, 300), /总预算用尽/);
		assert.ok(Date.now() - startedAt < 5_000, "总预算必须是有界的");
	} finally {
		await silent.close();
	}
});

function scope() {
	return { owner: user.person, root: "C:/test/roamblocks", botId: "bot-main", projectId: pi };
}

function newHome(ownerId = user.person) {
	const home = realpathSync(mkdtempSync(join(runRoot, "home-")));
	mkdirSync(join(home, "roamblocks"), { recursive: true });
	writeFileSync(join(home, "roamblocks", "owner.json"), JSON.stringify({ owner: ownerId }));
	homes.push(home);
	return home;
}

// 真实会话：官方 sessions 插件把会话工作区、agent 与模型选择写入隔离实例的运行时存储。
async function newSession(script) {
	const by = { kind: "person", person: user.person };
	const provider = await testModelProvider(server, { workspace: pi, by: user, script }, context);
	return server.host.root(async (r) => {
		const things = await r.get(Things, {});
		const input = { shared: false, model: { provider, model: ids.model("faux-1"), thinking: "off" } };
		return (await makeWorkspace(things, SessionWorkspace, { workspace: pi, name: "测试会话", input, by }, r)).workspace;
	}, context);
}

async function send(session, text) {
	await server.host.root(async (r) => {
		const control = await r.get(SessionControl, { session });
		await control.send(
			{ author: { kind: "person", person: user.person, name: user.name }, text, requestId: randomUUID() },
			r,
		);
	}, context);
}

function readJson(file) {
	return JSON.parse(readFileSync(file, "utf8"));
}

// 受控测试探针：真实 testServer 不带官方 socket，用注入的实例核对结果替代 CLI；CLI 自身路径另行实测。
const runningProbe = async () => ({ status: "running" });
const reg = (input, options = { probe: runningProbe }) => registerRun(input, options);
const once = (input, options = { probe: runningProbe }) => observeOnce(input, options);

// 可控屏障：真实 bash 工具调用阻塞在测试控制的存在文件上，确认采集完成后再由测试写文件释放，不依赖固定睡眠。
function barrier() {
	const dir = mkdtempSync(join(runRoot, "barrier-"));
	const marker = join(dir, "release");
	const command = `while [ ! -f "${marker.replaceAll("\\", "/")}" ]; do sleep 0.1; done; echo released`;
	return { steps: [callAnswer("bash", { command }), "done"], release: () => writeFileSync(marker, "1") };
}

function storeAgent(session) {
	const db = new DatabaseSync(join(server.dataDir, "server", "store.sqlite"), { readOnly: true });
	try {
		const [row] = db
			.prepare('SELECT agentThing, run, busy, lastMessageAt, answeredAt FROM "pi.sessions.store:pi.sessions.agents" WHERE session = ?')
			.all(session);
		const conversations = db
			.prepare('SELECT run, lastActivityAt FROM "pi.sessions.store:pi.sessions.conversations" WHERE agentThing = ?')
			.all(row.agentThing);
		const progress = [row.lastMessageAt, row.answeredAt, ...conversations.map((c) => c.lastActivityAt)].filter(
			(value) => Number.isSafeInteger(value) && value > 0,
		);
		const starts = [JSON.parse(row.run), ...conversations.map((c) => JSON.parse(c.run))]
			.map((run) => run?.work?.startedAt)
			.filter((value) => Number.isSafeInteger(value));
		return {
			...row,
			run: JSON.parse(row.run),
			startedAt: starts.length ? Math.min(...starts) : undefined,
			progressAt: progress.length ? Math.max(...progress) : undefined,
		};
	} finally {
		db.close();
	}
}

async function freePort() {
	return new Promise((done, fail) => {
		const probe = createServer();
		probe.once("error", fail);
		probe.listen(0, "127.0.0.1", () => {
			const { port } = probe.address();
			probe.close(() => done(port));
		});
	});
}

test("真实会话：登记后读到 working，再回落 idle 与真实最近活动，且不写隔离实例数据", { timeout: 120_000 }, async (t) => {
	const home = newHome();
	const gate = barrier();
	const session = await newSession(gate.steps);
	const args = { data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session };
	const registered = await reg(args);
	assert.equal(registered.state, "idle");
	const registry = readJson(join(home, "roamblocks", "isolated-runs.json"));
	assert.deepEqual(registry, {
		version: 1,
		...scope(),
		port: server.port,
		runs: [{ id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session }],
	});
	const statusFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
	const initial = readJson(statusFile);
	assert.deepEqual(Object.keys(initial).sort(), ["id", "observedAt", "port", "session", "state", "version", "workspace"]);
	assert.equal(initial.state, "idle");
	assert.equal(initial.lastActivity, undefined);
	assert.ok(Math.abs(Date.now() - initial.observedAt) < 5_000);

	// 触发真实会话工作进程的一轮工具调用（阻塞在测试屏障上）；确认采集到 working 后才释放，再验证回落与最近活动。
	await send(session, "开始工作");
	const seen = [];
	// 55e2449 的生产者回归场景。沿用 Home 侧栏读取时的绑定，心跳变化不应改变目标。
	let binding;
	const deadline = Date.now() + 30_000;
	let sawWorking = false;
	let released = false;
	try {
		while (Date.now() < deadline) {
			const results = await once({ data: home, source: server.dataDir });
			assert.equal(results.length, 1);
			seen.push(results[0].state);
			if (results[0].state === "working" && !sawWorking) {
				sawWorking = true;
				// 卡住只在“回合开始时间”和“最新可核实进度”的较晚者超过阈值时成立；有新进度就不算卡住（趁运行中立即读运行时字段）。
				const busy = storeAgent(session);
				const baseline = Math.max(busy.startedAt ?? 0, busy.progressAt ?? 0);
				assert.ok(Number.isSafeInteger(baseline) && baseline > 0);
				const entry = { id: "dev-28", session, workspace: session };
				assert.equal(await observeRun(server.dataDir, server.port, entry, baseline + STALL_MS - 1_000, { status: "running" }).then((r) => r.state), "working");
				assert.equal(await observeRun(server.dataDir, server.port, entry, baseline + STALL_MS + 1_000, { status: "running" }).then((r) => r.state), "stalled");
				// 生产 → 消费：真实读者读到最近一次已写状态（working）、可跳转，打开地址是隔离实例会话的官方到达地址。
				const runs = readIsolatedRuns(home, scope());
				assert.equal(runs.length, 1);
				assert.deepEqual(
					{ id: runs[0].id, issue: runs[0].issue, label: runs[0].label, state: runs[0].state, canOpen: runs[0].canOpen },
					{ id: "dev-28", issue: 28, label: "开发 #28", state: "working", canOpen: true },
				);
				assert.ok(Number.isSafeInteger(runs[0].lastActivity) && runs[0].lastActivity <= Date.now());
				binding = runs[0].binding;
				assert.ok(binding);
				const url = openIsolatedRun(home, scope(), "dev-28", binding);
				assert.equal(url, `http://127.0.0.1:${server.port}/at/w/${session}`);
				const page = await fetch(url);
				assert.equal(page.status, 200);
				assert.match(await page.text(), /<title>Pi Roam<\/title>/);
				// 工作已确认采集，释放真实工具调用，等待会话回落。
				gate.release();
				released = true;
			}
			if (sawWorking && results[0].state === "idle") break;
			await delay(15);
		}
	} finally {
		if (!released) gate.release();
	}
	assert.equal(sawWorking, true, `未观察到 working：${[...new Set(seen)].join(",")}`);
	const final = readJson(statusFile);
	assert.equal(final.state, "idle");
	assert.equal(final.session, session);
	assert.equal(final.workspace, session);
	assert.equal(final.port, server.port);
	// 最近活动来自运行时写入的消息时间，不是观察时间或进程状态。
	const agent = storeAgent(session);
	assert.ok(Number.isSafeInteger(agent.lastMessageAt) && agent.lastMessageAt > 0);
	assert.equal(final.lastActivity, agent.lastMessageAt);
	assert.ok(final.lastActivity <= final.observedAt);
	assert.ok(Date.now() - final.observedAt < 30_000);
	// 消费端读到回落后的 idle 与同一最近活动，点击地址仍指向该会话。
	assert.deepEqual(readIsolatedRuns(home, scope()), [
		{ id: "dev-28", issue: 28, label: "开发 #28", state: "idle", lastActivity: agent.lastMessageAt, canOpen: true, binding },
	]);
	assert.equal(openIsolatedRun(home, scope(), "dev-28", binding), `http://127.0.0.1:${server.port}/at/w/${session}`);
	// 官方到达地址（读者 openIsolatedRun 返回的同一路径）可被隔离实例解析为真实页面。
	const page = await fetch(`http://127.0.0.1:${server.port}/at/w/${final.workspace}`);
	assert.equal(page.status, 200);
	assert.match(await page.text(), /<title>Pi Roam<\/title>/);
	// 生产者只写 Home 数据目录，不向隔离实例数据目录写入任何内容。
	assert.equal(existsSync(join(server.dataDir, "roamblocks")), false);

	const removed = unregisterRun({ data: home, id: "dev-28" });
	assert.deepEqual(removed, { removed: "dev-28" });
	assert.deepEqual(readJson(join(home, "roamblocks", "isolated-runs.json")).runs, []);
	assert.equal(existsSync(statusFile), false);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	assert.equal(openIsolatedRun(home, scope(), "dev-28", binding), null);
	assert.deepEqual(await once({ data: home, source: server.dataDir }), []);
});

test("状态归并只看可核实的运行时字段，等待决策与卡住都有依据，不看标题", { timeout: 30_000 }, async (t) => {
	// 归并函数的输入只有运行时字段与时钟，不含 label、issue 或目录。
	const now = 1_800_000_000_000;
	const base = { runKind: "idle", working: false, failed: false, decision: false, waiting: false };
	assert.equal(classifyRunState(base, now), "idle");
	assert.equal(classifyRunState({ ...base, runKind: "stopped" }, now), "idle");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - 1_000 }, now), "working");
	// 回合从 startedAt 与最新可核实进度的较晚者起超过阈值才算 stalled；刚超过边界或有新进度都不算。
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - STALL_MS }, now), "working");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - STALL_MS - 1 }, now), "stalled");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - STALL_MS - 60_000, progressAt: now - 1_000 }, now), "working");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - STALL_MS - 60_000, progressAt: now - STALL_MS - 1 }, now), "stalled");
	// 显式角色只在确认 working 时映射 verifying / reviewing；其余状态与无角色保持原义。
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now, role: "verify" }, now), "verifying");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now, role: "review" }, now), "reviewing");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now, role: "develop" }, now), "working");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now - STALL_MS - 1, role: "verify" }, now), "stalled");
	assert.equal(classifyRunState({ ...base, runKind: "idle", role: "verify" }, now), "idle");
	assert.equal(classifyRunState({ ...base, runKind: "failed", failed: true, role: "review" }, now), "failed");
	// 未关闭的待人请求是等待决策，优先于仍在占用的回合。
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now, decision: true }, now), "decision");
	assert.equal(classifyRunState({ ...base, decision: true }, now), "decision");
	// 无前台回合但运行时记录有排队任务或未来唤醒才是等待；普通空闲不会变成等待。
	assert.equal(classifyRunState({ ...base, waiting: true }, now), "waiting");
	assert.equal(classifyRunState({ ...base, runKind: "failed", failed: true }, now), "failed");
	assert.equal(classifyRunState({ ...base, runKind: "failed", failed: true, working: true, startedAt: now }, now), "working");
	assert.equal(classifyRunState({ ...base, runKind: "mystery" }, now), "unknown");
	// 有未关闭请求但无法确认在等真人（工具请求）：显示等待，不标待决策；确认有未答复真人收件人才是待决策。
	assert.equal(classifyRunState({ ...base, awaiting: true }, now), "waiting");
	assert.equal(classifyRunState({ ...base, runKind: "busy", working: true, startedAt: now, awaiting: true }, now), "waiting");
	assert.equal(classifyRunState({ ...base, decision: true, awaiting: true }, now), "decision");
	assert.equal(classifyRunState({ ...base, runKind: "idle", decision: false, waiting: false }, now), "idle");
});

test("同一 Issue 多行、明确撤销与重复登记冲突拒绝", async (t) => {
	const home = newHome();
	const first = await newSession(["ok"]);
	const second = await newSession(["ok"]);
	const baseArgs = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	await reg({ ...baseArgs, id: "dev-28-a", label: "开发 #28 A", session: first, workspace: first });
	await reg({ ...baseArgs, id: "dev-28-b", label: "开发 #28 B", session: second, workspace: second });
	const registry = readJson(join(home, "roamblocks", "isolated-runs.json"));
	assert.deepEqual(
		registry.runs.map((row) => [row.id, row.issue, row.session]),
		[
			["dev-28-a", 28, first],
			["dev-28-b", 28, second],
		],
	);
	// 同一会话不能挂两行；同一 id 不能改绑到另一会话。
	await assert.rejects(
		reg({ ...baseArgs, id: "dev-28-c", label: "重复", session: first, workspace: first }),
		/同一会话/,
	);
	await assert.rejects(
		reg({ ...baseArgs, id: "dev-28-a", label: "换绑", session: second, workspace: second }),
		/身份已变化/,
	);
	const results = await once({ data: home, source: server.dataDir });
	assert.deepEqual(results.map((row) => [row.id, row.state]), [
		["dev-28-a", "idle"],
		["dev-28-b", "idle"],
	]);
	unregisterRun({ data: home, id: "dev-28-a" });
	assert.deepEqual(readJson(join(home, "roamblocks", "isolated-runs.json")).runs.map((row) => row.id), ["dev-28-b"]);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-28-a.json")), false);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-28-b.json")), true);
	assert.throws(() => unregisterRun({ data: home, id: "dev-28-a" }), /没有这一行/);
});

test("显式登记角色只在确认 working 时映射 verifying / reviewing，读者兼容", { timeout: 120_000 }, async (t) => {
	const home = newHome();
	const verifyGate = barrier();
	const reviewGate = barrier();
	const verifySession = await newSession(verifyGate.steps);
	const reviewSession = await newSession(reviewGate.steps);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	await reg({ ...base, id: "dev-verify", label: "验证角色", session: verifySession, workspace: verifySession, role: "verify" });
	await reg({ ...base, id: "dev-review", label: "审查角色", session: reviewSession, workspace: reviewSession, role: "review" });
	// role 是固定枚举，非法值拒绝；未登记角色不推断。
	await assert.rejects(
		reg({ ...base, id: "dev-bad", label: "非法角色", session: verifySession, workspace: verifySession, role: "lead" }),
		/role/,
	);
	const registry = readJson(join(home, "roamblocks", "isolated-runs.json"));
	assert.deepEqual(registry.runs.map((row) => [row.id, row.role]), [
		["dev-verify", "verify"],
		["dev-review", "review"],
	]);
	// 登记带 role 字段时真实读者仍按原 schema 读取；未工作时 idle 不因角色改变。
	assert.deepEqual(
		readIsolatedRuns(home, scope()).map((row) => [row.id, row.state, row.canOpen]),
		[
			["dev-verify", "idle", true],
			["dev-review", "idle", true],
		],
	);
	await send(verifySession, "开始验证");
	await send(reviewSession, "开始审查");
	let sawVerify = false;
	let sawReview = false;
	let verifyReleased = false;
	let reviewReleased = false;
	const seen = new Set();
	const deadline = Date.now() + 30_000;
	try {
		while (Date.now() < deadline) {
			const results = await once({ data: home, source: server.dataDir });
			const map = Object.fromEntries(results.map((row) => [row.id, row.state]));
			for (const state of Object.values(map)) seen.add(state);
			const runs = readIsolatedRuns(home, scope());
			const byId = Object.fromEntries(runs.map((row) => [row.id, row]));
			if (map["dev-verify"] === "verifying") {
				sawVerify = true;
				assert.equal(byId["dev-verify"].state, "verifying");
				assert.equal(byId["dev-verify"].canOpen, true);
			}
			if (map["dev-review"] === "reviewing") {
				sawReview = true;
				assert.equal(byId["dev-review"].state, "reviewing");
				assert.equal(byId["dev-review"].canOpen, true);
			}
			// 两个角色都已被确认采集后才释放各自的屏障，等待回落 idle。
			if (sawVerify && !verifyReleased) {
				verifyGate.release();
				verifyReleased = true;
			}
			if (sawReview && !reviewReleased) {
				reviewGate.release();
				reviewReleased = true;
			}
			if (verifyReleased && reviewReleased && map["dev-verify"] === "idle" && map["dev-review"] === "idle") break;
			await delay(15);
		}
	} finally {
		if (!verifyReleased) verifyGate.release();
		if (!reviewReleased) reviewGate.release();
	}
	assert.equal(sawVerify, true, `未观察到 verifying：${[...seen].join(",")}`);
	assert.equal(sawReview, true, `未观察到 reviewing：${[...seen].join(",")}`);
	// 确认 working 结束后角色不影响 idle。
	assert.deepEqual(
		readIsolatedRuns(home, scope()).map((row) => [row.id, row.state]),
		[
			["dev-verify", "idle"],
			["dev-review", "idle"],
		],
	);
});

test("官方停机写 offline：保留源可核实的同一会话过往活动，冷启动也提取；身份失配仍 unknown", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const a = await newSession(["ok"]);
	const b = await newSession(["ok"]);
	let mode = "running";
	const probe = async () => ({ status: mode });
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	await reg({ ...base, id: "dev-28", label: "开发 #28", session: a, workspace: a }, { probe });
	await reg({ ...base, id: "dev-28-b", label: "另一会话", session: b, workspace: b }, { probe });
	const registryFile = join(home, "roamblocks", "isolated-runs.json");
	const aFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
	const bFile = join(home, "roamblocks", "isolated-runs", "dev-28-b.json");
	// 只有 A 产生真实消息活动；B 一直没有活动。
	await send(a, "hello");
	let activity;
	const deadline = Date.now() + 25_000;
	while (Date.now() < deadline) {
		const results = await once({ data: home, source: server.dataDir }, { probe });
		if (results.find((row) => row.id === "dev-28").state === "idle" && readJson(aFile).lastActivity !== undefined) {
			activity = readJson(aFile).lastActivity;
			break;
		}
		await delay(20);
	}
	assert.ok(Number.isSafeInteger(activity) && activity > 0);
	assert.equal(readJson(bFile).lastActivity, undefined);
	// 官方明确停机：两条都写 offline；A 从只读源字段保留同会话真实过往活动，B 不借用 A 也不借用心跳。
	mode = "stopped";
	rmSync(aFile);
	const cold = await once({ data: home, source: server.dataDir }, { probe });
	assert.deepEqual(cold.map((row) => [row.id, row.state, row.halted]), [
		["dev-28", "offline", false],
		["dev-28-b", "offline", false],
	]);
	// 冷启动（删去旧状态文件）也从只读的已核会话字段提取最后活动，仍 offline 且不把探活时间当活动。
	const offlineA = readJson(aFile);
	assert.equal(offlineA.state, "offline");
	assert.equal(offlineA.lastActivity, activity);
	assert.ok(offlineA.observedAt > activity);
	assert.equal(offlineA.port, server.port);
	assert.equal(readJson(bFile).state, "offline");
	assert.equal(readJson(bFile).lastActivity, undefined);
	// 登记改绑到别的会话身份且源可读：身份失配仍 unknown 并停止刷新，不沿用 lastActivity。
	const stranger = randomUUID();
	const tampered = readJson(registryFile);
	tampered.runs[0] = { ...tampered.runs[0], session: stranger, workspace: stranger };
	writeFileSync(registryFile, JSON.stringify(tampered));
	const mismatch = await once({ data: home, source: server.dataDir }, { probe });
	assert.deepEqual(mismatch.map((row) => [row.id, row.state, row.halted]), [
		["dev-28", "unknown", true],
		["dev-28-b", "offline", false],
	]);
	assert.equal(readJson(aFile).state, "unknown");
	assert.equal(readJson(aFile).lastActivity, undefined);
	// 恢复真实身份与运行中实例：回到 idle 并重新读到真实活动。
	writeFileSync(registryFile, JSON.stringify({ ...tampered, runs: [{ ...tampered.runs[0], session: a, workspace: a }, tampered.runs[1]] }));
	mode = "running";
	const restored = await once({ data: home, source: server.dataDir }, { probe });
	assert.deepEqual(restored.map((row) => [row.id, row.state]), [
		["dev-28", "idle"],
		["dev-28-b", "idle"],
	]);
	assert.equal(readJson(aFile).lastActivity, activity);
	// 实例可达但登记身份失配：仍 unknown 且标记停止刷新，不沿用 lastActivity。
	const conflictReg = readJson(registryFile);
	conflictReg.runs[0] = { ...conflictReg.runs[0], session: stranger, workspace: stranger };
	writeFileSync(registryFile, JSON.stringify(conflictReg));
	const conflict = await once({ data: home, source: server.dataDir }, { probe });
	assert.deepEqual(conflict.map((row) => [row.id, row.state, row.halted]), [
		["dev-28", "unknown", true],
		["dev-28-b", "idle", false],
	]);
	assert.equal(readJson(aFile).state, "unknown");
	assert.equal(readJson(aFile).lastActivity, undefined);
	const direct = await observeRun(server.dataDir, server.port, { id: "x", session: stranger, workspace: stranger }, Date.now(), { status: "running" });
	assert.equal(direct.state, "unknown");
	assert.equal(direct.halt, true);
	// 源存储不可核验且该会话本无活动：停机写 offline，不补造活动时间。
	const home2 = newHome();
	const stoppedOnly = async () => ({ status: "stopped" });
	await reg({ ...base, data: home2, id: "dev-28", label: "开发 #28", session: b, workspace: b }, { probe: stoppedOnly });
	const emptySource = realpathSync(mkdtempSync(join(runRoot, "empty-source-")));
	const unreadable = await once({ data: home2, source: emptySource }, { probe: stoppedOnly });
	assert.deepEqual(unreadable.map((row) => [row.id, row.state]), [["dev-28", "offline"]]);
	const noActivity = readJson(join(home2, "roamblocks", "isolated-runs", "dev-28.json"));
	assert.equal(noActivity.state, "offline");
	assert.equal(noActivity.lastActivity, undefined);
});

test("登记前核对来源身份、作用域与本地输入，拒绝越权与任意写路径", async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	const other = await newSession(["ok"]);
	const good = { data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session };
	// 会话与工作区必须是同一叶子会话工作区，且真实存在于隔离实例。
	await assert.rejects(reg({ ...good, workspace: other }), /不是同一会话工作区/);
	const stranger = randomUUID();
	await assert.rejects(reg({ ...good, session: stranger, workspace: stranger }), /找不到唯一会话/);
	// 不得借登记写入未授权路径、携带链接或控制字符。
	for (const bad of [
		{ ...good, id: "../escape" },
		{ ...good, id: "a/b" },
		{ ...good, port: 70000 },
		{ ...good, issue: 0 },
		{ ...good, label: "https://example.invalid/login" },
		{ ...good, label: "多行\n标签" },
		{ ...good, root: "file:///etc/passwd" },
		{ ...good, data: "." },
		{ ...good, source: join(home, "missing") },
	])
		await assert.rejects(reg(bad));
	// 与 Home 已记录 owner 不符时拒绝写入。
	const stolen = newHome("someone-else");
	await assert.rejects(reg({ ...good, data: stolen, id: "dev-28" }), /与当前 owner 不符/);
	assert.equal(existsSync(join(stolen, "roamblocks", "isolated-runs.json")), false);
	// 登记成功后，登记清单与状态文件都不出现目录、路径或链接。
	await reg(good);
	const text = readFileSync(join(home, "roamblocks", "isolated-runs.json"), "utf8") + readFileSync(join(home, "roamblocks", "isolated-runs", "dev-28.json"), "utf8");
	assert.equal(text.includes("worktree"), false);
	assert.equal(text.includes(":\\"), false);
	assert.equal(text.includes("://"), false);
});

test("常驻观察按小于 30 秒的间隔刷新，间隔越界拒绝", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	await reg({ data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session });
	const statusFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
	await assert.rejects(watchRuns({ data: home, source: server.dataDir, interval: 30_000 }), /更新间隔/);
	await assert.rejects(watchRuns({ data: home, source: server.dataDir, interval: 500 }), /更新间隔/);
	const controller = new AbortController();
	const lines = [];
	const times = [];
	await watchRuns(
		{ data: home, source: server.dataDir, interval: 1_000 },
		{
			signal: controller.signal,
			probe: runningProbe,
			announce: (line) => {
				lines.push(line);
				times.push(readJson(statusFile).observedAt);
				if (lines.length >= 3) controller.abort();
			},
		},
	);
	assert.ok(lines.length >= 3);
	assert.deepEqual([...new Set(lines)], ["dev-28 idle"]);
	assert.ok(times[2] - times[0] >= 1_800, "常驻观察应按 1 秒间隔连续刷新");
	assert.ok(Date.now() - readJson(statusFile).observedAt < 30_000);
});

test("瞬时存储异常只写 unknown 并在下一轮恢复，不永久跳过；结构异常不 halt", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	await reg({ data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session });
	const statusFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
	// 静态来源副本：第一轮缺少数据库（瞬时不可读），随后放入同一实例的真实运行时数据库文件。
	const sourceDir = realpathSync(mkdtempSync(join(runRoot, "source-")));
	mkdirSync(join(sourceDir, "server"));
	const controller = new AbortController();
	const lines = [];
	let copied = false;
	const copyStore = async () => {
		for (let attempt = 0; attempt < 8; attempt++) {
			try {
				for (const name of ["store.sqlite", "store.sqlite-wal", "store.sqlite-shm"]) {
					const from = join(server.dataDir, "server", name);
					if (existsSync(from)) copyFileSync(from, join(sourceDir, "server", name));
				}
				return;
			} catch {
				await delay(150);
			}
		}
	};
	const watch = watchRuns(
		{ data: home, source: sourceDir, interval: 1_000 },
		{
			signal: controller.signal,
			probe: runningProbe,
			announce: (line) => {
				lines.push(line);
				if (!copied) {
					copied = true;
					void copyStore();
				} else if (lines.length >= 2) controller.abort();
			},
		},
	);
	await watch;
	assert.deepEqual(lines.slice(0, 2), ["dev-28 unknown", "dev-28 idle"]);
	assert.equal(readJson(statusFile).state, "idle");
	// 损坏的数据库：unknown 且不 halt，下一轮仍会重试而不是永久跳过。
	const broken = realpathSync(mkdtempSync(join(runRoot, "broken-")));
	mkdirSync(join(broken, "server"));
	writeFileSync(join(broken, "server", "store.sqlite"), "not a sqlite file");
	const bad = await observeRun(broken, server.port, { id: "dev-28", session, workspace: session }, Date.now(), { status: "running" });
	assert.equal(bad.state, "unknown");
	assert.notEqual(bad.halt, true);
});

test("非空清单拒绝更换作用域；新端口另写实例清单，旧清单与旧 watcher 不受影响；空清单才可换端口", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const first = await newSession(["ok"]);
	const second = await newSession(["ok"]);
	const otherPort = server.port === 1 ? 2 : server.port - 1;
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	await reg({ ...base, id: "dev-28", label: "开发 #28", session: first, workspace: first });
	const registryFile = join(home, "roamblocks", "isolated-runs.json");
	const original = readFileSync(registryFile, "utf8");
	// 非空清单：换作用域登记被拒绝且原记录原样保留。
	await assert.rejects(reg({ ...base, id: "dev-29", label: "改作用域", session: second, workspace: second, root: "C:/other-root" }), /不能更改作用域/);
	assert.equal(readFileSync(registryFile, "utf8"), original);
	// 新端口：另写一份实例清单，原清单一个字节都不改（旧观察器与 0.3.13 阅读端都继续按原样工作）。
	await reg({ ...base, id: "dev-29", label: "第二行", session: second, workspace: second, port: otherPort });
	assert.equal(readFileSync(registryFile, "utf8"), original);
	const instanceFile = join(home, "roamblocks", "isolated-instances", `${otherPort}.json`);
	assert.deepEqual(readJson(instanceFile).runs.map((row) => row.id), ["dev-29"]);
	assert.equal(readJson(instanceFile).port, otherPort);
	// 旧 watcher 绑定启动时的清单位置、作用域与端口：清单端口变化后立即停止，且不写新端口的旧状态文件。
	const controller = new AbortController();
	const lines = [];
	let changed = false;
	const watch = watchRuns(
		{ data: home, source: server.dataDir, interval: 1_000 },
		{
			signal: controller.signal,
			probe: runningProbe,
			announce: (line) => {
				lines.push(line);
				if (!changed) {
					changed = true;
					writeFileSync(registryFile, JSON.stringify({ ...readJson(registryFile), port: otherPort }));
				}
			},
		},
	);
	await assert.rejects(watch, /作用域或端口已变化/);
	assert.deepEqual(lines, ["dev-28 idle"]);
	assert.equal(readJson(join(home, "roamblocks", "isolated-runs", "dev-28.json")).port, server.port);
	// 原清单撤销到空后，主端口归属仍然不变：新端口只写自己的实例清单，不会占用空的主清单。
	const home2 = newHome();
	await reg({ ...base, data: home2, id: "dev-28", label: "开发 #28", session: first, workspace: first });
	unregisterRun({ data: home2, id: "dev-28" });
	const reset = await reg({ ...base, data: home2, id: "dev-29", label: "新端口", session: second, workspace: second, port: otherPort });
	assert.equal(reset.entry.id, "dev-29");
	assert.equal(readJson(join(home2, "roamblocks", "isolated-runs.json")).port, server.port);
	assert.deepEqual(readJson(join(home2, "roamblocks", "isolated-instances", `${otherPort}.json`)).runs.map((row) => row.id), ["dev-29"]);
});

test("人工恢复只允许原身份：换会话的 revive 被拒且不清旧凭据；CLI 的 --revive 与 --revive true 都生效", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const first = await newSession(["ok"]);
	const second = await newSession(["ok"]);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	await reg({ ...base, id: "dev-33", label: "开发 #33", session: first, workspace: first });
	unregisterRun({ data: home, id: "dev-33" });
	// 换登记键复活同一会话：拒绝。
	await assert.rejects(reg({ ...base, id: "renamed", label: "换名", session: first, workspace: first }), /已撤销/);
	// 同一登记键但换了会话：人工恢复也拒绝，且旧凭据必须保留。
	await assert.rejects(reg({ ...base, id: "dev-33", label: "换会话", session: second, workspace: second, revive: true }), /只允许原身份/);
	assert.equal(revokedRuns(home, scope()).length, 1);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	// 原身份 + 显式 revive：恢复并清除凭据。
	await reg({ ...base, id: "dev-33", label: "人工恢复", session: first, workspace: first, revive: true });
	assert.deepEqual(revokedRuns(home, scope()), []);
	assert.deepEqual(readIsolatedRuns(home, scope()).map((run) => run.id), ["dev-33"]);
	// 争锁失败带稳定错误码，外部可据此区分可重试的争锁。
	const lockFile = join(home, "roamblocks", "isolated-runs.lock");
	writeFileSync(lockFile, JSON.stringify({ pid: process.pid, token: "other", at: Date.now() }));
	const blocked = await reg({ ...base, id: "dev-34", label: "争锁", session: second, workspace: second }).then(
		() => null,
		(error) => error,
	);
	assert.equal(blocked?.code, "LOCK_CONTENTION");
	rmSync(lockFile, { force: true });
	// CLI：裸 --revive 与 --revive true 都必须生效。
	const cliHome = newHome();
	const cliSession = await newSession(["ok"]);
	const args = [
		"register",
		"--data",
		cliHome,
		"--source",
		server.dataDir,
		"--port",
		String(server.port),
		"--owner",
		scope().owner,
		"--root",
		scope().root,
		"--botId",
		scope().botId,
		"--projectId",
		scope().projectId,
		"--id",
		"dev-35",
		"--issue",
		"35",
		"--label",
		"命令行恢复",
		"--session",
		cliSession,
		"--workspace",
		cliSession,
	];
	const runCli = (extraArgs) =>
		new Promise((done) => {
			execFile(process.execPath, [scriptPath, ...args, ...extraArgs], { encoding: "utf8", windowsHide: true }, (error, stdout, stderr) =>
				done({ error, stdout, stderr }),
			);
		});
	assert.equal((await runCli([])).error, null);
	unregisterRun({ data: cliHome, id: "dev-35" });
	const bare = await runCli(["--revive"]);
	assert.equal(bare.error, null, String(bare.stderr));
	assert.deepEqual(readIsolatedRuns(cliHome, scope()).map((run) => run.id), ["dev-35"]);
	unregisterRun({ data: cliHome, id: "dev-35" });
	const valued = await runCli(["--revive", "true"]);
	assert.equal(valued.error, null, String(valued.stderr));
	assert.deepEqual(readIsolatedRuns(cliHome, scope()).map((run) => run.id), ["dev-35"]);
});

test("多实例：按端口分清单登记，重复登记不重复，跨实例冲突拒绝，撤销只动所在清单", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const a = await newSession(["ok"]);
	const b = await newSession(["ok"]);
	const otherPort = server.port === 1 ? 2 : server.port - 1;
	const thirdPort = otherPort === 1 ? 2 : otherPort - 1;
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	const legacyFile = join(home, "roamblocks", "isolated-runs.json");
	const instanceFile = join(home, "roamblocks", "isolated-instances", `${otherPort}.json`);
	await reg({ ...base, id: "dev-33", label: "开发 #33", session: a, workspace: a });
	await reg({ ...base, id: "dev-34", label: "开发 #34", session: b, workspace: b, port: otherPort });
	assert.deepEqual(readJson(legacyFile).runs.map((row) => row.id), ["dev-33"]);
	assert.deepEqual(readJson(instanceFile).runs.map((row) => row.id), ["dev-34"]);
	// 重复登记同一行：原地更新，不出现第二行。
	await reg({ ...base, id: "dev-34", label: "开发 #34 复核", session: b, workspace: b, port: otherPort });
	assert.deepEqual(readJson(instanceFile).runs.map((row) => [row.id, row.label]), [["dev-34", "开发 #34 复核"]]);
	// 同一登记键不能挂到另一台实例；同一会话不能登记两行。失败时不写任何文件。
	const instanceText = readFileSync(instanceFile, "utf8");
	await assert.rejects(reg({ ...base, id: "dev-34", label: "换实例", session: b, workspace: b, port: thirdPort }), /已登记在另一台实例/);
	await assert.rejects(reg({ ...base, id: "dev-35", label: "重复会话", session: a, workspace: a, port: otherPort }), /同一会话已登记为其它行/);
	assert.equal(readFileSync(instanceFile, "utf8"), instanceText);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-instances", `${thirdPort}.json`)), false);
	// 阅读端按各自端口显示两行，打开地址用各自端口。
	const rows = readIsolatedRuns(home, scope());
	assert.deepEqual(
		rows.map((run) => [run.id, run.state, run.canOpen]),
		[
			["dev-33", "idle", true],
			["dev-34", "idle", true],
		],
	);
	assert.equal(openIsolatedRun(home, scope(), "dev-34", rows[0].binding), null);
	assert.equal(openIsolatedRun(home, scope(), "dev-33", rows[0].binding), `http://127.0.0.1:${server.port}/at/w/${a}`);
	assert.equal(openIsolatedRun(home, scope(), "dev-34", rows[1].binding), `http://127.0.0.1:${otherPort}/at/w/${b}`);
	// once 缺省只刷新原清单；给出 --port 才刷新对应实例清单。
	const statusFile = join(home, "roamblocks", "isolated-runs", "dev-34.json");
	const before = readJson(statusFile).observedAt;
	await delay(5);
	assert.deepEqual((await once({ data: home, source: server.dataDir })).map((row) => row.id), ["dev-33"]);
	assert.equal(readJson(statusFile).observedAt, before);
	assert.deepEqual((await once({ data: home, source: server.dataDir, port: otherPort })).map((row) => row.id), ["dev-34"]);
	assert.ok(readJson(statusFile).observedAt > before);
	// 显式给出端口却没有那份清单时明确失败，不凭空创建。
	await assert.rejects(once({ data: home, source: server.dataDir, port: thirdPort }), /尚无该端口的登记清单/);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-instances", `${thirdPort}.json`)), false);
	// 撤销只动所在清单：实例清单那一行与状态文件消失，原清单原样保留。
	const legacyText = readFileSync(legacyFile, "utf8");
	unregisterRun({ data: home, id: "dev-34" });
	assert.equal(readFileSync(legacyFile, "utf8"), legacyText);
	// 实例清单撤销到空即删除，不占实例配额。
	assert.equal(existsSync(instanceFile), false);
	assert.equal(existsSync(statusFile), false);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33.json")), true);
	assert.throws(() => unregisterRun({ data: home, id: "dev-34" }), /没有这一行/);
	// 作用域不符时拒绝撤销，原记录保留。
	assert.throws(() => unregisterRun({ data: home, id: "dev-33", ...scope(), root: "C:/other-root" }), /作用域与本次不符/);
	assert.deepEqual(readJson(legacyFile).runs.map((row) => row.id), ["dev-33"]);
});

test("一轮多会话只核对实例一次；端口冲突或无法核实写 unknown 且不可打开", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const sessions = [await newSession(["ok"]), await newSession(["ok"]), await newSession(["ok"])];
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	for (let i = 0; i < sessions.length; i++)
		await reg({ ...base, id: `dev-28-${i}`, label: `行 ${i}`, session: sessions[i], workspace: sessions[i] });
	// 官方明确停机：整轮只核对一次实例，三条都写 offline。
	let calls = 0;
	const stopped = async () => {
		calls++;
		return { status: "stopped" };
	};
	const offline = await once({ data: home, source: server.dataDir }, { probe: stopped });
	assert.equal(calls, 1);
	assert.deepEqual(offline.map((row) => row.state), ["offline", "offline", "offline"]);
	// 端口冲突或无法核实（如登记端口被另一实例占用、来源目录不符、CLI 超时）：整轮只核对一次，写 unknown，不可打开且无活动。
	let unclearCalls = 0;
	const unverified = async () => {
		unclearCalls++;
		return { status: "unverified" };
	};
	const unknown = await once({ data: home, source: server.dataDir }, { probe: unverified });
	assert.equal(unclearCalls, 1);
	assert.deepEqual(unknown.map((row) => row.state), ["unknown", "unknown", "unknown"]);
	for (let i = 0; i < sessions.length; i++) {
		const status = readJson(join(home, "roamblocks", "isolated-runs", `dev-28-${i}.json`));
		assert.equal(status.state, "unknown");
		assert.equal(status.lastActivity, undefined);
		assert.equal(readIsolatedRuns(home, scope()).find((row) => row.id === `dev-28-${i}`).canOpen, false);
	}
});

test("实例重启后不假绿：停止期间 offline，恢复后自动重试回落真实状态", { timeout: 120_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	let mode = "running";
	const probe = async () => ({ status: mode });
	await reg({ data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session }, { probe });
	const statusFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
	const registryFile = join(home, "roamblocks", "isolated-runs.json");
	assert.equal(readJson(statusFile).state, "idle");
	// 官方明确停机：必须写 offline，不能保留旧状态。
	mode = "stopped";
	assert.equal((await once({ data: home, source: server.dataDir }, { probe }))[0].state, "offline");
	assert.equal(readJson(statusFile).state, "offline");
	// 重启真实隔离实例：状态从实例数据目录重新读取，不沿用内存或旧文件。
	server = await server.restart(context);
	await waitReady();
	const observed = await observeRun(server.dataDir, server.port, { id: "dev-28", session, workspace: session }, Date.now(), { status: "running" });
	assert.equal(observed.state, "idle");
	// 登记端口更新为新端口后重新落盘，恢复后读者可跳；点击地址指向重启后实例的官方会话路径。
	writeFileSync(registryFile, JSON.stringify({ ...readJson(registryFile), port: server.port }));
	mode = "running";
	assert.equal((await once({ data: home, source: server.dataDir }, { probe }))[0].state, "idle");
	assert.ok(Date.now() - readJson(statusFile).observedAt < 30_000);
	const [{ binding }] = readIsolatedRuns(home, scope());
	assert.equal(openIsolatedRun(home, scope(), "dev-28", binding), `http://127.0.0.1:${server.port}/at/w/${session}`);
});

test("单行状态文件不可写只影响本行，其它任务照常刷新；目录整体错误仍严格拒绝", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const a = await newSession(["ok"]);
	const b = await newSession(["ok"]);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 28 };
	await reg({ ...base, id: "dev-28", label: "开发 #28", session: a, workspace: a });
	await reg({ ...base, id: "dev-28-b", label: "另一会话", session: b, workspace: b });
	const statusDir = join(home, "roamblocks", "isolated-runs");
	const badFile = join(statusDir, "dev-28.json");
	const goodFile = join(statusDir, "dev-28-b.json");
	// A 的状态文件路径被占成目录：不可覆盖、不可删除，但 B 照常刷新。
	rmSync(badFile, { force: true });
	mkdirSync(badFile);
	const before = readJson(goodFile).observedAt;
	await delay(5);
	const results = await once({ data: home, source: server.dataDir });
	assert.deepEqual(
		results.map((row) => [row.id, !!row.error, row.state]),
		[
			["dev-28", true, "unknown"],
			["dev-28-b", false, "idle"],
		],
	);
	assert.ok(readJson(goodFile).observedAt > before);
	assert.equal(statSync(badFile).isDirectory(), true);
	// 链接（目录联接）同样拒绝覆盖且不写穿目标，B 仍照常刷新。
	rmSync(badFile, { recursive: true, force: true });
	const target = mkdtempSync(join(runRoot, "link-target-"));
	symlinkSync(target, badFile, "junction");
	const beforeGood = readJson(goodFile).observedAt;
	await delay(5);
	const second = await once({ data: home, source: server.dataDir });
	assert.deepEqual(
		second.map((row) => [row.id, !!row.error]),
		[
			["dev-28", true],
			["dev-28-b", false],
		],
	);
	assert.ok(readJson(goodFile).observedAt > beforeGood);
	assert.equal(existsSync(join(target, "dev-28.json")), false);
	rmSync(badFile, { recursive: true, force: true });
	// 常驻观察：A 持续报错不阻塞、不停止 watcher，B 连续刷新。
	mkdirSync(badFile);
	const controller = new AbortController();
	const lines = [];
	let goodTicks = 0;
	const watch = watchRuns(
		{ data: home, source: server.dataDir, interval: 1_000 },
		{
			signal: controller.signal,
			probe: runningProbe,
			announce: (line) => {
				lines.push(line);
				if (line === "dev-28-b idle" && ++goodTicks >= 2) controller.abort();
			},
		},
	);
	await watch;
	assert.ok(lines.filter((line) => line === "dev-28 error").length >= 2);
	assert.ok(lines.filter((line) => line === "dev-28-b idle").length >= 2);
	// 整体目录变成链接时仍严格拒绝，不按行吞掉。
	rmSync(badFile, { recursive: true, force: true });
	rmSync(statusDir, { recursive: true, force: true });
	const elsewhere = mkdtempSync(join(runRoot, "elsewhere-"));
	symlinkSync(elsewhere, statusDir, "junction");
	await assert.rejects(once({ data: home, source: server.dataDir }), /isolated-runs 不是普通目录/);
});

test("官方 status 输出解析：只认来源目录与登记端口都吻合的 running", { timeout: 30_000 }, async (t) => {
	const dir = realpathSync(mkdtempSync(join(runRoot, "parse-dir-")));
	const other = realpathSync(mkdtempSync(join(runRoot, "parse-other-")));
	const port = server.port;
	const output = [
		"running",
		`  data directory  ${dir}`,
		`  port            ${port}`,
		"  pid             123",
		"  workers         none",
		"  version         1.11.0",
		"  started         2026-12-29T00:00:00.000Z",
		"  failing         none",
	].join("\n");
	assert.deepEqual(parseInstanceStatus(output, dir, port), { status: "running" });
	// 登记端口与实例实际端口不符（端口被另一实例占用或登记错误）：不能核实。
	assert.deepEqual(parseInstanceStatus(output, dir, port === 1 ? 2 : port - 1), { status: "unverified" });
	// 状态报告的来源目录与 --source 不符：不能核实。
	assert.deepEqual(parseInstanceStatus(output, other, port), { status: "unverified" });
	// 官方明确未运行或启动中：按离线；证明失败、未知和空输出不能核实。
	assert.deepEqual(parseInstanceStatus(`not running\n  data directory  ${dir}`, dir, port), { status: "stopped" });
	assert.deepEqual(parseInstanceStatus("starting", dir, port), { status: "stopped" });
	assert.deepEqual(
		parseInstanceStatus("held by a process that could not prove it is this Pi's server", dir, port),
		{ status: "unverified" },
	);
	assert.deepEqual(parseInstanceStatus("", dir, port), { status: "unverified" });
	// 兼容字段与 running 同一行的输出；端口或目录仍须吻合。
	const single = `running  data directory  ${dir}  port            ${port}  pid             1  version         1.11.0  started         2026-12-29T00:00:00.000Z`;
	assert.deepEqual(parseInstanceStatus(single, dir, port), { status: "running" });
	assert.deepEqual(parseInstanceStatus(single, dir, port === 1 ? 2 : port - 1), { status: "unverified" });
});

test("真实临时 loopback CLI：官方 status 正例、停放离线、端口冲突与另一台复用端口反例", { timeout: 180_000 }, async (t) => {
	const piCli = realpathSync(
		join(import.meta.dirname, "..", "plugins/roamblocks-home/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"),
	);
	const run = (args, options = {}) =>
		new Promise((done) => {
			execFile(
				process.execPath,
				args,
				{ encoding: "utf8", windowsHide: true, maxBuffer: 256 * 1024, timeout: 60_000, ...options },
				(error, stdout, stderr) => done({ error, stdout, stderr }),
			);
		});
	const waitStatus = async (dir, port, want) => {
		const until = Date.now() + 30_000;
		let last;
		while (Date.now() < until) {
			last = await verifyInstance(dir, port, { piCli });
			if (last.status === want) return last;
			await delay(200);
		}
		throw new Error(`临时 Pi 未在 127.0.0.1 达到 ${want}，实际 ${last?.status}`);
	};
	// 仅使用本次临时目录与空闲本机端口，不启动任何已暂停实例，不触碰正式实例，也不联网。
	const base = realpathSync(mkdtempSync(join(runRoot, "cli-live-")));
	const dirA = join(base, "a");
	const dirB = join(base, "b");
	mkdirSync(join(dirA, "server"), { recursive: true });
	mkdirSync(dirB, { recursive: true });
	// 用测试服务里已核会话的只读数据库副本作为临时实例内容，产生真实过往活动时间。
	const session = await newSession(["ok"]);
	await send(session, "hello");
	let activity;
	const until = Date.now() + 25_000;
	while (Date.now() < until) {
		const agent = storeAgent(session);
		if (agent.run.kind === "idle" && agent.lastMessageAt > 0) {
			activity = agent.lastMessageAt;
			break;
		}
		await delay(50);
	}
	assert.ok(Number.isSafeInteger(activity) && activity > 0);
	for (const name of ["store.sqlite", "store.sqlite-wal", "store.sqlite-shm"]) {
		const from = join(server.dataDir, "server", name);
		if (existsSync(from)) copyFileSync(from, join(dirA, "server", name));
	}
	const port = await freePort();
	const otherPort = await freePort();
	const home = newHome();
	const cliArgs = (command, dir, extra = []) => [
		scriptPath,
		command,
		"--data",
		home,
		"--source",
		dir,
		"--pi-cli",
		piCli,
		...extra,
	];
	const registered = [
		"--port",
		String(port),
		"--owner",
		scope().owner,
		"--root",
		scope().root,
		"--botId",
		scope().botId,
		"--projectId",
		scope().projectId,
		"--id",
		"dev-28",
		"--issue",
		"28",
		"--label",
		"开发 #28",
		"--session",
		session,
		"--workspace",
		session,
	];
	try {
		// 正例：在分配的固定端口启动临时官方 CLI 服务，status 报告的来源目录与端口吻合。
		const startedA = await run([piCli, "--dir", dirA, "--port", String(port)]);
		assert.equal(startedA.error, null);
		await waitStatus(dirA, port, "running");
		// 登记与一次核实经真实 CLI 核对通过，读到真实 idle 与历史活动。
		const reg = await run(cliArgs("register", dirA, registered));
		assert.equal(reg.error, null);
		assert.equal(reg.stdout.trim(), "dev-28 idle");
		const positive = await run(cliArgs("once", dirA));
		assert.equal(positive.error, null);
		assert.equal(positive.stdout.trim(), "dev-28 idle");
		const statusFile = join(home, "roamblocks", "isolated-runs", "dev-28.json");
		const online = readJson(statusFile);
		assert.equal(online.state, "idle");
		assert.equal(online.lastActivity, activity);
		const [{ binding }] = readIsolatedRuns(home, scope());
		assert.ok(binding);
		// 端口冲突：同一个真实实例报告 running，但登记端口指向别的端口，不能核实为同一实例。
		assert.deepEqual(await verifyInstance(dirA, otherPort, { piCli }), { status: "unverified" });
		// 旧实例关停：官方明确 not running → 离线；源仍可核实时保留同一会话真实过往活动，不把探活时间当活动。
		const stopped = await run([piCli, "--dir", dirA, "stop"]);
		assert.equal(stopped.error, null);
		await waitStatus(dirA, port, "stopped");
		const offlineRun = await run(cliArgs("once", dirA));
		assert.equal(offlineRun.error, null);
		assert.equal(offlineRun.stdout.trim(), "dev-28 offline");
		const offline = readJson(statusFile);
		assert.equal(offline.state, "offline");
		assert.equal(offline.lastActivity, activity);
		assert.ok(offline.observedAt > activity);
		assert.deepEqual(readIsolatedRuns(home, scope()), [
			{ id: "dev-28", issue: 28, label: "开发 #28", state: "offline", lastActivity: activity, canOpen: false },
		]);
		assert.equal(openIsolatedRun(home, scope(), "dev-28", binding), null);
		// 另一台实例复用同一端口：旧源仍按官方 not running 记离线，绝不被端口新主人带成在线或工作中。
		const startedB = await run([piCli, "--dir", dirB, "--port", String(port)]);
		assert.equal(startedB.error, null);
		await waitStatus(dirB, port, "running");
		assert.deepEqual(await verifyInstance(dirA, port, { piCli }), { status: "stopped" });
		assert.deepEqual(await verifyInstance(dirB, port, { piCli }), { status: "running" });
		const elsewhere = await run(cliArgs("once", dirA));
		assert.equal(elsewhere.error, null);
		assert.equal(elsewhere.stdout.trim(), "dev-28 offline");
		const stillOffline = readJson(statusFile);
		assert.equal(stillOffline.state, "offline");
		assert.equal(stillOffline.lastActivity, activity);
		assert.equal(openIsolatedRun(home, scope(), "dev-28", binding), null);
	} finally {
		await run([piCli, "--dir", dirA, "stop"]).catch(() => {});
		await run([piCli, "--dir", dirB, "stop"]).catch(() => {});
	}
});

test("命令行：一次核实与恶意参数只报原因", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	await reg({ data: home, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session });
	// 用异步子进程，让本进程内的测试服务事件循环持续应答子进程的本机请求。
	const runCli = (...args) =>
		new Promise((done) => {
			execFile(
				process.execPath,
				[scriptPath, ...args],
				{ encoding: "utf8", windowsHide: true },
				(error, stdout, stderr) => done({ error, stdout, stderr }),
			);
		});
	const onceRun = await runCli("once", "--data", home, "--source", server.dataDir);
	assert.equal(onceRun.error, null);
	assert.equal(onceRun.stdout.trim(), "dev-28 idle");
	const bad = await runCli("once", "--data", home, "--source", server.dataDir, "--bogus", "1");
	assert.ok(bad.error);
	assert.equal(bad.error.code, 1);
	assert.match(String(bad.stderr), /未知参数/);
	assert.equal(String(bad.stderr).includes(home), false);
	// 失败路径不回显本机路径或底层文件系统异常细节。
	const missingData = await runCli("once", "--data", join(runRoot, "missing-home"), "--source", server.dataDir);
	assert.ok(missingData.error);
	assert.match(String(missingData.stderr), /数据目录不可用/);
	assert.equal(String(missingData.stderr).includes(runRoot), false);
	// 底层 fs 异常（数据路径是普通文件）：折叠为通用失败，不打印异常消息里的路径。
	const notDir = join(runRoot, "not-a-dir.txt");
	writeFileSync(notDir, "x");
	const rawFs = await runCli("once", "--data", notDir, "--source", server.dataDir);
	assert.ok(rawFs.error);
	assert.match(String(rawFs.stderr), /操作失败/);
	assert.equal(String(rawFs.stderr).includes(notDir), false);
	assert.equal(String(rawFs.stderr).includes(runRoot), false);
	// 单行状态文件不可写时 CLI 仍刷新其它行并标出错误行，输出不含本机路径。
	const brokenHome = newHome();
	const second = await newSession(["ok"]);
	await reg({ data: brokenHome, source: server.dataDir, port: server.port, ...scope(), id: "dev-28", issue: 28, label: "开发 #28", session, workspace: session });
	await reg({ data: brokenHome, source: server.dataDir, port: server.port, ...scope(), id: "dev-29", issue: 28, label: "第二行", session: second, workspace: second });
	const blocked = join(brokenHome, "roamblocks", "isolated-runs", "dev-28.json");
	rmSync(blocked, { force: true });
	mkdirSync(blocked);
	const partial = await runCli("once", "--data", brokenHome, "--source", server.dataDir);
	assert.equal(partial.error, null);
	assert.equal(partial.stdout.trim(), "dev-28 unknown error\ndev-29 idle");
	assert.equal(String(partial.stderr).includes(brokenHome), false);
	// 显式 --pi-cli 入口不存在时安全拒绝，不回显路径。
	const badCli = await runCli("once", "--data", home, "--source", server.dataDir, "--pi-cli", join(runRoot, "missing-cli.js"));
	assert.ok(badCli.error);
	assert.equal(badCli.error.code, 1);
	assert.match(String(badCli.stderr), /Pi CLI 入口不可用/);
	assert.equal(String(badCli.stderr).includes(runRoot), false);
});


test("撤销先落凭据：并发写回旧清单也不恢复，心跳不复活，自动登记拒绝，人工 revive 才恢复", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	const registryFile = join(home, "roamblocks", "isolated-runs.json");
	await reg({ ...base, id: "dev-33", label: "开发 #33", session, workspace: session });
	const stale = readFileSync(registryFile, "utf8");
	const [{ binding }] = readIsolatedRuns(home, scope());
	assert.ok(binding);
	unregisterRun({ data: home, id: "dev-33" });
	// 另一个进程把旧清单写回：行又出现在清单里，但凭据压制它。
	writeFileSync(registryFile, stale);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	assert.equal(openIsolatedRun(home, scope(), "dev-33", binding), null);
	// 心跳不得为已撤销的行写状态文件，也不得把它报成可打开。
	assert.deepEqual(await once({ data: home, source: server.dataDir }), []);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs", "dev-33.json")), false);
	assert.equal(openIsolatedRun(home, scope(), "dev-33", binding), null);
	// 凭据可核对：外部能看到这一行被撤销过。
	const receipts = revokedRuns(home, scope());
	assert.equal(receipts.length, 1);
	assert.equal(receipts[0].id, "dev-33");
	assert.equal(receipts[0].session, session);
	assert.ok(receipts[0].receipt.length >= 16);
	// 自动登记（不带 revive）绝不恢复已撤销的任务。
	await assert.rejects(reg({ ...base, id: "dev-33", label: "自动恢复", session, workspace: session }), /已撤销/);
	// 换个登记键复活同一个会话同样拒绝。
	await assert.rejects(reg({ ...base, id: "dev-33-b", label: "换名恢复", session, workspace: session }), /已撤销/);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	// 人工重新登记必须显式 revive，成功后凭据清除、行恢复可见。
	await reg({ ...base, id: "dev-33", label: "人工恢复", session, workspace: session, revive: true });
	assert.deepEqual(revokedRuns(home, scope()), []);
	assert.deepEqual(readIsolatedRuns(home, scope()).map((run) => run.id), ["dev-33"]);
});

test("凭据损坏或读不到时拒绝自动登记；大小写别名与换名复活在锁内拒绝", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	const other = await newSession(["ok"]);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	await reg({ ...base, id: "dev-33", label: "开发 #33", session, workspace: session });
	// Windows 下大小写变体共用同一个状态文件，必须视为同一行。
	await assert.rejects(reg({ ...base, id: "DEV-33", label: "别名", session: other, workspace: other }), /身份已变化/);
	assert.deepEqual(readJson(join(home, "roamblocks", "isolated-runs.json")).runs.map((row) => row.id), ["dev-33"]);
	// 凭据损坏：无法确认是否已撤销时拒绝自动登记，不当作没撤销过。
	unregisterRun({ data: home, id: "dev-33" });
	writeFileSync(join(home, "roamblocks", "isolated-revoked", "dev-33.json"), "{");
	await assert.rejects(reg({ ...base, id: "dev-34", label: "新行", session: other, workspace: other }), /撤销凭据不可读/);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
});

test("登记锁：他人持锁时失败并可重试，持锁进程已退出时接管；空实例清单不占配额", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const session = await newSession(["ok"]);
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	const lockFile = join(home, "roamblocks", "isolated-runs.lock");
	// 另一个存活进程持锁：登记失败并提示重试，不覆盖、不阻塞写盘。
	writeFileSync(lockFile, JSON.stringify({ pid: process.pid, token: "other", at: Date.now() }));
	await assert.rejects(reg({ ...base, id: "dev-33", label: "开发 #33", session, workspace: session }), /另一进程正在登记或撤销/);
	assert.equal(existsSync(join(home, "roamblocks", "isolated-runs.json")), false);
	// 持锁进程已退出：接管后可以登记，不会永久卡死。
	writeFileSync(lockFile, JSON.stringify({ pid: 999999, token: "dead", at: Date.now() }));
	await reg({ ...base, id: "dev-33", label: "开发 #33", session, workspace: session });
	assert.equal(existsSync(lockFile), false);
	// 另一台实例撤销到空：实例清单删除，不占实例配额。
	const otherPort = server.port === 1 ? 2 : server.port - 1;
	const second = await newSession(["ok"]);
	await reg({ ...base, id: "dev-34", label: "开发 #34", session: second, workspace: second, port: otherPort });
	const instanceFile = join(home, "roamblocks", "isolated-instances", `${otherPort}.json`);
	assert.equal(existsSync(instanceFile), true);
	unregisterRun({ data: home, id: "dev-34" });
	assert.equal(existsSync(instanceFile), false);
	assert.deepEqual(readIsolatedRuns(home, scope()).map((run) => run.id), ["dev-33"]);
});

test("反向并发：撤销读到的旧清单不会写丢并发的登记；争锁即失败且凭据已生效", { timeout: 60_000 }, async (t) => {
	const home = newHome();
	const first = await newSession(["ok"]);
	const second = await newSession(["ok"]);
	const third = await newSession(["ok"]);
	const otherPort = server.port === 1 ? 2 : server.port - 1;
	const base = { data: home, source: server.dataDir, port: server.port, ...scope(), issue: 33 };
	const legacyFile = join(home, "roamblocks", "isolated-runs.json");
	const lockFile = join(home, "roamblocks", "isolated-runs.lock");
	await reg({ ...base, id: "dev-33", label: "开发 #33", session: first, workspace: first });
	// 另一进程持锁：撤销争锁立即失败并提示重试，不等待；凭据已先落盘，这一行已被压制。
	writeFileSync(lockFile, JSON.stringify({ pid: process.pid, token: "other", at: Date.now() }));
	assert.throws(() => unregisterRun({ data: home, id: "dev-33" }), /另一进程正在登记或撤销/);
	assert.deepEqual(readIsolatedRuns(home, scope()), []);
	// 撤销失败期间另一进程登记了新行：撤销重试时在锁内重读，必须保留新登记，不得写丢。
	rmSync(lockFile, { force: true });
	await reg({ ...base, id: "dev-34", label: "开发 #34", session: second, workspace: second });
	unregisterRun({ data: home, id: "dev-33" });
	assert.deepEqual(readJson(legacyFile).runs.map((row) => row.id), ["dev-34"]);
	assert.deepEqual(readIsolatedRuns(home, scope()).map((run) => run.id), ["dev-34"]);
	// 附加清单与最后一行删除同样不写丢：争锁失败不删清单，重试后按锁内最新内容处理。
	await reg({ ...base, id: "dev-35", label: "开发 #35", session: third, workspace: third, port: otherPort });
	const instanceFile = join(home, "roamblocks", "isolated-instances", `${otherPort}.json`);
	writeFileSync(lockFile, JSON.stringify({ pid: process.pid, token: "other", at: Date.now() }));
	assert.throws(() => unregisterRun({ data: home, id: "dev-35" }), /另一进程正在登记或撤销/);
	assert.equal(existsSync(instanceFile), true);
	rmSync(lockFile, { force: true });
	unregisterRun({ data: home, id: "dev-35" });
	assert.equal(existsSync(instanceFile), false);
	assert.deepEqual(readIsolatedRuns(home, scope()).map((run) => run.id), ["dev-34"]);
});

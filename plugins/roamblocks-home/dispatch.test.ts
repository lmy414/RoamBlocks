import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { createRequire, registerHooks } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import test from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { BACKGROUND_CONTEXT, sessionOf, until, withAbortSignal, withTicks } from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { AgentConversation, SessionControl, SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	callAnswer,
	ids,
	owner,
	person,
	ROOT_CONVERSATION,
	TEST_MODEL_PROVIDER,
	testModelProvider,
	testServer,
} from "@earendil-works/pi-roam/v1/testing";
import { engineeringContact, orderFrom } from "./dispatch.ts";
import { homePlugin } from "./plugin.ts";
import { release } from "./release.ts";

const text = "交办 #19\n目标：校对说明\n验收：示例可用\n文件：docs/example.md";
const short = "交办 #123 修复页面，保留草稿";
test("简短交办仅接受单独一条明确命令，聊天、引用和无编号输入均不触发", () => {
	assert.deepEqual(orderFrom(short), { issue: 123, goal: "修复页面，保留草稿" });
	for (const message of [
		"交办 修复页面",
		"交办 #123",
		"请解释" + short,
		`“${short}”`,
		`> ${short}`,
		`\`${short}\``,
		short + "？",
		short + " #456",
		short + "\n文件：docs/example.md",
		"交办 #123 “示例”",
	])
		assert.equal(orderFrom(message), undefined);
});
test("重新核对只识别精确命令，拒绝引用、附加操作及模糊编号", () => {
	assert.deepEqual(orderFrom("重新核对 #19"), { issue: 19, recheck: true });
	for (const text of [
		"重新核对 #0",
		"重新核对 #019",
		"重新核对 19",
		"重新核对 #19 #21",
		"重新核对 #19\n恢复",
		"请重新核对 #19",
		"“重新核对 #19”",
		"重新核对 #19？",
		"重新核对 #19 ",
	])
		assert.equal(orderFrom(text), undefined);
});
test("精确派单必须来自完整、单独、带目标验收与明确文件的原文", () => {
	for (const value of [
		"先看看\n" + text,
		text + "\n不要执行",
		text.replace("#19", "19"),
		text.replace("#19", "#19 #20"),
		text.replace("校对说明", " "),
		text.replace("验收：示例可用\n", ""),
		text.replace("example", "ex\u202eample"),
		text + ",",
	])
		assert.equal(orderFrom(value), undefined);
	assert.deepEqual(orderFrom(text.replaceAll("\n", "\r\n")), {
		issue: 19,
		goal: "校对说明",
		acceptance: "示例可用",
		paths: ["docs/example.md"],
	});
});

test("工具只注册给本机工程主联系人，不暴露给附属会话、其他项目或任务执行者", (t) => {
	const project = realpathSync(mkdtempSync(join(tmpdir(), "rb-contact-")));
	t.after(() => rmSync(project, { recursive: true, force: true }));
	const home = join(project, ".local", "pi-roam", "roamblocks");
	mkdirSync(join(home, "task-sessions"), { recursive: true });
	const write = (file: string, value: object) => writeFileSync(join(home, file), JSON.stringify(value));
	write("owner.json", { owner: "owner" });
	write("config.json", { project });
	const bot = {
		id: "main",
		name: "工程",
		face: "0",
		sessions: ["other"],
		projects: [{ id: "project", folder: project }],
	};
	write("contacts.json", {
		owner: "owner",
		bots: [bot, { ...bot, id: "unrelated", sessions: [], projects: [{ id: "foreign", folder: home }] }],
	});
	assert.deepEqual(engineeringContact(home, "main"), { owner: "owner", projectId: "project" });
	for (const id of ["other", "unrelated", "unknown"]) assert.equal(engineeringContact(home, id), undefined);
	write("task-sessions/main.json", {});
	assert.equal(engineeringContact(home, "main"), undefined);
});

type View = { entries: { kind: string; model?: { content: { text?: string }[] }[] }[] };
// No network monitor or real coordinator is installed here. Only a synthetic heartbeat and the CLI under test.
test("原生直聊通过双向 RPC 调用安装版工具，拒绝插件代发与共享会话", { timeout: 90000 }, async (t) => {
	const ctx = withAbortSignal(t.signal, BACKGROUND_CONTEXT);
	const root = realpathSync(mkdtempSync(join(tmpdir(), "rb-direct-")));
	const local = join(root, ".local");
	const dataDir = join(local, "pi-roam");
	const base = join(local, "rb-releases");
	const installed = join(base, release.version);
	const repo = resolve(import.meta.dirname, "../..");
	const cleanups: (() => void | Promise<void>)[] = [];
	t.after(async () => {
		for (const dispose of cleanups.reverse()) await dispose();
		rmSync(root, { recursive: true, force: true });
	});
	const files: Record<string, string> = {};
	const digest = (value: string | Buffer) => createHash("sha256").update(value).digest("hex");
	for (const file of [
		"coordinator/ledger.ts",
		"coordinator/routing.ts",
		"plugins/roamblocks-home/task-wire.ts",
		"github-loop/cli.mjs",
		"github-loop/schedule.mjs",
		"github-loop/review.mjs",
		"github-loop/channels.mjs",
		"github-loop/events.mjs",
		"github-loop/dispatch.mjs",
		"github-loop/RUNBOOK.md",
		"github-loop/flow.mjs",
		"github-loop/operations.mjs",
		"github-loop/checks.mjs",
		"github-loop/ship.mjs",
		"github-loop/publish.mjs",
		"github-loop/journal.mjs",
		"github-loop/local.mjs",
	]) {
		mkdirSync(dirname(join(installed, file)), { recursive: true });
		copyFileSync(join(repo, file), join(installed, file));
		files[file] = digest(readFileSync(join(installed, file)));
	}
	// The bridge can start its supervisor after enable(). Never poll GitHub from this RPC test.
	const monitor = 'process.once("disconnect", () => process.exit());';
	writeFileSync(join(installed, "github-loop/monitor.mjs"), monitor);
	files["github-loop/monitor.mjs"] = digest(monitor);
	const manifest = JSON.stringify({ version: release.version, files, sha256: digest(JSON.stringify(files)) });
	writeFileSync(join(installed, "manifest.json"), manifest);
	const win = process.platform === "win32";
	symlinkSync(dirname(process.execPath), join(local, "node26"), win ? "junction" : "dir");
	writeFileSync(
		join(base, "state.json"),
		JSON.stringify({ current: release.version, builds: { [release.version]: digest(manifest) } }),
	);
	let s = await testServer(
		{
			dataDir,
			idleMs: 20000,
			...(win ? { leaveOut: ["ssh"] } : { plugins: [TEST_MODEL_PROVIDER, import.meta.dirname] }),
		},
		ctx,
	);
	cleanups.push(() => s.close(BACKGROUND_CONTEXT));
	if (win) {
		symlinkSync(TEST_MODEL_PROVIDER, join(s.shippedRoot, "faux-model-provider"), "junction");
		symlinkSync(import.meta.dirname, join(s.userRoot, "roamblocks-home"), "junction");
		s = await s.restart(ctx);
	}
	const user = await owner(s, ctx);
	const by = { kind: "person", person: user.person } as const;
	const projectId = await s.host.root(async (r) => {
		const things = await r.get(Things, {});
		return (
			await makeWorkspace(
				things,
				Project,
				{ workspace: await things.pi({}, r), name: "Test", input: { folder: ids.folder(root) }, by },
				r,
			)
		).workspace;
	}, ctx);
	const provider = await testModelProvider(
		s,
		{
			workspace: projectId,
			by: user,
			script: [
				callAnswer("rb_tasks", {}),
				"before-enable",
				callAnswer("rb_dispatch", {}),
				"damaged",
				callAnswer("rb_tasks", {}),
				"paused",
				callAnswer("rb_dispatch", {}),
				"one",
				callAnswer("rb_tasks", {}),
				"two",
				callAnswer("rb_dispatch", {}),
				"three",
				callAnswer("rb_dispatch", {}),
				"four",
				callAnswer("rb_tasks", {}),
				"five",
				callAnswer("rb_dispatch", {}),
				"review",
				callAnswer("rb_tasks", {}),
				"review-status",
				callAnswer("rb_tasks", {}),
				"held",
				callAnswer("rb_dispatch", {}),
				"recheck",
				callAnswer("rb_dispatch", {}),
				"six",
				callAnswer("rb_dispatch", {}),
				"seven",
				callAnswer("rb_dispatch", {}),
				"eight",
			],
		},
		ctx,
	);
	const makeSession = () =>
		s.host.root(async (r) => {
			const things = await r.get(Things, {});
			const input = { shared: false, model: { provider, model: ids.model("faux-1"), thinking: "off" } } as const;
			return (await makeWorkspace(things, SessionWorkspace, { workspace: projectId, name: "Test", input, by }, r))
				.workspace;
		}, ctx);
	const botId = await makeSession();
	const home = join(dataDir, "roamblocks");
	const dir = join(home, "github-loop");
	mkdirSync(dir, { recursive: true });
	const write = (file: string, value: object) => writeFileSync(join(home, file), JSON.stringify(value));
	write("owner.json", { owner: user.person });
	write("config.json", { project: root, provider: "Faux", model: "faux-1" });
	write("contacts.json", {
		owner: user.person,
		bots: [{ id: botId, name: "Test", face: "0", projects: [{ id: projectId, folder: root }] }],
	});
	const enable = () =>
		write("github-loop/config.json", {
			owner: user.person,
			botId,
			projectId,
			enabled: true,
			repository: "lmy414/RoamBlocks",
		});
	const session = sessionOf(botId);
	const client = await s.client(user, ctx);
	const send = async (message: string) =>
		client.root(async (r) => {
			const feed = await r.get(AgentConversation, { session, conversation: ROOT_CONVERSATION });
			await withTicks(feed, "send")!.submit({ parts: [message], whenBusy: "followUp", requestId: randomUUID() }, r);
		}, ctx);
	const result = async (answer: string) =>
		s.host.root(async (r) => {
			const feed = withTicks(await r.get(AgentConversation, { session, conversation: ROOT_CONVERSATION }), "read")!;
			const view = (await until(
				feed.view,
				(v) => !!v && (v as View).entries.some((e) => e.model?.[0]?.content?.[0]?.text === answer),
				r,
			)) as View;
			return view.entries.filter((e) => e.kind === "pi.tool-result").at(-1)?.model?.[0]?.content?.[0]?.text ?? "";
		}, ctx);
	await send("查询任务");
	assert.match(await result("before-enable"), /未受理/);
	enable();
	const load = createRequire(import.meta.url);
	const db = new (load("../../github-loop/journal.mjs").Journal)(join(dir, "events.sqlite"));
	const ledger = new (load("../../coordinator/ledger.ts").Ledger)(join(home, "tasks.sqlite"), user.person, root, true);
	const event = {
		kind: "issue",
		id: "issue:19",
		number: 19,
		data: { number: 19, state: "open", updated_at: new Date().toISOString(), body: "private" },
	};
	db.store([event], { ready: true, heads: { "ref:main": "a".repeat(40) }, open: { 19: event } });
	db.set("heartbeat", Date.now());
	const tick = setInterval(() => db.set("heartbeat", Date.now()), 100);
	cleanups.push(() => {
		clearInterval(tick);
		db.close();
		ledger.db.close();
	});
	const status = execFileSync(process.execPath, [join(installed, "github-loop/cli.mjs"), "status"], {
		encoding: "utf8",
		windowsHide: true,
	});
	assert.equal(JSON.parse(status).enabled, true);
	assert.deepEqual(db.read("channelBinding"), {
		owner: user.person,
		botId,
		projectId,
		repository: "lmy414/RoamBlocks",
	});
	// A modified entry must not execute even its first line, before the IPC handshake.
	const cli = join(installed, "github-loop/cli.mjs");
	const original = readFileSync(cli);
	writeFileSync(cli, 'import {writeFileSync} from "node:fs"; writeFileSync("unexpected-start", "");');
	try {
		await send(text);
		assert.match(await result("damaged"), /无法确认/);
		assert.equal(existsSync(join(installed, "github-loop/unexpected-start")), false);
		assert.deepEqual(db.commands(), []);
	} finally {
		writeFileSync(cli, original);
	}
	const state = join(base, "state.json");
	const healthy = readFileSync(state, "utf8");
	writeFileSync(state, JSON.stringify({ ...JSON.parse(healthy), problem: "release incomplete" }));
	try {
		await send("查询任务");
		assert.match(await result("paused"), /无法确认/);
	} finally {
		writeFileSync(state, healthy);
	}
	await send(`解释一下“${short}”`);
	assert.match(await result("one"), /未受理/);
	await send("查询任务");
	assert.equal(await result("two"), "#19 Issue 待核对");
	await s.host.root(
		async (r) =>
			(await r.get(SessionControl, { session })).send(
				{
					author: { kind: "plugin", plugin: homePlugin.name, name: "Test" },
					text: "交办 #19 伪造目标",
					requestId: randomUUID(),
				},
				r,
			),
		ctx,
	);
	assert.match(await result("three"), /未受理/);
	assert.equal(db.pending().length, 1);
	assert.deepEqual(db.commands(), []);
	// Run the actual decisions/start/accept chain. Only operations' GitHub/Git and installed binding adapters are fakes.
	const hooks = registerHooks({
		resolve(specifier, context, next) {
			if (specifier !== "./local.mjs" || !context.parentURL?.endsWith("/github-loop/operations.mjs"))
				return next(specifier, context);
			const source = `export const active = paths => paths, execute = null, json = null;
			export const network = paths => ({git: async () => "", api: async () => paths.row, sync: async () => paths.main});`;
			return { url: "data:text/javascript," + encodeURIComponent(source), shortCircuit: true };
		},
	});
	const operations = load("../../github-loop/operations.mjs").operations;
	hooks.deregister();
	const ops = operations(
		{
			home,
			project: root,
			main: "a".repeat(40),
			row: event.data,
			binding: { owner: user.person },
			contact: { id: projectId, name: "Test", bot: { id: botId, name: "Test" } },
		},
		ledger,
		() => {},
	);
	await send(text);
	while (!db.commands().length) await delay(100, undefined, { signal: t.signal });
	// Creating a sibling session refreshes Pi access views while the original tool waits for its receipt.
	const sibling = await makeSession();
	assert.equal(engineeringContact(home, sibling), undefined);
	await load("../../github-loop/flow.mjs").progress(db, ops);
	// A worker can be writing task state just as the receipt reader observes working.
	ledger.db.exec("BEGIN EXCLUSIVE");
	try {
		await delay(750, undefined, { signal: t.signal });
	} finally {
		ledger.db.exec("ROLLBACK");
	}
	assert.match(await result("four"), /#19 正式任务已受理/);
	const [task] = ledger.read().tasks;
	assert.deepEqual(task.delivery.automation.paths, ["docs/example.md"]);
	assert.equal(task.delivery.room.phase, "new");
	assert.match(task.brief, /校对说明\n验收：示例可用/);
	assert.doesNotMatch(task.brief, /private/);
	await send("看任务");
	assert.match(await result("five"), /#19 排队/);
	const next = text.replace("#19", "#20");
	const cursor = db.read("cursor");
	cursor.open[20] = { ...event, id: "issue:20", number: 20, data: { ...event.data, number: 20 } };
	cursor.open[123] = { ...event, id: "issue:123", number: 123, data: { ...event.data, number: 123 } };
	db.store([], cursor);
	await send(short);
	assert.match(await result("review"), /#123 交办已登记.*尚未派单/);
	assert.equal(db.job(123), null);
	assert.deepEqual(db.commands(), []);
	const [{ event: review, decision }] = db.inbox(db.pending().at(-1));
	assert.equal(decision, null);
	assert.equal(review.ownerGoal, "修复页面，保留草稿");
	await send("查询任务");
	const pending = await result("review-status");
	assert.match(pending, /#123 交办待核对/);
	assert.doesNotMatch(pending, /修复页面|private/);
	const flow = load("../../github-loop/flow.mjs");
	flow.block(db, db.job(19), "private reason");
	const batch = db.pending().at(-1);
	db.sent(batch);
	const [{ key }] = db.inbox(batch);
	const decisionHold = { action: "hold", note: "private note" };
	db.decide(batch, key, decisionHold);
	await flow.decisions(db, {});
	await send("查询待决策任务");
	const held = await result("held");
	assert.match(held, /重新核对 #19/);
	assert.doesNotMatch(held, /private/);
	await send("重新核对 #19");
	const answer = await result("recheck");
	assert.match(answer, /已登记重新核对提醒/);
	assert.equal(db.job(19).attempt, 2);
	assert.equal(db.job(19).phase, "blocked");
	assert.deepEqual(db.inbox(batch)[0].decision, decisionHold);
	clearInterval(tick);
	db.set("heartbeat", 0);
	await send(next);
	assert.match(await result("six"), /监听或同步不可用/);
	// No advancing heartbeat yet. Revoke access while the call is in flight.
	db.set("heartbeat", Date.now());
	await send(next);
	await delay(500, undefined, { signal: t.signal });
	await person(s, { name: "Visitor", in: [session], role: "viewer" }, ctx);
	db.set("heartbeat", Date.now());
	assert.match(await result("seven"), /未受理|无法确认/);
	await send(next);
	assert.match(await result("eight"), /未受理/);
	assert.deepEqual(db.commands(), []);
	assert.equal(ledger.read().tasks.length, 1);
	assert.deepEqual(s.errors, []);
});

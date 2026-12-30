// Node 26. A temporary Pi with one project, a private Bot, a task session and a registered worktree.
// No production sessions, network or external model calls.
import assert from "node:assert/strict";
import { createHash, randomUUID } from "node:crypto";
import {
	existsSync,
	lstatSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { basename, join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import {
	BACKGROUND_CONTEXT,
	sessionOf,
	until,
	Workspace,
	type WorkspaceId,
	withAbortSignal,
	withTicks,
} from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { type MachineId, ThisDevice } from "@earendil-works/pi-roam/v1/environments";
import { SessionModels } from "@earendil-works/pi-roam/v1/providers";
import { makeWorkspace, OneThing, ServerRuntime, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import { ids, owner, person, testServer } from "@earendil-works/pi-roam/v1/testing";
import { repository } from "./channel-log.ts";
import { ProjectNavigation } from "./contract.ts";
import { listenerFor } from "./listener.ts";
import { verifyTaskView } from "./navigation-server.ts";
import { release } from "./release.ts";
import { prepareListenerForWork, verifyListener, wakeListener } from "./wake.ts";

// A separate test Pi with only this plugin loaded. It verifies service assembly, live authorization and read-only navigation.
test("项目导航 RPC 只读展示真实监听与任务会话，伪造、失权和历史记录均被拒绝", { timeout: 120000 }, async (t) => {
	const ctx = withAbortSignal(t.signal, BACKGROUND_CONTEXT);
	const win = process.platform === "win32";
	const plugins = [import.meta.dirname];
	const temp = resolve(import.meta.dirname, "../../.local");
	mkdirSync(temp, { recursive: true });
	const root = realpathSync(mkdtempSync(join(temp, "navigation-")));
	const repo = join(root, "repo");
	const dataDir = join(repo, ".local", "pi-roam");
	mkdirSync(dataDir, { recursive: true });
	// Definition lookup only; no inference server is started or called.
	writeFileSync(
		join(dataDir, "models.json"),
		JSON.stringify({
			providers: {
				Magpie: {
					name: "Test",
					api: "openai-completions",
					baseUrl: "http://127.0.0.1:9/v1",
					apiKey: "dummy-local",
					models: [
						{
							id: "test",
							name: "test",
							reasoning: false,
							input: ["text"],
							cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
							contextWindow: 32000,
							maxTokens: 4000,
						},
						{
							id: "next",
							name: "next",
							reasoning: false,
							input: ["text"],
							cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
							contextWindow: 32000,
							maxTokens: 4000,
						},
					],
				},
			},
		}),
	);
	const closes: (() => void)[] = [];
	let s = await testServer({ dataDir, ...(win ? { leaveOut: ["ssh"] } : { plugins }) }, ctx);
	t.after(async () => {
		for (const close of closes) {
			try {
				close();
			} catch {
				/* already closed */
			}
		}
		await s.close(BACKGROUND_CONTEXT);
		rmSync(root, { recursive: true, force: true, maxRetries: 4 });
	});
	if (win) {
		for (const [i, plugin] of plugins.entries())
			symlinkSync(plugin, join(s.shippedRoot, `navigation-test-${i}`), "junction");
		s = await s.restart(ctx);
	}
	const user = await owner(s, ctx);
	const by = { kind: "person", person: user.person } as const;
	const projectId = await s.host.root(async (r) => {
		const things = await r.get(Things, {});
		const workspace = await things.pi({}, r);
		return (
			await makeWorkspace(things, Project, { workspace, name: "Demo", input: { folder: ids.folder(repo) }, by }, r)
		).workspace;
	}, ctx);
	const device = await s.host.root(
		async (r) => (await r.get(OneThing, { kind: ThisDevice.name })).thing.value as MachineId | undefined,
		ctx,
	);
	assert.ok(device);
	const machine: MachineId = device;
	async function modelFor(workspace: WorkspaceId) {
		return s.host.root(async (r) => {
			const offered = await r.get(SessionModels, { workspace, agents: "new" });
			await until(offered.complete, Boolean, r);
			assert.ok(offered.list);
			const providers = (await offered.list({}, r)).filter((p) => p.name === "Magpie");
			assert.equal(providers.length, 1);
			const model = providers[0].models.find((m) => m.model === "test");
			assert.ok(model);
			return { provider: providers[0].provider, model: model.model, thinking: "off" as const };
		}, ctx);
	}
	async function makeSession(parent: WorkspaceId, name: string, folder: string) {
		const model = await modelFor(parent);
		return (await s.host.root(async (r) => {
			const things = await r.get(Things, {});
			return (
				await makeWorkspace(
					things,
					SessionWorkspace,
					{
						workspace: parent,
						name,
						input: { shared: false, location: { kind: "folder", location: { machine, folder } }, model },
						by,
					},
					r,
				)
			).workspace;
		}, ctx)) as WorkspaceId;
	}
	const home = join(dataDir, "roamblocks");
	mkdirSync(join(home, "github-loop"), { recursive: true });
	mkdirSync(join(home, "task-sessions"), { recursive: true });
	const write = (file: string, value: unknown) => writeFileSync(join(home, file), JSON.stringify(value));
	write("owner.json", { owner: user.person });
	write("config.json", { project: repo, provider: "Magpie", model: "test" });
	const botId = await makeSession(projectId, "Demo", repo);
	const contacts = (patch = {}) =>
		write("contacts.json", {
			owner: user.person,
			bots: [{ id: botId, name: "Demo", face: "0", projects: [{ id: projectId, folder: repo }], ...patch }],
		});
	contacts();
	const grant = { owner: user.person, botId, projectId, repository, enabled: true };
	const grantFile = (patch = {}) => write("github-loop/config.json", { ...grant, ...patch });
	const ev = new DatabaseSync(join(home, "github-loop", "events.sqlite"));
	closes.push(() => ev.close());
	ev.exec(`CREATE TABLE meta(k TEXT PRIMARY KEY, v TEXT); CREATE TABLE inbox(item TEXT, decision TEXT, sent INTEGER, handled INTEGER);
	CREATE TABLE jobs(issue INTEGER PRIMARY KEY,value TEXT); CREATE TABLE history(at INTEGER, issue INTEGER, phase TEXT, value TEXT);`);
	ev.prepare("INSERT OR REPLACE INTO meta VALUES('channelBinding',?)").run(JSON.stringify({ ...grant, root: "desk" }));
	const tk = new DatabaseSync(join(home, "tasks.sqlite"));
	closes.push(() => tk.close());
	tk.exec(`CREATE TABLE book(id INTEGER PRIMARY KEY,data TEXT);
	CREATE TABLE task_sessions(task TEXT, worker TEXT);
	CREATE TABLE bunny_worktrees(id TEXT PRIMARY KEY, repo TEXT, folder TEXT, branch TEXT, base TEXT, identity TEXT, status TEXT);`);
	const ident = (path: string) => {
		const info = lstatSync(path, { bigint: true });
		return [String(info.dev), String(info.ino)];
	};
	const writeBook = (tasks: unknown[], patch = {}) =>
		tk.prepare("INSERT OR REPLACE INTO book VALUES(1,?)").run(
			JSON.stringify({
				owner: user.person,
				root: "desk",
				workspace: { directory: JSON.stringify([repo, ...ident(repo)]) },
				tasks,
				messages: [],
				turns: [],
				requests: {},
				seen: [],
				...patch,
			}),
		);
	writeBook([]);
	const children = () =>
		s.host.root(async (r) => {
			const project = await r.get(Workspace, { workspace: projectId });
			return (await project.children.watch(r)).value.rows.filter((row) => row.kind === SessionWorkspace.name).length;
		}, ctx);
	const client = await s.client(user, ctx);
	const listener = (patch = {}, caller = client) =>
		caller.root(
			async (r) =>
				(await r.get(ProjectNavigation, {})).listener(
					{ root: "desk", botId, projectId, detail: false, ...patch },
					r,
				),
			ctx,
		);
	const workers = async () => s.workers(ctx);

	// Listener state before the project loop is configured.
	assert.equal((await listener()).status, "未启用");
	grantFile({ enabled: false });
	assert.equal((await listener()).status, "未启用");
	grantFile();
	const before = await children();
	// Waiting for a session: real project Bot is authorized, no listener or worker is created by viewing.
	const waiting = await listener();
	assert.equal(waiting.status, "等待启动");
	assert.equal("log" in waiting, false);
	assert.deepEqual(waiting.stages, []);
	ev.prepare("INSERT OR REPLACE INTO meta VALUES('heartbeat',?)").run(String(Date.now()));
	assert.equal((await listener()).status, "等待会话");
	ev.prepare("INSERT OR REPLACE INTO meta VALUES('heartbeat',?)").run(String(Date.now() - 120000));
	assert.equal((await listener()).status, "心跳超时");
	ev.prepare("INSERT OR REPLACE INTO meta VALUES('error',?)").run(JSON.stringify("GitHub 同步失败"));
	assert.equal((await listener()).status, "异常");
	ev.prepare("DELETE FROM meta WHERE k='error'").run();
	ev.prepare("INSERT OR REPLACE INTO meta VALUES('heartbeat',?)").run(String(Date.now()));
	const waitingDetail = await listener({ detail: true });
	assert.equal(waitingDetail.status, "等待会话");
	assert.ok(waitingDetail.log);
	assert.deepEqual(waitingDetail.log.events, []);
	await assert.rejects(listener({ root: "other" }));
	assert.equal((await listener({ botId: projectId })).status, "未启用");
	assert.equal((await listener({ projectId: botId })).status, "未启用");
	grantFile({ owner: "another" });
	await assert.rejects(listener());
	grantFile();
	const viewer = await person(s, { name: "Viewer", in: [botId], role: "viewer" }, ctx);
	await assert.rejects(listener({}, await s.client(viewer, ctx)));
	// A Bot session shared with another person fails the exclusivity check until the grant is removed.
	await assert.rejects(listener());
	await client.root(async (r) => {
		const place = withTicks(await r.get(Workspace, { workspace: sessionOf(botId) }), "share");
		assert.ok(place);
		await place.unsetRole({ party: { kind: "person", person: viewer.person } }, r);
	}, ctx);
	assert.equal((await listener()).status, "等待会话");
	assert.equal(existsSync(join(home, "github-loop", "listener.json")), false);
	assert.equal(existsSync(join(home, "github-loop", "listener.created")), false);
	assert.equal(await children(), before);
	assert.equal((await workers())[sessionOf(botId)], undefined);

	// A real listener binding created by the production path; viewing it never starts a worker or a new session.
	const base = resolve(dataDir, "..", "rb-releases");
	const installDir = join(base, release.version);
	mkdirSync(join(installDir, "github-loop"), { recursive: true });
	const files: Record<string, string> = {};
	for (const name of [
		"monitor.mjs",
		"channels.mjs",
		"dispatch.mjs",
		"events.mjs",
		"cli.mjs",
		"RUNBOOK.md",
		"journal.mjs",
		"local.mjs",
		"flow.mjs",
		"operations.mjs",
		"review.mjs",
		"schedule.mjs",
		"checks.mjs",
		"ship.mjs",
		"publish.mjs",
	]) {
		const key = `github-loop/${name}`;
		const bytes = `// ${name}\n`;
		writeFileSync(join(installDir, key), bytes);
		files[key] = createHash("sha256").update(bytes).digest("hex");
	}
	const manifest = join(installDir, "manifest.json");
	writeFileSync(manifest, JSON.stringify({ version: release.version, files }));
	writeFileSync(
		join(base, "state.json"),
		JSON.stringify({
			current: release.version,
			builds: { [release.version]: createHash("sha256").update(readFileSync(manifest)).digest("hex") },
		}),
	);
	const runtime = (await s.host.registry(ServerRuntime, ctx)).value;
	const listenerRow = await runtime.host.root(
		async (r) =>
			await listenerFor(
				r,
				dataDir,
				{ owner: user.person, botId, projectId, folder: repo, provider: "Magpie", model: "test" },
				machine,
				true,
			),
		ctx,
	);
	assert.notEqual(listenerRow.session, botId);
	const listenerFile = join(home, "github-loop", "listener.json");
	const listenerRaw = readFileSync(listenerFile, "utf8");
	assert.equal((await listener()).status, "监听中");
	assert.equal(await children(), before + 1);
	// A queued job without any task, tree or session still shows its whitelisted scheduler wait reason.
	ev.prepare("INSERT OR REPLACE INTO jobs VALUES(?,?)").run(
		42,
		JSON.stringify({
			issue: 42,
			round: 1,
			phase: "queued",
			request: randomUUID(),
			reason: "同一 Issue 已有任务，等待原任务释放",
		}),
	);
	const queuedView = await listener({ detail: true });
	const queued = queuedView.log?.jobs.find((j) => j.issue === 42);
	assert.equal(queued?.phase, "排队");
	assert.equal(queued?.gate, "同一 Issue 已有任务，等待原任务释放");
	assert.deepEqual(queuedView.stages, []);
	// A shipping job with an execution report is reduced to fixed labels and a timestamp.
	const automated = randomUUID();
	const automatedWorker = randomUUID();
	const automatedRequest = randomUUID();
	const automatedTask = {
		id: automated,
		worker: automatedWorker,
		round: 1,
		state: "running",
		brief: "任务",
		input: "任务",
		write: true,
		assignerSessionId: "desk",
		projectId,
		botId,
		target: { id: projectId, name: "Demo", bot: { id: botId, name: "Demo" } },
		delivery: {
			issues: [41],
			automation: { request: automatedRequest, paths: ["docs/a.md"], base: "a".repeat(40) },
			branch: "bunny/" + randomUUID(),
			base: "a".repeat(40),
			room: { phase: "new" },
		},
		steps: [{ at: Date.now(), round: 1, text: "执行回报\nprivate-report" }],
	};
	writeBook([automatedTask]);
	ev.prepare("INSERT OR REPLACE INTO jobs VALUES(?,?)").run(
		41,
		JSON.stringify({
			issue: 41,
			round: 1,
			phase: "shipping",
			reason: "等待 GitHub 要求的审查",
			pr: 43,
			task: automated,
			worker: automatedWorker,
			request: automatedRequest,
		}),
	);
	const detailed = await listener({ detail: true });
	assert.equal(detailed.status, "监听中");
	assert.deepEqual(detailed.stages, [{ task: automated, round: 1, status: "待审查" }]);
	const shipping = detailed.log?.jobs.find((j) => j.issue === 41);
	assert.equal(shipping?.gate, "待审查");
	assert.equal(shipping?.task, automated);
	assert.ok((shipping?.reportedAt ?? 0) > 0);
	const serialized = JSON.stringify(detailed);
	assert.doesNotMatch(serialized, /private-report/);
	assert.equal(serialized.includes(listenerRow.session), false);
	const count = await children();
	assert.equal((await listener()).status, "监听中");
	assert.equal(await children(), count);
	assert.equal((await workers())[sessionOf(listenerRow.session)], undefined);
	// Pi Roam 1.11.0 只读核验不能改模型。准备工作时复用原会话，旧句柄不能再投递。
	const target = { owner: user.person, botId, projectId };
	const listenerBinding = () =>
		runtime.host.root(
			(r) => listenerFor(r, dataDir, { ...target, folder: repo, provider: "Magpie", model: "test" }, machine, false),
			ctx,
		);
	const original = { project: repo, provider: "Magpie", model: "test" };
	const configure = (model: string) =>
		write("config.json", {
			...original,
			models: { projects: { [projectId]: { listener: { provider: "Magpie", model, thinking: "off" } } } },
		});
	const reopened = await listenerBinding();
	listenerRow.recheck();
	reopened.recheck();
	configure("next");
	await assert.rejects(verifyListener(runtime, target, t.signal), /绑定/);
	assert.equal(existsSync(join(home, "github-loop", "listener.model.json")), false);
	await prepareListenerForWork(runtime, target, t.signal);
	await verifyListener(runtime, target, t.signal);
	const current = await listenerBinding();
	current.recheck();
	assert.equal(current.session, listenerRow.session);
	assert.equal(current.model, "next");
	assert.throws(listenerRow.recheck, /授权已变化/);
	assert.throws(reopened.recheck, /授权已变化/);
	configure("unavailable");
	await assert.rejects(wakeListener(runtime, target, randomUUID(), t.signal), /绑定/);
	assert.equal((await workers())[sessionOf(listenerRow.session)], undefined);
	write("config.json", original);
	await prepareListenerForWork(runtime, target, t.signal);
	assert.throws(current.recheck, /授权已变化/);
	assert.equal((await listenerBinding()).model, "test");
	assert.equal(readFileSync(listenerFile, "utf8"), listenerRaw);
	assert.equal(await children(), count);
	// Tampering with the binding, granting another person, or revoking the loop all fail closed.
	writeFileSync(listenerFile, JSON.stringify({ ...listenerRow, session: botId }));
	await assert.rejects(listener());
	writeFileSync(listenerFile, listenerRaw);
	grantFile({ enabled: false });
	assert.equal((await listener()).status, "未启用");
	grantFile();
	const intruder = await person(s, { name: "Intruder", in: [listenerRow.session], role: "viewer" }, ctx);
	await assert.rejects(listener());
	await client.root(async (r) => {
		const place = withTicks(await r.get(Workspace, { workspace: sessionOf(listenerRow.session) }), "share");
		assert.ok(place);
		await place.unsetRole({ party: { kind: "person", person: intruder.person } }, r);
	}, ctx);
	assert.equal((await listener()).status, "监听中");

	// A registered task worktree and private execution session.
	const wt = join(root, "bunny-" + randomUUID().slice(0, 8));
	mkdirSync(wt);
	const branch = "bunny/" + randomUUID();
	const baseSha = "b".repeat(40);
	const admin = join(repo, ".git", "worktrees", basename(wt));
	mkdirSync(admin, { recursive: true });
	writeFileSync(join(admin, "HEAD"), `ref: refs/heads/${branch}\n`);
	const task = randomUUID();
	const worker = randomUUID();
	const session = await makeSession(projectId, "Task", wt);
	const viewTask = (patch: Record<string, unknown> = {}, caller = client) =>
		caller.root(
			async (r) =>
				(await r.get(ProjectNavigation, {})).task(
					{ root: "desk", botId, projectId, task, round: 1, session, ...patch },
					r,
				),
			ctx,
		);
	const receipt = {
		owner: user.person,
		task,
		worker,
		round: 1,
		project: projectId,
		bot: botId,
		folder: wt,
		issue: 51,
		automated: false,
		session,
	};
	const sessionFile = join(home, "task-sessions", `${session}.json`);
	writeFileSync(sessionFile, JSON.stringify(receipt));
	const taskEntry = (patch: Record<string, unknown> = {}) => ({
		id: task,
		worker,
		round: 1,
		state: "running",
		brief: "任务",
		input: "任务",
		write: true,
		assignerSessionId: "desk",
		projectId,
		botId,
		target: { id: projectId, name: "Demo", bot: { id: botId, name: "Demo" } },
		delivery: { issues: [51], branch, base: baseSha, head: baseSha, room: { phase: "active", session } },
		steps: [],
		...patch,
	});
	tk.prepare("INSERT OR REPLACE INTO task_sessions VALUES(?,?)").run(task, worker);
	tk.prepare("INSERT OR REPLACE INTO bunny_worktrees VALUES(?,?,?,?,?,?,?)").run(
		JSON.stringify([null, null, task]),
		repo,
		wt,
		branch,
		baseSha,
		ident(wt).join(":"),
		"ready",
	);
	writeBook([automatedTask, taskEntry()]);
	assert.equal(await viewTask(), true);
	const snapshot = await children();
	assert.equal((await workers())[sessionOf(session)], undefined);
	// Forged scope, replayed identities and cross-session references are rejected.
	for (const patch of [
		{ root: "other" },
		{ owner: "another" },
		{ botId: projectId },
		{ projectId: botId },
		{ task: randomUUID() },
		{ round: 2 },
		{ round: 0 },
		{ session: randomUUID() },
		{ session: botId },
		{ session: listenerRow.session },
		{ session: projectId },
	])
		await assert.rejects(viewTask(patch));
	await assert.rejects(
		verifyTaskView(runtime, { owner: "another", root: "desk", botId, projectId, task, round: 1, session }),
	);
	await assert.rejects(viewTask({}, await s.client(intruder, ctx)));
	assert.equal(await children(), snapshot);
	// Each real-time change fails closed and recovers only once restored.
	const reject = async (mutate: () => void, restore: () => void) => {
		mutate();
		await assert.rejects(viewTask());
		restore();
		assert.equal(await viewTask(), true);
	};
	await reject(
		() => writeBook([automatedTask, taskEntry({ delivery: { ...taskEntry().delivery, released: true } })]),
		() => writeBook([automatedTask, taskEntry()]),
	);
	await reject(
		() =>
			writeBook([
				automatedTask,
				taskEntry({ delivery: { ...taskEntry().delivery, room: { phase: "archived", session } } }),
			]),
		() => writeBook([automatedTask, taskEntry()]),
	);
	await reject(
		() => writeFileSync(sessionFile, JSON.stringify({ ...receipt, project: botId })),
		() => writeFileSync(sessionFile, JSON.stringify(receipt)),
	);
	await reject(
		() => writeFileSync(join(admin, "HEAD"), `ref: refs/heads/bunny/${randomUUID()}\n`),
		() => writeFileSync(join(admin, "HEAD"), `ref: refs/heads/${branch}\n`),
	);
	await reject(
		() => tk.prepare("UPDATE bunny_worktrees SET status='releasing'").run(),
		() => tk.prepare("UPDATE bunny_worktrees SET status='ready'").run(),
	);
	await reject(
		() => tk.prepare("UPDATE bunny_worktrees SET identity='bad'").run(),
		() => tk.prepare("UPDATE bunny_worktrees SET identity=?").run(ident(wt).join(":")),
	);
	await reject(
		() => writeBook([automatedTask, taskEntry({ delivery: { ...taskEntry().delivery, branch: "bunny/other" } })]),
		() => writeBook([automatedTask, taskEntry()]),
	);
	await reject(
		() => write("owner.json", { owner: "another" }),
		() => write("owner.json", { owner: user.person }),
	);
	await reject(
		() => contacts({ projects: [{ id: projectId, folder: root }] }),
		() => contacts(),
	);
	await reject(
		() => contacts({ face: undefined }),
		() => contacts(),
	);
	await reject(
		() => writeBook([automatedTask, taskEntry()], { root: "other" }),
		() => writeBook([automatedTask, taskEntry()]),
	);
	// Losing exclusive access stops the view; restoring access is rechecked live, not cached.
	const shared = await person(s, { name: "Shared", in: [sessionOf(session)], role: "viewer" }, ctx);
	await assert.rejects(viewTask());
	await client.root(async (r) => {
		const place = withTicks(await r.get(Workspace, { workspace: sessionOf(session) }), "share");
		assert.ok(place);
		await place.unsetRole({ party: { kind: "person", person: shared.person } }, r);
	}, ctx);
	assert.equal(await viewTask(), true);
	// An archived historical session is refused without restoring or waking it.
	await client.root(async (r) => {
		const place = withTicks(await r.get(Workspace, { workspace: projectId }), "move");
		assert.ok(place);
		await place.archiveWorkspace({ workspace: sessionOf(session), archived: true }, r);
	}, ctx);
	await assert.rejects(viewTask());
	const archived = await s.host.root(async (r) => {
		const things = await r.get(Things, {});
		const [row] = await things.archivedOf({ workspaces: [sessionOf(session)] }, r);
		return row?.archived;
	}, ctx);
	assert.equal(archived, true);
	assert.equal((await workers())[sessionOf(session)], undefined);
	// Isolated runs use separate scope checks and never block on the event journal.
	const runs = (patch: Record<string, unknown> = {}, caller = client) =>
		caller.root(
			async (r) => (await r.get(ProjectNavigation, {})).runs({ root: "desk", botId, projectId, ...patch }, r),
			ctx,
		);
	let binding = "0".repeat(64);
	const openRun = (patch: Record<string, unknown> & { id: string }, caller = client) =>
		caller.root(
			async (r) =>
				(await r.get(ProjectNavigation, {})).openRun({ root: "desk", botId, projectId, binding, ...patch }, r),
			ctx,
		);
	assert.deepEqual(await runs(), []);
	for (const patch of [{ root: "other" }, { botId: projectId }, { projectId: botId }])
		await assert.rejects(runs(patch));
	await assert.rejects(runs({}, await s.client(intruder, ctx)));
	assert.equal(await openRun({ id: "run-1" }), false);
	// A real session and its leaf workspace share one official id; a mismatched pair stays visible but cannot open.
	const runId = randomUUID();
	const runSession = runId;
	const runWorkspace = runId;
	const mismatched = randomUUID();
	const otherWorkspace = randomUUID();
	write("isolated-runs.json", {
		version: 1,
		owner: user.person,
		root: "desk",
		botId,
		projectId,
		port: 41234,
		runs: [
			{ id: "run-1", issue: 30, label: "隔离任务 #30", session: runSession, workspace: runWorkspace },
			{ id: "run-2", issue: 31, label: "失配 #31", session: mismatched, workspace: otherWorkspace },
		],
	});
	mkdirSync(join(home, "isolated-runs"), { recursive: true });
	const observedAt = Date.now();
	write("isolated-runs/run-1.json", {
		version: 1,
		id: "run-1",
		session: runSession,
		workspace: runWorkspace,
		port: 41234,
		state: "working",
		observedAt,
		lastActivity: observedAt - 1000,
	});
	write("isolated-runs/run-2.json", {
		version: 1,
		id: "run-2",
		session: mismatched,
		workspace: otherWorkspace,
		port: 41234,
		state: "working",
		observedAt,
		lastActivity: observedAt - 1000,
	});
	binding = (await runs())[0].binding ?? "";
	assert.match(binding, /^[a-f0-9]{64}$/);
	assert.equal(await openRun({ id: "run-1", binding: "0".repeat(64) }), false);
	const expected = [
		{
			id: "run-1",
			issue: 30,
			label: "隔离任务 #30",
			state: "working",
			lastActivity: observedAt - 1000,
			canOpen: true,
			binding,
		},
		{ id: "run-2", issue: 31, label: "失配 #31", state: "unknown", canOpen: false },
	];
	assert.deepEqual(await runs(), expected);
	assert.equal(await openRun({ id: "run-1" }), true);
	assert.equal(await openRun({ id: "run-2" }), false);
	assert.equal(await openRun({ id: "unknown" }), false);
	await assert.rejects(openRun({ id: "run-1", root: "other" }));
	await assert.rejects(openRun({ id: "run-1" }, await s.client(intruder, ctx)));
	// Locking the event journal never blocks or hides registered runs.
	ev.exec("BEGIN EXCLUSIVE");
	try {
		assert.deepEqual(await runs(), expected);
		assert.equal(await openRun({ id: "run-1" }), true);
	} finally {
		ev.exec("ROLLBACK");
	}
	// The ledger ownership check stays fail closed while busy, then recovers once the brief lock is released.
	const locker = new DatabaseSync(join(home, "tasks.sqlite"));
	try {
		locker.exec("BEGIN EXCLUSIVE");
		await assert.rejects(runs());
		await assert.rejects(openRun({ id: "run-1" }));
		locker.exec("ROLLBACK");
	} finally {
		locker.close();
	}
	assert.deepEqual(await runs(), expected);
	writeBook([automatedTask, taskEntry()], { owner: "another" });
	await assert.rejects(runs());
	await assert.rejects(openRun({ id: "run-1" }));
	writeBook([automatedTask, taskEntry()]);
	assert.deepEqual(await runs(), expected);
	write("isolated-runs/run-1.json", {
		version: 1,
		id: "run-1",
		session: runSession,
		workspace: runWorkspace,
		port: 41234,
		state: "offline",
		observedAt,
	});
	assert.equal(await openRun({ id: "run-1" }), false);
	assert.equal((await runs())[0].state, "offline");
	assert.deepEqual(s.errors, []);
});

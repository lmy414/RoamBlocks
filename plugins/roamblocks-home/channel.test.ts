import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { BACKGROUND_CONTEXT, sessionOf, withAbortSignal } from "@earendil-works/pi-roam/v1";
import { Project } from "@earendil-works/pi-roam/v1/coding";
import { makeWorkspace, Things } from "@earendil-works/pi-roam/v1/server";
import { SessionWorkspace } from "@earendil-works/pi-roam/v1/sessions";
import {
	ids,
	owner,
	person,
	TEST_MODEL_PROVIDER,
	testModelProvider,
	testServer,
} from "@earendil-works/pi-roam/v1/testing";
import { repository } from "./channel-log.ts";
import { ChannelRecords } from "./contract.ts";

// A separate test Pi with no monitor, coordinator or external model. No chat input or session worker is needed.
test("运行记录 RPC 只给原项目的本机站长，重新核验授权和共享，不启动会话", { timeout: 90000 }, async (t) => {
	const ctx = withAbortSignal(t.signal, BACKGROUND_CONTEXT);
	const plugins = [TEST_MODEL_PROVIDER, import.meta.dirname];
	const win = process.platform === "win32";
	const temp = resolve(import.meta.dirname, "../../.local");
	mkdirSync(temp, { recursive: true });
	const project = realpathSync(mkdtempSync(join(temp, "channel-rpc-")));
	const dataDir = join(project, ".local", "pi-roam");
	mkdirSync(dataDir, { recursive: true });
	let s = await testServer({ dataDir, ...(win ? { leaveOut: ["ssh"] } : { plugins }) }, ctx);
	t.after(async () => {
		await s.close(BACKGROUND_CONTEXT);
		rmSync(project, { recursive: true, force: true, maxRetries: 4 });
	});
	if (win) {
		for (const [i, plugin] of plugins.entries())
			symlinkSync(plugin, join(s.shippedRoot, `channel-test-${i}`), "junction");
		s = await s.restart(ctx);
	}
	const user = await owner(s, ctx);
	const by = { kind: "person", person: user.person } as const;
	const projectId = await s.host.root(async (root) => {
		const things = await root.get(Things, {});
		const workspace = await things.pi({}, root);
		return (
			await makeWorkspace(
				things,
				Project,
				{ workspace, name: "Demo", input: { folder: ids.folder(project) }, by },
				root,
			)
		).workspace;
	}, ctx);
	const provider = await testModelProvider(s, { workspace: projectId, by: user, script: [] }, ctx);
	const botId = await s.host.root(async (root) => {
		const things = await root.get(Things, {});
		const input = { shared: false, model: { provider, model: ids.model("faux-1"), thinking: "off" } } as const;
		return (await makeWorkspace(things, SessionWorkspace, { workspace: projectId, name: "Demo", input, by }, root))
			.workspace;
	}, ctx);
	const home = join(s.dataDir, "roamblocks");
	mkdirSync(join(home, "github-loop"), { recursive: true });
	const write = (file: string, value: unknown) => writeFileSync(join(home, file), JSON.stringify(value));
	const grant = { owner: user.person, botId, projectId, repository, enabled: true };
	write("config.json", { project, provider: "Magpie", model: "test" });
	write("owner.json", { owner: user.person });
	write("contacts.json", {
		owner: user.person,
		bots: [{ id: botId, name: "Demo", face: "0", projects: [{ id: projectId, folder: project }] }],
	});
	write("github-loop/config.json", grant);
	const db = new DatabaseSync(join(home, "github-loop", "events.sqlite"));
	try {
		db.exec(`CREATE TABLE meta(k TEXT PRIMARY KEY, v TEXT); CREATE TABLE inbox(item TEXT, decision TEXT, sent INTEGER, handled INTEGER);
	CREATE TABLE jobs(issue INTEGER PRIMARY KEY,value TEXT); CREATE TABLE history(at INTEGER, issue INTEGER, phase TEXT, value TEXT);`);
		db.prepare("INSERT INTO meta VALUES('channelBinding',?)").run(JSON.stringify(grant));
		db.prepare("INSERT INTO inbox VALUES(?,?,1,1)").run(
			JSON.stringify({ kind: "issue", number: 20, action: "opened" }),
			JSON.stringify({ action: "hold", note: "private-note" }),
		);
	} finally {
		db.close();
	}
	const tasks = new DatabaseSync(join(home, "tasks.sqlite"));
	try {
		tasks.exec("CREATE TABLE book(id INTEGER PRIMARY KEY,data TEXT)");
		tasks
			.prepare("INSERT INTO book VALUES(1,?)")
			.run(JSON.stringify({ owner: user.person, root: "desk", tasks: [] }));
	} finally {
		tasks.close();
	}
	const client = await s.client(user, ctx);
	const fetchLog = (patch = {}, caller = client) =>
		caller.root(
			async (r) => (await r.get(ChannelRecords, {})).read({ botId, projectId, root: "desk", ...patch }, r),
			ctx,
		);
	const log = await fetchLog();
	assert.equal(log.pending, 1);
	assert.equal(log.events[0].result, "待人工决策");
	assert.equal(log.events[0].decision, "暂缓");
	assert.equal(log.events[0].pending, true);
	assert.doesNotMatch(JSON.stringify(log), /private-note/);
	for (const patch of [{ botId: projectId }, { projectId: botId }, { root: "other" }])
		await assert.rejects(fetchLog(patch));
	for (const patch of [{ enabled: false }, { owner: "another" }, { repository: "other" }]) {
		write("github-loop/config.json", { ...grant, ...patch });
		await assert.rejects(fetchLog());
	}
	write("github-loop/config.json", grant);
	assert.equal((await fetchLog()).pending, 1);
	const viewer = await person(s, { name: "Viewer", in: [botId], role: "viewer" }, ctx);
	await assert.rejects(fetchLog({}, await s.client(viewer, ctx)));
	await assert.rejects(fetchLog());
	assert.equal((await s.workers(ctx))[sessionOf(botId)], undefined);
	assert.deepEqual(s.errors, []);
});

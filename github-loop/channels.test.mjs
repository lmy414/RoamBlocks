import assert from "node:assert/strict";
import {
	linkSync,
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
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { channelLog } from "../plugins/roamblocks-home/channel-log.ts";
import { defineChannel, pollGitHub } from "./channels.mjs";
import { poll } from "./events.mjs";
import { Journal, repoName } from "./journal.mjs";

test("GitHub 兼容原始基线、游标和已决定的历史事件，重试保持处理标识", async (t) => {
	const db = new Journal(":memory:");
	t.after(() => db.close());
	const issues = [];
	const api = async (path) => {
		if (path.startsWith("issues?")) return issues;
		if (path.startsWith("actions/runs?")) return { workflow_runs: [] };
		return [];
	};
	const initial = await poll(null, api);
	assert.deepEqual(await pollGitHub(null, api), initial);
	issues.push({
		number: 20,
		state: "open",
		updated_at: "2026-12-01T10:00:00Z",
	});
	const { cursor, events } = await poll(initial.cursor, api);
	const batch = db.store(events, cursor);
	db.sent(batch);
	db.decide(batch, db.inbox(batch)[0].key, {
		action: "dismiss",
		note: "已处理",
	});
	const next = await pollGitHub(initial.cursor, api);
	assert.deepEqual(next.cursor, cursor);
	const { channel, source, processingId, ...original } = next.events[0];
	assert.equal(channel, "github");
	assert.equal(source, repoName);
	assert.match(processingId, /^[0-9a-f]{64}$/);
	assert.deepEqual([original], events);
	assert.deepEqual(await pollGitHub(initial.cursor, api), next);
	assert.deepEqual(db.inbox(db.store(next.events, next.cursor)), []);
	assert.deepEqual(db.pending(), []);
	issues[0].body = "edited";
	const changed = await pollGitHub(db.read("cursor"), api);
	assert.notEqual(changed.events[0].processingId, processingId);
	const newBatch = db.store(changed.events, changed.cursor);
	assert.deepEqual(db.inbox(newBatch)[0].event, changed.events[0]);
	assert.deepEqual((await pollGitHub(db.read("cursor"), api)).events, []);
	await assert.rejects(
		pollGitHub(cursor, async () => {
			throw Error("offline");
		}),
		/offline/,
	);
});

test("独立适配器标准化来源，来源内去重，不能冒充其他渠道", async () => {
	const adapter = {
		poll: async (cursor, api, config) => ({
			cursor: cursor + 1,
			events: api(config.source),
		}),
		normalize: (id) => ({
			id,
			kind: "change",
			channel: "github",
			source: "other",
			processingId: "spoof",
		}),
	};
	const run = (id, source, rows = ["1", "1"]) =>
		defineChannel({ id, source }, adapter).poll(2, () => rows);
	const { cursor, events } = await run("local", "one");
	assert.equal(cursor, 3);
	assert.equal(events.length, 1);
	assert.equal(events[0].channel, "local");
	assert.equal(events[0].source, "one");
	assert.notEqual(
		events[0].processingId,
		(await run("local", "two")).events[0].processingId,
	);
	assert.notEqual(
		events[0].processingId,
		(await run("other", "one")).events[0].processingId,
	);
	await assert.rejects(run("local", "one", ["1", ""]), /来源事件/);
	assert.throws(() => run("", "one"));
});

function installation(t) {
	const project = realpathSync(mkdtempSync(join(tmpdir(), "channel-")));
	t.after(() =>
		rmSync(project, { recursive: true, force: true, maxRetries: 4 }),
	);
	const home = join(project, ".local", "pi-roam", "roamblocks");
	const folder = join(home, "github-loop");
	mkdirSync(folder, { recursive: true });
	const file = join(folder, "events.sqlite");
	const config = join(folder, "config.json");
	const proof = join(folder, "legacy-owner.json");
	const binding = {
		owner: "private-owner",
		botId: "private-bot",
		projectId: "private-project",
		repository: repoName,
	};
	const grant = { ...binding, enabled: true };
	const write = (path, value) => writeFileSync(path, JSON.stringify(value));
	write(join(home, "config.json"), { project });
	write(config, grant);
	function withJournal(run, path = file) {
		const db = new Journal(path);
		try {
			return run(db);
		} finally {
			db.close();
		}
	}
	// Recreate an old database with the original tables but no channel metadata.
	function seed(run) {
		return withJournal((db) => {
			db.db.exec("DELETE FROM meta WHERE k='channelBinding'");
			return run(db);
		});
	}
	const open = (path = file) =>
		withJournal((db) => db.read("channelBinding"), path);
	const reject = (path = file) => {
		const before = readFileSync(file);
		assert.throws(() => open(path), /不能确认渠道归属/);
		assert.deepEqual(readFileSync(file), before);
	};
	return {
		project,
		home,
		folder,
		file,
		config,
		proof,
		binding,
		grant,
		write,
		withJournal,
		seed,
		open,
		reject,
	};
}

test("新库与空表直接初始化，绑定后暂停可读，缺少配置或换绑拒绝", (t) => {
	const { config, proof, binding, grant, open, write, reject, seed } =
		installation(t);
	writeFileSync(proof, "invalid");
	assert.deepEqual(open(), binding);
	seed(() => {});
	assert.deepEqual(open(), binding);
	write(config, { ...grant, enabled: false });
	assert.deepEqual(open(), binding);
	unlinkSync(config);
	reject();
	for (const key of Object.keys(binding)) {
		write(config, { ...grant, [key]: "other" });
		write(proof, { ...binding, [key]: "other" });
		reject();
	}
});

test("游标、事件、任务或历史任一非空均须证明，配置本身不能接管", (t) => {
	for (const insert of [
		(db) => db.set("cursor", {}),
		(db) => db.store([{ id: "old", kind: "issue" }]),
		(db) => db.db.exec("INSERT INTO jobs VALUES(1,'{}')"),
		(db) => db.db.exec("INSERT INTO history VALUES(1,1,'done','{}')"),
	]) {
		const { seed, reject } = installation(t);
		seed(insert);
		reject();
	}
});

test("原监听归属可证明旧库，冲突或损坏的归属不能由安装证明覆盖", (t) => {
	const valid = installation(t);
	valid.seed((db) => {
		db.store([
			{ id: "old", kind: "issue", channel: "github", source: repoName },
		]);
		db.set("privateListenerV1", valid.binding);
	});
	assert.deepEqual(valid.open(), valid.binding);
	valid.withJournal((db) =>
		db.set("privateListenerV1", { ...valid.binding, projectId: "other" }),
	);
	valid.reject();
	for (const key of ["privateListenerV1", "channelBinding"]) {
		for (const value of [null, { ...valid.binding, botId: "other" }]) {
			const { seed, write, proof, binding, reject } = installation(t);
			seed((db) => db.set(key, value));
			write(proof, binding);
			reject();
		}
	}
});

test("安装证明须四项完全匹配，仅在初次确认旧库时读取，保留原文件", (t) => {
	const { seed, write, binding, home, proof, open, reject } = installation(t);
	seed((db) => db.set("lastPoll", 1));
	write(join(home, "legacy-owner.json"), binding);
	reject();
	writeFileSync(proof, "invalid");
	reject();
	for (const key of Object.keys(binding)) {
		write(proof, { ...binding, [key]: "other" });
		reject();
	}
	write(proof, { ...binding, source: "other" });
	reject();
	write(proof, binding);
	assert.deepEqual(open(), binding);
	assert.equal(readFileSync(proof, "utf8"), JSON.stringify(binding));
	writeFileSync(proof, "invalid");
	assert.deepEqual(open(), binding);
});

test("拒绝账本目录联接、硬链接与错误安装位置", (t) => {
	const {
		project,
		home,
		folder,
		file,
		config,
		seed,
		write,
		binding,
		proof,
		reject,
	} = installation(t);
	seed((db) => db.set("cursor", {}));
	write(proof, binding);
	const alias = join(project, "alias");
	symlinkSync(folder, alias, process.platform === "win32" ? "junction" : "dir");
	reject(join(alias, "events.sqlite"));
	for (const path of [proof, config, file]) {
		const link = join(project, "linked");
		linkSync(path, link);
		reject();
		unlinkSync(link);
	}
	write(join(home, "config.json"), { project: join(project, "elsewhere") });
	reject();
});

test("安装证明不能覆盖旧事件中的伪造来源或缺失的配对字段", (t) => {
	for (const fields of [
		{ channel: "github", source: "other" },
		{ channel: "other", source: repoName },
		{ source: repoName },
	]) {
		const { seed, write, proof, binding, reject } = installation(t);
		seed((db) =>
			db.db
				.prepare("INSERT INTO inbox(id,batch,item) VALUES('a','b',?)")
				.run(JSON.stringify(fields)),
		);
		write(proof, binding);
		reject();
	}
});

test("只读投影保留处理结果、任务和阶段，屏蔽正文、私有标识及跨轮次回报", (t) => {
	const {
		home,
		file,
		config,
		proof,
		binding,
		grant,
		write,
		seed,
		withJournal,
		reject,
	} = installation(t);
	const target = { ...binding, root: "private-desk" };
	const privateText = "private-do-not-display";
	const task = {
		id: "private-task",
		worker: "private-worker",
		report: privateText,
		state: "review",
		round: 2,
		assignerSessionId: target.root,
		botId: target.botId,
		projectId: target.projectId,
		target: { id: target.projectId, bot: { id: target.botId } },
		delivery: { automation: { request: "private-request" }, issues: [20] },
	};
	const tasksFile = join(home, "tasks.sqlite");
	// Windows cannot remove a live SQLite file. Scope every handle to its operation,
	// even if an assertion fails, and leave only directory removal to the test hook.
	function put(patch) {
		const ledger = new DatabaseSync(tasksFile);
		try {
			ledger.exec(
				"CREATE TABLE IF NOT EXISTS book(id INTEGER PRIMARY KEY,data TEXT)",
			);
			ledger.prepare("INSERT OR REPLACE INTO book VALUES(1,?)").run(
				JSON.stringify({
					owner: target.owner,
					root: target.root,
					tasks: [{ ...task, ...patch }],
					messages: [{ text: privateText }],
				}),
			);
		} finally {
			ledger.close();
		}
	}
	put({});
	const batch = seed((old) => {
		const batch = old.store([
			{
				id: privateText,
				kind: "issue",
				action: "opened",
				number: 20,
				actor: privateText,
				data: { body: privateText },
			},
		]);
		old.sent(batch);
		old.decide(batch, 1, { action: "dismiss", note: privateText });
		return batch;
	});
	assert.throws(() => channelLog(home, target), /渠道归属/);
	reject();
	write(proof, binding);
	withJournal((db) => {
		db.store([
			{
				id: "ci",
				kind: "ci",
				action: "failure",
				number: 42,
				channel: "github",
				source: repoName,
				at: "2026-12-01T10:00:00Z",
			},
			{
				id: "other",
				kind: "__proto__",
				action: privateText,
				number: privateText,
				at: privateText,
			},
		]);
		assert.throws(() =>
			db.store([
				{ id: "local", kind: "issue", channel: "other", source: repoName },
			]),
		);
		db.set("error", privateText);
		db.set("failures", 2);
		db.set("heartbeat", privateText);
		const job = {
			issue: 20,
			task: task.id,
			worker: task.worker,
			request: task.delivery.automation.request,
			pr: 42,
			round: 2,
			reason: privateText,
		};
		db.save({ ...job, request: "old", phase: "queued" });
		db.save({ ...job, phase: "audit" });
		db.save({
			...job,
			phase: "candidate",
			review: { decision: "pass", note: privateText },
			tests: { checks: [privateText], screenshot: privateText },
		});
	});
	const before = [file, tasksFile].map((path) => readFileSync(path));
	const log = channelLog(home, target);
	assert.deepEqual(
		[file, tasksFile].map((path) => readFileSync(path)),
		before,
	);
	assert.doesNotMatch(JSON.stringify(log), /private|__proto__/);
	assert.ok(!JSON.stringify(log).includes(batch));
	assert.equal(log.heartbeat, 0);
	assert.equal(log.pending, 2);
	assert.equal(log.error, "渠道异常");
	assert.equal(log.failures, 2);
	const [unknown, ci, issue] = log.events;
	assert.equal(unknown.kind, "其他事件");
	assert.equal(ci.action, "失败");
	assert.equal(ci.issue, 20);
	assert.equal(ci.phase, "待批准");
	assert.equal(ci.number, 42);
	assert.equal(issue.decision, "忽略");
	assert.equal(issue.result, "已处理");
	assert.equal(log.jobs[0].report, "已回报");
	assert.deepEqual(
		log.jobs[0].steps.map((r) => r.phase),
		["独立审查", "待批准"],
	);
	for (const patch of [
		{ round: 1 },
		{ worker: "other" },
		{ botId: "other" },
		{ projectId: "other" },
		{ target: null },
		{ assignerSessionId: "other" },
		{ delivery: { issues: [20] } },
	]) {
		put(patch);
		assert.equal(channelLog(home, target).jobs[0].report, "");
	}
	assert.throws(() => channelLog(home, { ...target, root: "other" }));
	assert.throws(() => channelLog(home, { ...target, botId: "other" }));
	withJournal((db) => {
		const held = db.store([{ id: "held", kind: "issue", number: 21 }]);
		db.sent(held);
		const [{ key }] = db.inbox(held);
		db.decide(held, key, { action: "hold", note: privateText });
		assert.equal(
			db.db.prepare("SELECT handled FROM inbox WHERE rowid=?").get(key).handled,
			1,
		);
	});
	const held = channelLog(home, target);
	assert.equal(held.pending, 3);
	assert.equal(held.events[0].decision, "暂缓");
	assert.equal(held.events[0].result, "待人工决策");
	assert.equal(held.events[0].pending, true);
	writeFileSync(config, JSON.stringify({ ...grant, botId: "other" }));
	assert.throws(() => withJournal(() => {}), /渠道归属/);
});

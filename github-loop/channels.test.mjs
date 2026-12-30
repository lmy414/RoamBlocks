import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { once } from "node:events";
import {
	copyFileSync,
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
import { createRequire, registerHooks } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { Worker } from "node:worker_threads";
import { Ledger } from "../coordinator/ledger.ts";
import { channelLog } from "../plugins/roamblocks-home/channel-log.ts";
import { defineChannel, pollGitHub } from "./channels.mjs";
import { poll } from "./events.mjs";
import { decisions } from "./flow.mjs";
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
		assert.throws(() => open(path), { message: "不能确认渠道归属" });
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

function pausedInstallation(t) {
	const lab = installation(t);
	const { project, home, binding, config, write } = lab;
	const releases = join(project, ".local", "rb-releases");
	const current = "0.3.12";
	const dir = join(releases, current, "github-loop");
	mkdirSync(dir, { recursive: true });
	for (const name of ["cli.mjs", "local.mjs", "journal.mjs", "schedule.mjs"])
		copyFileSync(join(import.meta.dirname, name), join(dir, name));
	const state = join(releases, "state.json");
	write(state, { current });
	write(config, { ...binding, enabled: false });
	write(join(home, "owner.json"), { owner: binding.owner });
	write(join(home, "contacts.json"), {
		owner: binding.owner,
		bots: [binding.botId, "other-bot"].map((id) => ({
			id,
			name: id,
			face: "0",
			projects: [{ id: binding.projectId, folder: project }],
		})),
	});
	function cli(...args) {
		const result = spawnSync(
			process.execPath,
			[join(dir, "cli.mjs"), ...args],
			{
				cwd: dir,
				env: { SystemRoot: process.env.SystemRoot },
				windowsHide: true,
				timeout: 10000,
				input: JSON.stringify({ action: "dismiss", note: "old credential" }),
			},
		);
		assert.ifError(result.error);
		return result.status;
	}
	const read = () => JSON.parse(readFileSync(config, "utf8"));
	return { ...lab, dir, current, state, cli, read };
}

test("错误安装状态或联系人参数不会抢占首次绑定", (t) => {
	const { folder, binding, state, current, write, cli, read, grant } =
		pausedInstallation(t);
	rmSync(folder, { recursive: true });
	const { botId, projectId } = binding;
	for (const patch of [
		{ current: "0.3.11" },
		{ installing: true },
		{ problem: true },
	]) {
		write(state, { current, ...patch });
		assert.equal(cli("enable", botId, projectId), 1);
		assert.throws(read, { code: "ENOENT" });
	}
	write(state, { current });
	assert.equal(cli("enable", "wrong-bot", projectId), 1);
	assert.throws(read, { code: "ENOENT" });
	assert.equal(cli("enable", botId, "wrong-project"), 1);
	assert.throws(read, { code: "ENOENT" });
	assert.equal(cli("enable", botId, projectId), 0);
	assert.deepEqual(read(), grant);
});

test("首次启用独占创建暂停配置，账本核验失败只能用 resume 重试", (t) => {
	const { config, grant, cli, read, seed, proof, write, withJournal, binding } =
		pausedInstallation(t);
	const enable = () => cli("enable", binding.botId, binding.projectId);
	const unchanged = () => {
		const before = readFileSync(config);
		assert.equal(cli("enable", "other-bot", binding.projectId), 1);
		assert.deepEqual(readFileSync(config), before);
	};
	unchanged();
	seed((db) => db.set("lastPoll", 1));
	unlinkSync(config);
	assert.equal(enable(), 1);
	assert.deepEqual(read(), { ...grant, enabled: false });
	write(proof, binding);
	unchanged();
	assert.equal(cli("resume"), 0);
	assert.deepEqual(read(), grant);
	unchanged();
	withJournal((db) => assert.deepEqual(db.read("privateListenerV1"), binding));
});

test("全新启用在首次轮询之前已绑定空账本", (t) => {
	const { folder, cli, binding, grant, read, withJournal } =
		pausedInstallation(t);
	rmSync(folder, { recursive: true });
	assert.equal(cli("enable", binding.botId, binding.projectId), 0);
	assert.deepEqual(read(), grant);
	withJournal((db) => {
		assert.deepEqual(db.read("channelBinding"), binding);
		assert.deepEqual(db.read("privateListenerV1"), binding);
		assert.deepEqual(db.pending(), []);
		assert.equal(db.read("lastPoll"), null);
	});
});

test("配置遗失后 enable 不能绕过原授权证明，补证后可从暂停恢复", (t) => {
	const { seed, config, proof, write, cli, read, binding, withJournal } =
		pausedInstallation(t);
	const old = seed((db) => {
		const batch = db.store([{ id: "old", kind: "issue" }]);
		db.sent(batch);
		return batch;
	});
	unlinkSync(config);
	assert.equal(cli("enable", binding.botId, binding.projectId), 1);
	assert.equal(read().enabled, false);
	write(proof, binding);
	assert.equal(cli("resume"), 0);
	withJournal((db) => {
		assert.deepEqual(db.inbox(old), []);
		assert.equal(db.pending().length, 1);
	});
});

test("配置遗失后只有原授权能重新启用已绑定账本", (t) => {
	const { config, binding, file, cli, read, withJournal } =
		pausedInstallation(t);
	const old = withJournal((db) => {
		const batch = db.store([{ id: "old", kind: "issue" }]);
		db.sent(batch);
		return batch;
	});
	unlinkSync(config);
	const before = readFileSync(file);
	assert.equal(cli("enable", "other-bot", binding.projectId), 1);
	assert.equal(read().enabled, false);
	assert.equal(cli("resume"), 1);
	assert.deepEqual(readFileSync(file), before);
	// Simulate the operator recovering the original grant after removing the failed configuration.
	unlinkSync(config);
	assert.equal(cli("enable", binding.botId, binding.projectId), 0);
	assert.equal(read().enabled, true);
	withJournal((db) => {
		assert.deepEqual(db.read("privateListenerV1"), binding);
		assert.deepEqual(db.inbox(old), []);
		assert.equal(db.pending().length, 1);
	});
});

for (const op of ["resume", "enable"]) {
	test(`${op} 在启动监听前轮换全部未决凭据，保留已决定项和后续投递`, (t) => {
		const { seed, config, binding, proof, write, cli, read, withJournal } =
			pausedInstallation(t);
		const { sent, unsent, key, kept } = seed((db) => {
			const sent = db.store([
				{ id: "sent", kind: "issue" },
				{ id: "done", kind: "issue" },
			]);
			db.sent(sent);
			const [open, done] = db.inbox(sent);
			db.decide(sent, done.key, { action: "dismiss", note: "completed" });
			const unsent = db.store([{ id: "unsent", kind: "issue" }]);
			return { sent, unsent, key: open.key, kept: db.inbox(sent)[1] };
		});
		write(proof, binding);
		if (op === "enable") unlinkSync(config);
		assert.equal(
			op === "enable" ? cli(op, binding.botId, binding.projectId) : cli(op),
			0,
		);
		assert.equal(read().enabled, true);
		// No monitor has started. The old decision command would still accept a sent row if it retained its batch.
		assert.equal(cli("decide", sent, String(key)), 1);
		const batches = withJournal((db) => {
			assert.deepEqual(db.read("privateListenerV1"), binding);
			assert.deepEqual(db.inbox(sent), [kept]);
			assert.deepEqual(db.inbox(unsent), []);
			const batches = db.pending();
			assert.equal(batches.length, 2);
			assert.equal(new Set([sent, unsent, ...batches]).size, 4);
			assert.equal(db.inbox(batches[0])[0].key, key);
			for (const batch of batches) db.sent(batch);
			db.bindInbox(binding);
			return batches;
		});
		assert.equal(cli("pause"), 0);
		assert.equal(cli("resume"), 0);
		withJournal((db) => {
			assert.deepEqual(db.pending(), []);
			assert.deepEqual(
				batches.map((batch) => db.inbox(batch)[0].event.id),
				["sent", "unsent"],
			);
		});
	});
}

test("安装异常、旧账本无证明、授权错配或轮换失败均保持暂停", (t) => {
	const {
		seed,
		file,
		binding,
		grant,
		config,
		proof,
		current,
		state,
		write,
		cli,
		read,
		withJournal,
	} = pausedInstallation(t);
	const old = seed((db) => {
		const batch = db.store([{ id: "sent", kind: "issue" }]);
		db.sent(batch);
		return batch;
	});
	const denied = () => {
		assert.equal(cli("resume"), 1);
		assert.equal(read().enabled, false);
	};
	denied();
	write(proof, { ...binding, botId: "other-bot" });
	denied();
	write(proof, binding);
	for (const patch of [
		{ current: "0.3.11" },
		{ installing: true },
		{ problem: true },
	]) {
		write(state, { current, ...patch });
		denied();
	}
	write(state, { current });
	const db = new DatabaseSync(file);
	try {
		assert.equal(
			db.prepare("SELECT 1 FROM meta WHERE k='channelBinding'").get(),
			undefined,
		);
		db.exec(`CREATE TRIGGER fail_marker BEFORE INSERT ON meta WHEN NEW.k='privateListenerV1'
			BEGIN SELECT RAISE(ABORT,'stop migration'); END`);
	} finally {
		db.close();
	}
	denied();
	withJournal((db) => {
		assert.equal(db.read("privateListenerV1"), null);
		assert.equal(db.inbox(old).length, 1);
		assert.deepEqual(db.pending(), []);
		db.db.exec("DROP TRIGGER fail_marker");
	});
	write(config, { ...grant, enabled: false, botId: "other-bot" });
	denied();
});

test("同步期间从有效 A 换绑有效 B，原监听不得派单或再调用外部命令", async (t) => {
	const { dir, home, config, grant, write } = pausedInstallation(t);
	write(config, grant);
	// Redirect only this operations import to the isolated installation. No real subprocess transport.
	const local = pathToFileURL(join(dir, "local.mjs")).href;
	const transport = pathToFileURL(join(dir, "transport.mjs")).href;
	writeFileSync(
		join(dir, "transport.mjs"),
		`let run;
		export function route(fn){run=fn}
		export function execFile(file,args,options,cb){run(file,args,stdout=>cb(null,{stdout}))}`,
	);
	const load = createRequire(import.meta.url);
	const entry = new URL("./operations.mjs", import.meta.url).href;
	const hooks = registerHooks({
		resolve(specifier, context, next) {
			if (context.parentURL === entry && specifier === "./local.mjs")
				return { url: local, shortCircuit: true };
			if (context.parentURL === local && specifier === "node:child_process")
				return { url: transport, shortCircuit: true };
			return next(specifier, context);
		},
	});
	let ops, adapter;
	try {
		adapter = load(join(dir, "local.mjs"));
		ops = load("./operations.mjs");
	} finally {
		hooks.deregister();
	}
	const paths = adapter.layout(join(home, ".."));
	paths.binding = adapter.active(paths, true).binding;
	paths.onBindingChange = t.mock.fn();
	const { route } = load(join(dir, "transport.mjs"));
	let reached = Promise.withResolvers();
	const main = "a".repeat(40);
	let calls = 0;
	route((file, args, reply) => {
		calls++;
		if (file === "git") return reply(args.includes("rev-parse") ? main : "");
		assert.equal(file, "gh");
		if (args.at(-1).endsWith("/issues/17"))
			return reply(
				JSON.stringify({ number: 17, state: "open", updated_at: "v1" }),
			);
		assert.ok(args.at(-1).endsWith("/branches/main"));
		reached.resolve(() => reply(JSON.stringify({ commit: { sha: main } })));
	});
	const db = new DatabaseSync(":memory:");
	t.after(() => db.close());
	const accept = t.mock.fn();
	const wake = t.mock.fn();
	const actions = ops.operations(
		paths,
		{
			db,
			read: () => ({ tasks: [] }),
			automationWait: () => undefined,
			accept,
		},
		wake,
	);
	const starting = actions.start({
		issue: 17,
		revision: "v1",
		paths: ["docs/example.md"],
		brief: "test",
		request: "job-a",
	});
	const finish = await Promise.race([
		reached.promise,
		starting.then(() => assert.fail("sync skipped")),
	]);
	write(config, { ...grant, botId: "other-bot" });
	assert.equal(
		adapter.active(adapter.layout(paths.data)).contact.bot.id,
		"other-bot",
	);
	finish();
	await assert.rejects(starting, /监听授权已变化/);
	assert.equal(accept.mock.callCount(), 0);
	assert.equal(wake.mock.callCount(), 0);
	assert.equal(paths.onBindingChange.mock.callCount(), 1);
	const before = calls;
	assert.throws(() => adapter.network(paths).git(["status"]), /监听授权已变化/);
	assert.equal(calls, before);
	for (const key of ["owner", "projectId", "repository"]) {
		write(config, { ...grant, [key]: "changed" });
		assert.throws(() => adapter.active(paths, true), /监听授权已变化/);
	}

	await t.test(
		"等待 SQLite 写锁时换绑，原授权不得提交任务或唤醒执行者",
		async (t) => {
			write(config, grant);
			reached = Promise.withResolvers();
			const file = join(home, "tasks.sqlite");
			const ledger = new Ledger(file, grant.owner, paths.project, true);
			const runner = ops.operations(paths, ledger, wake);
			const book = ledger.read();
			const latch = new Int32Array(new SharedArrayBuffer(4));
			// The writer releases its real lock only after BEGIN IMMEDIATE is reached.
			const writer = new Worker(
				`const { workerData: data, parentPort } = require("node:worker_threads");
			const db = new (require("node:sqlite").DatabaseSync)(data.file);
			db.exec("BEGIN IMMEDIATE");
			parentPort.postMessage("locked");
			if (Atomics.wait(data.latch, 0, 0, 10000) === "timed-out") throw Error("no contender");
			require("node:fs").writeFileSync(data.config, JSON.stringify(data.next));
			db.exec("COMMIT");
			db.close();`,
				{
					eval: true,
					workerData: {
						file,
						config,
						latch,
						next: { ...grant, botId: "other-bot" },
					},
				},
			);
			t.after(async () => {
				ledger.db.close();
				await writer.terminate();
			});
			const finished = once(writer, "exit");
			await once(writer, "message");
			const exec = ledger.db.exec.bind(ledger.db);
			t.mock.method(ledger.db, "exec", (sql) => {
				if (sql === "BEGIN IMMEDIATE") {
					Atomics.store(latch, 0, 1);
					Atomics.notify(latch, 0);
				}
				return exec(sql);
			});
			const start = runner.start({
				issue: 17,
				revision: "v1",
				paths: ["docs/example.md"],
				brief: "test",
				request: "job-lock-17",
			});
			const proceed = await Promise.race([
				reached.promise,
				start.then(() => assert.fail("sync skipped")),
			]);
			proceed();
			await assert.rejects(start, /监听授权已变化/);
			assert.deepEqual(await finished, [0]);
			assert.deepEqual(ledger.read(), book);
			assert.equal(
				ledger.db.prepare("SELECT COUNT(*) AS n FROM task_sessions").get().n,
				0,
			);
			assert.equal(wake.mock.callCount(), 0);
		},
	);
});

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

test("已绑定账本重开拒绝异常来源，保留历史记录且不输出正文或批次", (t) => {
	for (const fields of [
		{ channel: "github", source: "foreign" },
		{ channel: "other", source: repoName },
		{ source: repoName },
		{ channel: "github" },
		{ source: null },
		{ channel: null, source: null },
	]) {
		const { withJournal, reject, binding } = installation(t);
		withJournal((db) => {
			db.bindInbox(binding);
			db.db
				.prepare(
					"INSERT INTO inbox(id,batch,item,sent,decision) VALUES(?,?,?,1,?)",
				)
				.run(
					"foreign",
					"private-batch",
					JSON.stringify({
						id: "foreign",
						kind: "issue",
						number: 17,
						...fields,
						data: { body: "private-text" },
					}),
					JSON.stringify({
						action: "assign",
						note: "private-note",
						paths: ["docs/example.md"],
					}),
				);
		});
		reject();
	}
});

test("运行中写入的异源记录不能投递、决定或发单，同批正常记录仍可执行", async (t) => {
	const { file, binding, withJournal, reject } = installation(t);
	const issue = (number, origin = {}) => ({
		id: `issue-${number}`,
		kind: "issue",
		number,
		...origin,
		data: { state: "open", updated_at: "v1", body: "private-text" },
	});
	const assign = {
		action: "assign",
		note: "reviewed",
		paths: ["docs/example.md"],
	};
	const local = { channel: "github", source: repoName };
	const batch = withJournal((db) => {
		db.bindInbox(binding);
		return db.store([issue(1), issue(2, local)]);
	});
	const db = new Journal(file);
	try {
		const writer = new DatabaseSync(file);
		const foreign = "private-batch";
		const evidence = () =>
			db.db
				.prepare(
					"SELECT rowid,* FROM inbox WHERE id LIKE 'bad-%' ORDER BY rowid",
				)
				.all();
		let key, command;
		try {
			const insert = writer.prepare(
				"INSERT INTO inbox(id,batch,item,sent,decision) VALUES(?,?,?,?,?)",
			);
			const damaged = JSON.stringify(
				issue(17, { channel: "github", source: "foreign" }),
			);
			insert.run("bad-only", foreign, damaged, 0, null);
			insert.run(
				"bad-mixed",
				batch,
				JSON.stringify(issue(18, { source: repoName })),
				0,
				null,
			);
			key = insert.run("bad-sent", foreign, damaged, 1, null).lastInsertRowid;
			command = insert.run(
				"bad-assign",
				foreign,
				damaged,
				1,
				JSON.stringify(assign),
			).lastInsertRowid;
		} finally {
			writer.close();
		}
		const before = evidence();
		assert.deepEqual(db.pending(), [batch]);
		assert.deepEqual(db.inbox(foreign), []);
		assert.deepEqual(
			db.status().pending.map((row) => ({ ...row })),
			[{ count: 2, sent: 0 }],
		);
		assert.throws(() => db.bindInbox(binding), /渠道来源不符/);
		db.sent(foreign);
		db.sent(batch);
		assert.throws(() => db.decide(foreign, key, assign), /未知事件/);
		assert.deepEqual(
			db.inbox(batch).map((row) => row.event.number),
			[1, 2],
		);
		for (const row of db.inbox(batch)) db.decide(batch, row.key, assign);
		assert.deepEqual(
			db.commands().map((row) => row.event.number),
			[1, 2],
		);
		await decisions(db, {});
		assert.deepEqual(
			db.jobs().map((row) => row.issue),
			[1, 2],
		);
		assert.deepEqual(db.commands(), []);
		db.handled(command);
		assert.deepEqual(evidence(), before);
	} finally {
		db.close();
	}
	reject();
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

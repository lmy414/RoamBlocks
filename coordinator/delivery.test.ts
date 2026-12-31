import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { mioBadge, mioTrailer } from "./attribution.ts";
import { Deliveries } from "./delivery.ts";
import { Ledger } from "./ledger.ts";
import { projectAction } from "./project.ts";
import { Sessions } from "./sessions.ts";

test("parallel task checkouts survive restart, revision, stale PR proof and interrupted cleanup", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-issue-")),
		repo = join(dir, "RoamBlocks");
	mkdirSync(join(repo, "scripts"), { recursive: true });
	mkdirSync(join(repo, "docs"));
	copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(repo, "scripts/guard.mjs"));
	const file = join(repo, "docs", "sample.md");
	writeFileSync(file, "base\n");
	const git = (...args: string[]) =>
		execFileSync("git", ["-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", ...args], {
			encoding: "utf8",
			windowsHide: true,
		}).trim();
	git("init", "-q", "-b", "main");
	git("add", ".");
	git("commit", "-qm", "base");
	git("update-ref", "refs/remotes/origin/main", "HEAD");
	writeFileSync(file, "local only\n");
	git("commit", "-qam", "unpublished");
	writeFileSync(file, "active session\n");
	const open = () => new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
	let ledger = open();
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	let runtime = new Deliveries(ledger, repo, dir);
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	const root = ledger.root;
	const first = {
		kind: "assign" as const,
		request: randomUUID(),
		target,
		text: "change",
		write: true,
		issues: "#2, #7",
	};
	assert.throws(() => ledger.accept("owner", root, { ...first, issues: undefined }));
	ledger.accept("owner", root, first);
	ledger.accept("owner", root, first);
	assert.throws(() => ledger.accept("owner", root, { ...first, issues: "8，7", request: randomUUID() }));
	const request = randomUUID();
	assert.throws(() =>
		ledger.accept(
			"owner",
			root,
			{ ...first, issues: "7", request },
			{ request, base: git("rev-parse", "origin/main"), paths: ["docs/sample.md"] },
		),
	);
	ledger.accept("owner", root, { ...first, issues: "#8", request: randomUUID() });
	const a = ledger.claim()!,
		b = ledger.claim()!;
	assert.equal(ledger.claim(), undefined);
	assert.notEqual(a.worker, b.worker);
	const [x, y] = await Promise.all([runtime.prepare(a), runtime.prepare(b)]);
	assert.notEqual(x, y);
	for (const dir of [x, y]) assert.equal(dirname(dir), join(repo, ".local", "worktrees"));
	for (const row of runtime.trees.list()) assert.equal(JSON.parse(row.id)[0], null);
	assert.equal(readFileSync(join(x, "docs/sample.md"), "utf8").trim(), "base");
	assert.throws(() => ledger.executing(a, y));
	assert.throws(() => ledger.executing(a, repo));
	ledger.db.close();
	ledger = open();
	runtime = new Deliveries(ledger, repo, dir);
	assert.equal(await runtime.prepare(ledger.read().tasks[0]), x);
	const path = "docs/sample.md";
	const bindings = new Map<string, string>();
	let busy = false;
	let revoke = false;
	const retryAt = Date.now() + 600_000;
	let checks = 0,
		reopened = false;
	let archives = 0;
	const sessions = new Sessions(
		ledger,
		runtime,
		async (req) => {
			if (req.op === "recover") return { session: bindings.get(req.worker) };
			if (req.op === "create") {
				const session = randomUUID();
				assert(!bindings.has(req.worker));
				bindings.set(req.worker, session);
				if (req.worker === b.worker) throw Error("lost creation reply");
				return { session };
			}
			assert.equal(req.session, bindings.get(req.worker));
			if (req.op === "run") {
				if (req.round > 1) assert.equal(req.restore, true);
				const read = { op: "read" as const, path };
				const session = req.session!;
				assert.throws(() => sessions.action(session, req.round - 1, read));
				assert.throws(() => sessions.action(session, req.round, { ...read, path: "../README.md" }));
				assert.throws(() => sessions.action(req.bot, req.round, read));
				assert.equal(
					sessions.action(session, req.round, read).trim(),
					req.round === 1 ? "base" : "left\n\n" + mioBadge,
				);
				return { report: { text: "ready", failed: false, submission: randomUUID() } };
			}
			if (req.op === "check") {
				checks++;
				return { archived: !(reopened && checks === 2) };
			}
			assert.equal(req.op, "archive");
			archives++;
			if (revoke) throw Error("project grant revoked");
			return { archived: !busy, retryAt };
		},
		dir,
	);
	await Promise.all([sessions.run(a, x, a.input), assert.rejects(sessions.run(b, y, b.input), /lost creation reply/)]);
	const recover = ledger.read().tasks.find((t) => t.id === b.id)!;
	assert.equal(recover.delivery?.room?.phase, "creating");
	await sessions.run(recover, y, b.input);
	assert.equal(ledger.read().tasks.find((t) => t.id === b.id)?.delivery?.room?.session, bindings.get(b.worker));
	assert.equal(bindings.size, 2);
	const session = bindings.get(a.worker)!;
	assert.notEqual(session, bindings.get(b.worker));
	assert.throws(() => sessions.action(session, 1, { op: "read", path }));

	for (const [task, folder, after] of [
		[a, x, "left"],
		[b, y, "right"],
	] as const)
		projectAction(ledger, task, folder, "change", { path, before: "base", after });
	const stray = join(y, "foreign.md");
	writeFileSync(stray, "other");
	await assert.rejects(runtime.submit(b, y));
	rmSync(stray);
	// On Windows core.fileMode=false preserves an executable bit changed directly in the index.
	git("-C", y, "config", "core.fileMode", "false");
	git("-C", y, "add", "--chmod=+x", "--", path);
	await assert.rejects(runtime.submit(b, y), /staged content changed/);
	git("-C", y, "add", "--chmod=-x", "--", path);
	await Promise.all([runtime.submit(a, x), runtime.submit(b, y)]);
	assert.equal(readFileSync(file, "utf8"), "active session\n");
	const settle = (task: typeof a) => {
		const before = ledger.read();
		const result = { failed: false, text: "ready\nround " + task.round, submission: randomUUID() };
		assert(ledger.settle(task, result));
		assert(!ledger.settle(task, result));
		ledger.flush();
		const done = ledger.read().tasks.find((t) => t.id === task.id)!;
		assert.equal(done.state, "review");
		assert.equal(done.report, result.text);
		assert.equal(done.delivery?.room?.phase, "resting");
		assert.equal(done.delivery?.room?.after, undefined);
		assert.deepEqual(ledger.read().messages, before.messages);
		assert.deepEqual(ledger.read().turns, before.turns);
	};
	ledger.accept("owner", root, { kind: "chat", text: "busy", request: randomUUID() });
	settle(a);
	ledger.settle(b, { failed: true, submission: randomUUID(), text: "cancelled" });
	const blocked = ledger.read().tasks[1];
	assert.equal(blocked.state, "blocked");
	assert.equal(blocked.delivery?.room?.session, bindings.get(b.worker));
	await sessions.collect(blocked, Number.MAX_SAFE_INTEGER);
	ledger.answer(ledger.read().turns[0].id, "ok");
	const initial = ledger.read().tasks[0];
	await sessions.collect(initial, Number.MAX_SAFE_INTEGER);
	ledger.retire(initial, true, Date.now());
	assert.equal(archives, 0);
	assert.equal(ledger.read().tasks[0].delivery?.room?.phase, "resting");
	assert(existsSync(x) && existsSync(y));
	ledger.accept("owner", root, { kind: "revise", request: randomUUID(), task: a.id, round: 1, target, text: "again" });
	const again = ledger.claim()!;
	assert.equal(again.worker, a.worker);
	assert.equal(await runtime.prepare(again), x);
	await sessions.run(again, x, again.input);
	ledger.retire(initial, true, Date.now());
	assert.equal(ledger.read().tasks[0].delivery?.room?.phase, "active");
	assert.equal(ledger.read().tasks[0].delivery?.room?.session, session);
	projectAction(ledger, again, x, "change", { path, before: "left", after: "revised" });
	assert.equal(readFileSync(join(x, path), "utf8"), "revised\n\n" + mioBadge + "\n");
	await runtime.submit(again, x);
	assert.equal(
		ledger.read().tasks[0].writes?.[path],
		createHash("sha256")
			.update("revised\n\n" + mioBadge + "\n")
			.digest("hex"),
	);
	assert.ok(git("-C", x, "show", "-s", "--format=%B", "HEAD").split("\n").includes(mioTrailer));
	assert.equal(git("-C", x, "show", "HEAD:" + path), "revised\n\n" + mioBadge);
	settle(again);
	ledger.accept("owner", root, { kind: "accept", request: randomUUID(), task: a.id, round: 2, text: "checked" });
	const current = () => ledger.read().tasks[0];
	const d = current().delivery!;
	assert.notEqual(d.head, again.delivery?.head);
	assert.ok(d.head);
	assert.equal(runtime.canCheck(current()), false);
	await sessions.collect(current(), Number.MAX_SAFE_INTEGER);
	assert.equal(archives, 0);
	assert.throws(() => ledger.accept("owner", root, { ...first, issues: "2", request: randomUUID() }));
	mkdirSync(runtime.receipts);
	const merge = git("commit-tree", d.head + "^{tree}", "-p", d.base!, "-p", d.head, "-m", "merge PR");
	const receipt = runtime.receipt(current());
	const pr = {
		state: "MERGED",
		number: 21,
		url: "https://github.com/lmy414/RoamBlocks/pull/21",
		headRefName: d.branch,
		headRefOid: d.head,
		baseRefName: "main",
		mergeCommit: { oid: merge },
		closingIssuesReferences: [2, 7].map((i) => ({ url: "https://github.com/lmy414/RoamBlocks/issues/" + i })),
	};
	writeFileSync(receipt, JSON.stringify(pr));
	await sessions.collect(current()); // valid receipt, merge not in origin/main yet
	assert.equal(current().delivery?.merged, undefined);
	git("update-ref", "refs/remotes/origin/main", merge);
	await runtime.reconcile(current()); // no room authority
	ledger.retire(current(), true, Date.now());
	assert.equal(current().delivery?.room?.phase, "resting");
	assert(existsSync(x));
	for (const bad of [
		{ state: "OPEN" },
		{ headRefOid: again.delivery?.head },
		{ headRefName: blocked.delivery?.branch },
		{ closingIssuesReferences: pr.closingIssuesReferences.slice(0, 1) },
		{ mergeCommit: { oid: d.head } },
		{ baseRefName: "other" },
		{ mergeCommit: { oid: d.base } },
	]) {
		writeFileSync(receipt, JSON.stringify({ ...pr, ...bad }));
		await sessions.collect(current());
		assert.ok(existsSync(x));
		assert.equal(current().delivery?.merged, undefined);
	}
	writeFileSync(receipt, JSON.stringify(pr));
	writeFileSync(join(x, "manual.txt"), "keep");
	await sessions.collect(current());
	assert.equal(current().delivery?.merged, merge);
	ledger.retire({ ...current(), delivery: d }, true, Date.now()); // stale ticket predating the proof
	assert.equal(current().delivery?.room?.phase, "resting");
	assert.ok(existsSync(x));
	rmSync(join(x, "manual.txt"));
	git("-C", x, "update-index", "--assume-unchanged", path);
	await sessions.collect(current());
	git("-C", x, "update-index", "--no-assume-unchanged", path);
	assert.equal(archives, 0);
	assert.equal(current().delivery?.room?.phase, "resting");
	revoke = true;
	await sessions.collect(current());
	assert.equal(current().delivery?.room?.phase, "resting");
	revoke = false;
	busy = true;
	await sessions.collect(current());
	assert.equal(current().delivery?.room?.after, retryAt);
	assert.equal(archives, 2);
	busy = false;
	await sessions.collect(current(), retryAt - 1);
	assert.equal(archives, 2);
	assert(existsSync(x));
	checks = 0;
	reopened = true;
	await sessions.collect(current(), retryAt);
	assert.equal(current().delivery?.room?.phase, "archived");
	assert.equal(checks, 2);
	assert(existsSync(x));
	reopened = false;
	git("update-ref", "refs/remotes/origin/main", d.base!);
	await sessions.collect(current()); // the cached proof cannot authorize cleanup on its own
	assert(existsSync(x));
	git("update-ref", "refs/remotes/origin/main", merge);
	await sessions.collect(current());
	assert.equal(current().delivery?.released, true);
	assert.ok(!existsSync(x) && existsSync(y));
	assert.equal(readFileSync(file, "utf8"), "active session\n");
	assert.equal(current().worker, a.worker);
	assert.equal(archives, 3);
	assert.equal(ledger.read().messages.filter((m) => m.author === "worker").length, 0);
	assert.deepEqual(
		ledger
			.view()
			.tasks[0].steps.filter((s) => s.text.startsWith("执行回报"))
			.map((s) => s.text),
		["执行回报\nready\nround 1", "执行回报\nready\nround 2"],
	);
	assert.equal(ledger.read().turns.length, 0);
});

test("automatic work requires the authorized tracking tip before reserving a tree, manual work can be offline", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-base-"));
	const repo = join(dir, "repo");
	mkdirSync(repo);
	const git = (...args: string[]) =>
		execFileSync("git", ["-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", ...args], {
			encoding: "utf8",
			windowsHide: true,
		}).trim();
	git("init", "-q", "-b", "main");
	git("commit", "--allow-empty", "-qm", "base");
	const base = git("rev-parse", "HEAD");
	const ledger = new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const runtime = new Deliveries(ledger, repo, dir);
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	mkdirSync(join(dir, "github-loop"));
	writeFileSync(
		join(dir, "github-loop/config.json"),
		JSON.stringify({
			owner: "owner",
			projectId: target.id,
			botId: target.bot.id,
			repository: "lmy414/RoamBlocks",
			enabled: true,
		}),
	);
	const command = { kind: "assign" as const, text: "edit", request: randomUUID(), target, write: true, issues: "18" };
	ledger.accept("owner", ledger.root, command, { request: command.request, base, paths: ["docs/example.md"] });
	const automatic = ledger.claim()!;
	await assert.rejects(runtime.prepare(automatic));
	const other = git("commit-tree", "HEAD^{tree}", "-p", base, "-m", "another tip");
	git("update-ref", "refs/remotes/origin/main", other);
	await assert.rejects(runtime.prepare(automatic), /base changed/);
	assert.deepEqual(runtime.trees.list(), []);
	git("update-ref", "-d", "refs/remotes/origin/main");
	ledger.accept("owner", ledger.root, { ...command, request: randomUUID(), issues: "19" });
	const manual = ledger.claim()!;
	const folder = await runtime.prepare(manual);
	assert.equal(git("-C", folder, "rev-parse", "HEAD"), base);
	assert.equal(git("rev-parse", "HEAD"), base);
	git("update-ref", "refs/remotes/origin/main", base);
	assert.equal(dirname(await runtime.prepare(automatic)), join(repo, ".local", "worktrees"));
});

test("a viewed legacy restore left pending on failure stays available to the next round", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-restore-"));
	const repo = join(dir, "repo");
	mkdirSync(repo);
	execFileSync("git", ["-C", repo, "init", "-q", "-b", "main"], { windowsHide: true });
	execFileSync(
		"git",
		[
			"-C",
			repo,
			"-c",
			"user.name=Test",
			"-c",
			"user.email=test@example.invalid",
			"commit",
			"--allow-empty",
			"-qm",
			"base",
		],
		{ windowsHide: true },
	);
	const ledger = new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const runtime = new Deliveries(ledger, repo, dir);
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	ledger.accept("owner", ledger.root, {
		kind: "assign",
		target,
		text: "edit",
		issues: "18",
		request: randomUUID(),
		write: true,
	});
	const first = ledger.claim()!;
	const folder = await runtime.prepare(first);
	const session = randomUUID();
	ledger.updateDelivery(first, { room: { phase: "archived", session } }, "旧版归档记录");
	ledger.settle(first, { text: "retry", failed: true, submission: randomUUID() });
	const retry = async (round: number) => {
		ledger.accept("owner", ledger.root, {
			kind: "revise",
			task: first.id,
			round,
			request: randomUUID(),
			text: "again",
			target,
		});
		const ticket = ledger.claim()!;
		assert.equal(await runtime.prepare(ticket), folder);
		assert.equal(ticket.worker, first.worker);
		return ticket;
	};
	const ops: string[] = [];
	const sessions = new Sessions(
		ledger,
		runtime,
		async (req) => {
			ops.push(req.op);
			assert.equal(req.op, "run");
			assert.equal(req.session, session);
			assert.equal(req.restore, true);
			assert.equal(req.folder, folder);
			if (req.round === 2) throw Error("lost grant while viewed");
			return { report: { text: "resumed", failed: false, submission: randomUUID() } };
		},
		dir,
	);
	const second = await retry(1);
	// The host owns this marker. A viewer prevented the old restore from being rolled back.
	mkdirSync(join(dir, "task-sessions"));
	const marker = join(dir, "task-sessions", `${session}.restore`);
	writeFileSync(marker, "2");
	await assert.rejects(sessions.run(second, folder, second.input), /lost grant while viewed/);
	ledger.settle(second, { text: "lost grant", failed: true, submission: randomUUID() });
	const blocked = ledger.read().tasks[0];
	assert.equal(blocked.state, "blocked");
	await sessions.collect(blocked, Number.MAX_SAFE_INTEGER);
	assert.equal(readFileSync(marker, "utf8"), "2");
	const third = await retry(2);
	assert.equal(third.delivery?.branch, second.delivery?.branch);
	assert.equal((await sessions.run(third, folder, third.input)).text, "resumed");
	assert.deepEqual(ops, ["run", "run"]);
});

test("delivery markdown writes keep one Mio badge, hash and shared trailer", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-markdown-")),
		repo = join(dir, "RoamBlocks");
	mkdirSync(join(repo, "scripts"), { recursive: true });
	mkdirSync(join(repo, "docs"));
	copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(repo, "scripts", "guard.mjs"));
	const legacy = "[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)";
	const note = "docs/note.md";
	writeFileSync(join(repo, note), "# 说明\n\n现有正文\n\n" + legacy + "\n\n" + legacy + "\n");
	const git = (...args: string[]) =>
		execFileSync("git", ["-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", ...args], {
			encoding: "utf8",
			windowsHide: true,
		}).trim();
	git("init", "-q", "-b", "main");
	git("add", ".");
	git("commit", "-qm", "base");
	const ledger = new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const runtime = new Deliveries(ledger, repo, dir);
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	ledger.accept("owner", ledger.root, {
		kind: "assign",
		request: randomUUID(),
		target,
		text: "edit docs",
		write: true,
		issues: "49",
	});
	const task = ledger.claim()!;
	const folder = await runtime.prepare(task);
	const patch = projectAction(ledger, task, folder, "change", {
		path: note,
		before: "现有正文",
		after: "新正文",
	});
	assert.ok(patch.includes("新正文") && patch.includes(mioBadge));
	const expected = "# 说明\n\n新正文\n\n" + mioBadge + "\n";
	assert.equal(readFileSync(join(folder, note), "utf8"), expected);
	assert.equal(ledger.read().tasks[0].writes?.[note], createHash("sha256").update(expected).digest("hex"));
	const example = "\u0060\u0060\u0060md\n" + legacy + "\n\u0060\u0060\u0060";
	const created = "docs/new.md";
	const source = "# 新建\n\n" + example + "\n";
	projectAction(ledger, task, folder, "change", { path: created, before: "", after: source });
	const expectedNew = source + "\n" + mioBadge + "\n";
	assert.equal(readFileSync(join(folder, created), "utf8"), expectedNew);
	assert.equal(ledger.read().tasks[0].writes?.[created], createHash("sha256").update(expectedNew).digest("hex"));
	assert.throws(
		() =>
			projectAction(ledger, task, folder, "change", {
				path: "docs/bad.md",
				before: "",
				after: "# 未闭合\n\n~~~js\nlet x = 1;\n",
			}),
		/代码围栏未闭合/,
	);
	assert.equal(existsSync(join(folder, "docs/bad.md")), false);
	await runtime.submit(task, folder);
	const head = ledger.read().tasks[0].delivery!.head!;
	const message = git("show", "-s", "--format=%B", head);
	assert.ok(message.split("\n").includes(mioTrailer));
	assert.ok(!message.includes("Powered-by: Alma"));
	assert.equal(git("show", head + ":" + note), expected.trimEnd());
	assert.equal(git("show", head + ":" + created), expectedNew.trimEnd());
});

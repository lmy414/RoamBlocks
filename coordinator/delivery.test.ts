import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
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
	ledger.accept("owner", root, { ...first, issues: "#8", request: randomUUID() });
	const a = ledger.claim()!,
		b = ledger.claim()!;
	assert.equal(ledger.claim(), undefined);
	assert.notEqual(a.worker, b.worker);
	const [x, y] = await Promise.all([runtime.prepare(a), runtime.prepare(b)]);
	assert.notEqual(x, y);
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
				const read = { op: "read" as const, path };
				const session = req.session!;
				assert.throws(() => sessions.action(session, req.round - 1, read));
				assert.throws(() => sessions.action(session, req.round, { ...read, path: "../README.md" }));
				assert.throws(() => sessions.action(req.bot, req.round, read));
				assert.equal(sessions.action(session, req.round, read).trim(), req.round === 1 ? "base" : "left");
				return { report: { text: "ready", failed: false, submission: randomUUID() } };
			}
			if (req.op === "check") {
				checks++;
				return { archived: !(reopened && checks === 2) };
			}
			assert.equal(req.op, "archive");
			archives++;
			return { archived: !busy };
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
		ledger.settle(task, { failed: false, text: "ready", submission: randomUUID() });
		const pending = ledger.read().tasks.find((t) => t.id === task.id)!;
		assert.equal(pending.state, "pending");
		assert.equal(pending.delivery?.room?.phase, "active");
		assert.equal(pending.delivery?.room?.after, undefined);
		ledger.flush();
		ledger.answer(ledger.read().turns[0].id, "review");
	};
	settle(a);
	const initial = ledger.read().tasks[0];
	const deadline = initial.delivery!.room!.after!;
	assert.equal(initial.delivery!.room!.phase, "resting");
	await sessions.collect(initial, deadline - 1);
	assert.equal(archives, 0);
	busy = true;
	await sessions.collect(initial, deadline);
	const waiting = ledger.read().tasks[0];
	assert.equal(waiting.delivery!.room!.after, deadline + 120000);
	busy = false;
	await sessions.collect(waiting, deadline + 120000);
	assert.equal(ledger.read().tasks[0].delivery?.room?.phase, "archived");
	assert(existsSync(x));
	ledger.accept("owner", root, { kind: "revise", request: randomUUID(), task: a.id, round: 1, target, text: "again" });
	const again = ledger.claim()!;
	assert.equal(again.worker, a.worker);
	assert.equal(await runtime.prepare(again), x);
	await sessions.run(again, x, again.input);
	ledger.retire(initial, true, deadline + 121000);
	assert.equal(ledger.read().tasks[0].delivery?.room?.phase, "active");
	assert.equal(ledger.read().tasks[0].delivery?.room?.session, session);
	projectAction(ledger, again, x, "change", { path, before: "left", after: "revised" });
	await runtime.submit(again, x);
	settle(again);
	ledger.accept("owner", root, { kind: "accept", request: randomUUID(), task: a.id, round: 2, text: "checked" });
	const current = () => ledger.read().tasks[0];
	const d = current().delivery!;
	assert.notEqual(d.head, again.delivery?.head);
	assert.ok(d.head);
	assert.equal(runtime.canCheck(current()), false);
	mkdirSync(runtime.receipts);
	const receipt = runtime.receipt(current());
	const pr = {
		state: "MERGED",
		number: 21,
		url: "https://github.com/lmy414/RoamBlocks/pull/21",
		headRefName: d.branch,
		headRefOid: d.head,
		baseRefName: "main",
		mergeCommit: { oid: d.head },
		closingIssuesReferences: [2, 7].map((i) => ({ url: "https://github.com/lmy414/RoamBlocks/issues/" + i })),
	};
	git("update-ref", "refs/remotes/origin/main", d.head);
	writeFileSync(receipt, JSON.stringify(pr));
	await runtime.reconcile(current());
	assert(existsSync(x));
	ledger.retire(current(), true, d.room!.after!);
	await runtime.reconcile(current());
	assert(existsSync(x));
	for (const bad of [
		{ state: "OPEN" },
		{ headRefOid: again.delivery?.head },
		{ closingIssuesReferences: [] },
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
	assert.equal(current().delivery?.merged, d.head);
	assert.ok(existsSync(x));
	rmSync(join(x, "manual.txt"));
	checks = 0;
	reopened = true;
	await sessions.collect(current());
	assert.equal(checks, 2);
	assert(existsSync(x));
	reopened = false;
	await sessions.collect(current());
	assert.equal(current().delivery?.released, true);
	assert.ok(!existsSync(x) && existsSync(y));
	assert.equal(readFileSync(file, "utf8"), "active session\n");
	assert.equal(current().worker, a.worker);
	assert.equal(ledger.read().messages.filter((m) => m.author === "worker").length, 2);
});

import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { isMainThread, parentPort, Worker, workerData } from "node:worker_threads";
import { Queue } from "./queue.ts";

function input(requestId, options = {}) {
	return {
		space: "one",
		title: requestId,
		content: "initial",
		userWords: "original",
		doneWhen: ["checked"],
		requestId,
		...options,
	};
}

function report(task, status = "reported") {
	return {
		id: task.id,
		round: task.round,
		source: task.target ?? task.conversation,
		status,
		text: "evidence",
		eventId: `${task.id}:${task.round}:${status}`,
	};
}

function review(task, accept = true) {
	return { id: task.id, round: task.round, accept, note: "verified" };
}

function resume(task) {
	return { id: task.id, round: task.round, content: "follow-up", requestId: `resume:${task.id}:${task.round}` };
}

function memory(t, limit) {
	const db = new DatabaseSync(":memory:");
	t.after(() => db.close());
	return new Queue(db, limit);
}

function file(t) {
	const dir = mkdtempSync(join(process.env.RB_QUEUE_TEST_DIR ?? tmpdir(), "queue-"));
	const path = join(dir, "test.sqlite");
	let db = new DatabaseSync(path);
	t.after(() => {
		db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	return {
		path,
		db,
		reopen() {
			db.close();
			db = new DatabaseSync(path);
			return db;
		},
	};
}

if (!isMainThread) {
	const db = new DatabaseSync(workerData.path, { timeout: 5000 });
	const queue = new Queue(db, 2);
	const task = queue.create(input("shared"));
	Atomics.add(workerData.ready, 0, 1);
	Atomics.notify(workerData.ready, 0);
	while (Atomics.load(workerData.ready, 0) < 2) {
		if (Atomics.wait(workerData.ready, 0, 1, 5000) === "timed-out") throw new Error("Worker startup timeout");
	}
	const claimed = queue.claim();
	db.close();
	parentPort.postMessage({ id: task.id, claimed: claimed?.id });
}

if (isMainThread) {
	test("FIFO across spaces, waiting and terminal turns release slots, follow-up goes last", (t) => {
		const q = memory(t, 1);
		const first = q.create(input("a", { target: "bot" }));
		const second = q.create(input("b", { space: "two" }));
		const third = q.create(input("c"));
		assert.equal(q.claim().id, first.id);
		assert.equal(q.claim(), undefined);
		const running = q.sent(first.id, 1);
		assert.equal(q.claim(), undefined);
		q.report(report(running, "waiting_approval"));
		assert.equal(q.claim().id, second.id);
		q.decide({ id: first.id, round: 1, approve: true, note: "confirmed", person: "owner" });
		const follow = q.resume(resume(first));
		assert.equal(follow.round, 2);
		assert.equal(follow.target, first.target);
		assert.equal(follow.workerName, first.workerName);
		assert.equal(follow.report, undefined);
		assert.equal(q.claim(), undefined);
		q.dispatchFailed(second.id, 1, "not sent");
		assert.throws(() => q.resume(resume(second)));
		assert.equal(q.claim().id, third.id);
		const sub = q.sent(third.id, 1, "sub");
		q.report(report(sub, "waiting_answer"));
		assert.equal(q.claim().id, first.id);
		q.sent(first.id, 2);
		q.report(report(follow));
		assert.equal(q.get(first.id).status, "reported");
		assert.equal(q.review(review(follow)).status, "completed");
		assert.deepEqual(
			q.list("two").map((task) => task.id),
			[second.id],
		);
		const events = q.events(first.id);
		assert.deepEqual(
			events.map((event) => event.status),
			[
				"queued",
				"dispatching",
				"running",
				"waiting_approval",
				"approved",
				"queued",
				"dispatching",
				"running",
				"reported",
				"completed",
			],
		);
		assert.equal(events[0].data.userWords, "original");
		assert.deepEqual(events[0].data.doneWhen, ["checked"]);
		assert.equal(events[3].data.text, "evidence");
		assert.equal(events[5].data.content, "follow-up");
		assert.equal(events[9].data.note, "verified");
		assert.deepEqual(JSON.parse(JSON.stringify(events)), events);
	});

	test("worktree creation binds the local repo and mode to the request and survives reopening", (t) => {
		const { db, reopen } = file(t);
		const q = new Queue(db);
		const repo = resolve("repo");
		const request = input("tree", { worktree: true, repo });
		const task = q.create(request);
		assert.deepEqual(q.create(request), task);
		assert.equal(task.worktree, true);
		assert.equal(task.repo, repo);
		const [event] = q.events(task.id);
		assert.equal(event.data.worktree, true);
		assert.equal(event.data.repo, repo);
		assert.throws(() => q.create(input("tree")));
		assert.throws(() => q.create({ ...request, repo: resolve("other") }));
		for (const options of [
			{ worktree: true },
			{ worktree: true, repo: "relative" },
			{ worktree: true, repo, target: "bot" },
			{ worktree: false, repo },
			{ repo },
			{ worktree: "true", repo },
		]) {
			assert.throws(() => q.create(input("invalid", options)));
		}
		const restored = new Queue(reopen());
		assert.deepEqual(restored.get(task.id), task);
		assert.deepEqual(restored.create(request), task);
		assert.equal(restored.create(input("disabled", { worktree: false, target: "bot" })).worktree, false);
	});

	test("approval is bound to one round and one operator, with explicit follow-up after restart", (t) => {
		const { db, reopen } = file(t);
		let q = new Queue(db);
		const { id } = q.create(input("approval"));
		const decision = { id, round: 1, approve: true, note: "scope verified", person: "owner" };
		assert.throws(() => q.decide(decision));
		q.claim();
		const task = q.sent(id, 1, "sub");
		const waiting = q.report(report(task, "waiting_approval"));
		q = new Queue(reopen());
		assert.deepEqual(q.get(id), waiting);
		assert.throws(() => q.resume(resume(task)));
		assert.throws(() => q.review(review(task)));
		for (const status of ["reported", "approved", "failed", "stopped", "waiting_answer"]) {
			assert.throws(() => q.report(report(task, status)));
		}
		for (const invalid of [{ round: 2 }, { approve: 1 }, { person: " " }, { note: "" }]) {
			assert.throws(() => q.decide({ ...decision, ...invalid }));
		}
		const approved = q.decide(decision);
		assert.equal(approved.status, "approved");
		assert.equal(approved.report, waiting.report);
		assert.deepEqual(q.events(id).at(-1).data, decision);
		assert.equal(q.pendingSummary().recent[0].status, "approved");
		assert.equal(q.claim(), undefined);
		q = new Queue(reopen());
		assert.throws(() => q.decide(decision));
		assert.throws(() => q.decide({ ...decision, approve: false, person: "other" }));
		assert.throws(() => q.report(report(task)));
		assert.throws(() => q.review(review(task)));
		const next = q.resume(resume(task));
		assert.equal(next.round, 2);
		assert.equal(next.conversation, "sub");
		q.claim();
		q.report(report(q.sent(id, 2), "waiting_approval"));
		assert.throws(() => q.decide(decision));
		assert.throws(() => q.resume(resume(next)));
		assert.equal(q.get(id).status, "waiting_approval");
		assert.equal(q.events(id).filter((event) => event.status === "approved").length, 1);
	});

	test("denial, cancellation and stopping a pending approval cannot authorize a new round", (t) => {
		const q = memory(t);
		for (const status of ["denied", "cancelled", "stopped"]) {
			const { id } = q.create(input(status));
			q.claim();
			const task = q.sent(id, 1, status);
			q.report(report(task, "waiting_approval"));
			const decision = { id, round: 1, approve: false, note: "stop", person: "owner" };
			if (status === "denied") q.decide(decision);
			if (status === "cancelled") q.cancel(id, 1, "cancel");
			if (status === "stopped") q.stop(id, 1, "stop");
			assert.equal(q.get(id).status, status);
			assert.throws(() => q.decide({ ...decision, approve: true }));
			assert.throws(() => q.resume(resume(task)));
			assert.throws(() => q.review(review(task)));
			assert.throws(() => q.report(report(task)));
		}
		assert.equal(q.pendingSummary().pending, 2);
		assert.equal(q.claim(), undefined);
	});

	test("an approved verifier stays tied to its subject until the follow-up finishes", (t) => {
		const q = memory(t);
		const subject = q.create(input("subject"));
		q.claim();
		q.report(report(q.sent(subject.id, 1, "subject")));
		const verifier = q.create(input("verifier", { reviewOf: subject.id }));
		q.claim();
		q.report(report(q.sent(verifier.id, 1, "verifier"), "waiting_approval"));
		assert.throws(() => q.review(review(subject)));
		q.decide({ id: verifier.id, round: 1, approve: true, note: "continue review", person: "owner" });
		assert.throws(() => q.resume(resume(subject)));
		assert.throws(() => q.review(review(subject)));
		const next = q.resume(resume(verifier));
		assert.equal(next.reviewRound, subject.round);
		q.claim();
		q.report(report(q.sent(verifier.id, 2)));
		assert.equal(q.review(review(subject)).status, "completed");
		assert.equal(q.review(review(next)).status, "completed");
		assert.equal(q.pendingSummary().pending, 0);
	});

	test("default limit is 20, cancel and confirmed stop release exactly one slot", (t) => {
		const q = memory(t);
		const tasks = Array.from({ length: 23 }, (_, i) => q.create(input(String(i))));
		for (const task of tasks.slice(0, 20)) assert.equal(q.claim().id, task.id);
		assert.equal(q.claim(), undefined);
		assert.throws(() => q.stop(tasks[0].id, 1, "pending"));
		q.sent(tasks[0].id, 1, "sub");
		assert.equal(q.claim(), undefined);
		q.stop(tasks[0].id, 1, "confirmed");
		assert.equal(q.claim().id, tasks[20].id);
		q.sent(tasks[1].id, 1, "sub2");
		q.cancel(tasks[1].id, 1, "local");
		assert.equal(q.claim().id, tasks[21].id);
		assert.equal(q.claim(), undefined);
		assert.throws(() => q.report({ ...report(tasks[1]), source: "sub2" }));
		assert.throws(() => q.resume(resume(tasks[1])));
		assert.throws(() => q.create(input("invalid", { doneWhen: [] })));
		assert.throws(() => q.get("missing"));
	});

	test("same BOT, distinct assignment and event identities, stale rounds cannot settle", (t) => {
		const q = memory(t);
		const request = input("a", { target: "bot", model: { provider: "p", model: "m", thinking: "low" } });
		const a = q.create(request);
		const b = q.create(input("b", { target: "bot" }));
		assert.notEqual(a.workerName, b.workerName);
		assert.match(a.workerName, /^[a-z][a-z0-9-]+$/);
		assert.throws(() => q.review(review(a)));
		q.claim();
		q.claim();
		q.sent(a.id, 1);
		q.sent(b.id, 1);
		assert.deepEqual(q.create(request), q.get(a.id));
		assert.throws(() => q.create({ ...request, title: "changed" }));
		assert.throws(() => q.report({ ...report(a), source: "wrong" }));
		assert.throws(() => q.report({ ...report(a), round: 2 }));
		assert.throws(() => q.report({ ...report(a), status: "completed" }));
		q.report(report(a));
		assert.deepEqual(q.report(report(a)), q.get(a.id));
		assert.throws(() => q.report({ ...report(a), text: "different" }));
		assert.throws(() => q.report({ ...report(b), eventId: report(a).eventId }));
		assert.equal(q.get(b.id).status, "running");
		q.report(report(b, "failed"));
		assert.throws(() => q.review(review(b)));
		assert.throws(() => q.resume({ ...resume(a), requestId: request.requestId }));
		const next = q.resume(resume(a));
		assert.deepEqual(q.resume(resume(a)), next);
		assert.throws(() => q.resume({ ...resume(a), content: "changed" }));
		assert.throws(() => q.resume({ ...resume(a), requestId: "new" }));
		q.claim();
		q.sent(a.id, 2);
		assert.throws(() => q.report(report(a)));
		assert.throws(() => q.report({ ...report(a), eventId: "late" }));
		assert.throws(() => q.cancel(a.id, 1, "late"));
		q.report(report(next));
		assert.throws(() => q.review(review(a)));
		assert.throws(() => q.review({ ...review(next), accept: "true" }));
		q.review(review(next));
		assert.throws(() => q.resume(resume(next)));
		assert.throws(() => q.report({ ...report(next), eventId: "late" }));
	});

	test("review is pinned to a reported round and a different executor in the same space", (t) => {
		const q = memory(t);
		const a = q.create(input("a", { target: "bot" }));
		const check = input("check", { reviewOf: a.id });
		assert.throws(() => q.create({ ...check, reviewOf: "missing" }));
		assert.throws(() => q.create(check));
		q.claim();
		q.sent(a.id, 1);
		q.report(report(a));
		assert.throws(() => q.create({ ...check, space: "two" }));
		assert.throws(() => q.create({ ...check, target: "bot" }));
		const verifier = q.create(check);
		assert.equal(verifier.role, "verifier");
		assert.equal(verifier.reviewRound, 1);
		assert.deepEqual(q.create(check), verifier);
		q.claim();
		const v = q.sent(verifier.id, 1, "reviewer");
		assert.throws(() => q.resume(resume(a)));
		assert.throws(() => q.review(review(a)));
		q.report(report(v));
		const stale = q.create({ ...check, requestId: "check2" });
		q.resume(resume(a));
		assert.throws(() => q.review(review(v)));
		assert.equal(q.claim().id, a.id);
		assert.equal(q.get(stale.id).status, "cancelled");
	});

	test("reopen preserves running task, interrupted dispatch stays uncertain until reconciled", (t) => {
		const storage = file(t);
		let q = new Queue(storage.db, 2);
		const a = q.create(input("a"));
		const b = q.create(input("b", { target: "bot" }));
		const c = q.create(input("c"));
		q.claim();
		const running = q.sent(a.id, 1, "sub");
		q.claim();
		q = new Queue(storage.reopen(), 2);
		assert.equal(q.recover(), 1);
		assert.equal(q.recover(), 0);
		assert.deepEqual(q.get(a.id), running);
		assert.equal(q.get(b.id).status, "uncertain");
		assert.equal(q.claim(), undefined);
		assert.throws(() => q.resume(resume(b)));
		assert.throws(() => q.report(report(b)));
		q.sent(b.id, 1);
		q.report(report(b, "stopped"));
		assert.equal(q.claim().id, c.id);
		assert.throws(() => q.sent(c.id, 1, "sub"));
		q.report(report(running));
		q.resume(resume(a));
		assert.equal(q.claim().id, a.id);
		assert.throws(() => q.sent(a.id, 2, "other"));
		assert.equal(q.sent(a.id, 2).conversation, "sub");
	});

	test("failed state write rolls back its event and idempotency key, errors hide data", (t) => {
		const db = new DatabaseSync(":memory:");
		t.after(() => db.close());
		const q = new Queue(db);
		db.exec(`CREATE TRIGGER fail_write BEFORE INSERT ON bunny_assignments BEGIN SELECT RAISE(ABORT, 'private'); END`);
		assert.throws(
			() => q.create(input("a")),
			(error) => !error.message.includes("private"),
		);
		assert.equal(db.isTransaction, false);
		assert.equal(db.prepare("SELECT count(*) AS n FROM bunny_assignment_events").get().n, 0);
		db.exec("DROP TRIGGER fail_write");
		const task = q.create(input("a"));
		assert.equal(q.events(task.id).length, 1);
		db.exec("BEGIN");
		assert.throws(() => q.claim());
		assert.equal(db.isTransaction, true);
		db.exec("ROLLBACK");
	});

	test("ambiguous delivery holds a slot and only known sources can reconcile a report", (t) => {
		const q = memory(t, 1);
		const bot = q.create(input("bot", { target: "session" }));
		const fresh = q.create(input("fresh"));
		assert.equal(q.deliveryPending(), false);
		assert.throws(() => q.uncertain(bot.id, 1, "before claim"));
		q.claim();
		assert.equal(q.deliveryPending(), true);
		assert.throws(() => q.uncertain(bot.id, 2, "wrong round"));
		const unknown = q.uncertain(bot.id, 1, "lost receipt");
		assert.equal(q.deliveryPending(), true);
		assert.deepEqual(q.awaitingReports(), []);
		assert.deepEqual(q.uncertainReports(), [{ task: unknown, since: q.events(bot.id)[1].createdAt }]);
		assert.equal(q.events(bot.id).at(-1).data.reason, "lost receipt");
		assert.throws(() => q.uncertain(bot.id, 1, "again"));
		assert.throws(() => q.report(report(bot)));
		assert.equal(q.claim(), undefined);
		q.sent(bot.id, 1, undefined, "confirmed by source");
		assert.equal(q.events(bot.id).at(-1).data.note, "confirmed by source");
		assert.equal(q.deliveryPending(), false);
		q.report(report(bot));
		assert.equal(q.claim().id, fresh.id);
		q.uncertain(fresh.id, 1, "no key");
		assert.deepEqual(q.uncertainReports(), []);
		assert.throws(() => q.sent(fresh.id, 1));
		q.dispatchFailed(fresh.id, 1, "confirmed unsent");
		assert.equal(q.deliveryPending(), false);
	});

	test("active reports use the dispatch timestamp of the current round across waits and recovery", (t) => {
		let now = 100;
		t.mock.method(Date, "now", () => now++);
		const q = memory(t);
		const a = q.create(input("a"));
		q.claim();
		const sent = q.sent(a.id, 1, "sub");
		q.report(report(sent));
		const next = q.resume(resume(sent));
		q.claim();
		const since = q.events(a.id).at(-1).createdAt;
		assert.ok(since > sent.updatedAt);
		assert.equal(q.recover(), 1);
		assert.deepEqual(q.uncertainReports(), [{ task: q.get(a.id), since }]);
		assert.throws(() => q.sent(a.id, next.round, null));
		const running = q.sent(a.id, next.round);
		const waiting = q.report(report(running, "waiting_answer"));
		const b = q.create(input("b", { target: "bot" }));
		q.claim();
		const bSince = q.events(b.id).at(-1).createdAt;
		const other = q.report(report(q.sent(b.id, 1), "waiting_approval"));
		assert.deepEqual(
			q.awaitingReports().sort((x, y) => x.since - y.since),
			[
				{ task: waiting, since },
				{ task: other, since: bSince },
			],
		);
		q.stop(a.id, 2, "stopped");
		q.decide({ id: b.id, round: 1, approve: false, note: "declined", person: "owner" });
		assert.deepEqual(q.awaitingReports(), []);
	});

	test("per-conversation cursors are durable, monotone and restricted to safe integers", (t) => {
		const storage = file(t);
		const q = new Queue(storage.db);
		assert.equal(q.cursor("a"), undefined);
		q.advance("a", 0);
		assert.equal(q.cursor("a"), 0);
		q.advance("a", 5);
		q.advance("a", 3);
		q.advance("b", Number.MAX_SAFE_INTEGER);
		for (const value of [-1, 1.5, NaN, Infinity, Number.MAX_SAFE_INTEGER + 1, null, "8", 8n]) {
			assert.throws(() => q.advance("a", value));
		}
		assert.throws(() => q.advance("", 1));
		assert.throws(() => q.advance("bad\0id", 1));
		const reopened = new Queue(storage.reopen());
		assert.equal(reopened.cursor("a"), 5);
		assert.equal(reopened.cursor("b"), Number.MAX_SAFE_INTEGER);
		assert.equal(reopened.cursor("c"), undefined);
		assert.equal(reopened.list().length, 0);
	});

	test("pending summary uses latest event order, skips closed tasks and bounds titles", (t) => {
		t.mock.method(Date, "now", () => 100);
		const q = memory(t);
		assert.deepEqual(q.pendingSummary(), { pending: 0, queued: 0, recent: [] });
		const a = q.create(input("a", { title: "文".repeat(90), target: "bot" }));
		const b = q.create(input("b", { target: "bot" }));
		q.claim();
		q.sent(a.id, 1);
		q.claim();
		q.sent(b.id, 1);
		q.report(report(b));
		q.review(review(b));
		const queued = Array.from({ length: 10 }, (_, i) => q.create(input(String(i))));
		q.cancel(queued[9].id, 1, "cancelled");
		q.report(report(a));
		const result = q.pendingSummary();
		assert.equal(result.pending, 10);
		assert.equal(result.queued, 9);
		assert.equal(result.recent.length, 8);
		assert.deepEqual(result.recent[0], { id: a.id, round: 1, status: "reported", title: "文".repeat(80) });
		assert.deepEqual(
			result.recent.slice(1).map((row) => row.id),
			queued
				.slice(2, 9)
				.reverse()
				.map((row) => row.id),
		);
		q.resume(resume(a));
		assert.equal(q.pendingSummary().recent[0].round, 2);
	});

	test("version 1 rows are upgraded in place and their dispatch and change history survives", (t) => {
		const { db } = file(t);
		const q = new Queue(db);
		const a = q.create(input("a", { target: "bot" }));
		q.claim();
		q.sent(a.id, 1);
		q.create(input("b"));
		q.report(report(a, "waiting_answer"));
		const before = q.list();
		const events = q.events(a.id);
		db.exec(`DROP INDEX bunny_pending_order; DROP INDEX bunny_dispatch_history;
			DROP TABLE bunny_queue_cursors; ALTER TABLE bunny_assignments DROP COLUMN last_seq;
			UPDATE bunny_queue_version SET version = 1`);
		const upgraded = new Queue(db);
		assert.deepEqual(upgraded.list(), before);
		assert.deepEqual(upgraded.events(a.id), events);
		assert.deepEqual(upgraded.awaitingReports(), [{ task: before[0], since: events[1].createdAt }]);
		assert.equal(upgraded.pendingSummary().recent[0].id, a.id);
		assert.equal(upgraded.cursor("main"), undefined);
		assert.deepEqual(new Queue(db).list(), before);
		db.exec("UPDATE bunny_queue_version SET version = 3");
		assert.throws(() => new Queue(db));
		assert.equal(db.prepare("SELECT version FROM bunny_queue_version").get().version, 3);
	});

	test("a reported verifier can close independently when its subject closes in the same round", (t) => {
		const q = memory(t);
		const a = q.create(input("a", { target: "bot" }));
		q.claim();
		q.sent(a.id, 1);
		q.report(report(a));
		const verifier = q.create(input("v", { reviewOf: a.id }));
		q.claim();
		q.report(report(q.sent(verifier.id, 1, "sub")));
		q.review(review(a));
		assert.throws(() => q.resume(resume(verifier)));
		assert.throws(() => q.review({ ...review(verifier), note: "" }));
		assert.equal(q.review(review(verifier)).status, "completed");
		assert.equal(q.pendingSummary().pending, 0);
	});

	test("malformed inputs leave state, history, and request keys intact", (t) => {
		const q = memory(t);
		const a = q.create(input("a"));
		q.claim();
		const before = q.events(a.id);
		for (const invalid of [null, "", "  ", "\0", "\ud800"]) {
			assert.throws(() => q.sent(a.id, 1, "sub", invalid));
			assert.throws(() => q.uncertain(a.id, 1, invalid));
			assert.throws(() => q.dispatchFailed(a.id, 1, invalid));
		}
		assert.throws(() => q.create(input("b", { role: null })));
		assert.throws(() => q.create(input("b", { doneWhen: Array(1) })));
		assert.deepEqual(q.events(a.id), before);
		assert.equal(q.get(a.id).status, "dispatching");
		assert.equal(q.create(input("b")).status, "queued");
		const running = q.sent(a.id, 1, "sub");
		assert.throws(() => q.report({ ...report(running), text: null }));
		assert.throws(() => q.stop(a.id, 1, null));
		assert.throws(() => q.cancel(a.id, 1, ""));
		assert.deepEqual(q.get(a.id), running);
		q.report(report(running));
	});

	test("two Node workers share an idempotency key and atomically claim different jobs", async (t) => {
		const { path, db } = file(t);
		const q = new Queue(db, 2);
		const first = q.create(input("first"));
		const ready = new Int32Array(new SharedArrayBuffer(4));
		const results = await Promise.all(
			[1, 2].map(
				() =>
					new Promise((resolve, reject) => {
						const worker = new Worker(new URL(import.meta.url), { workerData: { path, ready } });
						worker.once("message", resolve);
						worker.once("error", reject);
					}),
			),
		);
		assert.equal(results[0].id, results[1].id);
		assert.deepEqual(new Set(results.map((result) => result.claimed)), new Set([first.id, results[0].id]));
		assert.equal(q.list().length, 2);
		assert.equal(q.events(results[0].id).length, 2);
	});
}

import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import test from "node:test";
import { progress, step } from "./flow.mjs";
import { Journal, repoName } from "./journal.mjs";
import { confirmFeedback, deliver } from "./ship.mjs";

const base = "a".repeat(40);
const head = "b".repeat(40);
const other = "c".repeat(40);
const web = `https://github.com/${repoName}`;
const connection = (...nodes) => ({ nodes, pageInfo: { hasNextPage: false } });
const change = (oid = head) => ({ id: "R1", state: "CHANGES_REQUESTED", commit: { oid }, body: "外部审查意见" });
const thread = () => ({
	isResolved: false,
	isOutdated: false,
	comments: connection({
		id: "C1",
		state: "SUBMITTED",
		path: "docs/event.md",
		body: "外部行内意见",
		commit: { oid: head },
		originalCommit: { oid: head },
		pullRequestReview: { state: "COMMENTED" },
	}),
});

// Only simulate Git, GitHub, the audit model and the coordinator port. Exercise
// the live delivery query, Journal history and the monitor's actual progress path.
function fixture(t, round = 1) {
	const db = new Journal(":memory:");
	t.after(() => db.close());
	const branch = `bunny/${randomUUID()}`;
	const job = db.save({
		phase: "shipping",
		request: randomUUID(),
		task: randomUUID(),
		worker: randomUUID(),
		session: randomUUID(),
		issue: 7,
		pr: 8,
		branch,
		base,
		head,
		round,
		attempt: 1,
		approved: head,
		review: { head, reviewer: "initial", decision: "pass" },
		tests: { head, checks: ["test"] },
	});
	const issue = { url: `${web}/issues/7`, state: "OPEN" };
	const pr = {
		number: 8,
		url: `${web}/pull/8`,
		title: "交付",
		body: "Closes #7",
		state: "OPEN",
		isDraft: false,
		headRepository: { nameWithOwner: repoName },
		headRefName: branch,
		headRefOid: head,
		baseRefName: "main",
		baseRefOid: base,
		closingIssuesReferences: connection({ url: issue.url }),
		reviewDecision: "CHANGES_REQUESTED",
		latestOpinionatedReviews: connection(change()),
		reviews: connection(),
		reviewThreads: connection(),
		commits: connection({ commit: { oid: head, statusCheckRollup: { state: "PENDING" } } }),
	};
	const repository = {
		nameWithOwner: repoName,
		issue,
		defaultBranchRef: { name: "main", target: { oid: base } },
		ref: { target: { oid: head } },
		pullRequests: connection(pr),
	};
	const remote = {
		git: t.mock.fn(
			([cmd]) =>
				({
					"symbolic-ref": `refs/heads/${branch}`,
					"rev-parse": head,
					"merge-base": base,
					status: "",
					"ls-files": "H docs/event.md\0",
				})[cmd],
		),
		gh: t.mock.fn((args) => {
			assert.equal(args[3], "graphql");
			assert.match(args[5], /originalCommit/);
			return JSON.stringify({ data: { repository } });
		}),
		auditFeedback: t.mock.fn(({ id }) => ({
			head,
			reviewer: `pr-${id}`,
			decision: "revise",
			note: "新增行 2，边界条件有遗漏。",
		})),
	};
	const bound = (j) => ({ ...j, reviewed: j.review.head, tested: j.tests.head, title: "交付" });
	const sent = [];
	const ops = {
		ship: (j) => deliver(bound(j), remote),
		failure: () => "未确认",
		async revise(j, unchanged) {
			if (!(await confirmFeedback(bound(j), remote))) return false;
			unchanged();
			sent.push(j);
		},
	};
	const run = async () => {
		await progress(db, ops);
		return db.job(7);
	};
	t.after(() => {
		for (const call of remote.gh.mock.calls) assert.equal(call.arguments[0][3], "graphql");
		assert.ok(!remote.git.mock.calls.some((c) => c.arguments[0][0] === "push"));
	});
	return { db, job, run, ops, remote, pr, repository, sent };
}

test("a current change request returns one safe summary to the original task and invalidates all approvals", async (t) => {
	const { db, job, run, remote, pr, sent } = fixture(t);
	pr.reviewThreads = connection(thread());
	pr.reviews = connection({ ...change(), id: "R2", state: "COMMENTED", body: "外部补充" });
	const pending = await run();
	assert.equal(pending.phase, "revise");
	assert.equal(pending.feedback.count, 3);
	assert.match(pending.reason, /PR #8 第 1 轮 .*边界条件/);
	assert.doesNotMatch(JSON.stringify(pending), /外部/);
	assert.match(remote.auditFeedback.mock.calls[0].arguments[0].material, /外部行内意见/);
	const next = await run();
	assert.deepEqual(sent, [pending]);
	assert.equal(next.phase, "working");
	assert.equal(next.round, 2);
	assert.equal(next.rejected, head);
	for (const key of ["request", "task", "worker", "session", "pr", "branch"]) assert.equal(next[key], job[key]);
	for (const key of ["head", "review", "tests", "approved", "feedback"]) assert.equal(next[key], undefined);
	assert.equal(remote.auditFeedback.mock.callCount(), 1);
	assert.deepEqual(db.pending(), []);
	assert.deepEqual(JSON.parse(db.db.prepare("SELECT value FROM history WHERE phase='revise'").get().value), pending);
});

test("a fresh inline or COMMENTED review can independently require rework without a GitHub veto", async (t) => {
	for (const inline of [true, false]) {
		const { pr, run, sent } = fixture(t, 2);
		pr.reviewDecision = null;
		pr.latestOpinionatedReviews = connection();
		if (inline) pr.reviewThreads = connection(thread());
		else pr.reviews = connection({ ...change(), state: "COMMENTED" });
		assert.equal((await run()).phase, "revise");
		assert.equal((await run()).round, 3);
		assert.equal(sent.length, 1);
	}
});

test("stale, dismissed, resolved and remapped comments stay out of the audit and never spend a round", async (t) => {
	const { pr, run, remote, sent } = fixture(t);
	pr.latestOpinionatedReviews = connection(change(other), { ...change(), state: "DISMISSED" });
	pr.reviews = connection({ ...change(other), state: "COMMENTED" });
	const old = thread();
	old.comments.nodes[0].originalCommit.oid = other;
	pr.reviewThreads = connection(old, { ...thread(), isResolved: true }, { ...thread(), isOutdated: true });
	const stopped = await run();
	assert.equal(stopped.feedback.count, 0);
	assert.equal(stopped.phase, "blocked");
	assert.doesNotMatch(remote.auditFeedback.mock.calls[0].arguments[0].material, /外部/);
	await run();
	assert.deepEqual(sent, []);
});

test("a pass is reused on identical polls, cannot overrule GitHub and expires on an edit", async (t) => {
	const { pr, run, remote, sent } = fixture(t);
	remote.auditFeedback.mock.mockImplementationOnce(({ id }) => ({
		head,
		reviewer: `pr-${id}`,
		decision: "pass",
		note: "未确认",
	}));
	const first = await run();
	assert.equal(first.phase, "shipping");
	assert.match((await run()).reason, /审查要求修改/);
	await run();
	assert.equal(remote.auditFeedback.mock.callCount(), 1);
	pr.latestOpinionatedReviews.nodes[0].body += "编辑";
	const updated = await run();
	assert.notEqual(updated.feedback.id, first.feedback.id);
	assert.equal(updated.phase, "revise");
	assert.equal(remote.auditFeedback.mock.callCount(), 2);
	assert.deepEqual(sent, []);
});

test("dismissal, an edit, merge or a different head between audit and delivery cancels pending feedback", async (t) => {
	for (const mutate of [
		(pr) => {
			pr.latestOpinionatedReviews.nodes[0].state = "DISMISSED";
		},
		(pr) => {
			pr.latestOpinionatedReviews.nodes[0].body = "已编辑";
		},
		(pr) => {
			pr.state = "MERGED";
			pr.mergeCommit = { oid: other };
		},
		(pr, r) => {
			r.ref.target.oid = pr.headRefOid = other;
		},
	]) {
		const { run, pr, repository, sent } = fixture(t);
		assert.equal((await run()).phase, "revise");
		mutate(pr, repository);
		const next = await run();
		assert.equal(next.phase, "shipping");
		assert.equal(next.round, 1);
		assert.deepEqual(sent, []);
	}
});

test("third round, incomplete evidence, closed or foreign PRs cannot dispatch", async (t) => {
	const last = fixture(t, 3);
	assert.match((await last.run()).reason, /三轮/);
	assert.equal((await last.run()).phase, "blocked");
	assert.deepEqual(last.sent, []);
	for (const patch of [
		{ number: 9 },
		{ state: "CLOSED" },
		{ headRepository: { nameWithOwner: "fork/RoamBlocks" } },
		{ headRefName: "main" },
		{ closingIssuesReferences: connection() },
		{ reviews: { pageInfo: { hasNextPage: true }, nodes: [] } },
	]) {
		const { run, remote, pr, sent } = fixture(t);
		Object.assign(pr, patch);
		assert.equal((await run()).phase, "blocked");
		assert.equal(remote.auditFeedback.mock.callCount(), 0);
		assert.deepEqual(sent, []);
	}
});

test("a mismatched receipt cannot return work, and unassociated listener events stay available locally", async (t) => {
	const { db, ops, run, sent } = fixture(t);
	const pending = await run();
	for (const key of [
		"task",
		"request",
		"pr",
		"issue",
		"worker",
		"session",
		"branch",
		"base",
		"head",
		"round",
		"reviewer",
		"id",
	]) {
		await assert.rejects(step(db, { ...pending, feedback: { ...pending.feedback, [key]: "other" } }, ops));
	}
	db.save({ ...pending, phase: "done" });
	const events = ["pr", "comment", "review"].map((kind) => ({
		kind,
		id: randomUUID(),
		number: 19,
		data: { body: "要求修改" },
	}));
	const batch = db.store(events);
	await run();
	assert.deepEqual(
		db.inbox(batch).map((entry) => entry.event),
		events,
	);
	assert.equal(db.jobs().length, 1);
	assert.deepEqual(sent, []);
});

test("replacement during review or confirmation wins over the late result", async (t) => {
	for (const phase of ["shipping", "revise"]) {
		const { db, job, ops, run, sent } = fixture(t);
		const replacement = { ...job, request: randomUUID(), worker: randomUUID(), phase: "working" };
		if (phase === "revise") {
			await run();
			const confirm = ops.revise;
			ops.revise = async (...args) => {
				db.save(replacement);
				return confirm(...args);
			};
		} else {
			const ship = ops.ship;
			ops.ship = async (j) => {
				db.save(replacement);
				return ship(j);
			};
		}
		assert.deepEqual(await run(), replacement);
		assert.deepEqual(sent, []);
	}
});

test("resuming interrupted feedback preserves its evidence, original request and revision summary", async (t) => {
	const { db, ops, run, sent } = fixture(t);
	const pending = await run();
	const confirm = ops.revise;
	ops.revise = async () => {
		throw Error("connection interrupted");
	};
	await run();
	await run();
	assert.equal((await run()).phase, "blocked");
	const [batch] = db.pending();
	db.sent(batch);
	db.decide(batch, db.inbox(batch)[0].key, { action: "resume", round: 1, note: "已核对" });
	ops.revise = confirm;
	assert.equal((await run()).round, 2);
	assert.equal(sent.length, 1);
	assert.equal(sent[0].request, pending.request);
	assert.equal(sent[0].reason, pending.reason);
	assert.deepEqual(sent[0].feedback, pending.feedback);
});

test("an unregistered PR is never adopted by branch alone, but a lost POST can recover its exact receipt", async (t) => {
	const unknown = fixture(t);
	unknown.db.save({ ...unknown.job, pr: undefined });
	assert.equal((await unknown.run()).phase, "blocked");
	assert.equal(unknown.remote.auditFeedback.mock.callCount(), 0);
	const { db, run, job, pr, repository, remote, ops } = fixture(t);
	db.save({ ...job, pr: undefined });
	repository.pullRequests = connection();
	const guard = t.mock.fn();
	let attempts = 0;
	ops.ship = (j) =>
		deliver(
			{ ...j, reviewed: head, tested: head, title: "交付" },
			{
				...remote,
				guard,
				gh(args) {
					if (args[3] === "graphql") return remote.gh(args);
					assert.equal(args[3], `repos/${repoName}/pulls`);
					assert.ok(args.includes("POST"));
					attempts++;
					pr.body = args.find((arg) => arg.startsWith("body=")).slice(5);
					repository.pullRequests = connection(pr);
					throw Error("lost response");
				},
			},
		);
	assert.equal((await run()).opening, head);
	assert.equal(attempts, 0);
	assert.equal((await run()).pr, undefined);
	assert.equal((await run()).pr, 8);
	assert.equal(attempts, 1);
	assert.equal(guard.mock.callCount(), 1);
	assert.equal(remote.auditFeedback.mock.callCount(), 0);
});

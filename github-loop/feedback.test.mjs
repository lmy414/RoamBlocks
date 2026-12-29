import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import test from "node:test";
import { progress, recheckBlocked, step } from "./flow.mjs";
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
		...(round > 1 ? { pushedHead: head } : {}),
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
	const bound = (j) => ({ ...j, reviewed: j.review?.head, tested: j.tests?.head, title: "交付" });
	const sent = [];
	const ops = {
		ship: (j) => deliver(bound(j), remote),
		confirmPushedHead: (j) => confirmFeedback(j, remote),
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
	return { db, job, run, ops, remote, pr, repository, sent, bound };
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

// Same live Journal and gates, with the required workflow suites and merge receipt.
function checked(t) {
	const f = fixture(t);
	const { job, pr, repository, remote, bound, ops, sent } = f;
	const checks = pr.commits.nodes[0].commit.statusCheckRollup;
	Object.assign(pr, {
		createdAt: "2026-12-01T00:00:00Z",
		reviewDecision: null,
		latestOpinionatedReviews: connection(),
		mergeable: "MERGEABLE",
		mergeStateStatus: "CLEAN",
	});
	const workflows = ["ci", "issue-link"].map((name) => ({
		name: name === "ci" ? "CI" : "PR policy",
		path: `.github/workflows/${name}.yml`,
		status: "completed",
		conclusion: "success",
		event: "pull_request",
		run_number: 1,
		head_sha: head,
		head_branch: job.branch,
		head_repository: { full_name: repoName },
		created_at: pr.createdAt,
		pull_requests: [{ number: pr.number }],
		check_suite_node_id: name,
	}));
	checks.state = "SUCCESS";
	checks.contexts = connection(
		...["门禁：密钥与禁入路径", "插件：类型、格式、测试", "issue-link"].map((name) => ({
			__typename: "CheckRun",
			name,
			status: "COMPLETED",
			conclusion: "SUCCESS",
			checkSuite: { id: name === "issue-link" ? name : "ci", app: { slug: "github-actions" } },
		})),
	);
	remote.auditFeedback.mock.mockImplementation(({ id }) => ({
		head,
		reviewer: `pr-${id}`,
		decision: "pass",
		note: "核对通过",
	}));
	function merge() {
		pr.state = "MERGED";
		pr.mergeCommit = { oid: other };
		repository.issue.state = "CLOSED";
		repository.ref = null;
		repository.defaultBranchRef.target.oid = other;
	}
	const mock = {
		auditFeedback: remote.auditFeedback,
		git: t.mock.fn((args) => {
			if (args[0] === "fetch") return "";
			if (args[0] === "show") return `${base} ${head}`;
			if (args[0] === "merge-base" && args[1] === other) return other;
			return remote.git(args);
		}),
		gh: t.mock.fn((args) => {
			if (args[3] === "graphql") {
				f.beforeRead?.();
				return remote.gh(args);
			}
			if (args[3] === `repos/${repoName}/actions/runs?event=pull_request&head_sha=${head}&per_page=100`)
				return JSON.stringify({ total_count: workflows.length, workflow_runs: workflows });
			assert.equal(args[3], `repos/${repoName}/pulls/8/merge`);
			assert.ok(args.includes("PUT") && args.includes(`sha=${head}`));
			merge();
			f.afterPut?.();
			return JSON.stringify({ merged: true, sha: other });
		}),
	};
	ops.ship = (j) => deliver(bound(j), mock);
	ops.revise = async (j, unchanged) => {
		if (!(await confirmFeedback(bound(j), mock))) return false;
		unchanged();
		sent.push(j);
	};
	return Object.assign(f, { checks, workflows, merge, mock });
}

test("all automatic merge paths require the registered PR and a matching independent pass", async (t) => {
	for (const mode of [
		"unknown",
		"missing",
		"wrong worker",
		"wrong decision",
		"changed",
		"between reads",
		"after PUT",
		"recovered",
		"normal",
	]) {
		const f = checked(t);
		const { db, run, pr, merge, mock } = f;
		const pass = await run();
		assert.equal(pass.feedback.decision, "pass");
		if (mode === "between reads") {
			let count = 0;
			f.beforeRead = () => {
				if (++count === 2) {
					merge();
					pr.reviews.nodes.push({ ...change(), state: "COMMENTED" });
				}
			};
		} else if (mode === "after PUT")
			f.afterPut = () => {
				pr.title += "编辑";
			};
		else if (mode !== "normal") {
			merge();
			if (mode === "unknown") db.save({ ...pass, pr: undefined });
			if (mode === "missing") db.save({ ...pass, feedback: undefined });
			if (mode === "wrong worker") db.save({ ...pass, feedback: { ...pass.feedback, worker: randomUUID() } });
			if (mode === "wrong decision") db.save({ ...pass, feedback: { ...pass.feedback, decision: "hold" } });
			if (mode === "changed") pr.body += "\n编辑";
		}
		const success = ["recovered", "normal"].includes(mode);
		assert.equal((await run()).phase, success ? "merged" : "blocked", mode);
		assert.equal(
			mock.git.mock.calls.some((c) => c.arguments[0][0] === "fetch"),
			success,
			mode,
		);
		assert.equal(
			mock.gh.mock.calls.filter((c) => c.arguments[0].includes("PUT")).length,
			Number(["normal", "after PUT"].includes(mode)),
		);
		assert.equal(mock.auditFeedback.mock.callCount(), 1);
	}
});

test("an extra closing Issue or missing page proof blocks open and merged automatic PRs", async (t) => {
	for (const merged of [true, false]) {
		for (const change of [
			(links) => links.nodes.push({ url: `${web}/issues/9` }),
			(links) => {
				links.pageInfo.hasNextPage = true;
			},
			(links) => {
				delete links.pageInfo;
			},
		]) {
			const f = checked(t);
			await f.run();
			if (merged) f.merge();
			change(f.pr.closingIssuesReferences);
			assert.equal((await f.run()).phase, "blocked");
			assert.ok(f.mock.gh.mock.calls.every((c) => c.arguments[0][3] === "graphql"));
		}
	}
});

function decide(db, action, round) {
	const [batch] = db.pending();
	const [{ key, event }] = db.inbox(batch);
	db.sent(batch);
	db.decide(batch, key, { action, round, note: "人工复核" });
	return event;
}

test("later local and manual retries verify the pushed head even without a candidate or shipping approval", async (t) => {
	for (const stage of ["audit", "working", "candidate"]) {
		for (const state of ["open", "merged", "closed", "foreign", "moved"]) {
			const { db, ops, run, sent, repository, pr } = fixture(t);
			await run();
			const second = await run();
			assert.equal(second.pushedHead, head);
			assert.equal(second.round, 2);
			ops.current = (j) => ({ id: j.task, worker: j.worker, round: j.round, state: "blocked" });
			ops.audit = () => ({ head: other, reviewer: "independent", decision: "revise", note: "补证" });
			ops.test = () => ({ head: other, checks: ["ok"] });
			if (stage !== "working") db.save({ ...second, phase: "audit", head: other });
			if (stage === "candidate") {
				ops.audit = () => ({ head: other, reviewer: "independent", decision: "pass" });
				await run();
				assert.equal((await run()).phase, "candidate");
				decide(db, "revise", 2);
			} else assert.equal((await run()).phase, "revise");
			if (state === "merged") {
				pr.state = "MERGED";
				pr.mergeCommit = { oid: other };
			}
			if (state === "closed") pr.state = "CLOSED";
			if (state === "foreign") pr.headRepository.nameWithOwner = "fork/RoamBlocks";
			if (state === "moved") repository.ref.target.oid = pr.headRefOid = pr.commits.nodes[0].commit.oid = other;
			let next = await run();
			for (let i = 0; i < 2 && next.phase === "revise"; i++) next = await run();
			assert.equal(next.phase, state === "open" ? "working" : "blocked", `${stage} ${state}`);
			assert.equal(next.round, state === "open" ? 3 : 2);
			assert.equal(sent.length, state === "open" ? 2 : 1);
		}
	}
});

test("a blocked manual retry gets its own second blocked notice on the same round and SHA", async (t) => {
	const { db, run, pr, sent } = fixture(t);
	pr.latestOpinionatedReviews = connection(change(other));
	assert.equal((await run()).phase, "blocked");
	const first = decide(db, "revise", 1);
	pr.state = "CLOSED";
	await run();
	await run();
	const blocked = await run();
	assert.equal(blocked.phase, "blocked");
	assert.equal(blocked.attempt, 2);
	const second = db.inbox(db.pending()[0])[0].event;
	assert.equal(second.kind, "blocked");
	assert.equal(second.sha, first.sha);
	assert.notEqual(second.id, first.id);
	assert.deepEqual(sent, []);
});

test("CI retries recheck the latest runs and consume no round on success or a rerun", async (t) => {
	for (const source of ["checks", "workflow"]) {
		for (const status of ["success", "pending", "newer", "failure"]) {
			const { run, checks, workflows, sent, mock } = checked(t);
			await run();
			if (source === "checks") checks.state = "FAILURE";
			workflows[0].conclusion = "failure";
			const pending = await run();
			assert.equal(pending.phase, "revise");
			assert.equal(pending.ciFailure, source);
			if (status === "success") {
				checks.state = "SUCCESS";
				workflows[0].conclusion = "success";
			}
			if (status === "pending") {
				checks.state = "PENDING";
				workflows[0].status = "in_progress";
			}
			if (status === "newer") workflows.push({ ...workflows[0], run_number: 2, status: "queued", conclusion: null });
			const next = await run();
			assert.equal(next.phase, status === "failure" ? "working" : "shipping");
			assert.equal(next.round, status === "failure" ? 2 : 1);
			assert.equal(sent.length, Number(status === "failure"));
			assert.equal(next.ciFailure, undefined);
			assert.ok(mock.gh.mock.calls.every((c) => !c.arguments[0].includes("PUT")));
		}
	}
});

test("a merge or rerun during the final Actions query cancels the CI revision", async (t) => {
	for (const mode of ["merge", "rerun", "latest attempt"]) {
		const f = checked(t);
		await f.run();
		f.checks.state = "FAILURE";
		f.workflows[0].conclusion = "failure";
		assert.equal((await f.run()).phase, "revise");
		let reads = 0;
		f.beforeRead = () => {
			if (++reads !== 2) return;
			if (mode === "merge") f.merge();
			if (mode === "rerun") f.checks.state = "PENDING";
		};
		if (mode === "latest attempt")
			f.workflows.push({ ...f.workflows[0], run_attempt: 2, status: "queued", conclusion: null });
		const next = await f.run();
		assert.equal(next.phase, "shipping");
		assert.equal(next.round, 1);
		assert.deepEqual(f.sent, []);
	}
});

test("a new approved head only advances the recorded PR tip and replaces the pushed receipt", async (t) => {
	for (const expected of [head, base, undefined]) {
		const { db, job, remote, run, ops, bound } = fixture(t);
		db.save({
			...job,
			round: 2,
			pushedHead: expected,
			head: other,
			approved: other,
			review: { ...job.review, head: other },
			tests: { head: other },
		});
		const pushed = [];
		const guard = t.mock.fn();
		ops.ship = (j) =>
			deliver(bound(j), {
				...remote,
				guard,
				git(args) {
					if (args[0] === "rev-parse") return other;
					if (args[0] === "merge-base" && args[1] === head) return head;
					if (args[0] === "push") return pushed.push(args.at(-1));
					return remote.git(args);
				},
			});
		const result = await run();
		assert.equal(result.phase, expected === head ? "shipping" : "blocked");
		assert.equal(result.pushedHead, expected === head ? other : expected);
		assert.equal(guard.mock.callCount(), Number(expected === head));
		assert.deepEqual(pushed, expected === head ? [`${other}:refs/heads/${job.branch}`] : []);
	}
});

test("extra terminal checks with both required workflows green block once without a revision", async (t) => {
	for (const conclusion of ["FAILURE", "CANCELLED", "SKIPPED"]) {
		const f = checked(t);
		await f.run();
		f.checks.contexts.nodes.push({ __typename: "CheckRun", status: "COMPLETED", name: "extra", conclusion });
		if (conclusion === "FAILURE") f.checks.state = "FAILURE";
		const blocked = await f.run();
		assert.equal(blocked.phase, "blocked");
		assert.equal(blocked.previous, "shipping");
		assert.match(blocked.reason, /额外检查.*重跑.*恢复/);
		assert.deepEqual(await f.run(), blocked);
		assert.equal(f.db.pending().length, 1);
		assert.equal(f.db.inbox(f.db.pending()[0])[0].event.data.reason, blocked.reason);
		assert.deepEqual(f.sent, []);
		assert.equal(f.db.db.prepare("SELECT count(*) AS n FROM history WHERE phase='revise'").get().n, 0);
	}
});

test("a rerun or recovery during rollup reconciliation waits without spending a round", async (t) => {
	for (const mode of ["queued", "recovered", "pending"]) {
		const f = checked(t);
		await f.run();
		f.checks.state = "FAILURE";
		if (mode === "queued") f.workflows[1].status = "queued";
		let reads = 0;
		f.beforeRead = () => {
			if (++reads === 2) f.checks.state = mode === "recovered" ? "SUCCESS" : "PENDING";
		};
		const next = await f.run();
		assert.equal(next.phase, "shipping");
		assert.equal(next.round, 1);
		assert.deepEqual(f.sent, []);
		assert.deepEqual(f.db.pending(), []);
	}
});

const pushed = "已推送任务分支，等待 GitHub 同步";
function legacyFailure(t, patch = {}, receipt = {}, round = 1) {
	const f = checked(t);
	const shipping = { ...f.job, round, session: undefined, phase: "shipping" };
	f.db.save({ ...shipping, reason: pushed, ...receipt });
	f.db.save({ ...shipping, reason: "等待当前提交的检查" });
	// 0.3.11 kept the local approvals, without a PR audit or CI failure marker.
	f.db.save({ ...shipping, phase: "revise", reason: "PR 门禁失败 · GitHub 检查失败", ...patch });
	f.ops.current = (j) => ({
		id: j.task,
		worker: j.worker,
		round: j.round,
		state: "review",
		delivery: { head, branch: j.branch, base },
	});
	return f;
}

test("an unaccepted legacy CI revision rechecks the PR and current runs before spending any round", async (t) => {
	for (const mode of ["success", "waiting", "failure", "already restored", "other text"]) {
		const f = legacyFailure(t, mode === "other text" ? { reason: "另一个说明" } : {});
		if (mode === "already restored") f.db.save({ ...f.db.job(7), pushedHead: head });
		if (mode === "waiting") f.workflows[0].status = "in_progress";
		if (mode === "failure") f.workflows[0].conclusion = "failure";
		const recovered = await f.run();
		assert.equal(recovered.phase, "shipping", mode);
		assert.equal(recovered.pushedHead, head);
		assert.equal(recovered.round, 1);
		assert.equal(recovered.feedback, undefined);
		assert.deepEqual(f.sent, []);
		const reviewed = await f.run();
		assert.equal(reviewed.feedback.decision, "pass");
		assert.equal(f.remote.auditFeedback.mock.callCount(), 1);
		const result = await f.run();
		assert.equal(result.round, 1);
		assert.deepEqual(f.sent, []);
		assert.ok(f.mock.gh.mock.calls.some((c) => c.arguments[0][3].includes("/actions/runs?")));
		if (mode === "failure") {
			assert.equal(result.phase, "revise");
			assert.equal(result.ciFailure, "workflow");
			assert.equal((await f.run()).round, 2);
			assert.equal(f.sent.length, 1);
		} else assert.equal(result.phase, mode === "waiting" ? "shipping" : "merged", mode);
	}
});

test("legacy gate recovery holds the round on incomplete, changed or unrelated evidence", async (t) => {
	for (const [patch, receipt] of [
		[{ approved: undefined }],
		[{ review: undefined }],
		[{ tests: undefined }],
		[{ review: { head, decision: "pass", reviewer: "another" } }],
		[{ tests: { head, checks: [] } }],
		[{ head: other }],
		[{}, { task: randomUUID() }],
		[{}, { pr: 9 }],
		[{}, { reason: "等待检查" }],
	]) {
		const f = legacyFailure(t, patch, receipt);
		const result = await f.run();
		assert.equal(result.phase, "blocked");
		assert.equal(result.round, 1);
		assert.deepEqual(await f.run(), result);
		assert.deepEqual(f.sent, []);
		assert.equal(f.remote.auditFeedback.mock.callCount(), 0);
	}
});

test("legacy gate recovery cannot borrow a previous round's push or start round four", async (t) => {
	for (const round of [2, 3]) {
		const f = legacyFailure(t, {}, { round: round === 2 ? 1 : 3 }, round);
		const result = await f.run();
		assert.equal(result.phase, "blocked");
		assert.equal(result.round, round);
		assert.deepEqual(f.sent, []);
	}
});

function legacy(job) {
	return {
		...job,
		round: 2,
		phase: "revise",
		reason: "本机审查未通过",
		head: other,
		rejected: head,
		review: { head: other, decision: "revise" },
		approved: undefined,
		tests: undefined,
	};
}

test("a legacy revision can recover a matching prior push or a push followed by PR registration", async (t) => {
	for (const opening of [false, true]) {
		const f = fixture(t);
		f.db.save({ ...f.job, pr: opening ? undefined : 8, reason: pushed });
		if (opening) f.db.save(f.job);
		const pending = legacy(f.job);
		if (opening) pending.reason = "PR 门禁失败 · GitHub 检查失败";
		f.db.save(pending);
		const recovered = await f.run();
		assert.equal(recovered.pushedHead, head);
		assert.equal(recovered.head, other);
		assert.equal(recovered.phase, "revise");
		assert.equal(f.remote.gh.mock.callCount(), 1);
		assert.deepEqual(f.sent, []);
		assert.equal((await f.run()).phase, "working");
		assert.equal(f.remote.gh.mock.callCount(), 2);
		assert.equal(f.sent.length, 1);
	}
});

test("legacy PR registration survives consecutive unconfirmed reads only within the same push", async (t) => {
	const waiting = "Git 或 GitHub 操作未确认，重试时重新核实";
	for (const key of [
		"one",
		"many",
		"pr",
		"round",
		"head",
		"request",
		"task",
		"worker",
		"session",
		"branch",
		"base",
		"reason",
		"remote",
	]) {
		const f = fixture(t);
		const push = { ...f.job, pr: undefined, reason: pushed };
		const wait = { ...push, reason: waiting };
		const middle = structuredClone(wait);
		if (key === "pr") middle.pr = 9;
		else if (key === "round") middle.round = 2;
		else if (key === "head") middle.head = middle.approved = middle.review.head = middle.tests.head = other;
		else if (key === "remote") f.pr.headRefOid = f.repository.ref.target.oid = f.pr.commits.nodes[0].commit.oid = other;
		else if (key !== "one" && key !== "many") middle[key] = randomUUID();
		f.db.save(push);
		if (key !== "one") f.db.save(wait);
		f.db.save(middle);
		if (key !== "one") f.db.save(wait);
		f.db.save(f.job);
		f.db.save(legacy(f.job));
		const result = await f.run();
		const valid = key === "one" || key === "many";
		assert.equal(result.phase, valid ? "revise" : "blocked", key);
		assert.equal(result.pushedHead, valid ? head : undefined, key);
		assert.equal(f.remote.gh.mock.callCount(), Number(valid || key === "remote"), key);
		assert.deepEqual(f.sent, []);
		if (valid) {
			assert.equal((await f.run()).phase, "working");
			assert.equal(f.sent.length, 1);
		}
	}
});

test("legacy receipt recovery refuses missing, mismatched or merely approved local history and a moved remote", async (t) => {
	for (const key of ["request", "task", "worker", "pr", "branch", "base", "approved", "reason", "remote"]) {
		const f = fixture(t);
		const proof = { ...f.job, reason: pushed };
		if (key === "remote") f.pr.headRefOid = f.repository.ref.target.oid = f.pr.commits.nodes[0].commit.oid = other;
		else proof[key] = key === "reason" ? "等待检查" : randomUUID();
		f.db.save(proof);
		f.db.save(legacy(f.job));
		const stopped = await f.run();
		assert.equal(stopped.phase, "blocked", key);
		assert.match(stopped.reason, /历史推送回执.*人工核对.*恢复/);
		assert.equal(stopped.pushedHead, undefined);
		assert.deepEqual(await f.run(), stopped);
		assert.deepEqual(f.sent, []);
		assert.equal(f.db.pending().length, 1);
	}
});

test("rechecking a settled hold only reissues its current blocked notice, once and atomically", async (t) => {
	const f = fixture(t, 3);
	assert.equal(recheckBlocked(f.db, 7), false);
	const blocked = await f.run();
	const [batch] = f.db.pending();
	assert.equal(recheckBlocked(f.db, 7), false);
	const original = decide(f.db, "hold", 3);
	assert.equal(recheckBlocked(f.db, 7), false);
	await f.run();
	const [record] = f.db.inbox(batch);
	f.db.save({ ...blocked, task: randomUUID() });
	assert.equal(recheckBlocked(f.db, 7), false);
	f.db.save(blocked);
	f.db.db.exec("CREATE TEMP TRIGGER deny BEFORE INSERT ON inbox BEGIN SELECT RAISE(ABORT,'fail'); END");
	assert.throws(() => recheckBlocked(f.db, 7));
	assert.deepEqual(f.db.job(7), blocked);
	f.db.db.exec("DROP TRIGGER deny");
	assert.equal(recheckBlocked(f.db, 7), true);
	assert.equal(recheckBlocked(f.db, 7), false);
	assert.deepEqual(f.db.job(7), { ...blocked, attempt: blocked.attempt + 1 });
	assert.deepEqual(f.db.inbox(batch), [record]);
	assert.throws(() => f.db.decide(batch, record.key, { action: "resume", round: 3, note: "不允许改写" }));
	assert.equal(f.db.pending().length, 1);
	const [fresh] = f.db.inbox(f.db.pending()[0]);
	assert.equal(fresh.decision, null);
	assert.notEqual(fresh.event.id, original.id);
	assert.deepEqual(fresh.event.data, original.data);
	assert.deepEqual(f.db.commands(), []);
	assert.equal((await f.run()).phase, "blocked");
	assert.deepEqual(f.sent, []);
});

test("a queued start failure can be rechecked after hold, but only a fresh resume retries the same assignment", async (t) => {
	const db = new Journal(":memory:");
	t.after(() => db.close());
	const batch = db.store([
		{ id: "issue:7", kind: "issue", number: 7, data: { state: "open", updated_at: "2026-12-01T00:00:00Z" } },
	]);
	db.sent(batch);
	const [assignment] = db.inbox(batch);
	db.decide(batch, assignment.key, { action: "assign", note: "修正说明", paths: ["docs/event.md"] });
	const worker = randomUUID();
	const task = randomUUID();
	let ready = false;
	const ops = {
		start: t.mock.fn(() => {
			if (!ready) throw Error("start failed");
			return { task, worker, base };
		}),
		failure: () => "派单失败",
	};
	for (const phase of ["queued", "queued", "blocked"]) {
		await progress(db, ops);
		assert.equal(db.job(7).phase, phase);
	}
	const blocked = db.job(7);
	assert.equal(blocked.previous, "queued");
	assert.equal(blocked.errors, 3);
	assert.equal(blocked.task, undefined);
	const [first] = db.pending();
	const original = decide(db, "hold", 1);
	assert.equal(recheckBlocked(db, 7), false);
	await progress(db, ops);
	const [held] = db.inbox(first);
	for (const patch of [
		{ previous: "working" },
		{ request: randomUUID() },
		{ key: held.key },
		{ worker },
		{ head },
		{ pr: 8 },
		{ session: randomUUID() },
		{ branch: "other" },
		{ task: null },
		{ paths: ["docs/other.md"] },
	]) {
		db.save({ ...blocked, ...patch });
		assert.equal(recheckBlocked(db, 7), false, JSON.stringify(patch));
	}
	db.save(blocked);
	assert.equal(recheckBlocked(db, 7), true);
	assert.equal(recheckBlocked(db, 7), false);
	ready = true;
	await progress(db, ops);
	assert.deepEqual(db.job(7), { ...blocked, attempt: blocked.attempt + 1 });
	assert.equal(ops.start.mock.callCount(), 3);
	assert.deepEqual(db.commands(), []);
	assert.equal(db.pending().length, 1);
	const [fresh] = db.pending();
	const [notice] = db.inbox(fresh);
	assert.notEqual(notice.event.id, original.id);
	assert.deepEqual(notice.event.data, original.data);
	assert.equal(notice.decision, null);
	const resume = { action: "resume", round: 1, note: "已核对派单条件" };
	assert.throws(() => db.decide(first, held.key, resume));
	db.sent(fresh);
	assert.throws(() => db.decide(fresh, notice.key, { ...resume, action: "revise" }));
	db.decide(fresh, notice.key, resume);
	await progress(db, ops);
	assert.equal(ops.start.mock.callCount(), 4);
	for (const call of ops.start.mock.calls) assert.equal(call.arguments[0].request, blocked.request);
	assert.equal(db.job(7).phase, "working");
	assert.equal(db.job(7).task, task);
	assert.equal(db.job(7).worker, worker);
	assert.equal(db.job(7).round, 1);
	assert.deepEqual(db.inbox(first), [held]);
	assert.deepEqual(db.pending(), []);
});

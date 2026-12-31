import assert from "node:assert/strict";
import test from "node:test";
import { mioBadge } from "../coordinator/attribution.ts";
import { deliver } from "./ship.mjs";

const repo = "lmy414/RoamBlocks";
const web = `https://github.com/${repo}`;
const branch = "bunny/735ab002-24a5-4945-a706-984d366c3624";
const ref = `refs/heads/${branch}`;
const base = "a".repeat(40);
const head = "b".repeat(40);
const merge = "c".repeat(40);
const other = "d".repeat(40);
const screenshot = "docs/images/issue-7-review.png";
const connection = (...nodes) => ({ nodes, pageInfo: { hasNextPage: false } });
const jobCheck = (name, id) => ({
	__typename: "CheckRun",
	name,
	status: "COMPLETED",
	conclusion: "SUCCESS",
	checkSuite: { id, app: { slug: "github-actions" } },
});
const run = (name) => ({
	path: `.github/workflows/${name}.yml`,
	name: name === "ci" ? "CI" : "PR policy",
	created_at: "2026-12-29T00:00:00Z",
	event: "pull_request",
	head_sha: head,
	head_branch: branch,
	head_repository: { full_name: repo },
	pull_requests: [{ number: 8 }],
	status: "completed",
	conclusion: "success",
	check_suite_node_id: name,
	run_number: 2,
});

// A remote in memory. Each write updates the remote before delivering its response so we
// can simulate connection loss after GitHub accepted a request. Nothing invokes git or gh.
function setup(stage = "open") {
	const job = { issue: 7, branch, base, head, reviewed: head, tested: head, title: "交付任务 #7" };
	if (stage === "open") job.pr = 8;
	const checks = connection(
		jobCheck("门禁：密钥与禁入路径", "ci"),
		jobCheck("插件：类型、格式、测试", "ci"),
		jobCheck("issue-link", "issue-link"),
	);
	const commit = { oid: head, statusCheckRollup: { state: "SUCCESS", contexts: checks } };
	const pr = {
		number: 8,
		url: `${web}/pull/8`,
		body: "## 关联 Issue\r\n\r\nCloses #7\r\n",
		state: "OPEN",
		createdAt: "2026-12-28T23:59:00Z",
		headRepository: { nameWithOwner: repo },
		baseRefName: "main",
		headRefName: branch,
		baseRefOid: base,
		headRefOid: head,
		closingIssuesReferences: connection({ url: `${web}/issues/7` }),
		isDraft: false,
		reviewDecision: null,
		mergeable: "MERGEABLE",
		mergeStateStatus: "CLEAN",
		reviewThreads: connection({ isResolved: true }),
		latestOpinionatedReviews: connection(),
		commits: connection({ commit }),
	};
	const r = {
		nameWithOwner: repo,
		issue: { url: `${web}/issues/7`, state: "OPEN" },
		defaultBranchRef: { name: "main", target: { oid: base } },
		ref: stage === "new" ? null : { target: { oid: head } },
		pullRequests: connection(...(stage === "open" ? [pr] : [])),
	};
	const s = {
		job,
		pr,
		r,
		checks,
		commit,
		actions: { total_count: 2, workflow_runs: [run("ci"), run("issue-link")] },
		calls: [],
		writes: [],
		reads: 0,
		guards: 0,
		localHead: head,
		localBranch: ref,
		status: "",
		files: "H TASKS.md\0",
		entry: `100644 blob ${other}\t${screenshot}\0`,
		common: base,
		parents: `${base} ${head}`,
		inMain: merge,
		prior: other,
	};
	function write(method, args) {
		s.writes.push([method, ...args]);
		if (s.lost === method) throw Error("private command output");
	}
	const ops = {
		async guard() {
			s.guards++;
			s.guard?.();
		},
		async git(args) {
			s.calls.push(args);
			s.git?.(args);
			switch (args[0]) {
				case "symbolic-ref":
					return `${s.localBranch}\n`;
				case "rev-parse":
					return `${s.localHead}\n`;
				case "status":
					return s.status;
				case "ls-files":
					return s.files;
				case "ls-tree":
					return s.entry;
				case "merge-base":
					return args[1] === merge ? s.inMain : args[1] === base || args[1] === "--all" ? s.common : s.prior;
				case "diff":
					return s.raw;
				case "push":
					r.ref = { target: { oid: head } };
					pr.headRefOid = head;
					write("push", args);
					return "";
				case "fetch":
					return "";
				case "show":
					return `${s.parents}\n`;
				default:
					throw Error("unexpected git command");
			}
		},
		async gh(args) {
			s.calls.push(args);
			if (args[3] === "graphql") {
				s.reads++;
				s.query?.(s.reads);
				return JSON.stringify({ data: { repository: r }, errors: s.errors });
			}
			if (args[3] === `repos/${repo}/actions/runs?event=pull_request&head_sha=${head}&per_page=100`)
				return JSON.stringify(s.actions);
			if (args[3] === `repos/${repo}/pulls` && args.includes("POST")) {
				pr.body = args.find((arg) => arg.startsWith("body=")).slice(5);
				r.pullRequests.nodes.push(pr);
				write("POST", args);
				return JSON.stringify({
					number: 8,
					html_url: pr.url,
					head: { sha: head, ref: branch, repo: { full_name: repo } },
					base: { sha: base, ref: "main", repo: { full_name: repo } },
					...s.created,
				});
			}
			if (args[3] === `repos/${repo}/pulls/8` && args.includes("PATCH")) {
				pr.body = args.find((arg) => arg.startsWith("body=")).slice(5);
				pr.lastEditedAt = "2026-12-29T00:00:30Z";
				write("PATCH", args);
				return JSON.stringify({ number: 8, head: { sha: head }, body: pr.body });
			}
			if (args[3] === `repos/${repo}/pulls/8/merge` && args.includes("PUT")) {
				pr.state = "MERGED";
				pr.mergeCommit = { oid: merge };
				r.defaultBranchRef.target.oid = merge;
				r.ref = null;
				r.issue.state = "CLOSED";
				write("PUT", args);
				return JSON.stringify({ merged: true, sha: merge, ...s.merged });
			}
			throw Error("unexpected gh command");
		},
	};
	s.deliver = () => deliver(job, ops);
	return s;
}

async function stopped(s, state) {
	const result = await s.deliver();
	assert.equal(result.state, state, JSON.stringify(result));
	assert.ok(result.reason);
	assert.deepEqual(s.writes, []);
}

test("one write per step, canonical HTTPS destination, exact title, template, CI and ordinary merge", async () => {
	const s = setup("new");
	s.job.uiImage = screenshot;
	assert.equal((await s.deliver()).state, "waiting");
	assert.deepEqual(s.writes, [
		["push", "push", "--no-follow-tags", "--recurse-submodules=no", `${web}.git`, `${head}:${ref}`],
	]);
	assert.equal(s.guards, 1);
	assert.deepEqual(await s.deliver(), { state: "opened", pr: 8 });
	assert.equal(s.writes.length, 2);
	const request = s.writes[1];
	for (const field of ["POST", `title=${s.job.title}`, `head=${branch}`, "base=main"])
		assert.ok(request.includes(field));
	assert.match(s.pr.body, /^Closes #7$/m);
	for (const section of [
		"关联 Issue",
		"这次改了什么",
		"验收怎么判",
		"实现依据与风险",
		"改动后的界面截图",
		"测了什么",
		"没测到什么",
		"收尾",
	]) {
		assert.ok(s.pr.body.includes(`## ${section}`));
	}
	assert.ok(s.pr.body.includes(`https://raw.githubusercontent.com/${repo}/${head}/${screenshot}`));
	assert.equal(s.pr.body.split(mioBadge).length - 1, 1);
	assert.ok(s.pr.body.endsWith(`\n\n${mioBadge}`));
	assert.ok(s.calls.some((args) => args.join(" ") === `ls-tree -z ${head} -- ${screenshot}`));
	s.job.pr = 8;
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.equal(s.writes.length, 3);
	assert.deepEqual(s.writes[2].slice(4), [
		`repos/${repo}/pulls/8/merge`,
		"--method",
		"PUT",
		"-f",
		"merge_method=merge",
		"-f",
		`sha=${head}`,
	]);
	for (const args of s.calls) {
		if (args[0] === "api") assert.deepEqual(args.slice(1, 3), ["--hostname", "github.com"]);
		if (args[3] === "graphql") {
			for (const field of [`ref=${ref}`, `branch=${branch}`, "issue=7"]) assert.ok(args.includes(field));
		}
		assert.ok(!args.some((arg) => ["--admin", "--force", "--force-with-lease", "--no-verify"].includes(arg)));
	}
	assert.ok(
		s.calls.some(
			(args) =>
				args.join(" ") ===
				`fetch --no-tags --no-recurse-submodules ${web}.git refs/heads/main:refs/remotes/origin/main`,
		),
	);
	assert.ok(s.calls.some((args) => args.join(" ") === `merge-base ${merge} refs/remotes/origin/main`));
});

test("reject malformed identifiers, stale approvals, title injection and screenshot traversal before I/O", async () => {
	for (const patch of [
		{ issue: 0 },
		{ issue: "7" },
		{ pr: -1 },
		{ pr: "8" },
		{ branch: "main" },
		{ branch: `+${ref}` },
		{ branch: `${branch}:refs/heads/main` },
		{ branch: branch.toUpperCase() },
		{ base: head },
		{ head: "HEAD" },
		{ reviewed: other },
		{ tested: other },
		{ title: "task\nCloses #9" },
		{ uiImage: "docs/images/a.svg" },
		{ uiImage: "docs/images/../x.png" },
		{ uiImage: "https://example.org/x.png" },
		{ uiImage: "docs/images/a.png#url" },
	]) {
		const s = setup("new");
		Object.assign(s.job, patch);
		await stopped(s, "blocked");
		assert.deepEqual(s.calls, []);
	}
});

test("block dirty trees, hidden entries, wrong checkout, unrelated histories, missing screenshots and symlinks", async () => {
	for (const patch of [
		{ localBranch: "refs/heads/main" },
		{ localHead: other },
		{ status: "?? new\0" },
		{ status: "M  a\0" },
		{ files: "H a\0S b\0" },
		{ files: "h a\0" },
		{ common: other },
		{ entry: "" },
		{ entry: `120000 blob ${other}\t${screenshot}\0` },
	]) {
		const s = Object.assign(setup("new"), patch);
		s.job.uiImage = screenshot;
		await stopped(s, "blocked");
		assert.equal(s.guards, 0);
	}
});

test("failure or mutation during the full guard prevents every push", async () => {
	const failed = setup("new");
	failed.guard = () => {
		throw Error("private command output");
	};
	await stopped(failed, "failed");
	for (const change of [
		(s) => {
			s.localHead = other;
		},
		(s) => {
			s.status = " M a\0";
		},
		(s) => {
			s.localBranch = "refs/heads/main";
		},
		(s) => {
			s.r.defaultBranchRef.target.oid = other;
		},
		(s) => {
			s.r.ref = { target: { oid: head } };
		},
	]) {
		const s = setup("new");
		s.guard = () => change(s);
		await stopped(s, "blocked");
		assert.equal(s.guards, 1);
	}
});

test("branch and PR binding cannot be inferred from matching text, names or numbers", async () => {
	for (const change of [
		(s) => {
			s.errors = [{ message: "partial data" }];
		},
		(s) => {
			s.r.nameWithOwner = "fork/RoamBlocks";
		},
		(s) => {
			s.r.issue.state = "CLOSED";
		},
		(s) => {
			s.r.issue.url = `${web}/pull/7`;
		},
		(s) => {
			s.r.ref = null;
		},
		(s) => {
			s.r.ref.target.oid = other;
		},
		(s) => {
			s.r.pullRequests.nodes = [];
		},
		(s) => {
			s.r.pullRequests.nodes.push(s.pr);
		},
		(s) => {
			s.pr.headRepository.nameWithOwner = "fork/RoamBlocks";
		},
		(s) => {
			s.pr.headRefName = "main";
		},
		(s) => {
			s.pr.baseRefName = "other";
		},
		(s) => {
			s.pr.state = "CLOSED";
		},
		(s) => {
			s.pr.number++;
		},
		(s) => {
			s.pr.body = "text Closes #7";
		},
		(s) => {
			s.pr.baseRefOid = other;
		},
		(s) => {
			s.pr.closingIssuesReferences.nodes[0].url = `${web}/issues/70`;
		},
		(s) => {
			s.pr.closingIssuesReferences.nodes[0].url = "https://github.com/fork/RoamBlocks/issues/7";
		},
		(s) => {
			s.job.uiImage = screenshot;
		},
		(s) => {
			s.commit.oid = other;
		},
	]) {
		const s = setup();
		change(s);
		await stopped(s, "blocked");
	}
	const collision = setup("pushed");
	collision.r.ref.target.oid = other;
	await stopped(collision, "blocked");
});

test("only the recorded, matching PR can fast-forward to a newly approved revision", async () => {
	const s = setup();
	s.r.ref.target.oid = s.pr.headRefOid = other;
	delete s.job.pr;
	await stopped(s, "blocked");
	s.job.pr = 8;
	s.prior = base;
	await stopped(s, "blocked");
	s.prior = other;
	assert.equal((await s.deliver()).state, "waiting");
	assert.equal(s.guards, 1);
	assert.deepEqual(
		s.writes.map((args) => args.at(-1)),
		[`${head}:${ref}`],
	);
});

const previous = `![改动后的界面](https://raw.githubusercontent.com/${repo}/${other}/docs/images/issue-7-1.png)`;
const updated = `![改动后的界面](https://raw.githubusercontent.com/${repo}/${head}/${screenshot})`;

test("after UI rework replace only the old evidence URL and wait for a fresh policy check", async () => {
	const s = setup();
	s.job.uiImage = screenshot;
	s.pr.body += `\r\n## 改动后的界面截图\r\n\r\n${previous}\r\n\r\n保留人工说明和 ![其他](manual.png)`;
	const before = s.pr.body;
	const policy = s.actions.workflow_runs[1];
	policy.created_at = "2026-12-29T00:00:00Z";
	assert.equal((await s.deliver()).state, "waiting");
	assert.equal(s.pr.body, before.replace(previous, updated));
	assert.equal((await s.deliver()).state, "waiting");
	assert.deepEqual(
		s.writes.map(([method]) => method),
		["PATCH"],
	);
	policy.created_at = "2026-12-29T00:00:32Z";
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.deepEqual(
		s.writes.map(([method]) => method),
		["PATCH", "PUT"],
	);
});

test("an interrupted screenshot update is read back before the next action", async () => {
	const s = setup();
	s.job.uiImage = screenshot;
	s.pr.body += previous;
	s.lost = "PATCH";
	assert.equal((await s.deliver()).state, "waiting");
	s.actions.workflow_runs[1].created_at = "2026-12-29T00:00:32Z";
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.deepEqual(
		s.writes.map(([method]) => method),
		["PATCH", "PUT"],
	);
});

test("never overwrite a competing edit, unrelated image or ambiguous screenshot", async () => {
	const s = setup();
	s.job.uiImage = screenshot;
	s.pr.body += previous;
	s.query = (n) => {
		if (n === 2) s.pr.body += "\nnew comment";
	};
	await stopped(s, "waiting");
	for (const line of [
		previous.replace(repo, "fork/RoamBlocks"),
		`${previous}\n${previous}`,
		previous.replace(".png", ".svg"),
		previous.replace(".png", "%ZZ.png"),
	]) {
		const bad = setup();
		bad.job.uiImage = screenshot;
		bad.pr.body += line;
		await stopped(bad, "blocked");
	}
});

test("pending, missing, stale, foreign and spoofed checks never satisfy workflow requirements", async () => {
	for (const change of [
		(s) => {
			s.commit.statusCheckRollup = null;
		},
		(s) => {
			s.commit.statusCheckRollup.state = "PENDING";
		},
		(s) => {
			s.checks.nodes.shift();
		},
		(s) => {
			s.checks.nodes.splice(1, 1);
		},
		(s) => {
			s.checks.nodes.pop();
		},
		(s) => {
			s.checks.nodes[0].status = "QUEUED";
		},
		(s) => {
			s.checks.nodes[0].checkSuite.id = "elsewhere";
		},
		(s) => {
			s.checks.nodes.push({ __typename: "StatusContext", state: "PENDING" });
		},
		(s) => {
			s.checks.nodes[2].checkSuite.app.slug = "another-app";
		},
		(s) => {
			s.actions.workflow_runs[0].head_sha = other;
		},
		(s) => {
			s.actions.workflow_runs[0].pull_requests[0].number++;
		},
		(s) => {
			s.actions.workflow_runs[0].event = "push";
		},
		(s) => {
			s.actions.workflow_runs[1].path = ".github/workflows/fake.yml";
		},
		(s) => {
			s.pr.reviewDecision = "REVIEW_REQUIRED";
		},
		(s) => {
			s.actions.total_count++;
			s.actions.workflow_runs.push({ ...run("ci"), run_number: 3, status: "in_progress" });
		},
	]) {
		const s = setup();
		change(s);
		await stopped(s, "waiting");
	}
});

test("#176: docs receipts require the current diff, successful checks and resolved reviews", async () => {
	const s = setup("pushed");
	s.job.docsOnly = true;
	s.raw = `:100644 100644 ${base} ${head} M\0docs/guide.md\0`;
	assert.deepEqual(await s.deliver(), { state: "opened", pr: 8 });
	assert.match(s.pr.body, /纯文档，免构建和测试/);
	assert.match(s.pr.body, /node scripts\/guard.mjs all/);
	for (const [path, status, resolved, state] of [
		["scripts/test.mjs", "SUCCESS", true, "blocked"],
		["docs/guide.md", "SKIPPED", true, "failed"],
		["docs/guide.md", "SUCCESS", false, "failed"],
	]) {
		const bad = setup();
		bad.job.docsOnly = true;
		bad.raw = `:100644 100644 ${base} ${head} M\0${path}\0`;
		bad.checks.nodes[1].conclusion = status;
		bad.pr.reviewThreads.nodes[0].isResolved = resolved;
		await stopped(bad, state);
	}
});

test("red CI, skipped or cancelled checks and outstanding reviews fail without merging", async () => {
	for (const change of [
		(s) => {
			s.commit.statusCheckRollup.state = "FAILURE";
		},
		(s) => {
			s.actions.workflow_runs[0].conclusion = "failure";
		},
		(s) => {
			s.checks.nodes[0].conclusion = "SKIPPED";
		},
		(s) => {
			s.checks.nodes[1].conclusion = "CANCELLED";
		},
		(s) => {
			s.pr.reviewThreads.nodes[0].isResolved = false;
		},
		(s) => {
			s.pr.reviewDecision = "CHANGES_REQUESTED";
		},
		(s) => {
			s.pr.latestOpinionatedReviews.nodes.push({ state: "CHANGES_REQUESTED" });
		},
	]) {
		const s = setup();
		change(s);
		await stopped(s, "failed");
	}
});

test("reject incomplete evidence and conflicts, even when GitHub reports aggregate success", async () => {
	for (const change of [
		(s) => {
			s.pr.reviewThreads.pageInfo.hasNextPage = true;
		},
		(s) => {
			s.pr.latestOpinionatedReviews.pageInfo.hasNextPage = true;
		},
		(s) => {
			s.actions.total_count++;
		},
		(s) => {
			s.checks.pageInfo.hasNextPage = true;
		},
		(s) => {
			s.pr.isDraft = true;
		},
		(s) => {
			s.pr.mergeable = "CONFLICTING";
		},
	]) {
		const s = setup();
		change(s);
		await stopped(s, "blocked");
	}
});

test("recheck main, issue, PR head, checks and reviews immediately before PUT", async () => {
	for (const [state, change] of [
		[
			"blocked",
			(s) => {
				s.r.defaultBranchRef.target.oid = other;
			},
		],
		[
			"blocked",
			(s) => {
				s.pr.closingIssuesReferences.nodes = [];
			},
		],
		[
			"blocked",
			(s) => {
				s.pr.headRefOid = s.r.ref.target.oid = other;
			},
		],
		[
			"waiting",
			(s) => {
				s.checks.nodes.pop();
			},
		],
		[
			"failed",
			(s) => {
				s.pr.reviewDecision = "CHANGES_REQUESTED";
			},
		],
	]) {
		const s = setup();
		s.query = (n) => {
			if (n === 2) change(s);
		};
		await stopped(s, state);
	}
});

function alreadyMerged() {
	const s = setup();
	s.pr.state = "MERGED";
	s.pr.mergeable = "UNKNOWN";
	s.pr.mergeStateStatus = "UNKNOWN";
	s.pr.mergeCommit = { oid: merge };
	s.r.defaultBranchRef.target.oid = other;
	s.r.ref = null;
	s.r.issue.state = "CLOSED";
	for (const action of s.actions.workflow_runs) action.pull_requests = [];
	return s;
}

test("a merged PR with empty REST associations still needs both matching workflow suites", async () => {
	const s = alreadyMerged();
	delete s.job.pr;
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.ok(s.calls.some((args) => args[3]?.includes("actions/runs?")));
	assert.deepEqual(s.writes, []);
	for (const patch of [
		{ head_sha: other },
		{ head_branch: "main" },
		{ head_repository: { full_name: "fork/RoamBlocks" } },
		{ head_repository: null },
		{ event: "push" },
		{ name: "other" },
		{ path: ".github/workflows/foreign.yml" },
		{ check_suite_node_id: "foreign" },
		{ check_suite_node_id: null },
		{ created_at: "2026-12-20T00:00:00Z" },
		{ pull_requests: [{ number: 9 }] },
		{ pull_requests: [{ number: null }] },
		{ pull_requests: null },
	]) {
		for (const index of [0, 1]) {
			const bad = alreadyMerged();
			Object.assign(bad.actions.workflow_runs[index], patch);
			await stopped(bad, "waiting");
		}
	}
});

test("a newer conflicting run cannot fall back to a stale success, even with an empty REST association", async () => {
	const s = alreadyMerged();
	s.actions.total_count++;
	s.actions.workflow_runs.push({ ...run("ci"), run_number: 3, pull_requests: [{ number: 9 }] });
	await stopped(s, "waiting");
});

test("a manual merge with failed checks or outstanding review cannot authorize installation or automatic rework", async () => {
	for (const change of [
		(s) => {
			s.pr.reviewDecision = "CHANGES_REQUESTED";
			s.commit.statusCheckRollup.state = "FAILURE";
		},
		(s) => {
			s.commit.statusCheckRollup.state = "FAILURE";
		},
		(s) => {
			s.pr.reviewDecision = "CHANGES_REQUESTED";
		},
		(s) => {
			s.pr.latestOpinionatedReviews.nodes.push({ state: "CHANGES_REQUESTED" });
		},
		(s) => {
			s.pr.reviewThreads.nodes[0].isResolved = false;
		},
		(s) => {
			s.commit.oid = other;
		},
		(s) => {
			s.actions.workflow_runs[0].conclusion = "failure";
		},
		(s) => {
			s.actions.workflow_runs[1].conclusion = "cancelled";
		},
	]) {
		const s = alreadyMerged();
		change(s);
		await stopped(s, "blocked");
		assert.ok(!s.calls.some(([command]) => command === "fetch"));
	}
	const missing = alreadyMerged();
	missing.checks.nodes.pop();
	await stopped(missing, "waiting");
});

test("a competing merge between reads goes directly to verification", async () => {
	const s = setup();
	s.query = (n) => {
		if (n !== 2) return;
		s.pr.state = "MERGED";
		s.pr.mergeCommit = { oid: merge };
		s.r.defaultBranchRef.target.oid = merge;
		s.r.ref = null;
		s.r.issue.state = "CLOSED";
	};
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.deepEqual(s.writes, []);
});

test("lost push, create and merge acknowledgments are recovered without repeating writes", async () => {
	const s = setup("new");
	for (const method of ["push", "POST", "PUT"]) {
		s.lost = method;
		const result = await s.deliver();
		assert.equal(result.state, "waiting");
		assert.doesNotMatch(JSON.stringify(result), /private/);
		if (method === "POST") {
			assert.doesNotMatch(s.pr.body, /改动后的界面截图/);
			assert.deepEqual(await s.deliver(), { state: "opened", pr: 8 });
			s.job.pr = 8;
		}
	}
	delete s.job.pr;
	s.r.defaultBranchRef.target.oid = other;
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.deepEqual(
		s.writes.map(([method]) => method),
		["push", "POST", "PUT"],
	);
});

test("lost creation receipt recovers only the exact new or pre-badge template with matching identity", async () => {
	const legacyBody = `## 关联 Issue

Closes #7

## 这次改了什么

交付任务 #7

## 验收怎么判

按 [Issue #7](${web}/issues/7) 的验收条件逐项复核。

## 实现依据与风险

任务基于 [main 的这一提交](${web}/commit/${base})。如需回退，另开 PR 撤销合并提交。

## 测了什么

- [x] 当前提交已通过独立审查和本机隔离测试
- [x] 已通过全量门禁 \`node scripts/guard.mjs all\`

## 没测到什么

本机结果不包含 GitHub Actions 和站长验收，合并前另查 GitHub 检查结果。

## 收尾

- [ ] 复核任务进展、体验记录和适用的决策记录`;
	const created = setup("pushed");
	created.job.task = "task-1";
	created.job.opening = head;
	assert.deepEqual(await created.deliver(), { state: "opened", pr: 8 });
	const newBody = created.pr.body;
	assert.equal(newBody.endsWith(`\n\n${mioBadge}`), true);
	for (const body of [legacyBody, legacyBody.replaceAll("\n", "\r\n"), newBody]) {
		const s = setup("pushed");
		s.job.task = "task-1";
		s.job.opening = head;
		s.r.pullRequests.nodes.push(s.pr);
		s.pr.title = s.job.title;
		s.pr.body = body;
		assert.deepEqual(await s.deliver(), { state: "opened", pr: 8 });
		assert.deepEqual(s.writes, []);
	}
	for (const change of [
		(s) => {
			s.job.opening = other;
		},
		(s) => {
			delete s.job.opening;
		},
		(s) => {
			s.pr.title = "另一个标题";
		},
		(s) => {
			s.pr.body = legacyBody.replace("复核任务进展", "复核任务");
		},
		(s) => {
			s.pr.body = `${newBody}\n${mioBadge}`;
		},
		(s) => {
			s.pr.body = `${newBody}\n\n人工补充`;
		},
	]) {
		const s = setup("pushed");
		s.job.task = "task-1";
		s.job.opening = head;
		s.r.pullRequests.nodes.push(s.pr);
		s.pr.title = s.job.title;
		s.pr.body = newBody;
		change(s);
		await stopped(s, "blocked");
	}
});

test("mismatched PR and merge receipts never prove delivery", async () => {
	for (const created of [
		{ head: { sha: other, ref: branch, repo: { full_name: repo } } },
		{ base: { sha: other, ref: "main", repo: { full_name: repo } } },
		{ head: { sha: head, ref: branch, repo: { full_name: "fork/RoamBlocks" } } },
	]) {
		const opened = setup("pushed");
		opened.created = created;
		assert.equal((await opened.deliver()).state, "blocked");
	}
	for (const patch of [
		{ merged: { sha: other } },
		{ parents: `${other} ${head}` },
		{ parents: base },
		{ inMain: base },
	]) {
		const s = Object.assign(setup(), patch);
		assert.equal((await s.deliver()).state, "blocked");
		assert.equal(s.writes.length, 1);
	}
});

test("a failed main fetch can be retried after branch deletion, without a second merge", async () => {
	const s = setup();
	s.git = ([command]) => {
		if (command === "fetch") throw Error("private command output");
	};
	assert.equal((await s.deliver()).state, "waiting");
	s.git = undefined;
	assert.deepEqual(await s.deliver(), { state: "merged", pr: 8, merge });
	assert.equal(s.writes.length, 1);
});

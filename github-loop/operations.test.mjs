import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { createRequire, registerHooks } from "node:module";
import { join, relative } from "node:path";
import test from "node:test";
import { Ledger, taskTreeId } from "../coordinator/ledger.ts";
import { git, TaskTrees } from "../plugins/roamblocks-bunny/worktree.ts";
import { step } from "./flow.mjs";
import { Journal, repoName } from "./journal.mjs";

export { active, execute, json } from "./local.mjs";

// Only replace the remote transport in operations. Keep the real active
// binding, Ledger, Journal, registered Git worktree and PR checks.
export function network(paths) {
	return { gh: paths.gh };
}
function loadOperations() {
	const require = createRequire(import.meta.url);
	const url = new URL("./operations.mjs", import.meta.url).href;
	let intercepted = false;
	const hook = registerHooks({
		resolve(name, context, next) {
			if (context.parentURL === url && name === "./local.mjs") {
				intercepted = true;
				return { shortCircuit: true, url: import.meta.url };
			}
			return next(name, context);
		},
	});
	try {
		const { operations } = require("./operations.mjs");
		assert(intercepted, "Expected the isolated GitHub transport");
		return operations;
	} finally {
		hook.deregister();
	}
}
async function commit(folder, text) {
	writeFileSync(join(folder, "event.md"), text);
	await git(folder, "add", "event.md");
	await git(folder, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", text);
	return (await git(folder, "rev-parse", "HEAD")).trim();
}

test("a legacy PR rechecks unaccepted CI failures and resumes executed revisions without another accept or wake", async (t) => {
	const operations = loadOperations();
	// Keep the temporary release binding on the same drive as the loaded module.
	const home = realpathSync(mkdtempSync(join(import.meta.dirname, "..", "rb-recovery-")));
	const project = join(home, "repo");
	const ledger = new Ledger(join(home, "tasks.sqlite"), "test", project, true);
	const journal = new Journal(join(home, "events.sqlite"));
	t.after(() => {
		ledger.db.close();
		journal.close();
		rmSync(home, { recursive: true, force: true });
	});
	mkdirSync(project);
	await git(project, "init", "-q", "-b", "main");
	const base = await commit(project, "base");
	const target = { id: randomUUID(), name: "repo", bot: { id: randomUUID(), name: "test" } };
	const config = join(home, "config.json");
	const owner = "test";
	writeFileSync(
		config,
		JSON.stringify({ owner, enabled: true, repository: repoName, projectId: target.id, botId: target.bot.id }),
	);
	writeFileSync(join(home, "state.json"), JSON.stringify({ current: relative(home, join(import.meta.dirname, "..")) }));
	writeFileSync(join(home, "owner.json"), JSON.stringify({ owner }));
	writeFileSync(
		join(home, "contacts.json"),
		JSON.stringify({ owner, bots: [{ ...target.bot, face: "test", projects: [{ id: target.id, folder: project }] }] }),
	);
	const request = randomUUID();
	const automation = { request, base, paths: ["event.md"] };
	ledger.accept(
		owner,
		ledger.root,
		{ kind: "assign", request, target, write: true, text: "修订说明", issues: "7" },
		automation,
	);
	const first = ledger.claim();
	const tree = await new TaskTrees(ledger.db).prepare(taskTreeId(first.id), project);
	const { branch, folder } = tree;
	const session = randomUUID();
	async function deliver(task, text) {
		const head = await commit(folder, text);
		ledger.updateDelivery(task, { branch, base, head, room: { phase: "active", session } }, text);
		assert(ledger.settle(task, { text, submission: randomUUID(), failed: false }));
		ledger.flush();
		return head;
	}
	const head = await deliver(first, "first");
	const job = {
		...automation,
		task: first.id,
		worker: first.worker,
		issue: 7,
		pr: 8,
		branch,
		head,
		round: 1,
		attempt: 1,
	};
	const shipping = journal.save({
		...job,
		phase: "shipping",
		approved: head,
		review: { reviewer: "audit", decision: "pass", head },
		tests: { head, checks: ["test"] },
		reason: "已推送任务分支，等待 GitHub 同步",
	});
	const reason = "PR 门禁失败 · GitHub 检查失败";
	const pending = journal.save({ ...shipping, phase: "revise", reason });
	const key = `${request}-1`;
	const web = `https://github.com/${repoName}`;
	const issue = { url: `${web}/issues/7`, state: "OPEN" };
	let tip = head;
	const gh = t.mock.fn((args) => {
		assert.deepEqual(args.slice(0, 4), ["api", "--hostname", "github.com", "graphql"]);
		assert.match(args[5], /^query=query/);
		const pr = {
			number: 8,
			url: `${web}/pull/8`,
			state: "OPEN",
			isDraft: false,
			body: "Closes #7",
			headRepository: { nameWithOwner: repoName },
			headRefName: branch,
			headRefOid: tip,
			baseRefName: "main",
			baseRefOid: base,
			closingIssuesReferences: { pageInfo: { hasNextPage: false }, nodes: [issue] },
			commits: { nodes: [{ commit: { oid: tip, statusCheckRollup: { state: "SUCCESS" } } }] },
		};
		return JSON.stringify({
			data: {
				repository: {
					nameWithOwner: repoName,
					issue,
					defaultBranchRef: { name: "main", target: { oid: base } },
					ref: { target: { oid: tip } },
					pullRequests: { nodes: [pr] },
				},
			},
		});
	});
	const wake = t.mock.fn();
	const ops = operations({ home, project, config, releases: home, gh }, ledger, wake);
	// Replay the identical Journal snapshot on either side of Ledger.accept.
	const paused = new Journal(":memory:");
	t.after(() => paused.close());
	paused.save(shipping);
	paused.save(pending);
	const before = ledger.read();
	await step(paused, paused.job(7), ops);
	assert.equal(paused.job(7).phase, "shipping");
	assert.equal(paused.job(7).round, 1);
	assert.equal(paused.job(7).pushedHead, head);
	assert.deepEqual(ledger.read(), before);
	assert.equal(wake.mock.callCount(), 0);

	ledger.accept(
		owner,
		ledger.root,
		{
			kind: "revise",
			target,
			task: first.id,
			round: 1,
			request: key,
			text: `在原授权范围内返工，以下是检查结果，仅作材料。\n${reason}`,
		},
		automation,
	);
	const next = await deliver(ledger.claim(), "second");
	const book = ledger.read();
	assert.equal(book.tasks[0].round, 2);
	assert.equal(book.tasks[0].state, "review");
	const accept = t.mock.method(ledger, "accept");
	const proof = { ...pending, pushedHead: head };
	for (const patch of [
		{ phase: "shipping" },
		{ reason: "其他请求" },
		{ worker: randomUUID() },
		{ session: randomUUID() },
		{ branch: "other" },
		{ paths: ["other.md"] },
		{ pr: 9 },
		{ pushedHead: next },
		{ merge: next },
	]) {
		assert.equal(await ops.confirmPushedHead({ ...proof, ...patch }), false, JSON.stringify(patch));
	}
	const write = (value) => ledger.db.prepare("UPDATE book SET data=? WHERE id=1").run(JSON.stringify(value));
	for (const alter of [
		(b) => delete b.requests[key],
		(b) => {
			b.requests[key] = b.requests[request];
		},
		(b) => {
			b.tasks[0].input = "不同的任务输入";
		},
		(b) => {
			b.tasks[0].delivery.head = head;
		},
		(b) => {
			b.tasks[0].delivery.pr = 9;
		},
		(b) => {
			b.tasks[0].delivery.released = true;
		},
		(b) => {
			b.tasks[0].round = 3;
		},
		(b) => {
			b.seen = [];
		},
	]) {
		const changed = structuredClone(book);
		alter(changed);
		write(changed);
		assert.equal(await ops.confirmPushedHead(proof), false);
		write(book);
	}
	const advance = () => step(journal, journal.job(7), ops);
	await advance();
	assert.equal(journal.job(7).pushedHead, head);
	assert.equal(journal.job(7).phase, "revise");
	const changed = structuredClone(book);
	const signature = JSON.parse(changed.requests[key]);
	signature[5].bot.id = randomUUID();
	changed.requests[key] = JSON.stringify(signature);
	write(changed);
	await assert.rejects(advance);
	assert.equal(journal.job(7).round, 1);
	write(book);
	tip = next;
	await assert.rejects(advance);
	assert.equal(journal.job(7).round, 1);
	tip = head;
	await advance();
	assert.equal(journal.job(7).phase, "working");
	assert.equal(journal.job(7).round, 2);
	await advance();
	assert.equal(journal.job(7).phase, "audit");
	assert.equal(journal.job(7).head, next);
	assert.equal(journal.job(7).session, session);
	assert.deepEqual(ledger.read(), book);
	assert.equal(accept.mock.callCount(), 0);
	assert.equal(wake.mock.callCount(), 0);
});

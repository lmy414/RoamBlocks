import assert from "node:assert/strict";
import { test } from "node:test";
import { poll } from "./events.mjs";

const time = (seconds) => new Date(Date.UTC(2026, 0, 1) + seconds * 1000).toISOString();
const sha = (n) => n.toString(16).padStart(40, "0");
const restart = (cursor) => JSON.parse(JSON.stringify(cursor));
const many = (n, make) => Array.from({ length: n }, (_, i) => make(i + 1));
const user = { login: "maintainer" };
const issue = (number, t = 1) => ({ number, user, title: `#${number}`, state: "open", updated_at: time(t) });
const pull = (n, t) => ({ ...issue(n, t), head: { ref: "feature/x", sha: sha(n) } });
const review = (id) => ({ id, user, state: "APPROVED", submitted_at: time(1), commit_id: sha(2) });
const comment = (id, t = 1) => ({
	id,
	user,
	created_at: time(t),
	updated_at: time(t),
	issue_url: "repos/x/y/issues/1",
});
const branch = (name, n) => ({ name, commit: { sha: sha(n) } });
const commit = (n) => ({ sha: sha(n), author: user, commit: { committer: { date: time(n) }, message: `c${n}` } });
const run = (id, run_attempt, conclusion = null) => ({
	id,
	run_attempt,
	conclusion,
	status: conclusion ? "completed" : "in_progress",
	triggering_actor: user,
	head_branch: "main",
	head_sha: sha(5),
	pull_requests: [{ number: 2 }],
	created_at: time(id),
	updated_at: time(id + 10 * run_attempt + Number(Boolean(conclusion))),
});

// 模拟仓库内 GET，每页最多 100 条。未知路径直接失败，测试没有网络入口。
function repo() {
	const data = {
		branches: [],
		issues: [],
		pulls: [],
		"issues/comments": [],
		"pulls/comments": [],
		"actions/runs": [],
	};
	const requests = [];
	async function api(path) {
		assert.match(path, /^[a-z]+(?:[a-z0-9./-]+)?(?:\?[a-z0-9_=&]+)?$/);
		requests.push(path);
		const [key, query] = path.split("?");
		const value = data[key];
		assert.ok(value, `未登记的路径 ${path}`);
		if (value instanceof Error) throw value;
		if (!query) return structuredClone(value);
		const params = new URLSearchParams(query);
		assert.equal(params.get("per_page"), "100");
		const page = Number(params.get("page"));
		assert.ok(page > 0);
		const slice = (list) => structuredClone(list.slice((page - 1) * 100, page * 100));
		if (key.startsWith("compare/"))
			return { ...value, total_commits: value.commits.length, commits: slice(value.commits) };
		if (key === "actions/runs") return { total_count: value.length, workflow_runs: slice(value) };
		if (key === "issues" || key === "pulls") assert.equal(params.get("state"), "all");
		return slice(value);
	}
	return { data, requests, api };
}

test("首次只建基线，开放 Issue 和 PR 可回放，历史审查和失败记录不追发", async () => {
	const { api, data, requests } = repo();
	data.issues = [issue(1), { ...issue(2), pull_request: {} }, { ...issue(3), state: "closed" }];
	data.pulls = [pull(2), { ...pull(4), state: "closed" }];
	data["pulls/2/reviews"] = [review(8)];
	data["issues/comments"] = [comment(7)];
	data["actions/runs"] = [run(1, 3, "failure")];
	data.branches = [branch("main", 1)];
	const { cursor, events } = await poll(null, api);
	assert.deepEqual(events, []);
	assert.equal(requests.length, 7);
	assert.equal(cursor.ready, true);
	assert.deepEqual(Object.keys(cursor.open), ["1", "2"]);
	assert.deepEqual(cursor.open[1].data, issue(1));
	assert.equal(cursor.open[2].kind, "pr");
	assert.equal(cursor.open[2].sha, sha(2));
	assert.deepEqual((await poll(restart(cursor), api)).events, []);

	data.pulls = [{ ...pull(2, 5), state: "closed", merged_at: time(5) }, pull(4, 5)];
	data["pulls/4/reviews"] = [review(9), { ...review(10), submitted_at: time(5) }];
	data.issues = [{ ...issue(1, 5), state: "closed" }];
	const next = await poll(cursor, api);
	assert.deepEqual(Object.keys(next.cursor.open), ["4"]);
	assert.deepEqual(next.events.map((event) => event.action).sort(), ["approved", "closed", "merged", "reopened"]);
	assert.equal(next.events.find((event) => event.kind === "review").data.id, 10);
});

test("同秒编辑、行内评论、PR 换头和审查撤销有独立且可重放的标识", async () => {
	const { api, data, requests } = repo();
	data.issues = [issue(1)];
	data.pulls = [pull(2)];
	data["pulls/2/reviews"] = [review(1)];
	data["issues/comments"] = [comment(1)];
	const { cursor } = await poll(null, api);
	const text = "$(echo unsafe) https://external.invalid/run?x=1";
	data.issues[0].body = text;
	data.pulls[0].head = { ref: text, sha: sha(3) };
	data["pulls/2/reviews"][0].state = "DISMISSED";
	data["issues/comments"][0].body = text;
	data["pulls/comments"] = [
		{ id: 1, body: text, created_at: time(2), pull_request_url: "https://external.invalid/pulls/2" },
	];
	data["actions/runs"] = [run(2, 1, "failure")];
	const next = await poll(cursor, api);
	const { events } = next;
	assert.deepEqual(events.map((e) => e.kind).sort(), ["ci", "comment", "comment", "issue", "pr", "review"]);
	assert.equal(new Set(events.map((e) => e.id)).size, 6);
	assert.ok(events.every((e) => !e.id.includes(text) && e.at === new Date(e.at).toISOString()));
	assert.ok(requests.every((path) => !path.includes("external")));
	assert.equal(events.find((e) => e.kind === "issue").data.body, text);
	assert.equal(events.find((e) => e.kind === "pr").sha, sha(3));
	assert.equal(events.find((e) => e.kind === "review").action, "dismissed");
	assert.equal(events.find((e) => e.action === "created").number, 2);
	assert.equal(events.find((e) => e.action === "edited").number, 1);
	assert.deepEqual((await poll(restart(cursor), api)).events, events);
	assert.deepEqual((await poll(restart(next.cursor), api)).events, []);
});

test("跨页分支、主干完整范围、分叉、回退、新分支和无共同祖先的强推", async () => {
	const { api, data, requests } = repo();
	data.branches = [...many(100, (i) => branch(`b/${i}`, i)), branch("main", 100), branch("__proto__", 9)];
	const { cursor } = await poll(null, api);
	data.branches[100] = branch("main", 202);
	data[`compare/${sha(100)}...${sha(202)}`] = { status: "ahead", commits: many(102, (i) => commit(i + 100)) };
	data.branches[101] = branch("__proto__", 202);
	data[`compare/${sha(9)}...${sha(202)}`] = { status: "diverged", commits: [commit(202)] };
	data.branches[1] = branch("b/2", 1);
	data[`compare/${sha(2)}...${sha(1)}`] = { status: "behind", commits: [], merge_base_commit: commit(1) };
	data.branches[2] = branch("b/3", 77);
	data[`compare/${sha(3)}...${sha(77)}`] = new Error("gh: No common ancestor (HTTP 404)");
	data[`commits/${sha(77)}`] = commit(77);
	data.branches.push(branch("feature/$(echo-x)", 55));
	data[`commits/${sha(55)}`] = commit(55);
	const next = await poll(cursor, api);
	const main = next.events.filter((e) => e.branch === "main");
	assert.deepEqual(
		main.map((e) => e.sha),
		many(102, (i) => sha(i + 100)),
	);
	assert.ok(main.every((e) => e.data.before === sha(100) && e.data.after === sha(202) && !e.data.forced));
	assert.equal(new Set(next.events.map((e) => e.id)).size, 106);
	assert.deepEqual(
		next.events.filter((e) => e.data.forced).map((e) => e.branch),
		["b/2", "b/3", "__proto__"],
	);
	assert.equal(next.events.find((e) => e.action === "created").sha, sha(55));
	assert.equal(next.events.find((e) => e.branch === "b/3").data.comparison, "unavailable");
	assert.ok(requests.some((path) => path.startsWith("compare/") && path.endsWith("page=2")));
	assert.deepEqual((await poll(restart(next.cursor), api)).events, []);
});

test("主干超出单轮预算后继续旧范围，续页限流保留进度，期间又一次推送也能取到", async () => {
	const { api, data, requests } = repo();
	data.branches = [branch("main", 1)];
	const { cursor } = await poll(null, api);
	requests.length = 0;
	data.branches = [branch("main", 2606)];
	const range = `compare/${sha(1)}...${sha(2606)}`;
	data[range] = { status: "ahead", commits: many(2605, (i) => commit(i + 1)) };
	const partial = await poll(cursor, api);
	assert.equal(requests.length, 32);
	assert.equal(partial.events.length, 2600);
	const saved = restart(partial.cursor);
	data.branches = [branch("main", 2607)];
	data[`compare/${sha(2606)}...${sha(2607)}`] = { status: "ahead", commits: [commit(2607)] };
	await assert.rejects(
		poll(saved, async (path) => {
			if (path === `${range}?per_page=100&page=27`) throw Error("HTTP 429");
			return api(path);
		}),
		/429/,
	);
	assert.deepEqual(saved, partial.cursor);
	const next = await poll(restart(saved), api);
	assert.deepEqual(
		next.events.map((e) => e.sha),
		many(6, (i) => sha(2601 + i)),
	);
	assert.deepEqual((await poll(next.cursor, api)).events, []);
});

test("旧 CI 在第二页重跑，补齐两轮之间的失败，再报告本次完成", async () => {
	const { api, data } = repo();
	const runs = many(101, (i) => run(102 - i, 1, "success"));
	data["actions/runs"] = runs;
	runs[100] = run(1, 1);
	const { cursor } = await poll(null, api);
	runs[100] = run(1, 3);
	data["actions/runs/1/attempts/1"] = run(1, 1, "failure");
	data["actions/runs/1/attempts/2"] = run(1, 2, "failure");
	const next = await poll(cursor, api);
	assert.deepEqual(
		next.events.map((e) => e.action),
		["failure", "failure", "in_progress"],
	);
	assert.equal(new Set(next.events.map((e) => e.id)).size, 3);
	assert.ok(next.events.every((e) => e.actor === user.login && e.number === 2 && e.sha === sha(5)));
	runs[100] = run(1, 3, "success");
	const done = await poll(restart(next.cursor), api);
	assert.deepEqual(
		done.events.map((e) => e.action),
		["success"],
	);
	assert.deepEqual((await poll(done.cursor, api)).events, []);
});

test("Issue、PR、评论、审查跨页，同秒边界去重，初始空列表也能补齐停机期间增量", async () => {
	const { api, data } = repo();
	data.issues = many(101, (i) => issue(i));
	data.pulls = [...many(100, (i) => ({ ...pull(i + 101), state: "closed" })), pull(202)];
	data["pulls/202/reviews"] = many(101, review);
	const { cursor } = await poll(null, api);
	assert.equal(cursor.open[101].kind, "issue");
	assert.equal(cursor.open[202].kind, "pr");
	data.issues[100].body = "changed";
	data.pulls[100].draft = true;
	data["pulls/202/reviews"][100].state = "CHANGES_REQUESTED";
	data["issues/comments"] = [...many(100, (i) => comment(i, 500)), comment(100, 500), comment(101, 2)];
	const next = await poll(cursor, api);
	assert.equal(next.events.length, 104);
	assert.equal(next.events.filter((e) => e.kind === "comment").length, 101);
	assert.ok(next.events.some((e) => e.action === "changes_requested"));
	data["issues/comments"].unshift(comment(102, 500));
	const later = await poll(restart(next.cursor), api);
	assert.deepEqual(
		later.events.map((e) => e.data.id),
		[102],
	);
});

test("请求有上限，基线和增量都能分轮续取，重启后不追发旧记录", async () => {
	const { api, data, requests } = repo();
	data.pulls = many(35, (i) => pull(i));
	for (const { number } of data.pulls) data[`pulls/${number}/reviews`] = [review(number)];
	const first = await poll(null, api);
	assert.deepEqual(first.events, []);
	assert.equal(first.cursor.ready, false);
	assert.equal(requests.length, 32);
	requests.length = 0;
	const second = await poll(restart(first.cursor), api);
	assert.deepEqual(second.events, []);
	assert.equal(second.cursor.ready, true);
	assert.equal(requests.length, 32);
	data["pulls/34/reviews"].push({ ...review(99), submitted_at: time(2) });
	data["issues/comments"] = many(101, (i) => comment(i, 3));
	let cursor = second.cursor;
	const events = [];
	for (let i = 0; i < 3; i++) {
		requests.length = 0;
		const next = await poll(restart(cursor), api);
		cursor = next.cursor;
		events.push(...next.events);
		assert.ok(requests.length <= 32);
	}
	assert.equal(events.length, 102);
	assert.equal(new Set(events.map((e) => e.id)).size, 102);
});

test("限流、畸形响应和异常路径不会提交部分游标，原游标能完整重试", async () => {
	const { api, data, requests } = repo();
	data.branches = [branch("main", 1)];
	const { cursor } = await poll(null, api);
	const before = restart(cursor);
	data.branches = [branch("main", 2)];
	data.issues = [issue(1, 2)];
	const path = `compare/${sha(1)}...${sha(2)}`;
	data[path] = new Error("HTTP 403 rate limit");
	await assert.rejects(poll(cursor, api), /403/);
	assert.deepEqual(cursor, before);
	assert.equal(requests.at(-1), `${path}?per_page=100&page=1`);
	await assert.rejects(
		poll(cursor, async (path) => (path.startsWith("pulls?") ? {} : api(path))),
		/列表无效/,
	);
	assert.deepEqual(cursor, before);
	data.branches[0].commit.sha = "../../unknown";
	await assert.rejects(poll(cursor, api), /SHA/);
	assert.deepEqual(cursor, before);
	data.branches[0].commit.sha = sha(2);
	data[path] = { status: "ahead", commits: [commit(2)] };
	const next = await poll(cursor, api);
	assert.deepEqual(next.events.map((e) => e.kind).sort(), ["commit", "issue"]);
	assert.deepEqual(cursor, before);
});

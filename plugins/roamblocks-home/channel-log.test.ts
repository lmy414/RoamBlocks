import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { type TestContext, test } from "node:test";
import { Ledger } from "../../coordinator/ledger.ts";
import { channelLog, repository } from "./channel-log.ts";

function fixture(t: TestContext) {
	const home = realpathSync(mkdtempSync(join(tmpdir(), "channel-log-")));
	mkdirSync(join(home, "github-loop"));
	const ledger = new Ledger(join(home, "tasks.sqlite"), "owner", home, true);
	const binding = { owner: ledger.owner, botId: "bot", projectId: "project", repository };
	const target = { root: ledger.view().root, ...binding };
	writeFileSync(join(home, "github-loop", "config.json"), JSON.stringify({ ...binding, enabled: true }));
	const db = new DatabaseSync(join(home, "github-loop", "events.sqlite"));
	t.after(() => {
		db.close();
		ledger.db.close();
		rmSync(home, { recursive: true, force: true, maxRetries: 4 });
	});
	db.exec(`CREATE TABLE meta(k TEXT PRIMARY KEY, v TEXT); CREATE TABLE inbox(item TEXT, decision TEXT, sent INTEGER, handled INTEGER);
	CREATE TABLE jobs(issue INTEGER PRIMARY KEY,value TEXT); CREATE TABLE history(at INTEGER, issue INTEGER, phase TEXT, value TEXT);`);
	db.prepare("INSERT INTO meta VALUES('channelBinding',?)").run(JSON.stringify(binding));
	function event(number: number, choice?: string, kind = "issue", action = "updated", handled = !!choice) {
		return db
			.prepare("INSERT INTO inbox VALUES(?,?,1,?)")
			.run(
				JSON.stringify({ number, kind, action }),
				choice ? JSON.stringify({ action: choice, note: "private" }) : null,
				Number(handled),
			).lastInsertRowid;
	}
	const job = (issue: number, value: object) =>
		db.prepare("INSERT OR REPLACE INTO jobs VALUES(?,?)").run(issue, JSON.stringify({ issue, ...value }));
	return { ledger, target, db, event, job, read: () => channelLog(home, target) };
}

test("真实 Ledger 的 book.data 归属及自动任务回报与运行记录一致", (t) => {
	const { ledger, target, job, read } = fixture(t);
	const request = "request-20";
	ledger.accept(
		target.owner,
		target.root,
		{
			kind: "assign",
			request,
			text: "任务",
			issues: "20",
			write: true,
			target: { id: target.projectId, name: "Project", bot: { id: target.botId, name: "Bot" } },
		},
		{ request, base: "a".repeat(40), paths: ["docs/test.md"] },
	);
	const ticket = ledger.claim()!;
	job(20, { task: ticket.id, worker: ticket.worker, request, round: ticket.round, phase: "working" });
	assert.equal(read().jobs[0].state, "执行中");
	assert.ok(ledger.settle(ticket, { text: "private-report", failed: false, submission: "one" }));
	ledger.flush();
	const log = read();
	assert.equal(log.jobs[0].report, "已回报");
	assert.doesNotMatch(JSON.stringify(log), /private-report/);
	ledger.db.exec(`UPDATE book SET data=json_set(data,'$.owner','another') WHERE id=1`);
	assert.throws(read, /归属/);
});

test("同号 Issue 后续处理不能替评论或其他独立审查解除暂缓", (t) => {
	const { event, job, read } = fixture(t);
	for (const kind of ["comment", "pr", "review", "commit", "ci", "outage"]) event(20, "hold", kind);
	event(20, "hold");
	assert.equal(read().pending, 7);
	event(20, "dismiss");
	assert.equal(read().pending, 6);
	event(20, "assign");
	job(20, { phase: "working", key: 10 });
	assert.equal(read().pending, 6);
	for (const row of read().events.filter((row) => row.pending)) {
		assert.notEqual(row.kind, "Issue");
		assert.equal(row.result, "待人工决策");
	}
});

test("暂缓需人工决策，保留最近 30 条之外的所有未解事项，后续有效决定才解除", (t) => {
	const { db, event, job, read } = fixture(t);
	event(20, "hold");
	for (let i = 1; i <= 12; i++) event(i);
	for (let i = 1; i <= 35; i++) event(30 + i, "dismiss");
	event(20, "dismiss", "comment");
	event(20, "assign", "issue", "updated", false);
	const failed = event(20, "assign");
	db.prepare("INSERT INTO meta VALUES(?, '3')").run(`command-${failed}`);
	const unresolved = read();
	assert.equal(unresolved.pending, 13);
	assert.equal(unresolved.events.filter((r) => r.pending).length, 13);
	assert.equal(unresolved.events.at(-1)?.result, "待人工决策");
	assert.doesNotMatch(JSON.stringify(unresolved), /private/);
	event(20, "assign");
	assert.equal(read().pending, 12);
	event(21, "hold");
	job(21, { phase: "queued", key: 100 });
	assert.equal(read().pending, 13);
	job(21, { phase: "working" });
	assert.equal(read().pending, 13);
	job(21, { phase: "working", key: 100 });
	assert.equal(read().pending, 12);
	event(22, "hold", "blocked");
	job(22, { phase: "blocked", key: 1 });
	assert.equal(read().pending, 13);
	event(22, "dismiss");
	assert.equal(read().events[1].result, "待人工决策");
	assert.equal(read().pending, 13);
	event(22, "resume", "blocked");
	assert.equal(read().events[2].result, "已解除");
	event(23, "hold", "candidate");
	job(23, { phase: "blocked", key: 1 });
	assert.equal(read().pending, 13);
	job(23, { phase: "shipping", key: 1 });
	assert.equal(read().events[0].result, "已解除");
	assert.equal(read().pending, 12);
});

test("调度等待原因只显示白名单原文，未建树时也可见且不泄露任意文本", (t) => {
	const { job, read } = fixture(t);
	// Before any task, worktree or session exists the queued job still carries its real wait reason.
	for (const reason of [
		"同一 Issue 已有任务，等待原任务释放",
		"同一文件已有任务，等待原任务释放",
		"两项并行任务尚未释放",
		"手工任务仍占用资源或缺少安全放行依据",
	]) {
		job(30, { phase: "queued", round: 1, request: "request-30", reason });
		const row = read().jobs[0];
		assert.equal(row.phase, "排队");
		assert.equal(row.gate, reason);
		assert.equal(row.task, undefined);
		assert.equal(row.steps.length, 0);
	}
	for (const reason of ["private-free-text", "同一 Issue 已有任务，等待原任务释放 extra", ""]) {
		job(30, { phase: "queued", round: 1, request: "request-30", reason });
		const log = read();
		assert.equal(log.jobs[0].phase, "排队");
		assert.equal("gate" in log.jobs[0], false);
		assert.doesNotMatch(JSON.stringify(log), /private-free-text/);
	}
	job(30, { phase: "working", round: 1, request: "request-30", reason: "同一 Issue 已有任务，等待原任务释放" });
	assert.equal("gate" in read().jobs[0], false);
});

test("PR 门禁、回报时间和判断依据只来自固定枚举和脱敏字段", (t) => {
	const { db, ledger, target, job, read } = fixture(t);
	const request = "request-40";
	ledger.accept(
		target.owner,
		target.root,
		{
			kind: "assign",
			request,
			text: "任务",
			issues: "40",
			write: true,
			target: { id: target.projectId, name: "Project", bot: { id: target.botId, name: "Bot" } },
		},
		{ request, base: "a".repeat(40), paths: ["docs/a.md", "docs/b.md", "docs/c.md"] },
	);
	const ticket = ledger.claim()!;
	const task = ticket.id;
	for (const [reason, gate] of [
		["等待 GitHub 要求的审查", "待审查"],
		["等待当前提交的检查", "等 CI"],
		["等待指定工作流的全部检查", "等 CI"],
		["报告正文 private-reason", "PR 门禁"],
	]) {
		job(40, { task, worker: ticket.worker, request, round: ticket.round, phase: "shipping", reason });
		const log = read();
		assert.equal(log.jobs[0].gate, gate);
		assert.doesNotMatch(JSON.stringify(log), /private-reason/);
	}
	job(40, { task, worker: ticket.worker, request, round: ticket.round, phase: "working", reason: "private-ignored" });
	const working = read();
	assert.equal("gate" in working.jobs[0], false);
	assert.doesNotMatch(JSON.stringify(working), /private-ignored/);
	assert.ok(ledger.settle(ticket, { text: "private-report", failed: false, submission: "one" }));
	ledger.flush();
	job(40, {
		task,
		worker: ticket.worker,
		request,
		round: ticket.round,
		phase: "shipping",
		reason: "等待 GitHub 要求的审查",
	});
	const shipped = read();
	assert.equal(shipped.jobs[0].gate, "待审查");
	assert.equal(shipped.jobs[0].task, task);
	assert.ok((shipped.jobs[0].reportedAt ?? 0) > 0);
	assert.equal(shipped.jobs[0].report, "已回报");
	assert.doesNotMatch(JSON.stringify(shipped), /private-report/);
	db.prepare("INSERT INTO inbox(item,decision,sent,handled) VALUES(?,?,1,1)").run(
		JSON.stringify({ kind: "issue", number: 41, action: "updated", data: { state: "open" } }),
		JSON.stringify({ action: "assign", note: "private-note", paths: ["a.ts", "b.ts", "c.ts"] }),
	);
	const assign = read().events.find((row) => row.number === 41)!;
	assert.equal(assign.basis, "Issue 开放，核准范围 3 个文件");
	assert.doesNotMatch(JSON.stringify(assign), /private-note/);
	db.prepare("INSERT INTO inbox(item,decision,sent,handled) VALUES(?,?,1,1)").run(
		JSON.stringify({
			kind: "candidate",
			number: 42,
			data: { state: "open", review: { decision: "pass", note: "private-review" }, checks: ["a", "b"] },
		}),
		JSON.stringify({ action: "hold", note: "private-hold" }),
	);
	const candidate = read().events.find((row) => row.number === 42)!;
	assert.equal(candidate.basis, "独立审查通过，2 项检查");
	assert.doesNotMatch(JSON.stringify(candidate), /private/);
});

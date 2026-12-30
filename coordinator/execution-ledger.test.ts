// 本地问题「Mio 执行会话、原地返工与项目暂停」。node --test coordinator/execution-ledger.test.ts
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/cli.mjs#L59-L66
// 复用 pause / resume 的持久开关。只在临时目录创建两条独立的 SQLite 连接，模拟监听和服务错时读写。
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { bindingReason, Ledger, pausedReason } from "./ledger.ts";

function fixture(t: TestContext) {
	const home = realpathSync(mkdtempSync(join(tmpdir(), "mio-ledger-")));
	const repo = join(home, "project");
	mkdirSync(repo);
	mkdirSync(join(home, "github-loop"));
	const file = join(home, "github-loop", "config.json");
	const owner = "owner";
	const target = { id: randomUUID(), name: "Project", bot: { id: randomUUID(), name: "Bot" } };
	const grant = { owner, botId: target.bot.id, projectId: target.id, repository: "lmy414/RoamBlocks" };
	const enable = (enabled: boolean) => writeFileSync(file, JSON.stringify({ ...grant, enabled }));
	enable(true);
	const open = () => new Ledger(join(home, "tasks.sqlite"), owner, repo, true);
	const planner = open();
	const service = open();
	t.after(() => {
		service.db.close();
		planner.db.close();
		rmSync(home, { recursive: true, force: true });
	});
	const { root } = planner;
	const request = randomUUID();
	const job = { request, base: "a".repeat(40), paths: ["docs/a.md"] };
	const order = { kind: "assign" as const, target, write: true, text: "change", issues: "1", request };
	const send = () => planner.accept(owner, root, order, job);
	return { owner, root, enable, file, open, planner, service, order, job, send };
}

test("pause survives restart and releases capacity without dropping a queued assignment", (t) => {
	const { owner, root, planner, service, open, enable, send, order, file } = fixture(t);
	send();
	send();
	assert.equal(service.read().tasks.length, 1);
	const interrupted = service.claim()!;
	enable(false);
	const restarted = open();
	try {
		restarted.park(interrupted);
		assert.equal(restarted.claim(), undefined);
		const waiting = planner.read().tasks[0];
		assert.equal(waiting.state, "queued");
		assert.equal(waiting.steps.at(-1)?.text, pausedReason);
		assert.equal(waiting.worker, interrupted.worker);
		assert.equal(waiting.assignedAt, interrupted.assignedAt);
		assert.throws(() => restarted.verifyProject(interrupted), /暂停/);
		const other = { ...order.target, id: randomUUID(), bot: { ...order.target.bot, id: randomUUID() } };
		planner.accept(owner, root, { ...order, issues: "2", request: randomUUID(), target: other });
		assert.equal(restarted.claim()?.projectId, other.id);
		planner.accept(owner, root, { kind: "chat", request: randomUUID(), text: "hello" });
		assert.equal(restarted.read().turns[0].input, "hello");
		rmSync(file);
		assert.equal(restarted.claim(), undefined);
		enable(true);
		const resumed = restarted.claim()!;
		assert.equal(resumed.id, interrupted.id);
		assert.equal(resumed.worker, interrupted.worker);
		assert.equal(resumed.round, 1);
	} finally {
		restarted.db.close();
	}
});

test("a late report stays blocked and cannot schedule review, acceptance or a retry", (t) => {
	const { owner, root, planner, service, enable, send, order, job } = fixture(t);
	send();
	const task = service.claim()!;
	const session = randomUUID();
	const room = { session, phase: "active" as const };
	service.updateDelivery(task, { room, base: job.base, branch: "test", head: "b".repeat(40) }, "running");
	enable(false);
	const report = { text: pausedReason + "\nlate", failed: false, submission: "one" };
	assert(service.settle(task, report));
	assert(!service.settle(task, report));
	service.flush();
	const status = planner.read();
	const blocked = status.tasks[0];
	assert.equal(blocked.state, "blocked");
	assert.equal(blocked.failed, true);
	assert.equal(blocked.report, report.text);
	assert.equal(blocked.delivery?.room?.session, session);
	assert.equal(blocked.delivery?.room?.phase, "resting");
	assert.deepEqual(status.turns, []);
	assert.deepEqual(status.messages, []);
	const revision = { ...order, kind: "revise" as const, task: task.id, round: 1, request: randomUUID() };
	assert.throws(() => planner.accept(owner, root, revision, job), /暂停/);
	assert.throws(() => planner.accept(owner, root, { ...revision, kind: "accept" }, job), /暂停/);
	assert.equal(planner.read().requests[revision.request], undefined);
	enable(true);
	assert.throws(() => planner.accept(owner, root, revision, { ...job, paths: ["docs/other.md"] }));
	planner.accept(owner, root, revision, job);
	planner.accept(owner, root, revision, job);
	const retry = service.claim()!;
	assert.equal(retry.round, 2);
	assert.equal(retry.worker, task.worker);
	assert.equal(retry.delivery?.room?.session, session);
	assert(!service.settle(task, report));
	assert.throws(() => service.updateDelivery(retry, { room: { ...room, session: randomUUID() } }, "wrong"), {
		message: bindingReason,
	});
	assert.throws(() => service.updateDelivery(retry, { room: undefined }, "lost"), { message: bindingReason });
	assert.equal(service.verifyProject(retry).delivery?.room?.session, session);
});

test("pause before acceptance, evidence attachment or retirement holds the original checkout", (t) => {
	const { owner, root, service, planner, enable, job, send } = fixture(t);
	send();
	const task = service.claim()!;
	const session = randomUUID();
	const head = "b".repeat(40);
	const room = { session, phase: "active" as const };
	service.updateDelivery(task, { room, head, branch: "test", base: job.base }, "running");
	assert(service.settle(task, { text: "done", failed: false, submission: "one" }));
	const command = { kind: "accept" as const, request: randomUUID(), task: task.id, round: 1, text: "proof" };
	enable(false);
	assert.throws(() => planner.attachEvidence(task, head, "c".repeat(40)), /暂停/);
	assert.throws(() => planner.accept(owner, root, command, job), /暂停/);
	assert.equal(service.read().tasks[0].state, "review");
	enable(true);
	planner.accept(owner, root, command, job);
	service.updateDelivery(task, { pr: 1, merged: "d".repeat(40) }, "fixture");
	const checked = service.read().tasks[0];
	enable(false);
	service.retire(checked, true, Date.now());
	assert.throws(() => service.updateDelivery(task, { released: true }, "stale"), /暂停/);
	assert.deepEqual(planner.read().tasks[0], checked);
});

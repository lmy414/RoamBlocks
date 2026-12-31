// 本地问题「Mio 执行会话、原地返工与项目暂停」。基线为 lmy414/RoamBlocks@50114265e6064c397b70e234f0c82daf662d47eb。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/github-loop/operations.mjs#L271-L412
// start/revise 分开写账和唤醒。沿用同一 Ledger.accept、request、worker 和轮次，测试也用独立连接。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/coordinator/service.ts#L110-L166
// wake 以前直接恢复所有 running。Service、Ledger、Sessions 和 Deliveries 现在按项目重读 cli.mjs:pause 的原授权。
// TaskTrees.prepare 缺登记会新建。返工只用 inspect，按原绑定复核，遗漏时保留现场。原有提交和回收检查不降级。
// 复用 loop.test.ts 的临时 Git、SQLite 和模拟模型。node --test coordinator/execution.test.ts coordinator/loop.test.ts
// 集成依据同一基线 host.ts:ensure / service.ts:run / agent.ts:openActor / sessions.ts:action。
// https://github.com/lmy414/RoamBlocks/blob/50114265e6064c397b70e234f0c82daf662d47eb/coordinator/agent.ts#L106-L279
// 复用 Pi Durable 1.11.0 Conversation.configure、entries 和 submissionByRequest，保留原对话与工具权限。
// 角色和用量直接使用本期 roles.ts 与 UsageStore。以同一任务验证独立选型、预算、重放和 CLI 查询。
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import {
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { createModels, fauxAssistantMessage, fauxProvider, fauxText, fauxToolCall } from "@earendil-works/pi-ai";
import { git } from "../plugins/roamblocks-bunny/worktree.ts";
import {
	type ExecutorPolicy,
	executorScope,
	type RoomPort,
	type RoomRequest,
	usageCall,
} from "../plugins/roamblocks-home/task-wire.ts";
import { actorSources, openActor } from "./agent.ts";
import { mioBadge } from "./attribution.ts";
import { bindingReason, Ledger, pausedReason, type Task, taskTreeId } from "./ledger.ts";
import { Service } from "./service.ts";
import { checkExecutionBudget, ExecutionBudget } from "./sessions.ts";
import { UsageStore } from "./usage.ts";
import { main as queryUsage } from "./usage-cli.ts";

const owner = "owner";
const project = () => ({ id: randomUUID(), name: "Demo", bot: { id: randomUUID(), name: "Bot" } });
const report = (text: string, failed = false) => ({ report: { text, failed, submission: randomUUID() } });

async function fixture(t: TestContext, policy?: ExecutorPolicy, configured = false) {
	const data = realpathSync(mkdtempSync(join(tmpdir(), "mio-execution-")));
	const dir = join(data, "roamblocks");
	mkdirSync(dir);
	const repo = join(data, "repo");
	const target = project();
	const config = join(dir, "github-loop", "config.json");
	mkdirSync(join(dir, "github-loop"));
	const grant = (enabled: boolean) => {
		const binding = { owner, projectId: target.id, botId: target.bot.id, enabled, repository: "lmy414/RoamBlocks" };
		writeFileSync(config, JSON.stringify(binding));
	};
	grant(true);
	mkdirSync(join(repo, "docs"), { recursive: true });
	mkdirSync(join(repo, "scripts"));
	copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(repo, "scripts/guard.mjs"));
	writeFileSync(join(repo, "docs/a.md"), "one\n");
	writeFileSync(join(repo, "docs/b.md"), "one\n");
	await git(repo, "init", "-q", "-b", "main");
	await git(repo, "add", ".");
	await git(repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base");
	const base = (await git(repo, "rev-parse", "HEAD")).trim();
	await git(repo, "update-ref", "refs/remotes/origin/main", base);

	const faux = fauxProvider({ tokensPerSecond: 0 });
	const models = createModels();
	models.setProvider(faux.provider);
	const m = faux.getModel();
	const source = { models, ref: { provider: m.provider, modelId: m.id } };
	const calls: RoomRequest[] = [];
	const sessions = new Map<number, string>();
	const ledger = new Ledger(join(dir, "tasks.sqlite"), owner, repo, true);
	function open(): Service {
		return new Service(
			dir,
			repo,
			owner,
			configured ? undefined : source,
			async (request) => {
				calls.push(request);
				if (request.op === "create") return { session: sessions.get(request.issue) ?? randomUUID() };
				return lab.port(request);
			},
			policy,
			configured ? actorSources(data) : undefined,
		);
	}
	const lab: { port: RoomPort; service: Service } = {
		port: async () => report("blocked", true),
		service: open(),
	};
	t.after(async () => {
		await lab.service.close();
		ledger.db.close();
		rmSync(data, { recursive: true, force: true });
	});
	const assign = (issue = "1", path = "docs/a.md") => {
		const request = randomUUID();
		const order = { kind: "assign" as const, request, text: "edit " + path, issues: issue, target, write: true };
		const automation = { request, paths: [path], base };
		const submit = () => ledger.accept(owner, ledger.root, order, automation);
		submit();
		submit();
		return automation;
	};
	const revise = (task: Task) => {
		const request = task.delivery!.automation!.request + "-" + task.round;
		const command = { kind: "revise" as const, request, task: task.id, text: "retry", round: task.round, target };
		ledger.accept(owner, ledger.root, command, task.delivery!.automation);
		ledger.accept(owner, ledger.root, command, task.delivery!.automation);
	};
	const restart = async () => {
		await lab.service.close();
		lab.service = open();
	};
	const run = async () => {
		lab.service.wake();
		await Promise.all(lab.service.running);
		return ledger.read().tasks[0];
	};
	return { dir, repo, target, grant, ledger, calls, lab, faux, source, sessions, assign, revise, restart, run };
}

// #38. Use Journal.bindInbox at 55e24491 plus flow.mjs:decisions/assignment in this branch.
// Keep the event journal one commit behind Ledger.accept for both dispatch and revision.
test("planner grants survive journal lag but reject lost authorization on restart, revision and write", async (t) => {
	const f = await fixture(t);
	const { dir, target, repo, ledger, calls, lab } = f;
	const load = createRequire(import.meta.url);
	const { Journal, repoName } = load("../github-loop/journal.mjs");
	const { assignment, decisions } = load("../github-loop/flow.mjs");
	const { issueIdentity } = load("../github-loop/events.mjs");
	const write = (file: string, value: unknown) => writeFileSync(join(dir, file), JSON.stringify(value));
	const binding = { owner, botId: target.bot.id, projectId: target.id, repository: repoName };
	const rule = { kind: "defect", label: "fix", goal: "repair", acceptance: "verified", paths: ["docs/a.md"] };
	const grant = { ...binding, enabled: true, planner: { enabled: true, rules: [rule] } };
	const config = (patch = {}) => write("github-loop/config.json", { ...grant, ...patch });
	const contacts = (folder: string) =>
		write("contacts.json", {
			owner,
			bots: [{ ...target.bot, face: "0", projects: [{ id: target.id, folder }] }],
		});
	write("owner.json", { owner });
	contacts(repo);
	config();
	const journal = new Journal(join(dir, "github-loop/events.sqlite"));
	try {
		journal.bindInbox(grant);
		const data = { number: 38, state: "open", updated_at: new Date().toISOString(), labels: [{ name: rule.label }] };
		const event = { id: issueIdentity(data), kind: "issue", number: 38, data, channel: "github", source: repoName };
		journal.store([event], { ready: true, open: { 38: event } });
		await decisions(journal, { authority: () => grant });
		const job = journal.job(38);
		assert.equal(job.phase, "queued");
		const base = (await git(repo, "rev-parse", "HEAD")).trim();
		const automation = { request: job.request, paths: job.paths, base, assignment: assignment(job) };
		const order = {
			kind: "assign" as const,
			target,
			write: true,
			text: "approved\n" + job.brief,
			issues: "38",
			request: job.request,
		};
		const send = (a = automation) => ledger.accept(owner, ledger.root, order, a);
		assert.throws(() => send({ ...automation, assignment: undefined }), /暂停/);
		assert.throws(() => send({ ...automation, paths: ["docs/b.md"] }), /暂停/);
		config({ planner: { enabled: true, rules: [] } });
		assert.throws(() => send(), /暂停/);
		assert.deepEqual(ledger.read().tasks, []);
		config();
		send();
		send();
		const original = ledger.claim()!;
		assert.equal(original.delivery?.automation?.assignment, automation.assignment);
		config({ enabled: false });
		config({ planner: { enabled: true, rules: [{ ...rule, paths: ["docs/b.md"] }] } });
		await f.restart();
		assert.equal((await f.run()).state, "queued");
		assert.throws(() => send(), /暂停/);
		f.grant(true);
		assert.equal(ledger.claim(), undefined);
		config();
		contacts(dir);
		assert.equal(ledger.claim(), undefined);
		contacts(repo);
		for (const key of ["channelBinding", "privateListenerV1", "mioPlannerV1"]) {
			journal.set(key, { ...binding, botId: randomUUID() });
			assert.equal(ledger.claim(), undefined);
			journal.set(key, binding);
		}
		assert.equal(calls.length, 0);
		assert.deepEqual(lab.service.deliveries.trees.list(), []);
		const first = await f.run();
		assert.equal(first.id, original.id);
		assert.equal(first.worker, original.worker);
		const session = first.delivery!.room!.session;
		assert.ok(session);
		assert.deepEqual(
			calls.map((r) => r.op),
			["create", "run"],
		);
		const revising = { ...job, phase: "revise", task: first.id, worker: first.worker, session, base };
		journal.save(revising);
		config({ planner: { enabled: true, rules: [] } });
		assert.throws(() => f.revise(first), /暂停/);
		config();
		f.revise(first);
		journal.db.prepare("UPDATE inbox SET handled=0 WHERE rowid=?").run(job.key);
		assert.equal(ledger.claim(), undefined);
		journal.db.prepare("UPDATE inbox SET handled=1 WHERE rowid=?").run(job.key);
		journal.save({ ...revising, session: randomUUID() });
		assert.equal(ledger.claim(), undefined);
		journal.save(revising);
		let revoked = false;
		lab.port = async (req) => {
			assert.equal(req.session, session);
			assert.equal(req.assignment, automation.assignment);
			assert.equal(req.round, 2);
			assert.equal(req.restore, true);
			config({ planner: { enabled: true, rules: [] } });
			const change = { op: "change" as const, path: rule.paths[0], before: "one", after: "two" };
			assert.throws(() => lab.service.sessions!.action(session, 2, change), /暂停/);
			assert.equal(readFileSync(join(req.folder, change.path), "utf8"), "one\n");
			revoked = true;
			return report("late");
		};
		await f.restart();
		const second = await f.run();
		assert.equal(revoked, true, second.report);
		assert.equal(second.state, "blocked");
		assert.match(second.report!, /暂停/);
		assert.equal(second.writes, undefined);
		assert.equal(second.delivery?.room?.session, session);
		assert.equal(ledger.read().tasks.length, 1);
		assert.throws(() => f.revise(second), /暂停/);
	} finally {
		journal.close();
	}
});

test("native rounds retain worker, tree and session, select by session and block a changed receipt", async (t) => {
	const choices = new Map<string, string>();
	const scopes: string[] = [];
	const f = await fixture(t, {
		async selectModel(scope, readOffers) {
			const [provider] = await readOffers();
			assert.equal(provider.name, "local");
			scopes.push([scope.role, scope.projectId, scope.botId, scope.task, scope.worker, scope.session].join("/"));
			return { provider: "local", model: choices.get(scope.session) ?? "initial", thinking: "high" };
		},
		authorize: (_scope, model) => model?.provider === "local",
	});
	const { lab, ledger, target, calls } = f;
	lab.port = async (request) => {
		const { session, round } = request;
		if (request.op === "offers") {
			const models = ["initial", "different"].map((model) => ({ model, reasoning: true }));
			return { session, offers: [{ provider: "provider-id", name: "local", models }] };
		}
		assert.equal(request.op, "run");
		assert.equal(request.automated, true);
		assert.equal(request.restore, round > 1);
		assert.equal(request.model?.model, round === 1 ? "initial" : "different");
		const edit = {
			op: "change" as const,
			path: "docs/a.md",
			before: round === 1 ? "one" : "two",
			after: round === 1 ? "two" : "three",
		};
		assert.throws(() => lab.service.sessions!.action(session!, round, { ...edit, path: "docs/b.md" }));
		assert.throws(() => lab.service.sessions!.action(session!, round - 1, edit));
		lab.service.sessions!.action(session!, round, edit);
		return report("done");
	};
	const job = f.assign();
	const first = await f.run();
	assert.equal(first.state, "review", first.report);
	assert.equal(first.delivery?.automation?.request, job.request);
	const room = first.delivery!.room!;
	assert.equal(room.phase, "resting");
	const tree = lab.service.deliveries.trees.get(taskTreeId(first.id))!;
	assert.equal(ledger.read().tasks.length, 1);
	assert.equal(ledger.view().tasks[0].delivery?.room?.session, room.session);
	assert.equal(lab.service.deliveries.canCheck(first), false);
	choices.set(room.session!, "different");
	await f.restart();
	f.revise(first);
	const second = await f.run();
	assert.equal(second.state, "review", second.report);
	assert.equal(second.id, first.id);
	assert.equal(second.round, 2);
	assert.equal(second.worker, first.worker);
	assert.equal(second.delivery?.room?.session, room.session);
	assert.equal(second.delivery?.branch, tree.branch);
	assert.notEqual(second.delivery?.head, first.delivery?.head);
	assert.equal(readFileSync(join(tree.folder, "docs/a.md"), "utf8"), "three\n\n" + mioBadge + "\n");
	assert.equal(readFileSync(join(f.repo, "docs/a.md"), "utf8"), "one\n");
	const expected = ["executor", target.id, target.bot.id, first.id, first.worker, room.session].join("/");
	assert.deepEqual(scopes, [expected, expected]);
	assert.deepEqual(
		calls.map((x) => x.op),
		["create", "offers", "run", "offers", "run"],
	);
	assert(calls.every((x) => x.folder === tree.folder));
	assert.deepEqual(ledger.view().messages, []);

	f.grant(false);
	assert.throws(() => f.revise(second), /暂停/);
	assert.throws(() => ledger.attachEvidence(second, second.delivery!.head!, "a".repeat(40)), /暂停/);
	assert.throws(() =>
		ledger.accept(
			owner,
			ledger.root,
			{ kind: "accept", task: second.id, request: randomUUID(), text: "ok", round: 2 },
			job,
		),
	);
	f.grant(true);
	f.revise(second);
	ledger.db.prepare("UPDATE book SET data=json_set(data,'$.tasks[0].delivery.room.session',?)").run(randomUUID());
	const blocked = await f.run();
	assert.equal(blocked.state, "blocked");
	assert.equal(blocked.report, bindingReason);
	assert.equal(calls.length, 5);
	assert(existsSync(tree.folder));
	assert(!existsSync(join(f.dir, first.worker + ".sqlite")));
});

test("late result after pause cannot commit, wake or occupy an unrelated worker or chat", async (t) => {
	const f = await fixture(t);
	const { ledger, lab, calls, grant } = f;
	const standby = Promise.withResolvers<void>();
	const entered = Promise.withResolvers<RoomRequest>();
	lab.port = async (request) => {
		if (request.issue === 2) return report("independent", true);
		lab.service.sessions!.action(request.session!, 1, {
			op: "change",
			path: "docs/a.md",
			before: "one",
			after: "draft",
		});
		entered.resolve(request);
		await standby.promise;
		return report("late evidence");
	};
	f.assign();
	lab.service.wake();
	const [working] = lab.service.running;
	try {
		const request = await Promise.race([entered.promise, working.then(() => assert.fail("worker did not start"))]);
		grant(false);
		assert.throws(() => lab.service.sessions!.action(request.session!, 1, { op: "read", path: "docs/a.md" }), /暂停/);
		assert.throws(() => f.assign("3", "docs/b.md"), /暂停/);
		f.faux.setResponses([fauxAssistantMessage([fauxText("still here")])]);
		lab.service.command(owner, ledger.root, { kind: "chat", request: randomUUID(), text: "hello" });
		lab.service.command(owner, ledger.root, {
			kind: "assign",
			request: randomUUID(),
			target: project(),
			text: "independent",
			issues: "2",
			write: true,
		});
		await Promise.all([...lab.service.running].filter((job) => job !== working));
		assert.equal(ledger.read().tasks[1].report, "independent");
		assert(ledger.read().messages.some((m) => m.text === "still here"));
		assert.equal(ledger.read().tasks[0].state, "running");
	} finally {
		standby.resolve();
		await working;
	}
	const late = ledger.read().tasks[0];
	assert.equal(late.state, "blocked");
	assert.equal(late.report, pausedReason + "\nlate evidence");
	assert.equal(late.delivery?.head, undefined);
	assert.equal(late.delivery?.room?.phase, "resting");
	const tree = lab.service.deliveries.trees.get(taskTreeId(late.id))!;
	assert.equal((await git(tree.folder, "rev-parse", "HEAD")).trim(), tree.base);
	assert.equal(readFileSync(join(tree.folder, "docs/a.md"), "utf8"), "draft\n\n" + mioBadge + "\n");
	await f.restart();
	await f.run();
	assert.equal(calls.length, 4);
	assert.throws(() => f.revise(late), /暂停/);
});

test("paused restart parks the old round until explicit resume and never recreates a missing tree", async (t) => {
	const f = await fixture(t);
	const { ledger, lab, grant, calls } = f;
	f.assign();
	const interrupted = ledger.claim()!;
	grant(false);
	await f.restart();
	const parked = await f.run();
	assert.equal(parked.state, "queued");
	assert.equal(parked.assignedAt, interrupted.assignedAt);
	assert.equal(ledger.claim(), undefined);
	assert.equal(lab.service.running.size, 0);
	assert.deepEqual(calls, []);
	assert.deepEqual(lab.service.deliveries.trees.list(), []);
	grant(true);
	const original = await f.run();
	assert.equal(original.state, "blocked");
	assert.equal(original.worker, interrupted.worker);
	assert.equal(original.round, 1);
	const id = taskTreeId(original.id);
	const tree = lab.service.deliveries.trees.get(id)!;
	assert.equal(calls.length, 2);
	f.revise(original);
	ledger.db.prepare("DELETE FROM bunny_worktrees WHERE id=?").run(id);
	const blocked = await f.run();
	assert.equal(blocked.report, bindingReason);
	assert.equal(blocked.state, "blocked");
	assert.equal(calls.length, 2);
	assert.equal(lab.service.deliveries.trees.get(id), undefined);
	assert(existsSync(tree.folder));
});

test("pause while checking the budget and a denial after resume never submit a model turn", async (t) => {
	const policy: ExecutorPolicy = {};
	const f = await fixture(t, policy);
	f.lab.port = async (request) => {
		assert.equal(request.op, "offers");
		const model = { model: "pinned", reasoning: false };
		return {
			session: request.session,
			offers: [{ provider: "provider-id", name: "local", models: [model] }],
			currentModel: { provider: "provider-id", model: model.model, thinking: "off" },
		};
	};
	policy.authorize = async ({ session, round }, model) => {
		assert.equal(model?.providerId, "provider-id");
		assert.equal(model?.model, "pinned");
		assert.throws(() => f.lab.service.sessions!.action(session, round, { op: "list", path: "" }), /授权过期/);
		f.grant(false);
		return true;
	};
	f.assign();
	const first = await f.run();
	assert.equal(first.state, "blocked");
	assert.equal(first.report, pausedReason);
	assert.equal(first.delivery?.room?.phase, "resting");
	f.grant(true);
	policy.authorize = () => false;
	f.revise(first);
	const second = await f.run();
	assert.match(second.report!, /预算/);
	assert.equal(second.delivery?.room?.session, first.delivery?.room?.session);
	assert.deepEqual(
		f.calls.map((req) => req.op),
		["create", "offers", "offers"],
	);
});

test("host policy binds two Pi sessions, original revision and CLI costs to the same ledger", async (t) => {
	const f = await fixture(t, undefined, true);
	const { dir, target, ledger, lab, sessions } = f;
	const first = randomUUID();
	const second = randomUUID();
	sessions.set(1, first);
	sessions.set(2, second);
	const model = (name: string) => ({ provider: "local", model: name, thinking: "high" });
	const configure = (choice: string) => {
		const models = {
			roles: { main: model("chat"), listener: model("watch"), reviewer: model("audit") },
			projects: { [target.id]: { executor: model("default") } },
			sessions: { [first]: { executor: model(choice) }, [second]: { executor: model("b") } },
			allowed: ["default", "a", "b", "revised"].map((name) => ({ provider: "local", model: name })),
			autoSelect: { enabled: true },
		};
		writeFileSync(join(dir, "config.json"), JSON.stringify({ models }));
	};
	configure("a");
	const jobs = [f.assign(), f.assign("2", "docs/b.md")].map(({ request }) => {
		const task = ledger.read().tasks.find((row) => row.delivery?.automation?.request === request)!;
		return { task: task.id, worker: task.worker, projectId: target.id };
	});
	const runs: string[] = [];
	lab.port = async (req) => {
		const { session, round, issue } = req;
		assert.equal(session, sessions.get(issue));
		assert.equal(req.task, jobs[issue - 1].task);
		assert.equal(req.worker, jobs[issue - 1].worker);
		assert.equal(req.project, jobs[issue - 1].projectId);
		assert.equal(req.bot, target.bot.id);
		if (req.op === "offers") {
			const models = ["default", "a", "b", "revised"].map((name) => ({ model: name, reasoning: true }));
			return { session, offers: [{ provider: "p", name: "local", models }] };
		}
		assert.equal(req.op, "run");
		assert.equal(req.model?.providerId, "p");
		assert.equal(req.model?.thinking, "high");
		const approved = lab.service.sessions!.action(session!, round, { op: "check", path: "" });
		assert.equal(JSON.parse(approved).model.model, req.model?.model);
		const scope = executorScope(req, session!, round);
		const sample = {
			...scope,
			entry: round * 2,
			provider: "p",
			model: req.model!.model,
			thinkingLevel: req.model!.thinking,
			usage: {
				input: 3,
				output: 1,
				totalTokens: 4,
				cost: { total: issue === 1 ? 2 : 0, totalFromProvider: issue === 1 },
			},
		};
		const send = (value: typeof sample) => lab.service.sessions!.action(session!, round, usageCall(value));
		assert.throws(() => send({ ...sample, projectId: randomUUID() }));
		assert.throws(() => send({ ...sample, task: jobs[issue === 1 ? 1 : 0].task }));
		assert.throws(() => send({ ...sample, round: round + 1 }));
		assert.equal(send(sample), "ok");
		assert.equal(send(sample), "ok");
		runs.push([issue, round, req.model!.model].join("/"));
		return report("retained", true);
	};
	await f.run();
	assert.deepEqual(runs.sort(), ["1/1/a", "2/1/b"]);
	const [a, b] = ledger.read().tasks;
	assert.equal(a.delivery?.room?.session, first);
	assert.equal(b.delivery?.room?.session, second);
	configure("revised");
	f.revise(a);
	f.grant(false);
	await f.restart();
	assert.equal((await f.run()).state, "queued");
	assert.equal(runs.length, 2);
	f.grant(true);
	const updated = await f.run();
	assert.equal(updated.worker, a.worker);
	assert.equal(updated.delivery?.room?.session, first);
	assert.equal(updated.delivery?.branch, a.delivery?.branch);
	assert.deepEqual(runs, ["1/1/a", "2/1/b", "1/2/revised"]);
	const file = join(dir, "tasks.sqlite");
	const summary = JSON.parse(queryUsage([file, "task", a.id]));
	assert.equal(summary.totals.calls, 2);
	assert.equal(summary.totals.tokens.total, 8);
	assert.equal(summary.totals.cost.billed, 4);
	const other = lab.service.usage.taskSummary(b.id);
	assert.equal(other.totals.calls, 1);
	assert.equal(other.totals.cost.unknownCalls, 1);
	assert.equal(other.totals.pricing.free, 0);
	lab.service.usage.setTaskBudget(b.id, 1);
	f.revise(b);
	await f.run();
	assert.match(ledger.read().tasks[1].report!, /预算/);
	assert.equal(lab.service.usage.holds()[0]?.key, b.id);
	assert.throws(() => lab.service.sessions!.action(second, 2, { op: "list", path: "" }));
	assert.equal(runs.length, 3);
	configure("missing");
	f.revise(updated);
	assert.match((await f.run()).report!, /不可用|不在允许清单/);
	assert.equal(runs.length, 3);
	assert.equal(f.calls.filter((call) => call.op === "create" && call.deferModel).length, 2);
});

// Pi 968e93846beaa5c881d32ed95dd8b7be072e323f providers/contract.ts:ModelInfo and
// pi-ai models.js:calculateCost. Both registries quote the same million-token rates.
const pricedModels = ["unknown", "costly", "fits"].map((model, i) => ({
	model,
	reasoning: false,
	contextWindow: 10000,
	cost: { input: 0, output: [0, 80, 20][i], cacheRead: 0, cacheWrite: 0 },
}));
function configurePrices(dir: string) {
	const allowed = pricedModels.map(({ model }) => ({ model, provider: "local" }));
	writeFileSync(join(dir, "config.json"), JSON.stringify({ models: { allowed, autoSelect: { enabled: true } } }));
	const models = pricedModels.map(({ model, ...entry }) => ({
		...entry,
		id: model,
		name: model,
		maxTokens: 1000,
		input: ["text"],
	}));
	const local = { api: "openai-completions", baseUrl: "http://127.0.0.1:4010/v1", apiKey: "dummy-local", models };
	writeFileSync(join(dir, "../models.json"), JSON.stringify({ providers: { local } }));
}

// #38 · 55e24491 github-loop/flow.mjs:515-518 resumes a queued worker without calling revise.
// Reuse that path for a parked budget check. A worker report with identical wording is still a real failure.
test("budget wait survives polling, restart and pause, then reuses the authorized native round", async (t) => {
	const f = await fixture(t, undefined, true);
	const { lab, ledger, target, calls } = f;
	configurePrices(f.dir);
	const { request } = f.assign();
	const usage = new UsageStore(ledger.db);
	const projectId = target.id;
	usage.setProjectBudget(projectId, 0.3);
	for (const estimate of [0.1, 0.2]) {
		const quote = usage.quote({ projectId, taskId: "other", estimate, quoteId: "other-" + estimate });
		assert.equal(quote.state, "held");
	}
	lab.port = async (req) => {
		if (req.op === "offers")
			return { session: req.session, offers: [{ provider: "p", name: "local", models: pricedModels }] };
		lab.service.sessions!.action(req.session!, req.round, { op: "check", path: "" });
		return report("【阻塞】额度暂被其他调用预留，保留本轮，待结算后复核。", true);
	};
	const first = await f.run();
	assert.equal(first.state, "queued", first.report);
	assert.equal(first.report, undefined);
	assert.ok(first.delivery?.room?.session);
	const load = createRequire(import.meta.url);
	const { step } = load("../github-loop/flow.mjs");
	const { Journal } = load("../github-loop/journal.mjs");
	const journal = new Journal(":memory:");
	t.after(() => journal.close());
	const current = () => ledger.read().tasks[0];
	const job = { issue: 1, phase: "working", task: first.id, worker: first.worker, round: 1, request };
	journal.save(job);
	const poll = () => step(journal, journal.job(1), { current, resume: () => lab.service.wake() });
	// A nonzero balance is insufficient for the cheapest authorized offer.
	usage.cancel("other-0.1");
	const waiting = await f.run();
	assert.equal(waiting.state, "queued", waiting.report);
	await f.restart();
	for (let i = 0; i < 4; i++) await poll();
	assert.deepEqual(current(), waiting);
	assert.deepEqual(journal.job(1), job);
	assert.deepEqual(ledger.read().seen, []);
	assert.deepEqual(usage.holds(), []);
	f.grant(false);
	usage.cancel("other-0.2");
	lab.service.collect();
	await poll();
	assert.deepEqual(current(), waiting);
	f.grant(true);
	await poll();
	await Promise.all(lab.service.running);
	assert.deepEqual(
		calls.map((r) => r.op),
		["create", "offers", "offers", "run"],
	);
	const final = current();
	assert.equal(final.delivery?.room?.session, first.delivery.room.session);
	assert.equal(final.delivery?.branch, first.delivery.branch);
	assert.equal(final.assignedAt, first.assignedAt);
	assert.equal(final.round, 1);
	assert.equal(final.state, "blocked");
	assert.match(final.report!, /额度暂被/);
	await poll();
	assert.equal(journal.job(1).phase, "revise");
});

test("budget wait never masks a hard task limit behind a reserved project budget", () => {
	const ledger = new Ledger(":memory:", owner);
	try {
		const usage = new UsageStore(ledger.db);
		const scope = { projectId: "project", taskId: "task" };
		usage.setProjectBudget(scope.projectId, 1);
		usage.quote({ projectId: scope.projectId, taskId: "other", quoteId: "full", estimate: 1 });
		usage.setTaskBudget(scope.taskId, 0);
		assert.throws(() => checkExecutionBudget(usage, scope), /预算未获准/);
		assert.equal(usage.holds()[0]?.key, scope.taskId);
	} finally {
		ledger.db.close();
	}
});

test("native quote compares candidates, rejects duplicate calls and posts tool and late receipts before pause checks", async (t) => {
	const f = await fixture(t, undefined, true);
	const { lab, ledger, dir, target } = f;
	configurePrices(dir);
	f.assign();
	const task = ledger.read().tasks[0];
	const scope = { taskId: task.id, projectId: target.id };
	const store = lab.service.usage;
	const observer = new UsageStore(ledger.db);
	store.setTaskBudget(task.id, 0.5);
	store.setProjectBudget(target.id, 0.3);
	let checked = false;
	lab.port = async (req) => {
		const { session, round } = req;
		assert.ok(session);
		if (req.op === "offers") return { session, offers: [{ provider: "p", name: "local", models: pricedModels }] };
		assert.equal(req.op, "run");
		assert.equal(req.model?.model, "fits");
		assert.equal(req.model.estimate, 0.2);
		assert.equal(observer.check(scope).task?.reserved, 0);
		const act = (op: "check" | "list") => lab.service.sessions!.action(session, round, { op, path: "" });
		const send = (entry: number, total: number, stopReason: string) => {
			const sample = {
				...executorScope(req, session, round),
				entry,
				provider: "p",
				model: "fits",
				stopReason,
				usage: { input: 2, output: 1, cost: { total, totalFromProvider: true } },
			};
			return lab.service.sessions!.action(session, round, usageCall(sample));
		};
		act("check");
		assert.throws(() => act("check"), /不重复/);
		const other = new ExecutionBudget(observer, ledger, task, "native", session);
		assert.throws(() => other.reserve(0.2), /不重复/);
		other.cancel();
		assert.equal(observer.check(scope).project?.reserved, 0.2);
		assert.equal(observer.check(scope).task?.reserved, 0.2);
		assert.equal(send(2, 0.1, "toolUse"), "ok");
		act("list");
		act("check");
		assert.equal(send(2, 0.1, "toolUse"), "ok");
		assert.equal(observer.check(scope).project?.remaining, 0);
		assert.equal(observer.check(scope).task?.reserved, 0.2);
		assert.throws(() => send(2, 0.2, "toolUse"), /冲突/);
		f.grant(false);
		store.hold("task", task.id, "owner");
		assert.equal(send(5, 0.25, "stop"), "ok");
		assert.equal(send(5, 0.25, "stop"), "ok");
		assert.throws(() => act("check"), /暂停/);
		checked = true;
		return report("late");
	};
	const result = await f.run();
	assert(checked, result.report);
	assert.equal(result.state, "blocked");
	assert.match(result.report!, /暂停/);
	assert.equal(observer.check(scope).project?.reserved, 0);
	assert.equal(observer.check(scope).project?.spent, 0.35);
	assert.equal(observer.taskSummary(task.id).totals.calls, 2);
	assert.equal(observer.holds().find((h) => h.key === task.id)?.reason, "owner");
	assert.deepEqual(
		observer.db
			.prepare("SELECT state FROM usage_quotes")
			.all()
			.map((r) => r.state),
		["settled", "settled"],
	);
});

// #38 · c306e9a4 host.ts:70-76 drops the exception. Use the real ledger on two connections,
// a failed room reply after check, and a real Pi Durable abort with a local faux provider.
test("reserve race native parks only a cancelled reservation and resumes the same room after restart", async (t) => {
	const f = await fixture(t, undefined, true);
	const { lab, ledger, target } = f;
	configurePrices(f.dir);
	f.assign();
	const other = new UsageStore(ledger.db);
	const projectId = target.id;
	other.setProjectBudget(projectId, 0.2);
	let sent = 0;
	lab.port = async (req) => {
		const { session, round } = req;
		if (req.op === "offers") return { session, offers: [{ provider: "p", name: "local", models: pricedModels }] };
		assert.equal(req.op, "run");
		const act = () => lab.service.sessions!.action(session!, round, { op: "check", path: "" });
		if (!req.budgetAttempt) {
			other.quote({ projectId, taskId: "other", estimate: 0.2, quoteId: "racing" });
			assert.throws(act, /暂被/);
			return { session, report: { ...report("cancelled", true).report, aborted: true } };
		}
		act();
		sent++;
		return report("ordinary failure", true);
	};
	const waiting = await f.run();
	assert.equal(waiting.state, "queued", waiting.report);
	assert.equal(waiting.budgetWait?.estimate, 0.2);
	assert.equal(waiting.report, undefined);
	assert.equal(waiting.delivery?.room?.phase, "resting");
	assert.equal(sent, 0);
	assert.deepEqual(ledger.read().seen, []);
	await f.restart();
	assert.deepEqual(await f.run(), waiting);
	other.cancel("racing");
	const resumed = await f.run();
	assert.equal(sent, 1);
	assert.equal(resumed.state, "blocked");
	assert.equal(resumed.report, "ordinary failure");
	assert.equal(resumed.delivery?.room?.session, waiting.delivery?.room?.session);
	assert.equal(resumed.delivery?.branch, waiting.delivery?.branch);
	assert.equal(resumed.worker, waiting.worker);
	assert.equal(resumed.id, waiting.id);
	assert.equal(resumed.round, waiting.round);
	assert.equal(resumed.assignedAt, waiting.assignedAt);
});

test("reserve race native hard denial still cancels and fails", async (t) => {
	const f = await fixture(t, undefined, true);
	configurePrices(f.dir);
	f.assign();
	f.lab.port = async ({ op, session, round, task }) => {
		if (op === "offers") return { session, offers: [{ provider: "p", name: "local", models: pricedModels }] };
		new UsageStore(f.ledger.db).setTaskBudget(task, 0);
		assert.throws(() => f.lab.service.sessions!.action(session!, round, { op: "check", path: "" }), /预算未获准/);
		return { session, report: { ...report("denied", true).report, aborted: true } };
	};
	const denied = await f.run();
	assert.equal(denied.state, "blocked");
	assert.equal(denied.report, "denied");
	assert.equal(denied.budgetWait, undefined);
});

for (const hard of [false, true]) {
	test(`reserve race actor cancels before provider and ${hard ? "fails hard" : "resumes the same round"}`, async (t) => {
		const { lab, target, ledger, run } = await fixture(t);
		ledger.accept(owner, ledger.root, { kind: "assign", request: randomUUID(), text: "inspect", target });
		const task = ledger.read().tasks[0];
		const other = new UsageStore(ledger.db);
		const projectId = target.id;
		other.setProjectBudget(projectId, 0.2);
		const faux = fauxProvider({ tokensPerSecond: 0, models: [{ ...pricedModels[2], id: "fits" }] });
		const models = createModels();
		models.setProvider(faux.provider);
		lab.service.source = { models, ref: { provider: faux.getModel().provider, modelId: "fits" } };
		faux.setResponses([fauxAssistantMessage("done"), fauxAssistantMessage("review")]);
		const usage = lab.service.usage;
		const quote = usage.quote.bind(usage);
		usage.quote = (input) => {
			usage.quote = quote;
			if (hard) other.setTaskBudget(task.id, 0);
			else other.quote({ projectId, taskId: "other", quoteId: "racing", estimate: 0.2 });
			return quote(input);
		};
		const first = await run();
		assert.equal(faux.state.callCount, 0);
		assert.equal(first.state, hard ? "blocked" : "queued", first.report);
		if (hard) {
			assert.equal(first.failed, true);
			assert.equal(first.budgetWait, undefined);
			return;
		}
		assert.equal(first.report, undefined);
		assert.equal(first.budgetWait?.estimate, 0.2);
		other.cancel("racing");
		const resumed = await run();
		assert.equal(resumed.report, "done");
		assert.equal(resumed.worker, task.worker);
		assert.equal(resumed.round, task.round);
		assert.equal(resumed.id, task.id);
		assert.deepEqual(
			usage.calls({ taskId: task.id }).map((r) => r.sessionId),
			[task.worker],
		);
	});
}

test("quote contention, abandoned requests and delayed replay use one reservation across connections", async (t) => {
	const f = await fixture(t);
	const { ledger, lab, target } = f;
	f.assign();
	f.assign("2", "docs/b.md");
	const a = ledger.claim()!,
		b = ledger.claim()!;
	const usage = lab.service.usage;
	const other = new UsageStore(ledger.db);
	other.setProjectBudget(target.id, 0.2);
	const current = () => other.check({ projectId: target.id }).project!;
	const first = new ExecutionBudget(usage, lab.service.ledger, a, "actor", a.worker);
	const second = new ExecutionBudget(other, ledger, b, "actor", b.worker);
	first.reserve(0.2);
	first.verify();
	assert.throws(() => second.reserve(0.2), /暂被/);
	assert.equal(current().reserved, 0.2);
	assert.deepEqual(other.holds(), []);
	first.cancel();
	assert.equal(current().reserved, 0);
	assert.throws(() => first.reserve(0.2), /不重复/);
	second.reserve(0.2);
	const recovered = new ExecutionBudget(usage, lab.service.ledger, b, "actor", b.worker);
	assert.throws(() => recovered.reserve(0.2), /不重复/);
	const error = { usage: { cost: { total: 0.05, totalFromProvider: true } }, stopReason: "error" };
	recovered.receipt(4, error);
	assert.equal(current().reserved, 0);
	assert.equal(current().spent, 0.05);
	recovered.reserve(0.15);
	recovered.receipt(4, error);
	assert.equal(current().reserved, 0.15);
	recovered.receipt(7, { usage: { cost: { total: 0.15, totalFromProvider: true } }, stopReason: "stop" });
	const replay = new ExecutionBudget(other, ledger, b, "actor", b.worker);
	assert.throws(() => replay.reserve(0.15), /不重复/);
	assert.equal(current().spent, 0.2);
	assert.equal(current().reserved, 0);
	assert.equal(other.calls({ taskId: b.id }).length, 2);
});

test("legacy budget selects the affordable offer and reserves before the actual Durable provider call", async (t) => {
	const { dir, repo, target, ledger, lab } = await fixture(t);
	configurePrices(dir);
	ledger.accept(owner, ledger.root, { kind: "assign", request: randomUUID(), text: "inspect", target });
	const task = ledger.claim()!;
	const usage = lab.service.usage;
	const scope = { projectId: target.id, taskId: task.id };
	usage.setTaskBudget(task.id, 0.2);
	usage.setProjectBudget(target.id, 0.1, "notify");
	const resolve = actorSources(join(dir, ".."));
	const chosen = await resolve("executor", task, usage, ledger.root);
	assert.equal(chosen.ref.modelId, "fits");
	assert.equal(usage.check(scope).task?.reserved, 0);
	const faux = fauxProvider({ tokensPerSecond: 0, models: [{ ...pricedModels[2], id: "fits" }] });
	const models = createModels();
	models.setProvider(faux.provider);
	const source = { models, ref: { provider: faux.getModel().provider, modelId: "fits" } };
	let during = 0;
	faux.setResponses([
		() => {
			during = usage.check(scope).task!.reserved;
			usage.hold("task", task.id, "owner");
			return fauxAssistantMessage("ok");
		},
	]);
	const actor = await openActor(dir, repo, ledger, source, task, usage);
	try {
		await actor.run(task.worker + "-1", task.input);
	} finally {
		await actor.close();
	}
	assert.equal(during, 0.2);
	assert.equal(faux.state.callCount, 1);
	assert.equal(usage.check(scope).task?.reserved, 0);
	assert.equal(usage.taskSummary(task.id).totals.cost.unknownCalls, 1);
	assert(usage.notices().some((n) => n.policy === "notify"));
	assert.equal(ledger.read().tasks[0].steps.filter((s) => s.text.includes("费用需站长核对")).length, 1);
	assert.equal(usage.holds().find((h) => h.key === task.id)?.reason, "owner");
	usage.release("task", task.id);
	await assert.rejects(async () => resolve("executor", task, usage, ledger.root), /预算/);
	assert.equal(faux.state.callCount, 1);
});

test("legacy Durable tool turns and the final answer are charged once across a reopened submission", async (t) => {
	const { dir, repo, target, ledger, source, faux, lab } = await fixture(t);
	ledger.accept(owner, ledger.root, { kind: "assign", request: randomUUID(), text: "inspect", target });
	const task = ledger.claim()!;
	const key = task.worker + "-" + task.round;
	const tool = fauxAssistantMessage([fauxToolCall("list", { path: "" })], { stopReason: "toolUse" });
	const answer = fauxAssistantMessage("done");
	faux.setResponses([tool, answer]);
	for (let pass = 0; pass < 2; pass++) {
		const actor = await openActor(dir, repo, ledger, source, task, lab.service.usage);
		try {
			assert.equal((await actor.run(key, task.input)).text, "done");
		} finally {
			await actor.close();
		}
	}
	assert.equal(faux.state.callCount, 2);
	const calls = lab.service.usage.calls({ taskId: task.id });
	assert.equal(calls.length, 2);
	assert.deepEqual(new Set(calls.map((row) => row.stopReason)), new Set(["toolUse", "stop"]));
	assert(calls.every((row) => row.sessionId === task.worker && row.round === 1 && row.projectId === target.id));
	assert(calls.every((row) => row.role === "executor" && row.basis === "unknown"));
	lab.service.usage.hold("task", task.id, "owner");
	await assert.rejects(openActor(dir, repo, ledger, source, task, lab.service.usage), /预算/);
});

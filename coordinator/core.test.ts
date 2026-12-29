import { strict as assert } from "node:assert";
import { randomUUID } from "node:crypto";
import {
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	renameSync,
	rmSync,
	symlinkSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { createModels, fauxAssistantMessage, fauxProvider, fauxText, fauxToolCall } from "@earendil-works/pi-ai";
import { openActor } from "./agent.ts";
import { Ledger, ProjectUnavailable } from "./ledger.ts";
import { projectAction } from "./project.ts";
import { Service } from "./service.ts";

const dir = () => mkdtempSync(join(tmpdir(), "rb-bunny-"));
function fixture() {
	const path = dir();
	mkdirSync(join(path, "docs"));
	writeFileSync(join(path, "docs", "排期.md"), "第一场 10:00 至 11:00，第二场 10:40 至 11:20。");
	const faux = fauxProvider({ tokensPerSecond: 0 });
	const models = createModels();
	models.setProvider(faux.provider);
	const m = faux.getModel();
	return {
		path,
		source: { models, ref: { provider: m.provider, modelId: m.id } },
		faux,
	};
}
const words = (s: string) => fauxAssistantMessage([fauxText(s)]);
const call = (name: string, args: Record<string, string>) =>
	fauxAssistantMessage([fauxToolCall(name, args)], { stopReason: "toolUse" });
async function until(test: () => boolean) {
	for (let i = 0; i < 400; i++) {
		if (test()) return;
		await sleep(20);
	}
	assert.fail("condition timed out");
}
test("Owner and round gates, no fabricated assignments, late or duplicate results, resume pending receipt and preserve a busy turn", () => {
	const path = dir(),
		file = join(path, "tasks.sqlite");
	let l = new Ledger(file, "owner");
	const id = l.root,
		request = randomUUID();
	const c = { kind: "assign" as const, request, text: "核对书展时间" };
	assert.throws(() => l.accept("other", id, c));
	assert.throws(() => l.accept("owner", "old", c));
	l.accept("owner", id, {
		kind: "chat",
		text: "聊聊书展",
		request: randomUUID(),
	});
	assert.equal(l.view().tasks.length, 0);
	l.accept("owner", id, c);
	l.accept("owner", id, c);
	assert.equal(l.view().tasks.length, 1);
	l.db.close();
	l = new Ledger(file, "owner");
	assert.equal(l.root, id);
	const t = l.claim()!;
	assert.ok(t);
	const report = { text: "冲突", failed: false, submission: "s1" };
	assert.equal(l.settle({ ...t, worker: "other" }, report), false);
	assert.equal(l.settle({ ...t, round: 9 }, report), false);
	assert.equal(l.settle(t, report), true);
	l.db.close();
	l = new Ledger(file, "owner");
	l.flush();
	assert.equal(l.view().tasks[0].state, "pending");
	assert.equal(l.view().messages.filter((x) => x.author === "worker").length, 0);
	l.answer(l.read().turns[0].id, "聊完了");
	l.flush();
	l.db.close();
	l = new Ledger(file, "owner");
	l.flush();
	assert.equal(l.settle(t, report), false);
	assert.equal(l.view().messages.filter((x) => x.author === "worker").length, 1);
	const revise = {
		request: randomUUID(),
		kind: "revise" as const,
		task: t.id,
		round: 1,
		text: "给我时间依据",
	};
	l.accept("owner", id, revise);
	assert.equal(l.claim()?.worker, t.worker);
	assert.equal(l.settle(t, report), false);
	assert.throws(() => l.accept("owner", id, { ...revise, request: randomUUID() }));
	l.db.close();
	rmSync(path, { recursive: true });
});
test("RoamBlocks keeps one project Bot across restarts and opens a separate conversation for each assignment", async (t) => {
	const { path, source, faux } = fixture();
	let s = new Service(path, path, "owner", source);
	t.after(async () => {
		await s.close();
		rmSync(path, { recursive: true });
	});
	const root = s.ledger.root;
	const first = { kind: "assign" as const, request: randomUUID(), text: "核对排期", write: false };
	s.wake();
	assert.throws(() => s.command("other", root, first));
	assert.throws(() => s.command("owner", "old", first));
	faux.setResponses([words("仅讨论")]);
	s.command("owner", root, { kind: "chat", request: randomUUID(), text: "私人讨论内容" });
	await until(() => !s.active.size);
	assert.equal(s.ledger.view().project, undefined);
	assert.equal(s.ledger.view().tasks.length, 0);

	faux.setResponses([call("read", { path: "docs/排期.md" }), words("有重叠"), words("请核对")]);
	s.command("owner", root, first);
	s.command("owner", root, first);
	await until(() => !s.active.size);
	const { project, tasks } = s.ledger.view();
	assert.ok(project);
	assert.equal(project.name, "RoamBlocks");
	assert.equal(project.bot.name, "RoamBlocks 工程 Bot");
	assert.notEqual(project.id, project.bot.id);
	assert.notEqual(root, project.bot.id);
	assert.equal(tasks.length, 1);
	const [a] = tasks;
	assert.equal(a.state, "review");
	assert.equal(a.projectId, project.id);
	assert.equal(a.botId, project.bot.id);
	assert.notEqual(a.worker, a.botId);
	assert.ok(a.steps.some((step) => step.text.includes(project.bot.name)));
	assert.ok(existsSync(join(path, a.worker + ".sqlite")));
	await s.close();

	s = new Service(path, path, "owner", source);
	s.command("owner", root, first);
	assert.throws(() => s.command("owner", root, { ...first, text: "变更范围" }));
	assert.deepEqual(s.ledger.view().project, project);
	assert.equal(s.ledger.view().tasks.length, 1);
	faux.setResponses([words("第二单回报"), words("请核对")]);
	s.command("owner", root, { kind: "assign", request: randomUUID(), text: "核对回退基线" });
	await until(() => !s.active.size);
	const view = s.ledger.view();
	assert.equal(view.tasks.length, 2);
	const [, b] = view.tasks;
	assert.equal(b.state, "review");
	assert.equal(b.botId, a.botId);
	assert.equal(b.projectId, a.projectId);
	assert.notEqual(b.worker, a.worker);
	assert.equal(a.write, false);
	assert.equal(b.write, false);
	assert.ok(existsSync(join(path, b.worker + ".sqlite")));
	assert.equal(existsSync(join(path, project.bot.id + ".sqlite")), false);
	assert.equal(JSON.stringify(view).includes("rb-bunny-"), false);
	const bunny = await openActor(path, path, s.ledger, source);
	try {
		const status = bunny.invoke(bunny.id, "assignment_status", { path: "" });
		assert.match(status, /RoamBlocks 工程 Bot/);
		assert.doesNotMatch(status, /私人讨论内容|rb-bunny-/);
	} finally {
		await bunny.close();
	}
	assert.deepEqual(s.ledger.view(), view);
});

test("An RB-001 Bot and a Pi contact with the same name keep separate owners across retries and restarts", (t) => {
	const path = dir();
	const file = join(path, "tasks.sqlite");
	let l = new Ledger(file, "owner", path);
	t.after(() => {
		l.db.close();
		rmSync(path, { recursive: true });
	});
	const root = l.root;
	const first = { kind: "assign" as const, request: randomUUID(), text: "本地旧单", write: true };
	l.accept("owner", root, first);
	const old = l.claim()!;
	const original = l.view().project!;
	const target = { id: randomUUID(), name: original.name, bot: { id: randomUUID(), name: original.bot.name } };
	const second = { kind: "assign" as const, request: randomUUID(), text: "联系人新单", target };
	l.accept("owner", root, second);
	const failure = { text: "缺少排期", failed: true, submission: "first" };
	assert.equal(l.settle(old, failure), true);
	const job = l.claim()!;
	assert.equal(l.settle({ ...job, botId: old.botId }, failure), false);
	assert.equal(l.settle(job, failure), true);
	l.flush();
	l.db.close();
	l = new Ledger(file, "owner", path);
	l.accept("owner", root, first);
	l.accept("owner", root, second);
	assert.throws(() => l.accept("owner", root, { ...second, target: original }));
	const before = l.view();
	assert.deepEqual(before.project, original);
	assert.deepEqual(
		before.tasks.map((a) => [a.usesContact, a.botId, a.projectId, a.write]),
		[
			[false, original.bot.id, original.id, true],
			[true, target.bot.id, target.id, false],
		],
	);
	const revise = { kind: "revise" as const, request: randomUUID(), text: "补排期", task: job.id, round: 1 };
	assert.throws(() => l.accept("owner", root, { ...revise, task: old.id, target }));
	assert.throws(() => l.accept("owner", root, revise));
	assert.throws(() => l.accept("owner", root, { ...revise, target: { ...target, bot: original.bot } }));
	assert.throws(() => l.accept("owner", root, { ...revise, target: { ...target, id: original.id } }));
	assert.deepEqual(l.view(), before);
	l.accept("owner", root, { ...revise, task: old.id, request: randomUUID() });
	l.accept("owner", root, { ...revise, target });
	l.accept("owner", root, { ...revise, target });
	assert.deepEqual(
		l.view().tasks.map((a) => [a.worker, a.round, a.botId, a.write]),
		[
			[old.worker, 2, original.bot.id, true],
			[job.worker, 2, target.bot.id, false],
		],
	);
});

test("Bunny can query the second Bot and its delivered rounds without revealing a pending receipt or chat", async (t) => {
	const { path, source } = fixture();
	const l = new Ledger(join(path, "tasks.sqlite"), "owner", path);
	t.after(() => {
		l.db.close();
		rmSync(path, { recursive: true });
	});
	const one = { id: randomUUID(), name: "演示", bot: { id: randomUUID(), name: "甲" } };
	const two = { ...one, bot: { id: randomUUID(), name: "乙", note: "档案说明" } };
	for (const target of [one, two]) {
		l.accept("owner", l.root, { kind: "assign", request: randomUUID(), text: target.bot.name + "的任务", target });
		const job = l.claim()!;
		l.record(job, "检查结果\n完整差异");
		l.settle(job, { failed: true, text: target.bot.name + "的第一轮回报", submission: "result" });
		l.flush();
	}
	const job = l.view().tasks[1];
	l.accept("owner", l.root, {
		kind: "revise",
		task: job.id,
		round: 1,
		request: randomUUID(),
		text: "补证",
		target: two,
	});
	const next = l.claim()!;
	l.accept("owner", l.root, { kind: "chat", request: randomUUID(), text: "私人聊天" });
	l.settle(next, { failed: false, text: "乙的第二轮回报", submission: "again" });
	l.flush();
	const bunny = await openActor(path, path, l, source);
	try {
		const status = (filter: Record<string, string>) =>
			bunny.invoke(bunny.id, "assignment_status", { path: "", ...filter });
		const before = l.view();
		const summary = status({ botId: two.bot.id, projectId: two.id, state: "pending" });
		assert.equal(JSON.parse(summary).length, 1);
		assert.equal(JSON.parse(summary)[0].botName, "乙");
		assert.equal(JSON.parse(summary)[0].steps.length, 4);
		assert.doesNotMatch(summary, /甲|回报历史|第一轮回报|第二轮回报|档案说明/);
		assert.equal(status({ botId: one.bot.id, task: job.id }), "[]");
		assert.equal(status({ projectId: randomUUID() }), "[]");
		assert.equal(status({ botId: two.bot.id, state: "blocked" }), "[]");
		const detail = status({ task: job.id });
		assert.match(detail, /乙的第一轮回报/);
		assert.match(detail, /检查结果/);
		assert.doesNotMatch(detail, /甲|私人聊天|档案说明|完整差异|乙的第二轮回报/);
		assert.deepEqual(l.view(), before);
		l.answer(l.read().turns[0].id, "聊天答复");
		l.flush();
		const [result] = JSON.parse(status({ task: job.id, state: "review" }));
		assert.equal(result.reports.length, 2);
		assert.equal(result.reports[0].round, 1);
		assert.equal(result.reports[1].round, 2);
		assert.equal(result.reports[1].text, "乙的第二轮回报");
		assert.equal(result.worker, job.worker);
	} finally {
		await bunny.close();
	}
});

test("Pi Durable coordinator has no direct or nested project tools, even after reopening", async () => {
	const { path, source, faux } = fixture();
	const l = new Ledger(join(path, "tasks.sqlite"), "owner");
	for (let i = 0; i < 2; i++) {
		const a = await openActor(path, path, l, source);
		assert.deepEqual(
			a.agent.tools.map((t) => t.name),
			["assignment_status"],
		);
		assert.equal(a.agent.callable.length, 0);
		for (const op of ["bash", "read", "write", "edit", "codemode", "spawn", "send", "change", "assignment_create"]) {
			assert.throws(() => a.invoke(a.id, op, { path: "docs/排期.md" }));
		}
		faux.setResponses([call("bash", { command: "refused" }), words("仅聊天")]);
		const result = await a.run(randomUUID(), "讨论");
		assert.equal(result.text, "仅聊天");
		await a.close();
		assert.throws(() => a.invoke(a.id, "assignment_status", { path: "" }));
	}
	assert.equal(l.view().tasks.length, 0);
	l.db.close();
	rmSync(path, { recursive: true });
});
test("managed development rejects missing targets and borrowed checkouts without consuming the request", (t) => {
	const path = dir();
	const ledger = new Ledger(join(path, "tasks.sqlite"), "owner", path, true);
	t.after(() => {
		ledger.db.close();
		rmSync(path, { recursive: true, force: true });
	});
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	const request = randomUUID();
	const order = { kind: "assign" as const, text: "edit", request, write: true, issues: "18" };
	const checkout = { id: "default", branch: "other", identity: "1:2" };
	const job = { request, base: "a".repeat(40), paths: ["docs/sample.md"] };
	const before = ledger.read();
	for (const automation of [undefined, job]) {
		for (const command of [
			order,
			{ ...order, checkout },
			{ ...order, target, checkout },
			{ ...order, target: { ...target, bot: { ...target.bot, id: "" } } },
		])
			assert.throws(() => ledger.accept("owner", ledger.root, command, automation));
	}
	assert.throws(() => ledger.accept("owner", ledger.root, { ...order, target, write: false }, job));
	assert.deepEqual(ledger.read(), before);
	assert.equal(ledger.claim(), undefined);
	ledger.accept("owner", ledger.root, { ...order, target });
	const task = ledger.claim()!;
	assert.equal(task.delivery?.room?.phase, "new");
	assert.equal(task.checkout, undefined);
	assert.throws(() => ledger.accept("owner", ledger.root, { ...order, request: randomUUID(), issues: "19" }));
});

test("managed service resumes a legacy write order with the same executor and manual evidence-based close", async () => {
	const { path, source, faux } = fixture();
	const old = new Ledger(join(path, "tasks.sqlite"), "owner", path);
	const root = old.root;
	const order = { kind: "assign" as const, text: "核对排期，附依据", request: randomUUID(), write: true };
	old.accept("owner", root, order);
	const original = old.read().tasks[0];
	old.db.close();
	let s = new Service(path, path, "owner", source);
	faux.setResponses([call("read", { path: "docs/排期.md" }), words("冲突"), words("缺时间依据")]);
	s.command("owner", root, order);
	assert.equal(s.ledger.read().tasks.length, 1);
	assert.equal(s.ledger.read().tasks[0].worker, original.worker);
	await until(() => !s.ledger.view().busy && s.ledger.view().tasks[0]?.state === "review" && !s.active.size);
	const t = s.ledger.view().tasks[0];
	assert.ok(t.steps.some((x) => x.text.startsWith("读取")));
	await s.close();
	s = new Service(path, path, "owner", source);
	s.wake();
	faux.setResponses([call("assignment_status", {}), words("待验收")]);
	s.command("owner", root, {
		kind: "chat",
		text: "到哪了",
		request: randomUUID(),
	});
	await until(() => !s.active.size);
	assert.equal(s.ledger.view().tasks[0].steps.length, t.steps.length);
	faux.setResponses([
		call("change", {
			path: "docs/依据.md",
			before: "",
			after: "10:40 至 11:00，共 20 分钟",
		}),
		words("10:40 至 11:00，共 20 分钟"),
		words("已补齐"),
	]);
	s.command("owner", root, {
		kind: "revise",
		task: t.id,
		round: 1,
		text: "补依据",
		request: randomUUID(),
	});
	await until(() => !s.active.size);
	assert.equal(readFileSync(join(path, "docs", "依据.md"), "utf8"), "10:40 至 11:00，共 20 分钟");
	const second = s.ledger.view().tasks[0];
	assert.ok(t.botId && t.projectId);
	assert.equal(second.botId, t.botId);
	assert.equal(second.projectId, t.projectId);
	assert.equal(second.worker, t.worker);
	assert.equal(second.state, "review");
	assert.equal(second.round, 2);
	const accept = {
		kind: "accept" as const,
		task: t.id,
		text: "核实两场重叠20分钟",
		round: 2,
		request: randomUUID(),
	};
	assert.throws(() => s.command("owner", root, { ...accept, round: 1 }));
	s.command("owner", root, accept);
	s.command("owner", root, accept);
	assert.equal(s.ledger.view().tasks[0].state, "closed");
	assert.equal(s.ledger.view().messages.filter((x) => x.author === "worker").length, 2);
	await s.close();
	rmSync(path, { recursive: true });
});
test("two live Harness sessions, worker settles during owner chat, only after chat is the report reviewed", async () => {
	const { path, source, faux } = fixture();
	const s = new Service(path, path, "owner", source);
	const w = Promise.withResolvers<void>(),
		b = Promise.withResolvers<void>();
	let chatting = false,
		working = false;
	faux.setResponses([
		async () => {
			working = true;
			await w.promise;
			return words("执行回报");
		},
		async () => {
			chatting = true;
			await b.promise;
			return words("聊天答复");
		},
		words("核对建议"),
	]);
	s.command("owner", s.ledger.root, {
		kind: "assign",
		text: "检查",
		request: randomUUID(),
	});
	await until(() => working);
	s.command("owner", s.ledger.root, {
		kind: "chat",
		text: "先聊聊",
		request: randomUUID(),
	});
	await until(() => chatting);
	w.resolve();
	await until(() => s.ledger.view().tasks[0].state === "pending");
	assert.equal(s.ledger.view().messages.length, 2);
	b.resolve();
	await until(() => !s.active.size);
	assert.deepEqual(
		s.ledger
			.view()
			.messages.slice(-3)
			.map((x) => x.text),
		["聊天答复", "执行回报", "核对建议"],
	);
	await s.close();
	rmSync(path, { recursive: true });
});
test("After restart a blocked report cannot strand later reports behind a busy chat", async (t) => {
	const { path, source, faux } = fixture();
	const l = new Ledger(join(path, "tasks.sqlite"), "owner", path);
	l.accept("owner", l.root, { kind: "chat", text: "先聊天", request: randomUUID() });
	for (const text of ["甲受阻", "乙有依据", "丙受阻"]) {
		l.accept("owner", l.root, { kind: "assign", text, request: randomUUID() });
		const job = l.claim()!;
		const result = { failed: text.endsWith("受阻"), text, submission: job.worker };
		assert.equal(l.settle(job, result), true);
		assert.equal(l.settle(job, result), false);
	}
	l.flush();
	assert.ok(l.view().tasks.every((task) => task.state === "pending"));
	assert.equal(l.view().messages.length, 4);
	l.db.close();

	const s = new Service(path, path, "owner", source);
	t.after(async () => {
		await s.close();
		rmSync(path, { recursive: true });
	});
	faux.setResponses([words("聊天答复"), words("核对乙")]);
	s.wake();
	await until(() => !s.active.size);
	const view = s.ledger.view();
	assert.deepEqual(
		view.messages.slice(4).map((m) => m.text),
		["聊天答复", "甲受阻", "乙有依据", "核对乙", "丙受阻"],
	);
	assert.deepEqual(
		view.tasks.map((job) => job.state),
		["blocked", "review", "blocked"],
	);
	assert.deepEqual(
		view.messages.filter((m) => m.author === "worker").map((m) => m.task),
		view.tasks.map((job) => job.id),
	);
	assert.equal(view.messages.at(-2)?.task, view.tasks[1].id);
	s.wake();
	assert.deepEqual(s.ledger.view(), view);
});

test("restart in the gap after Pi commits a result before recording it must not rerun the model", async () => {
	const { path, source, faux } = fixture();
	const l = new Ledger(join(path, "tasks.sqlite"), "owner");
	l.accept("owner", l.root, {
		kind: "assign",
		text: "一次",
		request: randomUUID(),
	});
	const t = l.claim()!;
	const actor = await openActor(path, path, l, source, t);
	faux.setResponses([words("一次回报"), words("核验")]);
	await actor.run(t.worker + "-" + t.round, t.input);
	await actor.close();
	l.db.close();
	const s = new Service(path, path, "owner", source);
	s.wake();
	await until(() => !s.active.size);
	assert.deepEqual(
		s.ledger
			.view()
			.messages.slice(-2)
			.map((x) => x.text),
		["一次回报", "核验"],
	);
	assert.equal(s.ledger.view().tasks[0].steps.filter((x) => x.text.includes("Pi 已接收")).length, 1);
	await s.close();
	rmSync(path, { recursive: true });
});
test("A missing or replaced project cannot consume a request or redirect a running assignment", async (t) => {
	const { path, source } = fixture();
	const folder = join(path, "project");
	const s = new Service(path, folder, "owner", source);
	t.after(async () => {
		await s.close();
		rmSync(path, { recursive: true });
	});
	const l = s.ledger;
	const request = { kind: "assign" as const, request: randomUUID(), text: "核对工作台" };
	assert.throws(() => s.command("owner", l.root, request), ProjectUnavailable);
	assert.equal(l.view().project, undefined);
	assert.equal(l.view().tasks.length, 0);
	mkdirSync(folder);
	l.accept("owner", l.root, request);
	const job = l.claim()!;
	assert.ok(job.botId && job.projectId);
	const report = { text: "错投", failed: false, submission: "wrong" };
	for (const patch of [{ botId: randomUUID() }, { projectId: randomUUID() }, { botId: undefined }]) {
		const other = { ...job, ...patch };
		assert.throws(() => l.executing(other));
		assert.equal(l.settle(other, report), false);
	}
	assert.throws(() => projectAction(l, job, path, "list", { path: "" }), ProjectUnavailable);
	mkdirSync(join(folder, "docs"));
	assert.throws(
		() => projectAction(l, job, folder, "change", { path: "docs/排期.md", before: "", after: "没有授权" }),
		/没有该文件的修改授权/,
	);
	assert.equal(existsSync(join(folder, "docs", "排期.md")), false);
	renameSync(folder, join(path, "original"));
	mkdirSync(folder);
	assert.throws(() => l.executing(job), ProjectUnavailable);
	assert.throws(() => l.accept("owner", l.root, { ...request, request: randomUUID() }), ProjectUnavailable);
	s.wake();
	await until(() => !s.active.size);
	const view = l.view();
	assert.equal(view.tasks.length, 1);
	assert.equal(view.tasks[0].state, "blocked");
	assert.match(view.messages.at(-1)!.text, /【阻塞】.*原工作目录/);
	assert.equal(existsSync(join(path, job.worker + ".sqlite")), false);
	assert.throws(
		() => l.accept("owner", l.root, { ...request, kind: "revise", task: job.id, round: 1, request: randomUUID() }),
		ProjectUnavailable,
	);
	assert.deepEqual(l.view(), view);
});

test("An existing 0.3.0 assignment keeps its original worker and scope after the first project registration", (t) => {
	const path = dir();
	const file = join(path, "tasks.sqlite");
	const old = new Ledger(file, "owner");
	const command = { kind: "assign" as const, request: randomUUID(), text: "原任务" };
	old.accept("owner", old.root, command);
	const original = old.claim()!;
	old.settle(original, { text: "缺材料", failed: true, submission: "first" });
	old.flush();
	old.db.close();
	const l = new Ledger(file, "owner", path);
	t.after(() => {
		l.db.close();
		rmSync(path, { recursive: true });
	});
	l.accept("owner", l.root, command);
	assert.equal(l.view().project, undefined);
	l.accept("owner", l.root, { ...command, request: randomUUID(), text: "新任务", write: true });
	const revise = { kind: "revise" as const, request: randomUUID(), task: original.id, round: 1, text: "补材料" };
	const other = join(path, "other");
	mkdirSync(other);
	const moved = new Ledger(file, "owner", other);
	try {
		assert.throws(() => moved.accept("owner", moved.root, revise), ProjectUnavailable);
	} finally {
		moved.db.close();
	}
	l.accept("owner", l.root, revise);
	const { project, tasks } = l.view();
	assert.ok(project);
	assert.equal(tasks.length, 2);
	assert.equal(tasks[0].worker, original.worker);
	assert.equal(tasks[0].round, 2);
	assert.equal(tasks[0].write, false);
	assert.equal(tasks[0].botId, undefined);
	assert.equal(tasks[0].projectId, undefined);
	assert.equal(tasks[1].botId, project.bot.id);
	assert.equal(tasks[1].projectId, project.id);
});

test("directory restrictions, one slot, ambiguous interrupted response cannot close", () => {
	const { path } = fixture();
	const l = new Ledger(join(path, "tasks.sqlite"), "owner");
	for (const text of ["甲", "乙"]) l.accept("owner", l.root, { kind: "assign", text, request: randomUUID() });
	const t = l.claim()!;
	assert.ok(t);
	assert.equal(l.claim(), undefined);
	symlinkSync(path, join(path, "docs", "escape"), "junction");
	for (const p of [
		"docs/../AGENTS.md",
		"docs/escape/docs/排期.md",
		"docs/.env",
		"../docs",
		"C:/x",
		"docs/排期.md:stream",
	]) {
		assert.throws(() => projectAction(l, t, path, "read", { path: p }));
	}
	assert.throws(() =>
		projectAction(l, t, path, "change", {
			path: "docs/排期.md",
			before: "时间",
			after: "越界",
		}),
	);
	l.settle(t, { failed: true, text: "中断", submission: "x" });
	l.flush();
	assert.equal(l.claim()?.brief, "乙");
	assert.throws(() =>
		l.accept("owner", l.root, {
			kind: "accept",
			request: randomUUID(),
			text: "已完成",
			task: t.id,
			round: 1,
		}),
	);
	l.db.close();
	rmSync(path, { recursive: true });
});

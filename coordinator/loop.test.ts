import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { createModels, fauxAssistantMessage, fauxProvider, fauxText, fauxToolCall } from "@earendil-works/pi-ai";
import { Ledger, taskTreeId } from "./ledger.ts";
import { Service } from "./service.ts";

for (const legacy of [true, false])
	test(
		(legacy ? "legacy durable" : "native session") + " loop: scope, version, review and revision survive restart",
		async (t) => {
			const dir = mkdtempSync(join(tmpdir(), "rb-loop-"));
			const repo = join(dir, "repo"),
				plugin = "plugins/roamblocks-home/",
				folder = join(repo, plugin);
			mkdirSync(folder, { recursive: true });
			mkdirSync(join(repo, "scripts"));
			copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(repo, "scripts/guard.mjs"));
			for (const f of ["release.ts", "plugin.json", "package.json"])
				copyFileSync(new URL("../" + plugin + f, import.meta.url), join(folder, f));
			const file = plugin + "writing.ts",
				other = plugin + "contacts.ts";
			for (const f of [file, other]) writeFileSync(join(repo, f), "export const value=1;\n");
			const git = (...args: string[]) =>
				execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", windowsHide: true }).trim();
			git("init", "-q", "-b", "main");
			git("add", ".");
			git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base");
			const local = git("rev-parse", "HEAD");
			const base = git(
				"-c",
				"user.name=Test",
				"-c",
				"user.email=test@example.invalid",
				"commit-tree",
				"HEAD^{tree}",
				"-p",
				local,
				"-m",
				"remote ahead",
			);
			git("update-ref", "refs/remotes/origin/main", base);
			const faux = fauxProvider({ tokensPerSecond: 0 }),
				models = createModels();
			models.setProvider(faux.provider);
			const m = faux.getModel();
			const source = { models, ref: { provider: m.provider, modelId: m.id } };
			const session = randomUUID();
			let archives = 0;
			const make = (): Service =>
				new Service(
					dir,
					repo,
					"owner",
					source,
					legacy
						? undefined
						: async (req) => {
								if (req.op === "create") {
									assert.equal(req.round, 1);
									return { session };
								}
								assert.equal(req.session, session);
								if (req.op === "archive") {
									archives++;
									return { archived: true };
								}
								if (req.op === "check") return { archived: true };
								assert.equal(req.op, "run");
								assert(req.automated);
								assert.equal(req.restore, req.round === 2);
								const change = {
									op: "change" as const,
									path: file,
									before: String(req.round),
									after: String(req.round + 1),
								};
								assert.throws(() => service.sessions!.action(session, req.round, { ...change, path: other }));
								assert.throws(() => service.sessions!.action(session, req.round - 1, change));
								service.sessions!.action(session, req.round, change);
								return { report: { failed: false, text: "提交检查", submission: randomUUID() } };
							},
				);
			let service = make();
			const ledger = new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
			t.after(async () => {
				ledger.db.close();
				await service.close();
				rmSync(dir, { recursive: true, force: true });
			});
			const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
			mkdirSync(join(dir, "github-loop"));
			writeFileSync(
				join(dir, "github-loop/config.json"),
				JSON.stringify({
					owner: "owner",
					projectId: target.id,
					botId: target.bot.id,
					repository: "lmy414/RoamBlocks",
					enabled: true,
				}),
			);
			const request = randomUUID();
			const job = { base, paths: [file], request };
			const command = { kind: "assign" as const, write: true, target, issues: "7", text: "修改测试文件", request };
			const dispatch = () => ledger.accept("owner", ledger.root, command, job);
			dispatch();
			dispatch();
			assert.equal(ledger.read().tasks.length, 1);
			if (legacy) {
				// An existing pre-0.3.8 assignment has no room and must resume its original actor.
				ledger.db.exec("UPDATE book SET data=json_remove(data,'$.tasks[0].delivery.room') WHERE id=1");
			}
			assert.throws(() =>
				ledger.accept("owner", ledger.root, { ...command, request: randomUUID(), issues: "#7, #9" }),
			);
			const another = randomUUID();
			assert.throws(() =>
				ledger.accept(
					"owner",
					ledger.root,
					{ ...command, request: another, issues: "8" },
					{ ...job, request: another, paths: [file.toUpperCase()] },
				),
			);
			const change = (path: string, before: string, after: string) =>
				fauxAssistantMessage([fauxToolCall("change", { path, before, after })], { stopReason: "toolUse" });
			const done = fauxAssistantMessage([fauxText("提交检查")]);
			faux.setResponses([change(other, "1", "7"), change(file, "1", "2"), done]);
			async function run() {
				service.wake();
				while (service.running.size) await Promise.all(service.running);
				const book = ledger.read();
				assert.equal(book.turns.length, 0);
				assert.deepEqual(book.messages, []);
				const task = book.tasks[0]!;
				assert.equal(task.state, "review", task.report);
				assert.ok(task.delivery?.head);
				return task;
			}
			const first = await run();
			const tree = service.deliveries.trees.get(taskTreeId(first.id))!;
			assert.equal(tree.base, base);
			assert.equal(git("rev-parse", "refs/heads/main"), local);
			const read = (f: string) => readFileSync(join(tree.folder, f), "utf8");
			const version = JSON.parse(read(plugin + "plugin.json")).version;
			assert.notEqual(version, JSON.parse(readFileSync(join(folder, "plugin.json"), "utf8")).version);
			assert.match(read(file), /=2/);
			assert.match(read(other), /=1/);
			const revise = {
				kind: "revise" as const,
				request: randomUUID(),
				task: first.id,
				round: 1,
				target,
				text: "修改第二版",
			};
			assert.throws(() => ledger.accept("owner", ledger.root, revise));
			await service.close();
			if (!legacy)
				ledger.db.exec(
					`UPDATE book SET data=json_set(data,'$.tasks[0].delivery.room.phase','archived') WHERE id=1`,
				);
			service = make();
			faux.setResponses([change(file, "2", "3"), done]);
			ledger.accept("owner", ledger.root, revise, job);
			const second = await run();
			assert.equal(second.worker, first.worker);
			assert.equal(second.delivery?.room?.session, legacy ? undefined : session);
			assert.equal(second.delivery?.branch, tree.branch);
			assert.notEqual(second.delivery?.head, first.delivery?.head);
			assert.equal(JSON.parse(read(plugin + "plugin.json")).version, version);
			assert.match(read(file), /=3/);
			assert.equal(git("status", "--porcelain"), "");
			if (legacy) return;

			ledger.accept(
				"owner",
				ledger.root,
				{
					kind: "accept",
					request: randomUUID(),
					task: second.id,
					round: 2,
					text: "checked",
				},
				job,
			);
			const current = () => ledger.read().tasks[0];
			const head = second.delivery!.head!;
			const merge = git(
				"-c",
				"user.name=Test",
				"-c",
				"user.email=test@example.invalid",
				"commit-tree",
				`${head}^{tree}`,
				"-p",
				base,
				"-p",
				head,
				"-m",
				"merge PR",
			);
			git("update-ref", "refs/remotes/origin/main", merge);
			mkdirSync(service.deliveries.receipts);
			const issue = "https://github.com/lmy414/RoamBlocks/issues/7";
			const collect = async (...urls: string[]) => {
				writeFileSync(
					service.deliveries.receipt(second),
					JSON.stringify({
						state: "MERGED",
						number: 25,
						url: "https://github.com/lmy414/RoamBlocks/pull/25",
						headRefName: tree.branch,
						headRefOid: head,
						baseRefName: "main",
						mergeCommit: { oid: merge },
						closingIssuesReferences: urls.map((url) => ({ url })),
					}),
				);
				service.collect();
				while (service.running.size) await Promise.all(service.running);
			};
			const foreign = "https://github.com/other/RoamBlocks/issues/7";
			for (const links of [[], [foreign], [issue, foreign], [issue, issue], [issue, `${issue}0`]]) {
				await collect(...links);
				assert.equal(current().delivery?.merged, undefined);
				assert.equal(current().delivery?.room?.phase, "resting");
				assert.equal(archives, 0);
				assert(existsSync(tree.folder));
			}
			await collect(issue);
			assert.equal(archives, 1);
			assert.equal(current().delivery?.released, true);
			assert(!existsSync(tree.folder));
		},
	);

test("pending deliveries from an older coordinator drain during owner chat without a review turn", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-pending-"));
	const faux = fauxProvider({ tokensPerSecond: 0 });
	const models = createModels();
	models.setProvider(faux.provider);
	const m = faux.getModel();
	const service = new Service(dir, dir, "owner", { models, ref: { provider: m.provider, modelId: m.id } });
	const { ledger } = service;
	t.after(async () => {
		await service.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	mkdirSync(join(dir, "github-loop"));
	writeFileSync(
		join(dir, "github-loop/config.json"),
		JSON.stringify({
			owner: "owner",
			projectId: target.id,
			botId: target.bot.id,
			repository: "lmy414/RoamBlocks",
			enabled: true,
		}),
	);
	ledger.accept("owner", ledger.root, { kind: "chat", text: "busy", request: randomUUID() });
	const before = ledger.read();
	const request = randomUUID();
	ledger.accept(
		"owner",
		ledger.root,
		{ kind: "assign", request, target, write: true, issues: "17", text: "background" },
		{ request, base: "a".repeat(40), paths: ["docs/example.md"] },
	);
	ledger.claim();
	ledger.db.exec(
		`UPDATE book SET data=json_set(data,'$.tasks[0].state','pending','$.tasks[0].report','result','$.tasks[0].key','key','$.tasks[0].failed',0) WHERE id=1`,
	);
	service.active.add("root");
	service.wake();
	service.wake();
	const book = ledger.read();
	assert.deepEqual(book.messages, before.messages);
	assert.deepEqual(book.turns, before.turns);
	assert.equal(book.tasks[0].state, "review");
	assert.deepEqual(book.seen, ["key"]);
	assert.equal(ledger.view().tasks[0].steps.filter((s) => s.text.includes("result")).length, 1);
});

test("failed submission keeps the worker's full redacted report and the failure reason without waking chat", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-submit-"));
	const faux = fauxProvider({ tokensPerSecond: 0 });
	const models = createModels();
	models.setProvider(faux.provider);
	const m = faux.getModel();
	const service = new Service(
		dir,
		dir,
		"owner",
		{ models, ref: { provider: m.provider, modelId: m.id } },
		async () => {
			throw Error("unexpected room operation");
		},
	);
	t.after(async () => {
		await service.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	const text = "details\n" + "x".repeat(700) + "\ntoken=hidden";
	service.deliveries.prepare = async () => dir;
	service.sessions!.run = async () => ({ text, failed: false, submission: randomUUID() });
	service.deliveries.submit = async () => {
		throw Error("submission failed");
	};
	service.command("owner", service.ledger.root, {
		kind: "assign",
		request: randomUUID(),
		target,
		write: true,
		issues: "18",
		text: "edit",
	});
	while (service.running.size) await Promise.all(service.running);
	const book = service.ledger.read();
	assert.equal(book.tasks[0].state, "blocked");
	assert.match(book.tasks[0].report!, /^未生成可核验的提交.*\ndetails\nx{700}\n\[已隐藏\]$/);
	assert(service.ledger.view().tasks[0].steps.some((s) => s.text.includes(book.tasks[0].report!)));
	assert.deepEqual(book.turns, []);
	assert.deepEqual(
		book.messages.map((m) => m.author),
		["owner"],
	);
});

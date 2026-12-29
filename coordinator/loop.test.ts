import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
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
			const git = (...args: string[]) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8" }).trim();
			git("init", "-q", "-b", "main");
			git("add", ".");
			git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base");
			const base = git("rev-parse", "HEAD");
			git("update-ref", "refs/remotes/origin/main", base);
			const faux = fauxProvider({ tokensPerSecond: 0 }),
				models = createModels();
			models.setProvider(faux.provider);
			const m = faux.getModel();
			const source = { models, ref: { provider: m.provider, modelId: m.id } };
			const session = randomUUID();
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
								assert.equal(req.op, "run");
								assert.equal(req.session, session);
								assert(req.automated);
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
				const task = book.tasks[0]!;
				assert.equal(task.state, "review", task.report);
				assert.ok(task.delivery?.head);
				return task;
			}
			const first = await run();
			const tree = service.deliveries.trees.get(taskTreeId(first.id))!;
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
		},
	);

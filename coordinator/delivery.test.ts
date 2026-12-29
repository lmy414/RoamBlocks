import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { Deliveries } from "./delivery.ts";
import { Ledger } from "./ledger.ts";
import { projectAction } from "./project.ts";

test("parallel task checkouts survive restart, revision, stale PR proof and interrupted cleanup", async (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-issue-")),
		repo = join(dir, "RoamBlocks");
	mkdirSync(join(repo, "scripts"), { recursive: true });
	mkdirSync(join(repo, "docs"));
	copyFileSync(new URL("../scripts/guard.mjs", import.meta.url), join(repo, "scripts/guard.mjs"));
	const file = join(repo, "docs", "sample.md");
	writeFileSync(file, "base\n");
	const git = (...args: string[]) =>
		execFileSync("git", ["-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", ...args], {
			encoding: "utf8",
		}).trim();
	git("init", "-q", "-b", "main");
	git("add", ".");
	git("commit", "-qm", "base");
	git("update-ref", "refs/remotes/origin/main", "HEAD");
	writeFileSync(file, "local only\n");
	git("commit", "-qam", "unpublished");
	writeFileSync(file, "active session\n");
	const open = () => new Ledger(join(dir, "tasks.sqlite"), "owner", repo, true);
	let ledger = open();
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	let runtime = new Deliveries(ledger, repo, dir);
	const target = { id: randomUUID(), name: "RoamBlocks", bot: { id: randomUUID(), name: "Bot" } };
	const root = ledger.root;
	const first = {
		kind: "assign" as const,
		request: randomUUID(),
		target,
		text: "change",
		write: true,
		issues: "#2, #7",
	};
	assert.throws(() => ledger.accept("owner", root, { ...first, issues: undefined }));
	ledger.accept("owner", root, first);
	ledger.accept("owner", root, first);
	ledger.accept("owner", root, { ...first, issues: "#8", request: randomUUID() });
	const a = ledger.claim()!,
		b = ledger.claim()!;
	assert.equal(ledger.claim(), undefined);
	assert.notEqual(a.worker, b.worker);
	const [x, y] = await Promise.all([runtime.prepare(a), runtime.prepare(b)]);
	assert.notEqual(x, y);
	for (const row of runtime.trees.list()) assert.equal(JSON.parse(row.id)[0], null);
	assert.equal(readFileSync(join(x, "docs/sample.md"), "utf8").trim(), "base");
	assert.throws(() => ledger.executing(a, y));
	assert.throws(() => ledger.executing(a, repo));
	ledger.db.close();
	ledger = open();
	runtime = new Deliveries(ledger, repo, dir);
	assert.equal(await runtime.prepare(ledger.read().tasks[0]), x);
	const path = "docs/sample.md";
	for (const [task, folder, after] of [
		[a, x, "left"],
		[b, y, "right"],
	] as const)
		projectAction(ledger, task, folder, "change", { path, before: "base", after });
	const stray = join(y, "foreign.md");
	writeFileSync(stray, "other");
	await assert.rejects(runtime.submit(b, y));
	rmSync(stray);
	await Promise.all([runtime.submit(a, x), runtime.submit(b, y)]);
	assert.equal(readFileSync(file, "utf8"), "active session\n");
	const settle = (task: typeof a) => {
		ledger.settle(task, { failed: false, text: "ready", submission: randomUUID() });
		ledger.flush();
		ledger.answer(ledger.read().turns[0].id, "review");
	};
	settle(a);
	ledger.accept("owner", root, { kind: "revise", request: randomUUID(), task: a.id, round: 1, target, text: "again" });
	const again = ledger.claim()!;
	assert.equal(again.worker, a.worker);
	assert.equal(await runtime.prepare(again), x);
	projectAction(ledger, again, x, "change", { path, before: "left", after: "revised" });
	await runtime.submit(again, x);
	settle(again);
	ledger.accept("owner", root, { kind: "accept", request: randomUUID(), task: a.id, round: 2, text: "checked" });
	const current = () => ledger.read().tasks[0];
	const d = current().delivery!;
	assert.notEqual(d.head, again.delivery?.head);
	assert.ok(d.head);
	assert.equal(runtime.canCheck(current()), false);
	mkdirSync(runtime.receipts);
	const receipt = runtime.receipt(current());
	const pr = {
		state: "MERGED",
		number: 21,
		url: "https://github.com/lmy414/RoamBlocks/pull/21",
		headRefName: d.branch,
		headRefOid: d.head,
		baseRefName: "main",
		mergeCommit: { oid: d.head },
		closingIssuesReferences: [2, 7].map((i) => ({ url: "https://github.com/lmy414/RoamBlocks/issues/" + i })),
	};
	git("update-ref", "refs/remotes/origin/main", d.head);
	for (const bad of [
		{ state: "OPEN" },
		{ headRefOid: again.delivery?.head },
		{ closingIssuesReferences: [] },
		{ baseRefName: "other" },
		{ mergeCommit: { oid: d.base } },
	]) {
		writeFileSync(receipt, JSON.stringify({ ...pr, ...bad }));
		await runtime.reconcile(current());
		assert.ok(existsSync(x));
		assert.equal(current().delivery?.merged, undefined);
	}
	writeFileSync(receipt, JSON.stringify(pr));
	writeFileSync(join(x, "manual.txt"), "keep");
	await runtime.reconcile(current());
	assert.equal(current().delivery?.merged, d.head);
	assert.ok(existsSync(x));
	rmSync(join(x, "manual.txt"));
	await runtime.reconcile(current());
	assert.equal(current().delivery?.released, true);
	assert.ok(!existsSync(x) && existsSync(y));
	assert.equal(readFileSync(file, "utf8"), "active session\n");
	assert.equal(current().worker, a.worker);
	assert.equal(ledger.read().messages.filter((m) => m.author === "worker").length, 2);
});

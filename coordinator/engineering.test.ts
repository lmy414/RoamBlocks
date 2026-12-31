import { strict as assert } from "node:assert";
import { randomUUID } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { Ledger } from "./ledger.ts";
import { projectAction } from "./project.ts";

test("private Pi targets survive restart, syntax failure and foreign paths cannot write", (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-engineering-"));
	const repo = join(dir, "RoamBlocks");
	const folder = join(repo, "plugins", "roamblocks-home");
	mkdirSync(folder, { recursive: true });
	const file = join(folder, "create-bot.tsx");
	const source = readFileSync(new URL("../plugins/roamblocks-home/create-bot.tsx", import.meta.url), "utf8");
	writeFileSync(file, source);
	symlinkSync(dir, join(repo, "plugins", "other"), "junction");
	const path = "plugins/roamblocks-home/create-bot.tsx";
	const db = join(dir, "ledger.sqlite");
	let ledger = new Ledger(db, "owner", repo);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const root = ledger.root;
	const target = {
		id: randomUUID(),
		name: "RoamBlocks",
		bot: { id: randomUUID(), name: "工程 Bot", note: "核对表单" },
	};
	const first = { kind: "assign" as const, text: "修改职责示例", request: randomUUID(), write: true, target };
	ledger.accept("owner", root, first);
	const job = ledger.claim();
	assert.ok(job);
	const before = "维护工作台，核对改动";
	assert.throws(() => projectAction(ledger, job, repo, "change", { path, before, after: '" <' }));
	assert.equal(readFileSync(file, "utf8"), source);
	for (const unsafe of [
		"plugins/other/foreign.ts",
		"plugins/../foreign.ts",
		"../foreign.ts",
		"plugins/roamblocks-lead/foreign.ts",
	]) {
		assert.throws(() => projectAction(ledger, job, repo, "change", { path: unsafe, before: "", after: "export {}" }));
	}
	const after = "维护工作台，验证改动";
	const patch = projectAction(ledger, job, repo, "change", { path, before, after });
	assert.ok(patch.includes(before) && patch.includes(after) && patch.includes("语法检查通过"));
	assert.equal(readFileSync(file, "utf8"), source.replace(before, after));
	ledger.settle(job, { text: "语法与差异已核对", failed: false, submission: "r1" });
	ledger.flush();
	ledger.db.close();
	ledger = new Ledger(db, "owner", repo);
	ledger.accept("owner", root, first);
	assert.equal(ledger.view().tasks.length, 1);
	const other = { ...target, bot: { ...target.bot, id: randomUUID(), name: "审查 Bot" } };
	assert.throws(() => ledger.accept("owner", root, { ...first, target: other }));
	ledger.accept("owner", root, { ...first, target: other, write: false, request: randomUUID() });
	const next = ledger.claim();
	assert.ok(next);
	assert.equal(next.botId, other.bot.id);
	assert.notEqual(next.worker, job.worker);
	assert.throws(() => projectAction(ledger, next, repo, "change", { path, before: after, after: before }));
	assert.throws(() => projectAction(ledger, job, repo, "change", { path, before: after, after: before }));
	assert.equal(ledger.view().tasks[0].state, "review");
});

test("non-delivery markdown writes do not add the Mio badge and no-op changes are refused", (t) => {
	const dir = mkdtempSync(join(tmpdir(), "rb-engineering-"));
	const repo = join(dir, "RoamBlocks");
	mkdirSync(join(repo, "docs"), { recursive: true });
	const path = "docs/note.md";
	const legacy = "[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)";
	const original = "# 笔记\n\n正文\n\n" + legacy + "\n";
	writeFileSync(join(repo, path), original);
	const ledger = new Ledger(join(dir, "tasks.sqlite"), "owner", repo);
	t.after(() => {
		ledger.db.close();
		rmSync(dir, { recursive: true, force: true });
	});
	const target = {
		id: randomUUID(),
		name: "RoamBlocks",
		bot: { id: randomUUID(), name: "工程 Bot", note: "核对文档" },
	};
	ledger.accept("owner", ledger.root, {
		kind: "assign",
		request: randomUUID(),
		text: "修改文档",
		write: true,
		target,
	});
	const job = ledger.claim();
	assert.ok(job);
	projectAction(ledger, job, repo, "change", { path, before: "正文", after: "新正文" });
	const edited = "# 笔记\n\n新正文\n\n" + legacy + "\n";
	assert.equal(readFileSync(join(repo, path), "utf8"), edited);
	assert.throws(
		() => projectAction(ledger, job, repo, "change", { path, before: "新正文", after: "新正文" }),
		/没有差异或文件过大/,
	);
	assert.equal(readFileSync(join(repo, path), "utf8"), edited);
});

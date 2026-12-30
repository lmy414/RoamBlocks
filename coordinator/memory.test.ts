import { strict as assert } from "node:assert";
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type TestContext, test } from "node:test";
import { promisify } from "node:util";
import { type Action, manage, remember, type Scope } from "../plugins/roamblocks-home/memory.ts";

const bot: Scope = { kind: "bot", id: "bot1" };
const project: Scope = { kind: "project", id: "site" };
const owner = "owner";
test("independent processes serialize one revision and persist across restart", async (t) => {
	const { dir, add, act } = fixture(t);
	const m = add("排版原稿");
	const module = new URL("../plugins/roamblocks-home/memory.ts", import.meta.url).href;
	async function run(op: string, text: string) {
		const call = JSON.stringify([dir, owner, bot, { op, id: m.id, title: m.title, text, revision: 1 }]);
		const script = `import {manage} from ${JSON.stringify(module)};try{console.log(manage(...${call}).rows[0].text)} catch(e){if(!String(e).includes('版本已变化'))throw e;console.log('conflict')}`;
		const { stdout } = await promisify(execFile)(process.execPath, ["--input-type=module", "-e", script], {
			windowsHide: true,
		});
		return stdout.trim();
	}
	const results = await Promise.all([run("edit", "稿一"), run("edit", "稿二")]);
	assert.equal(results.filter((v) => v === "conflict").length, 1);
	assert.equal(
		await run("list", ""),
		results.find((v) => v !== "conflict"),
	);
	assert.equal(act({ op: "history", id: m.id }).history.length, 2);
});
function fixture(t: TestContext) {
	const dir = mkdtempSync(join(tmpdir(), "rb-memory-"));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const act = (a: Action, scope = bot) => manage(dir, owner, scope, a, [bot.id, "worker:" + bot.id]);
	const add = (text: string, scope = bot) =>
		act({ op: "add", title: "排版", text, request: randomUUID() }, scope).rows[0];
	const recall = (query: string, scope = bot, sharedAs?: string) =>
		remember(dir, owner, scope, { who: "test", source: randomUUID(), capture: true, query, sharedAs });
	return { dir, act, add, recall };
}
test("private recall, worker grants and revocation stay separate", (t) => {
	const { dir, act, add, recall } = fixture(t);
	add("只在本人会话使用");
	add("仅授权项目可见", project);
	assert.match(recall("排版"), /本人会话/);
	assert.equal(recall("排版", { ...bot, id: "bot2" }), "");
	assert.equal(recall("排版", { kind: "bunny", id: bot.id }), "");
	assert.equal(manage(dir, "other", bot, { op: "list" }).rows.length, 0);
	assert.throws(() => act({ op: "grant", id: "other", flag: true }, project));
	assert.equal(recall("排版", project, bot.id), "");
	act({ op: "grant", id: bot.id, flag: true }, project);
	assert.match(recall("排版", project, bot.id), /仅授权项目/);
	assert.equal(recall("排版", project, "worker:" + bot.id), "");
	act({ op: "grant", id: "worker:" + bot.id, flag: true }, project);
	assert.doesNotMatch(recall("排版", project, "worker:" + bot.id), /本人会话/);
	act({ op: "grant", id: bot.id, flag: false }, project);
	assert.equal(recall("排版", project, bot.id), "");
});
test("reopen, stale edit, archive, history, forget and replay", (t) => {
	const { act, add, recall } = fixture(t);
	const m = add("原版");
	const newer = act({ op: "edit", id: m.id, revision: m.revision, title: m.title, text: "新版" }).rows[0];
	assert.throws(() => act({ op: "forget", id: m.id, revision: m.revision }));
	assert.equal(act({ op: "history", id: m.id }).history.length, 2);
	assert.match(recall("排版"), /新版/);
	let row = act({ op: "archive", id: m.id, revision: newer.revision }).rows[0];
	assert.equal(recall("排版"), "");
	row = act({ op: "restore", id: m.id, revision: row.revision }).rows[0];
	assert.match(recall("排版"), /新版/);
	act({ op: "forget", id: m.id, revision: row.revision });
	recall("记住：新版");
	recall("记住：原版");
	assert.equal(act({ op: "list" }).rows.length, 0);
});
test("candidates require opt-in, approval and clean source; explicit memory persists", (t) => {
	const { act, recall, dir } = fixture(t);
	recall("我喜欢蓝色");
	assert.equal(act({ op: "list" }).rows.length, 0);
	act({ op: "capture", flag: true });
	recall("我喜欢蓝色");
	recall("我喜欢蓝色");
	recall("记住：我的密码");
	assert.equal(recall("蓝色"), "");
	const list = act({ op: "list" }).rows;
	assert.equal(list.length, 1);
	act({ op: "approve", id: list[0].id, revision: 1 });
	assert.match(recall("蓝色"), /喜欢蓝色/);
	assert.match(recall("记住：项目使用独立分支"), /项目使用独立分支/);
	remember(dir, owner, bot, { query: "只读目录需核对", lesson: true, capture: true, source: "验收 3", who: "任务" });
	assert.equal(recall("只读目录"), "");
	assert.equal(act({ op: "list" }).rows.length, 3);
	act({ op: "recall", flag: false });
	assert.equal(recall("蓝色"), "");
});

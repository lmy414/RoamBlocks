import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { Workspaces } from "./state.ts";

function store(t, path = ":memory:") {
	const db = new DatabaseSync(path);
	t.after(() => db.close());
	return new Workspaces(db);
}

test("创建、更新、关联和解除关联均返回普通 JSON，重复操作保持版本", (t) => {
	const state = store(t);
	const input = { name: "事项", requestId: "a" };
	const a = state.spaceCreate(input);
	const b = state.spaceCreate({ name: "第二项", requestId: "b" });
	assert.deepEqual(state.spaceList(), [b, a]);
	assert.deepEqual(state.spaceCreate(input), a);
	assert.throws(() => state.spaceCreate({ ...input, name: "新名称" }), /请求标识/);
	assert.equal(a.context, "");
	const linked = state.link({ id: a.id, session: "s" });
	assert.deepEqual(linked.sessions, ["s"]);
	assert.equal(linked.revision, a.revision + 1);
	assert.deepEqual(state.link({ id: a.id, session: "s" }), linked);
	assert.throws(() => state.link({ id: b.id, session: "s" }), /其他空间/);
	assert.deepEqual(state.link({ id: b.id, session: "s", remove: true }), b);
	assert.throws(() => state.spaceUpdate({ id: a.id, revision: a.revision, name: "过期更新" }), /版本冲突/);
	const changed = state.spaceUpdate({ id: a.id, revision: linked.revision, context: "## 最新进展\n已完成" });
	assert.deepEqual(state.spaceCreate(input), changed);
	assert.deepEqual(JSON.parse(JSON.stringify(changed)), changed);
	const unlinked = state.link({ id: a.id, session: "s", remove: true });
	assert.deepEqual(unlinked.sessions, []);
	assert.deepEqual(state.link({ id: a.id, session: "s", remove: true }), unlinked);
	assert.deepEqual(state.link({ id: b.id, session: "s" }).sessions, ["s"]);
	assert.equal(state.spaceUpdate({ id: a.id, context: "" }).context, "");
});

test("无效输入、未知空间和标识越界均拒绝，错误不含原文", (t) => {
	const state = store(t);
	const requestId = "a";
	for (const name of [" ", "x".repeat(161), "a\0b", "\ud800"]) {
		assert.throws(() => state.spaceCreate({ name, requestId }));
	}
	assert.throws(() => state.spaceCreate({ name: "正常", context: "x".repeat(16001), requestId }));
	assert.throws(() => state.spaceCreate({ name: "正常", requestId: "" }));
	const input = { kind: "constraint", text: "规则", requestId };
	for (const patch of [
		{ kind: "bad" },
		{ text: " " },
		{ text: "x".repeat(4001) },
		{ expiresAt: 1 },
		{ expiresAt: NaN },
		{ expiresAt: 1.5 },
		{ space: "missing" },
	]) {
		assert.throws(() => state.ledgerAdd({ ...input, ...patch }));
	}
	assert.throws(() => state.ledgerClose({ id: "missing", note: "关闭" }));
	assert.throws(() => state.ledgerList("missing"));
	assert.throws(() => state.brief("missing"));
	assert.throws(
		() => state.spaceGet("private"),
		(error) => !error.message.includes("private"),
	);
	assert.deepEqual(state.spaceList(), []);
	assert.deepEqual(state.ledgerList(), []);
});

test("同类同范围替代只生效一次，关闭可重试", (t) => {
	const state = store(t);
	const space = state.spaceCreate({ name: "事项", requestId: "space" }).id;
	const original = { kind: "correction", text: "旧约定", requestId: "old" };
	const old = state.ledgerAdd(original);
	const next = { ...original, requestId: "new", supersedes: old.id, text: "新约定" };
	assert.throws(() => state.ledgerAdd({ ...next, space }), /同类同范围/);
	assert.throws(() => state.ledgerAdd({ ...next, kind: "constraint" }), /同类同范围/);
	assert.deepEqual(state.ledgerList(), [old]);
	const updated = state.ledgerAdd(next);
	assert.deepEqual(state.ledgerAdd(next), updated);
	assert.throws(() => state.ledgerAdd({ ...next, text: "冲突" }), /请求标识/);
	assert.throws(() => state.ledgerAdd({ ...next, requestId: "again" }), /有效条目/);
	assert.equal(state.ledgerAdd(original).status, "superseded");
	assert.deepEqual(state.ledgerList(), [updated]);
	const close = { id: updated.id, note: "已处理" };
	const done = state.ledgerClose(close);
	assert.equal(done.status, "done");
	assert.deepEqual(state.ledgerClose(close), done);
	assert.throws(() => state.ledgerClose({ ...close, note: "冲突" }));
	assert.deepEqual(state.ledgerList(), []);
	assert.doesNotMatch(state.brief(), /旧约定|新约定|已处理/);
});

test("到期时立即隐藏，重试不复活，过期条目不能替代或关闭", (t) => {
	t.mock.timers.enable({ apis: ["Date"], now: 1000 });
	const state = store(t);
	const input = { kind: "open_question", text: "待确认", requestId: "q", expiresAt: 1001 };
	const row = state.ledgerAdd(input);
	assert.deepEqual(state.ledgerList(), [row]);
	t.mock.timers.tick(1);
	assert.deepEqual(state.ledgerList(), []);
	assert.doesNotMatch(state.brief(), /待确认/);
	assert.equal(state.ledgerAdd(input).closedAt, 1001);
	assert.throws(() => state.ledgerClose({ id: row.id, note: "已答" }));
	assert.throws(() => state.ledgerAdd({ ...input, expiresAt: 2000, requestId: "q2", supersedes: row.id }));
});

test("简报包含全局和本空间，隔离其他空间及会话标识，超限优先保留约束", (t) => {
	const state = store(t);
	const a = state.spaceCreate({ name: "../甲", context: "## 甲进展", requestId: "a" });
	const b = state.spaceCreate({ name: "乙", context: "乙进展", requestId: "b" });
	state.link({ id: a.id, session: "session-private" });
	const global = state.ledgerAdd({ kind: "constraint", text: "共用", requestId: "g" });
	const local = state.ledgerAdd({ kind: "context_gap", text: "甲缺口", space: a.id, requestId: "l" });
	state.ledgerAdd({ kind: "open_question", text: "乙问题", space: b.id, requestId: "q" });
	assert.deepEqual(state.ledgerList(), [global]);
	assert.deepEqual(state.ledgerList(a.id), [local, global]);
	assert.match(state.brief(a.id), /甲进展[\s\S]*共用[\s\S]*甲缺口/);
	assert.doesNotMatch(state.brief(a.id), /乙|session-private/);
	assert.doesNotMatch(state.brief(b.id), /甲|session-private/);
	assert.doesNotMatch(state.brief(), /甲|乙/);
	state.spaceUpdate({ id: a.id, context: "x".repeat(3999) + "😀".repeat(5000) });
	state.ledgerAdd({ kind: "open_question", text: "y".repeat(4000), space: a.id, requestId: "long" });
	const brief = state.brief(a.id);
	assert.ok(brief.length <= 8000 && brief.isWellFormed());
	assert.match(brief, /共用[\s\S]*另有 1 条/);
	assert.doesNotMatch(brief, /yyyy/);
});

test("两个连接和重启共用请求记录、空间版本及账本", (t) => {
	const dir = mkdtempSync("./state-test-");
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const path = join(dir, "state.sqlite");
	using db = new DatabaseSync(path);
	using other = new DatabaseSync(path);
	const first = new Workspaces(db);
	const second = new Workspaces(other);
	const input = { name: "项目", requestId: "a" };
	const a = first.spaceCreate(input);
	assert.deepEqual(second.spaceCreate(input), a);
	const linked = second.link({ id: a.id, session: "s" });
	assert.throws(() => first.spaceUpdate({ id: a.id, revision: a.revision, name: "冲突" }));
	const entry = { kind: "constraint", text: "规则", requestId: "g" };
	const row = first.ledgerAdd(entry);
	db.close();
	other.close();
	using reopenedDb = new DatabaseSync(path);
	const reopened = new Workspaces(reopenedDb);
	assert.deepEqual(reopened.spaceGet(a.id), linked);
	assert.deepEqual(reopened.ledgerAdd(entry), row);
	assert.deepEqual(reopened.ledgerList(), [row]);
});

test("替代写入中断时回滚，数据库错误不泄露原文", (t) => {
	const db = new DatabaseSync(":memory:");
	t.after(() => db.close());
	const state = new Workspaces(db);
	const input = { kind: "constraint", text: "约定", requestId: "old" };
	const old = state.ledgerAdd(input);
	db.exec("CREATE TRIGGER fail BEFORE INSERT ON rb_ledger BEGIN SELECT RAISE(ABORT,'private'); END");
	assert.throws(
		() => state.ledgerAdd({ ...input, requestId: "new", supersedes: old.id }),
		(error) => !error.message.includes("private"),
	);
	assert.equal(db.isTransaction, false);
	assert.deepEqual(state.ledgerList(), [old]);
});

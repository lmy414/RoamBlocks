import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { Memories } from "./memory.ts";
import { Workspaces } from "./state.ts";

function fixture(t) {
	const dir = mkdtempSync("memory-test-");
	const path = join(dir, "memory.sqlite");
	let db = new DatabaseSync(path);
	t.after(() => {
		db.close();
		rmSync(dir, { recursive: true });
	});
	const spaces = new Workspaces(db);
	const a = spaces.spaceCreate({ name: "甲", requestId: "space-a" }).id;
	const b = spaces.spaceCreate({ name: "乙", requestId: "space-b" }).id;
	return {
		a,
		b,
		path,
		get db() {
			return db;
		},
		memory: new Memories(db),
		reopen(options = {}) {
			db.close();
			db = new DatabaseSync(path, options);
			return new Memories(db);
		},
	};
}

const input = { title: "偏好", text: "  站长原话\n保留空白  ", source: "站长明确记录", requestId: "first" };

test("重开文件后按事项检索，回忆只包含本事项和全局数据", (t) => {
	const f = fixture(t);
	const global = f.memory.add(input);
	const a = f.memory.add({ ...input, space: f.a, requestId: "a", text: "偏好用 TypeScript", tags: ["开发工具"] });
	const b = f.memory.add({ ...input, space: f.b, requestId: "b", text: "乙方独有内容", pinned: true });
	const memory = f.reopen();
	assert.deepEqual(memory.get(global.id), global);
	assert.equal(global.text, input.text);
	assert.equal(global.source, input.source);
	assert.deepEqual(memory.list(), [global]);
	assert.deepEqual(memory.list(f.a), [a, global]);
	assert.deepEqual(memory.list(f.b), [b, global]);
	assert.deepEqual(memory.all(), [b, a, global]);
	assert.deepEqual(memory.search({ query: "开发", space: f.a }), [a]);
	assert.deepEqual(memory.search({ query: "SCRIPT", space: f.a }), [a]);
	assert.deepEqual(memory.search({ query: "偏好 TypeScript", space: f.a, limit: 1 }), [a]);
	assert.deepEqual(memory.search({ query: "开发" }), []);
	assert.deepEqual(memory.search({ query: "乙方", space: f.a }), []);
	assert.equal(memory.recall(""), "");
	assert.equal(memory.recall("无关", f.a), "");
	assert.match(memory.recall("", f.b), /乙方独有内容/);
	const recall = memory.recall("偏好", f.a);
	assert.match(recall, /仅供参考/);
	assert.match(recall, /TypeScript/);
	assert.match(recall, /站长原话/);
	assert.doesNotMatch(recall, /乙方/);
	assert.doesNotMatch(memory.recall("偏好"), /TypeScript|乙方/);
	assert.throws(() => memory.add({ ...input, space: "missing", requestId: "bad" }), /空间不存在/);
	assert.throws(() => memory.recall("偏好", "missing"), /空间不存在/);
});

test("关键词命中按置顶、标签、标题、正文及近期排序，回忆有界且保留 JSON 边界", (t) => {
	const { memory } = fixture(t);
	const body = memory.add({ ...input, text: "blue" });
	const title = memory.add({ ...input, requestId: "title", title: "Blue" });
	const tag = memory.add({ ...input, requestId: "tag", tags: ["BLUE"] });
	const pin = memory.add({ ...input, requestId: "pin", pinned: true, text: "blue" });
	assert.deepEqual(memory.search({ query: "Ｂｌｕｅ" }), [pin, tag, title, body]);
	assert.deepEqual(memory.search({ query: "不可见" }), []);
	const later = memory.add({ ...input, requestId: "later", text: "blue" });
	assert.deepEqual(memory.search({ query: "blue" }), [pin, tag, title, later, body]);
	for (let i = 0; i < 8; i++) {
		memory.add({ ...input, requestId: String(i), pinned: true, text: `"]\n${"🐇".repeat(5000)}` });
	}
	const recall = memory.recall("");
	assert.ok(recall.length <= 4000 && recall.isWellFormed());
	const records = JSON.parse(recall.slice(recall.indexOf("\n") + 1));
	assert.ok(records.length > 0);
	assert.ok(records.every((record) => record.pinned));
	assert.match(records[0].text, /…$/);
});

test("自然中文召回保留完整短语优先级，过滤单字和常见问句用语", (t) => {
	const f = fixture(t);
	const tea = f.memory.add({ title: "茶饮偏好", text: "点奶茶时选无糖，去冰", tags: ["奶茶"], requestId: "tea" });
	const memory = f.reopen();
	for (const query of [
		"我点奶茶要注意什么",
		"帮我选一杯奶茶吧",
		"我想喝奶茶",
		"帮我查一下奶茶的偏好",
		"我要无糖",
		"今天去冰吗",
		"请告诉我茶饮习惯",
	]) {
		assert.deepEqual(memory.search({ query }), [tea]);
		assert.match(memory.recall(query), /点奶茶时选无糖，去冰/);
	}
	const noise = "帮我看看今天有什么需要注意的地方，应该怎么选择呢？".repeat(30);
	for (const query of ["帮我选一杯咖啡吧", "我点外卖要注意什么", "今天的天气怎么样", "帮我看看我的日程", noise]) {
		assert.equal(memory.recall(query), "");
		assert.deepEqual(memory.search({ query }), []);
	}
	assert.match(memory.recall(`${noise}奶茶`), /去冰/);
	const exact = memory.add({ title: "饮品", text: "帮我选一杯奶茶吧", requestId: "full" });
	assert.deepEqual(memory.search({ query: "帮我选一杯奶茶吧" }), [exact, tea]);
});

test("中英文紧邻或混合时按关键词匹配，事项和全局隔离", (t) => {
	const f = fixture(t);
	const global = f.memory.add({ title: "工具", text: "Node.js", tags: ["TypeScript"], requestId: "g" });
	const a = f.memory.add({ title: "开发规范", text: "使用 TypeScript 严格模式", space: f.a, requestId: "a" });
	const b = f.memory.add({ title: "开发规范", text: "乙方 TypeScript 配置", space: f.b, requestId: "b" });
	const memory = f.reopen();
	const query = "帮我查一下TypeScript开发规范";
	assert.deepEqual(memory.search({ query, space: f.a }), [a, global]);
	assert.deepEqual(memory.search({ query }), [global]);
	assert.deepEqual(memory.search({ query: "Please help me find TYPESCRIPT", space: f.b }), [global, b]);
	assert.match(memory.recall(query, f.a), /严格模式/);
	assert.doesNotMatch(memory.recall(query, f.a), /乙方/);
});

test("归并候选只包含同范围的相关记忆，查询和汇总均不修改数据", (t) => {
	const f = fixture(t);
	const base = { title: "饮品", text: "点奶茶要去冰", tags: ["奶茶"] };
	const global = f.memory.add({ ...base, requestId: "g" });
	const first = f.memory.add({ ...base, requestId: "a", space: f.a });
	const second = f.memory.add({ title: "糖度", text: "奶茶选无糖", tags: ["奶茶"], requestId: "a2", space: f.a });
	const unrelated = f.memory.add({ title: "日程", text: "周末打球", requestId: "a3", space: f.a });
	const other = f.memory.add({ ...base, requestId: "b", space: f.b });
	const memory = f.reopen({ readOnly: true });
	assert.deepEqual(memory.suggestions(), []);
	assert.deepEqual(memory.suggestions(f.b), []);
	const suggestions = memory.suggestions(f.a);
	assert.equal(suggestions.length, 1);
	assert.deepEqual(new Set(suggestions[0].ids), new Set([first.id, second.id]));
	assert.match(suggestions[0].reason, /标签/);
	assert.equal(memory.recall(""), "");
	assert.doesNotMatch(memory.summary(), /糖度|周末打球/);
	assert.match(memory.summary(f.a), /可见记忆共 4 条/);
	assert.match(memory.summary(f.a), /周末打球/);
	assert.doesNotMatch(memory.summary(f.b), /糖度|周末打球/);
	assert.deepEqual(memory.all(), [other, unrelated, second, first, global]);
	assert.throws(() => memory.suggestions("missing"), /空间不存在/);
	assert.throws(() => memory.summary("missing"), /空间不存在/);
});

test("归并候选与汇总有界，忽略泛化标签和过期版本", (t) => {
	const { memory } = fixture(t);
	const original = memory.add({ title: "旧标题", text: "旧版正文", requestId: "old", tags: ["偏好"] });
	memory.update({ ...original, title: "新标题", text: "新版正文" });
	memory.add({ title: "旧标题", text: "另一个正文", requestId: "new", tags: ["偏好"] });
	assert.deepEqual(memory.suggestions(), []);
	for (let i = 0; i < 15; i++) {
		memory.add({ title: "饮食习惯", text: `记忆${i}${"茶".repeat(2000)}`, requestId: String(i) });
	}
	assert.equal(memory.suggestions().length, 10);
	assert.ok(memory.suggestions().every(({ ids, reason }) => ids.length === 2 && reason === "标题相同"));
	const summary = memory.summary();
	assert.ok(summary.length <= 4000);
	assert.match(summary, /可见记忆共 17 条/);
	assert.doesNotMatch(summary, /旧版正文/);
	assert.ok(JSON.parse(summary.slice(summary.indexOf("\n") + 1)).length > 0);
});

test("只读连接可读取记忆，超长且转义密集的置顶内容仍有可解析的摘要", (t) => {
	const f = fixture(t);
	const entry = f.memory.add({
		...input,
		space: f.a,
		pinned: true,
		text: `第一行${"\n".repeat(10000)}`,
		title: "标题",
		tags: Array.from({ length: 32 }, (_, i) => String(i) + '"'.repeat(60)),
	});
	const memory = f.reopen({ readOnly: true });
	assert.deepEqual(memory.list(f.a), [entry]);
	const recall = memory.recall("", f.a);
	assert.ok(recall.length <= 4000);
	const [record] = JSON.parse(recall.slice(recall.indexOf("\n") + 1));
	assert.equal(record.title, entry.title);
	assert.equal(record.truncated, true);
});

test("版本冲突拒绝过期修正和删除，重试返回最新版本，历史只供显式读取", (t) => {
	const f = fixture(t);
	const original = f.memory.add(input);
	const updated = f.memory.update({ ...original, text: "修正内容", tags: ["新"], pinned: true });
	const memory = f.reopen();
	assert.equal(updated.revision, 2);
	assert.equal(updated.source, original.source);
	assert.deepEqual(memory.history(original.id), [original, updated]);
	assert.deepEqual(memory.add(input), updated);
	assert.deepEqual(memory.update({ id: updated.id, revision: 2 }), updated);
	assert.throws(() => memory.add({ ...input, title: "另一个请求" }), /请求标识/);
	assert.throws(() => memory.update({ ...original, text: "过期" }), /版本冲突/);
	assert.throws(() => memory.forget(original), /版本冲突/);
	assert.deepEqual(memory.search({ query: "原话" }), []);
	assert.deepEqual(memory.get(updated.id), updated);
});

test("遗忘后正文、历史、来源及请求原文清除，重开后重试无法复活", (t) => {
	const f = fixture(t);
	const data = {
		...input,
		text: "old-private-marker",
		source: "source-private-marker",
		requestId: "request-private-marker",
	};
	const original = f.memory.add(data);
	const updated = f.memory.update({ ...original, text: "new-private-marker" });
	assert.deepEqual(f.memory.forget(updated), { id: original.id, forgotten: true });
	const memory = f.reopen();
	assert.deepEqual(memory.history(original.id), []);
	assert.throws(() => memory.get(original.id), /不存在/);
	assert.throws(() => memory.add(data), /遗忘/);
	assert.throws(() => memory.add({ ...data, text: "换内容" }), /遗忘/);
	assert.deepEqual(memory.all(), []);
	assert.equal(
		f.db.prepare("SELECT count(*) AS n FROM rb_memory_requests WHERE fingerprint IS NULL AND memoryId IS NULL").get()
			.n,
		1,
	);
	assert.equal(readFileSync(f.path).includes("private-marker"), false);
});

test("归并核对范围和版本，写入失败整体回滚，成功后重试不复活", (t) => {
	const f = fixture(t);
	const first = f.memory.add({ ...input, space: f.a, pinned: true });
	const second = f.memory.add({ ...input, space: f.a, requestId: "second" });
	const other = f.memory.add({ ...input, space: f.b, requestId: "other" });
	const data = { ...input, requestId: "merge", ids: [first.id, second.id], revisions: [1, 1], text: "归并内容" };
	assert.throws(() => f.memory.merge({ ...data, ids: [first.id, other.id] }), /同一空间/);
	assert.throws(() => f.memory.merge({ ...data, ids: [first.id, first.id] }), /不同记忆/);
	assert.throws(() => f.memory.merge({ ...data, revisions: [1, 2] }), /版本冲突/);
	f.db.exec("CREATE TRIGGER fail_insert BEFORE INSERT ON rb_memory_versions BEGIN SELECT RAISE(ABORT,'test'); END");
	assert.throws(() => f.memory.merge(data), /写入失败/);
	assert.deepEqual(f.memory.get(first.id), first);
	assert.deepEqual(f.memory.get(second.id), second);
	f.db.exec("DROP TRIGGER fail_insert");
	const merged = f.memory.merge(data);
	const memory = f.reopen();
	assert.equal(merged.space, f.a);
	assert.equal(merged.pinned, true);
	assert.deepEqual(memory.merge(data), merged);
	assert.deepEqual(memory.list(f.a), [merged]);
	assert.deepEqual(memory.list(f.b), [other]);
	assert.deepEqual(memory.history(first.id), []);
	assert.deepEqual(memory.search({ query: "原话", space: f.a }), []);
	assert.throws(() => memory.add({ ...input, space: f.a, pinned: true }), /归并/);
	memory.forget(merged);
	assert.throws(() => f.reopen().merge(data), /遗忘/);
});

test("明显机密和无效字段在记录、修正和归并时被拒绝，错误不回显内容", (t) => {
	const { memory } = fixture(t);
	const sample = "密码：fake-private-value";
	const pemType = "PRIVATE KEY";
	const url = new URL("https://example.invalid");
	url.username = "example";
	url.password = "example";
	for (const patch of [
		{ title: sample },
		{ text: `-----BEGIN ${pemType}-----` },
		{ tags: [sample] },
		{ source: "Bearer fake-private-value" },
		{ text: "api_key = fake-private-value" },
		{ text: url.href },
	]) {
		const [value] = Object.values(patch).flat();
		assert.throws(
			() => memory.add({ ...input, ...patch }),
			(error) =>
				/机密/.test(error.message) && !error.message.includes("private-value") && !error.message.includes(value),
		);
	}
	for (const patch of [
		{ title: " " },
		{ text: "\0" },
		{ tags: [null] },
		{ pinned: "yes" },
		{ space: null },
		{ requestId: "" },
	]) {
		assert.throws(() => memory.add({ ...input, ...patch }));
	}
	assert.deepEqual(memory.all(), []);
	const first = memory.add(input);
	const second = memory.add({ ...input, requestId: "second" });
	assert.throws(() => memory.update({ ...first, text: sample }), /机密/);
	assert.throws(() => memory.merge({ ...input, ids: [first.id, second.id], revisions: [1, 1], text: sample }), /机密/);
	assert.deepEqual(memory.history(first.id), [first]);
	assert.deepEqual(memory.get(second.id), second);
});

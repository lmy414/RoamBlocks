import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fixture } from "./fixture.mjs";
import { Gateway } from "./gateway.mjs";
import { obj, str } from "./schema.mjs";
import * as workspace from "./workspace/index.mjs";

test("仅接受本地身份，拒绝越权字段和未声明权限", async (t) => {
	const { address, headers, call, read } = await fixture(t);
	const url = `http://${address()}/v1/contract`;
	assert.equal((await fetch(url)).status, 401);
	assert.equal((await fetch(url, { headers: { ...headers, origin: "http://example.invalid" } })).status, 403);
	const { result } = await (await fetch(url, { headers })).json();
	const all = JSON.parse(readFileSync(new URL("./api.v1.json", import.meta.url)));
	delete all.methods["project.pickRoot"];
	for (const key of Object.keys(all.methods)) if (key.startsWith("workspace.")) delete all.methods[key];
	all.websocket.streams.methods = {};
	assert.deepEqual(result, all);
	await call("session.topic", { title: "主题", actorId: "agent" }, undefined, "new", "INVALID_ARGUMENT");
	await read("session.topic", { title: "主题" }, undefined, "INVALID_ARGUMENT");
	await read("session.get", { sessionId: "main" }, "other", "NOT_FOUND");
	await read("project.get", {}, undefined, "INVALID_ARGUMENT");
});
test("运行时诊断不进入服务状态", async (t) => {
	const runtime = {
		status: () => ({ available: false, reason: "合成内部诊断" }),
		close: async () => {},
	};
	const { read } = await fixture(t, { runtime, evidenceOnly: [] });
	const status = await read("service.status");
	assert.equal(status.available, false);
	assert.equal(status.reason, "运行时暂不可用");
});
test("网关与工作现场只接受省略或布尔 true 的单标签确认", async (t) => {
	const dir = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-browser-contract-")));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	const root = join(dir, "project");
	const data = join(dir, "data");
	mkdirSync(root);
	mkdirSync(data);
	const url = "http://127.0.0.1:1234/";
	const gateway = new Gateway({
		file: join(data, "db"),
		workspace,
		browser: { executable: process.execPath },
		desktop: { pickRoot: () => root, blockedBrowserOrigins: new Set([new URL(url).origin]) },
	});
	try {
		const signal = new AbortController().signal;
		const rpc = (method, params, projectId, write = true) =>
			gateway.call(
				{ method, params, ...(projectId ? { projectId } : {}) },
				write ? randomUUID() : null,
				signal,
			);
		await rpc("project.pickRoot", {}, null, false);
		const project = await rpc("project.create", { name: "合成项目", botName: "合成 Bot", roots: [root] });
		const params = { url, width: 640, height: 400 };
		const open = (extra = {}) => rpc("workspace.browser.open", { ...params, ...extra }, project.id);
		await assert.rejects(open(), { code: "UNAVAILABLE" });
		// A true confirmation gets through both validators, but cannot grant a protected port.
		await assert.rejects(open({ confirmOrigin: true }), { code: "FORBIDDEN" });
		for (const confirmOrigin of [false, "true", "false", 1, null])
			await assert.rejects(open({ confirmOrigin }), { code: "INVALID_ARGUMENT" });
	} finally {
		await gateway.close();
	}
});

test(
	"桌面浏览器经本机 HTTP 获取契约，单标签确认为一次性",
	{
		skip: !process.env.MIO_BROWSER,
		timeout: 45000,
	},
	async (t) => {
		let visited = 0;
		const site = createServer((_req, res) => {
			visited++;
			res.setHeader("content-type", "text/html; charset=utf-8");
			res.end("<p>合成回环站点</p>");
		});
		site.listen(0, "127.0.0.1");
		await once(site, "listening");
		t.after(() => site.close());
		let choice;
		const otherOrigin = "http://127.0.0.1:1";
		const { address, headers, call, read, root } = await fixture(t, {
			desktop: { pickRoot: () => choice, blockedBrowserOrigins: new Set([otherOrigin]) },
			workspace,
			browser: { executable: process.env.MIO_BROWSER },
			evidenceOnly: [],
		});
		const res = await fetch(`http://${address()}/v1/contract`, {
			headers,
			signal: AbortSignal.timeout(5000),
		});
		assert.equal(res.status, 200);
		const { result: api } = await res.json();
		const published = JSON.parse(readFileSync(new URL("./api.v1.json", import.meta.url)));
		const schema = api.methods["workspace.browser.open"].params;
		assert.deepEqual(schema, published.methods["workspace.browser.open"].params);
		assert.deepEqual(schema.properties.confirmOrigin, { type: "boolean", enum: [true] });
		assert.ok(!schema.required.includes("confirmOrigin"));

		const noRoot = await call("project.create", { name: "无目录项目", botName: "合成 Bot 一" });
		choice = realpathSync.native(root);
		assert.deepEqual(await read("project.pickRoot"), { path: choice });
		const scoped = await call("project.create", {
			name: "已选目录项目",
			botName: "合成 Bot 二",
			roots: [choice],
		});
		const url = `http://127.0.0.1:${site.address().port}/`;
		const params = { url, width: 640, height: 400 };
		const confirmed = { ...params, confirmOrigin: true };
		const open = (project, params, error) =>
			call("workspace.browser.open", params, project.id, randomUUID(), error);
		const list = (project) => read("workspace.browser.list", {}, project.id);

		await open(noRoot, params, "UNAVAILABLE");
		await open(noRoot, confirmed, "UNAVAILABLE");
		assert.deepEqual(await list(noRoot), []);
		for (const confirmOrigin of [false, "true"])
			await open(scoped, { ...params, confirmOrigin }, "INVALID_ARGUMENT");
		await open(scoped, { ...confirmed, url: `http://${address()}/` }, "FORBIDDEN");
		await open(scoped, { ...confirmed, url: otherOrigin }, "FORBIDDEN");
		await open(scoped, params, "UNAVAILABLE");
		// Cancelling the desktop prompt sends no confirmation. An unconfirmed retry must still fail.
		await open(scoped, params, "UNAVAILABLE");
		assert.deepEqual(await list(scoped), []);
		assert.equal(visited, 0);

		const tab = await open(scoped, confirmed);
		assert.equal(tab.url, url);
		assert.ok(visited > 0);
		assert.deepEqual(
			(await list(scoped)).map(({ id }) => id),
			[tab.id],
		);
		assert.deepEqual(await list(noRoot), []);
		await open(scoped, params, "UNAVAILABLE");
		await call("workspace.browser.close", { id: tab.id }, noRoot.id, randomUUID(), "NOT_FOUND");
		await call("workspace.browser.close", { id: tab.id }, scoped.id);
		assert.deepEqual(await list(scoped), []);
		await open(scoped, params, "UNAVAILABLE");

		renameSync(choice, `${choice}-moved`);
		const missing = await fetch(`http://${address()}/v1/rpc`, {
			headers,
			method: "POST",
			body: JSON.stringify({ method: "workspace.browser.list", params: {}, projectId: scoped.id }),
			signal: AbortSignal.timeout(5000),
		});
		assert.equal(missing.status, 403);
		assert.deepEqual((await missing.json()).error, { code: "FORBIDDEN", message: "目录授权失效" });
	},
);

test("项目模板、目录授权、身份与暂停归档隔离", async (t) => {
	const { call, read, root, restart } = await fixture(t);
	const p = await call("project.create", {
		name: "项目一",
		botName: "工程一",
		roots: [root],
		permissions: ["execute"],
	});
	const b = await call("project.create", { name: "项目二", botName: "工程二" });
	assert.deepEqual(b.permissions, []);
	await call("project.update", { revision: 1, changes: { roots: [root] } }, b.id, "overlap", "CONFLICT");
	mkdirSync(join(root, "child"));
	await call(
		"project.update",
		{ revision: 1, changes: { roots: [join(root, "child")] } },
		b.id,
		"child",
		"FORBIDDEN",
	);
	const { items } = await read("session.list", {}, p.id);
	assert.deepEqual(
		items.map((s) => s.role),
		["main", "listener", "planner", "reviewer"],
	);
	await read("session.get", { sessionId: items[0].id }, b.id, "NOT_FOUND");
	await call("message.send", { sessionId: items[1].id, text: "不能直接唤醒" }, p.id, "watch", "FORBIDDEN");
	await call("project.state", { revision: 1, state: "paused" }, p.id);
	await restart();
	await call("message.send", { sessionId: items[0].id, text: "暂停" }, p.id, "paused", "FORBIDDEN");
	await call("project.state", { revision: 2, state: "archived" }, p.id);
	await call("project.state", { revision: 3, state: "active" }, p.id);
	assert.equal((await read("session.list", {}, p.id)).items[0].id, items[0].id);
	assert.equal((await read("project.get", {}, b.id)).revision, 1);
});
test("断线重发只留一条消息，恢复草稿、附件和事件游标", async (t) => {
	const { call, read, restart, subscribe } = await fixture(t);
	const topic = await call("session.topic", { title: "出行" });
	const main = { sessionId: "main" };
	const draft = { ...main, revision: 0, text: "计划", attachments: [] };
	await call("draft.save", draft);
	const file = await call("attachment.put", { ...main, name: "note.txt", mime: "text/plain", data: "YQ==" });
	await read("attachment.get", { sessionId: topic.id, id: file.id }, undefined, "FORBIDDEN");
	const params = { ...main, text: "你好", attachments: [file.id] };
	const before = await read("service.status");
	const live = await subscribe({ after: before.cursor });
	assert.equal((await live.next()).ready, true);
	const messages = await Promise.all([
		call("message.send", params, undefined, "retry"),
		call("message.send", params, undefined, "retry"),
	]);
	assert.deepEqual(messages[0], messages[1]);
	assert.equal(messages[0].state, "queued");
	const e = (await live.next()).event;
	assert.equal(e.data.id, messages[0].id);
	live.ws.terminate();
	await call("draft.save", { ...draft, sessionId: topic.id, text: "别的主题" });
	await restart();
	assert.deepEqual(await call("message.send", params, undefined, "retry"), messages[0]);
	await call("message.send", { ...params, text: "不同" }, undefined, "retry", "CONFLICT");
	assert.equal((await read("message.list", main)).items.length, 1);
	assert.equal((await read("draft.get", main)).text, "计划");
	assert.equal((await read("attachment.get", { ...main, id: file.id })).data, "YQ==");
	const resume = await subscribe({ after: e.seq });
	await resume.next();
	assert.equal((await resume.next()).event.seq, e.seq + 1);
	assert.equal((await read("events.read", { after: e.seq, limit: 1 })).cursor, e.seq + 1);
});
test("现场只传授权，数据不落重放表，撤权后停止订阅", async (t) => {
	let revoked = false,
		closed = false;
	const spec = { params: obj({ input: str() }), capability: "workspace.terminal" };
	const workspace = {
		contract: {
			methods: { "workspace.input": { ...spec, write: true, result: str() } },
			streams: { "workspace.output": { ...spec, event: str() } },
		},
		createWorkspace: ({ roots, emit }) => ({
			call(_method, _params, ctx) {
				assert.equal(ctx.actorId, "owner");
				assert.deepEqual(ctx.roots, roots(ctx.projectId));
				emit(ctx.projectId, "workspace.changed", { id: "tty", kind: "terminal", action: "input" });
				return "terminal-output";
			},
			async subscribe(_method, _params, ctx, send) {
				await send("terminal-output");
				return () => {
					closed = ctx.signal.aborted;
				};
			},
			revoke() {
				revoked = true;
			},
			close() {},
		}),
	};
	const { call, root, subscribe, close, dir } = await fixture(t, { workspace, mockWorkspace: true });
	const p = await call("project.create", {
		name: "一",
		botName: "工程",
		roots: [root],
		permissions: ["workspace.terminal"],
	});
	const params = { input: "terminal-input" };
	await call("workspace.input", params, p.id, "first");
	await call("workspace.input", params, p.id, "first", "CONFLICT");
	const stream = await subscribe({ method: "workspace.output", params, projectId: p.id }, "/v1/stream");
	assert.equal((await stream.next()).event, "terminal-output");
	const renamed = await call(
		"project.update",
		{ revision: 1, changes: { avatar: "cat", name: "新名称" } },
		p.id,
	);
	assert.equal(renamed.grantVersion, p.grantVersion);
	assert.equal(revoked, false);
	const done = once(stream.ws, "close");
	await call("project.update", { revision: 2, changes: { permissions: [] } }, p.id);
	await done;
	await call("workspace.input", params, p.id, "first", "FORBIDDEN");
	await close();
	assert.ok(revoked && closed);
	assert.doesNotMatch(readFileSync(join(dir, "data", "db")).toString(), /terminal-input|terminal-output/);
});

test("离线专题、停止、隐藏与记忆合并通过同一接口恢复", async (t) => {
	const { call, read } = await fixture(t);
	const template = await read("project.template");
	assert.deepEqual((await read("project.list")).items, []);
	assert.deepEqual(template.permissions, []);
	const s = await call("session.topic", { title: "新话题" });
	const sessionId = s.id;
	assert.deepEqual(await read("session.get", { sessionId }), s);
	await call("session.edit", { id: s.id, revision: 1, title: "专题" });
	const sent = await call("message.send", { sessionId, text: "暂存" });
	const stopped = await call("message.stop", { id: sent.id, revision: 1, sessionId });
	const hidden = await call("message.hide", {
		sessionId,
		id: sent.id,
		revision: stopped.revision,
		hidden: true,
	});
	assert.equal((await read("message.list", { sessionId })).items.length, 0);
	await call("message.hide", { sessionId, id: sent.id, revision: hidden.revision, hidden: false });
	const base = { sessionId, source: null, confirm: true };
	const first = await call("memory.add", { ...base, title: "偏好", text: "阅读" });
	const second = await call("memory.add", { ...base, title: "计划", text: "听书" });
	const merged = await call("memory.merge", {
		id: first.id,
		revision: 1,
		other: { id: second.id, revision: 1 },
		title: "偏好",
		text: "阅读和听书",
	});
	assert.equal(merged.revision, 2);
	assert.equal((await read("memory.list", { sessionId, state: "active" })).items.length, 1);
	assert.equal((await read("plan.list", { sessionId })).items.length, 0);
});

test("聊天从最新分页，按可见消息定位到原会话", async (t) => {
	const { call, read, restart } = await fixture(t, { evidenceOnly: ["message.list"] });
	const main = { sessionId: "main" };
	const topic = await call("session.topic", { title: "另一个专题" });
	const send = (text, sessionId = "main") => call("message.send", { sessionId, text });
	const first = await send("最早");
	const hidden = await send("隐藏");
	const foreign = await send("不属于主聊", topic.id);
	const third = await send("第三条");
	const fourth = await send("第四条");
	const fifth = await send("第五条");
	const cancelled = await call("message.stop", { ...main, id: hidden.id, revision: hidden.revision });
	await call("message.hide", { ...main, id: hidden.id, revision: cancelled.revision, hidden: true });
	await call("draft.save", { ...main, revision: 0, text: "未发的草稿", attachments: [] });
	await restart();

	const ids = (page) => page.items.map(({ id }) => id);
	const older = await read("message.list", { ...main, limit: 2 });
	assert.deepEqual(ids(older), [first.id, third.id]);
	assert.deepEqual(ids(await read("message.list", { ...main, after: older.next })), [fourth.id, fifth.id]);
	const latest = await read("message.list", { ...main, newest: true, limit: 2 });
	assert.deepEqual(ids(latest), [fifth.id, fourth.id]);
	const subsequent = await send("翻页期间新增");
	const previous = await read("message.list", { ...main, newest: true, after: latest.next, limit: 2 });
	assert.deepEqual(ids(previous), [third.id, first.id]);
	assert.equal(previous.next, null);
	assert.deepEqual(ids(await read("message.list", { ...main, newest: true, limit: 1 })), [subsequent.id]);

	const anchor = await read("message.list", { ...main, newest: true, anchorId: fourth.id, limit: 2 });
	assert.deepEqual(ids(anchor), [fourth.id, third.id]);
	assert.deepEqual(ids(await read("message.list", { ...main, newest: true, after: anchor.next })), [
		first.id,
	]);
	for (const anchorId of [hidden.id, foreign.id]) {
		await read("message.list", { ...main, newest: true, anchorId }, undefined, "NOT_FOUND");
	}
	await read("message.list", { ...main, anchorId: first.id }, undefined, "INVALID_ARGUMENT");
	await read(
		"message.list",
		{ ...main, newest: true, anchorId: first.id, after: 10 },
		undefined,
		"INVALID_ARGUMENT",
	);
	assert.equal((await read("draft.get", main)).text, "未发的草稿");
});

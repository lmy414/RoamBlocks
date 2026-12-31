import assert from "node:assert/strict";
import { fork } from "node:child_process";
import { createHash, randomBytes, randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { setTimeout as wait } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const WebSocket = createRequire(import.meta.url)("ws");
const id = ({ id, revision }) => ({ id, revision });
async function until(read, ok) {
	const deadline = Date.now() + 12000;
	while (Date.now() < deadline) {
		const result = await read();
		if (ok(result)) return result;
		await wait(30);
	}
	assert.fail("客户端等待状态超时");
}
test("独立客户端复核八条路径", { timeout: 90000 }, async (t) => {
	const dir = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-windows-client-")));
	const root = join(dir, "project");
	const directory = join(dir, "release");
	for (const folder of [root, directory, join(dir, "data")]) mkdirSync(folder);
	const token = randomBytes(32).toString("hex");
	const headers = { authorization: `Bearer ${token}`, "content-type": "application/json" };
	const manifests = {};
	for (const version of ["v1", "v2"]) {
		const data = JSON.stringify({ version });
		writeFileSync(join(directory, `${version}.manifest.json`), data);
		manifests[version] = createHash("sha256").update(data).digest("hex");
	}
	const config = { release: { directory, manifests } };
	const setState = (state) => writeFileSync(join(directory, "state.json"), JSON.stringify(state));
	setState({ current: "v1", previous: null, next: "v2" });
	let child, base;
	async function stop() {
		if (child?.connected) {
			const done = once(child, "exit");
			child.send("close");
			await done;
		}
	}
	t.after(async () => {
		await stop();
		rmSync(dir, { recursive: true, force: true });
	});
	async function start() {
		child = fork(fileURLToPath(new URL("./server.mjs", import.meta.url)), [dir], {
			env: { ...process.env, MIO_TOKEN: token, MIO_ACCEPTANCE_CONFIG: JSON.stringify(config) },
		});
		const [{ port }] = await once(child, "message", { signal: AbortSignal.timeout(15000) });
		base = `127.0.0.1:${port}`;
	}
	async function rpc(method, params = {}, projectId, key = null, code) {
		const response = await fetch(`http://${base}/v1/rpc`, {
			method: "POST",
			headers: key ? { ...headers, "idempotency-key": key } : headers,
			body: JSON.stringify({ method, params, projectId }),
			signal: AbortSignal.timeout(10000),
		});
		const body = await response.json();
		assert.equal(body.error?.code, code, `${method} ${body.error?.message}`);
		return body.result;
	}
	const write = (method, params, pid, key = randomUUID(), code) => rpc(method, params, pid, key, code);
	const event = async (path, params) => {
		const ws = new WebSocket(`ws://${base}${path}`, { headers });
		await once(ws, "open");
		const received = once(ws, "message", { signal: AbortSignal.timeout(10000) });
		ws.send(JSON.stringify(params));
		const [data] = await received;
		ws.close();
		return JSON.parse(data);
	};
	await start();
	const create = {
		name: "工程项目",
		botName: "工程",
		roots: [root],
		permissions: [
			"execute",
			"write",
			"review",
			"workspace.files.read",
			"workspace.files.write",
			"workspace.terminal",
			"workspace.browser",
		],
		loops: { development: true, collection: false, improvement: true },
	};
	const p = await write("project.create", create);
	const pid = p.id;
	const sessions = async () => (await rpc("session.list", {}, pid)).items;
	const main = (await sessions()).find((s) => s.role === "main").id;
	const send = (sessionId, text, project, key) => write("message.send", { sessionId, text }, project, key);
	const delivered = (m, project) =>
		until(
			() => rpc("message.get", { id: m.id, sessionId: m.sessionId }, project),
			(x) => x.state === "completed",
		);
	const taskGet = (id) => rpc("task.get", { id }, pid);
	const draft = (sessionId, project) => rpc("draft.get", { sessionId }, project);
	await t.test("1 新建项目进入对话，项目和身份跨重启稳定", async () => {
		await delivered(await send(main, "开始", pid), pid);
		await stop();
		await start();
		assert.equal((await rpc("project.list")).items.length, 1);
		assert.equal((await sessions()).find((s) => s.role === "main").id, main);
		assert.equal((await rpc("message.list", { sessionId: main }, pid)).items.length, 2);
	});
	await t.test("2 日常聊天与明确交办分开，双入口可查", async () => {
		await delivered(await send("main", "今天聊聊天"));
		assert.equal((await rpc("task.board")).items.length, 0);
		const m = await write(
			"task.assign",
			{ originId: "main", title: "修复", text: "执行", criteria: "测试通过", write: true },
			pid,
		);
		const step = await until(
			() => taskGet(m.id),
			(x) => x.state === "reviewReady",
		);
		assert.equal(step.round, 1);
		const query = (sessionId, project) => rpc("task.progress", { sessionId, taskId: m.id }, project);
		assert.deepEqual(await query("main"), await query(main, pid));
	});
	const first = (await rpc("task.list", {}, pid)).items[0];
	const [{ rootId }] = await rpc("workspace.roots", {}, pid);
	await t.test("3 文件差异、审查、原线程返工、复审和验收", async () => {
		const file = { rootId, path: "sample.txt" };
		await write("workspace.files.write", { ...file, expected: null, text: "原始" }, pid);
		assert.match((await rpc("workspace.files.diff", { ...file, text: "修改" }, pid)).patch, /修改/);
		await write("task.review", id(first), pid);
		const get = () => taskGet(first.id);
		const rework = await until(get, (t) => t.state === "rework");
		await write("task.rework", { ...id(rework), text: "补回归" }, pid);
		const second = await until(get, (t) => t.state === "reviewReady");
		for (const field of ["sessionId", "tree", "branch"]) assert.equal(second[field], first[field]);
		assert.equal(second.round, 2);
		await write("task.review", id(second), pid);
		const pass = await until(get, (t) => t.state === "acceptance");
		assert.equal((await write("task.accept", { ...id(pass), evidence: "实测通过" }, pid)).state, "closed");
	});
	const topic = await write("session.topic", { title: "专题" });
	await t.test("4 独立草稿、会话工具与订阅", async () => {
		for (const [sessionId, projectId] of [
			[topic.id, undefined],
			[main, pid],
		]) {
			await write("draft.save", { sessionId, revision: 0, text: sessionId, attachments: [] }, projectId);
		}
		if (process.env.MIO_BROWSER && process.env.MIO_TERMINAL) {
			const site = createServer((_, res) => res.end("<html><body>本机测试</body></html>"));
			site.listen(0, "127.0.0.1");
			await once(site, "listening");
			t.after(() => site.close());
			const url = `http://127.0.0.1:${site.address().port}`;
			config.browser = { executable: process.env.MIO_BROWSER, origins: { [pid]: [url] } };
			config.terminal = { executable: process.env.MIO_TERMINAL, projects: [pid] };
			await stop();
			await start();
			const tab = await write("workspace.browser.open", { url, width: 320, height: 240 }, pid);
			const tty = await write("workspace.terminal.open", { rootId, cols: 80, rows: 24 }, pid);
			const stream = (method, params) => event("/v1/stream", { method, projectId: pid, params });
			assert.equal((await stream("workspace.browser.frames", { id: tab.id })).event.format, "jpeg");
			assert.equal(
				(await stream("workspace.terminal.output", { id: tty.id, after: 0 })).event.type,
				"output",
			);
			await write("workspace.browser.close", { id: tab.id }, pid);
			await write("workspace.terminal.stop", { id: tty.id }, pid);
		}
		assert.equal((await draft(topic.id)).text, topic.id);
		assert.equal((await draft(main, pid)).text, main);
	});
	await t.test("5 记忆确认、一次性计划、回传和重启去重", async () => {
		const m = await write("memory.add", {
			sessionId: topic.id,
			source: null,
			title: "约定",
			text: "周报",
			confirm: false,
		});
		assert.equal((await write("memory.change", { ...id(m), state: "active" })).state, "active");
		const plan = await write("plan.create", {
			sessionId: topic.id,
			text: "整理周报",
			at: Date.now() + 500,
			action: "agent",
			intervalMs: null,
		});
		const runs = () => rpc("plan.runs", { id: plan.id });
		assert.equal((await until(runs, (x) => x.items[0]?.state === "completed")).items[0].result, "按时回传");
		await stop();
		await start();
		assert.equal((await runs()).items.length, 1);
	});
	await t.test("6 模型三级继承和预算提醒", async () => {
		for (const [i, model] of ["model-a", "model-b", "model-c"].entries()) {
			await write(
				"model.set",
				{ role: "main", model: { provider: "local", model }, sessionId: i === 2 ? main : null, revision: 0 },
				i ? pid : undefined,
			);
			assert.equal((await rpc("model.effective", { sessionId: main }, pid)).model.model, model);
		}
		await write(
			"budget.set",
			{ taskId: null, revision: 0, threshold: 5, limitMicros: 10000, policy: "notify" },
			pid,
		);
		await delivered(await send(main, "检查预算", pid), pid);
		const notices = (await rpc("notification.list", { unread: true }, pid)).items;
		assert.ok(notices.some((n) => n.kind === "budget"));
	});
	await t.test("7 断线补读，原编号重试不重复发送", async () => {
		const cursor = (await rpc("service.status")).cursor;
		assert.equal((await event("/v1/events", { after: cursor })).cursor, cursor);
		const key = randomUUID();
		const msg = await send("main", "重连", undefined, key);
		await delivered(msg);
		await stop();
		await start();
		assert.equal((await send("main", "重连", undefined, key)).id, msg.id);
		const entries = await rpc("events.read", { after: cursor });
		assert.ok(entries.items.some((e) => e.data.id === msg.id));
		const history = (await rpc("message.list", { sessionId: "main" })).items;
		assert.equal(history.filter((m) => m.jobId === msg.jobId).length, 2);
		assert.equal((await draft(topic.id)).text, topic.id);
	});
	await t.test("8 版本审批、失败保留、成功回退和现场接续", async () => {
		async function check(kind, target, outcome, original) {
			const a = await write("release.request", { kind, target });
			await write("approval.decide", { ...id(a), decision: "approve" });
			const pending = await until(
				async () => (await rpc("approval.list")).items.find((i) => i.id === a.id),
				(x) => x.state === "uncertain",
			);
			const input = JSON.parse(readFileSync(join(directory, `${a.id}.request.json`)));
			const current = outcome === "success" ? target : original;
			if (outcome === "success") setState({ current, previous: original, next: null });
			writeFileSync(join(directory, `${a.id}.receipt.json`), JSON.stringify({ ...input, current, outcome }));
			const result = await write("release.reconcile", id(pending));
			assert.equal(result.state, outcome === "success" ? "approved" : "failed");
			assert.equal((await rpc("release.status")).current, current);
		}
		await check("update", "v2", "failed", "v1");
		await check("update", "v2", "success", "v1");
		await check("rollback", "v1", "success", "v2");
		assert.equal((await draft(main, pid)).text, main);
		assert.equal((await taskGet(first.id)).state, "closed");
		assert.equal((await rpc("workspace.files.read", { rootId, path: "sample.txt" }, pid)).text, "原始");
	});
});

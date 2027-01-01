import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, realpathSync, renameSync, symlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import test from "node:test";
import { fixture, until } from "./fixture.mjs";
import * as workspace from "./workspace/index.mjs";

const names = (i) => ({ name: `合成项目 ${i}`, botName: `合成工程 ${i}` });
const brief = { title: "本机委托", text: "查看授权范围", criteria: "有核验依据", originId: "main" };

test("桌面原生目录选择登记、重启复核、替换与撤销", async (t) => {
	let choice;
	const desktop = { pickRoot: () => choice };
	const { dir, call, read, address, headers, restart } = await fixture(t, {
		trustedRoots: [],
		desktop,
		workspace,
		evidenceOnly: ["project.pickRoot"],
	});
	const base = realpathSync.native(dir);
	const root = join(base, "合成项目");
	const link = join(base, "项目联接");
	mkdirSync(root);
	symlinkSync(root, link, process.platform === "win32" ? "junction" : "dir");
	const pick = (error) => read("project.pickRoot", {}, undefined, error);
	const save = (i, roots, error) =>
		call("project.create", { ...names(i), roots }, undefined, randomUUID(), error);
	const contract = await (await fetch(`http://${address()}/v1/contract`, { headers })).json();
	assert.ok(contract.result.methods["project.pickRoot"]);
	assert.equal(
		(
			await fetch(`http://${address()}/v1/rpc`, {
				method: "POST",
				headers: { ...headers, origin: "http://127.0.0.1" },
				body: JSON.stringify({ method: "project.pickRoot", params: {} }),
			})
		).status,
		403,
	);
	await read("project.pickRoot", { path: root }, undefined, "INVALID_ARGUMENT");
	await save(1, [root], "FORBIDDEN");
	for (choice of [base, join(base, "data"), link]) await pick("FORBIDDEN");
	choice = null;
	assert.deepEqual(await pick(), { path: null });
	choice = root;
	assert.deepEqual(await pick(), { path: root });
	const p = await save(1, [root]);
	assert.deepEqual(p.loops, { development: false, collection: false, improvement: false });
	assert.equal(p.release, "manual");
	assert.ok(p.permissions.includes("execute"));
	assert.ok(p.permissions.includes("workspace.files.write"));
	await save(2, [root], "FORBIDDEN");
	await pick();
	await save(2, [root], "CONFLICT");
	const roots = (error) => read("workspace.roots", {}, p.id, error);
	const [before] = await roots();
	writeFileSync(join(root, "sample.md"), "合成原文");
	const ref = { rootId: before.rootId, path: "sample.md" };
	const file = await read("workspace.files.read", ref, p.id);
	const replacement = { ...ref, expected: file.version, text: "合成改文" };
	await call("workspace.files.write", replacement, p.id);
	await call("workspace.files.write", replacement, p.id, "stale-save", "CONFLICT");
	await call("workspace.files.remove", { ...ref, expected: file.version }, p.id, "stale-remove", "CONFLICT");
	await restart();
	assert.deepEqual(await roots(), [before]);
	renameSync(root, join(base, "旧目录"));
	mkdirSync(root);
	await restart();
	await roots("FORBIDDEN");
	const update = (revision, changes, error) =>
		call("project.update", { revision, changes }, p.id, randomUUID(), error);
	const named = await update(p.revision, { description: "更新资料不授予新权限" });
	await update(named.revision, { permissions: [...p.permissions, "publish"] }, "FORBIDDEN");
	await pick();
	const rebound = await update(named.revision, { roots: [root] });
	assert.equal(rebound.grantVersion, p.grantVersion + 1);
	assert.notEqual((await roots())[0].rootId, before.rootId);
	assert.ok(!(await update(rebound.revision, { roots: [] })).permissions.includes("workspace.files.write"));
	assert.deepEqual(await roots(), []);
	await save(3, [root], "FORBIDDEN");
});

test("目录对话框单飞、不占数据库事务，断开后不保留选择", async (t) => {
	const opened = Promise.withResolvers();
	const cancelled = Promise.withResolvers();
	let dir;
	const desktop = {
		pickRoot(signal) {
			opened.resolve();
			return new Promise((resolve) =>
				signal.addEventListener(
					"abort",
					() => {
						cancelled.resolve();
						resolve(dir);
					},
					{ once: true },
				),
			);
		},
	};
	const { root, address, call, headers, read } = await fixture(t, { desktop, evidenceOnly: [] });
	dir = realpathSync.native(root);
	const abort = new AbortController();
	const pick = fetch(`http://${address()}/v1/rpc`, {
		method: "POST",
		headers,
		body: JSON.stringify({ method: "project.pickRoot", params: {} }),
		signal: abort.signal,
	});
	await opened.promise;
	await read("project.pickRoot", {}, undefined, "CONFLICT");
	await call("project.create", names(1));
	abort.abort();
	await assert.rejects(pick, { name: "AbortError" });
	await cancelled.promise;
	await call("project.create", { ...names(2), roots: [dir] }, undefined, "not-picked", "FORBIDDEN");
});

test("桌面手工交办和独立审查不启用循环，写入只给明确文件", async (t) => {
	let scope;
	const calls = [];
	const runtime = {
		status: () => ({ available: true }),
		models: () => [],
		close() {},
		async run(job, ctx) {
			calls.push(job);
			ctx.emit({
				type: "bound",
				nativeSessionId: `native-${job.sessionId}`,
				...(job.grant.write ? { tree: "isolated", branch: "work" } : {}),
			});
			if (job.kind === "review")
				return { text: "独立审查完成", verdict: "pass", ...(job.head ? { head: job.head } : {}) };
			if (job.kind === "execute")
				return {
					text: "执行完成",
					evidence: "合成依据",
					...(job.grant.write ? { head: "a".repeat(40) } : {}),
				};
			return { text: "本机回复" };
		},
	};
	// The method-evidence suite already records task/chat happy paths with real HTTP.
	// This scenario covers different policy and uses the same raw RPC transport without adding duplicate evidence rows.
	const { root, address, headers } = await fixture(t, {
		trustedRoots: [],
		runtime,
		desktop: { pickRoot: () => scope },
	});
	scope = realpathSync.native(root);
	writeFileSync(join(scope, "sample.md"), "测试内容");
	writeFileSync(join(scope, "credentials.md"), "合成保护内容");
	const rpc = async (method, params = {}, projectId, error) => {
		const request = { ...headers };
		if (/^(project\.create|message\.send|task\.(assign|review))$/.test(method))
			request["idempotency-key"] = randomUUID();
		const response = await fetch(`http://${address()}/v1/rpc`, {
			method: "POST",
			headers: request,
			body: JSON.stringify({ method, params, projectId }),
		});
		const body = await response.json();
		assert.equal(body.error?.code, error, method);
		return body.result;
	};
	const empty = await rpc("project.create", names(1));
	assert.ok(!empty.permissions.includes("workspace.files.write"));
	const main = (await rpc("session.list", {}, empty.id)).items.find((s) => s.role === "main");
	const message = await rpc("message.send", { sessionId: main.id, text: "无根可聊" }, empty.id);
	await until(
		() => rpc("message.get", { id: message.id, sessionId: main.id }, empty.id),
		(r) => r.state === "completed",
	);
	const review = async (project, task) => {
		const query = () => rpc("task.get", { id: task.id }, project.id);
		const { id, revision } = await until(query, (r) => r.state === "reviewReady");
		await rpc("task.review", { id, revision }, project.id);
		await until(query, (r) => r.state === "acceptance");
	};
	await review(empty, await rpc("task.assign", { ...brief, write: false }, empty.id));
	await rpc("project.pickRoot");
	const bound = await rpc("project.create", { ...names(2), roots: [scope] });
	await rpc("task.assign", { ...brief, write: true }, bound.id, "FORBIDDEN");
	for (const path of ["../sample.md", "credentials.md", "absent.md"])
		await rpc("task.assign", { ...brief, write: true, paths: [path] }, bound.id, "FORBIDDEN");
	const task = await rpc("task.assign", { ...brief, write: true, paths: ["sample.md"] }, bound.id);
	assert.deepEqual(task.paths, ["sample.md"]);
	await review(bound, task);
	assert.deepEqual(
		calls.slice(0, 3).map(({ kind, grant }) => [kind, grant.roots, grant.write]),
		[
			["chat", [], false],
			["execute", [], false],
			["review", [], false],
		],
	);
	assert.deepEqual(calls[3].grant.paths, ["sample.md"]);
	assert.deepEqual(calls[4].grant.paths, ["sample.md"]);
	assert.equal(calls[4].grant.write, false);
});

test("逐文件交办绑定授权版本和物理根，目录重绑不接续历史写入", async (t) => {
	let choice,
		online = true;
	const jobs = [];
	const runtime = {
		status: () => ({ available: online }),
		models: () => [],
		close() {},
		async run(job, ctx) {
			jobs.push(job);
			ctx.emit({
				type: "bound",
				nativeSessionId: `native-${job.sessionId}`,
				...(job.grant.write ? { tree: "isolated", branch: "work" } : {}),
			});
			return job.kind === "review"
				? { text: "独立审查通过", verdict: "pass", head: job.head }
				: { text: "执行完成", evidence: "核对文件范围", head: "a".repeat(40) };
		},
	};
	const { dir, call, read, restart, close } = await fixture(t, {
		trustedRoots: [],
		desktop: { pickRoot: () => choice },
		runtime,
		workspace,
		evidenceOnly: [],
	});
	const base = realpathSync.native(dir);
	const root = join(base, "原目录");
	const other = join(base, "新目录");
	const seed = (path) => {
		mkdirSync(path);
		writeFileSync(join(path, "sample.md"), "合成内容");
	};
	seed(root);
	seed(other);
	const pick = async (path) => {
		choice = path;
		await read("project.pickRoot", {});
	};
	await pick(root);
	let proj = await call("project.create", { ...names(1), roots: [root] });
	const id = proj.id;
	const assign = (expectedGrantVersion, key = randomUUID(), error) =>
		call(
			"task.assign",
			{ ...brief, write: true, paths: ["sample.md"], expectedGrantVersion },
			id,
			key,
			error,
		);
	const get = (task) => read("task.get", { id: task.id }, id);
	const state = (task, value) =>
		until(
			() => get(task),
			(item) => item.state === value,
		);
	const act = (method, task, params = {}, error) =>
		call(`task.${method}`, { id: task.id, revision: task.revision, ...params }, id, randomUUID(), error);
	const bind = async (path) => {
		await pick(path);
		proj = await call("project.update", { revision: proj.revision, changes: { roots: [path] } }, id);
	};
	const key = randomUUID();
	const task = await assign(proj.grantVersion, key);
	assert.deepEqual(await assign(proj.grantVersion, key), task);
	const ready = await state(task, "reviewReady");
	assert.deepEqual(ready.paths, ["sample.md"]);
	assert.deepEqual((await read("task.list", {}, id)).items[0].paths, ready.paths);
	assert.deepEqual((await read("task.board", {})).items[0].paths, ready.paths);
	proj = await call("project.state", { revision: proj.revision, state: "paused" }, id);
	proj = await call("project.state", { revision: proj.revision, state: "active" }, id);
	await act("review", await get(task));
	const accepted = await state(task, "acceptance");
	assert.equal(jobs[1].grant.write, false);
	assert.deepEqual(jobs[1].grant.paths, ready.paths);
	const oldVersion = proj.grantVersion;
	const closed = await act("accept", accepted, { evidence: "已核对" });
	const pendingReview = await state(await assign(oldVersion), "reviewReady");
	const pendingRework = await state(await assign(oldVersion), "reviewReady");
	await act("review", pendingRework);
	const reworkable = await state(pendingRework, "acceptance");
	online = false;
	const paused = await act("pause", await assign(oldVersion));
	const resumed = await act("resume", paused);
	assert.equal(resumed.paused, false);
	const pausedAgain = await act("pause", resumed);
	const queued = await assign(oldVersion);
	const n = jobs.length;
	await bind(other);
	await assign(oldVersion, randomUUID(), "CONFLICT");
	await act("resume", pausedAgain, {}, "FORBIDDEN");
	await act("review", pendingReview, {}, "FORBIDDEN");
	await act("rework", reworkable, { text: "再补一例" }, "FORBIDDEN");
	await act("reopen", closed, { text: "再补一例" }, "FORBIDDEN");
	assert.deepEqual((await get(closed)).paths, ready.paths);
	online = true;
	await restart();
	await until(
		() => get(queued),
		(item) => item.reason?.includes("重新选择文件"),
	);
	assert.equal(jobs.length, n);
	const newTask = await state(await assign(proj.grantVersion), "reviewReady");
	assert.deepEqual(jobs.at(-1).grant.roots, [other]);
	// Reauthorizing a different physical directory under the same name is
	// still a different grant, even though both children have the same names.
	renameSync(other, join(base, "原新目录"));
	seed(other);
	await bind(other);
	await act("review", newTask, {}, "FORBIDDEN");
	assert.deepEqual((await get(newTask)).paths, ["sample.md"]);
	await close();
	const db = new DatabaseSync(join(base, "data", "db"), { readOnly: true });
	try {
		const row = db.prepare("SELECT data FROM records WHERE kind='task' AND id=?").get(newTask.id);
		// An old service only reads this base record. Its managed runtime
		// rejects write:true with no explicit paths, even after a rebind.
		const raw = JSON.parse(row.data);
		assert.equal(raw.write, true);
		assert.equal(raw.paths, undefined);
	} finally {
		db.close();
	}
});

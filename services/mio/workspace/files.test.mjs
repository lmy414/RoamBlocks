import { test } from "node:test";
import assert from "node:assert/strict";
import { linkSync, mkdirSync, readFileSync, renameSync, symlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fixture } from "./fixture.mjs";

test("真实目录和文件修改、差异、并发版本校验、非空目录保护", async (t) => {
	const { call, events } = fixture(t);
	const [{ rootId }] = await call("roots");
	const dir = { rootId, path: "项目" };
	await call("files.mkdir", dir);
	const target = { rootId, path: "项目/名称.md" };
	const { version } = await call("files.write", { ...target, expected: null, text: "原文\n" });
	assert.equal((await call("files.read", target)).text, "原文\n");
	const result = await call("files.diff", { ...target, text: "新文\n" });
	assert.equal(result.version, version);
	assert.match(result.patch, /-原文\n\+新文/);
	const edit = (text) => call("files.write", { ...target, expected: version, text });
	const results = await Promise.allSettled([edit("新文"), edit("旧文")]);
	assert.equal(results[0].status, "fulfilled");
	assert.equal(results[1].reason.code, "CONFLICT");
	const current = results[0].value.version;
	await assert.rejects(call("files.remove", { ...target, expected: version }), { code: "CONFLICT" });
	await assert.rejects(call("files.rename", { ...target, expected: version, to: "副本.md" }), {
		code: "CONFLICT",
	});
	assert.equal((await call("files.read", target)).text, "新文");
	const [folder] = await call("files.list", { rootId, path: "" });
	await assert.rejects(call("files.remove", { ...dir, expected: folder.version }), { code: "CONFLICT" });
	await call("files.rename", { ...target, to: "副本.md", expected: current });
	const entries = await call("files.list", { rootId, path: "" });
	assert.equal(entries.length, 2);
	await call("files.remove", { ...dir, expected: entries.find((entry) => entry.name === dir.path).version });
	await call("files.remove", { rootId, path: "副本.md", expected: current });
	assert.equal(events.length, 6);
	assert.ok(
		events.every(
			([project, type, payload]) =>
				project === "a" &&
				type === "workspace.changed" &&
				Object.keys(payload).sort().join() === "action,id,kind",
		),
	);
});

test("授权、参数和根身份边界，拒绝联接、硬链接及别名", async (t) => {
	const { a, b, base, call, context, roots } = fixture(t);
	const [{ rootId }] = await call("roots");
	const target = { rootId, path: "safe.txt" };
	writeFileSync(join(b, "safe.txt"), "另一个项目");
	symlinkSync(b, join(a, "outside"), "junction");
	linkSync(join(b, "safe.txt"), join(a, "hard.txt"));
	const deny = { code: "FORBIDDEN" };
	for (const path of [
		"../b/safe.txt",
		"/safe.txt",
		"C:/a",
		"C:foo",
		"a\\b",
		"a//b",
		"a/../b",
		"NUL.txt",
		"COM¹",
		"a.",
		"a ",
		"foo:bar",
		"outside/safe.txt",
		"hard.txt",
		"~1",
		"a\u0000b",
		".git/config",
		".env",
		"secret.pem",
	]) {
		await assert.rejects(call("files.read", { rootId, path }), deny);
	}
	assert.deepEqual(await call("files.list", { rootId, path: "" }), []);
	await assert.rejects(
		call("files.write", { rootId, path: "outside/file", text: "覆盖", expected: null }),
		deny,
	);
	assert.equal(readFileSync(join(b, "safe.txt"), "utf8"), "另一个项目");
	for (const ctx of [
		context("b"),
		context("a", { actorId: "agent" }),
		context("a", { permissions: [] }),
		context("a", { roots: [b] }),
	]) {
		await assert.rejects(call("files.read", target, ctx), deny);
	}
	await assert.rejects(
		call(
			"files.write",
			{ ...target, expected: null, text: "内容" },
			context("a", { permissions: ["workspace.files.read"] }),
		),
		deny,
	);
	await assert.rejects(call("files.read", { ...target, projectId: "b" }), { code: "INVALID_ARGUMENT" });
	await assert.rejects(call("roots", {}, context("a", { signal: AbortSignal.abort() })), {
		code: "CANCELLED",
	});
	roots.set("a", []);
	await assert.rejects(call("files.read", target), deny);
	roots.set("a", [a]);
	renameSync(a, join(base, "old"));
	mkdirSync(a);
	await assert.rejects(call("files.read", target), deny);
});

test("二进制分块上传、续传、撤权、版本变更和超限", async (t) => {
	const { call, service, context, a } = fixture(t);
	const [{ rootId }] = await call("roots");
	const target = { rootId, path: "image.bin" };
	const first = {
		...target,
		expected: null,
		offset: 0,
		data: Buffer.alloc(1048576, 3).toString("base64"),
		final: false,
	};
	const { uploadId, offset } = await call("files.upload", first);
	const last = { ...first, uploadId, offset, final: true, data: "AQI=" };
	await assert.rejects(call("files.upload", { ...last, offset: 1 }), { code: "CONFLICT" });
	await assert.rejects(
		call(
			"files.upload",
			{ ...last, rootId: (await call("roots", {}, context("b")))[0].rootId },
			context("b"),
		),
		{ code: "NOT_FOUND" },
	);
	await assert.rejects(call("files.read", target), { code: "NOT_FOUND" });
	await service.revoke("a");
	await assert.rejects(call("files.upload", last), { code: "NOT_FOUND" });
	const next = await call("files.upload", first);
	await call("files.upload", { ...last, uploadId: next.uploadId });
	const part = await call("files.download", { ...target, offset: 0 });
	assert.equal(part.data, first.data);
	assert.equal(part.final, false);
	const tail = await call("files.download", { ...target, offset, version: part.version });
	assert.equal(tail.data, "AQI=");
	assert.ok(tail.final);
	await assert.rejects(call("files.read", target), { code: "LIMIT" });
	writeFileSync(join(a, target.path), Buffer.of(0, 255));
	await assert.rejects(call("files.read", target), { code: "INVALID_ARGUMENT" });
	await assert.rejects(call("files.download", { ...target, offset: 0, version: part.version }), {
		code: "CONFLICT",
	});
	await assert.rejects(call("files.upload", { ...first, data: "!!" }), { code: "INVALID_ARGUMENT" });
	await assert.rejects(call("files.upload", { ...first, data: Buffer.alloc(1048577).toString("base64") }), {
		code: "LIMIT",
	});
	await assert.rejects(call("files.write", { ...target, text: "中".repeat(400000), expected: null }), {
		code: "LIMIT",
	});
});

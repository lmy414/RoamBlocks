import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync, realpathSync, symlinkSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { createRuntime, validateAttachments } from "./index.mjs";
import { projectFile } from "../../../plugins/roamblocks-bridge/files.ts";

test("未配置原生运行时仍可查询和关闭", async () => {
	const runtime = await createRuntime();
	assert.equal(runtime.status().available, false);
	assert.deepEqual(runtime.models(), []);
	assert.equal(runtime.validateAttachments, validateAttachments);
	await assert.rejects(runtime.run({}, {}), { code: "UNAVAILABLE", beforeSubmit: true });
	await assert.rejects(
		runtime.recover({}, {}),
		(error) => error.code === "UNAVAILABLE" && !error.beforeSubmit,
	);
	await runtime.close();
	await runtime.close();
});

test("附件在上传前校验编码和原生提及预算", () => {
	const file = { name: "测试.txt", mime: "text/plain", data: "YWJj" };
	validateAttachments([file]);
	for (const bad of [
		{ name: "../ab" },
		{ mime: "application/pdf" },
		{ data: "%%" },
		{ data: "AA==" },
		{ data: "/w==" },
	])
		assert.throws(() => validateAttachments([{ ...file, ...bad }]), {
			code: "INVALID_ARGUMENT",
			beforeSubmit: true,
		});
	assert.throws(() => validateAttachments([{ ...file, data: Buffer.alloc(51201).toString("base64") }]), {
		code: "LIMIT",
	});
	assert.throws(() => validateAttachments(Array(21).fill(file)), { code: "LIMIT", beforeSubmit: true });
});

test("项目工具仅暴露授权路径，读写权限独立", (t) => {
	const base = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-project-file-")));
	t.after(() => rmSync(base, { recursive: true, force: true }));
	const folder = join(base, "folder");
	mkdirSync(folder);
	writeFileSync(join(folder, "safe.md"), "before");
	writeFileSync(join(folder, "other.md"), "private");
	symlinkSync(folder, join(base, "link"), process.platform === "win32" ? "junction" : "dir");
	const changed = new Set();
	const act = (op, path, write = false, paths = ["folder/safe.md"]) =>
		projectFile(base, paths, write, { op, path, before: "before", after: "after" }, changed);
	assert.equal(act("list", ""), "folder/");
	assert.equal(act("list", "folder"), "safe.md");
	assert.equal(act("read", "folder/safe.md"), "before");
	assert.throws(() => act("read", "folder/other.md"));
	assert.throws(() => act("replace", "folder/safe.md"));
	assert.throws(() => act("read", "link/safe.md", false, ["link/safe.md"]));
	assert.throws(() => act("list", "", false, []));
	act("replace", "folder/safe.md", true);
	assert.deepEqual([...changed], ["folder/safe.md"]);
});

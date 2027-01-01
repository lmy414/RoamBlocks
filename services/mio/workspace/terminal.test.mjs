import { test } from "node:test";
import assert from "node:assert/strict";
import { writeFileSync, symlinkSync, linkSync, mkdirSync } from "node:fs";
import { join } from "node:path";
import { fixture, waitFor } from "./fixture.mjs";

const configured = { terminal: { executable: process.env.MIO_TERMINAL, projects: ["a"] } };
const available = { skip: !process.env.MIO_TERMINAL };
test("未配置终端时默认拒绝", async (t) => {
	const { call } = fixture(t);
	const [{ rootId }] = await call("roots");
	await assert.rejects(call("terminal.open", { rootId, cols: 80, rows: 24 }), { code: "UNAVAILABLE" });
});

test("Windows ConPTY 真实双向读写、重连、改尺寸、自然退出", available, async (t) => {
	const { a, b, context, call, subscribe, events } = fixture(t, configured);
	mkdirSync(join(a, "folder"));
	writeFileSync(join(a, "folder", "file.txt"), "本地项目文本");
	writeFileSync(join(b, "other.txt"), "NO_ACCESS");
	symlinkSync(b, join(a, "link"), "junction");
	linkSync(join(b, "other.txt"), join(a, "hard.txt"));
	const [{ rootId }] = await call("roots");
	const { id } = await call("terminal.open", { rootId, cols: 80, rows: 24 });
	const output = [];
	const send = async (event) => output.push(event);
	const text = () => output.map((event) => event.data ?? "").join("");
	const detach = await subscribe("terminal.output", { id, after: 0 }, send);
	await waitFor(() => text().includes("mio>"));
	const input = (text) => call("terminal.input", { id, text });
	await input("size\r");
	await waitFor(() => text().includes("80x24"));
	const after = output.at(-1).seq;
	detach();
	await input("cd folder\rcat file.txt\r");
	const stop = await subscribe("terminal.output", { id, after }, send);
	await waitFor(() => text().includes("本地项目文本"));
	await call("terminal.resize", { id, cols: 65, rows: 33 });
	await input("size\r");
	await waitFor(() => text().includes("65x33"));
	await input("cd ..\rcat ../b/other.txt\rcat link/other.txt\rcat hard.txt\rcmd.exe\r");
	await waitFor(() => text().includes("unsupported"));
	assert.ok(text().includes("denied"));
	assert.ok(!text().includes("NO_ACCESS"));
	assert.ok(!text().includes("mio-terminal.exe"));
	assert.ok(output.every((event, i) => event.seq === i + 1));
	await assert.rejects(call("terminal.input", { id, text: "exit\r" }, context("b")), { code: "NOT_FOUND" });
	await assert.rejects(subscribe("terminal.output", { id, after: 0 }, send, context("b")), {
		code: "NOT_FOUND",
	});
	await input("exit\r");
	await waitFor(() => output.at(-1)?.type === "exit");
	assert.equal(output.at(-1).code, 0);
	stop();
	assert.equal((await call("terminal.list"))[0].status, "exited");
	assert.ok(!JSON.stringify(events).includes("本地项目文本"));
});

test("终端订阅背压、撤权与立即终止", available, async (t) => {
	const { call, subscribe, service, context } = fixture(t, configured);
	const [{ rootId }] = await call("roots");
	const { id } = await call("terminal.open", { rootId, cols: 80, rows: 24 });
	const controller = new AbortController();
	const pending = Promise.withResolvers();
	let calls = 0;
	await subscribe(
		"terminal.output",
		{ id, after: 0 },
		async () => {
			calls++;
			await pending.promise;
		},
		context("a", { signal: controller.signal }),
	);
	await waitFor(() => calls);
	await call("terminal.input", { id, text: "pwd\r" });
	await waitFor(() => calls);
	assert.equal(calls, 1);
	controller.abort();
	pending.resolve();
	await service.revoke("a");
	assert.deepEqual(await call("terminal.list"), []);
	await assert.rejects(call("terminal.input", { id, text: "pwd\r" }), { code: "NOT_FOUND" });
	const next = await call("terminal.open", { rootId, cols: 80, rows: 24 });
	await call("terminal.stop", { id: next.id });
	assert.deepEqual(await call("terminal.list"), []);
});

test("桌面绑定目录无需静态项目编号即可开受限终端", available, async (t) => {
	const { call, context, subscribe } = fixture(t, {
		terminal: { executable: process.env.MIO_TERMINAL, desktopEnabled: true },
	});
	const [{ rootId }] = await call("roots");
	const size = { rootId, cols: 80, rows: 24 };
	await assert.rejects(call("terminal.open", size), { code: "UNAVAILABLE" });
	const project = context("a", { desktopProject: true });
	const { id } = await call("terminal.open", size, project);
	let output = "";
	const detach = await subscribe("terminal.output", { id, after: 0 }, async (event) => {
		output += event.data ?? "";
	}, project);
	await waitFor(() => output.includes("mio>"));
	await call("terminal.input", { id, text: "size\r" }, project);
	await waitFor(() => output.includes("80x24"));
	detach();
	await call("terminal.stop", { id }, project);
});

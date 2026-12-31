import assert from "node:assert/strict";
import { once } from "node:events";
import { existsSync, readFileSync } from "node:fs";
import { createServer } from "node:http";
import { join } from "node:path";
import test from "node:test";
import { fixture } from "./fixture.mjs";

const installed = existsSync(new URL("./workspace/index.mjs", import.meta.url));
const workspace = installed ? await import("./workspace/index.mjs") : null;
const name = { name: "测试", botName: "工程" };
test("实际工作现场接入授权、文件检索和差异", { skip: !installed }, async (t) => {
	const { call, read, root, dir, close, address, headers } = await fixture(t, { workspace });
	const { result } = await (await fetch(`http://${address()}/v1/contract`, { headers })).json();
	assert.deepEqual(result, JSON.parse(readFileSync(new URL("./api.v1.json", import.meta.url))));
	const p = await call("project.create", {
		...name,
		roots: [root],
		permissions: ["workspace.files.read", "workspace.files.write"],
	});
	const [{ rootId }] = await read("workspace.roots", {}, p.id);
	await call("workspace.files.mkdir", { rootId, path: "docs" }, p.id);
	const ref = { rootId, path: "docs/note.txt" };
	const written = await call("workspace.files.write", { ...ref, expected: null, text: "private-body" }, p.id);
	assert.equal((await read("workspace.files.read", ref, p.id)).version, written.version);
	assert.match((await read("workspace.files.diff", { ...ref, text: "文本" }, p.id)).patch, /文本/);
	const results = await read("search.files", { query: "note" }, p.id);
	assert.equal(results.items[0].path, ref.path);
	await call("project.update", { revision: 1, changes: { permissions: [] } }, p.id);
	await read("search.files", { query: "note" }, p.id, "FORBIDDEN");
	await close();
	assert.doesNotMatch(readFileSync(join(dir, "data", "db")).toString(), /private-body|docs\/note.txt/);
});
test(
	"实际终端和浏览器通过独立 WS 回传，撤权后关闭",
	{ skip: !installed || !process.env.MIO_TERMINAL || !process.env.MIO_BROWSER, timeout: 45000 },
	async (t) => {
		const site = createServer((_, res) => {
			res.setHeader("Content-Type", "text/html");
			res.end("<!doctype html><title>Local</title><body>Isolated</body>");
		});
		site.listen(0, "127.0.0.1");
		await once(site, "listening");
		t.after(() => site.close());
		const url = `http://127.0.0.1:${site.address().port}`;
		const config = { workspace };
		const { call, read, root, subscribe, restart } = await fixture(t, config);
		const p = await call("project.create", {
			...name,
			roots: [root],
			permissions: ["workspace.files.read", "workspace.terminal", "workspace.browser"],
		});
		config.browser = { executable: process.env.MIO_BROWSER, origins: { [p.id]: [url] } };
		config.terminal = { executable: process.env.MIO_TERMINAL, projects: [p.id] };
		await restart();
		const [{ rootId }] = await read("workspace.roots", {}, p.id);
		const terminal = await call("workspace.terminal.open", { rootId, cols: 80, rows: 24 }, p.id);
		const stream = (method, params) => subscribe({ projectId: p.id, method, params }, "/v1/stream");
		const output = await stream("workspace.terminal.output", { id: terminal.id, after: 0 });
		await call("workspace.terminal.input", { id: terminal.id, text: "size\r" }, p.id);
		let text = "";
		while (!text.includes("80x24")) text += (await output.next()).event.data;
		const tab = await call("workspace.browser.open", { url, width: 640, height: 480 }, p.id);
		const frames = await stream("workspace.browser.frames", { id: tab.id });
		const frame = (await frames.next()).event;
		assert.equal(frame.format, "jpeg");
		assert.ok(frame.data.length > 0);
		const closed = Promise.all([once(output.ws, "close"), once(frames.ws, "close")]);
		await call("project.state", { revision: 1, state: "paused" }, p.id);
		await closed;
		await read("workspace.browser.list", {}, p.id, "FORBIDDEN");
	},
);

test(
	"同一浏览器配置并发三标签，项目隔离、单项撤权和资料目录释放",
	{ skip: !process.env.MIO_BROWSER, timeout: 45000 },
	async (t) => {
		const { mkdtempSync, readdirSync, rmSync } = await import("node:fs");
		const { tmpdir } = await import("node:os");
		const isolated = mkdtempSync(join(tmpdir(), "mio-profile-check-"));
		const original = process.env.TEMP;
		process.env.TEMP = isolated;
		t.after(() => {
			process.env.TEMP = original;
			rmSync(isolated, { recursive: true, force: true });
		});
		const site = async (color) => {
			const server = createServer((req, res) => {
				res.setHeader("Content-Type", "text/html");
				res.end(`<!doctype html><body style="background:${req.url === "/second" ? "blue" : color}"></body>`);
			});
			server.listen(0, "127.0.0.1");
			await once(server, "listening");
			t.after(() => server.close());
			return `http://127.0.0.1:${server.address().port}`;
		};
		const one = await site("red");
		const two = await site("green");
		const config = { workspace };
		const { call, read, subscribe, restart, close } = await fixture(t, config);
		const a = await call("project.create", { ...name, permissions: ["workspace.browser"] });
		const b = await call("project.create", {
			name: "二",
			botName: "二号",
			permissions: ["workspace.browser"],
		});
		config.browser = { executable: process.env.MIO_BROWSER, origins: { [a.id]: [one], [b.id]: [two] } };
		await restart();
		const sources = [
			[a.id, `${one}/`],
			[a.id, `${one}/second`],
			[b.id, `${two}/`],
		];
		const tabs = await Promise.all(
			sources.map(([pid, url]) => call("workspace.browser.open", { url, width: 320, height: 240 }, pid)),
		);
		const streams = await Promise.all(
			tabs.map((tab, i) =>
				subscribe(
					{ projectId: sources[i][0], method: "workspace.browser.frames", params: { id: tab.id } },
					"/v1/stream",
				),
			),
		);
		const frames = await Promise.all(streams.map(async (stream) => (await stream.next()).event));
		assert.equal(new Set(frames.map((f) => f.data)).size, 3);
		for (const [i, frame] of frames.entries()) {
			assert.equal(frame.id, tabs[i].id);
			assert.equal(frame.url, sources[i][1]);
		}
		await call("workspace.browser.close", { id: tabs[0].id }, b.id, "wrong", "NOT_FOUND");
		const done = Promise.all(streams.slice(0, 2).map((s) => once(s.ws, "close")));
		await call("project.state", { revision: 1, state: "paused" }, a.id);
		await done;
		assert.equal((await read("workspace.browser.list", {}, b.id))[0].id, tabs[2].id);
		await close();
		assert.deepEqual(
			readdirSync(isolated).filter((v) => v.startsWith("mio-browser-")),
			[],
		);
	},
);

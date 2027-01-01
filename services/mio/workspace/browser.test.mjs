import { test } from "node:test";
import assert from "node:assert/strict";
import { createServer } from "node:http";
import { once } from "node:events";
import { fixture, waitFor } from "./fixture.mjs";

const available = { skip: !process.env.MIO_BROWSER, timeout: 45000 };
async function site(t, handler) {
	const server = createServer(handler);
	server.listen(0, "127.0.0.1");
	await once(server, "listening");
	t.after(() => server.close());
	return "http://127.0.0.1:" + server.address().port;
}
test("浏览器默认禁用与跨项目来源冲突", async (t) => {
	const { call } = fixture(t);
	const url = "http://127.0.0.1:1234";
	await assert.rejects(call("browser.open", { url, width: 640, height: 400 }), { code: "UNAVAILABLE" });
	assert.throws(() => fixture(t, { browser: { origins: { a: [url], b: [url] } } }), { code: "FORBIDDEN" });
});

test("Chromium 实时连续帧、鼠标、键盘、中文输入法、滚动、断线与背压", available, async (t) => {
	const reports = [];
	let denied = 0;
	const other = await site(t, (_, res) => {
		denied++;
		res.end("denied");
	});
	const origin = await site(t, (req, res) => {
		if (req.url.startsWith("/event?")) {
			reports.push(new URL(req.url, "http://127.0.0.1").searchParams.get("value"));
			res.end("ok");
			return;
		}
		res.setHeader("content-type", "text/html; charset=utf-8");
		res.end(
			"<!doctype html><style>body{height:3000px;margin:0}input{width:300px;height:42px}</style>" +
				'<input autofocus><div id="counter"></div><img src="' +
				other +
				'/denied">' +
				"<script>let i=0;setInterval(()=>counter.textContent=++i,90);" +
				'const report=value=>fetch("/event?value="+encodeURIComponent(value));' +
				'const input=document.querySelector("input");input.onclick=()=>report("click");' +
				'input.oninput=()=>report(input.value);input.addEventListener("compositionstart",()=>report("ime"));' +
				'window.onscroll=()=>report("scroll");window.onresize=()=>report("resize");</script>',
		);
	});
	const { call, subscribe, context, service, events } = fixture(t, {
		browser: { executable: process.env.MIO_BROWSER, origins: { a: [origin], b: [other] } },
	});
	const open = (url) => call("browser.open", { url, width: 640, height: 400 });
	await assert.rejects(open(other), { code: "FORBIDDEN" });
	const { id } = await open(origin);
	await assert.rejects(call("browser.close", { id }, context("b")), { code: "NOT_FOUND" });
	const frames = [];
	const pause = Promise.withResolvers();
	let block = true;
	const send = async (event) => {
		frames.push(event);
		if (block) await pause.promise;
	};
	const detach = await subscribe("browser.frames", { id }, send);
	await waitFor(() => frames.length);
	await new Promise((resolve) => setTimeout(resolve, 450));
	assert.equal(frames.length, 1);
	block = false;
	pause.resolve();
	await waitFor(() => frames.length >= 3);
	assert.ok(frames[2].seq > frames[0].seq);
	assert.ok(frames[2].data !== frames[0].data);
	assert.equal(Buffer.from(frames[0].data, "base64").readUInt16BE(), 0xffd8);
	const input = (input) => call("browser.input", { id, input });
	for (const type of ["down", "up"]) await input({ type, x: 20, y: 18 });
	await waitFor(() => reports.includes("click"));
	await input({ type: "keyDown", key: "a", code: "KeyA", keyCode: 65, text: "a" });
	await input({ type: "keyUp", key: "a", code: "KeyA", keyCode: 65 });
	await waitFor(() => reports.includes("a"));
	await input({ type: "composition", text: "中", start: 1, end: 1 });
	await input({ type: "commit", text: "中文" });
	await waitFor(() => reports.includes("ime") && reports.includes("a中文"));
	await input({ type: "wheel", x: 35, y: 90, deltaX: 0, deltaY: 250 });
	await waitFor(() => reports.includes("scroll"));
	await call("browser.resize", { id, width: 700, height: 460 });
	await waitFor(() => reports.includes("resize") && frames.some((e) => e.width === 700));
	detach();
	const n = frames.length;
	const stop = await subscribe("browser.frames", { id }, send);
	await waitFor(() => frames.length > n);
	assert.ok(frames.at(-1).seq > frames[n - 1].seq);
	assert.equal(denied, 0);
	await assert.rejects(call("browser.navigate", { id, action: "goto", url: other }), { code: "FORBIDDEN" });
	await assert.rejects(call("browser.navigate", { id, action: "goto", url: "file:///a" }), {
		code: "FORBIDDEN",
	});
	await assert.rejects(call("browser.input", { id, input: { type: "move", x: 999, y: 0 } }), {
		code: "INVALID_ARGUMENT",
	});
	stop();
	await call("browser.navigate", { id, action: "goto", url: origin + "/second" });
	await call("browser.navigate", { id, action: "back" });
	const at = async (path) => (await call("browser.list"))[0].url === origin + path;
	assert.ok(await at("/"));
	await call("browser.navigate", { id, action: "forward" });
	assert.ok(await at("/second"));
	await call("browser.navigate", { id, action: "reload" });
	assert.equal((await call("browser.list")).length, 1);
	assert.ok(!JSON.stringify(events).includes(origin));
	await service.revoke("a");
	assert.deepEqual(await call("browser.list"), []);
});

test("桌面确认只允许明确的本机来源，拒绝服务端口和其他项目来源", async (t) => {
	const forbidden = ["http://127.0.0.1:1234", "http://127.0.0.1:1235"];
	const otherProject = "http://127.0.0.1:1236";
	const { call, context } = fixture(t, {
		blockedBrowserOrigins: new Set(forbidden),
		browser: { executable: process.execPath, origins: { b: [otherProject] } },
	});
	const open = (url, confirmOrigin, desktopProject = true) =>
		call("browser.open", { url, width: 640, height: 400, ...(confirmOrigin ? { confirmOrigin } : {}) }, context("a", { desktopProject }));
	await assert.rejects(open("http://127.0.0.1:1237"), { code: "UNAVAILABLE" });
	await assert.rejects(open("http://127.0.0.1:1237", true, false), { code: "UNAVAILABLE" });
	for (const origin of [...forbidden, otherProject, "https://127.0.0.1:1237", "http://localhost:1237", "http://127.0.0.1", "http://example.invalid:1237"])
		await assert.rejects(open(origin, true), { code: "FORBIDDEN" });
});

test("桌面确认后的真实 Chromium 标签只使用本次批准的来源", available, async (t) => {
	let visited = 0;
	let denied = 0;
	const other = await site(t, (_, res) => { denied++; res.end("bad"); });
	const origin = await site(t, (_, res) => {
		visited++;
		res.setHeader("content-type", "text/html; charset=utf-8");
		res.end(`<img src="${other}/image"><p>本机测试</p>`);
	});
	const { call, context } = fixture(t, {
		blockedBrowserOrigins: new Set(), browser: { executable: process.env.MIO_BROWSER },
	});
	const project = context("a", { desktopProject: true });
	const open = { url: origin, width: 640, height: 400, confirmOrigin: true };
	const tab = await call("browser.open", open, project);
	assert.ok(visited > 0);
	await assert.rejects(call("browser.open", open, context("b", { desktopProject: true })), { code: "FORBIDDEN" });
	await assert.rejects(call("browser.navigate", { id: tab.id, action: "goto", url: other }, project), { code: "FORBIDDEN" });
	await call("browser.close", { id: tab.id }, project);
	assert.equal(denied, 0);
});

import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { fail } from "./access.mjs";

export function chromium(executable, onEvent, onClose) {
	const dir = mkdtempSync(join(tmpdir(), "mio-browser-"));
	const flags = [
		"--headless=new",
		"--remote-debugging-pipe",
		"--user-data-dir=" + join(dir, "profile"),
		"--no-first-run",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-extensions",
		"--disable-sync",
		"--disable-breakpad",
		"--disable-features=MediaRouter,OptimizationHints,Translate,AutofillServerCommunication",
		"--proxy-server=http://127.0.0.1:1",
		"--proxy-bypass-list=<-loopback>",
		"--host-resolver-rules=MAP * ~NOTFOUND",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
		"about:blank",
	];
	let child;
	try {
		child = spawn(executable, flags, {
			cwd: dir,
			windowsHide: true,
			shell: false,
			stdio: ["pipe", "pipe", "pipe", "pipe", "pipe"],
			env: {
				SystemRoot: process.env.SystemRoot,
				TEMP: dir,
				TMP: dir,
				LOCALAPPDATA: dir,
				APPDATA: dir,
				USERPROFILE: dir,
			},
		});
	} catch {
		rmSync(dir, { recursive: true, force: true });
		fail("UNAVAILABLE");
	}
	let id = 0;
	let buffer = "";
	const pending = new Map();
	const [, , , writer, reader] = child.stdio;
	const terminate = () => child.kill();
	for (const pipe of child.stdio) pipe.on("error", terminate);
	child.stdout.resume();
	child.stderr.resume();
	child.on("error", terminate);
	const closed = new Promise((resolve) =>
		child.once("close", () => {
			for (const finish of pending.values()) finish();
			resolve();
			onClose();
		}),
	);
	function send(method, params = {}, sessionId) {
		if (writer.destroyed || pending.size >= 128) fail("UNAVAILABLE");
		const seq = ++id;
		return new Promise((resolve, reject) => {
			const timeout = setTimeout(() => {
				terminate();
				finish();
			}, 12000);
			function finish(reply) {
				clearTimeout(timeout);
				pending.delete(seq);
				if (reply?.result) resolve(reply.result);
				else reject(Object.assign(new Error("工作现场暂不可用"), { code: "UNAVAILABLE" }));
			}
			pending.set(seq, finish);
			writer.write(JSON.stringify({ id: seq, method, params, sessionId }) + "\0");
		});
	}
	reader.setEncoding("utf8").on("data", (part) => {
		buffer += part;
		if (buffer.length > 16 * 1024 * 1024) return terminate();
		let end;
		try {
			while ((end = buffer.indexOf("\0")) !== -1) {
				const reply = JSON.parse(buffer.slice(0, end));
				buffer = buffer.slice(end + 1);
				if (reply.id) pending.get(reply.id)?.(reply);
				else onEvent(reply);
			}
		} catch {
			terminate();
		}
	});
	return {
		send,
		async close() {
			const timer = setTimeout(terminate, 3000);
			try {
				if (!writer.destroyed) void send("Browser.close").catch(terminate);
				await closed;
			} finally {
				clearTimeout(timer);
				rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
			}
		},
	};
}

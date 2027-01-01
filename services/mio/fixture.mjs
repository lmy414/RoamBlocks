import assert from "node:assert/strict";
import { randomBytes, randomUUID } from "node:crypto";
import { once } from "node:events";
import { appendFileSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as wait } from "node:timers/promises";
import { start } from "./server.mjs";

const WebSocket = createRequire(import.meta.url)("ws");
export async function fixture(t, options = {}) {
	const record = (method) => {
		if (options.evidenceOnly && !options.evidenceOnly.includes(method)) return;
		if (method.startsWith("workspace.") && options.mockWorkspace) return;
		if (process.env.MIO_API_EVIDENCE)
			appendFileSync(process.env.MIO_API_EVIDENCE, `${JSON.stringify([method, t.name])}\n`);
	};
	const dir = mkdtempSync(join(tmpdir(), "mio-test-"));
	const root = join(dir, "repo");
	const data = join(dir, "data");
	mkdirSync(data);
	mkdirSync(root);
	const token = randomBytes(32).toString("hex");
	const headers = { authorization: `Bearer ${token}`, "content-type": "application/json" };
	let service;
	const open = async () => {
		service = await start({ file: join(data, "db"), token, trustedRoots: [root], ...options });
	};
	t.after(async () => {
		await service?.close();
		rmSync(dir, { recursive: true, force: true });
	});
	await open();
	const address = () => `127.0.0.1:${service.port}`;
	const call = async (method, params = {}, projectId, key = randomUUID(), expected) => {
		const request = { ...headers };
		if (key) request["idempotency-key"] = key;
		const res = await fetch(`http://${address()}/v1/rpc`, {
			method: "POST",
			headers: request,
			body: JSON.stringify({ method, params, projectId }),
			signal: AbortSignal.timeout(5000),
		});
		const { result, error } = await res.json();
		if (expected) assert.equal(error?.code, expected, method);
		else assert.equal(error, undefined, `${method} ${JSON.stringify(error)}`);
		if (!expected) record(method);
		return result;
	};
	const read = (m, p, pid, error) => call(m, p, pid, null, error);
	const subscribe = async (input, path = "/v1/events") => {
		const ws = new WebSocket(`ws://${address()}${path}`, { headers });
		const queue = [];
		let wake;
		ws.on("message", (raw) => {
			queue.push(JSON.parse(raw));
			wake?.();
		});
		await once(ws, "open");
		ws.send(JSON.stringify(input));
		return {
			ws,
			next: async () => {
				if (!queue.length)
					await new Promise((resolve, reject) => {
						const timer = setTimeout(() => reject(Error("订阅超时")), 3000);
						wake = () => {
							clearTimeout(timer);
							resolve();
						};
					});
				const next = queue.shift();
				if (next.event && input.method) record(input.method);
				return next;
			},
		};
	};
	return {
		dir,
		root,
		headers,
		address,
		call,
		read,
		subscribe,
		close: () => service.close(),
		restart: async () => {
			await service.close();
			await open();
		},
	};
}
export async function until(read, predicate) {
	for (let i = 0; i < 80; i++) {
		const value = await read();
		if (predicate(value)) return value;
		await wait(25);
	}
	assert.fail(`超时：${JSON.stringify(await read())}`);
}

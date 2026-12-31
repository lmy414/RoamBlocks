import { mkdirSync, mkdtempSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
import { createWorkspace, contract } from "./index.mjs";
import { matches } from "./contract.mjs";

export function fixture(t, config = {}) {
	const base = realpathSync.native(mkdtempSync(join(tmpdir(), "mio-workspace-")));
	const a = join(base, "a");
	const b = join(base, "b");
	for (const root of [a, b]) mkdirSync(root);
	const roots = new Map([
		["a", [a]],
		["b", [b]],
	]);
	const events = [];
	const service = createWorkspace({
		...config,
		roots: (id) => roots.get(id),
		emit: (...args) => events.push(args),
	});
	t.after(async () => {
		await service.close();
		rmSync(base, { recursive: true, force: true, maxRetries: 4 });
	});
	const context = (projectId = "a", overrides = {}) => ({
		actorId: "owner",
		permissions: ["workspace.files.read", "workspace.files.write", "workspace.terminal", "workspace.browser"],
		projectId,
		roots: roots.get(projectId),
		signal: new AbortController().signal,
		requestId: randomUUID(),
		...overrides,
	});
	async function call(name, params = {}, ctx = context()) {
		const method = "workspace." + name;
		const result = await service.call(method, params, ctx);
		assert.ok(matches(contract.methods[method].result, result), method + " 返回值不符合契约");
		return result;
	}
	async function subscribe(name, params, send, ctx = context()) {
		const method = "workspace." + name;
		return service.subscribe(method, params, ctx, (event) => {
			assert.ok(matches(contract.streams[method].event, event), method + " 事件不符合契约");
			return send(event);
		});
	}
	return { service, a, b, base, roots, events, context, call, subscribe };
}

export async function waitFor(predicate, timeout = 8000) {
	const until = Date.now() + timeout;
	while (Date.now() < until) {
		const value = predicate();
		if (value) return value;
		await new Promise((resolve) => setTimeout(resolve, 20));
	}
	assert.fail("等待事件超时");
}

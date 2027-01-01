import { contract } from "./contract.mjs";
import { check, fail, grants, safe, select } from "./access.mjs";
import { createFiles } from "./files.mjs";

import { createBrowsers } from "./browser.mjs";
import { createTerminals } from "./terminal.mjs";

export { contract };

export function createWorkspace({ roots, emit, terminal, browser, blockedBrowserOrigins }) {
	const files = createFiles();
	const terminals = createTerminals(terminal, roots);
	const browsers = createBrowsers(browser, blockedBrowserOrigins);
	let closed = false;
	function authorize(method, params, context, table) {
		if (closed) fail("UNAVAILABLE");
		if (!Object.hasOwn(table, method)) fail("INVALID_ARGUMENT");
		check(context, table[method], params);
	}
	async function call(method, params, context) {
		try {
			authorize(method, params, context, contract.methods);
			const { projectId } = context;
			if (method === "workspace.roots") {
				return grants(roots, context).map(({ rootId, name }) => ({ rootId, name }));
			}
			const [, kind, action] = method.split(".");
			if (kind === "terminal" || kind === "browser") {
				const runtime = kind === "terminal" ? terminals : browsers;
				const result = await runtime.call(action, params, context);
				if (contract.methods[method].write && action !== "input") {
					await emit(projectId, "workspace.changed", { kind, action, id: params.id ?? result.id });
				}
				return result;
			}
			if (kind !== "files") fail("UNAVAILABLE");
			const { root, rootId } = select(roots, context, params.rootId);
			const result = files.call(action, root, params, projectId);
			if (contract.methods[method].write && (action !== "upload" || result.final)) {
				await emit(projectId, "workspace.changed", { kind, action, id: rootId });
			}
			return result;
		} catch (error) {
			safe(error);
		}
	}
	function subscribe(method, params, context, send) {
		try {
			authorize(method, params, context, contract.streams);
			if (method === "workspace.terminal.output") return terminals.subscribe(params, context, send);
			if (method === "workspace.browser.frames") return browsers.subscribe(params, context, send).catch(safe);
			fail("UNAVAILABLE");
		} catch (error) {
			safe(error);
		}
	}
	function revoke(projectId) {
		files.revoke(projectId);
		return Promise.all([terminals.revoke(projectId), browsers.revoke(projectId)]);
	}
	function close() {
		closed = true;
		return revoke();
	}
	return { call, subscribe, revoke, close };
}

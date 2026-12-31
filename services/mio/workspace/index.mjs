import { contract } from "./contract.mjs";
import { check, fail, grants, safe, select } from "./access.mjs";
import { createFiles } from "./files.mjs";

export { contract };

export function createWorkspace({ roots, emit }) {
	const files = createFiles();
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
	function subscribe(method, params, context) {
		authorize(method, params, context, contract.streams);
		fail("UNAVAILABLE");
	}
	function revoke(projectId) {
		files.revoke(projectId);
	}
	function close() {
		closed = true;
		revoke();
	}
	return { call, subscribe, revoke, close };
}

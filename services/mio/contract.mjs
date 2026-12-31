import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { apiList } from "./api-list.mjs";
import { event, payloads, request } from "./gateway.mjs";
import { enumeration, errors, id, int, methods, obj, str } from "./schema.mjs";
import { fileSearch } from "./search.mjs";
import { contract as workspace } from "./workspace/contract.mjs";

export function contract(service) {
	const error = obj({
		error: obj({ code: enumeration(...Object.keys(errors)), message: str(1024), details: {} }, [
			"code",
			"message",
		]),
	});
	const full = { ...methods, "search.files": fileSearch };
	for (const [name, spec] of Object.entries(workspace.methods)) full[name] = { ...spec, scope: "project" };
	const api = Object.fromEntries(
		Object.entries(service?.methods ?? full).map(([name, spec]) => {
			const { description, params, result, scope, capability, write } = spec;
			return [name, { description, params, result, response: obj({ result }), scope, capability, write }];
		}),
	);
	return {
		version: 1,
		authorization: "Bearer",
		rpc: {
			path: "/v1/rpc",
			method: "POST",
			body: request,
			maxBytes: 8388608,
			writeHeader: "Idempotency-Key",
			key: id,
		},
		errors,
		error,
		methods: api,
		websocket: {
			maxBytes: 4194304,
			error,
			close: "认证失败拒绝握手。无效首帧、超限、撤权或断开时结束连接并释放订阅。每连接只接受一个订阅首帧。",
			events: {
				path: "/v1/events",
				first: obj({ after: int() }),
				ready: obj({ ready: enumeration(true), cursor: int() }),
				event,
				payloads,
				frame: obj({ event }),
				ordering: "ready 后先补读，再按全局 seq 递增推送。断线后用最后已应用的 seq 重新订阅。",
			},
			streams: {
				path: "/v1/stream",
				first: obj({ method: str(128), projectId: id, params: { type: "object" } }),
				methods: Object.fromEntries(
					Object.entries(service?.streams ?? workspace.streams).map(([name, spec]) => [
						name,
						{ ...spec, frame: obj({ event: spec.event }) },
					]),
				),
			},
		},
	};
}
if (process.argv[1] === fileURLToPath(import.meta.url)) {
	const api = contract();
	const files = { "api.v1.json": `${JSON.stringify(api, null, 2)}\n`, "API.md": apiList(api) };
	for (const [name, text] of Object.entries(files)) {
		const file = new URL(name, import.meta.url);
		if (process.argv.includes("--check")) {
			if (readFileSync(file, "utf8").replaceAll("\r\n", "\n") !== text) throw Error(`请重新生成 ${name}`);
		} else writeFileSync(file, text);
	}
}

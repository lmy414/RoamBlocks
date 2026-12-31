import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { event, request } from "./gateway.mjs";
import { errors, id, int, methods, obj, str } from "./schema.mjs";

export function contract(service) {
	const api = Object.fromEntries(
		Object.entries(service?.methods ?? methods).map(([name, spec]) => {
			const { description, params, result, scope, capability, write } = spec;
			return [name, { description, params, result, scope, capability, write }];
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
		methods: api,
		websocket: {
			maxBytes: 4194304,
			events: { path: "/v1/events", first: obj({ after: int() }), event },
			streams: {
				path: "/v1/stream",
				first: obj({ method: str(128), projectId: id, params: { type: "object" } }),
				methods: service?.streams ?? {},
			},
		},
	};
}
if (process.argv[1] === fileURLToPath(import.meta.url)) {
	const json = `${JSON.stringify(contract(), null, 2)}\n`;
	const file = new URL("./api.v1.json", import.meta.url);
	if (process.argv.includes("--check")) {
		if (readFileSync(file, "utf8") !== json) throw Error("请重新生成契约");
	} else writeFileSync(file, json);
}

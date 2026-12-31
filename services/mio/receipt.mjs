import { readFileSync, realpathSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { createRelease } from "./release.mjs";
import { check, id, validate } from "./schema.mjs";
import { encode } from "./store.mjs";

// 本地执行方已写入真实状态后调用，服务没有写回执权限的 HTTP 入口。
export function recordReceipt(config, approvalId, outcome) {
	validate(id, approvalId);
	check(["success", "failed"].includes(outcome), "回执结果无效");
	const adapter = createRelease(config);
	const path = realpathSync.native(config.directory);
	const request = JSON.parse(readFileSync(join(path, `${approvalId}.request.json`), "utf8"));
	check(
		request.id === approvalId &&
			["update", "rollback"].includes(request.kind) &&
			Object.hasOwn(config.manifests, request.target) &&
			request.manifestSha256 === config.manifests[request.target],
		"原请求或版本清单不符",
	);
	const { current, previous } = adapter.status();
	check(
		outcome === "success"
			? current === request.target && previous === request.from
			: current === request.from,
		"状态与回执不符",
	);
	const receipt = { ...request, current, outcome };
	writeFileSync(join(path, `${approvalId}.receipt.json`), encode(receipt), {
		flag: "wx",
		mode: 0o600,
		flush: true,
	});
	return adapter.readReceipt({
		id: approvalId,
		kind: request.kind,
		from: request.from,
		target: request.target,
	});
}
if (process.argv[1] === fileURLToPath(import.meta.url)) {
	try {
		const config = JSON.parse(readFileSync(process.argv[2], "utf8"));
		recordReceipt(config.release, process.argv[3], process.argv[4]);
	} catch {
		console.error("回执写入失败，请核对原请求、状态和清单");
		process.exitCode = 1;
	}
}

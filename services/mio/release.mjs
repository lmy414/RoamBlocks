import { existsSync, lstatSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { isAbsolute, join, parse } from "node:path";
import { check, enumeration, id, nullable, obj, str, validate } from "./schema.mjs";
import { digest, encode } from "./store.mjs";

const version = { ...str(80), pattern: "^[a-zA-Z0-9][a-zA-Z0-9.-]*$" };
const hash = { ...str(64), pattern: "^[a-f0-9]{64}$" };
const state = obj({ current: version, previous: nullable(version), next: nullable(version) });
const receipt = obj({
	id,
	kind: enumeration("update", "rollback"),
	from: version,
	target: version,
	manifestSha256: hash,
	current: version,
	outcome: enumeration("success", "failed"),
});
function file(path) {
	const stat = lstatSync(path);
	check(stat.isFile() && stat.nlink === 1 && stat.size <= 1048576, "版本交接文件无效", "UNAVAILABLE");
	return readFileSync(path);
}
export function createRelease(config) {
	validate(obj({ directory: str(2048), manifests: { type: "object", additionalProperties: hash } }), config);
	const { directory, manifests } = config;
	check(
		isAbsolute(directory) &&
			directory === realpathSync.native(directory) &&
			directory !== parse(directory).root,
		"版本交接目录无效",
	);
	const root = lstatSync(directory, { bigint: true });
	check(root.isDirectory(), "版本交接目录无效");
	function path(name) {
		const current = lstatSync(directory, { bigint: true });
		check(
			current.dev === root.dev && current.ino === root.ino && current.isDirectory(),
			"版本交接目录已变更",
			"UNAVAILABLE",
		);
		return join(directory, name);
	}
	function verify(target) {
		validate(version, target);
		check(
			Object.hasOwn(manifests, target) && digest(file(path(`${target}.manifest.json`))) === manifests[target],
			"版本清单未授权或已变更",
			"FORBIDDEN",
		);
		return manifests[target];
	}
	function status() {
		const current = JSON.parse(file(path("state.json")));
		validate(state, current);
		for (const v of Object.values(current)) if (v !== null) verify(v);
		return current;
	}
	function request(input) {
		validate(id, input.id);
		return { ...input, manifestSha256: verify(input.target) };
	}
	function readReceipt(input) {
		const expected = request(input);
		const raw = file(path(`${input.id}.request.json`));
		check(raw.toString() === encode(expected), "原交接请求不匹配", "CONFLICT");
		const source = path(`${input.id}.receipt.json`);
		if (!existsSync(source)) return null;
		const actual = JSON.parse(file(source));
		validate(receipt, actual);
		for (const [key, value] of Object.entries(expected))
			check(actual[key] === value, "回执身份不匹配", "CONFLICT");
		const v = status();
		const failed = actual.outcome === "failed";
		check(
			actual.current === v.current &&
				(failed ? v.current === input.from : v.current === input.target && v.previous === input.from),
			"版本与回执不符",
			"CONFLICT",
		);
		return { id: input.id, current: v.current, failed };
	}
	return {
		status,
		readReceipt,
		async switch(input) {
			const current = status();
			check(
				current.current === input.from &&
					(input.kind === "update" ? current.next : current.previous) === input.target,
				"版本已变更",
				"CONFLICT",
			);
			const data = request(input);
			writeFileSync(path(`${input.id}.request.json`), encode(data), { flag: "wx", mode: 0o600, flush: true });
			return readReceipt(input);
		},
	};
}

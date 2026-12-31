import { createHash } from "node:crypto";
import { lstatSync, realpathSync } from "node:fs";
import { basename, join, parse, resolve } from "node:path";
import { matches } from "./contract.mjs";

const messages = {
	FORBIDDEN: "工作现场未授权",
	INVALID_ARGUMENT: "工作现场参数无效",
	NOT_FOUND: "找不到指定资源",
	CONFLICT: "资源状态已变化，请重新读取",
	UNAVAILABLE: "工作现场暂不可用",
	CANCELLED: "操作已取消",
	LIMIT: "超出工作现场限制",
	INTERNAL: "工作现场操作失败",
};
export function fail(code) {
	throw Object.assign(new Error(messages[code]), { code });
}
export function safe(error) {
	if (Object.hasOwn(messages, error?.code) && error.message === messages[error.code]) throw error;
	const codes = {
		ENOENT: "NOT_FOUND",
		ENOTDIR: "NOT_FOUND",
		EEXIST: "CONFLICT",
		ENOTEMPTY: "CONFLICT",
		EBUSY: "CONFLICT",
		EACCES: "FORBIDDEN",
		EPERM: "FORBIDDEN",
		ELOOP: "FORBIDDEN",
		ENOSPC: "LIMIT",
		EISDIR: "INVALID_ARGUMENT",
		ENAMETOOLONG: "LIMIT",
	};
	fail(Object.hasOwn(codes, error?.code) ? codes[error.code] : "INTERNAL");
}
export function digest(data) {
	return createHash("sha256").update(data).digest("hex");
}
export function check(context, spec, params) {
	if (!spec || !matches(spec.params, params)) fail("INVALID_ARGUMENT");
	if (
		context?.actorId !== "owner" ||
		typeof context.projectId !== "string" ||
		!context.projectId ||
		!Array.isArray(context.permissions) ||
		!context.permissions.includes(spec.capability) ||
		!Array.isArray(context.roots) ||
		!context.signal
	)
		fail("FORBIDDEN");
	if (context.signal.aborted) fail("CANCELLED");
	if (spec.write && (typeof context.requestId !== "string" || !context.requestId)) fail("INVALID_ARGUMENT");
}

const reserved =
	/^(?:con|prn|aux|nul|clock\$|com[0-9¹²³]|lpt[0-9¹²³]|conin\$|conout\$|credentials?|secrets?)(?:\.|$)/i;
export function validName(name) {
	return (
		name.length > 0 &&
		name.length <= 255 &&
		!/[\x00-\x1f\x7f<>:"\\|?*~/\u202a-\u202e\u2066-\u2069]/u.test(name) &&
		!/[. ]$/.test(name) &&
		!reserved.test(name) &&
		!name.startsWith(".") &&
		!/\.(?:key|pem|pfx|p12|kdbx)$/i.test(name) &&
		name.isWellFormed()
	);
}

export function identity(stat) {
	return String(stat.dev) + ":" + String(stat.ino);
}
function inspect(path, missing = false) {
	const stat = lstatSync(path, { bigint: true, throwIfNoEntry: !missing });
	if (!stat) return;
	if (
		stat.isSymbolicLink() ||
		(!stat.isDirectory() && (!stat.isFile() || stat.nlink !== 1n)) ||
		realpathSync.native(path) !== path
	)
		fail("FORBIDDEN");
	return stat;
}
function grant(projectId, directory) {
	if (typeof directory !== "string" || !directory || !directory.isWellFormed()) fail("FORBIDDEN");
	const root = resolve(directory);
	const base = parse(root).root;
	if (root === base || directory !== root || base.startsWith("\\\\")) fail("FORBIDDEN");
	let cursor = base;
	let stat;
	for (const name of root.slice(base.length).split(process.platform === "win32" ? "\\" : "/")) {
		cursor = join(cursor, name);
		stat = inspect(cursor);
		if (!stat.isDirectory()) fail("FORBIDDEN");
	}
	return { root, name: basename(root), rootId: digest(JSON.stringify([projectId, root, identity(stat)])) };
}
export function grants(roots, context) {
	const permitted = roots(context.projectId);
	if (!Array.isArray(permitted) || permitted.length > 256) fail("FORBIDDEN");
	return permitted
		.filter((path) => context.roots.includes(path))
		.map((path) => grant(context.projectId, path));
}
export function select(roots, context, rootId) {
	const target = grants(roots, context).find((item) => item.rootId === rootId);
	if (!target) fail("FORBIDDEN");
	return target;
}
export function locate(root, relative, create = false) {
	let path = root;
	let stat = inspect(root);
	const parts = relative ? relative.split("/") : [];
	if (!parts.every(validName)) fail("FORBIDDEN");
	for (const [index, name] of parts.entries()) {
		if (!stat.isDirectory()) fail("NOT_FOUND");
		path = join(path, name);
		stat = inspect(path, create && index === parts.length - 1);
	}
	return { path, stat };
}

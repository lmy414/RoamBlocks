import { randomUUID } from "node:crypto";
import {
	lstatSync,
	readFileSync,
	realpathSync,
	renameSync,
	unlinkSync,
	writeFileSync,
	readdirSync,
} from "node:fs";
import { join, resolve } from "node:path";

const allowed = /^[\p{L}\p{N}_@-][\p{L}\p{N}._@ -]*$/u;
const blocked =
	/^(?:node_modules|dist|build|out|coverage|secrets?|credentials?|con|nul|aux|prn|lpt\d|com\d)(?:\.|$)/i;
const text = /\.(?:md|txt|json|js|ts|tsx|mjs|cjs|css|go|py|rs|html)$/i;

function valid(name: string) {
	return allowed.test(name) && !/[. ]$/.test(name) && !blocked.test(name);
}
function locate(root: string, relative: string) {
	if (!root || resolve(root) !== root || realpathSync.native(root) !== root) throw Error("目录无效");
	let cursor = root;
	for (const part of relative ? relative.split("/") : []) {
		if (!valid(part)) throw Error("文件未授权");
		cursor = join(cursor, part);
		const info = lstatSync(cursor);
		if (
			realpathSync.native(cursor) !== cursor ||
			info.isSymbolicLink() ||
			(!info.isDirectory() && (!info.isFile() || info.nlink !== 1))
		)
			throw Error("文件未授权");
	}
	return cursor;
}

export type FileAction = { op: string; path: string; before?: string; after?: string };
export function projectFile(
	root: string,
	paths: string[],
	write: boolean,
	call: FileAction,
	changed: Set<string>,
) {
	const { op, path, before, after } = call;
	if (
		!paths.length ||
		(op === "list" ? !paths.some((name) => name.startsWith(path ? path + "/" : "")) : !paths.includes(path))
	)
		throw Error("文件未授权");
	const file = locate(root, path);
	if (op === "list") {
		const names = readdirSync(file, { withFileTypes: true });
		if (names.length > 4096) throw Error("目录过大");
		return names
			.filter((entry) => {
				const relative = path ? path + "/" + entry.name : entry.name;
				return (
					valid(entry.name) &&
					(entry.isDirectory()
						? paths.some((name) => name.startsWith(relative + "/"))
						: entry.isFile() && text.test(entry.name) && paths.includes(relative))
				);
			})
			.map((entry) => entry.name + (entry.isDirectory() ? "/" : ""))
			.join("\n")
			.slice(0, 16000);
	}
	if (!text.test(path) || lstatSync(file).size > 262144) throw Error("文件不可用");
	const source = new TextDecoder("utf8", { fatal: true, ignoreBOM: true }).decode(readFileSync(file));
	if (source.includes("\0")) throw Error("文件不可用");
	if (op === "read") return source.slice(0, 64000);
	if (
		op !== "replace" ||
		!write ||
		!paths.includes(path) ||
		!before ||
		after === undefined ||
		!after.isWellFormed() ||
		after.includes("\0")
	)
		throw Error("写入未授权");
	const pos = source.indexOf(before);
	if (pos < 0 || source.indexOf(before, pos + 1) >= 0) throw Error("原文不唯一");
	const next = source.slice(0, pos) + after + source.slice(pos + before.length);
	if (next === source || Buffer.byteLength(next) > 262144) throw Error("内容无效");
	const temp = file + ".mio-" + randomUUID();
	writeFileSync(temp, next, { flag: "wx", mode: lstatSync(file).mode, flush: true });
	try {
		if (readFileSync(locate(root, path), "utf8") !== source) throw Error("原文已变");
		renameSync(temp, file);
	} catch (error) {
		unlinkSync(temp);
		throw error;
	}
	changed.add(path);
	return "已修改 " + path;
}

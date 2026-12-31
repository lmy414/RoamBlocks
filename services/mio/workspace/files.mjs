import { randomUUID } from "node:crypto";
import { createRequire } from "node:module";
import {
	closeSync,
	fstatSync,
	fsyncSync,
	linkSync,
	mkdirSync,
	openSync,
	readdirSync,
	readSync,
	renameSync,
	rmdirSync,
	unlinkSync,
	writeFileSync,
} from "node:fs";
import { dirname, join } from "node:path";
import { digest, fail, identity, locate, validName } from "./access.mjs";

const block = 1024 * 1024;
const maxFile = 8 * block;
const decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

function read(root, relative, limit, missing = false) {
	const { path, stat } = locate(root, relative, missing);
	if (!stat) return { version: null };
	if (!stat.isFile()) fail("INVALID_ARGUMENT");
	if (stat.size > limit) fail("LIMIT");
	const fd = openSync(path, "r");
	try {
		const opened = fstatSync(fd, { bigint: true });
		if (identity(opened) !== identity(stat) || opened.nlink !== 1n || opened.size !== stat.size)
			fail("CONFLICT");
		const bytes = Buffer.alloc(Number(opened.size));
		let offset = 0;
		while (offset < bytes.length) {
			const count = readSync(fd, bytes, offset, bytes.length - offset, null);
			if (!count) fail("CONFLICT");
			offset += count;
		}
		const current = fstatSync(fd, { bigint: true });
		if (
			current.mtimeNs !== opened.mtimeNs ||
			current.size !== opened.size ||
			current.nlink !== 1n ||
			identity(locate(root, relative).stat) !== identity(opened)
		)
			fail("CONFLICT");
		return { bytes, version: digest(bytes), size: bytes.length };
	} finally {
		closeSync(fd);
	}
}
function text(bytes) {
	if (bytes.includes(0)) fail("INVALID_ARGUMENT");
	try {
		return decoder.decode(bytes);
	} catch {
		fail("INVALID_ARGUMENT");
	}
}
function encode(value) {
	if (!value.isWellFormed() || value.includes("\0")) fail("INVALID_ARGUMENT");
	const bytes = Buffer.from(value);
	if (bytes.length > block) fail("LIMIT");
	return bytes;
}
function directoryVersion(stat) {
	return digest(JSON.stringify([identity(stat), String(stat.mtimeNs), String(stat.ctimeNs)]));
}
function checked(root, params) {
	const item = locate(root, params.path);
	const actual = item.stat.isDirectory()
		? directoryVersion(item.stat)
		: read(root, params.path, maxFile).version;
	if (actual !== params.expected) fail("CONFLICT");
	return item;
}
function list(root, relative) {
	const { path, stat } = locate(root, relative);
	if (!stat.isDirectory()) fail("INVALID_ARGUMENT");
	const names = readdirSync(path);
	if (names.length > 4096) fail("LIMIT");
	const result = [];
	for (const name of names.sort()) {
		if (!validName(name)) continue;
		try {
			const { stat } = locate(root, relative ? relative + "/" + name : name);
			result.push({
				name,
				kind: stat.isDirectory() ? "directory" : "file",
				size: stat.isDirectory() ? 0 : Number(stat.size),
				...(stat.isDirectory() ? { version: directoryVersion(stat) } : {}),
			});
		} catch (error) {
			if (!["FORBIDDEN", "ENOENT"].includes(error.code)) throw error;
		}
	}
	return result;
}
function write(root, params, bytes) {
	const { path, stat } = locate(root, params.path, true);
	const checkVersion = () => {
		if (read(root, params.path, maxFile, true).version !== params.expected) fail("CONFLICT");
	};
	checkVersion();
	const temp = join(dirname(path), ".mio-" + randomUUID());
	const fd = openSync(temp, "wx", stat ? Number(stat.mode & 0o777n) : 0o600);
	let cleanup = true;
	try {
		try {
			writeFileSync(fd, bytes);
			fsyncSync(fd);
		} finally {
			closeSync(fd);
		}
		checkVersion();
		if (params.expected === null) linkSync(temp, path);
		else {
			renameSync(temp, path);
			cleanup = false;
		}
		return { version: digest(bytes), size: bytes.length };
	} finally {
		if (cleanup) unlinkSync(temp);
	}
}

export function createFiles() {
	const uploads = new Map();
	function drop(id) {
		clearTimeout(uploads.get(id)?.timeout);
		uploads.delete(id);
	}
	function upload(root, params, projectId) {
		const { uploadId, offset, final, expected, path, rootId, data } = params;
		const bytes = Buffer.from(data, "base64");
		if (bytes.toString("base64") !== data || (!final && !bytes.length)) fail("INVALID_ARGUMENT");
		if (bytes.length > block || offset + bytes.length > maxFile) fail("LIMIT");
		const existing = uploads.get(uploadId);
		if (uploadId !== undefined && (!existing || existing.projectId !== projectId)) fail("NOT_FOUND");
		if (existing && (existing.path !== path || existing.rootId !== rootId || existing.expected !== expected))
			fail("CONFLICT");
		if ((existing?.offset ?? 0) !== offset) fail("CONFLICT");
		if (!existing && read(root, path, maxFile, true).version !== expected) fail("CONFLICT");
		const parts = existing?.parts ?? [];
		if (parts.length >= 1024) fail("LIMIT");
		if (final) {
			drop(uploadId);
			return { ...write(root, params, Buffer.concat([...parts, bytes])), final: true };
		}
		if (!existing && uploads.size >= 8) fail("LIMIT");
		const id = uploadId ?? randomUUID();
		drop(id);
		const timeout = setTimeout(() => drop(id), 120000);
		timeout.unref();
		parts.push(bytes);
		uploads.set(id, { projectId, rootId, path, expected, offset: offset + bytes.length, parts, timeout });
		return { uploadId: id, offset: offset + bytes.length, final: false };
	}
	function call(action, root, params, projectId) {
		const { path, offset } = params;
		switch (action) {
			case "list":
				return list(root, path);
			case "read": {
				const { bytes, version, size } = read(root, path, block);
				return { version, size, text: text(bytes) };
			}
			case "download": {
				const { bytes, version, size } = read(root, path, maxFile);
				if (offset > size || (offset && !params.version)) fail("INVALID_ARGUMENT");
				if (params.version && params.version !== version) fail("CONFLICT");
				const chunk = bytes.subarray(offset, offset + block);
				return {
					version,
					size,
					offset,
					data: chunk.toString("base64"),
					final: offset + chunk.length === size,
				};
			}
			case "write":
				return write(root, params, encode(params.text));
			case "upload":
				return upload(root, params, projectId);
			case "diff": {
				const { bytes, version } = read(root, path, block);
				encode(params.text);
				const { createPatch } = createRequire(import.meta.url)("diff");
				const patch = createPatch(path, text(bytes), params.text, "before", "after", {
					context: 3,
					timeout: 300,
					maxEditLength: 2048,
				});
				if (patch === undefined || patch.length > 4194304) fail("LIMIT");
				return { version, patch };
			}
			case "mkdir":
				mkdirSync(locate(root, path, true).path);
				break;
			case "remove": {
				const item = checked(root, params);
				if (item.stat.isDirectory()) rmdirSync(item.path);
				else unlinkSync(item.path);
				break;
			}
			case "rename": {
				const source = checked(root, params);
				const target = locate(root, params.to, true);
				if (target.stat) fail("CONFLICT");
				renameSync(source.path, target.path);
				break;
			}
			default:
				fail("INVALID_ARGUMENT");
		}
		return { ok: true };
	}
	return {
		call,
		revoke(projectId) {
			for (const [id, upload] of uploads)
				if (projectId === undefined || upload.projectId === projectId) drop(id);
		},
	};
}

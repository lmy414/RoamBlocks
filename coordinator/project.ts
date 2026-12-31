import { createHash, randomUUID } from "node:crypto";
import { lstatSync, readdirSync, readFileSync, realpathSync, renameSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { createPatch } from "diff";
import { transformSync } from "esbuild";
import { withMioBadge } from "./attribution.ts";
import { clean, type Ledger, type Ticket } from "./ledger.ts";

const folders = ["plugins", "docs", "scripts", "postmortem", "coordinator"];
const top = ["README.md", "TASKS.md", "AGENTS.md", "CONTRIBUTING.md"];
const blocked = /^(?:node_modules|dist|build|out|coverage|secrets?|credentials?|con|prn|aux|nul|com\d|lpt\d)(?:\.|$)/i;
function allowed(part: string) {
	return /^[\p{L}\p{N}_@-][\p{L}\p{N}._@ -]*$/u.test(part) && !/[. ]$/.test(part) && !blocked.test(part);
}
function locate(project: string, path: string, create = false) {
	const parts = path.split("/");
	if (!(top.includes(path) || folders.includes(parts[0])) || !parts.every(allowed)) throw Error("超出项目范围");
	let cursor = realpathSync(project);
	for (const [i, part] of parts.entries()) {
		cursor = join(cursor, part);
		const s = lstatSync(cursor, { throwIfNoEntry: false });
		if (!s && create && i === parts.length - 1) continue;
		if (
			!s ||
			s.isSymbolicLink() ||
			realpathSync(cursor) !== resolve(cursor) ||
			(!s.isDirectory() && (!s.isFile() || s.nlink !== 1))
		)
			throw Error("路径不可用");
	}
	return cursor;
}
export function projectAction(
	ledger: Ledger,
	ticket: Ticket,
	project: string,
	action: string,
	args: { path: string; before?: string; after?: string; offset?: number },
) {
	const task = ledger.executing(ticket, project);
	const { path, before, after } = args;
	if (action === "list" && !path) {
		ledger.record(ticket, "查看项目目录");
		return [...folders, ...top].join("\n");
	}
	const create = action === "change" && before === "";
	const target = locate(project, path, create);
	if (action === "list") {
		const list = readdirSync(target, { withFileTypes: true })
			.filter((e) => allowed(e.name) && !e.isSymbolicLink())
			.map((e) => e.name + (e.isDirectory() ? "/" : ""));
		ledger.record(ticket, "列出 " + path);
		return list.join("\n").slice(0, 16000);
	}
	if (!/\.(?:md|ts|tsx|css|mjs|cjs|json)$/i.test(target)) throw Error("只允许项目文本源码");
	if (!create && lstatSync(target).size > 1024 * 1024) throw Error("文件过大");
	const src = create ? "" : readFileSync(target, "utf-8");
	if (action === "read") {
		const start = Math.max(0, (args.offset ?? 1) - 1);
		const contents = clean(src)
			.split("\n")
			.slice(start, start + 260)
			.join("\n")
			.slice(0, 20000);
		ledger.record(ticket, "读取 " + path + " · 第 " + (start + 1) + " 行起");
		return contents;
	}
	if (
		action !== "change" ||
		!task.write ||
		(task.delivery?.automation && !task.delivery.automation.paths.includes(path)) ||
		!after?.trim() ||
		before === undefined ||
		clean(after) !== after ||
		(!path.startsWith("plugins/") && !path.startsWith("docs/") && !path.startsWith("coordinator/")) ||
		!/\.(?:tsx?|css|md)$/.test(path) ||
		path.startsWith("plugins/roamblocks-shell/") ||
		path.startsWith("plugins/roamblocks-lead/") ||
		path.startsWith("plugins/roamblocks-starter/")
	)
		throw Error("没有该文件的修改授权");
	const pos = src.indexOf(before);
	if (!create && (pos < 0 || src.indexOf(before, pos + 1) >= 0)) throw Error("原文不唯一，请重新读取");
	let next = create ? after : src.slice(0, pos) + after + src.slice(pos + before.length);
	if (task.delivery && path.endsWith(".md") && next !== src) next = withMioBadge(next);
	if (next === src || Buffer.byteLength(next) > 1024 * 1024) throw Error("没有差异或文件过大");
	const loader = path.split(".").pop() as "ts" | "tsx" | "css" | "md";
	let check = "文本冲突标记检查";
	try {
		if (/^(?:<{7}|={7}|>{7})(?: |$)/m.test(next)) throw Error();
		if (loader !== "md") {
			check = "esbuild " + loader + " 语法检查";
			const result = transformSync(next, { loader, logLevel: "silent", sourcefile: path });
			if (result.warnings.length) throw Error();
		}
	} catch {
		ledger.record(ticket, check + "未通过，未写入 " + path);
		throw Error(check + "未通过");
	}
	const patch = createPatch(path, src, next, "修改前", "修改后", { context: 2, timeout: 500 });
	if (!patch) throw Error("差异过大");
	// 50114265 projectAction checks before reading. Repeat after validation and immediately before publishing a write.
	const recheck = () => {
		const current = ledger.executing(ticket, project);
		if (!current.write || (current.delivery?.automation && !current.delivery.automation.paths.includes(path)))
			throw Error("没有该文件的修改授权");
	};
	recheck();
	if (create) writeFileSync(target, next, { flag: "wx" });
	else {
		const scratch = join(dirname(target), "." + randomUUID() + ".tmp");
		writeFileSync(scratch, next, { flag: "wx" });
		if (readFileSync(locate(project, path), "utf8") !== src) throw Error("文件已变化，保留临时副本");
		recheck();
		renameSync(scratch, target);
	}
	ledger.record(ticket, (create ? "新建 " : "修改 ") + path);
	if (readFileSync(locate(project, path), "utf8") !== next) throw Error("写后校验不一致");
	if (task.delivery) ledger.written(ticket, path, createHash("sha256").update(next).digest("hex"));
	const result =
		check +
		"通过 · 写后回读一致 · 未发布\n" +
		clean(patch.slice(0, 8000)) +
		(patch.length > 8000 ? "\n差异已截断" : "");
	ledger.record(ticket, result);
	return result;
}

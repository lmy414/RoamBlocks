import { projectFile } from "../../plugins/roamblocks-bridge/files.ts";
import { check } from "./schema.mjs";

// Keep the exact path/file rules the Pi worker will apply again on its own checkout.
export function taskPaths(root, paths) {
	check(
		root && Array.isArray(paths) && paths.length > 0 && paths.length <= 32,
		"请明确选择授权文件",
		"FORBIDDEN",
	);
	const seen = new Set();
	for (const path of paths) {
		check(typeof path === "string" && path.length <= 1024, "授权文件名无效");
		const name = path.normalize("NFC").toLowerCase();
		check(!seen.has(name), "授权文件重复");
		seen.add(name);
		try {
			projectFile(root, [path], false, { op: "read", path }, new Set());
		} catch {
			check(false, "授权文件必须是项目内可用的受控文本文件", "FORBIDDEN");
		}
	}
	return paths;
}

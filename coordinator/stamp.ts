import { createHash } from "node:crypto";
import { lstat, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { git } from "../plugins/roamblocks-bunny/worktree.ts";
import type { Ledger, Task } from "./ledger.ts";

// Only the coordinator reserves the next patch. A changed main must be reviewed again before merge.
export async function stamp(ledger: Ledger, task: Task, folder: string, base: string) {
	const prefix = "plugins/roamblocks-home/";
	const config = JSON.parse(await git(folder, "show", base + ":" + prefix + "plugin.json"));
	const version = String(config.version);
	const parts = version.split(".");
	if (!/^\d+\.\d+\.\d+$/.test(version)) throw Error("unknown version");
	const next = parts.slice(0, 2).join(".") + "." + (Number(parts[2]) + 1);
	for (const name of ["plugin.json", "package.json", "release.ts"]) {
		const path = prefix + name;
		const file = join(folder, path);
		const info = await lstat(file);
		if (!info.isFile() || info.nlink !== 1) throw Error("link");
		const before = await git(folder, "show", base + ":" + path);
		if (before.split('"' + version + '"').length !== 2) throw Error("version");
		const after = before
			.replace('"' + version + '"', '"' + next + '"')
			.replace(/notes: "[^"\n]*"/, 'notes: "交付 GitHub 任务 #' + task.delivery!.issues[0] + '，详见关联 PR。"');
		const current = await readFile(file, "utf8");
		ledger.executing(task, folder);
		if (current === before) await writeFile(file, after);
		else if (current !== after) throw Error("version conflict");
		ledger.written(task, path, createHash("sha256").update(after).digest("hex"), "stamp");
	}
}

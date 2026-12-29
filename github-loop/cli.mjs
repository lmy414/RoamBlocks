import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { existsSync, mkdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { projectTool } from "./dispatch.mjs";
import { Journal, repoName } from "./journal.mjs";
import { atomic, json, layout, target } from "./local.mjs";

function main([op, id, key]) {
	const paths = layout(resolve(import.meta.dirname, "../../../pi-roam"));
	if (op === "enable") {
		assert(!existsSync(paths.config) && id && key);
		const binding = {
			owner: json(join(paths.home, "owner.json")).owner,
			botId: id,
			projectId: key,
			repository: repoName,
			enabled: true,
		};
		target(paths, binding);
		mkdirSync(paths.dir, { recursive: true });
		atomic(paths.config, binding);
		return "已绑定，等待首次同步";
	}
	const config = json(paths.config);
	if (op === "pause" || op === "resume") {
		if (op === "resume") target(paths, config);
		atomic(paths.config, { ...config, enabled: op === "resume" });
		return op;
	}
	const db = new Journal(paths.file);
	try {
		if (op === "status")
			return {
				repository: config.repository,
				enabled: config.enabled,
				...db.status(),
			};
		if (op === "inbox") return db.inbox(id);
		if (op === "job") return db.job(Number(id));
		if (op === "history")
			return db.db
				.prepare(
					"SELECT at,phase,value FROM history WHERE issue=? ORDER BY rowid",
				)
				.all(Number(id))
				.map((r) => JSON.parse(r.value));
		assert(config.enabled);
		target(paths, config);
		if (op === "decide") {
			const input = JSON.parse(readFileSync(0, "utf8"));
			db.decide(id, Number(key), input);
			return "审查决定已入账";
		}
		if (op === "replay") {
			const event = db.read("cursor")?.open[id];
			assert(event?.number === Number(id));
			db.store([{ ...event, id: "replay-" + randomUUID() }]);
			return "等待投递";
		}
		throw Error();
	} finally {
		db.close();
	}
}
try {
	if (process.argv[2] === "project-tool") {
		assert(process.send && process.connected && process.argv.length === 3);
		process.once("disconnect", () => process.exit());
		const answer = await projectTool(
			layout(resolve(import.meta.dirname, "../../../pi-roam")),
		);
		process.send({ answer });
	} else console.log(JSON.stringify(main(process.argv.slice(2)), null, 2));
} catch {
	console.error("操作未完成，请核对安装版本、固定授权、事件和决定。");
	process.exitCode = 1;
	if (process.connected) process.disconnect();
}

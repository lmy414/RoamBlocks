import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { Journal, repoName } from "./journal.mjs";
import { atomic, installed, json, layout, target } from "./local.mjs";

function verifyTarget(paths, config) {
	const { current } = installed(paths);
	assert.equal(basename(resolve(import.meta.dirname, "..")), current);
	assert.equal(
		import.meta.dirname,
		join(paths.releases, current, "github-loop"),
	);
	target(paths, config);
}

function activate(paths, config) {
	const verify = () => {
		verifyTarget(paths, config);
		assert.deepEqual(json(paths.config), config);
	};
	assert.equal(typeof config.enabled, "boolean");
	verify();
	const db = new Journal(paths.file);
	try {
		db.bindInbox(config);
	} finally {
		db.close();
	}
	// Waiting for SQLite may span a release or an authorization change. Fail closed.
	verify();
	if (!config.enabled) atomic(paths.config, { ...config, enabled: true });
}

function main([op, id, key]) {
	const paths = layout(resolve(import.meta.dirname, "../../../pi-roam"));
	if (op === "enable") {
		assert(id && key);
		const binding = {
			owner: json(join(paths.home, "owner.json")).owner,
			botId: id,
			projectId: key,
			repository: repoName,
			enabled: false,
		};
		verifyTarget(paths, binding);
		mkdirSync(paths.dir, { recursive: true });
		assert.equal(realpathSync.native(paths.dir), paths.dir);
		// Never replace an existing grant. A failed first activation can only be retried with resume.
		writeFileSync(paths.config, JSON.stringify(binding), {
			flag: "wx",
			mode: 0o600,
		});
		activate(paths, binding);
		return "已绑定，等待首次同步";
	}
	const config = json(paths.config);
	if (op === "pause") {
		atomic(paths.config, { ...config, enabled: false });
		return op;
	}
	if (op === "resume") {
		activate(paths, config);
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
	console.log(JSON.stringify(main(process.argv.slice(2)), null, 2));
} catch {
	console.error("操作未完成，请核对安装版本、固定授权、事件和决定。");
	process.exitCode = 1;
}

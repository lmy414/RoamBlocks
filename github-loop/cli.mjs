import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { Journal, repoName } from "./journal.mjs";
import { atomic, installed, json, layout, target } from "./local.mjs";
import { scheduleOnce, scheduleStatus, validatePlanner } from "./schedule.mjs";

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
	if (config.planner !== undefined) validatePlanner(config.planner);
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
	if (op === "planner" || op === "once") {
		// Configure only an already bound project. Never create or resume a grant here.
		assert(id && id === config.projectId && !key);
		verifyTarget(paths, config);
		const input = JSON.parse(readFileSync(0, "utf8"));
		const db = new Journal(paths.file);
		try {
			verifyTarget(paths, config);
			assert.deepEqual(json(paths.config), config);
			if (op === "planner") {
				assert(config.enabled === false);
				const planner = validatePlanner(input);
				const updated = { ...config, planner };
				db.bindInbox(updated);
				assert.deepEqual(json(paths.config), config);
				atomic(paths.config, updated);
				return "已保存项目统筹规则，监听仍暂停";
			}
			assert(config.enabled === true);
			const planner = validatePlanner(config.planner);
			return db.tx(() => {
				assert.deepEqual(db.read("mioPlannerV1"), db.read("channelBinding"));
				assert.deepEqual(json(paths.config), config);
				return scheduleOnce(db, planner, input)
					? "已提前本次巡检，后续不变"
					: "本次安排已登记";
			});
		} finally {
			db.close();
		}
	}
	if (op === "pause") {
		atomic(paths.config, { ...config, enabled: false, pauseId: randomUUID() });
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
				...(config.planner
					? { planner: true, weekly: scheduleStatus(db, config.planner) }
					: {}),
				...db.status(),
			};
		if ((op === "inbox" || op === "decide") && db.read("view:" + id)) {
			verifyTarget(paths, config);
			if (op === "inbox") return db.tx(() => {
				assert.deepEqual(json(paths.config), config);
				return db.imageInbox(id, config);
			});
			const decision = JSON.parse(readFileSync(0, "utf8"));
			return db.tx(() => {
				assert.deepEqual(json(paths.config), config);
				db.recordImage(id, Number(key), decision, config);
				verifyTarget(paths, config);
				assert.deepEqual(json(paths.config), config);
				return "已记录截图复核，任务仍须独立审查和验证";
			});
		}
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

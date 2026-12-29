import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { DatabaseSync } from "node:sqlite";

export const repoName = "lmy414/RoamBlocks";
const parse = (value) => JSON.parse(value ?? "null");
export const ordinary = (file) =>
	typeof file === "string" &&
	!file.includes("..") &&
	!file.includes("//") &&
	/^(?:docs\/[\p{L}\p{N}_/-]+\.md|plugins\/roamblocks-home\/(?:web|people|progress|trees|portrait|create-bot)\.tsx|plugins\/roamblocks-home\/(?:writing|contacts)\.ts|plugins\/roamblocks-home\/home\.module\.css|coordinator\/[a-z-]+\.test\.ts)$/u.test(
		file,
	);

// The cursor, inbox and durable outbox commit together. A retry always uses the same Pi request id.
export class Journal {
	constructor(file) {
		this.db = new DatabaseSync(file);
		this.db.exec(`PRAGMA busy_timeout=4000;
   CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY, v TEXT NOT NULL);
   CREATE TABLE IF NOT EXISTS inbox(id TEXT UNIQUE NOT NULL, batch TEXT NOT NULL, item TEXT NOT NULL,
       sent INTEGER NOT NULL DEFAULT 0, decision TEXT, handled INTEGER NOT NULL DEFAULT 0);
   CREATE INDEX IF NOT EXISTS todo ON inbox(sent,handled);
   CREATE TABLE IF NOT EXISTS jobs(issue INTEGER PRIMARY KEY, value TEXT NOT NULL);
   CREATE TABLE IF NOT EXISTS history(at INTEGER, issue INTEGER, phase TEXT, value TEXT);
   CREATE INDEX IF NOT EXISTS pending_decision ON inbox(decision) WHERE decision IS NULL;
   CREATE INDEX IF NOT EXISTS job_history ON history(issue);`);
		// 旧库沿用首次升级时的本机授权。暂停和恢复不会改变账本归属。
		const config = join(dirname(file), "config.json");
		if (basename(file) === "events.sqlite" && existsSync(config)) {
			try {
				const { owner, botId, projectId, repository } = JSON.parse(
					readFileSync(config, "utf8"),
				);
				assert(
					repository === repoName &&
						[owner, botId, projectId].every((v) => typeof v === "string" && v),
				);
				const binding = { owner, botId, projectId, repository };
				this.tx(() => {
					const original = this.read("channelBinding");
					if (!original) this.set("channelBinding", binding);
					else assert.deepEqual(original, binding, "渠道归属已变化");
				});
			} catch {
				this.close();
				throw Error("不能确认渠道归属");
			}
		}
	}
	tx(fn) {
		if (this.db.isTransaction) return fn();
		this.db.exec("BEGIN IMMEDIATE");
		try {
			const r = fn();
			this.db.exec("COMMIT");
			return r;
		} catch (e) {
			this.db.exec("ROLLBACK");
			throw e;
		}
	}
	read(key) {
		return parse(this.db.prepare("SELECT v FROM meta WHERE k=?").get(key)?.v);
	}
	set(key, value) {
		this.db
			.prepare("INSERT OR REPLACE INTO meta VALUES(?,?)")
			.run(key, JSON.stringify(value));
	}
	store(events, cursor) {
		return this.tx(() => {
			const batch = randomUUID();
			for (const event of events) {
				assert(event.id && event.kind);
				// 此账本的决定会驱动 GitHub 操作，不能混入其他来源。旧事件没有渠道字段。
				if (event.channel !== undefined || event.source !== undefined)
					assert(
						event.channel === "github" && event.source === repoName,
						"渠道来源不符",
					);
				this.db
					.prepare("INSERT OR IGNORE INTO inbox(id,batch,item) VALUES(?,?,?)")
					.run(event.id, batch, JSON.stringify(event));
			}
			if (cursor !== undefined) {
				this.set("cursor", cursor);
				this.set("lastPoll", Date.now());
				this.set("failures", 0);
			}
			return batch;
		});
	}
	pending() {
		return this.db
			.prepare(
				"SELECT DISTINCT batch FROM inbox WHERE sent=0 ORDER BY rowid LIMIT 8",
			)
			.all()
			.map((x) => x.batch);
	}
	sent(batch) {
		this.db.prepare("UPDATE inbox SET sent=1 WHERE batch=?").run(batch);
	}
	inbox(batch) {
		return this.db
			.prepare(
				"SELECT rowid AS key,item,decision FROM inbox WHERE batch=? ORDER BY rowid",
			)
			.all(batch)
			.map((r) => ({
				key: r.key,
				event: parse(r.item),
				decision: parse(r.decision),
			}));
	}
	decide(batch, key, decision) {
		return this.tx(() => {
			const row = this.db
				.prepare(
					"SELECT item,decision FROM inbox WHERE sent=1 AND batch=? AND rowid=?",
				)
				.get(batch, key);
			assert(row, "未知事件");
			const e = parse(row.item);
			const encoded = JSON.stringify(decision);
			if (row.decision) {
				assert.equal(row.decision, encoded, "已处理");
				return;
			}
			const { action, note, paths } = decision;
			assert(
				typeof note === "string" &&
					note.trim() &&
					note.length <= 4000 &&
					!/[\p{Cc}]/u.test(note.replace(/[\n\r]/g, "")),
			);
			assert(
				[
					"dismiss",
					"hold",
					"assign",
					"file",
					"approve",
					"revise",
					"resume",
				].includes(action),
			);
			if (e.kind === "candidate")
				assert(["approve", "hold", "revise"].includes(action));
			if (e.kind === "blocked")
				assert(["resume", "hold", "revise"].includes(action));
			if (action === "assign") {
				assert(e.kind === "issue" && e.number > 0 && e.data.state === "open");
				assert(
					Array.isArray(paths) &&
						paths.length >= 1 &&
						paths.length <= 12 &&
						paths.every(ordinary),
					"超出普通任务范围",
				);
			}
			if (action === "file")
				assert(e.kind === "commit" && /^[a-f0-9]{40}$/.test(e.sha));
			if (action === "approve")
				assert(
					e.kind === "candidate" &&
						e.sha === decision.head &&
						e.data.round === decision.round,
				);
			if (action === "revise" && e.kind === "blocked")
				assert(e.data.task && !e.data.merge && e.data.round < 3);
			if (action === "revise" || action === "resume")
				assert(
					e.number > 0 &&
						e.data.round === decision.round &&
						decision.round >= 1 &&
						["candidate", "blocked"].includes(e.kind),
				);
			this.db
				.prepare("UPDATE inbox SET decision=?,handled=? WHERE rowid=?")
				.run(
					encoded,
					Number(
						action === "dismiss" ||
							(action === "hold" && !["candidate", "blocked"].includes(e.kind)),
					),
					key,
				);
		});
	}
	commands() {
		return this.db
			.prepare(
				"SELECT rowid AS key,item,decision FROM inbox WHERE decision IS NOT NULL AND handled=0 ORDER BY rowid",
			)
			.all()
			.map((r) => ({
				key: r.key,
				event: parse(r.item),
				decision: parse(r.decision),
			}));
	}
	handled(key) {
		this.db.prepare("UPDATE inbox SET handled=1 WHERE rowid=?").run(key);
	}
	jobs() {
		return this.db
			.prepare("SELECT value FROM jobs ORDER BY issue")
			.all()
			.map((r) => parse(r.value));
	}
	job(issue) {
		return parse(
			this.db.prepare("SELECT value FROM jobs WHERE issue=?").get(issue)?.value,
		);
	}
	save(job) {
		const value = JSON.stringify(job);
		this.tx(() => {
			this.db
				.prepare("INSERT OR REPLACE INTO jobs VALUES(?,?)")
				.run(job.issue, value);
			this.db
				.prepare("INSERT INTO history VALUES(?,?,?,?)")
				.run(Date.now(), job.issue, job.phase, value);
		});
		return job;
	}
	status() {
		return {
			lastPoll: this.read("lastPoll"),
			heartbeat: this.read("heartbeat"),
			failures: this.read("failures"),
			error: this.read("error"),
			open: Object.keys(this.read("cursor")?.open ?? {}),
			pending: this.db
				.prepare(
					"SELECT count(*) AS count,sent FROM inbox WHERE decision IS NULL GROUP BY batch ORDER BY rowid DESC LIMIT 40",
				)
				.all(),
			jobs: this.jobs().map(
				({
					issue,
					task,
					worker,
					round,
					phase,
					head,
					pr,
					merge,
					version,
					reason,
				}) => ({
					issue,
					task,
					worker,
					round,
					phase,
					head,
					pr,
					merge,
					version,
					reason,
				}),
			),
		};
	}
	close() {
		this.db.close();
	}
}

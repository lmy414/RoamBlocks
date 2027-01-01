import { createHash, randomUUID } from "node:crypto";
import { existsSync, lstatSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { check, Fault } from "./schema.mjs";

export const digest = (value) => createHash("sha256").update(value).digest("hex");
export const encode = (value) => JSON.stringify(value);
export function fingerprint(value) {
	return digest(
		JSON.stringify(value, (_, v) =>
			v && typeof v === "object" && !Array.isArray(v)
				? Object.fromEntries(
						Object.keys(v)
							.sort()
							.map((k) => [k, v[k]]),
					)
				: v,
		),
	);
}

export class Store {
	constructor(file, clock = Date.now) {
		this.now = clock;
		const existing = existsSync(file);
		if (existing) check(lstatSync(file).isFile(), "数据文件无效");
		this.db = new DatabaseSync(file);
		try {
			this.db.exec("PRAGMA locking_mode=EXCLUSIVE; PRAGMA busy_timeout=500; PRAGMA synchronous=FULL");
			this.transaction(() => {
				this.db.exec(`CREATE TABLE IF NOT EXISTS task_file_grants (
					task TEXT PRIMARY KEY, paths TEXT NOT NULL, root TEXT NOT NULL
				)`);
				if (existing) {
					check(
						this.db.prepare("PRAGMA application_id").get().application_id === 0x4d494f31 &&
							this.db.prepare("PRAGMA user_version").get().user_version === 1,
						"Mio 数据库版本不匹配",
					);
					check(this.db.prepare("PRAGMA quick_check").get().quick_check === "ok", "Mio 数据库损坏");
					this.get("session", "main", null);
				} else {
					this.db.exec(`
    PRAGMA application_id=0x4d494f31;
    PRAGMA user_version=1;
    CREATE TABLE records(seq INTEGER PRIMARY KEY, kind TEXT NOT NULL,id TEXT NOT NULL, scope TEXT NOT NULL, data TEXT NOT NULL, UNIQUE(kind,id));
    CREATE INDEX records_page ON records(kind,scope,seq);
    CREATE TABLE events(seq INTEGER PRIMARY KEY, scope TEXT NOT NULL, type TEXT NOT NULL, at INTEGER NOT NULL, data TEXT NOT NULL);
    CREATE TABLE requests(id TEXT PRIMARY KEY, fingerprint TEXT NOT NULL, scope TEXT NOT NULL, grantVersion INTEGER NOT NULL, result TEXT);
    CREATE TABLE attachments(id TEXT PRIMARY KEY, bytes BLOB NOT NULL);
    `);
					this.add(
						"session",
						null,
						{ title: "Mio", role: "private", nativeSessionId: null, taskId: null, archived: false },
						"main",
					);
				}
				this.db.exec(`CREATE INDEX IF NOT EXISTS records_chat_page
					ON records (scope, json_extract(data, '$.sessionId'), seq) WHERE kind='message'`);
			});
		} catch (e) {
			this.db.close();
			throw e;
		}
	}
	transaction(work) {
		this.db.exec("BEGIN IMMEDIATE");
		try {
			const result = work();
			if (result instanceof Promise) throw Error("异步事务");
			this.db.exec("COMMIT");
			return result;
		} catch (e) {
			if (this.db.isTransaction) this.db.exec("ROLLBACK");
			throw e;
		}
	}
	bindTaskFiles(id, paths, root) {
		this.db.prepare("INSERT INTO task_file_grants VALUES(?,?,?)").run(id, encode(paths), root);
	}
	taskFileGrant(id) {
		return this.db.prepare("SELECT paths,root FROM task_file_grants WHERE task=?").get(id);
	}
	decode(kind, data) {
		const item = JSON.parse(data);
		if (kind === "task") {
			const binding = this.taskFileGrant(item.id);
			if (binding) item.paths = JSON.parse(binding.paths);
		}
		return item;
	}

	get(kind, id, scope) {
		const row = this.db.prepare("SELECT scope,data FROM records WHERE kind=? AND id=?").get(kind, id);
		check(row && (scope === undefined || row.scope === (scope ?? "")), "未找到对应记录", "NOT_FOUND");
		return this.decode(kind, row.data);
	}
	has(kind, id) {
		return !!this.db.prepare("SELECT 1 FROM records WHERE kind=? AND id=?").get(kind, id);
	}
	add(kind, projectId, fields, id = randomUUID()) {
		const item = { ...fields, id, projectId, revision: 1, createdAt: this.now(), updatedAt: this.now() };
		check(!this.has(kind, id), "记录已存在", "CONFLICT");
		this.db
			.prepare("INSERT INTO records(kind,id,scope,data) VALUES(?,?,?,?)")
			.run(kind, id, projectId ?? "", encode(item));
		this.emit(projectId, `${kind}.created`, { id, revision: 1 });
		return item;
	}
	update(kind, item, fields, revision = item.revision) {
		const current = this.get(kind, item.id, item.projectId);
		check(current.revision === revision, "记录已变更，请重新读取", "CONFLICT");
		const next = { ...current, ...fields, revision: revision + 1, updatedAt: this.now() };
		let data = next;
		if (kind === "task" && this.taskFileGrant(item.id)) {
			// Keep the file grant out of the base record even on later revisions.
			data = { ...next };
			delete data.paths;
		}
		this.db.prepare("UPDATE records SET data=? WHERE kind=? AND id=?").run(encode(data), kind, item.id);
		this.emit(item.projectId, `${kind}.changed`, { id: item.id, revision: next.revision });
		return next;
	}
	rows(kind, scope, filter = () => true, after = 0) {
		const sql =
			"SELECT seq,data FROM records WHERE kind=? AND seq>?" +
			(scope === undefined ? "" : " AND scope=?") +
			" ORDER BY seq";
		const args = scope === undefined ? [kind, after] : [kind, after, scope ?? ""];
		const rows = this.db.prepare(sql).iterate(...args);
		return (function* (store) {
			for (const row of rows) {
				const item = store.decode(kind, row.data);
				if (filter(item)) yield { seq: row.seq, item };
			}
		})(this);
	}
	all(kind, scope, filter) {
		return Array.from(this.rows(kind, scope, filter), (r) => r.item);
	}
	page(kind, scope, params, filter) {
		const items = [];
		let last = null;
		for (const row of this.rows(kind, scope, filter, params.after)) {
			if (items.length === (params.limit ?? 50)) return { items, next: last };
			items.push(row.item);
			last = row.seq;
		}
		return { items, next: null };
	}
	recentMessages(scope, sessionId, limit, after, anchorId) {
		const clauses = `kind='message' AND scope=? AND json_extract(data, '$.sessionId')=?
			AND json_extract(data, '$.hidden') IS NOT 1`;
		const params = [scope ?? "", sessionId];
		let range = "";
		if (anchorId) {
			const anchor = this.db
				.prepare(`SELECT seq FROM records WHERE ${clauses} AND id=?`)
				.get(...params, anchorId);
			check(anchor, "消息不可见", "NOT_FOUND");
			range = " AND seq<=?";
			params.push(anchor.seq);
		} else if (after !== undefined) {
			range = " AND seq<?";
			params.push(after);
		}
		const rows = this.db
			.prepare(`SELECT seq,data FROM records WHERE ${clauses}${range} ORDER BY seq DESC LIMIT ?`)
			.all(...params, limit + 1);
		return {
			items: rows.slice(0, limit).map((r) => JSON.parse(r.data)),
			next: rows.length > limit ? rows[limit - 1].seq : null,
		};
	}

	emit(scope, type, data) {
		this.db
			.prepare("INSERT INTO events(scope,type,at,data) VALUES(?,?,?,?)")
			.run(scope ?? "", type, this.now(), encode(data));
	}
	events(after, limit) {
		const rows = this.db.prepare("SELECT * FROM events WHERE seq>? ORDER BY seq LIMIT ?").all(after, limit);
		return rows.map((e) => ({
			seq: e.seq,
			projectId: e.scope || null,
			type: e.type,
			at: e.at,
			data: JSON.parse(e.data),
		}));
	}
	cursor() {
		return this.db.prepare("SELECT coalesce(max(seq),0) AS seq FROM events").get().seq;
	}
	claim(key, request, grantVersion) {
		const hash = fingerprint(request);
		const row = this.db.prepare("SELECT * FROM requests WHERE id=?").get(key);
		if (row) {
			check(
				row.fingerprint === hash && row.grantVersion === grantVersion,
				"请求编号冲突或授权已变更",
				"CONFLICT",
			);
			check(row.result !== null, "操作结果待核实，请先读取现场", "CONFLICT");
			return JSON.parse(row.result);
		}
		this.db
			.prepare("INSERT INTO requests VALUES(?,?,?,?,NULL)")
			.run(key, hash, request.projectId ?? "", grantVersion);
	}
	complete(key, result) {
		this.db.prepare("UPDATE requests SET result=? WHERE id=?").run(encode(result), key);
	}
	close() {
		this.db.close();
	}
}

export function unavailable(message) {
	throw new Fault("UNAVAILABLE", message);
}

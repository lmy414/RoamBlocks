import { createHash, randomUUID } from "node:crypto";
import type { DatabaseSync } from "node:sqlite";

export type Space = {
	id: string;
	name: string;
	context: string;
	sessions: string[];
	revision: number;
	createdAt: number;
	updatedAt: number;
};

const kinds = ["constraint", "correction", "open_question", "context_gap"] as const;
type LedgerInput = {
	space?: string;
	kind: (typeof kinds)[number];
	text: string;
	expiresAt?: number;
	supersedes?: string;
	requestId: string;
};

export type LedgerRow = Omit<LedgerInput, "requestId"> & {
	id: string;
	status: "active" | "superseded" | "done";
	note?: string;
	closedAt?: number;
	createdAt: number;
	updatedAt: number;
};

const schema = `
 CREATE TABLE IF NOT EXISTS rb_state_version (
   version INTEGER PRIMARY KEY CHECK (version = 1)
 );
 CREATE TABLE IF NOT EXISTS rb_spaces (
   id TEXT PRIMARY KEY, name TEXT NOT NULL, context TEXT NOT NULL,
   revision INTEGER NOT NULL, createdAt INTEGER NOT NULL, updatedAt INTEGER NOT NULL,
   requestId TEXT NOT NULL UNIQUE, fingerprint TEXT NOT NULL
 );
 CREATE TABLE IF NOT EXISTS rb_space_sessions (
   session TEXT PRIMARY KEY, space TEXT NOT NULL REFERENCES rb_spaces(id)
 );
 CREATE INDEX IF NOT EXISTS rb_sessions_space ON rb_space_sessions(space);
 CREATE TABLE IF NOT EXISTS rb_ledger (
   id TEXT PRIMARY KEY, space TEXT REFERENCES rb_spaces(id), kind TEXT NOT NULL,
   text TEXT NOT NULL, expiresAt INTEGER, supersedes TEXT UNIQUE REFERENCES rb_ledger(id),
   status TEXT NOT NULL CHECK (status IN ('active','superseded','done')),
   note TEXT, closedAt INTEGER, createdAt INTEGER NOT NULL, updatedAt INTEGER NOT NULL,
   requestId TEXT NOT NULL UNIQUE, fingerprint TEXT NOT NULL
 );
 CREATE INDEX IF NOT EXISTS rb_ledger_scope ON rb_ledger(space,status,createdAt);
`;

class StateError extends Error {}

function field(value: string, limit = 4000, allowEmpty = false): string {
	if (
		typeof value !== "string" ||
		value.length > limit ||
		!value.isWellFormed() ||
		value.includes("\0") ||
		(!allowEmpty && !value.trim())
	) {
		throw new StateError("字段为空、格式无效或超出长度限制");
	}
	return value;
}

function identifier(value: string): string {
	if (/\s/u.test(field(value, 256))) throw new StateError("标识符不能包含空白");
	return value;
}

function fingerprint(values: unknown[]): string {
	return createHash("sha256").update(JSON.stringify(values)).digest("hex");
}

function replay(row: unknown, hash: string): string | undefined {
	if (!row) return;
	const previous = row as { id: string; fingerprint: string };
	if (previous.fingerprint !== hash) throw new StateError("请求标识已用于其他内容");
	return previous.id;
}

const ledgerFields = "id, space, kind, text, expiresAt, supersedes, status, note, closedAt, createdAt, updatedAt";
function ledgerRow(row: unknown): LedgerRow {
	const result = Object.fromEntries(Object.entries(row as object).filter(([, value]) => value !== null));
	return result as LedgerRow;
}

export class Workspaces {
	private readonly db: DatabaseSync;

	constructor(db: DatabaseSync) {
		this.db = db;
		this.write(() => {
			db.exec(schema);
			const versions = db.prepare("SELECT version FROM rb_state_version").all();
			if (versions.length === 0) db.exec("INSERT INTO rb_state_version VALUES (1)");
			else if (versions.length !== 1 || versions[0].version !== 1) throw new StateError("空间数据库版本不支持");
		});
	}

	private write<T>(operation: () => T): T {
		try {
			this.db.exec("BEGIN IMMEDIATE");
			try {
				const result = operation();
				this.db.exec("COMMIT");
				return result;
			} catch (error) {
				if (this.db.isTransaction) this.db.exec("ROLLBACK");
				throw error;
			}
		} catch (error) {
			if (error instanceof StateError) throw error;
			throw new StateError("空间数据库写入失败");
		}
	}

	spaceCreate(input: { name: string; context?: string; requestId: string }): Space {
		const name = field(input.name, 160).trim();
		const context = input.context === undefined ? "" : field(input.context, 16000, true);
		const requestId = identifier(input.requestId);
		const hash = fingerprint([name, context]);
		return this.write(() => {
			const existing = replay(
				this.db.prepare("SELECT id,fingerprint FROM rb_spaces WHERE requestId=?").get(requestId),
				hash,
			);
			if (existing) return this.spaceGet(existing);
			const id = randomUUID();
			const now = Date.now();
			this.db
				.prepare("INSERT INTO rb_spaces VALUES (?,?,?,1,?,?,?,?)")
				.run(id, name, context, now, now, requestId, hash);
			return this.spaceGet(id);
		});
	}

	private spaces(id: string | null): Space[] {
		try {
			const rows = this.db
				.prepare(`
       SELECT id, name, context, revision, createdAt, updatedAt,
       (SELECT json_group_array(session) FROM
         (SELECT session FROM rb_space_sessions WHERE space = rb_spaces.id ORDER BY session)
       ) AS sessions
       FROM rb_spaces WHERE ? IS NULL OR id = ? ORDER BY createdAt DESC, rowid DESC
     `)
				.all(id, id);
			return rows.map((row) => ({ ...row, sessions: JSON.parse(row.sessions as string) }) as Space);
		} catch {
			throw new StateError("空间数据库读取失败");
		}
	}

	spaceList(): Space[] {
		return this.spaces(null);
	}

	spaceGet(id: string): Space {
		const space = this.spaces(identifier(id))[0];
		if (!space) throw new StateError("空间不存在");
		return space;
	}

	private save(space: Space, name: string, context: string): Space {
		this.db
			.prepare("UPDATE rb_spaces SET name=?,context=?,revision=revision+1,updatedAt=? WHERE id=?")
			.run(name, context, Date.now(), space.id);
		return this.spaceGet(space.id);
	}

	spaceUpdate(input: { id: string; name?: string; context?: string; revision?: number }): Space {
		return this.write(() => {
			const space = this.spaceGet(input.id);
			if (input.revision !== undefined && input.revision !== space.revision) {
				throw new StateError("空间版本冲突，请重新读取");
			}
			const name = input.name === undefined ? space.name : field(input.name, 160).trim();
			const context = input.context === undefined ? space.context : field(input.context, 16000, true);
			if (space.name === name && space.context === context) return space;
			return this.save(space, name, context);
		});
	}

	link(input: { id: string; session: string; remove?: boolean }): Space {
		const session = identifier(input.session);
		if (input.remove !== undefined && typeof input.remove !== "boolean") throw new StateError("关联操作无效");
		return this.write(() => {
			const space = this.spaceGet(input.id);
			if (input.remove) {
				const result = this.db
					.prepare("DELETE FROM rb_space_sessions WHERE space=? AND session=?")
					.run(space.id, session);
				if (!result.changes) return space;
			} else {
				if (space.sessions.includes(session)) return space;
				if (this.db.prepare("SELECT 1 FROM rb_space_sessions WHERE session=?").get(session)) {
					throw new StateError("会话已关联其他空间，请先解除关联");
				}
				this.db.prepare("INSERT INTO rb_space_sessions (session,space) VALUES (?,?)").run(session, space.id);
			}
			return this.save(space, space.name, space.context);
		});
	}

	private entry(id: string, now: number): LedgerRow {
		const row = this.db.prepare(`SELECT ${ledgerFields} FROM rb_ledger WHERE id=?`).get(id);
		if (!row) throw new StateError("账本条目不存在");
		const entry = ledgerRow(row);
		if (entry.status === "active" && entry.expiresAt !== undefined && entry.expiresAt <= now) {
			return { ...entry, status: "done", closedAt: entry.expiresAt, updatedAt: entry.expiresAt };
		}
		return entry;
	}

	ledgerAdd(input: LedgerInput): LedgerRow {
		const { kind, expiresAt } = input;
		if (!kinds.includes(kind)) throw new StateError("账本类型无效");
		if (expiresAt !== undefined && !Number.isSafeInteger(expiresAt)) {
			throw new StateError("过期时间必须是毫秒时间戳");
		}
		const text = field(input.text).trim();
		const space = input.space === undefined ? undefined : identifier(input.space);
		const supersedes = input.supersedes === undefined ? undefined : identifier(input.supersedes);
		const requestId = identifier(input.requestId);
		const hash = fingerprint([space, kind, text, expiresAt, supersedes]);
		return this.write(() => {
			const now = Date.now();
			const existing = replay(
				this.db.prepare("SELECT id,fingerprint FROM rb_ledger WHERE requestId=?").get(requestId),
				hash,
			);
			if (existing) return this.entry(existing, now);
			if (expiresAt !== undefined && expiresAt <= now) {
				throw new StateError("过期时间必须是未来的毫秒时间戳");
			}
			if (space) this.spaceGet(space);
			if (supersedes) {
				const old = this.entry(supersedes, now);
				if (old.status !== "active" || old.kind !== kind || old.space !== space) {
					throw new StateError("只能替代同类同范围的有效条目");
				}
				this.db
					.prepare("UPDATE rb_ledger SET status='superseded',closedAt=?,updatedAt=? WHERE id=?")
					.run(now, now, old.id);
			}
			const id = randomUUID();
			this.db
				.prepare(`
       INSERT INTO rb_ledger (id,space,kind,text,expiresAt,supersedes,status,createdAt,updatedAt,requestId,fingerprint)
       VALUES (?,?,?,?,?,?,'active',?,?,?,?)
     `)
				.run(id, space ?? null, kind, text, expiresAt ?? null, supersedes ?? null, now, now, requestId, hash);
			return this.entry(id, now);
		});
	}

	ledgerList(space?: string): LedgerRow[] {
		if (space !== undefined) this.spaceGet(space);
		try {
			return this.db
				.prepare(`
       SELECT ${ledgerFields} FROM rb_ledger
       WHERE (space IS NULL OR space=?) AND status='active' AND (expiresAt IS NULL OR expiresAt>?)
       ORDER BY createdAt DESC, rowid DESC
     `)
				.all(space ?? null, Date.now())
				.map(ledgerRow);
		} catch {
			throw new StateError("账本读取失败");
		}
	}

	ledgerClose(input: { id: string; note: string }): LedgerRow {
		const id = identifier(input.id);
		const note = field(input.note).trim();
		return this.write(() => {
			const now = Date.now();
			const entry = this.entry(id, now);
			if (entry.status === "done" && entry.note === note) return entry;
			if (entry.status !== "active") throw new StateError("账本条目已失效");
			this.db
				.prepare("UPDATE rb_ledger SET status='done',note=?,closedAt=?,updatedAt=? WHERE id=?")
				.run(note, now, now, id);
			return this.entry(id, now);
		});
	}

	// 仅供总管查看。保留最新的约束和纠正，优先省略待答问题和上下文缺口。
	brief(space?: string): string {
		const selected = space === undefined ? undefined : this.spaceGet(space);
		const context = selected?.context ?? "";
		const excerpt = context.length > 4000 ? `${context.slice(0, 4000).toWellFormed()}…` : context;
		let output = selected ? `## ${selected.name}\n\n${excerpt}\n\n` : "";
		output += "## 近期约定\n";
		const priority = { constraint: 0, correction: 0, context_gap: 1, open_question: 2 };
		const rows = this.ledgerList(space).sort((a, b) => priority[a.kind] - priority[b.kind]);
		let omitted = 0;
		for (const row of rows) {
			const line = `- ${row.kind}（${row.space ? "本空间" : "全局"}）${row.text}\n`;
			if (output.length + line.length <= 7960) output += line;
			else omitted++;
		}
		return omitted ? `${output}\n另有 ${omitted} 条未展示。\n` : output;
	}
}

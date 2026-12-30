import { randomUUID } from "node:crypto";
import { isAbsolute } from "node:path";
import type { DatabaseSync } from "node:sqlite";

// Admission and round settlement adapted from MiniMax Code 83d6ef8, service/assignment.
export type Role = "worker" | "verifier" | "explore" | "mavis";
type ReportStatus = "reported" | "failed" | "stopped" | "waiting_approval" | "waiting_answer";
type Status =
	| ReportStatus
	| "queued"
	| "dispatching"
	| "running"
	| "approved"
	| "denied"
	| "rejected"
	| "completed"
	| "cancelled"
	| "uncertain";
type Create = {
	space: string;
	title: string;
	content: string;
	userWords: string;
	doneWhen: string[];
	role?: Role;
	target?: string;
	worktree?: boolean;
	repo?: string;
	model?: { provider: string; model: string; thinking: string };
	reviewOf?: string;
	requestId: string;
};
export type Assignment = Omit<Create, "requestId" | "role"> & {
	id: string;
	role: Role;
	status: Status;
	round: number;
	workerName: string;
	conversation?: string;
	report?: string;
	reviewRound?: number;
	createdAt: number;
	updatedAt: number;
};
type Report = { id: string; round: number; source: string; status: ReportStatus; text: string; eventId: string };
type Event = { seq: number; round: number; status: Status; createdAt: number; data: Record<string, unknown> };

function check(condition: unknown): asserts condition {
	if (!condition) throw new Error("Invalid assignment input or state");
}

function required(value: string) {
	check(typeof value === "string" && value.trim().length > 0 && !value.includes("\0") && value.isWellFormed());
	return value;
}

function waiting(status: Status) {
	return status === "waiting_approval" || status === "waiting_answer";
}

export class Queue {
	private readonly db: DatabaseSync;
	private readonly limit: number;

	constructor(db: DatabaseSync, limit = 20) {
		check(Number.isInteger(limit) && limit >= 1 && limit <= 20);
		this.db = db;
		this.limit = limit;
		this.write(() => {
			db.exec(`
            CREATE TABLE IF NOT EXISTS bunny_queue_version (version INTEGER PRIMARY KEY);
            INSERT INTO bunny_queue_version SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM bunny_queue_version);
            CREATE TABLE IF NOT EXISTS bunny_assignments (
               id TEXT PRIMARY KEY, space TEXT NOT NULL, status TEXT NOT NULL,
               queued_seq INTEGER NOT NULL, body TEXT NOT NULL
            );
            CREATE INDEX IF NOT EXISTS bunny_queue_order ON bunny_assignments(status, queued_seq);
            CREATE TABLE IF NOT EXISTS bunny_assignment_events (
               seq INTEGER PRIMARY KEY, id TEXT NOT NULL, round INTEGER NOT NULL,
               status TEXT NOT NULL, created_at INTEGER NOT NULL, data TEXT NOT NULL,
               request_id TEXT UNIQUE, event_id TEXT UNIQUE
            );
            CREATE INDEX IF NOT EXISTS bunny_assignment_history ON bunny_assignment_events(id, seq);
         `);
			const versions = db.prepare("SELECT version FROM bunny_queue_version").all();
			check(versions.length === 1 && (versions[0].version === 1 || versions[0].version === 2));
			if (versions[0].version === 1) {
				db.exec(`
					ALTER TABLE bunny_assignments ADD COLUMN last_seq INTEGER;
					UPDATE bunny_assignments SET last_seq = (
						SELECT max(seq) FROM bunny_assignment_events WHERE id = bunny_assignments.id
					);
					CREATE INDEX bunny_pending_order ON bunny_assignments(last_seq DESC, status)
						WHERE status NOT IN ('completed', 'cancelled');
					CREATE INDEX bunny_dispatch_history ON bunny_assignment_events(id, round, seq DESC)
						WHERE status = 'dispatching';
					CREATE TABLE bunny_queue_cursors (conversation TEXT PRIMARY KEY, last_id INTEGER NOT NULL);
					UPDATE bunny_queue_version SET version = 2;
				`);
			}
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
				this.db.exec("ROLLBACK");
				throw error;
			}
		} catch {
			throw new Error("Assignment operation refused or storage unavailable");
		}
	}

	private record(task: Assignment, data: Record<string, unknown> = {}, requestId?: string, eventId?: string) {
		task.updatedAt = Date.now();
		const event = this.db
			.prepare(`INSERT INTO bunny_assignment_events
         (id, round, status, created_at, data, request_id, event_id) VALUES (?, ?, ?, ?, ?, ?, ?)`)
			.run(
				task.id,
				task.round,
				task.status,
				task.updatedAt,
				JSON.stringify(data),
				requestId ?? null,
				eventId ?? null,
			);
		// A follow-up takes a new FIFO position, including when the clock has not advanced.
		this.db
			.prepare(`INSERT INTO bunny_assignments (id, space, status, queued_seq, body, last_seq) VALUES (?, ?, ?, ?4, ?5, ?4)
         ON CONFLICT(id) DO UPDATE SET status = excluded.status, body = excluded.body, last_seq = excluded.last_seq,
         queued_seq = CASE WHEN excluded.status = 'queued' THEN excluded.queued_seq ELSE queued_seq END`)
			.run(task.id, task.space, task.status, event.lastInsertRowid, JSON.stringify(task));
		return task;
	}

	private retry(key: string, data: Record<string, unknown>, report = false) {
		const query = report
			? "SELECT id, round, data FROM bunny_assignment_events WHERE event_id = ?"
			: "SELECT id, round, data FROM bunny_assignment_events WHERE request_id = ?";
		const prior = this.db.prepare(query).get(required(key));
		if (!prior) return;
		const stored = JSON.parse(prior.data as string);
		delete stored.reviewRound;
		check(JSON.stringify(stored) === JSON.stringify(data));
		const task = this.get(prior.id as string);
		if (report) check(task.round === prior.round && task.status !== "cancelled");
		return task;
	}

	list(space?: string): Assignment[] {
		const rows =
			space === undefined
				? this.db.prepare("SELECT body FROM bunny_assignments ORDER BY queued_seq").all()
				: this.db
						.prepare("SELECT body FROM bunny_assignments WHERE space = ? ORDER BY queued_seq")
						.all(required(space));
		return rows.map((row) => JSON.parse(row.body as string));
	}

	awaitingReports(): { task: Assignment; since: number }[] {
		return this.reportCandidates(false);
	}

	uncertainReports(): { task: Assignment; since: number }[] {
		return this.reportCandidates(true);
	}

	private reportCandidates(uncertain: boolean): { task: Assignment; since: number }[] {
		const filter = uncertain
			? "a.status = 'uncertain' AND coalesce(json_extract(a.body, '$.target'), json_extract(a.body, '$.conversation')) IS NOT NULL"
			: "a.status IN ('running','waiting_approval','waiting_answer')";
		const rows = this.db
			.prepare(`SELECT a.body, (
			SELECT created_at FROM bunny_assignment_events
			WHERE id = a.id AND round = json_extract(a.body, '$.round') AND status = 'dispatching'
			ORDER BY seq DESC LIMIT 1
		) AS since FROM bunny_assignments a
		WHERE ${filter}`)
			.all();
		return rows.map((row) => {
			check(Number.isSafeInteger(row.since));
			return { task: JSON.parse(row.body as string), since: row.since as number };
		});
	}

	deliveryPending(): boolean {
		return !!this.db
			.prepare("SELECT 1 FROM bunny_assignments WHERE status IN ('dispatching','uncertain') LIMIT 1")
			.get();
	}

	cursor(conversation: string): number | undefined {
		const row = this.db
			.prepare("SELECT last_id FROM bunny_queue_cursors WHERE conversation = ?")
			.get(required(conversation));
		return row?.last_id as number | undefined;
	}

	advance(conversation: string, lastEntryId: number): void {
		check(Number.isSafeInteger(lastEntryId) && lastEntryId >= 0);
		this.write(() => {
			this.db
				.prepare(`INSERT INTO bunny_queue_cursors (conversation, last_id) VALUES (?, ?)
				ON CONFLICT(conversation) DO UPDATE SET last_id = excluded.last_id WHERE excluded.last_id > last_id`)
				.run(required(conversation), lastEntryId);
		});
	}

	pendingSummary(): {
		pending: number;
		queued: number;
		recent: { id: string; round: number; status: string; title: string }[];
	} {
		// Read the counts and the latest changes from one SQLite snapshot.
		const rows = this.db
			.prepare(`WITH counts AS (
			SELECT count(*) AS pending, count(*) FILTER (WHERE status = 'queued') AS queued
			FROM bunny_assignments WHERE status NOT IN ('completed', 'cancelled')
		), recent AS (
			SELECT id, status, last_seq, json_extract(body, '$.round') AS round,
				substr(json_extract(body, '$.title'), 1, 80) AS title FROM bunny_assignments
			WHERE status NOT IN ('completed', 'cancelled') ORDER BY last_seq DESC LIMIT 8
		)
		SELECT * FROM counts LEFT JOIN recent ON 1 ORDER BY last_seq DESC`)
			.all();
		return {
			pending: Number(rows[0].pending),
			queued: Number(rows[0].queued),
			recent: rows
				.filter((row) => row.id !== null)
				.map((row) => ({
					id: row.id as string,
					round: row.round as number,
					status: row.status as string,
					title: row.title as string,
				})),
		};
	}

	get(id: string): Assignment {
		const row = this.db.prepare("SELECT body FROM bunny_assignments WHERE id = ?").get(required(id));
		check(row);
		return JSON.parse(row.body as string);
	}

	events(id: string): Event[] {
		this.get(id);
		return this.db
			.prepare(`SELECT seq, round, status, created_at, data FROM bunny_assignment_events
         WHERE id = ? ORDER BY seq`)
			.all(id)
			.map((row) => ({
				seq: row.seq as number,
				round: row.round as number,
				status: row.status as Status,
				createdAt: row.created_at as number,
				data: JSON.parse(row.data as string),
			}));
	}

	private current(id: string, round: number, ...allowed: Status[]) {
		const task = this.get(id);
		check(task.round === round && allowed.includes(task.status));
		return task;
	}

	// A live verifier must be able to finish before its subject changes round or closes.
	private checkReviewers(task: Assignment) {
		if (task.status !== "reported") return;
		const active = this.db
			.prepare(`SELECT 1 FROM bunny_assignments
			WHERE status IN ('dispatching', 'running', 'uncertain', 'waiting_approval', 'waiting_answer', 'approved')
			AND json_extract(body, '$.reviewOf') = ? AND json_extract(body, '$.reviewRound') = ? LIMIT 1`)
			.get(task.id, task.round);
		check(!active);
	}

	private reviewCurrent(task: Assignment, settling = false) {
		if (!task.reviewOf) return true;
		const subject = this.get(task.reviewOf);
		if (subject.round !== task.reviewRound) return false;
		// A finished verifier may be settled independently after its subject closes.
		return (
			subject.status === "reported" || (settling && ["completed", "cancelled", "rejected"].includes(subject.status))
		);
	}

	create(input: Create): Assignment {
		return this.write(() => {
			const { space, title, content, userWords, doneWhen, target, model, reviewOf, requestId } = input;
			const role = input.role === undefined ? (reviewOf ? "verifier" : "worker") : input.role;
			check(["worker", "verifier", "explore", "mavis"].includes(role));
			check(Array.isArray(doneWhen) && doneWhen.length > 0);
			const { worktree, repo } = input;
			check(worktree === undefined || typeof worktree === "boolean");
			if (worktree) check(target === undefined && repo !== undefined && isAbsolute(required(repo)));
			else check(repo === undefined);
			const data = {
				...(worktree === undefined ? {} : { worktree }),
				...(worktree ? { repo } : {}),
				space: required(space),
				title: required(title),
				content: required(content),
				userWords: required(userWords),
				doneWhen: Array.from(doneWhen, required),
				role,
				...(target === undefined ? {} : { target: required(target) }),
				...(model === undefined
					? {}
					: {
							model: {
								provider: required(model.provider),
								model: required(model.model),
								thinking: required(model.thinking),
							},
						}),
				...(reviewOf === undefined ? {} : { reviewOf: required(reviewOf) }),
			};
			const existing = this.retry(requestId, data);
			if (existing) return existing;
			const id = randomUUID();
			const now = Date.now();
			const task: Assignment = {
				...data,
				id,
				workerName: `rb-${id.replaceAll("-", "")}`,
				status: "queued",
				round: 1,
				createdAt: now,
				updatedAt: now,
			};
			if (reviewOf) {
				const subject = this.get(reviewOf);
				check(role === "verifier" && subject.space === space && subject.status === "reported");
				check(!target || target !== subject.target);
				check(!subject.reviewOf);
				task.reviewRound = subject.round;
			}
			return this.record(task, { ...data, reviewRound: task.reviewRound }, requestId);
		});
	}

	claim(): Assignment | undefined {
		return this.write(() => {
			const slots = this.db
				.prepare(
					"SELECT count(*) AS used FROM bunny_assignments WHERE status IN ('dispatching','running','uncertain')",
				)
				.get();
			if (Number(slots?.used) >= this.limit) return;
			const next = this.db.prepare(
				"SELECT body FROM bunny_assignments WHERE status = 'queued' ORDER BY queued_seq LIMIT 1",
			);
			for (let row = next.get(); row; row = next.get()) {
				const task: Assignment = JSON.parse(row.body as string);
				if (!this.reviewCurrent(task)) {
					task.status = "cancelled";
					this.record(task, { note: "Review target superseded" });
					continue;
				}
				task.status = "dispatching";
				return this.record(task);
			}
		});
	}

	uncertain(id: string, round: number, reason: string): Assignment {
		return this.write(() => {
			const task = this.current(id, round, "dispatching");
			task.status = "uncertain";
			return this.record(task, { reason: required(reason) });
		});
	}

	sent(id: string, round: number, conversation?: string, note?: string): Assignment {
		return this.write(() => {
			const task = this.current(id, round, "dispatching", "uncertain");
			if (task.target) check(conversation === undefined);
			else {
				const key = required(conversation === undefined ? (task.conversation ?? "") : conversation);
				check(!task.conversation || task.conversation === key);
				const owner = this.db
					.prepare(
						"SELECT id FROM bunny_assignments WHERE json_extract(body, '$.conversation') = ? AND id <> ? LIMIT 1",
					)
					.get(key, id);
				check(!owner);
				task.conversation = key;
			}
			task.status = "running";
			return this.record(task, {
				source: task.target ?? task.conversation,
				...(note === undefined ? {} : { note: required(note) }),
			});
		});
	}

	report(input: Report): Assignment {
		return this.write(() => {
			const { id, round, source, status, text, eventId } = input;
			check(["reported", "failed", "stopped", "waiting_approval", "waiting_answer"].includes(status));
			const data = { id, round, source: required(source), status, text: required(text), eventId: required(eventId) };
			const existing = this.retry(eventId, data, true);
			if (existing) return existing;
			const task = this.current(id, round, "running", "waiting_approval", "waiting_answer");
			check(source === (task.target ?? task.conversation));
			check(task.status !== "waiting_approval" && (!waiting(task.status) || !waiting(status)));
			check(this.reviewCurrent(task));
			task.status = status;
			task.report = text;
			return this.record(task, data, undefined, eventId);
		});
	}

	decide(input: { id: string; round: number; approve: boolean; note: string; person: string }): Assignment {
		return this.write(() => {
			const { id, round, approve, note, person } = input;
			const task = this.current(id, round, "waiting_approval");
			check(typeof approve === "boolean" && this.reviewCurrent(task));
			task.status = approve ? "approved" : "denied";
			return this.record(task, { id, round, approve, note: required(note), person: required(person) });
		});
	}

	dispatchFailed(id: string, round: number, reason: string): Assignment {
		return this.write(() => {
			const task = this.current(id, round, "dispatching", "uncertain");
			task.status = "failed";
			return this.record(task, { reason: required(reason) });
		});
	}

	review(input: { id: string; round: number; accept: boolean; note: string }): Assignment {
		return this.write(() => {
			const { id, round, accept, note } = input;
			const task = this.current(id, round, "reported");
			check(typeof accept === "boolean" && this.reviewCurrent(task, true));
			this.checkReviewers(task);
			task.status = accept ? "completed" : "rejected";
			return this.record(task, { accept, note: required(note) });
		});
	}

	resume(input: { id: string; round: number; content: string; requestId: string }): Assignment {
		return this.write(() => {
			const { id, round, content, requestId } = input;
			const data = { id, round, content: required(content) };
			const existing = this.retry(requestId, data);
			if (existing) return existing;
			const task = this.current(
				id,
				round,
				"reported",
				"failed",
				"stopped",
				"rejected",
				"approved",
				"waiting_answer",
			);
			// Stopping the worker must not turn a pending approval into permission to continue.
			if (task.status === "stopped") {
				const pending = this.db
					.prepare(
						"SELECT 1 FROM bunny_assignment_events WHERE id = ? AND round = ? AND status = 'waiting_approval' LIMIT 1",
					)
					.get(id, round);
				check(!pending);
			}
			check(this.reviewCurrent(task));
			check(task.target || task.conversation);
			this.checkReviewers(task);
			task.round++;
			task.content = content;
			task.status = "queued";
			delete task.report;
			return this.record(task, data, requestId);
		});
	}

	cancel(id: string, round: number, note: string): Assignment {
		return this.write(() => {
			const task = this.get(id);
			check(task.round === round && !["completed", "cancelled", "dispatching"].includes(task.status));
			this.checkReviewers(task);
			task.status = "cancelled";
			return this.record(task, { note: required(note) });
		});
	}

	stop(id: string, round: number, note: string): Assignment {
		return this.write(() => {
			const task = this.current(id, round, "running", "waiting_approval", "waiting_answer");
			task.status = "stopped";
			return this.record(task, { note: required(note) });
		});
	}

	recover(): number {
		return this.write(() => {
			const rows = this.db.prepare("SELECT body FROM bunny_assignments WHERE status = 'dispatching'").all();
			for (const row of rows) {
				const task: Assignment = JSON.parse(row.body as string);
				task.status = "uncertain";
				this.record(task, { note: "Dispatch receipt missing after restart" });
			}
			return rows.length;
		});
	}
}

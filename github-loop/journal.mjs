import assert from "node:assert/strict";
import { createHash, randomUUID } from "node:crypto";
import {
	closeSync,
	fstatSync,
	lstatSync,
	openSync,
	readFileSync,
	realpathSync,
} from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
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

// Only the top-level source pair is authoritative. Legacy rows omit both keys.
function trustedSource(event) {
	return (
		event !== null &&
		typeof event === "object" &&
		!Array.isArray(event) &&
		((!Object.hasOwn(event, "channel") && !Object.hasOwn(event, "source")) ||
			(event.channel === "github" && event.source === repoName))
	);
}

// Use the same JSON parser for the source check and the eventual command. Never echo a malformed row.
function trustedItem(item) {
	try {
		return Number(typeof item === "string" && trustedSource(JSON.parse(item)));
	} catch {
		return 0;
	}
}

function verifyHistory(db) {
	if (
		db.prepare("SELECT 1 FROM inbox WHERE NOT trusted_item(item) LIMIT 1").get()
	)
		throw Error("渠道来源不符");
}

// A view request is scoped to the exact authority and immutable assignment that issued it.
function imageGrant(db, job, grant) {
	const row = db.prepare("SELECT item,decision FROM inbox WHERE rowid=? AND sent=1 AND handled=1 AND trusted_item(item)").get(job.key);
	assert(row && JSON.parse(row.decision).action === "assign");
	return createHash("sha256").update(JSON.stringify([grant, row.item, row.decision, job.proof])).digest("hex");
}

// Reject linked files and directory junctions before opening the ledger or trusting a proof.
function localFile(path) {
	const stat = lstatSync(path, { bigint: true });
	assert(
		stat.isFile() && stat.nlink === 1n && realpathSync.native(path) === path,
	);
	return stat;
}

function localJSON(path) {
	const stat = localFile(path);
	const fd = openSync(path, "r");
	try {
		const opened = fstatSync(fd, { bigint: true });
		assert(
			opened.dev === stat.dev && opened.ino === stat.ino && opened.nlink === 1n,
		);
		return JSON.parse(readFileSync(fd, "utf8"));
	} finally {
		closeSync(fd);
	}
}

function legacyOwner(dir) {
	// Match the installed layout in local.mjs. Never take a proof path from the channel config.
	const { project } = localJSON(join(dirname(dir), "config.json"));
	assert.equal(realpathSync.native(project), project);
	assert.equal(
		dir,
		join(project, ".local", "pi-roam", "roamblocks", "github-loop"),
	);
	return localJSON(join(dir, "legacy-owner.json"));
}

function bindChannel(db, dir) {
	const config = join(dir, "config.json");
	const get = db.prepare("SELECT v FROM meta WHERE k=?");
	const pinned = get.get("channelBinding");
	const listener = get.get("privateListenerV1");
	// Standalone, unconfigured journals have no channel to bind.
	if (
		!pinned &&
		!listener &&
		basename(dir) !== "github-loop" &&
		!lstatSync(config, { throwIfNoEntry: false })
	)
		return;
	const { owner, botId, projectId, repository } = localJSON(config);
	assert(
		repository === repoName &&
			[owner, botId, projectId].every(
				(v) => typeof v === "string" && v.trim() && v === v.trim(),
			),
	);
	const binding = { owner, botId, projectId, repository };
	// A malformed record is a conflict, never permission to try a weaker proof.
	if (listener) assert.deepEqual(JSON.parse(listener.v), binding);
	verifyHistory(db);
	if (pinned) {
		assert.deepEqual(JSON.parse(pinned.v), binding);
		return;
	}
	const occupied = db
		.prepare(`SELECT 1 FROM meta UNION ALL SELECT 1 FROM inbox
			UNION ALL SELECT 1 FROM jobs UNION ALL SELECT 1 FROM history LIMIT 1`)
		.get();
	if (occupied && !listener) assert.deepEqual(legacyOwner(dir), binding);
	db.prepare("INSERT INTO meta(k,v) VALUES('channelBinding',?)").run(
		JSON.stringify(binding),
	);
}

// The cursor, inbox and durable outbox commit together. A retry always uses the same Pi request id.
export class Journal {
	constructor(file) {
		const channel = basename(file).toLowerCase() === "events.sqlite";
		const path = resolve(file);
		try {
			if (channel) {
				assert.equal(realpathSync.native(dirname(path)), dirname(path));
				if (lstatSync(path, { throwIfNoEntry: false })) localFile(path);
			}
			this.db = new DatabaseSync(channel ? path : file, { timeout: 4000 });
			this.db.function(
				"trusted_item",
				{ deterministic: true, directOnly: true },
				trustedItem,
			);
			// Schema changes and the first binding must both roll back on a failed migration.
			this.tx(() => {
				this.db.exec(`
   CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY, v TEXT NOT NULL);
   CREATE TABLE IF NOT EXISTS inbox(id TEXT UNIQUE NOT NULL, batch TEXT NOT NULL, item TEXT NOT NULL,
       sent INTEGER NOT NULL DEFAULT 0, decision TEXT, handled INTEGER NOT NULL DEFAULT 0);
   CREATE INDEX IF NOT EXISTS todo ON inbox(sent,handled);
   CREATE TABLE IF NOT EXISTS jobs(issue INTEGER PRIMARY KEY, value TEXT NOT NULL);
   CREATE TABLE IF NOT EXISTS history(at INTEGER, issue INTEGER, phase TEXT, value TEXT);
   CREATE INDEX IF NOT EXISTS pending_decision ON inbox(decision) WHERE decision IS NULL;
   CREATE INDEX IF NOT EXISTS job_history ON history(issue);`);
				if (channel) bindChannel(this.db, dirname(path));
			});
		} catch (error) {
			this.db?.close();
			if (channel && error.code !== "ERR_SQLITE_ERROR")
				throw Error("不能确认渠道归属");
			throw error;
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
	// Commit new credentials before resume can expose this inbox to an older CLI.
	bindInbox({ owner, botId, projectId, repository, planner }) {
		const binding = { owner, botId, projectId, repository };
		this.tx(() => {
			assert.deepEqual(
				this.read("channelBinding"),
				binding,
				"事件账本绑定不匹配",
			);
			verifyHistory(this.db);
			// A missing planner config must never reopen the legacy listener's decision port.
			const pinned = this.read("mioPlannerV1");
			if (pinned) {
				assert.deepEqual(pinned, binding);
				assert(planner?.enabled === true, "项目统筹已暂停");
			} else if (planner?.enabled === true) {
				// Never reinterpret a legacy approval, a pending command or an in-flight assignment.
				assert(
					!this.commands().length &&
						this.jobs().every((j) => ["done", "cancelled"].includes(j.phase)),
					"请先核对并结清原工程循环的在途任务",
				);
				this.set("mioPlannerV1", binding);
			}
			const key = "privateListenerV1";
			const prior = this.db.prepare("SELECT v FROM meta WHERE k=?").get(key);
			if (prior) {
				assert.deepEqual(JSON.parse(prior.v), binding, "监听绑定不匹配");
				return;
			}
			// Delivery may have succeeded just before a crash left sent=0.
			const legacy = this.db
				.prepare("SELECT DISTINCT batch FROM inbox WHERE decision IS NULL")
				.all();
			const rotate = this.db.prepare(
				"UPDATE inbox SET batch=?,sent=0 WHERE batch=? AND decision IS NULL",
			);
			for (const { batch } of legacy) rotate.run(randomUUID(), batch);
			this.set(key, binding);
		});
	}
	store(events, cursor) {
		return this.tx(() => {
			const batch = randomUUID();
			for (const event of events) {
				assert(event.id && event.kind);
				assert(trustedSource(event), "渠道来源不符");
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
				"SELECT DISTINCT batch FROM inbox WHERE sent=0 AND trusted_item(item) ORDER BY rowid LIMIT 8",
			)
			.all()
			.map((x) => x.batch);
	}
	sent(batch) {
		this.db
			.prepare("UPDATE inbox SET sent=1 WHERE batch=? AND trusted_item(item)")
			.run(batch);
	}
	inbox(batch) {
		return this.db
			.prepare(
				"SELECT rowid AS key,item,decision FROM inbox WHERE batch=? AND trusted_item(item) ORDER BY rowid",
			)
			.all(batch)
			.map((r) => ({
				key: r.key,
				event: parse(r.item),
				decision: parse(r.decision),
			}));
	}
	// #38 · 55e24491 journal.inbox/decide and checks.chatImage. A private batch
	// attests only the displayed PNG. It cannot approve a task, even with a forged action.
	imageRequest(job, file, hash, grant) {
		return this.tx(() => {
			assert.deepEqual(job, this.job(job.issue));
			const stamp = imageGrant(this.db, job, grant);
			const key = ["image", job.gate, job.attempt, stamp].join(":");
			const batch = this.read(key) ?? randomUUID();
			const proof = { issue: job.issue, task: job.task, round: job.round, head: job.head,
				gate: job.gate, hash, file, attempt: job.attempt, stamp };
			if (this.read(key)) assert.deepEqual(this.read("view:" + batch), proof);
			else {
				this.set(key, batch);
				this.set("view:" + batch, proof);
			}
			this.imageInbox(batch, grant);
			return batch;
		});
	}
	imageInbox(batch, grant) {
		const proof = this.read("view:" + batch);
		if (!proof) return;
		const { issue, task, round, head, attempt, gate, hash, file, stamp } = proof;
		const pinned = this.read("mioPlannerV1");
		assert(grant.enabled === true && grant.planner?.enabled === true && pinned);
		assert.deepEqual(this.read("privateListenerV1"), pinned);
		assert.deepEqual(this.read("channelBinding"), pinned);
		assert(Object.entries(pinned).every(([key, v]) => grant[key] === v));
		const job = this.job(issue);
		assert(job?.plan && (job.phase === "candidate" || (job.phase === "blocked" && job.previous === "candidate")));
		assert(job.task === task && job.round === round && job.head === head && job.attempt === attempt && job.gate === gate);
		assert.equal(imageGrant(this.db, job, grant), stamp);
		assert(job.review?.decision === "pass" && job.tests?.passed && job.tests.head === head &&
			this.read("checked:" + gate) === job.proof && /^[a-f0-9]{64}$/.test(gate));
		if (job.uiImage) {
			assert.equal(job.uiImage, "docs/images/issue-" + issue + "-" + round + ".png");
			assert.equal(job.images[job.uiImage], hash);
		} else {
			assert.equal(job.tests.screenshot, file);
			assert.equal(job.tests.imageHash, hash);
		}
		const stat = localFile(file);
		assert(stat.size <= 1024n * 1024n);
		const image = readFileSync(file);
		assert.equal(image.subarray(0, 16).toString("hex"), "89504e470d0a1a0a0000000d49484452");
		assert.equal(image.subarray(-12).toString("hex"), "0000000049454e44ae426082");
		assert.equal(createHash("sha256").update(image).digest("hex"), hash);
		const instruction = "仅复核截图。须实际打开图片，核对当前提交的模拟直聊、操作状态和脱敏。看不到或不符用 hold。通过时按手册填写 approve，并附 imageHash、viewed:true、redacted:true 和实际所见说明。此决定只确认图片。";
		return [{ key: job.key, event: { kind: "candidate", number: issue, sha: head,
			data: { task, round, checks: job.tests.checks, screenshot: file, imageHash: hash, instruction } }, decision: this.read("viewed:" + batch) }];
	}
	recordImage(batch, key, decision, grant) {
		this.tx(() => {
			const [entry] = this.imageInbox(batch, grant);
			assert.equal(entry.key, key);
			assert.equal(entry.decision, null);
			const { action, note, viewed, redacted, head, round, imageHash } = decision;
			assert(Object.keys(decision).every((k) => ["action", "note", "viewed", "redacted", "head", "round", "imageHash"].includes(k)));
			assert(typeof note === "string" && note.trim() && note.length <= 600 && !/[\p{C}\p{Zl}\p{Zp}]|https?:|[\\/]/iu.test(note));
			assert(action === "hold" || (action === "approve" && viewed === true && redacted === true &&
				head === entry.event.sha && round === entry.event.data.round && imageHash === entry.event.data.imageHash));
			this.set("viewed:" + batch, decision);
		});
	}
	// Only the old batch capability reaches decide(). The planner consumes bound inbox
	// rows inside its own transaction. Event JSON never selects a caller or a role.
	decide(batch, key, decision) {
		return this.tx(() => {
			assert(!this.read("mioPlannerV1"), "监听不能代替项目统筹或独立审查");
			const row = this.db
				.prepare(
					"SELECT item,decision FROM inbox WHERE sent=1 AND batch=? AND rowid=? AND trusted_item(item)",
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
	unplanned() {
		return this.db
			.prepare(
				"SELECT rowid AS key,item FROM inbox WHERE decision IS NULL AND trusted_item(item) ORDER BY rowid LIMIT 128",
			)
			.all()
			.map(({ key, item }) => ({ key, event: parse(item) }));
	}
	resolveEvent(key, event, decision) {
		assert(this.db.isTransaction && this.read("mioPlannerV1"));
		assert(["assign", "dismiss", "hold"].includes(decision.action));
		const result = this.db
			.prepare(`UPDATE inbox SET sent=1,handled=1,decision=?
				WHERE rowid=? AND id=? AND decision IS NULL AND trusted_item(item)`)
			.run(JSON.stringify(decision), key, event.id);
		assert.equal(result.changes, 1);
	}
	commands() {
		return this.db
			.prepare(
				"SELECT rowid AS key,item,decision FROM inbox WHERE decision IS NOT NULL AND handled=0 AND trusted_item(item) ORDER BY rowid",
			)
			.all()
			.map((r) => ({
				key: r.key,
				event: parse(r.item),
				decision: parse(r.decision),
			}));
	}
	handled(key) {
		this.db
			.prepare(
				"UPDATE inbox SET handled=1 WHERE rowid=? AND trusted_item(item)",
			)
			.run(key);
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
					"SELECT count(*) AS count,sent FROM inbox WHERE decision IS NULL AND trusted_item(item) GROUP BY batch ORDER BY rowid DESC LIMIT 40",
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

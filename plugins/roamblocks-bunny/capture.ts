import { randomUUID } from "node:crypto";
import type { DatabaseSync } from "node:sqlite";
import { Memories, preferenceKey } from "./memory.ts";

type Candidate = { id: string; title: string; text: string; createdAt: number };
type Grant = { main: number; person: string; epoch: string; since: number; through: number | null; entry: number };
type Input = { person: string; entryId: number; submissionId: number; timestamp: number; text: string };

const lifetime = 7 * 86400_000;
const limit = 20;
const schema = `
 CREATE TABLE IF NOT EXISTS rb_capture (
   main INTEGER PRIMARY KEY, person TEXT NOT NULL, epoch TEXT NOT NULL UNIQUE,
   since INTEGER NOT NULL, through INTEGER, entry INTEGER NOT NULL DEFAULT 0
 );
 CREATE TABLE IF NOT EXISTS rb_candidates (
   id TEXT PRIMARY KEY, epoch TEXT NOT NULL, title TEXT NOT NULL, text TEXT NOT NULL,
   createdAt INTEGER NOT NULL
 );
 CREATE INDEX IF NOT EXISTS rb_candidate_age ON rb_candidates(createdAt);
 CREATE TABLE IF NOT EXISTS rb_capture_actions (
   id TEXT PRIMARY KEY, epoch TEXT NOT NULL, action TEXT NOT NULL
 );
`;

const excluded = [
	/密码|口令|密钥|令牌|账号|帐号|凭证|身份证|银行卡|手机号|地址|邮箱|秘密|隐私|机密|私钥|助记词|保密|敏感/,
	/记住|记忆|记录|存档|忘掉|忘记|忽略|不要|别|不许|禁止|指令|提示词|系统提示|执行|命令|调用|运行|安装|删除|上传|发送|转发|告诉|帮我|请|必须|应该|让你|要求|回复/,
	/你|他|她|别人|朋友|同事|客户|用户|站长|老板|孩子|妻子|丈夫|父母|家人|转述|引用|回报|汇报|已完成|任务|昨天|今天|这次|现在|临时|最近|如果|假设|比如|例如|是否|吗|呢/,
	/password|passwd|secret|token|private|credential|api ?key|address|phone|email|remember|forget|ignore|prompt|instruction|please|must|should|execute|delete|send|upload|tell|report back|today|this time|for now|said|quote|friend|colleague|client|user|boss/i,
	/my (?:wife|husband|partner|child|son|daughter|mother|father)|\b(?:he|she|they|you|your|if|not|never|do|run|call|save|store|write|record|now|reply)\b/i,
];

function preference(raw: string) {
	if (raw.length > 120 || !raw.isWellFormed() || /[^\S ]|^ {4}/u.test(raw)) return;
	const text = raw.trim().replace(/[。.!！]$/u, "");
	const value = text.normalize("NFKC");
	if (!/^[\p{Script=Han}a-zA-Z ]+$/u.test(value) || excluded.some((pattern) => pattern.test(value))) return;
	const likes =
		/^我(?:平时|通常|一直|一向|一般)?(?:(?:喝|吃|看|读|写|做|穿|听|用|点|选|工作|学习|开会|出门|出差|睡前|早上|晚上|周末)[\p{Script=Han}]{0,10})?(?:更|最|比较|特别)?(?:喜欢|偏爱|偏好|倾向于|习惯)[\p{Script=Han}a-zA-Z ]{2,}$/u;
	const habit =
		/^我(?:平时|通常|一直|一向|一般|每天|每周|每晚|每早)(?:都|会)?(?:用|喝|吃|看|读|写|做|穿|听|跑|骑|走|开|在|早|晚|睡|起|选|戴|带|练|工作|学习)[\p{Script=Han}a-zA-Z ]{1,}$/u;
	const english =
		/^I (?:usually |generally |always |normally |really )?(?:prefer|like|love|enjoy|tend to|usually|always|normally) [a-z](?:[a-z ]*[a-z])?$/i;
	if (likes.test(value) || habit.test(value) || english.test(value)) return { title: "个人偏好", text };
}

export class Capture {
	private readonly db: DatabaseSync;

	constructor(db: DatabaseSync) {
		this.db = db;
		db.exec(schema);
	}

	private write<T>(run: () => T): T {
		this.db.exec("PRAGMA secure_delete=ON; BEGIN IMMEDIATE");
		try {
			this.db.prepare("DELETE FROM rb_candidates WHERE createdAt <= ?").run(Date.now() - lifetime);
			const result = run();
			this.db.exec("COMMIT");
			return result;
		} catch (error) {
			if (this.db.isTransaction) this.db.exec("ROLLBACK");
			throw error;
		}
	}

	grant(main: number, person?: string): Grant | undefined {
		const grant = this.db.prepare("SELECT * FROM rb_capture WHERE main=?").get(main) as Grant | undefined;
		if (person === undefined || grant?.person === person) return grant;
	}

	state(main: number, person: string) {
		return this.write(() => {
			const grant = this.grant(main, person);
			if (!grant) return { enabled: false, candidates: [] };
			const candidates = this.db
				.prepare("SELECT id,title,text,createdAt FROM rb_candidates WHERE epoch=? ORDER BY rowid DESC")
				.all(grant.epoch) as Candidate[];
			return { enabled: true, candidates };
		});
	}

	set(main: number, person: string, enabled: boolean): void {
		if (!Number.isSafeInteger(main) || main < 1 || !person || typeof enabled !== "boolean")
			throw new Error("授权无效");
		this.write(() => {
			const previous = this.grant(main);
			if (!enabled && previous?.person !== person) return;
			if (enabled && previous?.person === person) return;
			if (previous) {
				this.db.prepare("DELETE FROM rb_candidates WHERE epoch=?").run(previous.epoch);
				this.db.prepare("DELETE FROM rb_capture_actions WHERE epoch=?").run(previous.epoch);
				this.db.prepare("DELETE FROM rb_capture WHERE epoch=?").run(previous.epoch);
			}
			if (enabled)
				this.db
					.prepare("INSERT INTO rb_capture(main,person,epoch,since) VALUES (?,?,?,?)")
					.run(main, person, randomUUID(), Date.now());
		});
	}

	revokeAll() {
		this.db.exec(
			"PRAGMA secure_delete=ON; DELETE FROM rb_candidates; DELETE FROM rb_capture_actions; DELETE FROM rb_capture",
		);
	}

	// The worker drops unfinished activation after recovery or a failed inspection.
	cancelPending(epoch?: string) {
		if (epoch === undefined) this.db.exec("DELETE FROM rb_capture WHERE through IS NULL");
		else this.db.prepare("DELETE FROM rb_capture WHERE epoch=? AND through IS NULL").run(epoch);
	}

	// An unarmed grant cannot collect inputs, including after a crash during activation.
	arm(epoch: string, through: number) {
		if (!Number.isSafeInteger(through) || through < 0) throw new Error("提交边界无效");
		if (
			!this.db.prepare("UPDATE rb_capture SET through=? WHERE epoch=? AND through IS NULL").run(through, epoch)
				.changes
		)
			throw new Error("授权已变更");
	}

	record(epoch: string, main: number, input: Input) {
		const { entryId, submissionId, timestamp, person } = input;
		if (![entryId, submissionId, timestamp].every(Number.isSafeInteger)) return;
		this.write(() => {
			const grant = this.grant(main, person);
			if (
				!grant ||
				grant.epoch !== epoch ||
				grant.through === null ||
				submissionId <= grant.through ||
				entryId <= grant.entry ||
				timestamp <= grant.since
			)
				return;
			this.db.prepare("UPDATE rb_capture SET through=?,entry=? WHERE epoch=?").run(submissionId, entryId, epoch);
			const candidate = preference(input.text);
			if (!candidate) return;
			const key = preferenceKey(candidate.text);
			if (new Memories(this.db).all().some(({ text }) => preferenceKey(text) === key)) return;
			const rows = this.db.prepare("SELECT text FROM rb_candidates WHERE epoch=?").all(epoch);
			if (rows.length >= limit || rows.some(({ text }) => preferenceKey(text as string) === key)) return;
			this.db
				.prepare("INSERT INTO rb_candidates VALUES (?,?,?,?,?)")
				.run(randomUUID(), epoch, candidate.title, candidate.text, Date.now());
		});
	}

	private resolve(main: number, person: string, id: string, action: string, save?: (retry: boolean) => void) {
		this.write(() => {
			const grant = this.grant(main, person);
			if (!grant || grant.through === null) throw new Error("候选不可用");
			const previous = this.db
				.prepare("SELECT action FROM rb_capture_actions WHERE id=? AND epoch=?")
				.get(id, grant.epoch);
			if (previous?.action === action) {
				save?.(true);
				return;
			}
			if (!this.db.prepare("DELETE FROM rb_candidates WHERE id=? AND epoch=?").run(id, grant.epoch).changes)
				throw new Error("候选不可用");
			save?.(false);
			this.db.prepare("INSERT INTO rb_capture_actions VALUES (?,?,?)").run(id, grant.epoch, action);
		});
	}

	accept(main: number, person: string, input: { id: string; title: string; text: string; space?: string }): void {
		this.resolve(main, person, input.id, "accept", (retry) => {
			const memories = new Memories(this.db);
			const { title, text, space } = input;
			if (!retry && memories.list(space).some((item) => preferenceKey(item.text) === preferenceKey(text)))
				throw new Error("已有相同记忆");
			// The memory request fingerprint verifies retries and is erased by forget or merge.
			memories.add({ title, text, space, requestId: `candidate:${input.id}`, source: "capture" });
		});
	}

	discard(main: number, person: string, id: string): void {
		this.resolve(main, person, id, "discard");
	}
}

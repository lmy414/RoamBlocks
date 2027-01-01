import { randomUUID } from "node:crypto";
import { clean } from "../../coordinator/ledger.ts";
import { storageLimits } from "./attachments.mjs";
import { resultForPlan } from "./plans.mjs";
import { fields } from "./projects.mjs";
import {
	arr,
	bool,
	change,
	check,
	enumeration,
	id,
	int,
	list,
	nullable,
	obj,
	page,
	register,
	revision,
	scoped,
	scopedChange,
	str,
} from "./schema.mjs";
import { digest } from "./store.mjs";

export const sessionSchema = obj({
	...fields,
	title: str(120),
	role: enumeration("private", "topic", "main", "listener", "planner", "reviewer", "executor"),
	taskId: nullable(id),
	nativeSessionId: nullable(str(200)),
	archived: bool,
});
const attachments = arr(id, storageLimits.maxFiles);
const draft = obj({ ...fields, text: str(16000, 0), attachments });
const file = obj({ ...fields, sessionId: id, name: str(255), mime: str(120), size: int(), sha256: str(64) });
const data = str(5592408);
const message = obj(
	{
		...fields,
		sessionId: id,
		role: enumeration("owner", "assistant", "system"),
		text: str(64000, 0),
		attachments,
		jobId: nullable(id),
		taskId: nullable(id),
		stepId: nullable(id),
		failureCode: enumeration(
			"FORBIDDEN",
			"UNAVAILABLE",
			"INVALID_ARGUMENT",
			"LIMIT",
			"CONFLICT",
			"NOT_FOUND",
			"CANCELLED",
			"INTERNAL",
		),
		draftRevision: int(1),
		state: enumeration("queued", "running", "completed", "failed", "stopped", "uncertain"),
		reason: nullable(str(512)),
		hidden: bool,
	},
	[
		"id",
		"projectId",
		"revision",
		"createdAt",
		"updatedAt",
		"sessionId",
		"role",
		"text",
		"attachments",
		"jobId",
		"taskId",
		"state",
		"reason",
		"hidden",
	],
);
export const sessionRef = { sessionId: id };
export function getSession(ctx, id = ctx.params.sessionId) {
	return ctx.store.get("session", id, ctx.projectId);
}
export function canSend(ctx, session) {
	check(!session.archived && (!ctx.project || ctx.project.state === "active"), "会话不可写", "FORBIDDEN");
	check(["private", "topic", "main"].includes(session.role), "后台会话只读", "FORBIDDEN");
}
export function append(store, session, role, text, details = {}) {
	return store.add("message", session.projectId, {
		sessionId: session.id,
		role,
		text: clean(text),
		attachments: [],
		taskId: session.taskId,
		jobId: null,
		state: "completed",
		reason: null,
		hidden: false,
		...details,
	});
}
function verifyFiles(ctx, ids) {
	check(new Set(ids).size === ids.length, "附件重复");
	let size = 0;
	for (const id of ids) {
		const f = ctx.store.get("attachment", id, ctx.projectId);
		check(f.sessionId === ctx.params.sessionId, "附件归属不符", "FORBIDDEN");
		size += f.size;
	}
	check(size <= storageLimits.maxTotalBytes, "附件合计超过 4 MiB", "LIMIT");
}
register(
	"session.list",
	"列出私人会话或项目内的长期角色和执行会话",
	page(),
	list(sessionSchema),
	(ctx) => ctx.store.page("session", ctx.projectId, ctx.params),
	scoped,
);
register(
	"session.get",
	"读取会话身份及原生绑定",
	obj(sessionRef),
	sessionSchema,
	(ctx) => getSession(ctx),
	scoped,
);
register(
	"session.topic",
	"新建私人专题",
	obj({ title: str(120) }),
	sessionSchema,
	(ctx) => {
		const title = ctx.params.title.trim();
		check(title, "请填写专题标题");
		return ctx.store.add("session", null, {
			title,
			role: "topic",
			taskId: null,
			nativeSessionId: null,
			archived: false,
		});
	},
	change,
);
register(
	"session.edit",
	"重命名或归档私人专题",
	obj({ ...revision, title: str(120), archived: bool }, ["id", "revision"]),
	sessionSchema,
	(ctx) => {
		const { store, params } = ctx;
		const s = store.get("session", params.id, null);
		check(s.role === "topic", "仅能编辑专题", "FORBIDDEN");
		const title = params.title === undefined ? s.title : params.title.trim();
		check(title, "请填写专题标题");
		return store.update("session", s, { title, archived: params.archived ?? s.archived }, params.revision);
	},
	change,
);
register(
	"attachment.put",
	"上传当前会话的附件",
	obj({ ...sessionRef, name: file.properties.name, mime: file.properties.mime, data }),
	file,
	(ctx) => {
		const { params: p, store } = ctx;
		canSend(ctx, getSession(ctx));
		check(
			!/[\\/]/.test(p.name) &&
				!Array.from(p.name).some((c) => c.charCodeAt(0) < 32) &&
				![".", ".."].includes(p.name) &&
				/^[\w.+-]+\/[\w.+-]+$/.test(p.mime),
			"文件名或类型无效",
		);
		const bytes = Buffer.from(p.data, "base64");
		check(bytes.length <= storageLimits.maxFileBytes, "附件超过 4 MiB", "LIMIT");
		check(bytes.toString("base64") === p.data, "附件编码无效");
		const f = store.add("attachment", ctx.projectId, {
			sessionId: p.sessionId,
			name: p.name,
			mime: p.mime,
			size: bytes.length,
			sha256: digest(bytes),
		});
		store.db.prepare("INSERT INTO attachments VALUES(?,?)").run(f.id, bytes);
		return f;
	},
	scopedChange,
);
register(
	"attachment.get",
	"按会话读取附件内容",
	obj({ ...sessionRef, id }),
	obj({ file, data }),
	(ctx) => {
		verifyFiles(ctx, [ctx.params.id]);
		const f = ctx.store.get("attachment", ctx.params.id, ctx.projectId);
		return {
			file: f,
			data: Buffer.from(
				ctx.store.db.prepare("SELECT bytes FROM attachments WHERE id=?").get(f.id).bytes,
			).toString("base64"),
		};
	},
	scoped,
);
register(
	"draft.get",
	"读取当前会话的草稿",
	obj(sessionRef),
	nullable(draft),
	(ctx) => {
		const s = getSession(ctx);
		return ctx.store.has("draft", s.id) ? ctx.store.get("draft", s.id, ctx.projectId) : null;
	},
	scoped,
);
register(
	"draft.save",
	"按版本保存草稿，首次版本为 0",
	obj({ ...sessionRef, revision: int(), text: draft.properties.text, attachments }),
	draft,
	(ctx) => {
		const { store, params } = ctx;
		const s = getSession(ctx);
		canSend(ctx, s);
		verifyFiles(ctx, params.attachments);
		const fields = { text: params.text, attachments: params.attachments };
		if (!store.has("draft", s.id)) {
			check(params.revision === 0, "草稿版本不符", "CONFLICT");
			return store.add("draft", ctx.projectId, fields, s.id);
		}
		return store.update("draft", store.get("draft", s.id, ctx.projectId), fields, params.revision);
	},
	scopedChange,
);
register(
	"message.list",
	"读取原会话消息和发送状态",
	page({ ...sessionRef, newest: bool, anchorId: id }),
	list(message),
	(ctx) => {
		const s = getSession(ctx);
		const { newest, anchorId, after, limit = 50 } = ctx.params;
		check(!anchorId || (newest && after === undefined), "定位只用于倒序首屏");
		if (!newest)
			return ctx.store.page("message", ctx.projectId, ctx.params, (m) => m.sessionId === s.id && !m.hidden);
		return ctx.store.recentMessages(ctx.projectId, s.id, limit, after, anchorId);
	},
	scoped,
);
register(
	"message.get",
	"读取单条消息",
	obj({ ...sessionRef, id }),
	message,
	(ctx) => {
		const m = ctx.store.get("message", ctx.params.id, ctx.projectId);
		check(m.sessionId === ctx.params.sessionId && !m.hidden, "消息不可见", "NOT_FOUND");
		return m;
	},
	scoped,
);
register(
	"message.hide",
	"从历史中隐藏或恢复消息",
	obj({ ...sessionRef, ...revision, hidden: bool }),
	message,
	(ctx) => {
		const m = ctx.store.get("message", ctx.params.id, ctx.projectId);
		check(
			m.sessionId === ctx.params.sessionId && !["queued", "running", "uncertain"].includes(m.state),
			"消息仍在处理或归属不符",
			"CONFLICT",
		);
		return ctx.store.update("message", m, { hidden: ctx.params.hidden }, ctx.params.revision);
	},
	scopedChange,
);
register(
	"message.send",
	"提交对话，离线时持久排队",
	obj({ ...sessionRef, text: str(16000, 0), attachments, draftRevision: int() }, ["sessionId", "text"]),
	message,
	(ctx) => {
		const { store, params: p, service } = ctx;
		const s = getSession(ctx);
		canSend(ctx, s);
		const files = p.attachments ?? [];
		check(p.text.trim() || files.length, "消息不能为空");
		verifyFiles(ctx, files);
		service.runner.checkSend(s, files);
		if (p.draftRevision !== undefined) {
			const d = store.get("draft", s.id, ctx.projectId);
			check(
				d.text === p.text && JSON.stringify(d.attachments) === JSON.stringify(files),
				"草稿与消息不符",
				"CONFLICT",
			);
			store.update("draft", d, { text: "", attachments: [] }, p.draftRevision);
		}
		const jobId = randomUUID();
		const reason = service.status().available ? null : "运行时离线，等待连接";
		const m = append(store, s, "owner", p.text, {
			attachments: files,
			jobId,
			state: "queued",
			reason,
			...(p.draftRevision === undefined ? {} : { draftRevision: p.draftRevision + 1 }),
		});
		ctx.afterCommit(() => service.wake());
		return m;
	},
	scopedChange,
);
register(
	"message.stop",
	"取消排队或要求原生运行时停止",
	obj({ ...sessionRef, ...revision }),
	message,
	(ctx) => {
		const { params, store, service } = ctx;
		const m = store.get("message", params.id, ctx.projectId);
		check(
			m.sessionId === params.sessionId && ["queued", "running"].includes(m.state),
			"消息不可停止",
			"CONFLICT",
		);
		const result = store.update(
			"message",
			m,
			{
				state: m.state === "queued" ? "stopped" : "uncertain",
				reason: m.state === "queued" ? null : "等待原生停止确认",
			},
			params.revision,
		);
		if (m.state === "queued") resultForPlan(store, m, "stopped");
		ctx.afterCommit(() => service.stop(m.jobId));
		return result;
	},
	scopedChange,
);

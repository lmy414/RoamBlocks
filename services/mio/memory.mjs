import { clean } from "../../coordinator/ledger.ts";
import { preferenceKey } from "../../plugins/roamblocks-home/memory.ts";
import { getSession } from "./chat.mjs";
import { fields } from "./projects.mjs";
import {
	arr,
	bool,
	check,
	enumeration,
	id,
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

const content = { title: str(120), text: str(4000) };
const memory = obj({
	...fields,
	...content,
	sessionId: id,
	source: nullable(id),
	shares: arr(id),
	pinned: bool,
	state: enumeration("candidate", "active", "archived", "rejected"),
});
const history = obj({ ...fields, record: memory });
function save(store, m, changes) {
	const next = store.update("memory", m, changes);
	store.add("memoryHistory", m.projectId, { record: next });
	return next;
}
function inspect(value) {
	check(
		value.trim() &&
			clean(value) === value &&
			!/(?:密码|密钥|令牌|口令|private key|bearer\s|password|secret|token\s*[:=])/iu.test(
				value.normalize("NFKC"),
			),
		"记忆为空或包含敏感信息",
	);
}
function checkShares(store, sessionId, pid, shares) {
	check(new Set(shares).size === shares.length && !shares.includes(sessionId), "共享对象重复");
	for (const id of shares) store.get("session", id, pid);
}
function distinct(store, m) {
	if (m.state !== "active") return;
	check(
		!store.all(
			"memory",
			m.projectId,
			(x) =>
				x.id !== m.id &&
				x.sessionId === m.sessionId &&
				x.state === "active" &&
				preferenceKey(x.text) === preferenceKey(m.text),
		).length,
		"已有相同记忆",
		"CONFLICT",
	);
}
register(
	"memory.add",
	"从消息提出候选或直接录入站长确认的记忆",
	obj({ ...content, sessionId: id, source: nullable(id), confirm: bool }),
	memory,
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		getSession(ctx);
		inspect(p.title);
		inspect(p.text);
		if (p.source) {
			const m = store.get("message", p.source, projectId);
			check(m.sessionId === p.sessionId && !m.hidden, "消息来源不符", "FORBIDDEN");
		}
		const fields = {
			title: p.title,
			text: p.text,
			sessionId: p.sessionId,
			source: p.source,
			state: p.confirm ? "active" : "candidate",
			shares: [],
			pinned: false,
		};
		distinct(store, { ...fields, projectId });
		const result = store.add("memory", projectId, fields);
		store.add("memoryHistory", projectId, { record: result });
		return result;
	},
	scopedChange,
);
register(
	"memory.list",
	"列出记忆、候选和授权对象",
	page({ sessionId: id, state: memory.properties.state }),
	list(memory),
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		if (p.sessionId) getSession(ctx);
		return store.page(
			"memory",
			projectId,
			p,
			(m) =>
				(!p.sessionId || m.sessionId === p.sessionId || m.shares.includes(p.sessionId)) &&
				(!p.state || m.state === p.state),
		);
	},
	scoped,
);
register(
	"memory.history",
	"按记忆版本追溯修改",
	page({ id }),
	list(history),
	(ctx) => {
		ctx.store.get("memory", ctx.params.id, ctx.projectId);
		return ctx.store.page("memoryHistory", ctx.projectId, ctx.params, (h) => h.record.id === ctx.params.id);
	},
	scoped,
);
register(
	"memory.change",
	"确认、拒绝、修正、归档或授权共享",
	obj({ ...revision, ...content, state: memory.properties.state, pinned: bool, shares: arr(id) }, [
		"id",
		"revision",
	]),
	memory,
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		const m = store.get("memory", p.id, projectId);
		check(m.revision === p.revision && m.state !== "rejected", "记忆已变更", "CONFLICT");
		const next = { ...m, ...p };
		inspect(next.title);
		inspect(next.text);
		checkShares(store, m.sessionId, projectId, next.shares);
		check(next.state !== "candidate" || m.state === "candidate", "无法退回候选");
		check(next.state === "active" || next.shares.length === 0, "只可共享已确认的记忆");
		distinct(store, next);
		return save(store, m, next);
	},
	scopedChange,
);
register(
	"memory.merge",
	"合并同一会话的两条已确认记忆",
	obj({ ...revision, other: obj(revision), ...content }),
	memory,
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		const m = store.get("memory", p.id, projectId);
		const other = store.get("memory", p.other.id, projectId);
		check(
			m.id !== other.id &&
				m.sessionId === other.sessionId &&
				m.state === "active" &&
				other.state === "active" &&
				p.revision === m.revision &&
				p.other.revision === other.revision,
			"记忆归属或版本不符",
			"CONFLICT",
		);
		inspect(p.title);
		inspect(p.text);
		save(store, other, { state: "archived", shares: [] });
		const next = { title: p.title, text: p.text, shares: m.shares.filter((s) => other.shares.includes(s)) };
		distinct(store, { ...m, ...next });
		return save(store, m, next);
	},
	scopedChange,
);
register(
	"memory.forget",
	"删除记忆及其版本，保留无正文的操作记录",
	obj(revision),
	obj({ id, forgotten: bool }),
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		const m = store.get("memory", p.id, projectId);
		check(m.revision === p.revision, "记忆已变更", "CONFLICT");
		store.db.exec("PRAGMA secure_delete=ON");
		store.db
			.prepare(
				"DELETE FROM records WHERE (kind='memory' AND id=?) OR (kind='memoryHistory' AND json_extract(data,'$.record.id')=?)",
			)
			.run(m.id, m.id);
		store.db.prepare("UPDATE requests SET result=NULL WHERE json_extract(result,'$.id')=?").run(m.id);
		store.emit(projectId, "memory.forgotten", { id: m.id });
		return { id: m.id, forgotten: true };
	},
	scopedChange,
);
export function memories(store, session) {
	return store
		.all(
			"memory",
			session.projectId,
			(m) => m.state === "active" && (m.sessionId === session.id || m.shares.includes(session.id)),
		)
		.sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.updatedAt - a.updatedAt)
		.slice(0, 16)
		.map(({ id, text }) => ({ id, text }));
}

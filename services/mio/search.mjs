import { check, enumeration, id, int, list, nullable, obj, page, register, scoped, str } from "./schema.mjs";

const types = [
	"project",
	"session",
	"task",
	"message",
	"memory",
	"plan",
	"node",
	"model",
	"approval",
	"notification",
];
const labels = {
	project: "name",
	session: "title",
	task: "title",
	message: "text",
	memory: "title",
	plan: "text",
	node: "name",
	model: "role",
	approval: "title",
	notification: "text",
};
const hit = obj({
	kind: enumeration(...types),
	id,
	projectId: nullable(id),
	sessionId: nullable(id),
	label: str(200, 0),
	revision: int(1),
});
register(
	"search",
	"查询项目、会话、任务、消息、记忆、计划和设置",
	page({ query: str(200), kind: hit.properties.kind }),
	list(hit),
	(ctx) => {
		const { store, params: p, projectId } = ctx;
		check(p.query?.trim(), "请输入查询内容");
		const q = p.query.trim().normalize("NFKC").toLowerCase();
		const rows = store.db
			.prepare("SELECT seq,kind,data FROM records WHERE seq>? AND (? IS NULL OR scope=?) ORDER BY seq")
			.iterate(p.after ?? 0, projectId, projectId);
		const items = [];
		let last = null;
		for (const row of rows) {
			if (!types.includes(row.kind) || (p.kind && p.kind !== row.kind)) continue;
			const data = JSON.parse(row.data);
			if (data.hidden || data.state === "rejected") continue;
			const label = data[labels[row.kind]];
			const fields = [label, data.text, data.botName, data.criteria, data.model?.model, data.model?.provider];
			if (!fields.some((v) => v?.normalize("NFKC").toLowerCase().includes(q))) continue;
			if (items.length === (p.limit ?? 50)) return { items, next: last };
			items.push({
				kind: row.kind,
				id: data.id,
				projectId: data.projectId,
				sessionId: data.sessionId ?? null,
				label: label.slice(0, 200),
				revision: data.revision,
			});
			last = row.seq;
		}
		return { items, next: null };
	},
	scoped,
);

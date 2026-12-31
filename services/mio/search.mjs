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

const fileHit = obj({ rootId: id, path: str(1024), size: int() });
export const fileSearch = {
	description: "按文件名查找已授权项目目录内的文件，最多检查 64 个目录和 4096 项",
	params: obj({ query: str(120), rootId: id }, ["query"]),
	result: obj({ items: { type: "array", items: fileHit, maxItems: 100 }, truncated: { type: "boolean" } }),
	scope: "project",
	write: false,
	external: true,
	capability: "workspace.files.read",
};
export async function searchFiles(workspace, params, ctx) {
	const query = params.query.trim().normalize("NFKC").toLowerCase();
	check(query && !/[\\/]/.test(query), "请提供文件名");
	const roots = await workspace.call("workspace.roots", {}, ctx);
	const directories = roots
		.filter((root) => !params.rootId || params.rootId === root.rootId)
		.map((root) => ({ rootId: root.rootId, path: "" }));
	check(directories.length || !params.rootId, "未授权目录", "FORBIDDEN");
	const items = [];
	let count = 0,
		dirs = 0;
	while (directories.length) {
		if (ctx.signal.aborted) check(false, "检索已取消", "CANCELLED");
		if (++dirs > 64) return { items, truncated: true };
		const parent = directories.shift();
		const entries = await workspace.call("workspace.files.list", parent, ctx);
		for (const entry of entries) {
			if (++count > 4096 || items.length >= 100) return { items, truncated: true };
			const path = parent.path ? `${parent.path}/${entry.name}` : entry.name;
			if (path.length > 1024) continue;
			if (entry.kind === "directory") directories.push({ rootId: parent.rootId, path });
			else if (entry.name.normalize("NFKC").toLowerCase().includes(query))
				items.push({ rootId: parent.rootId, path, size: entry.size });
		}
	}
	return { items, truncated: false };
}
